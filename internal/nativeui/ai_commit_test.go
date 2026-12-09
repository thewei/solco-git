package nativeui

/**
 * [INPUT]: ai_commit.go / ai_settings.go / ai_service.go、假的 OpenAI 兼容端点（httptest）、aicommit.MemorySecrets、真实的临时 Git 仓库
 * [OUTPUT]: AI Commit 界面层的验收：默认关闭且不发任何请求、先看将发送的内容再请求、草稿落进字段并可改可弃、失败不改任何内容、key 只进钥匙串、设置页保存/移除/测试连接
 * [POS]: 与 aicommit 包的测试互补：那边证明请求与安全边界，这边证明界面把它们接对了
 * [PROTOCOL]: 变更时更新此头部，然后检查 CLAUDE.md
 */

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/thewei/solco-git/internal/aicommit"
	"github.com/thewei/solco-git/internal/settings"
)

// fakeAI is an OpenAI-compatible endpoint that remembers what it was sent.
type fakeAI struct {
	srv    *httptest.Server
	mu     sync.Mutex
	bodies []string
	auth   []string
	status int
	reply  string
}

func newFakeAI(t *testing.T) *fakeAI {
	t.Helper()
	f := &fakeAI{status: 200, reply: "docs: add a second paragraph\n\nExplain what the project is for."}
	f.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.bodies = append(f.bodies, string(body))
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		status, reply := f.status, f.reply
		f.mu.Unlock()
		if status != 200 {
			rw.WriteHeader(status)
			_, _ = rw.Write([]byte(`{"error":{"message":"nope"}}`))
			return
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": reply}}}})
		_, _ = rw.Write(out)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAI) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

func (f *fakeAI) lastBody() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bodies) == 0 {
		return ""
	}
	return f.bodies[len(f.bodies)-1]
}

// aiRig is a window on a repository with README.md staged, AI Commit pointed at
// a fake endpoint, and the key store in memory.
type aiRig struct {
	w       *Window
	pump    *uiPump
	tt      *ui.Tester
	sh      *Shell
	fake    *fakeAI
	secrets *aicommit.MemorySecrets
	root    string
}

func newAIRig(t *testing.T, enabled bool, prep ...func(root string)) *aiRig {
	t.Helper()
	root := gitFixture(t, "ai")
	gitRun(t, root, "add", "README.md")
	for _, p := range prep {
		p(root)
	}
	w, pump := newTestWindow(t)
	secrets := &aicommit.MemorySecrets{}
	w.ai.secrets = secrets
	fake := newFakeAI(t)
	tt := newTester(w, 1280, 800, false)
	sh := openAndLoad(t, w, pump, root)
	r := &aiRig{w: w, pump: pump, tt: tt, sh: sh, fake: fake, secrets: secrets, root: root}
	if enabled {
		r.configure(t, true)
	}
	pump.until(t, "the staged file", func() bool {
		settle(tt, pump, 1)
		return len(sh.gitSnapshot().Files) > 0 && tt.HasText("Commit subject draft") || tt.HasText("Commit 1 file")
	})
	return r
}

// configure points AI Commit at the fake endpoint and saves a key for it.
func (r *aiRig) configure(t *testing.T, withKey bool) {
	t.Helper()
	r.w.change(func(v *settings.Settings) {
		v.AI = settings.AISettings{Enabled: true, Preset: "custom", Endpoint: r.fake.srv.URL, Model: "test-model"}
	})
	if withKey {
		if err := r.secrets.Set(r.w.aiConfig().Account(), "sk-test-123"); err != nil {
			t.Fatal(err)
		}
	}
	settle(r.tt, r.pump, 2)
}

func (r *aiRig) click(t *testing.T, label string) {
	t.Helper()
	if err := r.tt.Click(label); err != nil {
		t.Fatalf("click %q: %v (texts: %q)", label, err, r.tt.Texts())
	}
	settle(r.tt, r.pump, 2)
}

