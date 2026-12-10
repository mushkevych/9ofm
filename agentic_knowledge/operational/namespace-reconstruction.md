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

R2 starts with a source review of a specific upstream revision for the proposed mount-channel interface or a supported successor. R1 covers the stock release and this cooperating fixture. It leaves current upstream status and behavior on modified kernels open. [Historical 9fans proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html) · [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)
