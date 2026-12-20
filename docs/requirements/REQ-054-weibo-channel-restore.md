# REQ-054：微博渠道恢复接入与自建 RSSHub 方案文档化

- 状态：已实现（本地验证；真实浏览器与长时风控观察待验收，未打包）
- 日期：2026-12-14
- 关联：[REQ-030](REQ-030-platform-resolvers.md)、[REQ-035](REQ-035-creator-search.md)、DEC-026（本需求撤销）、DEC-038、PRD F-48/F-49、PDD §7.2/§7.6、[RSS-SOURCES](../RSS-SOURCES.md) §2.12、[RSSHUB-SELFHOST](../RSSHUB-SELFHOST.md)

## 目标

1. 撤销 DEC-026 的移除决策，恢复微博渠道：粘贴微博主页/UID/`weibo://` 前缀可解析并订阅；匿名访客态抓取最近时间线。
2. 存量被迁移 6 停用的 `weibo://user/%` 源自动恢复启用。
3. 创作者名称搜索恢复「微博精确昵称」平台。
4. 提供「自建 RSSHub 订阅微博」的文档化方案（微博作为普通 RSS 添加），作为内置渠道之外的路径。
5. 吸收 RSSHub 2026 年的改进经验（访客 Cookie 自动续期、失败冷却），减少间歇风控对用户的影响。

## 背景（2026-12-14 调研结论）

- 微博无官方 RSS；免登录只有一条可行链路：`genvisitor2` 匿名访客 Cookie + `m.weibo.cn/api/container/getIndex`。当日实测：genvisitor2 200 + SUB/SUBP；getIndex `ok:1`、11 张卡片。
- RSSHub `/weibo/user/{uid}` 的 `WEIBO_COOKIES` 已改为可选：无 Cookie 时自动获取访客 Cookie，`ok:-100`/432 自动续期重试，并有冷却窗口；本质与 Rill 旧实现同链路。
- 公共 RSSHub 实例不可依赖：`rsshub.app` 403（官方明示仅供测试）、`rsshub.rssforever.com` weibo 路由 503。
- 第三方托管服务（DIYgod/Weibo2RSS 等）已全部归档失效。
- 「微博头条文章」无免登录的独立列表订阅方式；RSSHub 仅支持把微博内嵌长文渲染进条目描述。

## 已确认决策（2026-12-14，用户选择「重新接入微博渠道」并要求「调研的两个方案都实现」）

- 抓取链路：匿名访客态（genvisitor2 → getIndex），不提供微博登录 Cookie 管理，不读取受限内容。
- 源形态不变：`kind=rss` + `weibo://user/{uid}` 自定义 scheme，不新增 schema 源类型。
- 迁移 14（SchemaVersion 14）：重新启用 `weibo://user/%` 存量源并清理「微博渠道已移除」标注；文章数据不删。
- 风控策略升级（相对 2026-11 版实现）：访客 Cookie 内存缓存 1 小时；请求失败/`ok:-100`/432 时换新访客 Cookie 重试 2 次（800ms/1.6s 退避）；续期失败进入 5 分钟冷却，不高频打微博。
- 创作者搜索恢复微博平台：仅精确昵称（`m.weibo.cn/n/{昵称}` 302 解析），平台超时/失败显式展示。
- 自建 RSSHub 作为文档化替代方案单独成文（[docs/RSSHUB-SELFHOST.md](../RSSHUB-SELFHOST.md)），不作为内置依赖。

## 范围与不做

- 不支持匿名翻页与历史回补：`page=2` 返回 `ok:-100`，各账号返回 10–100 条不等；源标注「最近约 10–100 条（非全量）」。
- 不订阅「微博头条文章」独立列表：无免登录入口；RSSHub 的 `displayArticle=1` 只把微博内嵌长文展开进条目描述。
- 不存储任何微博 Cookie；只读公开账号。
- 裸数字输入仍按 Apple Podcasts 处理；微博 UID 需要链接或 `weibo:` 前缀/微博主页链接。

## 验收

1. `POST /sources/resolve`：粘贴 `weibo.com/u/{uid}`、`m.weibo.cn/n/{昵称}`、`weibo://user/{uid}` 返回唯一候选（含头像代理；不标 partial，前端直接创建——2026-12-14 用户确认调整）；单条帖子链接能解析出作者 UID。
2. 创建微博源后首次抓取入库，条目可读；长文（`isLongText`）抓全文；图片走 `/media/` 代理。
3. 存量 `weibo://user/%` 源升级后自动恢复启用。
4. `POST /sources/search` 返回微博平台状态，精确昵称命中唯一候选。
5. live 实测与单元测试证据回填 PROGRESS.md。