// AI Commit is off by default: the ✦ is there to find, but pressing it only
// says how to set up, and nothing is sent anywhere.
func TestAICommitOffByDefaultSaysHowToSetUp(t *testing.T) {
	r := newAIRig(t, false)
	if r.tt.HasText("What is sent") {
		t.Fatal("no scope line before AI Commit is on")
	}
	r.click(t, "Generate commit message")
	saveEvidence(t, "ai-setup", r.tt)
	for _, want := range []string{"Set up AI Commit", "Settings…"} {
		if !r.tt.HasText(want) {
			t.Errorf("the setup notice should say %q: %q", want, r.tt.Texts())
		}
	}
	if r.fake.calls() != 0 {
		t.Fatal("nothing may be sent while AI Commit is off")
	}
	r.click(t, "Settings…")
	if !r.w.settingsOpen || r.w.settingsPage != settingsPageAI {
		t.Fatal("Settings… opens the AI Commit page")
	}
}

// The first request waits for the user to see what goes out; then the draft
// lands in the fields, can be changed, regenerated and discarded.
func TestAICommitShowsThePayloadThenDraftsIntoTheFields(t *testing.T) {
	r := newAIRig(t, true)
	// something the user already typed must come back on Discard
	r.sh.gitQuickSubject, r.sh.gitQuickBody = "wip", ""
	settle(r.tt, r.pump, 1)

	r.click(t, "Generate commit message")
	saveEvidence(t, "ai-sheet", r.tt)
	for _, want := range []string{"What is sent", "README.md", "Generate", "Don't ask again"} {
		if !r.tt.HasText(want) {
			t.Errorf("the payload sheet should say %q: %q", want, r.tt.Texts())
		}
	}
	if r.fake.calls() != 0 {
		t.Fatal("the sheet comes before the first request")
	}

	r.click(t, "Generate")
	saveEvidence(t, "ai-draft", r.tt)
	if r.fake.calls() != 1 {
		t.Fatalf("Generate sends one request, got %d", r.fake.calls())
	}
	if r.sh.gitQuickSubject != "docs: add a second paragraph" || !strings.Contains(r.sh.gitQuickBody, "what the project is for") {
		t.Fatalf("the draft belongs in the fields, got %q / %q", r.sh.gitQuickSubject, r.sh.gitQuickBody)
	}
	if !r.tt.HasText("AI draft") || !r.tt.HasText("Regenerate") || !r.tt.HasText("Discard draft") {
		t.Fatalf("a landed draft says so and offers its tools: %q", r.tt.Texts())
	}
	body := r.fake.lastBody()
	if !strings.Contains(body, "Second paragraph.") || strings.Contains(body, "sk-test-123") {
		t.Fatalf("the request carries the staged diff and never the key: %s", body)
	}
	if r.fake.auth[0] != "Bearer sk-test-123" {
		t.Fatalf("the key travels only in the header, got %q", r.fake.auth[0])
	}
	if !strings.Contains(body, "Initial commit") {
		t.Errorf("recent subjects ride along as style examples: %s", body)
	}

	// the sheet is asked once per session
	r.click(t, "Regenerate")
	if r.fake.calls() != 2 || r.tt.HasText("Don't ask again") {
		t.Fatalf("Regenerate goes straight out (calls=%d)", r.fake.calls())
	}
	r.click(t, "Shorter")
	if !strings.Contains(strings.ToLower(r.fake.lastBody()), "shorter") && !strings.Contains(strings.ToLower(r.fake.lastBody()), "tighter") {
		t.Errorf("Shorter asks for a tighter message: %s", r.fake.lastBody())
	}

	r.click(t, "Discard draft")
	if r.sh.gitQuickSubject != "wip" || r.tt.HasText("AI draft") {
		t.Fatalf("Discard puts back what was there, got %q", r.sh.gitQuickSubject)
	}
}

// Editing the draft makes it the user's: the pill goes, nothing re-writes it.
func TestAICommitEditedDraftIsTheUsersOwn(t *testing.T) {
	r := newAIRig(t, true)
	r.w.change(func(v *settings.Settings) { v.AI.NoPreviewFirst = true })
	r.click(t, "Generate commit message")
	if !r.tt.HasText("AI draft") {
		t.Fatalf("without the sheet the draft lands at once: %q", r.tt.Texts())
	}
	r.sh.gitQuickSubject += " today"
	settle(r.tt, r.pump, 2)
	if r.tt.HasText("AI draft") {
		t.Fatal("an edited draft is no longer an AI draft")
	}
	r.click(t, "Generate commit message")
	if !strings.HasSuffix(r.sh.gitQuickSubject, "paragraph") {
		t.Fatalf("a new request replaces the text, got %q", r.sh.gitQuickSubject)
	}
}

