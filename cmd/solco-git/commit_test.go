package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/thewei/solco-git/internal/aicommit"
	"github.com/thewei/solco-git/internal/settings"
	"github.com/thewei/solco-gitkit/gitworkbench"
)

// repo is a temporary repository with one commit.
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if p, err := filepath.EvalSymlinks(dir); err == nil {
		dir = p
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=T", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=T", "GIT_COMMITTER_EMAIL=t@example.com")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "T")
	git("config", "user.email", "t@example.com")
	write(t, dir, "a.txt", "one\n")
	write(t, dir, "b.txt", "one\n")
	git("add", "--", "a.txt", "b.txt")
	git("commit", "-q", "-m", "init")
	return dir
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func stage(t *testing.T, dir string, paths ...string) {
	t.Helper()
	gitOut(t, dir, append([]string{"add", "--"}, paths...)...)
}

// ai is a fake OpenAI-compatible endpoint that remembers its requests.
type ai struct {
	srv      *httptest.Server
	mu       sync.Mutex
	requests []string
	auth     []string
	reply    string
}

func newAI(t *testing.T, reply string) *ai {
	t.Helper()
	a := &ai{reply: reply}
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.requests = append(a.requests, string(data))
		a.auth = append(a.auth, r.Header.Get("Authorization"))
		a.mu.Unlock()
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": a.reply}}}})
		w.Header().Set("Content-Type", "application/json")
		w.Write(out)
	}))
	t.Cleanup(a.srv.Close)
	return a
}

func (a *ai) count() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.requests)
}

// env is a commit environment: AI on against a, the key saved, input typed.
func env(a *ai, enabled bool, tty bool, input string, mutate ...func(*settings.Settings)) commitEnv {
	st := settings.Default()
	st.AI.Enabled = enabled
	st.AI.Preset = "custom"
	if a != nil {
		st.AI.Endpoint = a.srv.URL + "/v1"
	}
	st.AI.Model = "test-model"
	for _, m := range mutate {
		m(&st)
	}
	secrets := &aicommit.MemorySecrets{}
	secrets.Set(aicommit.NormalizeEndpoint(st.AI.Endpoint), "sk-test-key")
	return commitEnv{
		settings: func() (settings.Settings, error) { return st, nil },
		secrets:  secrets,
		client:   &aicommit.Client{},
		runner:   &gitworkbench.Runner{},
		in:       bufio.NewReader(strings.NewReader(input)),
		tty:      tty,
		getenv:   func(string) string { return "" },
	}
}

func commit(t *testing.T, dir string, e commitEnv, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = runCommit(args, dir, e, &out, &errb)
	return code, out.String(), errb.String()
}

func TestCommitWithAMessageCommitsTheStagedFiles(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "b.txt", "two\n")
	stage(t, dir, "a.txt")
	code, stdout, stderr := commit(t, dir, env(nil, false, false, ""), "-m", "Change a", "-m", "Because it was one.")
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "Change a") || !strings.HasPrefix(stdout, "[main ") {
		t.Errorf("stdout %q", stdout)
	}
	if got := gitOut(t, dir, "log", "-1", "--format=%s%n%b"); got != "Change a\nBecause it was one." {
		t.Errorf("message %q", got)
	}
	if got := gitOut(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "a.txt" {
		t.Errorf("only the staged file went in, got %q", got)
	}
	if got := gitOut(t, dir, "status", "--porcelain"); got != "M b.txt" && got != " M b.txt" {
		t.Errorf("the unstaged file stays modified: %q", got)
	}
}

func TestCommitRefusesWhatItCannotDoSafely(t *testing.T) {
	dir := repo(t)
	if code, _, stderr := commit(t, dir, env(nil, false, false, ""), "-m", "x"); code != 1 || !strings.Contains(stderr, "clean") {
		t.Errorf("a clean tree: code %d %q", code, stderr)
	}
	write(t, dir, "a.txt", "two\n")
	if code, _, stderr := commit(t, dir, env(nil, false, false, ""), "-m", "x"); code != 1 || !strings.Contains(stderr, "nothing is staged") || !strings.Contains(stderr, "--all") {
		t.Errorf("nothing staged: code %d %q", code, stderr)
	}
	stage(t, dir, "a.txt")
	write(t, dir, "a.txt", "three\n") // staged "two", worktree "three"
	if code, _, stderr := commit(t, dir, env(nil, false, false, ""), "-m", "x"); code != 1 || !strings.Contains(stderr, "a.txt") || !strings.Contains(stderr, "in part") {
		t.Errorf("a half-staged file: code %d %q", code, stderr)
	}
	if got := gitOut(t, dir, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("nothing was committed: %s commits", got)
	}
}

