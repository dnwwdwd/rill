package app

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/config"
	"rill/embedded"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
)

type testHarness struct {
	t      *testing.T
	app    *App
	tester *ui.Tester
	mu     sync.Mutex
	queue  []func()
}

func (h *testHarness) drain() {
	for {
		h.mu.Lock()
		if len(h.queue) == 0 {
			h.mu.Unlock()
			return
		}
		q := h.queue
		h.queue = nil
		h.mu.Unlock()
		for _, fn := range q {
			fn()
		}
	}
}

func (h *testHarness) waitUntil(timeout time.Duration, pred func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h.drain()
		if pred() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	h.t.Fatalf("timed out waiting for condition")
}

func (h *testHarness) frame() {
	h.drain()
	h.tester.Frame()
}

func newTestApp(t *testing.T, demo bool) *testHarness {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	cfg.DemoMode = demo
	var client api.Client
	if demo {
		client = api.NewMockClient()
	}

	a := NewApp(cfg, cfgPath, client)
	h := &testHarness{t: t, app: a}
	a.SetUIInvoker(func(fn func()) {
		h.mu.Lock()
		h.queue = append(h.queue, fn)
		h.mu.Unlock()
	})
	if demo {
		a.ReloadAll()
		h.waitUntil(2*time.Second, func() bool {
			return !a.LoadingInit && !a.LoadingItems && !a.LoadingDetail && len(a.Entries) > 0 && a.ActiveDetail != nil
		})
	}

	h.tester = ui.NewTesterWith(a.BuildStandaloneView, 1280, 820, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	h.frame()
	return h
}

func TestStandaloneEmbeddedBackendBootstrapAndSwitch(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	cacheDir := filepath.Join(tmp, "cache")
	srv, err := embedded.Start(context.Background(), embedded.Config{
		DataDir:             dataDir,
		CacheDir:            cacheDir,
		DisableScheduler:    true,
		DisableInitialFetch: true,
		DisableBackfill:     true,
	})
	if err != nil {
		t.Fatalf("embedded.Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	client, err := api.NewHTTPClient(srv.BaseURL(), nil)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}

	cfgPath := filepath.Join(tmp, "config.json")
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfg.CacheDir = cacheDir

	a := NewApp(cfg, cfgPath, client)
	a.AttachLocalServer(srv)
	a.StartLocalServer = func() (*embedded.Server, error) { return srv, nil }

	h := &testHarness{t: t, app: a}
	a.SetUIInvoker(func(fn func()) {
		h.mu.Lock()
		h.queue = append(h.queue, fn)
		h.mu.Unlock()
	})

	a.Bootstrap()
	h.waitUntil(3*time.Second, func() bool {
		return !a.ConnectBusy && !a.LoadingInit && !a.LoadingItems && a.SettingsLoaded
	})

	h.tester = ui.NewTesterWith(a.BuildStandaloneView, 1280, 820, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	h.frame()

	if a.ShowConnect {
		t.Fatalf("expected ShowConnect=false in standalone mode, got error %q", a.ConnectError)
	}
	if !testerHasText(h.tester, "全部文章") || !testerHasText(h.tester, "选择一篇文章开始阅读") {
		t.Fatalf("expected standalone empty-state reader UI, got texts: %v", h.tester.Texts())
	}

	// Open settings and switch to demo mode, then back to local SQLite backend.
	a.OpenSettings()
	h.frame()
	if !h.tester.HasText("数据与系统") || !h.tester.HasText("外观与阅读") {
		t.Fatalf("expected reorganized categories in settings")
	}
	a.SettingsOpen = false
	a.EnterDemoMode()
	h.waitUntil(2*time.Second, func() bool {
		return a.cfg.DemoMode && !a.LoadingInit && !a.LoadingItems && len(a.Entries) > 0
	})
	h.frame()

	a.EnterLocalMode()
	h.waitUntil(3*time.Second, func() bool {
		return !a.cfg.DemoMode && !a.ConnectBusy && !a.LoadingInit && !a.LoadingItems && a.SettingsLoaded
	})
	h.frame()
	if a.ShowConnect {
		t.Fatal("expected ShowConnect=false after switching back to local mode")
	}
}

func testerHasText(tester *ui.Tester, text string) bool {
	return tester.HasText(text)
}

func TestLocalBootFailureRecoveryAndEnterDemoMode(t *testing.T) {
	h := newTestApp(t, false)
	a, tester := h.app, h.tester
	a.SetLocalBootError("模拟本地数据库初始化失败")
	h.frame()

	if !a.ShowConnect {
		t.Fatal("expected ShowConnect=true when local boot error is set")
	}
	if !tester.HasText("启动本地引擎") || !tester.HasText("体验演示数据") {
		t.Fatalf("expected local recovery actions, got texts: %v", tester.Texts())
	}

	if err := tester.Click("体验演示数据"); err != nil {
		t.Fatalf("click demo button: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return !a.ShowConnect && !a.LoadingInit && !a.LoadingItems && !a.LoadingDetail && len(a.Entries) > 0 && a.ActiveDetail != nil
	})
	h.frame()

	if !tester.HasText("全部文章") || !tester.HasText("少数派") {
		t.Fatalf("expected sidebar views and sources after entering demo mode")
	}
}

func TestSidebarFiltersAndThemeSwitching(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	if err := tester.Click("我的收藏"); err != nil {
		t.Fatalf("click starred view: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.Filter.Type == FilterStarred && !a.LoadingItems && !a.LoadingDetail
	})
	h.frame()
	if a.FilterTitle() != "我的收藏" {
		t.Fatalf("expected FilterTitle 我的收藏, got %s", a.FilterTitle())
	}

	// Switch back to inbox and toggle dark theme
	if err := tester.Click("全部文章"); err != nil {
		t.Fatalf("click inbox view: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.Filter.Type == FilterInbox && !a.LoadingItems && !a.LoadingDetail && a.ActiveDetail != nil
	})
	h.frame()

	a.cfg.ThemeOverride = "dark"
	a.cfg.AccentOverride = "teal"
	tester.SetDark(true)
	h.frame()
	if a.RenderedDoc.HTML == "" {
		t.Fatal("expected RenderedDoc.HTML to be non-empty")
	}
	if a.LastRenderedSignature == "" {
		t.Fatal("expected LastRenderedSignature to be populated")
	}
}

func TestFocusModeSummaryNotesAndImagePreview(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester
	if a.ActiveDetail == nil {
		t.Fatal("expected active article detail in demo mode")
	}

	// Enter Focus Mode via button
	if err := tester.Click("专注阅读 (f)"); err != nil {
		t.Fatalf("click focus mode: %v", err)
	}
	h.frame()
	if !a.FocusMode || !tester.HasText("退出专注 (Esc)") {
		t.Fatalf("expected focus mode active")
	}
	if err := tester.Click("退出专注 (Esc)"); err != nil {
		t.Fatalf("exit focus mode: %v", err)
	}
	h.frame()
	if a.FocusMode {
		t.Fatal("expected focus mode exited")
	}

	// Open Notes drawer & add a note
	if err := tester.Click("阅读笔记"); err != nil {
		t.Fatalf("open notes drawer: %v", err)
	}
	h.frame()
	if !a.ShowNotes {
		t.Fatal("expected ShowNotes=true")
	}
	a.NoteBodyInput = "桌面端测试笔记"
	beforeNotes := len(a.ActiveDetail.Notes)
	a.AddNote()
	h.waitUntil(2*time.Second, func() bool {
		return len(a.ActiveDetail.Notes) == beforeNotes+1
	})
	h.frame()
	if !tester.HasText("桌面端测试笔记") {
		t.Fatalf("expected newly saved note visible in drawer")
	}

	// Open Image Preview lightbox and zoom/close
	a.OpenImagePreview([]string{"data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='20' height='20'></svg>", "data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='20' height='20'></svg>"}, 0)
	h.frame()
	if !a.ImagePreviewOpen || !tester.HasText("1 / 2") || tester.HasText("图片预览 (1 / 2)") {
		t.Fatalf("expected centered image preview counter '1 / 2' without '图片预览' prefix")
	}
	counterRect, ok := tester.Find("1 / 2")
	if !ok {
		t.Fatalf("expected counter rect")
	}
	center := counterRect.X + counterRect.W/2
	if center < 640-40 || center > 640+40 {
		t.Fatalf("expected counter horizontally centered around 640, got center=%v (%+v)", center, counterRect)
	}
	if tester.HasText("查看配图") {
		t.Fatalf("expected no 查看配图 button in reader body")
	}
	if err := tester.Click("下一张"); err != nil {
		t.Fatalf("click next image: %v", err)
	}
	h.frame()
	if a.PreviewIndex != 1 {
		t.Fatalf("expected PreviewIndex=1, got %d", a.PreviewIndex)
	}
	if err := tester.Click("关闭预览 (Esc)"); err != nil {
		t.Fatalf("close image preview: %v", err)
	}
	h.frame()
	if a.ImagePreviewOpen {
		t.Fatal("expected ImagePreviewOpen=false")
	}
}

func TestCommandPaletteAddSourceAndSettingsDialog(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	// Command palette open & execute
	a.OpenCommandPalette()
	h.frame()
	if !a.CmdOpen || !tester.HasText("立即刷新订阅源") {
		t.Fatalf("expected command palette open with items")
	}
	a.executeCommand("action:settings")
	a.CmdOpen = false
	h.waitUntil(2*time.Second, func() bool {
		return len(a.Channels) > 0 && len(a.MCPTokens) > 0
	})
	h.frame()
	if !a.SettingsOpen || !tester.HasText("设置") || tester.HasText("Rill 设置") {
		t.Fatalf("expected settings dialog opened with title '设置', got texts: %v", tester.Texts())
	}
	a.SettingsOpen = false
	h.frame()

	// Add Source resolve + subscribe
	a.OpenAddSource()
	h.frame()
	if !a.AddSourceOpen || !tester.HasText("添加订阅源") {
		t.Fatalf("expected add source dialog open")
	}
	a.AddSourceURL = "https://example.com/feed.xml"
	a.resolveAddSourceURL()
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceBusy && len(a.AddSourceCandidates) > 0
	})
	h.frame()
	prevSources := len(a.Sources)
	a.subscribeResolved(a.AddSourceCandidates[0])
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceOpen && len(a.Sources) >= prevSources+1 && !a.LoadingInit && !a.LoadingItems && !a.LoadingDetail
	})
	h.frame()
}

