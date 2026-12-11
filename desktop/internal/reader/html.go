package reader

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"rill-desktop/internal/api"
	"rill-desktop/internal/theme"

	"github.com/egoist/mygo/ui"
)

// RenderOptions configures HTML document generation for the embedded reader WebView.
type RenderOptions struct {
	ServerURL        string
	AllowEmailImages bool
	ShowTranslation  bool
	TranslationMode  string // "translated" | "original" | "bilingual"
	FontSize         int
	LineWidth        int
	LineHeight       float64
	FontFamily       string // "sans" | "serif"
}

// RenderedDoc is the output of RenderDocument, containing the sanitized HTML
// document ready for WebView.LoadHTML and extracted image URLs for native preview.
type RenderedDoc struct {
	HTML              string
	Images            []string
	BlockedEmailImage int
}

var (
	reDangerousBlocks = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`),
		regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`),
		regexp.MustCompile(`(?is)<iframe[^>]*>.*?</iframe>`),
		regexp.MustCompile(`(?is)<object[^>]*>.*?</object>`),
		regexp.MustCompile(`(?is)<embed[^>]*>.*?</embed>`),
		regexp.MustCompile(`(?is)<form[^>]*>.*?</form>`),
		regexp.MustCompile(`(?is)<noscript[^>]*>.*?</noscript>`),
	}
	reSelfTag   = regexp.MustCompile(`(?is)<(script|iframe|object|embed|meta|link|base)[^>]*?/?>`)
	reEventAttr = regexp.MustCompile(`(?is)\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)`)
	reJSProto   = regexp.MustCompile(`(?is)(href|src)\s*=\s*(?:"\s*javascript:[^"]*"|'\s*javascript:[^']*')`)
	reImgTag    = regexp.MustCompile(`(?is)<img\b([^>]*)>`)
	reSrcAttr   = regexp.MustCompile(`(?is)\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	reAltAttr   = regexp.MustCompile(`(?is)\balt\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	reHTMLTags  = regexp.MustCompile(`<[^>]+>`)
)

func stripDangerousHTML(raw string) string {
	clean := raw
	for _, re := range reDangerousBlocks {
		clean = re.ReplaceAllString(clean, "")
	}
	clean = reSelfTag.ReplaceAllString(clean, "")
	clean = reEventAttr.ReplaceAllString(clean, "")
	clean = reJSProto.ReplaceAllString(clean, `$1="#"`)
	return clean
}

