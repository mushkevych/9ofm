# 9front namespace reconstruction probe

The native probe ran on 9front AMD64 build 11952 in QEMU. It compared a cooperating process's live view with native replay in isolated helpers. [Test](../../commander/namespace_reconstruction_plan9_test.go)

- Replay of accessible operations using `auth/newns -a` restored the bind, union precedence and lower-layer entries, the working directory, and a named service. The caller's namespace stayed intact.
- An unnamed mount appeared as `'#|/data'`. The tested build provided no per-process mount-channel registry. Replay of the unnamed mount and of the full snapshot each reached the three-second probe deadline.
- After the bind source was renamed and the named service became unavailable, `newns` exited successfully despite reporting both failures in debug output. The replayed path exposed a local entry left visible by the failed bind. `newns` also exited successfully after the target process and its namespace file disappeared.

On a native 9front development system, run `go test -v -run '^TestNamespaceReconstruction$' ./commander`. With the repository's headless runner, choose `--suite commander --run '^TestNamespaceReconstruction$'`. [Native runner](../../README.md#native-9front-tests)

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

**Decision.** Defer a patched-kernel trial. The proposal would require a kernel change to give 9ofm access to those channels, and its diff leaves the silent bind failure observed in R1 unresolved. If upstream adopts a channel interface, test authorization through the channel entry itself, including concurrent same-user processes with separate private mounts. Strict replay of accessible operations can be investigated independently on stock 9front. [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)

**Verification.** In the upstream checkout, the following commands reproduce the source comparison. The native fixture was rerun on the stock 11952 amd64 guest described in R1 and passed in 6.45 seconds. It reproduced named mount access, union precedence and lower-layer visibility, the unnamed-mount timeout, and the named-service permission denial. Build 12189 was inspected in source only. Patched-kernel permission and replay behavior remain unmeasured.

```sh
git ls-remote git://git.9front.org/plan9front/9front HEAD refs/heads/front
rev=4caf6c1b3ee42ddd71db33bc5cedf4ec3f6b4bfb
git show "$rev:sys/src/9/pc64/pc64"
git show "$rev:sys/man/3/proc"
git diff 4341e26ac5d5cb86af2e1d88dd85365e7feb3a59 "$rev" -- sys/src/9/port/devproc.c
git show "$rev:sys/src/9/port/devproc.c"
```
