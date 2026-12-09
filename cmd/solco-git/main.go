// Command solco-git opens a folder's repository in Solco Git from a terminal:
//
//	solco-git [folder] [--view changes|commits|files] [--file <path in the repository>]
//
// Opening does nothing but build the app's own solcogit:// link and hand it to
// the installed app with `open -b`, so a running Solco Git just brings that
// repository forward and a closed one starts; it reads no repository and never
// prints the link. The one command the tool carries is `solco-git commit`
// (commit.go): it reads the repository, and talks to an AI endpoint only when
// AI Commit is on in the app's settings.
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/thewei/solco-git/internal/platform"
)

// version is set at build time (-X main.version=…).
var version = "dev"

const usage = `Usage: solco-git [folder] [--view changes|commits|files] [--file <path>]
       solco-git commit [folder] [-m <message>] [-a] [-y] [-n]

Open the Git repository containing folder (default: the current folder) in
Solco Git. "solco-git commit" commits the staged changes with a message from AI
Commit (once it is on in Settings) or from -m; see "solco-git commit -h".
(To open a folder that is called commit, write ./commit.)

  --view v     show Changes, Commits or Files (default: the repository's view)
  --file path  reveal a file in Files; path is relative to the repository root
  --version    print the version
  -h, --help   print this help
`

func main() {
	cwd, _ := os.Getwd()
	os.Exit(run(os.Args[1:], cwd, openLink, os.Stdout, os.Stderr))
}

// newCommitEnv is the machine `solco-git commit` runs on (a seam for tests).
var newCommitEnv = defaultCommitEnv

// openLink asks macOS to hand link to Solco Git, whatever copy of it is
// installed. argv only, no shell.
func openLink(link string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("Solco Git runs on macOS only")
	}
	// `open` is silenced: its messages can contain the link, and so the path.
	if err := exec.Command("open", "-b", platform.SolcoGitBundleID, link).Run(); err != nil {
		return fmt.Errorf("could not open Solco Git (is it installed?)")
	}
	return nil
}

// options is what the command line asked for.
type options struct {
	folder, view, file string
	help, showVersion  bool
}

// parseArgs reads the command line: flags may sit before or after the folder,
// `--` ends the flags, and at most one folder is allowed.
func parseArgs(args []string) (options, error) {
	var o options
	var folders []string
	value := func(i *int, name, inline string, hasInline bool) (string, error) {
		if hasInline {
			return inline, nil
		}
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s needs a value", name)
		}
		*i++
		return args[*i], nil
	}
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
		var err error
		switch name {
		case "-h", "--help":
			o.help = true
		case "--version":
			o.showVersion = true
		case "--view":
			o.view, err = value(&i, name, inline, hasInline)
		case "--file":
			o.file, err = value(&i, name, inline, hasInline)
		default:
			err = fmt.Errorf("unknown option %s", name)
		}
		if err != nil {
			return options{}, err
		}
	}
	if len(folders) > 1 {
		return options{}, fmt.Errorf("one folder at a time (got %d)", len(folders))
	}
	if len(folders) == 1 {
		o.folder = folders[0]
	}
	return o, nil
}

// run is main without the process: it returns the exit status. 0 opened, 1 the
// app could not be asked or the folder is not there, 2 the command line is wrong.
func run(args []string, cwd string, open func(link string) error, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "commit" {
		return runCommit(args[1:], cwd, newCommitEnv(), stdout, stderr)
	}
	o, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "solco-git: %v\n\n%s", err, usage)
		return 2
	}
	switch {
	case o.help:
		fmt.Fprint(stdout, usage)
		return 0
	case o.showVersion:
		fmt.Fprintf(stdout, "solco-git %s\n", version)
		return 0
	}
	switch o.view {
	case "", "changes", "commits", "files":
	default:
		fmt.Fprintf(stderr, "solco-git: unknown view %q (changes, commits or files)\n", o.view)
		return 2
	}
	folder := o.folder
	if folder == "" {
		folder = "."
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(cwd, folder)
	}
	if _, err := os.Stat(folder); err != nil {
		fmt.Fprintf(stderr, "solco-git: %s: no such folder\n", folder)
		return 1
	}
	link, ok := platform.SolcoGitOpenURL(folder, o.view, o.file)
	if !ok {
		fmt.Fprintln(stderr, "solco-git: that folder or file name cannot be opened")
		return 2
	}
	if err := open(link); err != nil {
		fmt.Fprintf(stderr, "solco-git: %v\n", err)
		return 1
	}
	return 0
}
