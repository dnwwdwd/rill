import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/api/client';
import { createSeedData } from '@/api/mock/seed';
import { useSourcesStore } from '@/stores/sourcesStore';

const seed = createSeedData();

describe('sourcesStore tree moves', () => {
  beforeEach(() => {
    useSourcesStore.setState({ folders: seed.folders, sources: seed.sources, loaded: true, health: {} });
  });

  afterEach(() => {
    useSourcesStore.getState().reset();
    vi.restoreAllMocks();
  });

  it('moves a source to a folder and updates local state', async () => {
    const source = seed.sources.find((entry) => entry.id === 8)!;
    const update = vi.spyOn(api, 'updateSource').mockResolvedValue({ ...source, folder_id: 1 });

    const ok = await useSourcesStore.getState().moveSource(8, 1);

    expect(ok).toBe(true);
    // REQ-057：排序 PATCH 带上分组内 sort 值。
    expect(update).toHaveBeenCalledWith(8, { folder_id: 1, sort: expect.any(Number) });
    expect(useSourcesStore.getState().sources.find((entry) => entry.id === 8)?.folder_id).toBe(1);
  });

  // 2026-12-17 用户反馈：拖拽后提示「顺序已更新」但显示顺序没变——
  // 本地数组必须按新 sort 重排（列表按数组顺序渲染）。
  it('re-sorts local sources array after a reorder', async () => {
    const mk = (id: number, sort: number, name: string) => ({
      id, kind: 'rss' as const, name, feed_url: `https://example.com/${id}.xml`, site_url: null,
      folder_id: 1, enabled: true, refresh_seconds: 1800, initial_limit: 20,
      fallback_url: null, last_fetch_at: null, last_new_item_at: null,
      next_fetch_at: '2026-12-17T00:00:00Z', last_status: null, last_error: null,
      fail_count: 0, item_count: 0, unread_count: 0, sort,
      icon_url: null, backfill_mode: 'window' as const,
    });
    const custom = [mk(11, 10, '甲'), mk(12, 20, '乙')];
    useSourcesStore.setState({ folders: seed.folders, sources: custom, loaded: true, health: {} });

    const update = vi.spyOn(api, 'updateSource').mockImplementation(async (id, patch) => {
      const target = custom.find((entry) => entry.id === id)!;
      return { ...target, ...patch } as typeof target;
    });

    const ok = await useSourcesStore.getState().moveSource(12, 1, 11);

    expect(ok).toBe(true);
    expect(update).toHaveBeenCalledWith(12, { folder_id: 1, sort: 10 });
    expect(update).toHaveBeenCalledWith(11, { sort: 20 });
    const ids = useSourcesStore.getState().sources.map((entry) => entry.id);
    expect(ids).toEqual([12, 11]);
  });

  it('reorders and re-parents folders with sequential sort values', async () => {
    const update = vi.spyOn(api, 'updateFolder').mockImplementation(async (id, name, parentId) => ({
      id,
      name,
      parent_id: parentId ?? null,
      sort: 0,
      source_count: 0,
    }));
    vi.spyOn(api, 'getFolders').mockResolvedValue(seed.folders);
    vi.spyOn(api, 'getSources').mockResolvedValue(seed.sources);

    const ok = await useSourcesStore.getState().moveFolder(3, null, 1);

    expect(ok).toBe(true);
    expect(update).toHaveBeenCalledWith(3, '资讯', null, 10);
    expect(update).toHaveBeenCalledWith(1, '技术', null, 20);
  });

  it('batch moves folders under a target parent', async () => {
    const update = vi.spyOn(api, 'updateFolder').mockImplementation(async (id, name, parentId) => ({
      id,
      name,
      parent_id: parentId ?? null,
      sort: 0,
      source_count: 0,
    }));
    vi.spyOn(api, 'getFolders').mockResolvedValue(seed.folders);
    vi.spyOn(api, 'getSources').mockResolvedValue(seed.sources);

    const ok = await useSourcesStore.getState().batchMoveFolders([2, 3], 1);

    expect(ok).toBe(true);
    expect(update).toHaveBeenCalledWith(2, '设计', 1, expect.any(Number));
    expect(update).toHaveBeenCalledWith(3, '资讯', 1, expect.any(Number));
  });

  it('rejects moving a folder under its own descendant', async () => {
    useSourcesStore.setState({
      folders: [
        ...seed.folders,
        { id: 20, name: '子分组', sort: 1, parent_id: 1, source_count: 0 },
      ],
    });
    const update = vi.spyOn(api, 'updateFolder');

    const ok = await useSourcesStore.getState().moveFolder(1, 20, null);

    expect(ok).toBe(false);
    expect(update).not.toHaveBeenCalled();
  });
});
