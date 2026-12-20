package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// REQ-059 修订：FxTwitter feed.xml 条目不带作者，昵称只能从频道标题解析；
// 304 没有响应体，缺昵称的 X 源必须跳过条件请求强制拉全文。
func TestXNicknameBypassesConditionalRequest(t *testing.T) {
	app, _ := newTestApp(t, true)
	body := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel>
<title>昵称甲 (@alice)</title><link>https://x.com/alice</link>
<item><guid>https://x.com/alice/status/1</guid><title>第一条</title>
<link>https://x.com/alice/status/1</link><pubDate>Mon, 27 Oct 2026 10:00:00 +0000</pubDate>
<description>内容</description></item>
</channel></rss>`
	conditionalHits := 0
	var etag string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag && etag != "" {
			conditionalHits++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		etag = `"nick-v1"`
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		w.Header().Set("ETag", etag)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	if _, err := app.db.Exec(`INSERT INTO sources (id, kind, name, feed_url, config_json, next_fetch_at, feed_token, created_at, updated_at)
		VALUES (900, 'x', '@alice', ?, '{}', '2026-12-17T00:00:00Z', 'tok-nick304', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`, server.URL+"/alice/feed.xml"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.fetchSource(context.Background(), 900, false, ""); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	var configJSON string
	if err := app.db.QueryRow(`SELECT config_json FROM sources WHERE id = 900`).Scan(&configJSON); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(configJSON, `"x_nickname":"昵称甲"`) {
		t.Fatalf("nickname not persisted from channel title: %s", configJSON)
	}
	// 昵称已写入：第二次抓取恢复条件请求并命中 304。
	if _, err := app.fetchSource(context.Background(), 900, false, ""); err != nil {
		t.Fatalf("second fetch: %v", err)
	}
	if conditionalHits != 1 {
		t.Fatalf("conditional hits = %d, want 1 (second fetch should send If-None-Match)", conditionalHits)
	}
}
