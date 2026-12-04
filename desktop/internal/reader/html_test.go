package reader

import (
	"strings"
	"testing"

	"rill-desktop/internal/api"
	"rill-desktop/internal/theme"
)

func TestRenderDocumentSanitizesAndExtractsImages(t *testing.T) {
	tok := theme.PaletteTokens(false, "blue")
	item := api.ItemDetail{
		ItemSummary: api.ItemSummary{
			ID:     1,
			Title:  "测试文章",
			Source: api.SourceSummary{ID: 1, Name: "少数派", Kind: "rss"},
		},
		ContentHTML: `<p onclick="alert(1)">正文内容</p><script>evil()</script><img src="/media/a.png" alt="配图"><a href="javascript:alert(2)">x</a>`,
	}

	doc := RenderDocument(item, tok, RenderOptions{
		ServerURL:  "https://rill.example.com",
		FontSize:   18,
		LineWidth:  680,
		LineHeight: 1.9,
		FontFamily: "serif",
	})

	if strings.Contains(doc.HTML, "<script>") || strings.Contains(doc.HTML, "onclick=") || strings.Contains(doc.HTML, "javascript:") {
		t.Fatalf("expected dangerous html stripped, got:\n%s", doc.HTML)
	}
	if !strings.Contains(doc.HTML, "line-height: 1.90;") {
		t.Fatalf("expected custom line-height in CSS, got:\n%s", doc.HTML)
	}
	if len(doc.Images) != 1 || doc.Images[0] != "https://rill.example.com/media/a.png" {
		t.Fatalf("expected resolved image URL, got %+v", doc.Images)
	}
	if !strings.Contains(doc.HTML, `href="rill://image/0"`) {
		t.Fatalf("expected preview link around image")
	}
}

func TestRenderDocumentEmailBlocksRemoteImagesByDefault(t *testing.T) {
	tok := theme.PaletteTokens(true, "teal")
	item := api.ItemDetail{
		ItemSummary: api.ItemSummary{
			ID:     2,
			Title:  "Newsletter",
			Source: api.SourceSummary{ID: 6, Name: "Mail", Kind: "email"},
		},
		ContentHTML: `<p>Hi</p><img src="https://tracker.example.com/pixel.png" alt="Banner">`,
	}

	blocked := RenderDocument(item, tok, RenderOptions{AllowEmailImages: false})
	if blocked.BlockedEmailImage != 1 || len(blocked.Images) != 0 {
		t.Fatalf("expected 1 blocked remote image, got blocked=%d images=%d", blocked.BlockedEmailImage, len(blocked.Images))
	}
	if !strings.Contains(blocked.HTML, "图片已拦截：Banner") {
		t.Fatalf("expected blocked placeholder text")
	}

	allowed := RenderDocument(item, tok, RenderOptions{AllowEmailImages: true})
	if allowed.BlockedEmailImage != 0 || len(allowed.Images) != 1 {
		t.Fatalf("expected remote image allowed, got blocked=%d images=%d", allowed.BlockedEmailImage, len(allowed.Images))
	}
}

func TestBuildMarkdownExportIncludesSummaryAndMeta(t *testing.T) {
	author := "Rill"
	urlStr := "https://example.com/post"
	md := BuildMarkdownExport(api.ItemDetail{
		ItemSummary: api.ItemSummary{
			Title:  "标题",
			Source: api.SourceSummary{Name: "测试源"},
			Author: &author,
			URL:    &urlStr,
		},
		Summary:     &api.AISummary{Points: []string{"要点一"}},
		ContentText: "正文段落",
	})
	if !strings.Contains(md, "# 标题") || !strings.Contains(md, "## AI 摘要") || !strings.Contains(md, "- 要点一") || !strings.Contains(md, "正文段落") {
		t.Fatalf("unexpected markdown export:\n%s", md)
	}
}
