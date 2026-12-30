# Bug 台账

## BUG-025 跨源重复过滤对「公众号 + X 同文」无效

- 状态：已修复（单元测试；0.1.26 已打包安装，真实浏览器待验收）
- 发现：2026-12-16（用户反馈：同一个博主在微信公众号和 X 发相同内容，阅读列表已开启「合并跨源重复内容」但两条都显示）
- 影响：跨渠道（公众号 vs X 等）的同文条目永远不合并；「合并跨源重复内容」开关对这些渠道无效。
- 根因（[ArticleList.tsx](../web/src/components/reader/ArticleList.tsx) `canonicalKey`）：合并键是「URL 键优先，URL 解析失败才用标题键」，而公众号（`mp.weixin.qq.com`）与 X（`x.com/status/...`）的 URL 必然不同，标题键（REQ-039 设计的「≥12 字归一化标题 + 7 天窗口」跨源合并）永远不会被比较。另外 X 推文标题把 t.co/短链展开成完整 URL（BUG-024 同因），标题归一化后残留 URL 字符，即使比较也对不上。
- 修复：① URL 键与标题键并行登记（`entriesByUrl`/`entriesByTitle`），URL 相同直接合并（含同源重复链接），标题相同仅跨源且 7 天内合并，同源同标题不合并（栏目/连载场景）；② `normalizeTitleKey` 先剔除 `http(s)://…` URL 再归一化（服务端 `normalizeArticleTitleKey` 不做此剥离，其标题键仅用于同源刷新去重，保持不动）；合并命中后原地更新条目并登记双方身份键。
- 验证：新增 3 例——跨渠道同文合并（公众号 vs X，X 标题带尾部链接，显示「+1 源」）、跨源同标题超 7 天不合并、同源同标题不合并；`npm run typecheck`、vitest 32 文件 / 152 用例、`npm run build` 全绿。
- 未验证：真实浏览器中公众号 + X 同文条目的合并观感；标题相近但非同文（≥12 归一化字符且 7 天内）的误合并观察。
- 关联：[articleIdentity.ts](../web/src/utils/articleIdentity.ts)、[REQ-039](requirements/REQ-039-sidebar-tree-context-drag.md)（跨源重复合并原始设计）

---

## BUG-024 转推 X 帖子的标题过长不换行

- 状态：已修复（CSS；真实浏览器待验收）
- 发现：2026-12-15（用户反馈：转发 X 帖子时文章标题过长没有换行）
- 影响：转推（retweet）条目的标题在正文页与列表行内横向溢出，不折行。
- 根因：FxTwitter RSS 的条目标题是原始推文全文，且会把 t.co 短链展开成完整 URL；长 URL/长 token 没有断行机会，默认 `overflow-wrap: normal` 不在字符中间断词。正文 `.article-body` 已有 `overflow-wrap: anywhere`（REQ-020 时期补的），但 `.article-title`（含专注阅读复用）、`.article-title-translation`、`.article-original`、`.item-title`、`.item-excerpt` 都没有，标题一长就溢出。
- 修复：给上述标题/译文/摘要类元素统一补 `overflow-wrap: anywhere`；不改变后端标题 500 字符截断与去重逻辑。
- 验证：`npm run typecheck`、vitest 32 文件 / 150 用例、`npm run build` 通过（无 CSS 单测覆盖，属纯样式修复）。
- 未验证：真实浏览器中转推 X 帖子的换行观感（当日 fxtwitter 上游 500，未取得真实样本）。
- 关联：[index.css](../web/src/styles/index.css)、[REQ-056](requirements/REQ-056-sidebar-visibility-setting.md)、[REQ-046](requirements/REQ-046-x-articles.md)

---

## BUG-022 删除订阅源后，新建源显示被删源的头像

- 状态：已修复（单元测试；0.1.25 同版本重打并安装）
- 发现：2026-12-14（REQ-054 微博源验收反馈：`weibo.com/u/2397417584` 的新源显示了刚删除的 `weibo.com/1846569133` 博主的头像）
- 影响：删除一个源后再新建源，新源可能直接显示被删源的头像。删除的源 ID 越大越容易触发。
- 根因：源头像按 `cache/icons/<源ID>` 落盘（F-45），但 `DELETE /sources/{id}` 与批量删除只删数据库行，不清理图标文件与 `.failed` 失败标记；SQLite `INTEGER PRIMARY KEY` 复用已删源的最大 ID，新源 `serveIcon` 直接命中旧文件（文件新鲜度未超 `iconCacheTTL`）。
- 修复：新增 `removeIconFiles(id)`（icon.go），单源删除与批量删除成功后清理 `icons/<id>` 与 `icons/<id>.failed`；清理失败只记日志不影响删除。
- 验证：新增 `TestDeleteSourceRemovesIconCache`（创建源 → 写入图标文件与失败标记 → API 删除 → 断言两个文件被清理）；`go build`、`go vet`、`go test ./... -count=1` 全绿。
- 未验证：真实微服上复现串源场景后再验证（当前实例需手动刷新一次源头像或重删重建）。
- 关联：[icon.go](../server/internal/server/icon.go)、[handlers_sources.go](../server/internal/server/handlers_sources.go)、[source_batch_update.go](../server/internal/server/source_batch_update.go)

---

## BUG-023 微博视频帖显示微博默认视频图标，且成为列表封面

- 状态：已修复（单元测试 + 真实 API 数据确认；0.1.25 同版本重打并安装）
- 发现：2026-12-14（REQ-054 微博源验收反馈：视频帖正文显示一个「默认的视频 icon」）
- 影响：微博视频帖的正文与列表封面出现微博自带的默认视频图标图（`timeline_card_small_video_default.png`），不是真实内容。
- 根因：微博 `getIndex` 视频帖的 `mblog.text` 内嵌 `<span class='url-icon'><img src='…timeline_card_small_video_default.png'></span>` 装饰图标（真实响应样本：`bid=RvUue5HbH`）。微博抓取器把 text 原样交给净化器，图标被当正文图片缓存（`/media/` 重写），`firstProxiedImage` 又把第一个 `/media/` 图取为 `cover_url`，于是正文与列表封面都显示该图标。
- 修复：抓取时用 `weiboStripInlineIcons` 剥掉 `class=url-icon` 的装饰图标 span（主文与转发的文都处理）；img 带 alt 时用 alt 文本替代（表情如 `[嘻嘻]`），无 alt 直接移除；链接卡片保留 `surl-text` 文字（如「峰哥亡命天涯的微博视频」仍显示）。转发的长文全文同样处理。
- 验证：真实 API 样本确认图标 span 结构；fake transport 增加视频帖卡片，断言默认图标不进 `ContentHTML`、不产生 `MediaURLs`、`surl-text` 保留；`go test ./... -count=1` 全绿。
- 未验证：微博视频本体不抓取（视频 URL 带过期签名，维持 §2.12 结论）；真实浏览器视频帖观感。
- 关联：[weibo.go](../server/internal/server/weibo.go)、[weibo_test.go](../server/internal/server/weibo_test.go)、[RSS-SOURCES §2.12](RSS-SOURCES.md)

---

## BUG-021 正文笔记高亮落在选区后面

- 状态：已修复（本地测试 + 微服真实笔记数据复现；0.1.18 同版本重打并安装）
- 发现：2026-11-28
- 影响：选中一段正文并保存笔记后，高亮和笔记图标出现在选区**后面**一段文字上；高亮长度与选区接近，但内容完全不对。
- 根因：分段高亮时第二次切分写成了 `target = target.splitText(localEnd - localStart)`。`splitText` 返回的是切分后的**后半段**，因此 `mark` 包住的是选区之后的文字，而不是选区本身。选区完整落在单个文本节点时也会触发。
- 修复：第一次 `splitText(localStart)` 保留返回的后半段作为起点；第二次 `splitText(localEnd - localStart)` 不再重新赋值，保留前半段作为 `mark` 的包裹目标。
- 验证：通过微服 SSH 读取实例数据库，条目 5810 的两条真实笔记在修复前分别高亮「度和日常体验。下面提到的这些…」和「一律跳过不买，像 GLM…」（均为选区后方同样长度文本）；修复后高亮精确等于「私信问我现在写代码该买哪家 AI 订阅…实际强」和「各种编程订阅套餐」。新增 ArticleContent 精确断言（高亮文本必须等于 quote、不得包含选区后的「一律」），全量 `npm run test` 27 文件 / 121 用例、`npm run typecheck`、`npm run build` 通过。同版本 `0.1.18` 重打（19,208,192 bytes，sha256 `3b18abbf…`）并覆盖安装，status Installed。
- 未验证：真实浏览器中的拖选、触摸长按与跨段落选区观感。
- 关联：[ArticleContent.tsx](../web/src/components/reader/ArticleContent.tsx)、[ArticleContent.test.tsx](../web/src/components/reader/ArticleContent.test.tsx)、[REQ-052](requirements/REQ-052-inline-annotations.md)

---

## BUG-020 笔记摘录不自动填入、功能用途不清

