// Package mdengine:
//
//	docs := mdengine.New(mdengine.Config{Root: ".", Router: r, BaseURL: "http://127.0.0.1:7273"})
//	err := docs.Init()
//	mods, _ := docs.Modules()
//	html, _ := mdengine.RenderMarkdown("# hi")
package mdengine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
)

// ErrModuleNotFound [Public]: returned when a requested module does not exist.
var ErrModuleNotFound = errors.New("module not found")

// ErrUnsupportedFile [Public]: returned when ReadMarkdown is not given a .md or README file.
var ErrUnsupportedFile = errors.New("md-engine: only .md files are supported")

// Config [Public]: settings and dependencies.
type Config struct {
	Root          string   // "."
	ReadmeNames   []string // []string{"README.md"}
	EndpointsFile string   // "endpoints.json"
	// Render: mdengine.RenderMarkdown (default) -> README source to safe HTML
	Render func(source string) (string, error)

	// Router: r -> Init mounts GET {Prefix}, {Prefix}/:name, {Prefix}/:name/tests
	Router gin.IRouter
	// Prefix: "/api/modules" (default)
	Prefix string
	// BaseURL: "http://127.0.0.1:7273" -> target of {Prefix}/:name/tests
	BaseURL string
	// TestsMiddleware: []gin.HandlerFunc{perms.Require("perm", "manage")} -> guards {Prefix}/:name/tests
	TestsMiddleware []gin.HandlerFunc
}

// FileEntry [Public]: one file or folder of a module.
type FileEntry struct {
	Path string
	Dir  bool
	Size int64
}