// RenderDocument transforms an ItemDetail into a self-contained, typography-tuned
// HTML document matching Rill's paper aesthetic and extracts previewable images.
func RenderDocument(item api.ItemDetail, tok theme.Tokens, opts RenderOptions) RenderedDoc {
	fontSize := opts.FontSize
	if fontSize < 13 || fontSize > 28 {
		fontSize = 17
	}
	lineWidth := opts.LineWidth
	if lineWidth < 520 || lineWidth > 960 {
		lineWidth = 700
	}
	lineHeight := opts.LineHeight
	if lineHeight < 1.2 || lineHeight > 2.5 {
		lineHeight = 1.78
	}
	fontStack := `"Geist", "LXGW WenKai Screen", -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", "Helvetica Neue", sans-serif`
	if strings.EqualFold(opts.FontFamily, "serif") {
		fontStack = `"New York", "Songti SC", "SimSun", "Noto Serif CJK SC", Georgia, serif`
	}

	rawBody := strings.TrimSpace(item.ContentHTML)
	if rawBody == "" && strings.TrimSpace(item.ContentText) != "" {
		rawBody = plainTextToHTML(item.ContentText)
	}
	if rawBody == "" && strings.TrimSpace(item.Excerpt) != "" {
		rawBody = plainTextToHTML(item.Excerpt)
	}

	// Sanitize dangerous tags and attributes.
	clean := stripDangerousHTML(rawBody)

	isEmail := strings.EqualFold(item.Source.Kind, "email")
	var images []string
	blockedCount := 0

	clean = reImgTag.ReplaceAllStringFunc(clean, func(tag string) string {
		m := reImgTag.FindStringSubmatch(tag)
		attrs := ""
		if len(m) > 1 {
			attrs = m[1]
		}
		src := extractAttr(reSrcAttr, attrs)
		alt := extractAttr(reAltAttr, attrs)
		resolved := ResolveMediaURL(src, opts.ServerURL)
		if resolved == "" {
			return ""
		}

		isRemote := strings.HasPrefix(resolved, "http://") || strings.HasPrefix(resolved, "https://")
		if isEmail && isRemote && !opts.AllowEmailImages {
			blockedCount++
			label := "远程图片已拦截"
			if alt != "" {
				label = "图片已拦截：" + html.EscapeString(alt)
			}
			return fmt.Sprintf(`<div class="rill-img-blocked">%s</div>`, label)
		}

		idx := len(images)
		images = append(images, resolved)
		altEsc := html.EscapeString(alt)
		srcEsc := html.EscapeString(resolved)
		return fmt.Sprintf(`<a class="rill-img-link" href="rill://image/%d"><img src="%s" alt="%s" loading="lazy" data-rill-idx="%d" /></a>`, idx, srcEsc, altEsc, idx)
	})

	// Optionally prepend or render translation blocks if translation is active.
	translationHTML := ""
	if opts.ShowTranslation && item.Translation != nil {
		tr := item.Translation
		switch opts.TranslationMode {
		case "translated":
			if strings.TrimSpace(tr.ContentHTML) != "" {
				clean = sanitizeSimpleHTML(tr.ContentHTML, opts.ServerURL)
			}
		case "bilingual":
			if strings.TrimSpace(tr.ContentHTML) != "" {
				translationHTML = fmt.Sprintf(`<section class="rill-tr-block"><div class="rill-tr-label">中文译文 · %s</div>%s</section>`,
					html.EscapeString(tr.TargetLang),
					sanitizeSimpleHTML(tr.ContentHTML, opts.ServerURL),
				)
			}
		}
	}

	css := buildReaderCSS(tok, fontSize, lineWidth, lineHeight, fontStack)
	doc := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<style>%s</style>
</head>
<body>
<main class="rill-article">
%s
<article class="rill-prose">%s</article>
</main>
</body>
</html>`, css, translationHTML, clean)

	return RenderedDoc{
		HTML:              doc,
		Images:            images,
		BlockedEmailImage: blockedCount,
	}
}

func sanitizeSimpleHTML(raw, serverURL string) string {
	clean := stripDangerousHTML(raw)
	return reImgTag.ReplaceAllStringFunc(clean, func(tag string) string {
		m := reImgTag.FindStringSubmatch(tag)
		attrs := ""
		if len(m) > 1 {
			attrs = m[1]
		}
		src := ResolveMediaURL(extractAttr(reSrcAttr, attrs), serverURL)
		if src == "" {
			return ""
		}
		alt := extractAttr(reAltAttr, attrs)
		return fmt.Sprintf(`<img src="%s" alt="%s" loading="lazy" />`, html.EscapeString(src), html.EscapeString(alt))
	})
}

func extractAttr(re *regexp.Regexp, attrs string) string {
	m := re.FindStringSubmatch(attrs)
	for i := 1; i < len(m); i++ {
		if m[i] != "" {
			return html.UnescapeString(strings.TrimSpace(m[i]))
		}
	}
	return ""
}

// ResolveMediaURL turns relative /media/... paths into absolute URLs against serverURL.
func ResolveMediaURL(raw, serverURL string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "vbscript:") {
		return ""
	}
	if strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return s
	}
	base := strings.TrimRight(strings.TrimSpace(serverURL), "/")
	if base == "" {
		return s
	}
	if strings.HasPrefix(s, "//") {
		if u, err := url.Parse(base); err == nil && u.Scheme != "" {
			return u.Scheme + ":" + s
		}
		return "https:" + s
	}
	if strings.HasPrefix(s, "/") {
		return base + s
	}
	return base + "/" + s
}

func plainTextToHTML(txt string) string {
	lines := strings.Split(strings.ReplaceAll(txt, "\r\n", "\n"), "\n")
	var b strings.Builder
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		b.WriteString("<p>")
		b.WriteString(html.EscapeString(t))
		b.WriteString("</p>\n")
	}
	return b.String()
}

func cssHex(c ui.Color) string {
	return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", c.R, c.G, c.B, float64(c.A)/255.0)
}

func buildReaderCSS(tok theme.Tokens, fontSize, lineWidth int, lineHeight float64, fontStack string) string {
	return fmt.Sprintf(`
:root {
  color-scheme: %s;
}
* { box-sizing: border-box; }
html, body {
  margin: 0;
  padding: 0;
  background: %s;
  color: %s;
  font-family: %s;
  font-size: %dpx;
  line-height: %.2f;
  -webkit-font-smoothing: antialiased;
  text-rendering: optimizeLegibility;
}
.rill-article {
  max-width: %dpx;
  margin: 0 auto;
  padding: 12px 28px 64px 28px;
}
.rill-prose {
  word-wrap: break-word;
  overflow-wrap: anywhere;
}
.rill-prose > *:first-child { margin-top: 0; }
.rill-prose h1, .rill-prose h2, .rill-prose h3, .rill-prose h4 {
  color: %s;
  line-height: 1.35;
  margin: 1.45em 0 0.6em;
  font-weight: 650;
}
.rill-prose h2 { font-size: 1.32em; border-bottom: 1px solid %s; padding-bottom: 0.28em; }
.rill-prose h3 { font-size: 1.14em; }
.rill-prose p { margin: 0 0 1.05em; color: %s; }
.rill-prose a { color: %s; text-decoration: underline; text-underline-offset: 3px; }
.rill-prose blockquote {
  margin: 1.2em 0;
  padding: 0.25em 0 0.25em 1em;
  border-left: 3px solid %s;
  color: %s;
  background: %s;
  border-radius: 0 8px 8px 0;
}
.rill-prose pre {
  background: %s;
  border: 1px solid %s;
  border-radius: 10px;
  padding: 14px 16px;
  overflow-x: auto;
  font-family: "SF Mono", "JetBrains Mono", Menlo, monospace;
  font-size: 0.86em;
  line-height: 1.55;
}
.rill-prose code {
  font-family: "SF Mono", "JetBrains Mono", Menlo, monospace;
  font-size: 0.88em;
  background: %s;
  padding: 0.14em 0.36em;
  border-radius: 5px;
}
.rill-prose pre code { background: transparent; padding: 0; }
.rill-prose img {
  display: block;
  max-width: 100%%;
  height: auto;
  margin: 1.2em auto;
  border-radius: 10px;
  border: 1px solid %s;
  cursor: zoom-in;
}
.rill-img-link { display: block; text-decoration: none; }
.rill-img-blocked {
  margin: 1em 0;
  padding: 10px 14px;
  border: 1px dashed %s;
  border-radius: 8px;
  color: %s;
  font-size: 13px;
  background: %s;
}
.rill-prose ul, .rill-prose ol { padding-left: 1.45em; margin: 0 0 1.05em; }
.rill-prose li { margin: 0.35em 0; }
.rill-prose hr { border: 0; border-top: 1px solid %s; margin: 1.8em 0; }
.rill-prose table {
  max-width: 100%% !important;
  width: auto !important;
  border-collapse: collapse;
  margin: 1.1em 0;
  font-size: 0.92em;
}
.rill-prose th, .rill-prose td {
  border: 1px solid %s;
  padding: 7px 10px;
  text-align: left;
}
.rill-prose th { background: %s; }
.rill-tr-block {
  margin-bottom: 24px;
  padding: 16px 18px;
  border: 1px solid %s;
  border-radius: 12px;
  background: %s;
}
.rill-tr-label {
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.06em;
  color: %s;
  margin-bottom: 10px;
}
`,
		map[bool]string{true: "dark", false: "light"}[tok.Dark],
		cssHex(tok.Paper2),
		cssHex(tok.Ink),
		fontStack,
		fontSize,
		lineHeight,
		lineWidth,
		cssHex(tok.Ink),
		cssHex(tok.Line),
		cssHex(tok.Ink),
		cssHex(tok.Accent),
		cssHex(tok.Accent),
		cssHex(tok.Ink2),
		cssHex(tok.AccentWash),
		cssHex(tok.Surface),
		cssHex(tok.Line),
		cssHex(tok.Paper3),
		cssHex(tok.Line),
		cssHex(tok.LineStrong),
		cssHex(tok.Muted),
		cssHex(tok.Surface2),
		cssHex(tok.Line),
		cssHex(tok.Line),
		cssHex(tok.Surface2),
		cssHex(tok.Line),
		cssHex(tok.Surface),
		cssHex(tok.Accent),
	)
}

// BuildMarkdownExport formats an ItemDetail into a clean Markdown document.
func BuildMarkdownExport(item api.ItemDetail) string {
	var b strings.Builder
	b.WriteString("# ")
	b.WriteString(strings.TrimSpace(item.Title))
	b.WriteString("\n\n")
	b.WriteString("- 来源：")
	b.WriteString(item.Source.Name)
	b.WriteString("\n")
	if item.Author != nil && strings.TrimSpace(*item.Author) != "" {
		b.WriteString("- 作者：")
		b.WriteString(strings.TrimSpace(*item.Author))
		b.WriteString("\n")
	}
	if item.PublishedAt != nil && strings.TrimSpace(*item.PublishedAt) != "" {
		b.WriteString("- 时间：")
		b.WriteString(FormatDateTime(*item.PublishedAt))
		b.WriteString("\n")
	}
	if item.URL != nil && strings.TrimSpace(*item.URL) != "" {
		b.WriteString("- 原文：")
		b.WriteString(strings.TrimSpace(*item.URL))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if item.Summary != nil && len(item.Summary.Points) > 0 {
		b.WriteString("## AI 摘要\n\n")
		for _, pt := range item.Summary.Points {
			b.WriteString("- ")
			b.WriteString(pt)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	body := strings.TrimSpace(item.ContentText)
	if body == "" {
		body = strings.TrimSpace(reHTMLTags.ReplaceAllString(item.ContentHTML, "\n"))
	}
	if body == "" {
		body = strings.TrimSpace(item.Excerpt)
	}
	b.WriteString(body)
	b.WriteString("\n")
	return b.String()
}

// FormatDateTime renders an RFC3339 timestamp in a uniform readable desktop format.
func FormatDateTime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		if t2, err2 := time.Parse(time.RFC3339Nano, s); err2 == nil {
			t = t2
		} else {
			return s
		}
	}
	return t.Local().Format("2006-01-02 15:04")
}

// FormatCompactTime formats timestamps compactly for list rows.
func FormatCompactTime(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return ""
	}
	local := t.Local()
	now := time.Now().Local()
	if local.Year() == now.Year() && local.YearDay() == now.YearDay() {
		return local.Format("15:04")
	}
	if local.Year() == now.Year() {
		return local.Format("01-02")
	}
	return local.Format("2006-01-02")
}
