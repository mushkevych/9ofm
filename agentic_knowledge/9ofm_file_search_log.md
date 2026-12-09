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

## Increment 3 — Background execution and cancellation

The controller captures a filesystem session and the originating pane when
it starts a search. One worker streams matches into a 128-entry queue, and
the controller applies results through the existing cview event queue on a
100 ms cadence. Only one search update may be queued at a time. Session IDs
and worker ownership checks reject updates from replaced sessions. The
controller retains the terminal status, counters, timestamps, and usable
results separately from the page lifecycle.

Cancellation releases a worker waiting to deliver a result. If an existing
filesystem call is blocked, the controller stays in Cancelling until it
returns, then retains results already accepted into the queue. A new worker
cannot start while the previous one is still running. Context changes
immediately invalidate old results and cancel their worker. A detached 9P
helper is retired after that worker stops using it.

An in-flight filesystem call still controls when cancellation completes.
Attached 9P reads share the helper's request gate with pane operations.
The F11 dialog and results panel remain part of Increment 4.

The host race-enabled suite passed. Tests cover a blocked metadata read,
bounded delivery under backpressure, cancellation with retained results,
detachment while blocked, stale queued updates, root failure, and delivery
through the simulated cview event loop.
The Plan 9 AMD64 cross-build and all seven native 9front suites passed in
QEMU, including the worker and namespace regression tests.

Implementation commit: `0ded9be`.

## Increment 4 — F11 and Search Results

The commander footer opens File Search with F11. The form defaults to the
active pane and restores the current query when opened from results. Initial
directory enumeration runs on the worker; a validation error stays in the
form. Replacing a running search requires confirmation and waits for that
worker to stop before starting the new query. Cancelling the form preserves
the previous results.

Search Results uses the full terminal width and the Graphite ActionBar.
Discovery order appends batches. Other sort modes merge sorted batches into
a row index while retaining the selected entry's identity. Only visible rows
are drawn. Left and Right scroll paths by display width, and control
characters are sanitized at render time. F10 leaves results and background
searches intact. Ctrl+F11 reopens them where available; F9 Results is the
visible unmodified fallback on the commander footer.

Host verification passed with `go test -race ./...`. Tests cover the raw
terminal key sequences at 80×36 and 120×48, invalid glob recovery,
prepopulated queries, both reopen routes, replacement of a blocked search,
sorting and selection across batches and resize, horizontal and mouse
scrolling, and the full-width Graphite footer. Opening, navigating to, and
operating on result entries remain in Increments 5 and 6.
The Plan 9 AMD64 cross-build and eight native suites passed in QEMU. A
native 9front serial smoke test passed at 80×36 and 120×48 using raw F11,
F9, and F10 sequences to start, reopen, sort, and leave results. Physical
key delivery in graphical vt and Drawterm remains unverified.

Implementation commit: `c0d3bd2`.

## Increment 5 — Locate, View, and Edit search results

Enter opens the result's containing directory in the originating pane and
selects the matching file or directory. F3 and F4 use the shared Viewer and
Editor with the result's full namespace path. All three actions check the
filesystem context ID and revalidate the search snapshot. Backends with
native identity use the file identity or Plan 9 device and QID path.
Other backends compare type, mode, size, and modification time.

Read-only exports allow locating and viewing. The existing Editor rejects
their files. Closing the Viewer or Editor returns to the same results view
with its selection and scroll offsets. If the filesystem detached, exit
returns to the commander. A verified save updates the result using the
Editor baseline, including the replacement object's identity, and reapplies
the current sort while keeping the selected result. These checks are
point-in-time checks and cannot fully exclude concurrent namespace changes.

Host `go test -race ./...`, the Plan 9 AMD64 cross-build, and all eight
native 9front suites passed in QEMU. Tests cover duplicate basenames,
directory and file navigation in the originating pane, deleted and replaced
entries, exact paths shared between local and attached contexts, a live
read-only 9P attachment, detachment during viewing, and Viewer and Editor
round trips with restored scroll and updated metadata. Serial smoke tests
passed at 80×36 and 120×48 with raw keys for F11, F9, F3, F4, F2, F10, and
Enter. Physical key delivery in graphical vt and Drawterm remains unverified.

