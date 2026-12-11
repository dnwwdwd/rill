import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { NotesPage } from '@/pages/NotesPage';
import { api } from '@/api/client';
import { useReaderStore } from '@/stores/readerStore';
import { useSourcesStore } from '@/stores/sourcesStore';
import type { NoteEntry, Source } from '@/api/types';

const note: NoteEntry = {
  id: 7,
  item_id: 42,
  quote: '慢下来本身是不是一种功能？',
  note: '工具的速度提升，最后都被更多订阅填满了。',
  color: 'green',
  created_at: '2026-11-28T10:00:00Z',
  updated_at: '2026-11-28T10:00:00Z',
  item_title: '科技爱好者周刊（第 326 期）：慢下来',
  item_url: 'https://example.com/post',
  item_published_at: '2026-11-28T09:00:00Z',
  item_fetched_at: '2026-11-28T09:10:00Z',
  item_read_at: null,
  source_id: 2,
  source_name: '阮一峰的网络日志',
  source_kind: 'rss',
};

const LocationProbe = () => {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}</div>;
};

const renderPage = () => render(
  <MemoryRouter initialEntries={['/notes']}>
    <Routes>
      <Route path="/notes" element={<NotesPage />} />
      <Route path="/items/:itemId" element={<LocationProbe />} />
      <Route path="/" element={<LocationProbe />} />
    </Routes>
  </MemoryRouter>,
);

describe('NotesPage', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    useReaderStore.setState({
      stats: { total: 1, unread: 1, starred: 0, read: 0, hidden: 0, later: 0, notes: 1 },
    });
    useSourcesStore.setState({
      sources: [{ id: 2, name: '阮一峰的网络日志' } as unknown as Source],
      loaded: true,
    });
  });

  it('展示汇总笔记，点击后打开所属文章', async () => {
    vi.spyOn(api, 'listNotes').mockResolvedValue({ notes: [note], next_cursor: null });
    renderPage();

    await waitFor(() => {
      expect(screen.getByText('慢下来本身是不是一种功能？')).toBeTruthy();
    });
    const card = screen.getByRole('link', { name: /打开文章/ });
    expect(within(card).getByText('阮一峰的网络日志')).toBeTruthy();

    fireEvent.click(card);
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/items/42');
    });
  });

  it('按高亮颜色筛选会带颜色参数重新请求', async () => {
    const listNotes = vi.spyOn(api, 'listNotes').mockResolvedValue({ notes: [note], next_cursor: null });
    renderPage();
    await waitFor(() => expect(listNotes).toHaveBeenCalled());

    fireEvent.click(screen.getByRole('button', { name: '绿色' }));
    await waitFor(() => {
      expect(listNotes).toHaveBeenLastCalledWith(expect.objectContaining({ color: 'green' }));
    });
  });

  it('按订阅源筛选会带 source_id 重新请求', async () => {
    const listNotes = vi.spyOn(api, 'listNotes').mockResolvedValue({ notes: [note], next_cursor: null });
    renderPage();
    await waitFor(() => expect(listNotes).toHaveBeenCalled());

    fireEvent.change(screen.getByLabelText('按订阅源筛选'), { target: { value: '2' } });
    await waitFor(() => {
      expect(listNotes).toHaveBeenLastCalledWith(expect.objectContaining({ source_id: 2 }));
    });
  });

  it('没有笔记时给出进入正文的入口', async () => {
    vi.spyOn(api, 'listNotes').mockResolvedValue({ notes: [], next_cursor: null });
    renderPage();

    await waitFor(() => {
      expect(screen.getByText('还没有笔记')).toBeTruthy();
    });
    fireEvent.click(screen.getByRole('button', { name: '去阅读' }));
    await waitFor(() => {
      expect(screen.getByTestId('location').textContent).toBe('/');
    });
  });
});
