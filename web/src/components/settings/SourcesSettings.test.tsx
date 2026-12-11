import { afterEach, describe, expect, it } from 'vitest';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { createSeedData } from '@/api/mock/seed';
import { SourcesSettings } from '@/components/settings/SourcesSettings';
import { useSourcesStore } from '@/stores/sourcesStore';

const seed = createSeedData();

const renderSettings = () => render(
  <MemoryRouter>
    <SourcesSettings />
  </MemoryRouter>,
);

afterEach(() => {
  act(() => {
    useSourcesStore.setState({ folders: [], sources: [], loaded: false, health: {} });
  });
});

describe('SourcesSettings tree', () => {
  it('renders folders and sources as a collapsible tree with row actions', () => {
    useSourcesStore.setState({ folders: seed.folders, sources: seed.sources, loaded: true });
    renderSettings();

    expect(screen.getByText('技术')).toBeInTheDocument();
    expect(screen.getByText('少数派')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '查看 少数派 详情' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '编辑或移动 少数派' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '删除 少数派' })).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '收起分组 技术' }));
    expect(screen.queryByText('少数派')).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '展开分组 技术' }));
    expect(screen.getByText('少数派')).toBeInTheDocument();
  });

  it('opens the source editor from the tree row', () => {
    useSourcesStore.setState({ folders: seed.folders, sources: seed.sources, loaded: true });
    renderSettings();

    fireEvent.click(screen.getByRole('button', { name: '编辑或移动 少数派' }));
    expect(screen.getByText('编辑订阅源')).toBeInTheDocument();
  });

  it('groups toolbar controls and keeps refresh/meta text in a single non-wrapping unit', () => {
    useSourcesStore.setState({ folders: seed.folders, sources: seed.sources, loaded: true });
    const { container } = renderSettings();

    // 工具栏按钮组存在，移动端靠它整行对齐；桌面端通过 display: contents 保持旧换行行为。
    const actions = container.querySelector('.st-toolbar .st-toolbar-actions');
    expect(actions).not.toBeNull();
    expect(actions?.querySelector('.st-more')).not.toBeNull();

    // 状态胶囊始终单行展示文字，不出现「全\n部」式折行。
    const pill = container.querySelector('.st-pill');
    expect(pill?.textContent).toContain('全部');

    // 刷新间隔和上次抓取时间合并为一个整体，窄屏下整体省略而不是逐字折行。
    const time = container.querySelector('.st-tree-source .st-tree-time');
    expect(time).not.toBeNull();
    expect(time?.textContent).toMatch(/分钟/);
  });
});
