# AGENTS.md

## Private assets (private Hub)

Development records and Agent skills are private Hub-managed assets linked into ignored paths (`docs/`, `.agents/`). Never create substitute files in this public repository, never `git add -A` or stage linked contents, and never include private decisions, device/network details, home paths, or secrets in public files, CI, or commits. Standalone CI must pass without the private Hub.

## Boundaries & invariants

- **No `solco` import or second runtime.** Never import `wh-studio/solco` or add Workspace, Pane, agent, account, cloud, or telemetry runtimes.
- **Git only through `solco-gitkit`.** Never shell out to `git` directly in `solco-git`; never force-push or run `git clean`; never fetch automatically outside explicit Fetch / Auto-fetch interval. Missing Git capabilities belong in `solco-gitkit` with a real-repository test first.
- **Herdr is optional and user-owned.** Never install or update Herdr; tests must use a named session (`solco-git-test-*`) and never touch the user's default session.
- **Settings & credentials.** `internal/settings` stores preferences only (no credentials, commit messages, diffs, or file contents). The AI Commit API key lives solely in the macOS Keychain (`internal/aicommit`), never in settings, argv, or logs.
- **AI Commit privacy.** Off by default; sends only `aicommit.Build` output to the user-configured endpoint (HTTPS, or localhost HTTP) after showing the "What is sent" sheet, holding back secret-looking files and never logging diffs, drafts, or keys.
- **Log privacy.** Default-level logs emit only operation names, counts, errors, and timing—never repo paths, commit messages, diffs, file contents, credentials, or `solcogit://` parameters.
- **UI kit parity.** `scripts/kit-parity.sh` tracks drift from `../solco/internal/nativeui`; fix shared kit bugs in both or note intentional drift in the commit message.
- **Test safety.** Real-window checks and automated tests must use throwaway temporary repositories, never user repositories in use.

## Git safety

Do not stage, commit, tag, push, reset, or rewrite Git state unless asked. `go.work` is machine-local and stays untracked. Push only on explicit request after secret/author hygiene checks, without force-push.
