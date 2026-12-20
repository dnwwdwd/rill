import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import type { ItemSummary, Source } from '@/api/types';
import { createSeedData } from '@/api/mock/seed';
import { ArticleRow } from '@/components/reader/ArticleRow';
import { truncateTitle } from '@/utils/readerLabels';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';

const seed = createSeedData();

const summary = (overrides: Partial<ItemSummary>): ItemSummary => ({
  id: 1,
  source_id: 1,
  source: { id: 1, name: '@alice', kind: 'x' },
  title: '这是一条超过十五个字的长标题用来测试截断行为',
  url: 'https://x.com/alice/status/1',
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

describe('ArticleRow REQ-060 title truncate', () => {
  it('truncates long titles to 15 runes with ellipsis', () => {
    expect(truncateTitle('一二三四五六七八九十一二三四五六七八九十一')).toBe('一二三四五六七八九十一二三四五…');
    expect(truncateTitle('一二三四五六七八九十一二三四五六七八九十一')).toHaveLength(16);
  });

  it('keeps short titles intact', () => {
    expect(truncateTitle('短标题')).toBe('短标题');
  });

  it('renders a plain-style link to the original article and a video poster cover', () => {
    useSourcesStore.setState({ sources: seed.sources as Source[], loaded: true });
    useSettingsStore.setState({ settings: { ...useSettingsStore.getState().settings, reader: { ...useSettingsStore.getState().settings.reader, x_nickname: false } } });
    render(
      <ArticleRow
        item={summary({
          cover_url: null,
          video_poster: 'https://video.twimg.com/poster.jpg',
          repost_author: 'bob',
        })}
        selected={false}
        onSelect={() => {}}
        onOpenFocus={() => {}}
      />,
    );
    // REQ-060 修订：标题不再渲染外链，截断后的标题就是整行按钮的一部分
    //（点击打开应用内正文）。
    expect(screen.queryByRole('link')).toBeNull();
    expect(document.querySelector('.item-title')?.textContent).toBe('这是一条超过十五个字的长标题用…');
    // 纯视频帖：video_poster 作封面，并叠加播放 icon。
    const cover = document.querySelector('.item-cover.is-video img') as HTMLImageElement | null;
    expect(cover?.getAttribute('src')).toBe('https://video.twimg.com/poster.jpg');
    expect(document.querySelector('.item-cover-play')).not.toBeNull();
  });
});
