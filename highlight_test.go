package mdengine

import (
	"strings"
	"testing"
)

func TestRenderMarkdownColorsCode(t *testing.T) {
	html, err := RenderMarkdown("```go\nfunc main() { x := \"<b>\" } // hi\n```\n\n```unknown\n<i>plain\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<span style="color:#1f5fa8">func</span>`, `&lt;b&gt;`, `<span style="color:#6b6b6b">// hi`, `&lt;i&gt;plain`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %s in %s", want, html)
		}
	}
	if strings.Contains(html, "background") {
		t.Errorf("code sets its own background: %s", html)
	}
}
