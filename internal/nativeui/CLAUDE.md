# nativeui/

## Rules & invariants (pending Phase 2 enforcement audit)

- Do not run a second `git` command path outside `solco-gitkit`.
- Do not import `wh-studio/solco`.
- Tests must never touch real macOS Keychain (`newAISecrets` -> memory in `TestMain`) or the user's default Herdr session (`herdrLocate` stubbed in `init`, real tests use `solco-git-test-*`).
- Never bind single-letter shortcuts as global menu accelerators (they steal typing in text inputs); keep them in `keymap.go` (`Element.Shortcut`).
- Never use `Checked` on mixed action menus (it adds a checkmark gutter to the entire native menu); use `Hide X / Show X` wording instead.
- Use `switchControl` (contrast >= 3:1) instead of `ui.Switch`.
- Sidebar controls must use `materialFace` variants, never opaque `segmentedTrack`.
- `accel(id)` must be read dynamically—never cache keybindings in package-level vars or hardcode key constants.
- Never log repo paths, file contents, or `solcogit://` parameters at default log level.
