# 9front file-operation review and regressions

The review used a disposable 9front AMD64 guest in QEMU. The five reported defects are resolved and have regression coverage.

| Finding in the original build | Fix and regression |
| --- | --- |
| F6 reported success at the wrong path when two unions shared an upper layer and had distinct lower directories. The file moved within the source union's lower layer. | `72547ff` rejects an unsafe move through equal parent identities under different paths. [Union and alias fixtures](../../fileops/move_plan9_test.go) |
| F2 could rename a lower-layer file to a name visible in an upper layer. The backing directory accepted the rename and the upper entry hid the renamed file. | `21d548f` adds a visible destination check before the native rename. [Collision fixtures](../../fileops/rename_plan9_test.go) |
| F8 could capture and delete a replacement installed between listing the pane and opening confirmation. | `9c8eb1c` captures the listed entry identity and compares it before confirmation. [File operation tests](../../commander/file_operations_test.go) |
| The editor offered Save on a same-mount file bind. Backup rename then failed with `is a mount point` and the original survived. | `3f66adc` checks direct mount targets at open and during save. [Editor native tests](../../commander/model/editor_file_plan9_test.go) |
| Enter on a regular file reset the selected row and scroll offset, usually to the parent entry. | `e198ec2` returns before resetting the view on a regular file. [Navigation test](../../commander/controller/file_panel_test.go) |

All nine native suites passed after these fixes. The macOS race suite and Plan 9 AMD64 vet and build also passed. The shared runner introduced in `094996b` subsequently passed all nine native suites locally using the downloaded 9front AMD64 release image. [Current native procedure](../../README.md#native-9front-tests)

The review left a separate validation question about Replace through two unions with a shared first layer. That variant remains unverified. The component guides describe it alongside the limits on atomicity and concurrent changes. [Open Replace validation](../components/file-operations/file-operation-safety.md#open-validation) · [Viewer and editor](../components/viewer-editor/viewer-and-editor.md)
