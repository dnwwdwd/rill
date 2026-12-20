package fetch

// REQ-046：X 长文（Article）支持。发布文章时 X 会生成一条普通推文：
// text 只是 x.com/i/article/{articleId} 链接，完整长文挂在 tweet.article
// 的 Draft.js content_state 上。FxTwitter 的时间线/文章列表只给 title +
// preview（content.blocks 为空），单条端点 /2/status/{tweetId} 才带完整
// 正文；注意 i/article/ 后面的 ID 是文章实体 ID，不是推文 ID，按推文
// ID 查询的端点对它一律 404。渲染逻辑移植自 FxTwitter（MIT，
// https://github.com/FxEmbed/FxEmbed src/helpers/article.ts）。

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// xArticleLinkPattern matches the standalone article link X puts in the text
// of an article tweet (also what FxTwitter's RSS uses as the item title).
var xArticleLinkPattern = regexp.MustCompile(`^https?://(?:x|twitter)\.com/i/article/\d+/?$`)

// XArticleContentMarker is carried on the wrapper element of every rendered X
// article body. Lists read the first 16 KB of content_html to label the item
// as「长文」without adding a schema column; SanitizeContent keeps the
// attribute. It also gives the reader a hook for article-specific typography.
const XArticleContentMarker = `data-rill-x-article="1"`

// IsXArticleContent reports whether stored HTML was built from an X article.
func IsXArticleContent(contentHTML string) bool {
	return strings.Contains(contentHTML, XArticleContentMarker)
}

// xStatusURLPattern extracts the numeric tweet id from a permalink.
var xStatusURLPattern = regexp.MustCompile(`https?://(?:x|twitter)\.com/[0-9A-Za-z_]{1,20}/status/(\d+)`)

// IsXArticleLinkTitle reports whether an RSS item title is just the article
// link (the only shape FxTwitter's RSS exposes for articles).
func IsXArticleLinkTitle(title string) bool {
	return xArticleLinkPattern.MatchString(strings.TrimSpace(title))
}

// ExtractXStatusID pulls the tweet id out of a permalink, or "" when the URL
// is not a status link.
func ExtractXStatusID(raw string) string {
	match := xStatusURLPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

type XArticle struct {
	ID            string           `json:"id"`
	Title         string           `json:"title"`
	PreviewText   string           `json:"preview_text"`
	CreatedAt     string           `json:"created_at"`
	ModifiedAt    string           `json:"modified_at"`
	CoverMedia    *xArticleMedia   `json:"cover_media"`
	Content       *xArticleContent `json:"content"`
	MediaEntities []xArticleMedia  `json:"media_entities"`
}

// HasContent reports whether the full Draft.js body came back. Timelines and
// the articles listing only return title/preview with empty blocks.
func (a *XArticle) HasContent() bool {
	return a != nil && a.Content != nil && len(a.Content.Blocks) > 0
}

type xArticleContent struct {
	Blocks    []xArticleBlock          `json:"blocks"`
	EntityMap []xArticleEntityMapEntry `json:"entityMap"`
}

type xArticleBlock struct {
	Type              string                `json:"type"`
	Text              string                `json:"text"`
	InlineStyleRanges []xArticleStyleRange  `json:"inlineStyleRanges"`
	EntityRanges      []xArticleEntityRange `json:"entityRanges"`
	Data              xArticleBlockData     `json:"data"`
}

type xArticleStyleRange struct {
	Offset int    `json:"offset"`
	Length int    `json:"length"`
	Style  string `json:"style"`
}

type xArticleEntityRange struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
	Key    int `json:"key"`
}

// xArticleBlockData carries inline entities (Draft.js entity payloads).
type xArticleBlockData struct {
	Mentions []xArticleInlineEntity `json:"mentions"`
	URLs     []xArticleInlineEntity `json:"urls"`
	Hashtags []xArticleInlineEntity `json:"hashtags"`
	Cashtags []xArticleInlineEntity `json:"cashtags"`
}