func TestCommitAllTakesUnstagedAndUntrackedToo(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "new.txt", "n\n")
	if code, _, stderr := commit(t, dir, env(nil, false, false, ""), "--all", "-m", "all of it"); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if got := gitOut(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("everything went in: %q", got)
	}
}

func TestAICommitIsOffUntilTheSettingsTurnItOn(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: x")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	code, _, stderr := commit(t, dir, env(a, false, true, "y\ny\n"), "--yes")
	if code != 1 || !strings.Contains(stderr, "AI Commit is off") || !strings.Contains(stderr, "Settings") {
		t.Errorf("code %d %q", code, stderr)
	}
	if a.count() != 0 {
		t.Errorf("nothing is sent while it is off: %d requests", a.count())
	}
}

func TestAICommitDryRunPrintsTheMessageAndCommitsNothing(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: change a\n\n- one becomes two")
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "server.pem", "TOKEN=hunter2\n")
	stage(t, dir, "a.txt", "server.pem")
	code, stdout, stderr := commit(t, dir, env(a, true, false, ""), "--dry-run", "--yes")
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if stdout != "feat: change a\n\n- one becomes two\n" {
		t.Errorf("stdout %q", stdout)
	}
	if got := gitOut(t, dir, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("a dry run commits nothing: %s", got)
	}
	if a.count() != 1 || a.auth[0] != "Bearer sk-test-key" {
		t.Fatalf("one authorized request: %d %q", a.count(), a.auth)
	}
	req := a.requests[0]
	if !strings.Contains(req, "a.txt") || strings.Contains(req, "hunter2") {
		t.Errorf("the diff of a.txt goes, the .pem content never does: %s", req)
	}
	if !strings.Contains(stderr, "Sending 2 files") && !strings.Contains(stderr, "Sending 1 file") {
		t.Errorf("it says what is sent: %q", stderr)
	}
}

func TestAICommitWithYesCommitsTheModelsMessage(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "```\nfix: tidy a\n\nA body.\n```")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	code, stdout, stderr := commit(t, dir, env(a, true, false, ""), "--yes")
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "fix: tidy a") {
		t.Errorf("stdout %q", stdout)
	}
	if got := gitOut(t, dir, "log", "-1", "--format=%s|%b"); got != "fix: tidy a|A body." {
		t.Errorf("message %q", got)
	}
}

func TestAICommitNeedsATerminalOrYes(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: x")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	code, _, stderr := commit(t, dir, env(a, true, false, ""))
	if code != 1 || !strings.Contains(stderr, "--yes") {
		t.Errorf("code %d %q", code, stderr)
	}
	if a.count() != 0 {
		t.Errorf("nothing is sent without a go-ahead: %d", a.count())
	}
}

func TestAICommitAsksBeforeSendingAndBeforeKeeping(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: asked")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")

	// "n" to the send: no request.
	if code, _, stderr := commit(t, dir, env(a, true, true, "n\n")); code != 1 || a.count() != 0 {
		t.Fatalf("declined send: code %d requests %d %q", code, a.count(), stderr)
	}
	// send, then regenerate once, then accept.
	code, _, stderr := commit(t, dir, env(a, true, true, "\nr\n\n"))
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if a.count() != 2 {
		t.Errorf("one request, one regenerate: %d", a.count())
	}
	if got := gitOut(t, dir, "log", "-1", "--format=%s"); got != "feat: asked" {
		t.Errorf("message %q", got)
	}
	if !strings.Contains(stderr, "Send it?") || !strings.Contains(stderr, "Use it?") {
		t.Errorf("both questions were asked: %q", stderr)
	}
}

func TestAICommitDeclinedMessageCommitsNothing(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: nope")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	if code, _, _ := commit(t, dir, env(a, true, true, "y\nn\n")); code != 1 {
		t.Errorf("declined: code %d", code)
	}
	if got := gitOut(t, dir, "rev-list", "--count", "HEAD"); got != "1" {
		t.Errorf("nothing committed: %s", got)
	}
}

func TestAICommitWithoutAKeyStopsBeforeSending(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "feat: x")
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	e := env(a, true, false, "")
	e.secrets = &aicommit.MemorySecrets{}
	code, _, stderr := commit(t, dir, e, "--yes")
	if code != 1 || !strings.Contains(stderr, "no key") || a.count() != 0 {
		t.Errorf("code %d %q requests %d", code, stderr, a.count())
	}
}

