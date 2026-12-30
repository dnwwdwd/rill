//go:build live

package server

import (
	"strings"
	"testing"

	"rill/internal/fetch"
)

// Run with:
//
//	go test -tags live ./internal/server -run TestLiveNitterFallbackFetch -v
//
// REQ-055：用真实 ruf.st（Nitter）响应走 Rill 的 FetchFeed 解析与
// canonicalizeXFeedItems 归一化，验证降级末级端到端可解析、条目身份
// 全部落到 x.com。结果记录在 docs/RSS-SOURCES.md §3.2.2。
func TestLiveNitterFallbackFetch(t *testing.T) {
	app := &App{fetcher: fetch.NewClient("Rill/0.1 (live verification)")}
	// 与 autoXFallbackChain 生成的末级候选完全同形：主源
	// fxtwitter.com/NASA/feed.xml?count=20 的第三降级候选。
	target := "https://ruf.st/NASA/rss"
	chain := app.autoXFallbackChain("https://fxtwitter.com/NASA/feed.xml?count=20")
	found := false
	for _, candidate := range chain {
		if candidate == target {
			found = true
		}
	}
	if !found {
		t.Fatalf("ruf.st not in fallback chain: %v", chain)
	}

	result, err := fetchFeedForURL(t.Context(), app.fetcher, target, fetch.FetchState{}, "")
	if err != nil {
		if transientNetworkError(err) {
			t.Skipf("transient network error, retry later: %v", err)
		}
		t.Fatalf("FetchFeed %s: %v", target, err)
	}
	if result.NotModified || len(result.Items) == 0 {
		t.Fatalf("items = %d, want > 0", len(result.Items))
	}
	t.Logf("items = %d, feed title = %q", len(result.Items), result.Title)

	canonicalizeXFeedItems(result.Items)
	for index, item := range result.Items {
		if strings.Contains(strings.ToLower(item.URL), "ruf.st") {
			t.Fatalf("item[%d] url still on ruf.st: %s", index, item.URL)
		}
		if sid := xStatusIDFromIdentity(item.GUID); sid == "" {
			t.Fatalf("item[%d] guid has no tweet id after canonicalize: %q", index, item.GUID)
		}
	}
	first := result.Items[0]
	t.Logf("item[0]: guid=%s url=%s title=%q", first.GUID, first.URL, first.Title)
}
