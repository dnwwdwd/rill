# REQ-051 MyGo + Onevra 原生桌面端

- 状态：已完成核心（本地验证）
- 日期：2026-11-26
- 关联：DEC-036、[PROG-REQ-051](../progress/PROG-REQ-051-mygo-desktop.md)、[DESIGN.md](../DESIGN.md)、PRD、PDD

## 目标

基于 `github.com/egoist/mygo@v0.10.0` 与 `github.com/oneo-me/onevra/source@v0.2026.19`，在 `desktop/` 目录构建 Rill 原生桌面客户端，复用现有 Rill 后端（Lazycat MicroServer 或本地 `server/`）的完整订阅、阅读、AI 摘要/翻译、笔记与设置能力，并在 Web 端的基础上优化桌面端布局、原生窗口质感与阅读排版体验。

## 已确认范围与交互设计

### 1. 架构与连接（不改后端 Schema / API）
- 独立 Go 模块 `desktop/`（`go 1.27.3`），完全复用 `server/` 既有 `/api/v1/*`、`/auth/oidc/*`、`/media/*` 与 SSE 流式接口，不新增数据库表或变更服务端公开契约。
- **连接与鉴权**：
  - 启动时读取本地持久化的服务器地址（如 `https://rill.burgercat.heiyu.space` 或 `http://127.0.0.1:8080`）及演示模式标记。
  - 若 `GET /api/v1/auth/csrf` 返回 401，打开内嵌 MyGo WebView OIDC 登录视图跳转 `<server>/auth/oidc/login`；登录成功回跳后，通过 `mygo.Cookies.List` 提取 `rill_session` Cookie 并同步到客户端 `http.Client`，随后拉取 CSRF Token 与初始数据。
  - 同时提供显式的「体验演示数据」离线预览入口（对标 `web/src/api/mock/seed.ts`），不自动静默降级，方便断网或本地快速验证 UI。

### 2. 相比 Web 端的桌面端布局与排版优化
- **原生毛玻璃桌面壳（`shells/sidebar` + 双层自适应结构）**：
  - 左栏使用 macOS 原生 Vibrancy 侧栏材质（`sidebar.Shell`），内含折叠切换、底部固定工具条（添加源、设置、深浅色切换、刷新全部）。
  - 主区域使用 `components.Split` 切分「文章列表」与「正文阅读区」，三栏宽度独立持久化，支持拖动、键盘微调与双击复位。
  - 窗口标题栏与侧栏无缝融合（`TitleBarHidden` + `TrafficLightPosition`），消除 Web 浏览器标签栏/地址栏占高，阅读净面积更大。
- **Rill 纸页视觉体系与 Onevra 控件融合**：
  - 实现 Rill 专属 `ui.Theme` 映射（浅色 `#F3F3F0 / #FAFAF8 / #FFFFFF`、深色 `#0F1210 / #141815 / #171C19` 与全部强调色预设 `blue/green/teal/indigo/purple/pink/orange/amber/rose/red/cyan/slate`），保持「黑白纸页，强调色作印」克制气质。
- **中栏列表排版优化**：
  - 基于 Onevra 虚拟化 `List` 与键盘游标，行内层级优化为「来源图标 + 来源名 + 关注未读圆点/时间 → 标题 + 可选 64px 方形封面 → 最多 2 行摘要 + 收藏/稍后读标记」，支持快速切换「全部 / 未读 / 已读」、去重合并重复标题、多选批量标记、触底自动翻页。
- **右栏混合式原生阅读器（Native Chrome + `mygo.WebView`）**：
  - 顶部采用精简原生工具栏（来源跳转、专注模式、AI 摘要、流式翻译、笔记面板、Markdown 复制/导出、外链、收藏/已读/稍后读、源图标与标题区）。
  - 正文区域内嵌 `mygo.WebView`（复用 Rill 纸面/衬线排版/行宽/字号/邮件嵌套表格收敛样式），通过 `mygo.Cookies` 共享 `rill_session` 使 `/media/` 代理图片直接加载。
  - 保留并优化邮件远程图片策略（「显示图片」/「始终信任该发件人」横幅）、正文图片点击原生遮罩预览（左右切换、滚轮/按钮缩放、重置、`Esc` 关闭）、以及独立「专注阅读」无干扰模式（`Esc` 或按钮退出）。
