package app

import (
	"fmt"
	"strings"

	"rill-desktop/internal/api"
	"rill-desktop/internal/reader"
	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

var multiSelectIcon = ui.MustParseSVG([]byte(`<svg
  xmlns="http://www.w3.org/2000/svg"
  width="24"
  height="24"
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
>
  <rect x="3" y="3" width="13.5" height="13.5" rx="3" />
  <path d="m6.7 9.8 2.1 2.1 4.2-4.4" />
  <path d="M8.5 20.5h9a3 3 0 0 0 3-3v-9" />
</svg>`))

func (a *App) buildFeedTitleBar(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1)).Children(func() {
		components.Text(c, a.FilterTitle()).FontSize(16).Bold().TextColor(tok.Ink).
			Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")

		mergeTip := "开启跨源去重"
		if a.MergeDuplicates {
			mergeTip = "已开启跨源去重（点击关闭）"
		}
		if toggleIconButton(c, tok, lucide.Layers(), mergeTip, a.MergeDuplicates).Clicked() {
			a.MergeDuplicates = !a.MergeDuplicates
			a.rebuildEntries()
			a.SaveConfig()
		}

		batchTip := "批量选择"
		if a.BatchMode {
			batchTip = "退出批量"
		}
		if toggleIconButton(c, tok, multiSelectIcon, batchTip, a.BatchMode).Clicked() {
			a.BatchMode = !a.BatchMode
			if !a.BatchMode {
				a.MultiSelection.Clear()
			}
		}

		markAllBtn := components.IconButton(c, lucide.CheckCheck(), "全部标为已读", components.IconButtonPlain).
			Disabled(!a.hasUnreadInCurrentFilter())
		if markAllBtn.Clicked() {
			a.MarkAllRead()
		}
	})
}

func (a *App) buildArticleList(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	inShell := a.shell != nil
	topInset := float32(0)
	if inShell {
		topInset = shell.HeaderHeight(c)
	}
	ui.Column(c).Fill().Background(tok.Paper2).Padding(topInset, 0, 0, 0).Children(func() {
		if inShell {
			hDivider(c, tok)
		}
		// List header (title/actions live in BuildShellContentTitle when inside sidebar.Shell)
		headerTopPad := t.Space(2)
		if !inShell {
			headerTopPad = t.Space(2.5)
		}
		ui.Column(c).FillWidth().Padding(headerTopPad, t.Space(3.5), t.Space(2.5), t.Space(3.5)).
			Gap(t.Space(2.5)).Children(func() {
			if !inShell {
				a.buildFeedTitleBar(c, tok)
			}

			// Segmented read status filter (hugs content, never full width per DESIGN.md)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
				if segmentedControl(c, tok, &a.ReadFilterIndex, "全部", "未读", "已读") {
					a.SaveConfig()
					a.LoadItems(true)
				}
				ui.Spacer(c)
				if len(a.Entries) > 0 {
					components.Text(c, fmt.Sprintf("%d 篇", len(a.Entries))).FontSize(11).TextColor(tok.Muted)
				}
			})

			// Search field
			ui.Box(c).FillWidth().Key("article-list-search").Children(func() {
				search := components.TextBox(c, &a.ArticleQuery, components.TextBoxOptions{
					LeadingIcon: lucide.Search(),
				}).FillWidth().Placeholder("搜索文章标题或正文...").Label("搜索文章")
				if search.Submitted() || (search.Changed() && strings.TrimSpace(a.ArticleQuery) == "" && a.LastSearchSent != "") {
					a.LastSearchSent = strings.TrimSpace(a.ArticleQuery)
					a.LoadItems(true)
				}
			})

			// Multi-select batch action bar
			if a.BatchMode {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).
					Padding(t.Space(1.5), t.Space(2)).Radius(8).
					Background(tok.AccentSoft).Children(func() {
					components.Text(c, fmt.Sprintf("已选 %d 篇", a.MultiSelection.Len())).
						FontSize(12).Bold().TextColor(tok.Accent).Grow(1)
					if components.Button(c, "标已读", components.ButtonPrimary).Clicked() {
						read := true
						a.BatchUpdateSelected(api.ItemStatePatch{Read: &read})
					}
					if components.Button(c, "标未读", components.ButtonSecondary).Clicked() {
						read := false
						a.BatchUpdateSelected(api.ItemStatePatch{Read: &read})
					}
					if components.Button(c, "收藏", components.ButtonSecondary).Clicked() {
						starred := true
						a.BatchUpdateSelected(api.ItemStatePatch{Starred: &starred})
					}
				})
			}
		})
		hDivider(c, tok)

		// Body list / loading / empty state
		if a.LoadingItems && len(a.Entries) == 0 {
			ui.Column(c).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(t.Space(2)).Children(func() {
				components.Spinner(c, 0)
				components.Text(c, "正在加载文章...").FontSize(13).TextColor(tok.Muted)
			})
			return
		}
		if len(a.Entries) == 0 {
			ui.Column(c).FillWidth().Grow(1).AlignItems(ui.Center).Justify(ui.Center).
				Padding(t.Space(6)).Gap(t.Space(2.5)).Children(func() {
				components.Icon(c, lucide.Inbox()).Size(28, 28).TextColor(tok.Muted)
				components.Text(c, "暂无文章").FontSize(15).Bold().TextColor(tok.Ink)
				components.Text(c, "试试切换筛选条件或刷新订阅源").FontSize(12).TextColor(tok.Muted)
				if components.Button(c, "刷新订阅源", components.ButtonSecondary).Clicked() {
					a.RefreshAll()
				}
			})
			return
		}

		// Auto-paginate when scrolling near the bottom
		_, lastVisible := a.ListState.Visible()
		if a.NextCursor != "" && !a.LoadingMore && len(a.Entries) > 0 && lastVisible >= len(a.Entries)-4 {
			a.LoadItems(false)
		}

		ui.Box(c).FillWidth().Grow(1).MinHeight(0).Key("article-virtual-list").Children(func() {
			components.List(c, &a.ListState, len(a.Entries), func(i int) {
				if i < 0 || i >= len(a.Entries) {
					return
				}
				a.buildArticleRow(c, tok, i, a.Entries[i])
			}).Fill()
		})
	})
}

