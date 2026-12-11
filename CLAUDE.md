# Solco Git

Native macOS Git client + in-place Files viewer/editor (Go + MyGo Native UI).

## Product & implementation rules

- **Git client with in-place Files editor, not a workspace.** Git truth stays in the repository and `solco-gitkit`; no `solco` imports, no Workspace/Pane/agent/account/cloud/telemetry. The only child processes owned by the app are the user's shell/Herdr attach and already-installed PATH language servers, both scoped to the repository.
- **Reuse before custom code.** Search in order: `git` via `solco-gitkit` -> MyGo native components/plugins -> proven compatible library -> custom code. Missing Git capabilities belong in `solco-gitkit` with a real-repository test, never a second `git` runner here.
- **Private assets.** Private docs, skills, evidence, and secrets live in the private Hub / `.secrets`; never leak them into public files, logs, or commits.
