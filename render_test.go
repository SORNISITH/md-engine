package mdengine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCustomRender(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"go.mod": "module example.com/a\n", "README.adoc": "= Title"} {
		if err := os.WriteFile(filepath.Join(root, "a", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	engine := New(Config{Root: root, ReadmeNames: []string{"README.adoc"}, Render: func(source string) (string, error) { return "<b>" + source + "</b>", nil }})
	if err := engine.Init(); err != nil {
		t.Fatal(err)
	}
	module, err := engine.Module("a")
	if err != nil || module.ReadmeHTML != "<b>= Title</b>" {
		t.Fatalf("%q, %v", module.ReadmeHTML, err)
	}
}
