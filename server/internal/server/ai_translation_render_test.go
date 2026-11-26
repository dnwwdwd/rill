package server

import (
	"strings"
	"testing"
)

// 翻译只替换文本节点，图片、figure、标题层级等结构必须原样保留。
func TestTranslationRewriteKeepsImagesAndStructure(t *testing.T) {
	content := `<p>Hello <strong>world</strong></p>` +
		`<figure><picture><source srcset="/a.webp" type="image/webp">` +
		`<img src="/media/token/hash" alt="photo" data-remote-src="https://example.com/photo.jpg">` +
		`</picture><figcaption>Caption</figcaption></figure>` +
		`<h2>Heading</h2><p>Tail text</p>`
	segments, roots, nodes, err := extractTranslatableText(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(segments) != len(nodes) || len(nodes) == 0 {
		t.Fatalf("segments=%d nodes=%d", len(segments), len(nodes))
	}
	for _, node := range nodes {
		node.Data = "译:" + strings.TrimSpace(node.Data)
	}
	out, err := renderNodes(roots)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`<img src="/media/token/hash"`,
		"<figcaption>译:Caption</figcaption>",
		"<h2>译:Heading</h2>",
		"<strong>译:world</strong>",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("missing %q in rewritten HTML: %s", expected, out)
		}
	}
}
