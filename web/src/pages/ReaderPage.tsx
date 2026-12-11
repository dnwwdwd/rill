import { useEffect, useLayoutEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { ArticleList } from '@/components/reader/ArticleList';
import { ReaderPane } from '@/components/reader/ReaderPane';
import { MobileTopbar } from '@/components/layout/MobileTopbar';
import { IconButton } from '@/components/ui';
import { useDebouncedValue } from '@/hooks/useDebouncedValue';
import { useKeyboardNav } from '@/hooks/useKeyboardNav';
import { useMediaQuery } from '@/hooks/useMediaQuery';
import { useReaderStore, hasFilterChangedSincePageLoad } from '@/stores/readerStore';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { useUiStore } from '@/stores/uiStore';
import { cx } from '@/utils/cx';
import { loadLastItemId } from '@/utils/readerPersistence';

// Only restore the last article once per full page load. SPA navigation back
// to "/" (e.g. clicking a source) must stay on the list.
let restoredLastArticle = false;

export const ReaderPage = () => {
  const params = useParams<{ itemId?: string }>();
  const navigate = useNavigate();
  // 600–1040px：折叠屏展开/平板使用平行视窗，左侧订阅源 + 右侧列表或正文。
  const isPhone = useMediaQuery('(max-width: 600px)');
  const isTablet = useMediaQuery('(max-width: 1040px)');
  const isParallel = !isPhone && isTablet;
  const isDesktop = !isTablet;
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
  const parallelSourcesOpen = useUiStore((state) => state.parallelSourcesOpen);
  const openParallelSources = useUiStore((state) => state.openParallelSources);
  const closeParallelSources = useUiStore((state) => state.closeParallelSources);
  const [searchOpen, setSearchOpen] = useState(false);
  const [notesOpen, setNotesOpen] = useState(false);
  const debouncedQuery = useDebouncedValue(query, 280);
  const parsedId = params.itemId ? Number(params.itemId) : null;
  const selectedId = parsedId && Number.isFinite(parsedId) ? parsedId : null;
  const selected = selectedId
    ? items.find((item) => item.id === selectedId) ?? details[selectedId]
    : undefined;
  // 平行视窗：筛选到具体源/分组，或已打开文章时，左栏文章列表 + 右栏正文。
  // 否则保留订阅源列表作为入口，右侧显示当前筛选的文章列表。
  const parallelDetail = isParallel && Boolean(
    selectedId != null
    || (!parallelSourcesOpen && (filter.type === 'source' || filter.type === 'folder')),
  );
  const displayId = selectedId ?? (isDesktop || parallelDetail ? items[0]?.id ?? null : null);
  const mobileReading = isPhone && Boolean(selectedId);

  // layout effect：切源时在绘制前清空旧列表，避免闪一帧上一个源的内容
  useLayoutEffect(() => {
    void loadItems(true);
  }, [filter, debouncedQuery, readFilter, loadItems]);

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
      if (detail) navigate(`/items/${lastId}`, { replace: true });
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

  useEffect(() => {
    setSearchOpen(false);
  }, [filter]);

  // 平行视窗打开文章时收起订阅源入口；返回订阅源时再展开但保留筛选。
  useEffect(() => {
    if (isParallel && selectedId != null) closeParallelSources();
  }, [closeParallelSources, isParallel, selectedId]);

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
  if (isPhone) {
    if (mobileReading && selected) {
      topbar = (
        <MobileTopbar
          title={selected.source.name}
          backTo="/"
          right={
            <div className="mobile-reader-actions">
              <IconButton icon="focus" label="专注阅读" size={17} onClick={() => openFocus(selected.id)} />
              <IconButton icon="pencil" label="笔记与高亮" size={17} active={notesOpen} onClick={() => setNotesOpen(true)} />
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
    } else {
      topbar = (
        <MobileTopbar
          title="阅读"
          showBrand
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
      <div
        className={cx(
          'reader-screen',
          mobileReading && 'is-mobile-reading',
          parallelDetail && 'is-parallel-detail',
          isParallel && !parallelDetail && 'is-parallel-source',
        )}
      >
        <ArticleList
          selectedId={displayId}
          searchOpen={searchOpen}
          onToggleSearch={toggleSearch}
          onSelect={selectItem}
          onOpenFocus={(item) => openFocus(item.id)}
          onBackToSources={parallelDetail ? () => { openParallelSources(); navigate('/'); } : undefined}
        />
        <ReaderPane
          itemId={displayId}
          isMobile={isPhone}
          onOpenFocus={(id) => openFocus(id)}
          notesOpen={notesOpen}
          onNotesOpenChange={setNotesOpen}
        />
      </div>
    </>
  );
};
