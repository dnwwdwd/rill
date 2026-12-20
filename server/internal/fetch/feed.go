package fetch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"html"

	"github.com/PuerkitoBio/goquery"
	"github.com/microcosm-cc/bluemonday"
	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html/charset"
)

// FeedItem is the normalized, storage-ready representation of one entry.
type FeedItem struct {
	GUID               string
	URL                string
	Title              string
	Author             string
	PublishedAt        time.Time
	PublishedRaw       string
	PublishedEstimated bool
	ContentHTML        string
	ContentText        string
	ContentHash        string
	MediaURLs          []string
	AudioURL           string
	AudioType          string
	// EmailSender is the envelope sender address for IMAP items. It is stored
	// in media_json so the image allowlist survives without a schema change.
	EmailSender string
}

type FeedResult struct {
	Title        string
	Link         string
	IconURL      string
	Items        []FeedItem
	ETag         string
	LastModified string
	NotModified  bool
	HTTPStatus   int
}

type FetchState struct {
	ETag         string
	LastModified string
}

// FetchFeed performs a conditional GET and parses RSS/Atom/JSON Feed with
// gofeed. The body is read before parsing so size and timeout rules apply.
func (c *Client) FetchFeed(ctx context.Context, rawURL string, state FetchState, sourceToken string) (*FeedResult, error) {
	headers := http.Header{}
	headers.Set("Accept", "application/rss+xml, application/atom+xml, application/feed+json, application/json;q=0.9, application/xml;q=0.8, text/xml;q=0.7, */*;q=0.5")
	if state.ETag != "" {
		headers.Set("If-None-Match", state.ETag)
	}
	if state.LastModified != "" {
		headers.Set("If-Modified-Since", state.LastModified)
	}
	response, err := c.GetBytes(ctx, rawURL, DefaultMaxBody, headers)
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotModified {
		return &FeedResult{NotModified: true, HTTPStatus: response.StatusCode, ETag: state.ETag, LastModified: state.LastModified}, nil
	}
	if !feedContentTypeAllowed(response.ContentType, response.Body) {
		hint := ""
		if response.FinalURL != "" && !sameFeedHost(rawURL, response.FinalURL) {
			hint = fmt.Sprintf("；Feed 地址被重定向到 %s 的网页，上游可能拒绝了本机出口", finalHostLabel(response.FinalURL))
		}
		return nil, &ResponseError{Status: response.StatusCode, Message: fmt.Sprintf("响应 Content-Type 不是 Feed：%s%s", shortContentType(response.ContentType), hint)}
	}
	body := response.Body
	decoded, err := decodeCharset(body, response.ContentType)
	if err != nil {
		return nil, &ResponseError{Status: response.StatusCode, Message: fmt.Sprintf("字符集转换失败：%v", err)}
	}
	parser := gofeed.NewParser()
	parsed, err := parser.ParseString(string(decoded))
	if err != nil {
		return nil, &ResponseError{Status: response.StatusCode, Message: fmt.Sprintf("Feed 解析失败：%s", sanitizeParserError(err))}
	}
	if parsed == nil {
		return nil, &ResponseError{Status: response.StatusCode, Message: "Feed 解析结果为空"}
	}
	feedLink := strings.TrimSpace(parsed.Link)
	if feedLink == "" {
		feedLink = rawURL
	}
	base := baseURL(feedLink, response.FinalURL)
	iconURL := ""
	if parsed.Image != nil {
		iconURL = resolveURL(base, strings.TrimSpace(parsed.Image.URL))
	}
	result := &FeedResult{
		Title:        strings.TrimSpace(parsed.Title),
		Link:         feedLink,
		IconURL:      iconURL,
		ETag:         response.ETag,
		LastModified: response.LastModified,
		HTTPStatus:   response.StatusCode,
	}
	for _, entry := range parsed.Items {
		if entry == nil {
			continue
		}
		item, err := normalizeItem(entry, base, sourceToken)
		if err != nil {
			// A single malformed item must not abort the feed.
			continue
		}
		result.Items = append(result.Items, item)
	}
	// The feed order is not promised to be newest-first. Keep the newest
	// initial_limit entries when the caller applies its first-fetch policy.
	sort.SliceStable(result.Items, func(i, j int) bool {
		return result.Items[i].PublishedAt.After(result.Items[j].PublishedAt)
	})
	return result, nil
}

