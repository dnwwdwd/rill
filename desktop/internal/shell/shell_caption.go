package shell

import (
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

type shellCaptionWindow interface {
	Minimize()
	ToggleMaximize()
	IsMaximized() bool
	Close()
}

func (s *Shell) captionButtons(c *ui.Context) {
	w, _ := s.host.(shellCaptionWindow)
	iconSize := c.Theme().Rem(0.875)
	ui.Row(c).Key("window-controls").Shrink(0).Gap(4).AlignItems(ui.Center).Children(func() {
		minimize := iconButton(c, lucide.Minus(), "最小化窗口", iconSize).
			Padding(c.Theme().Rem(0.25), 0, 0, 0)
		if minimize.Clicked() && w != nil {
			w.Minimize()
		}
		icon, label := lucide.Square(), "最大化窗口"
		if w != nil && w.IsMaximized() {
			icon, label = lucide.Copy(), "还原窗口"
		}
		if iconButton(c, icon, label, iconSize).MaximizeButton().Clicked() && w != nil {
			w.ToggleMaximize()
		}
		closeButton := iconButton(c, lucide.X(), "关闭窗口", iconSize)
		if closeButton.Hovered() || closeButton.Pressed() {
			closeButton.TextColor(ui.RGB(255, 255, 255))
		}
		closeButton.Draw(func(p *ui.Painter, r ui.Rect) {
			if closeButton.IsDisabled() {
				return
			}
			if closeButton.Pressed() {
				p.Fill(r, ui.RGB(196, 43, 28), c.Theme().Radius)
			} else if closeButton.Hovered() {
				p.Fill(r, ui.RGB(232, 17, 35), c.Theme().Radius)
			}
		})
		if closeButton.Clicked() && w != nil {
			w.Close()
		}
	})
}

func captionWidth(c *ui.Context) float32 {
	return 3*max(32, c.Theme().Rem(2)) + 2*4
}
