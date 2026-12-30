# md-engine: Module docs for Go

**[Example](https://sornisith.github.io/example/md-engine)**

Finds the Go modules in a project and serves their README as HTML with colored code, plus version, file list and endpoints as JSON. It can also call each endpoint and report if it works.

## Configuration

```go
docs := mdengine.New(mdengine.Config{
	Root:    ".",
	Router:  router,
	BaseURL: "http://127.0.0.1:7273",
})
if err := docs.Init(); err != nil {
	log.Fatal(err)
}
```

### `mdengine.Config`

| Field | Type | Default / Notes |
| --- | --- | --- |
| `Root` | `string` | `"."` (folder with `go.mod`) |
| `ReadmeNames` | `[]string` | `["README.md"]` |
| `EndpointsFile` | `string` | `"endpoints.json"` |
| `Render` | `func(source string) (string, error)` | `mdengine.RenderMarkdown`; must return safe HTML |
| `Router` | `gin.IRouter` | set -> mounts routes |
| `Prefix` | `string` | `"/api/modules"` |
| `BaseURL` | `string` | target for `/:name/tests` |
| `TestsMiddleware` | `[]gin.HandlerFunc` | none; e.g. `perms.Require("perm", "manage")` |

### `endpoints.json`

```json
[{"method": "GET", "path": "/api/modules", "label": "Module list", "expect_status": 200, "expect_body": "\"auth-api\""}]
```

## Custom

```go
mdengine.Config{Router: router, Prefix: "/docs", TestsMiddleware: []gin.HandlerFunc{perms.Require("perm", authperm.ActManage)}}
```

Other document type:

```go
mdengine.Config{Root: ".", ReadmeNames: []string{"README.adoc"}, Render: myAsciiDoc} // func(source string) (html string, err error)
```

## API

- `mdengine.New(config Config) *Engine`
- `(e *Engine) Init() error`
- `(e *Engine) RegisterRoutes(router gin.IRouter)`
- `(e *Engine) Modules() ([]Module, error)`
- `(e *Engine) Module(name string) (Module, error)`
- `(e *Engine) ReadMarkdown(path string) (string, error)`
- `(e *Engine) RunEndpointTests(ctx, name, baseURL string) ([]EndpointTest, error)`
- `mdengine.RenderMarkdown(source string) (string, error)` (GFM, colored code: ` ```go `)

## Endpoints

| Method | Path | Returns |
| --- | --- | --- |
| `GET` | `/api/modules` | module list |
| `GET` | `/api/modules/:name` | `readme_html`, `tree`, `files`, `endpoints` |
| `GET` | `/api/modules/:name/tests` | `endpoints.json` results |
