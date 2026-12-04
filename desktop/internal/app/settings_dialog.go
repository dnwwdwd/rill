package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"rill-desktop/internal/theme"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// OpenSettings opens the row-based settings modal and refreshes auxiliary data.
func (a *App) OpenSettings() {
	a.syncReadingDraftFromSettings()
	a.SettingsOpen = true
	a.loadAutomationData()
	a.loadMCPTokens()
}

// OpenWeReadSettings opens Settings directly on the Subscriptions & WeRead QR section.
func (a *App) OpenWeReadSettings() {
	a.SettingsState.Category = "sources"
	a.OpenSettings()
	if !a.WechatEnabled {
		a.toggleWechatEnabled(true)
	}
	a.startWeReadScan()
}

func (a *App) syncReadingDraftFromSettings() {
	r := a.SettingsData.Reader
	a.ReadingAutoRead = r.AutoRead
	a.ReadingRememberPos = r.RememberPosition
	switch r.FontSize {
	case 15:
		a.ReadingSizeIdx = 0
	case 16:
		a.ReadingSizeIdx = 1
	case 18:
		a.ReadingSizeIdx = 3
	case 20:
		a.ReadingSizeIdx = 4
	case 22:
		a.ReadingSizeIdx = 5
	default:
		a.ReadingSizeIdx = 2 // 17px
	}
	switch {
	case r.LineWidth > 0 && r.LineWidth <= 620:
		a.ReadingWidthIdx = 0
	case r.LineWidth >= 780:
		a.ReadingWidthIdx = 2
	default:
		a.ReadingWidthIdx = 1 // 700px
	}
	switch {
	case r.LineHeight > 0 && r.LineHeight <= 1.67:
		a.ReadingLineHeightIdx = 0 // 1.60
	case r.LineHeight >= 1.93:
		a.ReadingLineHeightIdx = 3 // 2.00
	case r.LineHeight >= 1.80:
		a.ReadingLineHeightIdx = 2 // 1.85
	default:
		a.ReadingLineHeightIdx = 1 // 1.75
	}
	if a.ReaderFontFamily == "serif" {
		a.ReadingFontIdx = 1
	} else {
		a.ReadingFontIdx = 0
	}

	ai := a.SettingsData.AI
	a.AIEnabled = ai.Enabled
	a.AIModel = ai.Model
	a.AIBaseURL = ai.BaseURL
	if ai.SummaryStyle == "one" {
		a.AISummaryStyleIdx = 1
	} else {
		a.AISummaryStyleIdx = 0
	}
	a.AITargetLang = ai.TargetLang
	switch ai.TargetLang {
	case "en":
		a.AITargetLangIdx = 1
	case "ja":
		a.AITargetLangIdx = 2
	case "ko":
		a.AITargetLangIdx = 3
	default:
		a.AITargetLangIdx = 0
	}
	a.AICustomPrompt = ai.Prompts.SummaryBullets
	a.AIPromptSummaryBullets = ai.Prompts.SummaryBullets
	a.AIPromptSummaryOne = ai.Prompts.SummaryOne
	a.AIPromptDigestBatch = ai.Prompts.DigestBatch
	a.AIPromptDigestMerge = ai.Prompts.DigestMerge

	a.WechatEnabled = a.SettingsData.Wechat.Enabled

	em := a.SettingsData.Email
	a.EmailEnabled = em.Enabled
	a.EmailBlockRemoteImages = em.BlockRemoteImages
	if len(em.Accounts) > 0 {
		if a.EmailSelectedIdx < 0 || a.EmailSelectedIdx >= len(em.Accounts) {
			a.EmailSelectedIdx = 0
		}
		a.loadEmailAccountDraft(em.Accounts[a.EmailSelectedIdx])
	}

	a.MCPEnabled = a.SettingsData.MCP.Enabled
	a.BackupDaily = a.SettingsData.Backup.Daily
	switch a.SettingsData.Backup.Keep {
	case 3:
		a.BackupKeepIdx = 0
	case 14:
		a.BackupKeepIdx = 2
	case 30:
		a.BackupKeepIdx = 3
	default:
		a.BackupKeepIdx = 1 // 7
	}
}

