package app

import (
	"fmt"
	"sort"
	"strings"

	"rill-desktop/internal/api"
	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) buildLeftHeader(c *ui.Context, tok theme.Tokens) {
	ui.Row(c).AlignItems(ui.Center).Gap(c.Theme().Space(1)).Children(func() {
		refreshBtn := components.IconButton(c, lucide.RefreshCw(), "刷新订阅源", components.IconButtonPlain).
			Disabled(a.Refreshing)
		if refreshBtn.Clicked() {
			a.RefreshAll()
		}
		if a.cfg.DemoMode {
			components.Badge(c, "演示", components.BadgeOptions{Tone: components.BadgeAccent})
		}
	})
}

func (a *App) buildLeftSidebar(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	topInset := shell.HeaderHeight(c)
	ui.Column(c).Fill().Padding(topInset, 0, 0, 0).Children(func() {
		// Quick source search aligned with sidebar section padding
		ui.Box(c).FillWidth().Padding(t.Space(1), t.Space(3), t.Space(2.5), t.Space(3)).
			Key("sidebar-source-search").Children(func() {
			components.TextBox(c, &a.SourceQuery, components.TextBoxOptions{
				LeadingIcon: lucide.Search(),
			}).FillWidth().Placeholder("筛选订阅源...").Label("筛选订阅源")
		})

		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			components.Sidebar(c).Children(func() {
				// Primary views
				components.SidebarSection(c, "阅读视图", func() {
					a.smartViewRow(c, tok, "全部文章", lucide.Inbox(), FilterInbox, a.Stats.Total)
					a.smartViewRow(c, tok, "未读文章", lucide.BookOpen(), FilterUnread, a.Stats.Unread)
					a.smartViewRow(c, tok, "我的收藏", lucide.Star(), FilterStarred, a.Stats.Starred)
					a.smartViewRow(c, tok, "稍后阅读", lucide.Bookmark(), FilterLater, a.Stats.Later)
					a.smartViewRow(c, tok, "我的笔记", lucide.StickyNote(), FilterNotes, a.Stats.Notes)
					a.smartViewRow(c, tok, "已读历史", lucide.Check(), FilterRead, 0)
				})

				// Watched / Pinned sources
				watched := a.filteredWatchedSources()
				if len(watched) > 0 {
					components.SidebarSection(c, "关注订阅源", func() {
						for _, src := range watched {
							s := src
							ui.Box(c).FillWidth().Key(fmt.Sprintf("watch-%d", s.ID)).Children(func() {
								a.sourceRow(c, tok, s, true)
							})
						}
					})
				}

				// Folders + grouped sources
				folders := append([]api.Folder(nil), a.Folders...)
				sort.SliceStable(folders, func(i, j int) bool {
					if folders[i].Sort != folders[j].Sort {
						return folders[i].Sort < folders[j].Sort
					}
					return folders[i].ID < folders[j].ID
				})

				components.SidebarSectionWithActions(c, "订阅分组", func(c *ui.Context) {
					if components.IconButton(c, lucide.Plus(), "添加订阅源", components.IconButtonCompact).Clicked() {
						a.OpenAddSource()
					}
				}, func() {
					for _, folder := range folders {
						f := folder
						children := a.filteredFolderSources(&f.ID)
						if strings.TrimSpace(a.SourceQuery) != "" && len(children) == 0 {
							continue
						}
						a.folderSection(c, tok, f, children)
					}
					ungrouped := a.filteredFolderSources(nil)
					if len(ungrouped) > 0 {
						for _, src := range ungrouped {
							s := src
							ui.Box(c).FillWidth().Key(fmt.Sprintf("src-%d", s.ID)).Children(func() {
								a.sourceRow(c, tok, s, false)
							})
						}
					}
				})
			})
		})
	})
}

