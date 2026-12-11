package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rill/internal/fetch"
)

func nowUTC() time.Time { return time.Now().UTC().Truncate(time.Second) }

func fetchLikeItem(rawURL, title, hash string) fetch.FeedItem {
	return fetch.FeedItem{GUID: rawURL, URL: rawURL, Title: title, ContentHash: hash}
}

func fetchItemWithTime(rawURL, title, hash string, published time.Time) fetch.FeedItem {
	return fetch.FeedItem{GUID: rawURL, URL: rawURL, Title: title, ContentHash: hash, PublishedAt: published}
}

func fetchResultOf(item fetch.FeedItem) fetch.FeedResult {
	return fetch.FeedResult{HTTPStatus: http.StatusOK, Items: []fetch.FeedItem{item}}
}

// rotatingGUIDFeed serves the same article under a new <guid> and a tracking
// parameter in the link on every request, mimicking feeds that regenerate ids.
func rotatingGUIDFeed(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	round := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		guid := fmt.Sprintf("gen-%d", round)
		round++
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Rotating</title><link>http://%s/</link>
<item>
  <guid>%s</guid><title>Stable article</title>
  <link>http://%s/article?utm_source=feed&amp;scene=%d</link>
  <pubDate>Mon, 27 Oct 2026 10:00:00 +0000</pubDate>
  <description><![CDATA[<p>Stable body.</p>]]></description>
</item>
</channel></rss>`, r.Host, guid, r.Host, round)
	}))
	t.Cleanup(server.Close)
	return server, &round
}

// An RSS feed that rotates <guid> while keeping the same canonical link must
// update the stored row in place: no duplicate and no unread bump.
func TestRSSRotatedGUIDDoesNotDuplicate(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	feedServer, _ := rotatingGUIDFeed(t)
	source := createTestSource(t, client, "Rotating", feedServer.URL+"/feed.xml")

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if fetched.ItemCount != 1 {
		t.Fatalf("first fetch item count = %d", fetched.ItemCount)
	}
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if fetched.ItemCount != 1 || fetched.UnreadCount != 1 {
		t.Fatalf("rotated guid duplicated: item=%d unread=%d", fetched.ItemCount, fetched.UnreadCount)
	}
	var stats ReaderStats
	client.decode(http.MethodGet, "/api/v1/items/stats", nil, false, http.StatusOK, &stats)
	if stats.Total != 1 || stats.Unread != 1 {
		t.Fatalf("reader stats: %+v", stats)
	}
}

// Two distinct X status URLs with identical short text ("👀") are distinct
// tweets and must both be stored; the same goes for repeated email subjects.
func TestDedupeDoesNotMergeDistinctShortPosts(t *testing.T) {
	indexEmpty := newExistingItemIndex(nil)
	xSource := dbSource{Source: Source{Kind: "x", FeedURL: "https://fxtwitter.com/u/feed.xml"}}
	indexEmpty.register("https://x.com/u/status/1", "https://x.com/u/status/1", "👀", "same-hash", nowUTC(), "<p>👀</p>")
	if matched, ok := indexEmpty.match(xSource, fetchLikeItem("https://x.com/u/status/2", "👀", "same-hash")); ok {
		t.Fatalf("distinct X status URLs merged: %+v", matched)
	}

	emailIndex := newExistingItemIndex(nil)
	emailSource := dbSource{Source: Source{Kind: "rss", FeedURL: "imap://user@example.com"}}
	emailIndex.register("mail-1", "", "Your monthly invoice", "invoice-hash-a", nowUTC(), "<p>invoice a</p>")
	if matched, ok := emailIndex.match(emailSource, fetchLikeItem("", "Your monthly invoice", "invoice-hash-a")); ok {
		t.Fatalf("email subject merged across messages: %+v", matched)
	}
}

// Two distinct WeChat long-link identities with the same title must stay
// separate even when their content hash slips through empty.
func TestDedupeKeepsDistinctWechatIdentities(t *testing.T) {
	index := newExistingItemIndex(nil)
	source := dbSource{Source: Source{Kind: "wechat", FeedURL: "wechat://x"}}
	published := nowUTC()
	index.register("a", "https://mp.weixin.qq.com/s?__biz=MzAx&mid=1&idx=1", "公告", "", published, "<p>one</p>")
	if matched, ok := index.match(source, fetchItemWithTime(
		"https://mp.weixin.qq.com/s?__biz=MzAx&mid=2&idx=1", "公告", "", published)); ok {
		t.Fatalf("distinct wechat articles merged: %+v", matched)
	}

	// Short vs long link for the same article with a close publish time merges.
	if _, ok := index.match(source, fetchItemWithTime(
		"https://mp.weixin.qq.com/s/shortTok", "公告", "", published.Add(30*60*1e9))); !ok {
		t.Fatal("short/long cross-form should merge within 48h")
	}
}

// Resolving the same article through the HTTP API with a changed guid must not
// reset read state either (guards the transaction path used by real fetches).
func TestRSSRotatedGUIDKeepsReadState(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	feedServer, _ := rotatingGUIDFeed(t)
	source := createTestSource(t, client, "Rotating read", feedServer.URL+"/feed.xml")
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, nil)

	var page ItemPage
	client.decode(http.MethodGet, "/api/v1/items", nil, false, http.StatusOK, &page)
	if len(page.Items) != 1 {
		t.Fatalf("items: %+v", page.Items)
	}
	client.decode(http.MethodPatch, "/api/v1/items/state", map[string]any{
		"ids":  []int64{page.Items[0].ID},
		"read": true,
	}, true, http.StatusOK, new(BatchStateResponse))

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if fetched.ItemCount != 1 || fetched.UnreadCount != 0 {
		t.Fatalf("refresh reset read state: item=%d unread=%d", fetched.ItemCount, fetched.UnreadCount)
	}
}

// The preserve-content rule: a later degraded fetch (title/cover only) must not
// blank an existing body.
func TestApplyFeedResultPreservesExistingBody(t *testing.T) {
	app, _ := newTestApp(t, false)
	source, err := app.createSourceRow(context.Background(), sourceCreateInput{
		Kind:    "rss",
		Name:    "Preserve",
		FeedURL: "https://example.com/preserve.xml",
	})
	if err != nil {
		t.Fatalf("create source: %v", err)
	}
	dbSrc, err := app.sourceInternal(context.Background(), source.ID)
	if err != nil {
		t.Fatalf("source internal: %v", err)
	}
	entry := fetchItemWithTime("https://example.com/p1", "带正文", contentHash("<p>完整正文</p>"), nowUTC())
	entry.ContentHTML = "<p>完整正文</p>"
	entry.ContentText = "完整正文"
	entry.ContentHash = contentHash(entry.ContentHTML)
	first := fetchResultOf(entry)
	if _, _, err := app.applyFeedResult(context.Background(), dbSrc, &first, app.now(), 1, "", false); err != nil {
		t.Fatalf("first apply: %v", err)
	}

	// Degraded refetch: rotated GUID + same canonical URL + empty body.
	degraded := fetchItemWithTime("https://example.com/p1?utm_source=x", "带正文", "", nowUTC())
	degraded.GUID = "rotated-guid"
	second := fetchResultOf(degraded)
	if _, _, err := app.applyFeedResult(context.Background(), dbSrc, &second, app.now(), 1, "", false); err != nil {
		t.Fatalf("degraded apply: %v", err)
	}
	var count int
	var content string
	if err := app.db.QueryRowContext(context.Background(),
		`SELECT COUNT(*), COALESCE(MAX(content_html), '') FROM items WHERE source_id = ?`, source.ID).
		Scan(&count, &content); err != nil {
		t.Fatalf("read items: %v", err)
	}
	if count != 1 {
		t.Fatalf("degraded fetch created %d rows", count)
	}
	if !strings.Contains(content, "完整正文") {
		t.Fatalf("degraded fetch blanked the body: %q", content)
	}
}
