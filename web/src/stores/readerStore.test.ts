import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/api/client';
import type { ItemPage, ItemSummary } from '@/api/types';
import { mockApi } from '@/api/mock/mockApi';
import { hasFilterChangedSincePageLoad, useReaderStore } from '@/stores/readerStore';
import { loadLastItemId, loadReaderFilter } from '@/utils/readerPersistence';

describe('readerStore list filters', () => {
  beforeEach(async () => {
    window.sessionStorage.clear();
    await mockApi.signIn?.();
    useReaderStore.getState().reset();
  });

  it('records filter intent so the last-article restore can skip it', () => {
    useReaderStore.getState().setFilter({ type: 'starred' });
    expect(hasFilterChangedSincePageLoad()).toBe(true);
  });

  it('clears the stale list immediately when the view switches', async () => {
    const stale = { id: 999, title: 'old view item', read_at: null } as never;
    useReaderStore.setState({ items: [stale], nextCursor: null, loading: false });
    let resolvePage: ((value: ItemPage) => void) | undefined;
    vi.spyOn(api, 'getItems').mockImplementationOnce(
      () => new Promise((resolve) => { resolvePage = resolve; }),
    );
    const pending = useReaderStore.getState().loadItems(true);
    // 切换视图的瞬间旧列表已被清空（不再挂上一个源的条目）
    expect(useReaderStore.getState().items).toEqual([]);
    expect(useReaderStore.getState().loading).toBe(true);
    resolvePage!({ items: [{ id: 1, title: 'new view item', read_at: null } as unknown as ItemSummary], next_cursor: null });
    await pending;
    expect(useReaderStore.getState().items[0].title).toBe('new view item');
    vi.restoreAllMocks();
  });

  it('does not cancel the in-flight first page when a scroll loadMore fires on the empty list', async () => {
    let resolvePage: ((value: ItemPage) => void) | undefined;
    vi.spyOn(api, 'getItems').mockImplementationOnce(
      () => new Promise((resolve) => { resolvePage = resolve; }),
    );
    const pending = useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().items).toEqual([]);
    // 列表清空导致容器塌缩并触发 scroll → loadMore：必须是无害的空操作
    await useReaderStore.getState().loadMore();
    await useReaderStore.getState().loadItems(false, { silent: true });
    resolvePage!({ items: [{ id: 7, title: 'first page survives', read_at: null } as unknown as ItemSummary], next_cursor: 'c1' });
    await pending;
    expect(useReaderStore.getState().items.map((item) => item.title)).toEqual(['first page survives']);
    expect(useReaderStore.getState().loading).toBe(false);
    vi.restoreAllMocks();
  });

  it('silent page load appends without the skeleton flag', async () => {
    const existing = { id: 1, title: 'first page', read_at: null } as never;
    useReaderStore.setState({ items: [existing], nextCursor: 'cursor-1', loadingMore: false });
    vi.spyOn(api, 'getItems').mockResolvedValueOnce({
      items: [{ id: 2, title: 'second page', read_at: null }],
      next_cursor: null,
    } as never);
    await useReaderStore.getState().loadItems(false, { silent: true });
    expect(useReaderStore.getState().loadingMore).toBe(false);
    expect(useReaderStore.getState().items.map((item) => item.title)).toEqual(['first page', 'second page']);
    vi.restoreAllMocks();
  });

  it('persists the selected source and last opened article across reloads', async () => {
    useReaderStore.getState().setFilter({ type: 'source', sourceId: 27 });
    useReaderStore.getState().setReadFilter('unread');
    expect(loadReaderFilter()).toEqual({ type: 'source', sourceId: 27 });

    await useReaderStore.getState().loadDetail(1);
    expect(loadLastItemId()).toBe(1);

    useReaderStore.getState().reset();
    expect(loadReaderFilter()).toEqual({ type: 'inbox' });
    expect(loadLastItemId()).toBeNull();
  });

  it('sorts by published time and filters read status through the list query', async () => {
    await useReaderStore.getState().loadItems(true);
    const allItems = useReaderStore.getState().items;
    expect(allItems.length).toBeGreaterThan(0);
    const published = allItems.map((item) => item.published_at ?? item.fetched_at);
    expect(published).toEqual([...published].sort().reverse());

    useReaderStore.getState().setReadFilter('unread');
    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().items.length).toBeGreaterThan(0);
    expect(useReaderStore.getState().items.every((item) => item.read_at === null)).toBe(true);

    useReaderStore.getState().setReadFilter('read');
    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().items.length).toBeGreaterThan(0);
    expect(useReaderStore.getState().items.every((item) => item.read_at !== null)).toBe(true);
  });

  it('filters items by notes and keeps stats.notes synced when notes change', async () => {
    await useReaderStore.getState().loadStats();
    const initialNotesCount = useReaderStore.getState().stats.notes;
    expect(initialNotesCount).toBeGreaterThan(0);

    useReaderStore.getState().setFilter({ type: 'notes' });
    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().items.map((item) => item.id)).toContain(1);

    await useReaderStore.getState().loadDetail(2);
    const created = await useReaderStore.getState().createNote(2, { quote: '', note: '新阅读笔记' });
    expect(created).not.toBeNull();
    expect(useReaderStore.getState().stats.notes).toBe(initialNotesCount + 1);

    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().items.map((item) => item.id)).toContain(2);

    await useReaderStore.getState().deleteNote(2, created!.id);
    expect(useReaderStore.getState().stats.notes).toBe(initialNotesCount);
  });

  it('keeps the current list visible while a same-view refresh is in flight', async () => {
    // 返回上一级/刷新时保留旧列表：不能先清空成骨架屏，否则会闪白。
    const existing = { id: 1, title: 'still here', read_at: null } as never;
    useReaderStore.setState({ items: [existing], nextCursor: 'c1', loading: false, error: null });
    let resolvePage: ((value: ItemPage) => void) | undefined;
    vi.spyOn(api, 'getItems').mockImplementationOnce(
      () => new Promise((resolve) => { resolvePage = resolve; }),
    );
    const pending = useReaderStore.getState().loadItems(true, { keepExisting: true });
    expect(useReaderStore.getState().items.map((item) => item.id)).toEqual([1]);
    expect(useReaderStore.getState().loading).toBe(true);
    resolvePage!({ items: [{ id: 2, title: 'fresh', read_at: null } as unknown as ItemSummary], next_cursor: null });
    await pending;
    expect(useReaderStore.getState().items.map((item) => item.id)).toEqual([2]);
    vi.restoreAllMocks();
  });
});
