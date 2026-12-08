// Package scripts discovers runnable project scripts across a repository
// workspace, including nested directories in monorepos (package.json scripts,
// Makefile targets, justfile recipes, Taskfile.yml tasks, composer.json
// scripts). Discovery is strictly read-only and bounded in depth, directory
// count, and file size.
package scripts

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxDepth         = 4
	maxDirsVisited   = 400
	maxFileBytes     = 256 << 10 // 256 KiB
	maxScriptsPerDir = 64
	maxTotalScripts  = 240
	maxNameLen       = 80
)

// Script is one discovered runnable workspace script.
type Script struct {
	ID          string // stable identity: relDir::source::name
	Name        string // script/target name, e.g. "dev"
	RelDir      string // "." for repo root, or "apps/web" (slash-normalized)
	Dir         string // absolute working directory
	PackageName string // optional package.json "name"
	Command     string // exact command line to send, e.g. "pnpm run dev"
	Body        string // underlying script body when available, e.g. "vite"
	Source      string // "package.json", "Makefile", "justfile", "Taskfile.yml", "composer.json"
}

// TabLabel returns a concise label suitable for a terminal tab.
func (s Script) TabLabel() string {
	if s.RelDir == "" || s.RelDir == "." {
		return s.Name
	}
	return filepath.Base(s.RelDir) + ": " + s.Name
}

// Group holds all scripts discovered in one workspace directory.
type Group struct {
	RelDir      string
	Dir         string
	PackageName string
	Runner      string // primary runner hint for display, e.g. "pnpm", "bun", "make"
	Scripts     []Script
}

// DisplayName returns the group's human label ("Root" for ".", otherwise relDir).
func (g Group) DisplayName() string {
	if g.RelDir == "" || g.RelDir == "." {
		return "Root"
	}
	return g.RelDir
}

// Workspace holds the grouped scripts discovered under a repository root.
type Workspace struct {
	Root   string
	Groups []Group
	Total  int
}

// skippedDirs are build outputs, caches, and dependency trees never walked.
var skippedDirs = map[string]bool{
	".git":          true,
	"node_modules":  true,
	"vendor":        true,
	"dist":          true,
	"build":         true,
	"out":           true,
	"target":        true,
	"coverage":      true,
	"Pods":          true,
	"DerivedData":   true,
	"__pycache__":   true,
	"venv":          true,
	".venv":         true,
	".next":         true,
	".nuxt":         true,
	".output":       true,
	".turbo":        true,
	".cache":        true,
	".svelte-kit":   true,
	".parcel-cache": true,
	".vite":         true,
	".gradle":       true,
	".idea":         true,
	".vscode":       true,
}

// Discover walks root (bounded by depth and directory count) and returns all
// discovered script groups sorted with root first, then nested paths.
func Discover(root string) Workspace {
	ws := Workspace{Root: root}
	if root == "" {
		return ws
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ws
	}
	cleanRoot := filepath.Clean(root)
	visited := 0
	var groups []Group

	_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || !d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(cleanRoot, path)
		if err != nil {
			return filepath.SkipDir
		}
		rel = filepath.ToSlash(rel)
		if rel != "." {
			name := d.Name()
			if skippedDirs[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			depth := strings.Count(rel, "/") + 1
			if depth > maxDepth {
				return filepath.SkipDir
			}
		}
		visited++
		if visited > maxDirsVisited {
			return fs.SkipAll
		}
		if ws.Total >= maxTotalScripts {
			return fs.SkipAll
		}

		g := scanDir(cleanRoot, path, rel, maxTotalScripts-ws.Total)
		if len(g.Scripts) > 0 {
			groups = append(groups, g)
			ws.Total += len(g.Scripts)
		}
		return nil
	})

	sort.Slice(groups, func(i, j int) bool {
		if groups[i].RelDir == "." {
			return true
		}
		if groups[j].RelDir == "." {
			return false
		}
		return groups[i].RelDir < groups[j].RelDir
	})
	ws.Groups = groups
	return ws
}

