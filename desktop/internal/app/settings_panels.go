package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// settingFormCard renders a subtle surface container for multi-field stacked settings forms.
func settingFormCard(c *ui.Context, tok theme.Tokens, key string, build func()) {
	ui.Column(c).Key(key).FillWidth().MinWidth(0).Padding(12).Gap(10).
		Radius(10).Background(tok.Surface).Border(1, tok.Line).Children(build)
}

// settingField renders a labeled field column that participates cleanly in flex layouts.
func settingField(c *ui.Context, tok theme.Tokens, label string, build func()) ui.Element {
	col := ui.Column(c).MinWidth(0).Gap(4)
	col.Children(func() {
		if label != "" {
			components.Text(c, label).FontSize(11).TextColor(tok.Muted).SingleLine()
		}
		build()
	})
	return col
}

func (a *App) buildSettingsSourceItems(tok theme.Tokens) []components.SettingsItem {
	if len(a.Sources) == 0 {
		return []components.SettingsItem{{
			ID: "no-sources", Title: "暂无订阅源", Description: "点击右上角「添加订阅源」或「导入 OPML」开始订阅",
		}}
	}
	items := make([]components.SettingsItem, 0, len(a.Sources))
	for _, src := range a.Sources {
		s := src
		enabled := s.Enabled
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("src-%d", s.ID),
			Title:       s.Name,
			Description: s.FeedURL,
			Keywords:    []string{s.Kind, s.FeedURL},
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if components.Switch(c, &enabled, "").Changed() {
						a.toggleSourceEnabled(s)
					}
					if components.IconButton(c, lucide.RefreshCw(), "立即刷新", components.IconButtonCompact).Shrink(0).Clicked() {
						a.refreshSingleSource(s.ID)
					}
					if components.Button(c, "编辑", components.ButtonGhost).Shrink(0).Clicked() {
						a.SettingsOpen = false
						a.OpenEditSource(s)
					}
					if components.Button(c, "关注", components.ButtonGhost).Shrink(0).Clicked() {
						a.SettingsOpen = false
						a.OpenWatchSource(s)
					}
				})
			},
		})
	}
	return items
}

func (a *App) buildWechatSettingItems(tok theme.Tokens) []components.SettingsItem {
	items := []components.SettingsItem{
		{
			ID: "wechat-enabled", Title: "启用公众号采集",
			Description: "开启后可通过微信读书扫码登录并自动抓取已订阅公众号",
			Keywords:    []string{"wechat", "weread", "公众号", "微信读书"},
			Build: func(c *ui.Context) {
				if components.Switch(c, &a.WechatEnabled, "").Changed() {
					a.toggleWechatEnabled(a.WechatEnabled)
				}
			},
		},
	}

	if !a.WechatEnabled {
		return items
	}

	connected := a.SettingsData.Wechat.WeReadConnected
	canRenew := a.SettingsData.Wechat.WeReadCanRenew
	scanHint := "使用微信扫一扫登录微信读书，Cookie 仅加密保存在本机数据库"
	if connected && !canRenew {
		scanHint = "当前登录凭据不支持自动续期（缺少 wr_rt），建议重新扫码一次"
	}

	items = append(items, components.SettingsItem{
		ID:          "weread-scan",
		Title:       "微信读书扫码登录",
		Description: scanHint,
		Keywords:    []string{"weread", "qr", "微信读书", "扫码", "登录"},
		Build: func(c *ui.Context) {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
				statusLabel := "未连接"
				tone := components.BadgeNeutral
				if connected {
					statusLabel = "已连接"
					tone = components.BadgeAccent
				}
				components.Badge(c, statusLabel, components.BadgeOptions{Tone: tone})

				btnLabel := "获取二维码"
				if a.WechatScanning {
					btnLabel = "刷新二维码"
				} else if connected {
					btnLabel = "重新扫码"
				}
				if components.Button(c, btnLabel, components.ButtonPrimary).Shrink(0).Clicked() {
					a.startWeReadScan()
				}
				if a.WechatScanning || a.WechatQR != nil {
					if components.Button(c, "收起", components.ButtonGhost).Shrink(0).Clicked() {
						a.stopWeReadScan()
					}
				}
			})
		},
	})

	if a.WechatScanning || a.WechatQR != nil || a.WechatQRError != "" {
		items = append(items, components.SettingsItem{
			ID:       "weread-qr-panel",
			Title:    "微信读书二维码",
			Keywords: []string{"weread", "qrcode", "二维码"},
			Content: func(c *ui.Context) {
				t := c.Theme()
				ui.Row(c).Key("weread-qr-box").FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(t.Space(4)).
					Padding(t.Space(3)).Radius(10).Background(tok.Surface).Border(1, tok.Line).Children(func() {
					ui.Box(c).Size(152, 152).Shrink(0).Radius(10).Background(ui.RGB(255, 255, 255)).
						Border(1, tok.Line).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						if a.WechatQR != nil && a.WechatQR.QRCode != "" {
							if src := a.images.Get(a.WechatQR.QRCode); src != nil {
								ui.Image(c, src).Size(140, 140).Fit(ui.Contain).Radius(6)
								return
							}
						}
						if a.WechatQRError != "" {
							components.Icon(c, lucide.CircleAlert()).Size(24, 24).TextColor(tok.Danger)
							return
						}
						components.Spinner(c, 0)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						components.Text(c, "使用手机微信扫一扫登录微信读书").FontSize(13).Bold().TextColor(tok.Ink).Wrap()
						if a.WechatScanText != "" {
							components.Text(c, a.WechatScanText).FontSize(12).TextColor(tok.Accent).Wrap()
						}
						if a.WechatQRError != "" {
							components.Text(c, a.WechatQRError).FontSize(12).TextColor(tok.Danger).Wrap()
						}
						components.Text(c, "微信读书 Cookie 仅加密保存在本地 Rill 数据库，扫码确认后会自动更新订阅连接状态。").
							FontSize(11).LineHeight(1.5).TextColor(tok.Muted).Wrap()
					})
				})
			},
		})
	}

	items = append(items, components.SettingsItem{
		ID:          "wechat-resolve",
		Title:       "通过文章链接添加公众号",
		Description: "粘贴任意公众号文章 URL 解析并订阅",
		Keywords:    []string{"wechat", "公众号", "微信"},
		Stacked:     true,
		Build: func(c *ui.Context) {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Key("settings-wechat-row").Children(func() {
				components.TextBox(c, &a.WechatURLInput, components.TextBoxOptions{}).
					Grow(1).MinWidth(0).Placeholder("https://mp.weixin.qq.com/s/...").Label("公众号文章链接")
				if components.Button(c, "解析并订阅", components.ButtonSecondary).Shrink(0).Clicked() {
					a.subscribeWechatArticle()
				}
			})
		},
	})
	return items
}

