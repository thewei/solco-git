package settings

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"
)

func sample() Settings {
	s := Default()
	s.General.Appearance = "dark"
	s.General.Density = "compact"
	s.General.HighContrast = true
	s.Workbench.AutoFetchMinutes = 15
	s.Workbench.SplitDiff = true
	s.Workbench.GraphHidden = map[string][]string{"/r/app": {"refs/heads/old"}}
	s.Workbench.TreeFolds = map[string]map[string]bool{"/r/app": {"Tags": true}}
	s.General.Language = "zh-Hans"
	s.Workbench.Tables = map[string]TableSettings{"commits": {Widths: map[string]int{"author": 152}, SortColumn: "date", SortDesc: true, Hidden: []string{"commit"}}}
	s.Window.Repositories = []RepositorySettings{{Root: "/r/app", View: "files"}, {Root: "/r/tool", View: "commits"}}
	s.Window.Active = 1
	s.Window.Recent = []string{"/r/tool", "/r/app"}
	s.Window.SidebarWidth = 280
	s.Window.Panes = PaneSizes{StagedHeight: 180, HistoryHeight: 360, FileNavWidth: 310, TerminalHeight: 240}
	return s
}

func TestFileStoreRoundTripsTheWholeDocument(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStore(dir)
	want := sample()
	if err := store.Save(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loaded %+v\nwant   %+v", got, want)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode = %v, want 0600", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Errorf("the directory holds %d entries (a temp file was left behind?)", len(entries))
	}
}

func TestMissingFileIsAFirstLaunch(t *testing.T) {
	got, err := NewFileStore(t.TempDir()).Load(context.Background())
	if err != nil || !reflect.DeepEqual(got, Default()) {
		t.Errorf("a missing file = %+v, %v; want the defaults", got, err)
	}
	if got.General.Appearance != "system" || !got.General.RestoreWindow {
		t.Errorf("defaults follow the system appearance and restore the window: %+v", got.General)
	}
}

