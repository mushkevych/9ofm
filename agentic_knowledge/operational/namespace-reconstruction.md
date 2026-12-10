# Namespace reconstruction research

**9ofm must work with stock Plan 9 and 9front kernels.** Namespace research, tests, and production features may rely only on kernel interfaces shipped by the target distribution. A custom kernel patch is outside the project scope, including as an optional feature or test prerequisite. An interface that later ships upstream can be evaluated on the stock build that provides it.

The research question is whether an isolated helper can reproduce a permitted process's filesystem view using those interfaces and detect when it lacks enough information to do so. Today the viewer supports inspecting recorded topology and explicitly attaching a cooperating read-only 9P export. F7 remains disabled. The native results below apply to the specified 9front builds. A claim about another Plan 9 or 9front build requires its own evidence. [Context Viewer and reconstruction criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)

The probe compares a cooperating process's live view with native replay in separate helpers. On a native 9front development system, run `go test -v -run '^TestNamespaceReconstruction$' ./commander`. With the repository's headless runner, choose `--suite commander --run '^TestNamespaceReconstruction$'`. [Probe](../../commander/namespace_reconstruction_plan9_test.go) · [Native runner](../../README.md#native-9front-tests)

## R1 · Runtime capability detection · December 10, 2026

The focused probe ran as `glenda` on the checksum-verified 9front amd64 release 11952 in QEMU. The guest reported boot fingerprint `0368af54765999c0feb827d1038ac2c575379162`. The two read-only fixture exports served different directories. The cooperating process read `named-only` and `private-only` at their respective mounts and confirmed that each mount lacked the other file.

| Fixture observation | Native result |
| --- | --- |
| Named service, mode `0600` | The probe opened the posted service. Isolated replay read `named export` at the expected mount. |
| Unnamed mount on the live target | The recorded source was `'#\|/data'`. Opening the target's `/proc/<pid>/srv` directory returned `file does not exist`. The private operation alone and the full snapshot each reached the three-second replay deadline. The target's process identity still matched after both attempts. |
| Named service, mode `0000`, target alive | Opening the same service returned `permission denied`. With the bind source also renamed, `newns` returned success and the helper read `local` at the failed bind. |
| Cooperating target exited and was reaped | Both the process directory and its namespace file disappeared. `newns` still returned success when given that namespace path. |

F7 remains disabled for this build because replay could recover only the named fixture mount and could expose a local file after a failed bind. The probe verified the caller's original fixture view after the replay attempts. The Plan 9 test binaries cross-built with Go 1.27.4, the focused native test passed, and the host commander tests passed.

## R2 · Mount-channel proposal · December 10, 2026

The active upstream `front` branch pointed to `4caf6c1b3ee42ddd71db33bc5cedf4ec3f6b4bfb` (build 12189, December 9). The stock `pc64` configuration includes the proc, mount, and service devices. At that revision the proc driver has no per-process `srv` entry. Its `readns1` function walks the mounts in order and prints the posted service name when available, falling back to the channel's recorded path. The `fd` entry also returns descriptive text. Neither proc entry supplies an open mount channel. The driver locks the namespace while formatting one record at a time, so a sequence of records carries no guarantee that the namespace stayed fixed throughout the read. [Upstream revision](https://git.9front.org/plan9front/9front/4caf6c1b3ee42ddd71db33bc5cedf4ec3f6b4bfb/commit.html)

The December 2025 proposal was an uncommitted diff against `4341e26ac5d5cb86af2e1d88dd85365e7feb3a59`. It proposed a process-owned channel entry for each mount and rewrote **both named and unnamed** mount records to refer to those entries. That changes the permission question. R1 verified that opening the original named service was denied after its mode changed. That test says nothing about who could open a second entry for an already-mounted channel under the proposed interface. The discussion raised private ramdisks and factotum as examples of services whose accessibility matters. [Archived diff and permission discussion](https://www.mail-archive.com/9fans%409fans.net/msg44615.html)

**Decision.** Close the patch investigation. The reviewed stock driver supplies no channel entry for the unnamed fixture mount. On this build a request that needs that channel must fail explicitly. The independent question for R3 is whether a helper can reliably report replay outcomes for operations whose sources it can access.

**Verification.** The native fixture was rerun on the stock 11952 amd64 guest described in R1 and passed in 6.45 seconds. It reproduced named mount access, union precedence and lower-layer visibility, the unnamed-mount timeout, and the named-service permission denial. Build 12189 was inspected in source only. These commands reproduce the source comparison in an upstream checkout.

```sh
git ls-remote git://git.9front.org/plan9front/9front HEAD refs/heads/front
rev=4caf6c1b3ee42ddd71db33bc5cedf4ec3f6b4bfb
git show "$rev:sys/src/9/pc64/pc64"
git show "$rev:sys/man/3/proc"
git diff 4341e26ac5d5cb86af2e1d88dd85365e7feb3a59 "$rev" -- sys/src/9/port/devproc.c
git show "$rev:sys/src/9/port/devproc.c"
```

## Remaining research

Work one increment at a time. Record the stock target, fixture assumptions, checks run, and result in this log. Review the diff and make one focused commit per completed increment. If an increment is blocked, record the failing case and its effect on the integration decision.

### R3 · Can the helper detect every failed operation?

Start with the cooperating fixture held stable, a known starting namespace, ordinary binds, ordered unions, accessible named services, and a working directory. Parse the records as data. In a helper with a private namespace, try the stock native bind, mount, and directory-change operations in recorded order and capture each result. Bound the attempt and reap the helper on cancellation or timeout.

Run the stale-bind and denied-service cases separately so an early failure in one cannot hide the other. Include a missing working directory, an unknown record, and the fixture's unnamed mount. Each failure must identify the operation or missing capability and discard the entire attempt before a pane can see local content. Stop the replay work if a failure can pass silently. Success on the accessible subset qualifies it for differential testing only.

### R4 · Does successful replay reach the same files?

Compare the helper with the cooperating process from the same known baseline. Check directory entries, marker contents, and the working directory across nested binds, quoted paths, union precedence, lower layers, and named mounts. Include a source replaced at the same path and a local file beneath a failed mount or bind. Both can produce a plausible listing. A matching pathname or a successful system call alone cannot establish identity.

On a stock build with no usable unnamed channel, require explicit refusal of the entire fixture that needs it. Positive coverage for that mount requires reading its distinct marker through a permitted stock interface. Test namespace changes separately from the stable fixture and record which changes the helper can detect. If the source view cannot be established for a proposed class of namespace, exclude that class.

### R5 · Can a validated view be served read-only for its lifetime?

For any class that passes R4, exercise target exit, PID reuse, permission changes, namespace changes during replay, and stalled helpers. Check inherited descriptors, private mounts, cancellation, and cleanup on each exit path. Verify that helper reads stay within the read-only policy, including synthetic and device files, and that failures preserve 9ofm's namespace and both active pane paths. Record the assumptions needed to keep the view consistent and how the helper enforces them.

### R6 · Production decision

Record a decision for each stock target and namespace class. Propose a separate production increment only after the integration criteria are met, including successful named and unnamed mount comparisons, zero silent failures, and a defensible consistency check. Any proposed session must load both panes before switching, carry the label **Reconstructed (experimental)**, and preserve the active context on failure. A failed gate closes the increment with F7 disabled. Inspection and explicit live attachment remain available. [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)
