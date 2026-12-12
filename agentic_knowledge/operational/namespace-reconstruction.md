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

## R5 · Read-only serving and lifecycle · December 12, 2026

On stock 9front amd64 build 11952 in QEMU, a helper replayed the accessible fixture in a private mount namespace and served the replayed bind subtree through stock `exportfs -R`. The existing 9P attachment helper read the expected markers, including the nested bind. The raw 9P client used a create-enabled mount, so the server itself rejected both opening an existing file for write and creating a file. The viewer rejected path traversal and a nested device path. These checks cover the controlled tree and the existing path policy. A synthetic file mounted under an ordinary name remains outside the demonstrated read policy.

A descriptor held by the target was visible in its proc descriptor listing and absent from the replay exporter and attachment helper. The strict replay still rejected the fixture that required the private unnamed channel. A mount with a nonresponding server exercised both the deadline and explicit cancellation. The cancellation began after the pipe received the first mount request. The helper was reaped and emitted no view. Closing the attached replay view reaped the attachment helper, removed its mount directory, and rejected further reads. The caller still saw its original local fixture.

The replayed bind subtree remained readable after the live target replaced its nested bind, after new opens of the original named service were denied, and after the target exited. Serving a read-only view therefore supplies no automatic invalidation when the target or its permissions change. The probe rejected a simulated process Qid mismatch and verified that the exited target could no longer be validated. Actual PID reuse and coherent observation of concurrent namespace mutation remain unverified.

The existing production attachment tests verified that a superseded live attachment preserved both active pane paths and cleaned up its candidate. The reconstruction experiment has no pane integration, so those UI checks apply to live attachment. The supported fixture required a known baseline, a cooperating target held stable during initial replay, accessible sources, and an explicitly scoped export subtree. R4's source-identity and unnamed-channel blockers still apply. F7 stays disabled. [Probe](../../commander/namespace_reconstruction_plan9_test.go) · [Attachment tests](../../commander/namespace_export_plan9_test.go)

The Plan 9 test binaries cross-built with Go 1.27.4. The focused native reconstruction test passed in 10.28 seconds. Native attachment, stalled-service, and content-policy tests passed in the same run, and host `go test ./commander` passed.

## R6 · Production decision · December 12, 2026

**Defer production namespace reconstruction and keep F7 disabled.** Continue to support topology inspection and explicit attachment to a cooperating read-only 9P export. Keep strict replay in the native research probe. A refused reconstruction leaves both panes on their active context, with any live export chosen explicitly by the operator. [Production criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)

| Stock target and namespace class | Decision | Evidence |
| --- | --- | --- |
| 9front amd64 11952, namespace requiring an unnamed fixture channel | Unsupported | R1 could not recover the channel. R3–R5 refused replay of the complete fixture. |
| 9front amd64 11952, stable cooperating fixture with accessible named services and a known baseline | Research only | R3–R5 demonstrated operation-level reporting, a matching sampled live view, read-only serving of a scoped subtree, and helper cleanup. The fixture supplied the baseline and stability needed for those checks. |
| 9front amd64 11952, arbitrary process namespace, including named services only | Defer | R4 replayed a replacement source successfully despite identical namespace text, listings and working directory. R5's established export continued serving the earlier bind view after target changes and exit. |
| 9front 12189 at the revision reviewed in R2 | Defer | Source review found no per-process registry or usable channel reference for the unnamed fixture mount. Native replay on that revision remains unverified. |
| Other stock Plan 9 and 9front builds | Unevaluated | Each target build needs its own capability and native fixture evidence. |

Reopen the decision when a stock target offers a way to obtain and validate every required mount channel, including unnamed channels, and establish the source identities and a coherent view for a defined namespace class. Rerun the native probe against that build and require a matching live view and explicit rejection of incomplete, ambiguous, or failed replay. The lifecycle review must establish how target exit, PID reuse, permission changes, and namespace mutation affect an active session, and which synthetic files are safe to read. Any production proposal must keep read-only isolation, bounded cleanup, and atomic two-pane switching, and label the view **Reconstructed (experimental)**. [Native probe](../../commander/namespace_reconstruction_plan9_test.go)
