package app

import (
	"fmt"

	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// OpenImagePreview displays the native full-window image lightbox at idx.
func (a *App) OpenImagePreview(images []string, idx int) {
	if len(images) == 0 {
		return
	}
	if idx < 0 || idx >= len(images) {
		idx = 0
	}
	a.PreviewImages = append([]string(nil), images...)
	a.PreviewIndex = idx
	a.PreviewZoom = 1.0
	a.ImagePreviewOpen = true
}

func (a *App) buildImagePreview(c *ui.Context, tok theme.Tokens) {
	if !a.ImagePreviewOpen || len(a.PreviewImages) == 0 {
		return
	}
	t := c.Theme()
	ui.Overlay(c, func() {
		back := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(10, 12, 11, 0.88)).Modal().Padding(t.Space(5))
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			a.ImagePreviewOpen = false
		}
		if back.OverlayShortcut(0, ui.KeyLeft) && a.PreviewIndex > 0 {
			a.PreviewIndex--
			a.PreviewZoom = 1.0
		}
		if back.OverlayShortcut(0, ui.KeyRight) && a.PreviewIndex < len(a.PreviewImages)-1 {
			a.PreviewIndex++
			a.PreviewZoom = 1.0
		}
		back.Children(func() {
			// Top close row with centered counter
			closeSize := max(32, t.Rem(2))
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(closeSize, closeSize).Shrink(0)
				ui.Spacer(c)
				components.Text(c, fmt.Sprintf("%d / %d", a.PreviewIndex+1, len(a.PreviewImages))).
					FontSize(13).Bold().TextColor(ui.Hex("#F0F3EF")).SingleLine()
				ui.Spacer(c)
				if components.IconButton(c, lucide.X(), "关闭预览 (Esc)", components.IconButtonToolbar).Clicked() {
					a.ImagePreviewOpen = false
				}
			})

			// Center image stage with prev/next arrows
			ui.Row(c).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Center).Gap(t.Space(3)).Children(func() {
				prevBtn := components.IconButton(c, lucide.ChevronLeft(), "上一张", components.IconButtonToolbar).
					Disabled(a.PreviewIndex <= 0)
				if prevBtn.Clicked() && a.PreviewIndex > 0 {
					a.PreviewIndex--
					a.PreviewZoom = 1.0
				}

				stage := ui.Box(c).Grow(1).FillHeight().AlignItems(ui.Center).Justify(ui.Center).Clip()
				stage.Clicked()
				stage.Children(func() {
					curURL := a.PreviewImages[a.PreviewIndex]
					if src := a.images.Get(curURL); src != nil {
						w := 680 * a.PreviewZoom
						h := 460 * a.PreviewZoom
						ui.Image(c, src).Width(w).Height(h).Fit(ui.Contain).Radius(8)
					} else {
						ui.Column(c).AlignItems(ui.Center).Gap(8).Children(func() {
							components.Spinner(c, 0)
							components.Text(c, "正在加载原图...").FontSize(12).TextColor(ui.Hex("#C3CBC5"))
						})
					}
				})

				nextBtn := components.IconButton(c, lucide.ChevronRight(), "下一张", components.IconButtonToolbar).
					Disabled(a.PreviewIndex >= len(a.PreviewImages)-1)
				if nextBtn.Clicked() && a.PreviewIndex < len(a.PreviewImages)-1 {
					a.PreviewIndex++
					a.PreviewZoom = 1.0
				}
			})

			// Bottom floating zoom controls
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				bar := ui.Row(c).AlignItems(ui.Center).Gap(t.Space(1.5)).
					Padding(t.Space(1.5), t.Space(3)).Radius(999).
					Background(tok.Surface).Border(1, tok.LineStrong)
				bar.Clicked()
				bar.Children(func() {
					if components.IconButton(c, lucide.ZoomOut(), "缩小", components.IconButtonPlain).Clicked() {
						a.PreviewZoom = max(0.5, a.PreviewZoom-0.25)
					}
					components.Text(c, fmt.Sprintf("%d%%", int(a.PreviewZoom*100))).FontSize(12).TextColor(tok.Ink)
					if components.IconButton(c, lucide.ZoomIn(), "放大", components.IconButtonPlain).Clicked() {
						a.PreviewZoom = min(3.0, a.PreviewZoom+0.25)
					}
					if components.IconButton(c, lucide.RotateCcw(), "重置缩放", components.IconButtonPlain).Clicked() {
						a.PreviewZoom = 1.0
					}
				})
			})
		})
	})
}
