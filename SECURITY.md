# Security model

`kvx` reads secrets, so its job is to show you one value at a time and then
forget it. These are the rules it follows, and the tests that hold it to them.

## Secret values

- **Memory only.** A value exists only in the detail view's model. Nothing is
  cached, and nothing is written to disk: no cache file, no history file, no
  temp file, no shell history.
- **Dereferenced on the way out.** `kvx` drops its reference to the value when
  you select another secret, switch vault, switch subscription, refresh,
  cancel a write, or quit — so it stops being displayable or copyable.

  It is *not* erased from memory, and this page will not pretend otherwise.
  Go strings are immutable, so assigning `""` only drops the reference: the
  bytes stay on the heap until the garbage collector reclaims them, and the
  collector may have copied them elsewhere first. The Azure SDK also holds the
  response body it parsed the value out of. Overwriting a Go string in place is
  not possible, so a promise to "wipe" it would be false. If your threat model
  includes an attacker who can read this process's memory or a core dump,
  treat every value fetched during the session as present until the process
  exits.
- **Masked by default.** Revealing a value takes an explicit `v`; navigating
  away re-masks it.
- **Fetched only when asked.** Browsing a vault lists names and metadata. The
  value itself is only fetched when you press `v` or `c` on that secret.
- **Never logged.** No value appears in a log line, an error message, a panic
  or a test fixture. `--debug` records message types and counts, and marks a
  fetched value as `(redacted)`. It writes to a file (`$TMPDIR/kvx-debug.log`
  by default, or `--log-file`), never to the terminal — so debug output cannot
  end up in a scrollback buffer someone else reads over your shoulder.

Two tests enforce this rather than trusting the code:

- `TestDebugLogNeverContainsSecretValues` drives a full browse, reveal and copy
  flow with `--debug` on, then fails if any value the fake holds appears in the
  log output.
- `TestViewNeverContainsUnrevealedValues` walks the whole secret list and fails
  if any value renders without an explicit reveal.

## Metadata

Secret names, vault names and timestamps are held in memory for the session so
the UI stays responsive. They are not persisted either.

## Writes

- **Read-only by default.** `n`, `e` and `d` do nothing without
  `--allow-write`; they say so instead.
- **Always confirmed.** Every write shows a dialog naming the vault and the
  secret before anything is sent. The confirmation never displays the value.
- **`enter` does not confirm.** On a confirmation dialog only `y` proceeds; a
  bare `enter` cancels, so a reflexive second keypress after typing a value
  cannot write to a vault.
- **Cancelling wipes.** `esc` or `ctrl+c` during a write drops the typed value
  from memory.
- **Delete is soft delete.** `x` calls Key Vault's delete, which on a
  soft-delete vault — the default — leaves the secret recoverable with `D`
  until its purge date. `kvx` has no purge: it cannot destroy a secret
  permanently, by design.

`TestEditRequiresConfirmation`, `TestEnterAloneDoesNotConfirmAWrite` and
`TestWriteKeysDoNothingWithoutAllowWrite` assert that **zero** calls reach
Azure on every refusal path.

## Hostile values

Anyone who can write to a vault controls the bytes `kvx` displays. A value, a
tag or a content type can contain terminal escape sequences, and a terminal
treats those as commands: OSC 52 sets the clipboard, other sequences change
the window title or paint over the screen. Showing a secret must never execute
one.

So every byte that comes from a vault is escaped before it reaches the
terminal — in the panes, in the full-width view, and in the `p` dump. A value
holding control characters is rendered with `\x1b`-style escapes and flagged
as such, so what you see is text, never instructions.

The clipboard is the exception, deliberately: OSC 52 carries a base64 payload,
so an escape sequence inside a value cannot break out of it, and sanitising
there would hand you a corrupted secret. `c` copies the stored bytes exactly.
`p` is the one display path that cannot be byte-exact for such a value, and it
says so when that happens.

## Printing a value (`p`)

`p` suspends the TUI and writes one value to the terminal as a single line, so
it can be selected and copied where OSC 52 does not work and the value is too
wide to show unwrapped inside the panes.

This is the one place `kvx` puts a value outside its own rendering, and it is
always an explicit keypress on a secret you have already chosen. The value
then stays in your terminal's **scrollback** until you clear it (`clear` does
not always drop scrollback; use your terminal's "clear buffer"), and it would
be captured by `script`, `tmux` logging, or a terminal recorder if one is
running. Nothing is written to disk by `kvx` itself.

Returning from `p` re-masks the value in the detail pane.

## Clipboard

Copying uses the OSC 52 escape sequence, so your terminal emulator does the
copying. This is what makes copy work over SSH with no X server — but it also
means the value passes through the terminal, and some terminals keep clipboard
history.

OSC 52 is fire-and-forget: the terminal sends no reply, so `kvx` cannot know
whether a copy landed. It says "sent", never "copied". Some terminals ignore
the sequence entirely — see "Copying values" in the README.

`clipboard_clear_after` (default 30s) sends an empty OSC 52 payload afterwards.
**Not every terminal honours clearing**, so treat a copied secret as present in
the clipboard until you overwrite it. Set it to `0` to disable clearing.

## Permissions

`kvx` never elevates permissions. It uses `DefaultAzureCredential`, so it signs
in as you (`az login`), as a managed identity, or from environment variables.
When Azure refuses, `kvx` says which role is missing rather than dumping the
SDK error:

| To | Role |
|---|---|
| list vaults | Key Vault Reader |
| read secret values | Key Vault Secrets User |
| create or change secrets | Key Vault Secrets Officer |

## Network

`kvx` makes no connection other than to Azure's control plane and the vault's
data plane. It does not tunnel, proxy, or alter DNS. `kvx doctor` performs a
read-only DNS lookup to tell you whether a vault's hostname resolves to a
private address from the machine you are on.

## Supply chain

Release binaries are built by GoReleaser in GitHub Actions from a tagged
commit, statically linked with `CGO_ENABLED=0`, and published with a
`checksums.txt`.

`install.sh` verifies that checksum and refuses to install on a mismatch. A
checksum published beside the archive only proves the download was not
corrupted in transit: anyone who could replace the release could replace the
checksums with it. So each release also carries a **GitHub build provenance
attestation**, which binds every archive to the workflow run, the commit and
the runner that produced it:

```sh
gh attestation verify kvx_0.4.0_linux_amd64.tar.gz --repo tuan-nguyenduc/kvx
```

`install.sh` runs that check automatically when the GitHub CLI is available,
and says so when it cannot — a jump host usually has neither `gh` nor
`cosign`, and failing the install there would help nobody.

Workflow actions are pinned to commit SHAs rather than tags, since a tag can
be moved to point at different code, and both workflows run with the least
permissions they need.

CI fails on any known vulnerability in a dependency or in the Go toolchain
(`govulncheck`), so a release cannot be cut on a vulnerable build. Run the same
check locally with `make vuln`.

## Reporting a vulnerability

Open a [security advisory](https://github.com/tuan-nguyenduc/kvx/security/advisories/new)
on this repository. Please do not open a public issue for a vulnerability.
