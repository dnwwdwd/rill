package app

import (
	"runtime"
	"strconv"
	"strings"

	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func modKeyLabel() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}

func modCompactLabel() string {
	if runtime.GOOS == "darwin" {
		return "⌘"
	}
	return "Ctrl+"
}

// AttachShell binds a real shell.Shell and creates the embedded reader WebView.
func (a *App) AttachShell(sh *shell.Shell) {
	a.shell = sh
	a.win = sh.Window()
	if a.win == nil {
		return
	}
	a.win.OnClose(func(_ *mygo.CloseEvent) {
		a.SaveConfig()
		a.CloseLocalServer()
	})
	wv, err := a.win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: "#fafaf8",
	})
	if err == nil && wv != nil {
		a.readerWVNode = wv
		a.readerWV = MyGoReaderWebView{View: wv}
		wv.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
			if idxStr, ok := strings.CutPrefix(e.URL, "rill://image/"); ok {
				e.PreventDefault()
				if idx, convErr := strconv.Atoi(idxStr); convErr == nil {
					a.runOnUI(func() {
						a.OpenImagePreview(a.RenderedDoc.Images, idx)
					})
				}
				return
			}
			// Open external clicked article links in the user's default browser.
			if e.UserInitiated && (strings.HasPrefix(e.URL, "http://") || strings.HasPrefix(e.URL, "https://")) {
				e.PreventDefault()
				if a.services != (ui.Services{}) && ui.SafeToOpen(e.URL) {
					a.services.OpenURL(e.URL)
				}
			}
		})
	}
}

// ThemeResolver returns the per-frame *ui.Theme callback for sidebar.ShellOptions.Theme.
func (a *App) ThemeResolver(c *ui.Context) *ui.Theme {
	t, _ := a.CurrentTheme(c)
	return t
}

// BuildShellLeft renders the left sidebar inside sidebar.Shell.
func (a *App) BuildShellLeft(c *ui.Context) {
	_, tok := a.CurrentTheme(c)
	if a.ShowConnect || a.FocusMode {
		return
	}
	a.buildLeftSidebar(c, tok)
}

// BuildShellLeftHeader renders trailing controls beside the sidebar toggle.
func (a *App) BuildShellLeftHeader(c *ui.Context) {
	_, tok := a.CurrentTheme(c)
	if a.ShowConnect || a.FocusMode {
		return
	}
	a.buildLeftHeader(c, tok)
}

// BuildShellLeftToolbar renders the fixed bottom toolbar under the left sidebar.
func (a *App) BuildShellLeftToolbar(c *ui.Context) {
	_, tok := a.CurrentTheme(c)
	if a.ShowConnect || a.FocusMode {
		return
	}
	a.buildLeftToolbar(c, tok)
}

func (a *App) shellFeedTitleWidth(c *ui.Context) float32 {
	listW := a.SplitListWidth
	if listW <= 0 {
		listW = 380
	}
	if listW < 280 {
		listW = 280
	}
	winW, _ := c.Size()
	if a.shell != nil && a.shell.LeftExpanded() {
		leftW := a.shell.LeftWidth()
		if winW > 0 {
			maxList := winW - leftW - 360
			if listW > maxList {
				listW = max(float32(280), maxList)
			}
		}
		return max(float32(140), listW-16)
	}
	if winW > 0 {
		maxList := winW - 360
		if listW > maxList {
			listW = max(float32(280), maxList)
		}
	}
	bar := c.TitleBar()
	leftInset := max(float32(8), bar.Left)
	if runtime.GOOS == "darwin" && bar.Left > 0 {
		leftInset += 16
	}
	toggleSize := max(float32(32), c.Theme().Rem(2))
	startX := leftInset + toggleSize + 8
	return max(float32(140), listW-startX)
}

