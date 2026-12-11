# lsp/

- Use only language servers already installed on PATH/standard dirs; never download or install servers.
- Do not import MyGo, Herdr, or `solco`.
- Never log file paths, text, diagnostics, or request payloads; discard server stderr.
- Reject `workspaceEdit` operations that create, rename, or delete files, or touch files outside the repository root.
- Skip syncing documents >= 2 MiB; drop stale diagnostics/responses whose version != current buffer version.
