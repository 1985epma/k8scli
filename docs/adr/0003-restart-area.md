# ADR 0003: One `restart` command for deployments, pods and bulk

- Status: accepted
- Date: 2026-12-02

## Context

`restart <deployment>` did a single rollout restart. "Restart it, quickly" is one
of the most frequent operational asks, and in practice it means several things:
restart one deployment, recreate one pod, restart everything matching a label, or
restart a whole namespace. Spreading these across new top-level commands (or
reaching for `kubectl delete pod` / `kubectl rollout restart -l ...`) is exactly
the friction k8scli exists to remove (ADR 0001).

The risk is that "restart everything" is destructive, and the blast radius ranges
from one pod to an entire cluster.

## Decision

Keep a single `restart` command and scale the safety to the blast radius:

| Form | Action |
|------|--------|
| `restart <deployment>` / `restart deployment <name>` | rollout restart (unchanged) |
| `restart pod <name>` | delete the pod so its controller recreates it |
| `restart -l <selector>` / `restart --all` | rollout restart many deployments |
| `restart --all -A` | cluster-wide |
| `restart` (no target) | interactive picker (reuses `pick`) |

Guardrails:

- `--dry-run` on every form; `--yes` skips confirmations.
- Bulk prints a count summary before acting and asks for confirmation on
  production-looking contexts (ADR 0005).
- Cluster-wide (`-A`) requires **typing the context name** — no cluster-wide
  restart on a single keystroke.
- `restart pod` warns and asks before deleting a pod with no controller, because
  that pod would not come back.
- `--all`/`-l` cannot be combined with a named target, and `-A` without
  `--all`/`-l` is a usage error — so cluster-wide is never implicit.

Backward compatibility: `restart <deployment>` and its flags are unchanged.

### What this is not

No node reboot or control-plane restart. Rebooting nodes is provider-specific and
dangerous, and managed control planes expose no such API; "restart the cluster"
here means restarting its **workloads**. This keeps `restart` on
`kubernetes.Interface` and testable with the fake clientset (ADR 0001).

## Consequences

- One memorable command covers the common restart tasks.
- Each destructive widening of scope has an explicit, proportional confirmation.
- Pod recreate is `delete pod` under the hood; this is deliberate and documented
  in help and the README.
