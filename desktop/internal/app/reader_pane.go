package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/reader"
	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) buildReaderPane(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	inShell := a.shell != nil
	topInset := float32(0)
	if inShell {
		topInset = shell.HeaderHeight(c)
	}

	if a.ActiveDetail == nil {
		ui.Column(c).Fill().Background(tok.Paper2).Padding(topInset, 0, 0, 0).Children(func() {
			if inShell {
				hDivider(c, tok)
			}
			ui.Column(c).FillWidth().Grow(1).Padding(t.Space(6)).
				AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(3)).Children(func() {
				if a.LoadingDetail {
					components.Spinner(c, 0)
					components.Text(c, "正在加载正文...").FontSize(13).TextColor(tok.Muted)
					return
				}
				ui.Box(c).Size(44, 44).Radius(22).Border(1, tok.Line).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					components.Icon(c, lucide.BookOpen()).Size(20, 20).TextColor(tok.Muted)
				})
				components.Text(c, "选择一篇文章开始阅读").FontSize(17).Bold().TextColor(tok.Ink)
			})
		})
		return
	}

	detail := *a.ActiveDetail
	a.syncRenderedDoc(detail, tok)

	ui.Column(c).Fill().Background(tok.Paper2).Padding(topInset, 0, 0, 0).Children(func() {
		if inShell {
			// Toolbar lives in BuildShellContentTitle (top 48px bar); divider starts body immediately.
			hDivider(c, tok)
		} else {
			ui.Row(c).FillWidth().Padding(t.Space(1.5), t.Space(4)).Background(tok.Surface2).Children(func() {
				a.buildReaderToolbar(c, tok, detail)
			})
			hDivider(c, tok)
		}

		// Main reading area + optional side drawer (notes or AI summary)
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
				a.buildReaderBody(c, tok, detail, false)
			})

			if a.ShowNotes {
				vDivider(c, tok)
				a.buildNotesDrawer(c, tok, detail)
			} else if a.ShowSummary {
				vDivider(c, tok)
				a.buildSummaryDrawer(c, tok, detail)
			}
		})
	})
}

func (a *App) buildSourceAvatar(c *ui.Context, tok theme.Tokens, src api.SourceSummary, size float32) {
	radius := size / 2
	for _, full := range a.Sources {
		if full.ID == src.ID && full.IconURL != nil && strings.TrimSpace(*full.IconURL) != "" {
			if img := a.images.Get(*full.IconURL); img != nil {
				ui.Image(c, img).Size(size, size).Fit(ui.Cover).Radius(radius).Shrink(0)
				return
			}
		}
	}
	bg := theme.SourceIconColor(src.Name, src.Kind)
	ui.Box(c).Size(size, size).Radius(radius).Background(bg).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		components.Text(c, theme.SourceMonogram(src.Name)).FontSize(size * 0.52).Bold().TextColor(ui.Hex("#FFFFFF"))
	})
}

