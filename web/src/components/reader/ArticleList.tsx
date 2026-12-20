import { useEffect, useLayoutEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent } from 'react';
import type { ItemSummary } from '@/api/types';
import { ResizeHandle } from '@/components/layout/ResizeHandle';
import { folderSubtreeIds } from '@/utils/folders';
import { loadViewPosition, readerViewKey, saveViewPosition } from '@/utils/readerPersistence';
import { ArticleRow } from '@/components/reader/ArticleRow';
import {
  Button,
  EmptyState,
  IconButton,
  Modal,
  SearchField,
} from '@/components/ui';
import { useReaderStore } from '@/stores/readerStore';
import { DEFAULT_LIST_WIDTH, LIST_WIDTH_RANGE } from '@/stores/defaults';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { cx } from '@/utils/cx';
import { readerTitle } from '@/utils/readerLabels';
import { canonicalArticleURLKey, normalizeTitleKey } from '@/utils/articleIdentity';

// 与 readerStore 首页请求页大小一致：骨架条数 = 首屏真实渲染条数。
const ITEM_SKELETON_COUNT = 12;
const MERGE_KEY = 'rill.list.merge_duplicates';

const canonicalKey = (item: ItemSummary): { url: string | null; title: string | null } => {
  const url = canonicalArticleURLKey(item.url);
  const title = normalizeTitleKey(item.title);
  return {
    // URL 键：任何来源的条目都登记，规范化 URL 相同即可合并（含同源重复链接）。
    url: url ? `u:${url}` : null,
    // 标题键：与 URL 键并行登记——公众号和 X 的 URL 必然不同，跨渠道同文
    // 只能靠标题识别；≥12 个归一化字符，避免过短标题误合并。
    title: title.length >= 12 ? `t:${title}` : null,
  };
};

const itemTime = (item: ItemSummary) => {
  const value = item.published_at ?? item.fetched_at;
  const time = Date.parse(value);
  return Number.isFinite(time) ? time : 0;
};

interface ArticleListProps {
  selectedId: number | null;
  onSelect: (item: ItemSummary, event?: ReactMouseEvent<HTMLElement>) => void;
  onOpenFocus: (item: ItemSummary) => void;
  searchOpen: boolean;
  onToggleSearch: () => void;
  /** 平行视窗的文章列表：返回订阅源列表。 */
  onBackToSources?: () => void;
}

