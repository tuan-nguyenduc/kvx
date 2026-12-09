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
against the release checksums** and refuses to install on a mismatch. Set
`KVX_VERSION` to pin a version and `KVX_BIN_DIR` to choose where it lands.

Prefer to do it yourself? Download an archive from the
[releases page](https://github.com/tuan-nguyenduc/kvx/releases), check it
against `checksums.txt`, and copy the `kvx` binary onto your `PATH`. Binaries
are static (`CGO_ENABLED=0`) for linux, darwin and windows on amd64 and arm64,
so a jump host needs nothing installed.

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
| `v` | load and reveal the value (`v` again re-masks) |
| `c` | copy the value to the clipboard |
| `y` | copy the secret name |
| `H` | version history; `enter` views an older version |
| `n` | new secret (needs `--allow-write`) |
| `e` | set a new value (needs `--allow-write`) |
| `d` | enable/disable a secret (needs `--allow-write`) |
| `s` | switch subscription |
| `r` | refresh the current pane |
| `?` | full help |
| `q`, `ctrl+c` | quit (clears values from memory) |

Below 100 columns the three panes collapse to one at a time. `NO_COLOR` is
respected, and the theme adapts to light and dark terminals.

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
- `--debug` output is redacted — a test drives the whole app with debug on and
  fails if any known value reaches the log.
- Read-only by default. `--allow-write` enables writes, and every write shows a
  confirmation naming the vault and secret. A bare `enter` never confirms one.
- Copying uses OSC 52, so it works over SSH and Azure Bastion with no X server.

## Flags

```
--vault <name>           preselect a vault
--subscription <id|name> preselect a subscription
--allow-write            enable write actions
--demo                   run against in-memory fake data
--debug                  write a redacted debug log
--log-file <path>        send that log to a file instead of stderr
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

To check the release build without publishing anything:

```sh
goreleaser release --snapshot --clean
```

No test touches real Azure: `internal/azure/fake.go` backs both the tests and
`--demo`.

## License

MIT — see [LICENSE](LICENSE).
