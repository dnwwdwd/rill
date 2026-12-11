# REQ-052：MCP 删除工具与 Token 工具级权限

- 状态：已实现（本地验证；真实外部 Agent 接入与浏览器 UI 观感待验收，未打包）
- 日期：2026-12-10
- 关联：[REQ-038](REQ-038-mcp-and-markdown-export.md)、DEC-029（本需求部分修订）、PRD F-50/F-51、PDD §4.2/§5.2/§6.5/§12.3

## 目标

1. 开放删除类 MCP 工具，与既有 session HTTP DELETE API 对齐（修订 DEC-029「MCP 不提供任何删除能力」的禁令）。
2. MCP Token 支持工具级授权：创建/编辑 Token 时可指定该 Token 可调用的工具范围（权限组 + 工具级授予）。
3. 未授权工具在 `tools/list` 中不可见，直接调用返回明确错误。

## 已确认决策（2026-12-10）

- 权限模型：`read` / `write` / `delete` 三个权限组 + 工具级授予（grant-only）。scope 元素为组名或精确工具名；Token 可调用的工具 = scopes 为空/NULL（全部权限，向后兼容）∨ scopes 包含工具所属组 ∨ scopes 包含该工具名。不做「组内排除」语义。
- 删除范围：全量删除工具（分组、订阅源含批量、条目笔记、过滤规则、报告规则、推送渠道）；**条目本身仍不提供删除**（清理交给保留策略、遮蔽交给隐藏）；Token 管理、全局设置、AI 密钥、备份恢复继续不通过 MCP 暴露。
- 向后兼容：存量 Token `scopes` 为空 = 全部权限；迁移只加列，不改既有行为。

## 数据与迁移

- 迁移 13（SchemaVersion 13）：`ALTER TABLE mcp_tokens ADD COLUMN scopes TEXT`（JSON 数组字符串；NULL / `[]` = 全部权限）。迁移前自动备份（既有惯例）。
- 校验：scope 元素必须是已知组名（`read`/`write`/`delete`）或已注册 MCP 工具名；含未知元素时创建/更新返回 400 `invalid_mcp_token`。

## 新增工具清单（7 个，全部归属 delete 组）

| 工具 | 对应既有 API |
| --- | --- |
| `delete_folder` | `DELETE /api/v1/folders/{id}` |
| `delete_source` | `DELETE /api/v1/sources/{id}` |
| `delete_sources` | `POST /api/v1/sources/batch-delete` |
| `delete_item_note` | `DELETE /api/v1/items/{id}/notes/{note_id}` |
| `delete_filter_rule` | `DELETE /api/v1/filters/rules/{id}` |
| `delete_digest_rule` | `DELETE /api/v1/digest/rules/{id}` |
| `delete_push_channel` | `DELETE /api/v1/channels/{id}` |

不暴露：`DELETE /api/v1/mcp/tokens/{id}`（Token 管理只在设置页）、条目删除、设置修改、AI 密钥、备份恢复。

## 权限执行

- `mcpToolDef` 增加 `group` 字段（`read`/`write`/`delete`）；middleware 查询 Token 时一并读取 `scopes` 并写入 request context。
- 工具调用前按上文授予规则校验；拒绝时返回 `token_scope_denied: 当前 Token 无权调用 <tool>` 错误。
- `tools/list` 按请求 Token 的 scopes 过滤：利用 StreamableHTTPHandler 的 per-request server 选择函数，按 scopes 签名缓存 server 实例，未授权工具不对外可见。

## HTTP API 变更（session + CSRF，契约向后兼容）

- `GET /api/v1/mcp/tokens`：每项新增 `scopes: string[]`。
- `POST /api/v1/mcp/tokens`：接受可选 `scopes`，缺省 `[]`（全部权限）。
- `PATCH /api/v1/mcp/tokens/{id}`：接受可选 `scopes`；字段省略 = 不修改，传数组 = 整体替换。

## Web UI（设置 → MCP）

- Token 创建/编辑增加权限编辑器：`读取` / `写入` / `删除` 三组开关，每组可展开勾选具体工具（组未勾选时勾选组内工具 = 单独授予该工具）。
- scopes 为空时显示「全部权限」标注；列表中每把 Token 展示其权限摘要。

## 验收

- 迁移 12→13 后存量 Token 行为不变（全部权限）。
- 全权限 Token 的 `tools/list` 包含 7 个删除工具；`scopes=["read"]` 的 Token `tools/list` 只含读取组工具，直接调用 `delete_source` 返回 `token_scope_denied`。
- scopes 含未知元素时创建/更新返回 400。
- Web UI 可创建只读 Token，列表可见权限摘要。
- `server` go test 与 `web` 测试全绿，证据回填 PROGRESS。
