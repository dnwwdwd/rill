package app

import (
	"fmt"
	"strconv"
	"strings"

	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/components/command"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// OpenCommandPalette opens the Cmd+K command palette and resets search query.
func (a *App) OpenCommandPalette() {
	a.CmdState.Query = ""
	a.CmdState.ActiveID = ""
	a.CmdOpen = true
}

func (a *App) buildCommandPalette(c *ui.Context, tok theme.Tokens) {
	items := a.buildCommandItems()
	ui.Box(c).Key("command-palette-host").Children(func() {
		command.CommandDialog(c, &a.CmdOpen, &a.CmdState, items, command.Options{
			SearchLabel: "搜索命令、订阅源或分组",
			Placeholder: "输入视图、订阅源名称或快捷操作...",
			EmptyText:   "未找到匹配的命令或订阅源",
			OnActivate: func(id string) {
				a.CmdOpen = false
				a.executeCommand(id)
			},
		}, components.DialogOptions{
			Label: "命令面板",
		})
	})
}

func (a *App) buildCommandItems() []command.Item {
	items := []command.Item{
		{ID: "view:inbox", Title: "切换到：全部文章", Group: "阅读视图", Icon: lucide.Inbox(), Keywords: []string{"all", "inbox", "quanbu"}},
		{ID: "view:unread", Title: "切换到：未读文章", Group: "阅读视图", Icon: lucide.BookOpen(), Keywords: []string{"unread", "weidu"}},
		{ID: "view:starred", Title: "切换到：我的收藏", Group: "阅读视图", Icon: lucide.Star(), Keywords: []string{"starred", "shoucang"}},
		{ID: "view:later", Title: "切换到：稍后阅读", Group: "阅读视图", Icon: lucide.Bookmark(), Keywords: []string{"later", "shaohoudu"}},
		{ID: "view:notes", Title: "切换到：我的笔记", Group: "阅读视图", Icon: lucide.StickyNote(), Keywords: []string{"notes", "biji"}},
		{ID: "view:read", Title: "切换到：已读历史", Group: "阅读视图", Icon: lucide.Check(), Keywords: []string{"read", "yidu"}},

		{ID: "action:refresh", Title: "立即刷新订阅源", Group: "快捷操作", Shortcut: "r", Icon: lucide.RefreshCw(), Keywords: []string{"refresh", "shuaxin"}},
		{ID: "action:mark-all-read", Title: "当前视图全部标为已读", Group: "快捷操作", Icon: lucide.CheckCheck(), Keywords: []string{"mark all read", "yidu"}},
		{ID: "action:focus", Title: "切换专注阅读模式", Group: "快捷操作", Shortcut: "f", Icon: lucide.Maximize2(), Keywords: []string{"focus", "zhuanzhu"}, Disabled: a.ActiveDetail == nil},
		{ID: "action:summary", Title: "生成当前文章 AI 摘要", Group: "快捷操作", Icon: lucide.Sparkles(), Keywords: []string{"ai", "summary", "zhaiyao"}, Disabled: a.ActiveDetail == nil},
		{ID: "action:translate", Title: "翻译当前文章", Group: "快捷操作", Icon: lucide.Languages(), Keywords: []string{"translate", "fanyi"}, Disabled: a.ActiveDetail == nil},
		{ID: "action:notes", Title: "打开/关闭阅读笔记", Group: "快捷操作", Icon: lucide.StickyNote(), Keywords: []string{"notes", "biji"}, Disabled: a.ActiveDetail == nil},
		{ID: "action:theme", Title: "切换深浅色主题", Group: "快捷操作", Icon: lucide.Moon(), Keywords: []string{"theme", "dark", "light", "zhuti"}},
		{ID: "action:add-source", Title: "添加订阅源", Group: "快捷操作", Icon: lucide.Plus(), Keywords: []string{"add", "subscribe", "rss"}},
		{ID: "action:settings", Title: "打开设置", Group: "快捷操作", Shortcut: modCompactLabel() + ",", Icon: lucide.Settings(), Keywords: []string{"settings", "shezhi"}},
	}

	if a.shell != nil {
		items = append(items, command.Item{
			ID: "action:toggle-sidebar", Title: "显示 / 隐藏左侧边栏", Group: "快捷操作", Icon: lucide.PanelLeft(), Keywords: []string{"sidebar", "cebianlan"},
		})
	}

	for _, f := range a.Folders {
		items = append(items, command.Item{
			ID:       fmt.Sprintf("folder:%d", f.ID),
			Title:    "分组：" + f.Name,
			Group:    "订阅分组",
			Icon:     lucide.Folder(),
			Keywords: []string{"folder", f.Name},
		})
	}

	for _, s := range a.Sources {
		items = append(items, command.Item{
			ID:       fmt.Sprintf("source:%d", s.ID),
			Title:    s.Name,
			Group:    "订阅源",
			Icon:     lucide.Rss(),
			Keywords: []string{s.Kind, s.FeedURL},
		})
	}
	return items
}

func (a *App) executeCommand(id string) {
	switch id {
	case "view:inbox":
		a.SetFilter(ReaderFilter{Type: FilterInbox})
	case "view:unread":
		a.SetFilter(ReaderFilter{Type: FilterUnread})
	case "view:starred":
		a.SetFilter(ReaderFilter{Type: FilterStarred})
	case "view:later":
		a.SetFilter(ReaderFilter{Type: FilterLater})
	case "view:notes":
		a.SetFilter(ReaderFilter{Type: FilterNotes})
	case "view:read":
		a.SetFilter(ReaderFilter{Type: FilterRead})
	case "action:refresh":
		a.RefreshAll()
	case "action:mark-all-read":
		a.MarkAllRead()
	case "action:focus":
		if a.ActiveDetail != nil {
			a.FocusMode = !a.FocusMode
		}
	case "action:summary":
		if a.ActiveDetail != nil {
			a.ShowSummary = !a.ShowSummary
			if a.ShowSummary {
				a.ShowNotes = false
				if !a.SummaryStreaming && (a.ActiveDetail.Summary == nil || len(a.ActiveDetail.Summary.Points) == 0) {
					a.StartSummary()
				}
			}
		}
	case "action:translate":
		a.StartTranslation(false)
	case "action:notes":
		a.ShowNotes = !a.ShowNotes
		if a.ShowNotes {
			a.ShowSummary = false
		}
	case "action:theme":
		a.ToggleThemeMode()
	case "action:add-source":
		a.OpenAddSource()
	case "action:settings":
		a.OpenSettings()
	case "action:toggle-sidebar":
		if a.shell != nil {
			a.shell.SetLeftExpanded(!a.shell.LeftExpanded())
		}
	default:
		if raw, ok := strings.CutPrefix(id, "folder:"); ok {
			if fid, err := strconv.ParseInt(raw, 10, 64); err == nil {
				a.SetFilter(ReaderFilter{Type: FilterFolder, ID: fid})
			}
		} else if raw, ok := strings.CutPrefix(id, "source:"); ok {
			if sid, err := strconv.ParseInt(raw, 10, 64); err == nil {
				a.SetFilter(ReaderFilter{Type: FilterSource, ID: sid})
			}
		}
	}
}
