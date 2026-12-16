# md-engine

![md-engine](screenshot.png)

## Configuration

```go
docs := mdengine.New(mdengine.Config{
	Root:          ".",
	ReadmeNames:   []string{"README.md"},
	EndpointsFile: "endpoints.json",
})
if err := docs.Init(); err != nil {
	log.Fatal(err)
}
```

### `mdengine.Config`

| Field | Type | Default / Notes |
| --- | --- | --- |
| `Root` | `string` | `"."` (workspace root with `go.mod`) |
| `ReadmeNames` | `[]string` | `[]string{"README.md"}` (case-insensitive) |
| `EndpointsFile` | `string` | `"endpoints.json"` |

### `endpoints.json`

```json
[
  {
    "method": "GET",
    "path": "/api/modules",
    "label": "Module list",
    "description": "List all modules",
    "expect_status": 200,
    "expect_body": "\"auth-api\""
  }
]
```

## API

- `mdengine.New(config Config) *Engine`
- `(e *Engine) Init() error`
- `(e *Engine) Modules() ([]Module, error)`
- `(e *Engine) Module(name string) (Module, error)`
- `(e *Engine) ReadMarkdown(path string) (string, error)`
- `mdengine.RenderMarkdown(source string) (string, error)`
- `(e *Engine) RunEndpointTests(ctx context.Context, name, baseURL string) ([]EndpointTest, error)`

## Demo Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/modules` | List discovered modules (JSON) |
| `GET` | `/api/modules/:name` | Module details, `readme_html`, `tree`, `files`, `endpoints` |
| `GET` | `/api/modules/:name/tests` | Run `endpoints.json` checks |
| `GET` | `/modules/:name` | Rendered module docs page |
