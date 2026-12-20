import { useEffect, useLayoutEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { ArticleList } from '@/components/reader/ArticleList';
import { ReaderPane } from '@/components/reader/ReaderPane';
import { MobileTopbar } from '@/components/layout/MobileTopbar';
import { IconButton } from '@/components/ui';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useKeyboardNav } from '@/hooks/useKeyboardNav';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useReaderStore, hasFilterChangedSincePageLoad, readerQueryKey } from '@/stores/readerStore';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { cx } from '@/utils/cx';
import { loadLastItemForFilter, loadLastItemId, readerViewKey, saveLastItemForFilter } from '@/utils/readerPersistence';

// Only restore the last article once per full page load. SPA navigation back
// to "/" (e.g. clicking a source) must stay on the list.
let restoredLastArticle = false;

// react-router 在 history.state.idx 里维护栈深度。首次落地（idx<=0）时
// 自动打开文章必须用 push 而不是 replace：replace 会让历史栈里只剩一条
// 记录，安卓系统返回手势没有上一页可退，直接把应用退出去。
const isFirstHistoryEntry = () => {
  const state = window.history.state as { idx?: number } | null;
  return !state || typeof state.idx !== 'number' || state.idx <= 0;
};

export const ReaderPage = () => {
  const params = useParams<{ itemId?: string }>();
  const navigate = useNavigate();
  const isMobile = useMediaQuery('(max-width: 760px)');
  const isTablet = useMediaQuery('(max-width: 1040px)');
  const items = useReaderStore((state) => state.items);
  const filter = useReaderStore((state) => state.filter);
  const query = useReaderStore((state) => state.query);
  const setQuery = useReaderStore((state) => state.setQuery);
  const setFilter = useReaderStore((state) => state.setFilter);
  const readFilter = useReaderStore((state) => state.readFilter);
  const loadItems = useReaderStore((state) => state.loadItems);
  const loadDetail = useReaderStore((state) => state.loadDetail);
  const details = useReaderStore((state) => state.details);
  const toggleRead = useReaderStore((state) => state.toggleRead);
  const markRead = useReaderStore((state) => state.markRead);
  const toggleStar = useReaderStore((state) => state.toggleStar);
  const refreshSource = useSourcesStore((state) => state.refresh);
  const sources = useSourcesStore((state) => state.sources);
  const folders = useSourcesStore((state) => state.folders);
  const sourcesLoaded = useSourcesStore((state) => state.loaded);
  const theme = useSettingsStore((state) => state.settings.reader.theme);
  const autoRead = useSettingsStore((state) => state.settings.reader.auto_read);
  const setTheme = useSettingsStore((state) => state.setTheme);
  const [searchOpen, setSearchOpen] = useState(false);
  const debouncedQuery = useDebouncedValue(query, 280);
  const parsedId = params.itemId ? Number(params.itemId) : null;
  const selectedId = parsedId && Number.isFinite(parsedId) ? parsedId : null;
  const selected = selectedId
    ? items.find((item) => item.id === selectedId) ?? details[selectedId]
    : undefined;
  const displayId = selectedId;
  const mobileReading = isMobile && Boolean(selectedId);
  // 三档布局：手机（≤760）单栏；折叠屏/平板（761–1040）双栏——
  // 左侧订阅源列表 + 右侧文章列表，点文章后右侧切正文；
  // PC 宽屏（>1040）保持旧三栏逻辑，正文自动打开——优先恢复该视图上次读到的文章。
  const isMid = isTablet && !isMobile;
  const isWide = !isTablet;
  const listOnly = isMid && !displayId;
  const midReading = isMid && Boolean(selectedId);
  const viewKey = readerViewKey(filter);

  // layout effect：切源/切筛选时在绘制前清空旧列表，避免闪一帧上一个源的内容。
  // 必须按「视图」去重：从 /items/123 返回 / 或前进后退时 filter 没变，
  // 再次 loadItems(true) 会把已加载好的列表清空重拉，表现为返回时白屏+卡顿。
  useLayoutEffect(() => {
    const state = useReaderStore.getState();
    // 查询签名没变且已加载完成（无论有没有条目）就不再重拉：空 inbox 也属于
    // 已加载状态，否则每次从订阅源返回都会再请求一次首页。
    const signature = readerQueryKey(state.filter, debouncedQuery, readFilter);
    if (
      !state.loading &&
      !state.error &&
      state.loadedViewKey === signature
    ) {
      return;
    }
    void loadItems(true);
    // signature 已覆盖 filter/query/readFilter；不把 items 放进依赖，
    // 避免列表每次变化都重载。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [viewKey, debouncedQuery, readFilter, loadItems]);

  useEffect(() => {
    if (restoredLastArticle) return;
    restoredLastArticle = true;
    if (selectedId) return;
    // 用户已经改过筛选（点分组/源、切 tab）说明本次导航有明确意图，
    // 不能再跳去上次读的文章——否则从订阅源页点分组会打开一篇文章。
    if (hasFilterChangedSincePageLoad()) return;
    const lastId = loadLastItemId();
    if (!lastId) return;
    void loadDetail(lastId).then((detail) => {
      if (detail) navigate(`/items/${lastId}`, { replace: !isFirstHistoryEntry() });
    });
  }, [loadDetail, navigate, selectedId]);

  useEffect(() => {
    if (!sourcesLoaded) return;
    if (filter.type === 'source' && !sources.some((source) => source.id === filter.sourceId)) {
      setFilter({ type: 'inbox' });
    } else if (filter.type === 'folder' && !folders.some((folder) => folder.id === filter.folderId)) {
      setFilter({ type: 'inbox' });
    }
  }, [filter, folders, setFilter, sources, sourcesLoaded]);

  // PC 宽屏：与旧逻辑一致，列表就绪后自动打开正文；
  // 若该视图（订阅源/分组/导航）记住过最后打开的文章，优先恢复那一篇。
  // 首次落地用 push（保留安卓返回可退），之后切源用 replace，
  // 避免每次切源都多压一层历史、多触发一轮路由渲染。
  useEffect(() => {
    if (!isWide || selectedId || items.length === 0) return;
    const remembered = loadLastItemForFilter(viewKey);
    const target = remembered !== null && items.some((item) => item.id === remembered)
      ? remembered
      : items[0].id;
    navigate(`/items/${target}`, { replace: !isFirstHistoryEntry() });
  }, [isWide, selectedId, items, viewKey, navigate]);

  // 记住每个视图最后打开的文章：切走再切回来，还停在那一篇。
  // 落盘前重读最新 store：切源的渲染瞬间 filter 已变而 items/路由还没跟上，
  // 直接用渲染参数会把旧文章写进新视图的记忆。
  useEffect(() => {
    if (!selectedId) return undefined;
    const timer = window.setTimeout(() => {
      const state = useReaderStore.getState();
      if (state.items.some((item) => item.id === selectedId)) {
        saveLastItemForFilter(readerViewKey(state.filter), selectedId);
      }
    }, 0);
    return () => window.clearTimeout(timer);
  }, [selectedId]);

  useEffect(() => {
    setSearchOpen(false);
  }, [filter]);

  const toggleSearch = () => {
    if (searchOpen) {
      setSearchOpen(false);
      setQuery('');
    } else {
      setSearchOpen(true);
    }
  };

  const openFocus = (id: number) => {
    const item = items.find((entry) => entry.id === id) ?? details[id];
    if (autoRead && item && !item.read_at) void markRead(id);
    navigate(`/items/${id}/focus`);
  };
  const selectItem = (item: { id: number; read_at: string | null }) => {
    if (autoRead && !item.read_at) void markRead(item.id);
    navigate(`/items/${item.id}`);
  };

  const current = selected ?? items[0];
  const currentIndex = current ? items.findIndex((item) => item.id === current.id) : -1;

  useKeyboardNav({
    enabled: items.length > 0 && !searchOpen,
    onNext: () => {
      const next = items[Math.min(currentIndex + 1, items.length - 1)] ?? items[0];
      if (next) navigate(`/items/${next.id}`);
    },
    onPrevious: () => {
      const previous = items[Math.max(currentIndex - 1, 0)] ?? items[0];
      if (previous) navigate(`/items/${previous.id}`);
    },
    onOpen: () => { if (current) openFocus(current.id); },
    onFocus: () => { if (current) openFocus(current.id); },
    onToggleRead: () => { if (current) void toggleRead(current.id); },
    onToggleStar: () => { if (current) void toggleStar(current.id); },
    onRefresh: () => { if (current) void refreshSource(current.source_id); },
    onFirst: () => { if (items[0]) navigate(`/items/${items[0].id}`); },
  });

  const effectiveTheme = theme === 'system'
    ? (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')
    : theme;

  let topbar = null;
  if (isTablet) {
    if ((mobileReading || midReading) && selected) {
      topbar = (
        <MobileTopbar
          title={selected.source.name}
          backTo="/"
          right={
            <div className="mobile-reader-actions">
              <IconButton icon="focus" label="专注阅读" size={17} onClick={() => openFocus(selected.id)} />
              <IconButton
                icon="star"
                label={selected.starred_at ? '取消收藏' : '收藏'}
                size={17}
                filled={Boolean(selected.starred_at)}
                active={Boolean(selected.starred_at)}
                onClick={() => { void toggleStar(selected.id); }}
              />
              <IconButton
                icon={selected.read_at ? 'unread' : 'check'}
                label={selected.read_at ? '标为未读' : '标为已读'}
                size={17}
                onClick={() => { void toggleRead(selected.id); }}
              />
            </div>
          }
        />
      );
    } else if (isMobile) {
      topbar = (
        <MobileTopbar
          title="阅读"
          showBrand
          // 手机从「订阅」页点进某个源/分组后，顶部给一个返回箭头回到订阅列表。
          // 折叠屏/平板（mid）列表视图不显示顶栏：左侧订阅源栏已承担导航。
          backTo={isMobile && (filter.type === 'source' || filter.type === 'folder') ? '/subscribe' : undefined}
          right={
            <div className="mobile-reader-actions">
              <IconButton
                icon={effectiveTheme === 'dark' ? 'sun' : 'moon'}
                label="切换主题"
                size={18}
                onClick={() => setTheme(effectiveTheme === 'dark' ? 'light' : 'dark')}
              />
            </div>
          }
        />
      );
    }
  }

  return (
    <>
      {topbar}
      <div className={cx(
        'reader-screen',
        mobileReading && 'is-mobile-reading',
        midReading && 'is-detail-only',
        listOnly && 'is-list-only',
      )}>
        <ArticleList
          selectedId={displayId}
          searchOpen={searchOpen}
          onToggleSearch={toggleSearch}
          onSelect={selectItem}
          onOpenFocus={(item) => openFocus(item.id)}
        />
        <ReaderPane
          itemId={displayId}
          isMobile={isMobile}
          onOpenFocus={(id) => openFocus(id)}
        />
      </div>
    </>
  );
};
