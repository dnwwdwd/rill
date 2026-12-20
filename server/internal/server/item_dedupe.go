package server

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"
	"unicode"

	"rill/internal/fetch"
)

// item_dedupe.go centralizes same-source article deduplication. Feeds are not
// stable identities: WeChat / WeRead rotate reviewId, og:url carries volatile
// chksm/scene params, RSS generators change <guid>, and the WeRead list endpoint
// may degrade to the cover endpoint. All of those must map onto the same stored
// item without creating unread duplicates or resetting read state.

// trackingQueryParams are per-view parameters that must not affect article
// identity. Matching is lower-case; any `utm_*` key is also dropped.
var trackingQueryParams = map[string]struct{}{
	"chksm":            {},
	"clicktime":        {},
	"enterid":          {},
	"from":             {},
	"isappinstalled":   {},
	"mpshare":          {},
	"pass_ticket":      {},
	"ref":              {},
	"ref_src":          {},
	"scene":            {},
	"share_token":      {},
	"sharer_shareid":   {},
	"sharer_sharetime": {},
	"spm":              {},
	"srcid":            {},
	"subscene":         {},
	"wx_header":        {},
}

func isTrackingQueryParam(lowerKey string) bool {
	if _, ok := trackingQueryParams[lowerKey]; ok {
		return true
	}
	return strings.HasPrefix(lowerKey, "utm_")
}

// normalizeArticleURLKey reduces a URL to a stable identity key:
//   - only http/https URLs with a non-empty host qualify;
//   - scheme is forced to https, host is lower-cased, fragment is dropped and
//     trailing path slashes are trimmed (root path kept);
//   - mp.weixin.qq.com long links keep only __biz/mid/idx (their stable article
//     identity) so sn/chksm/scene changes do not look like new articles;
//   - everything else drops tracking params and keeps the rest key-sorted.
func normalizeArticleURLKey(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed == nil {
		return ""
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Host))
	if host == "" {
		return ""
	}
	path := parsed.Path
	if path == "" {
		path = "/"
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}

	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		query = url.Values{}
	}
	if host == "mp.weixin.qq.com" {
		biz := strings.TrimSpace(query.Get("__biz"))
		mid := strings.TrimSpace(query.Get("mid"))
		if biz != "" && mid != "" {
			idx := strings.TrimSpace(query.Get("idx"))
			if idx == "" {
				idx = "1"
			}
			return "https://mp.weixin.qq.com/s?__biz=" + url.QueryEscape(biz) +
				"&mid=" + url.QueryEscape(mid) +
				"&idx=" + url.QueryEscape(idx)
		}
	}

	clean := url.Values{}
	for key, values := range query {
		if isTrackingQueryParam(strings.ToLower(key)) {
			continue
		}
		for _, value := range values {
			clean.Add(key, value)
		}
	}
	normalized := url.URL{Scheme: "https", Host: host, Path: path}
	if encoded := clean.Encode(); encoded != "" {
		normalized.RawQuery = encoded
	}
	return normalized.String()
}

