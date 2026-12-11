import { describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { AiSummaryDock } from '@/components/reader/AiSummaryDock';

const summary = {
  style: 'bullets' as const,
  points: ['第一条要点', '第二条要点'],
  model: 'test-model',
  generated_at: '2026-11-30T00:00:00Z',
};

describe('AiSummaryDock', () => {
  it('点击右下角图标后在弹窗中展示摘要', () => {
    render(<AiSummaryDock summary={summary} onGenerate={vi.fn()} />);

    expect(screen.queryByText('第一条要点')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'AI 摘要' }));

    expect(screen.getByRole('dialog', { name: 'AI 摘要' })).toBeInTheDocument();
    expect(screen.getByText('第一条要点')).toBeInTheDocument();
    expect(screen.getByText('第二条要点')).toBeInTheDocument();
  });

  it('没有摘要时在弹窗内提供生成入口', () => {
    const onGenerate = vi.fn();
    render(<AiSummaryDock onGenerate={onGenerate} />);

    fireEvent.click(screen.getByRole('button', { name: 'AI 摘要' }));
    fireEvent.click(screen.getByRole('button', { name: '生成摘要' }));

    expect(onGenerate).toHaveBeenCalledTimes(1);
  });
});
