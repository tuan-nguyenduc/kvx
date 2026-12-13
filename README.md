# kvx

A terminal UI for browsing and managing Azure Key Vault secrets from a Linux
jump host — built for vaults behind private endpoints, where the Azure Portal
cannot show secret values.

When a vault has public network access disabled, the portal's data-plane calls
come from your browser, which sits outside the VNet. The usual fallback is a
jump host and long `az keyvault secret ...` commands. `kvx` replaces those with
one keyboard-driven binary.

![kvx in action](assets/demo.gif)

*Everything in the demo is fake data from `internal/azure/fake.go`.*

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/tuan-nguyenduc/kvx/main/install.sh | sh
```

The script picks the right archive for your platform, **verifies its SHA-256
against the release checksums** and refuses to install on a mismatch. Where
the GitHub CLI is present it also checks the release **provenance
attestation**, which ties the archive to the workflow and commit that built
it — something a checksum cannot do, since whoever can replace a release can
replace its checksums too. Verify it yourself with:

```sh
gh attestation verify kvx_0.4.0_linux_amd64.tar.gz --repo tuan-nguyenduc/kvx
```

Set `KVX_VERSION` to pin a version and `KVX_BIN_DIR` to choose where it lands.

Prefer to do it yourself? Download an archive from the
[releases page](https://github.com/tuan-nguyenduc/kvx/releases), check it
against `checksums.txt`, and copy the `kvx` binary onto your `PATH`. Binaries
are static (`CGO_ENABLED=0`) for linux, darwin and windows on amd64 and arm64,
so a jump host needs nothing installed. Linux and macOS are what `kvx` is used
on; the Windows builds are untested.

From source:

```sh
make build && ./bin/kvx version
```

## Quick start

```sh
kvx                       # launch the TUI
kvx --demo                # explore against in-memory fake data
kvx --vault kv-app-dev    # preselect a vault
kvx doctor kv-app-dev     # diagnose why a vault is unreachable
kvx expiring --days 30    # what is about to expire, across every vault
```

`kvx doctor` is the fastest way to answer "why can't I read this vault?":

```
✓  Sign-in           3 subscription(s) visible
✓  Find vault        kv-app-dev in contoso-dev (westeurope), public access: Disabled
✓  DNS               kv-app-dev.vault.azure.net → 10.42.0.7
✓  Private endpoint  resolves to a private address, as expected
✓  List secrets      the data plane answered; names are readable
```

It exits non-zero if any check fails, so it works in scripts too.

## Key bindings

| Key | Action |
|---|---|
| `↑/↓`, `k/j` | move selection |
| `tab` / `shift+tab`, `←/→`, `h/l` | switch pane |
| `enter` | open selection |
| `/` | fuzzy filter the current list; `esc` clears |
| `v` | load and reveal the value (`v` again re-masks); a value too long for the pane opens full width automatically |
| `V` | force the full-width view for any value |
| `p` | print the value unwrapped (offered only when it is wider than the screen) |
| `c` | copy the value to the clipboard |
| `y` | copy the secret name |
| `F` | find a secret across **every vault** in the subscription |
| `D` | secrets still recoverable from soft delete; `enter` restores one |
| `H` | version history; `enter` views an older version |
| `n` | new secret (needs `--allow-write`) |
| `e` | set a new value (needs `--allow-write`) |
| `d` | enable/disable a secret (needs `--allow-write`) |
| `x` | delete a secret — soft delete, recoverable with `D` (needs `--allow-write`) |
| `s` | switch subscription |
| `r` | refresh the current pane |
| `?` | full help |
| `q`, `ctrl+c` | quit (clears values from memory) |

Below 100 columns the three panes collapse to one at a time. `NO_COLOR` is
respected, and the theme adapts to light and dark terminals.

## Through Azure Bastion

This is what `kvx` is for, so it's worth being precise about.

### Getting it onto the jump host

If the host has outbound internet, the install one-liner above works as-is. It
installs to `/usr/local/bin` when that's writable, otherwise `~/.local/bin` —
and on Ubuntu `~/.local/bin` only joins your `PATH` at login, so either start a
new session or:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

For a host with no internet egress, copy the binary in over a Bastion tunnel
(needs Bastion **Standard** or **Premium** with native client support):

```sh
# on your own machine
az network bastion tunnel --name <bastion> --resource-group <rg> \
  --target-resource-id <vm-resource-id> --resource-port 22 --port 2222 &
