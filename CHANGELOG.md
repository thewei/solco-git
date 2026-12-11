# Changelog

Curated by hand before every release: grouped into New / Fixed / Improved /
Internal from the release's commits, in user-facing language (no commit
prefixes, no file paths or symbol names). The section of the version being
released is what the GitHub Release shows (see `docs/Releasing Solco Git.md`).

## v0.12.0 — 2026-12-11

### New

- Hold Control and press Tab to see where you are going: a list of your repositories opens, most recently used first, with the one you used before highlighted and how long ago you left each one; keep pressing Tab (Shift-Tab goes back, ↑ ↓ work too) to move the highlight, release Control to switch, Esc to cancel, or click a row. A quick tap still jumps straight to the previous repository

### Improved

- The welcome page is centered in the window, both ways, with more room between the icon, the text, the Open Repository button and the recent list

### Internal

- Architecture tests now enforce Git command safety and parser invariants; agent-facing docs were pruned to what the code cannot say for itself

## v0.11.1 — 2026-12-09

### Improved

- The repository pull-down is a tree: each repository with its worktrees indented under it, so you can see which repository a worktree was made from; worktrees Git knows but you have not opened are listed too, and a click opens them
- The repository and worktree in front stand out: a colored row with a bar and a check in the pull-down, "repository › worktree" in the footer and header chips, and current / primary badges on the sidebar's Worktrees list

## v0.11.0 — 2026-12-09

### New

- Settings has a Shortcuts page: click a key, press the new combination, and the menu bar, tooltips and the shortcut list follow; a combination another action already uses is refused and says which one, Delete clears a key, Reset and Restore Defaults bring the originals back
- Hold Command (or Control) for a moment and the buttons it reaches light up with their keys beside them: Changes, Commits, Files, the sidebar, Refresh, Back and Forward, search, Settings and the terminal
- Inside a linked worktree the title bar shows a Worktree chip with the repository it belongs to; click it to go back to the main working directory, and the current worktree is marked in the sidebar

### Improved

- The search palette takes the keyboard back when nothing inside it has it

## v0.10.1 — 2026-12-09

### Improved

- Commit dots in the graph are plain: the white ring around them is gone

## v0.10.0 — 2026-12-09

### New

- Double-click a branch, remote branch or tag label in the Commits list to switch to it; right-click one for the same menu as in the sidebar, with Merge into Current, Rebase and the rest
- Drag over the Unstaged and Staged lists to select several files or folders, starting from a folder row too, or from the blank space under the rows: a selection rectangle follows the pointer, Cmd adds to the choice, and the list scrolls near its edges

### Fixed

