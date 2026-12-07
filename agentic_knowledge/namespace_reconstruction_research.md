# Namespace reconstruction research

This is a separate experimental workstream for 9ofm. The production plan is [namespace_explorer.md](namespace_explorer.md). Do not treat completion of a research probe as evidence that arbitrary process namespaces can be faithfully reconstructed. Apply the production plan's Rules section to all research increments, including one focused commit after every completed increment.

## Scope and baseline

Goal: determine whether a permitted process namespace can be entered or faithfully replayed with native Plan 9/9front facilities, without modifying 9ofm's own namespace or silently exposing unrelated files. Prefer a native mechanism over user-space filesystem resolution. Live read-only 9P attachment and namespace topology inspection remain the supported alternatives. No kernel patch is a mandatory production dependency.

## Reconstruction probe

The [native probe](../commander/namespace_reconstruction_plan9_test.go) compares a cooperating process's live view with native replay in isolated helpers. It ran on 9front amd64 build 11952 in QEMU. Run it on another 9front installation with `go test -v -run '^TestNamespaceReconstruction$' ./commander`, or cross-compile the commander test binary and run it in the guest with the same test filter.

- Replay of the fixture's accessible operations with `auth/newns -a` restored a bind, union precedence and entries from the lower layer, the working directory, and the named service. The caller's namespace stayed intact.
- The unnamed mount appeared in the snapshot as `'#|/data'`. There was no per-process mount-channel registry, and both isolated replay of that mount and replay of the full snapshot hit the probe's three-second deadline.
- After renaming the bind source and removing access to the named service, `newns` still exited successfully. Debug output showed both failures, and the supposedly reconstructed tree exposed the local entry at the failed bind. The command also exited successfully after the target process and its namespace file had disappeared.

Defer a **Browse reconstructed namespace** action until the target build exposes the required channels and replay can report failures reliably. Continue to offer the published export for live views, including Drawterm mounts. The probe has no runtime integration and does not run `newns` against a user-selected process.

## Research increments

### R1 — Runtime capability detection

Inspect the actual running 9front build and available process interfaces; test whether permitted mount channels can be opened and distinguish unsupported from denied or exited. Use the existing fixture to establish a baseline. Never infer access from build number alone or from a readable namespace description. Record results and versions.

### R2 — Evaluate mount-channel proposal

Review the [9fans mount-channel proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html) and verify whether the current upstream checkout includes it. If appropriate, evaluate the proposed interface in an isolated VM. Test unnamed and named mounts, union order and process permissions. Record exact revision, configuration and security limitations. Do not require an unreviewed patch for normal 9ofm use.

### R3 — Strict operation-level replay

Investigate a native replay mechanism that can reliably report each bind, mount and CWD operation's outcome, including timeouts and inaccessible channels. `newns` exit status alone is insufficient. Treat unknown operations and incomplete or ambiguous replay as failure. Start from a controlled baseline, isolate helpers, impose deadlines and ensure cancellation/cleanup. Avoid shell execution of untrusted namespace text. If strict validation cannot be achieved, stop the integration effort and document the blocker.

### R4 — Differential testing

Compare the reconstructed filesystem against a cooperating process's live view via a trusted fixture. Cover nested binds, union ordering/precedence, lower-layer entries, named/unnamed mounts, quoted paths, CWD, stale sources, inaccessible services and misleading local entries. Compare expected directory entries and known marker contents; test mutation/churn separately. Passing fixture tests does not establish equivalence for every arbitrary live namespace.

### R5 — Security and lifecycle review

Check permission boundaries, private mount channels, process exit/PID reuse, namespace changes during replay, helper stalls, inherited descriptors and cleanup. Keep UI and original namespace intact. Review synthetic/device file read hazards and enforce read-only sessions. Do not circumvent OS access checks or claim completeness where a coherent snapshot cannot be established.

### R6 — Integration decision

Document results and limitations, choose native entry, strict replay, or continued deferral. Prefer live attachment when available. Only propose a production increment enabling F7 after the gate below is met; no automatic fallback to reconstructed or local filesystem content.

## Production integration gate

- Runtime capabilities verified for the selected target and required mount channels; appropriate permissions granted.
- Zero silently failed operations across the replay regression suite. All unsupported, ambiguous, inaccessible, or incomplete operations cause explicit failure.
- Successful differential tests against controlled live views, including union precedence and unnamed mounts; failure fixtures cannot expose a misleading local tree as a successful reconstruction.
- A credible completeness and consistency strategy for each supported class of namespace; if the target cannot be validated, refuse the reconstruction instead of asserting fidelity.
- Isolated read-only session, bounded operations, resource cleanup, and atomic two-pane switch; original namespace remains intact on all failures.
- Security review and native test evidence recorded; user-visible context clearly labeled **Reconstructed (experimental)** and distinguished from live attachment.

If any gate fails, F7 remains disabled or reports the unsupported capability without creating a session. Revisit when upstream capabilities change. Do not remove or weaken these requirements to make a demonstration succeed.