func (a *App) buildEmailSettingItems(tok theme.Tokens) []components.SettingsItem {
	accounts := a.SettingsData.Email.Accounts
	items := []components.SettingsItem{
		{
			ID: "email-enabled", Title: "启用邮箱同步",
			Keywords: []string{"email", "imap", "newsletter", "邮箱"},
			Build: func(c *ui.Context) {
				if components.Switch(c, &a.EmailEnabled, "").Changed() {
					a.patchSetting(map[string]any{"email": map[string]any{"enabled": a.EmailEnabled}})
				}
			},
		},
		{
			ID: "email-block-img", Title: "拦截邮件远程图片", Description: "默认拦截跟踪像素与远程图片，阅读时可单篇或按发件人放行",
			Keywords: []string{"email", "image", "privacy", "图片"},
			Build: func(c *ui.Context) {
				if components.Switch(c, &a.EmailBlockRemoteImages, "").Changed() {
					a.patchSetting(map[string]any{"email": map[string]any{"block_remote_images": a.EmailBlockRemoteImages}})
				}
			},
		},
		{
			ID: "email-accounts", Title: fmt.Sprintf("IMAP 邮箱账号 (%d)", len(accounts)),
			Description: "支持 QQ / 163 / Gmail / Outlook 等多邮箱轮询同步",
			Keywords:    []string{"email", "imap", "qq", "gmail", "163", "邮箱"},
			Stacked:     true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "settings-email-fields", func() {
					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
						for idx, acc := range accounts {
							i := idx
							label := acc.Username
							if strings.TrimSpace(label) == "" {
								label = fmt.Sprintf("邮箱 %d", i+1)
							}
							variant := components.ButtonOutline
							if i == a.EmailSelectedIdx {
								variant = components.ButtonPrimary
							}
							if components.Button(c, label, variant).Shrink(0).Clicked() {
								a.EmailSelectedIdx = i
								a.loadEmailAccountDraft(acc)
							}
						}
						if components.Button(c, "+ 添加邮箱", components.ButtonSecondary).Shrink(0).Clicked() {
							a.addEmailAccountDraft()
						}
					})

					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(4).Children(func() {
						components.Text(c, "快捷预设：").FontSize(11).TextColor(tok.Muted).Shrink(0)
						presets := []struct {
							name, host string
							port       string
						}{
							{"QQ 邮箱", "imap.qq.com", "993"},
							{"163 邮箱", "imap.163.com", "993"},
							{"Gmail", "imap.gmail.com", "993"},
							{"Outlook", "outlook.office365.com", "993"},
						}
						for _, p := range presets {
							pr := p
							if components.Button(c, pr.name, components.ButtonGhost).Shrink(0).Clicked() {
								a.EmailHost = pr.host
								a.EmailPort = pr.port
							}
						}
					})

					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						settingField(c, tok, "IMAP 服务器", func() {
							components.TextBox(c, &a.EmailHost, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("imap.qq.com").Label("IMAP Host")
						}).Grow(1).MinWidth(0)
						settingField(c, tok, "端口", func() {
							components.TextBox(c, &a.EmailPort, components.TextBoxOptions{}).FillWidth().Placeholder("993").Label("Port")
						}).Width(96).Shrink(0)
					})
					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						settingField(c, tok, "邮箱账号", func() {
							components.TextBox(c, &a.EmailUser, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("邮箱账号").Label("Username")
						}).Grow(1).Basis(0).MinWidth(0)
						passPlaceholder := "输入授权码 / 密码"
						if a.EmailSelectedIdx >= 0 && a.EmailSelectedIdx < len(accounts) && accounts[a.EmailSelectedIdx].PasswordSet {
							passPlaceholder = "已保存授权码（留空保持不变）"
						}
						settingField(c, tok, "授权码 / 密码", func() {
							components.TextBox(c, &a.EmailPass, components.TextBoxOptions{}).FillWidth().MinWidth(0).Password().Placeholder(passPlaceholder).Label("授权码")
						}).Grow(1).Basis(0).MinWidth(0)
					})

					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(12).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
							components.Text(c, "轮询间隔").FontSize(12).TextColor(tok.Muted).SingleLine()
							segmentedControl(c, tok, &a.EmailPollIdx, "5m", "15m", "30m", "60m")
						})
						ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
							components.Text(c, "单轮上限").FontSize(12).TextColor(tok.Muted).SingleLine()
							segmentedControl(c, tok, &a.EmailSyncLimitIdx, "20", "60", "100", "200")
						})
					})

					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
						if components.Button(c, "保存邮箱配置", components.ButtonPrimary).Shrink(0).Clicked() {
							a.saveEmailAccount()
						}
						if components.Button(c, "测试 IMAP 连接", components.ButtonSecondary).Shrink(0).Clicked() {
							a.runEmailTest()
						}
						if len(accounts) > 0 && a.EmailSelectedIdx < len(accounts) {
							if components.Button(c, "删除此邮箱", components.ButtonOutline).Shrink(0).Clicked() {
								a.deleteEmailAccount(accounts[a.EmailSelectedIdx].ID)
							}
						}
						if a.EmailTestStatus != "" {
							components.Text(c, a.EmailTestStatus).FontSize(12).TextColor(tok.Muted).Shrink(1).MinWidth(0).Wrap()
						}
					})
				})
			},
		},
	}

	if len(a.SettingsData.Email.TrustedSenders) > 0 {
		items = append(items, components.SettingsItem{
			ID: "email-trusted", Title: "已信任发件人", Description: "自动放行远程图片的 Newsletter 发件人",
			Stacked: true,
			Build: func(c *ui.Context) {
				ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(6).Children(func() {
					for _, sender := range a.SettingsData.Email.TrustedSenders {
						sd := sender
						if components.Button(c, sd+" ×", components.ButtonOutline).Shrink(0).Clicked() {
							a.removeTrustedSender(sd)
						}
					}
				})
			},
		})
	}
	return items
}

