package platform

import (
	"net/url"
	"path/filepath"
	"strings"
)

const (
	// SolcoGitBundleID is Solco Git's bundle identifier (mygo.config.ts
	// `identifier`): the command line tool hands its link to exactly this app.
	SolcoGitBundleID = "com.whstudio.solcogit"
	// maxGitLink bounds the link, as the app's own parser does
	// (nativeui maxOpenURLLen).
	maxGitLink = 8192
)

// SolcoGitOpenURL is the link that asks Solco Git to show a repository:
// solcogit://open?repo=<absolute folder>[&view=changes|commits|files][&file=<path in the repository>].
// repo must be absolute; view and file are optional. ok is false when the
// pieces cannot be put in a link the app accepts. The shape is pinned by this
// package's TestSolcoGitOpenURL and by nativeui's TestOpenURLParsing and
// TestCLILinksParseBack, which share the same two literals as Solco's own link
// builder, so a change to the shape breaks all of them.
func SolcoGitOpenURL(repo, view, file string) (link string, ok bool) {
	if !filepath.IsAbs(repo) || strings.ContainsRune(repo, 0) || strings.ContainsRune(file, 0) {
		return "", false
	}
	query := url.Values{}
	query.Set("repo", filepath.Clean(repo))
	if view != "" {
		query.Set("view", view)
	}
	if file != "" {
		query.Set("file", file)
	}
	link = "solcogit://open?" + query.Encode()
	if len(link) > maxGitLink {
		return "", false
	}
	return link, true
}
