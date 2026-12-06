# Changelog

Curated by hand before every release: grouped into New / Fixed / Improved /
Internal from the release's commits, in user-facing language (no commit
prefixes, no file paths or symbol names). The section of the version being
released is what the GitHub Release shows (see `docs/Releasing Solco Git.md`).

## v0.5.0 — 2026-12-06

### Improved

- Updated to MyGo 0.11.1: a list without the keyboard focus now shows its chosen row in gray, and the in-app updater refuses redirects to plain HTTP

### Internal

- Release builds and the in-app updater keep their signed manifest and delta formats, so installed 0.2.x to 0.4.x copies update as usual

## v0.4.0 — 2026-12-06

### New

- Command line: `solco-git [folder] [--view changes|commits|files] [--file <path>]` opens a repository in the app from a terminal
- App menu: Install Command Line Tool… links `solco-git` into /usr/local/bin, or ~/.local/bin when that is not writable, and never replaces an existing file

### Internal

- Release notes come from this changelog, and a language-server test that could time out on slow CI machines no longer does

## v0.3.0 — 2026-12-06

### New

- Launch: a folder passed as an argument, or by a second launch, opens its repository in the running app
- Commits: Load more footer, double-click a remote branch to check it out or a tag to locate it, and a behind/diverged count on the branch chip
- Changes: Amend Last Commit on a clean tree, drag-select files and folders in Unstaged and Staged to stage or unstage together
- Commit: Cmd+Enter, multi-line body, staged count, and a warning before committing conflicted or oversized files
- Diff: Option+Up/Down jumps between changed files, and Open in Files from the Diff card menu
- Conflicts: small conflict lists expand automatically, with clearer paths and an Open Terminal action for rebase and cherry-pick
- Repository: Fetch All Open Repositories, changed-file and ahead/behind badges in the switcher, Open in Browser and Copy Remote URL on remotes
- Stash: double-click to apply, Pop Stash in the context menu
- Worktrees: open one in Solco Git from the sidebar and pick its folder with Browse
- Safety: Recovery button on destructive-operation toasts, and the running Git operation with Cancel in the titlebar
- Shortcuts: category switcher plus global, editor and LSP shortcuts in the Keyboard Shortcuts sheet
- Window: responsive sidebar that folds automatically, a smaller minimum size of 600×420, and a Window Opacity setting
- Previews: compact status footer in rendered Markdown and SVG previews

### Fixed

- Modals: clamp secondary dialogs to the window, stop stacking dialogs, and keep them from acting on the wrong repository after a switch
- Git: close races that could run an operation against another repository or mode, and guard branch switching against dirty edits
- Diff: correct tab columns, Unicode fuzzy search and line highlights, and keep other hunks when picking a range
- Editor and LSP: avoid a rare language-server deadlock, skip format-on-save when the file changed, and clear dirty state for deleted files
- Files: stop an endless reload on unreadable folders and a false outside-repository rejection for `..`-prefixed names
- Settings: back up a corrupt or newer settings file instead of silently resetting it
- Quit and cleanup: include busy Git work and commit drafts in the quit prompt and release windows, timers and operations on close
- Layout: Welcome, Settings, Quick Launch, Quick Open, Keyboard Shortcuts and Commit sheets scroll or resize on short windows
- Launch: route `solcogit://` URLs given as arguments and report invalid paths

### Improved

- Skip auto-fetch while the window is hidden and throttle background polling when unfocused or minimized
- Terminal drawer follows the app theme and no longer overlaps the Commits split

### Internal

- Hardened markdown, media and preview handling against oversized or malformed input
- Standardized redacted error logging

## v0.2.0 — 2026-11-08

First release: a native macOS Git client with a Files viewer, built on solco-gitkit.