scp -P 2222 kvx <user>@127.0.0.1:~/
```

With a **Basic** SKU Bastion there's no tunnel and no SCP: stage the binary in
a storage account the VNet can already reach.

### Signing in

`az login --use-device-code` works on a headless host. Better, if the VM has a
**managed identity**, `DefaultAzureCredential` picks it up with no login at
all — no user session to expire on a shared jump host.

### Copying values

There are two separate clipboard paths, and knowing which one you are on saves
a lot of confusion.

**Selection copy — always works.** `kvx` never enables mouse tracking, so
selecting text with the mouse and copying it with your usual shortcut
(⌘+C, Ctrl+Shift+C, or the Bastion clipboard panel) behaves exactly as it does
for any other terminal output. **This is the flow to use in a browser-based
Bastion session:**

1. select the secret
2. press **`v`**
3. drag over the value and copy

`kvx` never shows a value wrapped, because a selection that spans a line break
picks up the break and gives you a broken string. A value that fits stays in
the detail pane; one that does not — a connection string, say — opens across
the full terminal width on a single line. Any key returns, and the value is
re-masked on the way out. `V` forces that full-width view for any value.

**Values wider than the whole terminal** (a service-account JSON, a
certificate) cannot fit on one line at all. In that case — and only then —
the view offers **`p`**: `kvx`
steps aside, prints the value to the terminal as a single logical line and
waits. The terminal *soft-wraps* it, so selecting the block copies it
unbroken however long it is — unlike the TUI's own rendering, which has to
insert real line breaks. Press Enter to return.

Note that `p` leaves the value in your terminal's scrollback until you clear
it; see [SECURITY.md](SECURITY.md).

**The `c` key — depends on your terminal.** It uses the OSC 52 escape
sequence, which asks *the terminal* to set the clipboard with no selection
involved. The terminal never replies, so `kvx` cannot tell whether it landed:
it says "sent", never "copied".

| How you reach the host | Does `c` work? |
|---|---|
| Native client (`az network bastion ssh`, or SSH through a tunnel) | Yes, from a terminal that supports OSC 52 — iTerm2, WezTerm, Kitty, Alacritty do; macOS Terminal.app does not |
| Browser-based Bastion (the portal session) | No. Its HTML5 terminal does not implement OSC 52 — use `V` and selection copy instead |

If you want `c` to work, connect with the native client rather than the portal
(needs Bastion Standard or Premium):

```sh
az network bastion ssh --name <bastion> --resource-group <rg> \
  --target-resource-id <vm-resource-id> \
  --auth-type ssh-key --username azureuser --ssh-key ~/.ssh/id_rsa
```

### Start with doctor

```sh
kvx doctor <vault-name>
```

It answers the question a bare `403` doesn't: are you actually inside the VNet,
does `privatelink.vaultcore.azure.net` resolve from this host, and do you hold
the data-plane role.

## Finding a secret across vaults

With a dozen vaults, "which vault holds the langfuse key?" is the common
question. Press **`F`**: `kvx` lists every secret in every vault of the current
subscription at once, with the filter already focused — type and the list
narrows across all of them. `enter` opens the secret in its own vault.

Results stream in per vault, so a vault that is slow or unreachable — a
private endpoint not linked to this VNet, say — never holds up the ones that
answered. You can filter and open results while the pane title still shows
`N vault(s) still answering`. Each vault runs under its own `--timeout`.

Only names and metadata are read; a search never fetches a value. Vaults your
identity cannot list are counted in the pane title, so a missing role shows up
as a number rather than an empty result.

## What is about to expire

```sh
kvx expiring --days 30
```

```
WHEN     SECRET                VAULT       SUBSCRIPTION
EXPIRED  legacy-smtp-password  kv-app-dev  contoso-dev
in 11d   api-gateway-token     kv-app-dev  contoso-dev

