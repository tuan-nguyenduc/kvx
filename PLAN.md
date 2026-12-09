# kvx — Implementation Plan

> A terminal UI (TUI) for browsing and managing Azure Key Vault secrets from a Linux jump host, built for vaults that sit behind private endpoints.

This document is the source of truth for building `kvx`. Work through the milestones in order. Each milestone must pass its acceptance criteria (and `make lint test`) before moving on. Commit in small, focused commits with conventional commit messages (`feat:`, `fix:`, `chore:`, `test:`, `docs:`).

---

## 1. Problem and goal

When an Azure Key Vault has public network access disabled and is reachable only through a private endpoint, the Azure Portal cannot show secrets: the portal's data-plane calls come from the user's own browser, which is outside the VNet. Engineers fall back to a jump host inside the VNet (reached via Azure Bastion) and type long `az keyvault secret ...` commands.

`kvx` replaces those commands with a fast, keyboard-driven TUI that runs on the jump host as a single binary.

**Success looks like:** copy one binary to a Linux jump host, run `kvx`, pick a vault, fuzzy-find a secret, reveal or copy its value — in seconds, without remembering any command.

## 2. Non-goals

- No web UI, no daemon, no server component.
- No management of keys or certificates in v1 (secrets only; keep the design open for later).
- No network tunnelling, VPN or proxy features.
- No storing, caching or syncing of secret values anywhere.
- No use of any real company resources, names or IDs in code, tests, docs or demo assets.

## 3. Tech stack

| Concern | Choice |
|---|---|
| Language | Go (latest stable, set in `go.mod`) |
| TUI | `github.com/charmbracelet/bubbletea`, `bubbles` (list, textinput, viewport, help, key, spinner), `lipgloss` |
| Auth | `github.com/Azure/azure-sdk-for-go/sdk/azidentity` — `DefaultAzureCredential` (works with `az login`, managed identity, env vars) |
| Control plane | `sdk/resourcemanager/resources/armsubscriptions`, `sdk/resourcemanager/keyvault/armkeyvault` |
| Data plane | `sdk/security/keyvault/azsecrets` |
| CLI flags | `github.com/spf13/cobra` (or stdlib `flag` if it stays tiny — prefer cobra for `version`/`completion`) |
| Config | YAML at `$XDG_CONFIG_HOME/kvx/config.yaml` (fallback `~/.config/kvx/config.yaml`), `gopkg.in/yaml.v3` |
| Clipboard | OSC 52 escape sequence written to the terminal (works over SSH/Bastion with no X server). Implement in-house, no external clipboard library. |
| Lint | `golangci-lint` |
| Release | GoReleaser + GitHub Actions |
| Demo | `charmbracelet/vhs` (`demo.tape`) |

## 4. Repository layout

```
kvx/
├── cmd/kvx/main.go              # entrypoint; wires cobra root command
├── internal/
│   ├── app/                     # root Bubble Tea model, screen routing, global keys
│   ├── ui/
│   │   ├── subscriptions/       # subscription picker
│   │   ├── vaults/              # vault list pane
│   │   ├── secrets/             # secret list pane + filter
│   │   ├── detail/              # secret detail pane (masked value, metadata)
│   │   ├── versions/            # version history view (M2)
│   │   ├── editor/              # create/update form + confirm dialog (M2)
│   │   └── styles/              # lipgloss theme, shared styles
│   ├── azure/
│   │   ├── client.go            # interfaces: SubscriptionLister, VaultLister, SecretStore
│   │   ├── sdk.go               # real implementations using Azure SDK
│   │   ├── fake.go              # in-memory fake used by tests and --demo mode
│   │   └── diagnose.go          # error classification + private-endpoint diagnosis
│   ├── clipboard/osc52.go
│   ├── config/config.go
│   └── version/version.go       # set via -ldflags at build time
├── .github/workflows/
│   ├── ci.yml                   # lint + test on PRs and main
│   └── release.yml              # goreleaser on tag v*
├── .golangci.yml
├── .goreleaser.yaml
├── Makefile                     # build, run, test, lint, demo, clean
├── demo.tape
├── LICENSE                      # MIT
├── SECURITY.md
└── README.md
```