func (a *App) buildAISettingItems(tok theme.Tokens) []components.SettingsItem {
	ai := a.SettingsData.AI
	return []components.SettingsItem{
		{
			ID: "ai-enabled", Title: "启用 AI 能力",
			Keywords: []string{"ai", "summary", "translate", "摘要", "翻译"},
			Build: func(c *ui.Context) {
				if components.Switch(c, &a.AIEnabled, "").Changed() {
					a.patchSetting(map[string]any{"ai": map[string]any{"enabled": a.AIEnabled}})
				}
			},
		},
		{
			ID: "ai-endpoint", Title: "Base URL 与模型", Description: "OpenAI 兼容接口地址与默认模型名称",
			Keywords: []string{"ai", "openai", "model", "key", "模型"},
			Stacked:  true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "settings-ai-fields", func() {
					settingField(c, tok, "Base URL", func() {
						components.TextBox(c, &a.AIBaseURL, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("https://api.openai.com/v1").Label("AI Base URL")
					})
					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						settingField(c, tok, "模型名称", func() {
							components.TextBox(c, &a.AIModel, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("gpt-4o-mini").Label("AI 模型")
						}).Grow(1).Basis(0).MinWidth(0)
						keyHint := "输入接口 API Key"
						if ai.APIKeySet {
							keyHint = "已保存 API Key（留空保持不变）"
						}
						settingField(c, tok, "API Key", func() {
							components.TextBox(c, &a.AIKeyInput, components.TextBoxOptions{}).FillWidth().MinWidth(0).Password().Placeholder(keyHint).Label("API Key")
						}).Grow(1).Basis(0).MinWidth(0)
					})
					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
						if components.Button(c, "保存 AI 配置", components.ButtonPrimary).Shrink(0).Clicked() {
							a.saveAIConfig()
						}
						if components.Button(c, "测试连通性", components.ButtonSecondary).Shrink(0).Clicked() {
							a.runAITest()
						}
						if a.AITestStatus != "" {
							components.Text(c, a.AITestStatus).FontSize(12).TextColor(tok.Muted).Shrink(1).MinWidth(0).Wrap()
						}
					})
				})
			},
		},
		{
			ID: "ai-summary-style", Title: "默认摘要样式", Description: fmt.Sprintf("今日调用 %d 次 · 本月累计 %d tokens", ai.UsedToday, ai.TokensMonth),
			Keywords: []string{"ai", "summary", "style", "摘要"},
			Build: func(c *ui.Context) {
				if segmentedControl(c, tok, &a.AISummaryStyleIdx, "要点列表", "一句话") {
					style := "bullets"
					if a.AISummaryStyleIdx == 1 {
						style = "one"
					}
					a.patchSetting(map[string]any{"ai": map[string]any{"summary_style": style}})
				}
			},
		},
		{
			ID: "ai-target-lang", Title: "翻译目标语言",
			Keywords: []string{"ai", "translate", "language", "翻译", "语言"},
			Build: func(c *ui.Context) {
				if segmentedControl(c, tok, &a.AITargetLangIdx, "中文", "English", "日本語", "한국어") {
					langs := []string{"zh-CN", "en", "ja", "ko"}
					a.AITargetLang = langs[a.AITargetLangIdx]
					a.patchSetting(map[string]any{"ai": map[string]any{"target_lang": a.AITargetLang}})
				}
			},
		},
		{
			ID: "ai-prompts", Title: "自定义提示词", Description: "留空时自动使用服务端默认提示词（与 Web 端同步）",
			Keywords: []string{"ai", "prompt", "提示词"},
			Stacked:  true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "settings-ai-prompts", func() {
					settingField(c, tok, "要点列表提示词", func() {
						components.TextBox(c, &a.AIPromptSummaryBullets, components.TextBoxOptions{Multiline: true}).
							FillWidth().MinWidth(0).Lines(2, 4).Placeholder(ai.PromptDefaults.SummaryBullets).Label("要点列表提示词")
					})
					settingField(c, tok, "一句话提示词", func() {
						components.TextBox(c, &a.AIPromptSummaryOne, components.TextBoxOptions{Multiline: true}).
							FillWidth().MinWidth(0).Lines(2, 4).Placeholder(ai.PromptDefaults.SummaryOne).Label("一句话提示词")
					})
					settingField(c, tok, "报告分批提示词", func() {
						components.TextBox(c, &a.AIPromptDigestBatch, components.TextBoxOptions{Multiline: true}).
							FillWidth().MinWidth(0).Lines(2, 4).Placeholder(ai.PromptDefaults.DigestBatch).Label("报告分批提示词")
					})
					settingField(c, tok, "报告简报提示词", func() {
						components.TextBox(c, &a.AIPromptDigestMerge, components.TextBoxOptions{Multiline: true}).
							FillWidth().MinWidth(0).Lines(2, 4).Placeholder(ai.PromptDefaults.DigestMerge).Label("报告简报提示词")
					})
					ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(8).Children(func() {
						if components.Button(c, "保存提示词", components.ButtonPrimary).Shrink(0).Clicked() {
							a.saveAIPrompts()
						}
						if components.Button(c, "恢复默认", components.ButtonOutline).Shrink(0).Clicked() {
							a.AIPromptSummaryBullets = ""
							a.AIPromptSummaryOne = ""
							a.AIPromptDigestBatch = ""
							a.AIPromptDigestMerge = ""
							a.saveAIPrompts()
						}
					})
				})
			},
		},
	}
}

func (a *App) buildDigestSettingItems(tok theme.Tokens) []components.SettingsItem {
	items := []components.SettingsItem{
		{
			ID: "digest-create", Title: "新建定时报告规则", Description: "按天或按周自动汇总未读文章并推送到指定渠道",
			Keywords: []string{"digest", "report", "定时报告"},
			Stacked:  true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "settings-digest-create", func() {
					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						settingField(c, tok, "规则名称", func() {
							components.TextBox(c, &a.NewDigestName, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("例如：每日早报").Label("规则名称")
						}).Grow(1).MinWidth(0)
						settingField(c, tok, "执行时间", func() {
							components.TextBox(c, &a.NewDigestTime, components.TextBoxOptions{}).FillWidth().Placeholder("08:30").Label("时间")
						}).Width(96).Shrink(0)
					})
					ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(10).Children(func() {
						segmentedControl(c, tok, &a.NewDigestPeriodIdx, "每天", "每周")
						components.Switch(c, &a.NewDigestOnlyUnread, "仅未读")
						components.Switch(c, &a.NewDigestPushEmpty, "空也推送")
					})
					if len(a.Channels) > 0 {
						settingField(c, tok, "推送渠道", func() {
							ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(8).Children(func() {
								for _, ch := range a.Channels {
									cItem := ch
									checked := a.NewDigestChannelChecked[cItem.ID]
									if components.Checkbox(c, &checked, cItem.Name).Changed() {
										if checked {
											a.NewDigestChannelChecked[cItem.ID] = true
										} else {
											delete(a.NewDigestChannelChecked, cItem.ID)
										}
									}
								}
							})
						})
					}
					ui.Row(c).FillWidth().MinWidth(0).Justify(ui.End).Children(func() {
						if components.Button(c, "创建规则", components.ButtonPrimary).Shrink(0).Clicked() {
							a.createDigestRule()
						}
					})
				})
			},
		},
	}

	for _, rule := range a.DigestRules {
		r := rule
		enabled := r.Enabled
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("digest-%d", r.ID),
			Title:       r.Name,
			Description: fmt.Sprintf("周期：%s · 时间：%s", r.Period, r.RunAtLocal),
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if components.Switch(c, &enabled, "").Changed() {
						a.toggleDigestRule(r.ID, r, enabled)
					}
					if components.Button(c, "立即生成", components.ButtonSecondary).Shrink(0).Clicked() {
						a.runDigestRule(r.ID)
					}
					if components.Button(c, "删除", components.ButtonOutline).Shrink(0).Clicked() {
						a.deleteDigestRule(r.ID)
					}
				})
			},
		})
	}

	for idx, rep := range a.DigestReports {
		if idx >= 5 {
			break
		}
		rp := rep
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("digest-rep-%d", rp.ID),
			Title:       fmt.Sprintf("报告：%s（%d 篇）", rp.RuleName, rp.ItemCount),
			Description: fmt.Sprintf("生成：%s · 推送：%s", rp.Status, rp.PushStatus),
			Build: func(c *ui.Context) {
				if components.Button(c, "推送报告", components.ButtonOutline).Shrink(0).Clicked() {
					a.pushDigestReport(rp.ID)
				}
			},
		})
	}
	return items
}