- 状态：已修复（本地测试；0.1.18 同版本重打并安装，真实浏览器/触屏待验收）
- 发现：2026-11-28
- 影响：正文选中文字后，从顶栏铅笔打开「笔记与高亮」时摘录框为空；编辑器打开后继续选中正文也不会自动填入。触摸选择和 Shift+方向键选择同样无法被记录。界面只写「选中正文后会自动填入」，用户无法理解摘录会变成正文高亮、笔记会汇总到侧栏「笔记」。
- 根因：① 顶栏铅笔只执行 `setNotesOpen(true)`，没有调用读取选区的函数，`NotesPanel` 的摘录只在自身「添加」按钮的 `openComposer` 里填充。② 正文只在 `onMouseUp` 时记录选区，触摸选择和键盘选择不触发；点击按钮时浏览器又会先收起选区。③ 编辑器没有监听后续 `selectionchange`，打开后再选正文不会更新摘录。
- 修复：新增 `useArticleQuote`，在 `document.selectionchange` 上持续记录 `.article-body` 内最近一次有效选区（起点、终点都在正文内，排除笔记区/侧栏），同时保留 mouseup 兜底；阅读页与专注阅读共用。`NotesPanel` 在编辑器由任意入口打开时回填当前或最近一次选区，打开后继续选中正文会实时更新摘录；编辑器自动滚入视野并聚焦想法输入框。空列表增加用途说明，入口改为「添加笔记」，并提示「摘录会以所选颜色高亮在正文中」。
- 验证：`npm run typecheck`、`npm run test`（27 文件 / 117 用例，新增 NotesPanel 3 例：顶栏打开回填、打开后 selectionchange 实时更新、点击添加笔记回填）、`npm run build` 通过。同版本 `0.1.18` 重打，并与后续 REQ-052 一起覆盖安装（最终产物见 PROGRESS，sha256 `3e683fc6…`），status Installed。
- 未验证：真实浏览器鼠标拖选、触摸长按选择、Shift+方向键选择，以及编辑器滚动定位的观感。
- 关联：[useArticleQuote.ts](../web/src/hooks/useArticleQuote.ts)、[NotesPanel.tsx](../web/src/components/reader/NotesPanel.tsx)、[ReaderPane.tsx](../web/src/components/reader/ReaderPane.tsx)、[FocusReader.tsx](../web/src/components/reader/FocusReader.tsx)、[NotesPanel.test.tsx](../web/src/components/reader/NotesPanel.test.tsx)

---

## BUG-019 已入库的 X 长文刷新后不显示「长文」标签、正文仍是旧排版

- 状态：已修复（本地/真机数据库验证；0.1.18 已打包并安装，浏览器观感待验收）
- 发现：2026-11-26
- 影响：0.1.17 安装后，用户刷新 X 源，信息流中的长文仍然没有「长文」标签；正文仍是旧渲染结果（没有分节线、代码块等新排版）。
- 根因：Feed upsert 只在 `content_hash` 变化时重写 `content_html`。文章排版升级（外层 `data-rill-x-article` 标记、`<hr>` 分隔线、丢弃空段落）不改变抽取出的 `content_text` 与媒体 URL 列表，`BuildXArticleFeedItem` 生成的哈希与旧值相同，`ON CONFLICT ... WHERE content_hash <> excluded.content_hash` 因此跳过更新；列表按正文标记识别长文，标记不存在就没有标签。真机 DB 确认文章条目 3697 的 `updated_at` 停在旧版本时间、`content_html` 为旧内容，且 0.1.17 下一次刷新为 200/100 条/0 新增。
- 修复：`BuildXArticleFeedItem` 的哈希输入追加 `xArticleRenderVersion`（`2026-11-26.1`），排版变化时强制重写存量文章；以后渲染器再改只需 bump 该常量。`SanitizeContent` 放行 `hr`（输出 `<hr/>`），否则分节线会被清洗掉。
- 验证：`go test ./... -count=1`、`go vet ./...` 全绿；新增服务端回归把文章行还原为旧哈希+旧正文，再次刷新后断言正文重建且 `x_article=true`；fetch 单测断言新哈希不等于旧公式。打包安装 0.1.18 后将源 30 置为到期，15:30:51 自动刷新把条目 3697 重写为带标记、6 个 `<h2>`、5 个 `<hr/>`、9 个 `<blockquote>` 的正文。
- 未验证：浏览器中「长文」标签位置、分隔线与代码块的实际观感。
- 关联：[xarticle.go](../server/internal/fetch/xarticle.go)、[feed.go](../server/internal/fetch/feed.go)、[x_article_test.go](../server/internal/server/x_article_test.go)

---

## BUG-017 正文源名跳转源诊断、列表浏览位置返回/刷新后丢失

- 状态：已修复（本地测试通过；0.1.14 已打包并安装，真实浏览器待验收）
- 发现：2026-11-25
- 影响：正文顶部点击订阅源名称会离开阅读页进入源诊断；从源诊断页返回或刷新页面后，阅读列表中栏回到最初位置，用户中途滚动的位置丢失；部分源能恢复、部分不能。
- 根因：① 正文源名按钮固定 `navigate('/sources/{id}')`，与用户期望的「切换到该订阅源」不一致。② 滚动位置保存写在 `handleListScroll` 的「接近底部」分支之后，普通的中途滚动根本不会触发保存；同时组件卸载/刷新时没有立即落盘，400ms 防抖未触发就离开会丢掉最后位置。③ 恢复深位置时需要静默补页，补页会改变 `items.length`，而恢复 effect 把它列为依赖：effect 重跑时 cleanup 会 `cancel` 掉正在进行的恢复，再用 `restoredViewRef` 挡住重试。同会话已加载多页的源无需补页所以准确；刷新后只加载首屏的源必然补页，于是恢复失败或只剩 offset 粗定位。④ 路由卸载时 passive cleanup 阶段 DOM ref 已解绑，只能保存 offset，丢失视口顶部锚点。
- 修复：正文源名改为 `setFilter({ type: 'source', sourceId })` + `navigate('/')`，与侧栏切换源一致；源诊断仍可从设置 → 订阅源进入。滚动处理在接近底部判断之前记录位置并防抖保存；新增卸载与 `pagehide`/`visibilitychange(hidden)` 立即落盘，卸载时 DOM 已解绑则用滚动事件里记住的 offset 兜底，首屏加载/骨架屏期间不覆盖旧位置；搜索结果不属于稳定视图，滚动不写入视图位置。恢复 effect 的依赖改为 `hasItems` 布尔值，静默补页不再取消恢复；新增 `useLayoutEffect` 卸载保存，在 DOM 仍挂载时写入完整锚点；无锚点时若当前内容已能容纳保存 offset 就直接回退，不再把列表翻到底。
- 验证：`npm run typecheck`、`npm run test`（24 文件 / 103 项）、`npm run build` 通过；新增 ArticleList 回归用例：中途滚动保存、防抖未触发时卸载仍保存、搜索结果不覆盖视图位置、重新挂载后恢复保存位置、刷新后需要静默补页时仍能完成恢复（旧依赖下该用例失败）。
- 未验证：真实浏览器中从源诊断返回与整页刷新后的位置恢复观感。
- 关联：[ReaderPane.tsx](../web/src/components/reader/ReaderPane.tsx)、[ArticleList.tsx](../web/src/components/reader/ArticleList.tsx)、[ArticleList.test.tsx](../web/src/components/reader/ArticleList.test.tsx)

---

## BUG-016 获取全文后旧译文/旧摘要不失效，译文缺图且排版与原文不同

- 状态：已修复（本地测试通过；0.1.13 同版本重新打包并安装，真实环境待验收）
- 发现：2026-11-24
- 影响：文章原本有图片，切到译文后图片消失，排版也和原文不一致；摘要同样可能还是全文抓取前的旧内容。
- 根因：翻译只替换文本节点、图片和结构会原样保留；但 `ai_results` 缓存没有在全文替换后失效。`items.content_hash` 保存的是 Feed 内容哈希（用于下次刷新判断是否覆盖全文），全文抓取不能改它，因此旧译文仍通过 `translationCacheValid` 校验；摘要缓存更是完全不看正文版本。用户看到的是全文抓取前那份短摘要生成的旧译文。
- 修复：按需「获取全文」成功写入新 `content_html/content_text` 后，删除该条目的全部 `ai_results`（摘要与各语言译文），下次生成会基于新全文；不改 `content_hash`，不新增 schema。
- 验证：新增 `TestFetchItemFullTextOnDemand` 断言（预置旧摘要/旧译文 → 获取全文 → 详情不再返回 AI 结果、`ai_results` 计数 0）；`TestTranslationRewriteKeepsImagesAndStructure` 证明翻译重建会保留 `<img>`、`<figure>`、`<h2>` 和行内 `<strong>`；`go test ./...`、`go vet ./...` 通过。
- 未验证：重新打包安装后的真实浏览器中，获取全文 → 重新生成摘要/译文。
- 关联：[item_fulltext.go](../server/internal/server/item_fulltext.go)、[ai_translation_render_test.go](../server/internal/server/ai_translation_render_test.go)

---

## BUG-015 流式翻译输出时文字随机换行

- 状态：已修复（本地测试通过；0.1.13 已安装，真实环境待验收）
- 发现：2026-11-24
- 影响：翻译生成过程中，译文会在句子中间频繁换行，看起来像排版错乱；生成完成后恢复正常。
- 根因：后端按 HTML 文本节点逐段下发，前端把每个片段单独渲染成 `<p>`。BBC 等文章一个自然段常被行内链接、加粗拆成多个文本节点，流式预览便逐片段换行。
- 修复：新增 `joinTranslationSegments`，把已到达的片段按中文/英文边界拼成一段行内文本（中文片段之间不插空格，英文单词之间保留空格），最终完成后再用完整译文 HTML 替换。
- 验证：`translationStream.test.ts` 3 个用例、`npm run typecheck`、完整 Vitest 通过。
- 未验证：真实浏览器流式观感。
- 关联：[translationStream.ts](../web/src/utils/translationStream.ts)、[ReaderPane.tsx](../web/src/components/reader/ReaderPane.tsx)