Implementation commit: `1499fda`.

## Increment 6 — Multi-selection and file operations

Insert toggles the current result's mark. Ctrl+A marks the current result
set. Sorting, incoming batches, and page transitions retain marks by path.
File operations use the marked entries or the current row when there are no
marks. Enter, Viewer, and Editor continue to use the current row.

F2 renames one result. F5 Copy and F6 Move resolve the default destination
from the pane opposite the search's originating pane. The existing engine
handles the original full paths and checks the captured identities and
filesystem context. A batch copy or move omits children covered by a marked
directory. Batches reject duplicate destination mappings before mutation,
keep existing destination entries, and report partial failures. A single
move retains the explicit Replace confirmation. F8 shares the commander's
file and empty-directory removal. A batch removes explicitly marked children
before their parents.

Mutating commands wait until traversal completes or cancellation finishes.
After a successful operation the panel drops removed paths and rechecks
renamed entries against the query. It preserves unaffected marks and
invalidates affected subtrees when the new matches are uncertain. The header
shows F11 as the way to refresh changed paths in the search root. Partial
moves preserve source results that still exist when the engine reports which
entries it removed. Detaching the context dismisses pending search
confirmations.

Host `go test -race ./...`, the Plan 9 AMD64 cross-build, and all eight
native 9front suites passed in QEMU. Tests cover marked results across
sorting and pane transitions, parent/child normalization, duplicate names,
partial moves, explicit replacement, cancelled removal, stale identities,
live read-only 9P, context detachment, and traversal guards.

Serial smoke tests at 80×36 and 120×48 exercised Insert and Ctrl+A, batch
copy of two marked directories, and deletion of four explicitly marked
entries. The shell verified the copied contents and empty source directory.
Physical key delivery in graphical vt and Drawterm remains unverified.

Implementation commit: `d081192`.

## Increment 7 — Native 9front validation and performance

The result queue holds 1,024 rows and still publishes at most one pending
UI update on the 100 ms cadence. With the previous 128-row queue, a fast
backend could deliver only about 1,280 matches per second. Cancellation
continues to release a worker waiting to enqueue a row. The results status
now shows when cancellation is waiting on the filesystem.

The native model suite mounts a disposable `ramfs`, binds one directory
over a mount point, appends a second directory to the union and binds the
first directory at another path. It verifies that a duplicate name resolves
to the visible upper entry, distinct aliases remain searchable, and a bind
back to an ancestor is skipped. The native commander suite opens a live
read-only `exportfs` attachment, exercises result actions and verifies
invalidation on switching back to the local namespace. It checks both a
missing service and search after an exporter exits.

A separate native 9P relay allows mount negotiation to complete and then
holds the first search request. With the exchange timeout shortened to
1 second for the test, the first controller update arrived at about
101 ms. Cancelling at that point kept the worker in Cancelling for about
900 ms, until the helper timed out. Production attached 9P exchanges time
out after 10 seconds once they acquire the helper's request gate. Pane
reads share that gate. A blocked system call on a native mount in the local
namespace has no search-imposed deadline. The UI can still handle input
while the worker waits. Another search cannot start until that worker exits.

### Performance reproduction

The guest ran the AMD64 9front kernel dated July 30, 2026 with bootfs
fingerprint `0368af54765999c0feb827d1038ac2c575379162`. QEMU 11.1.3 used
TCG, one virtual CPU and 768 MiB RAM on Apple Silicon macOS 26.6.2.
The binaries were cross-compiled with Go 1.27.4. The fixture is a recursive
glob `*` over empty files in a disposable local `ramfs`, with at most
512 files per directory. Fixture creation is outside the reported search
time. Compile on the host and run the test in the guest with the following
commands, using a fresh mount per invocation.