type xArticleInlineEntity struct {
	FromIndex int    `json:"fromIndex"`
	ToIndex   int    `json:"toIndex"`
	Text      string `json:"text"`
}

type xArticleEntityMapEntry struct {
	Key   string              `json:"key"`
	Value xArticleEntityValue `json:"value"`
}

type xArticleEntityValue struct {
	Type string          `json:"type"` // MEDIA | MARKDOWN | TWEET
	Data json.RawMessage `json:"data"`
}

type xArticleMediaReference struct {
	MediaItems []struct {
		MediaID string `json:"mediaId"`
	} `json:"mediaItems"`
}

type xArticleTweetReference struct {
	TweetID string `json:"tweetId"`
}

type xArticleMarkdownReference struct {
	Markdown string `json:"markdown"`
}

type xArticleMedia struct {
	MediaID   string            `json:"media_id"`
	MediaInfo xArticleMediaInfo `json:"media_info"`
}

type xArticleMediaInfo struct {
	Typename       string                 `json:"__typename"` // ApiImage | ApiVideo
	OriginalImgURL string                 `json:"original_img_url"`
	MediaURLHTTPS  string                 `json:"media_url_https"`
	Variants       []xArticleVideoVariant `json:"variants"`
}

type xArticleVideoVariant struct {
	URL     string `json:"url"`
	BitRate int    `json:"bit_rate"`
}

// bestVideoVariant picks the highest-bitrate MP4 variant, mirroring FxTwitter's
// m3u8 filter. Rill sanitizes away <video>, so articles link videos instead.
func (m *xArticleMedia) bestVideoURL() string {
	best := ""
	bestRate := -1
	for _, variant := range m.MediaInfo.Variants {
		if variant.URL == "" || strings.Contains(variant.URL, ".m3u8") {
			continue
		}
		if variant.BitRate >= bestRate {
			bestRate = variant.BitRate
			best = variant.URL
		}
	}
	if best == "" {
		return m.MediaInfo.MediaURLHTTPS
	}
	return best
}

func (m *xArticleMedia) imageURL() string {
	if m == nil {
		return ""
	}
	if m.MediaInfo.OriginalImgURL != "" {
		return m.MediaInfo.OriginalImgURL
	}
	return m.MediaInfo.MediaURLHTTPS
}

// collectInlineLinks gathers mention/url/hashtag/cashtag links from block data
// the same way FxTwitter does, sorted back-to-front for text replacement.
func collectInlineLinks(block xArticleBlock) []xArticleInlineLink {
	links := make([]xArticleInlineLink, 0, 4)
	appendLink := func(entities []xArticleInlineEntity, kind xArticleLinkKind) {
		for _, entity := range entities {
			links = append(links, xArticleInlineLink{FromIndex: entity.FromIndex, ToIndex: entity.ToIndex, Text: entity.Text, Kind: kind})
		}
	}
	appendLink(block.Data.Mentions, xArticleLinkMention)
	appendLink(block.Data.URLs, xArticleLinkURL)
	appendLink(block.Data.Hashtags, xArticleLinkHashtag)
	appendLink(block.Data.Cashtags, xArticleLinkCashtag)
	// 稳定逆序：同位置时先出现后替换，避免范围错位。
	for i := 0; i < len(links); i++ {
		for j := i + 1; j < len(links); j++ {
			if links[j].FromIndex > links[i].FromIndex ||
				(links[j].FromIndex == links[i].FromIndex && links[j].ToIndex > links[i].ToIndex) {
				links[i], links[j] = links[j], links[i]
			}
		}
	}
	return links
}

type xArticleLinkKind int

const (
	xArticleLinkMention xArticleLinkKind = iota
	xArticleLinkURL
	xArticleLinkHashtag
	xArticleLinkCashtag
)

type xArticleInlineLink struct {
	FromIndex int
	ToIndex   int
	Text      string
	Kind      xArticleLinkKind
}

