# Security model

- Secret values are held in memory only, in the detail view, and cleared when
  you leave the detail pane, switch vault, or quit.
- Secret values are never written to disk, never logged, and never included in
  error messages or debug output (`--debug` output is redacted).
- Only metadata (vault and secret names) is cached, in memory, for the session.
- Values are masked by default; revealing requires an explicit keypress.
- Read-only by default. Writes require `--allow-write` and a confirmation
  dialog naming the vault and secret.
- Copy uses OSC 52, so the value passes through your terminal emulator. Some
  terminals keep clipboard history; `clipboard_clear_after` sends an empty OSC
  52 payload after N seconds, but not every terminal honours it.
- kvx never elevates permissions; it reports RBAC errors instead.

## Reporting a vulnerability

Open a GitHub security advisory on this repository.
