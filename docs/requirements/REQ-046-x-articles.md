# REQ-046: X 长文（Article）完整抓取与图片显示

> 状态：已实现（本地验证；真实文章/真机待验收） · 日期：2026-11-24

## 背景

X 的「文章」（Article，长文）发布时生成一条特殊推文：`text` 只有
`https://x.com/i/article/{articleId}` 链接，完整正文挂在推文的
`article` 字段（Draft.js content_state）。FxTwitter 的 RSS feed.xml 对
文章推文只输出「标题=文章链接、正文为空」，时间线 JSON 只给
title/preview（`content.blocks` 为空）；只有单条端点
`/2/status/{tweetId}` 才带完整正文（含内联图片/视频的 media_entities）。
注意 `i/article/` 后面的 ID 是文章实体 ID，不是推文 ID，按推文 ID 查询
的端点对它一律 404（2026-11-24 实测）。

Rill 此前 `xTweetToItem` 只读 text + media，文章推文在 Rill 里是一条
「标题为链接、正文为空」的废条目；回补条目的图片还被清洗成
`/media//{hash}`（空 token，404）。用户要求完整支持：抓到正文并确保
文章内图片走媒体代理正常显示。

## 行为

- 窗口刷新（RSS）：解析后检测「标题是 i/article 链接」的条目，从
  guid/link 提取推文 ID，调 `/2/status/{tweetId}` 拉全文，重建条目
  （标题=文章标题、正文=渲染后的长文）。每轮最多 2 篇防限流；拉取失败
  保留原条目，下一轮重试（自愈）。
- 全量回补（`/2/profile/{handle}/statuses`）：时间线里的文章推文只有
  title/preview，逐篇调 `/2/status/{tweetId}` 拉正文；失败保留
  preview。文章推文的 photo 跳过（避免与封面/内联图重复）。
- 渲染：Draft.js content_state → HTML，支持 header-one/two、段落、
  有序/无序列表、blockquote、Bold/Italic/Strikethrough 行内样式、
  mention/url/hashtag/cashtag 行内链接、MEDIA 内联图片（ApiImage 直接
  `<img>`）、MARKDOWN 代码块（``` → pre/code，其余 → blockquote）、
  TWEET 内嵌推文（→ 原推链接）。Draft.js offset 是 UTF-16 code unit，
  按 UTF-16→rune 映射切分，中文/emoji 不错位。视频降级为链接
  （bluemonday UGC 策略不允许 `<video>`）。渲染逻辑移植自 FxTwitter
  （MIT，src/helpers/article.ts）。
- 图片：文章 HTML 经 `SanitizeContent(raw, url, base, source.FeedToken)`
  清洗，内联图与封面重写为 `/media/{token}/{hash}` 并登记 media_cache，
  与普通 Feed 图片同一条代理/缓存管线；pbs.twimg.com 无防盗链，代理可
  直接取回。
- 回补条目图片修复：`FetchXTimeline` / `FetchBskyTimeline` /
  `bskyPostToItem` 增加 sourceToken 参数，X/Bluesky 回补条目的图片同样
  走媒体代理（此前为空 token，404）。
- 封面：正文渲染后没有任何 `<img>` 且 `cover_media` 有图时，把封面作为
  头图。
- 不新增 schema / API；条目 GUID/URL 仍是推文链接，与既有去重、转推
  标注（BUG-009）、过滤、关注提醒管线兼容。

## 实现

- `internal/fetch/xarticle.go`：article 类型、Draft.js 渲染器、
  `FetchXArticle`（按推文 ID 拉单条）、`IsXArticleLinkTitle` /
  `ExtractXStatusID`、`BuildXArticleFeedItem`（重建条目 + 清洗 + 代理）。
- `internal/fetch/backfill.go`：`xTweet.Article` 字段；`FetchXTimeline`
  对无正文的文章推文逐篇补全；`xTweetToItem` / `bskyPostToItem` 接收
  sourceToken。
- `internal/server/x_article.go`：窗口刷新文章补全
  （`enrichXArticleItems`，每轮上限 2）。
- `internal/server/fetch_service.go`：X 源（`kind=x` 或 fxtwitter 域名
  RSS）窗口抓取成功后调用补全；`internal/server/backfill.go` 传入
  source.FeedToken。
- 测试：渲染器（真实文章 fixture `testdata/x_article_fixture.json`，
  @XDevelopers「X API Major Upgrades」，5 张内联图）、单条端点、回补
  补全、窗口链路（httptest feed.xml + /2/status），断言标题重建、
  h2/列表/引用/行内样式、图片代理与 media_cache 登记、视频降级链接、
  中文/emoji UTF-16 切分。

## 验收

1. 订阅发了文章的 X 账号，刷新后文章条目有标题与完整正文（而非链接）。
2. 文章内图片在阅读页正常显示（走 `/media/{token}/{hash}`，删除缓存后
   可再取回）。
3. 已有「链接空壳」文章条目的源，下一轮窗口刷新自动补全。
4. 文章内视频显示为「▶ 视频」链接，点击打开原始视频。
5. 全量回补后文章条目同样完整；X/Bluesky 回补条目的图片可显示。