func (a *App) buildChannelAndFilterSettingItems(tok theme.Tokens) []components.SettingsItem {
	items := []components.SettingsItem{
		{
			ID: "channel-create", Title: "添加推送渠道", Description: "支持飞书群机器人与通用 Webhook",
			Keywords: []string{"channel", "webhook", "feishu", "推送", "飞书"},
			Stacked:  true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "settings-channel-create", func() {
					ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.End).Gap(8).Children(func() {
						settingField(c, tok, "渠道名称", func() {
							components.TextBox(c, &a.NewChannelName, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("渠道名称（如：飞书通知）").Label("渠道名称")
						}).Grow(1).MinWidth(0)
						settingField(c, tok, "类型", func() {
							segmentedControl(c, tok, &a.NewChannelKindIdx, "飞书", "Webhook")
						}).Shrink(0)
					})
					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						settingField(c, tok, "Webhook URL", func() {
							components.TextBox(c, &a.NewChannelURL, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("https://open.feishu.cn/open-apis/bot/v2/hook/...").Label("Webhook URL")
						}).Grow(1).MinWidth(0)
						settingField(c, tok, "Secret（可选）", func() {
							components.TextBox(c, &a.NewChannelSecret, components.TextBoxOptions{}).FillWidth().Password().Placeholder("签名密钥").Label("Secret")
						}).Width(160).Shrink(0)
					})
					ui.Row(c).FillWidth().MinWidth(0).Justify(ui.End).Children(func() {
						if components.Button(c, "添加渠道", components.ButtonPrimary).Shrink(0).Clicked() {
							a.createChannel()
						}
					})
				})
			},
		},
	}

	for _, ch := range a.Channels {
		cItem := ch
		enabled := cItem.Enabled
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("ch-%d", cItem.ID),
			Title:       cItem.Name,
			Description: fmt.Sprintf("类型：%s · %s", cItem.Kind, cItem.URLMasked),
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if components.Switch(c, &enabled, "").Changed() {
						a.toggleChannel(cItem, enabled)
					}
					if components.Button(c, "测试", components.ButtonSecondary).Shrink(0).Clicked() {
						a.testChannel(cItem.ID)
					}
					if components.Button(c, "删除", components.ButtonOutline).Shrink(0).Clicked() {
						a.deleteChannel(cItem.ID)
					}
				})
			},
		})
	}

	items = append(items, components.SettingsItem{
		ID: "filter-create", Title: "新建关键字过滤规则", Description: "自动隐藏或标为已读匹配标题或正文的噪声文章",
		Keywords: []string{"filter", "rule", "过滤", "屏蔽"},
		Stacked:  true,
		Build: func(c *ui.Context) {
			settingFormCard(c, tok, "settings-filter-create", func() {
				ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
					settingField(c, tok, "规则名称", func() {
						components.TextBox(c, &a.NewFilterName, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("规则名称").Label("规则名称")
					}).Grow(1).Basis(0).MinWidth(0)
					settingField(c, tok, "匹配模式", func() {
						components.TextBox(c, &a.NewFilterPattern, components.TextBoxOptions{}).FillWidth().MinWidth(0).Placeholder("关键字或正则表达式").Label("匹配模式")
					}).Grow(1).Basis(0).MinWidth(0)
				})
				ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
					components.Switch(c, &a.NewFilterRegex, "正则")
					segmentedControl(c, tok, &a.NewFilterMatchIdx, "标题", "正文", "全部")
					segmentedControl(c, tok, &a.NewFilterActionIdx, "隐藏", "标已读")
				})
				ui.Row(c).FillWidth().MinWidth(0).Justify(ui.End).Children(func() {
					if components.Button(c, "创建规则", components.ButtonPrimary).Shrink(0).Clicked() {
						a.createFilterRule()
					}
				})
			})
		},
	})

	for _, fr := range a.FilterRules {
		rule := fr
		enabled := rule.Enabled
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("filter-%d", rule.ID),
			Title:       rule.Name,
			Description: fmt.Sprintf("模式：%s · 字段：%s · 动作：%s · 命中 %d 次", rule.Pattern, rule.MatchField, rule.Action, rule.HitCount),
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if components.Switch(c, &enabled, "").Changed() {
						a.toggleFilterRule(rule, enabled)
					}
					if components.Button(c, "立即应用", components.ButtonSecondary).Shrink(0).Clicked() {
						a.applyFilterRule(rule.ID)
					}
					if components.Button(c, "删除", components.ButtonOutline).Shrink(0).Clicked() {
						a.deleteFilterRule(rule.ID)
					}
				})
			},
		})
	}
	return items
}