func (a *App) smartViewRow(c *ui.Context, tok theme.Tokens, label string, icon *ui.SVG, kind FilterType, count int) {
	selected := a.Filter.Type == kind
	row := components.SidebarItemWithSlots(c, label, selected,
		func(c *ui.Context, size float32) {
			color := tok.Muted
			if selected {
				color = tok.Accent
			}
			components.Icon(c, icon).Size(size, size).TextColor(color)
		},
		func(c *ui.Context, _ float32) {
			if count > 0 {
				numColor := tok.Muted
				if kind == FilterUnread {
					numColor = tok.Unread
				}
				components.Text(c, fmt.Sprintf("%d", count)).FontSize(11).TextColor(numColor)
			}
		},
	)
	if row.Clicked() {
		a.SetFilter(ReaderFilter{Type: kind})
	}
}

func (a *App) folderSection(c *ui.Context, tok theme.Tokens, folder api.Folder, sources []api.Source) {
	t := c.Theme()
	collapsed := a.CollapsedFolders[folder.ID]
	unreadSum := 0
	for _, s := range sources {
		unreadSum += s.UnreadCount
	}
	selected := a.Filter.Type == FilterFolder && a.Filter.ID == folder.ID
	hasSources := len(sources) > 0

	ui.Column(c).FillWidth().Key(fmt.Sprintf("folder-%d", folder.ID)).Gap(2).Children(func() {
		row := components.SidebarItemWithSlots(c, folder.Name, selected,
			func(c *ui.Context, size float32) {
				// Keep chevron + folder icon inside the same SidebarItem component so
				// selection/hover background wraps the whole row and child sources align
				// cleanly beneath the folder icon and title.
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).Shrink(0).Children(func() {
					chevBox := ui.Box(c).
						Key(fmt.Sprintf("folder-toggle-%d", folder.ID)).
						Size(t.Space(4.5), t.Space(4.5)).
						Radius(t.Radius*0.5).
						Shrink(0).
						AlignItems(ui.Center).
						Justify(ui.Center)
					if hasSources {
						chev := lucide.ChevronDown()
						if collapsed {
							chev = lucide.ChevronRight()
						}
						chevBox.Label(fmt.Sprintf("展开或折叠分组 %s", folder.Name)).
							OnClick(func() {
								a.CollapsedFolders[folder.ID] = !collapsed
								a.SaveConfig()
							}).
							Draw(func(p *ui.Painter, r ui.Rect) {
								if chevBox.Valid() && chevBox.Hovered() {
									p.Fill(r, t.Text.Alpha(0.08), t.Radius*0.5)
								}
							}).
							Children(func() {
								components.Icon(c, chev).Size(t.Space(3.5), t.Space(3.5)).TextColor(tok.Muted)
							})
					}
					folderColor := tok.Muted
					if selected {
						folderColor = tok.Accent
					}
					components.Icon(c, lucide.Folder()).Size(size, size).TextColor(folderColor)
				})
			},
			func(c *ui.Context, _ float32) {
				if unreadSum > 0 {
					components.Text(c, fmt.Sprintf("%d", unreadSum)).FontSize(11).TextColor(tok.Unread)
				}
			},
		)
		if row.Clicked() {
			a.SetFilter(ReaderFilter{Type: FilterFolder, ID: folder.ID})
		}
		if !collapsed && hasSources {
			// Indent by t.Space(6) so child source icons (6 + 2 = 8 spaces) align
			// vertically with the folder icon (2 + 4.5 + 1.5 = 8 spaces).
			ui.Column(c).FillWidth().Padding(0, 0, 0, t.Space(6)).Gap(2).Children(func() {
				for _, src := range sources {
					s := src
					ui.Box(c).FillWidth().Key(fmt.Sprintf("folder-%d-src-%d", folder.ID, s.ID)).Children(func() {
						a.sourceRow(c, tok, s, false)
					})
				}
			})
		}
	})
}

