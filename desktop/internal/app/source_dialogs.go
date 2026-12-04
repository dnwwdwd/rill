package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// OpenAddSource resets and opens the Add Source modal.
func (a *App) OpenAddSource() {
	a.AddSourceURL = ""
	a.AddSourceCandidates = nil
	a.AddSourceCreatorQ = ""
	a.AddSourceCreators = nil
	a.AddSourcePicked = map[string]bool{}
	a.AddSourceError = ""
	a.AddSourceOpen = true
}

// OpenEditSource opens the edit & health dialog for a source.
func (a *App) OpenEditSource(src api.Source) {
	a.EditSourceID = src.ID
	a.EditSourceName = src.Name
	a.EditSourceFeedURL = src.FeedURL
	if src.FallbackURL != nil {
		a.EditSourceFallURL = *src.FallbackURL
	} else {
		a.EditSourceFallURL = ""
	}
	a.EditSourceEnabled = src.Enabled
	a.EditSourceFullTxt = src.FullText
	a.EditSourceRefresh = strconv.Itoa(src.RefreshSeconds)
	a.EditSourceHealth = nil
	a.EditSourceConfirm = false
	a.EditSourceOpen = true

	if a.client != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			h, err := a.client.GetSourceHealth(ctx, src.ID)
			if err == nil {
				a.runOnUI(func() {
					if a.EditSourceID == src.ID {
						a.EditSourceHealth = &h
					}
				})
			}
		}()
	}
}

// OpenWatchSource opens the watched-source notification configuration modal.
func (a *App) OpenWatchSource(src api.Source) {
	a.WatchSourceID = src.ID
	a.WatchEnabled = src.WatchEnabled
	a.WatchModeIdx = 0
	if src.WatchMode == "each" {
		a.WatchModeIdx = 1
	}
	a.WatchAI = src.WatchAI
	a.WatchChannelChecked = map[int64]bool{}
	for _, cid := range src.WatchChannelIDs {
		a.WatchChannelChecked[cid] = true
	}
	a.WatchSourceOpen = true
	a.loadAutomationData()
}

func (a *App) buildSourceDialogs(c *ui.Context, tok theme.Tokens) {
	a.buildAddSourceDialog(c, tok)
	a.buildEditSourceDialog(c, tok)
	a.buildWatchSourceDialog(c, tok)
}

