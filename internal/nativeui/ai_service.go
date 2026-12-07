package nativeui

/**
 * [INPUT]: 依赖 aicommit 包的配置/客户端/Secrets（macOS 钥匙串）、window.go 的偏好与窗口句柄
 * [OUTPUT]: 对外提供 aiService（窗口级：钥匙串里「有没有 key」的缓存、保存/移除 key、测试连接、设置页的延迟提交输入框）、Window.aiConfig / aiKeyPresent / aiAsync
 * [POS]: AI Commit 的窗口侧：设置页（ai_settings.go）与每个仓库的输入框（ai_commit.go）共用一份；key 只经过这里进出钥匙串，不进设置、不进日志
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"context"
	"strings"
	"time"

	"github.com/thewei/solco-git/internal/aicommit"
)

// newAISecrets is where a window gets its key store: the macOS Keychain. Tests
// replace it, so no test ever touches the real one.
var newAISecrets = func() aicommit.Secrets { return aicommit.NewKeychain() }

// aiTestPhase is the Test connection button's state.
type aiTestPhase int

const (
	aiTestIdle aiTestPhase = iota
	aiTestRunning
	aiTestOK
	aiTestFailed
)

// aiService is what the Window keeps for AI Commit. It is only touched on the
// UI lane.
type aiService struct {
	secrets aicommit.Secrets
	client  *aicommit.Client

	// The Keychain's answer for one account, read in the background: keyKnown
	// says hasKey is real, keyBusy that a read or a write is out.
	keyAccount string
	keyKnown   bool
	hasKey     bool
	keyBusy    bool
	// keyInput is what was typed into the key field; it is cleared the moment
	// Save is pressed and never written anywhere but the Keychain.
	keyInput string
	keyErr   string

	// The last Test connection, for the endpoint and model it was run against.
	testPhase aiTestPhase
	testFor   string
	testText  string
	testGen   int

	// fields holds the settings page's text boxes (deferredText).
	fields map[string]*deferredField
}

func newAIService() *aiService {
	return &aiService{secrets: newAISecrets(), client: &aicommit.Client{}, fields: map[string]*deferredField{}}
}

// aiConfig is the stored options with every default resolved.
func (w *Window) aiConfig() aicommit.Config { return aicommit.FromSettings(w.settings.AI) }

// aiAsync runs work off the UI lane and apply back on it; with no native window
// (headless tests) both run inline, in order.
func (w *Window) aiAsync(work, apply func()) {
	if w.win == nil {
		work()
		apply()
		return
	}
	go func() {
		work()
		w.win.Update(apply)
	}()
}

// aiKeyPresent is whether the Keychain holds a key for cfg's endpoint, from the
// cache. A account not read yet starts a read and says "no" until it lands.
func (w *Window) aiKeyPresent(cfg aicommit.Config) bool {
	a := w.ai
	account := cfg.Account()
	if a.keyAccount != account {
		a.keyAccount, a.keyKnown, a.hasKey = account, false, false
	}
	if a.keyKnown || a.keyBusy || account == "" || !cfg.NeedsKey {
		return a.hasKey
	}
	a.keyBusy = true
	var has bool
	w.aiAsync(func() {
		_, err := a.secrets.Get(account)
		has = err == nil
	}, func() {
		a.keyBusy = false
		if a.keyAccount == account {
			a.keyKnown, a.hasKey = true, has
		}
	})
	return a.hasKey
}

// aiKeyPresentNow is aiKeyPresent for a click: an unread account is read right
// here, so the click acts on the real answer.
func (w *Window) aiKeyPresentNow(cfg aicommit.Config) bool {
	a := w.ai
	account := cfg.Account()
	if account == "" || !cfg.NeedsKey {
		return false
	}
	if a.keyAccount == account && a.keyKnown {
		return a.hasKey
	}
	_, err := a.secrets.Get(account)
	a.keyAccount, a.keyKnown, a.hasKey = account, true, err == nil
	return a.hasKey
}

// aiSaveKey files the typed key in the Keychain under the endpoint's account.
func (w *Window) aiSaveKey(cfg aicommit.Config) {
	a := w.ai
	key := strings.TrimSpace(a.keyInput)
	if key == "" || a.keyBusy {
		return
	}
	if err := aicommit.ValidEndpoint(cfg.Endpoint); err != nil {
		a.keyErr = aiFailureText(aicommit.Classify(err), cfg.Host())
		return
	}
	account := cfg.Account()
	a.keyInput, a.keyErr, a.keyBusy = "", "", true
	var failure error
	w.aiAsync(func() { failure = a.secrets.Set(account, key) }, func() {
		a.keyBusy = false
		if failure != nil {
			a.keyErr = tNowf("The Keychain would not keep the key: {0}", strings.ReplaceAll(failure.Error(), key, "…"))
			return
		}
		a.keyAccount, a.keyKnown, a.hasKey = account, true, true
		a.testPhase = aiTestIdle
	})
}

// aiRemoveKey forgets the key of cfg's endpoint.
func (w *Window) aiRemoveKey(cfg aicommit.Config) {
	a := w.ai
	if a.keyBusy {
		return
	}
	account := cfg.Account()
	a.keyErr, a.keyBusy = "", true
	var failure error
	w.aiAsync(func() { failure = a.secrets.Delete(account) }, func() {
		a.keyBusy = false
		if failure != nil {
			a.keyErr = tNowf("The Keychain would not forget the key: {0}", failure.Error())
			return
		}
		a.keyAccount, a.keyKnown, a.hasKey = account, true, false
		a.testPhase = aiTestIdle
	})
}

// aiTestKey names what a Test connection result was for, so editing the
// endpoint or the model retires it.
func aiTestKey(cfg aicommit.Config) string { return cfg.Account() + "|" + cfg.Model }

// aiTest sends the fixed one-word probe (never the user's code) to the
// endpoint and keeps the verdict for the settings page.
func (w *Window) aiTest(cfg aicommit.Config) {
	a := w.ai
	if a.testPhase == aiTestRunning {
		return
	}
	a.testGen++
	gen := a.testGen
	a.testPhase, a.testFor, a.testText = aiTestRunning, aiTestKey(cfg), ""
	account := cfg.Account()
	var (
		took time.Duration
		err  error
	)
	w.aiAsync(func() {
		key := ""
		if cfg.NeedsKey {
			if key, err = a.secrets.Get(account); err != nil {
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		took, err = a.client.Test(ctx, cfg, key)
	}, func() {
		if gen != a.testGen {
			return
		}
		if err != nil {
			a.testPhase = aiTestFailed
			if f := aicommit.Classify(err); f.Reason == aicommit.ReasonCancelled {
				a.testText = tNow("The test was stopped.")
			} else {
				a.testText = aiFailureText(f, cfg.Host())
			}
			return
		}
		a.testPhase = aiTestOK
		a.testText = tNowf("Connected · {0} · {1} ms", cfg.Model, int(took.Milliseconds()))
	})
}

// deferredField is a settings text box that writes its preference when it
// loses focus or Enter is pressed, not on every keystroke: the preferences file
// is rewritten once per edit.
type deferredField struct {
	buf     string
	focused bool
}