// normalizeArticleTitleKey is the auxiliary identity used only for non-email
// sources: trim, lower-case, and strip whitespace/punctuation/symbols so
// "标题！" and "标题" compare equal across feeds that decorate titles
// differently. Mirrors web/src/utils/articleIdentity.ts normalizeTitleKey.
func normalizeArticleTitleKey(title string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// existingItem is one stored item projected into the fields needed for
// deduplication.
type existingItem struct {
	ID          int64
	GUID        string
	URL         string
	URLKey      string
	TitleKey    string
	ContentHash string
	PublishedAt time.Time
	ContentHTML string
}

type existingItemIndex struct {
	byGUID     map[string]*existingItem
	byURLKey   map[string]*existingItem
	byTitleKey map[string][]*existingItem
	byStatusID map[string]*existingItem
}

type itemQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func newExistingItemIndex(items []existingItem) *existingItemIndex {
	index := &existingItemIndex{
		byGUID:     make(map[string]*existingItem),
		byURLKey:   make(map[string]*existingItem),
		byTitleKey: make(map[string][]*existingItem),
		byStatusID: make(map[string]*existingItem),
	}
	for i := range items {
		index.add(&items[i])
	}
	return index
}

func (idx *existingItemIndex) add(entry *existingItem) {
	if idx == nil || entry == nil {
		return
	}
	if entry.URLKey == "" {
		entry.URLKey = normalizeArticleURLKey(entry.URL)
	}
	if entry.GUID != "" {
		if _, exists := idx.byGUID[entry.GUID]; !exists {
			idx.byGUID[entry.GUID] = entry
		}
	}
	if sid := xStatusIDFromIdentity(firstNonEmpty(entry.GUID, entry.URL)); sid != "" {
		if _, exists := idx.byStatusID[sid]; !exists {
			idx.byStatusID[sid] = entry
		}
	}
	if entry.URLKey != "" {
		if _, exists := idx.byURLKey[entry.URLKey]; !exists {
			idx.byURLKey[entry.URLKey] = entry
		}
	}
	if entry.TitleKey != "" {
		idx.byTitleKey[entry.TitleKey] = append(idx.byTitleKey[entry.TitleKey], entry)
	}
}

// registerAlias indexes an additional URL form for an item already registered
// under the same GUID. WeChat exposes both `/s/<token>` short links and
// `/s?__biz=&mid=&idx=` long links for the same article; matching either one
// must find the stored row.
func (idx *existingItemIndex) registerAlias(guid, rawURL string) {
	if idx == nil {
		return
	}
	guid = strings.TrimSpace(guid)
	key := normalizeArticleURLKey(rawURL)
	if guid == "" || key == "" {
		return
	}
	if _, exists := idx.byURLKey[key]; exists {
		return
	}
	if entry, ok := idx.byGUID[guid]; ok {
		idx.byURLKey[key] = entry
	}
}

// loadExistingItemIndex loads stored items for one source outside a
// transaction (used by the WeRead fetch path).
func (a *App) loadExistingItemIndex(ctx context.Context, sourceID int64) (*existingItemIndex, error) {
	return loadExistingItemIndexFrom(ctx, a.db, sourceID)
}

func loadExistingItemIndexFrom(ctx context.Context, q itemQueryer, sourceID int64) (*existingItemIndex, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, guid, COALESCE(url, ''), COALESCE(title, ''), COALESCE(content_hash, ''),
		       COALESCE(published_at, ''), COALESCE(content_html, '')
		FROM items WHERE source_id = ?`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	index := newExistingItemIndex(nil)
	for rows.Next() {
		var (
			entry     existingItem
			title     string
			published string
		)
		if err := rows.Scan(&entry.ID, &entry.GUID, &entry.URL, &title, &entry.ContentHash, &published, &entry.ContentHTML); err != nil {
			return nil, err
		}
		entry.TitleKey = normalizeArticleTitleKey(title)
		if published != "" {
			if parsed, parseErr := time.Parse(time.RFC3339, published); parseErr == nil {
				entry.PublishedAt = parsed
			}
		}
		index.add(&entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return index, nil
}

func (idx *existingItemIndex) hasGUID(guid string) bool {
	if idx == nil {
		return false
	}
	guid = strings.TrimSpace(guid)
	if guid == "" {
		return false
	}
	_, ok := idx.byGUID[guid]
	return ok
}

func (idx *existingItemIndex) hasURL(rawURL string) bool {
	if idx == nil {
		return false
	}
	key := normalizeArticleURLKey(rawURL)
	if key == "" {
		return false
	}
	_, ok := idx.byURLKey[key]
	return ok
}

// register records an item inserted (or about to be inserted) in the current
// batch so repeated entries inside the same fetch reuse it instead of being
// inserted twice.
func (idx *existingItemIndex) register(guid, rawURL, title, contentHash string, publishedAt time.Time, contentHTML string) {
	if idx == nil {
		return
	}
	guid = strings.TrimSpace(guid)
	if guid != "" {
		if _, exists := idx.byGUID[guid]; exists {
			// Already indexed: only widen the URL identity (short vs long form).
			idx.registerAlias(guid, rawURL)
			return
		}
	}
	entry := &existingItem{
		GUID:        strings.TrimSpace(guid),
		URL:         strings.TrimSpace(rawURL),
		TitleKey:    normalizeArticleTitleKey(title),
		ContentHash: contentHash,
		PublishedAt: publishedAt,
		ContentHTML: contentHTML,
	}
	idx.add(entry)
}

// match resolves an incoming feed item to an already stored one. Order:
//  1. exact GUID;
//  2. normalized article URL;
//  3. non-email sources only: identical content hash, or (WeChat) close publish
//     time with non-conflicting article URLs.
func (idx *existingItemIndex) match(source dbSource, item fetch.FeedItem) (*existingItem, bool) {
	if idx == nil {
		return nil, false
	}
	if guid := strings.TrimSpace(item.GUID); guid != "" {
		if entry, ok := idx.byGUID[guid]; ok {
			return entry, true
		}
	}
	itemURLKey := normalizeArticleURLKey(item.URL)
	if itemURLKey != "" {
		if entry, ok := idx.byURLKey[itemURLKey]; ok {
			return entry, true
		}
	}
	// X mirror feeds (Nitter fallback) identify the same tweet through a
	// different permalink and a bare numeric GUID; the numeric tweet id is the
	// only identity shared with the stored FxTwitter items.
	if isXItemSource(source.Kind, source.FeedURL) {
		if sid := xStatusIDFromIdentity(firstNonEmpty(strings.TrimSpace(item.GUID), item.URL)); sid != "" {
			if entry, ok := idx.byStatusID[sid]; ok {
				return entry, true
			}
		}
	}
	if strings.HasPrefix(strings.TrimSpace(source.FeedURL), "imap://") {
		return nil, false
	}
	titleKey := normalizeArticleTitleKey(item.Title)
	if titleKey == "" {
		return nil, false
	}
	for _, candidate := range idx.byTitleKey[titleKey] {
		// Identical bodies identify the same article, except for X posts: two
		// status/<id> URLs with the same short text ("👀") are distinct tweets.
		if item.ContentHash != "" && candidate.ContentHash == item.ContentHash {
			if source.Kind == "x" && articleURLsConflict(itemURLKey, candidate.URLKey) {
				continue
			}
			return candidate, true
		}
		if source.Kind == "wechat" &&
			publishedWithin(item.PublishedAt, candidate.PublishedAt, 48*time.Hour) &&
			!articleURLsConflict(itemURLKey, candidate.URLKey) {
			return candidate, true
		}
	}
	return nil, false
}

func publishedWithin(a, b time.Time, window time.Duration) bool {
	if a.IsZero() || b.IsZero() {
		return false
	}
	diff := a.Sub(b)
	if diff < 0 {
		diff = -diff
	}
	return diff <= window
}

// articleURLsConflict reports whether two non-empty, already-normalized URL
// keys point at definitely different articles. A WeChat short link (/s/<token>)
// and a long link (/s?__biz=&mid=&idx=) may reference the same article, so that
// cross-form pair is treated as non-conflicting. Two different short ids, or
// two different __biz/mid/idx sets, are conflicts and must never be merged.
func articleURLsConflict(a, b string) bool {
	if a == "" || b == "" || a == b {
		return false
	}
	if wechatShortForm(a) && wechatLongForm(b) {
		return false
	}
	if wechatLongForm(a) && wechatShortForm(b) {
		return false
	}
	return true
}

// isWechatHost reports whether the parsed URL points at mp.weixin.qq.com.
func isWechatHost(parsed *url.URL) bool {
	return parsed != nil && strings.EqualFold(parsed.Hostname(), "mp.weixin.qq.com")
}

// wechatShortForm reports a `/s/<token>` short link on mp.weixin.qq.com.
func wechatShortForm(normalizedKey string) bool {
	parsed, err := url.Parse(normalizedKey)
	if err != nil || !isWechatHost(parsed) {
		return false
	}
	path := strings.TrimSuffix(parsed.Path, "/")
	return strings.HasPrefix(path, "/s/") && strings.TrimSpace(strings.TrimPrefix(path, "/s/")) != ""
}

// wechatLongForm reports a `/s?__biz=&mid=[&idx=]` long link.
func wechatLongForm(normalizedKey string) bool {
	parsed, err := url.Parse(normalizedKey)
	if err != nil || !isWechatHost(parsed) {
		return false
	}
	query := parsed.Query()
	return strings.TrimSpace(query.Get("__biz")) != "" && strings.TrimSpace(query.Get("mid")) != ""
}

// xStatusIDFromIdentity extracts the numeric tweet id from an item's identity:
// a bare numeric GUID (Nitter RSS) or any /<handle>/status/<id> permalink on
// any host (x.com, twitter.com, fxtwitter/fixupx, and Nitter instances).
func xStatusIDFromIdentity(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if allDigits(trimmed) {
		return trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Path == "" {
		return ""
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for i := 0; i+1 < len(segments); i++ {
		if strings.EqualFold(segments[i], "status") && allDigits(segments[i+1]) {
			return segments[i+1]
		}
	}
	return ""
}

func allDigits(raw string) bool {
	if raw == "" {
		return false
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// canonicalXStatusURL rewrites any host's /<handle>/status/<id> permalink onto
// https://x.com (dropping fragments like Nitter's `#m`). Returns "" when raw
// is not a status permalink.
func canonicalXStatusURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Path == "" {
		return ""
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(segments) < 3 || !strings.EqualFold(segments[1], "status") || !allDigits(segments[2]) {
		return ""
	}
	return "https://x.com/" + segments[0] + "/status/" + segments[2]
}

// canonicalizeXFeedItems rewrites Nitter fallback identities onto the x.com
// permalinks stored from FxTwitter feeds: a Nitter /<handle>/status/<id> link
// becomes the x.com permalink and a bare numeric GUID becomes that permalink.
// FxTwitter-sourced items already carry x.com identities and are untouched, so
// cross-mirror refreshes dedupe by tweet id / canonical URL instead of
// duplicating every post. Called before applyFeedResult's dedupe matching.
func canonicalizeXFeedItems(items []fetch.FeedItem) {
	for index := range items {
		item := &items[index]
		if canonical := canonicalXStatusURL(item.URL); canonical != "" && canonical != strings.TrimSpace(item.URL) {
			item.URL = canonical
		}
		guid := strings.TrimSpace(item.GUID)
		if guid == "" || allDigits(guid) {
			if canonical := canonicalXStatusURL(item.URL); canonical != "" {
				item.GUID = canonical
			}
			continue
		}
		if canonical := canonicalXStatusURL(guid); canonical != "" && canonical != guid {
			item.GUID = canonical
		}
	}
}