## 5. Architecture rules

1. **UI never talks to the SDK directly.** UI packages depend only on the interfaces in `internal/azure/client.go`. This keeps the UI testable with `fake.go`.
2. **All Azure calls are async** via `tea.Cmd` and return typed messages (`vaultsLoadedMsg`, `secretValueMsg`, `errMsg`, …). Show a spinner while loading. Never block `Update`.
3. **Every Azure call has a context with timeout** (default 15s, configurable).
4. **Secret values live only in memory**, only in the detail model, and are cleared (set to empty string, struct reset) when the user leaves the detail pane, switches vault, or quits.
5. **Errors are classified** in `diagnose.go` and rendered as human-readable messages with a hint — never raw SDK error dumps in the UI (raw details only behind `--debug`, with values redacted).

### Interfaces (starting point)

```go
type Subscription struct { ID, Name string }
type Vault        struct { Name, ResourceGroup, URI, Location string; PublicNetworkAccess string }
type SecretMeta   struct { Name, Version, ContentType string; Enabled bool; Updated, Expires *time.Time; Tags map[string]string }
type SecretValue  struct { SecretMeta; Value string }

type SubscriptionLister interface { ListSubscriptions(ctx context.Context) ([]Subscription, error) }
type VaultLister        interface { ListVaults(ctx context.Context, subscriptionID string) ([]Vault, error) }
type SecretStore interface {
    ListSecrets(ctx context.Context, vaultURI string) ([]SecretMeta, error)
    GetSecret(ctx context.Context, vaultURI, name, version string) (SecretValue, error)
    ListVersions(ctx context.Context, vaultURI, name string) ([]SecretMeta, error)        // M2
    SetSecret(ctx context.Context, vaultURI, name, value string, opts SetOptions) (SecretMeta, error) // M2
    UpdateSecretProperties(ctx context.Context, vaultURI, name, version string, p PropsUpdate) error   // M2
}
```

## 6. Security requirements (non-negotiable)

- Never log, print, or include a secret value in an error message, panic, debug output or test snapshot. Add a test that runs the app in `--debug` against the fake and asserts known fake values do not appear in the log output.
- Never write secret values to disk (no cache, no history file, no temp file).
- Cache metadata only (secret names, vault list) and only in memory for the session.
- Values are masked by default; reveal requires an explicit keypress and re-masks on navigation.
- **Read-only by default.** Write operations (create, update, enable/disable) are only available with `--allow-write`, and every write shows a confirmation dialog naming the vault and secret.
- `kvx` never elevates permissions; it surfaces RBAC errors clearly instead.
- OSC 52 copy: after copying, show a notice. Offer optional auto-clear after N seconds (default 30) by sending an empty OSC 52 payload; document that some terminals ignore clearing.
- Document all of the above in `SECURITY.md` and the README "Security model" section.

## 7. Error diagnosis (key differentiator)

`internal/azure/diagnose.go` classifies failures into:

| Class | Detection | User-facing message (example) |
|---|---|---|
| `ErrAuth` | credential chain failure | "Not signed in. Run `az login` or check managed identity." |
| `ErrForbidden` | HTTP 403 with RBAC/access-policy code | "You don't have permission to list secrets in this vault. Needed role: Key Vault Secrets User." |
| `ErrPrivateEndpoint` | data-plane call fails AND vault host resolves to a **public** IP (or 403 `ForbiddenByConnection` / public access disabled) | "This vault only accepts private traffic, but `<vault>.vault.azure.net` resolves to a public IP from this machine. Are you inside the VNet? Check the private DNS zone `privatelink.vaultcore.azure.net` link." |
| `ErrNetwork` | DNS failure / timeout / connection refused | "Can't reach `<host>`: <short reason>." |
| `ErrNotFound` | 404 | "Secret not found (it may have been deleted)." |
| `ErrUnknown` | anything else | short message; full details with `--debug` |