- Long lines with Chinese, Japanese or Korean text could not be scrolled sideways to their end in a diff
- Open in Editor (a file's header, right-click menus, the E key) opens the editor chosen in Settings, the same one Open in… lists first
- The Actions menu and the file menus left a blank strip at their left edge; the two on/off entries now read "Hide …" / "Show …" instead of carrying a check mark
- The Split | Unified switch no longer touches the first file card
- Reveal in Finder on a worktree shows the folder in Finder instead of opening it in a text editor

### Improved

- On the light theme the chosen tab of a Changes | Tree style switch stands out from the rest, in the sidebar too
- Commit dots in the graph have a plain white ring instead of a blurry halo
- Scripts panel: names line up on the left, the play triangle appears once, at the right of the row

## v0.9.0 — 2026-12-09

### New

- `solco-git commit` in a terminal: once AI Commit is on, it writes the message from the staged changes with the same settings and key, says what is sent and where before the first request, and commits (`-a` takes every change, `-y` skips the questions, `-n` only prints the message, `-m` writes your own)
- A running-services count on the Terminal button: a dev server in a tab counts as one, a blank terminal does not, and it keeps counting while the terminal is folded away
- Commits can be filtered to a single branch, remote branch or tag from the Branch drop-down
- The Path field in the Filters panel offers the repository's folders and files as you type, like the Author and Path drop-downs next to it
- Open in… keeps to one terminal and one editor, so the menu stays short: pick which ones in Settings → Terminal and Settings → Editor. View on GitHub opens the page of the current branch

### Improved

- ⌘P search in Commits is instant: it looks through the commits already loaded (subject, author, branch and tag names, date, hash) instead of asking Git, and the footer says how many it searched; commits further back than the loaded ones are not searched
- The counts on the ⌘P tabs are badges, like the ones on Push and Pull
- Opening a commit is much faster: fewer Git processes per commit, a larger cache, and the next commits are read ahead in the direction you are moving
- Commits show the exact time (2026-12-09 14:32) instead of "5m ago"

## v0.8.0 — 2026-12-08

### Fixed

- Terminal drawer showing a blank, unselectable area for both local shells and Herdr sessions in v0.7.0: the terminal view now fills the drawer again

## v0.7.0 — 2026-12-08

### New

- Workspace scripts in the terminal: automatically discovers scripts across single and nested monorepo directories (`package.json` with lockfile-aware bun/pnpm/yarn/npm detection, `Makefile`, `justfile`, `Taskfile.yml`, `composer.json`), integrated into a collapsible Scripts rail inside the terminal drawer with search, directory grouping, a pinned Running section, and one-click run, stop, restart, and tab switching
- Terminal find bar (⌘F): native highlighted search across terminal output with match counts, Enter / Shift+Enter stepping, and Esc dismissal
- Terminal appearance and behavior settings: choose from Ghostty's bundled color themes or the default light/dark palette, configure font family, font size (with ⌘+ / ⌘- / ⌘0 zoom), line height, cursor style, cursor blink, Option as Alt, and copy on select — all applied live without restarting shells
- Terminal shortcuts and links: ⌘+click file paths (including `:line:col`) to open them directly in the Files view, macOS ⌘ line-editing shortcuts, ⌘K clear, double-click tab rename, and a right-click context menu on terminal tabs

### Improved

- Much faster terminal polling: Herdr sessions now read tabs, panes, scroll bounds, and split layouts in a single Unix-socket snapshot RPC with parallel foreground process checks, and local shells detect running foreground processes directly via PTY process groups instead of spawning `pgrep` every two seconds
- Cleaner font rendering and legibility: built-in coding and Nerd Font fallback stack, 1.2 default line height, macOS font thickening, minimum WCAG contrast enforcement, and seamless edge padding for full-screen TUIs

### Fixed

- Terminal ANSI colors rendering as pitch black due to an uninitialized 16-color palette
- Garbled prompt wrapping on resize in local zsh shells (direct login PTY with zsh shell integration and UTF-8 line discipline)
- Split terminal panes clipping the bottom prompt row by 24 points and shrinking issues on narrow windows
- Herdr attach scrollback wheel support, bare hover-motion escape leakage, and multiline bracketed paste doubling newlines

## v0.6.0 — 2026-12-07

### New

- AI Commit (off by default): Settings → AI Commit picks a provider (OpenAI, DeepSeek, OpenRouter, Ollama or your own endpoint); the ✦ in the commit box (⌥⌘G) drafts the subject and description, shows what will be sent before the first request, holds secret-looking files back, and keeps the API key in the macOS Keychain
- Terminal dock: several tabs per repository, rename, restart, a running dot per tab, minimize to a strip, maximize over the page, split panes, and a choice of shell and starting folder in Settings → Terminal
- Terminal on your own Herdr: where a supported Herdr is found, tabs are Herdr tabs in the repository's workspace, so closing the window only detaches and the next open picks the same panes up
- Search center: All, Commits and Branches & tags tabs with ⌘1–⌘4 jumps, one query across commits, refs, files and code, and the matched text highlighted everywhere a list is filtered
- Commits: filter by author, sortable and hideable table columns that remember their layout, and a head and footer that say "N of M" honestly; the list reads the next page when you reach the end
- Worktrees: Remove Worktree checks the checkout first and, when it has changes, offers to stash (untracked files included) or discard instead of showing Git's "use --force" refusal
- Quick Open: actions you can run from the palette and a scope for what it searches, a split Commit button, and resizing a Herdr split from the terminal
- Languages: the interface, menus, toasts and dialogs are available in English, 简体中文 and 繁體中文
- Settings has a navigation on the left, one page at a time; Resolve Conflicts takes the content column instead of a dialog

### Improved

- Fetch, Pull and Push are one capsule with ↓ behind and ↑ ahead counts; a centred search box in the title bar opens Quick Open, as ⌘P does
- The Commit button says "Commit N files", reference chips on the graph are quieter, and text contrast is held to WCAG AA
- The diff head carries layout toggles and review progress, commit filters are removable chips, and split handles show a grip
- Large repositories feel lighter: the Files, Changed and Commit trees and the search lists only draw the rows in view, and hover and pressed states no longer redraw the whole window
- A worktree with no branch is named by its folder instead of "(detached)"
- The AI Commit test reads "Connected · model · ms", and a saved key shows as dots

### Fixed

- Keyboard focus stays on the right row when it scrolls out of view in a long list

### Internal

- Updated to solco-gitkit 0.4.0 (commit search, graph size, worktree inspection, author filter)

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
