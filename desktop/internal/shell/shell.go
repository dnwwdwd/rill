package shell

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

// ShellOptions describes a window and its default sidebar-and-content page.
type ShellOptions struct {
	Title     string
	Hidden    bool
	Width     int
	Height    int
	MinWidth  int
	MinHeight int
	StateKey  string

	Left, Content func(*ui.Context)
	ContentTitle  func(*ui.Context)
	LeftHeader    func(*ui.Context)

	// LeftToggleTrailing moves the sidebar toggle to the trailing edge of the
	// expanded sidebar's header when it fits.
	LeftToggleTrailing bool
	// LeftToggleBeforeHeader, when used with LeftToggleTrailing, places the
	// sidebar toggle immediately to the left of LeftHeader on the trailing edge.
	LeftToggleBeforeHeader bool

	LeftToolbar  func(*ui.Context)
	LeftWidth    int
	LeftMinWidth int
	LeftMaxWidth int
	LeftCollapsed bool

	Right                        func(*ui.Context)
	RightHeader                  func(*ui.Context)
	RightWidth                   int
	RightMinWidth, RightMaxWidth int
	RightCollapsed               bool

	Toasts components.ToastOptions
	Theme  func(*ui.Context) *ui.Theme
}

// Shell owns window presentation, sidebar state and the active page.
type Shell struct {
	window     *mygo.Window
	host       shellWindow
	options    ShellOptions
	page       func(*ui.Context)
	leftOpen   bool
	leftWidth  float32
	rightOpen  bool
	rightWidth float32
}

type shellWindow interface {
	Invalidate()
}

// NewShell creates a native window and installs the page container.
func NewShell(options ShellOptions) *Shell {
	s := newShell(options)
	s.window = mygo.NewWindow(s.nativeOptions())
	s.host = s.window
	if runtime.GOOS == "windows" {
		s.window.OnMaximize(s.refresh)
		s.window.OnUnmaximize(s.refresh)
	}
	return s
}

const (
	defaultWindowWidth  = 820
	defaultWindowHeight = 740
)

func newShell(options ShellOptions) *Shell {
	if options.Width <= 0 {
		options.Width = defaultWindowWidth
	}
	if options.Height <= 0 {
		options.Height = defaultWindowHeight
	}
	if options.MinWidth <= 0 {
		options.MinWidth = defaultWindowWidth
	}
	if options.MinHeight <= 0 {
		options.MinHeight = defaultWindowHeight
	}
	options.Width = max(options.Width, options.MinWidth)
	options.Height = max(options.Height, options.MinHeight)
	if options.LeftWidth <= 0 {
		options.LeftWidth = 220
	}
	if options.LeftMinWidth <= 0 {
		options.LeftMinWidth = 120
	}
	options.LeftWidth = max(options.LeftWidth, options.LeftMinWidth)
	if options.LeftMaxWidth > 0 {
		options.LeftMaxWidth = max(options.LeftMaxWidth, options.LeftMinWidth)
		options.LeftWidth = min(options.LeftWidth, options.LeftMaxWidth)
	}
	if options.RightWidth <= 0 {
		options.RightWidth = 320
	}
	if options.RightMinWidth <= 0 {
		options.RightMinWidth = 200
	}
	options.RightWidth = max(options.RightWidth, options.RightMinWidth)
	if options.RightMaxWidth > 0 {
		options.RightMaxWidth = max(options.RightMaxWidth, options.RightMinWidth)
		options.RightWidth = min(options.RightWidth, options.RightMaxWidth)
	}
	return &Shell{
		options: options, leftOpen: !options.LeftCollapsed, leftWidth: float32(options.LeftWidth),
		rightOpen: !options.RightCollapsed, rightWidth: float32(options.RightWidth),
	}
}

func (s *Shell) nativeOptions() mygo.WindowOptions {
	o := s.options
	return mygo.WindowOptions{
		Hidden: o.Hidden, Title: o.Title, Width: o.Width, Height: o.Height,
		MinWidth: o.MinWidth, MinHeight: o.MinHeight, StateKey: o.StateKey,
		TitleBarStyle:        mygo.TitleBarHidden,
		HideWindowButtons:    runtime.GOOS == "windows",
		TrafficLightPosition: &mygo.Point{X: 16, Y: 16},
		Transparent:          runtime.GOOS == "darwin",
		Vibrancy:             shellVibrancy(),
		Content:              ui.View(s.view),
	}
}

func shellVibrancy() mygo.Vibrancy {
	switch runtime.GOOS {
	case "darwin":
		return mygo.VibrancySidebar
	case "windows":
		return mygo.VibrancyMica
	default:
		return mygo.VibrancyNone
	}
}

func (s *Shell) Window() *mygo.Window { return s.window }

func (s *Shell) SetPage(page func(*ui.Context)) {
	s.page = page
	s.refresh()
}

func (s *Shell) LeftWidth() float32 { return s.leftWidth }