func TestSidebarAndFeedHeaderActions(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	// Sidebar itself should not display redundant "Rill" app title text
	sidebarTester := ui.NewTesterWith(func(c *ui.Context) {
		tTheme, tok := a.CurrentTheme(c)
		c.SetTheme(tTheme)
		a.buildLeftSidebar(c, tok)
	}, 240, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	sidebarTester.Frame()
	if sidebarTester.HasText("Rill") {
		t.Fatalf("expected sidebar app name to be removed, got texts: %v", sidebarTester.Texts())
	}

	// Dedup icon toggle should flip MergeDuplicates
	prevMerge := a.MergeDuplicates
	if err := tester.Click("已开启跨源去重（点击关闭）"); err != nil {
		t.Fatalf("click dedup icon button: %v", err)
	}
	h.frame()
	if a.MergeDuplicates == prevMerge {
		t.Fatalf("expected MergeDuplicates to toggle")
	}

	// Multi-select icon toggle should enter batch mode
	if err := tester.Click("批量选择"); err != nil {
		t.Fatalf("click multi-select icon button: %v", err)
	}
	h.frame()
	if !a.BatchMode || !tester.HasText("已选 0 篇") {
		t.Fatalf("expected BatchMode active after clicking multi-select icon")
	}
	if err := tester.Click("退出批量"); err != nil {
		t.Fatalf("click exit batch icon button: %v", err)
	}
	h.frame()
	if a.BatchMode {
		t.Fatalf("expected BatchMode exited")
	}

	// Mark all read icon button is in the middle feed header
	if err := tester.Click("全部标为已读"); err != nil {
		t.Fatalf("click mark-all-read icon in feed header: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.Stats.Unread == 0
	})
}

func TestSidebarFolderClickAndCollapse(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	sidebarTester := ui.NewTesterWith(func(c *ui.Context) {
		tTheme, tok := a.CurrentTheme(c)
		c.SetTheme(tTheme)
		a.buildLeftSidebar(c, tok)
	}, 240, 820, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	sidebarTester.Frame()

	// Chevron toggle must live inside the folder row bounds, and child sources
	// must indent cleanly on the left while sharing the right edge.
	folderRect, ok := sidebarTester.Find("技术与工程")
	if !ok {
		t.Fatalf("expected folder row 技术与工程")
	}
	toggleRect, ok := sidebarTester.Find("展开或折叠分组 技术与工程")
	if !ok {
		t.Fatalf("expected folder toggle inside 技术与工程")
	}
	if toggleRect.X < folderRect.X || toggleRect.Y < folderRect.Y ||
		toggleRect.X+toggleRect.W > folderRect.X+folderRect.W ||
		toggleRect.Y+toggleRect.H > folderRect.Y+folderRect.H {
		t.Fatalf("expected toggle %+v to sit inside folder row %+v", toggleRect, folderRect)
	}
	childRect, ok := sidebarTester.Find("阮一峰的网络日志")
	if !ok {
		t.Fatalf("expected child source 阮一峰的网络日志")
	}
	if childRect.X <= folderRect.X {
		t.Fatalf("expected child source X (%v) indented relative to folder X (%v)", childRect.X, folderRect.X)
	}
	if diff := (childRect.X + childRect.W) - (folderRect.X + folderRect.W); diff < -0.5 || diff > 0.5 {
		t.Fatalf("expected child source right edge to align with folder row (diff=%v)", diff)
	}

	// Clicking the folder component itself selects the folder filter without collapsing it.
	if err := tester.Click("技术与工程"); err != nil {
		t.Fatalf("click folder row: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.Filter.Type == FilterFolder && a.Filter.ID == 1 && !a.LoadingItems && len(a.Items) > 0
	})
	if a.CollapsedFolders[1] {
		t.Fatalf("clicking folder row should not collapse it")
	}
	for _, it := range a.Items {
		if it.SourceID != 1 && it.SourceID != 2 {
			t.Fatalf("expected only folder 1 items, got source %d", it.SourceID)
		}
	}

	// Clicking the chevron icon collapses/expands the folder without changing Filter.
	if err := tester.Click("展开或折叠分组 技术与工程"); err != nil {
		t.Fatalf("click collapse chevron: %v", err)
	}
	h.frame()
	if !a.CollapsedFolders[1] {
		t.Fatalf("expected folder 1 collapsed after clicking chevron")
	}
	if a.Filter.Type != FilterFolder || a.Filter.ID != 1 {
		t.Fatalf("clicking chevron should not change filter, got %+v", a.Filter)
	}
	sidebarTester.Frame()
	if sidebarTester.HasText("阮一峰的网络日志") {
		t.Fatalf("expected child source hidden in sidebar while folder is collapsed")
	}

	if err := tester.Click("展开或折叠分组 技术与工程"); err != nil {
		t.Fatalf("click expand chevron: %v", err)
	}
	h.frame()
	if a.CollapsedFolders[1] {
		t.Fatalf("expected folder 1 expanded after clicking chevron again")
	}
	sidebarTester.Frame()
	if !sidebarTester.HasText("阮一峰的网络日志") {
		t.Fatalf("expected child source visible in sidebar after expanding folder")
	}
}

func TestShellContentTitleFlushTop(t *testing.T) {
	h := newTestApp(t, true)
	a := h.app

	h.waitUntil(2*time.Second, func() bool {
		return a.ActiveDetail != nil
	})
	if !strings.Contains(a.RenderedDoc.HTML, "line-height: 1.85;") {
		t.Fatalf("expected reader LineHeight synced into RenderedDoc HTML")
	}

	titleTester := ui.NewTesterWith(func(c *ui.Context) {
		tTheme, _ := a.CurrentTheme(c)
		c.SetTheme(tTheme)
		ui.Row(c).FillWidth().Height(48).AlignItems(ui.Center).Children(func() {
			a.BuildShellContentTitle(c)
		})
	}, 980, 48, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	titleTester.SetTitleBar(ui.TitleBar{Height: 48, Left: 80})
	titleTester.Frame()

	feedTitle, ok := titleTester.Find("全部文章")
	if !ok {
		t.Fatalf("expected feed title inside BuildShellContentTitle")
	}
	if feedTitle.Y < 0 || feedTitle.Y+feedTitle.H > 48 {
		t.Fatalf("expected feed title inside 48px top bar, got %+v", feedTitle)
	}
	starBtn, ok := titleTester.Find("收藏 (s)")
	if !ok {
		t.Fatalf("expected reader star button inside BuildShellContentTitle")
	}
	if starBtn.Y < 0 || starBtn.Y+starBtn.H > 48 {
		t.Fatalf("expected reader toolbar button inside 48px top bar, got %+v", starBtn)
	}
	srcMeta, ok := titleTester.Find(a.ActiveDetail.Source.Name)
	if !ok || srcMeta.X >= starBtn.X {
		t.Fatalf("expected source avatar/name on left of reader toolbar, got src=%+v star=%+v", srcMeta, starBtn)
	}

	// Reader body itself should only show article title (no duplicate source/author/查看配图 row).
	bodyTester := ui.NewTesterWith(func(c *ui.Context) {
		tTheme, tok := a.CurrentTheme(c)
		c.SetTheme(tTheme)
		a.buildReaderBody(c, tok, *a.ActiveDetail, false)
	}, 720, 480, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	bodyTester.Frame()
	if !bodyTester.HasText(a.ActiveDetail.Title) {
		t.Fatalf("expected article title in reader body")
	}
	if bodyTester.HasText(a.ActiveDetail.Source.Name) || bodyTester.HasText("查看配图") {
		t.Fatalf("expected reader body header to only show title, got texts: %v", bodyTester.Texts())
	}
	if err := titleTester.Click("批量选择"); err != nil {
		t.Fatalf("click batch toggle in shell titlebar: %v", err)
	}
	titleTester.Frame()
	if !a.BatchMode {
		t.Fatalf("expected BatchMode active from shell titlebar click")
	}
}

func TestWeReadQRScanAndSettingsSync(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	h.waitUntil(2*time.Second, func() bool {
		return a.SettingsLoaded
	})
	a.OpenSettings()
	h.frame()

	// 1. Reading settings synced with web (line_height + remember_position)
	if !tester.HasText("正文行高") || !tester.HasText("记住阅读位置") {
		t.Fatalf("expected web-synced reading settings (正文行高, 记住阅读位置)")
	}
	if err := tester.Click("2.00"); err != nil {
		t.Fatalf("click line height 2.00: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.SettingsData.Reader.LineHeight == 2.0
	})

	// 2. Subscriptions & WeRead QR scan
	a.SettingsState.Category = "sources"
	h.frame()
	if !tester.HasText("微信读书扫码登录") || !tester.HasText("重新扫码") {
		t.Fatalf("expected WeRead QR login controls in sources settings")
	}
	if err := tester.Click("重新扫码"); err != nil {
		t.Fatalf("click fetch WeRead QR: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.WechatQR != nil && a.WechatQR.QRCode != ""
	})
	h.frame()
	if src := a.images.Get(a.WechatQR.QRCode); src == nil {
		t.Fatalf("expected valid PNG QR image decoded in ImageStore")
	}
	if !tester.HasText("使用手机微信扫一扫登录微信读书") {
		t.Fatalf("expected WeRead QR scan instructions visible")
	}
	a.stopWeReadScan()

	// 3. AI & Automation synced panels
	a.SettingsState.Category = "ai"
	h.frame()
	for _, want := range []string{"默认摘要样式", "自定义提示词", "新建定时报告规则", "添加推送渠道", "新建关键字过滤规则", "启用 MCP Server"} {
		if !tester.HasText(want) {
			t.Fatalf("expected AI & Automation section %q", want)
		}
	}

	// 4. Data & Backup synced panels
	a.SettingsState.Category = "storage"
	h.frame()
	for _, want := range []string{"每日自动备份", "保留自动备份份数", "导出备份", "从备份恢复"} {
		if !tester.HasText(want) {
			t.Fatalf("expected storage section %q", want)
		}
	}
}

func TestSettingsPagesNoHorizontalOverflow(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	h.waitUntil(2*time.Second, func() bool {
		return a.SettingsLoaded
	})
	a.loadAutomationData()
	a.loadMCPTokens()
	h.waitUntil(2*time.Second, func() bool {
		return len(a.Channels) > 0 && len(a.MCPTokens) > 0
	})

	// Stress test long unspaced URLs, tokens, paths, and expanded panels.
	a.Sources = append(a.Sources, api.Source{
		ID:      999,
		Kind:    "wechat",
		Name:    "一个非常长的订阅源名称用来测试行内对齐与换行表现",
		FeedURL: "https://rsshub.example.org/wechat/mp/msgalbum/MzI5OTk5OTk5OQ==/1234567890abcdefghijklmnopqrstuvwxyz",
		Enabled: true,
	})
	a.WechatEnabled = true
	a.WechatScanning = true
	a.WechatScanText = "等待微信扫码确认中，状态文本可能比较长"
	a.EmailTestStatus = "连接成功（IMAP 993 TLS 正常）"
	a.AITestStatus = "连接正常（142 ms）"
	a.NewMCPToken = "rill_mcp_live_1234567890abcdef1234567890abcdef"
	a.RevealedFeed = "rill_feed_token_1234567890abcdef1234567890abcdef"
	a.DataDir = "/Users/hejiajun/Library/Application Support/rill-desktop/data"
	a.CacheDir = "/Users/hejiajun/Library/Application Support/rill-desktop/cache"

	a.OpenSettings()
	h.frame()
	if !tester.HasText("设置") || tester.HasText("Rill 设置") {
		t.Fatalf("expected settings dialog title '设置' without 'Rill 设置'")
	}

	// Measure the Settings surface directly across tall desktop & narrow viewports
	// (so every offscreen item is laid out) as well as real scrollable dialog height (660px).
	for _, vp := range []struct {
		name      string
		w, h      int
		narrow    bool
		minMargin float32
	}{
		{name: "desktop-full", w: 920, h: 3200, narrow: false, minMargin: 18},
		{name: "desktop-scroll", w: 920, h: 660, narrow: false, minMargin: 18},
		{name: "narrow-full", w: 640, h: 3800, narrow: true, minMargin: 12},
	} {
		for _, cat := range []string{"reading", "sources", "ai", "storage"} {
			a.SettingsState.Category = cat
			st := ui.NewTesterWith(func(c *ui.Context) {
				tTheme, tok := a.CurrentTheme(c)
				c.SetTheme(tTheme)
				ui.Box(c).Size(float32(vp.w), float32(vp.h)).Clip().Children(func() {
					cats := a.buildSettingsCategories(tok)
					components.Settings(c, &a.SettingsState, cats, components.SettingsOptions{
						Narrow:            vp.narrow,
						Title:             "设置",
						SearchPlaceholder: "搜索设置项...",
						CloseLabel:        "关闭设置",
						Close:             func() { a.SettingsOpen = false },
					})
				})
			}, vp.w, vp.h, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			st.Frame()

			maxRight := float32(vp.w) - vp.minMargin
			for _, node := range st.AccessAll() {
				r := node.Bounds
				if r.W <= 0 || r.H <= 0 {
					continue
				}
				if node.Name == "" || node.Name == "关闭设置" || node.Name == "Settings category" || node.Name == "Search settings" {
					if r.X+r.W > float32(vp.w)+0.5 {
						t.Errorf("%s/%s: chrome %q overflows viewport: r=%+v", vp.name, cat, node.Name, r)
					}
					continue
				}
				if r.X < 0 || r.X+r.W > maxRight {
					t.Errorf("%s/%s: element %q (%v) right=%v exceeds maxRight=%v (r=%+v)",
						vp.name, cat, node.Name, node.Role, r.X+r.W, maxRight, r)
				}
			}
			for _, txt := range st.Texts() {
				if txt == "关闭设置" {
					continue
				}
				r, ok := st.Find(txt)
				if !ok || r.W <= 0 || r.H <= 0 {
					continue
				}
				if r.X < 0 || r.X+r.W > maxRight {
					t.Errorf("%s/%s: text %q right=%v exceeds maxRight=%v (r=%+v)",
						vp.name, cat, txt, r.X+r.W, maxRight, r)
				}
			}
		}
	}
}

func TestNotesFilterAndSummaryDrawer(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester
	if a.ActiveDetail == nil {
		t.Fatal("expected active article detail")
	}

	// Summary points must not appear inline between title and body until summary drawer is opened
	if a.ShowSummary {
		t.Fatal("expected ShowSummary=false initially")
	}
	if a.ActiveDetail.Summary != nil && len(a.ActiveDetail.Summary.Points) > 0 {
		if tester.HasText("• " + a.ActiveDetail.Summary.Points[0]) {
			t.Fatal("did not expect AI summary point rendered inline before opening drawer")
		}
	}

	if err := tester.Click("AI 摘要"); err != nil {
		t.Fatalf("click AI 摘要: %v", err)
	}
	h.frame()
	if !a.ShowSummary {
		t.Fatal("expected ShowSummary=true after clicking toolbar AI 摘要")
	}
	h.waitUntil(2*time.Second, func() bool {
		return a.ActiveDetail.Summary != nil && len(a.ActiveDetail.Summary.Points) > 0 && !a.SummaryStreaming
	})
	h.frame()
	if !tester.HasText("• " + a.ActiveDetail.Summary.Points[0]) {
		t.Fatalf("expected AI summary point visible in drawer")
	}

	// Add a note and verify "我的笔记" filter returns matching articles
	a.NoteBodyInput = "笔记筛选验证"
	before := len(a.ActiveDetail.Notes)
	a.AddNote()
	h.waitUntil(2*time.Second, func() bool {
		return len(a.ActiveDetail.Notes) == before+1
	})
	h.frame()

	if err := tester.Click("我的笔记"); err != nil {
		t.Fatalf("click 我的笔记: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return !a.LoadingItems && a.Filter.Type == FilterNotes && len(a.Entries) > 0
	})
	if a.Stats.Notes < 1 {
		t.Fatalf("expected Stats.Notes >= 1, got %d", a.Stats.Notes)
	}
}