---

## BUG-014 BBC 等全文抓取只显示图注、图片丢失

- 状态：已修复（本地测试通过；0.1.13 已安装，真实环境待验收）
- 发现：2026-11-24
- 影响：新闻类 RSS（如 BBC）获取全文后，图片位置只剩「Image caption,」或「Figure caption,」文字，图片本身不显示；媒体链接其实已经进入抓取结果。
- 根因：`SanitizeContent` 用 `doc.Find("source,picture").Remove()` 删除响应式图片，`<picture>` 整体被移除时连带删掉了作为回退的 `<img>`。另外 BBC 把「Image caption,」放在 `.visually-hidden` 中供读屏软件使用，清洗移除 class 后这段文字变成可见内容。
- 修复：只删除 `<source>`，并用 `Unwrap` 拆掉 `<picture>` 外壳保留 `<img>`；全文提取阶段删除 `.visually-hidden` / `.sr-only` / `*VisuallyHidden` 标签。
- 验证：新增 `TestSanitizeContentKeepsPictureFallbackImage`、`TestExtractArticleHTMLDropsVisuallyHiddenCaptionLabels`；真实 BBC 文章探针清洗后保留 3 张图、`Image caption` 标签消失；`ichef.bbci.co.uk` 图片实测 200 `image/jpeg`。
- 未验证：微服浏览器中经 `/media` 代理加载 BBC 图片。
- 关联：[feed.go](../server/internal/fetch/feed.go)、[fulltext.go](../server/internal/server/fulltext.go)

---

## BUG-013 长文章翻译报「AI 返回的译文段落数量不匹配」

- 状态：已修复（本地测试通过；0.1.13 已安装，真实环境待验收）
- 发现：2026-11-24
- 影响：BBC 等段落多、行内片段多的文章翻译常在中途失败；流式面板只显示已到达的部分译文，看起来像「部分失效」。
- 根因：固定 4 段/批且要求模型返回严格同数量数组。模型会合并或省略短片段；固定 `max_tokens: 1600` 也可能截断长批次。只要一批数量不等，整个翻译立即报错。
- 修复：提示词明确要求返回相同数量；按输入长度动态给输出预算（1600–4096 tokens）；批次数量不匹配时自动对半拆分重试，单段仍失败改用纯文本提示兜底；标题缺失时单独翻译标题。流式与非流式共用 `translateSegments`。
- 验证：新增 `TestTranslateBatchResilientSplitsOnParagraphMismatch`、`TestTranslationStreamRecoversFromParagraphMismatch`（模拟模型每批少返回一段、单段返回 0 段，最终仍生成并保存全部译文）；`go test ./...`、`go vet ./...` 通过。
- 未验证：真实 AI 供应商（尤其推理模型）下的失败率与总耗时。
- 关联：[ai.go](../server/internal/server/ai.go)、[ai_stream.go](../server/internal/server/ai_stream.go)

---

## BUG-012 X 头像在升级/手动刷新后又丢失

- 状态：已修复（本地测试通过；真实微服待验收）
- 发现：2026-11-24
- 影响：迁移/重启后 X 源头像再次丢失或变成空图标。根因有两层：启动时 `resetLegacyXSourceIcons` 每次重启删光所有 X 头像文件再惰性重取；手动刷新 `clearSourceIcon` 同样删文件。两条路径撞上 unavatar.io 间歇性失败 → 头像 404，失败标记还会挡住重试最长 1 小时。
- 修复（REQ-048）：头像文件常驻本地不再删除；每次 X 源抓取成功后台强制重取候选链并覆盖（成功→替换，失败→保留旧图）；手动刷新同样后台强制重取；启动清理逻辑移除（BUG-004 以来每次启动都会清，遗留缓存早已不存在，现在只会误伤）。测试：`TestForceRefreshSourceAvatar`（成功覆盖/失败保留）、`TestManualRefreshClearsIconCache` 语义更新、`TestFetchSourceKeepsXIconWhileRefreshing`。
- 关联：[icon.go](../server/internal/server/icon.go)、[REQ-048](requirements/REQ-048-x-avatar-persistence.md)

---

## BUG-011 手机端点分组 divider 打开的是「上次读的文章」，分组文章不含子分组

- 状态：已修复（本地测试通过；真实手机待验收）
- 发现：2026-11-24
- 影响：手机端订阅源页（`/subscribe`）点分组 divider，本应看到该分组全部文章，实际却打开了一篇文章（观感是「分组下随机一个订阅源」）。另外分组文章过滤只算直接挂在分组下的源，子分组的源被排除；桌面侧栏分组计数早已按子树聚合，点击后文章却只有直接源，两边不一致。
- 关联：[ReaderPage.tsx](../web/src/pages/ReaderPage.tsx)、[readerStore.ts](../web/src/stores/readerStore.ts)、[MobileSourcesPage.tsx](../web/src/pages/MobileSourcesPage.tsx)、[ArticleList.tsx](../web/src/components/reader/ArticleList.tsx)、[items.go](../server/internal/server/items.go)

### 根因

1. REQ-045 的「恢复最近文章」只在每次页面加载后的第一次 ReaderPage 挂载时执行（模块级 `restoredLastArticle` 标志）。当应用直接打开在 `/subscribe`（PWA 恢复上次 URL）时，第一次挂载恰好发生在点分组 → `navigate('/')` 的跳转上，恢复逻辑把上次读的文章 `navigate('/items/{id}')` 进来，手机端进入阅读模式，盖住了分组文章列表。该标志只挡「同一次加载内的第二次挂载」，挡不住「第一次挂载就是用户主动跳转」。
2. `queryItemsWithMode` 的 folder 过滤是 `s.folder_id = ?`（仅直接源），而侧栏 `folderStats`、mark-all-read、OPML 导出都已按子树展开。
3. 订阅源页 divider 是 12px 灰字 + 源数，无任何可点暗示；父分组若无直接源则整组不渲染，无法从手机端打开它。

### 修复

- readerStore 新增模块级 `filterChangedSincePageLoad`（`setFilter` 置位，导出 `hasFilterChangedSincePageLoad()`）；ReaderPage 恢复逻辑在该标志为真时跳过。用户先改过筛选（点分组/源、切 tab、命令面板、保存视图）说明本次导航有明确意图，不再抢跳上次文章；页面刷新落在 `/` 时仍按 REQ-045 恢复。
- `queryItemsWithMode` folder 过滤改为 `WITH RECURSIVE` 子树展开，与侧栏计数、全部已读、OPML 范围一致；新增 `TestItemsFolderFilterIncludesSubfolders`。
- 前端分组相关计数全部对齐子树：ArticleList 全部已读计数、订阅源页 divider 源数（含子分组）；父分组即使无直接源、只要子树里有源也渲染 divider。
- divider 增加右箭头图标（`chevron-right`）作为可点暗示；置顶/未分组仍为静态标题。

### 验证

- `go test ./... -count=1` 通过（含子树过滤新测试）；前端 `tsc --noEmit`、`vitest run`（22 文件/87 用例，含 MobileSourcesPage 分组跳转与子树计数、readerStore 筛选意图标志）、`npm run build` 通过。
- 待验收：真实手机上打开订阅源页点分组 → 直接显示该分组（含子分组）全部文章，不再打开上次的文章；刷新 `/` 仍恢复最近文章（REQ-045 回归点）。

---

## BUG-010 手动刷新/邮箱同步成功后条目列表不更新，邮件部分失败被静默

- 状态：已修复（本地测试通过；真实微服待验收）
- 发现：2026-11-24
- 影响：邮件、公众号等源点「立即刷新」后，后端实际抓取成功，但中栏列表不重新加载，新条目要等切换筛选或下次进入页面才出现，观感是「立即同步没反应，过一会儿定时同步才把内容带出来」。同时邮箱同步的文件夹级失败只写服务器日志，整体仍报成功，用户无法感知丢了一轮。
- 关联：[sourcesStore.ts](../web/src/stores/sourcesStore.ts)、[AppLayout.tsx](../web/src/components/layout/AppLayout.tsx)、[email_service.go](../server/internal/server/email_service.go)、[fetch_service.go](../server/internal/server/fetch_service.go)

### 根因

1. 前端条目列表只在筛选/搜索/已读过滤变化、批量已读、添加源成功时重新加载；`sourcesStore.refresh()` 与 `batchRefresh()` 只更新源状态和健康信息，从不调用 `loadItems`。AppLayout 的 60 秒页面可见轻刷新也只刷 sources + stats（REQ-040 契约），不刷条目。
2. 手动刷新与定时抓取在后端走完全相同的 `fetchSource` 路径，没有手动节流；因此「没反应」主要是前端列表未刷新，而非同步没执行。
3. 邮箱同步 `syncEmailMailbox` 把 `FetchNewEmails` 的文件夹告警只写日志；只要有一个文件夹成功就返回 nil，单封邮件解析/入库失败也只记日志并回退游标。整体表现为成功（fetch_logs 全是 ok/空 error），部分失败不可见。

### 修复

- `sourcesStore.refresh()` 成功（非 error）后派发 `rill:source-refreshed` 事件，`batchRefresh()` 批量完成后派发一次；AppLayout 监听该事件调用 `readerStore.loadItems(true)` + `loadStats()`。与既有 `rill:unauthorized` 事件同一模式，避免 store 循环导入。
- 邮箱同步成功但存在文件夹级失败（SELECT/SEARCH 失败、邮件解析失败、入库失败）时，摘要写入触发源当次 fetch_logs 的 `error` 列（`last_status` 保持 `ok`，不进「需关注」列表）；摘要每条截断 200 字符。
- 前端刷新 toast 在最新抓取日志带 error 文本时提示「内容已更新，但部分文件夹同步失败：…」（超 80 字符截断），完整摘要在源诊断页「最近抓取」说明列。

