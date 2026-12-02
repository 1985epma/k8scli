# ADR 0006: Permission checks via SelfSubjectAccessReview

- Status: accepted
- Date: 2026-12-02

## Context

Before a mutating command (`scale`, `restart`, ...) fails halfway, or when
exploring an unfamiliar cluster, users want to know whether their credentials
are even allowed to perform an action. `kubectl auth can-i` answers this through
the `authorization.k8s.io` self-review APIs, which ask the API server to
evaluate the **caller's own** RBAC without needing any extra privilege.

We want the same capability in k8scli, matching the mental model and the
exit-code contract users already expect from kubectl.

## Decision

Add a `can-i <verb> <resource> [name]` command:

- A single check creates a `SelfSubjectAccessReview`. The resource argument
  accepts the kubectl-style forms `pods`, `pods/log`, `deployments.apps` and
  `deployments.apps/scale`; `--subresource` is an explicit alternative to the
  `/sub` suffix. `-A` sends an empty namespace, which asks about the resource
  across all namespaces (and is also what cluster-scoped resources expect).
- Output mirrors kubectl: `yes`/`no` on stdout, exit `0` when allowed and `1`
  when denied, so it composes in shell conditionals. `-q` suppresses the line
  but keeps the exit code. The denied path returns a new internal
  `silentError{code: 1}` so `main` sets the code **without** printing an
  `Error:` line — the answer is already on stdout. `-o json|yaml` emits the
  structured decision (`allowed`, `reason`, `evaluationError`) and, for a
  structured result, does not use the deny exit code.
- `--list` creates a `SelfSubjectRulesReview` for the namespace and prints a
  kubectl-style table (`RESOURCES`, `NON-RESOURCE URLS`, `RESOURCE NAMES`,
  `VERBS`), or the raw rules as JSON/YAML. It is per-namespace, so it rejects
  `-A`.

## Consequences

- The check uses only the self-review APIs, so it works with any credentials
  and never needs elevated access.
- `silentError` is a small, reusable exit-code seam; `can-i` is its first user,
  but any command that fully reports its own outcome can return it.
- The reason the server gives for a denial is surfaced on stderr (through
  `info`, so `-q` hides it), which helps explain unexpected `no` answers.
- This is an advisory check against the cluster's view at that moment; it is not
  a guarantee the follow-up call will succeed if RBAC changes in between.
