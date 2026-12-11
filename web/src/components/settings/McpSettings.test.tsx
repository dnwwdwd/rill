import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { api } from '@/api/client';
import { McpSettings } from '@/components/settings/McpSettings';
import { useSettingsStore } from '@/stores/settingsStore';
import { DEFAULT_SETTINGS } from '@/stores/defaults';

vi.mock('@/api/client', () => ({
  api: {
    getMcpTokens: vi.fn(),
    createMcpToken: vi.fn(),
    updateMcpToken: vi.fn(),
    deleteMcpToken: vi.fn(),
  },
}));

const token = {
  id: 7,
  name: 'Claude Desktop',
  masked: 'rill_mcp_abcd…9f2e',
  enabled: true,
  scopes: [] as string[],
  created_at: '2026-11-11T01:00:00Z',
  last_used_at: null,
};

beforeEach(() => {
  vi.mocked(api.getMcpTokens).mockResolvedValue([token]);
  vi.mocked(api.createMcpToken).mockResolvedValue({
    ...token,
    id: 8,
    name: 'Codex',
    token: 'rill_mcp_full_once_9f2e',
  });
  useSettingsStore.setState({
    settings: { ...DEFAULT_SETTINGS, mcp: { enabled: true, endpoint: '/mcp' } },
  });
});

describe('McpSettings', () => {
  it('shows the endpoint, existing tokens and a one-time token after creation', async () => {
    render(<McpSettings />);

    expect(await screen.findByText('Claude Desktop')).toBeInTheDocument();
    expect(screen.getByText(`${window.location.origin}/mcp`)).toBeInTheDocument();
    expect(screen.getByRole('switch', { name: '启用 MCP' })).toBeChecked();
    // REQ-052：空 scopes 在列表中显示「全部权限」。
    expect(screen.getByText(/· 全部权限 · 尚未使用/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText('MCP 令牌名称'), { target: { value: 'Codex' } });
    fireEvent.click(screen.getByRole('button', { name: /生成令牌/ }));

    await waitFor(() => expect(api.createMcpToken).toHaveBeenCalledWith('Codex', []));
    expect(await screen.findByText('rill_mcp_full_once_9f2e')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '我已保存' })).toBeInTheDocument();
  });

  it('creates a scoped token through the permission editor', async () => {
    vi.mocked(api.createMcpToken).mockResolvedValue({
      ...token,
      id: 9,
      name: '只读 Agent',
      scopes: ['read'],
      token: 'rill_mcp_scoped_9f2e',
    });
    render(<McpSettings />);

    fireEvent.change(screen.getByLabelText('MCP 令牌名称'), { target: { value: '只读 Agent' } });
    fireEvent.click(screen.getByRole('button', { name: '自定义权限' }));

    // 默认未勾选任何权限 → 提示全部权限。
    expect(await screen.findByText('未选择任何权限，令牌将拥有全部权限。')).toBeInTheDocument();

    // 勾选「读取」组开关。
    fireEvent.click(screen.getByRole('checkbox', { name: '读取权限（组内全部工具）' }));
    expect(screen.queryByText('未选择任何权限，令牌将拥有全部权限。')).not.toBeInTheDocument();

    // 展开删除组，单独勾选一个工具（组未勾 = 单独授予）。
    fireEvent.click(screen.getByRole('button', { name: '展开删除工具列表' }));
    const deleteGroup = screen.getByRole('checkbox', { name: '删除权限（组内全部工具）' });
    expect(deleteGroup).not.toBeChecked();
    fireEvent.click(screen.getByRole('checkbox', { name: '删除过滤规则（delete_filter_rule）' }));

    fireEvent.click(screen.getByRole('button', { name: /生成令牌/ }));
    await waitFor(() =>
      expect(api.createMcpToken).toHaveBeenCalledWith('只读 Agent', ['read', 'delete_filter_rule']));
    expect(await screen.findByText('rill_mcp_scoped_9f2e')).toBeInTheDocument();
  });

  it('edits scopes of an existing token via the edit dialog', async () => {
    const scopedToken = { ...token, scopes: ['read'] };
    vi.mocked(api.getMcpTokens).mockResolvedValue([scopedToken]);
    render(<McpSettings />);

    expect(await screen.findByText('读取')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '编辑权限' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toBeInTheDocument();

    fireEvent.click(screen.getByRole('checkbox', { name: '写入权限（组内全部工具）' }));
    fireEvent.click(screen.getByRole('button', { name: '保存权限' }));

    await waitFor(() =>
      expect(api.updateMcpToken).toHaveBeenCalledWith(7, { scopes: ['read', 'write'] }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });

  it('unchecking every scope falls back to full access in the edit dialog', async () => {
    vi.mocked(api.getMcpTokens).mockResolvedValue([{ ...token, scopes: ['read'] }]);
    render(<McpSettings />);

    fireEvent.click(await screen.findByRole('button', { name: '编辑权限' }));
    await screen.findByRole('dialog');

    // 原令牌 scopes = ["read"]：取消读取组后回到全部权限。
    fireEvent.click(screen.getByRole('checkbox', { name: '读取权限（组内全部工具）' }));
    expect(screen.getByText('未选择任何权限，令牌将拥有全部权限。')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: '保存权限' }));
    await waitFor(() => expect(api.updateMcpToken).toHaveBeenCalledWith(7, { scopes: [] }));
  });
});
