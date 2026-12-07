package nativeui

/**
 * [INPUT]: 依赖 aicommit 包（Build/Messages/Client/Describe）、ai_service.go 的窗口级 key 缓存与配置、git_review_split.go 的快速提交输入框、gitSnapshot 的变更快照
 * [OUTPUT]: 对外提供 Shell.ai（草稿状态：空闲/生成中/已出稿/失败/需设置）、aiStart / aiStop / aiDiscard、aiSubjectButton（主题输入框内右端的 ✦ / 停止，设计稿位置）、aiBar（出稿后的再生成与丢弃、失败与未设置的提示）、aiScopeLine（输入框下的发送范围）、aiPreviewSheet（「将发送的内容」确认页）
 * [POS]: 输入框与 AI 之间的唯一一层：草稿只写进主题/描述两个字段（用户随时可改、可丢弃），失败不改任何内容；真正的请求构造与网络都在 aicommit 包，key 在钥匙串
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/aicommit"
	"github.com/thewei/solco-git/internal/settings"
)

// aiTimeout bounds one request; Stop ends it sooner.
const aiTimeout = 90 * time.Second

// aiPhase is where the composer's draft stands.
type aiPhase int

const (
	aiIdle    aiPhase = iota
	aiRunning         // a request is out
	aiDone            // a draft sits in the fields, still as it landed
	aiFailed          // the last request failed; nothing was changed
	aiSetup           // ✦ was pressed before AI Commit is set up
)

// aiDraftState is one repository's composer draft.
type aiDraftState struct {
	phase  aiPhase
	gen    int
	cancel context.CancelFunc

	// subject and body are the draft as it landed; prev* what the fields held
	// before the first draft, so Discard puts it back.
	subject, body         string
	prevSubject, prevBody string

	err, host   string
	failSubject string // the subject when it failed: typing clears the notice

	// payload is what the running request carries (and what the sheet shows).
	payload      aicommit.Payload
	sheet        bool
	sheetTweak   aicommit.Tweak
	sheetLang    string
	previewed    bool // the sheet was confirmed once this session
	dontAskAgain bool
}

// owns is whether the fields still hold the draft exactly as it landed.
func (a *aiDraftState) owns(s *Shell) bool {
	return a.subject != "" && s.gitQuickSubject == a.subject && s.gitQuickBody == a.body
}

// aiSync retires what no longer holds: an edited draft is the user's own, a
// failure is forgotten once they type, the setup notice once it is set up.
func (s *Shell) aiSync(cfg aicommit.Config) {
	a := &s.ai
	switch a.phase {
	case aiDone:
		if !a.owns(s) {
			a.phase, a.subject, a.body = aiIdle, "", ""
		}
	case aiFailed:
		if s.gitQuickSubject != a.failSubject {
			a.phase = aiIdle
		}
	case aiSetup:
		if cfg.Ready(s.w.aiKeyPresent(cfg)) {
			a.phase = aiIdle
		}
	}
}

// aiRecent is the last subjects of this repository, newest first: the style
// examples.
func (s *Shell) aiRecent(cfg aicommit.Config) []string {
	if !cfg.Examples || s.git == nil {
		return nil
	}
	commits := s.git.commits
	if len(commits) == 0 && s.git.root != "" {
		// The graph is read in the background and may not be here yet; the
		// last few subjects are one cheap read.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		commits, _ = s.git.runner.ListCommits(ctx, s.git.root, aicommit.ExampleSubjects)
	}
	var out []string
	for _, ci := range commits {
		if sub := strings.TrimSpace(ci.Subject); sub != "" {
			out = append(out, sub)
		}
		if len(out) == aicommit.ExampleSubjects {
			break
		}
	}
	return out
}

// aiStart is the ✦ press (and Regenerate / Shorter / More detail): decide what
// would be sent, show it first when the settings say so, then ask the endpoint.
func (s *Shell) aiStart(lang string, tweak aicommit.Tweak) {
	a := &s.ai
	if a.phase == aiRunning || a.sheet || s.git == nil {
		return
	}
	cfg := s.w.aiConfig()
	if !cfg.Ready(s.w.aiKeyPresentNow(cfg)) {
		a.phase = aiSetup
		return
	}
	if err := aicommit.ValidEndpoint(cfg.Endpoint); err != nil {
		s.aiFail(cfg, aiFailureText(aicommit.Classify(err), cfg.Host()))
		return
	}
	p := aicommit.Build(s.gitSnapshot(), cfg, s.aiRecent(cfg))
	if p.Empty() {
		s.status = tNow("Nothing to describe yet. Stage a change first.")
		return
	}
	a.payload = p
	if cfg.PreviewFirst && !a.previewed {
		a.sheet, a.sheetTweak, a.sheetLang = true, tweak, lang
		return
	}
	s.aiSend(cfg, p, lang, tweak)
}

// aiFailureText says a failure in one line, in the app's language. host is the
// endpoint's host, for the failures that name it.
func aiFailureText(f aicommit.Failure, host string) string {
	switch f.Reason {
	case aicommit.ReasonTimeout:
		return tNow("The request timed out.")
	case aicommit.ReasonRejected:
		return tNowf("{0} · the key was rejected.", f.Status)
	case aicommit.ReasonNotFound:
		return tNowf("{0} · the endpoint or the model was not found.", f.Status)
	case aicommit.ReasonRateLimited:
		return tNowf("{0} · too many requests; try again in a moment.", f.Status)
	case aicommit.ReasonStatus:
		if f.Text != "" {
			return tNowf("{0} · {1}", f.Status, f.Text)
		}
		return tNowf("HTTP {0}", f.Status)
	case aicommit.ReasonNoKey:
		return tNowf("The Keychain has no key for {0}.", host)
	case aicommit.ReasonBadEndpoint:
		return tNow("The endpoint is not a valid URL.")
	case aicommit.ReasonInsecure:
		return tNow("The endpoint must use https. Plain http is only allowed for this Mac.")
	}
	return f.Text
}

// aiFromMenu is Repository → Generate Commit Message with AI (⌥⌘G): it brings
// the commit box into view — the draft lands there — and presses ✦ for it.
func (s *Shell) aiFromMenu() {
	if s.git == nil {
		return
	}
	if s.currentView() != viewChanges {
		s.showView(viewChanges)
	}
	s.keyFocusSubject = true
	s.aiStart(msgLang(i18n.Locale()), aicommit.TweakNone)
}

// aiFail shows a failure; the fields are left as they were.
func (s *Shell) aiFail(cfg aicommit.Config, text string) {
	a := &s.ai
	a.phase, a.err, a.host, a.failSubject = aiFailed, text, cfg.Host(), s.gitQuickSubject
}

// aiSend makes the request for exactly p, off the UI lane, and lands the draft
// back on it.
func (s *Shell) aiSend(cfg aicommit.Config, p aicommit.Payload, lang string, tweak aicommit.Tweak) {
	a := &s.ai
	if !a.owns(s) {
		a.prevSubject, a.prevBody = s.gitQuickSubject, s.gitQuickBody
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiTimeout)
	a.gen++
	gen := a.gen
	a.cancel = cancel
	a.phase, a.err, a.payload = aiRunning, "", p
	msgs := aicommit.Messages(p, cfg, lang, tweak)
	svc := s.w.ai
	account := cfg.Account()
	var (
		draft aicommit.Draft
		err   error
	)
	work := func() {
		defer cancel()
		key := ""
		if cfg.NeedsKey {
			if key, err = svc.secrets.Get(account); err != nil {
				return
			}
		}
		draft, err = svc.client.Generate(ctx, cfg, key, msgs)
	}
	apply := func() { s.aiLanded(gen, cfg, draft, err) }
	if s.win == nil {
		work()
		apply()
		return
	}
	go func() {
		work()
		s.onUI(apply)
	}()
}

// aiLanded takes a request's result. A stopped or superseded request (its
// generation is no longer current) is ignored.
func (s *Shell) aiLanded(gen int, cfg aicommit.Config, draft aicommit.Draft, err error) {
	a := &s.ai
	if gen != a.gen || a.phase != aiRunning {
		return
	}
	a.cancel = nil
	if err != nil {
		f := aicommit.Classify(err)
		if f.Reason == aicommit.ReasonCancelled {
			a.phase = aiIdle
			return
		}
		s.aiFail(cfg, aiFailureText(f, cfg.Host()))
		return
	}
	a.subject, a.body = draft.Subject, draft.Body
	if !cfg.Body {
		a.body = ""
	}
	s.gitQuickSubject, s.gitQuickBody = a.subject, a.body
	a.phase = aiDone
}

// aiStop ends a running request; nothing is written.
func (s *Shell) aiStop() {
	a := &s.ai
	if a.phase != aiRunning {
		return
	}
	a.gen++
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.phase = aiIdle
}

// aiDiscard puts back what the fields held before the draft.
func (s *Shell) aiDiscard() {
	a := &s.ai
	if a.owns(s) {
		s.gitQuickSubject, s.gitQuickBody = a.prevSubject, a.prevBody
	}
	a.phase, a.subject, a.body = aiIdle, "", ""
}

// aiSubjectButton is the ✦ inside the subject row (⌥⌘G in the composer); while
// a request is out it is a spinner and Stop.
func (s *Shell) aiSubjectButton(c *ui.Context, form ui.Element) {
	a := &s.ai
	if a.phase == aiRunning {
		ui.Spinner(c).Size(14, 14)
		if compactButton(c, T(c, "Stop")).KeepFocus().Clicked() {
			s.aiStop()
		}
		return
	}
	k := gorexColorsOf(c.Theme().Dark)
	button := gorexIconButton(c, k, iconSparkles, T(c, "Generate commit message"), T(c, "Generate commit message (⌥⌘G)"),
		a.phase == aiDone, gorexPaneBtn, gorexPaneGlyph)
	if button.Clicked() || (form.FocusWithin() && c.Shortcut(ui.Alt|ui.Super, ui.KeyG)) {
		s.aiStart(msgLang(c.Locale()), aicommit.TweakNone)
	}
}

// aiBar is what sits under the subject: after a draft its pill and the ways to
// change it; after a failure or before setup, a notice.
func (s *Shell) aiBar(c *ui.Context) {
	a := &s.ai
	lang := msgLang(c.Locale())
	switch a.phase {
	case aiDone:
		// Wraps: in the file column's width the five do not fit one line.
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			statusPill(c, T(c, "AI draft"), ToneInfo)
			if compactButton(c, T(c, "Regenerate")).KeepFocus().Clicked() {
				s.aiStart(lang, aicommit.TweakNone)
			}
			if compactButton(c, T(c, "Shorter")).KeepFocus().Clicked() {
				s.aiStart(lang, aicommit.TweakShorter)
			}
			if compactButton(c, T(c, "More detail")).KeepFocus().Clicked() {
				s.aiStart(lang, aicommit.TweakDetail)
			}
			if compactButton(c, T(c, "Discard draft")).KeepFocus().Clicked() {
				s.aiDiscard()
			}
		})
	case aiSetup:
		aiNotice(c, ToneInfo, T(c, "Set up AI Commit"),
			T(c, "Choose a provider and add a key in Settings. Nothing is sent until you do."), func() {
				if compactButton(c, T(c, "Settings…")).KeepFocus().Clicked() {
					s.w.openSettingsAt(settingsPageAI)
				}
			})
	case aiFailed:
		aiNotice(c, ToneWarning, Tf(c, "Couldn't reach {0}", a.host), a.err+" "+T(c, "Nothing was changed."), func() {
			if compactButton(c, T(c, "Regenerate")).KeepFocus().Clicked() {
				s.aiStart(lang, aicommit.TweakNone)
			}
		})
	}
}

// aiNotice is the composer's inline callout: a title, one line, an action.
func aiNotice(c *ui.Context, tone StatusTone, title, text string, action func()) {
	t := c.Theme()
	tokens := designTokens(t.Dark)
	ui.Row(c).FillWidth().Gap(8).Padding(6, 10).AlignItems(ui.Center).
		Radius(Radius().Row).Background(tokens.StatusBackground(tone, t.Dark)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(Typography().BodySmall).FontWeight(WeightSemibold).TextColor(tokens.StatusColor(tone, t.Dark))
			ui.Text(c, text).FontSize(Typography().Caption).TextColor(t.TextMuted)
		})
		action()
	})
}

// aiScopeName is what the scope sends, in words.
func aiScopeName(scope string) string {
	switch scope {
	case aicommit.ScopeNames:
		return tNow("file names")
	case aicommit.ScopeAll:
		return tNow("staged and unstaged changes")
	}
	return tNow("staged changes")
}

// aiScopeLine is the line under the form: which model reads which changes, and
// the way to see exactly what is sent; while a request is out, what is going.
func (s *Shell) aiScopeLine(c *ui.Context, cfg aicommit.Config, shown, staged int) {
	a := &s.ai
	if !cfg.Enabled || a.phase == aiSetup || a.phase == aiFailed {
		return
	}
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconSparkles).Size(12, 12).TextColor(t.TextMuted)
		var line string
		if a.phase == aiRunning {
			line = tNowf("Sending {0:file|files} · {1} to {2}", len(a.payload.Files), kbText(a.payload.Bytes), cfg.Host())
		} else {
			n := staged
			if cfg.Scope == aicommit.ScopeAll {
				n = shown
			}
			line = tNowf("{0} · {1} · {2}", cfg.Model, aiScopeName(cfg.Scope), n)
		}
		ui.Text(c, line).FontSize(Typography().Caption).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
		if a.phase != aiRunning {
			if compactButton(c, T(c, "What is sent")).KeepFocus().Clicked() {
				s.aiShowPayload(msgLang(c.Locale()))
			}
		}
	})
}

// aiShowPayload opens the sheet on what would be sent now.
func (s *Shell) aiShowPayload(lang string) {
	a := &s.ai
	cfg := s.w.aiConfig()
	if s.git == nil {
		return
	}
	p := aicommit.Build(s.gitSnapshot(), cfg, s.aiRecent(cfg))
	if p.Empty() {
		s.status = tNow("Nothing to describe yet. Stage a change first.")
		return
	}
	a.payload = p
	a.sheet, a.sheetTweak, a.sheetLang = true, aicommit.TweakNone, lang
}

// kbText is a size the sheet shows: bytes under 1 KB, else kilobytes with one
// decimal, a trailing .0 dropped.
func kbText(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1024), ".0") + " KB"
}

// aiPreviewSheet is "What is sent": the files and their sizes, what is left
// out, the style examples and how close the request is to its limit — shown
// before the first request of a session, and on demand. The request carries
// exactly this payload and nothing else.
func (s *Shell) aiPreviewSheet(c *ui.Context) {
	a := &s.ai
	if !a.sheet {
		return
	}
	cfg := s.w.aiConfig()
	t := c.Theme()
	p := a.payload
	ui.Modal(c, &a.sheet, func() {
		w, _ := modalBounds(c, 480, 0, 340, 0)
		ui.Column(c).Width(w).MaxWidth(540).MinWidth(0).Gap(Spacing().L).Children(func() {
			modalTitle(c, T(c, "What is sent"))
			ui.Text(c, Tf(c, "Only this goes to {0}. Your key stays in the Keychain and is never part of it.", cfg.Host())).
				FontSize(Typography().Body).TextColor(t.TextMuted)

			ui.Scroll(c).FillWidth().MaxHeight(210).Children(func() {
				ui.Column(c).FillWidth().Gap(Spacing().XS).Children(func() {
					for _, f := range p.Files {
						ui.Row(c).FillWidth().Gap(Spacing().S).AlignItems(ui.Center).Children(func() {
							ui.Text(c, f.Path).FontSize(Typography().BodySmall).Font(gdCodeFont()).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
							ui.Text(c, fmt.Sprintf("+%d", f.Additions)).FontSize(Typography().Caption).TextColor(t.Success).Shrink(0)
							ui.Text(c, fmt.Sprintf("−%d", f.Deletions)).FontSize(Typography().Caption).TextColor(t.Danger).Shrink(0)
							size := kbText(f.Bytes)
							if f.Mode != aicommit.ModeDiff {
								size = T(c, "name only")
							}
							ui.Text(c, size).FontSize(Typography().Caption).TextColor(t.TextMuted).Width(70).Shrink(0).TextAlign(ui.End)
						})
					}
					if p.More > 0 {
						ui.Text(c, Tf(c, "and {0:file|files} more, past the size limit", p.More)).FontSize(Typography().Caption).TextColor(t.TextMuted)
					}
				})
			})

			if len(p.LeftOut) > 0 {
				ui.Column(c).FillWidth().Gap(Spacing().XXS).Children(func() {
					sectionLabel(c, T(c, "Left out"))
					for i, path := range p.LeftOut {
						if i == 6 {
							ui.Text(c, Tf(c, "and {0} more", len(p.LeftOut)-i)).FontSize(Typography().Caption).TextColor(t.TextMuted)
							break
						}
						ui.Text(c, path).FontSize(Typography().BodySmall).Font(gdCodeFont()).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					}
				})
			}
			if len(p.Examples) > 0 {
				ui.Column(c).FillWidth().Gap(Spacing().XXS).Children(func() {
					sectionLabel(c, Tf(c, "Style examples: last {0} subjects", len(p.Examples)))
					for _, sub := range p.Examples {
						ui.Text(c, sub).FontSize(Typography().BodySmall).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					}
				})
			}

			ui.Column(c).FillWidth().Gap(Spacing().XS).Children(func() {
				ui.Progress(c, min(1, float64(p.Bytes)/float64(max(p.Limit, 1)))).FillWidth().Label(T(c, "Size of the request"))
				ui.Text(c, Tf(c, "{0} of {1} limit", kbText(p.Bytes), kbText(p.Limit))).FontSize(Typography().Caption).TextColor(t.TextMuted)
			})

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Spacing().M).Children(func() {
				ui.Checkbox(c, &a.dontAskAgain, T(c, "Don't ask again"))
				ui.Spacer(c)
				if regularButton(c, T(c, "Cancel")).Clicked() {
					a.sheet = false
				}
				if regularPrimaryButton(c, T(c, "Generate")).AutoFocus().Clicked() {
					a.sheet = false
					a.previewed = true
					if a.dontAskAgain {
						s.w.change(func(v *settings.Settings) { v.AI.NoPreviewFirst = true })
					}
					s.aiSend(cfg, p, a.sheetLang, a.sheetTweak)
				}
			})
		})
	})
}