- **原生命令面板与行式设置**：
  - `Cmd+K` 呼出 Onevra `command.CommandDialog`：快速切换视图/订阅源、执行刷新/全部已读/切主题/开关专注/跳转设置。
  - `Cmd+,` 打开基于 Onevra `components.Settings` 的行式设置弹窗（阅读排版、订阅源管理、AI 与自定义提示词、邮箱同步、自动化规则与渠道、MCP 令牌、备份恢复、服务器连接与账号）。

## 非目标

- 不在桌面端内置完整 SQLite 抓取调度器（避免与 Lazycat 微服端多端数据分裂）。
- 不修改 `server/` 数据库 Schema、现有 REST/SSE 接口或 LPK 打包脚本。
- 首期不实现浏览器 Web Speech API 等价的原生离线 TTS 语音合成引擎（播客继续提供原生播放状态/进度同步，外部浏览器打开或后续版本再接入系统 AVFoundation）。

## 跨模块影响分析

- 写入入口：`desktop/` 仅在用户本地应用配置目录写入桌面客户端配置（服务器 URL、窗口/栏宽状态、列表浏览锚点）；所有业务写入（文章状态、笔记、设置、源增删改、AI 生成）通过现有 `/api/v1/*` + `X-CSRF-Token` 发往 `server/`。
- 读取方与刷新：启动/重连/手动刷新拉取 `folders`、`sources`、`items`、`items/stats`、`settings`；列表滚动翻页与文章切换异步在后台 goroutine 执行，通过 `Window.Update` 安全回写 UI。
- 失败、取消与边界：请求失败统一展示非阻塞 Toast 或内联错误提示；401 自动触发重新登录提示；后台抓取/AI 流式请求在切换文章或关闭窗口时通过 `context.CancelFunc` 取消，避免旧回调写回。
- 已检查但不受影响的模块：`server/`（仅作为现有 API 服务被消费，不改源码与数据库）、`web/`（独立 Web 前端，不受影响）。

## 行为验收矩阵

| 场景 | 前置条件 | 操作 | 预期结果 | 状态 |
|---|---|---|---|---|
| API 客户端 + CSRF + SSE | 启动本地 mock `httptest` server | 测试会话恢复、列表分页、状态更新、AI 流式事件 | 携带 Cookie 与 `X-CSRF-Token`，SSE 增量解析准确 | 已通过（`internal/api`） |
| 演示模式三栏渲染 | 无外网、选择演示数据 | 启动进入三栏主界面，切换源/分组/筛选 | 侧栏源树、中栏列表、工具栏与状态计数一致 | 已通过（`ui.NewTester`） |
| 列表与排版/主题切换 | 主界面已打开 | 切换浅色/深色与强调色，拖动三栏分割线 | 主题即时生效，栏宽按限界约束且持久化 | 已通过（`internal/theme` + `ui.NewTester`） |
| 正文渲染与图片预览 | 选中含图片文章 | 点击正文图片、切换/缩放/`Esc` | 打开应用内预览遮罩，键盘/按钮交互正常 | 已通过（`internal/reader` + `ui.NewTester`） |
| 命令面板与设置弹窗 | 主界面已打开 | `Cmd+K` 搜源/命令，`Cmd+,` 打开设置改排版 | 跳转与设置变更立即反映到列表与阅读器 | 已通过（`ui.NewTester`） |
| OIDC 真实登录联调 | 指向本地 `devoidc+server` 或微服 | 点击登录完成 OIDC 回调 | 成功提取 `rill_session` 并拉取真实订阅源 | 待实机回归 |
