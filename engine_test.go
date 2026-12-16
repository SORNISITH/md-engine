package mdengine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModulesAndReadMarkdown(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), `module example.com/root

go 1.27.3

require (
	example.com/alpha v1.2.3
	example.com/beta v0.0.0-20261108145420-bcfcaf05cd3a
)
`)
	writeFile(t, filepath.Join(root, "alpha", "go.mod"), "module example.com/alpha\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "alpha", "README.md"), "# Alpha\n\nUse alpha.\n\n```go\nfmt.Println(\"hi\")\n```\n")
	writeFile(t, filepath.Join(root, "beta", "go.mod"), "module example.com/beta\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "beta", "readme.md"), "# Beta\n\nLowercase readme.\n")
	writeFile(t, filepath.Join(root, "beta", "endpoints.json"), `[{"method":"get","path":"/beta/test","label":"Test beta","expect_status":200,"expect_body":"ok"}]`)

	engine := New(Config{Root: root})
	if err := engine.Init(); err != nil {
		t.Fatal(err)
	}
	modules, err := engine.Modules()
	if err != nil {
		t.Fatal(err)
	}
	if len(modules) != 2 {
		t.Fatalf("expected 2 modules, got %d", len(modules))
	}
	if modules[0].Name != "alpha" || modules[0].Version != "v1.2.3" {
		t.Fatalf("unexpected alpha: %+v", modules[0])
	}
	if modules[1].Name != "beta" || modules[1].Version != "v0.0.0-20261108145420-bcfcaf05cd3a" {
		t.Fatalf("unexpected beta: %+v", modules[1])
	}
	if modules[1].ReleaseDate != "2026-11-08 14:54" {
		t.Fatalf("expected pseudo-version release date, got %q", modules[1].ReleaseDate)
	}
	if modules[0].ReleaseDate == "" {
		t.Fatal("expected fallback release date")
	}
	if modules[0].Description != "Use alpha." {
		t.Fatalf("unexpected description: %q", modules[0].Description)
	}
	if !strings.Contains(modules[0].ReadmeHTML, "<h1>Alpha</h1>") || !strings.Contains(modules[0].ReadmeHTML, "<code") {
		t.Fatalf("expected rendered markdown html, got %s", modules[0].ReadmeHTML)
	}
	if !strings.Contains(modules[0].Tree, "alpha/") || !strings.Contains(modules[0].Tree, "README.md") || !strings.Contains(modules[0].Tree, "go.mod") {
		t.Fatalf("unexpected tree: %s", modules[0].Tree)
	}
	if len(modules[0].Files) < 2 {
		t.Fatalf("expected files metadata, got %+v", modules[0].Files)
	}
	if len(modules[1].Endpoints) != 1 || modules[1].Endpoints[0].Method != "GET" || modules[1].Endpoints[0].Path != "/beta/test" {
		t.Fatalf("unexpected endpoints: %+v", modules[1].Endpoints)
	}
	if modules[1].Endpoints[0].ExpectStatus != http.StatusOK || modules[1].Endpoints[0].ExpectBody != "ok" {
		t.Fatalf("unexpected endpoint expectations: %+v", modules[1].Endpoints[0])
	}
	modules[1].Name = "changed"
	modules[1].Endpoints[0].Path = "/changed"
	modules[1].Files[0].Path = "changed"
	modules, err = engine.Modules()
	if err != nil || modules[1].Name != "beta" || modules[1].Endpoints[0].Path != "/beta/test" {
		t.Fatalf("module cache was changed by caller: %+v %v", modules[1], err)
	}
	module, err := engine.Module("alpha")
	if err != nil || module.Path != "example.com/alpha" {
		t.Fatalf("lookup failed: %+v %v", module, err)
	}
	if _, err := engine.Module("missing"); err != ErrModuleNotFound {
		t.Fatalf("expected ErrModuleNotFound, got %v", err)
	}
	if _, err := engine.ReadMarkdown("alpha/README.md"); err != nil {
		t.Fatalf("read markdown: %v", err)
	}
	if _, err := engine.ReadMarkdown("../outside.md"); err == nil {
		t.Fatal("expected path escape to fail")
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	writeFile(t, outside, "outside root")
	link := filepath.Join(root, "alpha", "outside.md")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := engine.ReadMarkdown("alpha/outside.md"); err == nil {
			t.Fatal("expected symlink path escape to fail")
		}
	}
	if _, err := engine.ReadMarkdown("alpha/go.mod"); err != ErrUnsupportedFile {
		t.Fatalf("expected unsupported file error, got %v", err)
	}
}

func TestRunEndpointTests(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/private", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"authenticated":false}`))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusSeeOther)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/root\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "sample", "go.mod"), "module example.com/sample\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "sample", "endpoints.json"), `[
		{"method":"GET","path":"/ok","label":"OK","expect_status":200,"expect_body":"ok"},
		{"method":"GET","path":"/private","label":"Private","expect_status":401,"expect_body":"\"authenticated\":false"},
		{"method":"POST","path":"/redirect","label":"Redirect","expect_status":303},
		{"method":"GET","path":"/ok","label":"Wrong body","expect_status":200,"expect_body":"missing"}
	]`)

	engine := New(Config{Root: root})
	if err := engine.Init(); err != nil {
		t.Fatal(err)
	}
	results, err := engine.RunEndpointTests(context.Background(), "sample", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 4 {
		t.Fatalf("expected 4 results, got %d", len(results))
	}
	for i, want := range []bool{true, true, true, false} {
		if results[i].Passed != want {
			t.Fatalf("result %d passed = %v, want %v (%+v)", i, results[i].Passed, want, results[i])
		}
	}
	if results[2].Status != http.StatusSeeOther {
		t.Fatalf("redirect status = %d", results[2].Status)
	}
	if _, err := engine.RunEndpointTests(context.Background(), "sample", "not-a-url"); err == nil {
		t.Fatal("expected invalid base URL to fail")
	}
}

func TestRepositoryURL(t *testing.T) {
	cases := map[string]string{
		"github.com/SORNISITH/auth-api":     "https://github.com/SORNISITH/auth-api",
		"github.com/SORNISITH/md-engine/v2": "https://github.com/SORNISITH/md-engine",
		"example.com/alpha":                 "",
		"github.com/broken":                 "",
	}
	for input, want := range cases {
		if got := repositoryURL(input); got != want {
			t.Fatalf("repositoryURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInitRequiresRoot(t *testing.T) {
	engine := New(Config{Root: filepath.Join(t.TempDir(), "missing")})
	if err := engine.Init(); err == nil {
		t.Fatal("expected missing root to fail")
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
