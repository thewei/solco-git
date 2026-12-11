# AGENTS.md

## Private Hub & Git safety
- Private records and skills live in symlinked ignored paths (`docs/`, `.agents/`); never stage them into public Git, never `git add -A`, and never leak private facts, home paths, or secrets into public files or commits.
- Never stage, commit, tag, push, or rewrite Git state unless asked; `go.work` stays untracked, and pushes require explicit request plus secret/author hygiene checks without force-push.

## Irreducible boundaries
- Missing Git capabilities belong in `solco-gitkit` with a real-repository test first, never as a second `git` runner here; never force-push, run `git clean`, or auto-fetch outside explicit Fetch / Auto-fetch.
- Never install or update Herdr; tests and real-window checks must use throwaway temporary repos and named Herdr sessions (`solco-git-test-*`), never user repos or the default session.
- Keep UI kit fixes in sync with `../solco/internal/nativeui` (`scripts/kit-parity.sh`) or note intentional drift in the commit message.
