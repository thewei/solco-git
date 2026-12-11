# aicommit/

- Off by default; HTTPS only (localhost HTTP allowed); reject cross-host or scheme-downgrading redirects.
- Always exclude built-in secret paths (`.env*`, keys, `.ssh`, credentials) plus user patterns before `Build`; never include excluded files in requests, never truncate diffs mid-hunk (cap 16 KiB), and never log diffs, drafts, or API keys.
- API keys live only in macOS Keychain via `/usr/bin/security -i` (never argv, settings, or logs), scoped per endpoint.
