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

## Increment 3 — Unify command dispatch and modal lifecycle

The main footer and keyboard shortcuts share the same action table. F9 remains disabled. File-operation validation and failures open a dismissible error dialog. Confirmation dialogs use the page stack, route Tab within the form, block commands and clicks behind the dialog, and restore the source pane on dismissal. Quit uses the same page stack and restores the pane on Cancel or Escape.

- macOS ARM64 `go test ./...` and `go vet ./...` passed. The Plan 9 AMD64 application and test binaries cross-built.
- The full commander, model, publisher, and registry suites passed on native 9front AMD64 in QEMU. Mock-terminal coverage includes each footer action by keyboard and mouse, F9’s disabled behavior, modal focus and isolation, and on-screen errors from dispatch and confirmation.
- The 9front serial smoke test verified F10 Cancel, Escape, and Quit. Quitting from Local and from an active export restored the terminal and returned to the shell. The attached run left no helper mount directory and preserved the publisher’s service.
- The previously reported F10 shutdown hang did not reproduce on the pre-increment build in either Local or an attached export. The Cancel and Escape behavior was corrected independently. Graphical terminal shutdown was outside these checks.

## Increment 4 — Expand unit and native test coverage

The shared fixture creates two disposable panes and can leave the right pane empty. Tests cover entry commands on the parent row and an empty pane, Mkdir without a selection, and confirmation after switching to a read-only context. Rename, Copy, and Move refuse a destination created after the prompt opens, preserve file contents, and restore focus after the visible error. A failed second-pane load preserves both active paths and lets the pending right-to-left Copy complete against the original context.

- macOS ARM64 `go test ./...` and `go vet ./...` passed. The commander test suite exercised 85.6% of statements across the host builds of commander and controller with `-coverpkg=./commander,./commander/controller`.
- The Plan 9 AMD64 cross-build passed. The full commander, model, publisher, and registry test binaries passed on 9front AMD64 in QEMU.
- Plan 9-only coverage includes a live 9P export whose loaded result is superseded before the UI installs it. Both panes retain their local paths until the next result installs. The canceled helper removes its mount and the posted service remains available. In the attached context, F2, F4, F5, F6, F7, and F8 show read-only errors by keyboard and footer click from either pane. Dismissing each error restores focus, and the exported marker and local fixture files retain their contents.
- Terminal dispatch used a mock screen inside the native guest. The increment 3 serial F10 smoke remains the latest terminal restoration check. Graphical terminal behavior remains unchecked.

## Increment 5 — Clean up comments and developer tooling

Updated controller and file-tree view comments to describe their current behavior. The coverage script uses one `go test` invocation with repository-wide instrumentation, so calls from commander tests count toward controller coverage. Static analysis uses the Go toolchain to vet both the host and Plan 9 AMD64 packages. The Make build defaults to the Go environment's target and passes those target values explicitly to the compiler.

- macOS ARM64 `go test ./...` and `make test-static-analysis` passed. `make test` reported 76.3% host statement coverage across the module, and the HTML option generated `.cover/cover.html`.
- `make build` passed for the default macOS ARM64 target and explicit Plan 9 AMD64 and Linux AMD64 targets. `go version -m` confirmed that each binary's target matched its output directory. The full Plan 9 AMD64 package cross-build and all four documented test-binary cross-compiles passed.
- The commander, model, publisher, and registry suites passed on 9front AMD64 in QEMU using the documented test flags. No new interactive terminal smoke run was performed.

## Increment 6 — Extract a dedicated fileops package

The controller delegates Rename, Copy, and Move to `fileops` with captured absolute paths and the expected source identity. It still owns path resolution, filesystem-context authorization, dialogs, and pane refresh. Operations run on the UI event loop, which serializes them with namespace installation and teardown of the active attachment.

The package retains Plan 9 name-only `wstat`, Linux and macOS exclusive rename, exclusive Copy, and identity-aware cleanup. Copy and pane loading share the union-directory reader. Operation errors preserve the underlying error and identify its phase and paths. Copy accepts cooperative cancellation and reports paths that may retain incomplete artifacts. Identity checks narrow the race window, and external namespace or file changes can still occur between checks and syscalls. Plan 9 cross-directory Move remains refused. Replace and UI cancellation are deferred to later increments.

- macOS ARM64 `go test ./...`, `make test-static-analysis`, and `make test` passed. Host module statement coverage was 76.3%.
- Plan 9 AMD64 and Linux AMD64 package cross-builds passed. Linux was validated by cross-build.
- On 9front AMD64 in QEMU, the fileops, model, commander, publisher, and registry test binaries passed. Coverage includes native rename and collision reporting, refused cross-directory relocation, copy through binds and unions, cleanup preserving foreign entries, injected rename failures, and cancellation during a partial transfer. The commander suite exercised pane routing, confirmation, and attached-export guards using a mock terminal. No new interactive terminal smoke test was run.
- The README's native test procedure now includes `go test -c` for `./fileops` and runs `fileops.test` in the guest.

Commit subject: `Extract exclusive file operations into fileops`.

## Increment 7 — Move regular files between directories

Move retains native exclusive rename for entries that the filesystem can relocate. On 9front, different parent directories trigger a staged copy for eligible regular files. Linux and macOS try native rename and fall back on a cross-device error. A confirmed same-entry alias is a no-op, and distinct hard links are treated as occupied entries.