```sh
GOOS=plan9 GOARCH=amd64 go test -c -o controller.test ./commander/controller
```

```rc
mkdir /tmp/search-perf
ramfs -m /tmp/search-perf
9OFM_SEARCH_PERF_ROOT=/tmp/search-perf 9OFM_SEARCH_PERF_FILES=100001 ./controller.test -test.run TestNativeSearchPerformance -test.v -test.timeout 6m
unmount /tmp/search-perf
```

The probe uses the native search worker and renders actual result rows in
discovery order to tcell's in-memory terminal at 80×36 and 120×48. It
measures elapsed time through the final UI update, the longest batch update
plus draw, delay servicing a 25 ms ticker, and cancellation after the first
visible batch. Heap figures are the maximum sampled Go heap increase and
the increase retained after GC. They exclude kernel and ramfs memory,
physical terminal painting and the process's total resident memory.

| Queue | Files | Grid | Elapsed | Results/s | First results | Longest update + draw | Max tick delay | Cancel to final UI update | Sampled / retained heap |
| --- | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 128 | 12,000 | 80×36 | 9.35 s | 1,284 | 105 ms | 3.4 ms | 23.4 ms | 1.3 ms | 6.17 / 3.49 MiB |
| 128 | 12,000 | 120×48 | 9.36 s | 1,282 | 103 ms | 4.0 ms | 29.2 ms | 1.3 ms | 6.44 / 3.45 MiB |
| 1,024 | 12,000 | 80×36 | 6.05 s | 1,983 | 107 ms | 2.9 ms | 37.8 ms | 1.6 ms | 6.40 / 3.49 MiB |
| 1,024 | 12,000 | 120×48 | 6.06 s | 1,980 | 107 ms | 1.2 ms | 27.1 ms | 1.6 ms | 5.63 / 3.45 MiB |
| 1,024 | 100,001 | 80×36 | 52.71 s | 1,897 | 203 ms | 3.9 ms | 75.9 ms | 1.3 ms | 45.48 / 28.88 MiB |
| 1,024 | 100,001 | 120×48 | 53.52 s | 1,868 | 115 ms | 9.9 ms | 73.1 ms | 2.7 ms | 45.16 / 28.88 MiB |

Both 100,001-file runs reported Limited and retained exactly 100,000
matches after scanning 100,197 entries. The attached 9P helper still
reads a complete directory listing before the traversal budget can stop
processing it.

### Graphical and regression validation

Graphical 9front `vt -xbr` in rio and Cocoa Drawterm connected to a
disposable 9front CPU guest both exercised F11, Enter to search and locate,
F9 Sort, F10 Back, F9 Results, Insert, Ctrl+A, Viewer, Editor, and the four
file-operation shortcuts. Both used the stock `unicode.8x13.font`, with
rio rectangles `5 5 670 490` for 80×36 and `5 5 990 646` for 120×48.
The source pane contained two regular files named `one` and `two` with
contents `needle\n` and `second\n`. The destination pane started empty.

The direct rio session used QEMU USB keyboard events. Drawterm used a
temporary Cocoa harness that posted key events, including Control
transitions, to the client and captured its framebuffer. The Drawterm
guest published the exact dimensions from vt. Both paths left the
commander visible on Ctrl+F11, and F9 reopened results with both marks
intact. Physical keyboard delivery and host keyboard remapping remain
unverified. [Drawterm client source](https://github.com/rcarmo/drawterm)

Drawterm confirmed the four mutations at both sizes. A guest shell
verified that Rename changed `two` to `twor`, Copy preserved its contents,
Move transferred `one` and its contents, and Delete left the source empty.
The native serial smoke at both sizes separately verified directory batch
copy and deletion by checking the destination contents and empty source.

The host race suite, Plan 9 AMD64 cross-build, all eight native package
suites and the root native terminal suite passed. The 12,000-file and
100,001-file performance probes passed at both terminal sizes.
