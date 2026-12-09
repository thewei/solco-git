package platform

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestInstalledAppsKeepsOnlyBundlesThatExistInOrder(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, p := range []string{filepath.Join(a, "Zed.app"), filepath.Join(b, "Cursor.app")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A plain file named like a bundle is not an app.
	if err := os.WriteFile(filepath.Join(a, "Warp.app"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := installedAppsIn([]string{"Cursor", "Warp", "Zed", "Nova"}, []string{a, b})
	if want := []string{"Cursor", "Zed"}; !reflect.DeepEqual(got, want) {
		t.Errorf("installed %q, want %q", got, want)
	}
}

func TestXcodeProjectsListsWorkspacesBeforeProjectsAndCaps(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"B.xcodeproj", "A.xcodeproj", "App.xcworkspace"} {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := XcodeProjects(dir, 0), []string{"App.xcworkspace", "A.xcodeproj", "B.xcodeproj"}; !reflect.DeepEqual(got, want) {
		t.Errorf("projects %q, want %q", got, want)
	}
	if got := XcodeProjects(dir, 2); len(got) != 2 || got[0] != "App.xcworkspace" {
		t.Errorf("capped projects %q", got)
	}
	if got := XcodeProjects(filepath.Join(dir, "missing"), 2); got != nil {
		t.Errorf("a missing folder lists %q, want nothing", got)
	}
}
