package nativeui

/**
 * [INPUT]: locales/{en,zh-Hans,zh-Hant}.json（ARB 风格 JSON + ICU 消息，embed 进二进制）、MyGo 的 i18n.Catalog、settings.General.Language（"" 跟随系统 / en / zh-Hans / zh-Hant）
 * [OUTPUT]: appCatalog（已 Register：MyGo 的控件与菜单文案随同一语言）、tr / trNow（按当前语言格式化一条消息，缺键时原样返回键名，一眼可见）、uiLanguages / languageTag（设置里的语言菜单）、normalizeLanguage、Window.syncLanguage（把偏好交给 MyGo 的 App.SetLocale：立即重绘、不用重启）
 * [POS]: 2026-12-07 UI v2 的国际化目录。源语言 en；Git 自己的输出、提交说明、文件名、代码、用户数据一律不翻译。一条字符串进目录要三种语言都有（i18n_test.go 校验键齐全、占位符一致、术语表）；术语以设计稿 i18n 页「术语表」为准（已对照 Git 官方 zh_CN / zh_TW 翻译核对）。尚未迁移的界面仍是英文字面量，逐面迁移，未迁的清单在 CLAUDE.md
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"embed"
	"io/fs"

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
}
