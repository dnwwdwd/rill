package main

// REQ-046 真实网络冒烟：按推文 ID 拉 FxTwitter 单条文章、渲染、清洗，
// 打印标题/块数/图片数/正文长度。仅本地手动验证用。

import (
	"context"
	"fmt"
	"os"

	"rill/internal/fetch"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: xarticletest <tweetId>")
		os.Exit(1)
	}
	client := fetch.NewClient("Rill-verify/0.1.12")
	article, err := client.FetchXArticle(context.Background(), os.Args[1], "")
	if err != nil {
		fmt.Println("fetch error:", err)
		os.Exit(1)
	}
	fmt.Println("title:", article.Title)
	fmt.Println("blocks:", len(article.Content.Blocks), "| media_entities:", len(article.MediaEntities))
	base := fetch.FeedItem{GUID: "https://x.com/verify/status/" + os.Args[1], URL: "https://x.com/verify/status/" + os.Args[1]}
	item := fetch.BuildXArticleFeedItem(base, article, "tok")
	fmt.Println("content length:", len(item.ContentHTML), "| media urls:", len(item.MediaURLs))
	proxied := 0
	for _, m := range item.MediaURLs {
		if len(m) > 20 {
			proxied++
		}
	}
	fmt.Println("sample:", item.ContentText[:min(120, len(item.ContentText))])
	_ = proxied
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
