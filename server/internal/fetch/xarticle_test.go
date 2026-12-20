package fetch

// REQ-046：X 文章渲染器、单条拉取与回补补全的测试。fixture 取自
// 2026-11-24 对 api.fxtwitter.com /2/status/{id} 的真实响应（@XDevelopers
// 「X API Major Upgrades」，含 5 张内联图片）。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func loadArticleFixture(t *testing.T) *XArticle {
	t.Helper()
	raw, err := os.ReadFile("testdata/x_article_fixture.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var payload struct {
		Status *xTweet `json:"status"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if payload.Status == nil || payload.Status.Article == nil {
		t.Fatalf("fixture missing status.article")
	}
	return payload.Status.Article
}

func TestRenderXArticleFixture(t *testing.T) {
	article := loadArticleFixture(t)
	if !article.HasContent() {
		t.Fatal("fixture should carry full content blocks")
	}
	htmlBody := RenderXArticleHTML(article)
	if !strings.Contains(htmlBody, "<h2>") {
		t.Fatalf("missing h2 header in rendered article")
	}
	images := strings.Count(htmlBody, "<img")
	if images != 5 {
		t.Fatalf("rendered images=%d want 5", images)
	}
	if !strings.Contains(htmlBody, "https://pbs.twimg.com/media/HFPyxVqa0AAlsHT.jpg") {
		t.Fatalf("inline media URL missing")
	}
	if strings.Contains(strings.ToLower(htmlBody), "<script") || strings.Contains(strings.ToLower(htmlBody), "onclick") {
		t.Fatalf("rendered article must not carry scripts/handlers")
	}
}

func TestRenderXArticleBlocks(t *testing.T) {
	article := &XArticle{
		Title: "渲染测试",
		Content: &xArticleContent{
			Blocks: []xArticleBlock{
				{Type: "header-two", Text: "小节标题"},
				{Type: "unstyled", Text: "普通段落，含加粗", InlineStyleRanges: []xArticleStyleRange{{Offset: 2, Length: 2, Style: "Bold"}}},
				{Type: "unstyled", Text: "看 @alice 的 #rill 分享", Data: xArticleBlockData{
					Mentions: []xArticleInlineEntity{{FromIndex: 2, ToIndex: 8, Text: "alice"}},
					Hashtags: []xArticleInlineEntity{{FromIndex: 11, ToIndex: 16, Text: "rill"}},
				}},
				{Type: "unordered-list-item", Text: "列表一"},
				{Type: "unordered-list-item", Text: "列表二"},
				{Type: "blockquote", Text: "引用"},
				{Type: "header-three", Text: "三级标题"},
				{Type: "code-block", Text: "x := 1"},
				{Type: "unstyled", Text: ""},
				{Type: "atomic", Text: " ", EntityRanges: []xArticleEntityRange{{Offset: 0, Length: 1, Key: 0}}},
				{Type: "atomic", Text: " ", EntityRanges: []xArticleEntityRange{{Offset: 0, Length: 1, Key: 1}}},
			},
			EntityMap: []xArticleEntityMapEntry{
				{Key: "0", Value: xArticleEntityValue{
					Type: "MEDIA",
					Data: json.RawMessage(`{"mediaItems":[{"mediaId":"m-1"}]}`),
				}},
				{Key: "1", Value: xArticleEntityValue{
					Type: "DIVIDER",
					Data: json.RawMessage(`{"entityKey":"divider-1"}`),
				}},
			},
		},
		MediaEntities: []xArticleMedia{
			{MediaID: "m-1", MediaInfo: xArticleMediaInfo{Typename: "ApiImage", OriginalImgURL: "https://pbs.twimg.com/media/abc.jpg"}},
		},
	}
	htmlBody := RenderXArticleHTML(article)
	for _, want := range []string{
		"<h2>小节标题</h2>",
		"普通<b>段落</b>",
		`<a href="https://x.com/alice">@alice</a>`,
		`<a href="https://x.com/hashtag/rill">#rill</a>`,
		"<ul><li>列表一</li><li>列表二</li></ul>",
		"<blockquote>引用</blockquote>",
		"<h3>三级标题</h3>",
		"<pre><code>x := 1</code></pre>",
		"<hr>",
		`<img src="https://pbs.twimg.com/media/abc.jpg" alt="">`,
	} {
		if !strings.Contains(htmlBody, want) {
			t.Fatalf("rendered article missing %q in:\n%s", want, htmlBody)
		}
	}
	if strings.Contains(htmlBody, "<p></p>") {
		t.Fatalf("empty paragraphs should be dropped:\n%s", htmlBody)
	}
}

