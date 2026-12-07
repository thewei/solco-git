package nativeui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"

	"github.com/thewei/solco-git/internal/settings"
)

/**
 * [INPUT]: locales/*.json、本包的非测试源码（找出用到的键）、真实窗口按 zh-Hans / zh-Hant / en 渲染
 * [OUTPUT]: 目录的合同：三种语言键集一致且都不是空串；每条都是合法 ICU 消息；占位符三语一致；术语表里的译法被钉住（获取/抓取、储藏/貯存、子模组/子模組…）；源码里用到的键都在目录里、目录里没有死键；按语言渲染（同一窗口 zh-Hans 说「获取」、zh-Hant 说「抓取」、en 说 Fetch）；语言偏好只收界面提供的值，设置页的选择落进偏好
 * [POS]: i18n.go 与 locales/ 的回归；术语以设计稿 i18n 页术语表为准
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

var localeTags = []string{"en", "zh-Hans", "zh-Hant"}

func readLocale(t *testing.T, tag string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("locales", tag+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("%s.json: %v", tag, err)
	}
	out := map[string]string{}
	for k, v := range raw {
		if strings.HasPrefix(k, "@") {
			continue
		}
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s.json: %s is not a string", tag, k)
		}
		out[k] = s
	}
	return out
}

var placeholderRE = regexp.MustCompile(`\{(\w+)\s*[,}]`)

func placeholders(msg string) []string {
	seen := map[string]bool{}
	for _, m := range placeholderRE.FindAllStringSubmatch(msg, -1) {
		seen[m[1]] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestEveryLanguageHasEveryMessageWithTheSamePlaceholders(t *testing.T) {
	en := readLocale(t, "en")
	for _, tag := range localeTags[1:] {
		got := readLocale(t, tag)
		for key := range en {
			if _, ok := got[key]; !ok {
				t.Errorf("%s.json lacks %q", tag, key)
			}
		}
		for key, msg := range got {
			src, ok := en[key]
			if !ok {
				t.Errorf("%s.json has %q, which en.json lacks", tag, key)
				continue
			}
			if strings.TrimSpace(msg) == "" {
				t.Errorf("%s.json: %q is empty", tag, key)
			}
			if a, b := placeholders(src), placeholders(msg); !slices.Equal(a, b) {
				t.Errorf("%s.json: %q takes %v, en takes %v", tag, key, b, a)
			}
		}
	}
	for _, tag := range localeTags {
		for key, msg := range readLocale(t, tag) {
			if _, err := i18n.ParseMessage(msg); err != nil {
				t.Errorf("%s.json: %q is not a valid message: %v", tag, key, err)
			}
		}
	}
}

// The terms the design's glossary page settled (checked against Git's own
// zh_CN / zh_TW translations) stay as they were settled.
func TestGlossaryTermsStayAsSettled(t *testing.T) {
	hans, hant := readLocale(t, "zh-Hans"), readLocale(t, "zh-Hant")
	for _, tc := range []struct{ key, hans, hant string }{
		{"sync.fetch", "获取", "抓取"},
		{"sync.pull", "拉取", "拉取"},
		{"sync.push", "推送", "推送"},
		{"sec.stashes", "储藏", "貯存"},
		{"sec.submodules", "子模组", "子模組"},
		{"sec.worktrees", "工作树", "工作樹"},
		{"sec.remotes", "远程", "遠端"},
		{"nav.commits", "提交", "提交"},
		{"settings.nav.repositories", "仓库", "版本庫"},
	} {
		if hans[tc.key] != tc.hans || hant[tc.key] != tc.hant {
			t.Errorf("%s: zh-Hans %q / zh-Hant %q, the glossary says %q / %q", tc.key, hans[tc.key], hant[tc.key], tc.hans, tc.hant)
		}
	}
}

// Keys named in the source are in the catalog, and every key of the catalog is
// named somewhere: a typo shows as a key on screen, a dead key as clutter.
func TestCatalogKeysAndSourceAgree(t *testing.T) {
	en := readLocale(t, "en")
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	keyRE := regexp.MustCompile(`"((?:nav|sync|sec|commits|table|settings|time)\.[A-Za-z]+(?:\.[A-Za-z]+)*)"`)
	used := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keyRE.FindAllStringSubmatch(string(data), -1) {
			used[m[1]] = true
			if _, ok := en[m[1]]; !ok {
				t.Errorf("%s names the message %q, which the catalog lacks", f, m[1])
			}
		}
	}
	for key := range en {
		if !used[key] {
			t.Errorf("the catalog has %q, which no source names", key)
		}
	}
}

func TestMessagesFormatInEveryLanguage(t *testing.T) {
	for _, tc := range []struct {
		loc, want string
		got       string
	}{
		{"en", "200 of 5,321 commits", commitsSummary("en", 200, 5321, -1)},
		{"zh-Hans", "已载入 200 / 共 5,321 个提交", commitsSummary("zh-Hans", 200, 5321, -1)},
		{"zh-Hant", "已載入 200 / 共 5,321 個提交", commitsSummary("zh-Hant", 200, 5321, -1)},
		{"zh-Hans", "1 个提交", commitsSummary("zh-Hans", 1, 1, -1)},
		{"en", "1 commit", commitsSummary("en", 1, 1, -1)},
		{"zh-Hans", "12 / 200 个提交", commitsSummary("zh-Hans", 200, 200, 12)},
		{"zh-Hans", "按日期↓排序 · 只排序已载入的 200 个提交，不是全部 5,321 个", commitsSortNote("zh-Hans", "日期", true, 200, 5321)},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.loc, tc.got, tc.want)
		}
	}
	if got := appCatalog.Format("zh-Hans", "no.such.key", nil); got != "no.such.key" {
		t.Errorf("a missing key comes back as itself, got %q", got)
	}
	// A language the catalog lacks falls back to English, not to a key.
	if got := appCatalog.Format("fr", "sync.fetch", nil); got != "Fetch" {
		t.Errorf("an unshipped language reads English, got %q", got)
	}
	// zh-TW is Traditional.
	if got := appCatalog.Format("zh-TW", "sync.fetch", nil); got != "抓取" {
		t.Errorf("zh-TW reads the Traditional catalog, got %q", got)
	}
}

func TestTheWindowSpeaksTheLanguageItIsShownIn(t *testing.T) {
	root := gitFixture(t, "speaks")
	for _, tc := range []struct {
		locale          string
		fetch, commits  string
		notFetch        string
		sectionBranches string
	}{
		{"en", "Fetch", "Commits", "获取", "Branches"},
		{"zh-Hans", "获取", "提交", "Fetch", "分支"},
		{"zh-Hant", "抓取", "提交", "Fetch", "分支"},
	} {
		w, pump := newTestWindow(t)
		sh := openAndLoad(t, w, pump, root)
		tt := newTester(w, 1280, 800, true)
		tt.SetLocale(tc.locale)
		sh.showGitCommits()
		pump.until(t, "the commit list", func() bool { return len(sh.git.commits) > 0 })
		settle(tt, pump, 3)
		for _, want := range []string{tc.fetch, tc.commits, tc.sectionBranches} {
			if !tt.HasText(want) {
				t.Errorf("%s: no %q on screen: %q", tc.locale, want, tt.Texts())
			}
		}
		if tc.locale != "en" && tt.HasText(tc.notFetch) {
			t.Errorf("%s still says %q: %q", tc.locale, tc.notFetch, tt.Texts())
		}
		if tc.locale == "en" && tt.HasText("sync.fetch") {
			t.Errorf("a raw key on screen: %q", tt.Texts())
		}
	}
}

func TestTheLanguagePreferenceTakesOnlyWhatTheUIOffers(t *testing.T) {
	for in, want := range map[string]string{"": "", "en": "en", "zh-Hans": "zh-Hans", "zh-Hant": "zh-Hant", "fr": "", "zh": "", "EN": ""} {
		if got := normalizeLanguage(in); got != want {
			t.Errorf("normalizeLanguage(%q) = %q, want %q", in, got, want)
		}
	}
	w, _ := newTestWindow(t)
	w.change(func(v *settings.Settings) { v.General.Language = "zh-Hant" })
	if w.settings.General.Language != "zh-Hant" {
		t.Fatalf("the choice is kept: %q", w.settings.General.Language)
	}
}

func TestSettingsLanguagePageChoosesTheLanguage(t *testing.T) {
	root := gitFixture(t, "lang-page")
	w, pump := newTestWindow(t)
	openAndLoad(t, w, pump, root)
	tt := newTester(w, 1280, 800, true)
	w.settingsOpen, w.settingsPage = true, settingsPageLanguage
	settle(tt, pump, 3)
	for _, want := range []string{"Display language", "System", "Following the system: English."} {
		if !tt.HasText(want) {
			t.Fatalf("the Language page lacks %q: %q", want, tt.Texts())
		}
	}
	w.change(func(v *settings.Settings) { v.General.Language = "zh-Hans" })
	tt.SetLocale("zh-Hans") // what MyGo does once the app's language changes
	settle(tt, pump, 3)
	for _, want := range []string{"显示语言", "当前显示：简体中文。", "语言"} {
		if !tt.HasText(want) {
			t.Fatalf("the page does not speak Simplified Chinese (%q missing): %q", want, tt.Texts())
		}
	}
}

func TestEvidenceSimplifiedChineseCommits(t *testing.T) {
	root := longHistory(t, "zh-evidence", 250)
	sh, pump, tt := historyShell(t, root)
	pump.until(t, "the real total", func() bool { return sh.git.commitTotal == 250 })
	tt.SetLocale("zh-Hans")
	sh.setTableSort("commits", tableSort{ID: "date", Desc: true})
	settle(tt, pump, 3)
	saveEvidence(t, "commits-zh-hans-sorted", tt)
	for _, want := range []string{"获取", "说明", "作者", "取消排序"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
}

func TestRelativeTimeFollowsTheLanguage(t *testing.T) {
	now := timeNow()
	for _, tc := range []struct {
		loc  string
		ago  time.Duration
		want string
	}{
		{"en", 10 * time.Second, "just now"},
		{"zh-Hans", 10 * time.Second, "刚刚"},
		{"zh-Hant", 10 * time.Second, "剛剛"},
		{"en", 5 * time.Minute, "5m ago"},
		{"zh-Hans", 5 * time.Minute, "5分钟前"},
		{"zh-Hant", 3 * time.Hour, "3 小時前"},
		{"en", 3 * 24 * time.Hour, "3d ago"},
	} {
		if got := gdRelativeTime(tc.loc, now.Add(-tc.ago)); got != tc.want {
			t.Errorf("%s, %v ago: got %q, want %q", tc.loc, tc.ago, got, tc.want)
		}
	}
}
