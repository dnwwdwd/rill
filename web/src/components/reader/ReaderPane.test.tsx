import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { mockApi } from '@/api/mock/mockApi';
import { ReaderPane } from '@/components/reader/ReaderPane';
import { FocusReader } from '@/components/reader/FocusReader';
import { useReaderStore } from '@/stores/readerStore';

describe('ReaderPane & FocusReader layout', () => {
  beforeEach(async () => {
    window.sessionStorage.clear();
    await mockApi.signIn?.();
    useReaderStore.getState().reset();
    await useReaderStore.getState().loadDetail(1);
  });

  it('keeps AI summary and notes out of article body in ReaderPane and opens them from toolbar', () => {
    const { container } = render(
      <MemoryRouter>
        <ReaderPane itemId={1} isMobile={false} onOpenFocus={vi.fn()} />
      </MemoryRouter>,
    );

    const shell = container.querySelector('article.article');
    expect(shell).not.toBeNull();
    expect(shell?.querySelector('.ai-summary')).toBeNull();
    expect(shell?.querySelector('.article-notes')).toBeNull();
    expect(screen.queryByRole('dialog', { name: 'AI 摘要' })).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog', { name: '笔记' })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'AI 摘要' }));
    const summaryDialog = screen.getByRole('dialog', { name: 'AI 摘要' });
    expect(summaryDialog.querySelector('.ai-summary')).not.toBeNull();

    fireEvent.click(screen.getByRole('button', { name: '笔记' }));
    expect(screen.queryByRole('dialog', { name: 'AI 摘要' })).not.toBeInTheDocument();
    const notesDialog = screen.getByRole('dialog', { name: '笔记' });
    expect(notesDialog.querySelector('.article-notes')).not.toBeNull();
  });

  it('keeps AI summary and notes out of FocusReader article body and opens them from toolbar', () => {
    const { container } = render(
      <MemoryRouter>
        <FocusReader itemId={1} onBack={vi.fn()} />
      </MemoryRouter>,
    );

    const shell = container.querySelector('article.focus-article');
    expect(shell).not.toBeNull();
    expect(shell?.querySelector('.ai-summary')).toBeNull();
    expect(shell?.querySelector('.article-notes')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: '笔记' }));
    expect(screen.getByRole('dialog', { name: '笔记' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'AI 摘要' }));
    expect(screen.queryByRole('dialog', { name: '笔记' })).not.toBeInTheDocument();
    expect(screen.getByRole('dialog', { name: 'AI 摘要' })).toBeInTheDocument();
  });
});
