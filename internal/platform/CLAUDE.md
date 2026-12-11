# platform/

- Pass all arguments via `exec.Command` argv—never concatenate shell strings.
- Do not import `solco`, and never log repository paths or `solcogit://` parameters.
- `InstallCLI` must refuse `/Volumes/...` and `AppTranslocation` paths and must never overwrite a regular file.
