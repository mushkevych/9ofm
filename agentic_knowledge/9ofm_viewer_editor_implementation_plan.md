# 9ofm — Integrated F3 Viewer and F4 Editor

## 1. Objective

Implement an embedded file viewer (F3) and text editor (F4) using [`github.com/malivvan/editor`](https://github.com/malivvan/editor), retaining the existing `cview` application and `tcell` screen. Both modes must work on 9front, including when launched under `vt`, and should support syntax coloring where a suitable grammar exists.

This is an incremental implementation specification for a VS Code coding agent. Do not implement all increments in one change. Each increment should be independently reviewable and leave the application buildable.

## 2. Constraints and initial assumptions

- Target the user's working checkout, not necessarily the public master branch. Inspect `go.mod`, current branch, and existing architecture before changing anything.
- Intended dependencies: `codeberg.org/tslocum/cview` and `github.com/gdamore/tcell/v3`. Verify the actual selected versions and the editor's minimum Go version.
- Use one existing cview application, one tcell screen, and one event loop. Do not start a nested terminal application or initialize/finalize a second screen.
- Use the editor library for both modes if its pinned API permits reliable read-only input filtering. If this cannot be guaranteed, stop the viewer integration and report the blocker; propose cview.TextView as a separate fallback rather than silently substituting it.
- Prefer small adapters and existing project conventions over forks or invasive framework changes. No unrelated dependency upgrades, broad refactoring, or changes to existing F-key semantics in the commander.
- The library's actual API and Plan 9 runtime behavior are not yet verified. All API names in this document are conceptual unless confirmed against the pinned source.
- Preserve namespace semantics: access the selected path using the application's existing filesystem abstraction, if any. Do not reinterpret a selected path relative to a different namespace or working directory.
- Use bounded file reads and never assume all Plan 9 files are conventional disk files. Avoid opening devices, directories, or known stream/control files in edit mode by default.

## 3. User experience

F3 and F4 open the selected file from the active panel in a full-screen page, temporarily replacing the dual-panel view. The page consists of a title/status header, editor viewport, and a persistent single-line footer. Closing it restores the original panel, selected file, and focus; refresh the affected listing after a successful save.

### Example viewer layout

```text
 VIEW — /usr/glenda/src/main.go                         [RO]
┌──────────────────────────────────────────────────────────┐
│  1 package main                                          │
│  2                                                       │
│  3 func main() {                                         │
│  4     // ...                                            │
│  5 }                                                     │
│                                                          │
└──────────────────────────────────────────────────────────┘
 F3: SEARCH   F5: GOTO   F7: NEXT   F8: PREV   F10: EXIT
```

### Example editor layout

```text
 EDIT — /usr/glenda/src/main.go                       [MOD]
┌──────────────────────────────────────────────────────────┐
│  1 package main                                          │
│  2                                                       │
│  3 func main() {                                         │
│  4     // ...                                            │
│  5 }                                                     │
│                                                          │
└──────────────────────────────────────────────────────────┘
 F2: SAVE   F3: SEARCH   F4: REPLACE   F7: NEXT   F10: EXIT
```

These are proposed bindings, scoped only to the viewer/editor page. Verify them against the library's default keymap and current commander conventions. Footer buttons must be clickable where mouse events are supported and dispatch exactly the same actions as keyboard shortcuts. Never display a nonfunctional placeholder as an available action. At narrow widths retain the most important actions (SEARCH, SAVE in edit mode, EXIT), shorten or omit secondary actions, and keep hidden actions keyboard-accessible. Support Escape for exiting or dismissing the active dialog, with unsaved-change protection. The footer must not obscure text or disappear during scrolling.

| Action | Proposed key | Viewer | Editor |
|---|---|---|---|
| Save | F2 / Ctrl+S | No | Yes |
| Search | F3 / Ctrl+F | Yes | Yes |
| Replace | F4 | No | Yes |
| Go to line | F5 / Ctrl+G | Yes | Yes |
| Next match | F7 | Yes | Yes |
| Previous match | F8 | Yes | Yes |
| Exit | F10 / Escape | Yes | Yes |
| Undo / redo | Library keymap | No | Yes |

Header should show path, mode, dirty indicator, and useful cursor/line information where available. Errors should be visible in an application dialog or status area; do not silently swallow them.

## 4. Proposed architecture

```text
Existing commander / F-key controller
    -> selected file + mode
    -> file session / filesystem access
    -> cview page (header + editor adapter + footer)
         -> malivvan/editor buffer and view
         -> existing tcell/v3 screen
```

Keep these responsibilities separate, using package names consistent with the checkout:

- **Controller:** F3/F4 dispatch, active selection validation, open and close page.
- **File session:** path/namespace identity, original bytes or fingerprint, read-only flag, dirty state, load/save policy, error handling.
- **Editor adapter:** implement the pinned cview Primitive contract, manage rectangle, focus, drawing, input and mouse translation, cursor positioning and clipping.
- **Page:** header, footer, modal dialogs, action routing, previous focus restoration.
- **Syntax resources:** grammar/theme selection and safe plain-text fallback.

Prefer the editor's native buffer and change notifications rather than maintaining an independent mutable copy. Any filesystem access initiated internally by the library must be audited and routed through the application's save policy or disabled. Do not let editor shortcuts bypass that policy.

## 5. Implementation increments

### Increment 0 — Audit and compatibility spike

- [x] Compatibility audit and Plan 9 AMD64 cross-build (`7aa2a9d`).

**Scope:** research and compile-only prototype; no user-facing functionality.

1. Inspect `go.mod`, current F-key controller, page/focus management, selection model, filesystem abstractions, logging and test conventions.
2. Inspect and pin a specific `malivvan/editor` version or commit. Check license, Go toolchain requirement, transitive dependencies, tcell major version, runtime grammar assets, supported operating systems, buffer mutation API, dirty tracking, save hooks, and event/rendering API.
3. Verify that the editor and cview use compatible tcell/v3 types. Identify any incompatible versions or build tags before modifying production code.
4. Build a minimal compile-time proof of the adapter against the pinned cview Primitive interface. Cross-compile for the architecture actually used by the 9front installation.
5. Record the exact dependency revisions, toolchain requirements, build results and unresolved issues in the increment report.

Suggested checks (run from the repository root; adjust the architecture to the actual deployment):

```sh
go env GOOS GOARCH GOVERSION
go test ./...
GOOS=plan9 GOARCH=amd64 go build ./...
```

**Acceptance:** baseline and dependency compatibility are documented; native build and Plan 9 cross-build succeed, or a precise blocker is reported. Do not disguise a dependency/toolchain incompatibility with an unrelated upgrade or a stub. Cross-compilation is not proof of 9front runtime support.

### Increment 1 — Shared page, adapter and navigation

- [x] Shared preview page, viewport, and focus restoration (`c0c9135`).

**Scope:** open a page containing a static in-memory buffer; no file editing yet.

- Implement the minimal cview adapter and full-screen page with header, viewport and functional EXIT footer action.
- Render only inside the assigned rectangle. Translate mouse coordinates as required by the pinned editor API; ensure the header/footer are not overwritten.
- Route events through the existing cview event loop. Ensure only the active page receives editor input; commander actions must not fire underneath it.
- Handle resizing and tiny terminal dimensions without panics; preserve cursor visibility and scroll position where feasible.
- Restore the previous panel and selected row on exit, including when a modal is dismissed.

**Acceptance:** a static buffer opens/closes repeatedly without terminal corruption, duplicate event loops, lost focus, or leaked goroutines. Keyboard exit and mouse exit (where supported) are equivalent. Resize does not overwrite the footer. Add focused adapter/layout tests where the installed tcell version provides a simulation screen.

### Increment 2 — F3 read-only file viewer

- [x] Read-only file viewing, bounded reads, and literal search (`e115fb5`).

**Scope:** deliver useful F3 viewing with SEARCH and EXIT.

- Connect both F3 keyboard dispatch and its existing commander button to one open-viewer action. Validate the selection and reject directories with a clear message.
- Read through the existing file-access path with a configurable byte limit. Proposed initial default: 4 MiB, with an explicit error for oversized files rather than silently truncating them. Do not rely solely on stat length; generated files may report zero length.
- Reject unsupported binary data (e.g. embedded NUL or invalid UTF-8) with a clear message. Do not modify or silently normalize the source bytes.
- Audit every mutating input path: printable text, paste, delete/backspace, cut, undo/redo, replacement, mouse editing and library command shortcuts. Prefer an explicit read-only facility; otherwise allowlist safe navigation/search actions and use a separate search input dialog. Assert that buffer content cannot change and saving is inaccessible.
- Implement search, next/previous match, and navigation using library facilities where supported. Start with literal search; regex is optional. If a secondary function is not implemented, omit its footer label.
- Avoid blocking the UI indefinitely on stream-like files. Where reads cannot be canceled safely on Plan 9, refuse known special paths by default and document limitations; do not leak background readers.

**Acceptance:** F3 opens a UTF-8 file, supports scrolling, searching and closing, and leaves the original bytes unchanged after attempted mutation. Empty files, invalid selections, unreadable paths, binary files and oversized files fail or display appropriately. Verify both keyboard and footer mouse routes.

### Increment 3 — F4 editing and dirty-state management

- [x] In-memory editing, dirty-state tracking, and discard confirmation (`1c98351`).

**Scope:** editable in-memory session, with saving deferred until increment 4.

- Connect F4 keyboard and button dispatch to the same page in edit mode. Reject unsupported or special files. Use existing permission checks where meaningful; surface actual filesystem errors on attempted writes later.
- Enable insertion, deletion, selection, paste, undo/redo, navigation and search using the library's supported APIs. Implement replace only if library support is verified.
- Track modified state from buffer changes, preferably using native revision tracking or comparison to the loaded baseline. Undoing back to original content should clear dirty state where practical.
- Add an exit confirmation when modified. Until save is implemented, offer Discard and Cancel only and do not show SAVE as a working action.
- Preserve tabs, UTF-8, newline convention and final-newline state where supported. Identify and reject unsupported round-trip cases rather than silently corrupting them.

**Acceptance:** edits remain in memory; original files are unchanged. Dirty status updates, Cancel retains edits, Discard restores the commander, and read-only F3 remains protected. Test multibyte characters, empty buffers, and undo/redo.

### Increment 4 — Save and conflict protection

- [x] Safe saves and conflict protection on supported filesystems (`f527513`). The initial implementation refused Plan 9 and mounted 9P replacement. The follow-up below adds 9front saves.

**Scope:** complete F4 with working SAVE and safe exit behavior.

- Implement one save service used by F2, Ctrl+S, footer mouse click, and the exit dialog. Do not invoke an uncontrolled editor-library save path.
- Use the exact original path and namespace context. Compare current file identity/content or available metadata to the load baseline before writing. Detect external modifications or replacement; refuse overwrite by default and keep edits available. Document that optimistic checking is not an atomic compare-and-swap.
- Prefer a same-directory temporary file and replacement only where supported and where ownership, permissions, file identity and server semantics are acceptable. Do not assume Unix rename-over-existing semantics on Plan 9/9P. Never remove the original first as an implicit fallback.
- If safe replacement is unsupported, report the limitation. Any in-place truncate/write mode must be an explicit, separately reviewed policy acknowledging partial-write risk; never silently fall back to it. Avoid editing special files and devices through this path.
- Check all write, close, and replacement errors; clean up temporary files when safe. Preserve dirty state on failure. Reset baseline only on successful save.
- Exit dialog offers Save / Discard / Cancel. Save-and-exit closes only on successful save. Refresh the file panel after successful changes without losing selection unnecessarily.
- Enable the footer SAVE action and test all routes. Do not include SAVE in F3.

**Acceptance:** normal file save succeeds on supported filesystems, preserves expected bytes and permissions, and survives reopen. Simulated write failures and external modifications retain the unsaved buffer. Unsupported replacement semantics fail safely. No accidental writes from F3. Test failure paths with injectable filesystem operations when practical.

### Increment 5 — Syntax coloring and navigation polish

- [x] Embedded syntax highlighting, line numbers, and go-to-line (`3315f4e`). Plan 9 rc uses plain text.

**Scope:** grammar and theme integration for both modes.

- Use the editor's bundled or documented grammar/runtime resources; verify asset licensing and whether they are embedded or require installation. Prefer self-contained binaries without runtime downloads.
- Select syntax based on filename, extension and optionally shebang; use plain text when no suitable grammar is available.
- Prioritize Go, rc shell scripts where a grammar exists, C, Python, JSON, YAML, TOML, Markdown, INI and plain text. Do not claim rc syntax support until verified; POSIX shell highlighting is not equivalent to rc.
- Make colors legible in limited-color terminals and usable without color. Ensure search/selection highlights remain distinguishable. Add line numbers, horizontal scrolling or wrapping and go-to-line where the library supports them.
- Complete and document footer actions, including REPLACE in editor mode if supported. Maintain consistent keyboard and mouse dispatch.

**Acceptance:** representative files display appropriate highlighting in both modes, unknown extensions fall back gracefully, and highlighting does not change buffer bytes. The application works without network access or external syntax downloads. Navigation works at normal and narrow sizes.

### Increment 6 — 9front validation and release readiness

- [x] Native 9front validation, `vt` fixes, performance measurements, and release documentation (`689f654`). See [validation results](viewer_editor_validation.md) for the test environment and terminal limits.

**Scope:** real-system tests, performance checks and documentation.

- Run on actual 9front using the intended `vt` setup (including `vt -x` if supported by the environment). Test from drawterm/rio where applicable. Cross-build alone is insufficient.
- Validate function keys, Escape, cursor movement, Unicode, paste, mouse footer clicks when available, and window resizing. Explicitly record unsupported terminal capabilities and ensure keyboard-only alternatives remain usable.
- Test ordinary local files and representative mounted 9P filesystems. Verify save semantics rather than extrapolating from macOS/Linux. Test a nonwritable file, external modification, and an unsupported/special file.
- Test repeated page opens/closes and files near the size limit. Record load/search latency and memory observations, including terminal size and test file size; avoid unmeasured performance claims.
- Update README/keybindings and dependency/license notices. Document limits, supported formats, save policy and known 9front restrictions.

**Acceptance:** automated tests and target builds pass; manual 9front results are recorded. No regressions in commander navigation and existing F-key actions. Any unresolved native-runtime issue is a release blocker for claims of 9front support.

## 6. Regression checklist

- [x] Existing commander F2/F5–F10 behavior remains unchanged outside the viewer/editor page.
- [x] F3/F4 dispatch through both keyboard and clickable footer buttons in terminals that forward mouse events.
- [x] Viewer cannot mutate the buffer or write files, including through paste and library shortcuts.
- [x] Viewer/editor footer stays visible during scrolling, resizing and focus changes.
- [x] SEARCH and EXIT are functional. SAVE is available in the editor on supported filesystems.
- [x] Closing restores active panel, selection and focus.
- [x] Unsaved changes cannot be discarded without an explicit choice.
- [x] Failed saves preserve the original where the save policy guarantees it, and always retain the user's in-memory edits.
- [x] No silent newline, encoding or binary-data conversions.
- [x] Unknown syntax and limited terminal colors degrade gracefully.
- [x] Plan 9 cross-build and real 9front smoke tests are distinguished and documented.

- [ ] Full-width CJK characters preserve column alignment in native `vt`.
- [ ] Repeat interactive validation in the original UTM guest when Drawterm responds. Native rio checks passed on the isolated copy.

## 7. Agent execution protocol

Implement one increment at a time. Before coding, inspect existing files and report the proposed touched files and relevant API signatures. Reuse project conventions; add regression tests alongside changes. Do not overwrite unrelated working-tree changes. Do not commit or push unless explicitly requested.

At the end of each increment, report:

1. Files changed and behavior implemented.
2. Dependency/version changes and the reason for each.
3. Tests and builds actually run, with results.
4. Manual checks still required (especially on 9front).
5. Deviations, unresolved blockers, risks, and decisions not specified here.
6. Whether acceptance criteria are met and whether the next increment is ready.

Stop after the requested increment for review. If a prerequisite fails, report the precise failure and propose a minimal remedy; do not silently replace the editor, disable safety checks, or expand scope. When providing manual shell instructions, use no more than three commands at a time.

## 8. References

- 9ofm: https://github.com/mushkevych/9ofm
- Editor: https://github.com/malivvan/editor
- cview: https://codeberg.org/tslocum/cview
- tcell: https://github.com/gdamore/tcell

## 9. Decisions requiring verification

This plan proposes a shared editor engine for F3/F4, full-screen pages, scoped function-key bindings, a 4 MiB initial file limit, and conservative save behavior. These are design defaults, not verified requirements of the repository. The exact editor API, pinned dependency compatibility, read-only enforcement, syntax asset handling and 9front runtime/save support must be established in the increments above. The plan does not assert that the candidate library currently builds or runs on 9front.


## Follow-up — Recoverable 9front saves

F2, Ctrl+S, the footer Save action, and Save on exit now use the F6 Replace
backup and journal flow on 9front. The editor verifies the staged bytes
and checks the original file and parent again before replacement. A
verified publication updates the editor baseline even when recovery
cleanup leaves a warning. Failed or uncertain saves retain the edited
buffer. See the README for mount eligibility and recovery behavior.