The staged path shares Copy's exclusive creation, transfer, and identity-checked cleanup. It compares byte counts, length, SHA-256 digests, permissions, modification time, and available source change indicators. The 9front RAM filesystem advanced mtime during name-only `wstat`. Move restores mtime and rechecks the published bytes in that case before removing the source. A failed verification, cancellation, or removal error after publication preserves the destination and reports the incomplete move. The controller refreshes both panes when an operation leaves a published entry or possible staging artifacts.

- macOS ARM64 `go test ./...`, host and Plan 9 `go vet` via `make test-static-analysis`, and `make test` passed. Host module statement coverage was 77.0%. Tests exercised an injected `EXDEV`, distinct hard links, and a case-insensitive alias.
- Plan 9 and Linux AMD64 package cross-builds passed. The Linux fileops test binary cross-compiled, and Windows AMD64 `fileops` cross-built. No native Linux or Windows tests ran.
- On 9front AMD64 in QEMU, all five documented binaries passed. Tests moved files across a disposable `ramfs` mount in both directions and checked bytes, permissions, and mtime. Native tests also covered bind aliases, same-directory directory rename, unsupported entry types, zero-length and multi-buffer files, destination collisions, interrupted transfer, and injected failures through source removal. Mock-terminal tests exercised both pane directions, confirmation cancellation, and partial completion when source removal was denied. No interactive terminal smoke test ran.
- The README documents the storage and metadata policy and adds the native `ramfs` fixture requirement. The staged path is synchronous through the UI. Active transfer cancellation is available through the package context. Mount and identity checks narrow race windows, and a trusted 9P storage server is still required.

The commit subject is `Move regular files between directories on 9front`.

## Increment 8 — Recoverable Replace

The F6 dialog offers a separate Replace confirmation for two existing, distinct regular files. Replace writes an operation record, relocates the original destination to an exclusive sibling backup, and publishes either the same-directory source or a verified cross-directory stage. It restores the backup with exclusive rename when failure leaves the original name safely available. Uncertain mutations and failed source removal retain recovery paths. Failed post-completion cleanup has its own message.

- macOS ARM64 tests and host and Plan 9 static analysis passed. The application and test binaries cross-built for 9front, and the Linux AMD64 application cross-built.
- All five test binaries passed on 9front AMD64 in QEMU. Tests exercised same-directory and staged Replace, changed targets, failures around backup and publication, a foreign destination, source removal failure, backup cleanup failure, and separate confirmation and cancellation. Native tests used mock UI input. Modifier keys, interactive terminal behavior, and power-loss durability remain unverified.
- The README documents manual recovery. The JSON-lines record captures native identities and parent mount information. A recovery phase is evidence to reconcile with the original namespace and current entries. Recovery records are not replayed automatically.

The commit subject is `Add explicit recoverable file replacement`.

## Increment 9 — Stage and move directory trees

Copy stages a directory under a unique sibling name and publishes it with exclusive rename. It retains existing union-read behavior. Recursive Move reuses the traversal, verifies transferred files and tree manifests, and checks namespace boundaries and entry identities before removing source entries individually, leaves first. It keeps the complete destination if deletion stops partway. Directory replacement and merging remain unavailable.

- macOS ARM64 tests and host and Plan 9 static analysis passed. Host module statement coverage was 76.9%. Plan 9 and Linux AMD64 cross-builds passed.
- All five test binaries passed on 9front AMD64 in QEMU. Tests covered nested and empty trees, a bind boundary, a move into a descendant, collision at publication, partial transfer, source changes, and partial source deletion. Existing bind and union Copy regressions passed. No interactive terminal smoke test ran.
- The README documents directory eligibility and partial results. Mount guards and path identity checks narrow races with external processes. The operation does not provide snapshot consistency during concurrent changes.

The commit subject is `Stage and verify recursive directory moves`.

## Increment 10 — File-operation progress and cancellation

Copy, Move, and Replace now run on a worker from the application event loop. The shared progress dialog reports phase, paths, bytes for the active file, and tree counts when available. It coalesces progress updates and keeps the dialog open while cancellation is pending. Competing commands and context changes are blocked until the worker completes. Shutdown cancels and waits for filesystem work before closing the namespace. Completion applies pane refresh, selection, and focus updates on the UI event loop.

- macOS ARM64 `go test ./...`, `make test-static-analysis`, and `make test` passed. The controller and fileops race tests passed. Host module statement coverage was 77.0%. Plan 9 and Linux AMD64 cross-builds passed.
- All six documented test binaries passed on 9front AMD64 in QEMU. Worker tests covered keyboard and focused-button cancellation, blocking F6 and F10 during a worker, and teardown while the worker finishes. Fileops tests covered cancellation at copy, verify, publish, and remove boundaries. Replace regressions exercised keyboard and mouse confirmation, a backup-name collision, and an unavailable recovery journal.
- The 9front serial smoke run exercised F6 Move and Replace, confirmed destination contents, canceled a 128 MiB move before publication, verified the remaining source and absent destination, and used F10 to return to the shell. Rio, Drawterm, and graphical `vt` were unavailable in this serial setup. Terminal modifiers and power-loss recovery remain unverified.
- The README describes the worker model, progress and cancellation behavior, and the additional controller test binary.

The commit subject is `Run file operations with progress and cancellation`.
