package server

import (
	"net/url"
	"strings"
)

// xRepostAuthor returns the original author's handle when an X source item is a
// repost (retweet). FxTwitter's RSS feed drops the JSON API's reposted_by
// field, but retweets keep the original status permalink, so a status URL
// authored by someone other than the subscribed handle means the source
// account reposted it. Quote tweets keep the source account's own permalink
// and must not be flagged. The host check (rather than kind=x) also covers
// legacy sources added by pasting a fxtwitter/fixupx feed URL as plain RSS.
func xRepostAuthor(feedURL, itemURL string) string {
	feed, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil || !isXMirrorHost(feed.Hostname()) {
		return ""
	}
	sourceHandle := xHandleFromFeedURL(feedURL)
	if sourceHandle == "" {
		return ""
	}
	item, err := url.Parse(strings.TrimSpace(itemURL))
	if err != nil || !isXStatusHost(item.Hostname()) {
		return ""
	}
	segments := strings.Split(strings.Trim(item.Path, "/"), "/")
	if len(segments) < 3 || !strings.EqualFold(segments[1], "status") || segments[2] == "" {
		return ""
	}
	author := strings.TrimSpace(segments[0])
	if author == "" || strings.EqualFold(author, "i") || strings.EqualFold(author, sourceHandle) {
		return ""
	}
	return author
}

func isXMirrorHost(host string) bool {
	switch strings.ToLower(host) {
	case "fxtwitter.com", "fixupx.com":
		return true
	default:
		return false
	}
}

func isXStatusHost(host string) bool {
	switch strings.ToLower(host) {
	case "x.com", "www.x.com", "twitter.com", "www.twitter.com", "fxtwitter.com", "fixupx.com":
		return true
	default:
		return false
	}
}
