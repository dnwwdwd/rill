import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import type { ItemSummary, Source } from '@/api/types';
import { createSeedData } from '@/api/mock/seed';
import { ArticleList } from '@/components/reader/ArticleList';
import { useReaderStore } from '@/stores/readerStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import { loadViewPosition, saveViewPosition } from '@/utils/readerPersistence';

const seed = createSeedData();

const summary = (overrides: Partial<ItemSummary>): ItemSummary => ({
  id: 1,
  source_id: 1,
  source: { id: 1, name: '少数派', kind: 'rss' },
  title: '标题',
  url: 'https://example.com/post',
  author: null,
  published_at: '2026-11-12T00:00:00Z',
  published_estimated: false,
  excerpt: '摘要',
  cover_url: null,
  read_at: null,
  starred_at: null,
  later_at: null,
  fetched_at: '2026-11-12T00:00:00Z',
  ...overrides,
});

const setup = (items: ItemSummary[]) => {
  useSourcesStore.setState({ sources: seed.sources as Source[], folders: seed.folders, loaded: true });
  act(() => {
    useReaderStore.setState({
      items,
      stats: { total: items.length, unread: items.length, starred: 0, read: 0, hidden: 0, later: 0, notes: 0 },
      loading: false,
      error: null,
      nextCursor: null,
    });
  });
};

afterEach(() => {
  useReaderStore.getState().reset();
  useSourcesStore.getState().reset();
  vi.restoreAllMocks();
});