func (l xArticleInlineLink) href() string {
	switch l.Kind {
	case xArticleLinkMention:
		return "https://x.com/" + l.Text
	case xArticleLinkHashtag:
		return "https://x.com/hashtag/" + l.Text
	case xArticleLinkCashtag:
		return "https://x.com/search?q=%24" + l.Text
	default:
		return l.Text
	}
}

func (l xArticleInlineLink) label() string {
	switch l.Kind {
	case xArticleLinkMention:
		return "@" + l.Text
	case xArticleLinkHashtag:
		return "#" + l.Text
	case xArticleLinkCashtag:
		return "$" + l.Text
	default:
		return l.Text
	}
}

// utf16OffsetMapper converts Draft.js offsets (UTF-16 code units, the Twitter
// convention across all its APIs) into rune indexes so Chinese text and emoji
// are not cut mid-sequence. FxTwitter's renderer relies on JS substring with
// the same units.
type utf16OffsetMapper struct {
	starts []int // 每个 rune 的起始 UTF-16 unit
	total  int
}

func newUTF16OffsetMapper(text string) utf16OffsetMapper {
	m := utf16OffsetMapper{starts: make([]int, 0, len(text))}
	unit := 0
	for _, r := range text {
		m.starts = append(m.starts, unit)
		if r > 0xFFFF {
			unit += 2
		} else {
			unit++
		}
	}
	m.total = unit
	return m
}

// runeIndex floors the UTF-16 offset to a rune boundary; offsets inside a
// surrogate pair land on that pair's rune.
func (m utf16OffsetMapper) runeIndex(units int) int {
	if units <= 0 {
		return 0
	}
	for index, start := range m.starts {
		if start >= units {
			return index
		}
	}
	return len(m.starts)
}

func (m utf16OffsetMapper) runeSlice(text string, start, end int) string {
	runes := []rune(text)
	from := m.runeIndex(start)
	to := m.runeIndex(end)
	if from > to || from > len(runes) {
		return ""
	}
	if to > len(runes) {
		to = len(runes)
	}
	return string(runes[from:to])
}

// renderArticleInline applies overlapping inline styles + links to one block's
// text. Styles: Bold/Italic/Strikethrough (the only styles X articles emit).
func renderArticleInline(text string, ranges []xArticleStyleRange, links []xArticleInlineLink) string {
	mapper := newUTF16OffsetMapper(text)
	type boundary struct {
		position int
		start    bool
		style    string
		link     *xArticleInlineLink
	}
	events := make([]boundary, 0, len(ranges)*2+len(links)*2)
	for _, r := range ranges {
		if r.Style == "" {
			continue
		}
		events = append(events,
			boundary{position: r.Offset, start: true, style: r.Style},
			boundary{position: r.Offset + r.Length, start: false, style: r.Style},
		)
	}
	for i := range links {
		// 同一位置的 end 先于 start（与 FxTwitter 一致）。
		events = append(events,
			boundary{position: links[i].FromIndex, start: true, link: &links[i]},
			boundary{position: links[i].ToIndex, start: false, link: &links[i]},
		)
	}
	// sort by position; at equal positions ends (start=false) come first.
	for i := 0; i < len(events); i++ {
		for j := i + 1; j < len(events); j++ {
			a, b := events[i], events[j]
			after := b.position < a.position ||
				(b.position == a.position && !b.start && a.start)
			if after {
				events[i], events[j] = events[j], events[i]
			}
		}
	}

	active := make(map[string]bool)
	// 按固定顺序开/关标签，保证嵌套正确。
	styleOrder := []string{"Bold", "Italic", "Strikethrough"}
	styleTags := map[string][2]string{
		"Bold":          {"<b>", "</b>"},
		"Italic":        {"<i>", "</i>"},
		"Strikethrough": {"<s>", "</s>"},
	}
	var currentLink *xArticleInlineLink
	copied := 0
	var out strings.Builder
	for _, event := range events {
		if event.position > copied && event.position <= mapper.total {
			segment := mapper.runeSlice(text, copied, event.position)
			out.WriteString(wrapSegment(segment, active, styleTags, styleOrder, currentLink))
			copied = event.position
		}
		if event.style != "" {
			if event.start {
				active[event.style] = true
			} else {
				delete(active, event.style)
			}
		}
		if event.link != nil {
			if event.start {
				currentLink = event.link
			} else {
				currentLink = nil
			}
		}
	}
	if copied < mapper.total {
		out.WriteString(wrapSegment(mapper.runeSlice(text, copied, mapper.total), active, styleTags, styleOrder, currentLink))
	}
	return out.String()
}

