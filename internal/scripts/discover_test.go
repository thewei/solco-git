package scripts

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverNestedMonorepoInheritsLockfileAndSkipsNodeModules(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\n")
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"monorepo","scripts":{"build":"turbo build","dev":"turbo dev","lint":"eslint ."}}`)
	writeFile(t, filepath.Join(root, "apps", "web", "package.json"), `{"name":"@acme/web","scripts":{"dev":"vite","test":"vitest"}}`)
	writeFile(t, filepath.Join(root, "apps", "api", "Makefile"), ".PHONY: run test\nrun:\n\tgo run ./cmd/api\ntest:\n\tgo test ./...\n")
	writeFile(t, filepath.Join(root, "services", "worker", "justfile"), "start:\n\tcargo run\n")
	writeFile(t, filepath.Join(root, "node_modules", "dep", "package.json"), `{"name":"dep","scripts":{"evil":"echo no"}}`)
	writeFile(t, filepath.Join(root, "dist", "package.json"), `{"name":"dist","scripts":{"ignored":"echo no"}}`)

	ws := Discover(root)
	if len(ws.Groups) != 4 {
		t.Fatalf("expected 4 groups (root, apps/api, apps/web, services/worker), got %d: %+v", len(ws.Groups), ws.Groups)
	}
	if ws.Groups[0].RelDir != "." || ws.Groups[0].DisplayName() != "Root" {
		t.Fatalf("root must come first: %+v", ws.Groups[0])
	}
	// dev should be prioritized ahead of build & lint
	if got := ws.Groups[0].Scripts[0].Name; got != "dev" {
		t.Errorf("expected dev first, got %q", got)
	}
	if got := ws.Groups[0].Scripts[0].Command; got != "pnpm run dev" {
		t.Errorf("expected pnpm run dev, got %q", got)
	}

	// apps/web inherits pnpm from repo root
	var web Group
	for _, g := range ws.Groups {
		if g.RelDir == "apps/web" {
			web = g
		}
	}
	if web.PackageName != "@acme/web" || len(web.Scripts) != 2 {
		t.Fatalf("apps/web group: %+v", web)
	}
	if web.Scripts[0].Command != "pnpm run dev" || web.Scripts[0].TabLabel() != "web: dev" {
		t.Errorf("nested script command/label: cmd=%q label=%q", web.Scripts[0].Command, web.Scripts[0].TabLabel())
	}

	// node_modules and dist must never appear
	for _, g := range ws.Groups {
		if g.RelDir == "node_modules/dep" || g.RelDir == "dist" {
			t.Errorf("ignored dir leaked: %+v", g)
		}
	}
}

func TestDiscoverRespectsPackageManagerFieldAndTaskfile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "package.json"), `{"packageManager":"bun@1.2.0","scripts":{"dev":"bun --hot index.ts"}}`)
	writeFile(t, filepath.Join(root, "Taskfile.yml"), "version: '3'\ntasks:\n  deploy:\n    cmds:\n      - echo deploy\n  _internal:\n    cmds:\n      - echo skip\n")

	ws := Discover(root)
	if len(ws.Groups) != 1 || len(ws.Groups[0].Scripts) != 2 {
		t.Fatalf("expected 1 group with 2 scripts, got %+v", ws.Groups)
	}
	if ws.Groups[0].Scripts[0].Command != "bun run dev" {
		t.Errorf("packageManager bun: got %q", ws.Groups[0].Scripts[0].Command)
	}
	if ws.Groups[0].Scripts[1].Command != "task deploy" {
		t.Errorf("Taskfile deploy: got %q", ws.Groups[0].Scripts[1].Command)
	}
}
