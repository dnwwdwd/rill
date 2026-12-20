# REQ-058 X / 微博视频内联播放

- 日期：2026-12-17
- 状态：已实现（本地验证；真实浏览器待验收）
- 优先级：P1

## 需求

微博、X 的视频帖在正文里直接内联播放，不再显示「Media」文字链接。

## 现状（2026-12-17 实查）

- X（FxTwitter feed.xml，源码 `syndicationFeeds.ts` 确认）：
  - 视频统一输出 `<p><a href="{mp4}">Media</a></p>` ——「Media」占位即此来源；
  - RSS 带 `<enclosure type="video/mp4">`（最高码率渐进式 mp4，非 HLS）与 `media:thumbnail` 封面；
  - X 长文视频降级为 `▶ 视频` 链接（`xarticle.go:470`）。
- 微博：`weiboFeedItem` 只解析 `pics`，视频帖的 `page_info`（`media_info.streaming_url` / `mp4_hd_url` / `mp4_sd_url` mp4 直链、`page_pic` 封面）未解析。
- Rill 清洗器（bluemonday UGC）不允许 `<video>`；`/media/` 代理只缓存图片（20MB、image/*），不能复用。

## 方案（2026-12-17 用户确认：直连 CDN 播放，视频不落盘缓存）

- 后端：
  - sanitizer 放行 `<video>`（attrs：src/controls/poster/preload/playsinline/loop/muted，src 限 http/https 绝对地址）；视频地址不进 `/media` 代理、不登记 `media_cache`、不计入 `media_urls` 列表封面。
  - feed.go：解析 enclosure（video/* 或 .mp4/.webm 直链）与 `media:thumbnail` 封面；HTML 中 `<a href="视频直链">Media</a>` 重写为 `<video controls poster>`。
  - backfill.go `xTweetToItem`：timeline `media.all` 的 `type=video` 条目生成 `<video>`（此前直接跳过）。
  - xarticle.go：长文视频由 `▶ 视频` 链接改为 `<video controls>`。
  - weibo.go：解析 `page_info`（正文帖与转推帖），`streaming_url` 优先，`mp4_hd_url`/`mp4_sd_url` 兜底，生成 `<video controls poster>`。
- 前端：正文/专注阅读 `.article-body video` 样式（宽度自适应、圆角）；图片预览序列不收录 video；无封面时不强造封面。

## 列表封面（2026-12-17 用户补充）

- 纯视频帖（正文只有视频、无图片）在 feed 列表显示视频封面（poster/首帧）作为缩略图，图片正中叠加播放 icon；点列表项进入文章后播放。
- 封面来源：X feed.xml `media:thumbnail`（enclosure 旁）、X timeline `media.all[].thumbnail_url`、微博 `page_info.page_pic`；无 poster 时不显示封面（不做客户端抽帧）。
- 实现：后端在 `ItemSummary`/`ItemDetail` 输出 `video_poster`（扫描正文 `<video poster>`），无 `cover_url` 时前端用 poster 作封面并叠加播放 icon。

## 风险与限制

- 视频直链可用性取决于 CDN：`video.twimg.com` 为公开 CDN；微博直链若有防盗链，后续按需补服务端流式转发（另行决策）。
- 播放带宽直连 CDN，不经微服；视频不缓存，重复播放重复拉流。

## 验收

- X/微博视频帖正文显示播放器，可播放；列表封面不受影响；存量条目下次刷新/回补后升级。
