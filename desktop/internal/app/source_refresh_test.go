package app

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"rill-desktop/internal/api"

	"github.com/egoist/mygo/ui"
)

func TestRefreshControlLayoutBounds(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	check := func(name string) {
		t.Helper()
		labelRect, ok := tester.Find("刷新间隔")
		if !ok {
			t.Fatalf("%s: expected refresh interval label", name)
		}
		triggerRect, ok := tester.Find("选择刷新间隔")
		if !ok {
			t.Fatalf("%s: expected refresh interval trigger", name)
		}
		if triggerRect.W <= 0 || triggerRect.H <= 0 {
			t.Fatalf("%s: expected non-zero trigger bounds, got %+v", name, triggerRect)
		}
		// The trigger sits to the right of the label on the same row.
		if triggerRect.X <= labelRect.X {
			t.Fatalf("%s: expected trigger right of label, label=%+v trigger=%+v", name, labelRect, triggerRect)
		}
		// Both stay inside the 1280x820 test viewport.
		for _, r := range []struct {
			what string
			rect ui.Rect
		}{{"label", labelRect}, {"trigger", triggerRect}} {
			if r.rect.X < 0 || r.rect.X+r.rect.W > 1280 || r.rect.Y < 0 || r.rect.Y+r.rect.H > 820 {
				t.Fatalf("%s: %s overflows viewport: %+v", name, r.what, r.rect)
			}
		}
	}

	a.OpenAddSource()
	h.frame()
	check("add-source")

	a.AddSourceOpen = false
	a.OpenEditSource(api.Source{ID: 2, Kind: "rss", Name: "少数派", FeedURL: "https://sspai.com/feed", Enabled: true, RefreshSeconds: 3600})
	h.frame()
	check("edit-source")
}

