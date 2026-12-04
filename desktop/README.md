# Rill 原生桌面端（MyGo + Onevra）

基于 [`github.com/egoist/mygo`](https://github.com/egoist/mygo) 与 [`github.com/oneo-me/onevra`](https://github.com/oneo-me/onevra) 构建的 Rill 原生桌面客户端。

## 环境要求

- Go `1.27.3+`（若系统默认 Go 低于 `1.27.3`，使用 `GOTOOLCHAIN=auto` 自动启用工具链）
- macOS 13.0+（原生 Vibrancy 侧栏与 WKWebView 阅读器）

## 开发与验证

```bash
cd desktop
GOTOOLCHAIN=auto go test ./... -count=1
GOTOOLCHAIN=auto go tool mygo vet .
GOTOOLCHAIN=auto go run .
```

连接服务器说明：
- 可连接懒猫微服实例（如 `https://rill.burgercat.heiyu.space`）或本地开发后端（`http://127.0.0.1:8080`）。
- 支持应用内 OIDC 登录（自动同步 `rill_session` Cookie 与 CSRF Token），也可在登录页点击「体验演示数据」进入离线演示模式。
