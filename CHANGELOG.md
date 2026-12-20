# Changelog

Notable changes to `kvx`. Dates are the release date; versions follow
[semantic versioning](https://semver.org).

Until 1.0, breaking changes to keys, flags and the config file may land in a
minor release — and several have. See [Stability](#stability).

## [Unreleased]

## [0.6.1] — 2026-12-20

### Security
- Upgraded `golang.org/x/net` and pinned the Go toolchain to 1.27.5, clearing
  12 known vulnerabilities that affected the built binaries — six in
  `golang.org/x/net`, six in the standard library's `net/http`,
  `encoding/json` and `mime/multipart`.
- CI now fails on any known vulnerability in a dependency or the toolchain
  (`govulncheck`), so this cannot go unnoticed again. `make vuln` runs the
  same check locally.

## [0.6.0] — 2026-12-12

### Added
- `x` deletes the selected secret. This is Key Vault's soft delete: the
  secret stays recoverable with `D` until its purge date, and the
  confirmation says so. Needs `--allow-write`.

### Fixed
- Reusing the name of a deleted-but-not-purged secret returns 409 from Key
  Vault, which read as an unexplained error. It is now recognised and points
  at `D` to recover the secret instead.
- `kvx expiring` claimed every vault it could not list was a missing
  `Key Vault Secrets User` role. A vault unreachable over the network fails
  the same way, so the report now classifies each failure and names its
  actual cause.

### Not included
- There is no purge. A purge cannot be undone, and a keypress in a TUI is the
  wrong place for it — use `az keyvault secret purge`.

## [0.5.0] — 2026-12-11

### Security
- **Vault data is escaped before it reaches the terminal.** A secret value,
  tag or content type containing an escape sequence was written through
  unchanged, so merely viewing a secret could drive the reader's terminal —
  setting the clipboard through OSC 52, retitling the window, or painting over
  the screen. Anyone able to write to a shared vault could plant one. All
  vault data is now escaped for display, in the panes, the full-width view and
  the `p` dump, and a value holding control characters says so.
  The clipboard still receives the exact stored bytes: OSC 52 carries base64,
  so nothing can break out of it.

### Fixed
- `doctor` treated `100.64.0.0/10` as public. It is RFC 6598 shared address
  space and routine inside Azure VNets, so a correctly configured private
  endpoint there was reported as reachable only from the public internet.
- `doctor` stated its network conclusion as fact. A VNet may be built on any
  address range, public ones included, so it now reads as the hypothesis it is.
- `doctor` could not tell a vault that does not exist from one it is not
  allowed to list, and reported both as "no vault named X". It now counts the
  subscriptions it could not read and names the role needed.

### Changed
- Releases carry a GitHub build provenance attestation binding each archive to
  the workflow run and commit. `install.sh` verifies it when the GitHub CLI is
  available. A checksum published beside a release cannot prove origin: whoever
  can replace the release can replace the checksums with it.
- Workflow actions are pinned to commit SHAs, and workflows run with least
  privilege.
- `install.sh` resolves the latest version through the `/releases/latest`
  redirect instead of the GitHub API, which allows only 60 unauthenticated
  calls an hour per IP — enough for a jump host behind a shared NAT to exhaust.
- `SECURITY.md` no longer claims secret values are wiped from memory. Go
  strings are immutable, so dropping the reference is all that happens; the
  bytes remain until the garbage collector reclaims them, and the Azure SDK
  holds the response body too.

## [0.4.0] — 2026-12-10

### Added
- `D` lists secrets still recoverable from soft delete, with the time left
  before each is purged. `enter` restores one, behind `--allow-write` and a
  confirmation.
- `kvx expiring --days N` sweeps every vault in every readable subscription
  and lists what expires within the window, soonest first, already-expired
  first of all. Exits non-zero on a match so it can gate a pipeline.
- Integration tests behind the `integration` build tag exercise the real Azure
  SDK path against a vault you own (`make test-integration`). They never run
  in CI, are read-only unless `KVX_IT_ALLOW_WRITE=1`, and then only create
  secrets named `kvx-it-*`.

## [0.3.0] — 2026-12-09

### Added
- `p` prints a value to the terminal as a single logical line, for values
  wider than the whole screen. The terminal soft-wraps it, so selecting it
  copies the value unbroken — the TUI's own rendering has to insert real line
  breaks, which a selection picks up. Offered only when the value still wraps.

### Changed
- `v` opens the full-width view by itself when a value will not fit the detail
  pane on one line. A value is never shown wrapped, because a selection
  spanning a line break pastes a broken string. `V` still forces the view.
- `c` no longer reveals the value it fetches: copying is not a request to
  display a secret.
- `c` warns in terminals known not to implement OSC 52 (macOS Terminal) while
  still sending the sequence, since the warning is a guess from
  `$TERM_PROGRAM` and a wrong guess must not cost a working copy.

### Fixed
- Moving into the secret list now selects what it highlights. Tabbing in left
  the detail pane empty, so `v`, `c` and `p` did nothing at all and said
  nothing about it.

## [0.2.2] — 2026-12-09

### Fixed
- `--debug` wrote to stderr, which is the terminal the TUI paints to, so every
  log line landed on top of the panes and destroyed the layout. It now always
  writes to a file (`$TMPDIR/kvx-debug.log` by default, or `--log-file`).

## [0.2.1] — 2026-12-09

### Fixed
- Cross-vault search waited for every vault before showing anything, so one
  vault behind an unlinked private endpoint held up the whole search for its
  full timeout. Results now stream in per vault, each under its own timeout,
  and the pane title counts those still answering.

## [0.2.0] — 2026-12-09

### Added
- `F` finds a secret across every vault in the subscription at once, with the
  filter already focused; `enter` opens the hit in its own vault. Searches
  read names and metadata only, never a value. Vaults that cannot be listed
  are counted in the pane title rather than failing the search.

## [0.1.1] — 2026-12-09

### Added
- `V` shows a value across the full terminal width on one unwrapped line, so
  it can be selected and copied by hand where OSC 52 is unavailable.

### Fixed
- Startup showed a blank screen until the subscription list arrived. `Init`
  cannot mutate the model, so its in-flight counter increment was discarded —
  which also left the counter negative for the rest of the session.
- The vault pane was capped at 28 columns, truncating realistic vault names.
  It now sizes to the names it holds.
- `install.sh` told you the install directory was not on `PATH` and then told
  you to run `kvx`.

## [0.1.0] — 2026-12-09

First release.

### Added
- Three-pane TUI: vaults, secrets with a fuzzy filter, secret detail.
- Masked values; reveal with `v`, copy over OSC 52 with `c`, copy the name
  with `y`.
- Version history with `H`.
- Error diagnosis that names a cause and a fix, including private-endpoint DNS
  misconfiguration, rather than printing SDK errors.
- `kvx doctor <vault>`: sign-in, vault lookup, DNS, private-endpoint and
  data-plane checks, exiting non-zero on failure.
- Writes behind `--allow-write`, each confirmed: create (`n`), set a new value
  (`e`), enable/disable (`d`).
- Config file, favourite vaults, clipboard auto-clear.
- `--demo` mode backed by an in-memory fake.
- Static release binaries for linux, darwin and windows on amd64 and arm64,
  with checksums and a one-line installer.

## Stability

Before 1.0, keys, flags and the config file may change in a minor release.
They have: `v` changed behaviour twice, `c` stopped revealing values, and `x`
was added, all within the first week.

1.0 will freeze that contract — keys, flags, config schema and exit codes —
after the tool has been used against real vaults for a while without needing
to change. Windows binaries are built but have never been run; treat them as
unverified until that changes.

[Unreleased]: https://github.com/tuan-nguyenduc/kvx/compare/v0.6.1...HEAD
[0.6.1]: https://github.com/tuan-nguyenduc/kvx/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/tuan-nguyenduc/kvx/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/tuan-nguyenduc/kvx/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/tuan-nguyenduc/kvx/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/tuan-nguyenduc/kvx/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/tuan-nguyenduc/kvx/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/tuan-nguyenduc/kvx/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/tuan-nguyenduc/kvx/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/tuan-nguyenduc/kvx/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/tuan-nguyenduc/kvx/releases/tag/v0.1.0