func (a *App) buildReaderToolbar(c *ui.Context, tok theme.Tokens, detail api.ItemDetail) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).
		Children(func() {
			// Left author/source metadata: avatar + name + time
			ui.Row(c).Key("reader-toolbar-meta").Grow(1).Shrink(1).MinWidth(0).
				AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
				srcBtn := ui.ButtonBase(c).Radius(t.Radius).Padding(t.Space(0.75), t.Space(1.5)).
					Shrink(1).MinWidth(0).Label(detail.Source.Name)
				srcBtn.Draw(func(p *ui.Painter, r ui.Rect) {
					if srcBtn.Pressed() {
						p.Fill(r, t.Text.Alpha(0.12), t.Radius)
					} else if srcBtn.Hovered() {
						p.Fill(r, t.Text.Alpha(0.06), t.Radius)
					}
				}).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Shrink(1).MinWidth(0).Children(func() {
						a.buildSourceAvatar(c, tok, detail.Source, 22)
						components.Text(c, detail.Source.Name).FontSize(13).Bold().TextColor(tok.Ink).
							Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
					})
				})
				components.Tooltip(c, srcBtn, "筛选该订阅源："+detail.Source.Name)
				if srcBtn.Clicked() {
					a.SetFilter(ReaderFilter{Type: FilterSource, ID: detail.SourceID})
				}

				if detail.Author != nil {
					author := strings.TrimSpace(*detail.Author)
					srcName := strings.TrimSpace(detail.Source.Name)
					if author != "" && !strings.EqualFold(author, srcName) && !strings.EqualFold(author, "@"+srcName) {
						components.Text(c, "· "+author).FontSize(12).TextColor(tok.Muted).
							Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
					}
				}

				ts := ""
				if detail.PublishedAt != nil {
					ts = reader.FormatDateTime(*detail.PublishedAt)
				} else {
					ts = reader.FormatDateTime(detail.FetchedAt)
				}
				if ts != "" {
					components.Text(c, ts).FontSize(11).TextColor(tok.Muted).SingleLine().Shrink(0)
				}
			})

			// Focus mode
			focusLabel := "专注阅读 (f)"
			if a.FocusMode {
				focusLabel = "退出专注"
			}
			if components.IconButton(c, lucide.Maximize2(), focusLabel, components.IconButtonPlain).Clicked() {
				a.FocusMode = !a.FocusMode
			}

			// AI Summary
			if components.IconButton(c, lucide.Sparkles(), "AI 摘要", components.IconButtonPlain).Clicked() {
				a.ShowSummary = !a.ShowSummary
				if a.ShowSummary {
					a.ShowNotes = false
					if !a.SummaryStreaming && (detail.Summary == nil || len(detail.Summary.Points) == 0) {
						a.StartSummary()
					}
				}
			}

			// Translate
			if components.IconButton(c, lucide.Languages(), "AI 翻译", components.IconButtonPlain).Clicked() {
				if detail.Translation != nil {
					a.ShowTranslation = !a.ShowTranslation
					a.LastRenderedSignature = ""
				} else {
					a.StartTranslation(false)
				}
			}

			// Notes drawer
			if components.IconButton(c, lucide.StickyNote(), "阅读笔记", components.IconButtonPlain).Clicked() {
				a.ShowNotes = !a.ShowNotes
				if a.ShowNotes {
					a.ShowSummary = false
				}
			}

			// Copy Markdown
			if components.IconButton(c, lucide.Copy(), "复制 Markdown", components.IconButtonPlain).Clicked() {
				md := reader.BuildMarkdownExport(detail)
				c.Services().WriteClipboard(md)
				a.Toast(components.ToastSuccess, "已复制 Markdown 到剪贴板")
			}

			// Open external URL
			if detail.URL != nil && ui.SafeToOpen(*detail.URL) {
				if components.IconButton(c, lucide.ExternalLink(), "在浏览器打开原文", components.IconButtonPlain).Clicked() {
					c.Services().OpenURL(*detail.URL)
				}
			}

			// Star
			starStyle := components.IconButtonPlain
			if detail.StarredAt != nil {
				starStyle = components.IconButtonToolbar
			}
			if components.IconButton(c, lucide.Star(), "收藏 (s)", starStyle).Clicked() {
				a.ToggleItemStarred(detail.ID, detail.StarredAt == nil)
			}

			// Read Later
			laterStyle := components.IconButtonPlain
			if detail.LaterAt != nil {
				laterStyle = components.IconButtonToolbar
			}
			if components.IconButton(c, lucide.Bookmark(), "稍后阅读", laterStyle).Clicked() {
				a.ToggleItemLater(detail.ID, detail.LaterAt == nil)
			}

			// Mark Read / Unread
			readStyle := components.IconButtonPlain
			readLabel := "标为已读 (m)"
			if detail.ReadAt != nil {
				readStyle = components.IconButtonToolbar
				readLabel = "标为未读 (m)"
			}
			if components.IconButton(c, lucide.Check(), readLabel, readStyle).Clicked() {
				a.ToggleItemRead(detail.ID, detail.ReadAt == nil)
			}
		})
}

