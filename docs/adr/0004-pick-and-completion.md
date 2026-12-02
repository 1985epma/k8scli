# ADR 0004: Interactive `pick` and richer shell completion

- Status: accepted
- Date: 2026-12-02

## Context

Selecting a resource by name is a constant papercut: you half-remember a pod name,
list pods, copy it, paste it. Dynamic shell completion already covered contexts,
deployments and pods/containers, but not namespaces or fixed-value flags, and
completion only helps while typing a command — not when you want to browse and
pick.

## Decision

Two complementary additions:

1. **`pick <pod|deployment|namespace|context>`** — lists the resource, lets you
   choose one interactively, and prints the name to stdout so it composes:
   `kubectl logs "$(k8scli pick pod)"`. It uses `fzf` when installed (fuzzy),
   otherwise a built-in numbered menu, so it has **no new dependency** and still
   works everywhere. A single candidate is returned without prompting.
2. **More completion** — namespace names for `-n/--namespace`, and the
   fixed-value flags `-o/--output` and `--sort-by`.

`pick`'s selection is a seam (`lookFzf` is a package var) so tests force the menu
and never launch `fzf`; candidates are sorted for stable, scriptable output.

## Consequences

- Faster selection without a heavyweight TUI dependency, staying true to the lean
  design in ADR 0001.
- `pick` only prints a name — it never executes anything — so it is safe to
  compose and easy to test.
- The `pick` selection helpers are reused by `restart`'s interactive mode
  (ADR 0003), avoiding a second picker implementation.