func (a *App) buildArticleRow(c *ui.Context, tok theme.Tokens, idx int, entry ArticleEntry) {
	t := c.Theme()
	item := entry.Item
	unread := item.ReadAt == nil
	isSelected := a.SelectedItemID == item.ID || a.SelectedIdx == idx

	rowBg := ui.Color{}
	if isSelected {
		rowBg = tok.AccentSoft.Alpha(0.75)
	}

	row := ui.Column(c).FillWidth().Padding(t.Space(2.5), t.Space(3.5)).Gap(t.Space(1.25)).
		Background(rowBg)
	row.Children(func() {
		// Row 1: unread dot + source icon + source name + time + status icons
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(t.Space(1.5)).Children(func() {
			if a.BatchMode {
				checked := a.MultiSelection.Has(item.ID)
				if components.Checkbox(c, &checked, "").Changed() {
					if checked {
						a.MultiSelection.Add(item.ID)
					} else {
						a.MultiSelection.Remove(item.ID)
					}
				}
			}
			if unread {
				ui.Box(c).Size(6, 6).Radius(3).Background(tok.Unread).Shrink(0)
			}
			a.buildSmallSourceBadge(c, tok, item.Source)
			components.Text(c, item.Source.Name).FontSize(11).TextColor(tok.Muted).
				Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")

			if item.StarredAt != nil {
				components.Icon(c, lucide.Star()).Size(11, 11).TextColor(tok.Warn).Shrink(0)
			}
			if item.LaterAt != nil {
				components.Icon(c, lucide.Bookmark()).Size(11, 11).TextColor(tok.Accent).Shrink(0)
			}
			ts := ""
			if item.PublishedAt != nil {
				ts = reader.FormatCompactTime(*item.PublishedAt)
			} else {
				ts = reader.FormatCompactTime(item.FetchedAt)
			}
			if ts != "" {
				components.Text(c, ts).FontSize(11).TextColor(tok.Muted).Shrink(0)
			}
		})

		// Row 2: title + optional 64px square cover thumbnail
		hasCover := item.CoverURL != nil && strings.TrimSpace(*item.CoverURL) != ""
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(t.Space(2.5)).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(t.Space(1)).Children(func() {
				titleColor := tok.Ink2
				if unread {
					titleColor = tok.Ink
				}
				title := components.Text(c, item.Title).FontSize(14).LineHeight(1.38).TextColor(titleColor).MaxLines(2)
				if unread {
					title.Bold()
				}
				if strings.TrimSpace(item.Excerpt) != "" {
					components.Text(c, item.Excerpt).FontSize(12).LineHeight(1.42).TextColor(tok.Muted).MaxLines(2)
				}
				if len(entry.Duplicates) > 0 {
					components.Badge(c, fmt.Sprintf("+%d 篇相似", len(entry.Duplicates)), components.BadgeOptions{})
				}
			})
			if hasCover {
				if cover := a.images.Get(*item.CoverURL); cover != nil {
					ui.Image(c, cover).Size(60, 60).Fit(ui.Cover).Radius(8).Shrink(0)
				} else {
					ui.Box(c).Size(60, 60).Radius(8).Background(tok.Paper3).Border(1, tok.Line).Shrink(0)
				}
			}
		})
		hDivider(c, tok)
	})

	components.ContextMenu(c, row, func(m *components.Menu) {
		readLabel := "标为已读"
		nextRead := true
		if !unread {
			readLabel = "标为未读"
			nextRead = false
		}
		if m.Item(readLabel).Chosen() {
			a.ToggleItemRead(item.ID, nextRead)
		}
		starLabel := "收藏文章"
		nextStar := true
		if item.StarredAt != nil {
			starLabel = "取消收藏"
			nextStar = false
		}
		if m.Item(starLabel).Chosen() {
			a.ToggleItemStarred(item.ID, nextStar)
		}
		laterLabel := "加入稍后阅读"
		nextLater := true
		if item.LaterAt != nil {
			laterLabel = "移出稍后阅读"
			nextLater = false
		}
		if m.Item(laterLabel).Chosen() {
			a.ToggleItemLater(item.ID, nextLater)
		}
		m.Separator()
		if m.Item("切换批量选择").Chosen() {
			a.BatchMode = !a.BatchMode
			if a.BatchMode {
				a.MultiSelection.Add(item.ID)
			}
		}
	})
}