func TestAICommitAllDescribesTheUnstagedChangesToo(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "chore: all")
	write(t, dir, "a.txt", "two\n")
	write(t, dir, "b.txt", "UNSTAGED-MARK\n")
	stage(t, dir, "a.txt")
	// not --all: only the staged file is described
	if code, _, stderr := commit(t, dir, env(a, true, false, ""), "--dry-run", "--yes"); code != 0 || strings.Contains(a.requests[0], "UNSTAGED-MARK") {
		t.Fatalf("staged scope: code %d %q", code, stderr)
	}
	// --all: the scope widens to what is committed
	if code, _, stderr := commit(t, dir, env(a, true, false, ""), "--dry-run", "--yes", "--all"); code != 0 || !strings.Contains(a.requests[1], "UNSTAGED-MARK") {
		t.Fatalf("--all scope: code %d %q", code, stderr)
	}
}

func TestAICommitNamesOnlyScopeSendsNoDiff(t *testing.T) {
	dir := repo(t)
	a := newAI(t, "chore: names")
	write(t, dir, "a.txt", "SECRET-LINE-CONTENT\n")
	stage(t, dir, "a.txt")
	e := env(a, true, false, "", func(s *settings.Settings) { s.AI.Scope = aicommit.ScopeNames })
	if code, _, stderr := commit(t, dir, e, "--yes", "--dry-run"); code != 0 || strings.Contains(a.requests[0], "SECRET-LINE-CONTENT") {
		t.Errorf("code %d %q: a names-only scope sends no content", code, stderr)
	}
}

func TestParseCommitArgs(t *testing.T) {
	o, err := parseCommitArgs([]string{"repo", "-m", "a", "--message=b", "-a", "-y", "-n", "--no-verify"})
	if err != nil || o.folder != "repo" || len(o.messages) != 2 || !o.all || !o.yes || !o.dry || !o.noVerify {
		t.Errorf("%+v %v", o, err)
	}
	for _, bad := range [][]string{{"--nope"}, {"-m"}, {"-m", " "}, {"a", "b"}, {"--ai", "-m", "x"}} {
		if _, err := parseCommitArgs(bad); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
}

func TestCommitIsASubcommandOfTheCLI(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "two\n")
	stage(t, dir, "a.txt")
	old := newCommitEnv
	newCommitEnv = func() commitEnv { return env(nil, false, false, "") }
	t.Cleanup(func() { newCommitEnv = old })
	var out, errb bytes.Buffer
	opened := false
	if code := run([]string{"commit", "-m", "via run"}, dir, func(string) error { opened = true; return nil }, &out, &errb); code != 0 || opened {
		t.Fatalf("code %d opened=%v %s", code, opened, errb.String())
	}
	if got := gitOut(t, dir, "log", "-1", "--format=%s"); got != "via run" {
		t.Errorf("message %q", got)
	}
	if code := run([]string{"commit", "-h"}, dir, nil, &out, &errb); code != 0 || !strings.Contains(out.String(), "Usage: solco-git commit") {
		t.Errorf("help: %d %q", code, out.String())
	}
}

func TestCommitLangFollowsTheSettingsThenTheTerminal(t *testing.T) {
	none := func(string) string { return "" }
	var st settings.Settings
	if got := commitLang(aicommit.Config{}, st, none); got != "en" {
		t.Errorf("default %q", got)
	}
	st.General.Language = "zh-Hant"
	if got := commitLang(aicommit.Config{}, st, none); got != "zh-Hant" {
		t.Errorf("app language %q", got)
	}
	if got := commitLang(aicommit.Config{Language: "zh-Hans"}, st, none); got != "zh-Hans" {
		t.Errorf("the AI setting wins %q", got)
	}
	st.General.Language = ""
	if got := commitLang(aicommit.Config{}, st, func(k string) string {
		if k == "LANG" {
			return "zh_CN.UTF-8"
		}
		return ""
	}); got != "zh-Hans" {
		t.Errorf("terminal %q", got)
	}
}

func TestTheFirstCommitOfARepositoryIsCalledTheRootCommit(t *testing.T) {
	dir := t.TempDir()
	if p, err := filepath.EvalSymlinks(dir); err == nil {
		dir = p
	}
	gitOut(t, dir, "init", "-q", "-b", "trunk")
	gitOut(t, dir, "config", "user.name", "T")
	gitOut(t, dir, "config", "user.email", "t@example.com")
	write(t, dir, "a.txt", "one\n")
	stage(t, dir, "a.txt")
	code, stdout, stderr := commit(t, dir, env(nil, false, false, ""), "-m", "first")
	if code != 0 || !strings.HasPrefix(stdout, "[trunk (root-commit) ") {
		t.Errorf("code %d stdout %q stderr %q", code, stdout, stderr)
	}
}
