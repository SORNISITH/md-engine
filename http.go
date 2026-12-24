package mdengine

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes [Public]: mounts the routes under Config.Prefix.
func (e *Engine) RegisterRoutes(router gin.IRouter) {
	g := router.Group(e.prefix())
	g.GET("", e.listHandler)
	g.GET("/:name", e.moduleHandler)
	g.Group("", e.TestsMiddleware...).GET("/:name/tests", e.testsHandler)
}

// prefix [Private]: returns the clean route prefix.
func (e *Engine) prefix() string {
	p := "/" + strings.Trim(strings.TrimSpace(e.Prefix), "/")
	if p == "/" {
		return "/api/modules"
	}
	return p
}

// listHandler [Route]: GET /api/modules
func (e *Engine) listHandler(c *gin.Context) {
	modules, err := e.Modules()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	items := make([]gin.H, 0, len(modules))
	for _, m := range modules {
		items = append(items, gin.H{
			"name": m.Name, "version": m.Version, "path": m.Path,
			"repo_url": m.RepoURL, "release_date": m.ReleaseDate,
			"description": m.Description, "file_count": len(m.Files),
		})
	}
	c.JSON(http.StatusOK, items)
}

// moduleHandler [Route]: GET /api/modules/:name
func (e *Engine) moduleHandler(c *gin.Context) {
	m, ok := e.lookup(c)
	if !ok {
		return
	}
	files := make([]gin.H, 0, len(m.Files))
	for _, f := range m.Files {
		files = append(files, gin.H{"path": f.Path, "dir": f.Dir, "size": f.Size})
	}
	endpoints := make([]gin.H, 0, len(m.Endpoints))
	for _, ep := range m.Endpoints {
		endpoints = append(endpoints, gin.H{
			"method": ep.Method, "path": ep.Path, "label": ep.Label, "description": ep.Description,
			"expect_status": ep.ExpectStatus, "expect_body": ep.ExpectBody,
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"name": m.Name, "version": m.Version, "path": m.Path,
		"repo_url": m.RepoURL, "release_date": m.ReleaseDate,
		"description": m.Description, "readme_file": m.ReadmeFile,
		"readme_html": m.ReadmeHTML, "tree": m.Tree,
		"files": files, "endpoints": endpoints,
	})
}

// testsHandler [Route]: GET /api/modules/:name/tests
func (e *Engine) testsHandler(c *gin.Context) {
	m, ok := e.lookup(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	results, err := e.RunEndpointTests(ctx, m.Name, e.BaseURL)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	passed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"name": m.Name, "version": m.Version,
		"total": len(results), "passed": passed, "failed": len(results) - passed,
		"results": results,
	})
}

// lookup [Private]: finds the module from the URL or replies with an error.
func (e *Engine) lookup(c *gin.Context) (Module, bool) {
	m, err := e.Module(c.Param("name"))
	if errors.Is(err, ErrModuleNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "module not found"})
		return m, false
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return m, false
	}
	return m, true
}