### 验证

- `go test ./... -count=1` 通过；新增 `TestApplyEmailSourceOKRecordsFolderWarnings`（有警告时 fetch_logs.error 落库、无警告为空）与 `TestTruncateEmailWarning`。
- 前端 `tsc --noEmit`、`vitest run`（84 用例）、`npm run build` 通过。
- 待验收：真实微服升级后，点「立即同步」邮件在当前视图立即出现；人为制造文件夹失败时诊断页抓取记录出现失败摘要、toast 提示部分失败。

### 遗留观察

- 公众号（微信读书通道）手动刷新「成功但 0 新条目」还有上游因素：微信读书收录滞后（[RSS-SOURCES](RSS-SOURCES.md) 已知限制）与 -2041 风控 4 小时全局冷却；本次修复让列表立即重拉，能消除「同步了却看不见」的部分，上游收录滞后仍需等待。

---

## BUG-009 X 转推被显示为订阅账号原创

- 状态：已修复（本地测试通过；真实浏览器待验收）
- 发现：2026-11-23
- 影响：`@imwritingbugs` 的 X 源出现 `@yang_mingshan` 的求职帖，列表只显示订阅源名称和原帖标题，看起来像订阅账号本人发布；打开原链接才发现是另一个账号。
- 关联：[RSS-SOURCES](RSS-SOURCES.md) §3.3.4、[x_repost.go](../server/internal/server/x_repost.go)、[items.go](../server/internal/server/items.go)、[ArticleRow.tsx](../web/src/components/reader/ArticleRow.tsx)

### 根因

1. FxTwitter 时间线按设计包含转推。JSON API 用 `reposted_by.screen_name = imwritingbugs` 标记该条为 `@imwritingbugs` 转推、`author.screen_name = yang_mingshan` 为原作者。
2. Rill 常规刷新走 `feed.xml`，RSS 只输出原帖的标题、正文和 `x.com/yang_mingshan/status/...` 链接，**不包含** `reposted_by`、`dc:creator` 或 `<author>`。
3. 列表只渲染 `item.source.name` 和标题，没有显示原作者；代码也未读取或推断转推信息。全量回补虽走 JSON API，但 `xTweetToItem` 同样忽略了 `reposted_by`。
4. 文档此前写「转推默认过滤」，但实现中并不存在过滤逻辑。

### 修复

- 新增 `xRepostAuthor`：对 Feed 域名为 `fxtwitter.com` / `fixupx.com` 的源（不依赖 `kind=x`，兼容把 Feed 地址直接当 RSS 添加的存量源），解析条目链接 `/{handle}/status/{id}`；链接作者与订阅 handle 不一致即判定为转推，返回原作者 handle。大小写不敏感；引用推文链接是源账号本人，不会误判。
- `ItemSummary` / `ItemDetail` 新增 `repost_author`，在列表查询、详情查询与状态更新响应中返回；识别在读取时完成，存量条目无需迁移或重抓。
- 前端列表、正文详情和专注阅读显示「转推自 @handle」。
- 同步修正 PRD / PDD / RSS-SOURCES 中「默认过滤」和「纯原创推文」的过期描述。

### 验证

- `go test ./... -count=1`、`go vet ./...` 通过；新增 `TestXRepostAuthor` 覆盖原创、转推、大小写、`fixupx.com`、非 X 源与第三方 X RSS，`TestXRepostAuthorExposedInItemAPI` 覆盖列表、详情与状态更新响应。
- 前端 `npm run typecheck`、`npm test -- --run`（21 文件/84 用例）、`npm run build` 通过；`ArticleList` 新增转推标注断言。
- 待验收：真实微服升级后，`@imwritingbugs` 的该条转推在桌面/移动端列表与详情中显示「转推自 @yang_mingshan」。

---

## BUG-008 部分邮件图片无法显示

- 状态：已修复（本地测试通过；真实邮件/浏览器待验收）
- 发现：2026-11-23
- 影响：部分邮件放行远程图片后仍有图片不显示或裂图；同批邮件中另一些来源（如招商银行）的图片正常。排除单一网络问题后，代码审计确认存在多处邮件 HTML 兼容性缺口。
- 关联：[REQ-041](requirements/REQ-041-newsletter-email-subscription.md)、[REQ-044](requirements/REQ-044-source-url-edit-and-email-image-allow.md)、[RSS-SOURCES](RSS-SOURCES.md) §2.17、[email.go](../server/internal/fetch/email.go)、[feed.go](../server/internal/fetch/feed.go)、[ArticleContent.tsx](../web/src/components/reader/ArticleContent.tsx)

### 根因

对照 `~/Documents/lzc-projects/AgentMail`（实际路径为 `~/Documents/gitlab-lzc-projects/lzc-projects/AgentMail`）的邮件阅读实现，Rill 的清洗与渲染链路丢掉了 AgentMail 会保留的邮件特性：

1. **内联 `style` 与 `background` 被清洗**：后端 `bluemonday.UGCPolicy()` 和前端 DOMPurify 都移除了 `style`、`background` 属性。邮件常用 `<table background=...>` 或 `style="background-image:url(...)"` 承载头图/横幅，这类图片因此完全消失；招商银行邮件若使用普通 `<img>` 则不受影响。
2. **`data:image/...;base64` 图片被丢弃**：`SanitizeContent` 只保留 http/https 图片，data URI 在进入媒体代理前就被移除。
3. **协议相对地址被丢弃**：`src="//cdn.example.com/a.png"` 没有显式 scheme，被 `isHTTPURL` 判为非 HTTP 后删除。
4. **只写在 `srcset` 的图片被丢弃**：清洗时移除 `srcset`，但没有先取其中的首个候选地址。
5. **Content-Type 标错的内联图未被识别**：部分邮件把 CID 图片标成 `application/octet-stream`，原逻辑只接受 `image/*`，导致 `cid:` 引用无法替换。
6. **放行后强制直连原图**：即使 `/media/{token}/{hash}` 代理可用，也会改为加载原始 URL；遇到 http 混合内容、Referer 防盗链、浏览器侧拦截时会失败，且没有回退。
7. **2026-11-23 进一步定位（真实邮箱库）**：现有邮箱源有 21 封邮件，其中 16 封含 `<img>`，但只有 1 封带 `data-remote-src`；这些邮件的图片地址大量是 `/media//{hash}`（token 为空）。根因是 `emailTargetSource` 对已存在的邮箱源只调用 `scanSource`，后者不加载 `feed_token`，导致新邮件/旧邮件都以空 token 生成媒体地址；同时 `decorateEmailImageAttrs` 只认当前 token 前缀，无法为 `/media//` 回填 `data-remote-src`。前端因此 `remoteCount=0`，既没有「N 张远程图片已拦截」提示，也没有「显示图片」入口，图片请求 `/media//...` 直接 404。招商银行邮件已带 `data-remote-src`，所以能看到 26 张图片的提示。

### 修复

- 新增邮件专用 `SanitizeEmailContent`：保留安全的内联样式、`background`、表格布局标签、字体标签与 `data:image/...;base64`；仍移除脚本、事件属性、iframe 等危险内容。非邮件文章继续使用原有更严格的清洗。
- 协议相对图片地址补全为 https（或跟随 Feed 的 http scheme）；`srcset` 无 `src` 时取首个候选；CID 图片按内容嗅探识别，兼容错误 Content-Type。
- 前端邮件 DOMPurify 同步允许安全的样式/背景属性；背景图纳入“远程图片已拦截”计数，未放行时移除 `background` 与 `background-image`，放行后恢复。
- 放行后优先保留 `/media` 代理地址，图片加载失败（error 或已失败）时再回退到 `data-remote-src` 原图，兼顾混合内容、Referer 防盗链和代理抓取失败。
- 修复邮箱源读取路径：`emailTargetSource` 对已存在源也返回 `sourceInternal`，确保 `feed_token` 被加载；详情读取时把历史 `/media/{任意 token}/{hash}` 修正为当前源 token，并从 `media_json.images` 回填 `data-remote-src`。列表封面改用修复后的 HTML。

### 验证

- `go test ./... -count=1`、`go vet ./...` 通过；新增 `TestBuildEmailFeedItemKeepsRichEmailMarkup` 覆盖 style/background、data URI、srcset 与协议相对地址，`TestEmailTargetSourceKeepsFeedToken` 覆盖已存在邮箱源的 token，`TestGetItemRepairsLegacyEmailMediaToken` 覆盖历史空 token 与 `data-remote-src` 回填。
- 真实库审计：邮箱源 21 封邮件、16 封含图、65 个媒体 hash 均为 `pending`；修复后详情读取会使用当前源 token 并恢复放行提示。
- 前端 `npm run typecheck`、`npm test -- --run`（21 文件/83 用例）、`npm run build` 通过；`ArticleContent` 用例覆盖背景图拦截/放行、代理优先与失败回退。
- 待验收：用户实际无法显示的那封邮件在浏览器中的表现、data URI 大图、背景图与混合内容场景。

## BUG-007 部分 X 源头像显示为旧照片 / 错误人物

- 状态：已修复（本地测试通过；真实微服与浏览器待验收）
- 发现：2026-11-22
- 影响：例如 `@poteto` 的当前头像是插画女性，Rill 侧栏却显示一张旧照片；部分 X 账号的 Feed 频道图长期不更新，导致看起来像另一个人。
- 关联：[RSS-SOURCES](RSS-SOURCES.md) §3.3.2、[icon.go](../server/internal/server/icon.go)、BUG-004

