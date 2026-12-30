package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// 2026-12-30 实测：ruf.st 对不含 "rss" 的 UA（curl/浏览器/Rill/<version>）返回
// 403「you're probably a bot…weird user-agent」，带 rss 关键字的阅读器 UA 返回 200。
// Nitter 请求必须附带 RSS 阅读器标识，其他 host 保持原 UA。
func TestNitterFeedClientUsesRSSReaderUserAgent(t *testing.T) {
	client := fetch.NewClient("Rill/0.1.27")
	nitter := feedClientForURL(client, "https://ruf.st/foo/rss")
	if nitter == client {
		t.Fatal("Nitter request should use a copied client")
	}
	if !strings.Contains(strings.ToLower(nitter.UserAgent), "rss reader") {
		t.Fatalf("Nitter UA = %q, want RSS Reader suffix", nitter.UserAgent)
	}
	if client.UserAgent != "Rill/0.1.27" {
		t.Fatalf("original client mutated: %q", client.UserAgent)
	}
	if got := feedClientForURL(client, "https://fxtwitter.com/foo/feed.xml"); got != client {
		t.Fatalf("non-Nitter URL must keep client, got UA %q", got.UserAgent)
	}
	preset := fetch.NewClient("Rill/0.1.27 (RSS Reader)")
	if got := feedClientForURL(preset, "https://ruf.st/foo/rss").UserAgent; got != "Rill/0.1.27 (RSS Reader)" {
		t.Fatalf("existing RSS UA should not be suffixed twice: %q", got)
	}
	empty := fetch.NewClient("")
	empty.UserAgent = ""
	if got := feedClientForURL(empty, "https://nitter.example/foo/rss").UserAgent; !strings.Contains(strings.ToLower(got), "rss") {
		t.Fatalf("empty UA fallback = %q", got)
	}
}

type nitterRewriteTransport struct {
	host string
	ua   string
}

func (t *nitterRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.ua = req.Header.Get("User-Agent")
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = t.host
	return http.DefaultTransport.RoundTrip(clone)
}

func TestFetchFeedForNitterSendsRSSUserAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/foo/rss" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Example</title><link>https://x.com/foo</link><item><title>Post</title><link>https://x.com/foo/status/1</link><guid>1</guid></item></channel></rss>`))
	}))
	defer server.Close()
	parsed, _ := url.Parse(server.URL)
	transport := &nitterRewriteTransport{host: parsed.Host}
	client := fetch.NewClient("Rill/0.1.27")
	client.HTTP.Transport = transport
	result, err := fetchFeedForURL(context.Background(), client, "https://ruf.st/foo/rss", fetch.FetchState{}, "")
	if err != nil {
		t.Fatalf("fetchFeedForURL: %v", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(result.Items))
	}
	if !strings.Contains(strings.ToLower(transport.ua), "rss reader") {
		t.Fatalf("sent UA = %q, want RSS Reader", transport.ua)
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
