import { afterEach, describe, expect, it, vi } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { Source } from '@/api/types';
import { createSeedData } from '@/api/mock/seed';
import { mockApi } from '@/api/mock/mockApi';
import { EditSourceDialog } from '@/components/sources/EditSourceDialog';
import { useSettingsStore } from '@/stores/settingsStore';
import { useSourcesStore } from '@/stores/sourcesStore';

const seed = createSeedData();
const baseSource = seed.sources.find((source) => source.id === 1) as Source;

afterEach(() => {
  act(() => {
    useSourcesStore.setState({ folders: [], sources: [], loaded: false, health: {} });
  });
  vi.restoreAllMocks();
});

describe('EditSourceDialog', () => {
  it('offers 5 分钟 / 24 小时 intervals and keeps non-preset values selectable', () => {
    const source = { ...baseSource, refresh_seconds: 1234 };
    render(<EditSourceDialog open source={source} onClose={vi.fn()} />);

    const select = screen.getByLabelText('刷新间隔') as HTMLSelectElement;
    const values = [...select.options].map((option) => Number(option.value));
    expect(values).toContain(300);
    expect(values).toContain(86400);
    expect(values).toContain(1234);
    expect(values).toEqual([...values].sort((a, b) => a - b));
    expect(select.value).toBe('1234');
  });

  it('saves the enabled switch with the source patch', async () => {
    const source = { ...baseSource, enabled: true };
    act(() => {
      useSourcesStore.setState({ sources: [source], folders: seed.folders, loaded: true });
    });
    const updateSource = vi.spyOn(mockApi, 'updateSource').mockResolvedValue({ ...source, enabled: false });
    const onClose = vi.fn();
    render(<EditSourceDialog open source={source} onClose={onClose} />);

    fireEvent.click(screen.getByRole('switch', { name: '启用订阅' }));
    fireEvent.click(screen.getByRole('button', { name: '保存修改' }));

    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(updateSource).toHaveBeenCalledWith(source.id, expect.objectContaining({ enabled: false }));
    expect(useSettingsStore.getState().settings.reader.pinned_sources ?? []).not.toContain(source.id);
  });
});
