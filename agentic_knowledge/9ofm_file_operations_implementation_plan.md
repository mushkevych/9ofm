# File operation safety and test expansion

## Objective

Make the main file manager’s commands act on the pane and entry the operator selected. Protect existing files during Rename, Move, and Copy. Give keyboard and mouse actions the same behavior and close confirmation dialogs predictably. Keep 9front as the primary validation platform.

The review verified three immediate safety issues. An unchanged rename removed a disposable file on 9front. Removing the `..` row removed the empty directory displayed in the pane. Moving focus to the right pane could leave Rename targeting the left pane. A native probe also confirmed that Plan 9’s Go rename implementation rejects a cross-directory move.

## Scope and invariants

- Resolve the source pane, destination pane, and selected entry from one authoritative application state. Treat an empty selection and the `..` navigation row explicitly.
- Capture the operation target when opening a confirmation. At confirmation, recheck that the active filesystem context permits the operation and that the source still represents the entry shown in the dialog.
- Refuse destination collisions by default. An unchanged rename succeeds as a no-op. Keep both paths intact on a rejected operation.
- Preserve local file-operation behavior on supported platforms. Keep attached exports read-only and keep file operations within the active context.
- Include regression tests in each increment. Run destructive-operation tests against disposable fixtures. Keep native 9front validation alongside host tests and Plan 9 cross-builds.

## Implementation increments

See the [file operation safety log](9ofm_file_operations_log.md) for completed increments and test results.

### Increment 1 — Guard file-operation selection

- Route pane focus changes through one state update that keeps the active pane and the file-operation source and destination in agreement. Cover keyboard Tab, pane clicks, and focus restored after a dialog.
- Add a shared entry-selection check for Rename, Copy, Move, and Remove. Reject empty selections and navigation rows with a visible message. Mkdir uses the active pane’s directory and does not require an entry.
- Capture the validated pane and entry when opening each prompt. Use that captured target when confirming, with an identity and writability check before touching the filesystem.
- **Acceptance** Verify that selecting the right pane routes commands to the right pane, that `..` cannot rename or remove the browsed directory, and that empty selections return errors without panicking. Test a changed or removed source while a prompt is open.

### Increment 2 — Make Rename, Move, and Copy safe

- Resolve relative destinations against the appropriate pane directory. Use the displayed destination at confirmation and refresh both affected panes after a successful operation.
- Short-circuit unchanged paths before invoking any native rename operation. Use a platform-appropriate same-directory rename path with destination collision protection. On Plan 9, avoid the Go replacement behavior that can remove a destination before rename succeeds.
- Give cross-directory Move explicit platform behavior. Use a native move where its semantics satisfy the safety rules. On 9front, show a clear unsupported result until a separate, tested copy-and-remove workflow can preserve the source through partial failures. Any future fallback must complete the copy before attempting source removal and report the outcome if removal fails.
- Keep Copy exclusive. Review incomplete-copy cleanup and confirm that it only removes artifacts created by the operation.
- **Acceptance** On 9front, confirm an unchanged rename and verify that the file survives. Test an existing destination, an unavailable destination, a relative destination, a supported move, a refused cross-directory move, and copy failure cleanup. Check both source and destination contents after failures.

### Increment 3 — Unify command dispatch and modal lifecycle

- Give keyboard shortcuts and footer buttons one dispatch path. Route validation and operational errors through the same visible reporting path. Fix the footer buttons that currently reference methods without invoking them and keep unavailable actions visibly disabled.
- Use the existing page stack for confirmation dialogs, including Quit. Cancel and Escape restore the previous pane and focus. While a prompt is open, consume file-operation shortcuts and pane-switching keys at the modal boundary.
- Reproduce the reported serial F10 Quit hang separately from the Cancel and Escape bug. Verify prompt acceptance, application shutdown, terminal restoration, and export-helper cleanup on 9front.
- **Acceptance** Exercise each wired footer button and keyboard shortcut. Verify equivalent dispatch, modal isolation, cancel behavior, and that F10 returns to the shell on a native smoke run or has a documented reproducer and blocker.