func (a *App) buildMCPSettingItems(tok theme.Tokens) []components.SettingsItem {
	endpoint := a.SettingsData.MCP.Endpoint
	items := []components.SettingsItem{
		{
			ID: "mcp-enabled", Title: "启用 MCP Server", Description: endpoint,
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if endpoint != "" {
						if components.Button(c, "复制地址", components.ButtonOutline).Shrink(0).Clicked() {
							c.Services().WriteClipboard(endpoint)
							a.Toast(components.ToastSuccess, "MCP 接入地址已复制")
						}
					}
					if components.Switch(c, &a.MCPEnabled, "").Changed() {
						a.patchSetting(map[string]any{"mcp": map[string]any{"enabled": a.MCPEnabled}})
					}
				})
			},
		},
		{
			ID: "mcp-new-token", Title: "签发新访问令牌", Stacked: true,
			Build: func(c *ui.Context) {
				settingFormCard(c, tok, "mcp-create-box", func() {
					ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						components.TextBox(c, &a.NewMCPName, components.TextBoxOptions{}).Grow(1).MinWidth(0).Placeholder("例如：Claude Desktop").Label("MCP Token 名称")
						if components.Button(c, "创建令牌", components.ButtonPrimary).Shrink(0).Clicked() {
							a.createMCPToken()
						}
					})
					if a.NewMCPToken != "" {
						ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
							components.Text(c, "请立即复制（仅展示一次）："+a.NewMCPToken).FontSize(11).TextColor(tok.OK).Grow(1).MinWidth(0).Wrap()
							if components.Button(c, "复制令牌", components.ButtonOutline).Shrink(0).Clicked() {
								c.Services().WriteClipboard(a.NewMCPToken)
								a.Toast(components.ToastSuccess, "MCP 令牌已复制")
							}
						})
					}
				})
			},
		},
	}
	for _, tk := range a.MCPTokens {
		item := tk
		enabled := item.Enabled
		items = append(items, components.SettingsItem{
			ID:          fmt.Sprintf("mcp-tk-%d", item.ID),
			Title:       item.Name,
			Description: item.Masked,
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
					if components.Switch(c, &enabled, "").Changed() {
						a.toggleMCPToken(item.ID, enabled)
					}
					if components.Button(c, "删除", components.ButtonOutline).Shrink(0).Clicked() {
						a.deleteMCPToken(item.ID)
					}
				})
			},
		})
	}
	return items
}

func (a *App) buildBackupSettingItems(tok theme.Tokens) []components.SettingsItem {
	return []components.SettingsItem{
		{
			ID: "backup-daily", Title: "每日自动备份", Description: "自动将完整 SQLite 数据库备份到本地目录",
			Keywords: []string{"backup", "daily", "自动备份"},
			Build: func(c *ui.Context) {
				if components.Switch(c, &a.BackupDaily, "").Changed() {
					a.patchSetting(map[string]any{"backup": map[string]any{"daily": a.BackupDaily}})
				}
			},
		},
		{
			ID: "backup-keep", Title: "保留自动备份份数",
			Keywords: []string{"backup", "keep", "保留"},
			Build: func(c *ui.Context) {
				if segmentedControl(c, tok, &a.BackupKeepIdx, "3 份", "7 份", "14 份", "30 份") {
					keeps := []int{3, 7, 14, 30}
					a.patchSetting(map[string]any{"backup": map[string]any{"keep": keeps[a.BackupKeepIdx]}})
				}
			},
		},
		{
			ID: "backup-trigger", Title: "本地备份与恢复",
			Keywords: []string{"backup", "restore", "export", "备份", "恢复", "下载"},
			Description: func() string {
				if a.SettingsData.Backup.LastBackupAt != nil {
					return "上次备份：" + *a.SettingsData.Backup.LastBackupAt
				}
				return "支持生成快照、导出 .db 文件或从备份文件恢复"
			}(),
			Build: func(c *ui.Context) {
				ui.Row(c).AlignItems(ui.Center).Wrap().Gap(6).Shrink(0).Children(func() {
					if components.Button(c, "立即备份", components.ButtonSecondary).Shrink(0).Disabled(a.BackupBusy).Clicked() {
						a.runBackupNow()
					}
					if components.Button(c, "导出备份", components.ButtonOutline).Shrink(0).Disabled(a.BackupBusy).Clicked() {
						a.downloadBackupToFile()
					}
					if components.Button(c, "从备份恢复", components.ButtonOutline).Shrink(0).Disabled(a.BackupBusy).Clicked() {
						a.restoreBackupFromFile()
					}
				})
			},
		},
		{
			ID: "feed-token", Title: "本地 RSS 输出令牌", Description: "用于本机外部阅读器订阅 Rill 聚合源",
			Keywords: []string{"rss", "feed", "token", "令牌"},
			Stacked:  true,
			Build: func(c *ui.Context) {
				ui.Row(c).FillWidth().MinWidth(0).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
					label := a.SettingsData.Feed.TokenMasked
					if a.RevealedFeed != "" {
						label = a.RevealedFeed
					}
					if label != "" {
						ui.Box(c).Padding(4, 10).Radius(6).Background(tok.Surface).Border(1, tok.Line).
							Shrink(1).MinWidth(0).Children(func() {
							components.Text(c, label).FontSize(11).TextColor(tok.Muted).Wrap()
						})
					}
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
						if components.Button(c, "显示", components.ButtonOutline).Shrink(0).Clicked() {
							a.revealFeedToken()
						}
						if a.RevealedFeed != "" {
							if components.Button(c, "复制", components.ButtonOutline).Shrink(0).Clicked() {
								c.Services().WriteClipboard(a.RevealedFeed)
								a.Toast(components.ToastSuccess, "Feed 令牌已复制")
							}
						}
						if components.Button(c, "重置", components.ButtonGhost).Shrink(0).Clicked() {
							a.resetFeedToken()
						}
					})
				})
			},
		},
	}
}

// ---- Actions ----

func (a *App) toggleWechatEnabled(enabled bool) {
	a.WechatEnabled = enabled
	if !enabled {
		a.stopWeReadScan()
	}
	a.patchSetting(map[string]any{"wechat": map[string]any{"enabled": enabled}})
}

func (a *App) stopWeReadScan() {
	a.wechatScanGen++
	a.WechatScanning = false
}

func (a *App) startWeReadScan() {
	if a.client == nil {
		return
	}
	a.wechatScanGen++
	gen := a.wechatScanGen
	a.WechatScanning = true
	a.WechatQRError = ""
	a.WechatScanText = "正在获取微信读书二维码..."

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		qr, err := a.client.ScanWeRead(ctx)
		a.runOnUI(func() {
			if gen != a.wechatScanGen {
				return
			}
			if err != nil {
				a.WechatScanning = false
				a.WechatQRError = err.Error()
				a.WechatScanText = ""
				return
			}
			a.WechatQR = &qr
			a.WechatQRError = ""
			a.WechatScanText = "等待微信扫码"
			go a.pollWeReadScan(gen)
		})
	}()
}