Implement DNS checking with `net.DefaultResolver.LookupIPAddr` and classify an IP as private using `netip.Addr.IsPrivate()`. Unit-test the classifier with table-driven tests using fabricated errors and a stubbed resolver.

Also add `kvx doctor <vault-name>` subcommand that runs these checks (auth, DNS resolution, public/private IP, a list call) and prints a checklist. Useful outside the TUI and great for the README.

## 8. UI specification

Three-pane layout (collapses to one pane at a time when terminal width < 100 columns):

```
kvx v0.1.0                         sub: <name> · user: <upn>
┌ Vaults (4) ───┐┌ Secrets (12) ─────────┐┌ Detail ──────────────────┐
│ kv-app-dev    ││ / db▌                 ││ name     db-connection…  │
│› kv-app-stg   ││› db-connection-string ││ value    ••••••••••••••  │
│ kv-data-stg   ││  db-admin-password    ││ version  3 (a1f9…)       │
│ kv-shared     ││  3/12 match           ││ updated  2026-11-28      │
└───────────────┘└───────────────────────┘│ expires  in 12 days (!)  │
                                          └──────────────────────────┘
↑↓ move  tab switch pane  / filter  v reveal  c copy  h history  r refresh  ? help  q quit
```

Key bindings (all defined via `bubbles/key` and shown in `bubbles/help`):

| Key | Action |
|---|---|
| `↑/↓`, `k/j` | move selection |
| `tab` / `shift+tab`, `←/→`, `h/l` (when not conflicting) | switch pane |
| `enter` | open selection / move focus right |
| `/` | fuzzy filter current list; `esc` clears |
| `v` | toggle reveal value |
| `c` | copy value via OSC 52 |
| `y` | copy secret name |
| `H` | version history (M2) |
| `n` | new secret (M2, `--allow-write` only) |
| `e` | edit value (M2, `--allow-write` only) |
| `d` | toggle enabled (M2, `--allow-write` only) |
| `s` | switch subscription |
| `r` | refresh current pane |
| `?` | full help |
| `q`, `ctrl+c` | quit (clears values from memory) |

Visual rules: expiry within 30 days → warning color; expired → error color; disabled secrets → dimmed. Respect `NO_COLOR`. Support both light and dark terminals (use `lipgloss.AdaptiveColor`).

## 9. CLI

```
kvx                       # launch TUI
kvx --vault <name>        # launch TUI with vault preselected
kvx --subscription <id|name>
kvx --allow-write         # enable write actions
kvx --demo                # run against in-memory fake data (for screenshots, demos, CI smoke tests)
kvx --debug               # write redacted debug log to stderr or --log-file
kvx doctor <vault-name>   # connectivity + permission diagnosis
kvx version
kvx completion bash|zsh|fish
```

Config file (`config.yaml`), all optional:

```yaml
default_subscription: "<id or name>"
favorite_vaults: ["kv-app-dev", "kv-app-staging"]
timeout: 15s
clipboard_clear_after: 30s   # 0 disables
```

---

## 10. Milestones

### M0 — Project skeleton

- [ ] `go mod init github.com/<owner>/kvx`
- [ ] Cobra root command with `version` subcommand; version injected via `-ldflags`
- [ ] Makefile targets: `build`, `run`, `test`, `lint`, `demo`, `clean`
- [ ] `.golangci.yml` (enable: govet, staticcheck, errcheck, gosec, revive, gofumpt, misspell)
- [ ] `ci.yml`: Go setup, cache, `make lint`, `make test` (with `-race`), `go build ./...`
- [ ] MIT `LICENSE`, stub `README.md`, stub `SECURITY.md`

**Acceptance:** `make build && ./bin/kvx version` prints the version; CI passes.

### M1 — Read-only MVP

