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

### Increment 6 — Add an explicit Replace action for Move

- Prototype a modifier that changes Move (F6) to **Replace**. Evaluate Ctrl and Option based on the events delivered in Rio, Drawterm, and native `vt`. Choose a binding after testing terminal delivery, discoverability, and conflicts. Provide a visible Replace action for users whose terminal does not send the modifier.
- The modifier selects the action. A separate confirmation names the exact source and existing destination before replacement. Ordinary Move and Rename continue to refuse collisions.
- Enable Replace only where the filesystem provides a replacement operation that preserves the existing destination if the move fails. Recheck source and destination identities and the writable context at confirmation. Disable Replace where safe replacement is unavailable, including 9front until native validation establishes a safe operation.
- **Acceptance** Verify ordinary Move still refuses collisions, the modifier and visible action open the same confirmation, and canceling leaves both paths intact. Test successful replacement on a supported filesystem, destination changes while confirming, and failures that preserve both entries. Record terminal and filesystem limitations.

## Delivery

Keep each increment independently reviewable. Fix the selection and data-loss issues first. Record the tests and native smoke checks for each increment and make one focused commit after validation.