func (s *Shell) SetLeftWidth(width float32) {
	if math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
		return
	}
	s.leftWidth = max(float32(s.options.LeftMinWidth), width)
	if s.options.LeftMaxWidth > 0 {
		s.leftWidth = min(s.leftWidth, float32(s.options.LeftMaxWidth))
	}
	s.refresh()
}

func (s *Shell) LeftExpanded() bool { return s.leftOpen }

func (s *Shell) SetLeftExpanded(open bool) {
	s.leftOpen = open
	s.refresh()
}

func (s *Shell) RightWidth() float32 { return s.rightWidth }

func (s *Shell) SetRightWidth(width float32) {
	if math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
		return
	}
	s.rightWidth = max(float32(s.options.RightMinWidth), width)
	if s.options.RightMaxWidth > 0 {
		s.rightWidth = min(s.rightWidth, float32(s.options.RightMaxWidth))
	}
	s.refresh()
}

func (s *Shell) RightExpanded() bool { return s.rightOpen && s.options.Right != nil }

func (s *Shell) SetRightExpanded(open bool) {
	s.rightOpen = open
	s.refresh()
}

func (s *Shell) refresh() {
	if s.host != nil {
		s.host.Invalidate()
	}
}

// HeaderHeight returns the floating Shell header's height in DIPs for this frame.
func HeaderHeight(c *ui.Context) float32 {
	return max(48, c.TitleBar().Height, c.Theme().Rem(3))
}

const sidebarDuration = 220 * time.Millisecond

func openFraction(open bool) float32 {
	if open {
		return 1
	}
	return 0
}

func (s *Shell) view(c *ui.Context) {
	if s.options.Theme != nil {
		c.SetTheme(s.options.Theme(c))
	}
	components.WithDialogWindowDrag(c, HeaderHeight(c), func() { s.build(c) })
	toasts := s.options.Toasts
	if toasts.Placement.Top() {
		toasts.Inset += HeaderHeight(c)
	}
	components.Toasts(c, toasts)
}

func (s *Shell) SetToasts(options components.ToastOptions) {
	s.options.Toasts = options
	s.refresh()
}

