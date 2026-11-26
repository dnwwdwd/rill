package server

// REQ-046：X 文章窗口刷新补全的服务端链路测试。FxTwitter feed.xml 对文章
// 推文只输出「标题=文章链接、正文为空」（guid/link 是推文 URL）；刷新后
// 服务端应按推文 ID 拉 /2/status/{id} 全文并经媒体代理改写图片。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"rill/internal/fetch"
)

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

	var detail ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(item.ID), nil, false, http.StatusOK, &detail)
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
}
