import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { ReadingSettings } from '@/components/settings/ReadingSettings';
import { DEFAULT_SETTINGS } from '@/stores/defaults';
import { useSettingsStore } from '@/stores/settingsStore';

const updateSpy = vi.fn();

beforeEach(() => {
  updateSpy.mockClear();
  useSettingsStore.setState({
    settings: { ...DEFAULT_SETTINGS },
    update: updateSpy,
    saving: false,
    error: null,
  });
});

describe('ReadingSettings', () => {
  // REQ-056：侧栏「视图」区域默认开启，可在设置中隐藏；宽度滑块直接更新 rail_width。
  it('shows the views visibility switch defaulting to on and patches views_visible', () => {
    render(<ReadingSettings />);

    const toggle = screen.getByRole('switch', { name: '显示视图区域' });
    expect(toggle).toBeChecked();

    fireEvent.click(toggle);

    expect(updateSpy).toHaveBeenCalledWith({ reader: { views_visible: false } });
  });

  // REQ-059：X 昵称开关默认关闭，切换后 patch reader.x_nickname。
  it('shows the X nickname switch defaulting to off and patches x_nickname', () => {
    render(<ReadingSettings />);

    const toggle = screen.getByRole('switch', { name: 'X 显示昵称' });
    expect(toggle).not.toBeChecked();

    fireEvent.click(toggle);

    expect(updateSpy).toHaveBeenCalledWith({ reader: { x_nickname: true } });
  });

  it('updates rail width from the sidebar width slider', () => {
    render(<ReadingSettings />);

    const slider = screen.getByRole('slider', { name: '侧栏宽度' }) as HTMLInputElement;
    expect(slider.value).toBe(String(DEFAULT_SETTINGS.reader.rail_width));

    fireEvent.change(slider, { target: { value: '260' } });

    expect(updateSpy).toHaveBeenCalledWith({ reader: { rail_width: 260 } });
  });
});
