import { useCallback, useEffect, useState } from 'react';
import { api } from '@/api/client';
import type { MCPToken, MCPTokenCreated } from '@/api/types';
import { Button, IconButton, Modal, Switch } from '@/components/ui';
import { RowGroup, Row } from '@/components/settings/SettingsSection';
import { McpScopeEditor } from '@/components/settings/McpScopeEditor';
import { scopeSummary } from '@/components/settings/mcpScopes';
import { useSettingsStore } from '@/stores/settingsStore';
import { useUiStore } from '@/stores/uiStore';
import { copyText } from '@/utils/clipboard';
import { formatDateTime } from '@/utils/date';

// REQ-038（DEC-029）：MCP 设置。外部 Agent 通过 /mcp + Bearer Token 访问；
// 完整令牌只在创建时展示一次，服务端只保存哈希与打码值。
// REQ-052：令牌可按权限组（读取/写入/删除）或具体工具授权；空 scopes = 全部权限。
export const McpSettings = () => {
  const settings = useSettingsStore((state) => state.settings);
  const update = useSettingsStore((state) => state.update);
  const notify = useUiStore((state) => state.notify);
  const [tokens, setTokens] = useState<MCPToken[]>([]);
  const [name, setName] = useState('');
  const [created, setCreated] = useState<MCPTokenCreated | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [showCreateScopes, setShowCreateScopes] = useState(false);
  const [createScopes, setCreateScopes] = useState<string[]>([]);
  const [editing, setEditing] = useState<MCPToken | null>(null);
  const [editingScopes, setEditingScopes] = useState<string[]>([]);

  const loadTokens = useCallback(async () => {
    try {
      setTokens(await api.getMcpTokens());
    } catch (error) {
      notify(error instanceof Error ? error.message : '读取 MCP 令牌失败');
    } finally {
      setLoading(false);
    }
  }, [notify]);

  useEffect(() => {
    void loadTokens();
  }, [loadTokens]);

  const endpoint = `${window.location.origin}${settings.mcp.endpoint}`;

  const copy = async (value: string, message: string) => {
    try {
      await copyText(value);
      notify(message);
    } catch {
      notify('复制失败，请手动选择');
    }
  };

  const create = async () => {
    const trimmed = name.trim();
    if (!trimmed) {
      notify('请先填写令牌名称');
      return;
    }
    setBusy(true);
    try {
      const token = await api.createMcpToken(trimmed, createScopes);
      setCreated(token);
      setName('');
      setShowCreateScopes(false);
      setCreateScopes([]);
      await loadTokens();
    } catch (error) {
      notify(error instanceof Error ? error.message : '创建令牌失败');
    } finally {
      setBusy(false);
    }
  };

  const toggleToken = async (token: MCPToken, enabled: boolean) => {
    try {
      await api.updateMcpToken(token.id, { enabled });
      await loadTokens();
    } catch (error) {
      notify(error instanceof Error ? error.message : '更新令牌失败');
    }
  };

  const openEdit = (token: MCPToken) => {
    setEditing(token);
    setEditingScopes([...token.scopes]);
  };

  const saveEdit = async () => {
    if (!editing) return;
    try {
      await api.updateMcpToken(editing.id, { scopes: editingScopes });
      setEditing(null);
      await loadTokens();
      notify('令牌权限已更新');
    } catch (error) {
      notify(error instanceof Error ? error.message : '更新令牌权限失败');
    }
  };

  const revoke = async (token: MCPToken) => {
    try {
      await api.deleteMcpToken(token.id);
      if (created?.id === token.id) setCreated(null);
      await loadTokens();
      notify('令牌已吊销');
    } catch (error) {
      notify(error instanceof Error ? error.message : '吊销令牌失败');
    }
  };

  return (
    <>
      <RowGroup title="MCP 服务">
        <Row
          label="启用 MCP"
          hint="开启后，外部 Agent 可通过 Bearer Token 访问 Rill；每把令牌可限制到具体权限组或工具。"
          control={(
            <Switch
              checked={settings.mcp.enabled}
              onChange={(enabled) => update({ mcp: { enabled } })}
              label="启用 MCP"
            />
          )}
        />
        <Row
          label="接入地址"
          hint={settings.mcp.enabled ? '请求头：Authorization: Bearer <token>' : '启用后外部 Agent 才能连接。'}
          control={(
            <div className="st-inline">
              <code className="st-mcp-endpoint">{endpoint}</code>
              <IconButton icon="copy" label="复制 MCP 地址" size={15} onClick={() => { void copy(endpoint, 'MCP 地址已复制'); }} />
            </div>
          )}
        />
      </RowGroup>

      <RowGroup title="访问令牌">
        <Row
          label="新建令牌"
          hint="令牌只在创建时完整显示一次，请立即复制保存。默认拥有全部权限，可点击「自定义权限」收窄。"
          control={(
            <div className="st-inline">
              <Button size="sm" variant="ghost" onClick={() => setShowCreateScopes((shown) => !shown)}>
                自定义权限
              </Button>
              <Button size="sm" variant="primary" icon="plus" disabled={busy} onClick={() => { void create(); }}>
                {busy ? '生成中' : '生成令牌'}
              </Button>
            </div>
          )}
        >
          <div className="st-inline st-mcp-create">
            <input
              value={name}
              maxLength={100}
              placeholder="令牌名称，例如 Claude Desktop"
              aria-label="MCP 令牌名称"
              onChange={(event) => setName(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  void create();
                }
              }}
            />
          </div>
          {showCreateScopes ? <McpScopeEditor value={createScopes} onChange={setCreateScopes} /> : null}
        </Row>

        {created ? (
          <Row label="新令牌" hint="关闭后无法再次查看，只能重新生成或吊销。">
            <div className="st-token">
              <code>{created.token}</code>
              <IconButton icon="copy" label="复制新令牌" size={15} onClick={() => { void copy(created.token, '令牌已复制'); }} />
              <Button size="sm" variant="ghost" onClick={() => setCreated(null)}>我已保存</Button>
            </div>
          </Row>
        ) : null}

        {loading ? (
          <Row label="令牌" control={<span className="st-dim">正在读取…</span>} />
        ) : tokens.length === 0 ? (
          <Row label="令牌" control={<span className="st-dim">还没有令牌</span>} />
        ) : tokens.map((token) => (
          <Row
            key={token.id}
            label={token.name}
            hint={`${token.masked} · ${scopeSummary(token.scopes)}${token.last_used_at ? ` · 最近使用 ${formatDateTime(token.last_used_at)}` : ' · 尚未使用'}`}
            control={(
              <div className="st-inline">
                <Button size="sm" variant="ghost" onClick={() => openEdit(token)}>编辑权限</Button>
                <Switch
                  checked={token.enabled}
                  onChange={(enabled) => { void toggleToken(token, enabled); }}
                  label={`${token.name} 启用状态`}
                />
                <IconButton icon="trash" label={`吊销 ${token.name}`} size={15} onClick={() => { void revoke(token); }} />
              </div>
            )}
          />
        ))}
      </RowGroup>

      <RowGroup title="可用能力">
        <Row className="st-facts-row">
          <ul className="st-facts st-facts-icons">
            <li><strong>读取</strong>分组、订阅源、文章、Markdown 正文、搜索与统计。</li>
            <li><strong>写入</strong>文章已读/收藏/隐藏、订阅源启停与分组、过滤规则、定时报告与推送渠道。</li>
            <li><strong>删除</strong>分组、订阅源（含批量）、文章笔记、过滤规则、报告规则与推送渠道；条目本身不提供删除。</li>
            <li><strong>权限</strong>令牌默认全部权限；scopes 里的组或工具名决定 Agent 可见与可调用的工具。</li>
            <li><strong>边界</strong>不暴露令牌管理、AI 密钥、全局设置与备份恢复。</li>
            <li><strong>传输</strong>Streamable HTTP（SSE），Bearer Token 每次请求校验。</li>
          </ul>
        </Row>
      </RowGroup>

      <Modal
        open={editing !== null}
        onClose={() => setEditing(null)}
        title={editing ? `编辑权限：${editing.name}` : '编辑权限'}
        subtitle="不勾选任何权限时，令牌拥有全部权限。"
        footer={(
          <div className="st-inline">
            <Button size="sm" variant="ghost" onClick={() => setEditing(null)}>取消</Button>
            <Button size="sm" variant="primary" onClick={() => { void saveEdit(); }}>保存权限</Button>
          </div>
        )}
      >
        {editing ? <McpScopeEditor value={editingScopes} onChange={setEditingScopes} /> : null}
      </Modal>
    </>
  );
};
