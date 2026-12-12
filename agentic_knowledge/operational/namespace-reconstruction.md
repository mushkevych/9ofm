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

## R3 · Operation-level replay · December 12, 2026

On stock 9front amd64 build 11952 in QEMU, a test helper started from the caller's known baseline with its own mount namespace and note group. It parsed fixture records as data, reported each line before attempting it, and checked the return from each native bind, service open, mount, and directory change. It produced a view only after the entire input succeeded. The five accessible records restored the bind, union precedence and lower-layer marker, named mount, and working directory.

Separate attempts failed explicitly for the renamed bind source, a denied service open, a missing mount target, a missing working directory, an unknown record, and the unnamed `'#|/data'` mount. A named service backed by a pipe with no responding server stalled in mount. The runner killed and reaped the helper at the three-second deadline, and the last attempted line identified the stalled operation. No failed attempt emitted a view. The caller's fixture view survived the replay attempts.

Direct calls gave reliable operation outcomes for this fixture. The helper opens only direct named `/srv` entries for mounts and supplies no authentication descriptor. Access to unnamed channels, equivalence under source replacement or namespace changes, and operator-driven cancellation remain unverified. The positive result qualifies the accessible fixture for R4. F7 remains disabled. [Probe](../../commander/namespace_reconstruction_plan9_test.go) · [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)

The Plan 9 test binaries cross-built with Go 1.27.4. The focused native test passed in 9.86 seconds using the runner above, and host `go test ./commander` passed.

## R4 · Comparison against the live view · December 12, 2026

The cooperating process and isolated replay helper started from the same known baseline on stock 9front amd64 build 11952 in QEMU. For the stable accessible subset, their directory listings, marker contents, and working directory matched. The nested bind used a source with spaces and an apostrophe and a target beneath the first bind. The union listing included both `marker` entries and the lower-layer `lower` entry. Reading `marker` selected the front layer. The named mount hid the local `local-only` file.

Strict replay rejected the complete fixture at the unnamed mount and emitted no view. The live target could still read its distinct unnamed marker. In the stale-bind and denied-service cases, strict replay also emitted no view. The legacy `newns` run reported success and exposed the local bind marker and the local mount-target listing.

Two changes exercised different limits of the recorded description.

- **Source replacement at the recorded path.** After the original source was renamed and a replacement installed at that path, a fresh `/proc/<pid>/ns` read was byte-for-byte identical. Strict replay succeeded and produced the same listings and working directory. Its bind marker read `replacement` while the live process still read `bound`. Detecting the difference required observing the cooperating process's filesystem view.
- **Explicit topology change in the target.** Replacing the nested bind changed fresh namespace text and the target read `front`. Replaying the earlier text still succeeded and read `nested original`. A fresh description can reveal this change, but the probe did not establish that concurrent reads provide a coherent snapshot.

The stable result applies to the controlled accessible fixture. Exclude namespaces whose source identity and stability cannot be established. Successful replay, matching names and working directories, and matching namespace text are insufficient evidence for that class. The missing unnamed channel remains a separate blocker on this build. F7 stays disabled. [Probe](../../commander/namespace_reconstruction_plan9_test.go) · [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)

The Plan 9 binaries cross-built with Go 1.27.4. The focused native test passed in 10.10 seconds, and host `go test ./commander` passed.

## Remaining research

Work one increment at a time. Record the stock target, fixture assumptions, checks run, and result in this log. Review the diff and make one focused commit per completed increment. If an increment is blocked, record the failing case and its effect on the integration decision.

### R5 · Can a validated view be served read-only for its lifetime?

For any class that passes R4, exercise target exit, PID reuse, permission changes, namespace changes during replay, and stalled helpers. Check inherited descriptors, private mounts, cancellation, and cleanup on each exit path. Verify that helper reads stay within the read-only policy, including synthetic and device files, and that failures preserve 9ofm's namespace and both active pane paths. Record the assumptions needed to keep the view consistent and how the helper enforces them.

### R6 · Production decision

Record a decision for each stock target and namespace class. Propose a separate production increment only after the integration criteria are met, including successful named and unnamed mount comparisons, zero silent failures, and a defensible consistency check. Any proposed session must load both panes before switching, carry the label **Reconstructed (experimental)**, and preserve the active context on failure. A failed gate closes the increment with F7 disabled. Inspection and explicit live attachment remain available. [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)
