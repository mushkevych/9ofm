# Viewer and editor

F3 and F4 share an application page with a scoped input adapter over the existing editor dependency. Viewer mode permits read-only navigation and literal search. Editor mode owns the dirty buffer and explicit save or discard decisions. Closing the page restores the originating pane and selection. Search Results routes through the same entry point after revalidation. [Application page](../../../commander/editor_page.go) · [View page](../../../commander/view/editor_page.go) · [User controls](../../../README.md#viewer-and-editor)

## File and save boundaries

- Bound reads before starting editor work. Preserve original encoding and line endings within the supported text policy. Reject unsafe file types and known synthetic or control paths. Ordinary-looking entries from 9P can still block. Explicit reads from attached exports go through the bounded attachment helper.
- Keep save decisions in the filesystem model. Compare the loaded identity, relevant metadata and content snapshot before replacing. Retain modified text on conflicts, unsafe destinations, and unverified publication. Carry forward a verified save baseline even when cleanup reports a recovery warning.
- On 9front, stage and verify a sibling file, then use the shared backup and recovery journal flow. Confirm the parent and original again before publication. Save is unavailable for direct bind or mount targets, including same-filesystem binds. Recheck before backup because a bind can appear after the file is opened. Attached read-only exports remain ineligible. [Read model](../../../commander/model/viewer_file.go) · [Save model](../../../commander/model/editor_file_plan9.go) · [Replacement contract](../file-operations/file-operation-safety.md)

Use native 9front fixtures for save, conflict, and mount boundaries. Use mock terminal tests to check modal routing, dirty-state decisions, and rendered cells. Earlier native `vt` validation observed a full-width CJK alignment issue. Reproduce it against the current build when working on terminal text rendering. [Validation record](../../operational/viewer-editor.md)
