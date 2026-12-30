// Demo of md-engine: go run ./example, then open http://127.0.0.1:8177
package main

import (
	_ "embed"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"

	mdengine "github.com/SORNISITH/md-engine"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

//go:embed index.html
var pageText string

var page = template.Must(template.New("page").Parse(pageText))

// check [Private]: stops the demo on a setup error.
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// seedWorkspace [Private]: creates a small simulated workspace for md-engine to index.
func seedWorkspace(root string) error {
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module demo\n\nrequire (\n\tgithub.com/example/notes-api v0.2.0\n\tgithub.com/example/notes-ui v0.1.0\n)\n"), 0o600); err != nil {
		return err
	}
	notes := filepath.Join(root, "notes-api")
	if err := os.MkdirAll(notes, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(notes, "go.mod"), []byte("module github.com/example/notes-api\n\ngo 1.27\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(notes, "README.md"), []byte("# notes-api: simulated module\n\n```go\nm := notesapi.New(notesapi.Config{Router: r})\n```\n"), 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(notes, "endpoints.json"), []byte(`[{"method":"GET","path":"/sample/health","label":"Health","description":"Simulated endpoint check","expect_status":200,"expect_body":"ok"}]`), 0o600)
}

func main() {
	root, err := os.MkdirTemp("", "md-engine-example-")
	check(err)
	defer os.RemoveAll(root)
	check(seedWorkspace(root))

	r := gin.New()
	check(themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init())
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		c.Header("Content-Type", "text/html; charset=utf-8")
		if err := page.Execute(c.Writer, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
			log.Print(err)
		}
	})
	r.GET("/sample/health", func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	check(mdengine.New(mdengine.Config{Root: root, Router: r, BaseURL: "http://127.0.0.1:8177"}).Init())
	check(r.Run("127.0.0.1:8177"))
}
