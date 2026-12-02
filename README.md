# K8sCLI

[![CI](https://github.com/1985epma/k8scli/actions/workflows/ci.yml/badge.svg)](https://github.com/1985epma/k8scli/actions/workflows/ci.yml)
[![Release](https://github.com/1985epma/k8scli/actions/workflows/release.yml/badge.svg)](https://github.com/1985epma/k8scli/actions/workflows/release.yml)
[![SAST](https://github.com/1985epma/k8scli/actions/workflows/sast.yml/badge.svg)](https://github.com/1985epma/k8scli/actions/workflows/sast.yml)
[![OWASP Top 10](https://github.com/1985epma/k8scli/actions/workflows/owasp-top-10.yml/badge.svg)](https://github.com/1985epma/k8scli/actions/workflows/owasp-top-10.yml)

Kubernetes CLI helper tool for managing clusters, pods, deployments, and more.

See [install.md](install.md) for a full installation guide.

Official repository: https://github.com/1985epma/k8scli

Homebrew tap notes: [homebrew-k8scli/README.md](homebrew-k8scli/README.md)

Windows MSI packaging: [windows/msi/README.md](windows/msi/README.md)

## Installation

### macOS

```bash
brew install 1985epma/k8scli/k8scli
```

### Linux

```bash
VERSION=0.1.1   # replace with the release you want: https://github.com/1985epma/k8scli/releases
ARCH=amd64      # or arm64
BASE="https://github.com/1985epma/k8scli/releases/download/v${VERSION}"

curl -fsSLO "${BASE}/k8scli_${VERSION}_linux_${ARCH}.deb"
curl -fsSLO "${BASE}/checksums.txt"
sha256sum --ignore-missing -c checksums.txt

# Debian/Ubuntu
sudo dpkg -i "k8scli_${VERSION}_linux_${ARCH}.deb"

# RHEL/Fedora: download the .rpm the same way, then
# sudo rpm -i "k8scli_${VERSION}_linux_${ARCH}.rpm"
```

### Windows

Download the MSI installer (it adds `k8scli` to the `PATH`) or the portable
`k8scli_<version>_windows_amd64.exe` from the [releases](https://github.com/1985epma/k8scli/releases).

### Docker

```bash
docker run --rm -v ~/.kube:/home/nonroot/.kube:ro ghcr.io/1985epma/k8scli:latest pods
```

### Verify a release

Releases published with the supply-chain pipeline ship a keyless
[cosign](https://github.com/sigstore/cosign) signature of `checksums.txt`, SPDX SBOMs and
a build provenance attestation:

```bash
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp 'https://github.com/1985epma/k8scli/\.github/workflows/release\.yml@refs/tags/.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt

gh attestation verify k8scli_${VERSION}_linux_${ARCH}.deb --repo 1985epma/k8scli
```

## Security

- `CI` workflow: build, `go vet`, tests (Linux, macOS, Windows), `golangci-lint`, ShellCheck, a GoReleaser snapshot build, the Docker image and the Windows MSI
- `SAST` workflow runs `govulncheck` and `gosec` on `main`, on pull requests and weekly
- `OWASP Top 10` workflow runs Semgrep rules for OWASP, Go, and secrets, plus dependency review on pull requests
- Third-party GitHub Actions are pinned by commit SHA and kept up to date by Dependabot
- See [SECURITY.md](SECURITY.md) to report a vulnerability

## Release

- Pushing a `v*` tag runs `CI` and `SAST` first; only if both pass does GoReleaser publish
- Assets: `tar.gz`/`zip` archives, standalone binaries, `.deb`/`.rpm`, a Windows MSI, `checksums.txt` (signed with cosign), SBOMs and a container image on GHCR
- Homebrew tap: [1985epma/homebrew-k8scli](https://github.com/1985epma/homebrew-k8scli)
- Official releases: [1985epma/k8scli releases](https://github.com/1985epma/k8scli/releases)

## Local development

```bash
# Show available automation targets
make help

# Build the local binary (version info is injected via ldflags)
make build

# Run the CLI locally
make run ARGS="help"
make run ARGS="contexts"

# Everything the CI checks: gofmt, go vet, golangci-lint, tests with -race
make ci

# Install into GOPATH/bin
make install

# Generate shell completions
make completions

# Generate man pages into ./man
make man

# Install the binary and zsh completion locally
make install-local

# Build snapshot release artifacts with GoReleaser
make package

# Build the container image from source
make docker
```

Cluster commands such as `pods`, `pods-all`, `top`, `events`, `logs`, `set`, `scale`,
`restart`, `can-i` and `cluster` require a valid kubeconfig and reach the cluster. Local
commands such as `help`, `contexts`, `use` and `version` work directly with the
kubeconfig file. `pick` is both: `pick context` reads the kubeconfig, while
`pick pod|deployment|namespace` queries the cluster. See [CONTRIBUTING.md](CONTRIBUTING.md)
for the contribution workflow and [docs/adr](docs/adr) for design decisions.

## Commands

Local commands:

- `help` - Show the built-in help screen
- `contexts` - List contexts from the kubeconfig file
- `use <context>` - Switch the current kubeconfig context
- `completion [bash|zsh|fish|powershell]` - Generate shell completion scripts
- `version` - Show the version, commit and build date

Cluster commands:

- `pods` - List pods in the selected namespace (`-l`, `--sort-by`, `-w`; `-o wide|json|yaml|name`)
- `pods-all` - List pods across all namespaces (`-l`, `-o ...`)
- `top` / `top nodes` - Show pod or node CPU/memory usage from the Metrics API (`-A`, `-o json|yaml`)
- `events` - List recent events in the namespace or across all namespaces (`-A`, `-o json|yaml`)
- `logs <pod> [container]` - Read pod logs (`-c`, `--since`, `--timestamps`)
- `set <deployment> <replicas>` - Quick scale to `0`, `2`, `4`, `6`, or `8` (same flags as `scale`)
- `scale <deployment> <replicas>` - Scale to any replica count, including `0` (`--dry-run`, `--yes`)
- `restart [<deployment> | pod <name>]` - Restart a deployment (rollout), a pod (recreate), many via `-l`/`--all`, or cluster-wide with `-A`; no target opens an interactive picker (`--dry-run`, `--yes`)
- `can-i <verb> <resource> [name]` - Check whether your credentials may perform an action (like `kubectl auth can-i`); prints `yes`/`no`, exits `0`/`1`, or lists all your permissions with `--list` (`-A`, `--subresource`, `-o json|yaml`)
- `cluster` - Show cluster version, nodes, and namespaces
- `pick <pod|deployment|namespace|context>` - Interactively pick a name (fuzzy with fzf, else a menu) and print it to stdout

## Shell completion

Generate completion output directly from the CLI:

```bash
# Preview bash completion
k8scli completion bash

# Preview zsh completion
k8scli completion zsh

# Preview fish completion
k8scli completion fish

# Preview PowerShell completion
k8scli completion powershell

# Install zsh completion manually
mkdir -p ~/.zsh/completion
k8scli completion zsh > ~/.zsh/completion/_k8scli
```

If you use the local installer script, it also installs the generated completion file.

Completion is also dynamic: it completes context names (`use`, `--context`),
namespace names (`-n/--namespace`), deployment names (`scale`, `set`, `restart`)
and pod/container names (`logs`) by querying the cluster, with a short timeout so
an unreachable cluster never hangs the shell. Fixed-value arguments and flags
also complete: `-o/--output`, `--sort-by`, and the verb and resource of `can-i`.

For an interactive pick when you don't remember a name, use `k8scli pick
<pod|deployment|namespace|context>`: it shows a fuzzy finder (fzf, if installed)
or a numbered menu, and prints the chosen name to stdout so it composes with
other commands — for example `kubectl logs "$(k8scli pick pod)"`.

## Packaging and local install

```bash
# Install binary + zsh completion under /usr/local
make install-local

# Use a custom prefix and shell
make install-local PREFIX="$HOME/.local" SHELL_NAME=zsh

# Create snapshot release artifacts under dist/
make package

# Test the Homebrew formula from the local workspace
./scripts/test-homebrew-tap.sh
```

## Usage

```bash
# Show built-in help
k8scli help

# Show the version
k8scli version

# List contexts
k8scli contexts

# Switch context
k8scli use docker-desktop

# Generate completion for zsh
k8scli completion zsh > ~/.zsh/completion/_k8scli

# List pods (uses the current context's namespace unless -n is given)
k8scli pods

# More columns, or machine-readable output
k8scli pods -o wide
k8scli pods -o json

# Filter by label, sort, and print only names (for xargs)
k8scli pods -l app=web
k8scli pods --sort-by restarts
k8scli pods -o name | xargs -n1 echo

# Watch pods change until Ctrl-C
k8scli pods -w

# Run against another context without switching the current one
k8scli pods --context staging

# List pods in all namespaces
k8scli pods-all

# Show pod or node CPU/memory usage (needs metrics-server in the cluster)
k8scli top
k8scli top nodes
k8scli top -A            # all namespaces
k8scli top -n kube-system -o json

# Recent events in the namespace (or across all namespaces)
k8scli events
k8scli events -A

# Restart a deployment (rollout), a single pod, or many at once
k8scli restart my-deploy
k8scli restart my-deploy --dry-run
k8scli restart pod my-deploy-abc123      # delete the pod; its controller recreates it
k8scli restart -l app=web                # all deployments matching a label
k8scli restart --all                     # every deployment in the namespace
k8scli restart --all -A --dry-run        # preview a cluster-wide restart
k8scli restart                           # pick one interactively

# Get logs
k8scli logs my-pod -f

# Pick a container, only the last 10 minutes, with timestamps
k8scli logs my-pod -c sidecar --since 10m --timestamps

# Get previous logs and last 50 lines
k8scli logs my-pod -p -l 50

# Quick scale (0, 2, 4, 6, or 8 pods)
k8scli set myapp 4

# Scale to custom number, previewing first
k8scli scale myapp 10 --dry-run
k8scli scale myapp 10

# Scale to zero so the deployment sits idle (works on Kubernetes 1.36+)
k8scli scale myapp 0

# Show cluster info
k8scli cluster

# Check your own permissions (SelfSubjectAccessReview), like `kubectl auth can-i`
k8scli can-i get pods                     # prints "yes"/"no", exits 0/1
k8scli can-i delete pod my-pod            # on a specific resource name
k8scli can-i get pods --subresource log   # a subresource (logs, exec, scale, ...)
k8scli can-i create deployments.apps -A   # cluster-wide, with an API group
k8scli can-i --list                       # every action you may take in the namespace
if k8scli can-i -q create deployments; then echo "allowed"; fi

# Interactively pick a resource name (fuzzy with fzf, else a numbered menu)
k8scli pick pod
kubectl describe pod "$(k8scli pick pod)"
k8scli use "$(k8scli pick context)"
```

Before scaling, `k8scli` prints the context and namespace it is about to change.
When the context name looks like production — a `prod`-prefixed, `prd` or `live`
word, matched on token boundaries so `reproduction` does not count — it asks for
confirmation unless `--yes` is given. Set `K8SCLI_PRODUCTION_PATTERNS` to extend
the match for names the heuristic misses (see Environment variables).

## Flags

Global flags (available on every command):

- `-n, --namespace` - Namespace (default: the current context's namespace, or `default`)
- `--context` - kubeconfig context to use for this command only, without running `use`
- `--kubeconfig` - Path to kubeconfig file (default: `$KUBECONFIG` or `~/.kube/config`)
- `--request-timeout` - Timeout for requests to the cluster (default: `30s`, `0` disables it)
- `-q, --quiet` - Suppress informational messages on stderr (banners, "no results" notices)
- `--verbose` - Print the resolved context, namespace and kubeconfig to stderr
- `--no-color` - Disable coloured output (also honoured via the `NO_COLOR` env var)

Per command:

- `-o, --output` - `table`, `wide`, `json`, `yaml` or `name` (on `pods`, `pods-all`, `contexts`; `json`/`yaml` on `top`, `events`, `cluster`)
- `-l, --selector` - Label selector on `pods` / `pods-all` and `restart` (e.g. `app=web,tier=frontend`)
- `--sort-by` - Sort `pods` rows by `name`, `age` (oldest first) or `restarts` (most first)
- `-w, --watch` - Stream pod changes on `pods` / `pods-all` until Ctrl-C; the stream is re-established automatically when the server ends the watch, so it keeps running
- `-A, --all-namespaces` - List across all namespaces on `top` / `top pods` and `events`; on `restart` (with `--all`/`-l`) restart cluster-wide; on `can-i` check cluster-wide
- `--all` - On `restart`, restart every deployment in the namespace
- `--list`, `--subresource` - On `can-i`, list every allowed action (`--list`) or check a subresource such as `log` or `scale` (`--subresource`)

A bulk `restart` prints how many deployments it will restart and asks for
confirmation on production-looking contexts; a cluster-wide `restart --all -A`
asks you to type the context name to confirm. `restart pod <name>` deletes the
pod so its controller recreates it, and warns (and asks) before deleting a pod
that has no controller, since that one would not come back.

### Environment variables

Precedence is flags > environment > defaults:

- `K8SCLI_NAMESPACE` - default namespace when `-n` is not given
- `K8SCLI_CONTEXT` - default context when `--context` is not given
- `K8SCLI_OUTPUT` - default output format when `-o` is not given
- `K8SCLI_PRODUCTION_PATTERNS` - comma-separated substrings that also mark a context as production (e.g. `corp-critical,blue-ring`), in addition to the built-in `prod`/`prd`/`live` heuristic
- `NO_COLOR` - any value disables coloured output

### Exit codes

- `0` - success
- `1` - a runtime error (the cluster, kubeconfig, etc.)
- `2` - a usage mistake (bad flag, wrong arguments, unknown context)

`can-i` also uses `1` for a denied check (it prints `no` and exits `1`, like
`kubectl auth can-i`), so `if k8scli can-i -q delete pods; then ...` works.

Coloured STATUS on `pods` is only emitted when stdout is a terminal, so piped
and redirected output stays plain.

### Logs flags

- `-f, --follow` - Stream logs continuously
- `-p, --previous` - Show logs from the previous container instance
- `-l, --lines` - Limit the number of log lines returned (negative shows everything)
- `-c, --container` - Container name (default: the first container)
- `--since` - Only logs newer than a relative duration such as `5s`, `2m` or `3h`
- `--timestamps` - Prefix each line with its timestamp

### Scale flags (`scale` and `set`)

- `--dry-run` - Show what would change without scaling
- `-y, --yes` - Skip the confirmation asked for production-looking contexts

## Kubernetes 1.36 support

`k8scli` runs against Kubernetes **1.36+** clusters. Almost everything new in 1.36 is
server-side (scheduling, DRA, admission, kubelet) and a client CLI cannot "enable" it,
so the table below lists those features only to make clear why they are *not* wired
into the CLI. The two commands that do make sense for a 1.36 cluster are already here.

> Version note: Kubernetes 1.36 (Apr 2026) details come from the upstream release blog
> and may shift. Confirm against your own cluster with `kubectl version`,
> `kubectl api-resources` and `kubectl api-versions`.

### Commands that work on a 1.36 cluster

| Command | Uses | Notes |
|---|---|---|
| `k8scli top` | `metrics.k8s.io/v1beta1` | Per-pod CPU/memory (sums containers, like `kubectl top pod`). Needs metrics-server in the cluster. |
| `k8scli scale <dep> 0` / `set <dep> 0` | `apps/v1` scale subresource | Scales a deployment to zero so it can sit idle. HPA scale-to-zero is alpha in 1.36 behind the `HPAScaleToZero` feature gate; this command just sets replicas, so it works regardless. |

### Kubernetes 1.36 features — not applicable to a client CLI (server/node-side)

| Feature | Stage in 1.36 | Why not in the CLI |
|---|---|---|
| User Namespaces | GA | Pod/node runtime behavior |
| Mutating Admission Policies | GA | API server admission |
| Fine-grained Kubelet API authorization | GA | Kubelet |
| SELinux volume labels | GA | Node / CSI |
| DRA: partitionable devices | Beta | Scheduler + device plugins |
| Device taints & tolerations | Beta | Scheduler |
| Workload-aware scheduling & preemption (PodGroup) | Alpha | Scheduler |
| Sharded list/watch streams | Alpha | Improves API scalability transparently through `client-go` — no CLI change needed |