- [ ] `internal/azure` interfaces + `fake.go` with realistic fake data (3 subscriptions, 4 vaults, ~15 secrets incl. one expiring soon, one expired, one disabled, one with several versions)
- [ ] `sdk.go` real implementation using `DefaultAzureCredential`
- [ ] Subscription picker (auto-skip if only one or if set via flag/config)
- [ ] Vault pane, secret pane with `/` filter, detail pane
- [ ] Masked value, `v` reveal, `c` copy (OSC 52), `y` copy name
- [ ] Spinner + async loading; per-call timeouts
- [ ] `diagnose.go` error classification (section 7) and rendering in the UI
- [ ] `--demo` mode wired to `fake.go`
- [ ] Responsive layout (three panes ≥ 100 cols, single pane below)
- [ ] Unit tests: diagnose classifier (table-driven), OSC 52 encoding, filter logic, model `Update` transitions using fake store (use `teatest` from `charmbracelet/x/exp/teatest` for at least one end-to-end flow)
- [ ] Secret-leak test (section 6)

**Acceptance:** `kvx --demo` lets a user pick a vault, filter, reveal and copy a secret; all tests pass; coverage of `internal/azure` and `internal/clipboard` ≥ 80%.

### M2 — Real-world features

- [ ] `kvx doctor <vault>` subcommand
- [ ] Version history view (`H`), select a version to view its value
- [ ] Expiry/disabled highlighting
- [ ] `--allow-write`: create secret (`n`), set new value (`e`), toggle enabled (`d`) — each with confirm dialog; value input uses a masked `textinput`
- [ ] Config file loading + favorite vaults pinned to the top
- [ ] Clipboard auto-clear
- [ ] Subscription switch (`s`) and refresh (`r`)
- [ ] Tests for config parsing, write-flow confirmation (write never happens without confirm; write keys inert without `--allow-write`)

**Acceptance:** all M2 features work in `--demo` mode against the fake (fake must support writes in memory); tests pass.

### M3 — Packaging and polish

- [ ] `.goreleaser.yaml`: linux/darwin/windows × amd64/arm64, static builds (`CGO_ENABLED=0`), checksums, archives; changelog from conventional commits
- [ ] `release.yml` triggered on tags `v*`
- [ ] `install.sh` one-liner that downloads the right release asset and verifies the checksum
- [ ] `demo.tape` recording `kvx --demo` (pick vault → filter → reveal → copy → history) → `assets/demo.gif`
- [ ] README sections: problem (private endpoint + portal), demo GIF, install, quick start, required Azure roles (`Key Vault Reader` for listing vaults, `Key Vault Secrets User` to read, `Key Vault Secrets Officer` for writes), `kvx doctor`, key bindings, configuration, security model, contributing
- [ ] `SECURITY.md` final version
- [ ] Shell completions documented

**Acceptance:** tagging `v0.1.0` produces a GitHub release with binaries; README renders the GIF; a fresh Linux box can install with `install.sh` and run `kvx --demo`.

---

## 11. Testing strategy

- Unit tests next to the code (`_test.go`), table-driven where possible.
- UI tests drive Bubble Tea models with messages and assert on model state and `View()` output (golden files allowed, but **never** containing revealed values from non-fake data).
- No test may call real Azure. Optional integration tests live behind a build tag `integration` and read the vault name from `KVX_IT_VAULT`; they are not run in CI.
- Run with `-race` in CI.

## 12. Definition of done (every PR/commit series)

- `make lint test` passes locally and in CI
- New behavior covered by tests
- No secret values in logs, errors, fixtures or snapshots
- README/help text updated if user-facing behavior changed

## 13. Working instructions for Claude Code

- Start with M0 and stop after each milestone to summarize what was built and what's next.
- Prefer small, readable packages over clever abstractions.
- Before adding a dependency not listed in section 3, explain why.
- Verify Azure SDK package paths and method names against current docs (`pkg.go.dev`) before using them; the SDK evolves.
- Use only fake/demo data and placeholder names (`contoso`, `kv-app-dev`, …) anywhere in the repo.