func TestRefreshIntervalHelpers(t *testing.T) {
	cases := []struct {
		raw  string
		want int
		ok   bool
	}{
		{"", defaultRefreshSeconds, true},
		{"  ", defaultRefreshSeconds, true},
		{"60", 60, true},
		{"900", 900, true},
		{"604800", 604800, true},
		{"59", 0, false},
		{"0", 0, false},
		{"-60", 0, false},
		{"604801", 0, false},
		{"abc", 0, false},
		{"1.5", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseRefreshSeconds(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("parseRefreshSeconds(%q) = (%d,%v), want (%d,%v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}

	if got := formatRefreshInterval(900); got != "15 分钟" {
		t.Fatalf("formatRefreshInterval(900) = %q", got)
	}
	if got := formatRefreshInterval(3600); got != "1 小时" {
		t.Fatalf("formatRefreshInterval(3600) = %q", got)
	}
	if got := formatRefreshInterval(5400); got != "1.5 小时" {
		t.Fatalf("formatRefreshInterval(5400) = %q", got)
	}
	if got := normalizeRefreshSeconds(30); got != defaultRefreshSeconds {
		t.Fatalf("normalizeRefreshSeconds(30) = %d, want default", got)
	}

	// Preset options cover the common cycles and flag a preserved custom value.
	opts := refreshSelectOptions("5400")
	if len(opts) != len(refreshIntervalChoices)+1 {
		t.Fatalf("expected %d options with custom value, got %d", len(refreshIntervalChoices)+1, len(opts))
	}
	hasCustom, hasDefault := false, false
	for _, opt := range opts {
		if opt.Value == "5400" {
			hasCustom = strings.Contains(opt.Label, "自定义")
		}
		if opt.Value == strconv.Itoa(defaultRefreshSeconds) {
			hasDefault = true
		}
	}
	if !hasCustom {
		t.Fatalf("expected custom 5400 option, got %+v", opts)
	}
	if !hasDefault {
		t.Fatalf("expected default 1800 option, got %+v", opts)
	}
	for i := 1; i < len(opts); i++ {
		prev, _ := strconv.Atoi(opts[i-1].Value)
		next, _ := strconv.Atoi(opts[i].Value)
		if prev >= next {
			t.Fatalf("expected sorted options, got %+v", opts)
		}
	}

	// A preset value must not be duplicated as a custom option.
	if opts := refreshSelectOptions("3600"); len(opts) != len(refreshIntervalChoices) {
		t.Fatalf("expected no duplicate option for preset 3600, got %d", len(opts))
	}
}

func TestAddSourceDialogRefreshInterval(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	a.OpenAddSource()
	h.frame()
	if !a.AddSourceOpen {
		t.Fatal("expected add source dialog open")
	}
	if a.AddSourceRefresh != "1800" {
		t.Fatalf("expected default AddSourceRefresh 1800, got %q", a.AddSourceRefresh)
	}
	if !tester.HasText("刷新间隔") || !tester.HasText("30 分钟") {
		t.Fatalf("expected refresh interval control, got texts: %v", tester.Texts())
	}

	// Pick 1 hour through the native selector.
	if err := tester.Click("选择刷新间隔"); err != nil {
		t.Fatalf("open refresh menu: %v", err)
	}
	if len(tester.Menu()) == 0 {
		t.Fatal("expected refresh interval menu, got none")
	}
	if err := tester.ChooseMenuItem("1 小时"); err != nil {
		t.Fatalf("choose 1 hour: %v", err)
	}
	h.frame()
	if a.AddSourceRefresh != "3600" {
		t.Fatalf("expected AddSourceRefresh=3600 after choosing 1 hour, got %q", a.AddSourceRefresh)
	}

	// Resolve a candidate and subscribe: the chosen interval must be persisted.
	a.AddSourceURL = "https://example.com/feed.xml"
	a.resolveAddSourceURL()
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceBusy && len(a.AddSourceCandidates) > 0
	})
	h.frame()
	prev := len(a.Sources)
	if err := tester.Click("订阅"); err != nil {
		t.Fatalf("click subscribe: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceOpen && len(a.Sources) == prev+1
	})
	var created *api.Source
	for i := range a.Sources {
		if a.Sources[i].FeedURL == "https://example.com/feed.xml" {
			created = &a.Sources[i]
		}
	}
	if created == nil {
		t.Fatalf("expected created source in %+v", a.Sources)
	}
	if created.RefreshSeconds != 3600 {
		t.Fatalf("expected created source refresh_seconds=3600, got %d", created.RefreshSeconds)
	}
}

func TestSubscribeResolvedRejectsInvalidRefresh(t *testing.T) {
	h := newTestApp(t, true)
	a := h.app

	a.OpenAddSource()
	a.AddSourceRefresh = "30"
	a.AddSourceCandidates = []api.ResolveCandidate{{Platform: "rss", Kind: "rss", Name: "demo", FeedURL: "https://example.com/bad.xml"}}
	prev := len(a.Sources)
	a.subscribeResolved(a.AddSourceCandidates[0])
	h.frame()
	if a.AddSourceError == "" {
		t.Fatal("expected validation error for 30s refresh interval")
	}
	if len(a.Sources) != prev {
		t.Fatalf("expected no source created on invalid interval, got %d -> %d", prev, len(a.Sources))
	}

	// Empty input falls back to the default 1800 seconds.
	a.AddSourceError = ""
	a.AddSourceRefresh = ""
	a.subscribeResolved(a.AddSourceCandidates[0])
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceOpen && len(a.Sources) == prev+1
	})
	for _, src := range a.Sources {
		if src.FeedURL == "https://example.com/bad.xml" && src.RefreshSeconds != defaultRefreshSeconds {
			t.Fatalf("expected default refresh 1800, got %d", src.RefreshSeconds)
		}
	}
}

