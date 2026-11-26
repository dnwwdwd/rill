# REQ-047: X 历史可见性——窗口扩大、新源默认全量回补、文章补全提速

> 状态：已实现（本地验证；真实账号/真机待验收） · 日期：2026-11-24

## 背景

用户反馈（卡兹克 @Khazix0918 实例）：X 源的 RSS 窗口固定 20 条
（`feed.xml?count=20`），掉出窗口的历史文章/推文在 Rill 里永远不可见；
他订阅的账号 20 条窗口里有 9 篇文章，0.1.12 的每轮补全配额（2 篇）要
5 轮才补完。filetree 的统计来自本地库，与列表一致——缺口在「订阅起点
之前 / 掉出窗口」的内容从未入库。全量回补（REQ-022）是唯一历史入口，
但默认 `window` 且需要手动切换。

实测（2026-11-24）：FxTwitter RSS `count` 参数有效——`count=50` 返回
29 条、`count=100` 返回 64 条（约 1 秒）；`/2/profile/statuses` 的
JSON 时间线每页仍只回 20 条。

## 行为

1. **窗口扩大**：X handle 源 feed URL `count=20` → `count=100`（实测
   返回 64 条）。迁移 12（SchemaVersion 12）把存量源同形态 URL
   （fxtwitter/fixupx 的 `feed.xml?count=20`）改写为 100；用户自定义的
   其他 count 与普通 RSS 不受影响。
2. **新 X 源默认全量回补**：handle 订阅创建时 `backfill_mode` 默认
   `full`（REQ-022 现有机制，创建即后台回补全部历史 + 文章逐篇补全），
   用户可在编辑源改回窗口。存量源模式不变，切换入口仍在编辑源。
3. **文章补全提速**：窗口每轮补全配额 2 → 10（卡兹克 9 篇一轮补完；
   已补全条目下轮不再匹配，稳态零额外请求）。
4. **前端净化器允许 `h1`**：X 文章一级标题（REQ-046 渲染器输出）不再
   被前端 DOMPurify 剥掉标签（后端 bluemonday 本就允许）。
5. 不新增 schema/API；条目 GUID 不变。

## 实现

- `internal/database/db.go`：迁移 12（SchemaVersion 12）+ `db_test.go`
  迁移测试（fxtwitter/fixupx 改写、自定义 count 与普通 RSS 不动）。
- `internal/server/source_store.go`：新 X 源 `count=100`；handle 订阅
  默认 `backfill_mode=full`（显式传入仍尊重用户选择）。
- `internal/server/x_article.go`：`xArticlePerWindow` 2 → 10。
- `web/src/utils/sanitize.ts`：`ALLOWED_TAGS` 加 `h1`。
- 测试：迁移 12、X handle 默认 full + count=100、既有全量拒绝链路回归。

## 验收

1. 升级后存量 X 源 feed_url 变为 `count=100`；「立即刷新」后窗口内文章
   （含掉出 20 条但未掉出 64 条的）一轮补完。
2. 新订阅 X 账号：创建后自动后台回补全部历史，历史文章可翻、可搜。
3. 编辑源仍可把抓取范围改回「最近窗口」。
