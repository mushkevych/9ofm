# Deferred release fixes

## Search batch operations can hide recovery paths

Batch Copy and Move show only the first three per-entry errors and discard the `Retained` paths from individual operations. If a later operation leaves a staged or partially published entry, the summary can omit the path the user needs to inspect. [Batch operations](../../commander/controller/search_operations.go)

- [ ] Carry retained paths through the batch and make them accessible in the completion UI even when its error preview is capped. Verify a cleanup or publication failure after the first three errors.

## Pane Delete leaves the opposite pane stale

F8 Delete from the file manager refreshes only the source pane. If both panes show the same directory, the opposite pane still lists the removed entry. [Pane Delete](../../commander/controller/fxx.go)

- [ ] Refresh both affected panes while preserving selection where possible. Verify that deleting from either pane removes the row from both when they show the same directory.

## Raising the viewer limit disables F3 on attached exports

When `9OFM_VIEW_MAX_BYTES` exceeds 4 MiB, attached read-only 9P exports reject every viewer request. [Export viewer](../../commander/namespace_export_plan9.go) · [Viewer setting](../../README.md#viewer-and-editor)

- [ ] Cap the effective export viewer limit at 4 MiB and document it alongside the setting. Verify that under-limit export files still open with a higher configured limit, files above the export cap are refused, and smaller configured limits still apply.
