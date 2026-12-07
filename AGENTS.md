# AGENTS.md

## Start here

1. `CLAUDE.md` — what is where, and the product and implementation rules.
2. `README.md` — scope, how to run and check, the `solcogit://` link, keys, data and logs, known limits.
3. The decision record: Solco's `docs/product-decisions.md`, "2026-11-07 · Solco Git and the right panel (T3 Code review, rounds 4 and 5)" (`rg -n 'Solco Git' ../solco/docs/product-decisions.md`). The design lives in Solco's `designs/git-files-app/`; a behaviour that differs from it is either a recorded limit (README) or a bug.
4. `internal/nativeui/CLAUDE.md` before touching presentation.

## Private assets (private Hub)

The development record and Agent skills are private Hub-managed assets, linked into this public checkout through ignored paths (`docs/`, `.agents/`, and where present `designs/` and development-only scripts). Design originals are managed by a separate private design repository; keys are managed by bwbridge. The manifest and owner rules are in the local ../solco/.agents/skills/solco-private-assets/SKILL.md.

- **Read / repair.** `bash ../solco/.agents/skills/solco-private-assets/scripts/link-assets.sh --check` verifies links and ownership; `bash ../solco/.agents/skills/solco-private-assets/scripts/link-assets.sh` repairs missing/legacy links. If the private Hub is unavailable, stop; never create substitute files in this public repository.
- **Write / commit.** Edit through the linked path. Public code and its rules are committed with the scoped `solco-commit` helper; private development records with the scoped `solco-private-assets` commit helper in the Hub; design originals only in the private design repository. Never `git add -A` or stage linked contents into public Git.
- **Credentials.** Signing keys and keystores belong in bwbridge/nodewarden. Until vault readback is verified, preserve the legacy private backup; no value or base64 enters a public repo, log or commit.
- **No leak.** Public files, CI and commits cannot include private decisions, evidence, personal device/network details, machine names, home paths, account data or secret values. The standalone CI must work without the private Hub.
- **Publish.** Push only on explicit request, after hygiene/author checks. No force-push; keep every private repository private.

## Checks

```sh
GOTOOLCHAIN=auto go vet ./...
GOTOOLCHAIN=auto go test ./...
gofmt -l .                       # prints nothing
GOTOOLCHAIN=auto go tool mygo build   # when packaging or the app entry changed
git diff --check
```

The tests run a real `git` binary against temporary repositories and render headless (`ui.Tester`); they never touch a repository you work in. A change that is visible gets a test that renders it; `SOLCOGIT_EVIDENCE=<dir>` keeps the PNGs for a design comparison (never commit them).

## Scope and ownership

- **No second runtime.** No Workspace, Pane, agent, accounts, cloud or telemetry of our own, and no Herdr of our own (the terminal can drive the user's Herdr, below; AI Commit below is a user-configured, opt-in request, not a service of ours); nothing is imported from `solco`. The 2026-11-13 decision allows exactly three more things, each from its own step (E1–E5): an in-place editor in Files (read-only by default, a pencil toggle; a dirty buffer is asked about before any Git write), language servers found on PATH, and a terminal (tabs on local shells, or on the user's own Herdr by setting, or a hand-off to Solco, by setting). The editor never runs `git`; none of them logs file contents, diagnostics or terminal bytes. The link from Solco is one way (`solcogit://open?repo=&view=&file=`, `external_open.go`).
- **Git only through `solco-gitkit`.** One runner (argv calls, timeouts, `GIT_TERMINAL_PROMPT=0`, per-repository serialization). Never force push, never `git clean`; the runner never fetches on its own — only Fetch and the user-set Auto-fetch interval do. A Git capability that is missing is added to `solco-gitkit` with a real-repository test first.
- **Presentation in `internal/nativeui`.** Reuse the kit (`theme.go`, `design_system.go`, `ds_components.go`, `components.go`, `icons.go`, `tooltip.go`) before styling a one-off; a visual property comes from a token or a shared component default, never an inline override on a feature component (a narrow segment is the named variant `segmentFacePadded`, not a padding override). The sidebar draws nothing of its own — the window's vibrancy shows through — so a control placed on it wears the sidebar's washes (`materialFace` and its `materialSegmentedTrack` / `materialSegmentFacePadded` / `materialNavGroup` / `materialNavRow`), never the opaque `segmentedTrack` paper that belongs on the canvas.
- **The window owns the repositories; each one is a Shell.** The window's list of repositories (one entry per repository) is this app's own, switched from the pull-down in the sidebar's foot (in the title band while the sidebar is shut) and managed in Settings; it has nothing to do with Herdr's workspaces. The same repository root never opens twice (opening it again selects its entry); every way of opening a repository (⌘O, Quick Launch, a dropped folder, a `solcogit://` link, `open -a`, Recent) adds it to the list if it is new and shows it. A repository with a commit draft or a running operation asks before it is removed from the list. Background results reach the UI only through the Shell's `applyOnUI` lane (dropped when the repository is gone).
- **Herdr is the user's, and optional.** The terminal's default engine where one is found (Settings → Terminal → Engine; a Mac without Herdr, or a user who picks Local shell, gets local shells). Tabs are then Herdr tabs in the workspace opened in the repository's folder (`internal/herdr`, the `herdr` command line; a terminal is `herdr terminal attach` in a pty of ours). We never install or update Herdr; we start its server (detached) only when Herdr is the engine in use and the user opened the terminal; leaving the window only detaches (sessions keep running), closing a tab closes the Herdr tab (asking while a command runs). Not found or an unchecked version falls back to a local shell and says so in the footer. Tests use a named session of their own, never the user's default one.
- **Preferences are `internal/settings` only** (`settings.json`): paths and switches. No credentials, commit messages, diffs or file contents; a new field is a conscious decision (`TestDocumentKeysAreTheKnownOnes`). The one credential the app keeps — the AI Commit API key — lives in the macOS Keychain (`internal/aicommit`), never here.
- **AI Commit is the one outbound feature, and it is opt-in.** Off by default (Settings → AI Commit); a request goes only to the endpoint the user set (https, or http to this Mac), carries only what `aicommit.Build` decided (reviewed changes, 16 KiB cap, secret-looking files and the user's patterns held back), is shown first (the "What is sent" sheet) and never logs the diff, the draft or the key. Any change to what a request contains needs its test in `internal/aicommit` (`TestHeldBackFilesNeverReachTheRequest` and its neighbours) first.
- **Logs** are structured and bounded: operation names, counts, errors, timing. Never repository paths, commit messages, diffs, file contents, credentials, or the parameters of a `solcogit://` link — at the default level; the opt-in `SOLCOGIT_LOG_LEVEL=debug` adds one `gitworkbench` line that names the repository root of a snapshot refresh (`log_privacy_test.go` pins the default level).
- **The kit is a copy.** `scripts/kit-parity.sh` shows drift against `../solco/internal/nativeui`; a kit fix that Solco also needs is made in both, or the drift is named in the commit message.
- Real-window checks run against throwaway repositories created for the check, never the repositories in use.

## Git safety

Do not stage, commit, tag, push, reset or rewrite Git state unless asked. `go.work` is machine-local and stays untracked. Publishing follows `docs/releasing.md`: a gitkit change is tagged in `solco-gitkit` first, then taken here (and in `solco`) with `GOWORK=off go get` + `go mod tidy`; the updater secret key never enters the repository. A push first gets the outbound secret scan and the author check of the `solco-commit` skill (in the Solco repository), then `env -u GIT_CONFIG_GLOBAL -u GIT_CONFIG_SYSTEM git push origin main`; only when asked.
