package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func walkGoFiles(t *testing.T, includeTests bool, fn func(rel string, fset *token.FileSet, f *ast.File, src string)) {
	t.Helper()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "build" || name == "vendor" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if !includeTests && strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, raw, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		fn(filepath.ToSlash(path), fset, f, string(raw))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestArchNoSolcoImport(t *testing.T) {
	walkGoFiles(t, true, func(rel string, _ *token.FileSet, f *ast.File, _ string) {
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(p, "wh-studio/solco") && !strings.Contains(p, "solco-git") {
				t.Errorf("%s imports forbidden package %q", rel, p)
			}
		}
	})
}

func TestArchPackageBoundaries(t *testing.T) {
	walkGoFiles(t, true, func(rel string, _ *token.FileSet, f *ast.File, _ string) {
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			switch {
			case strings.HasPrefix(rel, "internal/lsp/"):
				if strings.HasPrefix(p, "github.com/egoist/mygo") || strings.Contains(p, "internal/herdr") {
					t.Errorf("%s violates LSP boundary by importing %q", rel, p)
				}
			case strings.HasPrefix(rel, "internal/settings/") || strings.HasPrefix(rel, "internal/aicommit/"):
				if strings.HasPrefix(p, "github.com/egoist/mygo") {
					t.Errorf("%s violates headless boundary by importing %q", rel, p)
				}
			}
		}
	})
}

func TestArchNoDirectGitExecOrShellInjection(t *testing.T) {
	walkGoFiles(t, false, func(rel string, fset *token.FileSet, f *ast.File, _ string) {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != "exec" {
				return true
			}
			var cmdArg ast.Expr
			switch sel.Sel.Name {
			case "Command":
				if len(call.Args) > 0 {
					cmdArg = call.Args[0]
				}
			case "CommandContext":
				if len(call.Args) > 1 {
					cmdArg = call.Args[1]
				}
			default:
				return true
			}
			if lit, ok := cmdArg.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				cmd := strings.Trim(lit.Value, `"`)
				if cmd == "git" {
					t.Errorf("%s:%d calls exec.%s('git', ...); all git calls must go through solco-gitkit",
						rel, fset.Position(call.Pos()).Line, sel.Sel.Name)
				}
				if cmd == "sh" || cmd == "bash" || cmd == "zsh" {
					t.Errorf("%s:%d invokes shell %q directly; pass argv without shell",
						rel, fset.Position(call.Pos()).Line, cmd)
				}
			}
			// Also forbid passing -c / -lc / -ilc with non-constant binary expression outside cli_path.go's static PATH probe.
			if rel != "internal/platform/cli_path.go" {
				for _, arg := range call.Args {
					if bin, ok := arg.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
						// Check if another arg is a shell -c flag
						for _, other := range call.Args {
							if olit, ok := other.(*ast.BasicLit); ok && (olit.Value == `"-c"` || olit.Value == `"-lc"`) {
								t.Errorf("%s:%d concatenates string into shell -c command",
									rel, fset.Position(call.Pos()).Line)
							}
						}
					}
				}
			}
			return true
		})
	})
}

func TestArchNativeUIInvariants(t *testing.T) {
	walkGoFiles(t, false, func(rel string, _ *token.FileSet, _ *ast.File, src string) {
		if !strings.HasPrefix(rel, "internal/nativeui/") {
			return
		}
		if strings.Contains(src, "ui.Switch(") {
			t.Errorf("%s uses ui.Switch(; use switchControl for >=3:1 contrast", rel)
		}
		if rel == "internal/nativeui/frame.go" || strings.HasPrefix(rel, "internal/nativeui/sidebar") {
			if strings.Contains(src, "segmentedTrack") {
				t.Errorf("%s uses opaque segmentedTrack in sidebar; use materialFace", rel)
			}
		}
		if rel == "internal/nativeui/git_ref_menus.go" || rel == "internal/nativeui/git_directory_actions.go" {
			if strings.Contains(src, "Checked:") {
				t.Errorf("%s sets Checked: on a mixed action menu; use Hide/Show wording", rel)
			}
		}
		if strings.Contains(src, "git add -A") || strings.Contains(src, "git clean -f") {
			t.Errorf("%s contains forbidden unsafe git command literal", rel)
		}
	})
}