func (a *App) buildReaderBody(c *ui.Context, tok theme.Tokens, detail api.ItemDetail, focus bool) {
	t := c.Theme()

	// Title + cards stay above WebView (or scrollable fallback when headless)
	buildHeaderAndCards := func() {
		ui.Column(c).FillWidth().Padding(t.Space(3.5), t.Space(6), t.Space(2), t.Space(6)).Gap(t.Space(2.5)).Children(func() {
			components.Text(c, detail.Title).FontSize(22).LineHeight(1.32).Bold().TextColor(tok.Ink)

			// Email remote image consent banner
			if a.RenderedDoc.BlockedEmailImage > 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).
					Padding(t.Space(2), t.Space(3)).Radius(10).
					Background(tok.WarnSoft).Border(1, tok.Warn.Alpha(0.35)).Children(func() {
					components.Icon(c, lucide.Mail()).Size(14, 14).TextColor(tok.Warn)
					components.Text(c, fmt.Sprintf("已拦截 %d 张邮件远程图片以保护隐私", a.RenderedDoc.BlockedEmailImage)).
						FontSize(12).TextColor(tok.Ink).Grow(1)
					if components.Button(c, "本次显示", components.ButtonSecondary).Clicked() {
						a.EmailAllowedItems[detail.ID] = true
						a.LastRenderedSignature = ""
					}
					if components.Button(c, "始终信任此源", components.ButtonPrimary).Clicked() {
						a.EmailAllowedItems[detail.ID] = true
						a.LastRenderedSignature = ""
						a.trustEmailSender(detail.ID)
					}
				})
			}

			// Podcast player bar
			if strings.TrimSpace(detail.AudioURL) != "" {
				a.buildPodcastBar(c, tok, detail)
			}

			// Translation header / streaming card
			if a.ShowTranslation && (a.TranslationStreaming || detail.Translation != nil) {
				a.buildTranslationBanner(c, tok, detail)
			}
		})
	}

	if a.readerWVNode != nil && !focus {
		// Real native WebView mode: native chrome header + full-bleed WebView below
		buildHeaderAndCards()
		ui.Box(c).FillWidth().Grow(1).MinHeight(0).Key("reader-webview-container").Children(func() {
			ui.WebView(c, a.readerWVNode).Fill()
		})
		return
	}

	// Headless / Focus fallback scrollable view (renders crisp native prose + clickable images)
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			maxW := float32(760)
			if a.SettingsData.Reader.LineWidth >= 520 && a.SettingsData.Reader.LineWidth <= 900 {
				maxW = float32(a.SettingsData.Reader.LineWidth)
			}
			ui.Column(c).FillWidth().MaxWidth(maxW).Padding(0, 0, t.Space(8), 0).Children(func() {
				buildHeaderAndCards()
				if a.readerWVNode != nil && focus {
					ui.Box(c).FillWidth().Height(620).Key("focus-webview-container").Children(func() {
						ui.WebView(c, a.readerWVNode).Fill()
					})
					return
				}
				// Pure native fallback prose (used in headless Tester or when WebView is unavailable)
				ui.Column(c).FillWidth().Padding(t.Space(2), t.Space(6), t.Space(6), t.Space(6)).Gap(t.Space(3)).Children(func() {
					if a.ShowTranslation && detail.Translation != nil && a.TranslationModeIdx != 1 {
						ui.Column(c).FillWidth().Padding(t.Space(3)).Radius(10).
							Background(tok.Surface).Border(1, tok.Line).Gap(t.Space(1.5)).Children(func() {
							components.Text(c, "译文："+detail.Translation.Title).FontSize(14).Bold().TextColor(tok.Accent)
							components.Text(c, detail.Translation.ContentHTML).FontSize(14).LineHeight(1.65).TextColor(tok.Ink)
						})
					}
					body := strings.TrimSpace(detail.ContentText)
					if body == "" {
						body = strings.TrimSpace(detail.Excerpt)
					}
					if body == "" {
						body = detail.ContentHTML
					}
					components.Text(c, body).FontSize(15).LineHeight(1.75).TextColor(tok.Ink)
					for idx, imgURL := range a.RenderedDoc.Images {
						i := idx
						u := imgURL
						ui.Box(c).Key(fmt.Sprintf("native-img-%d", i)).FillWidth().Radius(10).
							Border(1, tok.Line).Background(tok.Surface).Padding(t.Space(2)).Children(func() {
							btn := ui.ButtonBase(c).FillWidth().Label(fmt.Sprintf("预览图片 %d", i+1))
							btn.Children(func() {
								if src := a.images.Get(u); src != nil {
									ui.Image(c, src).FillWidth().Height(220).Fit(ui.Contain).Radius(8)
								} else {
									ui.Row(c).FillWidth().Padding(t.Space(3)).AlignItems(ui.Center).Gap(8).Children(func() {
										components.Icon(c, lucide.Eye()).Size(14, 14).TextColor(tok.Accent)
										components.Text(c, fmt.Sprintf("点击预览图片 %d", i+1)).FontSize(12).TextColor(tok.Accent)
									})
								}
							})
							if btn.Clicked() {
								a.OpenImagePreview(a.RenderedDoc.Images, i)
							}
						})
					}
				})
			})
		})
	})
}

