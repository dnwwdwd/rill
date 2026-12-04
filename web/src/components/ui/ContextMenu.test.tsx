import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { ContextMenu, isPointInTriangle, type ContextMenuItem } from '@/components/ui/ContextMenu';

afterEach(() => {
  vi.useRealTimers();
});

describe('ContextMenu', () => {
  it('checks safe triangle containment accurately', () => {
    const anchor = { x: 100, y: 100 };
    const topEdge = { x: 220, y: 60 };
    const bottomEdge = { x: 220, y: 200 };

    expect(isPointInTriangle({ x: 160, y: 120 }, anchor, topEdge, bottomEdge)).toBe(true);
    expect(isPointInTriangle({ x: 160, y: 20 }, anchor, topEdge, bottomEdge)).toBe(false);
    expect(isPointInTriangle({ x: 160, y: 230 }, anchor, topEdge, bottomEdge)).toBe(false);
  });

  it('uses open delay, close delay, and safe triangle for desktop submenus', () => {
    vi.useFakeTimers();
    const onSubSelect = vi.fn();
    const items: ContextMenuItem[] = [
      { id: 'open', label: '打开', onSelect: vi.fn() },
      {
        id: 'move',
        label: '移动到分组…',
        submenuTitle: '移动到分组',
        children: [
          { id: 'f1', label: '技术', onSelect: onSubSelect },
          { id: 'f2', label: '设计', onSelect: vi.fn() },
        ],
      },
      { id: 'delete', label: '删除', onSelect: vi.fn() },
    ];

    render(<ContextMenu x={40} y={40} items={items} label="菜单" onClose={vi.fn()} />);

    const moveItem = screen.getByRole('menuitem', { name: '移动到分组…' });
    const deleteItem = screen.getByRole('menuitem', { name: '删除' });

    // 悬停父菜单项时遵守开启延时（150ms），不会瞬时闪出
    fireEvent.mouseEnter(moveItem, { clientX: 80, clientY: 80 });
    expect(screen.queryByRole('menuitem', { name: '技术' })).not.toBeInTheDocument();

    act(() => {
      vi.advanceTimersByTime(160);
    });
    expect(screen.getByRole('menuitem', { name: '技术' })).toBeInTheDocument();

    // 模拟子菜单几何区域以校验安全三角区 + 关闭延时
    const submenu = screen.getByRole('menu', { name: '移动到分组' });
    vi.spyOn(submenu, 'getBoundingClientRect').mockReturnValue({
      left: 240,
      right: 420,
      top: 40,
      bottom: 220,
      width: 180,
      height: 180,
      x: 240,
      y: 40,
      toJSON: () => ({}),
    });

    // 鼠标沿对角线经过「删除」项，但位于 (80,80) -> (240,40) / (240,220) 三角区内
    fireEvent.mouseEnter(deleteItem, { clientX: 160, y: 110, clientY: 110 });
    act(() => {
      vi.advanceTimersByTime(100);
    });
    // 关闭延时内仍保持子菜单打开
    expect(screen.getByRole('menuitem', { name: '技术' })).toBeInTheDocument();

    // 鼠标停留超过关闭延时（240ms）后才收起子菜单
    act(() => {
      vi.advanceTimersByTime(160);
    });
    expect(screen.queryByRole('menuitem', { name: '技术' })).not.toBeInTheDocument();
  });
});
