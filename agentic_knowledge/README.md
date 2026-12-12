# 9ofm project knowledge

Use the [main README](../README.md) for user-facing behavior, build commands, and the native 9front runner.

## Components

| Area | Guide |
| --- | --- |
| File operations | [Selection, rename, copy, move, replace, and recovery](components/file-operations/file-operation-safety.md) |
| File search | [Traversal, result identity, and worker lifecycle](components/file-search/file-search.md) |
| Namespaces | [Inspection, live attachment, and reconstruction criteria](components/namespaces/process-namespaces-and-exports.md) |
| Terminal UI | [Pane navigation, layout, Graphite, and terminal behavior](components/terminal-ui/terminal-ui-and-panes.md) |
| Viewer and editor | [Bounded document reads, edit state, and save backends](components/viewer-editor/viewer-and-editor.md) |

## Operational

| Record | Evidence |
| --- | --- |
| File operations | [Implementation and recovery checks](operational/file-operations.md) · [9front review and regressions](operational/9front-file-operation-review.md) |
| File search | [Implementation, performance, and interactive validation](operational/file-search.md) |
| Namespaces | [Implementation and attachment checks](operational/namespaces.md) · [Reconstruction probe](operational/namespace-reconstruction.md) |
| Terminal UI | [Native and mock terminal validation](operational/terminal-ui.md) |
| Viewer and editor | [Native terminal behavior, save checks, and performance](operational/viewer-editor.md) |

## Project

- [Architecture](project/architecture.md)
- [Engineering guardrails](project/engineering-guardrails.md)
- [Verification and evidence](project/validation.md)
- [Deferred release fixes](project/deferred-release-fixes.md)
- [Drawterm setup on macOS and UTM](project/drawterm.md)
- [Publish and browse a namespace export](project/publish-namespace-export.md)
- [Reproduce native search performance measurements](project/search-performance.md)

Update component guides when behavior or an invariant changes. Keep tested revisions, observed failures, and measurements in operational records. Put shared requirements and reusable procedures in project guides. Label unverified proposals and carry forward only those with a clear decision or acceptance condition. The original tracked implementation plans remain available in Git history at `094996b`.
