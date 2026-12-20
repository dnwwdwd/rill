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

// REQ-058：FxTwitter「Media」锚点与视频元素的内联播放器。
func TestSanitizeContentInlineVideo(t *testing.T) {
	base, _ := url.Parse("https://x.com/alice/")
	raw := `<p><a href="https://video.twimg.com/xyz.mp4">Media</a></p>` +
		`<p><video src="/clip.mp4" poster="/cover.jpg" onclick="evil()"></video></p>` +
		`<p><video src="javascript:alert(1)"></video></p>`
	htmlBody, _, media := SanitizeContent(raw, "https://x.com/alice/status/1", base, "tok")
	if !strings.Contains(htmlBody, `<video src="https://video.twimg.com/xyz.mp4"`) {
		t.Fatalf("Media anchor must become inline video:\n%s", htmlBody)
	}
	if !strings.Contains(htmlBody, `poster="https://x.com/cover.jpg"`) {
		t.Fatalf("poster must resolve absolute:\n%s", htmlBody)
	}
	if strings.Contains(htmlBody, "onclick") || strings.Contains(htmlBody, "javascript:") {
		t.Fatalf("dangerous attrs must be stripped:\n%s", htmlBody)
	}
	// 视频不进媒体列表（封面/预览管线只认图片），也不走媒体代理。
	for _, entry := range media {
		if strings.Contains(entry, ".mp4") {
			t.Fatalf("video must not enter media list: %v", media)
		}
	}
	if strings.Contains(htmlBody, "/media/") {
		t.Fatalf("video must not be proxied:\n%s", htmlBody)
	}
}

func TestSanitizeContentPlainLinkNotVideo(t *testing.T) {
	base, _ := url.Parse("https://example.com/")
	raw := `<p><a href="https://example.com/media.mp4">下载录像</a></p>`
	htmlBody, _, _ := SanitizeContent(raw, "https://example.com/post", base, "tok")
	if strings.Contains(htmlBody, "<video") {
		t.Fatalf("ordinary anchors must stay links:\n%s", htmlBody)
	}
}
