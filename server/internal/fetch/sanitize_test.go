package fetch

import (
	"net/url"
	"strings"
	"testing"
)

// BBC 等站点用 <picture><source ...><img ...></picture> 包裹图片。
// 只应丢掉 <source> 和 <picture> 外壳，不能把 <img> 一起删掉。
func TestSanitizeContentKeepsPictureFallbackImage(t *testing.T) {
	base, _ := url.Parse("https://www.bbc.co.uk/news/articles/demo")
	raw := `<figure><picture><source srcset="https://ichef.bbci.co.uk/demo.webp" type="image/webp"><img src="https://ichef.bbci.co.uk/demo.jpg" alt="示例图片"></picture><figcaption>图注</figcaption></figure>`

	htmlBody, _, media := SanitizeContent(raw, "https://www.bbc.co.uk/news/articles/demo", base, "token")

	if !strings.Contains(htmlBody, "<img") {
		t.Fatalf("picture fallback image was removed: %s", htmlBody)
	}
	if strings.Contains(htmlBody, "<picture") || strings.Contains(htmlBody, "<source") {
		t.Fatalf("picture wrapper was not unwrapped: %s", htmlBody)
	}
	if !strings.Contains(htmlBody, `/media/token/`) {
		t.Fatalf("image was not rewritten to media proxy: %s", htmlBody)
	}
	if len(media) != 1 || media[0] != "https://ichef.bbci.co.uk/demo.jpg" {
		t.Fatalf("media urls: %+v", media)
	}
}
