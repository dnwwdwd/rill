package server

// REQ-046：X 文章在 RSS 窗口刷新里的补全。FxTwitter 的 feed.xml 对文章
// 推文只输出「标题=文章链接、正文为空」（实测 2026-11-24），完整长文要
// 按推文 ID 调 /2/status/{id} 单条端点拉取（列表端点的 article 只有
// title/preview，没有正文块）。已有条目也重试：此前拉取失败的文章可以
// 自愈，拉到内容后按 content_hash 正常 upsert。每轮上限防限流。

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"rill/internal/fetch"
)

// xArticlePerWindow caps per-window article fetches to stay gentle with the
// public FxTwitter single-status endpoint. Producers like @Khazix0918 keep 9+
// article tweets inside a 20-item window, so the cap only bounds worst-case
// burst (≈10 requests per 30-min window); already-enriched items stop
// matching on the next pass, so steady state costs zero extra requests.
const xArticlePerWindow = 10

// xNitterArticleAnchorPattern matches the anchor Nitter RSS wraps around an
// article tweet's cover/title/preview (href=<instance>/i/article/<id>).
// 实测 2026-12-16：ruf.st 的长文推文标题是文章标题，正文只有
// `<b>Article</b>` + 封面图 + 预览段的锚点块，没有正文。
var xNitterArticleAnchorPattern = regexp.MustCompile(`href="[^"]*/i/article/\d+"`)

// isNitterArticlePreview reports whether a parsed item is Nitter's article
// shape. False positives（普通推文正文里恰好带了 /i/article/ 链接）只多花一次
// /2/status 探测：非文章推文没有 article 载荷，保持原条目不动。
func isNitterArticlePreview(contentHTML string) bool {
	return xNitterArticleAnchorPattern.MatchString(contentHTML)
}

// enrichXArticleItems detects article-only entries in a parsed X RSS window
// and rebuilds them around the fetched article body. Failures keep the
// original entry (link title, empty body) so the next window retries.
// 两种形态都按推文 ID 调 /2/status/{id} 补全：FxTwitter RSS 的文章推文标题
// 就是 i/article 链接；ruf.st（Nitter）降级源的标题是文章标题，正文只有
// 封面+预览锚点（isNitterArticlePreview），补全失败时预览仍是可用回退。
func (a *App) enrichXArticleItems(ctx context.Context, source dbSource, result *fetch.FeedResult) {
	if result == nil || len(result.Items) == 0 {
		return
	}
	enriched := 0
	for index := range result.Items {
		if enriched >= xArticlePerWindow {
			break
		}
		item := result.Items[index]
		tweetID := fetch.ExtractXStatusID(item.GUID)
		if tweetID == "" {
			tweetID = fetch.ExtractXStatusID(item.URL)
		}
		if tweetID == "" {
			continue
		}
		if !fetch.IsXArticleLinkTitle(item.Title) && !isNitterArticlePreview(item.ContentHTML) {
			continue
		}
		article, articleErr := a.fetcher.FetchXArticle(ctx, tweetID, a.xAPIBase)
		if articleErr != nil {
			a.logger.Warn("X article fetch failed", "source_id", source.ID, "tweet_id", tweetID, "err", articleErr)
			continue
		}
		result.Items[index] = fetch.BuildXArticleFeedItem(item, article, source.FeedToken)
		enriched++
	}
}

// xArticleItem reports whether a stored item was rendered from an X article.
// Sources added by pasting an FxTwitter/Fixupx feed URL are kind=rss but still
// carry X articles, so the feed host is checked as well as kind=x.
func xArticleItem(kind, feedURL, contentHTML string) bool {
	if !fetch.IsXArticleContent(contentHTML) {
		return false
	}
	return isXItemSource(kind, feedURL)
}

// xQuoteItem reports whether an X item quotes another tweet. FxTwitter's RSS
// renders quotes as a trailing <blockquote><a href=".../status/...">, which is
// distinct from a regular tweet. Article bodies also contain blockquotes for
// embedded tweets, so they are excluded (they already carry the article tag).
func xQuoteItem(kind, feedURL, contentHTML string) bool {
	if fetch.IsXArticleContent(contentHTML) || !isXItemSource(kind, feedURL) {
		return false
	}
	if !strings.Contains(contentHTML, "<blockquote") {
		return false
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(contentHTML))
	if err != nil {
		return false
	}
	quoted := false
	doc.Find("blockquote a[href]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		href, _ := selection.Attr("href")
		if fetch.ExtractXStatusID(href) != "" {
			quoted = true
			return false
		}
		return true
	})
	return quoted
}

func isXItemSource(kind, feedURL string) bool {
	if strings.EqualFold(strings.TrimSpace(kind), "x") {
		return true
	}
	feed, err := url.Parse(strings.TrimSpace(feedURL))
	if err != nil {
		return false
	}
	return isXMirrorHost(feed.Hostname())
}
