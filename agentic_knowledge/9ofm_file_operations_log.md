# File operation safety log

## Increment 1 — Guard file-operation selection

Pane focus updates both the active viewer pane and the source and destination for file commands. Rename, Copy, Move, and Remove use one entry check and reject the parent navigation row and empty selections. Mkdir uses the active pane directory. Confirmations keep their captured pane and source even if focus or selection moves. Before applying the operation, they check the filesystem revision and writability of both panes and compare the source’s native file identity with its identity when the prompt opened.

- macOS ARM64 `go test ./...` and `go vet ./...` passed. The Plan 9 AMD64 application and test binaries cross-built.
- The full commander suite passed on 9front AMD64 in QEMU, along with the publisher, registry, and native read-only export probe. The new tests cover right-pane clicks, Tab and restored focus, rejected navigation and empty selections, removed and replaced sources, changed filesystem contexts, and applying Mkdir and Remove to their captured targets.
- Same-name rename, destination collisions, and cross-directory move behavior remain in increment 2.