export const ArticleList = ({ selectedId, onSelect, onOpenFocus, searchOpen, onToggleSearch, onBackToSources }: ArticleListProps) => {
  const sources = useSourcesStore((state) => state.sources);
  const folders = useSourcesStore((state) => state.folders);
  const filter = useReaderStore((state) => state.filter);
  const query = useReaderStore((state) => state.query);
  const setQuery = useReaderStore((state) => state.setQuery);
  const readFilter = useReaderStore((state) => state.readFilter);
  const setReadFilter = useReaderStore((state) => state.setReadFilter);
  const items = useReaderStore((state) => state.items);
  const loading = useReaderStore((state) => state.loading);
  const loadingMore = useReaderStore((state) => state.loadingMore);
  const error = useReaderStore((state) => state.error);
  const nextCursor = useReaderStore((state) => state.nextCursor);
  const loadMore = useReaderStore((state) => state.loadMore);
  const loadItems = useReaderStore((state) => state.loadItems);
  const markAllRead = useReaderStore((state) => state.markAllRead);
  const markItemsRead = useReaderStore((state) => state.markItemsRead);
  const batchState = useReaderStore((state) => state.batchState);
  const updateSettings = useSettingsStore((state) => state.update);
  const listWidth = useSettingsStore((state) => state.settings.reader.list_width) || DEFAULT_LIST_WIDTH;
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [selectMode, setSelectMode] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [lastSelected, setLastSelected] = useState<number | null>(null);
  const [mergeDuplicates, setMergeDuplicates] = useState(() => {
    try {
      return window.localStorage.getItem(MERGE_KEY) !== '0';
    } catch {
      return true;
    }
  });

  const source = filter.type === 'source' ? sources.find((entry) => entry.id === filter.sourceId) : undefined;
  // 与后端一致：分组过滤/全部已读按子树（含子分组）计算。
  const folderSourceIds = filter.type === 'folder' ? folderSubtreeIds(folders, filter.folderId) : null;
  const folderSources = folderSourceIds
    ? sources.filter((entry) => entry.folder_id != null && folderSourceIds.has(entry.folder_id))
    : [];
  const title = readerTitle(filter, sources, folders);
  const unreadInList = items.filter((item) => !item.read_at).length;
  const stats = useReaderStore((state) => state.stats);
  // source/folder 视图按整源/整分组未读判断（首屏 12 条可能全部已读，但仍有历史未读）；
  // 全部/未读视图可以结合全局未读数，其余收藏/稍后读/笔记只看当前列表。
  const markAllCount = filter.type === 'source'
    ? source?.unread_count ?? unreadInList
    : filter.type === 'folder'
      ? folderSources.reduce((sum, entry) => sum + entry.unread_count, 0)
      : filter.type === 'inbox' || filter.type === 'unread'
        ? Math.max(unreadInList, stats.unread)
        : unreadInList;
  // 滚动事件驱动的分页：接近列表底部即加载下一页（不依赖
  // IntersectionObserver，后者在部分移动端浏览器/嵌套滚动场景不触发）。
  const listScrollRef = useRef<HTMLDivElement>(null);
  const handleListScroll = () => {
    const el = listScrollRef.current;
    if (!el) return;
    const state = useReaderStore.getState();
    // 切源/换筛选会先清空列表，容器塌缩触发 scrollTop=0；这不是用户操作。
    if (state.loading) return;
    // 任何滚动都要记住位置。之前只在接近底部才保存，导致中途浏览后
    // 从源诊断页返回或刷新时退回最初位置。
    lastOffsetRef.current = {
      offset: el.scrollTop,
      atBottom: el.scrollHeight - el.scrollTop - el.clientHeight < 24,
      searching: Boolean(query),
    };
    saveScrollPositionDebounced(el);
    if (el.scrollTop + el.clientHeight < el.scrollHeight - 480) return;
    // 清空列表/首屏加载时容器塌缩也会触发 scroll：此时没有下一页可取，
    // 直接跳过（不能触发任何加载调用）。
    if (restoringRef.current) return;
    if (state.loadingMore || !state.nextCursor) return;
    void loadMore();
  };
  // 首页内容不满一屏（无可滚动距离）时自动补齐下一页，直到可滚动或翻完。
  useEffect(() => {
    const el = listScrollRef.current;
    if (!el || loading || loadingMore || !nextCursor) return;
    if (el.scrollHeight <= el.clientHeight + 40) void loadMore();
  }, [items, loading, loadingMore, nextCursor, loadMore]);

  // REQ-049：记住每个视图（全部/源/分组…）的浏览与滑动位置。
  // anchor = 视口顶部条目 ID；恢复时以它为锚点，跨页时续翻到锚点出现。
  const viewKey = readerViewKey(filter);
  const lastViewKeyRef = useRef('');
  const restoredViewRef = useRef('');
  const saveTimerRef = useRef<number | null>(null);
  const restoringRef = useRef(false);
  // 离开页面（路由切换/刷新）时要用最新的视图 key 落盘。
  const viewKeyRef = useRef(viewKey);
  viewKeyRef.current = viewKey;
  // 卸载时 DOM 已被 React 解绑，无法再读 scrollTop：滚动时顺手记住。
  const lastOffsetRef = useRef<{ offset: number; atBottom: boolean; searching: boolean } | null>(null);

  const topVisibleItem = (el: HTMLElement): HTMLElement | null => {
    const containerTop = el.getBoundingClientRect().top;
    for (const node of el.querySelectorAll<HTMLElement>('[data-item-id]')) {
      if (node.getBoundingClientRect().bottom > containerTop + 8) return node;
    }
    return null;
  };

  // REQ-049：offset + 视口顶部条目锚点 + 锚点像素偏移 + 是否贴底。
  // 锚点解决「顶部来了新条目」的漂移，delta 解决「行被滚过一半」的误差，
  // atBottom 解决「滑到最底部、切回来没有回到底部」。
  const capturePosition = (el: HTMLElement, ts = Date.now()) => {
    const node = topVisibleItem(el);
    const containerTop = el.getBoundingClientRect().top;
    const id = node ? Number(node.getAttribute('data-item-id')) : NaN;
    return {
      offset: el.scrollTop,
      anchor: Number.isInteger(id) && id > 0 ? id : null,
      anchorDelta: node ? Math.round(node.getBoundingClientRect().top - containerTop) : 0,
      atBottom: el.scrollHeight - el.scrollTop - el.clientHeight < 24,
      ts,
    };
  };

  const saveScrollPositionDebounced = (el: HTMLElement) => {
    // 搜索结果不是稳定的视图内容，记录它会覆盖该视图原有的浏览位置。
    if (restoringRef.current || query) return;
    if (saveTimerRef.current !== null) window.clearTimeout(saveTimerRef.current);
    saveTimerRef.current = window.setTimeout(() => {
      saveTimerRef.current = null;
      // 视图已切换：旧视图位置由切换 effect 保存，不能把新视图 DOM 写到旧 key。
      if (viewKeyRef.current !== viewKey) return;
      // 定时器触发时列表可能刚好在重载（清空 items 导致容器塌缩并触发 scroll），
      // 不能把这次 scrollTop=0 当成用户位置写回。
      const state = useReaderStore.getState();
      if (restoringRef.current || state.loading || state.items.length === 0 || state.query) return;
      saveViewPosition(viewKey, capturePosition(el));
    }, 400);
  };

  // 离开列表（切到源诊断/设置/专注阅读）或刷新时立即落盘，
  // 不依赖 400ms 防抖是否已经触发。
  const flushScrollPositionRef = useRef<() => void>(() => undefined);
  flushScrollPositionRef.current = () => {
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    if (restoringRef.current || query) return;
    const el = listScrollRef.current;
    if (el) {
      // 首屏骨架/重新拉取时容器是空的，此时 scrollTop 恒为 0，
      // 不能拿它覆盖已保存的位置。
      const state = useReaderStore.getState();
      if (state.loading || state.items.length === 0) return;
      saveViewPosition(viewKeyRef.current, capturePosition(el));
      return;
    }
    // 组件已卸载、DOM 解绑时用滚动事件里记住的位置兜底。
    const last = lastOffsetRef.current;
    if (!last || last.searching) return;
    saveViewPosition(viewKeyRef.current, {
      offset: last.offset,
      anchor: null,
      anchorDelta: 0,
      atBottom: last.atBottom,
      ts: Date.now(),
    });
  };

  useEffect(() => {
    const flush = () => flushScrollPositionRef.current();
    const onVisibilityChange = () => {
      if (document.visibilityState === 'hidden') flush();
    };
    window.addEventListener('pagehide', flush);
    document.addEventListener('visibilitychange', onVisibilityChange);
    return () => {
      window.removeEventListener('pagehide', flush);
      document.removeEventListener('visibilitychange', onVisibilityChange);
      flush();
    };
  }, []);

  // 路由离开时 layout cleanup 仍能拿到滚动容器（passive cleanup 阶段 ref 已解绑）。
  // 在这里保存完整锚点，避免返回后只能按 offset 粗定位。
  useLayoutEffect(() => () => {
    if (restoredViewRef.current !== viewKeyRef.current) return;
    flushScrollPositionRef.current();
    // 完整位置已写入，passive cleanup 不要再拿 offset 覆盖锚点。
    lastOffsetRef.current = null;
  }, []);

  // 切换视图瞬间保存旧视图位置（此时 DOM 仍是旧视图内容）。
  useEffect(() => {
    const previous = lastViewKeyRef.current;
    const lastOffset = lastOffsetRef.current;
    lastViewKeyRef.current = viewKey;
    // 旧的滚动 offset 属于上一个视图，不能在新视图卸载时拿来兜底。
    lastOffsetRef.current = null;
    // 旧视图的防抖保存立即以当前 DOM 落盘，避免 400ms 后写入新视图内容。
    if (saveTimerRef.current !== null) {
      window.clearTimeout(saveTimerRef.current);
      saveTimerRef.current = null;
    }
    if (!previous || previous === viewKey) return;
    // 旧视图没有发生过滚动，或当时在搜索结果里，都不应改写该视图的位置。
    if (!lastOffset || lastOffset.searching) return;
    const el = listScrollRef.current;
    if (!el) return;
    saveViewPosition(previous, capturePosition(el));
  }, [viewKey]);

  // 新视图数据就绪后恢复位置：锚点精确对齐 → 内容够不到就静默续翻；
  // 离开时贴底则续翻到真实底部；最后一段用平滑滚动过渡。
  // 依赖里用 hasItems 布尔值而不是 items.length：恢复深位置时会静默补页，
  // items.length 变化会让 effect 重跑并 cancel 掉正在进行的恢复（刷新后
  // 只加载首屏，深位置永远恢复不了；同会话已加载多页时却能恢复）。
  const hasItems = items.length > 0;
  useEffect(() => {
    if (loading || !hasItems || query) return;
    if (restoredViewRef.current === viewKey) return;
    restoredViewRef.current = viewKey;
    const saved = loadViewPosition(viewKey);
    if (!saved || (!saved.anchor && saved.offset <= 0 && !saved.atBottom)) return;
    const el = listScrollRef.current;
    if (!el) return;
    const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches === true;
    const scrollTo = (top: number, smooth: boolean): boolean => {
      const target = Math.max(0, Math.min(top, el.scrollHeight - el.clientHeight));
      if (smooth && !reducedMotion) {
        el.scrollTo({ top: target, behavior: 'smooth' });
        return true;
      }
      el.scrollTop = target;
      return false;
    };
    const settle = async (animated: boolean) => {
      // 平滑滚动落定后再记录位置，避免把动画中间态写回存储
      if (animated) await new Promise((resolve) => setTimeout(resolve, 360));
    };
    let cancelled = false;
    restoringRef.current = true;
    const finish = () => {
      restoringRef.current = false;
      saveViewPosition(viewKey, capturePosition(el));
    };
    const restore = async () => {
      try {
        for (let round = 0; round < 40; round += 1) {
          if (cancelled || viewKey !== readerViewKey(useReaderStore.getState().filter)) return;
          const state = useReaderStore.getState();
          if (saved.atBottom) {
            // 贴底离开：翻到库的尽头，再回到底部
            if (!state.nextCursor) {
              await settle(scrollTo(el.scrollHeight, true));
              return;
            }
            if (state.loadingMore) {
              await new Promise((resolve) => setTimeout(resolve, 120));
              continue;
            }
            await state.loadItems(false, { silent: true });
            continue;
          }
          const anchorEl = saved.anchor
            ? el.querySelector<HTMLElement>(`[data-item-id="${saved.anchor}"]`)
            : null;
          if (anchorEl) {
            const delta = anchorEl.getBoundingClientRect().top - el.getBoundingClientRect().top;
            const desired = el.scrollTop + delta - (saved.anchorDelta ?? 0);
            const maxScroll = el.scrollHeight - el.clientHeight;
            // 锚点下方内容不足时先补页，避免定位后停在半截、看不到原来的底部内容
            if (desired > maxScroll - 2 && state.nextCursor) {
              if (state.loadingMore) {
                await new Promise((resolve) => setTimeout(resolve, 120));
                continue;
              }
              await state.loadItems(false, { silent: true });
              continue;
            }
            await settle(scrollTo(desired, true));
            return;
          }
          // 没有锚点（例如卸载时 DOM 已解绑）时，只要当前已加载内容能容纳
          // 保存的 offset 就直接回退，不必把整个列表翻完。
          if (!saved.anchor && saved.offset <= el.scrollHeight - el.clientHeight + 2) break;
          if (!state.nextCursor) break;
          if (state.loadingMore) {
            await new Promise((resolve) => setTimeout(resolve, 120));
            continue;
          }
          await state.loadItems(false, { silent: true });
        }
        // 锚点已不存在（条目被隐藏/去重变化）：退回保存的 offset
        await settle(scrollTo(saved.atBottom ? el.scrollHeight : saved.offset, true));
      } finally {
        if (!cancelled && viewKey === readerViewKey(useReaderStore.getState().filter)) finish();
        else restoringRef.current = false;
      }
    };
    void restore();
    return () => {
      cancelled = true;
      restoringRef.current = false;
    };
  }, [loading, hasItems, viewKey, query]);

  const displayItems = useMemo(() => {
    if (!mergeDuplicates) return items.map((item) => ({ ...item, duplicateSources: [] as string[] }));
    type MergedItem = ItemSummary & { duplicateSources: string[] };
    type Entry = { item: MergedItem; time: number; index: number };
    const entriesByUrl = new Map<string, Entry>();
    const entriesByTitle = new Map<string, Entry>();
    const result: MergedItem[] = [];
    // 重复条目优先保留未读；同读状态下保留较新的一条。
    const prefer = (candidate: ItemSummary, current: ItemSummary): boolean => {
      const candidateUnread = !candidate.read_at;
      const currentUnread = !current.read_at;
      if (candidateUnread !== currentUnread) return candidateUnread;
      return itemTime(candidate) > itemTime(current);
    };
    const register = (entry: Entry) => {
      const keys = canonicalKey(entry.item);
      if (keys.url) entriesByUrl.set(keys.url, entry);
      if (keys.title) entriesByTitle.set(keys.title, entry);
    };
    for (const item of items) {
      const keys = canonicalKey(item);
      const time = itemTime(item);
      // 命中优先级：规范化 URL 相同 > 标题相同。两条键并行登记，公众号/X
      // 这类 URL 必然不同的跨渠道同文也能经标题键命中（REQ-039 设计意图）。
      const urlHit = keys.url ? entriesByUrl.get(keys.url) : undefined;
      const titleHit = keys.title ? entriesByTitle.get(keys.title) : undefined;
      const titleMatched = !urlHit && !!titleHit;
      const hit = urlHit ?? titleHit;
      const sameSource = !!hit && hit.item.source_id === item.source_id;
      // 跨源：URL 相同或 7 天内标题相同即合并；同源：只合并规范化 URL 完全
      // 相同的重复链接，标题相同不合并（同源同标题常是栏目/连载）。
      const mergeable = !!hit
        && (!titleMatched || Math.abs(time - hit.time) < 7 * 24 * 60 * 60 * 1000)
        && (!sameSource || !titleMatched);
      if (hit && mergeable) {
        const duplicateNames = new Set(hit.item.duplicateSources);
        if (!sameSource) {
          duplicateNames.add(hit.item.source.name);
          duplicateNames.add(item.source.name);
        }
        const preferred = prefer(item, hit.item) ? item : hit.item;
        duplicateNames.delete(preferred.source.name);
        const merged: MergedItem = { ...preferred, duplicateSources: [...duplicateNames] };
        // 原地更新 entry：已登记的键继续指向同一条合并结果。
        hit.item = merged;
        hit.time = itemTime(merged);
        result[hit.index] = merged;
        // 新条目的身份键也登记进来，后续同类条目都能命中。
        if (keys.url && !entriesByUrl.has(keys.url)) entriesByUrl.set(keys.url, hit);
        if (keys.title && !entriesByTitle.has(keys.title)) entriesByTitle.set(keys.title, hit);
        continue;
      }
      const copy: MergedItem = { ...item, duplicateSources: [] };
      const entry: Entry = { item: copy, time, index: result.length };
      result.push(copy);
      register(entry);
    }
    return result;
  }, [items, mergeDuplicates]);

  useEffect(() => {
    setSelected((current) => {
      const known = new Set(items.map((item) => item.id));
      const next = new Set([...current].filter((id) => known.has(id)));
      return next.size === current.size ? current : next;
    });
  }, [items]);

  const toggleSelect = (id: number) => {
    setSelected((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
    setLastSelected(id);
  };

  const handleRowSelect = (item: ItemSummary, event?: ReactMouseEvent<HTMLElement>) => {
    if (!selectMode) {
      onSelect(item, event);
      return;
    }
    if (event?.shiftKey && lastSelected != null) {
      const from = displayItems.findIndex((entry) => entry.id === lastSelected);
      const to = displayItems.findIndex((entry) => entry.id === item.id);
      if (from >= 0 && to >= 0) {
        const start = Math.min(from, to);
        const end = Math.max(from, to);
        setSelected((current) => {
          const next = new Set(current);
          for (const entry of displayItems.slice(start, end + 1)) next.add(entry.id);
          return next;
        });
        return;
      }
    }
    toggleSelect(item.id);
  };

  const exitSelect = () => {
    setSelectMode(false);
    setSelected(new Set());
    setLastSelected(null);
  };

  const runBatch = (patch: { read?: boolean; starred?: boolean; later?: boolean; hidden?: boolean }) => {
    if (selected.size === 0) return;
    void batchState([...selected], patch).then(() => {
      setSelected(new Set());
      setLastSelected(null);
    });
  };

  const cycleReadFilter = () => {
    const next = readFilter === 'all' ? 'unread' : readFilter === 'unread' ? 'read' : 'all';
    setReadFilter(next);
  };
  const readFilterIcon = readFilter === 'unread' ? 'unread' : readFilter === 'read' ? 'read' : 'filter';
  const readFilterLabel = readFilter === 'all'
    ? '筛选已读状态：全部，点击只看未读'
    : readFilter === 'unread'
      ? '筛选已读状态：仅未读，点击只看已读'
      : '筛选已读状态：仅已读，点击查看全部';

  const confirmMarkAll = async () => {
    setConfirmOpen(false);
    if (filter.type === 'source' && source) {
      await markAllRead({ source_id: source.id });
    } else if (filter.type === 'folder') {
      await markAllRead({ folder_id: filter.folderId });
    } else {
      await markItemsRead(items.filter((item) => !item.read_at).map((item) => item.id));
    }
  };

  return (
    <section className="list-pane" aria-label="条目列表">
      <header className="list-head">
        <div className="list-head-top">
          {onBackToSources ? (
            <IconButton icon="arrow-left" label="返回订阅源" size={17} onClick={onBackToSources} />
          ) : null}
          <h1>{title}</h1>
          <div className="list-head-actions">
            <div className={cx('list-head-secondary', selectMode && 'is-visible')}>
              <IconButton
                icon="layers"
                label={mergeDuplicates ? '已合并跨源重复内容，点击关闭' : '合并跨源重复内容'}
                size={18}
                active={mergeDuplicates}
                aria-pressed={mergeDuplicates}
                onClick={() => {
                  setMergeDuplicates((current) => {
                    const next = !current;
                    try {
                      window.localStorage.setItem(MERGE_KEY, next ? '1' : '0');
                    } catch {
                      /* ignore storage errors */
                    }
                    return next;
                  });
                }}
              />
              <IconButton
                icon="check-circle"
                label={selectMode ? '退出多选' : '多选条目'}
                size={18}
                active={selectMode}
                onClick={() => {
                  if (selectMode) exitSelect();
                  else setSelectMode(true);
                }}
              />
              <IconButton
                icon="check"
                label="全部标为已读"
                size={18}
                disabled={markAllCount === 0}
                onClick={() => setConfirmOpen(true)}
              />
            </div>
            <IconButton
              icon="search"
              label={searchOpen ? '关闭搜索' : '搜索'}
              size={18}
              active={searchOpen}
              onClick={onToggleSearch}
            />
            <IconButton
              icon={readFilterIcon}
              label={readFilterLabel}
              size={18}
              active={readFilter !== 'all'}
              aria-pressed={readFilter !== 'all'}
              onClick={cycleReadFilter}
            />
          </div>
        </div>

        {searchOpen ? (
          <SearchField
            value={query}
            onChange={setQuery}
            placeholder="搜索标题、作者或源"
            ariaLabel="搜索条目"
            autoFocus
            className="list-search"
          />
        ) : null}

        {selectMode ? (
          <div className="list-batch" role="toolbar" aria-label="条目多选操作">
            <span className="list-batch-count">已选 {selected.size}</span>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ read: true })}>已读</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ read: false })}>未读</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ starred: true })}>收藏</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ starred: false })}>取消收藏</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ later: true })}>稍后读</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ later: false })}>移出稍后读</Button>
            <Button size="sm" disabled={selected.size === 0} onClick={() => runBatch({ hidden: true })}>隐藏</Button>
            <button type="button" className="list-batch-link" onClick={exitSelect}>取消</button>
          </div>
        ) : null}

      </header>

      <div className="list-scroll" ref={listScrollRef} onScroll={handleListScroll}>
        {loading && items.length === 0 ? (
          <div className="item-skeleton-list list-view-enter" key={`skeleton-${viewKey}`} aria-label="正在加载条目">
            {Array.from({ length: ITEM_SKELETON_COUNT }, (_, index) => (
              <div className="item-skeleton" key={index}>
                <span></span><span></span><span></span><span></span>
              </div>
            ))}
          </div>
        ) : null}

        {error ? (
          <EmptyState
            icon="alert-circle"
            title="条目加载失败"
            description={error}
            action={<Button size="sm" icon="refresh" onClick={() => { void loadItems(true); }}>重试</Button>}
          />
        ) : null}

        {!loading && !error && items.length === 0 ? (
          <EmptyState
            icon={query ? 'search' : 'inbox'}
            title={query ? '没有匹配的条目' : '没有内容'}
            action={query ? <Button size="sm" onClick={() => setQuery('')}>清除搜索</Button> : undefined}
          />
        ) : null}

        <div className="item-list list-view-enter" key={viewKey}>
          {displayItems.map((item) => (
            <ArticleRow
              key={item.id}
              item={item}
              selected={selectedId === item.id}
              selecting={selectMode}
              checked={selected.has(item.id)}
              duplicateSources={item.duplicateSources}
              onToggleSelect={() => toggleSelect(item.id)}
              onSelect={handleRowSelect}
              onOpenFocus={onOpenFocus}
            />
          ))}
        </div>

        {loadingMore ? (
          <div className="item-skeleton-list">
            {[0, 1].map((index) => (
              <div className="item-skeleton" key={index}>
                <span></span><span></span><span></span><span></span>
              </div>
            ))}
          </div>
        ) : null}

      </div>

      <Modal
        open={confirmOpen}
        onClose={() => setConfirmOpen(false)}
        title="全部标为已读？"
        footer={
          <>
            <Button onClick={() => setConfirmOpen(false)}>取消</Button>
            <Button variant="primary" onClick={() => { void confirmMarkAll(); }}>确认标记</Button>
          </>
        }
      >
        <p className="modal-copy">当前范围内共有 {markAllCount} 条未读，操作仅影响当前筛选条目，收藏保持不变。</p>
      </Modal>

      <ResizeHandle
        label="调整文章列表宽度"
        value={listWidth}
        min={LIST_WIDTH_RANGE.min}
        max={LIST_WIDTH_RANGE.max}
        defaultValue={DEFAULT_LIST_WIDTH}
        cssVar="--list-width"
        onCommit={(value) => updateSettings({ reader: { list_width: value } })}
      />
    </section>
  );
};