func (s *Shell) build(c *ui.Context) {
	vibrant := c.Vibrancy()
	if vibrant {
		c.Root().Background(ui.Transparent)
	}
	background := c.Theme().Background.Alpha(1)
	root := ui.Column(c).Fill().Clip()
	if !vibrant {
		root.Background(background)
	}
	page := s.page
	leftTarget := openFraction(s.leftOpen)
	leftProgress := root.Animate("left", leftTarget, sidebarDuration)
	if c.Preferences().ReduceMotion {
		leftProgress = leftTarget
	}
	bar := c.TitleBar()
	headerHeight := HeaderHeight(c)
	width, _ := c.Size()
	maxLeftWidth := max(float32(0), width-3)
	if s.options.LeftMaxWidth > 0 {
		maxLeftWidth = min(maxLeftWidth, float32(s.options.LeftMaxWidth))
	}
	leftWidth := min(s.leftWidth, maxLeftWidth)
	hasRight := s.options.Right != nil
	rightTarget := openFraction(s.rightOpen && hasRight)
	rightProgress := root.Animate("right", rightTarget, sidebarDuration)
	if c.Preferences().ReduceMotion {
		rightProgress = rightTarget
	}
	maxRightWidth := max(float32(0), width-leftWidth*leftProgress-3)
	if s.options.RightMaxWidth > 0 {
		maxRightWidth = min(maxRightWidth, float32(s.options.RightMaxWidth))
	}
	rightWidth := min(s.rightWidth, maxRightWidth)
	rightShown := rightWidth * rightProgress
	if page != nil {
		rightShown = 0
	}
	rightReady := page == nil && s.rightOpen && hasRight && rightProgress == 1
	root.Children(func() {
		ui.Column(c).Key(page != nil).Fill().Clip().Children(func() {
			if page != nil {
				ui.Column(c).Fill().Background(background).Children(func() { page(c) })
				return
			}
			ui.Row(c).Fill().Children(func() {
				if leftProgress > 0 {
					sidebar := ui.Column(c).Key("left").Width(leftWidth * leftProgress).Shrink(0).FillHeight().Clip()
					if !vibrant {
						sidebar.Background(c.Theme().Surface.Alpha(1))
					}
					sidebar.Children(func() {
						ui.Column(c).Width(leftWidth).Shrink(0).FillHeight().
							Disabled(!s.leftOpen).Children(func() {
							ui.Column(c).FillWidth().Grow(1).MinHeight(0).Clip().Children(func() {
								if s.options.Left != nil {
									s.options.Left(c)
								}
							})
							if s.options.LeftToolbar != nil {
								ui.Toolbar(c, func() { s.options.LeftToolbar(c) }).
									FillWidth().Shrink(0).Padding(8)
							}
						})
					})
				}
				ui.Column(c).Key("content").Grow(1).MinWidth(0).FillHeight().Background(background).Clip().Children(func() {
					ui.Column(c).Fill().Children(func() {
						if s.options.Content != nil {
							s.options.Content(c)
						}
					})
					if leftProgress > 0 {
						shellSeparator(c)
					}
					if rightProgress > 0 {
						ui.Box(c).Key("right-separator").Absolute().Right(0).Top(0).Bottom(0).Width(1).Background(c.Theme().Border)
					}
				})
				if rightProgress > 0 {
					right := ui.Column(c).Key("right").Width(rightWidth * rightProgress).Shrink(0).FillHeight().Clip()
					if !vibrant {
						right.Background(c.Theme().Surface.Alpha(1))
					}
					right.Children(func() {
						ui.Column(c).Width(rightWidth).Shrink(0).FillHeight().
							Disabled(!s.rightOpen).Children(func() { s.options.Right(c) })
					})
				}
			})
		})
		leftInset := max(8, bar.Left)
		if runtime.GOOS == "darwin" && bar.Left > 0 {
			leftInset += 16
		}
		rightInset := max(8, bar.Right)
		captions := runtime.GOOS == "windows"
		if captions {
			rightInset += captionWidth(c)
		}
		mainInset := rightInset
		if rightShown > 0 {
			mainInset = max(8, rightInset-rightShown)
		}
		toggleInRight := page == nil && hasRight && s.rightOpen
		toggleRight := func() {
			if IconButton(c, lucide.PanelRight(), "切换右侧边栏").Clicked() {
				s.SetRightExpanded(!s.rightOpen)
			}
		}
		ui.Row(c).Key("header").Absolute().Top(0).Left(0).Right(rightShown).Height(headerHeight).
			AlignItems(ui.Center).Padding(6, mainInset, 6, leftInset).
			DragWindow().Children(func() {
			if page == nil {
				toggleLeft := func() {
					if IconButton(c, lucide.PanelLeft(), "切换侧边栏").Clicked() {
						s.SetLeftExpanded(!s.leftOpen)
					}
				}
				toggleSize := max(32, c.Theme().Rem(2))
				leftRoom := leftWidth - 8 - leftInset
				var titleInset float32
				if s.options.LeftToggleTrailing && s.leftOpen && leftProgress == 1 && leftRoom >= toggleSize {
					ui.Row(c).Key("left-header").Width(leftRoom).Shrink(0).FillHeight().
						AlignItems(ui.Center).Clip().Children(func() {
						if s.options.LeftToggleBeforeHeader {
							ui.Row(c).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(2).Clip().Children(func() {
								ui.Spacer(c)
								toggleLeft()
								if s.options.LeftHeader != nil {
									s.options.LeftHeader(c)
								}
							})
						} else {
							ui.Row(c).Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().Children(func() {
								ui.Spacer(c)
								if s.options.LeftHeader != nil {
									s.options.LeftHeader(c)
								}
							})
							toggleLeft()
						}
					})
					titleInset = 24
				} else {
					toggleLeft()
					titleInset = max(8, leftWidth*leftProgress+16-leftInset-toggleSize)
					if s.options.LeftHeader != nil && s.leftOpen && leftProgress == 1 && titleInset > 24 {
						ui.Row(c).Key("left-header").Width(titleInset - 24).Shrink(0).FillHeight().
							AlignItems(ui.Center).Clip().Children(func() {
							ui.Spacer(c)
							s.options.LeftHeader(c)
						})
						titleInset = 24
					}
				}
				ui.Row(c).Grow(1).MinWidth(0).FillHeight().Clip().Padding(0, 8, 0, titleInset).Children(func() {
					if s.options.ContentTitle != nil {
						s.options.ContentTitle(c)
					}
				})
				if hasRight && !toggleInRight {
					toggleRight()
				}
			}
		})
		if rightShown > 0 {
			ui.Box(c).Key("right-header").Absolute().Top(0).Right(0).Width(rightShown).Height(headerHeight).
				Clip().DragWindow().Children(func() {
				ui.Row(c).Absolute().Top(0).Right(0).Width(rightWidth).Height(headerHeight).
					AlignItems(ui.Center).Gap(4).Padding(6, rightInset, 6, 8).Children(func() {
					if rightReady && s.options.RightHeader != nil {
						ui.Row(c).Key("right-header-content").Grow(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Clip().
							Children(func() { s.options.RightHeader(c) })
					} else {
						ui.Spacer(c)
					}
					if toggleInRight {
						toggleRight()
					}
				})
			})
		}
		if captions {
			ui.Row(c).Key("window-controls-layer").Absolute().Top(0).Right(0).Height(headerHeight).
				AlignItems(ui.Center).Padding(6, max(8, bar.Right), 6, 0).Children(func() { s.captionButtons(c) })
		}
		if page == nil && s.leftOpen && leftProgress == 1 {
			s.resizeHandle(c, leftWidth, maxLeftWidth)
		}
		if rightReady {
			s.rightResizeHandle(c, width, rightWidth, maxRightWidth)
		}
	})
}