func (a *App) loadAutomationData() {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		channels, cErr := a.client.GetChannels(ctx)
		rules, rErr := a.client.GetDigestRules(ctx)
		reports, repErr := a.client.GetDigestReports(ctx, 10)
		filters, fErr := a.client.GetFilterRules(ctx)
		a.runOnUI(func() {
			if cErr == nil {
				a.Channels = channels
			}
			if rErr == nil {
				a.DigestRules = rules
			}
			if repErr == nil {
				a.DigestReports = reports
			}
			if fErr == nil {
				a.FilterRules = filters
			}
		})
	}()
}

func (a *App) loadMCPTokens() {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tokens, err := a.client.GetMCPTokens(ctx)
		if err == nil {
			a.runOnUI(func() { a.MCPTokens = tokens })
		}
	}()
}

func (a *App) buildSettingsDialog(c *ui.Context, tok theme.Tokens) {
	w, h := c.Size()
	prevOpen := a.SettingsOpen
	ui.Box(c).Key("settings-dialog-host").Children(func() {
		components.Dialog(c, &a.SettingsOpen, components.DialogOptions{
			Label: "设置",
		}, func(panel ui.Element) {
			panelW := min(float32(920), max(float32(520), w-60))
			panelH := min(float32(660), max(float32(420), h-60))
			panel.Width(panelW).Height(panelH).Padding(0).Gap(0).Clip()

			cats := a.buildSettingsCategories(tok)
			components.Settings(c, &a.SettingsState, cats, components.SettingsOptions{
				Narrow:            panelW < 680,
				Title:             "设置",
				SearchPlaceholder: "搜索设置项...",
				CloseLabel:        "关闭设置",
				Close: func() {
					a.SettingsOpen = false
					a.stopWeReadScan()
				},
			})
		})
	})
	if prevOpen && !a.SettingsOpen {
		a.stopWeReadScan()
	}
}