### Increment 4 — Expand unit and native test coverage

- Consolidate reusable controller fixtures for two distinct panes, an empty pane, and a `..` row. Test selection and destination resolution, command routing, confirmation-time checks, and read-only guards without requiring a physical terminal.
- Use a mock terminal for keyboard and mouse parity, focus restoration, modal cancellation, and visible error states. Keep real filesystem assertions in disposable directories.
- Extend namespace regression tests around interaction with file commands. Cover a canceled or superseded attachment result, a failed pane load that leaves the current context active, and mutation commands blocked in an attached export.
- Run the standard host test suite, vet, and Plan 9 AMD64 cross-build. Execute the relevant Plan 9-only test binaries on 9front. Track coverage by behavior and report host coverage separately from Plan 9-only coverage.
- **Acceptance** The tests exercise the confirmed review bugs and verify outcomes for both panes and the filesystem. Record the host and native results, including any terminal-specific checks that remain open.

### Increment 5 — Clean up reviewed comments and developer tooling

- Remove misleading comments and stale TODOs in the touched controller and view code. Keep comments that explain platform-specific behavior, ownership, cancellation, and filesystem safety.
- Simplify the obsolete multi-package coverage workaround and make the static-analysis target reference paths and tools used by this repository. Ensure build targets use the architecture and OS named by their output paths.
- Update the contributor test instructions with the host and native 9front commands used during the work.
- **Acceptance** Verify the documented build, test, coverage, and static-analysis commands. Review the final diff for stale comments and test claims unsupported by the recorded runs.

### Increment 6 — Extract a dedicated `fileops` package

Increments 1–5 are complete according to the [implementation log](9ofm_file_operations_log.md). Treat their behavior and tests as the baseline. In particular, name-only `wstat` on Plan 9, exclusive rename on Linux and macOS, exclusive Copy, identity-aware rollback, captured confirmation targets, and read-only export guards are already implemented. Do not reimplement them independently.

The following increments replace the original proposal to restrict Replace to filesystems offering native atomic replacement. The new objective is to provide complete file-management operations on 9front using native primitives where possible and recoverable compositions where necessary.

- Introduce a module-local Go package `fileops`, independent of `cview`, `tcell`, panes, dialogs, and namespace attachment UI. Move existing filesystem-operation code into it, retaining a single implementation of each safety check and primitive. Keep selection, relative-path resolution, filesystem-context authorization, confirmation, and pane refresh in the controller. Pass captured absolute paths, expected identities, and a cancellation context to the package as needed.
- Use a small internal platform layer for native rename without replacement, native replacement where supported, identity comparison, and platform-specific metadata. Preserve the existing name-only `wstat` implementation on Plan 9; do not route Plan 9 renames through `os.Rename`. Preserve exclusive native rename on Linux and macOS. Distinguish collision, unsupported native relocation, cross-device, permission, and other errors; never treat an arbitrary rename failure as permission to copy and remove.
- Define a compact operation contract for Rename, Copy, Move, and eventually Replace. Ordinary operations remain exclusive. Use structured results/errors for phase, affected paths, partial completion, and retained recovery artifacts. Preserve underlying errors for `errors.Is`/`errors.As`. Introduce a small test seam for filesystem primitives and fault injection, not a general-purpose virtual filesystem.
- Keep `fileops` unaware of the UI. The controller must prevent a context change or attachment teardown from invalidating an in-flight operation. Revalidate identities at destructive boundaries as well as at confirmation; document that path-based checks alone cannot provide absolute protection against concurrent namespace or file replacement.
- Do not change user-visible behavior in this increment. In particular, cross-directory Move on Plan 9 remains refused until increment 7, and Replace is not exposed.

Suggested package layout (adapt to the repository after inspecting the current implementation):