func TestRenderXArticleVideoFallsBackToLink(t *testing.T) {
	article := &XArticle{
		Content: &xArticleContent{
			Blocks: []xArticleBlock{
				{Type: "atomic", Text: " ", EntityRanges: []xArticleEntityRange{{Offset: 0, Length: 1, Key: 0}}},
			},
			EntityMap: []xArticleEntityMapEntry{
				{Key: "0", Value: xArticleEntityValue{
					Type: "MEDIA",
					Data: json.RawMessage(`{"mediaItems":[{"mediaId":"v-1"}]}`),
				}},
			},
		},
		MediaEntities: []xArticleMedia{
			{MediaID: "v-1", MediaInfo: xArticleMediaInfo{
				Typename: "ApiVideo",
				Variants: []xArticleVideoVariant{
					{URL: "https://video.twimg.com/1.m3u8", BitRate: 0},
					{URL: "https://video.twimg.com/low.mp4", BitRate: 320000},
					{URL: "https://video.twimg.com/high.mp4", BitRate: 2176000},
				},
			}},
		},
	}
	htmlBody := RenderXArticleHTML(article)
	if strings.Contains(htmlBody, "<a ") {
		t.Fatalf("video must not degrade to a link anymore (REQ-058 inline video):\n%s", htmlBody)
	}
	if !strings.Contains(htmlBody, `<video src="https://video.twimg.com/high.mp4"`) {
		t.Fatalf("expected highest-bitrate mp4 inline video, got: %s", htmlBody)
	}
	if !strings.Contains(htmlBody, "controls") {
		t.Fatalf("inline video must be playable:\n%s", htmlBody)
	}
}

func TestRenderXArticleVideoHLSOnlyFallsBackToLink(t *testing.T) {
	article := &XArticle{
		Content: &xArticleContent{
			Blocks: []xArticleBlock{
				{Type: "atomic", Text: " ", EntityRanges: []xArticleEntityRange{{Offset: 0, Length: 1, Key: 0}}},
			},
			EntityMap: []xArticleEntityMapEntry{
				{Key: "0", Value: xArticleEntityValue{
					Type: "MEDIA",
					Data: json.RawMessage(`{"mediaItems":[{"mediaId":"v-1"}]}`),
				}},
			},
		},
		MediaEntities: []xArticleMedia{
			{MediaID: "v-1", MediaInfo: xArticleMediaInfo{
				Typename: "ApiVideo",
				Variants: []xArticleVideoVariant{
					{URL: "https://video.twimg.com/1.m3u8", BitRate: 0},
				},
			}},
		},
	}
	htmlBody := RenderXArticleHTML(article)
	// 只有 HLS（m3u8）没有渐进式 mp4 时无法内联（浏览器 <video> 不吃 HLS），
	// 也没有可用降级地址，保持无媒体输出（不再产生空链接）。
	if strings.Contains(htmlBody, "<video") || strings.Contains(htmlBody, "<a ") {
		t.Fatalf("HLS-only video must degrade silently, got: %s", htmlBody)
	}
}