func TestUnreadableDocumentsFallBackToDefaultsWithAnError(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStore(dir)
	for name, content := range map[string]string{
		"corrupt":      "{not json",
		"newer schema": `{"schema_version": 99}`,
	} {
		if err := os.WriteFile(store.Path(), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := store.Load(context.Background())
		if err == nil {
			t.Errorf("%s: want an error so the app can log it", name)
		}
		if !reflect.DeepEqual(got, Default()) {
			t.Errorf("%s: want the defaults, got %+v", name, got)
		}
	}
}

func TestAnOlderDocumentWithoutAVersionIsAccepted(t *testing.T) {
	store := NewFileStore(t.TempDir())
	if err := os.WriteFile(store.Path(), []byte(`{"general":{"appearance":"light"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil || got.SchemaVersion != CurrentSchemaVersion || got.General.Appearance != "light" {
		t.Errorf("loaded %+v, %v", got, err)
	}
}

// The "Rich file preview" switch (general.webview_files_preview) was retired
// on 2026-11-08 with the Files page: an older document that still carries it
// loads, and the next save writes it no more.
func TestARetiredPreviewSwitchLoadsAndIsNotWrittenBack(t *testing.T) {
	store := NewFileStore(t.TempDir())
	if err := os.WriteFile(store.Path(), []byte(`{"general":{"appearance":"dark","webview_files_preview":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil || got.General.Appearance != "dark" {
		t.Fatalf("loaded %+v, %v", got, err)
	}
	if err := store.Save(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "webview_files_preview") {
		t.Errorf("the retired key is written back:\n%s", data)
	}
}

func TestSaveRefusesAForeignSchema(t *testing.T) {
	store := NewFileStore(t.TempDir())
	bad := Default()
	bad.SchemaVersion = CurrentSchemaVersion + 1
	if err := store.Save(context.Background(), bad); err == nil {
		t.Error("saving a schema this build does not know must be refused")
	}
	if _, err := os.Stat(store.Path()); err == nil {
		t.Error("a refused save must not leave a file")
	}
}

func TestACancelledContextTouchesNothing(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Save(ctx, sample()); err == nil {
		t.Error("save on a cancelled context must fail")
	}
	if _, err := store.Load(ctx); err == nil {
		t.Error("load on a cancelled context must fail")
	}
	if _, err := os.Stat(store.Path()); err == nil {
		t.Error("nothing is written")
	}
}

// The document is paths and switches. Its keys are listed here so that a new
// field is a conscious decision — nothing that is a credential, a commit
// message, a diff or a file's content belongs in it.
func TestDocumentKeysAreTheKnownOnes(t *testing.T) {
	keys := map[string]bool{}
	var walk func(prefix string, typ reflect.Type)
	walk = func(prefix string, typ reflect.Type) {
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if name == "" || name == "-" {
				continue
			}
			path := name
			if prefix != "" {
				path = prefix + "." + name
			}
			keys[path] = true
			ft := field.Type
			if ft.Kind() == reflect.Slice {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				walk(path, ft)
			}
		}
	}
	walk("", reflect.TypeOf(Settings{}))
	want := []string{
		"schema_version",
		"general", "general.appearance", "general.restore_window", "general.density", "general.high_contrast", "general.opacity", "general.language", "general.shortcuts",
		"workbench", "workbench.auto_fetch_minutes", "workbench.split_diff", "workbench.graph_hidden",
		"workbench.graph_folded", "workbench.tree_folds", "workbench.hide_stashes", "workbench.hide_moved_lines",
		"workbench.terminal_in_solco", "workbench.terminal_local", "workbench.herdr_no_reuse", "workbench.herdr_ask_first", "workbench.shell_path", "workbench.shell_start_last", "workbench.open_in_terminal", "workbench.open_in_editor",
		"workbench.terminal_theme", "workbench.terminal_font_family", "workbench.terminal_font_size", "workbench.terminal_line_height", "workbench.terminal_cursor_style", "workbench.terminal_no_blink", "workbench.terminal_option_as_alt", "workbench.terminal_copy_on_select",
		"workbench.format_on_save", "workbench.auto_save", "workbench.no_fetch_on_focus", "workbench.tables",
		"window", "window.repositories", "window.repositories.root", "window.repositories.view",
		"window.workspaces", "window.workspaces.root", "window.workspaces.view",
		"window.tabs", "window.tabs.root", "window.tabs.view", "window.active", "window.recent",
		"window.sidebar_width", "window.panes", "window.panes.staged_height", "window.panes.history_height",
		"window.panes.file_nav_width", "window.panes.terminal_height",
		// AI Commit: endpoint, model and choices; the API key is in the Keychain,
		// never here.
		"ai", "ai.enabled", "ai.preset", "ai.endpoint", "ai.model", "ai.scope", "ai.excludes", "ai.format",
		"ai.language", "ai.no_body", "ai.no_examples", "ai.rules", "ai.no_preview_first",
	}
	for _, key := range want {
		if !keys[key] {
			t.Errorf("expected key %q is gone", key)
		}
		delete(keys, key)
	}
	for key := range keys {
		t.Errorf("unexpected settings key %q: decide that it belongs in the document, then list it here", key)
	}
}

func TestMemoryStoreHoldsTheLatestDocument(t *testing.T) {
	store := NewMemoryStore(Default())
	if err := store.Save(context.Background(), sample()); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil || !reflect.DeepEqual(got, sample()) {
		t.Errorf("memory store = %+v, %v", got, err)
	}
}

// A document from an older build keeps its repositories: Migrate reads the
// pre-rename "workspaces" list and the tab-strip era's "tabs" list as the
// repositories, once, and a save then writes the new key only. A document that
// already has repositories is not overridden (the newer key wins).
func TestMigrateFoldsTheOlderListsIntoRepositories(t *testing.T) {
	want := []RepositorySettings{{Root: "/r/app", View: "files"}, {Root: "/r/tool"}}
	for name, old := range map[string]string{
		"workspaces": `{"window":{"workspaces":[{"root":"/r/app","view":"files"},{"root":"/r/tool"}],"active":1}}`,
		"tabs":       `{"window":{"tabs":[{"root":"/r/app","view":"files"},{"root":"/r/tool"}],"active":1}}`,
	} {
		store := NewFileStore(t.TempDir())
		if err := os.WriteFile(store.Path(), []byte(old), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := store.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		got.Window.Migrate()
		if !reflect.DeepEqual(got.Window.Repositories, want) || got.Window.Workspaces != nil || got.Window.Tabs != nil || got.Window.Active != 1 {
			t.Fatalf("%s: migrated window = %+v, want repositories %+v, no old lists, active 1", name, got.Window, want)
		}
		got.Window.Migrate() // idempotent
		if !reflect.DeepEqual(got.Window.Repositories, want) {
			t.Fatalf("%s: a second Migrate changed the list: %+v", name, got.Window.Repositories)
		}
		if err := store.Save(context.Background(), got); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(store.Path())
		if strings.Contains(string(data), `"tabs"`) || strings.Contains(string(data), `"workspaces"`) || !strings.Contains(string(data), `"repositories"`) {
			t.Fatalf("%s: a save must write the repositories key only:\n%s", name, data)
		}
	}

	both := WindowSettings{
		Repositories: []RepositorySettings{{Root: "/r/new"}},
		Workspaces:   []RepositorySettings{{Root: "/r/older"}},
		Tabs:         []RepositorySettings{{Root: "/r/old"}},
	}
	both.Migrate()
	if len(both.Repositories) != 1 || both.Repositories[0].Root != "/r/new" || both.Workspaces != nil || both.Tabs != nil {
		t.Fatalf("existing repositories must win over the legacy lists: %+v", both)
	}
	order := WindowSettings{Workspaces: []RepositorySettings{{Root: "/r/ws"}}, Tabs: []RepositorySettings{{Root: "/r/tab"}}}
	order.Migrate()
	if len(order.Repositories) != 1 || order.Repositories[0].Root != "/r/ws" {
		t.Fatalf("workspaces is newer than tabs: %+v", order)
	}
}

func TestTableSettingsKnowWhenNothingIsRemembered(t *testing.T) {
	if !(TableSettings{}).IsZero() {
		t.Fatal("an empty table layout is the default")
	}
	for _, ts := range []TableSettings{{Widths: map[string]int{"a": 1}}, {SortColumn: "date"}, {SortDesc: true}, {Hidden: []string{"x"}}} {
		if ts.IsZero() {
			t.Fatalf("%+v remembers something", ts)
		}
	}
}

// AI Commit's options round-trip, and a default document says nothing that
// turns the feature on or names an endpoint.
func TestAISettingsRoundTripAndDefaultToOff(t *testing.T) {
	if d := Default().AI; d.Enabled || d.Endpoint != "" || d.Excludes != nil {
		t.Errorf("a first launch has AI Commit off and unconfigured: %+v", d)
	}
	store := NewFileStore(t.TempDir())
	in := Default()
	in.AI = AISettings{Enabled: true, Preset: "custom", Endpoint: "https://llm.example/v1", Model: "m", Scope: "names",
		Excludes: []string{"*.sql"}, Format: "rules", Language: "zh-Hans", NoBody: true, NoExamples: true, Rules: "short", NoPreviewFirst: true}
	if err := store.Save(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	out, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.AI, in.AI) {
		t.Errorf("round trip: %+v != %+v", out.AI, in.AI)
	}
	raw, _ := os.ReadFile(store.Path())
	if strings.Contains(strings.ToLower(string(raw)), "api_key") || strings.Contains(strings.ToLower(string(raw)), "apikey") {
		t.Error("the file holds no key field")
	}
}
