package server

import (
	"encoding/json"
	"net/url"
	"regexp"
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

// X 频道标题的两种实测格式：
//   - FxTwitter（api.fxtwitter.com/{handle}/feed.xml）：「昵称 (@handle)」
//   - Nitter（ruf.st/{handle}/rss，REQ-055 降级）：「昵称 / @handle」
var xNicknamePatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(.+) \(@([A-Za-z0-9_]{1,15})\)$`),
	regexp.MustCompile(`^(.+?) / @([A-Za-z0-9_]{1,15})$`),
}

// xNicknameFromFeedTitle 从 feed 频道标题解析 X 账号昵称（REQ-059）。
// 昵称与 handle 相同时也返回（显示一致，但能让 needsXNickname 恢复
// 条件请求，不再每次强制拉全文）；解析不到返回空串，调用方保留旧值。
func xNicknameFromFeedTitle(title string) string {
	title = strings.TrimSpace(title)
	for _, pattern := range xNicknamePatterns {
		match := pattern.FindStringSubmatch(title)
		if match == nil {
			continue
		}
		nickname := strings.TrimSpace(strings.TrimPrefix(match[1], "@"))
		if nickname == "" {
			return ""
		}
		return nickname
	}
	return ""
}

// needsXNickname 报告该 X 源是否还没有昵称（config_json.x_nickname 为空）。
// 为真时抓取跳过条件请求（REQ-059）：304 没有响应体，频道标题里的昵称
// 永远解析不到；昵称写入后自动恢复条件请求。
func needsXNickname(source dbSource) bool {
	if !isXItemSource(source.Kind, source.FeedURL) {
		return false
	}
	var config struct {
		XNickname string `json:"x_nickname"`
	}
	if strings.TrimSpace(source.ConfigJSON) != "" {
		if json.Unmarshal([]byte(source.ConfigJSON), &config) == nil && strings.TrimSpace(config.XNickname) != "" {
			return false
		}
	}
	return true
}
