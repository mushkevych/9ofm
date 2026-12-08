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

## Increment 2 — Namespace-aware traversal and safety

Search applies exclusions to the top-level logical path component before
looking up excluded descendants. Plan 9 and 9P sessions use the Plan 9 policy.
Search checks each root component for symlinks and does not descend through
symlink entries. It compares directory identities along the active ancestor
chain, using type, device and QID path on Plan 9 and native file identity on
other hosts. Distinct aliases remain visible. Each union entry name is resolved
through the originating session once per directory, including when duplicates
are separated by a batch boundary.

Search reports policy skips, cycle skips, traversal limits and descendant
errors separately. Descendant errors retain usable results, while errors
opening or enumerating the root fail the search. The default limits are depth
128 below the root, 1,000,000 scanned entries, 100,000 scanned directories,
100,000 results and 100 retained error details. A depth limit prunes the
affected subtree. The other scan limits stop traversal.

Local directory handles enumerate 128 entries at a time and close before
descent. The existing attached 9P helper still returns one full listing per
directory. The traversal budget applies to those entries after receipt and
does not bound that helper's single-response memory use. Identity and symlink
checks are snapshots and cannot prevent all concurrent namespace changes.
The worker lifecycle and cancellation remain part of Increment 3.

Host verification passed with `go test -race ./...`. The Plan 9 AMD64
cross-build and the filesearch, model, fileops, commander, controller,
publisher and registry suites passed on 9front in QEMU. Coverage includes
component-boundary exclusions, explicit opt-in, union aliases and cycles,
descendant errors, all four traversal limits, bounded reads, symlink
handling on the host, and a search through a live read-only 9P attachment.

Implementation commit: `296bd12`.
