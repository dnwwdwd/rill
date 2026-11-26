package server

// REQ-046：X 文章在 RSS 窗口刷新里的补全。FxTwitter 的 feed.xml 对文章
// 推文只输出「标题=文章链接、正文为空」（实测 2026-11-24），完整长文要
// 按推文 ID 调 /2/status/{id} 单条端点拉取（列表端点的 article 只有
// title/preview，没有正文块）。已有条目也重试：此前拉取失败的文章可以
// 自愈，拉到内容后按 content_hash 正常 upsert。每轮上限防限流。

import (
	"context"

	"rill/internal/fetch"
)

// xArticlePerWindow caps per-window article fetches to stay gentle with the
// public FxTwitter single-status endpoint. Producers like @Khazix0918 keep 9+
// article tweets inside a 20-item window, so the cap only bounds worst-case
// burst (≈10 requests per 30-min window); already-enriched items stop
// matching on the next pass, so steady state costs zero extra requests.
const xArticlePerWindow = 10

// enrichXArticleItems detects article-only entries in a parsed X RSS window
// and rebuilds them around the fetched article body. Failures keep the
// original entry (link title, empty body) so the next window retries.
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
		if !fetch.IsXArticleLinkTitle(item.Title) {
			continue
		}
		tweetID := fetch.ExtractXStatusID(item.GUID)
		if tweetID == "" {
			tweetID = fetch.ExtractXStatusID(item.URL)
		}
		if tweetID == "" {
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
