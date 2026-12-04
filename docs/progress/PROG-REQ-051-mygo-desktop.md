# PROG-REQ-051：MyGo + Onevra 原生桌面端

- 状态：已完成核心（本地验证）
- 日期：2026-11-26
- 关联：[REQ-051](../requirements/REQ-051-mygo-desktop.md)、DEC-036、[DESIGN.md](../DESIGN.md)

## 阶段计划

### Stage 1：契约与工程脚手架 + API/OIDC 会话层
- **目标**：完成治理契约（`AGENTS.md`、`DOCUMENT_MAP.md`、`REQ-051`、`DEC-036`），建立 `desktop/` Go 模块与分层包结构，实现完整的 Rill REST/SSE 客户端、Cookie/CSRF 会话管理及离线演示数据源。
- **交付物**：
  - 治理文档更新（`AGENTS.md`、`DOCUMENT_MAP.md`、`REQUIREMENTS.md`、`DECISIONS.md`、`REQ-051`、`PROG-REQ-051`）
  - `desktop/go.mod`、`desktop/mygo.json`、`desktop/README.md`
  - `desktop/internal/api/`（模型定义、HTTP/SSE 客户端、Cookie Jar、错误处理、Demo Mock 数据、`client_test.go`）
  - `desktop/internal/config/`（本地客户端配置与窗口/视图状态持久化）
- **DoD & 验证**：`GOTOOLCHAIN=auto go test ./internal/api/... ./internal/config/...` 全绿；`go vet ./...` 通过。
- **状态**：已完成

### Stage 2：主题系统、三栏桌面外壳与导航体验优化
- **目标**：实现 Rill 纸页视觉 `ui.Theme`（浅/深色 + 全套 12 种强调色预设），搭建 Onevra `shells/sidebar` + `components.Split` 三栏桌面外壳、连接/OIDC 登录引导页与侧栏多级源树（含置顶关注源、未读点、源搜索、全部已读与源右键操作）。
- **交付物**：`desktop/internal/theme/`、`desktop/internal/app/`（`state.go`、`images.go`、`connect.go`、`sidebar_tree.go`）
- **DoD & 验证**：`ui.NewTester` 覆盖连接页、演示模式进入、源树筛选、主题切换；`go tool mygo vet .` 通过。
- **状态**：已完成

### Stage 3：列表中栏与混合 WebView 正文阅读体验优化
- **目标**：实现中栏虚拟化文章列表（全部/未读/已读分段、搜索、去重合并、游标触底翻页、多选批量操作）与右栏混合阅读器（精简原生工具栏 + `mygo.WebView` 排版注入、邮件图片拦截放行、原生图片预览遮罩、专注模式、AI 摘要/流式翻译卡片、笔记抽屉与播客进度控制）。
- **交付物**：`desktop/internal/reader/html.go`、`desktop/internal/app/article_list.go`、`reader_pane.go`、`image_preview.go`
- **DoD & 验证**：`ui.NewTester` 覆盖列表筛选/专注模式/笔记/图片预览状态机；HTML 净化与图片提取单测通过。
- **状态**：已完成

### Stage 4：命令面板、订阅源管理与行式设置弹窗
- **目标**：接入 `command.CommandDialog`（`Cmd+K`）、`AddSourceDialog`（链接解析 + 创作者搜索 + 批量订阅）、`EditSourceDialog`（编辑与健康诊断）、`WatchSourceDialog` 与 Onevra `components.Settings` 行式设置（阅读与外观、订阅源与公众号、AI、邮箱同步、自动化、MCP、备份与订阅输出、连接与账户）。
- **交付物**：`desktop/internal/app/command_palette.go`、`source_dialogs.go`、`settings_dialog.go`
- **DoD & 验证**：`ui.NewTester` 覆盖命令面板检索执行、添加源解析与订阅、设置弹窗打开与渲染；全量测试通过。
- **状态**：已完成

### Stage 5：快捷键、打包配置、桌面端集成验证与文档收尾
- **目标**：完善 macOS 菜单栏与全局快捷键（`j/k/m/s/f/r/Cmd+K/Cmd+,`）、窗口状态恢复、`mygo.json` 打包配置、全量测试与 `go tool mygo vet .`、本地原生二进制编译检查，并同步 `docs/PROGRESS.md`、`CHANGELOG.md`、`REQ-051`。
- **交付物**：`desktop/main.go`、`desktop/internal/app/app.go`、`desktop/internal/app/app_test.go`、治理文档更新
- **DoD & 验证**：`GOTOOLCHAIN=auto CGO_ENABLED=0 go test ./... -count=1`、`GOTOOLCHAIN=auto go test -race ./... -count=1`、`GOTOOLCHAIN=auto go vet ./...`、`GOTOOLCHAIN=auto go tool mygo vet .`、`GOTOOLCHAIN=auto go build` 全绿。
- **状态**：已完成（真机窗口交互与真实 Lazycat OIDC 实机回调待用户运行 `go run .` 验收）

## 已解决的技术风险与待实机项

- **Dialog 退出动画与 Onevra `components.Tabs`**：测试中发现 Onevra `TabsSegmented` 在 `Dialog` 退出快照重绘阶段会触发过期 `ui.Element` panic，已在 `internal/app/app.go` 实现基于 `ui.TabsBase` 且不捕获 `Element` 的 `segmentedControl`，保留完整键盘/无障碍语义并通过 `-race` 与 `mygo vet`。
- **待实机回归项**：真实 macOS GUI 窗口启动（Vibrancy 侧栏 + WKWebView 排版与 `rill://image/` 点击预览）、真实 Lazycat 微服 OIDC 登录态同步与 `/media/` Cookie 鉴权图片加载。
