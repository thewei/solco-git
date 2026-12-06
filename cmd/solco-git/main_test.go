package main

import (
	"bytes"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCLI runs the command with a fake `open` and returns what it did.
func runCLI(t *testing.T, cwd string, args ...string) (code int, links []string, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = run(args, cwd, func(link string) error { links = append(links, link); return nil }, &out, &errb)
	return code, links, out.String(), errb.String()
}

func parseLink(t *testing.T, link string) url.Values {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "solcogit" || u.Host != "open" {
		t.Fatalf("not a solcogit://open link: %q (%v)", link, err)
	}
	return u.Query()
}

func TestOpensTheCurrentFolderByDefault(t *testing.T) {
	cwd := t.TempDir()
	code, links, _, stderr := runCLI(t, cwd)
	if code != 0 || len(links) != 1 {
		t.Fatalf("code %d, links %v, stderr %q", code, links, stderr)
	}
	q := parseLink(t, links[0])
	if q.Get("repo") != cwd || q.Has("view") || q.Has("file") {
		t.Errorf("link %v, want only repo=%s", q, cwd)
	}
}

func TestRelativeFolderIsResolvedAgainstTheCallersFolder(t *testing.T) {
	cwd := t.TempDir()
	sub := filepath.Join(cwd, "sub dir")
	mustMkdir(t, sub)
	_, links, _, stderr := runCLI(t, cwd, "sub dir")
	if len(links) != 1 {
		t.Fatalf("links %v, stderr %q", links, stderr)
	}
	if got := parseLink(t, links[0]).Get("repo"); got != sub {
		t.Errorf("repo %q, want %q", got, sub)
	}
}

func TestViewAndFileFlagsInEitherOrderAndForm(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{
		{"--view", "files", "--file", "src/main.go"},
		{"--view=files", "--file=src/main.go", cwd},
		{cwd, "--file", "src/main.go", "--view=files"},
	} {
		code, links, _, stderr := runCLI(t, cwd, args...)
		if code != 0 || len(links) != 1 {
			t.Fatalf("%v: code %d, links %v, stderr %q", args, code, links, stderr)
		}
		q := parseLink(t, links[0])
		if q.Get("view") != "files" || q.Get("file") != "src/main.go" || q.Get("repo") != cwd {
			t.Errorf("%v: link %v", args, q)
		}
	}
}

func TestDoubleDashEndsFlagsSoADashedFolderIsAFolder(t *testing.T) {
	cwd := t.TempDir()
	dashed := filepath.Join(cwd, "-weird")
	mustMkdir(t, dashed)
	code, links, _, stderr := runCLI(t, cwd, "--", "-weird")
	if code != 0 || len(links) != 1 || parseLink(t, links[0]).Get("repo") != dashed {
		t.Fatalf("code %d, links %v, stderr %q", code, links, stderr)
	}
	// Paired negative: without `--` the same word is an unknown option.
	if code, links, _, _ := runCLI(t, cwd, "-weird"); code != 2 || len(links) != 0 {
		t.Errorf("-weird without --: code %d, links %v; want 2 and no link", code, links)
	}
}

func TestMistakesExitTwoAndOpenNothing(t *testing.T) {
	cwd := t.TempDir()
	for _, args := range [][]string{
		{"--view", "nonsense"},
		{"--view"},
		{"--file"},
		{"--nope"},
		{"a", "b"},
		{"--file", "a\x00b"},
	} {
		code, links, _, stderr := runCLI(t, cwd, args...)
		if code != 2 || len(links) != 0 || stderr == "" {
			t.Errorf("%q: code %d, links %v, stderr %q; want 2, no link, a message", args, code, links, stderr)
		}
	}
}

func TestMissingFolderExitsOneAndOpensNothing(t *testing.T) {
	cwd := t.TempDir()
	code, links, _, stderr := runCLI(t, cwd, "nowhere")
	if code != 1 || len(links) != 0 || !strings.Contains(stderr, "no such folder") {
		t.Errorf("code %d, links %v, stderr %q", code, links, stderr)
	}
}

func TestAppThatCannotBeAskedExitsOneWithoutTheLink(t *testing.T) {
	cwd := t.TempDir()
	var errb bytes.Buffer
	code := run(nil, cwd, func(string) error { return errors.New("boom " + cwd) }, &bytes.Buffer{}, &errb)
	if code != 1 || !strings.Contains(errb.String(), "boom") {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
}

func TestHelpAndVersionOpenNothing(t *testing.T) {
	cwd := t.TempDir()
	code, links, stdout, _ := runCLI(t, cwd, "--help")
	if code != 0 || len(links) != 0 || !strings.Contains(stdout, "Usage: solco-git") {
		t.Errorf("--help: code %d, links %v, stdout %q", code, links, stdout)
	}
	code, links, stdout, _ = runCLI(t, cwd, "--version")
	if code != 0 || len(links) != 0 || !strings.HasPrefix(stdout, "solco-git ") {
		t.Errorf("--version: code %d, links %v, stdout %q", code, links, stdout)
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}
