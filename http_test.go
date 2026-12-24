package mdengine

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/root\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "alpha", "go.mod"), "module example.com/alpha\n\ngo 1.27.3\n")
	writeFile(t, filepath.Join(root, "alpha", "README.md"), "# Alpha\n")
	r := gin.New()
	if err := New(Config{Root: root, Router: r, Prefix: "/docs",
		TestsMiddleware: []gin.HandlerFunc{func(c *gin.Context) { c.AbortWithStatus(http.StatusForbidden) }}}).Init(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/docs": 200, "/docs/alpha": 200, "/docs/missing": 404, "/docs/alpha/tests": 403} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != want {
			t.Fatalf("%s = %d, want %d", path, w.Code, want)
		}
		if path == "/docs/alpha" && !strings.Contains(w.Body.String(), `\u003ch1\u003eAlpha`) {
			t.Fatalf("readme missing: %s", w.Body.String())
		}
	}
}
