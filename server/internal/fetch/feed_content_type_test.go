package fetch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const textPlainRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Plain Feed</title>
<item><title>Hello</title><link>https://example.com/1</link><guid>https://example.com/1</guid><description>world</description></item>
</channel></rss>`

func TestFeedContentTypeAllowsSniffedFeeds(t *testing.T) {
	cases := []struct {
		name        string
		contentType string
		body        string
		want        bool
	}{
		{name: "rss type", contentType: "application/rss+xml; charset=utf-8", body: textPlainRSS, want: true},
		{name: "github raw text plain", contentType: "text/plain; charset=utf-8", body: textPlainRSS, want: true},
		{name: "octet stream atom", contentType: "application/octet-stream", body: `<?xml version="1.0"?><feed xmlns="http://www.w3.org/2005/Atom"></feed>`, want: true},
		{name: "json feed text plain", contentType: "text/plain", body: `{"version":"https://jsonfeed.org/version/1.1","title":"T","items":[]}`, want: true},
		{name: "plain text not feed", contentType: "text/plain", body: "just a readme", want: false},
		{name: "html never accepted", contentType: "text/plain", body: "<!DOCTYPE html><html><body>login</body></html>", want: false},
		{name: "html content type", contentType: "text/html", body: textPlainRSS, want: false},
		{name: "unknown binary", contentType: "application/pdf", body: textPlainRSS, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := feedContentTypeAllowed(tc.contentType, []byte(tc.body)); got != tc.want {
				t.Fatalf("feedContentTypeAllowed(%q) = %v, want %v", tc.contentType, got, tc.want)
			}
		})
	}
}

func TestFetchFeedAcceptsTextPlainRSS(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(textPlainRSS))
	}))
	defer server.Close()

	result, err := NewClient("Rill-test/0.1").FetchFeed(context.Background(), server.URL, FetchState{}, "tok")
	if err != nil {
		t.Fatalf("FetchFeed: %v", err)
	}
	if result.Title != "Plain Feed" || len(result.Items) != 1 || result.Items[0].Title != "Hello" {
		t.Fatalf("unexpected feed: %+v", result)
	}
}

func TestFetchFeedRejectsTextPlainHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>login</body></html>"))
	}))
	defer server.Close()

	_, err := NewClient("Rill-test/0.1").FetchFeed(context.Background(), server.URL, FetchState{}, "tok")
	if err == nil || !strings.Contains(err.Error(), "Content-Type 不是 Feed") {
		t.Fatalf("expected content-type rejection, got %v", err)
	}
}