func (a *App) pollWeReadScan(gen int64) {
	deadline := time.Now().Add(330 * time.Second)
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()

	failures := 0
	for range ticker.C {
		if gen != a.wechatScanGen {
			return
		}
		if time.Now().After(deadline) {
			a.runOnUI(func() {
				if gen != a.wechatScanGen {
					return
				}
				a.WechatScanning = false
				a.WechatQR = nil
				a.WechatQRError = "微信读书二维码已超时，请重新获取"
				a.WechatScanText = ""
			})
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		st, err := a.client.WeReadScanStatus(ctx)
		cancel()

		if err != nil {
			failures++
			if failures >= 2 {
				msg := err.Error()
				a.runOnUI(func() {
					if gen == a.wechatScanGen {
						a.WechatQRError = "扫码状态检查失败：" + msg
					}
				})
			}
			continue
		}
		failures = 0

		done := false
		a.runOnUI(func() {
			if gen != a.wechatScanGen {
				done = true
				return
			}
			a.WechatQRError = ""
			switch st.State {
			case "done":
				a.WechatScanning = false
				a.WechatQR = nil
				a.WechatScanText = "已连接微信读书"
				a.SettingsData.Wechat.WeReadConnected = true
				a.SettingsData.Wechat.WeReadCanRenew = true
				a.Toast(components.ToastSuccess, "微信读书扫码登录成功")
				a.ReloadAll()
				done = true
			case "expired", "error":
				a.WechatScanning = false
				a.WechatQR = nil
				msg := st.Message
				if msg == "" {
					if st.State == "expired" {
						msg = "二维码已过期，请重新获取"
					} else {
						msg = "微信读书扫码失败"
					}
				}
				a.WechatQRError = msg
				a.WechatScanText = ""
				done = true
			default:
				if st.Message != "" {
					a.WechatScanText = st.Message
				} else {
					a.WechatScanText = "正在等待扫码确认"
				}
			}
		})
		if done {
			return
		}
	}
}

func (a *App) subscribeWechatArticle() {
	raw := strings.TrimSpace(a.WechatURLInput)
	if raw == "" || a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		acc, err := a.client.WechatResolveArticle(ctx, raw)
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "公众号解析失败："+err.Error()) })
			return
		}
		opts := api.CreateWechatOptions{}
		if seconds, msg := resolveRefreshDraft(a.AddSourceRefresh); msg == "" {
			opts.RefreshSeconds = seconds
		}
		_, err = a.client.CreateWechatSource(ctx, acc.FakeID, acc.Name, acc.Avatar, nil, opts)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "订阅失败："+err.Error())
				return
			}
			a.WechatURLInput = ""
			a.Toast(components.ToastSuccess, "已订阅公众号："+acc.Name)
			a.ReloadAll()
		})
	}()
}

func (a *App) loadEmailAccountDraft(acc api.EmailAccount) {
	a.EmailAccountID = acc.ID
	a.EmailHost = acc.Host
	if acc.Port > 0 {
		a.EmailPort = strconv.Itoa(acc.Port)
	} else {
		a.EmailPort = "993"
	}
	a.EmailUser = acc.Username
	a.EmailPass = ""
	switch {
	case acc.PollIntervalMinutes > 0 && acc.PollIntervalMinutes <= 5:
		a.EmailPollIdx = 0
	case acc.PollIntervalMinutes >= 60:
		a.EmailPollIdx = 3
	case acc.PollIntervalMinutes >= 30:
		a.EmailPollIdx = 2
	default:
		a.EmailPollIdx = 1 // 15m
	}
	switch {
	case acc.SyncLimit > 0 && acc.SyncLimit <= 20:
		a.EmailSyncLimitIdx = 0
	case acc.SyncLimit >= 200:
		a.EmailSyncLimitIdx = 3
	case acc.SyncLimit >= 100:
		a.EmailSyncLimitIdx = 2
	default:
		a.EmailSyncLimitIdx = 1 // 60
	}
}

func (a *App) addEmailAccountDraft() {
	id := fmt.Sprintf("mail-%d", time.Now().UnixNano())
	acc := api.EmailAccount{
		ID:                  id,
		Host:                "imap.qq.com",
		Port:                993,
		PollIntervalMinutes: 15,
		SyncLimit:           60,
	}
	a.SettingsData.Email.Accounts = append(a.SettingsData.Email.Accounts, acc)
	a.EmailSelectedIdx = len(a.SettingsData.Email.Accounts) - 1
	a.loadEmailAccountDraft(acc)
}

func (a *App) saveEmailAccount() {
	if a.client == nil {
		return
	}
	port, err := strconv.Atoi(strings.TrimSpace(a.EmailPort))
	if err != nil || port <= 0 || port > 65535 {
		port = 993
	}
	polls := []int{5, 15, 30, 60}
	limits := []int{20, 60, 100, 200}
	id := strings.TrimSpace(a.EmailAccountID)
	if id == "" {
		id = fmt.Sprintf("mail-%d", time.Now().UnixNano())
		a.EmailAccountID = id
	}
	acc := api.EmailAccount{
		ID:                  id,
		Host:                strings.TrimSpace(a.EmailHost),
		Port:                port,
		Username:            strings.TrimSpace(a.EmailUser),
		PollIntervalMinutes: polls[a.EmailPollIdx],
		SyncLimit:           limits[a.EmailSyncLimitIdx],
	}
	accounts := append([]api.EmailAccount(nil), a.SettingsData.Email.Accounts...)
	if a.EmailSelectedIdx >= 0 && a.EmailSelectedIdx < len(accounts) {
		acc.FolderID = accounts[a.EmailSelectedIdx].FolderID
		acc.PasswordSet = accounts[a.EmailSelectedIdx].PasswordSet
		accounts[a.EmailSelectedIdx] = acc
	} else {
		accounts = append(accounts, acc)
		a.EmailSelectedIdx = len(accounts) - 1
	}

	pwd := strings.TrimSpace(a.EmailPass)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		updated, patchErr := a.client.PatchSettings(ctx, map[string]any{
			"email": map[string]any{"accounts": accounts},
		})
		if patchErr == nil && pwd != "" {
			updated, patchErr = a.client.PatchSettings(ctx, map[string]any{
				"email": map[string]any{
					"account_id": id,
					"password":   pwd,
				},
			})
		}
		a.runOnUI(func() {
			if patchErr != nil {
				a.Toast(components.ToastError, "保存邮箱配置失败："+patchErr.Error())
				return
			}
			a.EmailPass = ""
			a.SettingsData = updated
			a.syncReadingDraftFromSettings()
			a.Toast(components.ToastSuccess, "邮箱配置已保存")
		})
	}()
}

func (a *App) deleteEmailAccount(id string) {
	accounts := make([]api.EmailAccount, 0, len(a.SettingsData.Email.Accounts))
	for _, acc := range a.SettingsData.Email.Accounts {
		if acc.ID != id {
			accounts = append(accounts, acc)
		}
	}
	a.EmailSelectedIdx = 0
	a.patchSetting(map[string]any{"email": map[string]any{"accounts": accounts}})
	a.Toast(components.ToastSuccess, "已删除邮箱账号")
}

func (a *App) removeTrustedSender(sender string) {
	out := make([]string, 0, len(a.SettingsData.Email.TrustedSenders))
	for _, s := range a.SettingsData.Email.TrustedSenders {
		if s != sender {
			out = append(out, s)
		}
	}
	a.patchSetting(map[string]any{"email": map[string]any{"trusted_senders": out}})
}