func isFeedContentType(contentType string) bool {
	if strings.TrimSpace(contentType) == "" {
		return true // some feeds omit Content-Type; parsing still decides.
	}
	mediaType := mediaTypeOf(contentType)
	if mediaType == "text/html" || mediaType == "application/xhtml+xml" {
		return false
	}
	if strings.Contains(mediaType, "rss") || strings.Contains(mediaType, "atom") || strings.Contains(mediaType, "feed") {
		return true
	}
	switch mediaType {
	case "application/xml", "text/xml", "application/json":
		return true
	}
	return strings.HasSuffix(mediaType, "+xml") || strings.HasSuffix(mediaType, "+json")
}

func mediaTypeOf(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	return strings.ToLower(mediaType)
}

// feedContentTypeAllowed keeps the Content-Type gate but lets known-generic
// types through when the body itself looks like RSS/Atom/JSON Feed. GitHub Raw
// serves valid feeds as text/plain, which used to be rejected before parsing.
func feedContentTypeAllowed(contentType string, body []byte) bool {
	if isFeedContentType(contentType) {
		return true
	}
	switch mediaTypeOf(contentType) {
	case "text/plain", "application/octet-stream", "binary/octet-stream", "application/force-download":
		return looksLikeFeedBody(body)
	}
	return false
}

func looksLikeFeedBody(body []byte) bool {
	const sniffLimit = 4096
	if len(body) > sniffLimit {
		body = body[:sniffLimit]
	}
	body = bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	text := strings.ToLower(string(bytes.TrimSpace(body)))
	// Skip leading XML comments/whitespace.
	for strings.HasPrefix(text, "<!--") {
		end := strings.Index(text, "-->")
		if end < 0 {
			return false
		}
		text = strings.ToLower(strings.TrimSpace(text[end+3:]))
	}
	if strings.HasPrefix(text, "<?xml") ||
		strings.HasPrefix(text, "<rss") ||
		strings.HasPrefix(text, "<feed") ||
		strings.HasPrefix(text, "<rdf") {
		return true
	}
	if strings.HasPrefix(text, "{") {
		return strings.Contains(text, `"version"`) &&
			(strings.Contains(text, `"items"`) || strings.Contains(text, `"title"`))
	}
	return false
}

func shortContentType(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "（空）"
	}
	if len(value) > 80 {
		return value[:80]
	}
	return value
}

func sameFeedHost(rawURL, finalURL string) bool {
	raw, err1 := url.Parse(strings.TrimSpace(rawURL))
	final, err2 := url.Parse(strings.TrimSpace(finalURL))
	if err1 != nil || err2 != nil {
		return true
	}
	return strings.EqualFold(raw.Host, final.Host)
}

func finalHostLabel(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err == nil && parsed.Hostname() != "" {
		return parsed.Hostname()
	}
	return "其他站点"
}

var xmlEncodingPattern = regexp.MustCompile(`(?i)<\?xml[^>]*encoding\s*=\s*["']([^"']+)`)

func decodeCharset(body []byte, contentType string) ([]byte, error) {
	if utf8.Valid(body) {
		return body, nil
	}
	label := ""
	if match := xmlEncodingPattern.FindSubmatch(body); len(match) == 2 {
		label = string(match[1])
	}
	if label == "" {
		_, name, _ := charset.DetermineEncoding(body, contentType)
		label = name
	}
	if label == "" {
		label = "utf-8"
	}
	reader, err := charset.NewReaderLabel(label, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(reader, DefaultMaxBody+1))
}

func sanitizeParserError(err error) string {
	text := strings.TrimSpace(err.Error())
	// Encoding/xml errors may quote a chunk of the body. Keep diagnostics short.
	if idx := strings.Index(text, "\n"); idx >= 0 {
		text = text[:idx]
	}
	if len(text) > 240 {
		text = text[:240] + "…"
	}
	return text
}

func baseURL(values ...string) *url.URL {
	for _, value := range values {
		if value == "" {
			continue
		}
		parsed, err := url.Parse(value)
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") {
			return parsed
		}
	}
	return &url.URL{}
}