func TestBuildXArticleFeedItemRewritesMedia(t *testing.T) {
	article := loadArticleFixture(t)
	base := FeedItem{GUID: "https://x.com/XDevelopers/status/2041295840325636551", URL: "https://x.com/XDevelopers/status/2041295840325636551"}
	item := BuildXArticleFeedItem(base, article, "tok")
	if item.Title != "X API Major Upgrades" {
		t.Fatalf("title=%q", item.Title)
	}
	if !strings.Contains(item.ContentHTML, `/media/tok/`) {
		t.Fatalf("images must be rewritten to the media proxy: %s", item.ContentHTML[:200])
	}
	if strings.Contains(item.ContentHTML, `<img src="https://pbs.twimg.com`) {
		t.Fatalf("remote pbs URLs must not stay in img src")
	}
	if len(item.MediaURLs) != 5 {
		t.Fatalf("media urls=%d want 5", len(item.MediaURLs))
	}
	for _, mediaURL := range item.MediaURLs {
		if !strings.HasPrefix(mediaURL, "https://pbs.twimg.com/") {
			t.Fatalf("unexpected media url %q", mediaURL)
		}
	}
	if item.ContentHash == "" {
		t.Fatal("content hash missing")
	}
	if !IsXArticleContent(item.ContentHTML) {
		t.Fatalf("article marker lost after sanitize: %.200s", item.ContentHTML)
	}
	legacyHash := hashString(item.GUID + "\n" + item.Title + "\n" + item.ContentText + "\n" + strings.Join(item.MediaURLs, "\n"))
	if item.ContentHash == legacyHash {
		t.Fatal("content hash must include the article render version so existing rows are rewritten")
	}
}

func TestFetchXArticleSingleStatus(t *testing.T) {
	raw, err := os.ReadFile("testdata/x_article_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2/status/2041295840325636551" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	defer server.Close()

	client := NewClient("Rill-test/0.1")
	article, articleErr := client.FetchXArticle(context.Background(), "2041295840325636551", server.URL)
	if articleErr != nil {
		t.Fatalf("FetchXArticle: %v", articleErr)
	}
	if !article.HasContent() || article.Title == "" {
		t.Fatalf("article incomplete: %+v", article)
	}

	// 文章 ID（i/article/ 命名空间）与推文 ID 不是一个空间；缺失/删除返回错误
	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":404,"message":"NOT_FOUND","tweet":null}`))
	}))
	defer missing.Close()
	if _, err := client.FetchXArticle(context.Background(), "1", missing.URL); err == nil {
		t.Fatal("missing article must error")
	}
}

func TestFetchXTimelineEnrichesArticles(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/2/profile/alice/statuses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// 时间线形态：article 只有 title/preview，blocks 为空
		_, _ = w.Write([]byte(`{"code":200,"tweets":[{"url":"https://x.com/alice/status/1","text":"","created_at":"Sat Oct 31 05:13:48 +0000 2026","author":{"screen_name":"alice"},"article":{"id":"a-1","title":"文章标题","preview_text":"文章预览","content":{"blocks":[],"entityMap":[]}}}]}`))
	})
	mux.HandleFunc("/2/status/1", func(w http.ResponseWriter, r *http.Request) {
		raw, err := os.ReadFile("testdata/x_article_fixture.json")
		if err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient("Rill-test/0.1")
	items, err := client.FetchXTimeline(context.Background(), "alice", server.URL, "tok", nil)
	if err != nil {
		t.Fatalf("FetchXTimeline: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("items=%d want 1", len(items))
	}
	item := items[0]
	if item.Title != "X API Major Upgrades" {
		t.Fatalf("article title=%q", item.Title)
	}
	if !strings.Contains(item.ContentHTML, `/media/tok/`) {
		t.Fatalf("article images must be proxied with the source token")
	}
	if len(item.MediaURLs) == 0 {
		t.Fatal("article media urls missing")
	}
}

func TestXArticleLinkHelpers(t *testing.T) {
	if !IsXArticleLinkTitle("https://x.com/i/article/2115470892306464768") {
		t.Fatal("article link title should match")
	}
	if !IsXArticleLinkTitle("https://twitter.com/i/article/2115470892306464768") {
		t.Fatal("twitter.com article link should match")
	}
	if IsXArticleLinkTitle("https://x.com/alice/status/123") {
		t.Fatal("regular tweet link must not match")
	}
	if IsXArticleLinkTitle("一篇普通文章标题") {
		t.Fatal("plain title must not match")
	}
	if got := ExtractXStatusID("https://x.com/XBusiness/status/2115492459862257788"); got != "2115492459862257788" {
		t.Fatalf("status id=%q", got)
	}
	if got := ExtractXStatusID("https://example.com/other"); got != "" {
		t.Fatalf("non-status url=%q", got)
	}
}