func TestBatchSubscribeCreatorsUsesRefreshInterval(t *testing.T) {
	h := newTestApp(t, true)
	a := h.app

	a.OpenAddSource()
	a.AddSourceRefresh = "21600"
	a.AddSourceCreators = []api.CreatorSearchCandidate{
		{Platform: "apple", Kind: "rss", Name: "示例播客", FeedURL: "https://example.com/podcast.xml"},
		{Platform: "bestblogs", Kind: "wechat", Name: "示例精选", FeedURL: "weread://mp/demo"},
	}
	a.AddSourcePicked = map[string]bool{"https://example.com/podcast.xml": true}
	prev := len(a.Sources)
	a.batchSubscribeCreators()
	h.waitUntil(2*time.Second, func() bool {
		return !a.AddSourceOpen && len(a.Sources) == prev+1
	})
	for _, src := range a.Sources {
		if src.FeedURL == "https://example.com/podcast.xml" {
			if src.RefreshSeconds != 21600 {
				t.Fatalf("expected batch refresh 21600, got %d", src.RefreshSeconds)
			}
			return
		}
	}
	t.Fatalf("expected batch-created source in %+v", a.Sources)
}

func TestEditSourceDialogRefreshInterval(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	var target api.Source
	for _, src := range a.Sources {
		if src.ID == 2 {
			target = src
		}
	}
	if target.ID == 0 {
		t.Fatal("expected demo source id 2")
	}
	// Demo source 2 refreshes hourly.
	a.OpenEditSource(target)
	h.frame()
	if !a.EditSourceOpen {
		t.Fatal("expected edit source dialog open")
	}
	if a.EditSourceRefresh != "3600" {
		t.Fatalf("expected EditSourceRefresh=3600 from source, got %q", a.EditSourceRefresh)
	}
	if !tester.HasText("刷新间隔") || !tester.HasText("1 小时") {
		t.Fatalf("expected refresh interval control preloaded with 1 小时, got texts: %v", tester.Texts())
	}

	if err := tester.Click("选择刷新间隔"); err != nil {
		t.Fatalf("open edit refresh menu: %v", err)
	}
	if err := tester.ChooseMenuItem("2 小时"); err != nil {
		t.Fatalf("choose 2 hours: %v", err)
	}
	h.frame()
	if a.EditSourceRefresh != "7200" {
		t.Fatalf("expected draft 7200, got %q", a.EditSourceRefresh)
	}

	if err := tester.Click("保存"); err != nil {
		t.Fatalf("save edited source: %v", err)
	}
	h.waitUntil(2*time.Second, func() bool { return !a.EditSourceOpen })
	sources, err := a.client.GetSources(context.Background())
	if err != nil {
		t.Fatalf("GetSources: %v", err)
	}
	for _, src := range sources {
		if src.ID == target.ID {
			if src.RefreshSeconds != 7200 {
				t.Fatalf("expected persisted refresh 7200, got %d", src.RefreshSeconds)
			}
			return
		}
	}
	t.Fatalf("expected source %d in %+v", target.ID, sources)
}

func TestEditSourceDialogKeepsCustomRefresh(t *testing.T) {
	h := newTestApp(t, true)
	a, tester := h.app, h.tester

	src := api.Source{ID: 42, Kind: "rss", Name: "自定义周期", FeedURL: "https://example.com/custom.xml", Enabled: true, RefreshSeconds: 5400}
	a.OpenEditSource(src)
	h.frame()
	if a.EditSourceRefresh != "5400" {
		t.Fatalf("expected custom value preserved, got %q", a.EditSourceRefresh)
	}
	if err := tester.Click("选择刷新间隔"); err != nil {
		t.Fatalf("open custom refresh menu: %v", err)
	}
	found := false
	for _, label := range tester.Menu() {
		if strings.Contains(label, "1.5 小时") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected custom interval option in menu, got %v", tester.Menu())
	}
	tester.CloseMenu()
	h.frame()
	if a.EditSourceRefresh != "5400" {
		t.Fatalf("expected custom value untouched, got %q", a.EditSourceRefresh)
	}

	// Saving an invalid manual value keeps the dialog open and surfaces a toast.
	a.EditSourceRefresh = "30"
	a.saveEditedSource()
	h.frame()
	if !a.EditSourceOpen {
		t.Fatal("expected edit dialog to stay open on invalid refresh")
	}
}
