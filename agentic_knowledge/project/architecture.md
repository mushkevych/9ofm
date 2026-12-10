# Project architecture

9ofm is a dual-pane file manager for Plan 9 and 9front. Linux and macOS share the host UI and eligible local operations. Keep platform-specific filesystem, process, and terminal capabilities behind their owning packages and build constraints.

| Boundary | Responsibility |
| --- | --- |
| Entry point and terminal adapter | Parse startup options, initialize the terminal, translate native 9front terminal capabilities, and restore the terminal on exit. [Entry point](../../main.go) · [Plan 9 adapter](../../terminal_plan9.go) |
| Application | Own the active context and both panes, operate the UI event loop, and route focus, modal input, and cross-pane actions. [Application](../../commander/application.go) |
| Controllers and views | Controllers capture selection and coordinate workers. Views render state and offer shared themed UI controls. [Controllers](../../commander/controller) · [Views](../../commander/view) |
| Filesystem model | Resolve logical paths within a session, retain native entry identities, and own file read and editor save eligibility. [Filesystem model](../../commander/model/filesystem.go) |
| Filesystem operations | Own native rename, staged transfer, verification, progress, journaling, and recovery. [File operation package](../../fileops) |
| Search | Traverse a rooted session using namespace-aware policy and produce bounded, context-tagged results. [Search engine](../../filesearch) |
| Native namespace integration | Inspect process records and attach a read-only live export in a private helper namespace. The publisher can run from a cooperating process's namespace. [Attachment](../../commander/namespace_export_plan9.go) · [Publisher](../../cmd/9ofm-export) |

## Direction for changes

Keep logical namespace paths and native identities together at filesystem and worker boundaries. Treat transport paths as private to the relevant session. Let the UI event loop commit coherent pane or page updates, with slow traversal, transfer, and attach work owned by their existing workers. Preserve the current separation between namespace inspection and filesystem access.

Extend the existing operation and session contracts when adding consumers. Keep atomicity, durability, interruption, and recovery guarantees specific to the platform and operation. Admit new platform capabilities when native tests demonstrate their behavior. [Engineering guardrails](engineering-guardrails.md) · [Component guides](../README.md#components)
