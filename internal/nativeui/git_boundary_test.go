package nativeui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGitBoundarySpacesAndUnicodePaths(t *testing.T) {
	root := filepath.Join(tempDir(t), "unicode-repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(root, "dir with spaces", "中文 文件.txt"), "hello\n")
	writeFile(t, filepath.Join(root, "café.txt"), "one\n")
	gitRun(t, root, "add", "--", "dir with spaces/中文 文件.txt", "café.txt")
	gitRun(t, root, "commit", "-q", "-m", "initial unicode")

	writeFile(t, filepath.Join(root, "dir with spaces", "中文 文件.txt"), "hello\nworld\n")
	writeFile(t, filepath.Join(root, "new folder", "日本語 ファイル.md"), "# title\n")
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}

	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)
	snap := sh.git.snapshot
	if _, ok := snap.ByPath("dir with spaces/中文 文件.txt"); !ok {
		t.Fatalf("expected modified unicode path in snapshot, got %+v", snap.Files)
	}
	if _, ok := snap.ByPath("new folder/日本語 ファイル.md"); !ok {
		t.Fatalf("expected untracked unicode path in snapshot, got %+v", snap.Files)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sh.git.runner.Stage(ctx, root, []string{"dir with spaces/中文 文件.txt"}); err != nil {
		t.Fatalf("Stage unicode path: %v", err)
	}
	snap2, err := sh.git.cache.Refresh(ctx, root)
	if err != nil {
		t.Fatalf("Refresh after stage: %v", err)
	}
	cf, ok := snap2.ByPath("dir with spaces/中文 文件.txt")
	if !ok || !cf.Staged {
		t.Fatalf("expected unicode path staged, got %+v (ok=%v)", cf, ok)
	}
	if err := sh.git.runner.Unstage(ctx, root, true, []string{"dir with spaces/中文 文件.txt"}); err != nil {
		t.Fatalf("Unstage unicode path: %v", err)
	}
}

func TestGitBoundaryEmptyRepoAndDetachedHEAD(t *testing.T) {
	emptyRoot := filepath.Join(tempDir(t), "empty-repo")
	if err := os.MkdirAll(emptyRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, emptyRoot, "init", "-q", "-b", "main")
	if resolved, err := filepath.EvalSymlinks(emptyRoot); err == nil {
		emptyRoot = resolved
	}

	wEmpty, pumpEmpty := newTestWindow(t)
	shEmpty := openAndLoad(t, wEmpty, pumpEmpty, emptyRoot)
	if len(shEmpty.git.snapshot.Files) != 0 {
		t.Fatalf("expected 0 changed files in empty repo, got %d", len(shEmpty.git.snapshot.Files))
	}

	detRoot := gitFixture(t, "detached-repo")
	gitRun(t, detRoot, "checkout", "-q", "--detach", "HEAD")

	wDet, pumpDet := newTestWindow(t)
	shDet := openAndLoad(t, wDet, pumpDet, detRoot)
	if shDet.git.snapshot == nil {
		t.Fatal("expected non-nil snapshot on detached HEAD")
	}
}

func TestGitBoundaryExitCodeAndStderrPreservesWorktree(t *testing.T) {
	root := gitFixture(t, "err-repo")
	beforeReadme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}

	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = sh.git.runner.ResolveCommit(ctx, root, "nonexistent-branch-xyz")
	if err == nil {
		t.Fatal("expected error checking out nonexistent branch, got nil")
	}

	afterReadme, readErr := os.ReadFile(filepath.Join(root, "README.md"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(beforeReadme) != string(afterReadme) {
		t.Fatalf("worktree file modified after failed git command: %q != %q", beforeReadme, afterReadme)
	}
}

func TestGitBoundaryBranchNamedDetachedNotMisclassified(t *testing.T) {
	root := gitFixture(t, "detached-name-repo")
	gitRun(t, root, "checkout", "-q", "-b", "(detached)")

	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	branches, err := sh.git.runner.ListBranches(ctx, root)
	if err != nil {
		t.Fatalf("ListBranches: %v", err)
	}
	foundCurrent := false
	for _, b := range branches {
		if b.Name == "(detached)" && b.Current {
			foundCurrent = true
		}
	}
	if !foundCurrent {
		t.Fatalf("expected branch literally named '(detached)' to have Current=true, got %+v", branches)
	}
}

func TestGitBoundaryNilSnapshotAndIgnoredFile(t *testing.T) {
	if got := firstChangedPath(nil); got != "" {
		t.Fatalf("expected empty path for nil snapshot, got %q", got)
	}

	root := gitFixture(t, "ignored-repo")
	writeFile(t, filepath.Join(root, ".gitignore"), "secret.log\n")
	writeFile(t, filepath.Join(root, "secret.log"), "token=123\n")

	w, pump := newTestWindow(t)
	sh := openAndLoad(t, w, pump, root)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sh.git.runner.Stage(ctx, root, []string{"secret.log"}); err == nil {
		t.Fatal("expected error staging gitignored file without -f, got nil")
	}
	snap, err := sh.git.cache.Refresh(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, cf := range snap.Files {
		if cf.Staged {
			t.Fatalf("expected 0 staged files after failed stage of ignored file, got %+v", cf)
		}
	}
}