func (a *App) buildSummaryDrawer(c *ui.Context, tok theme.Tokens, detail api.ItemDetail) {
	t := c.Theme()
	ui.Column(c).Width(290).Shrink(0).FillHeight().
		Background(tok.Surface).
		Padding(t.Space(3.5)).Gap(t.Space(3)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Icon(c, lucide.Sparkles()).Size(15, 15).TextColor(tok.Accent)
			components.Text(c, "AI 摘要").FontSize(14).Bold().TextColor(tok.Ink).Grow(1)
			if detail.Summary != nil && detail.Summary.Model != "" {
				components.Badge(c, detail.Summary.Model, components.BadgeOptions{})
			}
			if a.SummaryStreaming {
				components.Spinner(c, 0)
			} else if components.IconButton(c, lucide.RefreshCw(), "重新生成摘要", components.IconButtonCompact).Clicked() {
				a.StartSummary()
			}
			if components.IconButton(c, lucide.X(), "关闭 AI 摘要", components.IconButtonCompact).Clicked() {
				a.ShowSummary = false
			}
		})

		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
				if a.SummaryStreaming {
					txt := a.SummaryStreamText
					if txt != "" {
						components.Text(c, txt).FontSize(13).LineHeight(1.6).TextColor(tok.Ink2)
					}
					return
				}
				if detail.Summary != nil && len(detail.Summary.Points) > 0 {
					for _, pt := range detail.Summary.Points {
						components.Text(c, "• "+pt).FontSize(13).LineHeight(1.6).TextColor(tok.Ink2)
					}
					return
				}
				if components.Button(c, "生成摘要", components.ButtonPrimary).FillWidth().Clicked() {
					a.StartSummary()
				}
			})
		})
	})
}

func (a *App) buildTranslationBanner(c *ui.Context, tok theme.Tokens, detail api.ItemDetail) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(t.Space(3)).Radius(10).
		Background(tok.Surface).Border(1, tok.Line).Gap(t.Space(2)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
			components.Icon(c, lucide.Languages()).Size(14, 14).TextColor(tok.Accent)
			components.Text(c, "全文翻译").FontSize(13).Bold().TextColor(tok.Ink)
			if segmentedControl(c, tok, &a.TranslationModeIdx, "译文", "原文", "双语") {
				a.LastRenderedSignature = ""
			}
			ui.Spacer(c)
			if a.TranslationStreaming {
				components.Spinner(c, 0)
			} else if components.IconButton(c, lucide.RefreshCw(), "重新翻译", components.IconButtonCompact).Clicked() {
				a.StartTranslation(true)
			}
		})
		if a.TranslationStreaming && a.TranslationStreamBuf != "" {
			components.Text(c, a.TranslationStreamBuf).FontSize(12).TextColor(tok.Ink2)
		}
	})
}

