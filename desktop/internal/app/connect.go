package app

import (
	"strings"

	"rill-desktop/internal/shell"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func (a *App) buildConnectView(c *ui.Context, tok theme.Tokens) {
	t := c.Theme()
	topInset := shell.HeaderHeight(c)
	root := ui.Column(c).Fill().Background(tok.Paper).Padding(topInset, t.Space(6), t.Space(6), t.Space(6)).
		AlignItems(ui.Center).Justify(ui.Center)
	root.Children(func() {
		card := ui.Column(c).Width(440).MaxWidth(440).
			Background(tok.Surface).Border(1, tok.Line).Radius(16).
			Padding(t.Space(7)).Gap(t.Space(5)).
			Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.08))
		card.Children(func() {
			// Brand header
			ui.Row(c).AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
				ui.Box(c).Size(36, 36).Radius(10).Background(tok.Accent).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					components.Icon(c, lucide.Rss()).Size(20, 20).TextColor(tok.OnAccent)
				})
				ui.Column(c).Gap(2).Children(func() {
					components.Text(c, "Rill").FontSize(22).Bold().TextColor(tok.Ink)
					components.Text(c, "全平台本地单机阅读器").FontSize(12).TextColor(tok.Muted)
				})
			})

			// Local storage path card
			if strings.TrimSpace(a.DataDir) != "" {
				ui.Column(c).FillWidth().Padding(t.Space(3)).Radius(10).
					Background(tok.Paper2).Border(1, tok.Line).Gap(4).Children(func() {
					components.Text(c, "本地数据目录").FontSize(11).Bold().TextColor(tok.Ink2)
					components.Text(c, a.DataDir).FontSize(11).TextColor(tok.Muted)
				})
			}

			errMsg := strings.TrimSpace(a.LocalBootErr)
			if errMsg == "" {
				errMsg = strings.TrimSpace(a.ConnectError)
			}
			if errMsg != "" {
				ui.Box(c).FillWidth().Padding(t.Space(2.5), t.Space(3)).Radius(8).
					Background(tok.DangerSoft).Border(1, tok.Danger.Alpha(0.35)).Children(func() {
					components.Text(c, errMsg).FontSize(12).TextColor(tok.Danger)
				})
			}

			// Primary actions
			ui.Column(c).FillWidth().Gap(t.Space(2.5)).Children(func() {
				retryBtn := components.Button(c, "启动本地引擎", components.ButtonPrimary).
					FillWidth().Disabled(a.ConnectBusy)
				if retryBtn.Clicked() {
					a.EnterLocalMode()
				}

				demoBtn := components.Button(c, "体验演示数据", components.ButtonOutline).
					FillWidth().Disabled(a.ConnectBusy)
				if demoBtn.Clicked() {
					a.EnterDemoMode()
				}
			})

			if a.ConnectBusy {
				ui.Row(c).AlignItems(ui.Center).Gap(t.Space(2)).Children(func() {
					components.Spinner(c, 0)
					components.Text(c, "正在启动本地 Rill 引擎...").FontSize(12).TextColor(tok.Muted)
				})
			}
		})
	})
}
