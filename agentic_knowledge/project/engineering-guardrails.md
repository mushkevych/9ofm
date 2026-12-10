# Engineering guardrails

## Plan 9 and 9front first

Design around native namespace, bind, union, QID, and terminal behavior. Equal parent identities can conceal different union layers. A recorded namespace description can be stale or incomplete, and a service endpoint does not attest a PID's filesystem. Preserve useful behavior on other hosts and fail safely when a native capability is unavailable.

## Data and context safety

- Keep the active context explicit from listing through confirmation and execution. Revalidate identity at mutation boundaries and keep ordinary operations exclusive at the destination.
- Verify staged data and metadata before publication and recheck the source before removal. Retain artifacts that may be needed for recovery, and verify ownership before cleanup.
- Treat namespace descriptions and service registrations as data. Isolate attachment helpers, bound replies, and clean up on cancel, context change and exit. Require a verified two-pane load before switching context.
- Keep cancellation and error reporting accurate. A published copy with an incomplete source removal is a recoverable partial result. A native call that is still blocked can keep cancellation pending.

## Implement and verify

Reuse the existing Go package boundaries, session abstraction, operation primitives, modal routing, and fixtures. Keep changes scoped and explain platform-specific invariants in code where they matter. Choose verification that exercises the actual failure mode with safe fixtures. Record cross-builds, host tests, native guest tests and graphical checks separately. [Verification and evidence](validation.md)