func (a *App) buildAddSourceDialog(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	ui.Box(c).Key("add-source-dialog").Children(func() {
		components.Dialog(c, &a.AddSourceOpen, components.DialogOptions{Label: "添加订阅源"}, func(panel ui.Element) {
			panel.Width(620).MaxHeight(580).Padding(t.Space(5)).Gap(t.Space(3))
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				components.Text(c, "添加订阅源").FontSize(16).Bold().TextColor(tok.Ink).Grow(1)
				if components.IconButton(c, lucide.X(), "关闭", components.IconButtonPlain).Clicked() {
					a.AddSourceOpen = false
				}
			})

			ui.Row(c).FillWidth().Children(func() {
				segmentedControl(c, tok, &a.AddSourceTab, "链接 / 发现", "搜索创作者")
			})

			if a.AddSourceError != "" {
				ui.Box(c).FillWidth().Padding(t.Space(2), t.Space(3)).Radius(8).
					Background(tok.DangerSoft).Children(func() {
					components.Text(c, a.AddSourceError).FontSize(12).TextColor(tok.Danger)
				})
			}

			if !a.SettingsData.Wechat.WeReadConnected {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).
					Padding(t.Space(2), t.Space(3)).Radius(8).Background(tok.WarnSoft).Border(1, tok.Warn.Alpha(0.35)).Children(func() {
					components.Text(c, "微信公众号抓取需先扫码连接微信读书").FontSize(12).TextColor(tok.Ink).Grow(1)
					if components.Button(c, "扫码连接微信读书", components.ButtonSecondary).Clicked() {
						a.AddSourceOpen = false
						a.OpenWeReadSettings()
					}
				})
			}

			if a.AddSourceTab == 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Key("add-source-url-row").Children(func() {
					field := components.TextBox(c, &a.AddSourceURL, components.TextBoxOptions{
						LeadingIcon: lucide.Globe(),
					}).Grow(1).Placeholder("输入 RSS 地址、网页链接、X 主页或公众号文章链接...").Label("订阅地址")
					if field.Submitted() {
						a.resolveAddSourceURL()
					}
					if components.Button(c, "解析", components.ButtonPrimary).Disabled(a.AddSourceBusy).Clicked() {
						a.resolveAddSourceURL()
					}
				})

				ui.Scroll(c).FillWidth().Grow(1).MinHeight(140).MaxHeight(280).Children(func() {
					ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
						if len(a.AddSourceCandidates) == 0 {
							components.Text(c, "支持 RSS / Atom / JSON Feed、网站首页自动发现、X 账号或微信公众号文章解析。").
								FontSize(12).TextColor(tok.Muted)
						}
						for idx, cand := range a.AddSourceCandidates {
							cd := cand
							ui.Row(c).Key(fmt.Sprintf("resolve-cand-%d", idx)).FillWidth().AlignItems(ui.Center).
								Padding(t.Space(2.5)).Radius(10).Background(tok.Surface).Border(1, tok.Line).Gap(t.Space(2)).Children(func() {
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									components.Text(c, cd.Name).FontSize(13).Bold().TextColor(tok.Ink)
									components.Text(c, cd.FeedURL).FontSize(11).TextColor(tok.Muted).SingleLine().Ellipsis("…")
								})
								components.Badge(c, strings.ToUpper(cd.Kind), components.BadgeOptions{})
								if components.Button(c, "订阅", components.ButtonPrimary).Clicked() {
									a.subscribeResolved(cd)
								}
							})
						}
					})
				})
			} else {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Key("add-source-creator-row").Children(func() {
					field := components.TextBox(c, &a.AddSourceCreatorQ, components.TextBoxOptions{
						LeadingIcon: lucide.Search(),
					}).Grow(1).Placeholder("输入创作者名字、关键词或 Handle...").Label("搜索创作者")
					if field.Submitted() {
						a.searchCreators()
					}
					if components.Button(c, "搜索", components.ButtonPrimary).Disabled(a.AddSourceBusy).Clicked() {
						a.searchCreators()
					}
				})

				ui.Scroll(c).FillWidth().Grow(1).MinHeight(140).MaxHeight(260).Children(func() {
					ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
						for idx, cr := range a.AddSourceCreators {
							cand := cr
							picked := a.AddSourcePicked[cand.FeedURL]
							ui.Row(c).Key(fmt.Sprintf("creator-%d", idx)).FillWidth().AlignItems(ui.Center).
								Padding(t.Space(2.5)).Radius(10).Background(tok.Surface).Border(1, tok.Line).Gap(t.Space(2)).Children(func() {
								if components.Checkbox(c, &picked, "").Changed() {
									if picked {
										a.AddSourcePicked[cand.FeedURL] = true
									} else {
										delete(a.AddSourcePicked, cand.FeedURL)
									}
								}
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									components.Text(c, cand.Name).FontSize(13).Bold().TextColor(tok.Ink)
									components.Text(c, cand.FeedURL).FontSize(11).TextColor(tok.Muted).SingleLine().Ellipsis("…")
								})
								components.Badge(c, strings.ToUpper(cand.Platform), components.BadgeOptions{})
							})
						}
					})
				})

				if len(a.AddSourcePicked) > 0 {
					ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
						if components.Button(c, fmt.Sprintf("批量订阅 (%d)", len(a.AddSourcePicked)), components.ButtonPrimary).Clicked() {
							a.batchSubscribeCreators()
						}
					})
				}
			}
		})
	})
}

func (a *App) buildEditSourceDialog(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	ui.Box(c).Key("edit-source-dialog").Children(func() {
		components.Dialog(c, &a.EditSourceOpen, components.DialogOptions{Label: "编辑订阅源"}, func(panel ui.Element) {
			panel.Width(540).MaxHeight(580).Padding(t.Space(5)).Gap(t.Space(3))
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				components.Text(c, "编辑订阅源").FontSize(16).Bold().TextColor(tok.Ink).Grow(1)
				if components.IconButton(c, lucide.X(), "关闭", components.IconButtonPlain).Clicked() {
					a.EditSourceOpen = false
				}
			})

			ui.Column(c).FillWidth().Gap(t.Space(2.5)).Key("edit-source-fields").Children(func() {
				components.Text(c, "显示名称").FontSize(12).Bold().TextColor(tok.Ink2)
				components.TextBox(c, &a.EditSourceName, components.TextBoxOptions{}).FillWidth().Label("显示名称")

				components.Text(c, "备用订阅地址（可选）").FontSize(12).Bold().TextColor(tok.Ink2)
				components.TextBox(c, &a.EditSourceFallURL, components.TextBoxOptions{}).FillWidth().Label("备用订阅地址")

				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(4)).Children(func() {
					components.Switch(c, &a.EditSourceEnabled, "启用抓取")
					components.Switch(c, &a.EditSourceFullTxt, "自动抓取全文")
				})
			})

			if a.EditSourceHealth != nil {
				h := a.EditSourceHealth
				ui.Column(c).FillWidth().Padding(t.Space(2.5)).Radius(10).Background(tok.Paper2).Border(1, tok.Line).Gap(4).Children(func() {
					components.Text(c, fmt.Sprintf("抓取诊断 · 失败次数 %d · 最近日志 %d 条", h.Source.FailCount, len(h.Logs))).
						FontSize(12).Bold().TextColor(tok.Ink)
					if h.Source.LastError != nil && *h.Source.LastError != "" {
						components.Text(c, *h.Source.LastError).FontSize(11).TextColor(tok.Danger)
					}
				})
			}

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				if !a.EditSourceConfirm {
					if components.Button(c, "删除订阅源", components.ButtonOutline).Clicked() {
						a.EditSourceConfirm = true
					}
				} else {
					if components.Button(c, "确认删除", components.ButtonPrimary).Clicked() {
						a.deleteEditedSource()
					}
				}
				ui.Spacer(c)
				if components.Button(c, "取消", components.ButtonSecondary).Clicked() {
					a.EditSourceOpen = false
				}
				if components.Button(c, "保存", components.ButtonPrimary).Clicked() {
					a.saveEditedSource()
				}
			})
		})
	})
}