// BuildShellContentTitle places the feed header actions and reader toolbar directly
// inside sidebar.Shell's unified 48px top bar so both middle and right panes sit
// flush at the top without a blank header gap.
func (a *App) BuildShellContentTitle(c *ui.Context) {
	if a.ShowConnect {
		return
	}
	_, tok := a.CurrentTheme(c)
	t := c.Theme()

	if a.FocusMode && a.ActiveDetail != nil {
		detail := *a.ActiveDetail
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(t.Space(1.5)).Padding(0, t.Space(2), 0, 0).Children(func() {
			if components.Button(c, "退出专注 (Esc)", components.ButtonGhost).Clicked() {
				a.FocusMode = false
			}
			ui.Spacer(c)
			if components.IconButton(c, lucide.Star(), "收藏", components.IconButtonPlain).Clicked() {
				a.ToggleItemStarred(detail.ID, detail.StarredAt == nil)
			}
			if components.IconButton(c, lucide.Check(), "标为已读/未读", components.IconButtonPlain).Clicked() {
				a.ToggleItemRead(detail.ID, detail.ReadAt == nil)
			}
			if components.IconButton(c, lucide.Minimize2(), "退出专注阅读", components.IconButtonPlain).Clicked() {
				a.FocusMode = false
			}
		})
		return
	}

	feedTitleW := a.shellFeedTitleWidth(c)
	ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
		ui.Row(c).Key("shell-feed-titlebar").Width(feedTitleW).Shrink(0).FillHeight().
			AlignItems(ui.Center).Padding(0, t.Space(3), 0, 0).Children(func() {
			a.buildFeedTitleBar(c, tok)
		})
		vDivider(c, tok)
		ui.Row(c).Key("shell-reader-titlebar").Grow(1).MinWidth(0).FillHeight().
			AlignItems(ui.Center).Padding(0, t.Space(2), 0, t.Space(3)).Children(func() {
			if a.ActiveDetail != nil {
				a.buildReaderToolbar(c, tok, *a.ActiveDetail)
			}
		})
	})
}

// BuildShellContent renders the main content region inside sidebar.Shell (or Connect/Focus).
func (a *App) BuildShellContent(c *ui.Context) {
	a.services = c.Services()
	a.flushToasts(c)
	_, tok := a.CurrentTheme(c)
	a.registerGlobalShortcuts(c)

	if a.ShowConnect {
		a.buildConnectView(c, tok)
		return
	}
	if a.FocusMode && a.ActiveDetail != nil {
		a.buildFocusReader(c, tok)
		a.buildOverlays(c, tok)
		return
	}

	split := components.Split(c, &a.SplitListWidth,
		func() { a.buildArticleList(c, tok) },
		func() { a.buildReaderPane(c, tok) },
		components.SplitOptions{
			FirstMin:  280,
			SecondMin: 360,
			Default:   380,
		},
	).Fill()
	if split.Changed() {
		a.SaveConfig()
	}

	a.buildOverlays(c, tok)
}

// BuildStandaloneView renders the full desktop UI inside a plain ui.Context (used by ui.NewTester).
func (a *App) BuildStandaloneView(c *ui.Context) {
	t, tok := a.CurrentTheme(c)
	c.SetTheme(t)
	a.services = c.Services()
	a.flushToasts(c)
	a.registerGlobalShortcuts(c)

	if a.ShowConnect {
		a.buildConnectView(c, tok)
		components.Toasts(c)
		return
	}
	if a.FocusMode && a.ActiveDetail != nil {
		a.buildFocusReader(c, tok)
		a.buildOverlays(c, tok)
		components.Toasts(c)
		return
	}

	ui.Row(c).Fill().Background(tok.Paper).Children(func() {
		ui.Column(c).Width(240).Shrink(0).FillHeight().Background(tok.Paper).Children(func() {
			ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
				a.buildLeftSidebar(c, tok)
			})
			hDivider(c, tok)
			ui.Row(c).FillWidth().Padding(8).Children(func() {
				a.buildLeftToolbar(c, tok)
			})
		})
		vDivider(c, tok)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			split := components.Split(c, &a.SplitListWidth,
				func() { a.buildArticleList(c, tok) },
				func() { a.buildReaderPane(c, tok) },
				components.SplitOptions{
					FirstMin:  240,
					SecondMin: 320,
					Default:   380,
				},
			).Fill()
			if split.Changed() {
				a.SaveConfig()
			}
		})
	})

	a.buildOverlays(c, tok)
	components.Toasts(c)
}

func hDivider(c *ui.Context, tok theme.Tokens) {
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(tok.Line)
}

func vDivider(c *ui.Context, tok theme.Tokens) {
	ui.Box(c).FillHeight().Width(1).Shrink(0).Background(tok.Line)
}

