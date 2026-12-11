import { useState } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { NotesPanel } from '@/components/reader/NotesPanel';
import { useReaderStore } from '@/stores/readerStore';
import type { ItemNote } from '@/api/types';

const note: ItemNote = {
  id: 7,
  item_id: 1,
  quote: '已保存的摘录',
  note: '旧笔记',
  color: 'yellow',
  created_at: '2026-11-28T10:00:00Z',
  updated_at: '2026-11-28T10:00:00Z',
};

const ControlledPanel = ({
  getQuote,
  getSelectedText,
  initialOpen,
  notes = [],
}: {
  getQuote: () => string;
  getSelectedText: () => string;
  initialOpen: boolean;
  notes?: ItemNote[];
}) => {
  const [open, setOpen] = useState(initialOpen);
  return (
    <NotesPanel
      open={open}
      onClose={() => setOpen(false)}
      itemId={1}
      notes={notes}
      getQuote={getQuote}
      getSelectedText={getSelectedText}
    />
  );
};

describe('NotesPanel 摘录回填', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    useReaderStore.setState({ details: {} });
  });

  it('顶栏铅笔直接打开编辑器时回填最近一次正文选区', async () => {
    render(
      <ControlledPanel
        getQuote={() => '最近一次选中的正文'}
        getSelectedText={() => ''}
        initialOpen
      />,
    );

    await waitFor(() => {
      expect(screen.getByLabelText('摘录')).toHaveValue('最近一次选中的正文');
    });
  });

  it('编辑器打开后继续选中正文会实时更新摘录', async () => {
    let selected = '';
    render(
      <ControlledPanel
        getQuote={() => selected}
        getSelectedText={() => selected}
        initialOpen
      />,
    );

    selected = '第二次选中的句子';
    act(() => {
      document.dispatchEvent(new Event('selectionchange'));
    });

    await waitFor(() => {
      expect(screen.getByLabelText('摘录')).toHaveValue('第二次选中的句子');
    });
  });

  it('有历史笔记时先显示列表，点击添加笔记回填当前选区', () => {
    let selected = '';
    render(
      <ControlledPanel
        notes={[note]}
        getQuote={() => selected}
        getSelectedText={() => selected}
        initialOpen
      />,
    );

    expect(screen.getByText('已保存的摘录')).toBeInTheDocument();
    expect(screen.queryByLabelText('摘录')).toBeNull();
    selected = '当前选区';
    fireEvent.click(screen.getByRole('button', { name: '添加笔记' }));
    expect(screen.getByLabelText('摘录')).toHaveValue('当前选区');
  });
});
