package main

// `solco-git commit`: commit the staged changes (or --all of them) of the
// repository around a folder, with a message written by the AI Commit feature
// once it is on in Solco Git's Settings, or with -m. It reads the app's own
// settings file and the Keychain key, builds the same payload the app shows
// (never more), and commits through the same transaction the app does.
//
// [INPUT]: settings.json in the app's data folder, the Keychain key of the endpoint, the repository around the folder
// [OUTPUT]: the commit (hooks run as in `git commit`); the message on stdout with --dry-run; progress and errors on stderr
// [POS]: the terminal twin of the Commit box's ✦ button; nothing leaves the machine unless AI Commit is on, and what is sent is said first
// [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/thewei/solco-git/internal/aicommit"
	"github.com/thewei/solco-git/internal/settings"
	"github.com/thewei/solco-gitkit/gitworkbench"
	"golang.org/x/term"
)

const commitUsage = `Usage: solco-git commit [folder] [-m <message>]... [-a] [-y] [-n] [--no-verify]

Commit the staged changes of the Git repository containing folder (default: the
current folder). With no -m, the message is written by AI Commit, which must be
turned on in Solco Git → Settings → AI Commit (with its key saved there).

  -m, --message m  use this message instead of AI (repeat it: the first is the
                   subject, the others are paragraphs of the description)
      --ai         write the message with AI (what no -m means anyway); an error
                   when AI Commit is off
  -a, --all        commit every change, staged or not, untracked files included
  -y, --yes        do not ask: send what the settings allow, commit the message
  -n, --dry-run    print the message and stop; nothing is committed
      --no-verify  skip the pre-commit and commit-msg hooks
  -h, --help       print this help

Before the first request it says what will be sent and where, and asks unless
you passed --yes. Without a terminal, --yes is required.
`

// commitOptions is what the command line asked for.
type commitOptions struct {
	folder            string
	messages          []string
	ai, all, yes, dry bool
	noVerify, help    bool
}

func parseCommitArgs(args []string) (commitOptions, error) {
	var o commitOptions
	var folders []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			folders = append(folders, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			folders = append(folders, a)
			continue
		}
		name, inline, hasInline := strings.Cut(a, "=")
		switch name {
		case "-h", "--help":
			o.help = true
		case "--ai":
			o.ai = true
		case "-a", "--all":
			o.all = true
		case "-y", "--yes":
			o.yes = true
		case "-n", "--dry-run":
			o.dry = true
		case "--no-verify":
			o.noVerify = true
		case "-m", "--message":
			v := inline
			if !hasInline {
				if i+1 >= len(args) {
					return o, fmt.Errorf("%s needs a value", name)
				}
				i++
				v = args[i]
			}
			if strings.TrimSpace(v) == "" {
				return o, fmt.Errorf("%s is empty", name)
			}
			o.messages = append(o.messages, v)
		default:
			return o, fmt.Errorf("unknown option %s", name)
		}
	}
	if len(folders) > 1 {
		return o, fmt.Errorf("one folder at a time (got %d)", len(folders))
	}
	if len(folders) == 1 {
		o.folder = folders[0]
	}
	if o.ai && len(o.messages) > 0 {
		return o, errors.New("--ai and -m both write the message; use one")
	}
	return o, nil
}

// commitEnv is what the command needs from the machine; tests give their own.
type commitEnv struct {
	settings func() (settings.Settings, error)
	secrets  aicommit.Secrets
	client   *aicommit.Client
	runner   *gitworkbench.Runner
	in       *bufio.Reader
	tty      bool // stdin is a terminal: questions can be asked
	getenv   func(string) string
}

// dataDir is the folder of the app's settings.json: SOLCOGIT_DATA_DIR, else
// the installed app's.
func dataDir(getenv func(string) string) string {
	if d := getenv("SOLCOGIT_DATA_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Application Support", "Solco Git")
}

func defaultCommitEnv() commitEnv {
	return commitEnv{
		settings: func() (settings.Settings, error) {
			return settings.NewFileStore(dataDir(os.Getenv)).Load(context.Background())
		},
		secrets: aicommit.NewKeychain(),
		client:  &aicommit.Client{},
		runner:  &gitworkbench.Runner{},
		in:      bufio.NewReader(os.Stdin),
		tty:     term.IsTerminal(int(os.Stdin.Fd())), // /dev/null is a character device too, so Stat is not enough
		getenv:  os.Getenv,
	}
}