func scanDir(repoRoot, dir, rel string, budget int) Group {
	limit := min(maxScriptsPerDir, budget)
	if limit <= 0 {
		return Group{}
	}
	g := Group{RelDir: rel, Dir: dir}
	seen := map[string]bool{}
	add := func(items []Script, runner string) {
		if len(items) > 0 && g.Runner == "" && runner != "" {
			g.Runner = runner
		}
		for _, sc := range items {
			key := sc.Source + "::" + sc.Name
			if sc.Name == "" || sc.Command == "" || seen[key] {
				continue
			}
			seen[key] = true
			g.Scripts = append(g.Scripts, sc)
			if len(g.Scripts) >= limit {
				return
			}
		}
	}

	pkgScripts, pkgName, pkgRunner := detectPackageJSON(repoRoot, dir, rel)
	if pkgName != "" {
		g.PackageName = pkgName
	}
	add(pkgScripts, pkgRunner)
	add(detectMakefile(dir, rel), "make")
	add(detectJustfile(dir, rel), "just")
	add(detectTaskfile(dir, rel), "task")
	add(detectComposerJSON(dir, rel), "composer")
	return g
}

// scriptPriority puts the most frequently used lifecycle scripts first.
var scriptPriority = map[string]int{
	"dev":       1,
	"start":     2,
	"serve":     3,
	"watch":     4,
	"preview":   5,
	"build":     6,
	"test":      7,
	"lint":      8,
	"typecheck": 9,
	"check":     10,
	"format":    11,
}

func sortScriptNames(names []string) {
	sort.Slice(names, func(i, j int) bool {
		pi, pj := scriptPriority[names[i]], scriptPriority[names[j]]
		switch {
		case pi > 0 && pj > 0 && pi != pj:
			return pi < pj
		case pi > 0 && pj == 0:
			return true
		case pi == 0 && pj > 0:
			return false
		default:
			return names[i] < names[j]
		}
	})
}

func detectPackageJSON(repoRoot, dir, rel string) ([]Script, string, string) {
	data, err := readBounded(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil, "", ""
	}
	var doc struct {
		Name           string            `json:"name"`
		PackageManager string            `json:"packageManager"`
		Scripts        map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Scripts) == 0 {
		return nil, strings.TrimSpace(doc.Name), ""
	}

	runnerCmd, runnerLabel := detectNodeRunner(repoRoot, dir, doc.PackageManager)
	names := make([]string, 0, len(doc.Scripts))
	for name := range doc.Scripts {
		if validScriptName(name) {
			names = append(names, name)
		}
	}
	sortScriptNames(names)

	out := make([]Script, 0, len(names))
	for _, name := range names {
		out = append(out, Script{
			ID:          rel + "::package.json::" + name,
			Name:        name,
			RelDir:      rel,
			Dir:         dir,
			PackageName: strings.TrimSpace(doc.Name),
			Command:     runnerCmd + " " + name,
			Body:        strings.TrimSpace(doc.Scripts[name]),
			Source:      "package.json",
		})
	}
	return out, strings.TrimSpace(doc.Name), runnerLabel
}