```text
fileops/
    operations.go
    operations_plan9.go
    operations_linux.go
    operations_darwin.go
    operations_other.go
    copy.go
    move.go
    replace.go          # introduced in increment 8
    *_test.go
```

Create files only when they are needed. Keep existing code outside `fileops` if it is UI or namespace policy rather than filesystem mechanics. Use the repository's existing Go module; do not introduce a nested `go.mod`.

- **Acceptance** Existing regression tests remain green, including unchanged rename, collisions, identity-aware cleanup, relative destinations, pane routing, and read-only exports. Exercise the extracted native primitives on 9front, not just by cross-compilation. Verify that the controller delegates rather than retaining duplicate filesystem implementations. Record any changed package/test commands.

### Increment 7 — Implement cross-directory Move for regular files

A standard Plan 9 rename changes the name within its parent directory; it cannot relocate a directory entry to another parent. Implement a cross-directory Move as a staged Copy followed by source removal. This is a first-class operation on 9front, not an unsupported exception.

- Retain native exclusive rename for same-directory moves, including directory entries. On other operating systems, use a native exclusive cross-directory rename when supported and fall back only for an identified cross-device or unsupported-relocation case. On Plan 9, select the copy-and-remove path for different parents. Preserve no-op behavior for unchanged paths, including aliases identified as the same entry; fail conservatively if identity cannot be established safely.
- Extract/reuse the existing Copy transfer, exclusive creation, metadata handling, and identity-aware cleanup. Create a uniquely named staging file in the destination directory using exclusive creation. Do not truncate an existing destination. Track the identity and parent of every artifact owned by the operation.
- Copy from the opened source, handle short writes and close errors, and preserve permissions and modification time where supported. Compare source identity and available change indicators before and after copying; verify transferred byte count and staged length, with content verification where required by the operation policy. Do not describe size checks as proof of content equality or claim snapshot consistency under concurrent writes. Report unsupported metadata preservation and define which metadata failures prevent source removal.
- Publish the staging file using the native no-replace rename primitive. A destination created during copying must cause publication to fail without replacing it. Verify the published entry and revalidate the source immediately before deletion. If identity or content-change checks fail, retain the source; report any published copy.
- Remove the source only after the destination has been successfully published and verified. If source removal fails, keep both entries and report that the copy completed but the move did not. Never retry deletion blindly or roll back a verified destination merely because source deletion failed.
- Expose cancellation to the transfer loop and between phases. Before publication, cancel by preserving the source and cleaning only owned staging artifacts. After publication, cancellation before source removal leaves both entries; after successful source removal, report completion. Do not interrupt an in-progress native mutation or cleanup halfway through. Refresh both affected panes after partial completion as well as success.
- Restrict this fallback to ordinary regular files until increment 9. Reject special/synthetic files or unsupported modes rather than treating devices, streams, or server control files as ordinary data. Do not rely on regular-file mode alone to prove that an arbitrary 9P file is safe to read and remove; define conservative eligibility and document remaining limitations.

| Failure point | Required outcome |
| --- | --- |
| Staging creation, read, write, close, or verification | Source intact; original destination untouched; remove only owned staging artifacts, or report their paths |
| Destination appears before publication | Source and conflicting destination intact |
| Source changes during transfer | Do not remove source; report conflict and any already-published copy |
| Source removal fails after publication | Both source and completed destination retained, with explicit partial-success status |

- **Acceptance** On native 9front, move regular files between directories in both pane directions and across a disposable mounted filesystem; compare bytes and supported metadata. Test zero-length and multi-buffer files, existing and late-arriving destinations, alias/no-op cases, interrupted copies, source changes, unavailable destinations, and injected failures at each phase. Confirm same-directory rename remains native and that ordinary Move never overwrites a destination. Verify cancel and partial-result reporting with controller tests. Replace the former cross-directory refusal test only for the supported cases; retain tests for unsupported entry types.

### Increment 8 — Implement explicit, recoverable Replace (Move with overwrite)

