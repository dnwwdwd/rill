package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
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

func TestXAutoFallbackToFixupx(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)

	var primaryCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.EqualFold(req.URL.Hostname(), "fixupx.com") {
			return xFeedResponse(req), nil
		}
		if !isXFeedHost(req.URL.Hostname()) {
			return nil, errors.New("unrelated host down")
		}
		primaryCount++
		return nil, errors.New("primary host down")
	})}

	var fetched Source
	client.decode(http.MethodPost, "/api/v1/sources/"+itoa(source.ID)+"/fetch", nil, true, http.StatusOK, &fetched)
	if primaryCount != 1 {
		t.Fatalf("manual refresh primary attempts = %d, want 1", primaryCount)
	}
	if fetched.ItemCount != 1 || fetched.Note == nil || !strings.Contains(*fetched.Note, "fixupx.com") {
		t.Fatalf("fallback fetch = %+v note=%v", fetched, fetched.Note)
	}
}

func TestXAutoRefreshRetriesTwiceBeforeFixupx(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)
	app.xFetchRetryDelay = time.Millisecond

	var primaryCount, fallbackCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.EqualFold(req.URL.Hostname(), "fixupx.com") {
			fallbackCount++
			return xFeedResponse(req), nil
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
	if fallbackCount != 1 {
		t.Fatalf("fallback attempts = %d, want 1", fallbackCount)
	}
	if fetched.Note == nil || !strings.Contains(*fetched.Note, "fixupx.com") {
		t.Fatalf("note = %v, want fixupx fallback", fetched.Note)
	}
}

func TestXAutoRefreshMarksAttentionAfterRetries(t *testing.T) {
	app, client := newTestApp(t, false)
	client.login()
	source := createXTestSource(t, client)
	app.xFetchRetryDelay = time.Millisecond

	var primaryCount, fallbackCount int
	app.fetcher.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch {
		case strings.EqualFold(req.URL.Hostname(), "fixupx.com"):
			fallbackCount++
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
	if primaryCount != 3 || fallbackCount != 1 {
		t.Fatalf("attempts primary=%d fallback=%d, want 3/1", primaryCount, fallbackCount)
	}
	stored, err := app.getSourceRow(context.Background(), source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.LastStatus == nil || *stored.LastStatus != "error" || stored.FailCount != 1 {
		t.Fatalf("source not marked for attention: status=%v fail=%d", stored.LastStatus, stored.FailCount)
	}
}
