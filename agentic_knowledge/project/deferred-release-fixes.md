# Deferred release fixes

## Pane Delete leaves the opposite pane stale

F8 Delete from the file manager refreshes only the source pane. If both panes show the same directory, the opposite pane still lists the removed entry. [Pane Delete](../../commander/controller/fxx.go)

- [ ] Refresh both affected panes while preserving selection where possible. Verify that deleting from either pane removes the row from both when they show the same directory.

## Raising the viewer limit disables F3 on attached exports

When `9OFM_VIEW_MAX_BYTES` exceeds 4 MiB, attached read-only 9P exports reject every viewer request. [Export viewer](../../commander/namespace_export_plan9.go) · [Viewer setting](../../README.md#viewer-and-editor)

- [ ] Cap the effective export viewer limit at 4 MiB and document it alongside the setting. Verify that under-limit export files still open with a higher configured limit, files above the export cap are refused, and smaller configured limits still apply.