func (a *App) buildWatchSourceDialog(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	ui.Box(c).Key("watch-source-dialog").Children(func() {
		components.Dialog(c, &a.WatchSourceOpen, components.DialogOptions{Label: "关注提醒设置"}, func(panel ui.Element) {
			panel.Width(460).Padding(t.Space(5)).Gap(t.Space(3))
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				components.Text(c, "关注与推送提醒").FontSize(16).Bold().TextColor(tok.Ink).Grow(1)
				if components.IconButton(c, lucide.X(), "关闭", components.IconButtonPlain).Clicked() {
					a.WatchSourceOpen = false
				}
			})

			components.Switch(c, &a.WatchEnabled, "设为关注订阅源（置顶显示未读提醒）")
			components.Switch(c, &a.WatchAI, "新文章自动附带 AI 摘要推送")

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Text(c, "推送模式").FontSize(12).TextColor(tok.Ink2)
				segmentedControl(c, tok, &a.WatchModeIdx, "批量合并", "逐篇推送")
			})

			if len(a.Channels) > 0 {
				ui.Column(c).FillWidth().Gap(t.Space(1.5)).Children(func() {
					components.Text(c, "推送渠道").FontSize(12).Bold().TextColor(tok.Ink2)
					for _, ch := range a.Channels {
						cItem := ch
						checked := a.WatchChannelChecked[cItem.ID]
						if components.Checkbox(c, &checked, cItem.Name).Changed() {
							if checked {
								a.WatchChannelChecked[cItem.ID] = true
							} else {
								delete(a.WatchChannelChecked, cItem.ID)
							}
						}
					}
				})
			}

			ui.Row(c).FillWidth().Justify(ui.End).Gap(t.Space(2)).Children(func() {
				if components.Button(c, "取消", components.ButtonSecondary).Clicked() {
					a.WatchSourceOpen = false
				}
				if components.Button(c, "保存设置", components.ButtonPrimary).Clicked() {
					a.saveWatchSource()
				}
			})
		})
	})
}

func (a *App) resolveAddSourceURL() {
	raw := strings.TrimSpace(a.AddSourceURL)
	if raw == "" || a.client == nil {
		return
	}
	a.AddSourceBusy = true
	a.AddSourceError = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cands, err := a.client.ResolveSource(ctx, raw)
		if err != nil || len(cands) == 0 {
			feeds, dErr := a.client.DiscoverFeed(ctx, raw)
			if dErr == nil && len(feeds) > 0 {
				for _, f := range feeds {
					cands = append(cands, api.ResolveCandidate{
						Platform: "rss",
						Kind:     "rss",
						Name:     f.Title,
						FeedURL:  f.URL,
					})
				}
				err = nil
			}
		}
		a.runOnUI(func() {
			a.AddSourceBusy = false
			if err != nil {
				a.AddSourceError = err.Error()
				return
			}
			a.AddSourceCandidates = cands
			if len(cands) == 0 {
				a.AddSourceError = "未从该链接发现可订阅源"
			}
		})
	}()
}

func (a *App) subscribeResolved(cd api.ResolveCandidate) {
	if a.client == nil {
		return
	}
	a.AddSourceBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := a.client.CreateSource(ctx, api.SourceInput{
			Kind:           cd.Kind,
			Name:           cd.Name,
			FeedURL:        cd.FeedURL,
			SiteURL:        cd.SiteURL,
			RefreshSeconds: 1800,
			InitialLimit:   20,
		})
		a.runOnUI(func() {
			a.AddSourceBusy = false
			if err != nil {
				a.AddSourceError = err.Error()
				return
			}
			a.AddSourceOpen = false
			a.Toast(components.ToastSuccess, "已添加订阅源："+cd.Name)
			a.ReloadAll()
		})
	}()
}

