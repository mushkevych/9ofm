# Verification and evidence

The main README is the canonical entry point for running tests. Its headless runner builds the payload, boots a pinned 9front AMD64 image, submits suites over serial, and retains a transcript. Use the same runner locally or through the manually triggered GitHub Actions workflow. [Development checks](../../README.md#development-checks) · [Native runner](../../README.md#native-9front-tests) · [Hosted workflow](../../README.md#native-validation-in-github-actions)

| Change | Evidence to collect |
| --- | --- |
| Shared Go logic | Host tests and applicable race or static checks. |
| Plan 9-specific build paths | Plan 9 AMD64 vet and cross-build. A cross-build checks target compatibility. |
| Namespace, 9P, or mutation semantics | A relevant native regression with a disposable tree, mount or export. Assert path, identity, and content as appropriate after each failure. |
| Layout, routing, or input | Mock terminal tests for geometry, actions, and golden output. Native graphical checks for vt rendering, actual resize, focus, and terminal-specific input. |
| Search throughput or memory | Native benchmark with a fixed fixture, emulator and workload. [Reproduction](search-performance.md) |

## Run tests in an existing 9front guest

Cross-compile the native tests on the development host.

```sh
mkdir -p bin/plan9/amd64
GOOS=plan9 GOARCH=amd64 go test -c -o bin/plan9/amd64/ ./...
```

Copy the test binaries and `commander/view/testdata` into the same disposable
guest directory, preserving the case of the golden filenames. Run each binary
from that directory with `-test.timeout 90s`. Add `-test.v -test.run` for a
focused run. The headless runner handles the transfer and preserves a serial
transcript when a bootable guest is unavailable.

## Graphical terminal smoke test

1. Start `vt -xbr` in rio or Drawterm. Confirm `echo $COLS $LINES` reports the intended geometry. Use 120 × 48 as the reference, then try 80 × 36 and below the minimum. Leave `TCELL_COLS` and `TCELL_LINES` unset for live resizing.
2. Open a disposable file with F3 and F4. Check selection, visible action labels, literal search, dirty-buffer preservation, and focus on closing the page. Use the keyboard in native `vt`. Check click routing in a terminal that forwards mouse input or in the mock terminal suite.
3. Open a disposable mutation confirmation and cancel after resize. In the Context Viewer repeat with an attachment prompt, verify the context is preserved, and return focus to the original pane. Record the actual dimensions, color capabilities and input transport used.

## Record a run

Record the revision, host and guest architectures, 9front build, terminal or emulator, fixture, suites or filters, observed result, and transcript location when relevant. Record unavailable checks as unverified. Date historical observations in operational records and link durable changes to the owning component guide. [Operational records](../README.md#operational)