func wrapSegment(segment string, active map[string]bool, styleTags map[string][2]string, styleOrder []string, link *xArticleInlineLink) string {
	if segment == "" {
		return ""
	}
	open := ""
	close := ""
	for _, style := range styleOrder {
		if active[style] {
			open += styleTags[style][0]
			close = styleTags[style][1] + close
		}
	}
	body := html.EscapeString(segment)
	if link != nil {
		body = `<a href="` + html.EscapeString(link.href()) + `">` + body + `</a>`
	}
	return open + body + close
}

// renderArticleBlock renders one Draft.js block (with entity replacement and
// inline styling) to an HTML fragment, mirroring FxTwitter's renderBlock.
func renderArticleBlock(
	block xArticleBlock,
	entityMap []xArticleEntityMapEntry,
	mediaEntities []xArticleMedia,
) (string, bool) {
	hasMediaHTML := false
	runes := []rune(block.Text)
	mapper := newUTF16OffsetMapper(block.Text)
	// 实体替换（Draft.js offset 是 UTF-16 unit，必须按 rune 边界切）。
	// 逆序处理：高 offset 先替换，前缀始终与 mapper 对齐。
	replace := func(r xArticleEntityRange, replacement string) {
		start := mapper.runeIndex(r.Offset)
		end := mapper.runeIndex(r.Offset + r.Length)
		if start > end || start > len(runes) {
			return
		}
		if end > len(runes) {
			end = len(runes)
		}
		updated := make([]rune, 0, len(runes)-(end-start)+len(replacement))
		updated = append(updated, runes[:start]...)
		updated = append(updated, []rune(replacement)...)
		updated = append(updated, runes[end:]...)
		runes = updated
	}

	entityRanges := make([]xArticleEntityRange, len(block.EntityRanges))
	copy(entityRanges, block.EntityRanges)
	// 逆序替换：从文本尾部往前，保证 offset 不失效。
	for i := 0; i < len(entityRanges); i++ {
		for j := i + 1; j < len(entityRanges); j++ {
			if entityRanges[j].Offset > entityRanges[i].Offset {
				entityRanges[i], entityRanges[j] = entityRanges[j], entityRanges[i]
			}
		}
	}

	for _, r := range entityRanges {
		key := fmt.Sprint(r.Key)
		var entry *xArticleEntityMapEntry
		for i := range entityMap {
			if entityMap[i].Key == key {
				entry = &entityMap[i]
				break
			}
		}
		if entry == nil {
			continue
		}
		switch entry.Value.Type {
		case "MEDIA":
			var reference xArticleMediaReference
			if err := json.Unmarshal(entry.Value.Data, &reference); err != nil || len(reference.MediaItems) == 0 {
				continue
			}
			mediaID := reference.MediaItems[0].MediaID
			var media *xArticleMedia
			for i := range mediaEntities {
				if mediaEntities[i].MediaID == mediaID {
					media = &mediaEntities[i]
					break
				}
			}
			if media == nil {
				continue
			}
			if media.MediaInfo.Typename == "ApiImage" || media.MediaInfo.Typename == "" {
				if imgURL := media.imageURL(); imgURL != "" {
					replace(r, `<img src="`+html.EscapeString(imgURL)+`" alt="">`)
					hasMediaHTML = true
				}
			} else {
				if videoURL := media.bestVideoURL(); videoURL != "" {
					// REQ-058：sanitizer 已放行 <video>，长文视频直接内联播放；
					// media_url_https 是视频封面帧，作 poster（列表封面也用它）。
					video := `<video src="` + html.EscapeString(videoURL) + `" controls playsinline="1"`
					if media.MediaInfo.MediaURLHTTPS != "" {
						video += ` poster="` + html.EscapeString(media.MediaInfo.MediaURLHTTPS) + `"`
					}
					replace(r, video+"></video>")
					hasMediaHTML = true
				}
			}
		case "MARKDOWN":
			var reference xArticleMarkdownReference
			if err := json.Unmarshal(entry.Value.Data, &reference); err != nil {
				continue
			}
			markdown := strings.ReplaceAll(reference.Markdown, "\r\n", "\n")
			var markdownHTML string
			if strings.HasPrefix(strings.TrimSpace(markdown), "```") {
				lines := strings.Split(markdown, "\n")
				codeLines := lines[1:]
				if len(codeLines) > 0 && strings.HasPrefix(strings.TrimSpace(codeLines[len(codeLines)-1]), "```") {
					codeLines = codeLines[:len(codeLines)-1]
				}
				markdownHTML = "<pre><code>" + html.EscapeString(strings.Join(codeLines, "\n")) + "</code></pre>"
			} else {
				markdownHTML = "<blockquote>" + html.EscapeString(markdown) + "</blockquote>"
			}
			replace(r, markdownHTML)
			hasMediaHTML = true
		case "TWEET":
			var reference xArticleTweetReference
			if err := json.Unmarshal(entry.Value.Data, &reference); err == nil && reference.TweetID != "" {
				replace(r, `<blockquote><a href="https://x.com/i/status/`+html.EscapeString(reference.TweetID)+`">查看引用的推文</a></blockquote>`)
				hasMediaHTML = true
			}
		case "DIVIDER":
			// X 文章的分节横线。FxTwitter 的渲染器直接丢弃，读者会失去
			// 「这一节结束了」的视觉断点；Rill 补回 <hr>。
			replace(r, "<hr>")
			hasMediaHTML = true
		}
	}
	blockText := string(runes)

	trimmed := strings.TrimSpace(blockText)
	if block.Type == "atomic" {
		if !hasMediaHTML || trimmed == "" {
			return "", hasMediaHTML
		}
		return blockText, hasMediaHTML
	}

	styled := renderArticleInline(blockText, block.InlineStyleRanges, collectInlineLinks(block))
	styled = strings.ReplaceAll(styled, "\n", "<br>")
	switch block.Type {
	case "header-one":
		return "<h1>" + styled + "</h1>", false
	case "header-two":
		return "<h2>" + styled + "</h2>", false
	case "header-three":
		return "<h3>" + styled + "</h3>", false
	case "header-four":
		return "<h4>" + styled + "</h4>", false
	case "code-block":
		return "<pre><code>" + html.EscapeString(block.Text) + "</code></pre>", false
	case "blockquote":
		return "<blockquote>" + styled + "</blockquote>", false
	case "ordered-list-item", "unordered-list-item":
		return "<li>" + styled + "</li>", false
	default:
		// 空段落原本会输出 <p></p>，在正文里叠成一段突兀的空白；X 的
		// blockquote/标题自带间距，直接丢弃空行更接近原文排版。
		if strings.TrimSpace(block.Text) == "" {
			return "", false
		}
		return "<p>" + styled + "</p>", false
	}
}

