package platform

import (
	"strings"
	"testing"
)

// The first two literals are also in nativeui's TestOpenURLParsing and in
// Solco's own link builder: a change to the shape of the link breaks all.
func TestSolcoGitOpenURL(t *testing.T) {
	cases := []struct {
		repo, view, file string
		want             string
		ok               bool
	}{
		{"/Users/me/src/app", "files", "src/main.go", "solcogit://open?file=src%2Fmain.go&repo=%2FUsers%2Fme%2Fsrc%2Fapp&view=files", true},
		{"/Users/me/src/app", "changes", "", "solcogit://open?repo=%2FUsers%2Fme%2Fsrc%2Fapp&view=changes", true},
		{"/Users/me/app/", "", "", "solcogit://open?repo=%2FUsers%2Fme%2Fapp", true},
		{"/Users/me/a/../b", "commits", "", "solcogit://open?repo=%2FUsers%2Fme%2Fb&view=commits", true},
		{"/tmp/a b", "", "", "solcogit://open?repo=%2Ftmp%2Fa+b", true},
		{"relative/path", "", "", "", false},
		{"", "", "", "", false},
		{"/tmp/x\x00y", "", "", "", false},
		{"/tmp/x", "", "a\x00b", "", false},
		{"/" + strings.Repeat("a", maxGitLink), "", "", "", false},
	}
	for _, c := range cases {
		got, ok := SolcoGitOpenURL(c.repo, c.view, c.file)
		if ok != c.ok || got != c.want {
			t.Errorf("SolcoGitOpenURL(%.40q, %q, %q) = %q, %v; want %q, %v", c.repo, c.view, c.file, got, ok, c.want, c.ok)
		}
	}
}