func (a *App) buildPodcastBar(c *ui.Context, tok theme.Tokens, detail api.ItemDetail) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2.5)).
		Padding(t.Space(2.5), t.Space(3)).Radius(10).
		Background(tok.Surface).Border(1, tok.Line).Children(func() {
		playIcon := lucide.Play()
		playLabel := "播放播客"
		if a.PodcastPlaying {
			playIcon = lucide.Pause()
			playLabel = "暂停播客"
		}
		if components.IconButton(c, playIcon, playLabel, components.IconButtonToolbar).Clicked() {
			a.PodcastPlaying = !a.PodcastPlaying
			a.savePodcastProgress(detail.ID)
		}
		components.Icon(c, lucide.Headphones()).Size(15, 15).TextColor(tok.Accent)
		components.Text(c, fmt.Sprintf("播客音频 · %s / %s", formatDuration(a.PodcastPosSec), formatDuration(a.PodcastDurSec))).
			FontSize(12).TextColor(tok.Ink).Grow(1)
		if components.Button(c, "+30s", components.ButtonGhost).Clicked() {
			a.PodcastPosSec += 30
			if a.PodcastDurSec > 0 && a.PodcastPosSec > a.PodcastDurSec {
				a.PodcastPosSec = a.PodcastDurSec
			}
			a.savePodcastProgress(detail.ID)
		}
		if ui.SafeToOpen(detail.AudioURL) {
			if components.Button(c, "外链播放", components.ButtonOutline).Clicked() {
				c.Services().OpenURL(detail.AudioURL)
			}
		}
	})
}

func (a *App) buildNotesDrawer(c *ui.Context, tok theme.Tokens, detail api.ItemDetail) {
	t := c.Theme()
	ui.Column(c).Width(290).Shrink(0).FillHeight().
		Background(tok.Surface).
		Padding(t.Space(3.5)).Gap(t.Space(3)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			components.Text(c, fmt.Sprintf("阅读笔记 (%d)", len(detail.Notes))).FontSize(14).Bold().TextColor(tok.Ink).Grow(1)
			if components.IconButton(c, lucide.X(), "关闭笔记", components.IconButtonCompact).Clicked() {
				a.ShowNotes = false
			}
		})

		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(t.Space(2)).Children(func() {
				for _, note := range detail.Notes {
					n := note
					ui.Column(c).Key(fmt.Sprintf("note-%d", n.ID)).FillWidth().
						Padding(t.Space(2.5)).Radius(8).Background(tok.Paper2).Border(1, tok.Line).Gap(4).Children(func() {
						if strings.TrimSpace(n.Quote) != "" {
							components.Text(c, "“"+n.Quote+"”").FontSize(11).TextColor(tok.Muted)
						}
						if strings.TrimSpace(n.Note) != "" {
							components.Text(c, n.Note).FontSize(12).LineHeight(1.5).TextColor(tok.Ink)
						}
						ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
							components.Text(c, reader.FormatCompactTime(n.CreatedAt)).FontSize(10).TextColor(tok.Muted).Grow(1)
							if components.IconButton(c, lucide.Trash(), "删除笔记", components.IconButtonCompact).Clicked() {
								a.RemoveNote(n.ID)
							}
						})
					})
				}
			})
		})

		// Composer
		ui.Column(c).FillWidth().Gap(t.Space(2)).Key("note-composer").Children(func() {
			components.TextBox(c, &a.NoteQuoteInput, components.TextBoxOptions{}).
				FillWidth().Placeholder("摘录").Label("摘录")
			components.TextBox(c, &a.NoteBodyInput, components.TextBoxOptions{Multiline: true}).
				FillWidth().Placeholder("笔记").Label("笔记")
			if components.Button(c, "保存笔记", components.ButtonPrimary).FillWidth().Clicked() {
				a.AddNote()
			}
		})
	})
}