func (a *App) runEmailTest() {
	if a.client == nil {
		return
	}
	a.EmailTestStatus = "测试中..."
	port, _ := strconv.Atoi(strings.TrimSpace(a.EmailPort))
	if port <= 0 {
		port = 993
	}
	input := api.EmailTestInput{
		AccountID: strings.TrimSpace(a.EmailAccountID),
		Host:      strings.TrimSpace(a.EmailHost),
		Port:      port,
		Username:  strings.TrimSpace(a.EmailUser),
		Password:  strings.TrimSpace(a.EmailPass),
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.client.TestEmail(ctx, input)
		a.runOnUI(func() {
			if err != nil {
				a.EmailTestStatus = "失败：" + err.Error()
				return
			}
			a.EmailTestStatus = fmt.Sprintf("连接正常，发现 %d 个邮箱目录", len(res.Mailboxes))
		})
	}()
}

func (a *App) exportOPMLToFile() {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		xmlText, err := a.client.ExportOPML(ctx, nil)
		if err != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "导出 OPML 失败："+err.Error()) })
			return
		}
		if a.win == nil {
			return
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "导出 OPML 订阅列表",
			DefaultPath: "rill-subscriptions.opml",
			Filters:     []mygo.FileFilter{{Name: "OPML", Extensions: []string{"opml", "xml"}}},
		})
		if err != nil || path == "" {
			return
		}
		if writeErr := os.WriteFile(path, []byte(xmlText), 0o644); writeErr != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "写入文件失败："+writeErr.Error()) })
			return
		}
		a.runOnUI(func() { a.Toast(components.ToastSuccess, "OPML 已导出到 "+filepath.Base(path)) })
	}()
}

func (a *App) importOPMLFromFile() {
	if a.client == nil || a.win == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.win,
			Title:   "选择要导入的 OPML 文件",
			Filters: []mygo.FileFilter{{Name: "OPML", Extensions: []string{"opml", "xml"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, readErr := os.ReadFile(paths[0])
		if readErr != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "读取文件失败："+readErr.Error()) })
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res, impErr := a.client.ImportOPML(ctx, filepath.Base(paths[0]), data, nil)
		a.runOnUI(func() {
			if impErr != nil {
				a.Toast(components.ToastError, "导入 OPML 失败："+impErr.Error())
				return
			}
			a.Toast(components.ToastSuccess, fmt.Sprintf("已导入 %d 个订阅源（跳过 %d）", res.Imported, len(res.Skipped)))
			a.ReloadAll()
		})
	}()
}

func (a *App) runBackupNow() {
	if a.client == nil {
		return
	}
	a.BackupBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		b, err := a.client.BackupNow(ctx)
		a.runOnUI(func() {
			a.BackupBusy = false
			if err != nil {
				a.Toast(components.ToastError, "备份失败："+err.Error())
				return
			}
			a.SettingsData.Backup = b
			a.Toast(components.ToastSuccess, "本地数据备份已创建")
		})
	}()
}

func (a *App) downloadBackupToFile() {
	if a.client == nil {
		return
	}
	a.BackupBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		data, filename, err := a.client.DownloadBackup(ctx)
		if err != nil {
			a.runOnUI(func() {
				a.BackupBusy = false
				a.Toast(components.ToastError, "导出备份失败："+err.Error())
			})
			return
		}
		if a.win == nil {
			a.runOnUI(func() { a.BackupBusy = false })
			return
		}
		path, dlgErr := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存 Rill 数据库备份",
			DefaultPath: filename,
			Filters:     []mygo.FileFilter{{Name: "SQLite 数据库", Extensions: []string{"db", "sqlite", "sqlite3"}}},
		})
		if dlgErr != nil || path == "" {
			a.runOnUI(func() { a.BackupBusy = false })
			return
		}
		if writeErr := os.WriteFile(path, data, 0o600); writeErr != nil {
			a.runOnUI(func() {
				a.BackupBusy = false
				a.Toast(components.ToastError, "写入备份文件失败："+writeErr.Error())
			})
			return
		}
		a.runOnUI(func() {
			a.BackupBusy = false
			a.Toast(components.ToastSuccess, "备份已导出至 "+filepath.Base(path))
		})
	}()
}

func (a *App) restoreBackupFromFile() {
	if a.client == nil || a.win == nil {
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.win,
			Title:   "选择要恢复的 Rill 备份文件",
			Filters: []mygo.FileFilter{{Name: "SQLite 数据库", Extensions: []string{"db", "sqlite", "sqlite3"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		data, readErr := os.ReadFile(paths[0])
		if readErr != nil {
			a.runOnUI(func() { a.Toast(components.ToastError, "读取备份失败："+readErr.Error()) })
			return
		}
		a.runOnUI(func() { a.BackupBusy = true })
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		restErr := a.client.RestoreBackup(ctx, filepath.Base(paths[0]), data)
		a.runOnUI(func() {
			a.BackupBusy = false
			if restErr != nil {
				a.Toast(components.ToastError, "恢复备份失败："+restErr.Error())
				return
			}
			a.Toast(components.ToastSuccess, "备份已恢复，正在刷新数据")
			a.ReloadAll()
		})
	}()
}

func (a *App) revealFeedToken() {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		tok, err := a.client.RevealGlobalFeedToken(ctx)
		a.runOnUI(func() {
			if err == nil {
				a.RevealedFeed = tok
			}
		})
	}()
}

func (a *App) resetFeedToken() {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		masked, err := a.client.ResetGlobalFeedToken(ctx)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "重置令牌失败："+err.Error())
				return
			}
			a.RevealedFeed = ""
			a.SettingsData.Feed.TokenMasked = masked
			a.Toast(components.ToastSuccess, "RSS 输出令牌已重置")
		})
	}()
}

func (a *App) createChannel() {
	if a.client == nil {
		return
	}
	name := strings.TrimSpace(a.NewChannelName)
	urlStr := strings.TrimSpace(a.NewChannelURL)
	if name == "" || urlStr == "" {
		a.Toast(components.ToastError, "请填写渠道名称与 Webhook URL")
		return
	}
	kind := "feishu"
	if a.NewChannelKindIdx == 1 {
		kind = "generic_webhook"
	}
	var secretPtr *string
	if s := strings.TrimSpace(a.NewChannelSecret); s != "" {
		secretPtr = &s
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.client.CreateChannel(ctx, api.PushChannelInput{
			Name: name, Kind: kind, URL: urlStr, Secret: secretPtr, Enabled: true,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "创建渠道失败："+err.Error())
				return
			}
			a.NewChannelName = ""
			a.NewChannelURL = ""
			a.NewChannelSecret = ""
			a.Toast(components.ToastSuccess, "推送渠道已添加")
			a.loadAutomationData()
		})
	}()
}

