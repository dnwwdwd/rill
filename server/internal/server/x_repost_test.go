package server

import (
	"fmt"
	"net/http"
	"testing"
)

func TestXRepostAuthor(t *testing.T) {
	const feed = "https://fxtwitter.com/imwritingbugs/feed.xml?count=20"
	cases := []struct {
		name    string
		feedURL string
		itemURL string
		want    string
	}{
		{
			name:    "retweet of another user",
			feedURL: feed,
			itemURL: "https://x.com/yang_mingshan/status/2124715293973070015",
			want:    "yang_mingshan",
		},
		{
			name:    "own post",
			feedURL: feed,
			itemURL: "https://x.com/imwritingbugs/status/2124686707027300696",
		},
		{
			name:    "handle comparison is case insensitive",
			feedURL: feed,
			itemURL: "https://x.com/IMWritingBugs/status/2124686707027300696",
		},
		{
			name:    "fixupx mirror feed",
			feedURL: "https://fixupx.com/imwritingbugs/feed.xml?count=20",
			itemURL: "https://x.com/yang_mingshan/status/2124715293973070015",
			want:    "yang_mingshan",
		},
		{
			name:    "third party X RSS is not judged",
			feedURL: "https://api.xgo.ing/rss/user/abc",
			itemURL: "https://x.com/yang_mingshan/status/2124715293973070015",
		},
		{
			name:    "non-x permalink is ignored",
			feedURL: feed,
			itemURL: "https://example.com/yang_mingshan/status/1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := xRepostAuthor(tc.feedURL, tc.itemURL); got != tc.want {
				t.Fatalf("xRepostAuthor() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestXRepostAuthorExposedInItemAPI(t *testing.T) {
	app, client := newTestApp(t, true)
	client.login()

	var source Source
	// kind=rss with an FxTwitter feed URL covers sources added by pasting the
	// feed address instead of entering the handle.
	client.decode(http.MethodPost, "/api/v1/sources", map[string]any{
		"kind":     "rss",
		"name":     "Duskzhen",
		"feed_url": "https://fxtwitter.com/imwritingbugs/feed.xml?count=20",
	}, true, http.StatusCreated, &source)

	now := app.now().UTC().Format(timeRFC3339)
	insert := func(guid, url, title string) int64 {
		result, err := app.db.Exec(`
			INSERT INTO items (source_id, guid, url, title, content_text, published_at, fetched_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			source.ID, guid, url, title, title, now, now, now)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		return id
	}
	repostID := insert(
		"https://x.com/yang_mingshan/status/2124715293973070015",
		"https://x.com/yang_mingshan/status/2124715293973070015",
		"休息了几个月，我准备重返职场了。",
	)
	originalID := insert(
		"https://x.com/imwritingbugs/status/2124686707027300696",
		"https://x.com/imwritingbugs/status/2124686707027300696",
		"谢谢 @magpie_router 的客观评价",
	)

	var detail ItemDetail
	client.decode(http.MethodGet, "/api/v1/items/"+itoa(repostID), nil, false, http.StatusOK, &detail)
	if detail.RepostAuthor == nil || *detail.RepostAuthor != "yang_mingshan" {
		t.Fatalf("detail repost_author = %v, want yang_mingshan", detail.RepostAuthor)
	}

	var page ItemPage
	client.decode(http.MethodGet, "/api/v1/items?source_id="+itoa(source.ID), nil, false, http.StatusOK, &page)
	if len(page.Items) != 2 {
		t.Fatalf("item page has %d items, want 2", len(page.Items))
	}
	seen := map[int64]*string{}
	for _, item := range page.Items {
		seen[item.ID] = item.RepostAuthor
	}
	if author := seen[repostID]; author == nil || *author != "yang_mingshan" {
		t.Fatalf("list repost_author = %v, want yang_mingshan", author)
	}
	if author := seen[originalID]; author != nil {
		t.Fatalf("own post should not have repost_author, got %q", *author)
	}

	var summary ItemSummary
	client.decode(http.MethodPatch, "/api/v1/items/"+itoa(repostID)+"/state", map[string]any{
		"read": true,
	}, true, http.StatusOK, &summary)
	if summary.RepostAuthor == nil || *summary.RepostAuthor != "yang_mingshan" {
		t.Fatalf("patch response repost_author = %v, want yang_mingshan", summary.RepostAuthor)
	}
}

func TestXNicknameFromFeedTitle(t *testing.T) {
	cases := []struct {
		title string
		want  string
	}{
		{"归藏 (@guizang)", "归藏"},
		{"only handle (@alice)", "only handle"},
		// 修订 2：ruf.st（Nitter）降级源标题格式「昵称 / @handle」。
		{"数字生命卡兹克 / @Khazix0918", "数字生命卡兹克"},
		{"NASA / @NASA", "NASA"},
		// 昵称与 handle 相同也接受（显示一致，且能让抓取恢复条件请求）。
		{"@alice (@alice)", "alice"},
		{"plain title", ""},
		{"", ""},
		{" (@alice)", ""},
	}
	for _, tc := range cases {
		if got := xNicknameFromFeedTitle(tc.title); got != tc.want {
			t.Errorf("xNicknameFromFeedTitle(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

// REQ-059 修订：存量 X 源在抓取成功前也能从条目作者反推昵称。
func TestFillXNicknamesFromItems(t *testing.T) {
	app, _ := newTestApp(t, true)
	if _, err := app.db.Exec(`INSERT INTO sources (id, kind, name, feed_url, config_json, next_fetch_at, feed_token, created_at, updated_at)
		VALUES (1, 'x', '@alice', 'https://fxtwitter.com/alice/feed.xml?count=100', '{}', '2026-12-17T00:00:00Z', 'tok-nick', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	for i, item := range []struct{ sourceID int64; author string }{
		{1, "昵称甲"}, {1, "昵称甲"}, {1, "昵称乙"}, {1, "转推原作者"},
	} {
		if _, err := app.db.Exec(`INSERT INTO items (source_id, guid, title, author, hidden, fetched_at, updated_at)
			VALUES (?, ?, '', ?, 0, '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`, item.sourceID, fmt.Sprintf("%s-guid-%d", item.author, i), item.author); err != nil {
			t.Fatal(err)
		}
	}
	source := dbSource{Source: Source{ID: 1, Kind: "x", FeedURL: "https://fxtwitter.com/alice/feed.xml?count=100"}}
	sources := []dbSource{source}
	fillXNicknamesFromItems(app.ctx, app.db, sources)
	if sources[0].XNickname != "昵称甲" {
		t.Fatalf("x nickname = %q, want 昵称甲 (most frequent author)", sources[0].XNickname)
	}
}
