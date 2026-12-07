package nativeui

/**
 * [INPUT]: msgids/{zh-Hans,zh-Hant}.json、locales/{en,zh-Hans,zh-Hant}.json（ARB 风格 JSON + ICU 消息，embed 进二进制）、MyGo 的 i18n.Catalog、settings.General.Language（"" 跟随系统 / en / zh-Hans / zh-Hant）
 * [OUTPUT]: T / tNow（英文即 msgid 的静态界面文字，译文在 msgids/*.json，缺译显示英文）、Tf / tNowf（带 {i} 占位与英文单复数的句子）、N（表格里「稍后经 T 显示」的英文标记）、dynamicMsgids（经变量到达 T 的文字的登记）、appCatalog（已 Register：MyGo 的控件与菜单文案随同一语言）、tr / trNow（按当前语言格式化一条消息，缺键时原样返回键名，一眼可见）、uiLanguages / languageTag（设置里的语言菜单）、normalizeLanguage、Window.syncLanguage（把偏好交给 MyGo 的 App.SetLocale：立即重绘、不用重启）
 * [POS]: 2026-12-07 UI v2 的国际化目录。源语言 en；Git 自己的输出、提交说明、文件名、代码、用户数据一律不翻译。一条字符串进目录要三种语言都有（i18n_test.go 校验键齐全、占位符一致、术语表）；术语以设计稿 i18n 页「术语表」为准（已对照 Git 官方 zh_CN / zh_TW 翻译核对）。界面文字（含菜单栏、表格、拼接句）已迁；不翻译的清单在 CLAUDE.md
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

//go:embed locales/*.json
var localeFiles embed.FS

// appCatalog is the app's catalog: English first, then the languages the UI
// is translated to. Registered, so the languages it ships are the app's.
var appCatalog = mustAppCatalog()

func mustAppCatalog() *i18n.Catalog {
	files, err := fs.Sub(localeFiles, "locales")
	if err != nil {
		panic(err)
	}
	c, err := i18n.NewCatalog(files, "en")
	if err != nil {
		panic(err)
	}
	i18n.Register(c)
	return c
}

//go:embed msgids/*.json
var msgidFiles embed.FS

// msgids are the plain-text translations of interface text that is written in
// English at its call site: T(c, "Fetch"). English is the msgid, so source
// reads as it renders and a missing translation shows English, never a key.
// language tag -> English text -> translation. No ICU: these are literals.
var msgids = mustMsgids()

func mustMsgids() map[string]map[string]string {
	out := map[string]map[string]string{}
	entries, err := msgidFiles.ReadDir("msgids")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		data, err := msgidFiles.ReadFile("msgids/" + e.Name())
		if err != nil {
			panic(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(data, &m); err != nil {
			panic(e.Name() + ": " + err.Error())
		}
		out[strings.TrimSuffix(e.Name(), ".json")] = m
	}
	return out
}

// dynamicMsgids are English texts that reach T through a variable rather than
// a literal at the call: Git operation names (they are also the keys of
// autostashOps, integrationOps…, so the code keeps them in English and says
// them with tNow(name)), sequencer kinds, confirm-button labels, reset-mode
// texts. The source scan cannot see them, so they are listed here; the test
// checks each has a translation and that no other entry is dead.
var dynamicMsgids = []string{
	"Abort",
	"Abort cherry-pick",
	"Abort merge",
	"Abort rebase",
	"Abort revert",
	"Add Remote",
	"Add Worktree",
	"Amend",
	"Apply Patch",
	"Check Out",
	"Check Out Branch",
	"Check Out Commit",
	"Cherry-pick",
	"Cherry-pick Commit",
	"Cherry-pick Commits",
	"Confirm",
	"Continue",
	"Continue cherry-pick",
	"Continue merge",
	"Continue rebase",
	"Continue revert",
	"Create Fixup",
	"Create Tag",
	"Delete",
	"Delete Branch",
	"Delete Remote Branch",
	"Delete Remote Tag",
	"Delete Tag",
	"Discard",
	"Discard & Delete",
	"Drop All",
	"Drop All Stashes",
	"Drop Stash",
	"Edit Remote",
	"Fast-Forward",
	"Fast-forward Merge",
	"Fixup Commit",
	"Git operation",
	"Hard",
	"Ignore",
	"Merge",
	"Merge Commit",
	"Mixed",
	"Move to Worktree",
	"Moves the current branch to this commit and rewrites the files to match. Needs a clean working tree; the dropped commits stay in Git's reflog.",
	"Moves the current branch to this commit. The commits after it become staged changes.",
	"Moves the current branch to this commit. The commits after it become unstaged changes; nothing is deleted.",
	"New Branch",
	"Pull",
	"Recover",
	"Redo",
	"Remove",
	"Remove Remote",
	"Remove Submodule",
	"Remove Worktree",
	"Rename Branch",
	"Rename Remote",
	"Rename Stash",
	"Reset",
	"Resolve Conflict",
	"Restore",
	"Restore File",
	"Revert Commit",
	"Reword Commit",
	"Send to Worktree",
	"Set Upstream",
	"Soft",
	"Squash Fixups",
	"Squash Merge",
	"Stage Lines",
	"Stash Apply",
	"Stash Lines",
	"Stash Pop",
	"Undo",
	"Undo Commit",
	"Unset Upstream",
	"Unstage Lines",
	"Update Submodule",
	"cherry-pick",
	"merge",
	"rebase",
	"redo",
	"revert",
	"undo",
}

// msgLangs caches which translated language a locale resolves to.
var msgLangs sync.Map // locale -> language tag ("" = English)

// msgLang resolves a locale (zh-Hans-CN, zh-TW, en-GB…) to the language the
// catalog has for it, by asking the catalog itself so both agree.
func msgLang(locale string) string {
	if v, ok := msgLangs.Load(locale); ok {
		return v.(string)
	}
	lang := ""
	if _, got, ok := appCatalog.Message(locale, "nav.changes"); ok && got != appCatalog.Source() {
		lang = got
	}
	msgLangs.Store(locale, lang)
	return lang
}

func translate(locale, english string) string {
	if lang := msgLang(locale); lang != "" {
		if s, ok := msgids[lang][english]; ok {
			return s
		}
	}
	return english
}

// T says interface text written in English in the language the window shows.
// Text without a translation reads in English.
func T(c *ui.Context, english string) string {
	return translate(c.Locale(), english)
}

// tNow is T for code with no frame at hand (a toast, a menu).
func tNow(english string) string {
	return translate(i18n.Locale(), english)
}

// expand fills a message's {i} places with args. {i:one|other} is English's
// counted noun: the count, then the singular for 1 and the plural otherwise;
// a translation just says {i} and writes its own unit.
func expand(msg string, args []any) string {
	if !strings.Contains(msg, "{") {
		return msg
	}
	var out strings.Builder
	for i := 0; i < len(msg); i++ {
		if msg[i] != '{' {
			out.WriteByte(msg[i])
			continue
		}
		end := strings.IndexByte(msg[i:], '}')
		if end < 0 {
			out.WriteString(msg[i:])
			break
		}
		body := msg[i+1 : i+end]
		idx, forms, counted := body, "", false
		if colon := strings.IndexByte(body, ':'); colon >= 0 {
			idx, forms, counted = body[:colon], body[colon+1:], true
		}
		n, err := strconv.Atoi(idx)
		if err != nil || n < 0 || n >= len(args) {
			out.WriteString(msg[i : i+end+1])
			i += end
			continue
		}
		if counted {
			one, many, _ := strings.Cut(forms, "|")
			count, _ := strconv.Atoi(strings.ReplaceAll(fmt.Sprint(args[n]), ",", ""))
			noun := many
			if count == 1 {
				noun = one
			}
			fmt.Fprintf(&out, "%v %s", args[n], noun)
		} else {
			fmt.Fprint(&out, args[n])
		}
		i += end
	}
	return out.String()
}

// N marks English text that is displayed later through T (a table's label, a
// context's title): it returns its argument, and tells the reader and the
// coverage test that the text needs a translation.
func N(english string) string { return english }

// Tf is T for a sentence with places: Tf(c, "Saved {0}", name). Places hold
// text that is not translated (file names, Git's own words, counts).
func Tf(c *ui.Context, english string, args ...any) string {
	return expand(translate(c.Locale(), english), args)
}

// tNowf is tNow for a sentence with places (a toast).
func tNowf(english string, args ...any) string {
	return expand(translate(i18n.Locale(), english), args)
}

// msgArgs turns alternating names and values into a message's arguments:
// tr(c, "key", "count", 3, "name", "x").
func msgArgs(kv []any) map[string]any {
	if len(kv) == 0 {
		return nil
	}
	args := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if name, ok := kv[i].(string); ok {
			args[name] = kv[i+1]
		}
	}
	return args
}

// tr says message key in the language the window shows. A key the catalog
// lacks comes back as itself, which a test and the eye both notice.
func tr(c *ui.Context, key string, kv ...any) string {
	return appCatalog.Format(c.Locale(), key, msgArgs(kv))
}

// trNow is tr for code with no frame at hand (a toast, a menu): the language
// the app shows now.
func trNow(key string, kv ...any) string {
	return appCatalog.Format(i18n.Locale(), key, msgArgs(kv))
}

// uiLanguages are the languages the Settings menu offers, in order: the
// system's choice ("") first, then each language by its own name.
var uiLanguages = []string{"", "en", "zh-Hans", "zh-Hant"}

// languageLabel is a language's menu text: its own name (an autonym, so a
// reader who lost the UI can still find theirs); "" is the system's choice.
func languageLabel(c *ui.Context, tag string) string {
	if tag == "" {
		return tr(c, "settings.language.system")
	}
	return i18n.Autonym(tag)
}

// languageLabels lists the menu texts in uiLanguages order.
func languageLabels(c *ui.Context) []string {
	out := make([]string, len(uiLanguages))
	for i, tag := range uiLanguages {
		out[i] = languageLabel(c, tag)
	}
	return out
}

// languageTag is the tag a menu text stands for ("" when unknown: follow the system).
func languageTag(c *ui.Context, label string) string {
	for _, tag := range uiLanguages {
		if languageLabel(c, tag) == label {
			return tag
		}
	}
	return ""
}

// normalizeLanguage keeps a stored language to those the UI offers.
func normalizeLanguage(tag string) string {
	for _, known := range uiLanguages {
		if tag == known {
			return tag
		}
	}
	return ""
}

// syncLanguage hands Settings → Language to MyGo, which redraws the window
// and its menus in it at once and says MyGo's own controls in it. Headless
// windows leave the framework alone.
func (w *Window) syncLanguage() {
	if w.win == nil {
		return
	}
	mygo.App.SetLocale(w.settings.General.Language)
	w.refreshMenu() // the menu bar is built with text: build it again in the new language
}