// Endpoint [Public]: one endpoint and its expected result.
type Endpoint struct {
	Method       string `json:"method"`
	Path         string `json:"path"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	ExpectStatus int    `json:"expect_status,omitempty"`
	ExpectBody   string `json:"expect_body,omitempty"`
}

// EndpointTest [Public]: result of one endpoint test.
type EndpointTest struct {
	Method         string `json:"method"`
	Path           string `json:"path"`
	Label          string `json:"label"`
	ExpectedStatus int    `json:"expected_status"`
	ExpectedBody   string `json:"expected_body,omitempty"`
	Status         int    `json:"status"`
	Passed         bool   `json:"passed"`
	Detail         string `json:"detail"`
}

// Module [Public]: one module with its version, README and files.
type Module struct {
	Name        string
	Path        string
	RepoURL     string
	Version     string
	ReleaseDate string
	// Deprecated: always empty.
	Description string
	Dir         string
	ReadmeFile  string
	Readme      string
	ReadmeHTML  string
	Endpoints   []Endpoint
	Files       []FileEntry
	Tree        string
}

// Engine [Public]: docs module.
type Engine struct {
	Config
	root     string
	versions map[string]string
	mu       sync.Mutex
	cached   []Module
}

// New [Public]: creates the engine.
func New(config Config) *Engine {
	if strings.TrimSpace(config.Root) == "" {
		config.Root = "."
	}
	if len(config.ReadmeNames) == 0 {
		config.ReadmeNames = []string{"README.md"}
	}
	if strings.TrimSpace(config.EndpointsFile) == "" {
		config.EndpointsFile = "endpoints.json"
	}
	if config.Render == nil {
		config.Render = RenderMarkdown
	}
	return &Engine{Config: config}
}

// Init [Public]: checks the root folder and mounts the routes.
func (e *Engine) Init() error {
	info, err := os.Stat(e.Config.Root)
	if err != nil {
		return fmt.Errorf("md-engine: root: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("md-engine: root %q is not a directory", e.Config.Root)
	}
	abs, err := filepath.Abs(e.Config.Root)
	if err != nil {
		return err
	}
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	versions := map[string]string{}
	if loadedVersions, err := readRequiredVersions(filepath.Join(abs, "go.mod")); err == nil {
		versions = loadedVersions
	}
	e.mu.Lock()
	e.root = abs
	e.versions = versions
	e.cached = nil
	e.mu.Unlock()
	if e.Router != nil {
		e.RegisterRoutes(e.Router)
	}
	return nil
}

// Modules [Public]: returns all modules under Root.
func (e *Engine) Modules() ([]Module, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.root == "" {
		return nil, errors.New("md-engine: call Init before using Engine")
	}
	if e.cached != nil {
		return cloneModules(e.cached), nil
	}
	entries, err := os.ReadDir(e.root)
	if err != nil {
		return nil, err
	}
	modules := make([]Module, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(e.root, entry.Name())
		modulePath, ok := readModulePath(filepath.Join(dir, "go.mod"))
		if !ok {
			continue
		}
		name := modulePath
		if slash := strings.LastIndexByte(name, '/'); slash >= 0 {
			name = name[slash+1:]
		}
		version := e.versions[modulePath]
		if version == "" {
			version = "local"
		}
		module := Module{
			Name:        name,
			Path:        modulePath,
			RepoURL:     repositoryURL(modulePath),
			Version:     version,
			ReleaseDate: resolveReleaseDate(e.root, entry.Name(), version),
			Dir:         entry.Name(),
		}
		if readmePath := findReadme(dir, e.Config.ReadmeNames); readmePath != "" {
			relative, relErr := filepath.Rel(e.root, readmePath)
			if relErr == nil {
				relative = filepath.ToSlash(relative)
			}
			module.ReadmeFile = relative
			if raw, readErr := e.ReadMarkdown(readmePath); readErr == nil {
				module.Readme = raw
				if rendered, renderErr := e.Config.Render(raw); renderErr == nil {
					module.ReadmeHTML = rendered
				}
			}
		}
		module.Endpoints = readEndpoints(filepath.Join(dir, e.Config.EndpointsFile))
		files, lines := scanModuleFiles(dir)
		module.Files = files
		if len(lines) > 0 {
			module.Tree = module.Dir + "/\n" + strings.Join(lines, "\n")
		} else {
			module.Tree = module.Dir + "/"
		}
		modules = append(modules, module)
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].Name < modules[j].Name })
	e.cached = modules
	return cloneModules(modules), nil
}

// cloneModules [Private]: copies the module list.
func cloneModules(modules []Module) []Module {
	cloned := append([]Module(nil), modules...)
	for i := range cloned {
		cloned[i].Endpoints = append([]Endpoint(nil), modules[i].Endpoints...)
		cloned[i].Files = append([]FileEntry(nil), modules[i].Files...)
	}
	return cloned
}

// Module [Public]: returns one module by name or path.
func (e *Engine) Module(name string) (Module, error) {
	modules, err := e.Modules()
	if err != nil {
		return Module{}, err
	}
	for _, module := range modules {
		if strings.EqualFold(module.Name, name) || strings.EqualFold(module.Path, name) || strings.EqualFold(module.Dir, name) {
			return module, nil
		}
	}
	return Module{}, ErrModuleNotFound
}

// ReadMarkdown [Public]: reads a .md or README file inside Root.
func (e *Engine) ReadMarkdown(path string) (string, error) {
	if e.root == "" {
		return "", errors.New("md-engine: call Init before using Engine")
	}
	isReadme := slices.ContainsFunc(e.Config.ReadmeNames, func(name string) bool { return strings.EqualFold(name, filepath.Base(path)) })
	if !isReadme && !strings.EqualFold(filepath.Ext(path), ".md") {
		return "", ErrUnsupportedFile
	}
	resolved := path
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(e.root, resolved)
	}
	resolved, err := filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	resolved, err = filepath.EvalSymlinks(resolved)
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(e.root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("md-engine: path escapes root")
	}
	content, err := os.ReadFile(resolved)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// codeStyle [Private]: light code colors without a background.
var codeStyle = chroma.MustNewStyle("md-engine", chroma.StyleEntries{
	chroma.Comment:       "#6b6b6b",
	chroma.Keyword:       "#1f5fa8",
	chroma.NameFunction:  "#6f42c1",
	chroma.NameBuiltin:   "#6f42c1",
	chroma.NameTag:       "#1f5fa8",
	chroma.NameAttribute: "#6f42c1",
	chroma.LiteralString: "#1a7f37",
	chroma.LiteralNumber: "#9a6700",
})

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM, highlighting.NewHighlighting(highlighting.WithCustomStyle(codeStyle))))

// RenderMarkdown [Public]: converts Markdown source to HTML.
func RenderMarkdown(source string) (string, error) {
	var output bytes.Buffer
	if err := markdown.Convert([]byte(source), &output); err != nil {
		return "", err
	}
	return output.String(), nil
}

// RunEndpointTests [Public]: calls each configured endpoint and checks its response.
func (e *Engine) RunEndpointTests(ctx context.Context, name, baseURL string) ([]EndpointTest, error) {
	module, err := e.Module(name)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("md-engine: invalid test base URL %q", baseURL)
	}
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	results := make([]EndpointTest, 0, len(module.Endpoints))
	for _, endpoint := range module.Endpoints {
		expected := endpoint.ExpectStatus
		if expected <= 0 {
			expected = http.StatusOK
		}
		test := EndpointTest{
			Method:         endpoint.Method,
			Path:           endpoint.Path,
			Label:          endpoint.Label,
			ExpectedStatus: expected,
			ExpectedBody:   endpoint.ExpectBody,
		}
		if !strings.HasPrefix(endpoint.Path, "/") || strings.HasPrefix(endpoint.Path, "//") {
			test.Detail = "path must start with a single /"
			results = append(results, test)
			continue
		}
		request, err := http.NewRequestWithContext(ctx, endpoint.Method, base.Scheme+"://"+base.Host+endpoint.Path, nil)
		if err != nil {
			test.Detail = err.Error()
			results = append(results, test)
			continue
		}
		response, err := client.Do(request)
		if err != nil {
			test.Detail = err.Error()
			results = append(results, test)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		_ = response.Body.Close()
		test.Status = response.StatusCode
		switch {
		case readErr != nil:
			test.Detail = "read response: " + readErr.Error()
		case response.StatusCode != expected:
			test.Detail = fmt.Sprintf("expected %d, got %d", expected, response.StatusCode)
		case endpoint.ExpectBody != "" && !bytes.Contains(body, []byte(endpoint.ExpectBody)):
			test.Detail = fmt.Sprintf("body does not contain %q", endpoint.ExpectBody)
		default:
			test.Passed = true
			test.Detail = fmt.Sprintf("%d %s", response.StatusCode, http.StatusText(response.StatusCode))
		}
		results = append(results, test)
	}
	return results, nil
}

// readEndpoints [Private]: reads an endpoints.json file.
func readEndpoints(path string) []Endpoint {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var endpoints []Endpoint
	if err := json.Unmarshal(content, &endpoints); err != nil {
		return nil
	}
	valid := endpoints[:0]
	for _, endpoint := range endpoints {
		if strings.TrimSpace(endpoint.Path) == "" {
			continue
		}
		if strings.TrimSpace(endpoint.Method) == "" {
			endpoint.Method = "GET"
		}
		endpoint.Method = strings.ToUpper(strings.TrimSpace(endpoint.Method))
		if strings.TrimSpace(endpoint.Label) == "" {
			endpoint.Label = endpoint.Path
		}
		if endpoint.ExpectStatus <= 0 {
			endpoint.ExpectStatus = http.StatusOK
		}
		valid = append(valid, endpoint)
	}
	return valid
}

// repositoryURL [Private]: builds a GitHub URL from a module path.
func repositoryURL(modulePath string) string {
	const prefix = "github.com/"
	if !strings.HasPrefix(modulePath, prefix) {
		return ""
	}
	parts := strings.Split(strings.TrimPrefix(modulePath, prefix), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	return "https://github.com/" + parts[0] + "/" + parts[1]
}

// findReadme [Private]: returns the README path of a folder.
func findReadme(dir string, names []string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, wanted := range names {
			if strings.EqualFold(entry.Name(), wanted) {
				return filepath.Join(dir, entry.Name())
			}
		}
	}
	return ""
}

var pseudoVersionPattern = regexp.MustCompile(`-(\d{14})-[0-9a-fA-F]{12}$`)

// resolveReleaseDate [Private]: returns the date from the version, git or file times.
func resolveReleaseDate(root, dirName, version string) string {
	if match := pseudoVersionPattern.FindStringSubmatch(version); len(match) == 2 {
		if parsed, err := time.Parse("20060102150405", match[1]); err == nil {
			return parsed.Format("2006-01-02 15:04")
		}
	}
	cmd := exec.Command("git", "log", "-1", "--format=%cI", "--", dirName)
	cmd.Dir = root
	if output, err := cmd.Output(); err == nil {
		if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(string(output))); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	var latest time.Time
	dir := filepath.Join(root, dirName)
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if info, statErr := entry.Info(); statErr == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
		return nil
	})
	if !latest.IsZero() {
		return latest.Format("2006-01-02")
	}
	return ""
}

// scanModuleFiles [Private]: returns the files and the tree of a folder.
func scanModuleFiles(dir string) ([]FileEntry, []string) {
	var files []FileEntry
	var lines []string
	var walk func(absDir, relDir, prefix string)
	walk = func(absDir, relDir, prefix string) {
		dirEntries, err := os.ReadDir(absDir)
		if err != nil {
			return
		}
		visible := make([]os.DirEntry, 0, len(dirEntries))
		for _, entry := range dirEntries {
			if entry.IsDir() {
				name := entry.Name()
				if name == ".git" || name == "node_modules" || name == "vendor" {
					continue
				}
			}
			visible = append(visible, entry)
		}
		for index, entry := range visible {
			isLast := index == len(visible)-1
			branch := "├── "
			childPrefix := prefix + "│   "
			if isLast {
				branch = "└── "
				childPrefix = prefix + "    "
			}
			relPath := entry.Name()
			if relDir != "" {
				relPath = relDir + "/" + entry.Name()
			}
			if entry.IsDir() {
				files = append(files, FileEntry{Path: relPath, Dir: true})
				lines = append(lines, prefix+branch+entry.Name()+"/")
				walk(filepath.Join(absDir, entry.Name()), relPath, childPrefix)
				continue
			}
			var size int64
			if info, statErr := entry.Info(); statErr == nil {
				size = info.Size()
			}
			files = append(files, FileEntry{Path: relPath, Dir: false, Size: size})
			lines = append(lines, prefix+branch+entry.Name())
		}
	}
	walk(dir, "", "")
	return files, lines
}

// readModulePath [Private]: reads the module path from go.mod.
func readModulePath(path string) (string, bool) {
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], `"`), true
		}
	}
	return "", false
}

// readRequiredVersions [Private]: reads the required versions from go.mod.
func readRequiredVersions(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	versions := map[string]string{}
	scanner := bufio.NewScanner(file)
	inRequire := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if comment := strings.Index(line, "//"); comment >= 0 {
			line = strings.TrimSpace(line[:comment])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "require (") {
			inRequire = true
			continue
		}
		if inRequire {
			if line == ")" {
				inRequire = false
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				versions[fields[0]] = fields[1]
			}
			continue
		}
		if strings.HasPrefix(line, "require ") {
			fields := strings.Fields(strings.TrimPrefix(line, "require "))
			if len(fields) >= 2 {
				versions[fields[0]] = fields[1]
			}
		}
	}
	return versions, scanner.Err()
}