// A failure changes nothing, says where and why in one line, and Regenerate
// tries again.
func TestAICommitFailureChangesNothing(t *testing.T) {
	r := newAIRig(t, true)
	r.w.change(func(v *settings.Settings) { v.AI.NoPreviewFirst = true })
	r.fake.status = 401
	r.sh.gitQuickSubject = "wip"
	settle(r.tt, r.pump, 2)
	r.click(t, "Generate commit message")
	saveEvidence(t, "ai-failed", r.tt)
	for _, want := range []string{"Couldn't reach 127.0.0.1", "the key was rejected", "Nothing was changed."} {
		if !containsText(r.tt, want) {
			t.Errorf("the notice should say %q: %q", want, r.tt.Texts())
		}
	}
	if r.sh.gitQuickSubject != "wip" {
		t.Fatalf("a failure must not touch the fields, got %q", r.sh.gitQuickSubject)
	}
	r.fake.status = 200
	r.click(t, "Regenerate")
	if r.sh.gitQuickSubject != "docs: add a second paragraph" {
		t.Fatalf("Regenerate after a failure drafts, got %q", r.sh.gitQuickSubject)
	}
}

func containsText(tt *ui.Tester, part string) bool {
	for _, s := range tt.Texts() {
		if strings.Contains(s, part) {
			return true
		}
	}
	return false
}

// A secret file staged next to the work is named under "Left out" and never in
// the request.
func TestAICommitNeverSendsAHeldBackFile(t *testing.T) {
	r := newAIRig(t, true, func(root string) {
		writeFile(t, root+"/.env", "TOKEN=hunter2-super-secret\n")
		gitRun(t, root, "add", ".env")
	})
	r.click(t, "Generate commit message")
	if !r.tt.HasText("Left out") {
		t.Fatalf("the sheet names what is held back: %q", r.tt.Texts())
	}
	r.click(t, "Generate")
	if strings.Contains(r.fake.lastBody(), "hunter2") || strings.Contains(r.fake.lastBody(), ".env") {
		t.Fatalf("a held-back file must not be in the request: %s", r.fake.lastBody())
	}
}

// Settings → AI Commit: the switch, the key (Keychain only), Test connection.
func TestAISettingsPageKeepsTheKeyOutOfSettings(t *testing.T) {
	r := newAIRig(t, false)
	r.w.change(func(v *settings.Settings) {
		v.AI = settings.AISettings{Preset: "custom", Endpoint: r.fake.srv.URL, Model: "test-model"}
	})
	r.w.openSettings()
	r.w.settingsPage = settingsPageAI
	settle(r.tt, r.pump, 3)
	saveEvidence(t, "ai-settings", r.tt)
	for _, want := range []string{"Write commit messages with AI", "Provider", "API key", "Test connection", "Always applied", "What is sent", "Style"} {
		if !containsText(r.tt, want) {
			t.Errorf("the page should show %q: %q", want, r.tt.Texts())
		}
	}

	// the switch
	if err := r.tt.Click("Write commit messages with AI"); err != nil {
		t.Fatal(err)
	}
	settle(r.tt, r.pump, 2)
	if !r.w.settings.AI.Enabled {
		t.Fatal("the switch turns AI Commit on")
	}

	// the key: typed into a password box, saved, and the box is gone
	if err := r.tt.Click("API key"); err != nil {
		t.Fatalf("the key box: %v", err)
	}
	for _, ch := range "sk-live-abc" {
		r.tt.TypeKey(0, ui.Key(0), string(ch))
	}
	settle(r.tt, r.pump, 1)
	if r.w.ai.keyInput != "sk-live-abc" {
		t.Fatalf("typed key = %q", r.w.ai.keyInput)
	}
	r.click(t, "Save")
	got, err := r.secrets.Get(r.w.aiConfig().Account())
	if err != nil || got != "sk-live-abc" {
		t.Fatalf("the Keychain holds the key: %q %v", got, err)
	}
	if r.w.ai.keyInput != "" || !r.tt.HasText("Saved") {
		t.Fatalf("after Save the box is empty and the page says Saved: %q", r.tt.Texts())
	}
	doc, _ := json.Marshal(r.w.settings)
	if strings.Contains(string(doc), "sk-live-abc") {
		t.Fatal("the key must never be in the settings document")
	}

	// Test connection sends one word, with the key
	r.click(t, "Test")
	if !containsText(r.tt, "Connected") {
		t.Fatalf("Test should connect: %q", r.tt.Texts())
	}
	if !containsText(r.tt, "test-model") {
		t.Errorf("the verdict names the model it connected to (the design's Connected · model · ms): %q", r.tt.Texts())
	}
	saveEvidence(t, "ai-settings-tested", r.tt)
	if r.fake.auth[len(r.fake.auth)-1] != "Bearer sk-live-abc" || strings.Contains(r.fake.lastBody(), "README") {
		t.Fatalf("the probe carries the key in the header and no code: %s", r.fake.lastBody())
	}

	// Remove forgets it
	r.click(t, "Remove")
	if _, err := r.secrets.Get(r.w.aiConfig().Account()); err == nil {
		t.Fatal("Remove deletes the key from the Keychain")
	}
}