// detectNodeRunner picks bun/pnpm/yarn/npm from packageManager or lockfiles,
// walking up from dir to repoRoot so nested workspace packages inherit the
// monorepo's lockfile manager.
func detectNodeRunner(repoRoot, dir, pkgMgr string) (cmd, label string) {
	if pm := strings.ToLower(strings.TrimSpace(pkgMgr)); pm != "" {
		switch {
		case strings.HasPrefix(pm, "bun@") || pm == "bun":
			return "bun run", "bun"
		case strings.HasPrefix(pm, "pnpm@") || pm == "pnpm":
			return "pnpm run", "pnpm"
		case strings.HasPrefix(pm, "yarn@") || pm == "yarn":
			return "yarn", "yarn"
		case strings.HasPrefix(pm, "npm@") || pm == "npm":
			return "npm run", "npm"
		}
	}
	cur := filepath.Clean(dir)
	stop := filepath.Clean(repoRoot)
	for {
		switch {
		case exists(filepath.Join(cur, "bun.lock")), exists(filepath.Join(cur, "bun.lockb")):
			return "bun run", "bun"
		case exists(filepath.Join(cur, "pnpm-lock.yaml")), exists(filepath.Join(cur, "pnpm-workspace.yaml")):
			return "pnpm run", "pnpm"
		case exists(filepath.Join(cur, "yarn.lock")):
			return "yarn", "yarn"
		case exists(filepath.Join(cur, "package-lock.json")):
			return "npm run", "npm"
		}
		if cur == stop {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "npm run", "npm"
}

var (
	makefileTargetRe = regexp.MustCompile(`^([^.#%\s][^:=\t%]*?)\s*::?(?:\s|$)`)
	justRecipeRe     = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9_-]*)(?:\s[^:]*)?:(?:\s|$)`)
	taskfileKeyRe    = regexp.MustCompile(`^  ([a-zA-Z0-9][a-zA-Z0-9_.:-]*)\s*:\s*(?:#.*)?$`)
)

func detectMakefile(dir, rel string) []Script {
	for _, name := range []string{"Makefile", "makefile", "GNUmakefile"} {
		if data, err := readBounded(filepath.Join(dir, name)); err == nil {
			return parseColonTargets(string(data), dir, rel, "make ", "Makefile", makefileTargetRe)
		}
	}
	return nil
}

func detectJustfile(dir, rel string) []Script {
	for _, name := range []string{"justfile", "Justfile"} {
		if data, err := readBounded(filepath.Join(dir, name)); err == nil {
			return parseColonTargets(string(data), dir, rel, "just ", "justfile", justRecipeRe)
		}
	}
	return nil
}

func parseColonTargets(text, dir, rel, runner, source string, re *regexp.Regexp) []Script {
	var out []Script
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || line[0] == '\t' || line[0] == '#' || line[0] == ' ' {
			continue
		}
		match := re.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		name := strings.TrimSpace(match[1])
		if !validScriptName(name) || strings.Contains(name, "$") || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, Script{
			ID:      rel + "::" + source + "::" + name,
			Name:    name,
			RelDir:  rel,
			Dir:     dir,
			Command: runner + name,
			Source:  source,
		})
		if len(out) >= maxScriptsPerDir {
			break
		}
	}
	return out
}

func detectTaskfile(dir, rel string) []Script {
	for _, name := range []string{"Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml"} {
		data, err := readBounded(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var out []Script
		inTasks := false
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimRight(line, "\r")
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				inTasks = trimmed == "tasks:"
				continue
			}
			if !inTasks {
				continue
			}
			if m := taskfileKeyRe.FindStringSubmatch(line); m != nil {
				taskName := m[1]
				if validScriptName(taskName) && !strings.HasPrefix(taskName, "_") {
					out = append(out, Script{
						ID:      rel + "::" + name + "::" + taskName,
						Name:    taskName,
						RelDir:  rel,
						Dir:     dir,
						Command: "task " + taskName,
						Source:  name,
					})
				}
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func detectComposerJSON(dir, rel string) []Script {
	data, err := readBounded(filepath.Join(dir, "composer.json"))
	if err != nil {
		return nil
	}
	var doc struct {
		Name    string         `json:"name"`
		Scripts map[string]any `json:"scripts"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Scripts) == 0 {
		return nil
	}
	names := make([]string, 0, len(doc.Scripts))
	for name := range doc.Scripts {
		if validScriptName(name) && !strings.HasPrefix(name, "@") {
			names = append(names, name)
		}
	}
	sortScriptNames(names)
	out := make([]Script, 0, len(names))
	for _, name := range names {
		body := ""
		if s, ok := doc.Scripts[name].(string); ok {
			body = strings.TrimSpace(s)
		}
		out = append(out, Script{
			ID:          rel + "::composer.json::" + name,
			Name:        name,
			RelDir:      rel,
			Dir:         dir,
			PackageName: strings.TrimSpace(doc.Name),
			Command:     "composer run " + name,
			Body:        body,
			Source:      "composer.json",
		})
	}
	return out
}

func validScriptName(name string) bool {
	if name == "" || len(name) > maxNameLen {
		return false
	}
	for _, r := range name {
		switch {
		case r <= ' ', r >= 0x7f:
			return false
		case r == '/' || r == '\\' || r == '$' || r == ';' || r == '&' || r == '|' || r == '>' || r == '<' || r == '`' || r == '"' || r == '\'':
			return false
		}
	}
	return true
}

func readBounded(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, maxFileBytes+1)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	if n > maxFileBytes {
		n = maxFileBytes
	}
	return buf[:n], nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