### 根因

X 源的头像候选链把 Feed 的 `<image>`（`sources.icon_url`）放在第一位。FxTwitter 的频道图会停留在旧头像：

- 2026-11-22 实测 `https://fxtwitter.com/poteto/feed.xml` 返回
  `pbs.twimg.com/profile_images/2069439174059364352/...`（旧照片）；
- `https://api.fxtwitter.com/poteto` 的 `avatar_url` 为
  `pbs.twimg.com/profile_images/2093473719830315008/...`（当前插画）；
- `https://unavatar.io/x/poteto` 返回的字节与当前 `pbs` 400x400 头像一致（38,024 bytes）。

旧候选顺序先缓存 Feed 旧图，unavatar 永远不会被尝试；图标文件缓存 7 天，X 源仅在抓取后按 6 小时失效，期间一直显示旧头像。重启启动清理可删除旧缓存，但重新请求仍会再次命中 Feed 旧图。

### 修复

- X 源头像候选顺序改为：`unavatar.io/x/{handle}` → Feed `<image>` 降级；非 X 源保持原 Feed 图标 → 站点 icon → favicon 链。
- 沿用既有缓存清理：启动时清除全部 X 源图标；抓取成功后 X 图标超过 6 小时失效；手动刷新源立即清缓存。升级重启或手动刷新后，旧头像会被替换为当前头像。
- 新增 `TestXIconPrefersCurrentAvatarOverStaleFeedImage`，并更新候选顺序断言。

### 验证

- `go test ./internal/server -run 'TestXIcon|TestSourceIconUnavatarFallback|TestManualRefreshClearsIconCache' -count=1` 通过。
- 待验收：微服出口下 `unavatar.io/x/poteto` 的实际返回、升级后旧缓存清理、浏览器与移动端头像显示。

## BUG-006 邮件订阅：源名/分组不同步、嵌套文件夹路径打不开、测试成功后仍需刷新

- 状态：已修复（本地测试通过；真实邮箱/微服待验收）
- 发现：2026-11-21
- 影响：① 连接测试成功后，「需关注」里的邮件源要刷新页面才消失；② 第二个邮箱填写文件夹 `Email` 报 `IMAP NO [NONEXISTENT] Folder not exist!`；③ 聚合箱源始终叫「邮件收集箱」且显示「未分组」，即使填写了邮箱文件夹；④ 分组只能从已有列表选择，不能直接新建。
- 关联：[REQ-041](requirements/REQ-041-newsletter-email-subscription.md)、[PDD](../PDD.md) §7.7、[RSS-SOURCES](RSS-SOURCES.md) §2.17

> 2026-11-21 后续改造：本功能已从「邮件订阅」改为「邮箱自动同步」，删除 IMAP 文件夹参数，自动遍历所有可同步文件夹且不再按文件夹自动分组。下面第 2/3 条的文件夹路径解析与自动分组已不再适用；测试连接实时刷新、源名 = 邮箱账号、新建分组仍保留。

### 根因

1. **前端没有刷新源列表**：`POST /settings/email/test` 成功时后端已清除该账号源的 `last_status/last_error` 并安排立即重试，但设置页只弹提示，`useSourcesStore` 仍持有旧的 `last_status=error` 数据，所以侧栏「需关注」不会消失，直到整页刷新重新请求 `/sources`。
2. **文件夹按显示名而不是 IMAP 完整路径 SELECT**：客户端常把子文件夹显示为 `Email`，服务器 `LIST` 返回的却是 `其他文件夹/Email`（分隔符由服务器决定，部分账号是 `.`）。`SELECT Email` 必然 `NONEXISTENT`；参考 `AgentMail`（ImapFlow）也是始终使用 `item.path`。
3. **源名与分组只在首次创建时写入**：`ensureEmailSources` 只在聚合源不存在时创建，已存在的源不会更新 `name/folder_id`；源名硬编码为「邮件收集箱」，未使用邮箱账号。设置里的 `folder_id` 对已存在的源不生效，于是显示「未分组」。
4. **设置页分组只能选已有项**：没有复用添加源弹窗的「新建分组」交互。

### 修复

- 测试连接成功后，前端先落库当前配置与授权码，再 `useSourcesStore.load(true)`；后端已重置的健康状态立即反映到侧栏，「需关注」实时消失。
- `fetch.selectMailbox`：先按原值 SELECT；`NONEXISTENT` 时 `LIST` 一次，按「大小写不敏感完整路径 → 唯一叶子名」重试；同名叶子有多个时明确报错并列出候选，不猜测。`LIST` 结果跳过 `\Noselect` 并排序，设置页用作文件夹候选。
- 文件夹输入改为可编辑下拉（datalist）：连接测试/「获取文件夹列表」后可直接选择服务器返回的完整路径；手填 `Email` 且存在唯一 `其他文件夹/Email` 时自动改成完整路径。
- 聚合箱源名改为邮箱账号；`ensureEmailSources` 对已存在的聚合源同步 `name/folder_id/refresh_seconds`，旧名「邮件收集箱」自动改为账号名。应用启动时执行一次 `normalizeEmailSources`，只补空名称/未分组，不覆盖用户手动改名或移动。
- 未显式选择分组时按邮箱文件夹自动分组：`INBOX` → 「邮件」，`其他文件夹/Email` → 「Email」；分组不存在时自动创建。显式选择的 `folder_id` 优先；已存在但未分组的邮件源也会归入该分组。
- 设置页「新源归入分组」复用添加源弹窗的交互：下拉选择 + 「新建分组」内联创建；默认项为「自动 · 按邮箱文件夹分组」。

### 验证

- `TestResolveMailboxName`（完整路径/唯一叶子/歧义拒绝/跳过 `\Noselect`）、`TestEmailFolderGroupName`、`TestEmailSettingsPatchValidationAndRedaction`（聚合源名 = 账号、INBOX → 「邮件」分组、改为 `其他文件夹/Email` 后源同步迁移到「Email」分组）通过；`go test ./...`、`go vet ./...` 全绿。
- 前端 `EmailSettings.test.tsx` 7 项通过（测试成功后 `saveNow` + `load(true)`、手填叶子名解析为完整路径）；全量 73 项 Vitest、`tsc -b` 通过。
- 待验收：真实第二个邮箱的嵌套文件夹抓取、微服侧栏「需关注」实时消失、自动分组与新建分组在真机上的观感。

## BUG-005 邮件订阅「测试连接」一直转圈 / 误报网络问题

- 状态：已修复（本地测试通过；微服实机待验收）
- 发现：2026-11-21
- 影响：邮件订阅填写服务器与授权码后，点击「测试连接」长时间停留在「正在测试」，或最终报网络错误，但浏览器访问外网正常。
- 关联：[REQ-041](requirements/REQ-041-newsletter-email-subscription.md)、[PDD](../PDD.md) §7.7

### 根因（2026-11-21 用真实 QQ 邮箱复现）

1. **客户端在读到服务器问候（greeting）之前就发送了 `LOGIN`**：go-imap v2 的命令不等待 `WaitGreeting()`。QQ 邮箱会丢弃 greeting 之前流水线发送的 LOGIN，客户端发完命令后收不到任何响应直至超时——表现为「网络问题」，但网络完全正常（手工 TLS 连接同一账号 1 秒内登录成功）。抓包对比确认：Go 客户端 `> T1 LOGIN ...` 后才 `< * OK ... ready`，随后无响应。
2. **QQ 返回的 `ENVELOPE` 不符合库解析假设**：`FETCH ... ENVELOPE` 报 `in envelope: expected ')', got "z"`。Rill 只需要原始 MIME（自己解析信头），ENVELOPE 是多余依赖。
3. 附带问题：`LOGIN` / `LIST` 的 `Wait()` 没有超时，服务器不响应时永久挂起；IMAP 拨号没有复刻 `fetch.Client` 的 IPv4 优先（微服 DNS 假 IPv6 会卡满拨号超时）。

### 修复

- `dialIMAP` 在登录前调用 `client.WaitGreeting()`；问候异常时明确报错。
- `FETCH` 去掉 `Envelope`，只取 `UID` + `BODY.PEEK[]`。
- `dialIMAP` 增加看门狗 goroutine：ctx 结束立即关闭连接，所有在途命令以错误解除阻塞；测试连接整体 12s、邮件拉取/标已读整体 60s。
- `dialIMAPAddr` 复刻 `fetch.Client` 的 IPv4 优先解析与逐地址拨号。
- 前端测试请求 15s `AbortSignal.timeout` 兜底；超时显示「测试超时：服务器无响应」。
- `/api/v1/healthz` 增加 `version`，便于确认微服实际运行版本。

### 验证（真实 QQ 邮箱，只读）

- 登录 + 文件夹列表：**393ms**，7 个文件夹（含中文文件夹 `其他文件夹/QQ邮件订阅`，UTF-7 编码正常）。
- INBOX 未读拉取：5 封 / **1.46s**；解析出中文标题、RFC 3339 时间、正文与内联图（1 和 7 张），纯文本邮件走降级。
- 未对真实邮箱执行 `STORE +FLAGS (\Seen)`（避免改动用户邮箱）；该命令为 IMAP 标准操作，由单测覆盖调用路径。
- `go test ./...`、`go vet ./...`、前端 `tsc -b` + 70 用例通过。

## BUG-003 小宇宙 / Apple Podcasts 源同步报「响应 Content-Type 不是 Feed：text/html」