// commitLang is the language the message is written in: the AI setting, else
// the app's language setting, else the terminal's.
func commitLang(cfg aicommit.Config, st settings.Settings, getenv func(string) string) string {
	for _, tag := range []string{cfg.Language, st.General.Language} {
		switch tag {
		case "en", "zh-Hans", "zh-Hant":
			return tag
		}
	}
	loc := strings.ToLower(getenv("LC_ALL") + " " + getenv("LANG"))
	switch {
	case strings.Contains(loc, "zh_tw"), strings.Contains(loc, "zh_hk"), strings.Contains(loc, "zh-hant"):
		return "zh-Hant"
	case strings.Contains(loc, "zh"):
		return "zh-Hans"
	}
	return "en"
}

// ask puts a question on stderr and reads one line; "" is the default.
func (e commitEnv) ask(stderr io.Writer, question string) string {
	fmt.Fprint(stderr, question)
	line, _ := e.in.ReadString('\n')
	return strings.ToLower(strings.TrimSpace(line))
}

// runCommit is `solco-git commit`: 0 committed (or --dry-run printed), 1 it
// could not, 2 the command line is wrong.
func runCommit(args []string, cwd string, e commitEnv, stdout, stderr io.Writer) int {
	o, err := parseCommitArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "solco-git commit: %v\n\n%s", err, commitUsage)
		return 2
	}
	if o.help {
		fmt.Fprint(stdout, commitUsage)
		return 0
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "solco-git commit: "+format+"\n", a...)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	folder := o.folder
	if folder == "" {
		folder = "."
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(cwd, folder)
	}
	if _, err := os.Stat(folder); err != nil {
		return fail("%s: no such folder", folder)
	}
	root, err := e.runner.ResolveRoot(ctx, folder)
	if err != nil {
		return fail("%s is not inside a Git repository", folder)
	}
	snap, err := e.runner.Snapshot(ctx, root)
	if err != nil {
		return fail("could not read the changes: %v", err)
	}

	// What is committed: every change with --all, else the staged files.
	var picked []gitworkbench.ChangeFile
	var partial []string
	for _, f := range snap.Files {
		switch {
		case o.all:
			picked = append(picked, f)
		case f.Staged && !f.Untracked:
			picked = append(picked, f)
			if f.Unstaged {
				partial = append(partial, f.Path)
			}
		}
	}
	if len(picked) == 0 {
		if len(snap.Files) == 0 {
			return fail("nothing to commit: the working tree is clean")
		}
		return fail("nothing is staged. Stage some changes, or use --all to commit them all")
	}
	if len(partial) > 0 {
		return fail("%s %s staged only in part; commit takes whole files. Stage the rest, or use --all", strings.Join(partial, ", "), plural(len(partial), "is", "are"))
	}
	paths := make([]string, len(picked))
	for i, f := range picked {
		paths[i] = f.Path
	}

	var subject, body string
	if len(o.messages) > 0 {
		subject = strings.TrimSpace(o.messages[0])
		body = strings.TrimSpace(strings.Join(o.messages[1:], "\n\n"))
	} else {
		var code int
		subject, body, code = draftWithAI(ctx, o, e, root, snap, picked, stderr, fail)
		if code != 0 {
			return code
		}
	}

	if o.dry {
		fmt.Fprint(stdout, subject+"\n")
		if body != "" {
			fmt.Fprint(stdout, "\n"+body+"\n")
		}
		return 0
	}
	pre, err := e.runner.CapturePreflight(ctx, root, snap, paths)
	if err != nil {
		return fail("could not prepare the commit: %v", err)
	}
	res, err := e.runner.Commit(ctx, root, gitworkbench.CommitDraft{Subject: subject, Body: body, Paths: paths, NoVerify: o.noVerify}, pre, snap)
	if err != nil {
		return fail("%v", commitFailure(err))
	}
	short := res.Hash
	if len(short) > 7 {
		short = short[:7]
	}
	branch := cmp.Or(res.Branch, snap.Branch)
	if branch == "" { // the first commit of a new repository: no HEAD to read it from yet
		if out, err := e.runner.Read(ctx, root, "symbolic-ref", "--short", "HEAD"); err == nil {
			branch = strings.TrimSpace(string(out))
		}
	}
	branch = cmp.Or(branch, "HEAD")
	if snap.NoHead {
		branch += " (root-commit)"
	}
	fmt.Fprintf(stdout, "[%s %s] %s\n", branch, short, subject)
	return 0
}

