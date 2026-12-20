package server

import (
	"strings"
	"testing"

	"rill/internal/fetch"
)

func TestReadableFetchErrorHTTPStatuses(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{status: 429, want: "限流"},
		{status: 403, want: "拒绝访问"},
		{status: 404, want: "404"},
	}
	for _, tc := range cases {
		got := readableFetchError(&fetch.HTTPStatusError{Status: tc.status}, "x")
		if !strings.Contains(got, tc.want) {
			t.Errorf("status %d: got %q, want it to contain %q", tc.status, got, tc.want)
		}
	}
}

func TestSourceHostLabel(t *testing.T) {
	if got := sourceHostLabel("https://fxtwitter.com/foo/feed.xml?count=20"); got != "fxtwitter.com" {
		t.Errorf("host = %q", got)
	}
	if got := sourceHostLabel("not a url"); got != "地址" {
		t.Errorf("fallback host = %q", got)
	}
}

func TestAutoXFallbackChain(t *testing.T) {
	got := (&App{}).autoXFallbackChain("https://fxtwitter.com/foo/feed.xml?count=20")
	want := []string{
		"https://ruf.st/foo/rss",
	}
	if len(got) != len(want) {
		t.Fatalf("fallback chain = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chain[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got := (&App{}).autoXFallbackChain("https://example.com/foo/feed.xml"); got != nil {
		t.Fatalf("non-X URL fallback = %q, want empty", got)
	}
	// fixupx 已从降级链移除（与 fxtwitter 同一后端，上游故障时同样 500）。
	got = (&App{}).autoXFallbackChain("https://fixupx.com/foo/feed.xml")
	want = []string{"https://ruf.st/foo/rss"}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("fixupx primary chain = %v, want %v", got, want)
	}
}

func TestAutoXFallbackChainPrefersSidecar(t *testing.T) {
	app := &App{xFeedBase: "http://fxembed:8787/"}
	got := app.autoXFallbackChain("https://fxtwitter.com/foo/feed.xml?count=100")
	want := []string{
		"http://fxembed:8787/foo/feed.xml?count=100",
		"https://ruf.st/foo/rss",
	}
	if len(got) != len(want) {
		t.Fatalf("sidecar chain = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chain[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