Provide Replace on Plan 9/9front even though standard 9P does not support atomic overwrite-by-rename. Implement it as a recoverable operation with a distinct confirmation and collision policy. Do not implement Replace as `Remove(destination)` followed by rename, or as truncation of the existing destination.

#### Replacement engine

- Initially allow replacement of regular files only. Reject directory collisions, type mismatches, ambiguous aliases, and unsupported special files. A source and destination referring to the same entry must never cause deletion.
- Revalidate both expected identities and the writable context after confirmation, before backup, and before publication/removal as applicable. If the destination was removed, replaced, or detectably changed while the prompt was open, stop and require a fresh confirmation. Serialize overlapping operations inside 9ofm; do not claim protection against unrelated external processes.
- For same-directory replacement on Plan 9, use the source itself as the incoming entry. For a cross-directory replacement, prepare and verify a staged copy in the destination directory using increment 7's shared transfer code. Do not remove or rename the existing destination until the incoming data is ready.
- Allocate a unique, recognizable backup name in the destination directory. Move the existing destination to that name with native no-replace rename; retry a name collision without touching foreign entries. Verify the backup identity. Publish the incoming source or staged copy at the original destination name using native no-replace rename, then verify the published entry.
- If publication fails, attempt to restore the backup with no-replace rename. Never overwrite an entry created concurrently at the original destination. If restoration cannot complete, retain the backup, preserve the source or staged incoming data as appropriate, and report the precise recovery paths. If a mutation returns an ambiguous error (for example, a lost server connection), inspect the actual state before any retry or cleanup; stop and retain artifacts if the state cannot be established.
- For cross-directory Replace, remove the original source only after successful publication and verification. If removal fails, keep the new destination, original source, and old-destination backup; report partial completion. Remove the backup only after the replacement has completed, checking its identity before removal. Failure to remove the backup is a completed replacement with a cleanup warning, not a failed move.
- On Linux/macOS, an eligible native atomic replacement may be used if its collision, identity, and failure semantics meet the same confirmed-target policy. An ordinary replacing rename does not atomically compare the destination identity; do not use it as an unconditional shortcut. Prefer the common staged strategy when the policy cannot be met. No platform is required to implement atomic replacement as a prerequisite for supporting Replace.

#### Recovery and interruption

- Give each replacement an operation identifier. Before moving the destination aside, record the source, destination, backup, staging path (if applicable), expected identities, and phase in a small recoverable operation record stored outside the entries being replaced. Update the record at phase boundaries; fail before mutation if required bookkeeping cannot be created. Record actual successful mutations and retain unresolved records. Use existing application state/storage conventions where suitable; do not assume Unix durability primitives exist on 9front.
- Recovery must reconcile the record with actual filesystem state and identity, including interruptions between a mutation and its record update. Scope records to the originating filesystem context; never replay an old path automatically in a different namespace or mount. Provide a documented way to inspect retained backups and recovery records and restore manually. Automatic recovery must not delete or overwrite an uncertain entry; a manual, non-destructive recovery procedure is sufficient for this increment.
- Distinguish rollback of an observed operation failure from recovery after interruption or power loss. The sequence is non-atomic: there may be a period in which the destination name is absent, and an external process may prevent restoration. Do not claim crash durability or transactional isolation without filesystem-specific evidence. Keep retained artifacts visible and report their exact locations.

| State after failure | Recovery policy |
| --- | --- |
| Before backup | Original source and destination unchanged; clean owned staging only |
| Backup created, publication not completed | Restore backup if the original name is free and identities match; otherwise retain backup and incoming data |
| Publication completed, source removal fails | Retain new destination, source, and old-destination backup |
| Replacement completed, backup cleanup fails | Keep new destination and report the retained backup |

#### User interaction