2 secret(s) expiring within 15 days, 4 vaults scanned.
```

It sweeps every vault in every visible subscription (narrow it with
`--subscription`), soonest first, already-expired secrets first of all. Vaults
it cannot read are listed rather than silently skipped, so an empty result
means "nothing expiring", not "nothing readable". It exits non-zero when
anything matches, so it can gate a pipeline.

## Deleted secrets

Key Vault soft-deletes by default, so a secret someone removed is usually
still recoverable. Press **`D`** in a vault to list what is recoverable and how
long is left before each is purged. `enter` restores one — with `--allow-write`
and a confirmation, like every other write.

**`x`** deletes a secret, and says in the confirmation that this is a soft
delete and still recoverable with `D`.

`kvx` deliberately cannot **purge** (delete permanently). A purge cannot be
undone, and a keypress in a TUI is the wrong place for it — use
`az keyvault secret purge` when you mean it.

While a name is deleted but not purged, Key Vault keeps it reserved: creating
a secret with that name fails. `kvx` recognises that and tells you to recover
it with `D` rather than reporting an unexplained error.

## Required Azure roles

| To | Role |
|---|---|
| list vaults | Key Vault Reader |
| read secret values | Key Vault Secrets User |
| create or change secrets | Key Vault Secrets Officer |

`kvx` never elevates permissions; it reports RBAC failures with the role you
are missing.

## Configuration

Optional, at `$XDG_CONFIG_HOME/kvx/config.yaml` (default
`~/.config/kvx/config.yaml`). Every field is optional and flags win over it.

```yaml
default_subscription: "contoso-dev"
favorite_vaults: ["kv-app-dev", "kv-shared"]   # pinned to the top, marked ★
timeout: 15s
clipboard_clear_after: 30s                     # 0 disables clearing
```

## Security model

See [SECURITY.md](SECURITY.md). In short:

- Secret values live in memory only, in the detail view, and are cleared when
  you leave the secret, switch vault, refresh or quit.
- Nothing is written to disk: no cache, no history file, no temp file.
- Values are masked by default; revealing is an explicit keypress.
- `--debug` output is redacted and goes to a file, never the terminal — a test
  drives the whole app with debug on and fails if any known value reaches the
  log.
- Read-only by default. `--allow-write` enables writes, and every write shows a
  confirmation naming the vault and secret. A bare `enter` never confirms one.
- Copying uses OSC 52; some terminals ignore it. See
  [Copying values](#copying-values).

## Flags

```
--vault <name>           preselect a vault
--subscription <id|name> preselect a subscription
--allow-write            enable write actions
--demo                   run against in-memory fake data
--debug                  write a redacted debug log to a file
--log-file <path>        where that log goes (default: $TMPDIR/kvx-debug.log)
--timeout <duration>     per-call timeout (default 15s)
```

## Shell completions

`kvx` ships completions for bash, zsh, fish and PowerShell:

```sh
kvx completion bash > /etc/bash_completion.d/kvx         # bash
kvx completion zsh  > "${fpath[1]}/_kvx"                 # zsh
kvx completion fish > ~/.config/fish/completions/kvx.fish # fish
```

Run `kvx completion --help` for the per-shell details.

## Development

```sh
make build    # build ./bin/kvx
make test     # go test -race ./...
make lint     # golangci-lint
make demo     # re-record assets/demo.gif (needs vhs, ttyd, ffmpeg)
```

Everything above runs against the in-memory fake. To exercise the real Azure
SDK path against a vault you own:

```sh
az login
make test-integration KVX_IT_VAULT=kv-app-dev
```

Those tests are behind the `integration` build tag and never run in CI. They
are read-only unless `KVX_IT_ALLOW_WRITE=1`, and then they only create secrets
named `kvx-it-*`.

To check the release build without publishing anything:

```sh
goreleaser release --snapshot --clean
```

No test in the default build touches real Azure: `internal/azure/fake.go` backs
both the tests and `--demo`.

## Stability

Before 1.0, keys, flags and the config file may change in a minor release —
several already have; see [CHANGELOG.md](CHANGELOG.md). 1.0 will freeze that
contract.

Windows binaries are built but have never been run. Treat them as unverified.

## License

MIT — see [LICENSE](LICENSE).