- 状态：已修复（本地测试通过；微服实机降级待验收）
- 发现：2026-11-21
- 影响：`feed_url` 为 `https://feed.xyzfm.space/{token}` 的订阅源（含经 Apple Podcasts 解析创建、feedUrl 由小宇宙托管的节目）抓取失败，报「响应 Content-Type 不是 Feed：text/html」。
- 关联：[RSS-SOURCES](RSS-SOURCES.md) §2.11、[PDD](../PDD.md) §7.5

### 根因

2026-11-21 实测：`feed.xyzfm.space` 对非白名单出口 IP 返回 302（响应头 `X-Tengine-Error: denied by IP ACL = not in whitelist`），跳转到一个 **HTTP 200 的 HTML 拒绝页**（`other-qiniu.jellow.site/...html`）。小宇宙官方分发 Feed 上游加了 IP 白名单，与 User-Agent 无关（ApplePodcasts/Overcast/浏览器 UA 均被拒）。Rill 客户端跟随重定向拿到 200 HTML，于是报成 Content-Type 错误，掩盖了真实原因。本机用 4 种 UA 复现全部 302 拒绝；Apple iTunes Lookup 返回的 `feedUrl`（如「忽左忽右」→ `feed.xyzfm.space/cv4bkgpuglwp`）同样命中，两个报错同根因。

### 修复（2026-11-21 第二轮，按用户要求改为「自动替换订阅方式」而非降级报错）

首轮修复只是抓取期降级，Apple 解析创建的源（site_url 是 Apple 页面）无法恢复 pid，仍然报错。第二轮改为**永久替换**：

- pid 恢复两条路径：① `site_url` 是小宇宙节目页（token 建源时由 Feed 内容写入）；② **从条目反查**——分发 Feed 可用期间入库的单集链接（`xiaoyuzhoufm.com/episode/{eid}`）取最新一条，抓单集页 `__NEXT_DATA__` 拿到所属节目 pid（覆盖 Apple 解析源）。
- 恢复成功后**改写源本身**：`feed_url` → `xiaoyuzhou://podcast/{pid}`、`site_url` → 节目页、备注「已自动改用小宇宙页面抓取（最近 15 条；原分发 Feed 被上游 IP 白名单拒绝）」；随后立即按页面适配器抓取。此后不再请求被拒的 Feed；若上游恢复也不回切（页面源稳定可用）。
- 已存在同一节目的页面源时拒绝替换并提示，避免双源。
- `fetch.FetchFeed` 的 Content-Type 错误保留重定向目标提示；pid 仍无法恢复的源报「无法自动恢复小宇宙节目 ID」。

### 第三轮修复（2026-11-21，用户实测仍报错）

用户实测 0.1.10 后同一源仍报「响应 Content-Type 不是 Feed…」，排查发现恢复流程写在了 `if fetchErr != nil` 失败分支内部：替换成功、页面抓取也成功之后，代码仍沿失败分支继续执行 `recordFetchFailure` 并返回 502，所以当次刷新必然报错，只有下一次调度才恢复。已把恢复流程前移到失败处理之前，成功即走正常入库路径；失败信息区分「无法恢复 pid」与「已迁移但节目页暂时不可访问」。真实网络验证：Feed 被拒 → 条目反查 pid → `feed_url` 改写 → 页面抓取 `status=ok`、12 条。新增 `TestFetchSourceXiaoyuzhouReplacesAndSucceeds` 回归。

### 验证

- `TestIsXiaoyuzhouFeedURLAndPidRecovery` / `TestXiaoyuzhouFeedAutoReplaceViaEpisodeItems`（Apple site_url + 条目反查 → DB 中 feed_url 被改写）/ `TestXiaoyuzhouFeedAutoReplaceViaSiteURL` / `TestXiaoyuzhouFeedReplaceRejectsDuplicate` / `TestFetchFeedRedirectToHTMLHint` 通过；`go test ./...` 全绿。
- 待验收：微服上 Apple 解析的小宇宙源下次调度后 feed_url 自动变为 `xiaoyuzhou://podcast/{pid}`、备注更新、内容恢复。

## BUG-004 部分 X 作者订阅源头像显示失败（C1ownhjj、HiTw93 等）

- 状态：已修复（本地测试通过；微服实机待验收）
- 发现：2026-11-21
- 影响：部分 X 源头像不显示（回退首字母占位）。
- 关联：[RSS-SOURCES](RSS-SOURCES.md) §3、[PDD](../PDD.md) §11

### 根因

X 头像链路依次尝试：Feed `<image>`（`pbs.twimg.com`）→ `x.com` 页面 icon → `x.com/favicon.ico` → `fxtwitter.com/favicon.ico`。微服出口若无法直连 `pbs.twimg.com` / `x.com`（X 系域名在部分国内网络不可达；`fxtwitter.com` 走 Cloudflare 可达，Feed 本身能抓），前三个候选全部失败且每个候选超时 15s，整条链最长约 60s，浏览器等待期间即判定失败；最终要么拿到对所有 X 源相同的 fxtwitter 站点图标，要么写入失败标记。本机直连 `pbs.twimg.com` 返回 200 `image/jpeg`，失败仅发生在微服出口网络。

### 修复（2026-11-21 第二轮补：失败标记拦截重试）

首轮修复漏了一个环节：图标失败标记（`.failed` 文件，TTL 1h）在升级后依然存在，`refreshSourceIcon` 会直接拒绝重试——用户「刷新源」也无效，因为刷新不清除标记。

- X 源（`fxtwitter.com/{handle}/feed.xml`）头像候选链在 Feed 图标之后插入 `https://unavatar.io/x/{handle}`（第三方聚合服务；实测 C1ownhjj / HiTw93 均返回 200 `image/jpeg` 真实头像，字节数与 pbs 原图一致），置于 x.com 站点探测之前。
- 图标候选级超时收敛为 6s：被墙候选不再拖死整条链。
- **`fetchSource` 成功后清除该源的头像失败标记**：源刷新/调度抓取成功即让下一轮图标请求立即用新候选链重试，用户无需等 1 小时。
- 已知取舍：unavatar.io 是第三方依赖；unavatar 找不到头像时返回其占位图，与首字母回退二选一。

### 第三轮修复（2026-11-21，用户实测仍不显示）

前两轮忽略了**服务端图标缓存**：升级前成功缓存的通用 fxtwitter 站点图标会按 7 天 TTL 一直复用，候选链更新后也不会重抓；同时浏览器端 `max-age=604800` 会继续使用旧响应。修复：① 图标响应改为 `Cache-Control: no-cache`，浏览器每次回源验证（304 仍走本地缓存，开销可忽略）；② X 源在每次抓取成功后，把超过 6 小时的旧图标文件删除，下一轮图标请求自动重走候选链（pbs → unavatar → 站点图标）；③ 保留失败标记清除。新增 `TestFetchSourceInvalidatesOldXIcon`。若微服容器到 `pbs.twimg.com` 与 `unavatar.io` 均不可达（浏览器能访问不代表容器能访问），则仍只能回退首字母——需另行配置容器出站代理，这一点不再隐瞒。

### 第四轮修复（2026-11-21，用户反馈「还是蓝鸟旧头像」）

下载候选图片逐一核对确认：`fxtwitter.com/favicon.ico` 是 32×32、中心 `rgb(29,155,240)` 的 Twitter 蓝鸟图标；`unavatar.io/x/C1ownhjj` 与 `pbs.twimg.com` 原图字节完全一致（8952 bytes，真实头像）。用户看到的就是旧候选链最终缓存的 fxtwitter 站点 favicon。根因有二：① X 源候选链仍包含站点 favicon，头像全部失败时会缓存蓝鸟；② 旧缓存文件在 7 天 TTL 内继续复用，6 小时失效规则只在抓取成功时触发且按 `kind=="x"` 判断（URL 直加的 X 源 `kind=rss` 不命中）。

修复：
- X 源（按 host 判断 `fxtwitter.com/api.fxtwitter.com/fixupx.com`，兼容 `kind=rss`）候选链**只保留真实头像**：Feed `<image>`（pbs）→ `unavatar.io/x/{handle}`；不再尝试 `x.com` 页面与站点 favicon，失败时回退首字母而不是蓝鸟。
- 应用启动时删除所有 X 源的旧图标缓存与失败标记（一次性清掉历史蓝鸟）。
- 抓取成功后的 6 小时失效规则改为按 host 判断。

### 第五轮修复（2026-11-21，用户反馈「点刷新只刷内容不刷头像」）

刷新入口（工具栏/右键）只调用 `POST /sources/{id}/fetch`，服务端不清理图标缓存，前端 `<img>` 地址不变、`broken` 状态也不重置——所以头像永远停在旧图。修复闭环：
- 手动刷新成功后，服务端删除该源的图标缓存文件与失败标记（`clearSourceIcon`）。
- 前端 `SourceIcon` 用 `last_fetch_at` 作为图标 URL 的版本参数（`?v=`），刷新后 URL 变化强制浏览器重新请求；同时 `useEffect` 重置 `broken`，避免一直显示首字母。
- 图标候选全部失败时，服务端日志记录每个候选的失败原因（域名 + 错误），便于确认容器出口到 pbs/unavatar 的连通性。
- 注：普通抓取更新 `last_fetch_at` 也会让图标 URL 变化，但服务端有缓存时只是本地文件读取，开销可忽略。

### 验证