- Keep F6 Move and ordinary Rename non-overwriting. Provide a visible **Replace** action in the Move collision flow or operation dialog, reachable by keyboard and mouse. Do not silently change Move into Replace on a collision. A separate confirmation must display the exact source and existing destination and state that the latter will be replaced.
- Optionally bind a modifier to F6 after testing actual key events and conflicts in Rio, Drawterm, and native `vt`. Evaluate Ctrl and Option/Alt; do not make modifier delivery a prerequisite for Replace. Use the existing unified dispatch and modal stack. Cancel/Escape before confirmation must leave both entries unchanged.
- On Plan 9, clearly indicate that replacement is recoverable but non-atomic. Report partial completion, retained backups, restoration failures, and cleanup warnings distinctly. Keep attached exports read-only.

- **Acceptance** On 9front, exercise same-directory and cross-directory Replace with distinct source and destination contents. Inject failure immediately before and after backup, publication, source removal, and backup cleanup. Test destination/source changes, backup-name collisions, rollback blocked by a foreign entry, ambiguous mutation outcomes, and interruption followed by recovery inspection. Check actual file contents and identities, not merely error strings. Verify ordinary Move/Rename still refuse collisions, cancellation leaves entries intact, and both keyboard and mouse reach the same explicit Replace confirmation. Record which terminal modifiers are actually delivered and which crash-recovery guarantees remain unverified.

### Increment 9 — Extend Copy and Move to directory trees

Extend the shared Copy implementation as needed and reuse it for recursive Move. Keep the existing directory-rename fast path. Do not introduce a second traversal implementation merely to support Move.

- Inspect and preserve any existing recursive Copy behavior and tests. Build a shared traversal and metadata policy for directory trees, using exclusive creation and identity-aware cleanup. Stage a complete tree under a unique sibling name in the destination parent, verify it, then publish the root using no-replace rename.
- Reject moves/copies into the source itself or its descendants, including detectable namespace aliases. Do not rely on lexical path comparison alone. Detect cycles, track directory identities in their filesystem context, and define a conservative policy for mounts, bind/union directories, symbolic links on other platforms, and special files. Do not traverse a nested mount or delete through an ambiguous alias merely because it appears under the source path. Where a safe tree boundary cannot be determined, refuse the operation and explain why.
- Preserve file and directory metadata supported by the destination; apply restrictive directory metadata after populating the tree. Verify the complete manifest and available change indicators before publication and again as needed before source removal. Do not claim the copied tree is a coherent snapshot when concurrent mutations cannot be excluded.
- For Move, publish and verify the entire destination before deleting any source entry. Delete source entries individually, leaves first, with identity/change checks; do not use unchecked `RemoveAll` on a source tree or a failed staging tree. Stop on an unexpected or changed entry. Never delete a new/foreign entry. Retain the complete destination if source removal is partially successful; report the source paths removed and those remaining. A partially removed source tree is not an unchanged source, and must not be reported as such.
- Preserve cancellation and cleanup rules. Cancellation during the removal phase may stop between safe deletion boundaries and leave a partially removed source tree; retain the verified destination and report this explicitly.
- Keep replacement of existing directories, directory merging, and recursive overwrite out of scope. A collision at the destination root must leave the existing tree untouched. These operations need a separate policy and validation plan if requested later.

- **Acceptance** On 9front, test empty and populated trees, nested directories, same-directory native directory rename, cross-directory recursive Move, deep/large trees, self/descendant destinations, bind/union and mount boundary cases, late destination creation, special entries, metadata errors, changes during traversal, partial copy, and partial source deletion. Compare manifests and contents and verify foreign entries survive cleanup. Confirm that unsupported cases fail safely and no directory replacement is exposed.

### Increment 10 — Complete operation progress, cancellation, and native integration