func (a *App) buildFocusReader(c *ui.Context, tok theme.Tokens) {
	if a.ActiveDetail == nil {
		a.FocusMode = false
		return
	}
	t := c.Theme()
	inShell := a.shell != nil
	topInset := float32(0)
	if inShell {
		topInset = shell.HeaderHeight(c)
	}
	detail := *a.ActiveDetail
	a.syncRenderedDoc(detail, tok)

	ui.Column(c).Fill().Background(tok.Paper2).Padding(topInset, 0, 0, 0).Children(func() {
		if !inShell {
			// Minimal focus header (in shell mode this lives in BuildShellContentTitle)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(t.Space(2), t.Space(6)).
				Children(func() {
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
		}
		hDivider(c, tok)

		ui.Box(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			a.buildReaderBody(c, tok, detail, true)
		})
	})
}

func (a *App) syncRenderedDoc(detail api.ItemDetail, tok theme.Tokens) {
	mode := "translated"
	switch a.TranslationModeIdx {
	case 1:
		mode = "original"
	case 2:
		mode = "bilingual"
	}
	fontSize := a.SettingsData.Reader.FontSize
	if fontSize <= 0 {
		fontSize = 17
	}
	lineWidth := a.SettingsData.Reader.LineWidth
	if lineWidth <= 0 {
		lineWidth = 700
	}
	lineHeight := a.SettingsData.Reader.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.78
	}
	fontFamily := a.ReaderFontFamily
	if fontFamily == "" {
		fontFamily = "sans"
	}
	allowEmail := a.EmailAllowedItems[detail.ID]
	trUpdated := ""
	if detail.Translation != nil {
		trUpdated = detail.Translation.GeneratedAt
	}
	sig := fmt.Sprintf("%d|%v|%s|%v|%v|%d|%d|%d|%.2f|%s|%s",
		detail.ID, tok.Dark, tok.AccentID, allowEmail, a.ShowTranslation, a.TranslationModeIdx, fontSize, lineWidth, lineHeight, fontFamily, trUpdated)
	if sig == a.LastRenderedSignature {
		return
	}
	a.LastRenderedSignature = sig

	serverURL := ""
	if a.client != nil && !a.client.IsDemo() {
		serverURL = a.client.BaseURL()
	}
	doc := reader.RenderDocument(detail, tok, reader.RenderOptions{
		ServerURL:        serverURL,
		AllowEmailImages: allowEmail,
		ShowTranslation:  a.ShowTranslation,
		TranslationMode:  mode,
		FontSize:         fontSize,
		LineWidth:        lineWidth,
		LineHeight:       lineHeight,
		FontFamily:       fontFamily,
	})
	a.RenderedDoc = doc
	if a.readerWV != nil {
		_ = a.readerWV.SetBackgroundColor(rgbHex(tok.Paper2))
		_ = a.readerWV.LoadHTML(doc.HTML, serverURL)
	}
}

func (a *App) trustEmailSender(itemID int64) {
	if a.client == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.client.SetItemEmailImages(ctx, itemID, true)
	}()
}

func (a *App) savePodcastProgress(itemID int64) {
	if a.client == nil {
		return
	}
	pos, dur := a.PodcastPosSec, a.PodcastDurSec
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.client.SavePodcastProgress(ctx, itemID, pos, dur)
	}()
}

func formatDuration(sec float64) string {
	if sec <= 0 {
		return "00:00"
	}
	total := int(sec)
	m := total / 60
	s := total % 60
	return fmt.Sprintf("%02d:%02d", m, s)
}

func rgbHex(c ui.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}