func (a *App) toggleChannel(ch api.PushChannel, enabled bool) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.client.UpdateChannel(ctx, ch.ID, api.PushChannelInput{
			Name: ch.Name, Kind: ch.Kind, Enabled: enabled,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "更新渠道失败："+err.Error())
				return
			}
			a.loadAutomationData()
		})
	}()
}

func (a *App) testChannel(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.client.TestChannel(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "渠道测试失败："+err.Error())
				return
			}
			a.Toast(components.ToastSuccess, "测试消息已发送")
		})
	}()
}

func (a *App) deleteChannel(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.DeleteChannel(ctx, id); err == nil {
			a.runOnUI(func() { a.loadAutomationData() })
		}
	}()
}

func (a *App) createDigestRule() {
	if a.client == nil {
		return
	}
	name := strings.TrimSpace(a.NewDigestName)
	runAt := strings.TrimSpace(a.NewDigestTime)
	if name == "" {
		a.Toast(components.ToastError, "请填写定时报告名称")
		return
	}
	if runAt == "" {
		runAt = "08:30"
	}
	period := "daily"
	var weekday *int
	if a.NewDigestPeriodIdx == 1 {
		period = "weekly"
		w := 1
		weekday = &w
	}
	var chIDs []int64
	for cid, on := range a.NewDigestChannelChecked {
		if on {
			chIDs = append(chIDs, cid)
		}
	}
	onlyUnread := a.NewDigestOnlyUnread
	pushEmpty := a.NewDigestPushEmpty
	enabled := true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.client.CreateDigestRule(ctx, api.DigestRuleInput{
			Name:          name,
			Scope:         []any{},
			Period:        period,
			RunAtLocal:    runAt,
			Weekday:       weekday,
			OnlyUnread:    &onlyUnread,
			PushWhenEmpty: &pushEmpty,
			Enabled:       &enabled,
			ChannelIDs:    chIDs,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "创建定时报告失败："+err.Error())
				return
			}
			a.NewDigestName = ""
			a.Toast(components.ToastSuccess, "定时报告规则已创建")
			a.loadAutomationData()
		})
	}()
}

func (a *App) toggleDigestRule(id int64, r api.DigestRule, enabled bool) {
	if a.client == nil {
		return
	}
	var wd *int
	if r.Period == "weekly" {
		w := r.Weekday
		wd = &w
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.client.UpdateDigestRule(ctx, id, api.DigestRuleInput{
			Name: r.Name, Scope: r.Scope, Period: r.Period, RunAtLocal: r.RunAtLocal,
			Weekday: wd, OnlyUnread: &r.OnlyUnread, PushWhenEmpty: &r.PushWhenEmpty,
			Enabled: &enabled, ChannelIDs: r.ChannelIDs,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "更新规则失败："+err.Error())
				return
			}
			a.loadAutomationData()
		})
	}()
}

func (a *App) deleteDigestRule(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.DeleteDigestRule(ctx, id); err == nil {
			a.runOnUI(func() { a.loadAutomationData() })
		}
	}()
}

func (a *App) runDigestRule(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		rep, err := a.client.RunDigestRule(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "生成报告失败："+err.Error())
				return
			}
			a.DigestReports = append([]api.DigestReport{rep}, a.DigestReports...)
			a.Toast(components.ToastSuccess, fmt.Sprintf("已生成报告（包含 %d 篇）", rep.ItemCount))
		})
	}()
}

func (a *App) pushDigestReport(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		status, err := a.client.PushDigestReport(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "推送报告失败："+err.Error())
				return
			}
			a.Toast(components.ToastSuccess, "推送状态："+status)
			a.loadAutomationData()
		})
	}()
}

func (a *App) createFilterRule() {
	if a.client == nil {
		return
	}
	name := strings.TrimSpace(a.NewFilterName)
	pattern := strings.TrimSpace(a.NewFilterPattern)
	if name == "" || pattern == "" {
		a.Toast(components.ToastError, "请填写过滤规则名称与匹配模式")
		return
	}
	fields := []string{"title", "content", "any"}
	actions := []string{"hide", "mark_read"}
	enabled := true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.client.CreateFilterRule(ctx, api.FilterRuleInput{
			Name:       name,
			Pattern:    pattern,
			IsRegex:    a.NewFilterRegex,
			MatchField: fields[a.NewFilterMatchIdx],
			Action:     actions[a.NewFilterActionIdx],
			Scope:      []any{},
			Enabled:    &enabled,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "创建过滤规则失败："+err.Error())
				return
			}
			a.NewFilterName = ""
			a.NewFilterPattern = ""
			a.Toast(components.ToastSuccess, "过滤规则已创建")
			a.loadAutomationData()
		})
	}()
}

func (a *App) toggleFilterRule(rule api.FilterRule, enabled bool) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := a.client.UpdateFilterRule(ctx, rule.ID, api.FilterRuleInput{
			Name: rule.Name, Pattern: rule.Pattern, IsRegex: rule.IsRegex,
			MatchField: rule.MatchField, Action: rule.Action, Scope: rule.Scope,
			Enabled: &enabled,
		})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "更新过滤规则失败："+err.Error())
				return
			}
			a.loadAutomationData()
		})
	}()
}

func (a *App) applyFilterRule(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		affected, err := a.client.ApplyFilterRule(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "应用过滤规则失败："+err.Error())
				return
			}
			a.Toast(components.ToastSuccess, fmt.Sprintf("已对存量文章生效（命中 %d 篇）", affected))
			a.loadAutomationData()
			a.ReloadAll()
		})
	}()
}

func (a *App) deleteFilterRule(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.DeleteFilterRule(ctx, id); err == nil {
			a.runOnUI(func() { a.loadAutomationData() })
		}
	}()
}

func (a *App) createMCPToken() {
	if a.client == nil {
		return
	}
	name := strings.TrimSpace(a.NewMCPName)
	if name == "" {
		name = "Desktop Client"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := a.client.CreateMCPToken(ctx, name)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "创建令牌失败："+err.Error())
				return
			}
			a.NewMCPName = ""
			a.NewMCPToken = res.Token
			a.MCPTokens = append(a.MCPTokens, res.MCPToken)
		})
	}()
}

func (a *App) toggleMCPToken(id int64, enabled bool) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.UpdateMCPToken(ctx, id, map[string]any{"enabled": enabled}); err == nil {
			a.runOnUI(func() { a.loadMCPTokens() })
		}
	}()
}

func (a *App) deleteMCPToken(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.client.DeleteMCPToken(ctx, id); err == nil {
			a.runOnUI(func() { a.loadMCPTokens() })
		}
	}()
}
