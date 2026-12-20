package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"rill/internal/fetch"
)

const xFallbackTestFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Fallback Feed</title><link>https://x.com/example_user</link>
<item><title>fallback item</title><link>https://x.com/example_user/status/1</link><guid>https://x.com/example_user/status/1</guid><pubDate>Fri, 31 Oct 2026 05:13:48 +0000</pubDate><description>hello</description></item>
</channel></rss>`

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func createXTestSource(t *testing.T, client *testClient) Source {
	t.Helper()
	var source Source
	client.decode(http.MethodPost, "/api/v1/sources", map[string]any{
		"kind":   "x",
		"name":   "@example_user",
		"handle": "example_user",
	}, true, http.StatusCreated, &source)
	return source
}

func xFeedResponse(req *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/rss+xml"}},
		Body:       io.NopCloser(strings.NewReader(xFallbackTestFeed)),
		Request:    req,
	}
}

// isXFeedHost only counts actual Feed requests. Manual refresh kicks off an
// asynchronous icon fetch through the same transport (unavatar.io etc.); when
// the whole module is tested in parallel that goroutine can finish before the
// assertion and made the counter flaky. api.fxtwitter.com is included because
// the JSON timeline path shares the primary-host policy.
func isXFeedHost(host string) bool {
	switch strings.ToLower(host) {
	case "fxtwitter.com", "api.fxtwitter.com", "x.com", "www.x.com", "twitter.com", "www.twitter.com":
		return true
	default:
		return false
	}
}

func TestXAutoFallbackToNitterOnManualRefresh(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)

	var primaryCount, nitterCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch strings.ToLower(req.URL.Hostname()) {
		case "ruf.st":
			nitterCount++
			return nitterFeedResponse(req), nil
		default:
			if !isXFeedHost(req.URL.Hostname()) {
				return nil, errors.New("unrelated host down")
			}
			primaryCount++
			return nil, errors.New("primary host down")
		}
	})}

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if primaryCount != 1 {
		t.Fatalf("manual refresh primary attempts = %d, want 1", primaryCount)
	}
	if fetched.ItemCount != 1 || fetched.Note == nil || !strings.Contains(*fetched.Note, "ruf.st") {
		t.Fatalf("fallback fetch = %+v note=%v", fetched, fetched.Note)
	}
}

func TestXAutoRefreshRetriesTwiceBeforeNitter(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)
	app.xFetchRetryDelay = time.Millisecond

	var primaryCount, nitterCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.ToLower(req.URL.Hostname()) == "ruf.st" {
			nitterCount++
			return nitterFeedResponse(req), nil
		}
		if !isXFeedHost(req.URL.Hostname()) {
			return nil, errors.New("unrelated host down")
		}
		primaryCount++
		return nil, errors.New("primary host down")
	})}

	fetched, err := app.fetchSource(context.Background(), source.ID, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if primaryCount != 3 {
		t.Fatalf("automatic primary attempts = %d, want 3 (initial + 2 retries)", primaryCount)
	}
	if nitterCount != 1 {
		t.Fatalf("fallback attempts = %d, want 1", nitterCount)
	}
	if fetched.Note == nil || !strings.Contains(*fetched.Note, "ruf.st") {
		t.Fatalf("note = %v, want ruf.st fallback", fetched.Note)
	}
}

func TestXAutoRefreshMarksAttentionAfterRetries(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)
	app.xFetchRetryDelay = time.Millisecond

	var primaryCount, nitterCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.EqualFold(req.URL.Hostname(), "ruf.st"):
			nitterCount++
		case isXFeedHost(req.URL.Hostname()):
			primaryCount++
		default:
			return nil, errors.New("unrelated host down")
		}
		return nil, errors.New("host down")
	})}

	if _, err := app.fetchSource(context.Background(), source.ID, false, ""); err == nil {
		t.Fatal("expected automatic fetch to fail")
	}
	if primaryCount != 3 || nitterCount != 1 {
		t.Fatalf("attempts primary=%d nitter=%d, want 3/1", primaryCount, nitterCount)
	}
	stored, err := app.getSourceRow(context.Background(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.LastStatus == nil || *stored.LastStatus != "error" || stored.FailCount != 1 {
		t.Fatalf("source not marked for attention: status=%v fail=%d", stored.LastStatus, stored.FailCount)
	}
}

// nitterFallbackFeed mimics the real ruf.st RSS: instance-host permalinks with
// a `#m` fragment and bare numeric GUIDs (实测 2026-12-14).
const nitterFallbackFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss xmlns:dc="http://purl.org/dc/elements/1.1/" version="2.0"><channel><title>example_user / @example_user</title><link>http://ruf.st/example_user</link>
<item><title>We are in the Singularity</title><dc:creator>@example_user</dc:creator><description><![CDATA[<p>We are in the Singularity</p><img src="https://pbs.twimg.com/media/HZb3BaaXEAEKFXh.png"/>]]></description><pubDate>Mon, 14 Dec 2026 06:20:35 GMT</pubDate><guid isPermaLink="false">2132360079894528453</guid><link>http://ruf.st/example_user/status/2132360079894528453#m</link></item>
</channel></rss>`

func nitterFeedResponse(req *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/rss+xml"}},
		Body:       io.NopCloser(strings.NewReader(nitterFallbackFeed)),
		Request:    req,
	}
}

// TestXAutoFallbackToNitter covers the final degradation stage: both the
// primary FxTwitter host and the fixupx mirror are down, the Nitter instance
// answers, and the item identity must be canonicalized onto x.com so a
// duplicate row is not created.
func TestXAutoFallbackToNitter(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)

	// Seed the stored item with the FxTwitter identity of the same tweet.
	seed, _, seedErr := app.applyFeedResult(context.Background(),
		dbSource{Source: source}, &fetch.FeedResult{Items: []fetch.FeedItem{{
			GUID:        "https://x.com/example_user/status/2132360079894528453",
			URL:         "https://x.com/example_user/status/2132360079894528453",
			Title:       "We are in the Singularity",
			ContentHTML: "<p>We are in the Singularity</p>",
		}}}, app.now(), 0, "", false)
	if seedErr != nil {
		t.Fatal(seedErr)
	}
	if seed != 1 {
		t.Fatalf("seed items = %d, want 1", seed)
	}

	var nitterCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch strings.ToLower(req.URL.Hostname()) {
		case "ruf.st":
			nitterCount++
			return nitterFeedResponse(req), nil
		default:
			if !isXFeedHost(req.URL.Hostname()) {
				return nil, errors.New("unrelated host down")
			}
			return nil, errors.New("primary host down")
		}
	})}

	fetched, fetchErr := app.fetchSource(context.Background(), source.ID, false, "")
	if fetchErr != nil {
		t.Fatal(fetchErr)
	}
	if nitterCount != 1 {
		t.Fatalf("fallback attempts nitter=%d, want 1", nitterCount)
	}
	if fetched.Note == nil || !strings.Contains(*fetched.Note, "ruf.st") {
		t.Fatalf("note = %v, want ruf.st fallback", fetched.Note)
	}
	// 同一条推文不得因 Nitter 身份不同而重复入库。
	var total int
	if err := app.db.QueryRow(`SELECT COUNT(*) FROM items WHERE source_id = ?`, source.ID).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("item rows = %d, want 1 (nitter item must map onto the stored tweet)", total)
	}
	var url, guid string
	if err := app.db.QueryRow(`SELECT COALESCE(url,''), guid FROM items WHERE source_id = ?`, source.ID).Scan(&url, &guid); err != nil {
		t.Fatal(err)
	}
	if url != "https://x.com/example_user/status/2132360079894528453" {
		t.Fatalf("stored url = %q, want x.com permalink", url)
	}
	if guid != "https://x.com/example_user/status/2132360079894528453" {
		t.Fatalf("stored guid = %q, want x.com permalink", guid)
	}
}

// TestXFallback429CooldownSkipsCandidate verifies the batch-retry protection:
// after a candidate answers 429, subsequent fetches skip it for the cooldown
// window instead of hammering the public instance again.
func TestXFallback429CooldownSkipsCandidate(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)
	app.xFetchRetryDelay = time.Millisecond

	var nitterCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.ToLower(req.URL.Hostname()) == "ruf.st" {
			nitterCount++
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     http.Header{"Content-Type": []string{"text/plain"}},
				Body:       io.NopCloser(strings.NewReader("rate limited")),
				Request:    req,
			}, nil
		}
		if !isXFeedHost(req.URL.Hostname()) {
			return nil, errors.New("unrelated host down")
		}
		return nil, errors.New("primary host down")
	})}

	var firstAPI *apiError
	if _, firstErr := app.fetchSource(context.Background(), source.ID, false, ""); firstErr == nil {
		t.Fatal("expected fetch to fail")
	} else if errors.As(firstErr, &firstAPI) && !strings.Contains(firstAPI.Message, "限流") {
		t.Fatalf("error should mention rate limit: %v", firstAPI.Message)
	}
	if nitterCount != 1 {
		t.Fatalf("first run ruf.st attempts = %d, want 1", nitterCount)
	}

	// 冷却窗口内第二次抓取：不再请求 ruf.st，错误消息说明跳过原因。
	var secondAPI *apiError
	_, secondErr := app.fetchSource(context.Background(), source.ID, false, "")
	if secondErr == nil {
		t.Fatal("expected fetch to fail")
	} else if errors.As(secondErr, &secondAPI) && !strings.Contains(secondAPI.Message, "冷却中") {
		t.Fatalf("error should mention cooldown skip: %v", secondAPI.Message)
	}
	if nitterCount != 1 {
		t.Fatalf("cooldown ruf.st attempts = %d, want still 1", nitterCount)
	}
}
