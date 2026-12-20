# 自建 RSSHub 订阅微博（含其他路由）方案

- 状态：现行方案（2026-12-14，REQ-054 / DEC-038）
- 定位：微博内置渠道（[RSS-SOURCES §2.12](RSS-SOURCES.md#212-微博)）之外的第二条路径。自建 RSSHub 对 Rill 来说就是一个**普通 RSS/Atom Feed 地址**，不涉及任何 Rill 代码改动。
- 适用场景：内置匿名访客渠道被风控拦截、需要更高稳定性（配微博 Cookie）、或需要 RSSHub 独有的路由（`/weibo/keyword/`、`/weibo/search/hot`、`/weibo/super_index/` 超话、Threads、Instagram 等）。

## 1. 现状结论（2026-12-14 实测）

| 依赖 | 状态 | 说明 |
|---|---|---|
| 微博官方 RSS | 不存在 | 微博早已下线官方 RSS 输出 |
| RSSHub `/weibo/user/{uid}` 的 `WEIBO_COOKIES` | **可选**（master 源码 `features.requireConfig.optional: true`） | 无 Cookie 时自动走 `genvisitor2` 匿名访客链路；`ok:-100`/432 自动续期重试并有冷却窗口 |
| `rsshub.app` 官方公共实例 | 不可用 | 对 Feed 请求返回 403，官方明示「仅供测试，生产请自建」 |
| 公共第三方实例（如 `rsshub.rssforever.com`） | 不可靠 | 2026-12-14 实测 weibo 路由 503；公共实例无 SLA，不建议长期依赖 |
| DIYgod/Weibo2RSS 等第三方托管服务 | 已失效 | 2018 年归档并入 RSSHub，`api.prprpr.me` 已下线 |

结论：免登录也能跑自建 RSSHub（匿名访客态），但和 Rill 内置渠道共用同一条上游链路，间歇风控同样存在；配真实微博 Cookie（`WEIBO_COOKIES`）稳定性更高，代价是需要登录信息。

## 2. 部署

### 2.1 Docker Compose（推荐）

```yaml
services:
  rsshub:
    image: diygod/rsshub:latest
    restart: unless-stopped
    ports:
      - "1200:1200"
    environment:
      # 可选：匿名访客态即可订阅公开账号；配置后稳定性更高
      # WEIBO_COOKIES: "SUB=xxx; SUBP=xxx"
      CACHE_TYPE: redis
      REDIS_URL: redis://redis:6379/
      # 可选：控制缓存时长，降低对上游的请求频率
      # CACHE_EXPIRE: "1800"
  redis:
    image: redis:alpine
    restart: unless-stopped
    volumes:
      - redis-data:/data
volumes:
  redis-data:
```

- 部署完成后确认 `http://<host>:1200/weibo/user/{uid}` 返回 RSS XML。
- 获取 UID：微博主页 `weibo.com/u/{uid}` 或 `m.weibo.cn/u/{uid}` 路径中的数字；昵称页 `m.weibo.cn/n/{昵称}` 302 跳转后的 `/u/{uid}`。
- `WEIBO_COOKIES`：浏览器登录微博后复制 `SUB` / `SUBP` Cookie。**不要把 Cookie 提交进仓库或写进文档**；实例只暴露给自己（内网/加反代认证）。

### 2.2 路由参考

| 路由 | 内容 | 登录要求 |
|---|---|---|
| `/weibo/user/{uid}` | 博主最近时间线 | 可选；匿名访客态可跑公开账号 |
| `/weibo/user/{uid}/displayArticle=1` | 同上，并把微博内嵌的头条文章长文展开进条目描述 | 可选 |
| `/weibo/keyword/{关键词}` | 关键词最新微博 | 可选 |
| `/weibo/search/hot` | 热搜榜 | 无 |
| `/weibo/super_index/{超话}` | 超话时间线 | 可选 |
| `/weibo/timeline/{uid组}` | 多博主聚合（需分组 Cookie，登录态） | 需要 Cookie |

限制（与内置渠道相同）：匿名访客态不翻页、无历史回补，各账号仅返回约 10–100 条；「微博头条文章」没有独立的列表路由。

## 3. 在 Rill 中订阅

1. 设置/添加源弹窗直接粘贴 `http://<host>:1200/weibo/user/{uid}`，Rill 按标准 RSS 抓取（`kind=rss`）。
2. 或使用 `rsshub://weibo/user/{uid}` 前缀，Rill 自动映射为 `https://`（见 [RSS-SOURCES §2.4](RSS-SOURCES.md#24-rsshub-路由订阅-2026-11-01-新增)），host 可在设置中配置。
3. 刷新间隔建议 ≥30 分钟（RSSHub 自带路由级缓存，频率过高只会消耗自己的出口信誉）。
4. 图片经 RSSHub 输出的 sinaimg 链接由 Rill 媒体代理抓取，不受浏览器 Referer 限制。

## 4. 合规与安全备注

- RSSHub 是第三方开源项目，其微博路由读取公开内容；配 Cookie 后会以你的账号身份读取（含受限内容），请自行评估账号风险。
- 自建实例不要公开暴露：RSSHub 无内置鉴权，公开部署会让任意人消耗你的出口 IP 与 Cookie。
- Rill 侧不存储 RSSHub 实例的任何凭据；`WEIBO_COOKIES` 只存在于 RSSHub 实例环境变量中。
- 实测记录（2026-12-14，开发机）：`rsshub.app/weibo/user/1195230310` → 403（官方限制声明）；`rsshub.rssforever.com/weibo/user/1195230310` → 503。自建实例行为以实际部署为准，本仓库不维护公共实例清单。
