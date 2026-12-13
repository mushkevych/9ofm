# File operations

The controller captures the selected entry, its identity, and its filesystem context. The `fileops` package owns filesystem mutations, staging, verification, progress phases, and recovery. Pane and Search Results actions share these primitives. Attached exports disable mutation. [Pane dispatch](../../../commander/controller/fxx.go) · [Search dispatch](../../../commander/controller/search_operations.go) · [File operations](../../../fileops/operations.go)

## Native behavior

| Operation | Safety boundary |
| --- | --- |
| Rename within a parent | Plan 9 uses a name-only `wstat`. Check the destination in the visible namespace and retain the backing server's collision check. Verify the published name resolves to the source entry. |
| Copy | Create exclusively. Stage directory trees before publication and reject unsupported entries or boundaries. |
| Move | Use a native rename where eligible. Equal parent identities through different paths can describe different unions, so they cannot justify rewriting the destination through the source parent. A staged move verifies publication and checks the source again before removal. |
| Replace | F6 opens a separate confirmation when both paths name distinct regular files. On Plan 9, refuse distinct parent paths with the same identity before creating a backup or journal. Publish exclusively and check the requested destination's identity before recording publication. Restore the backup only when the original name is available. |
| Delete | Compare the listed entry with the current entry when opening the dialog and verify identity again at confirmation. Refresh a stale pane and require a new selection. |

On 9front, entry identity includes server type, device, and QID path. A union can expose a different entry under the same name without changing the visible parent's identity. Namespace lookups and backing-server mutations are separate operations. Claims of atomic collision checks across union layers need a kernel or server guarantee. [Plan 9 rename](../../../fileops/rename_plan9.go) · [Move](../../../fileops/move.go) · [Replace](../../../fileops/replace.go) · [Pane identity](../../../commander/model/file_info.go)

## Interruption and recovery

Cancel at filesystem step boundaries. Before publication, clean up artifacts still owned by the operation. After publication, preserve verified copies and report the phase and retained paths if source removal or cleanup fails. Inspect recovery entries in the original namespace and verify identities before acting. Directory merges and replacement of a directory are outside the supported operation set. [Recovery procedure](../../../README.md#replacing-an-existing-file)

The Search Results batch error dialog previews at most three entry failures. **Recovery details** lists all entries with retained paths and both endpoints of any Move that reports an error after a mutation. Cancellation preserves the details gathered so far. Press **Esc** to return to the summary.

On 9front, a staged regular-file move requires an eligible entry on its parent's mount. Its copy preserves bytes, permissions and modification time within the documented policy. The editor shares the replacement journal and additionally verifies owner and group. [Move eligibility](../../../fileops/move_plan9.go) · [Plan 9 editor save](../../../commander/model/editor_file_plan9.go)

Regression coverage should assert both visible paths and backing-layer identities when a native union is involved. Exercise collisions, stale selection, partial failure, and retained recovery paths with disposable fixtures. [Native test procedure](../../../README.md#native-9front-tests) · [9front review](../../operational/9front-file-operation-review.md) · [Operational log](../../operational/file-operations.md)