func normalizeItem(entry *gofeed.Item, base *url.URL, sourceToken string) (FeedItem, error) {
	now := time.Now().UTC()
	published := now
	estimated := true
	rawPublished := strings.TrimSpace(entry.Published)
	if entry.PublishedParsed != nil {
		published = entry.PublishedParsed.UTC()
		estimated = false
	} else if entry.UpdatedParsed != nil {
		published = entry.UpdatedParsed.UTC()
		estimated = false
	} else if rawPublished != "" {
		if parsed, ok := parseFeedDate(rawPublished); ok {
			published = parsed.UTC()
			estimated = false
		}
	}
	itemURL := strings.TrimSpace(entry.Link)
	if itemURL == "" && strings.HasPrefix(strings.TrimSpace(entry.GUID), "http") {
		itemURL = strings.TrimSpace(entry.GUID)
	}
	resolvedLink := resolveURL(base, itemURL)
	rawContent := strings.TrimSpace(entry.Content)
	if rawContent == "" {
		rawContent = strings.TrimSpace(entry.Description)
	}
	contentHTML, contentText, mediaURLs := SanitizeContent(rawContent, resolvedLink, base, sourceToken)
	if contentText == "" {
		contentText = strings.TrimSpace(stripHTMLFallback(entry.Description))
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = firstLine(contentText)
	}
	if title == "" {
		title = "(无标题)"
	}
	if len(title) > 500 {
		title = truncateRunes(title, 500)
	}
	author := ""
	if entry.Author != nil {
		author = strings.TrimSpace(entry.Author.Name)
	}
	if author == "" && len(entry.Authors) > 0 && entry.Authors[0] != nil {
		author = strings.TrimSpace(entry.Authors[0].Name)
	}
	// Enclosures and feed thumbnails are kept for the media cache even when
	// they are not repeated in the article body. Podcast audio is kept
	// separately for the reader player.
	audioURL := ""
	audioType := ""
	// REQ-058：视频 enclosure（FxTwitter 视频帖的 video/mp4 渐进式直链）
	// 用于给正文里的内联播放器补 poster 封面；视频本身不进 media_cache。
	videoURL := ""
	videoPoster := ""
	if thumbs := entry.Extensions["media"]["thumbnail"]; len(thumbs) > 0 {
		poster := resolveURL(base, strings.TrimSpace(thumbs[0].Attrs["url"]))
		if isHTTPURL(poster) {
			videoPoster = poster
		}
	}
	for _, enclosure := range entry.Enclosures {
		if enclosure == nil {
			continue
		}
		mediaURL := resolveURL(base, strings.TrimSpace(enclosure.URL))
		if !isHTTPURL(mediaURL) {
			continue
		}
		enclosureType := strings.ToLower(strings.TrimSpace(strings.Split(enclosure.Type, ";")[0]))
		if strings.HasPrefix(enclosureType, "audio/") || looksLikeAudioURL(mediaURL) {
			if audioURL == "" {
				audioURL = mediaURL
				audioType = enclosureType
				if !strings.HasPrefix(audioType, "audio/") {
					audioType = audioTypeForURL(mediaURL)
				}
			}
			continue
		}
		if strings.HasPrefix(enclosureType, "video/") || videoPlaceholderURL(mediaURL) {
			if videoURL == "" {
				videoURL = mediaURL
			}
			continue
		}
		if strings.HasPrefix(enclosureType, "image/") || looksLikeImageURL(mediaURL) {
			mediaURLs = append(mediaURLs, mediaURL)
		}
	}
	if entry.Image != nil {
		mediaURL := resolveURL(base, strings.TrimSpace(entry.Image.URL))
		if isHTTPURL(mediaURL) {
			mediaURLs = append(mediaURLs, mediaURL)
		}
	}
	if len(mediaURLs) > 0 && !strings.Contains(contentHTML, "/media/") && contentHTML == "" {
		first := mediaURLs[0]
		contentHTML = fmt.Sprintf(`<p><img src="/media/%s/%s" alt=""></p>`, sourceToken, URLHash(first))
	}
	// FxTwitter 视频帖：正文锚点已转成 <video>（无 poster），media:thumbnail
	// 的封面补到第一个播放器上；poster 是列表封面与播放前画面的唯一来源。
	if videoPoster != "" && videoURL != "" && strings.Contains(contentHTML, "<video") &&
		!strings.Contains(contentHTML, `poster="`) {
		contentHTML = strings.Replace(contentHTML, "<video", `<video poster="`+html.EscapeString(videoPoster)+`"`, 1)
	}
	mediaURLs = uniqueStrings(mediaURLs)
	guid := strings.TrimSpace(entry.GUID)
	if guid == "" {
		guid = resolvedLink
	}
	if guid == "" {
		guid = hashString(title + "\n" + rawPublished + "\n" + contentText + "\n" + strings.Join(mediaURLs, "\n") + "\n" + audioURL)
	}
	hash := hashString(title + "\n" + rawPublished + "\n" + contentText + "\n" + strings.Join(mediaURLs, "\n") + "\n" + audioURL)
	if contentText == "" && contentHTML != "" {
		hash = hashString(title + "\n" + rawPublished + "\n" + contentHTML + "\n" + strings.Join(mediaURLs, "\n") + "\n" + audioURL)
	}
	return FeedItem{
		GUID:               guid,
		URL:                resolvedLink,
		Title:              title,
		Author:             author,
		PublishedAt:        published,
		PublishedRaw:       rawPublished,
		PublishedEstimated: estimated,
		ContentHTML:        contentHTML,
		ContentText:        contentText,
		ContentHash:        hash,
		MediaURLs:          mediaURLs,
		AudioURL:           audioURL,
		AudioType:          audioType,
	}, nil
}