func (a *App) buildSmallSourceBadge(c *ui.Context, tok theme.Tokens, src api.SourceSummary) {
	// Look up full source to reuse IconURL if present.
	for _, full := range a.Sources {
		if full.ID == src.ID && full.IconURL != nil && strings.TrimSpace(*full.IconURL) != "" {
			if img := a.images.Get(*full.IconURL); img != nil {
				ui.Image(c, img).Size(15, 15).Fit(ui.Cover).Radius(4).Shrink(0)
				return
			}
		}
	}
	bg := theme.SourceIconColor(src.Name, src.Kind)
	ui.Box(c).Size(15, 15).Radius(4).Background(bg).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		components.Text(c, theme.SourceMonogram(src.Name)).FontSize(9).Bold().TextColor(ui.Hex("#FFFFFF"))
	})
}

func (a *App) hasUnreadInCurrentFilter() bool {
	if a.Filter.Type == FilterRead {
		return false
	}
	for _, entry := range a.Entries {
		if entry.Item.ReadAt == nil {
			return true
		}
	}
	switch a.Filter.Type {
	case FilterSource:
		for _, src := range a.Sources {
			if src.ID == a.Filter.ID {
				return src.UnreadCount > 0
			}
		}
		return false
	case FilterFolder:
		for _, src := range a.Sources {
			if src.FolderID != nil && *src.FolderID == a.Filter.ID && src.UnreadCount > 0 {
				return true
			}
		}
		return false
	default:
		return a.Stats.Unread > 0
	}
}

func toggleIconButton(c *ui.Context, tok theme.Tokens, icon *ui.SVG, label string, active bool) ui.Element {
	t := c.Theme()
	size, glyph := max(32, t.Rem(2)), t.Rem(1.25)
	fg := tok.Muted
	if active {
		fg = tok.Accent
	}
	b := ui.ButtonBase(c).Size(size, size).Radius(t.Radius).TextColor(fg).Label(label)
	var face ui.Color
	resolved := false
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if !resolved {
			resolved = true
			switch {
			case b.IsDisabled():
			case b.Pressed():
				if active {
					face = tok.Accent.Alpha(0.20)
				} else {
					face = t.Text.Alpha(0.14)
				}
			case b.Hovered():
				if active {
					face = tok.Accent.Alpha(0.16)
				} else {
					face = t.Text.Alpha(0.08)
				}
			case active:
				face = tok.AccentSoft
			}
		}
		if face.A > 0 {
			p.Fill(r, face, t.Radius)
		}
	}).Children(func() {
		components.Icon(c, icon).Size(glyph, glyph)
	})
	components.Tooltip(c, b, label)
	return b
}