func (a *App) buildSettingsCategories(tok theme.Tokens) []components.SettingsCategory {
	return []components.SettingsCategory{
		{
			ID: "reading", Title: "外观与阅读", Icon: lucide.BookOpen(),
			Groups: []components.SettingsGroup{
				{
					ID: "appearance", Title: "桌面外观",
					Items: []components.SettingsItem{
						{
							ID: "theme-mode", Title: "明暗模式", Description: "切换浅色纸面或深色护眼主题",
							Keywords: []string{"theme", "dark", "light", "主题"},
							Build: func(c *ui.Context) {
								idx := 0
								switch a.cfg.ThemeOverride {
								case "light":
									idx = 1
								case "dark":
									idx = 2
								}
								if segmentedControl(c, tok, &idx, "跟随系统", "浅色", "深色") {
									themeVal := "system"
									switch idx {
									case 1:
										a.cfg.ThemeOverride = "light"
										themeVal = "light"
										mygo.Theme.SetSource(mygo.ThemeLight)
									case 2:
										a.cfg.ThemeOverride = "dark"
										themeVal = "dark"
										mygo.Theme.SetSource(mygo.ThemeDark)
									default:
										a.cfg.ThemeOverride = ""
										mygo.Theme.SetSource(mygo.ThemeSystem)
									}
									a.SaveConfig()
									a.patchReaderSetting("theme", themeVal)
								}
							},
						},
						{
							ID: "accent-color", Title: "强调色印记", Description: "黑白纸页保持不变，仅更换强调色点缀",
							Keywords: []string{"accent", "color", "强调色"},
							Stacked:  true,
							Build: func(c *ui.Context) {
								ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(6).Children(func() {
									cur := theme.NormalizeAccent(a.cfg.AccentOverride)
									for _, preset := range theme.AccentPresets {
										p := preset
										selected := cur == p.ID
										btn := ui.ButtonBase(c).Key("accent-"+p.ID).Label(p.Label).
											Padding(4, 9).Radius(999).Shrink(0).
											Background(ui.Hex(p.Hex).Alpha(0.12)).
											Border(1, func() ui.Color {
												if selected {
													return ui.Hex(p.Hex)
												}
												return tok.Line
											}())
										btn.Children(func() {
											ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
												ui.Box(c).Size(10, 10).Radius(5).Shrink(0).Background(ui.Hex(p.Hex))
												components.Text(c, p.Label).FontSize(11).SingleLine().TextColor(tok.Ink)
											})
										})
										if btn.Clicked() {
											a.cfg.AccentOverride = p.ID
											a.LastRenderedSignature = ""
											a.SaveConfig()
											a.patchReaderSetting("accent", p.ID)
										}
									}
								})
							},
						},
					},
				},
				{
					ID: "typography", Title: "正文排版与列表",
					Items: []components.SettingsItem{
						{
							ID: "font-family", Title: "正文字体", Description: "无衬线更利落，衬线适合长文沉浸阅读",
							Build: func(c *ui.Context) {
								if segmentedControl(c, tok, &a.ReadingFontIdx, "无衬线", "衬线") {
									if a.ReadingFontIdx == 1 {
										a.ReaderFontFamily = "serif"
									} else {
										a.ReaderFontFamily = "sans"
									}
									a.LastRenderedSignature = ""
								}
							},
						},
						{
							ID: "font-size", Title: "正文字号", Description: "控制 WebView 正文默认文字大小",
							Keywords: []string{"font", "size", "字号"},
							Build: func(c *ui.Context) {
								if segmentedControl(c, tok, &a.ReadingSizeIdx, "15", "16", "17", "18", "20", "22") {
									sizes := []int{15, 16, 17, 18, 20, 22}
									a.patchReaderSetting("font_size", sizes[a.ReadingSizeIdx])
								}
							},
						},
						{
							ID: "line-height", Title: "正文行高", Description: "控制段落行距（与 Web 端同步）",
							Keywords: []string{"line", "height", "行高", "行距"},
							Build: func(c *ui.Context) {
								if segmentedControl(c, tok, &a.ReadingLineHeightIdx, "1.60", "1.75", "1.85", "2.00") {
									heights := []float64{1.60, 1.75, 1.85, 2.00}
									a.patchReaderSetting("line_height", heights[a.ReadingLineHeightIdx])
								}
							},
						},
						{
							ID: "line-width", Title: "阅读行宽", Description: "控制正文最大列宽以保持舒适视线折返",
							Build: func(c *ui.Context) {
								if segmentedControl(c, tok, &a.ReadingWidthIdx, "紧凑", "适中", "宽松") {
									widths := []int{600, 700, 820}
									a.patchReaderSetting("line_width", widths[a.ReadingWidthIdx])
								}
							},
						},
						{
							ID: "auto-read", Title: "打开文章自动标为已读",
							Build: func(c *ui.Context) {
								if components.Switch(c, &a.ReadingAutoRead, "").Changed() {
									a.patchReaderSetting("auto_read", a.ReadingAutoRead)
								}
							},
						},
						{
							ID: "remember-pos", Title: "记住阅读位置", Description: "下次回到应用时恢复当前阅读视图与文章",
							Keywords: []string{"remember", "position", "阅读位置"},
							Build: func(c *ui.Context) {
								if components.Switch(c, &a.ReadingRememberPos, "").Changed() {
									a.patchReaderSetting("remember_position", a.ReadingRememberPos)
								}
							},
						},
						{
							ID: "merge-dup", Title: "列表中合并重复标题",
							Build: func(c *ui.Context) {
								if components.Switch(c, &a.MergeDuplicates, "").Changed() {
									a.rebuildEntries()
									a.SaveConfig()
								}
							},
						},
					},
				},
			},
		},
		{
			ID: "sources", Title: "订阅与同步", Icon: lucide.Rss(),
			Groups: []components.SettingsGroup{
				{
					ID: "wechat-bridge", Title: "微信公众号接入",
					Items: a.buildWechatSettingItems(tok),
				},
				{
					ID: "email-imap", Title: "邮箱 Newsletter 同步",
					Items: a.buildEmailSettingItems(tok),
				},
				{
					ID: "sources-list", Title: "已订阅源",
					Actions: func(c *ui.Context) {
						ui.Row(c).AlignItems(ui.Center).Wrap().Gap(6).Shrink(0).Children(func() {
							if components.Button(c, "导出 OPML", components.ButtonOutline).Shrink(0).Clicked() {
								a.exportOPMLToFile()
							}
							if components.Button(c, "导入 OPML", components.ButtonOutline).Shrink(0).Clicked() {
								a.importOPMLFromFile()
							}
							if components.Button(c, "添加订阅源", components.ButtonPrimary).Shrink(0).Clicked() {
								a.SettingsOpen = false
								a.OpenAddSource()
							}
						})
					},
					Items: a.buildSettingsSourceItems(tok),
				},
			},
		},
		{
			ID: "ai", Title: "AI 与自动化", Icon: lucide.Sparkles(),
			Groups: []components.SettingsGroup{
				{
					ID: "ai-cfg", Title: "AI 摘要与翻译",
					Items: a.buildAISettingItems(tok),
				},
				{
					ID: "digest-rules", Title: fmt.Sprintf("定时报告 (%d)", len(a.DigestRules)),
					Items: a.buildDigestSettingItems(tok),
				},
				{
					ID: "channels-list", Title: fmt.Sprintf("推送渠道 (%d) / 过滤规则 (%d)", len(a.Channels), len(a.FilterRules)),
					Items: a.buildChannelAndFilterSettingItems(tok),
				},
				{
					ID: "mcp-base", Title: "MCP 服务接入",
					Items: a.buildMCPSettingItems(tok),
				},
			},
		},
		{
			ID: "storage", Title: "数据与系统", Icon: lucide.Database(),
			Groups: []components.SettingsGroup{
				{
					ID: "backup-now", Title: "备份与订阅输出",
					Items: a.buildBackupSettingItems(tok),
				},
				{
					ID: "standalone-info", Title: "本地引擎与运行模式",
					Items: []components.SettingsItem{
						{
							ID: "run-mode", Title: "运行模式",
							Keywords: []string{"demo", "local", "演示", "本地"},
							Description: func() string {
								if a.cfg.DemoMode {
									return "当前处于离线演示数据预览模式"
								}
								return "本地单机版（免登录 · 内置 SQLite 引擎）"
							}(),
							Build: func(c *ui.Context) {
								if a.cfg.DemoMode {
									if components.Button(c, "切回本地数据库", components.ButtonPrimary).Shrink(0).Clicked() {
										a.SettingsOpen = false
										a.EnterLocalMode()
									}
									return
								}
								if components.Button(c, "体验演示数据", components.ButtonSecondary).Shrink(0).Clicked() {
									a.SettingsOpen = false
									a.EnterDemoMode()
								}
							},
						},
						{
							ID: "data-dir", Title: "本地数据目录",
							Description: a.DataDir,
							Build: func(c *ui.Context) {
								if components.Button(c, "复制路径", components.ButtonOutline).Shrink(0).Clicked() && a.DataDir != "" {
									c.Services().WriteClipboard(a.DataDir)
									a.Toast(components.ToastSuccess, "已复制数据目录路径")
								}
							},
						},
						{
							ID: "cache-dir", Title: "媒体缓存目录",
							Description: a.CacheDir,
							Build: func(c *ui.Context) {
								if components.Button(c, "复制路径", components.ButtonOutline).Shrink(0).Clicked() && a.CacheDir != "" {
									c.Services().WriteClipboard(a.CacheDir)
									a.Toast(components.ToastSuccess, "已复制缓存目录路径")
								}
							},
						},
					},
				},
			},
		},
	}
}

