# Solco Git — native macOS Git client + Files viewer (Go / MyGo Native UI)

Go 1.27.3 + MyGo Native UI (upstream v0.11.1, no vendored fork). One window, every repository you work on chosen from a pull-down in the sidebar's foot (in the title band while the sidebar is shut), with Back / Forward arrows on the sidebar band as in Solco (that list of repositories is this app's own — nothing to do with Herdr's workspaces); Git only through `git` (the runner in `solco-gitkit`). The standalone form of Solco's former Git and Files views (decision: Solco `docs/product-decisions.md`, 2026-11-07 · Solco Git and the right panel).

<directory>
cmd/solco-git/ - the `solco-git [folder] [--view] [--file]` command line tool: builds the app's own `solcogit://open` link and hands it to the installed app with `open -b`; bundled in Contents/Resources, linked by the app menu's Install Command Line Tool…; never prints the link. `solco-git commit` (commit.go, 2026-12-09) is its one command: commits the staged files (`-a` all) with a message from AI Commit — it reads the app's settings.json (`SOLCOGIT_DATA_DIR` overrides the folder) and the Keychain key, says what is sent and asks unless `-y`, `-n` only prints, `-m` skips AI
main.go - app entry: first `engine.RunDaemon()` (Git runs this program as its editor while the LazyGit engine rewrites history; it does that one job and exits), single-instance lock, updater plugin (Check for Updates…), applog, the one Window, `solcogit://` and open-file handlers, hide-on-close / real quit
internal/nativeui/ - presentation only: Window (repository pull-down, Back/Forward history, welcome, Quick Launch, menu bar, settings incl. repository management, pending links), one Shell per repository (Changes / Commits / Files), the UI kit copied from Solco (theme, components, icons, Git review, Files), headless tests with real temporary repositories (see internal/nativeui/CLAUDE.md)
internal/settings/ - the app's own preference file: appearance/density switches, a few workbench cosmetics, the AI Commit options (switches, endpoint, model, patterns — never the key), the window's restorable repositories and recents; atomic 0600 write, newer schema refused, no credentials or content
internal/herdr/ - the user's Herdr, by its command line: find it, start its session's server (detached), match a folder to a workspace, open / rename / close tabs, busy light (`process-info`), panes (split, layout tree, close), the `terminal attach` command a tab runs; draws nothing
internal/aicommit/ - AI Commit (off by default): what is sent (`Build`: the reviewed changes, a 16 KiB cap, secret-looking files held back), the chat request, an https-only OpenAI-compatible client, the key in the macOS Keychain (`security -i`, never in argv/settings/logs); no UI, no Git of its own
internal/preview/ - loopback-only static server and WebView window behind a Files HTML page's "Open Preview"
internal/codehl/ - token classes and palettes the diff review colors code with (MyGo's own tokenizers)
internal/platform/ - bounded desktop helpers (open a file in the default editor; the one-way link to Solco: `solco://terminal?cwd=`; the `solcogit://open` link builder and the symlink installer of the command line tool)
internal/lsp/ - language-server client for the Files editor (read capabilities: diagnostics, hover, go to definition): only servers already installed, one process per language per repository, JSON-RPC on `sourcegraph/jsonrpc2`, reconcile-style document sync; no UI, no solco import (see internal/lsp/CLAUDE.md)
internal/applog/ - size-bounded structured logging (2 MiB active + 3 backups) and stderr capture
scripts/ - kit-parity.sh: how far the UI kit has drifted from the sibling `../solco` (local only); build-cli.sh: the universal `solco-git` command line tool for the bundle
resources/ - the 1024 × 1024 app icon used by MyGo packaging and embedded in the welcome page
site/ - the GitHub Pages landing site (static HTML/CSS, no build step; https://thewei.github.io/solco-git/)
docs/ - [private: link into private Hub] releasing.md: the updater key/secret setup (done) and the routine tag-and-publish steps
.github/workflows/ - checks.yml (vet + test + unsigned build + bundle structure on macOS), release.yml (tag → draft release with signed update manifests; stops early when the updater key is not set up) and pages.yml (deploys site/)
</directory>

<config>
go.mod - module github.com/thewei/solco-git, Go 1.27.3, MyGo v0.11.1, `solco-gitkit` at a tagged version (never a relative `replace`)
go.work - local and gitignored: makes `../solco-gitkit` win on a machine with the repositories side by side (see README.md)
mygo.config.ts - app name/identifier/version, the `solcogit` URL scheme, icon, macOS minimum and the `updates` block (public key + `thewei/solco-git`; the secret key is only in the CI secret and the maintainer's key directory — docs/releasing.md)
.gitignore - build output, the local go.work, the built command line tool in resources/darwin
</config>

Product rule: **Solco Git is a Git client with an in-place Files editor, not a workspace.** It owns native presentation, its own preferences and window state. Git truth stays in the repository and in `solco-gitkit`; there is no Workspace, Pane, agent, account, cloud service or telemetry here, and nothing from the `solco` repository is imported. Since the 2026-11-13 decision (Solco `docs/product-decisions.md`, "Solco Git edits in place") the Files page is the one place that may write: files open read-only and a pencil button turns editing on, with fzf-style quick open (⌘P), a language-server client (servers already on PATH only) and a terminal running the user's shell, or the user's own Herdr by setting (`internal/herdr`; never installed or updated by us), or handing the repository to Solco, by setting — each arriving in steps E1–E5; until a step lands, that part stays as described below. The only processes this app owns are that shell and the language servers, both ending with the repository. One outbound exception, off by default and by the 2026-12-07 decision: **AI Commit** sends the reviewed changes to an OpenAI-compatible endpoint the user configures, only after the user turns it on, shows what will be sent first, holds secret-looking files back and keeps the key in the macOS Keychain (`internal/aicommit`).

Implementation rule: do not hand-roll what a mature owner has. Search in order: `git` through `solco-gitkit` → MyGo native components/official plugins → a proven compatible implementation → custom code. A missing Git capability is added to `solco-gitkit` (with a real-repository test), never as a second way of running `git` here.

Private-assets rule: **private docs, skills, evidence and device facts live in the private Hub; design originals in a separate private design repository** and are linked into this checkout; signing keys and keystores live only in its separate `.secrets` repository. Read through the links; commit private edits in Hub (`commit-docs.sh`), not in this repository. Never leak private contents into public files, logs or commits. See `AGENTS.md` "Private assets (private Hub)".

[PROTOCOL]: 变更时更新此头部，然后检查子目录 CLAUDE.md