// RenderXArticleHTML renders the full article content_state to HTML. Output is
// NOT sanitized yet — callers must run SanitizeContent so inline images are
// rewritten to the media proxy and registered in the cache.
func RenderXArticleHTML(article *XArticle) string {
	if article == nil || !article.HasContent() {
		return ""
	}
	parts := make([]string, 0, len(article.Content.Blocks))
	var listType string
	var listItems []string
	flushList := func() {
		if len(listItems) == 0 || listType == "" {
			listType = ""
			listItems = nil
			return
		}
		parts = append(parts, "<"+listType+">"+strings.Join(listItems, "")+"</"+listType+">")
		listType = ""
		listItems = nil
	}
	for _, block := range article.Content.Blocks {
		rendered, _ := renderArticleBlock(block, article.Content.EntityMap, article.MediaEntities)
		switch block.Type {
		case "ordered-list-item":
			if listType != "ol" {
				flushList()
				listType = "ol"
			}
			listItems = append(listItems, rendered)
		case "unordered-list-item":
			if listType != "ul" {
				flushList()
				listType = "ul"
			}
			listItems = append(listItems, rendered)
		default:
			flushList()
			if rendered != "" {
				parts = append(parts, rendered)
			}
		}
	}
	flushList()
	return strings.Join(parts, "\n")
}

