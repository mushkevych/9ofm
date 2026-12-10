# 9front namespace reconstruction probe

The native probe ran on 9front AMD64 build 11952 in QEMU. It compared a cooperating process's live view with native replay in isolated helpers. [Test](../../commander/namespace_reconstruction_plan9_test.go)

- Replay of accessible operations using `auth/newns -a` restored the bind, union precedence and lower-layer entries, the working directory, and a named service. The caller's namespace stayed intact.
- An unnamed mount appeared as `'#|/data'`. The tested build provided no per-process mount-channel registry. Replay of the unnamed mount and of the full snapshot each reached the three-second probe deadline.
- After the bind source was renamed and the named service became unavailable, `newns` exited successfully despite reporting both failures in debug output. The replayed path exposed a local entry left visible by the failed bind. `newns` also exited successfully after the target process and its namespace file disappeared.

On a native 9front development system, run `go test -v -run '^TestNamespaceReconstruction$' ./commander`. With the repository's headless runner, choose `--suite commander --run '^TestNamespaceReconstruction$'`. [Native runner](../../README.md#native-9front-tests)

The mount-channel interface was a one-off proposal that saw no further development. The remaining capability question is whether the running 9front build provides a supported way to access the required channels, including unnamed mounts. [Historical 9fans proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html) · [Production integration criteria](../components/namespaces/process-namespaces-and-exports.md#reconstruction-criteria)
