# ADR 0002: Resilient pod watch

- Status: accepted
- Date: 2026-12-02

## Context

`pods -w/--watch` streams pod changes until Ctrl-C. The first implementation
established a single watch and returned when the channel closed. The Kubernetes
API server ends a watch after its own timeout (and can end it early when the
`resourceVersion` becomes stale), so a long-running `watch` would stop silently
after a few minutes with no error and no indication to the user.

## Decision

The watch loop re-establishes itself when the server closes the stream, resuming
from the last seen `resourceVersion`:

- Events are read in `streamPodEvents`, which returns the latest `resourceVersion`
  when the channel closes, or an empty one on a `watch.Error` (e.g. an expired
  version) so the next watch starts fresh.
- The outer loop in `watchPods` re-watches from that version until the context is
  cancelled (Ctrl-C), with a small backoff (`watchRetryBackoff`) so a server that
  keeps closing the stream does not turn into a busy loop.

This mirrors how `client-go`'s informers keep a watch alive, without pulling in
the full informer machinery for a one-shot CLI stream.

## Consequences

- Long `watch` sessions survive the server's watch timeout.
- The reconnect path is a seam: `watchRetryBackoff` is a package var so tests can
  shorten it, and the watch reactor is driven with fake watchers (see
  `cmd/watch_test.go`).
- A full relist on `watch.Error` means a brief gap is possible across reconnects;
  this is acceptable for a human-facing stream and matches `kubectl get -w`.
