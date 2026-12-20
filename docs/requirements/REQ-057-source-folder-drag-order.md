# REQ-057 订阅源与分组拖拽排序

- 日期：2026-12-17
- 状态：已实现（本地验证；真实浏览器待验收）
- 优先级：P1

## 需求

侧边栏源树与「设置 → 订阅源」列表支持拖拽调整订阅源和分组的顺序，自定义顺序持久化。

## 背景

- 分组（folders）已有 `sort` 列与拖拽排序（REQ-039）。
- 订阅源（sources）没有排序字段：后端固定 `ORDER BY name COLLATE NOCASE, id`（`source_store.go:127`），前端 `moveSource` 只改 `folder_id` 不改顺序。

## 方案（2026-12-17 用户确认）

- **迁移 15（SchemaVersion 15）**：`ALTER TABLE sources ADD COLUMN sort INTEGER NOT NULL DEFAULT 0;`
  - 存量源用窗口函数按「分组内名称序」初始化 `sort = rn * 10`，保证升级后显示顺序与升级前完全一致。
  - 新增索引 `idx_sources_folder_sort ON sources(folder_id, sort)`。
- 后端：
  - `sourceSelectColumns` 增加 `s.sort`，`Source.sort` 随 API 输出。
  - 列表排序改为 `ORDER BY s.sort ASC, s.name COLLATE NOCASE ASC, s.id ASC`（全局视图同样按 sort 优先）。
  - 创建源：取目标分组内 `MAX(sort)+10`。
  - `PATCH /sources/{id}` 接受 `sort`（≥0 整数），不校验冲突——顺序由前端按完整兄弟序列逐个 PATCH（与 `moveFolder` 同模式）。
  - backup/restore 整表复制，`sort` 列随表走，无额外处理。
- 前端：
  - 侧栏源树：订阅源支持同分组内 `before/after` 拖拽（复用现有 DropTarget 机制），跨分组拖拽落到目标分组末尾；store 新增 `moveSource(id, folderId, beforeId)`，先算完整顺序再逐个 PATCH。
  - 设置 → 订阅源列表：行拖拽排序（拖拽把手），分组行仍走现有分组排序。
- 全局「未分组/全部」视图顺序与源树一致（sort 优先，名称兜底）。

## 不做

- 不做跨分组拖拽到任意位置（跨分组一律落末尾，保持实现简单）；分组的跨层级拖拽维持现状。
- 不新增设置项；排序全局生效。

## 验收

- 迁移后存量源顺序与升级前一致。
- 侧栏与设置列表拖拽后顺序立即生效，刷新后保持。
- OPML 导出/导入不依赖 sort。
