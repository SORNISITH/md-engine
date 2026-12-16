# Initialize md-engine

`md-engine` discovers module folders, reads their version from the root
`go.mod`, and reads/renders each module's `README.md` (case-insensitive) as HTML.

```go
docs := mdengine.New(mdengine.Config{
    Root: ".", // workspace containing module folders and go.mod
    // ReadmeNames is optional; defaults to []string{"README.md"}
})
if err := docs.Init(); err != nil {
    log.Fatal(err)
}

modules, err := docs.Modules()
if err != nil {
    log.Fatal(err)
}
for _, module := range modules {
    log.Println(module.Name, module.Version, module.ReleaseDate, module.ReadmeFile)
    // module.Description -> first README paragraph
    // module.RepoURL      -> https GitHub URL for github.com module paths
    // module.Readme      -> raw Markdown
    // module.ReadmeHTML  -> rendered HTML
    // module.Endpoints   -> []Endpoint{Method, Path, ExpectedStatus, ...}
    // module.Files       -> []FileEntry{Path, Dir, Size}
    // module.Tree        -> ASCII source tree
}

// Call every endpoint and compare it with its expected result.
results, err := docs.RunEndpointTests(ctx, "auth-api", "http://127.0.0.1:7273")
if err != nil {
    log.Fatal(err)
}
for _, result := range results {
    log.Println(result.Passed, result.Method, result.Path, result.Status, result.Detail)
}

// Look up one module and its rendered README.
module, err := docs.Module("auth-api")
if err != nil {
    log.Fatal(err)
}
_ = module.ReadmeHTML

// Read any .md file inside Root safely (paths cannot escape Root).
markdown, err := docs.ReadMarkdown("auth-api/README.md")
if err != nil {
    log.Fatal(err)
}
html, err := mdengine.RenderMarkdown(markdown)
if err != nil {
    log.Fatal(err)
}
_ = html
```

## Module folder requirements

A folder is treated as a module when it contains `go.mod`. Each module may have a
`README.md` or `readme.md`. The displayed version comes from the matching
`require` entry in the root `go.mod`; modules without a root requirement show
`local`.

## Demo API endpoints

The demo app mounts the engine and exposes:

- `GET /api/modules` — list with `name`, `version`, `path`, `repo_url`,
  `release_date`, `description`, and `file_count`
- `GET /api/modules/:name` — module details including rendered `readme_html`,
  ASCII `tree`, and `files`
- `GET /modules/:name` — module documentation page (README + source structure
  + clickable test endpoints + automatic endpoint test results)
- `GET /api/modules/:name/tests` — runs every endpoint and returns
  `{name, version, total, passed, failed, results}`

Each module defines clickable routes and their expected test results in
`endpoints.json`:

```json
[
  {
    "method": "GET",
    "path": "/auth/login",
    "label": "Login page",
    "description": "Sign in",
    "expect_status": 200,
    "expect_body": "Sign in"
  },
  {
    "method": "GET",
    "path": "/api/profile",
    "label": "Protected profile",
    "expect_status": 401,
    "expect_body": "\"authenticated\":false"
  }
]
```

`expect_status` defaults to `200`. `expect_body` is optional and checks that the
response body contains that text. Redirects are not followed during tests, so a
route returning `303` can expect `303`.

The engine exposes endpoints as `module.Endpoints` (`Method`, `Path`, `Label`,
`Description`, `ExpectStatus`, `ExpectBody`) and includes them in
`/api/modules/:name` as `endpoints`.
