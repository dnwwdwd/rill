package shell

import (
	"github.com/egoist/mygo/ui"
)

func (s *Shell) resizeHandle(c *ui.Context, width, maxWidth float32) {
	handle := ui.Box(c).Key("left-resize").Absolute().Left(width - 3).Top(0).Bottom(0).Width(6).
		Cursor(ui.CursorResizeEW).Focusable().Role(ui.RoleSplitter).Label("调整侧边栏宽度")
	next := width
	if dx, _, held := handle.Dragged(); held {
		handle.Focus()
		next += dx
	}
	if handle.Shortcut(0, ui.KeyLeft) {
		next -= 10
	}
	if handle.Shortcut(0, ui.KeyRight) {
		next += 10
	}
	if handle.DoubleClicked() {
		s.leftWidth = float32(s.options.LeftWidth)
		c.Invalidate()
	} else if next != width {
		s.leftWidth = max(float32(s.options.LeftMinWidth), min(next, maxWidth))
		c.Invalidate()
	}
	handle.FocusRing(handle.FocusVisible())
}

func (s *Shell) rightResizeHandle(c *ui.Context, windowWidth, width, maxWidth float32) {
	handle := ui.Box(c).Key("right-resize").Absolute().Left(windowWidth - width - 3).Top(0).Bottom(0).Width(6).
		Cursor(ui.CursorResizeEW).Focusable().Role(ui.RoleSplitter).Label("调整右侧边栏宽度")
	next := width
	if dx, _, held := handle.Dragged(); held {
		handle.Focus()
		next -= dx
	}
	if handle.Shortcut(0, ui.KeyLeft) {
		next += 10
	}
	if handle.Shortcut(0, ui.KeyRight) {
		next -= 10
	}
	if handle.DoubleClicked() {
		s.rightWidth = float32(s.options.RightWidth)
		c.Invalidate()
	} else if next != width {
		s.rightWidth = max(float32(s.options.RightMinWidth), min(next, maxWidth))
		c.Invalidate()
	}
	handle.FocusRing(handle.FocusVisible())
}

func shellSeparator(c *ui.Context) {
	ui.Box(c).Key("separator").Absolute().Left(0).Top(0).Bottom(0).Width(1).Background(c.Theme().Border)
}
