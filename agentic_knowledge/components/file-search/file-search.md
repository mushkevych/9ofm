# File search

F11 finds file and directory names in one active filesystem context. Glob, literal substring, and regular expression match the basename. The filesystem session supplies the logical root, native path policy, and context ID. The search engine traverses the session, the controller owns one cancellable worker and a bounded result queue, and the application and view handle navigation, selection, sorting, and action routing. [User controls](../../../README.md#file-search) · [Engine](../../../filesearch) · [Worker](../../../commander/controller/file_search.go) · [Results UI](../../../commander/file_search.go)

## Traversal and result identity

- Apply system-tree exclusions unless explicitly enabled. Skip recursive symlink descent on hosts that support symlinks. On Plan 9, track directory identity along the ancestor chain to cut cycles while keeping reachable aliases searchable.
- Respect visible union order when the same name occurs in multiple layers. Preserve context, logical full path, and filesystem identity for each result.
- Enforce limits before collecting unbounded state. Current limits are 128 directory levels, one million entries, 100,000 directories and 100,000 retained results. Keep partial results and report limits or traversal errors explicitly. Attached 9P helpers can read a complete directory before engine limits apply.
- Revalidate the result in its originating context before locating, opening, or mutating it. Retire results when their context is detached. Route mutations through the shared file-operation primitives and guard against active, stale, or read-only selections. [Namespace policy](../../../filesearch/policy.go) · [Session revalidation](../../../commander/model/filesystem.go) · [Search operations](../../../commander/controller/search_operations.go)

## Cancellation and future changes

Cancellation releases an enqueue wait and is observed between filesystem requests. An in-flight native namespace call can keep the worker in Cancelling. The attached 9P helper has a 10-second timeout on active exchanges and shares its request gate with pane reads. Preserve UI responsiveness and context isolation while a worker drains or a session closes. [Worker](../../../commander/controller/file_search.go) · [Attachment helper](../../../commander/namespace_export_plan9.go)

Content search needs an explicit read policy for synthetic entries, blocking reads, encoding, and size limits. Full-path matching, metadata filters, and a reusable virtual panel are candidates for separate work. Extract shared panel behavior when another consumer exercises the same contract. [Operational log](../../operational/file-search.md) · [Performance runbook](../../project/search-performance.md)
