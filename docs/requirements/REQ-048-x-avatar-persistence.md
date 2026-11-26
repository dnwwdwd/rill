# REQ-048: X 头像本地常驻与每次刷新强制更新

> 状态：已实现（本地验证；真实微服待验收） · 日期：2026-11-24

## 背景

用户反馈迁移/重启后 X 源头像又丢失（BUG-004 曾修过一轮）。两层根因：
启动时 `resetLegacyXSourceIcons` 每次重启都删光 X 头像文件再惰性重取；
手动刷新 `clearSourceIcon` 同样删文件。两条路径撞上 unavatar.io 间歇性
失败 → 头像 404，失败标记挡住重试最长 1 小时。

## 行为（用户决策：头像存本地，每次刷新重新请求第三方服务并强制替换）

- 头像文件常驻本地缓存目录，启动/迁移不再清理（移除
  `resetLegacyXSourceIcons` 及其调用）。
- 每次 X 源抓取成功（定时+手动）：后台强制重取候选链（unavatar → feed
  图）并覆盖本地文件；失败保留旧图（不再删除文件后惰性重取）。
- 手动刷新对所有源触发同样的后台强制重取。
- 失败标记保留作防抖（失败后 1 小时内不再重试第三方服务），但强制刷新
  会先清标记——用户要求「每次刷新都替换」。
- 移除 `invalidateOldIcon` 的 6 小时删除逻辑（被强制刷新取代）。
- 不新增 schema/API；图标 URL 仍为 `/api/v1/sources/{id}/icon`，
  `Cache-Control: no-cache` 让浏览器每次回源验证。

## 实现

- `internal/server/icon.go`：新增 `forceRefreshSourceAvatar`（后台 +
  iconGroup 单飞 + 清失败标记）；删除 `resetLegacyXSourceIcons` 与
  `invalidateOldIcon`；`clearSourceIcon` 仅保留给「编辑源换地址」场景。
- `internal/server/fetch_service.go`：X 源抓取成功后调用强制刷新。
- `internal/server/handlers_sources.go`：手动刷新改为强制刷新。
- `internal/server/app.go`：移除启动清理调用。
- 测试：`TestForceRefreshSourceAvatar`（成功覆盖/失败保留旧图）、
  `TestManualRefreshClearsIconCache` 更新、
  `TestFetchSourceKeepsXIconWhileRefreshing` 更新。

## 验收

1. 重启/升级后 X 头像不再丢失（缓存文件保留）。
2. 换了头像的账号，下一次刷新后头像跟着更新。
3. unavatar 故障时头像保持旧图，服务恢复后自动补上。
