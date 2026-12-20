package server

import (
	"testing"
	"time"

	"rill/internal/fetch"
)

// --- URL/title identity -----------------------------------------------------

func TestNormalizeArticleURLKey(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "wechat long link keeps biz/mid/idx only",
			in:   "https://mp.weixin.qq.com/s?__biz=MzAx&mid=123&idx=2&sn=abc&chksm=c1&scene=1#rd",
			want: "https://mp.weixin.qq.com/s?__biz=MzAx&mid=123&idx=2",
		},
		{
			name: "wechat long link defaults idx to 1",
			in:   "http://mp.weixin.qq.com/s?__biz=MzAx&mid=123&sn=abc",
			want: "https://mp.weixin.qq.com/s?__biz=MzAx&mid=123&idx=1",
		},
		{
			name: "wechat short link drops query and fragment",
			in:   "https://mp.weixin.qq.com/s/AbCdEf?scene=2&chksm=x#frag",
			want: "https://mp.weixin.qq.com/s/AbCdEf",
		},
		{
			name: "scheme/host/trailing slash normalized",
			in:   "HTTP://Example.COM/post/1/?utm_source=x&ref=feed&z=2&a=1#top",
			want: "https://example.com/post/1?a=1&z=2",
		},
		{
			name: "root path preserved",
			in:   "https://example.com/",
			want: "https://example.com/",
		},
		{
			name: "non-http rejected",
			in:   "javascript:alert(1)",
			want: "",
		},
		{
			name: "empty host rejected",
			in:   "https:///path",
			want: "",
		},
		{
			name: "blank rejected",
			in:   "   ",
			want: "",
		},
		{
			name: "x status ids stay distinct",
			in:   "https://x.com/u/status/2",
			want: "https://x.com/u/status/2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeArticleURLKey(tc.in); got != tc.want {
				t.Fatalf("normalizeArticleURLKey(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestNormalizeArticleTitleKey(t *testing.T) {
	if got := normalizeArticleTitleKey("  Hello   World  "); got != "helloworld" {
		t.Fatalf("title key = %q", got)
	}
	if got := normalizeArticleTitleKey("   "); got != "" {
		t.Fatalf("blank title key = %q", got)
	}
	// Punctuation/symbol decoration must not change identity.
	if got, want := normalizeArticleTitleKey("标题！！…"), normalizeArticleTitleKey("标题"); got != want {
		t.Fatalf("decorated title key = %q, want %q", got, want)
	}
	if normalizeArticleTitleKey("Hello， 世界！") != "hello世界" {
		t.Fatalf("cjk punctuation key = %q", normalizeArticleTitleKey("Hello， 世界！"))
	}
}

// --- index match semantics --------------------------------------------------

func TestExistingItemIndexMergesRotatedWeChatIdentity(t *testing.T) {
	published := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	index := newExistingItemIndex([]existingItem{{
		ID:          1,
		GUID:        "old-review",
		URL:         "https://mp.weixin.qq.com/s?__biz=MzAx&mid=9&idx=1&chksm=old",
		TitleKey:    normalizeArticleTitleKey("同一篇文章"),
		ContentHash: "hash-1",
		PublishedAt: published,
		ContentHTML: "<p>正文</p>",
	}})
	source := dbSource{Source: Source{Kind: "wechat", FeedURL: "wechat://x"}}

	// Same article, rotated reviewId + volatile og:url params (idx omitted → 1).
	matched, ok := index.match(source, fetch.FeedItem{
		GUID:        "new-review",
		URL:         "https://mp.weixin.qq.com/s?__biz=MzAx&mid=9&sn=new&chksm=new&scene=3",
		Title:       "同一篇文章",
		ContentHash: "hash-1",
	})
	if !ok || matched.GUID != "old-review" {
		t.Fatalf("rotated identity did not match stored row: ok=%v matched=%+v", ok, matched)
	}

	// Short link vs long link for the same article is not a conflict.
	matched, ok = index.match(source, fetch.FeedItem{
		GUID:        "cover-review",
		URL:         "https://mp.weixin.qq.com/s/shortToken",
		Title:       "同一篇文章",
		PublishedAt: published.Add(30 * time.Minute),
	})
	if !ok || matched.GUID != "old-review" {
		t.Fatalf("short/long cross-form did not match: ok=%v", ok)
	}

	// Two different long-link identities with the same title must NOT merge.
	if _, ok := index.match(source, fetch.FeedItem{
		GUID:        "another",
		URL:         "https://mp.weixin.qq.com/s?__biz=MzAx&mid=10&idx=1",
		Title:       "同一篇文章",
		PublishedAt: published,
	}); ok {
		t.Fatal("different __biz/mid/idx identities must not be merged")
	}

	// Two different /s/<id> short links with the same title must NOT merge.
	shortIndex := newExistingItemIndex([]existingItem{{
		GUID:        "short-1",
		URL:         "https://mp.weixin.qq.com/s/tokenOne",
		TitleKey:    normalizeArticleTitleKey("另一篇文章"),
		PublishedAt: published,
		ContentHTML: "<p>正文</p>",
	}})
	if _, ok := shortIndex.match(source, fetch.FeedItem{
		GUID:        "short-2",
		URL:         "https://mp.weixin.qq.com/s/tokenTwo",
		Title:       "另一篇文章",
		PublishedAt: published,
	}); ok {
		t.Fatal("different /s/<id> identities must not be merged")
	}
}

func TestExistingItemIndexGUIDAndURLMatch(t *testing.T) {
	index := newExistingItemIndex([]existingItem{{
		GUID: "guid-1",
		URL:  "https://example.com/a?utm_source=x",
	}})
	source := dbSource{Source: Source{Kind: "rss", FeedURL: "https://example.com/feed"}}
	matched, ok := index.match(source, fetch.FeedItem{GUID: "guid-2", URL: "https://example.com/a"})
	if !ok || matched.GUID != "guid-1" {
		t.Fatalf("normalized URL match failed: ok=%v", ok)
	}
}

func TestCanonicalizeXFeedItems(t *testing.T) {
	items := []fetch.FeedItem{
		{
			// Nitter 形态：纯数字 GUID + 实例域名 permalink（#m 后缀）。
			GUID: "2132360079894528453",
			URL:  "http://ruf.st/example_user/status/2132360079894528453#m",
		},
		{
			// FxTwitter 形态保持不变。
			GUID: "https://x.com/example_user/status/111",
			URL:  "https://x.com/example_user/status/111",
		},
	}
	canonicalizeXFeedItems(items)
	if items[0].URL != "https://x.com/example_user/status/2132360079894528453" {
		t.Fatalf("nitter url = %q, want x.com permalink", items[0].URL)
	}
	if items[0].GUID != items[0].URL {
		t.Fatalf("nitter guid = %q, want x.com permalink", items[0].GUID)
	}
	if items[1].URL != "https://x.com/example_user/status/111" || items[1].GUID != items[1].URL {
		t.Fatalf("fxtwitter item mutated: %+v", items[1])
	}
}

func TestExistingItemIndexStatusIDMatch(t *testing.T) {
	index := newExistingItemIndex([]existingItem{{
		GUID: "https://x.com/example_user/status/2132360079894528453",
		URL:  "https://x.com/example_user/status/2132360079894528453",
	}})
	source := dbSource{Source: Source{Kind: "x", FeedURL: "https://fxtwitter.com/example_user/feed.xml"}}
	// Nitter 降级条目：实例域名 URL + 纯数字 GUID。
	matched, ok := index.match(source, fetch.FeedItem{
		GUID: "2132360079894528453",
		URL:  "http://ruf.st/example_user/status/2132360079894528453#m",
	})
	if !ok || matched.GUID != "https://x.com/example_user/status/2132360079894528453" {
		t.Fatalf("status-id match failed: ok=%v matched=%+v", ok, matched)
	}
	// 非 X 源不得走推文 ID 匹配（不同文章可能恰好同 ID 形态）。
	rssSource := dbSource{Source: Source{Kind: "rss", FeedURL: "https://example.com/feed"}}
	if _, ok := index.match(rssSource, fetch.FeedItem{GUID: "2132360079894528453", URL: "http://ruf.st/example_user/status/2132360079894528453#m"}); ok {
		t.Fatal("non-X source must not match by tweet id")
	}
}