func (a *App) searchCreators() {
	q := strings.TrimSpace(a.AddSourceCreatorQ)
	if q == "" || a.client == nil {
		return
	}
	a.AddSourceBusy = true
	a.AddSourceError = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := a.client.SearchCreators(ctx, q, nil)
		a.runOnUI(func() {
			a.AddSourceBusy = false
			if err != nil {
				a.AddSourceError = err.Error()
				return
			}
			a.AddSourceCreators = res.Candidates
			if len(res.Candidates) == 0 {
				a.AddSourceError = "未找到匹配的创作者"
			}
		})
	}()
}

func (a *App) batchSubscribeCreators() {
	if a.client == nil {
		return
	}
	var inputs []api.SourceInput
	for _, cr := range a.AddSourceCreators {
		if a.AddSourcePicked[cr.FeedURL] {
			inputs = append(inputs, api.SourceInput{
				Kind:           cr.Kind,
				Name:           cr.Name,
				FeedURL:        cr.FeedURL,
				Handle:         cr.Handle,
				SiteURL:        cr.SiteURL,
				RefreshSeconds: 1800,
				InitialLimit:   20,
			})
		}
	}
	if len(inputs) == 0 {
		return
	}
	a.AddSourceBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := a.client.CreateSources(ctx, inputs)
		a.runOnUI(func() {
			a.AddSourceBusy = false
			if err != nil {
				a.AddSourceError = err.Error()
				return
			}
			a.AddSourceOpen = false
			a.Toast(components.ToastSuccess, fmt.Sprintf("成功订阅 %d 个创作者", len(res.Created)))
			a.ReloadAll()
		})
	}()
}

func (a *App) saveEditedSource() {
	if a.client == nil || a.EditSourceID == 0 {
		return
	}
	name := strings.TrimSpace(a.EditSourceName)
	fall := strings.TrimSpace(a.EditSourceFallURL)
	enabled := a.EditSourceEnabled
	fullTxt := a.EditSourceFullTxt
	patch := api.SourcePatch{
		Name:        &name,
		FallbackURL: &fall,
		Enabled:     &enabled,
		FullText:    &fullTxt,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.client.UpdateSource(ctx, a.EditSourceID, patch)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "保存订阅源失败："+err.Error())
				return
			}
			a.EditSourceOpen = false
			a.Toast(components.ToastSuccess, "订阅源已更新")
			a.ReloadAll()
		})
	}()
}

func (a *App) deleteEditedSource() {
	if a.client == nil || a.EditSourceID == 0 {
		return
	}
	id := a.EditSourceID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := a.client.DeleteSource(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "删除订阅源失败："+err.Error())
				return
			}
			a.EditSourceOpen = false
			if a.Filter.Type == FilterSource && a.Filter.ID == id {
				a.Filter = ReaderFilter{Type: FilterInbox}
			}
			a.Toast(components.ToastSuccess, "已删除订阅源")
			a.ReloadAll()
		})
	}()
}

func (a *App) saveWatchSource() {
	if a.client == nil || a.WatchSourceID == 0 {
		return
	}
	mode := "batch"
	if a.WatchModeIdx == 1 {
		mode = "each"
	}
	var chIDs []int64
	for cid, on := range a.WatchChannelChecked {
		if on {
			chIDs = append(chIDs, cid)
		}
	}
	enabled := a.WatchEnabled
	aiOn := a.WatchAI
	patch := api.SourcePatch{
		WatchEnabled:    &enabled,
		WatchMode:       &mode,
		WatchAI:         &aiOn,
		WatchChannelIDs: chIDs,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_, err := a.client.UpdateSource(ctx, a.WatchSourceID, patch)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "保存关注设置失败："+err.Error())
				return
			}
			a.WatchSourceOpen = false
			a.Toast(components.ToastSuccess, "关注设置已更新")
			a.ReloadAll()
		})
	}()
}

func (a *App) refreshSingleSource(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := a.client.RefreshSource(ctx, id)
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "刷新失败："+err.Error())
				return
			}
			a.Toast(components.ToastSuccess, "订阅源已刷新")
			a.ReloadAll()
		})
	}()
}

func (a *App) markSourceRead(id int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := a.client.MarkAllRead(ctx, api.MarkAllReadTarget{SourceID: id})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "标为已读失败："+err.Error())
				return
			}
			a.Toast(components.ToastSuccess, fmt.Sprintf("已标记 %d 篇为已读", res.Updated))
			a.ReloadAll()
		})
	}()
}

func (a *App) toggleSourceEnabled(src api.Source) {
	if a.client == nil {
		return
	}
	next := !src.Enabled
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := a.client.UpdateSource(ctx, src.ID, api.SourcePatch{Enabled: &next})
		a.runOnUI(func() {
			if err != nil {
				a.Toast(components.ToastError, "更新状态失败："+err.Error())
				return
			}
			a.ReloadAll()
		})
	}()
}
