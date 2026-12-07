package aicommit

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/thewei/solco-gitkit/gitworkbench"
)

// How a file travels in a request.
const (
	ModeDiff    = "diff"    // its changed lines
	ModeSummary = "summary" // its name and counts: the diff was too big, binary or held back
	ModeName    = "name"    // its name and counts: that is all the scope allows
)

// PayloadFile is one file of a request.
type PayloadFile struct {
	Path      string
	Status    string // M A D R C T
	Additions int
	Deletions int
	Mode      string
	Diff      string // the changed lines, hunk by hunk; "" unless Mode is ModeDiff
	Bytes     int    // what this file adds to the request
}

// Payload is exactly what a request carries, decided before anything is sent:
// the sheet shows it, the request is built from it, and nothing outside it can
// reach the endpoint.
type Payload struct {
	Scope    string
	Files    []PayloadFile
	LeftOut  []string // the paths held back by name; for the local sheet only, never sent
	More     int      // files past the size limit, not even listed
	Examples []string // recent commit subjects, newest first
	Bytes    int
	Limit    int
}

// Empty is a payload with nothing to describe.
func (p Payload) Empty() bool { return len(p.Files) == 0 && p.More == 0 }

// Summarised counts the files whose diff was left out for its size.
func (p Payload) Summarised() int {
	n := 0
	for _, f := range p.Files {
		if f.Mode == ModeSummary {
			n++
		}
	}
	return n
}