- `TestManualRefreshClearsIconCache`（刷新 → 缓存/失败标记清除 → 下次图标请求经 unavatar 重新缓存）、前端 `SourceIcon` 2 个用例（URL 版本参数、失败后刷新重试）通过。
- 待验收：微服上点一次刷新，C1ownhjj 头像应立即重新加载；若仍失败，服务端日志会打印具体候选失败原因。

- `TestXIconCandidatesExcludeSiteFavicons`（X 候选只有 pbs + unavatar，无 favicon；普通源保留 favicon 链）、`TestResetLegacyXSourceIcons`（启动清理 X 图标与标记，非 X 不动）、`TestFetchSourceInvalidatesOldXIcon`（X 域名抓取成功 → 6h 旧图标删除）通过；`go test ./...` 全绿。
- 待验收：微服启动 0.1.13 后刷新页面，C1ownhjj / HiTw93 显示真实头像。

### 验证（前两轮）

- `TestSourceIconUnavatarFallback` / `TestFetchSourceClearsIconFailureMarker`（旧标记 → fetchSource 成功 → 标记清除）通过；`go test ./...` 全绿。
- 待验收：微服上刷新 X 源后 C1ownhjj / HiTw93 等源头像实际恢复显示。

## BUG-002 公众号正文图片显示「此图片来自微信公众平台未经允许不可引用」

- 状态：已修复（本地测试通过；真实浏览器/存量文章待验收）
- 发现：2026-11-13
- 影响：微信读书通道抓取的公众号文章，正文图片在 Rill 中显示为微信防盗链占位图，正文文字正常。
- 关联：[REQ-034](requirements/REQ-034-weread-only-channel.md)、[RSS-SOURCES](RSS-SOURCES.md) §4.6、[PDD](../PDD.md) §4.2

### 根因

`mmbiz.qpic.cn` 按 `Referer` 做防盗链。浏览器在 Rill 页面里直接请求远程图片时会带上 Rill 域名 Referer，微信返回 140×140 的「未经允许不可引用」占位图；服务端或无 Referer 请求返回原图。

2026-11-13 用同一张真实公众号图片复现：

| 请求 | 结果 |
|---|---|
| 无 Referer | 200，557,304 bytes，1080×508 原图 |
| `Referer: https://rill.example/` | 200，2,090 bytes，140×140 占位图 |
| `Referer: https://mp.weixin.qq.com/` | 200，557,304 bytes，1080×508 原图 |

此外，微信读书正文路径此前把 `#js_content` 原样入库，图片仍指向 `mmbiz.qpic.cn`，没有像 RSS 正文那样改写为 `/media/{token}/{hash}`，也没有登记 `media_cache`。

### 修复

- 前端正文渲染统一给 `<img>` 加 `referrerpolicy="no-referrer"`；存量远程图片无需重新抓取即可正常显示。与 lazycat-search 的正文图片处理一致。
- 微信读书正文改为复用 `fetch.SanitizeContent`：图片重写为 `/media/{token}/{hash}`，原图登记 `items.media_json` 与 `media_cache`，由服务端无 Referer 下载并缓存。
- 后端清洗后的 `<img>` 同时写入 `referrerpolicy="no-referrer"`，覆盖 RSS、全文抓取与公众号正文。

### 验证

- `go test ./internal/fetch ./internal/server -run 'TestWeread|TestWechatSourceFetchesViaWeread|TestFetch' -count=1` 通过。
- `npm run test -- --run src/components/reader/ArticleContent.test.tsx` 通过（含远程微信图片 no-referrer 用例）。
- 待验收：真实浏览器打开存量公众号文章、新抓取文章图片落盘与 `/media` 缓存。

## BUG-001 外部公众号添加后内容不同步（200013）

- 状态：已以通道收敛方式终结（2026-11-03 DEC-024/REQ-034 移除微信后台链路；微信读书为唯一通道，本地 httptest 通过，真实扫码与外部号抓取待验收）
- 发现：2026-11-03
- 影响：内置公众号链路添加的**非当前登录后台管理的公众号**（如「二哥狗腿子」）可创建源，但首次与后续抓取均失败，阅读器无内容。
- 关联：[REQ-026](requirements/REQ-026-wechat-builtin-core.md)、[REQ-028](requirements/REQ-028-wechat-search-and-x-fallback.md)、[RSS-SOURCES](RSS-SOURCES.md) §4.4、DEC-018

### 现场

- 源 `id=13`：`kind=wechat`、`feed_url=wechat://MzUxNzAzMTU4OQ==`、`name=二哥狗腿子`。
- `sources.last_status=error`，`last_error=公众号接口触发频率限制，请稍后重试`，`initial_fetched=0`，`fail_count=2`，items 为 0。
- 日志：`initial source fetch failed`、`scheduled fetch failed`，错误均为 `fetch_failed`。

### 复现与证据

同一份真实微信后台会话（2026-11-03，Rill 微服数据副本）直接请求微信接口：

| 目标 | 接口 | 结果 |
|---|---|---|
| 当前后台管理的「吃遍全国汉堡」`gh_3df5c6b01cc2` | `appmsgpublish` | `ret=0`，返回文章列表 |
| 「二哥狗腿子」`MzUxNzAzMTU4OQ==` | `appmsgpublish` | `ret=200013`，`freq control` |
| 「少数派」`MzU4Mjg3MDAyMQ==` | `appmsgpublish` | `ret=200013`，`freq control` |
| 「晚点LatePost」`MzU3Mjk1OTQ0Ng==` | `appmsgpublish` | `ret=200013`，`freq control` |
| 「二哥狗腿子」 | `searchbiz` | `ret=0`，能搜索到 fakeid |

结论：`searchbiz` 搜索外部公众号正常，但跨公众号文章列表接口从 2026-07 起对第三方/非本后台管理的账号收紧，`200013` 不再只是可等待恢复的累计频控。当前会话的 `switchacct` 只返回「吃遍全国汉堡」，因此「二哥狗腿子」不能通过内置后台链路抓取。

参考：<https://lovstudio.ai/blog/wechat-cross-account-index-ret-200013-2026>（2026-08-01，记录了同期多个独立项目的首屏 `200013` 与“搜索/单篇成功、列表失败”现象）。

### 根因

1. 产品把 `searchbiz` 能搜到等同于 `appmsgpublish` 能列出文章，误把外部账号加入 `wechat://` 源。
2. Rill 把所有 `200013` 都当作源级短期频控，只对当前源退避，未在创建或抓取前校验账号是否属于当前后台。
3. 外部账号没有可用内容源时，UI 仍显示“等待首次抓取”，用户会误以为稍后会同步。

### 修复

- 抓取前校验 `wechat://<fakeid>` 必须在当前 `session.Accounts` 中；否则快速失败，不再请求微信。
- 搜索只返回当前后台可管理的公众号；外部账号返回 `wechat_account_unmanaged` 与可操作说明。
- 文章链接解析出的账号按 fakeid/名称映射到当前后台账号；外部账号同样拒绝。
- 同一微信会话串行抓取并保持 1 秒请求间隔；真实 `200013` 触发会话级 30 分钟冷却，避免多个公众号源放大限流。
- 错误文案改为“平台列表能力受限/频控”，不再承诺稍后自动恢复。
- 新增微信读书扫码双通道：外部账号在 WeRead 已连接时可直接创建并抓取；详见 [REQ-033](requirements/REQ-033-weread-dual-channel.md)。
- 现有源不自动删除；用户可在确认后删除或等待 WeRead 通道验收。
- LPK `0.1.1` 已重新打包（sha256 `4defdb9e1d297b401ddb39de66a70b2db44d8a8bde22d81fa2e9677cd4ed84df`），未安装。

### 后续

- 2026-11-03 终结方式：用户确认后台通道「只能查看自己公众号没意义」，随 DEC-024 移除微信后台链路与 sidecar；`wechat://` 源统一走微信读书通道，未收录公众号走 BestBlogs 目录或文章链接（公开页提取 `biz`）。原「抓取前自有账号校验/会话冷却」逻辑随链路一并删除。
- 2026-11-03 尝试评估已安装的 WeRSs：源码显示其 `search`/`web`/`app`/`api` 模式仍调用 `mp.weixin.qq.com/cgi-bin/searchbiz`、`appmsgpublish`、`appmsg`，不是微信读书链路；其 `/mps/search/二哥狗腿子` 当前返回 `50001`，日志为 `200003 invalid session`，且两个 Feed 的文章数均为 0。因此切到这套 WeRSs 不能解决外部账号 `200013`。
- 真实浏览器 UI、真机部署与修复后抓取验证待做。

## BUG-026 拖拽调整订阅源顺序不动

- 日期：2026-12-17
- 状态：已修复（本地验证；真实浏览器待复验）
- 现象：侧栏源树与「设置 → 订阅源」拖拽订阅源后仅提示「订阅源顺序已更新」，显示顺序不变。
- 根因：`sourcesStore.moveSource` 成功后只按 ID 就地替换 PATCH 返回的源对象，本地 `sources` 数组顺序未变；侧栏 `rowsForFolder` 与设置列表 `filtered` 都按数组顺序渲染，不读 `sort` 字段。
- 修复：替换后按 `(sort, name, id)` 重排本地数组（与后端 `ORDER BY s.sort, s.name NOCASE, s.id` 一致）；新增 `sourcesStore.move.test` 回归例断言本地数组顺序变化。
- 影响：REQ-057 拖拽排序在 0.1.27 首次打包中实际无效；同版本重打修复。

---

## BUG-027 Apple Podcasts 添加的小宇宙托管节目一直报「分发 Feed 被上游 IP 白名单拒绝」

