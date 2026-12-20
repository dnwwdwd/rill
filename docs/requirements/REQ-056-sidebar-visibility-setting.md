# REQ-056：侧栏「视图」区域显示设置与标题断行修复

- 状态：已实现（本地测试通过；真实浏览器待验收）
- 日期：2026-12-15
- 关联：[REQ-053](REQ-053-reading-typography-and-page-scroll.md)、PRD F-64/F-52、PDD §6.5、DESIGN §3.2/§6、[BUG-024](../BUGS.md)

> 2026-12-15 修订：初版误读需求，做成了「隐藏整条侧栏」；按用户反馈改为**侧栏内「视图」区域的显示开关**，整条侧栏的开关与抽屉入口已撤销。

## 目标

1. 侧栏中的「视图」区域（保存视图列表，F-52）可在「设置 → 阅读 → 侧栏」中开启或关闭，**默认开启**；关闭后视图区域不再占用侧栏空间，订阅源树获得更多纵向空间。
2. 顺带补齐侧栏相关设置：侧栏宽度滑块（180–320px，与源树右侧拖拽把手读写同一 `rail_width`）。
3. 修复转推 X 帖子标题过长不换行的问题（[BUG-024](../BUGS.md)）。

## 方案要点

- 新增 `settings.reader.views_visible`（布尔，默认 `true`），存 `app_settings` JSON，**无 schema/迁移**。
- 后端 `ReaderSettings.ViewsVisible` 用 `*bool` 持久化：存量 app_settings JSON 没有该字段，`loadInternalSettings` 读取时归一化为 `true`；PATCH 接受 `reader.views_visible`。
- `Sidebar` 按 `views_visible` 条件渲染「视图」区块（`.rail-section-head` + `.rail-views`）；关闭后「保存当前视图」入口一并隐藏，重新开启即恢复，已保存视图数据不受影响。
- 设置页「阅读」分类的「侧栏」分组：`显示视图区域` 开关 + `侧栏宽度` 滑块（`RAIL_WIDTH_RANGE` 180–320，step 4）。
- 不做整条侧栏的显示开关（初版已实现过，按用户反馈撤销）；不做视图区域折叠/密度等其他形态。
- BUG-024：转推的 X 帖子标题常是原始推文全文（FxTwitter 会把 t.co 链接展开成完整 URL），长 URL/长 token 无断行机会；正文 `.article-body` 已有 `overflow-wrap: anywhere`，标题/摘要缺失。给 `.article-title`（含专注阅读）、`.article-title-translation`、`.article-original`、`.item-title`、`.item-excerpt` 补 `overflow-wrap: anywhere`。

## 范围与不做

- 视图区域关闭只影响侧栏展示；保存视图数据、命令面板与列表筛选行为不变。
- 手机端本就无侧栏，设置项对移动端无效。
- 标题断行修复是纯 CSS，不改变后端标题截断（500 字符）与去重逻辑。

## 验收

1. `cd server && go vet ./... && go test ./...`：全绿；新增 `TestSettingsViewsVisibleDefaultAndPatch`（默认开启、PATCH 关闭并持久化、存量无字段 JSON 归一化为开启）。
2. `cd web && npm run typecheck`、`npx vitest run`、`npm run build`：全绿；新增 `ReadingSettings.test.tsx` 2 例（开关默认勾选、发 `views_visible: false` 与 `rail_width` 补丁）与 `Sidebar.test.tsx` 1 例（`views_visible=false` 时「视图」区块不渲染，恢复后重新出现）。
3. 真实浏览器：关闭「显示视图区域」后侧栏「视图」区块消失、源树占位变多，重新开启恢复；转推 X 帖子的长标题在正文页与列表行内正常换行（待验收）。