func (a *App) patchReaderSetting(key string, val any) {
	a.patchSetting(map[string]any{
		"reader": map[string]any{key: val},
	})
}

func (a *App) patchSetting(patch map[string]any) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		updated, err := a.client.PatchSettings(ctx, patch)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "保存设置失败："+err.Error())
				return
			}
			a.SettingsData = updated
			a.syncReadingDraftFromSettings()
			a.LastRenderedSignature = ""
		})
	}()
}

func (a *App) saveAIConfig() {
	aiPatch := map[string]any{
		"enabled":  a.AIEnabled,
		"base_url": strings.TrimSpace(a.AIBaseURL),
		"model":    strings.TrimSpace(a.AIModel),
	}
	if strings.TrimSpace(a.AIKeyInput) != "" {
		aiPatch["api_key"] = strings.TrimSpace(a.AIKeyInput)
	}
	a.patchSetting(map[string]any{"ai": aiPatch})
	a.AIKeyInput = ""
	a.Toast(components.ToastSuccess, "AI 配置已保存")
}

func (a *App) saveAIPrompts() {
	a.patchSetting(map[string]any{
		"ai": map[string]any{
			"prompts": map[string]any{
				"summary_bullets": a.AIPromptSummaryBullets,
				"summary_one":     a.AIPromptSummaryOne,
				"digest_batch":    a.AIPromptDigestBatch,
				"digest_merge":    a.AIPromptDigestMerge,
			},
		},
	})
	a.Toast(components.ToastSuccess, "AI 提示词已保存")
}

func (a *App) runAITest() {
	if a.client == nil {
		return
	}
	a.AITestStatus = "测试中..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.client.TestAI(ctx)
		a.runOnUI(func() {
			if err != nil {
				a.AITestStatus = "失败：" + err.Error()
				return
			}
			a.AITestStatus = fmt.Sprintf("连接正常（%d ms）", res.LatencyMs)
		})
	}()
}
