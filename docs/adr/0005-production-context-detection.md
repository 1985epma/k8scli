# ADR 0005: Token-based production-context detection

- Status: accepted
- Date: 2026-12-02

## Context

Mutating commands (`scale`, `set`, `restart`) ask for confirmation when the target
context "looks like production". The first heuristic was a raw substring match for
`prod`. That both over- and under-matched: `reproduction` triggered the prompt,
while `prd` and `live` did not.

## Decision

Detect production by **word-like tokens**, not substrings:

- Split the context name on non-alphanumeric characters (so `:`, `/`, `-`, `.`
  delimit tokens, matching ARN- and path-style context names).
- A token marks production when it starts with `prod` (covers `prod`, `prod-main`,
  `production`, `prodcluster`) or equals `prd` or `live`.
- `reproduction` no longer matches, because its token does not start with `prod`.
- `K8SCLI_PRODUCTION_PATTERNS` (comma-separated substrings) lets sites extend the
  match for names the heuristic cannot infer.

## Consequences

- Fewer false positives and a couple of previously-missed true positives.
- A glued name with no separator (e.g. `myprodcluster`) is no longer auto-detected;
  `K8SCLI_PRODUCTION_PATTERNS` is the documented escape hatch, and this trade-off
  is called out in the CHANGELOG.
- The heuristic stays local and dependency-free; it is a safety prompt, not an
  authorization boundary.