- 日期：2026-12-30
- 状态：已修复并验证（本地单测 + live 解析通过；0.1.27 同版本覆盖安装后，存量源 62 于 03:58:02Z 自动改写为页面源并抓到 15 条）
- 现象：从 Apple Podcasts 添加由小宇宙托管分发的节目后，源每 15 分钟抓取失败，错误为「小宇宙分发 Feed 被上游 IP 白名单拒绝（denied by IP ACL），且无法自动恢复小宇宙节目 ID」。微服实例源 62（`九段琦谈`，2026-12-30 02:37 由 Apple 目录创建）0 条目、`fail_count=5`。
- 根因：`feed.xyzfm.space/{token}` 对所有非白名单出口返回 302 `X-Tengine-Error: denied by IP ACL`（2026-12-30 在微服出口复测一致，与 2026-11-21 BUG-003 同一上游策略）。既有自愈只从 `site_url`（小宇宙节目页）或历史条目里的单集链接反查 pid；Apple 解析创建的源 `site_url` 是 `podcasts.apple.com`，且在 Feed 已被拒之后创建、0 条目，两条恢复路径都没有 pid，只能持续报错。解析器 `resolveAppleByID` 也不识别 `feed.xyzfm.space`，仍返回注定失败的 Feed 候选。
- 修复：Apple Podcasts 节目页会公开「节目网站」链接（`https://www.xiaoyuzhoufm.com/podcast/{pid}?utm_source=rss`）。新增 `xiaoyuzhouPidFromApplePage`：请求 `podcasts.apple.com/cn/podcast/id{showID}?uo=4`，提取页面中的小宇宙节目链接并抓取小宇宙节目页、按播客标题校验后返回 pid（防止正文里偶然出现的其他节目链接误判）。
  - `resolveAppleByID`：`feedUrl` 为 `feed.xyzfm.space/` 时先反查 pid，命中直接返回 `xiaoyuzhou://podcast/{pid}` 页面源候选（`partial=true`，最近 15 条），避免创建必失败的源；反查失败仍保留原 Apple feed 候选。
  - `replaceXiaoyuzhouFeedSource`：site_url 为 Apple 页面时新增 Apple 节目页反查路径；存量源下次抓取失败即自动永久改写为页面源并恢复入库，无需手动重建。
- 实测证据（2026-12-30）：微服出口 `feed.xyzfm.space/xr3lnmvd8f7t` → 302 `denied by IP ACL`；`www.xiaoyuzhoufm.com/podcast/5f0e5de46d76607427dc3f19` → 200，标题与 Apple 节目名一致；Apple 节目页 `podcasts.apple.com/cn/podcast/id1523280385?uo=4`（约 531 KB，约 2.9s）含「节目网站」链接指向上述 pid。另一个 Apple 节目 `id1651572616` 同样从 Apple 页反查到 `xiaoyuzhou://podcast/634270332a992d56e91e5892`，live 解析返回页面源且页面标题匹配。
- 验证：新增 `TestXiaoyuzhouPidFromApplePage`（标题校验、多链接防误判、请求路径）、`TestXiaoyuzhouFeedAutoReplaceViaApplePage`、`TestFetchSourceXiaoyuzhouReplacesViaApplePageAndSucceeds`、`TestResolveAppleXiaoyuzhouHostedUsesPageSource`（含反查失败回退原 Apple feed）；`go vet ./...`、`go test ./... -count=1` 全绿；`go test -tags live ./internal/server -run 'TestLivePlatformResolvers/apple'` 通过（`这集我看过` → `xiaoyuzhou://podcast/634270332a992d56e91e5892`）。
- 微服验证（0.1.27，2026-12-30）：安装后源 62 于 03:58:02Z 下一次调度自动完成替换并抓取——`feed_url=xiaoyuzhou://podcast/5f0e5de46d76607427dc3f19`、`site_url=https://www.xiaoyuzhoufm.com/podcast/5f0e5de46d76607427dc3f19`、`last_status=ok`、`fail_count=0`、`items=15`、`duration=2.3s`，备注「已自动改用小宇宙页面抓取（最近 15 条；原分发 Feed 被上游 IP 白名单拒绝）」。
- 未验证：真实浏览器里添加 Apple Podcasts 链接时的候选展示（接口结果已 live 验证）。
- 关联：[xiaoyuzhou.go](../server/internal/server/xiaoyuzhou.go)、[resolve.go](../server/internal/server/resolve.go)、[fetch_service.go](../server/internal/server/fetch_service.go)、[RSS-SOURCES](RSS-SOURCES.md) §2.11

---

## BUG-028 X 源间歇 404/500，降级 ruf.st 返回 403

- 日期：2026-12-30
- 状态：已修复 ruf.st UA 门槛（本地单测 + live 通过），0.1.27 同版本覆盖打包并安装；FxTwitter 属上游故障，由降级链接管
- 现象：微服 19 个 X 源中 11 个 `last_status=error`（07:13–07:44Z），主源 `fxtwitter.com` 报 404/500，降级源 `ruf.st` 报「上游拒绝访问（HTTP 403）」，部分源仍 `ok`；用户担心又被 IP 屏蔽。
- 根因（两条独立问题）：
  1. **FxTwitter 上游部分故障，不是本机 IP 屏蔽**：同一时段同一出口，`CuiMao`/`dotey` 多为 200，`Fei2411`/`GitHub_Daily` 持续 500，`HiTw93`/`imwritingbugs` 持续 404，`Khazix0918` 在 500/200 间抖动；开发机与微服出口结果一致。响应头 `x-powered-by: fixtweet-main-adfdd58-2026-12-30T06:53:59`（当天 06:53 UTC 新部署）；`api.fxtwitter.com/2/profile/{handle}` 同时段 200 正常；上游 GitHub FxEmbed/FxEmbed #2877「Feeds Show 404 Error」记录同类间歇 404。
  2. **`ruf.st`（Nitter）新增 User-Agent 门槛**：`/{handle}/rss` 对不含 `rss` 的 UA（`Rill/0.1.27`、curl、浏览器、`Mozilla/5.0 (compatible; Rill/0.1.27)`、`FeedFetcher-Google`）返回 403 `text/plain` 243 字节 `you're probably a bot … your rss reader uses a weird user-agent`；对含 `rss` 的 UA（`Rill/0.1.27 (RSS Reader)`、Feedly、NetNewsWire、FreshRSS、Miniflux、Feedbin、NewsBlur、Reeder、`RSS Reader`、`rss`）返回 200 `application/rss+xml` 59,350 字节。开发机与微服出口一致。Rill 默认 UA `Rill/0.1.27` 不含 `rss`，导致降级链全部失败。
- 修复：`fetch_service.go` 新增 `isNitterFeedHost`（`ruf.st` 或 host 含 `nitter`）、`feedClientForURL`、`fetchFeedForURL`——Nitter 请求使用浅拷贝 `fetch.Client` 并在原 UA 后追加 ` (RSS Reader)`（已含 `rss` 不重复，空 UA 用 `Rill RSS Reader`），其他 host UA 与 HTTP transport/超时/体积限制不变；主源、重试、降级三处 `FetchFeed` 全部改走 `fetchFeedForURL`（用户直接把 `ruf.st/.../rss` 当主源也生效）。FxTwitter 主源逻辑不动，上游恢复后自动回到主源；`x_nitter_live_test.go` 同步改走新入口。
- 验证：新增 `TestNitterFeedClientUsesRSSReaderUserAgent`（Nitter UA 追加、原 client 不变、非 Nitter 不变、已含 rss 不重复、空 UA 兜底）与 `TestFetchFeedForNitterSendsRSSUserAgent`（实际 HTTP 请求携带含 `RSS Reader` 的 UA 并解析 1 条）；`go vet ./...`、`go vet -tags live ./internal/server`、`go test ./... -count=1` 全绿；`go test -tags live ./internal/server -run TestLiveNitterFallbackFetch -v` 通过（`ruf.st/NASA/rss` 37 条，feed 标题 `NASA / @NASA`，归一化后条目 URL/GUID 全为 x.com）。
- 限制：FxTwitter 故障期间降级到 Nitter 后，长文正文补全仍依赖 FxTwitter `/2/status/{id}`，可能只剩预览（§3.2.2 已知限制）；Nitter 转推标注缺失等既有降级限制不变。
- 打包安装（2026-12-30，0.1.27 同版本覆盖）：`lzc-cli project lint` / `lpk lint` 无警告，`lpk info` version `0.1.27`、20,013,056 bytes，产物 sha256 `d3c2b0f67b3d85ec3e73051b47afb67bc721ce5ae5e374d02171bbd1e24366ec`，`lzc-dist/bin/rill` sha256 `57c78ccdb8af82c197ab1f5467638d2110ba2c35eb7cb64d5029ddce98050315`；覆盖安装成功，`project info` Local/Deployed 均 `0.1.27`、Instance `Status_Running`，rill/app 容器 healthy。08:53Z 复查：19 个 X 源 18 个已恢复 ok，仅源 21（`@dotey`）保留 08:29 的旧错误记录（`next_fetch_at=09:29:18Z`），尚未在部署后重新抓取；微服出口带 `(RSS Reader)` UA 访问 `ruf.st/Khazix0918/rss` 实测 200 59,350B。部署后的真实降级命中待下次主源失败或手动刷新观察。
- 关联：[fetch_service.go](../server/internal/server/fetch_service.go)、[fetch_error_test.go](../server/internal/server/fetch_error_test.go)、[x_nitter_live_test.go](../server/internal/server/x_nitter_live_test.go)、[RSS-SOURCES](RSS-SOURCES.md) §3.2.2/§3.2.3

