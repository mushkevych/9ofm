# File operation safety log

## Increment 1 — Guard file-operation selection

Pane focus updates both the active viewer pane and the source and destination for file commands. Rename, Copy, Move, and Remove use one entry check and reject the parent navigation row and empty selections. Mkdir uses the active pane directory. Confirmations keep their captured pane and source even if focus or selection moves. Before applying the operation, they check the filesystem revision and writability of both panes and compare the source’s native file identity with its identity when the prompt opened.

- macOS ARM64 `go test ./...` and `go vet ./...` passed. The Plan 9 AMD64 application and test binaries cross-built.
- The full commander suite passed on 9front AMD64 in QEMU, along with the publisher, registry, and native read-only export probe. The new tests cover right-pane clicks, Tab and restored focus, rejected navigation and empty selections, removed and replaced sources, changed filesystem contexts, and applying Mkdir and Remove to their captured targets.
- Same-name rename, destination collisions, and cross-directory move behavior remain in increment 2.

## Increment 2 — Make Rename, Move, and Copy safe

Confirming an unchanged rename is a no-op. Rename and Move use name-only `wstat` on Plan 9, `RENAME_NOREPLACE` on Linux, and `RENAME_EXCL` on macOS. Existing destinations are refused. On Plan 9, cross-directory moves report that the operation is unsupported and leave the source in place. Copy and Move resolve an edited relative destination against the captured destination pane. Rename resolves it against the source directory. Both panes refresh after a successful operation.

Copy still creates destinations exclusively. Rollback checks the identity of each created artifact and its created ancestors, then removes artifacts individually from the leaves up. It preserves foreign and replaced entries and reports cleanup failures.

- macOS ARM64 `go test ./...` and `go vet ./...` passed. Linux AMD64 and Plan 9 AMD64 cross-builds passed.
- The full model, commander, publisher, and registry suites passed on 9front AMD64 in QEMU. Tests covered unchanged and relative renames, destination collisions, refused cross-directory moves, exclusive copy, partial-copy cleanup through a bind, preservation of foreign entries, and pane refresh.
- The documentation moves into `agentic_knowledge` are included with updated repository links.