// sensitivePath reports the paths that never leave the machine whatever the
// user's list says: keys, credentials, key stores and the dot-folders that hold
// them (the same rule gitworkbench's own commit-prompt privacy filter applies).
func sensitivePath(p string) bool {
	normal := strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
	base := path.Base(normal)
	for _, segment := range strings.Split(normal, "/") {
		switch segment {
		case ".ssh", ".aws", ".gnupg", "secrets", "credentials":
			return true
		}
	}
	if base == ".env" || strings.HasPrefix(base, ".env.") ||
		strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") ||
		strings.Contains(base, "credential") || strings.Contains(base, "secret") ||
		strings.Contains(base, "private_key") {
		return true
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".keystore", ".jks", ".asc", ".gpg"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}

// Excluded reports whether a path is held back: the built-in sensitive rules,
// or one of the user's patterns (matched case-insensitively against the file
// name, or against the whole path when the pattern holds a "/").
func Excluded(p string, patterns []string) bool {
	if sensitivePath(p) {
		return true
	}
	normal := strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
	base := path.Base(normal)
	for _, pat := range patterns {
		pat = strings.ToLower(strings.TrimSpace(pat))
		if pat == "" {
			continue
		}
		subject := base
		if strings.Contains(pat, "/") {
			subject = normal
		}
		if ok, err := path.Match(pat, subject); err == nil && ok {
			return true
		}
	}
	return false
}

// hunksOf is the changed lines a scope reads from a file: the staged side
// when only the staged diff is asked for and both sides carry changes.
func hunksOf(f gitworkbench.ChangeFile, scope string) []gitworkbench.Hunk {
	if scope == ScopeStaged && f.Staged && f.Unstaged && len(f.StagedHunks) > 0 {
		return f.StagedHunks
	}
	return f.Hunks
}

// diffText renders the changed lines of hunks: a header per hunk, then the
// added and removed lines (context is left out to keep the request small).
func diffText(hunks []gitworkbench.Hunk) string {
	var b strings.Builder
	for _, h := range hunks {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@%s\n", h.OldStart, h.OldLines, h.NewStart, h.NewLines, sectionSuffix(h.Section))
		for _, l := range h.Lines {
			switch l.Kind {
			case gitworkbench.KindAdd:
				b.WriteString("+" + l.Text + "\n")
			case gitworkbench.KindDelete:
				b.WriteString("-" + l.Text + "\n")
			}
		}
	}
	return b.String()
}

func sectionSuffix(section string) string {
	if section == "" {
		return ""
	}
	return " " + section
}

// header is a file's one-line description.
func (f PayloadFile) header() string {
	return fmt.Sprintf("%s %s (+%d -%d)", f.Status, f.Path, f.Additions, f.Deletions)
}

// Build decides what a request carries. Files in scope are the staged ones
// (the staged diff and names scopes) or every tracked change (scope all);
// untracked files are never in it. Held-back names are left out entirely; the
// rest are listed, and their changed lines added smallest first while the
// request stays within MaxPayloadBytes — a diff that does not fit becomes its
// name and counts, never half a diff.
func Build(snap *gitworkbench.ChangesSnapshot, cfg Config, recent []string) Payload {
	p := Payload{Scope: cfg.Scope, Limit: MaxPayloadBytes}
	if snap == nil {
		return p
	}
	if cfg.Examples {
		for _, s := range recent {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if len(p.Examples) == ExampleSubjects {
				break
			}
			p.Examples = append(p.Examples, s)
		}
		for _, s := range p.Examples {
			p.Bytes += len(s) + 1
		}
	}

	var files []gitworkbench.ChangeFile
	for _, f := range snap.Files {
		if f.Untracked || f.Status == gitworkbench.StatusConflicted {
			continue
		}
		if cfg.Scope == ScopeAll {
			if !f.Staged && !f.Unstaged {
				continue
			}
		} else if !f.Staged {
			continue
		}
		files = append(files, f)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })

	type cand struct {
		pf   PayloadFile
		diff string
	}
	var cands []cand
	for _, f := range files {
		if Excluded(f.Path, cfg.Excludes) || (f.OldPath != "" && Excluded(f.OldPath, cfg.Excludes)) {
			p.LeftOut = append(p.LeftOut, f.Path)
			continue
		}
		pf := PayloadFile{Path: f.Path, Status: f.Status.Letter(), Additions: f.Additions, Deletions: f.Deletions, Mode: ModeName}
		var diff string
		if cfg.Scope != ScopeNames {
			pf.Mode = ModeSummary
			if !f.Binary && !f.Deferred && !f.TooLarge {
				diff = diffText(hunksOf(f, cfg.Scope))
			}
		}
		cands = append(cands, cand{pf: pf, diff: diff})
	}

	// Name lines first, as many as fit in half the request.
	listed := 0
	for i := range cands {
		n := len(cands[i].pf.header()) + 1
		if p.Bytes+n > p.Limit/2 {
			break
		}
		cands[i].pf.Bytes = n
		p.Bytes += n
		listed++
	}
	p.More = len(cands) - listed
	cands = cands[:listed]

	// Then their changed lines, smallest first.
	order := make([]int, 0, len(cands))
	for i, c := range cands {
		if c.diff != "" {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return len(cands[order[a]].diff) < len(cands[order[b]].diff) })
	for _, i := range order {
		n := len(cands[i].diff)
		if p.Bytes+n > p.Limit {
			continue
		}
		cands[i].pf.Mode = ModeDiff
		cands[i].pf.Diff = cands[i].diff
		cands[i].pf.Bytes += n
		p.Bytes += n
	}
	for _, c := range cands {
		p.Files = append(p.Files, c.pf)
	}
	return p
}

// UserText is the request's one user message: the changes, file by file. It
// holds nothing the Payload does not.
func (p Payload) UserText() string {
	var b strings.Builder
	b.WriteString("Changes to describe:\n\n")
	for _, f := range p.Files {
		b.WriteString("### " + f.header() + "\n")
		switch f.Mode {
		case ModeDiff:
			b.WriteString(f.Diff)
		case ModeSummary:
			b.WriteString("(diff left out: too large, binary or held back)\n")
		}
		b.WriteByte('\n')
	}
	if p.More > 0 {
		fmt.Fprintf(&b, "… and %d more files not listed\n", p.More)
	}
	if len(p.Examples) > 0 {
		b.WriteString("\nRecent commit subjects of this repository (style examples only):\n")
		for _, s := range p.Examples {
			b.WriteString("- " + s + "\n")
		}
	}
	return b.String()
}