- Run potentially long Copy, Move, and Replace operations without blocking the UI event loop. Use the existing UI dispatch mechanism for progress and completion updates. Keep workers out of pane/view state, serialize conflicting mutations, and prevent pane/context switches, attachment teardown, or Quit from invalidating active operation targets. Define safe shutdown behavior; do not exit during a replacement commit or rollback phase without preserving recovery information.
- Share one operation dialog for progress and cancellation. Show the operation, source/destination, phase (copy, verify, publish, remove, restore, cleanup), bytes transferred and total where known, and file counts for trees where available. Use indeterminate progress when totals are unknown. Throttle progress events; avoid unnecessary pre-scans just to calculate percentages.
- Make cancellation cooperative, with explicit phase-dependent outcomes from increments 7–9. During non-interruptible mutation or rollback, show that cancellation is pending rather than promising immediate termination. Do not let a late Cancel convert a completed operation into a reported failure.
- Refresh affected panes on the UI thread after success, partial completion, or failure that leaves visible artifacts. Restore focus and selection predictably. Preserve modal keyboard/mouse parity and read-only context guards.
- Update user and contributor documentation with the distinction between native rename and copy-and-remove, additional storage requirements, non-atomic replacement, supported entry types, metadata limitations, recovery artifacts, and cancellation/partial completion semantics. Document the final `fileops` architecture and native test commands.
- **Acceptance** Exercise long transfers, cancellation in each phase, modal isolation, conflicting commands, attempted context switches, and Quit with active operations. Run native interactive smoke tests in available 9front terminal environments (Rio, Drawterm, `vt`, and serial where applicable), including F6/Replace, progress, cancellation, focus restoration, and terminal restoration. Record unavailable environments separately; do not count mock-screen tests as interactive validation. Run the complete regression suite and verify that previously completed namespace/export behavior is preserved.

## Delivery and engineering rules for increments 6–10

- Keep every increment independently reviewable and functional. Commit once per completed increment after validation, and append its implementation details, test results, commit reference, and remaining limitations to `9ofm_file_operations_log.md`. Do not rewrite the historical entries for increments 1–5.
- Concentrate on quality and DRY code. Reuse tested primitives, transfer logic, collision policy, identity checks, cleanup, and UI dispatch. Avoid speculative abstractions, unrelated refactoring, external command dependencies (`cp`, `mv`, `rm`), and trivial, obvious, or bloated comments. Document non-obvious platform semantics and recovery invariants.
- Prioritize 9front. Preserve supported local operations on Linux/macOS and keep other-platform builds or explicit unsupported results safe; do not impose Unix feature parity as a prerequisite for native 9front support.
- For every increment, run host tests and static analysis using the documented tooling, Plan 9 AMD64 cross-builds, and the relevant native test binaries on disposable 9front fixtures. Include the new `fileops` package in the native test procedure. Cross-build Linux AMD64 and validate other platform-specific changes on their native systems where available. Record actual results and distinguish cross-build, host, native, mock-screen, and interactive validation.
- Use fault injection for each destructive boundary and native tests for actual platform semantics. Check filesystem state, contents, and identities after failures. Report unverified behavior or blockers explicitly; do not mark an increment complete on the basis of a cross-build alone.
- Preserve the safety priority: data preservation over convenience or cleanup. Never delete an original, backup, or foreign entry to make an operation appear successful. No generic claim of atomicity, crash durability, or protection against all external concurrent mutation is permitted for a multi-step operation.

### Target capability matrix

The following describes the intended behavior after increment 10, not current implementation status.

| Operation | Plan 9 / 9front target |
| --- | --- |
| Rename file or directory within its parent | Native name-only `wstat`, no replacement |
| Rename/Move onto the same entry | Safe no-op |
| Copy regular file or directory tree | Exclusive, with verified staging as required |
| Move regular file to another directory | Staged copy, verification, publication, source removal |
| Move directory to another directory | Staged recursive copy, verification, controlled source removal |
| Replace existing regular file via Move | Explicit confirmation; recoverable, non-atomic backup-and-replace |
| Ordinary Move/Rename onto existing entry | Refused |
| Directory merge or replacement | Out of scope |
| Mutation of attached export | Refused |
| Ambiguous namespace boundaries or unsafe special files | Refused with an explanation |
