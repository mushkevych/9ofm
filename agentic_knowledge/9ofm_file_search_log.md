# File Search implementation log

## Increment 1 — Search engine foundation

The `filesearch` package validates the query before filesystem access and
matches basenames using Go glob, substring, or regular-expression matching.
Case-insensitive glob and literal matching use Unicode lowercase mapping,
including glob classes and range endpoints. Regex uses Go's Unicode
case folding. Hidden filtering prunes dot-prefixed descendants while allowing
an explicitly chosen hidden root.

`FilesystemSession.Search` uses the session's directory reader and the
existing union-entry resolver. Every result holds the absolute logical path,
the native metadata snapshot, and the ID assigned when the filesystem session
was created. Two sessions can return identical paths with different IDs.
The engine retrieves only directory entries and metadata.

This increment uses synchronous traversal and returns accumulated matches
with the first traversal error. It caps recursion at 128 directory levels.
Backend-specific exclusions, ancestor identity checks, scan and retention
budgets, and recoverable descendant errors are scheduled for Increment 2.
Worker cancellation and the F11 interface are scheduled for later increments.

Host verification passed with `go test -race ./...`. The dependency graph
for `filesearch` excludes tcell and cview.

The Plan 9 AMD64 cross-build passed. The filesearch, model, fileops,
commander, controller, publisher, and registry suites passed on 9front in
QEMU. The filesearch suite exercised both an in-memory backend and native
directory enumeration with a Unicode filename.

Implementation commit: `ea32cf1`.