func parseFeedDate(value string) (time.Time, bool) {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// SanitizeContent removes scripts/event handlers and rewrites image URLs to
// the local media proxy. Relative links are resolved against the entry/page.
func SanitizeContent(raw, itemLink string, base *url.URL, sourceToken string) (string, string, []string) {
	return sanitizeContent(raw, itemLink, base, sourceToken, false)
}

// SanitizeEmailContent keeps email-specific layout and inline images (data:
// URIs, background/CSS declarations) that are useful for real mail and safe to
// render. Remote images are still rewritten to the media proxy.
func SanitizeEmailContent(raw, itemLink string, base *url.URL, sourceToken string) (string, string, []string) {
	return sanitizeContent(raw, itemLink, base, sourceToken, true)
}

func sanitizeContent(raw, itemLink string, base *url.URL, sourceToken string, email bool) (string, string, []string) {
	if strings.TrimSpace(raw) == "" {
		return "", "", nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return "", stripHTMLFallback(raw), nil
	}
	doc.Find("script,style,noscript,iframe,object,embed,form,base,meta,link").Remove()
	media := make([]string, 0, 4)
	doc.Find("img").Each(func(_ int, selection *goquery.Selection) {
		src, ok := selection.Attr("src")
		if !ok || strings.TrimSpace(src) == "" {
			for _, attr := range []string{"data-src", "data-original", "data-lazy-src", "data-url"} {
				if value, exists := selection.Attr(attr); exists && strings.TrimSpace(value) != "" {
					src = value
					break
				}
			}
		}
		// Responsive email templates occasionally put the only usable URL in
		// srcset. Use its first candidate rather than losing the image entirely.
		if email && strings.TrimSpace(src) == "" {
			rawSrcset := strings.TrimSpace(selection.AttrOr("srcset", ""))
			if rawSrcset != "" {
				candidate := strings.TrimSpace(strings.SplitN(rawSrcset, ",", 2)[0])
				candidate = strings.TrimSpace(strings.SplitN(candidate, " ", 2)[0])
				if isHTTPURL(candidate) {
					src = candidate
				}
			}
		}
		src = strings.TrimSpace(src)
		// Email clients commonly embed small images as data:image/...;base64.
		// Keep them in place (bluemonday validates the MIME type) instead of
		// dropping them as a non-HTTP source.
		if email && isDataImageURL(src) {
			selection.SetAttr("data-inline-image", "1")
			selection.RemoveAttr("srcset")
			selection.RemoveAttr("data-src")
			selection.RemoveAttr("data-original")
			selection.RemoveAttr("data-lazy-src")
			selection.RemoveAttr("data-url")
			return
		}
		src = resolveURL(baseForItem(itemLink, base), src)
		if !isHTTPURL(src) {
			selection.Remove()
			return
		}
		if _, exists := selection.Attr("alt"); !exists {
			selection.SetAttr("alt", "")
		}
		selection.RemoveAttr("srcset")
		selection.RemoveAttr("data-src")
		selection.RemoveAttr("data-original")
		selection.RemoveAttr("data-lazy-src")
		selection.RemoveAttr("data-url")
		hash := URLHash(src)
		selection.SetAttr("src", fmt.Sprintf("/media/%s/%s", sourceToken, hash))
		selection.SetAttr("data-remote-src", src)
		if strings.HasPrefix(src, "https://rill-email-inline.invalid/") {
			selection.SetAttr("data-inline-image", "1")
		}
		media = append(media, src)
	})
	// REQ-058：内联视频。src/poster 限定 http(s) 绝对地址；视频不进媒体代理、
	// 不登记 media_cache（封面/预览管线只认图片），播放直连 CDN。
	doc.Find("video").Each(func(_ int, selection *goquery.Selection) {
		src := strings.TrimSpace(selection.AttrOr("src", ""))
		if source := selection.Find("source").First(); src == "" && source.Length() > 0 {
			src = strings.TrimSpace(source.AttrOr("src", ""))
		}
		src = resolveURL(baseForItem(itemLink, base), src)
		if !isHTTPURL(src) {
			selection.Remove()
			return
		}
		selection.SetAttr("src", src)
		selection.SetAttr("controls", "")
		selection.SetAttr("preload", "metadata")
		selection.SetAttr("playsinline", "")
		if poster := strings.TrimSpace(selection.AttrOr("poster", "")); poster != "" {
			poster = resolveURL(baseForItem(itemLink, base), poster)
			if isHTTPURL(poster) {
				selection.SetAttr("poster", poster)
			} else {
				selection.RemoveAttr("poster")
			}
		}
		selection.Find("source").Remove()
	})
	// <picture> 只是响应式图片的包装层，真正的 <img> 是它的子节点。
	// 只移除 <source>，再拆掉 <picture> 外壳，避免把图片一起删掉。
	doc.Find("source").Remove()
	doc.Find("picture").Unwrap()
	doc.Find("a").Each(func(_ int, selection *goquery.Selection) {
		href, ok := selection.Attr("href")
		if !ok {
			return
		}
		href = strings.TrimSpace(href)
		if strings.HasPrefix(strings.ToLower(href), "javascript:") {
			selection.RemoveAttr("href")
			return
		}
		resolved := resolveURL(baseForItem(itemLink, base), href)
		if resolved != "" {
			selection.SetAttr("href", resolved)
		}
		selection.SetAttr("rel", "noopener noreferrer")
	})
	inlineVideoAnchors(doc)
	doc.Find("img").Each(func(_ int, selection *goquery.Selection) {
		selection.SetAttr("loading", "lazy")
		selection.SetAttr("decoding", "async")
		// 微信 mmbiz.qpic.cn 会按 Referer 返回「未经允许不可引用」占位图。
		// 代理地址本身不受影响；同时保证直接引用远程图片时也不发送 Referer。
		selection.SetAttr("referrerpolicy", "no-referrer")
	})
	htmlBody, err := doc.Find("body").Html()
	if err != nil {
		return "", stripHTMLFallback(raw), nil
	}
	policy := bluemonday.UGCPolicy()
	policy.AllowAttrs("loading", "decoding", "alt", "referrerpolicy", "data-remote-src", "data-inline-image").OnElements("img")
	policy.AllowElements("figure", "figcaption", "article", "hr")
	// REQ-058：内联视频播放器。src/poster 已在上方 goquery 阶段限定为
	// http(s) 绝对地址；视频不进媒体代理、不缓存，播放直连 CDN。
	policy.AllowAttrs("src", "controls", "poster", "preload", "playsinline", "loop", "muted").OnElements("video")
	policy.AllowElements("video")
	// X 长文渲染器在 <article> 上带来源标记，列表据此显示「长文」标签。
	policy.AllowAttrs("data-rill-x-article").OnElements("article")
	if email {
		// Real mail relies on inline table layout and background images. Keep
		// those declarations so the message looks like the sender intended;
		// scripts, event handlers and dangerous URL schemes are still removed.
		policy.AllowDataURIImages()
		policy.AllowAttrs(
			"style", "background", "align", "valign", "bgcolor", "border",
			"cellpadding", "cellspacing", "dir", "class",
		).Globally()
		policy.AllowAttrs("color", "face", "size").OnElements("font")
		policy.AllowElements(
			"center", "col", "colgroup", "caption", "tfoot",
			"dd", "dl", "dt", "mark", "q", "abbr", "cite",
		)
	}
	cleaned := strings.TrimSpace(policy.Sanitize(htmlBody))
	text := strings.TrimSpace(doc.Find("body").Text())
	text = collapseWhitespace(text)
	media = uniqueStrings(media)
	return cleaned, text, media
}

func baseForItem(itemLink string, base *url.URL) *url.URL {
	if parsed, err := url.Parse(itemLink); err == nil && parsed.IsAbs() {
		return parsed
	}
	return base
}

func resolveURL(base *url.URL, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	if parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	// Protocol-relative URLs (//cdn.example.com/...) are common in email
	// templates. They have no scheme, so treat them as HTTPS (or follow the
	// feed's http scheme) instead of dropping the image.
	if parsed.Scheme == "" && parsed.Host != "" {
		parsed.Scheme = "https"
		if base != nil && base.Scheme == "http" {
			parsed.Scheme = "http"
		}
	}
	if base != nil && parsed.Scheme == "" {
		parsed = base.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

func isHTTPURL(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func isDataImageURL(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lower, "data:image/") && strings.Contains(lower, ";base64,")
}

// videoPlaceholderURL 判断锚点 href 是否是可直接内联播放的视频直链：
// X 的 video.twimg.com CDN，或 .mp4/.webm 结尾的渐进式地址。
func videoPlaceholderURL(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || !isHTTPURL(rawURL) {
		return false
	}
	if strings.EqualFold(parsed.Hostname(), "video.twimg.com") {
		return true
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".mp4", ".webm":
		return true
	}
	return false
}

// videoPlaceholderText 是 FxTwitter「Media」锚点与 X 长文「▶ 视频」降级
// 链接使用的文案；只有这些占位锚点会被重写成内联播放器。
func videoPlaceholderText(text string) bool {
	switch strings.TrimSpace(text) {
	case "Media", "视频", "▶ 视频":
		return true
	}
	return false
}

// inlineVideoAnchors 把指向视频直链的占位锚点（FxTwitter 的 `<a>Media</a>`、
// X 长文的 `▶ 视频`）重写为 `<video controls>`。放这里统一处理抓取路径与
// 存量条目（items.go 输出时对已入库 HTML 再次调用）。
func inlineVideoAnchors(doc *goquery.Document) {
	doc.Find("a").Each(func(_ int, selection *goquery.Selection) {
		href := strings.TrimSpace(selection.AttrOr("href", ""))
		if href == "" || !videoPlaceholderURL(href) || !videoPlaceholderText(selection.Text()) {
			return
		}
		selection.ReplaceWithHtml(`<video src="` + html.EscapeString(href) + `" controls playsinline="1"></video>`)
	})
}

// InlineVideoAnchors 是 inlineVideoAnchors 的字符串入口，用于对已入库的
// 存量正文在输出时做同样的重写（存量条目不会重新抓取）。
func InlineVideoAnchors(contentHTML string) string {
	if !strings.Contains(contentHTML, "<a ") {
		return contentHTML
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err != nil {
		return contentHTML
	}
	inlineVideoAnchors(doc)
	body, err := doc.Find("body").Html()
	if err != nil {
		return contentHTML
	}
	return body
}

var videoPosterPattern = regexp.MustCompile(`(?is)<video[^>]*\bposter="([^"]+)"`)

var videoSrcPattern = regexp.MustCompile(`(?is)<video[^>]*\bsrc="([^"]+)"`)

// FirstVideoPoster 返回正文第一个 <video> 的 poster 地址（无则 nil）。
// 列表用它给纯视频帖生成带播放 icon 的封面。
func FirstVideoPoster(contentHTML string) *string {
	return firstMatchPtr(videoPosterPattern, contentHTML)
}

// FirstVideoURL 返回正文第一个 <video> 的 src 地址（无则 nil）。
func FirstVideoURL(contentHTML string) *string {
	return firstMatchPtr(videoSrcPattern, contentHTML)
}

func firstMatchPtr(pattern *regexp.Regexp, value string) *string {
	match := pattern.FindStringSubmatch(value)
	if len(match) < 2 || strings.TrimSpace(match[1]) == "" {
		return nil
	}
	result := match[1]
	return &result
}

func looksLikeImageURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".avif", ".svg":
		return true
	}
	return false
}

func looksLikeAudioURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".wav", ".flac":
		return true
	}
	return false
}

func audioTypeForURL(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return "audio/mpeg"
	}
	switch strings.ToLower(path.Ext(parsed.Path)) {
	case ".m4a", ".aac":
		return "audio/mp4"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	default:
		return "audio/mpeg"
	}
}

func URLHash(rawURL string) string {
	sum := sha256.Sum256([]byte(rawURL))
	return hex.EncodeToString(sum[:])
}

func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func stripHTMLFallback(raw string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		return collapseWhitespace(raw)
	}
	return collapseWhitespace(doc.Text())
}

func collapseWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if idx := strings.IndexAny(value, "\n\r"); idx >= 0 {
		value = value[:idx]
	}
	if len([]rune(value)) > 160 {
		value = truncateRunes(value, 160)
	}
	return strings.TrimSpace(value)
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "…"
}
