package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeTool(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInstallLinksIntoThePrimaryDirAndReportsPATH(t *testing.T) {
	src, primary, fallback := fakeTool(t), filepath.Join(t.TempDir(), "bin"), filepath.Join(t.TempDir(), "local")
	st, err := installCLIToDirs(src, primary, fallback, primary+string(os.PathListSeparator)+"/usr/bin")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(primary, CLIBinaryName)
	if st.InstallPath != dest || st.TargetPath != src || !st.InPath {
		t.Errorf("status %+v, want %s -> %s on PATH", st, dest, src)
	}
	if got, _ := os.Readlink(dest); got != src {
		t.Errorf("link points to %q, want %q", got, src)
	}
	if _, err := os.Lstat(filepath.Join(fallback, CLIBinaryName)); err == nil {
		t.Error("the fallback dir got a link too")
	}
	// Paired negative of InPath: a directory that is not on PATH says so.
	if st2, _ := installCLIToDirs(src, primary, fallback, "/usr/bin"); st2.InPath {
		t.Error("InPath true for a directory not on PATH")
	}
}

func TestInstallFallsBackWhenThePrimaryCannotBeWritten(t *testing.T) {
	src := fakeTool(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	primary := filepath.Join(blocker, "bin") // a file is in the way of the directory
	fallback := filepath.Join(t.TempDir(), ".local", "bin")
	st, err := installCLIToDirs(src, primary, fallback, "")
	if err != nil {
		t.Fatal(err)
	}
	if st.InstallPath != filepath.Join(fallback, CLIBinaryName) {
		t.Errorf("installed at %s, want the fallback", st.InstallPath)
	}
}

func TestInstallReplacesAnOldLinkButNeverARealFile(t *testing.T) {
	src, primary := fakeTool(t), t.TempDir()
	dest := filepath.Join(primary, CLIBinaryName)
	if err := os.Symlink("/old/app/tool", dest); err != nil {
		t.Fatal(err)
	}
	if _, err := installCLIToDirs(src, primary, "", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(dest); got != src {
		t.Fatalf("the old link was kept: %q", got)
	}

	// A real file at dest belongs to the user: refuse, and do not fall back.
	other, fallback := t.TempDir(), filepath.Join(t.TempDir(), "local")
	real := filepath.Join(other, CLIBinaryName)
	if err := os.WriteFile(real, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := installCLIToDirs(src, other, fallback, "")
	if err == nil || !strings.Contains(err.Error(), "not a link") {
		t.Fatalf("err %v, want a refusal", err)
	}
	if b, _ := os.ReadFile(real); string(b) != "mine" {
		t.Error("the user's file was overwritten")
	}
	if _, err := os.Lstat(filepath.Join(fallback, CLIBinaryName)); err == nil {
		t.Error("fell back after refusing a real file")
	}
}

func TestInstallRejectsAMissingTool(t *testing.T) {
	if _, err := installCLIToDirs("", t.TempDir(), "", ""); err == nil {
		t.Error("empty source accepted")
	}
	if _, err := installCLIToDirs(filepath.Join(t.TempDir(), "nope"), t.TempDir(), "", ""); err == nil {
		t.Error("missing source accepted")
	}
}

func TestFindBundledCLIFailsOutsideThePackagedApp(t *testing.T) {
	// The test binary has no ../Resources/solco-git next to it.
	if p, err := FindBundledCLI(); err == nil {
		t.Errorf("found %s outside an app bundle", p)
	}
}
