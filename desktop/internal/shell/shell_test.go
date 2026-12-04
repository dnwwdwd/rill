package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/icons/lucide"
)

func TestLeftToggleBeforeHeader(t *testing.T) {
	s := newShell(ShellOptions{
		LeftWidth:              240,
		LeftToggleTrailing:     true,
		LeftToggleBeforeHeader: true,
		LeftHeader: func(c *ui.Context) {
			components.IconButton(c, lucide.RefreshCw(), "刷新订阅源", components.IconButtonPlain)
		},
		ContentTitle: func(c *ui.Context) {
			ui.Text(c, "全部文章")
		},
	})
	tt := ui.NewTester(s.view, 980, 820)
	tt.SetTitleBar(ui.TitleBar{Height: 48, Left: 80})
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})

	toggle, ok := tt.Find("切换侧边栏")
	if !ok {
		t.Fatal("missing sidebar toggle")
	}
	refresh, ok := tt.Find("刷新订阅源")
	if !ok {
		t.Fatal("missing refresh button")
	}
	if toggle.X+toggle.W > refresh.X || refresh.X-(toggle.X+toggle.W) > 6 {
		t.Fatalf("expected toggle immediately left of refresh button: toggle=%+v refresh=%+v", toggle, refresh)
	}
	if refresh.X+refresh.W != 232 {
		t.Fatalf("expected refresh button at sidebar trailing edge (232), got %+v", refresh)
	}

	if err := tt.Click("切换侧边栏"); err != nil {
		t.Fatalf("click toggle: %v", err)
	}
	tt.Frame()
	if s.LeftExpanded() {
		t.Fatal("expected sidebar collapsed after clicking toggle")
	}
	if _, ok := tt.Find("刷新订阅源"); ok {
		t.Fatal("expected refresh button hidden when collapsed")
	}
	collapsedToggle, ok := tt.Find("切换侧边栏")
	if !ok || collapsedToggle.X > 120 {
		t.Fatalf("expected toggle moved back to leading edge when collapsed, got %+v", collapsedToggle)
	}
}
