# Changelog

All notable changes are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/). GitHub release notes are generated
from Conventional Commits by GoReleaser.

## [Unreleased]

## [0.2.0] - 2026-12-02

### Added

- `can-i <verb> <resource> [name]`: check whether your credentials may perform an action via `SelfSubjectAccessReview`, like `kubectl auth can-i` — prints `yes`/`no` and exits `0`/`1` (`-q` silences the line but keeps the exit code). Supports a resource name, an API group (`deployments.apps`) and `--subresource` (`log`, `scale`, ...), `-A` for a cluster-wide check, `--list` to print every allowed action (`SelfSubjectRulesReview`), and `-o json|yaml`. Verb and resource complete in the shell
- `top` command: per-pod CPU/memory usage via the Metrics API (`metrics.k8s.io/v1beta1`), with `-o json|yaml`; works on Kubernetes 1.36+ clusters with metrics-server
- `top nodes`: node CPU/memory usage from the same Metrics API
- `events` command: recent events in the namespace, sorted by last-seen (`-o json|yaml`)
- `restart <deployment>`: rollout restart via the `restartedAt` annotation, like `kubectl rollout restart` (`--dry-run`, `--yes`, production confirmation)
- `pods` / `pods-all`: `-l/--selector` label filter, `--sort-by name|age|restarts`, and `-w/--watch` streaming
- `-o name` output on `pods`, `pods-all` and `contexts`; coloured STATUS on `pods` (TTY only, honours `NO_COLOR`/`--no-color`)
- `--context` to target a context for one command without `use`; `-q/--quiet` and `--verbose` global flags
- `K8SCLI_NAMESPACE`, `K8SCLI_CONTEXT`, `K8SCLI_OUTPUT` environment defaults (precedence flags > env > default)
- Dynamic shell completion for context names (`use`, `--context`), deployments (`scale`, `set`, `restart`) and pods/containers (`logs`)
- Exit code `2` for usage mistakes (bad flag, wrong arguments, unknown context); runtime errors stay `1`
- Man pages generated with `make man` and shipped in the `.deb`/`.rpm` packages
- `set` now accepts `0` (scale-to-zero), alongside the existing `2`, `4`, `6`, `8`
- README section mapping Kubernetes 1.36 features to what the CLI uses vs. what is server-side
- `version` command (and `--version`), with commit and build date injected at build time
- `restart pod <name>`: delete a pod so its controller recreates it, warning (and asking) before deleting a pod that has no controller
- `restart -l <selector>` / `restart --all`: roll out a restart of many deployments at once, with a count summary, `--dry-run` and a production confirmation
- `restart --all -A`: cluster-wide restart, guarded by typing the context name to confirm
- `restart` with no target: interactive picker to choose a deployment to restart
- `pick <pod|deployment|namespace|context>`: interactively select a name (fuzzy via fzf when installed, otherwise a numbered menu) and print it to stdout, so it composes with other commands (`kubectl logs "$(k8scli pick pod)"`)
- Shell completion for the `-n/--namespace` flag (namespace names from the cluster) and for the fixed-value flags `-o/--output` and `--sort-by`
- `-A/--all-namespaces` on `top` / `top pods` and `events`, with a `NAMESPACE` column
- `K8SCLI_PRODUCTION_PATTERNS` environment variable: comma-separated substrings that also flag a context as production for scale/restart confirmation
- `-o/--output table|wide|json|yaml` on `pods`, `pods-all`, `cluster` and `contexts`
- `pods`: RESTARTS and AGE columns, kubectl-style STATUS (`CrashLoopBackOff`, `Init:0/1`, ...), pagination
- `logs`: `-c/--container`, `--since`, `--timestamps`; warns when a pod has several containers
- `scale` / `set`: `--dry-run`, `--yes`, context banner and confirmation for production-looking contexts
- `--request-timeout` flag and Ctrl-C handling that cancels in-flight requests
- Container image on GHCR, standalone binaries for every OS/arch, Windows MSI attached to releases
- Cosign-signed `checksums.txt`, SPDX SBOMs and build provenance attestations
- CI workflow (build, vet, tests on Linux/macOS/Windows, golangci-lint, ShellCheck, Docker, MSI), Dependabot, CODEOWNERS, SECURITY.md, CONTRIBUTING.md

### Changed

- Code split into `cmd/` and `internal/` packages and decoupled from the concrete clientset, so commands are unit tested with a fake
- Default namespace is now the one configured in the current kubeconfig context (falls back to `default`)
- `scale` / `set` use the `scale` subresource instead of rewriting the whole Deployment, and `scale` rejects non-numeric or negative replica counts
- `contexts` output is sorted and shows cluster, user and namespace; `use` writes the kubeconfig through client-go's locking
- Table output no longer prints a banner line, so it is safe to pipe; `pods-all` puts NAMESPACE first
- `help` is now the standard cobra help, with usage examples per command
- Go module renamed from `k8s-cli` to `github.com/1985epma/k8scli`
- GitHub Actions pinned by SHA; SAST tools and Semgrep pinned to explicit versions; least-privilege permissions per job
- Release is gated on CI and SAST, fails early when the Homebrew token is missing, and no longer needs QEMU or the manual binary upload step
- `golang.org/x/net` and `golang.org/x/text` bumped to versions with security fixes
- `pods -w/--watch` now re-establishes the stream from the last seen `resourceVersion` when the API server ends the watch (its timeout, or a stale version), so long-running watches no longer stop silently
- Production detection for `scale`/`restart` matches on word-like tokens instead of a raw substring: `prod-main`, `production` and `eks/prod` still match while `reproduction` no longer does. A glued name such as `myprodcluster` (no separator) is no longer treated as production — set `K8SCLI_PRODUCTION_PATTERNS` to cover it
- `top` renders memory rounded to the nearest mebibyte, so sub-`Mi` usage shows `1Mi` instead of `0Mi`
- `events`, and the node/namespace lists behind `cluster`, now page through the API like `pods` does

### Fixed

- `logs <pod> <container>` ignored the container argument and always read the first container
- `contexts` listed contexts in random order
- `scripts/build-msi.ps1`: PowerShell line continuation and the output file name (`$Version_windows` was an undefined variable)
- The MSI now adds `k8scli` to the `PATH`

### Removed

- The stale in-repo Homebrew formula (hard-coded sha256 and version); the tap formula is generated by GoReleaser
