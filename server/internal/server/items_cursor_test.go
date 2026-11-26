package server

// 游标翻页压力测试：混合真实日期/估算时间与跨天数据，验证「全部」视图
// 能分页走完全部条目、不提前终止、不重复。

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestItemsCursorWalksAllPages(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	ctx := context.Background()

	source, err := app.createSourceRow(ctx, sourceCreateInput{
		Kind: "rss", Name: "滚动源", FeedURL: "https://example.com/feed.xml",
	})
	if err != nil {
		t.Fatalf("createSourceRow: %v", err)
	}

	now := app.now()
	total := 50
	for i := 0; i < total; i++ {
		// 前 40 条真实日期（跨 4 天），后 10 条估算时间（触发 estimated 边界）
		published := now.Add(time.Duration(-i) * 10 * time.Hour)
		estimated := 0
		if i >= 40 {
			published = now
			estimated = 1
		}
		guid := fmt.Sprintf("guid-%02d", i)
		if _, err := app.db.ExecContext(ctx, `
			INSERT INTO items (source_id, guid, title, content_text, published_at, published_estimated, fetched_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			source.ID, guid, guid, guid, published.UTC().Format(timeRFC3339), estimated, now.Format(timeRFC3339), now.Format(timeRFC3339)); err != nil {
			t.Fatal(err)
		}
	}

	seen := make(map[string]bool)
	cursor := ""
	pages := 0
	for {
		url := "/api/v1/items?sort=published&limit=12"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		var page ItemPage
		client.decode(http.MethodGet, url, nil, false, http.StatusOK, &page)
		pages++
		for _, item := range page.Items {
			if !strings.HasPrefix(item.Title, "guid-") {
				t.Fatalf("unexpected item %q", item.Title)
			}
			if seen[item.Title] {
				t.Fatalf("duplicate item across pages: %s", item.Title)
			}
			seen[item.Title] = true
		}
		if page.NextCursor == nil || *page.NextCursor == "" {
			break
		}
		cursor = *page.NextCursor
		if pages > 10 {
			t.Fatalf("cursor pagination did not terminate after %d pages", pages)
		}
	}
	if len(seen) != total {
		t.Fatalf("seen=%d want %d (pages=%d)", len(seen), total, pages)
	}
}