// draftWithAI asks the endpoint for the message. code is non-zero when the
// command should stop with it.
func draftWithAI(ctx context.Context, o commitOptions, e commitEnv, root string, snap *gitworkbench.ChangesSnapshot,
	picked []gitworkbench.ChangeFile, stderr io.Writer, fail func(string, ...any) int) (subject, body string, code int) {
	st, err := e.settings()
	if err != nil {
		return "", "", fail("could not read the settings: %v", err)
	}
	cfg := aicommit.FromSettings(st.AI)
	if !cfg.Enabled {
		return "", "", fail("AI Commit is off. Turn it on in Solco Git → Settings → AI Commit, or pass -m \"message\"")
	}
	if err := aicommit.ValidEndpoint(cfg.Endpoint); err != nil {
		return "", "", fail("the AI endpoint %q cannot be used: %v", cfg.Endpoint, err)
	}
	key := ""
	if cfg.NeedsKey {
		if key, err = e.secrets.Get(cfg.Account()); err != nil {
			return "", "", fail("no key for %s in the Keychain. Save it in Solco Git → Settings → AI Commit", cfg.Host())
		}
	}
	if !cfg.Ready(key != "") {
		return "", "", fail("AI Commit is not set up: it needs an endpoint, a model and a key")
	}
	if o.all && cfg.Scope == aicommit.ScopeStaged {
		cfg.Scope = aicommit.ScopeAll // all of it is being committed
	}
	scoped := *snap
	scoped.Files = picked // what is described is exactly what is committed
	recent := recentSubjects(ctx, e.runner, root, cfg)
	p := aicommit.Build(&scoped, cfg, recent)
	if p.Empty() {
		return "", "", fail("nothing to describe")
	}

	// Say what goes where; ask first unless told not to.
	fmt.Fprintf(stderr, "Sending %s (%d bytes) to %s", plural(len(p.Files), "1 file", fmt.Sprintf("%d files", len(p.Files))), p.Bytes, cfg.Host())
	if len(p.LeftOut) > 0 {
		fmt.Fprintf(stderr, "; %d held back by name", len(p.LeftOut))
	}
	fmt.Fprintln(stderr, ".")
	if !o.yes {
		if !e.tty {
			return "", "", fail("no terminal to confirm what is sent; pass --yes")
		}
		if cfg.PreviewFirst {
			for _, f := range p.Files {
				fmt.Fprintf(stderr, "  %s %s (%s)\n", f.Status, f.Path, f.Mode)
			}
		}
		if e.ask(stderr, "Send it? [Y/n] ") == "n" {
			return "", "", fail("not sent")
		}
	}
	lang := commitLang(cfg, st, e.getenv)
	for {
		fmt.Fprintln(stderr, "Writing the message…")
		d, err := e.client.Generate(ctx, cfg, key, aicommit.Messages(p, cfg, lang, aicommit.TweakNone))
		if err != nil {
			return "", "", fail("%s", describeAIFailure(err, cfg.Host()))
		}
		body := d.Body
		if !cfg.Body {
			body = ""
		}
		if o.yes || o.dry || !e.tty {
			return d.Subject, body, 0
		}
		fmt.Fprintf(stderr, "\n%s\n", indentMessage(d.Subject, body))
		switch e.ask(stderr, "Use it? [Y/n/r(egenerate)] ") {
		case "n":
			return "", "", fail("not committed")
		case "r":
			continue
		}
		return d.Subject, body, 0 // read and accepted
	}
}

// recentSubjects are the last commit subjects the request carries as style
// examples; none when the settings turned them off.
func recentSubjects(ctx context.Context, r *gitworkbench.Runner, root string, cfg aicommit.Config) []string {
	if !cfg.Examples {
		return nil
	}
	commits, _ := r.ListCommits(ctx, root, aicommit.ExampleSubjects)
	var out []string
	for _, c := range commits {
		if s := strings.TrimSpace(c.Subject); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func describeAIFailure(err error, host string) string {
	f := aicommit.Classify(err)
	switch f.Reason {
	case aicommit.ReasonCancelled:
		return "cancelled"
	case aicommit.ReasonNoKey:
		return "the Keychain has no key for " + host
	}
	if d := aicommit.Describe(err); d != "" {
		return d
	}
	return "the request failed"
}

func commitFailure(err error) error {
	var ge *gitworkbench.Error
	if errors.As(err, &ge) && ge.Stderr != "" {
		return fmt.Errorf("%s", strings.TrimSpace(ge.Stderr))
	}
	return err
}

func indentMessage(subject, body string) string {
	out := "  " + subject
	if body != "" {
		out += "\n\n  " + strings.ReplaceAll(body, "\n", "\n  ")
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