// ⌥⌘G is also a menu item (Repository), listed with the other global
// shortcuts; from another view it brings the commit box up and drafts there.
func TestAICommitIsInTheMenuAndTheKeyList(t *testing.T) {
	const label = "Generate Commit Message with AI"
	r := newAIRig(t, true)
	item := itemNamed(menuNamed(r.w, "Repository"), label)
	if item == nil || item.Accelerator != accel(actAICommit) || item.Disabled {
		t.Fatalf("Repository ▸ %s = %+v, want it on ⌥⌘G and enabled", label, item)
	}
	found := false
	for _, row := range globalShortcutRows() {
		found = found || row.label == label
	}
	if !found {
		t.Error("the keyboard shortcuts sheet lists it")
	}

	r.w.change(func(v *settings.Settings) { v.AI.NoPreviewFirst = true })
	r.sh.showView(viewFiles)
	settle(r.tt, r.pump, 2)
	item.Click(item, nil)
	settle(r.tt, r.pump, 2)
	if r.sh.currentView() != viewChanges {
		t.Error("the commit box is on the Changes view, so the menu goes there")
	}
	if r.sh.gitQuickSubject != "docs: add a second paragraph" || !r.tt.HasText("AI draft") {
		t.Fatalf("the menu item drafts into the commit box: %q", r.sh.gitQuickSubject)
	}
	if r.fake.calls() != 1 {
		t.Fatalf("one request, got %d", r.fake.calls())
	}

	// no repository, no item
	empty, _ := newTestWindow(t)
	if off := itemNamed(menuNamed(empty, "Repository"), label); off == nil || !off.Disabled {
		t.Errorf("on the welcome page the item is disabled: %+v", off)
	}
}

// What the notice says is in the app's language: the failure's reason too, not
// only the frame around it.
func TestAICommitFailureSpeaksTheAppLanguage(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return "en" }) })
	r := newAIRig(t, true)
	r.w.change(func(v *settings.Settings) { v.AI.NoPreviewFirst = true })
	r.tt.SetLocale("zh-Hans")
	r.fake.status = 401
	r.sh.gitQuickSubject = "wip"
	settle(r.tt, r.pump, 2)
	r.click(t, "生成提交信息")
	for _, want := range []string{"无法连接 127.0.0.1", "401 · 密钥被拒绝。", "没有更改任何内容。"} {
		if !containsText(r.tt, want) {
			t.Errorf("the notice should say %q: %q", want, r.tt.Texts())
		}
	}
	if containsText(r.tt, "key was rejected") {
		t.Error("no English left in the reason")
	}
	// the other reasons, said in Chinese too
	for f, want := range map[aicommit.Failure]string{
		{Reason: aicommit.ReasonTimeout}:                        "请求超时。",
		{Reason: aicommit.ReasonNoKey}:                          "钥匙串里没有 h 的密钥。",
		{Reason: aicommit.ReasonRateLimited, Status: 429}:       "429 · 请求过于频繁，请稍后再试。",
		{Reason: aicommit.ReasonStatus, Status: 500, Text: "x"}: "500 · x",
		{Reason: aicommit.ReasonStatus, Status: 502}:            "HTTP 502",
		{Reason: aicommit.ReasonInsecure}:                       "端点必须使用 https。只有本机允许使用明文 http。",
	} {
		if got := aiFailureText(f, "h"); got != want {
			t.Errorf("%+v said %q, want %q", f, got, want)
		}
	}
}
