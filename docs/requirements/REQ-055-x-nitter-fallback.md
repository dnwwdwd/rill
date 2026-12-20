# REQ-055：X 降级链新增 Nitter 匿名 RSS 末级（ruf.st）

- 状态：已实现并打包安装（0.1.26，2026-12-16；含修订 3 Nitter 降级条目长文补全；真实降级触发与长时可用性观察待验收）
- 日期：2026-12-14
- 关联：[REQ-046](REQ-046-x-articles.md)、[REQ-047](REQ-047-x-history-visibility.md)、PRD §7.1、PDD §7.2/§7.3、[RSS-SOURCES](../RSS-SOURCES.md) §3.2.1/§3.2.2/§3.6

## 目标

1. X 源自动降级从「主源 → fixupx 单备用域名」升级为链式：自建 sidecar（`RILL_X_FEED_BASE`，可配）→ `ruf.st/{handle}/rss`（Nitter 匿名 RSS）。
2. **2026-12-15 修订：移除 fixupx 候选**（用户决策）——它与 fxtwitter 同一 FxEmbed 后端，上游整体故障时同刻 500（2026-12-11/13/15 多次实测），从未起到独立降级作用；粘贴 fixupx Feed 地址的存量源仍按普通 RSS 识别。
3. Nitter 命中时条目身份归一化回 x.com，与 FxTwitter 存量条目按推文 ID 去重，不产生重复条目。
4. 全程不引入任何 X 登录信息（无账号、cookie、auth_token、guest token）。

## 背景（2026-12-14 无登录方案普测）

FxTwitter 与 `fixupx.com` 同一后端（RSS-SOURCES §3.2.1 上游故障记录），域名降级无法绕开上游整体故障。2026-12-14 对用户提供的四类无登录方案实测：

| 方案 | 结果 | 结论 |
|------|------|------|
| Nitter `ruf.st`（`nitter.mizuki.st` 301 目标） | 200，`elonmusk` 116 条且当天推文在列；`NASA` 27 条；正文图片为绝对 `pbs.twimg.com` 地址 | **采用**，作降级链末级 |
| 其他 Nitter 实例（status.d420.net 列表 + 社区常见域名） | 504 / 403 / 429 / 连接失败 | 不可用 |
| tw2rss-guest | 低频账号返回当天新推；高频账号（elonmusk）静默返回 2022–2024 旧缓存 | 不采用（停更不报错，对订阅器最危险） |
| keep.md Twitter RSS Generator | 可用，仅 7 条，响应含 `"provider":"fxtwitter"` | 不采用（FxTwitter 套壳，无独立价值） |
| RSSHub 公共实例 `/twitter/user/` | `rsshub.ktachibana.party` 无配置恰 5 条；`rsshub.app` 404 | 不采用（窗口过窄） |

## 方案要点

- `fetch_service.go`：单备用域名改为降级链 `autoXFallbackChain`。用户显式配置的 `fallback_url` 优先级不变（单候选）；X 类源（`kind=x` 或镜像域名 Feed，`isXItemSource`）自动构造链：自建 sidecar（如配置）→ `ruf.st/{handle}/rss`。与主源同 host 的候选跳过。
- `item_dedupe.go`：`existingItemIndex` 增加 `byStatusID`（从存量 GUID/URL 提取推文数字 ID）；`match()` 对 X 类源先按推文 ID 匹配；`canonicalizeXFeedItems` 在入库前把 Nitter 条目的实例域名 permalink（含 `#m`）与纯数字 GUID 改写为 `https://x.com/{handle}/status/{id}`。
- 错误消息：整条链失败时按「主源 …；降级源 …；降级源 …」聚合每个候选的失败原因。
- 无 schema/API 变更，无前端变更。

## 范围与不做

- 只接 `ruf.st` 一个 Nitter 实例（常量 `xNitterFallbackHost`），不做实例健康探测/多实例轮询；实例更换域名时改常量即可。
- 不采用 tw2rss-guest / keep.md / RSSHub 公共实例作为降级候选（背景表）。
- 已知边界：Nitter 降级期间新入库的转推不会被标注「转推自 @原作者」（Nitter 条目链接 handle 是订阅账号自身，与 `xRepostAuthor` 判定不符）；X 长文补全（REQ-046）不受影响，推文 ID 已归一化。
- Nitter 正文为实例渲染 HTML，与 FxTwitter 渲染存在排版差异；不额外清洗。

## REQ-055 修订 3（2026-12-16）：Nitter 降级条目的 X 长文补全

用户反馈（rill.burgercat.heiyu.space/items/10666）：X 长文推文经 ruf.st 降级入库后只剩预览，没有长文正文。

根因：`enrichXArticleItems` 只认 FxTwitter RSS 形态（标题 = `x.com/i/article` 链接）。实测 `ruf.st/Khazix0918/rss`（2026-12-16，无登录 200）：Nitter 对长文推文的形态是标题 = 文章标题、description = `<b>Article</b>` + 封面图 + 标题 + 预览段包在 `<a href="http://<实例>/i/article/{tweetId}">` 锚点里（guid/link 仍是推文 ID/permalink），被原检测跳过。ruf.st 的 `/i/article/{id}` 页面有反爬验证页，不可程序化抓正文。

修复：`isNitterArticlePreview` 识别该锚点形态，与 FxTwitter 形态一样按推文 ID（归一化后的 x.com permalink）调 FxTwitter `/2/status/{id}` 补全完整长文；失败保留预览条目，下次窗口重试；每窗口上限仍 10 条。无 schema/API/前端变更。

测试：`TestXNitterArticleWindowEnrichment`（Nitter 形态补全成功：标题/`x_article` 标签/正文 `<h2>`/图片走 `/media/` 代理/URL 保持 x.com；`/2/status` 失败：保留预览标题与预览文本、不标长文）。

## 验收

1. `go test ./internal/server/`：`TestXAutoFallbackToNitter`（主源与 fixupx 均失败 → ruf.st 命中 → 与存量 FxTwitter 条目按推文 ID 合并、存储 URL 保持 x.com）、`TestAutoXFallbackChain`、`TestCanonicalizeXFeedItems`、`TestExistingItemIndexStatusIDMatch` 通过；全量 `go test ./...` 与 `go vet` 通过。
2. live 实测（`go test -tags live -run TestLiveNitterFallbackFetch`）：真实 ruf.st 响应经 Rill FetchFeed 解析 27 条，`canonicalizeXFeedItems` 后条目 GUID/URL 全部为 x.com permalink、无 ruf.st 残留（2026-12-14 通过）。
3. 限流保护（2026-12-15 补）：候选返回 429 后 10 分钟全站冷却跳过；「全部重试」改 2 路小并发（`TestXFallback429CooldownSkipsCandidate`）。
4. 长文补全（2026-12-16 补，修订 3）：`TestXNitterArticleWindowEnrichment` 通过（补全成功 + 失败保留预览）；真实降级源长文条目刷新后出现「长文」标签与完整正文，待用户微服验收。
5. 真实降级路径：主源与 fixupx 同时故障时（如上游 #2850 类故障），源备注出现「已自动降级到 ruf.st」，阅读列表无重复条目。待真实故障窗口观察。
6. 长时观察：ruf.st 可用性波动不影响主源正常时的抓取（仅全链失败时才请求）。
