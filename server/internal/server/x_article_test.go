package server

// REQ-046：X 文章窗口刷新补全的服务端链路测试。FxTwitter feed.xml 对文章
// 推文只输出「标题=文章链接、正文为空」（guid/link 是推文 URL）；刷新后
// 服务端应按推文 ID 拉 /2/status/{id} 全文并经媒体代理改写图片。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"rill/internal/fetch"
)

func TestXQuoteItemDetection(t *testing.T) {
	quote := `<p>我的评论</p><blockquote><a href="https://x.com/alice/status/2">被引用的推文</a></blockquote>`
	cases := []struct {
		name     string
		kind     string
		feedURL  string
		content  string
		expected bool
	}{
		{name: "kind x quote", kind: "x", feedURL: "https://x.com/alice/status/1", content: quote, expected: true},
		{name: "pasted fxtwitter quote", kind: "rss", feedURL: "https://fxtwitter.com/alice/feed.xml?count=100", content: quote, expected: true},
		{name: "plain tweet", kind: "x", feedURL: "https://x.com/alice/status/1", content: `<p>普通推文</p>`},
		{name: "regular rss blockquote", kind: "rss", feedURL: "https://example.com/feed.xml", content: quote},
		{name: "article embedded tweet is not a quote", kind: "x", feedURL: "https://x.com/alice/status/1", content: `<article data-rill-x-article="1"><p>正文</p><blockquote><a href="https://x.com/alice/status/2">查看引用的推文</a></blockquote></article>`},
		{name: "non-status blockquote link", kind: "x", feedURL: "https://x.com/alice/status/1", content: `<blockquote><a href="https://example.com/post">引用</a></blockquote>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := xQuoteItem(tc.kind, tc.feedURL, tc.content); got != tc.expected {
				t.Fatalf("xQuoteItem() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestXArticleItemDetection(t *testing.T) {
	content := `<article ` + fetch.XArticleContentMarker + `><p>正文</p></article>`
	cases := []struct {
		name     string
		kind     string
		feedURL  string
		content  string
		expected bool
	}{
		{name: "kind x", kind: "x", feedURL: "https://x.com/alice/status/1", content: content, expected: true},
		{name: "pasted fxtwitter feed", kind: "rss", feedURL: "https://fxtwitter.com/alice/feed.xml?count=100", content: content, expected: true},
		{name: "pasted fixupx feed", kind: "rss", feedURL: "https://fixupx.com/alice/feed.xml?count=100", content: content, expected: true},
		{name: "regular rss feed", kind: "rss", feedURL: "https://example.com/feed.xml", content: content},
		{name: "marker missing", kind: "x", feedURL: "https://x.com/alice/status/1", content: `<p>普通推文</p>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := xArticleItem(tc.kind, tc.feedURL, tc.content); got != tc.expected {
				t.Fatalf("xArticleItem() = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestXArticleWindowEnrichment(t *testing.T) {
	articleRaw, err := os.ReadFile("../fetch/testdata/x_article_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		// 文章推文：标题与正文都是 i/article 链接，guid/link 是推文 URL
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>X</title>
<item>
  <title>https://x.com/i/article/2041225663047151616</title>
  <link>%[1]s/status/2041295840325636551</link>
  <guid isPermaLink="true">%[1]s/status/2041295840325636551</guid>
  <description><![CDATA[<p>https://x.com/i/article/2041225663047151616</p>]]></description>
  <pubDate>Mon, 06 Apr 2026 23:23:48 GMT</pubDate>
</item>
</channel></rss>`, "https://x.com/XDevelopers")
	})
	mux.HandleFunc("/2/status/2041295840325636551", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(articleRaw)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	app, client := newTestApp(t, true)
	// FetchXArticle 必须走本地 mock（a.xAPIBase 为空时会打真实 api.fxtwitter.com）
	app.xAPIBase = server.URL
	client.login()
	var source Source
	client.decode(http.MethodPost, "/api/v1/sources", map[string]any{
		"kind":     "x",
		"name":     "X 文章",
		"feed_url": server.URL + "/feed.xml",
	}, true, http.StatusCreated, &source)

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if fetched.LastStatus == nil || *fetched.LastStatus != "ok" {
		t.Fatalf("fetch status=%v", fetched.LastStatus)
	}

	var page ItemPage
	client.decode(http.MethodGet, "/api/v1/items?source_id="+itoa(source.ID), nil, false, http.StatusOK, &page)
	if len(page.Items) != 1 {
		t.Fatalf("items=%d want 1", len(page.Items))
	}
	item := page.Items[0]
	if item.Title != "X API Major Upgrades" {
		t.Fatalf("item title=%q, want article title", item.Title)
	}
	if !item.XArticle {
		t.Fatal("list item must carry x_article for the feed tag")
	}
	if item.XQuote {
		t.Fatal("article must not be tagged as a quote")
	}

	var detail ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(item.ID), nil, false, http.StatusOK, &detail)
	if !detail.XArticle {
		t.Fatal("detail must carry x_article")
	}
	if !strings.Contains(detail.ContentHTML, "<h2>") {
		t.Fatalf("article body missing headers: %.200s", detail.ContentHTML)
	}
	if !strings.Contains(detail.ContentHTML, "/media/") {
		t.Fatalf("article images must be proxied")
	}
	if strings.Contains(detail.ContentHTML, `<img src="https://pbs.twimg.com`) {
		t.Fatalf("remote pbs URLs must not stay in img src")
	}

	// media_cache 已登记 5 张文章内联图，/media/{token}/{hash} 能取回
	var cached int
	for _, mediaURL := range []string{
		"https://pbs.twimg.com/media/HFPyxVqa0AAlsHT.jpg",
		"https://pbs.twimg.com/media/HFPy5obWcAArCM0.jpg",
		"https://pbs.twimg.com/media/HFP3uoDaYAAHY9p.png",
		"https://pbs.twimg.com/media/HFP3pwvaMAACALr.jpg",
		"https://pbs.twimg.com/media/HFPzfI1WoAA1TVp.jpg",
	} {
		if err := app.db.QueryRow(`SELECT COUNT(*) FROM media_cache WHERE url_hash = ?`,
			fetch.URLHash(mediaURL)).Scan(&cached); err != nil {
			t.Fatal(err)
		}
		if cached != 1 {
			t.Fatalf("article image %s not registered in media cache", mediaURL)
		}
	}

	// 回归：0.1.16 及以前渲染的文章没有来源标记，且 content_text/media 不变。
	// 若 content_hash 不含渲染版本，刷新时 upsert 会认为条目没变，正文永远
	// 停在旧排版、列表也没有「长文」标签。这里把条目还原成旧哈希+旧正文，
	// 再刷新一次，必须触发重写。
	var fixture struct {
		Status struct {
			Article *fetch.XArticle `json:"article"`
		} `json:"status"`
	}
	if err := json.Unmarshal(articleRaw, &fixture); err != nil {
		t.Fatal(err)
	}
	base := fetch.FeedItem{
		GUID: "https://x.com/XDevelopers/status/2041295840325636551",
		URL:  "https://x.com/XDevelopers/status/2041295840325636551",
	}
	legacy := fetch.BuildXArticleFeedItem(base, fixture.Status.Article, "tok")
	var storedText string
	if err := app.db.QueryRow(`SELECT content_text FROM items WHERE id = ?`, item.ID).Scan(&storedText); err != nil {
		t.Fatal(err)
	}
	if storedText != legacy.ContentText {
		t.Fatalf("fixture text drift:\nstored=%q\nbuilt =%q", storedText, legacy.ContentText)
	}
	legacyInput := legacy.GUID + "\n" + legacy.Title + "\n" + legacy.ContentText + "\n" + strings.Join(legacy.MediaURLs, "\n")
	legacySum := sha256.Sum256([]byte(legacyInput))
	if _, err := app.db.Exec(`UPDATE items SET content_html = ?, content_hash = ? WHERE id = ?`,
		`<h2>旧排版</h2><p>旧正文</p>`, hex.EncodeToString(legacySum[:]), item.ID); err != nil {
		t.Fatal(err)
	}

	var refreshed Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &refreshed)
	var rewritten ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(item.ID), nil, false, http.StatusOK, &rewritten)
	if !fetch.IsXArticleContent(rewritten.ContentHTML) {
		t.Fatalf("legacy article was not re-rendered on refresh: %.200s", rewritten.ContentHTML)
	}
	if !rewritten.XArticle {
		t.Fatal("rewritten article must keep the x_article flag")
	}
}

// REQ-055 修订：ruf.st（Nitter）降级源的长文推文形态与 FxTwitter 不同——
// 标题是文章标题，正文只有 `<b>Article</b>` 封面/预览锚点（实例域名
// /i/article/<id>，实测 2026-12-16）。窗口刷新必须同样识别并按推文 ID 补全
// 完整长文；补全失败时保留预览条目（下次窗口重试）。
func TestXNitterArticleWindowEnrichment(t *testing.T) {
	articleRaw, err := os.ReadFile("../fetch/testdata/x_article_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	statusCalled := 0
	statusFail := false
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		// Nitter 形态：实例域名 permalink、纯数字 guid、Article 锚点预览块。
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:dc="http://purl.org/dc/elements/1.1/" version="2.0"><channel><title>k / @k</title>
<item>
  <title>聊聊为何我如此喜欢GPT。</title>
  <dc:creator>@k</dc:creator>
  <description><![CDATA[<hr/>
<b>Article</b><br>
<a href="http://ruf.st/i/article/2041295840325636551">
<img src="https://pbs.twimg.com/media/HZjTY1ba8AAzac3.jpg" style="max-width:250px;" />
<br>
<b>聊聊为何我如此喜欢GPT。</b>
</a>
<p>过去这三天，我真的过得非常非常开心。</p>]]></description>
  <pubDate>Tue, 15 Dec 2026 04:01:18 GMT</pubDate>
  <guid isPermaLink="false">2041295840325636551</guid>
  <link>http://ruf.st/k/status/2041295840325636551#m</link>
</item>
</channel></rss>`)
	})
	mux.HandleFunc("/2/status/2041295840325636551", func(w http.ResponseWriter, r *http.Request) {
		statusCalled++
		if statusFail {
			http.Error(w, "upstream down", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(articleRaw)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	app, client := newTestApp(t, true)
	app.xAPIBase = server.URL
	client.login()
	var source Source
	client.decode(http.MethodPost, "/api/v1/sources", map[string]any{
		"kind":     "x",
		"name":     "X 降级长文",
		"feed_url": server.URL + "/feed.xml",
	}, true, http.StatusCreated, &source)

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if fetched.LastStatus == nil || *fetched.LastStatus != "ok" {
		t.Fatalf("fetch status=%v", fetched.LastStatus)
	}

	var page ItemPage
	client.decode(http.MethodGet, "/api/v1/items?source_id="+itoa(source.ID), nil, false, http.StatusOK, &page)
	if len(page.Items) != 1 {
		t.Fatalf("items=%d want 1", len(page.Items))
	}
	item := page.Items[0]
	if statusCalled != 1 {
		t.Fatalf("/2/status called %d times, want 1", statusCalled)
	}
	if item.Title != "X API Major Upgrades" {
		t.Fatalf("item title=%q, want enriched article title", item.Title)
	}
	if !item.XArticle {
		t.Fatal("nitter article must be enriched and carry x_article")
	}
	if item.URL == nil || *item.URL != "https://x.com/k/status/2041295840325636551" {
		t.Fatalf("item url=%v, want canonical x.com permalink", item.URL)
	}

	var detail ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(item.ID), nil, false, http.StatusOK, &detail)
	if !strings.Contains(detail.ContentHTML, "<h2>") {
		t.Fatalf("article body missing headers: %.200s", detail.ContentHTML)
	}
	if !strings.Contains(detail.ContentHTML, "/media/") {
		t.Fatalf("article images must be proxied")
	}

	// /2/status 失败（FxTwitter 上游故障正是降级到 ruf.st 的原因）：条目必须
	// 保留 Nitter 预览（标题/封面/预览段），不标记长文，下次窗口再重试。
	statusFail = true
	app2, client2 := newTestApp(t, true)
	app2.xAPIBase = server.URL
	client2.login()
	var failSource Source
	client2.decode(http.MethodPost, "/api/v1/sources", map[string]any{
		"kind":     "x",
		"name":     "X 降级长文-失败",
		"feed_url": server.URL + "/feed.xml",
	}, true, http.StatusCreated, &failSource)
	var failFetched Source
	client2.decode(http.MethodPost, "/api/v1/sources/"+itoa(failSource.ID)+"/fetch", nil, true, http.StatusOK, &failFetched)
	if failFetched.LastStatus == nil || *failFetched.LastStatus != "ok" {
		t.Fatalf("fetch status=%v, want ok with preview kept", failFetched.LastStatus)
	}

	var failPage ItemPage
	client2.decode(http.MethodGet, "/api/v1/items?source_id="+itoa(failSource.ID), nil, false, http.StatusOK, &failPage)
	if len(failPage.Items) != 1 {
		t.Fatalf("items=%d want 1", len(failPage.Items))
	}
	failItem := failPage.Items[0]
	if failItem.Title != "聊聊为何我如此喜欢GPT。" {
		t.Fatalf("fail item title=%q, want nitter article title", failItem.Title)
	}
	if failItem.XArticle {
		t.Fatal("preview fallback must not be tagged x_article")
	}
	var failDetail ItemDetail
	client2.decode(http.MethodGet, "/api/v1/items/"+itoa(failItem.ID), nil, false, http.StatusOK, &failDetail)
	if !strings.Contains(failDetail.ContentHTML, "过去这三天") {
		t.Fatalf("preview text missing: %.200s", failDetail.ContentHTML)
	}
}