// segmentedControl renders a content-hugging pill segmented control using
// ui.TabsBase without capturing ui.Element handles in Draw callbacks (safe
// inside Dialog exit transitions). Returns true if selection changed.
func segmentedControl(c *ui.Context, tok theme.Tokens, selected *int, labels ...string) bool {
	t := c.Theme()
	prev := *selected
	tabs := ui.TabsBase(c, selected, len(labels))
	pill := t.Space(4.5)
	track := tok.Ink.Alpha(0.06)
	if tok.Dark {
		track = ui.RGBA(255, 255, 255, 0.07)
	}
	tabs.List.Padding(t.Space(0.75)).Gap(t.Space(0.5)).Radius(pill).Background(track).AlignSelf(ui.Start).Shrink(0)
	tabs.List.Children(func() {
		for i, label := range labels {
			on := i == *selected
			tab := tabs.Tab(i).Padding(t.Space(1), t.Space(2.5)).Radius(pill).Shrink(0)
			if on {
				tab.Background(tok.Surface).TextColor(tok.Ink).
					Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.12))
			} else {
				tab.Background(ui.Color{}).TextColor(tok.Muted)
			}
			tab.Children(func() {
				txt := components.Text(c, label).FontSize(12).SingleLine()
				if on {
					txt.Bold()
				}
			})
		}
	})
	return tabs.List.Changed() || *selected != prev
}

func (a *App) buildOverlays(c *ui.Context, tok theme.Tokens) {
	a.buildCommandPalette(c, tok)
	a.buildSourceDialogs(c, tok)
	a.buildSettingsDialog(c, tok)
	a.buildImagePreview(c, tok)
}

func (a *App) registerGlobalShortcuts(c *ui.Context) {
	// Cmd+K -> Command Palette
	if c.Shortcut(ui.Cmd, ui.KeyK) || c.Shortcut(ui.Ctrl, ui.KeyK) {
		if a.CmdOpen {
			a.CmdOpen = false
		} else {
			a.OpenCommandPalette()
		}
	}
	// Cmd+, -> Settings
	if c.Shortcut(ui.Cmd, ui.KeyComma) || c.Shortcut(ui.Ctrl, ui.KeyComma) {
		if a.SettingsOpen {
			a.SettingsOpen = false
		} else {
			a.OpenSettings()
		}
	}
	// Skip single-letter shortcuts while a modal/input is open.
	if a.CmdOpen || a.SettingsOpen || a.AddSourceOpen || a.EditSourceOpen || a.WatchSourceOpen || a.ImagePreviewOpen {
		return
	}
	if a.ShowConnect {
		return
	}

	if a.FocusMode && c.Shortcut(0, ui.KeyEscape) {
		a.FocusMode = false
		return
	}
	if c.Shortcut(0, ui.KeyJ) {
		a.stepArticle(1)
	}
	if c.Shortcut(0, ui.KeyK) {
		a.stepArticle(-1)
	}
	if c.Shortcut(0, ui.KeyM) && a.ActiveDetail != nil {
		a.ToggleItemRead(a.ActiveDetail.ID, a.ActiveDetail.ReadAt == nil)
	}
	if c.Shortcut(0, ui.KeyS) && a.ActiveDetail != nil {
		a.ToggleItemStarred(a.ActiveDetail.ID, a.ActiveDetail.StarredAt == nil)
	}
	if c.Shortcut(0, ui.KeyF) && a.ActiveDetail != nil {
		a.FocusMode = !a.FocusMode
	}
	if c.Shortcut(0, ui.KeyR) {
		a.RefreshAll()
	}
}

func (a *App) stepArticle(delta int) {
	if len(a.Entries) == 0 {
		return
	}
	next := a.SelectedIdx + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.Entries) {
		next = len(a.Entries) - 1
	}
	if next != a.SelectedIdx || a.ActiveDetail == nil {
		a.SelectedIdx = next
		a.ListState.ScrollIntoView(next)
		a.SelectItem(a.Entries[next].Item.ID)
	}
}

// BuildAppMenu constructs the native macOS application menu bar.
func (a *App) BuildAppMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Role: mygo.RoleAppMenu,
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				{Type: mygo.MenuItemSeparator},
				{
					Label:       "设置...",
					Accelerator: "CmdOrCtrl+,",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() { a.OpenSettings() })
					},
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: "文件",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "添加订阅源...",
					Accelerator: "CmdOrCtrl+N",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() { a.OpenAddSource() })
					},
				},
				{
					Label:       "刷新订阅源",
					Accelerator: "CmdOrCtrl+R",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() { a.RefreshAll() })
					},
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleClose},
			},
		},
		{
			Role: mygo.RoleEditMenu,
		},
		{
			Label: "阅读",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "命令面板...",
					Accelerator: "CmdOrCtrl+K",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() { a.OpenCommandPalette() })
					},
				},
				{
					Label: "切换专注阅读",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() {
							if a.ActiveDetail != nil {
								a.FocusMode = !a.FocusMode
							}
						})
					},
				},
				{
					Label: "切换深浅色主题",
					Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
						a.runOnUI(func() { a.ToggleThemeMode() })
					},
				},
				{Type: mygo.MenuItemSeparator},
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{
			Role: mygo.RoleWindowMenu,
		},
	})
}
