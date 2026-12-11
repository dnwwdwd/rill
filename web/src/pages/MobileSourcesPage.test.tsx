import { describe, expect, it, beforeEach, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { MobileSourcesPage } from '@/pages/MobileSourcesPage';
import { useSourcesStore } from '@/stores/sourcesStore';
import { useReaderStore } from '@/stores/readerStore';
import { api } from '@/api/client';
import type { Folder, Source } from '@/api/types';

const folderA: Folder = { id: 11, name: '科技', parent_id: null, sort: 0, source_count: 2 };
const sourceA: Source = {
  id: 1,
  kind: 'rss',
  name: '源A',
  feed_url: 'https://example.com/a.xml',
  site_url: null,
  icon_url: null,
  note: null,
  folder_id: 11,
  enabled: true,
  refresh_seconds: 1800,
  etag: null,
  last_modified: null,
  fallback_url: null,
  initial_limit: 20,
  initial_fetched: true,
  last_fetch_at: null,
  last_status: 'ok',
  last_error: null,
  last_new_item_at: null,
  next_fetch_at: null,
  fail_count: 0,
  unread_count: 3,
  item_count: 5,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
} as unknown as Source;
const sourceB = { ...sourceA, id: 2, name: '源B', folder_id: null } as unknown as Source;

const LocationProbe = () => {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}</div>;
};

describe('MobileSourcesPage 分组标题点击', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    useSourcesStore.setState({
      sources: [sourceA, sourceB],
      folders: [folderA],
      loaded: true,
      loading: false,
    });
    useReaderStore.setState({ filter: { type: 'inbox' } });
  });

  it('点击分组 divider 设置 folder 筛选并跳回阅读页', async () => {
    vi.spyOn(api, 'getItems').mockResolvedValue({ items: [], next_cursor: null } as never);
    render(
      <MemoryRouter initialEntries={['/subscribe']}>
        <Routes>
          <Route path="/subscribe" element={<MobileSourcesPage />} />
          <Route path="*" element={<LocationProbe />} />
        </Routes>
      </MemoryRouter>,
    );
    const folderButton = screen.getByText('科技');
    fireEvent.click(folderButton);
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/');
    });
    expect(useReaderStore.getState().filter).toMatchObject({ type: 'folder', folderId: 11 });
  });

  it('父分组没有直接源但子分组有源时仍渲染，计数为子树源数', () => {
    const parent: Folder = { id: 21, name: '父分组', parent_id: null, sort: 0, source_count: 0 };
    const child: Folder = { id: 22, name: '子分组', parent_id: 21, sort: 0, source_count: 0 };
    const childSource = { ...sourceA, id: 3, name: '子源', folder_id: 22 } as unknown as Source;
    useSourcesStore.setState({ sources: [childSource], folders: [parent, child], loaded: true });
    render(
      <MemoryRouter initialEntries={['/subscribe']}>
        <MobileSourcesPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('父分组')).toBeInTheDocument();
    const parentSection = screen.getByText('父分组').closest('section');
    expect(parentSection?.querySelector('.mobile-source-folder-count')?.textContent).toBe('1');
    expect(screen.getByText('子分组')).toBeInTheDocument();
  });

  it('公众号源展示未读数而不是条目总数', () => {
    const wechatSource = {
      ...sourceA,
      id: 9,
      kind: 'wechat',
      name: '公众号源',
      folder_id: null,
      unread_count: 4,
      item_count: 61,
    } as unknown as Source;
    useSourcesStore.setState({ sources: [wechatSource], folders: [], loaded: true });
    render(
      <MemoryRouter initialEntries={['/subscribe']}>
        <MobileSourcesPage />
      </MemoryRouter>,
    );
    const row = screen.getByText('公众号源').closest('.mobile-source-row');
    expect(row?.querySelector('.mobile-source-count')?.textContent).toBe('4');
  });
});