func (a *App) sourceRow(c *ui.Context, tok theme.Tokens, src api.Source, watchSection bool) {
	selected := a.Filter.Type == FilterSource && a.Filter.ID == src.ID
	status := src.EffectiveStatus()

	row := components.SidebarItemWithSlots(c, src.Name, selected,
		func(c *ui.Context, size float32) {
			a.buildSourceIcon(c, tok, src, size)
		},
		func(c *ui.Context, _ float32) {
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				switch status {
				case "warn", "error":
					col := tok.Warn
					if status == "error" {
						col = tok.Danger
					}
					components.Icon(c, lucide.TriangleAlert()).Size(12, 12).TextColor(col)
				case "paused":
					components.Icon(c, lucide.EyeOff()).Size(12, 12).TextColor(tok.Muted)
				}
				if watchSection && src.UnreadCount > 0 {
					ui.Box(c).Size(6, 6).Radius(3).Background(tok.Unread)
				}
				if src.UnreadCount > 0 {
					components.Text(c, fmt.Sprintf("%d", src.UnreadCount)).FontSize(11).TextColor(tok.Unread)
				}
			})
		},
	)
	if row.Clicked() {
		a.SetFilter(ReaderFilter{Type: FilterSource, ID: src.ID})
	}
	components.ContextMenu(c, row, func(m *components.Menu) {
		if m.Item("立即刷新").Chosen() {
			a.refreshSingleSource(src.ID)
		}
		if m.Item("该源全部标为已读").Chosen() {
			a.markSourceRead(src.ID)
		}
		m.Separator()
		if m.Item("编辑订阅源").Chosen() {
			a.OpenEditSource(src)
		}
		if m.Item("关注提醒设置").Chosen() {
			a.OpenWatchSource(src)
		}
		toggleLabel := "暂停抓取"
		if !src.Enabled {
			toggleLabel = "恢复抓取"
		}
		if m.Item(toggleLabel).Chosen() {
			a.toggleSourceEnabled(src)
		}
	})
}

func (a *App) buildSourceIcon(c *ui.Context, tok theme.Tokens, src api.Source, size float32) {
	if src.IconURL != nil && strings.TrimSpace(*src.IconURL) != "" {
		if img := a.images.Get(*src.IconURL); img != nil {
			ui.Image(c, img).Size(size, size).Fit(ui.Cover).Radius(size * 0.25).Shrink(0)
			return
		}
	}
	bg := theme.SourceIconColor(src.Name, src.Kind)
	ui.Box(c).Size(size, size).Radius(size * 0.25).Background(bg).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		components.Text(c, theme.SourceMonogram(src.Name)).FontSize(size * 0.54).Bold().TextColor(ui.Hex("#FFFFFF"))
	})
}

func (a *App) filteredWatchedSources() []api.Source {
	q := strings.ToLower(strings.TrimSpace(a.SourceQuery))
	var out []api.Source
	for _, s := range a.Sources {
		if !s.WatchEnabled {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (a *App) filteredFolderSources(folderID *int64) []api.Source {
	q := strings.ToLower(strings.TrimSpace(a.SourceQuery))
	var out []api.Source
	for _, s := range a.Sources {
		// Pinned/watched sources live in the top Watched section without duplication,
		// unless user specifically filters inside a folder? Follow Rill DESIGN.md §6:
		// "置顶源集中显示在源树顶部，不重复出现在原分组".
		if s.WatchEnabled {
			continue
		}
		if folderID == nil && s.FolderID != nil {
			continue
		}
		if folderID != nil && (s.FolderID == nil || *s.FolderID != *folderID) {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (a *App) buildLeftToolbar(c *ui.Context, tok theme.Tokens) {
	if components.IconButton(c, lucide.Plus(), "添加订阅源", components.IconButtonPlain).Clicked() {
		a.OpenAddSource()
	}
	ui.Spacer(c)
	darkIcon := lucide.Moon()
	if tok.Dark {
		darkIcon = lucide.Sun()
	}
	if components.IconButton(c, darkIcon, "切换深浅色主题", components.IconButtonPlain).Clicked() {
		a.ToggleThemeMode()
	}
	if components.IconButton(c, lucide.Settings(), "打开设置 ("+modKeyLabel()+"+,)", components.IconButtonPlain).Clicked() {
		a.OpenSettings()
	}
}

// ToggleThemeMode cycles light/dark override and updates MyGo appearance.
func (a *App) ToggleThemeMode() {
	if a.cfg.ThemeOverride == "dark" {
		a.cfg.ThemeOverride = "light"
		mygo.Theme.SetSource(mygo.ThemeLight)
	} else {
		a.cfg.ThemeOverride = "dark"
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	a.SaveConfig()
}
