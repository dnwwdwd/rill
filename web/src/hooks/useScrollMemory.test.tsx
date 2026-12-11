import { describe, expect, it } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { loadPageScroll, savePageScroll, useScrollMemory } from '@/hooks/useScrollMemory';

const ScrollBox = ({ storageKey, ready }: { storageKey: string; ready: boolean }) => {
  const ref = useScrollMemory<HTMLDivElement>(storageKey, { ready });
  return <div data-testid="scroll-box" ref={ref} />;
};

describe('useScrollMemory', () => {
  it('保存并读取页面滚动位置', () => {
    savePageScroll('notes', 128);
    expect(loadPageScroll('notes')).toBe(128);
    savePageScroll('notes', 0);
    expect(loadPageScroll('notes')).toBe(0);
  });

  it('数据就绪后恢复到保存的位置', async () => {
    savePageScroll('notes', 120);
    const { getByTestId, rerender } = render(<ScrollBox storageKey="notes" ready={false} />);
    const box = getByTestId('scroll-box');
    Object.defineProperty(box, 'scrollHeight', { configurable: true, value: 600 });
    Object.defineProperty(box, 'clientHeight', { configurable: true, value: 200 });

    rerender(<ScrollBox storageKey="notes" ready />);

    await waitFor(() => expect(box.scrollTop).toBe(120));
  });
});