// xArticleRenderVersion participates in the content hash. The Feed upsert only
// rewrites content_html when content_hash changes; article typography updates
// (marker, dividers, empty paragraphs) do not change the extracted text, so
// without this version existing rows would never be re-rendered. Bump it when
// the rendered HTML changes but the text does not.
const xArticleRenderVersion = "2026-11-26.1"

// BuildXArticleFeedItem rebuilds a FeedItem around the fetched article: the
// article title becomes the item title and the rendered body replaces the bare
// article link. GUID/URL/author/published stay untouched so both the RSS
// window path and the backfill path converge on the same item.
func BuildXArticleFeedItem(base FeedItem, article *XArticle, sourceToken string) FeedItem {
	item := base
	var body strings.Builder
	if rendered := RenderXArticleHTML(article); strings.TrimSpace(rendered) != "" {
		body.WriteString(rendered)
	} else if preview := strings.TrimSpace(article.PreviewText); preview != "" {
		body.WriteString("<p>" + html.EscapeString(preview) + "</p>")
	}
	if !strings.Contains(body.String(), "<img") {
		if cover := article.CoverMedia.imageURL(); cover != "" {
			body.WriteString(`<p><img src="` + html.EscapeString(cover) + `" alt=""></p>`)
		}
	}
	var raw strings.Builder
	if inner := strings.TrimSpace(body.String()); inner != "" {
		// 标记来源：列表只读 content_html 的前 16 KB 就能显示「长文」标签，
		// 用户点进正文也能据此使用文章排版；不需要新增字段或迁移。
		raw.WriteString("<article " + XArticleContentMarker + ">" + inner + "</article>")
	}
	if title := strings.TrimSpace(article.Title); title != "" {
		item.Title = truncateRunes(title, 500)
	}
	item.ContentHTML, item.ContentText, item.MediaURLs = SanitizeContent(
		raw.String(), base.URL, baseURL(base.URL), sourceToken)
	hashInput := item.GUID + "\n" + item.Title + "\n" + item.ContentText + "\n" + strings.Join(item.MediaURLs, "\n") + "\n" + xArticleRenderVersion
	item.ContentHash = hashString(hashInput)
	return item
}

// FetchXArticle fetches one article by TWEET id (not the i/article/ entity id)
// through FxTwitter's single-status endpoint, which is the only Rill-reachable
// shape that carries the full Draft.js body.
func (c *Client) FetchXArticle(ctx context.Context, tweetID, baseURLOverride string) (*XArticle, error) {
	tweetID = strings.TrimSpace(tweetID)
	if tweetID == "" {
		return nil, fmt.Errorf("X 文章缺少推文 ID")
	}
	base := strings.TrimSpace(baseURLOverride)
	if base == "" {
		base = xFetchAPIBase
	}
	var payload struct {
		Code    int     `json:"code"`
		Message string  `json:"message"`
		Status  *xTweet `json:"status"`
	}
	if err := c.getJSON(ctx, base+"/2/status/"+tweetID, &payload); err != nil {
		return nil, err
	}
	if payload.Status == nil || payload.Status.Article == nil {
		if payload.Message != "" {
			return nil, fmt.Errorf("X 文章获取失败：%s", payload.Message)
		}
		return nil, fmt.Errorf("X 文章不存在或已删除")
	}
	return payload.Status.Article, nil
}
