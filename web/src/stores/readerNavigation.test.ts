import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/api/client';
import type { ItemPage, ItemSummary } from '@/api/types';
import { mockApi } from '@/api/mock/mockApi';
import { readerQueryKey, useReaderStore } from '@/stores/readerStore';

/**
 * 回归：返回上一级/前进后退时，不能因为重新挂载把列表清空重拉。
 * 这里不渲染组件，直接锁住 store 契约：
 *   1. 同一查询签名加载完成后，签名可被用于跳过重复请求；
 *   2. 用 keepExisting 刷新时旧列表保留，不闪骨架屏。
 */
describe('readerStore navigation guard', () => {
  beforeEach(async () => {
    window.sessionStorage.clear();
    await mockApi.signIn?.();
    useReaderStore.getState().reset();
  });

  it('exposes a stable query signature covering filter, query and read status', () => {
    const a = readerQueryKey({ type: 'inbox' }, '', 'all');
    const b = readerQueryKey({ type: 'inbox' }, '', 'all');
    const c = readerQueryKey({ type: 'inbox' }, 'hello', 'all');
    const d = readerQueryKey({ type: 'inbox' }, '', 'unread');
    const e = readerQueryKey({ type: 'source', sourceId: 3 }, '', 'all');
    expect(a).toBe(b);
    expect(a).not.toBe(c);
    expect(a).not.toBe(d);
    expect(a).not.toBe(e);
  });

  it('records the loaded signature after a successful first page, including empty results', async () => {
    const filter = { type: 'inbox' as const };
    useReaderStore.setState({ filter });
    vi.spyOn(api, 'getItems').mockResolvedValueOnce({ items: [], next_cursor: null } as ItemPage);
    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().loadedViewKey).toBe(readerQueryKey(filter, '', 'all'));
    vi.restoreAllMocks();
  });

  it('clears the loaded signature when the first page fails, so returning retries', async () => {
    useReaderStore.setState({ filter: { type: 'inbox' }, loadedViewKey: 'stale' });
    vi.spyOn(api, 'getItems').mockRejectedValueOnce(new Error('boom'));
    await useReaderStore.getState().loadItems(true);
    expect(useReaderStore.getState().loadedViewKey).toBeNull();
    expect(useReaderStore.getState().error).toBe('boom');
    vi.restoreAllMocks();
  });

  it('keeps existing rows during a same-view refresh and replaces them when data arrives', async () => {
    const existing = { id: 11, title: 'kept', read_at: null } as unknown as ItemSummary;
    useReaderStore.setState({ items: [existing], nextCursor: 'c1', loading: false, error: null });
    let resolvePage: ((value: ItemPage) => void) | undefined;
    vi.spyOn(api, 'getItems').mockImplementationOnce(
      () => new Promise((resolve) => { resolvePage = resolve; }),
    );
    const pending = useReaderStore.getState().loadItems(true, { keepExisting: true });
    // 刷新在途时旧行仍在，不会闪成骨架屏
    expect(useReaderStore.getState().items.map((item) => item.id)).toEqual([11]);
    resolvePage!({
      items: [{ id: 12, title: 'fresh', read_at: null } as unknown as ItemSummary],
      next_cursor: null,
    });
    await pending;
    expect(useReaderStore.getState().items.map((item) => item.id)).toEqual([12]);
    vi.restoreAllMocks();
  });
});
