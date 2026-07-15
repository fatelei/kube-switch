# kube-switch

A small macOS/Linux CLI for quickly switching the kubeconfig used by
`kubectl`.

When you work with Kubernetes environments such as `dev`, `uat`, and `prod`,
`kcfg` keeps each kubeconfig in one place and makes `~/.kube/config` point to
the selected configuration. `kubectl`, Helm, kubectx, and other tools can keep
using their default configuration path without setting `KUBECONFIG`.

## How it works

```text
~/.kube/
├── config                  -> configs/dev.yaml    # active configuration symlink
├── configs/
│   ├── dev.yaml
│   ├── uat.yaml
│   └── prod.yaml
└── backups/
    └── config-20260715T...Z.yaml                 # previous config backup
```

- Saved configurations are stored as `~/.kube/configs/<name>.yaml`.
- Switching atomically replaces the active symlink, so a failed switch leaves
  the current configuration unchanged.
- If `~/.kube/config` was a regular file, it is backed up to
  `~/.kube/backups/` before the first switch.
- The active configuration cannot be removed.

## Installation

Requirements: Go 1.24 or later.

From this project's root directory:

```bash
go install ./cmd/kcfg
```

Make sure Go's bin directory is on your `PATH`, then verify the installation:

```bash
kcfg help
```

To build a local executable instead:

```bash
go build -o kcfg ./cmd/kcfg
./kcfg help
```

## Quick start

Import your kubeconfig files:

```bash
kcfg add dev ~/Downloads/dev.yaml
kcfg add uat ~/Downloads/uat.yaml
kcfg add prod ~/Downloads/prod.yaml
```

List and switch environments:

```bash
kcfg list
# * dev    dev-context
#   prod   prod-context
#   uat    uat-context

kcfg use uat
# Using uat (context: uat-context).

kubectl get namespaces
```

## Commands

| Command | Description |
| --- | --- |
| `kcfg add <name> <file>` | Import a kubeconfig, for example `kcfg add dev ./dev.yaml`. |
| `kcfg list` | List saved configurations. `*` marks the active one. |
| `kcfg use <name>` | Switch `~/.kube/config` to the named configuration. |
| `kcfg current` | Print the active configuration name and its `current-context`. |
| `kcfg remove <name>` | Remove a saved configuration that is not active. |
| `kcfg help` | Show command help. |

Names may contain letters, numbers, hyphens (`-`), and underscores (`_`), such
as `dev`, `uat-01`, or `prod_cn`.

## Backups and recovery

On the first `kcfg use <name>`, if `~/.kube/config` is a regular file, it is
copied to `~/.kube/backups/`. To restore a backup, choose the desired file and
copy it back:

```bash
cp ~/.kube/backups/config-<timestamp>.yaml ~/.kube/config
```

After recovery, `~/.kube/config` is no longer managed by `kcfg`. The next
`kcfg use <name>` backs up that regular file again before restoring the managed
symlink.

## Development

```bash
go test ./...
go test -cover ./...
go vet ./...
```

Tests cover configuration import, switching, regular-file backups, deletion
protection, and CLI command paths.
