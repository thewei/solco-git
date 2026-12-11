# AGENTS.md

- Go + MyGo Native UI macOS Git client; all Git operations go through `solco-gitkit` (missing capabilities belong in `solco-gitkit` with a real-repo test first).
- Never import `wh-studio/solco`, never install/update Herdr, and never stage linked private paths (`docs/`, `.agents/`) or use `git add -A`.
- Tests must use throwaway temporary repos (`tempDir`) and named Herdr sessions (`solco-git-test-*`), never user repos or real Keychain/default sessions.
- Never stage, commit, tag, push, or rewrite Git state unless asked.
