# kvx

A terminal UI for browsing and managing Azure Key Vault secrets from a Linux
jump host — built for vaults behind private endpoints, where the Azure Portal
can't show secret values.

Status: early development. See [PLAN.md](PLAN.md).

## Install

```sh
make build && ./bin/kvx version
```

## Security model

See [SECURITY.md](SECURITY.md). In short: secret values live in memory only,
are masked by default, are never logged or written to disk, and all write
operations require `--allow-write` plus an explicit confirmation.
