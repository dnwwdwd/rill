// REQ-052：MCP Token 权限编辑器所需的工具注册表。
// 与服务端 mcp_server.go 的 mcpToolDefs 保持同步（组名 + 工具名一致）；
// 这里只负责展示与归类，权限校验始终以服务端为准。

export interface McpToolMeta {
  name: string;
  label: string;
}

export interface McpScopeGroupMeta {
  key: 'read' | 'write' | 'delete';
  label: string;
  tools: McpToolMeta[];
}

export const MCP_SCOPE_GROUPS: McpScopeGroupMeta[] = [
  {
    key: 'read',
    label: '读取',
    tools: [
      { name: 'list_folders', label: '列出分组' },
      { name: 'list_sources', label: '列出订阅源' },
      { name: 'resolve_source', label: '解析候选源' },
      { name: 'search_creators', label: '搜索创作者' },
      { name: 'list_items', label: '列出文章' },
      { name: 'get_item', label: '读取文章正文' },
      { name: 'get_stats', label: '阅读统计' },
      { name: 'list_filter_rules', label: '列出过滤规则' },
      { name: 'list_digest_rules', label: '列出报告规则' },
      { name: 'list_digest_reports', label: '列出定时报告' },
      { name: 'get_digest_report', label: '读取报告详情' },
      { name: 'list_push_channels', label: '列出推送渠道' },
    ],
  },
  {
    key: 'write',
    label: '写入',
    tools: [
      { name: 'create_folder', label: '创建分组' },
      { name: 'update_folder', label: '修改分组' },
      { name: 'reorder_folders', label: '分组排序' },
      { name: 'create_source', label: '订阅新源' },
      { name: 'update_source', label: '修改订阅源' },
      { name: 'move_source', label: '移动单个源' },
      { name: 'move_sources', label: '批量移动源' },
      { name: 'fetch_source', label: '立即抓取' },
      { name: 'switch_source_fallback', label: '切换备用源' },
      { name: 'reset_source_feed_token', label: '重置 Feed 地址' },
      { name: 'create_wechat_source', label: '订阅公众号' },
      { name: 'update_item_state', label: '文章已读/收藏/隐藏' },
      { name: 'save_podcast_progress', label: '播客播放进度' },
      { name: 'generate_summary', label: '生成 AI 摘要' },
      { name: 'translate_item', label: '生成 AI 译文' },
      { name: 'mark_all_read', label: '全部已读' },
      { name: 'run_backup', label: '创建备份' },
      { name: 'create_filter_rule', label: '创建过滤规则' },
      { name: 'update_filter_rule', label: '修改过滤规则' },
      { name: 'apply_filter_rule', label: '应用过滤规则' },
      { name: 'create_digest_rule', label: '创建报告规则' },
      { name: 'update_digest_rule', label: '修改报告规则' },
      { name: 'run_digest_rule', label: '立即运行报告' },
      { name: 'push_digest_report', label: '推送报告' },
      { name: 'create_push_channel', label: '创建推送渠道' },
      { name: 'update_push_channel', label: '修改推送渠道' },
      { name: 'test_push_channel', label: '测试推送渠道' },
    ],
  },
  {
    key: 'delete',
    label: '删除',
    tools: [
      { name: 'delete_folder', label: '删除分组' },
      { name: 'delete_source', label: '删除订阅源' },
      { name: 'delete_sources', label: '批量删除订阅源' },
      { name: 'delete_item_note', label: '删除文章笔记' },
      { name: 'delete_filter_rule', label: '删除过滤规则' },
      { name: 'delete_digest_rule', label: '删除报告规则' },
      { name: 'delete_push_channel', label: '删除推送渠道' },
    ],
  },
];

export const isFullScopes = (scopes: string[] | undefined | null): boolean =>
  !scopes || scopes.length === 0;

// 组名是否被授予（组开关 = 值里含组名）。
export const isGroupGranted = (scopes: string[], group: string): boolean =>
  scopes.includes(group);

// 单个工具是否被授予：含所属组或精确工具名。
export const isToolGranted = (scopes: string[], group: string, tool: string): boolean =>
  isGroupGranted(scopes, group) || scopes.includes(tool);

// 权限摘要：scopes 为空 = 全部权限；否则「读取、删除」/「写入、删除 +2 项工具」。
export const scopeSummary = (scopes: string[] | undefined | null): string => {
  if (isFullScopes(scopes)) return '全部权限';
  const value = scopes ?? [];
  const groupLabels: string[] = [];
  const extraTools: string[] = [];
  for (const group of MCP_SCOPE_GROUPS) {
    if (isGroupGranted(value, group.key)) {
      groupLabels.push(group.label);
      continue;
    }
    for (const tool of group.tools) {
      if (value.includes(tool.name)) extraTools.push(tool.label);
    }
  }
  const parts = [...groupLabels];
  if (extraTools.length > 0) {
    const extra = groupLabels.length > 0
      ? `+${extraTools.length} 项工具`
      : extraTools.slice(0, 2).join('、') + (extraTools.length > 2 ? ` 等 ${extraTools.length} 项` : '');
    parts.push(extra);
  }
  return parts.join('、') || '全部权限';
};