describe('ArticleList', () => {
  it('merges cross-source duplicates and shows the extra source count', () => {
    setup([
      summary({ id: 1, title: '同一条新闻', url: 'https://example.com/story?utm_source=a' }),
      summary({ id: 2, source_id: 2, source: { id: 2, name: '另一家', kind: 'rss' }, title: '同一条新闻', url: 'https://example.com/story' }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getByText('+1 源')).toBeInTheDocument();
    expect(screen.getAllByText('同一条新闻')).toHaveLength(1);
  });

  it('merges same-source duplicate links and keeps the unread one', () => {
    setup([
      summary({
        id: 1,
        title: '重复链接的旧读条目',
        url: 'https://example.com/post?utm_source=feed&ref=home',
        read_at: '2026-11-13T00:00:00Z',
      }),
      summary({
        id: 2,
        title: '重复链接的新未读条目',
        url: 'https://example.com/post/',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    // 同源规范化 URL 相同：只显示一条，并优先保留未读条目。
    expect(screen.queryByText('重复链接的旧读条目')).not.toBeInTheDocument();
    expect(screen.getAllByText('重复链接的新未读条目')).toHaveLength(1);
  });

  it('merges long-form wechat article links that differ only in tracking params', () => {    setup([
      summary({
        id: 1,
        title: '公众号文章',
        url: 'https://mp.weixin.qq.com/s?__biz=MzA5&mid=2650001&idx=1&sn=abc&chksm=xyz&scene=21#wechat_redirect',
      }),
      summary({
        id: 2,
        source_id: 2,
        source: { id: 2, name: '另一个订阅', kind: 'wechat' },
        title: '公众号文章',
        url: 'https://mp.weixin.qq.com/s?__biz=MzA5&mid=2650001&idx=1',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getAllByText('公众号文章')).toHaveLength(1);
    expect(screen.getByText('+1 源')).toBeInTheDocument();
  });

  // REQ-039 修订（2026-12-16）：跨渠道同文合并。公众号与 X 的 URL 必然
  // 不同，此前标题键只在 URL 解析失败时才参与比较，跨渠道同文永远不合并且
  // X 标题还带展开的完整链接。现在 URL/标题双键并行登记。
  it('merges the same story across wechat and x by title even with different urls', () => {
    setup([
      summary({
        id: 1,
        source: { id: 1, name: '卡兹克的公众号', kind: 'wechat' },
        title: '聊聊为何我如此喜欢GPT-6.3 Astra',
        url: 'https://mp.weixin.qq.com/s?__biz=MzA5&mid=2650001&idx=1',
        published_at: '2026-12-15T04:00:00Z',
      }),
      summary({
        id: 2,
        source_id: 2,
        source: { id: 2, name: 'Khazix0918', kind: 'x' },
        title: '聊聊为何我如此喜欢GPT-6.3 Astra。 https://x.com/i/article/2132687416939204944',
        url: 'https://x.com/Khazix0918/status/2132687416939204944',
        published_at: '2026-12-15T04:01:18Z',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    // REQ-060：列表标题只显示前 15 字，匹配截断后的文本。
    expect(screen.getAllByText(/聊聊为何我如此喜欢GPT-6/)).toHaveLength(1);
    expect(screen.getByText('+1 源')).toBeInTheDocument();
  });

  it('does not merge same-title cross-source items published more than 7 days apart', () => {
    setup([
      summary({
        id: 1,
        title: '同题新闻的第一篇',
        url: 'https://a.example.com/story',
        published_at: '2026-12-01T00:00:00Z',
      }),
      summary({
        id: 2,
        source_id: 2,
        source: { id: 2, name: '另一家', kind: 'rss' },
        title: '同题新闻的第一篇',
        url: 'https://b.example.com/story',
        published_at: '2026-12-16T00:00:00Z',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getAllByText('同题新闻的第一篇')).toHaveLength(2);
    expect(screen.queryByText('+1 源')).not.toBeInTheDocument();
  });

  it('does not merge same-source items that only share a title', () => {
    setup([
      summary({
        id: 1,
        title: '每日早报 第 100 期',
        url: 'https://example.com/daily/100',
        published_at: '2026-12-15T00:00:00Z',
      }),
      summary({
        id: 2,
        title: '每日早报 第 100 期（更新）',
        url: 'https://example.com/daily/100-b',
        published_at: '2026-12-16T00:00:00Z',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getAllByText(/每日早报 第 100 期/)).toHaveLength(2);
    expect(screen.queryByText('+1 源')).not.toBeInTheDocument();
  });

  it('enables mark-all when the source still has unread items outside the loaded page', () => {
    const sources = seed.sources.map((source) => (
      source.id === 1 ? { ...source, unread_count: 12 } : source
    ));
    useSourcesStore.setState({ sources: sources as Source[], folders: seed.folders, loaded: true });
    act(() => {
      useReaderStore.setState({
        filter: { type: 'source', sourceId: 1 },
        items: [summary({ id: 1, title: '已读条目', read_at: '2026-11-13T00:00:00Z' })],
        loading: false,
        error: null,
        nextCursor: null,
      });
    });
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    // 当前页 12 条都已读，但源仍有未读：按钮应保持可用。
    expect(screen.getByRole('button', { name: '全部标为已读' })).toBeEnabled();
  });

  it('enables mark-all in inbox when global unread is outside the loaded page, disables when none remain', () => {
    act(() => {
      useReaderStore.setState({
        filter: { type: 'inbox' },
        items: [summary({ id: 1, title: '已读条目', read_at: '2026-11-13T00:00:00Z' })],
        stats: { total: 30, unread: 18, starred: 0, read: 12, hidden: 0, later: 0, notes: 0 },
        loading: false,
        error: null,
        nextCursor: null,
      });
    });
    const { unmount } = render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );
    expect(screen.getByRole('button', { name: '全部标为已读' })).toBeEnabled();
    unmount();

    act(() => {
      useReaderStore.setState({
        stats: { total: 12, unread: 0, starred: 0, read: 12, hidden: 0, later: 0, notes: 0 },
      });
    });
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );
    expect(screen.getByRole('button', { name: '全部标为已读' })).toBeDisabled();
  });

  it('labels an X repost with its original author', () => {
    setup([
      summary({
        id: 1,
        source: { id: 1, name: 'Duskzhen', kind: 'x' },
        title: '休息了几个月，我准备重返职场了。',
        repost_author: 'yang_mingshan',
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getByText('转推自 @yang_mingshan')).toBeInTheDocument();
  });

  it('labels an X article with the 长文 tag', () => {
    setup([
      summary({
        id: 1,
        source: { id: 1, name: 'Duskzhen', kind: 'x' },
        title: '年轻人如何跳出“高认知低收入”陷阱',
        x_article: true,
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getByText('长文')).toBeInTheDocument();
  });

  it('labels an X quote with the 引用 tag', () => {
    setup([
      summary({
        id: 1,
        source: { id: 1, name: 'Duskzhen', kind: 'x' },
        title: '我的评论',
        x_quote: true,
      }),
    ]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    expect(screen.getByText('引用')).toBeInTheDocument();
  });

  it('supports multi-select and batch actions', () => {
    setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
    render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: '多选条目' }));
    fireEvent.click(screen.getByText('第一篇'));
    expect(screen.getByText('已选 1')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '已读' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '隐藏' })).toBeInTheDocument();
  });

  describe('scroll position persistence', () => {
    const layoutScroller = (container: HTMLElement) => {
      const scroller = container.querySelector('.list-scroll') as HTMLElement;
      Object.defineProperty(scroller, 'scrollHeight', { configurable: true, value: 4000 });
      Object.defineProperty(scroller, 'clientHeight', { configurable: true, value: 600 });
      return scroller;
    };

    const renderList = () => render(
      <ArticleList
        selectedId={null}
        onSelect={vi.fn()}
        onOpenFocus={vi.fn()}
        searchOpen={false}
        onToggleSearch={vi.fn()}
      />,
    );

    afterEach(() => {
      vi.useRealTimers();
    });

    it('saves mid-list scrolling, not only near the bottom', () => {
      vi.useFakeTimers();
      setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
      const { container } = renderList();
      const scroller = layoutScroller(container);

      scroller.scrollTop = 900;
      fireEvent.scroll(scroller);
      act(() => {
        vi.advanceTimersByTime(500);
      });

      expect(loadViewPosition('inbox')).toMatchObject({ offset: 900 });
    });

    it('flushes the pending position when the list unmounts', () => {
      vi.useFakeTimers();
      setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
      const { container, unmount } = renderList();
      const scroller = layoutScroller(container);

      scroller.scrollTop = 1500;
      fireEvent.scroll(scroller);
      // 防抖 400ms 还没到就离开（例如点开源诊断）也要保存
      unmount();

      expect(loadViewPosition('inbox')).toMatchObject({ offset: 1500 });
    });

    it('does not let search-result scrolling overwrite the view position', () => {
      vi.useFakeTimers();
      setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
      act(() => {
        useReaderStore.setState({ query: '第一篇' });
      });
      const { container, unmount } = renderList();
      const scroller = layoutScroller(container);

      scroller.scrollTop = 800;
      fireEvent.scroll(scroller);
      act(() => {
        vi.advanceTimersByTime(500);
      });
      expect(loadViewPosition('inbox')).toBeNull();

      unmount();
      expect(loadViewPosition('inbox')).toBeNull();
    });

    it('restores the saved position after a remount', async () => {
      vi.useFakeTimers();
      setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
      saveViewPosition('inbox', { offset: 640, anchor: null, anchorDelta: 0, atBottom: false, ts: 1 });
      const originalScrollTo = Element.prototype.scrollTo;
      const scrollHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollHeight');
      const clientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientHeight');
      Object.defineProperty(HTMLElement.prototype, 'scrollHeight', { configurable: true, get: () => 4000 });
      Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get: () => 600 });
      Element.prototype.scrollTo = function scrollTo(this: HTMLElement, options?: ScrollToOptions | number) {
        this.scrollTop = typeof options === 'number' ? options : Number(options?.top ?? 0);
      } as typeof Element.prototype.scrollTo;

      try {
        const { container } = renderList();
        const scroller = container.querySelector('.list-scroll') as HTMLElement;
        await act(async () => {
          await vi.advanceTimersByTimeAsync(500);
        });
        expect(scroller.scrollTop).toBe(640);
      } finally {
        Element.prototype.scrollTo = originalScrollTo;
        if (scrollHeight) Object.defineProperty(HTMLElement.prototype, 'scrollHeight', scrollHeight);
        if (clientHeight) Object.defineProperty(HTMLElement.prototype, 'clientHeight', clientHeight);
      }
    });

    it('keeps restoring while silently loading more pages after refresh', async () => {
      vi.useFakeTimers();
      setup([summary({ id: 1, title: '第一篇' }), summary({ id: 2, title: '第二篇' })]);
      act(() => {
        useReaderStore.setState({ nextCursor: 'cursor-1' });
      });
      // 刷新后只加载首屏：保存位置在更后面的分页里，需要静默补页才能恢复。
      saveViewPosition('inbox', { offset: 900, anchor: null, anchorDelta: 0, atBottom: false, ts: 1 });
      const originalLoadItems = useReaderStore.getState().loadItems;
      const loadItems = vi.fn(async () => {
        useReaderStore.setState((state) => ({
          items: [...state.items, summary({ id: 3, title: '第三篇' })],
          nextCursor: null,
        }));
      });
      useReaderStore.setState({ loadItems });
      const originalScrollTo = Element.prototype.scrollTo;
      const scrollHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'scrollHeight');
      const clientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'clientHeight');
      // 首屏只有两条时内容高度不足，保存的 900px 需要静默补页后才可达。
      Object.defineProperty(HTMLElement.prototype, 'scrollHeight', {
        configurable: true,
        get: () => (useReaderStore.getState().items.length >= 3 ? 4000 : 700),
      });
      Object.defineProperty(HTMLElement.prototype, 'clientHeight', { configurable: true, get: () => 600 });
      Element.prototype.scrollTo = function scrollTo(this: HTMLElement, options?: ScrollToOptions | number) {
        this.scrollTop = typeof options === 'number' ? options : Number(options?.top ?? 0);
      } as typeof Element.prototype.scrollTo;

      try {
        const { container } = renderList();
        const scroller = container.querySelector('.list-scroll') as HTMLElement;
        await act(async () => {
          await vi.advanceTimersByTimeAsync(800);
        });
        expect(loadItems).toHaveBeenCalledWith(false, { silent: true });
        expect(scroller.scrollTop).toBe(900);
      } finally {
        useReaderStore.setState({ loadItems: originalLoadItems });
        Element.prototype.scrollTo = originalScrollTo;
        if (scrollHeight) Object.defineProperty(HTMLElement.prototype, 'scrollHeight', scrollHeight);
        if (clientHeight) Object.defineProperty(HTMLElement.prototype, 'clientHeight', clientHeight);
      }
    });
  });
});
