# Viewer and editor validation

Validation on December 6, 2026 used Go 1.27.4 on macOS ARM64 and an isolated
QEMU copy of the UTM 9front AMD64 guest disk. The original UTM port accepted
TCP connections, but the guest did not answer Drawterm on that port during
the check. The isolated guest booted into rio and accepted an authenticated
text-mode Drawterm session. The graphical smoke test ran inside native rio
with `vt -xbr`.

## December 6 automated results

- macOS ARM64 build, race-enabled tests, and Plan 9 AMD64 cross-build passed.
- The commander, model, and view test binaries ran on 9front AMD64. The
  view suite uses the golden files under `commander/view/testdata` in its
  working directory. The native terminal tests cover cursor-shape
  filtering and live versus fixed dimensions.
- The native model tests at this revision covered Plan 9 save refusal and read-only 9P
  exports. The macOS tests exercise successful replacement, external
  conflicts, and write failure cleanup.

## Native terminal behavior

- F3 and F4 opened local files and files on a mounted 9P export in
  `vt -xbr`. Cursor movement, literal search, match navigation, go-to-line,
  and Escape worked. Repeated opens and discards restored the selected
  commander row. Confirming the commander's F10 dialog exited the process.
- Syntax coloring and line numbers display in native `vt`. Clipboard
  paste through `Ctrl+V` inserted single-width Unicode text and marked the
  editor dirty. CJK glyphs displayed, with a column-width mismatch that
  caused following punctuation to disappear in the test fixture.
- The compatibility code uses the dimensions exported by `vt` and
  suppresses cursor-shape sequences that `vt` otherwise prints as stray
  characters. The footer remained visible when the rio window shrank and
  when it grew again.
- Native `vt` handles mouse input locally. The viewer and editor
  keyboard shortcuts remain available. Terminal-protocol mouse clicks are
  covered by simulated input. Bracketed paste is unsupported.
- On the December 6 build, Plan 9 save requests failed with the application’s safe-replacement error.
  The editor keeps the modified buffer available and offers Discard and
  Cancel on exit. This held on the local disk and mounted 9P export. An
  external append to the local file survived the refused save. The editor
  rejected a mode-0444 file, and the viewer rejected a file named `ctl`.

## Near-limit performance

`BenchmarkViewerNearLimit` uses a 4,194,300-byte Go file and an 80×24 mock
terminal. Open and draw includes the bounded local file read, syntax
initialization, and the first render. The search case scans for an absent
literal in an already loaded buffer. Each reported range covers three
runs of three iterations.

| Runtime | Open and draw | Search for absent text | Allocations per open and draw |
| --- | ---: | ---: | ---: |
| Apple M4 Pro, macOS ARM64 | 59.2–59.7 ms | 2.1–2.6 ms | 26.5–26.6 MiB |
| 9front AMD64, two QEMU TCG CPUs | 1.28–1.29 s | 41.0–41.9 ms | 26.5–26.6 MiB |

The allocation figures are cumulative bytes allocated per operation. The
search case allocated about 2.1 KiB per operation on both runtimes.

## Recoverable 9front save follow-up

On December 8, 2026, the Plan 9 AMD64 cross-build and the fileops, model,
commander, controller, publisher, and registry suites passed on 9front
in QEMU. Native tests covered repeated saves, mode and ownership
preservation, conflicts before and during staging, short writes, journal
failure and retry, bound-file refusal, and rollback after a failed sibling
publication. The simulated Editor tests exercised F2, Ctrl+S, footer
click, and save on exit. The macOS race-enabled suite also passed.
