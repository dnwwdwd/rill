import { useNavigate } from 'react-router-dom';
import { MobileTopbar } from '@/components/layout/MobileTopbar';
import { Icon, IconButton, SourceIcon } from '@/components/ui';
import { useScrollMemory } from '@/hooks/useScrollMemory';
import { useReaderStore } from '@/stores/readerStore';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { flattenFolders, folderSubtreeIds } from '@/utils/folders';
import { cx } from '@/utils/cx';

export const MobileSourcesPage = () => {
  const navigate = useNavigate();
  const sources = useSourcesStore((state) => state.sources);
  const folders = useSourcesStore((state) => state.folders);
  const pinnedIds = useSettingsStore((state) => state.settings.reader.pinned_sources ?? []);
  const filter = useReaderStore((state) => state.filter);
  const setFilter = useReaderStore((state) => state.setFilter);
  const nodes = flattenFolders(folders);
  const scrollRef = useScrollMemory<HTMLDivElement>('subscribe');
  const pinnedSet = new Set(pinnedIds);
  const pinnedSources = pinnedIds
    .map((id) => sources.find((source) => source.id === id))
    .filter((source): source is (typeof sources)[number] => Boolean(source));
  const unpinnedSources = sources.filter((source) => !pinnedSet.has(source.id));

  const openSource = (sourceId: number) => {
    setFilter({ type: 'source', sourceId });
    navigate('/');
  };

  const openFolder = (folderId: number) => {
    setFilter({ type: 'folder', folderId });
    navigate('/');
  };

  const renderSource = (source: (typeof sources)[number]) => {
    const count = source.kind === 'wechat' ? source.item_count : source.unread_count;
    return (
      <button
        type="button"
        key={source.id}
        className={cx(
          'mobile-source-row',
          filter.type === 'source' && filter.sourceId === source.id && 'is-active',
          !source.enabled && 'is-paused',
        )}
        onClick={() => openSource(source.id)}
      >
        <SourceIcon source={source} size={20} />
        <span className="mobile-source-name">{source.name}</span>
        {source.watch_enabled && source.unread_count > 0 ? (
          <span className="source-watch-dot" title="关注源有新内容" aria-label="关注源有新内容" />
        ) : null}
        {count > 0 ? (
          <span className={cx('mobile-source-count', source.kind === 'wechat' && 'is-total')}>{count}</span>
        ) : null}
      </button>
    );
  };

  // 分组下全部源（含子分组）：divider 计数与点击后展示的文章范围一致。
  const subtreeSources = (folderId: number) => {
    const ids = folderSubtreeIds(folders, folderId);
    return unpinnedSources.filter((source) => source.folder_id != null && ids.has(source.folder_id));
  };

  const grouped = nodes
    .map((node) => ({
      node,
      rows: unpinnedSources.filter((source) => source.folder_id === node.folder.id),
      total: subtreeSources(node.folder.id).length,
    }))
    .filter((entry) => entry.total > 0);
  const orphans = unpinnedSources.filter((source) => source.folder_id == null);

  return (
    <div className="mobile-sources-page">
      <MobileTopbar
        title="订阅源"
        backTo="/"
        right={(
          <IconButton
            icon="plus"
            label="添加订阅源"
            onClick={() => navigate('/settings/sources')}
          />
        )}
      />
      <div className="mobile-sources-scroll" ref={scrollRef}>
        {pinnedSources.length === 0 && grouped.length === 0 && orphans.length === 0 ? (
          <div className="mobile-sources-empty">
            <p>还没有订阅源</p>
            <button type="button" onClick={() => navigate('/settings/sources')}>去添加</button>
          </div>
        ) : null}

        {pinnedSources.length > 0 ? (
          <section className="mobile-source-group">
            <div className="mobile-source-folder is-static">
              <span>置顶</span>
              <span className="mobile-source-folder-count">{pinnedSources.length}</span>
            </div>
            {pinnedSources.map(renderSource)}
          </section>
        ) : null}

        {grouped.map(({ node, rows, total }) => (
          <section
            key={node.folder.id}
            className="mobile-source-group"
            style={{ paddingLeft: node.depth * 10 }}
          >
            <button
              type="button"
              className={cx(
                'mobile-source-folder',
                filter.type === 'folder' && filter.folderId === node.folder.id && 'is-active',
              )}
              onClick={() => openFolder(node.folder.id)}
            >
              <span>{node.folder.name}</span>
              <span className="mobile-source-folder-meta">
                <span className="mobile-source-folder-count">{total}</span>
                <Icon name="chevron-right" size={11} />
              </span>
            </button>
            {rows.map(renderSource)}
          </section>
        ))}

        {orphans.length > 0 ? (
          <section className="mobile-source-group">
            <div className="mobile-source-folder is-static">
              <span>未分组</span>
              <span className="mobile-source-folder-count">{orphans.length}</span>
            </div>
            {orphans.map(renderSource)}
          </section>
        ) : null}
      </div>
    </div>
  );
};
