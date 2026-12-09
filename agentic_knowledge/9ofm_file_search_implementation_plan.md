# 9ofm — File Search Implementation Plan

## 1. Objective and scope

Implement a namespace-aware filename and directory-name search facility for 9ofm, invoked through **F11 — Search**, with a dedicated, full-width **Search Results** panel.

The results panel is a virtual collection of filesystem entries rather than an ordinary directory listing. Its entries may originate from different directories and mounted filesystems within the selected filesystem context. Every result must retain its complete namespace-visible absolute path and its originating filesystem context, independently of how the path is rendered on screen.

Reuse the existing filesystem abstractions, namespace attachments, `fileops` package, viewer/editor, UI event loop, Graphite theme and ActionBar. The primary target is native Plan 9 / 9front. Other supported platforms must retain existing functionality and fail safely where a Plan 9-specific capability is unavailable.

### Scope of the initial implementation

- Search files and directories by basename using glob, literal or regular-expression matching.
- Search recursively or within a single directory, with explicit traversal safeguards.
- Stream results into a dedicated panel without blocking the UI.
- Preserve partial results after cancellation and recoverable failures.
- Navigate to, view, edit, select and operate on search results through existing commander functionality.
- Support terminal dimensions of at least 80×36, with 120×48 as the reference layout and scalable intermediate and larger dimensions.

File-content searching, filesystem indexing, persistent search history and searches across multiple independent filesystem contexts are outside the initial scope.

## 2. User interface

### 2.1. Search configuration dialog

Pressing F11 opens the search configuration dialog. On first invocation, initialize the search root to the active commander panel's directory. The search is bound to that panel's filesystem context. Reopening the dialog from the results panel should prepopulate the previous query.

```text
┌──────────────────────────── File Search ────────────────────────────┐
│ Search in:         /usr/glenda/src                                  │
│ File name pattern: *.go                                             │
│                                                                     │
│ Match mode:        (*) Glob   ( ) Literal   ( ) Regex                │
│                                                                     │
│ [x] Include subdirectories                                         │
│ [x] Case sensitive                                                 │
│ [x] Include files                                                  │
│ [x] Include directories                                            │
│ [x] Include hidden entries                                         │
│ [ ] Include system and device trees                                │
│                                                                     │
│                  [ Start Search ]    [ Cancel ]                     │
├─────────────────────────────────────────────────────────────────────┤
│ Enter Start              Tab Next field                 Esc Cancel │
└─────────────────────────────────────────────────────────────────────┘
```

| Parameter | Default |
|---|---|
| Search root | Active panel directory |
| Pattern | `*` |
| Matching mode | Glob |
| Recursive search | Enabled |
| Case sensitive | Enabled |
| Include files | Enabled |
| Include directories | Enabled |
| Include hidden entries | Enabled |
| Include system/device trees | Disabled |
| Follow symbolic links | Disabled; no initial UI control required |

Case-sensitive matching and inclusion of hidden entries are intentional defaults for a Plan 9-oriented file manager. Hidden-entry filtering, when enabled, applies to names beginning with a dot and prunes hidden subdirectories; it does not implicitly exclude an explicitly chosen hidden search root.

Validate the root, matching expression and entry-type selection before traversal. Invalid input should remain in the dialog with an actionable error. Potentially blocking root validation must execute outside the UI event loop. Cancelling the dialog must not discard previous search results.

### 2.2. Search Results panel

Display the results in a full-width panel, not in one half of the commander. Preserve the original dual-panel state when opening or closing the search view.

Conceptual layout (Graphite theme, shared ActionBar):

```text
┌──────────────────────────── Search Results ────────────────────────────────────────────────────────────────────────┐
│ Root: /usr/glenda/src   Pattern: *.go   Context: Local namespace                         5 matches | Completed     │
├──────┬─────────────────────────────────────────────────────────────────────────────────┬──────────┬────────────────┤
│ Type │ Full Path                                                                       │     Size │ Permissions    │
├──────┼─────────────────────────────────────────────────────────────────────────────────┼──────────┼────────────────┤
│ F    │ /usr/glenda/src/9ofm/main.go                                                     │     4.2K │ 644            │
│ F    │ /usr/glenda/src/9ofm/commander/model.go                                          │     8.1K │ 644            │
│ F    │ /usr/glenda/src/9ofm/fileops/copy.go                                             │     6.3K │ 644            │
│ F    │ /usr/glenda/src/tools/main.go                                                    │     1.8K │ 644            │
│ F    │ /usr/glenda/src/tools/parser.go                                                  │    12.4K │ 644            │
│      │                                                                                 │          │                │
├──────┴─────────────────────────────────────────────────────────────────────────────────┴──────────┴────────────────┤
│ Selected: /usr/glenda/src/9ofm/main.go                                                                              │
│ 5 matches | 42 directories | 381 entries | 0 errors                                                                 │
├────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┤
│ F2 Rename  F3 View  F4 Edit  F5 Copy  F6 Move  F8 Delete  F9 Sort  F10 Back  F11 Search                              │
└────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

The mockup illustrates the layout rather than imposing exact column widths, borders or permissions formatting. Use the existing Graphite palette and ActionBar components, including the project's high-contrast footer foreground. The ActionBar must span the entire available terminal width.

Requirements:

- Display full absolute paths for files and directories; retain the complete underlying path even when the available width requires clipping.
- Support horizontal scrolling for exceptionally long paths and show the selected entry's path in the status area. Use the original path, not rendered table text, for operations.
- Support sorting by basename, full path, size, modification time and entry type. Use a deterministic path-based tie-breaker.
- Preserve cursor and selection by result identity when sorting or receiving additional result batches.
- Support keyboard navigation and mouse scrolling where the terminal supports them.
- Support multi-selection and incremental result delivery.
- Display search root, pattern, filesystem context, status, match count, scanned directories/entries and error count.
- Preserve the results and selection when returning to the commander or opening the viewer/editor.
- Scale to terminal dimensions from 80×36 to 120×48 and larger. Prioritize the path column at narrow widths; hide optional metadata columns before sacrificing path width.
- Do not rebuild or redraw the entire result collection for every individual match. Batch UI updates and use efficient row rendering for large result sets.
- Render control characters in filenames safely, without altering the actual path used for filesystem operations.

### 2.3. Keyboard actions

| Key | Action | Behavior |
|---|---|---|
| Enter | Navigate | Open the containing directory and select the matching entry in the originating commander pane. This applies to directory matches as well as file matches. |
| F2 | Rename | Rename the selected entry at its original location. |
| F3 | View | Open the selected file in the existing viewer. |
| F4 | Edit | Open the selected file in the existing editor, subject to existing restrictions. |
| F5 | Copy | Copy selected entries to the opposite commander pane. |
| F6 | Move | Move selected entries to the opposite commander pane. |
| F8 | Delete | Delete selected entries from their original locations after confirmation. |
| F9 | Sort | Configure result sorting. |
| F10 | Back | Return to the commander while retaining the session. |
| Esc | Cancel / Back | Request cancellation while searching; otherwise return to the commander. |
| F11 | Search | Open a new search dialog, prepopulated with the previous query when invoked from results. |
| Ctrl+F11 | Results | Reopen the last Search Results panel. |
| Insert | Select | Toggle selection of the current entry. |
| Ctrl+A | Select all | Select all currently displayed results. |

Verify key compatibility with existing commander bindings and native 9front terminal input. In particular, provide a discoverable fallback for reopening results if Ctrl+F11 cannot be generated by the terminal. Do not silently override an unrelated global shortcut. These bindings are proposed defaults, except F11 which is a project requirement.

Results persist in memory until replaced by a new search, explicitly cleared or invalidated by closure of their filesystem context. Leaving the results panel with F10 does not cancel a running search. Display the ongoing search state when reopening it. Confirm replacement of a running search and ensure its worker is stopped before starting another.

For Copy and Move, the destination defaults to the current directory of the commander pane opposite the originating pane. Show the resolved destination and context in the operation confirmation; do not infer the destination from the selected result's parent directory.

## 3. Architecture

Introduce a dedicated `filesearch` package, conceptually similar to `fileops`. Keep search traversal, matching and result generation independent of `tcell`, `cview` and UI widgets.

Proposed organization (adapt to the actual repository structure):

```text
9ofm/
├── commander/
│   ├── controller/     # Search session lifecycle and operation dispatch
│   ├── model/          # Virtual result collection and selection
│   └── view/           # Search dialog and results panel
├── fileops/            # Existing shared operation engine
└── filesearch/         # New UI-independent search engine
    ├── search.go       # Search orchestration
    ├── query.go        # Query configuration and validation
    ├── matcher.go      # Pattern matching
    ├── walker.go       # Filesystem traversal
    ├── result.go       # Results, progress and completion state
    ├── policy.go       # Traversal restrictions
    └── *_test.go       # Automated tests
```

These filenames and directories describe responsibilities, not a mandate to create a separate file for every abstraction. Inspect the checked-out code before deciding exact package boundaries.

```mermaid
flowchart TD
    UI[Commander UI: search dialog and results panel] --> C[Search controller: lifecycle, selection, dispatch]
    C --> S[filesearch: walk, match, filter, stream]
    C --> O[Existing fileops, viewer and editor]
    S --> FS[Existing filesystem-context abstraction]
    O --> FS
    FS --> L[Local namespace]
    FS --> A[Attached 9P filesystem]
```

### Responsibilities

| Component | Responsibility |
|---|---|
| `filesearch` | Query validation, matching, traversal policy, cycle detection, streaming results and progress. |
| Search controller | Search session identity, worker ownership, cancellation, context lifetime, result dispatch and terminal status. |
| Results model | Collection, sorting, selection, cursor identity, result invalidation and refresh. |
| UI | Configuration dialog, virtual panel, status, ActionBar and input handling. |
| Existing filesystem abstraction | Namespace-aware enumeration, metadata, path handling and identity. |
| Existing `fileops`, viewer and editor | Shared operations on correctly resolved filesystem entries. |

Prefer reusing existing operation entry points. If they assume a common parent directory, refactor them to accept explicit source entries containing their paths and filesystem contexts. Avoid implementing a second copy/move/delete engine.

## 4. Search data model

A search result is not merely a filename or even an absolute path. In Plan 9, it is a path within a particular filesystem context.

Conceptual Go data model:

```go
package filesearch

import "io/fs"

type MatchMode uint8

const (
    MatchGlob MatchMode = iota
    MatchLiteral
    MatchRegex
)

type SearchQuery struct {
    Root                string
    Pattern             string
    Mode                MatchMode
    Recursive           bool
    CaseSensitive       bool
    IncludeFiles        bool
    IncludeDirectories  bool
    IncludeHidden       bool
    IncludeSystemTrees  bool
}

type SearchResult struct {
    ContextID string
    FullPath  string
    Info      fs.FileInfo
}
```

Adapt these illustrative definitions to the existing filesystem-context identifiers, metadata abstractions and path handling. The session must retain the originating filesystem context, query and pane identity. The context identifier must not be reused in a manner that permits old results to resolve against a new attachment.

For example, the following can refer to different objects:

| Context | Full path |
|---|---|
| Local namespace | `/usr/glenda/main.go` |
| Attached namespace A | `/usr/glenda/main.go` |

### Identity and invariants

- Preserve a namespace-visible absolute path, rather than a path relative to the search root, host-local alias or temporary mount path.
- Use the filesystem context and full path as the result's logical identity. Retain a reliable object identifier where available for stale-entry detection.
- Never resolve an attached-context path against the local namespace as a fallback.
- Never truncate, case-fold or otherwise alter a stored path for presentation or matching purposes.
- Preserve distinct namespace-visible aliases. Do not globally deduplicate results by inode or QID alone.
- Treat metadata from the search as a snapshot, not proof that the same object still exists.
- Revalidate entries before operations, especially destructive ones. If the object disappeared or was replaced, report the stale result and require the appropriate refresh or confirmation rather than operating on the replacement silently.
- Do not operate on results from a detached or invalidated filesystem context.
- Keep result selection, search counters, completion reason and retained error details separate from the immutable query.

Use backend-aware path operations: Plan 9 and 9P paths use slash semantics; host-local backends may need `path/filepath`. Do not apply host-native path conversions to 9P paths.

## 5. Pattern matching

Support three modes using the Go standard library. Match the basename by default, while retaining the full path in every result.

| Mode | Example | Behavior |
|---|---|---|
| Glob | `*.go` | Names ending in `.go`. |
| Glob | `test_*.py` | Names beginning with `test_` and ending in `.py`. |
| Glob | `[a-z]*.c` | Names beginning with a lowercase letter and ending in `.c`. |
| Literal | `config` | Names containing `config`. |
| Regex | `\.(go\|c\|h)$` | Names ending in one of the selected extensions. |
| Regex | `^README(\..*)?$` | README with an optional extension. |

- Use `path.Match` for case-sensitive basename glob matching, `regexp` for regular expressions, and `strings` for literal substring matching. For case-insensitive matching, define and test consistent Unicode behavior, including glob character classes and regex case folding.
- Validate and prepare the matcher once per query; compile regular expressions once, not per entry.
- Glob matching applies to the complete basename; literal matching is substring-based; regex matching follows Go's standard unanchored behavior unless the user supplies anchors.
- Apply the same matching rules to files and directories.
- A nonmatching directory must still be traversed when recursion is enabled, unless excluded by the traversal policy.
- Search children of the root; the root itself is not a result.
- Reject malformed patterns and a query with both entry-type filters disabled.
- Do not introduce external dependencies on `find`, `grep`, `fd`, `ripgrep` or third-party search libraries.

A future enhancement may introduce an explicit **Match full path** option. It is not part of this implementation.

## 6. Plan 9 / 9front traversal safety

Plan 9 namespaces may include device interfaces, process filesystems, remote file servers, synthetic filesystems, union directories and bind arrangements. A recursive traversal of `/` cannot be assumed safe, finite or responsive.

### 6.1. Default traversal policy

| Namespace tree | Default traversal |
|---|---|
| `/usr` | Allowed |
| `/sys` | Allowed |
| `/lib` | Allowed |
| `/bin` | Allowed |
| `/tmp` | Allowed |
| `/mnt` | Allowed, subject to traversal safeguards |
| `/dev` | Excluded |
| `/proc` | Excluded |
| `/net` | Excluded |
| `/net.alt` | Excluded |
| `/srv` | Excluded |
| `/env` | Excluded |
| `/fd` | Excluded |

These paths are illustrative defaults for Plan 9 / 9front, not a guarantee that all other trees are safe. Synthetic or remote filesystems can be mounted under any ordinary path. The policy must apply to namespace-visible paths and be specific to the applicable backend and operating system.

- Centralize and test the policy; do not scatter path exclusions throughout the walker.
- Compare paths on component boundaries (`/dev` excludes `/dev/...`, not `/developer`).
- Require explicit opt-in to traverse an excluded tree, including when it is the search root.
- Apply platform-appropriate defaults on other operating systems; do not blindly reuse Plan 9 exclusions.
- Excluded subtrees must not be enumerated. Report policy skips separately from traversal errors.
- System-tree opt-in relaxes exclusions, not cycle checks, context checks or resource limits.

### 6.2. Cycles, union directories and filesystem identity

- Detect ancestor cycles when the backend exposes trustworthy identity. For 9P, QID path alone is insufficient across servers; use appropriately scoped server/device identity with QID information where available.
- Track identities along the current ancestor chain rather than globally suppressing namespace aliases.
- Treat union directories according to the backend's actual visible directory semantics. Do not attempt to reconstruct hidden union members or mount topology as part of file search.
- Enforce depth and traversal limits even when reliable identity is unavailable or ambiguous.
- Do not follow symbolic links on platforms that support them by default. Avoid following a symlink supplied as the root without an explicit supported policy.
- Use the existing namespace and filesystem interfaces; do not implicitly attach to unrelated process namespaces or alter the namespace to perform a search.

### 6.3. Error handling

- Fail cleanly when the root cannot be opened or the filesystem context is invalid.
- Skip inaccessible or disappearing descendant entries/subtrees and continue when safe.
- Record total error counts and a bounded set of representative path/error details.
- Handle remote server failures and context detachment without resolving paths in a different context.
- Mark partial, limited or interrupted results accurately; never report a complete search when traversal was cut short.
- Do not open or read ordinary file contents during filename search. Directory enumeration and metadata retrieval are sufficient.

## 7. Background execution, cancellation and resource limits

Execute traversal outside the UI event loop. Start with a single sequential worker, which is easier to validate and less likely to overwhelm remote 9P servers. Introduce bounded parallel traversal only if benchmarks justify it.

```mermaid
sequenceDiagram
    participant UI as Commander UI
    participant C as Search controller
    participant W as Search worker
    UI->>C: Start validated query
    C->>W: Start worker with pinned filesystem context
    loop While searching
        W->>C: Bounded batch of results and progress
        C->>UI: Schedule UI update
    end
    UI->>C: Esc / Cancel
    C->>W: Cancel context
    W->>C: Final status and counters
    C->>UI: Preserve partial results and display status
```

Use `context.Context`, bounded channels or equivalent backpressure and the existing UI event dispatch mechanism. All widget mutation must occur on the UI thread/event loop. Sends, waits and result batching must observe cancellation. Use a monotonically unique search-session identifier to reject stale events.

Pin or otherwise explicitly manage the originating filesystem context for the worker's lifetime. Define how detachment invalidates results and interacts with cancellation; the underlying context must not be released while an in-flight operation still depends on it.

### Initial engineering defaults

| Parameter | Proposed target |
|---|---:|
| Concurrent search jobs | 1 |
| Traversal workers | 1 |
| UI refresh interval | 100 ms |
| Result batch size | 128 entries |
| Maximum retained results | 100,000 |
| Maximum traversal depth | 128 |
| Maximum retained error details | 100 |
| UI response to cancellation request | Under 100 ms, measured on a responsive UI |

These values are proposed engineering targets, not measured benchmarks. Centralize them as configuration or named constants. In addition to result and depth limits, establish a finite scanned-entry/directory budget (including nonmatches) so breadth or alias expansion cannot evade traversal safeguards. Choose and document that budget during implementation. Use bounded directory enumeration where supported so a single very large directory does not bypass memory controls.

A Go context does not necessarily interrupt an already-blocked filesystem call. Distinguish **Cancelling** from **Cancelled**. Do not claim the worker has terminated until it has actually stopped. Do not start unlimited replacement workers when a server is unresponsive. Investigate backend-specific cancellation or process isolation if native 9front validation demonstrates indefinitely blocked operations; process isolation must preserve the relevant namespace semantics.

### Search lifecycle

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Searching: Start
    Searching --> Completed: Exhausted traversal
    Searching --> Limited: Resource limit reached
    Searching --> Cancelling: Cancel requested
    Searching --> Failed: Fatal error
    Cancelling --> Cancelled: Worker exits
    Completed --> Idle: Clear / replace
    Limited --> Idle: Clear / replace
    Cancelled --> Idle: Clear / replace
    Failed --> Idle: Clear / replace
```

- Completed searches with recoverable traversal errors must visibly report those errors and indicate that coverage may be incomplete.
- Cancelled, limited and failed searches retain any usable partial results.
- Keep terminal status and reason separate from the visibility of the results panel.
- Result batches from obsolete sessions must not update the current panel.
- Display progress as actual counters and elapsed time, not an invented completion percentage; the total number of entries is usually unknown.

## 8. File operation integration

Reuse existing commander operations, collision handling, overwrite rules and confirmation dialogs. A search result is not a new kind of filesystem object; it is a reference to an existing object in a particular context.

### Navigation and viewer/editor

Enter navigates the originating commander pane to the result's parent directory and selects the result. F3 and F4 open the original file in its filesystem context. On exit from the viewer/editor, restore the search panel, scroll position and selection; refresh metadata if the file changed. Honor existing read-only and attached-context restrictions.

### Rename, Copy, Move and Delete

- Pass explicit source paths and contexts to the existing operation layer. Do not assume that selected entries share a parent directory.
- For Copy and Move, use the resolved opposite commander pane as the default destination. The initial behavior is a flat destination collection, not automatic preservation of relative directory trees. Use existing destination collision handling for duplicate basenames; do not silently overwrite one result with another.
- Reuse existing Plan 9 move/overwrite handling and transactional safeguards. Do not introduce a separate search-specific Replace operation.
- For multi-selection, normalize recursive operations so selecting a directory and its descendants does not execute duplicate operations. Do not collapse distinct aliases solely on basename or object identity.
- Keep destructive-operation confirmation consistent with the commander, with enough path and context information to identify the sources and destination.
- Refresh affected result rows only after the operation reports its actual outcome. Remove deleted/moved-out entries; re-evaluate renamed entries and affected descendant paths against the query and root. If reconciliation is ambiguous, invalidate the affected subtree or require a re-search rather than presenting incorrect paths.
- Prevent stale search batches from reintroducing rows changed by file operations. The initial implementation may disable mutating actions while a search is still running or cancelling.
- Report partial failures and preserve unaffected results and selections.

## 9. Implementation increments

Each increment must be independently reviewable, tested and committed. Update the implementation log after every increment, including test results, deviations and unresolved limitations.

### Increment 1 — Search engine foundation

**Tasks**

- Inspect the current repository: filesystem interfaces, context identifiers, existing `fileops` contracts, commander selection model, viewer/editor integration, UI dispatch and key bindings.
- Introduce the UI-independent `filesearch` package, query/result types and matcher validation.
- Implement recursive and nonrecursive directory enumeration through the existing filesystem abstraction.
- Preserve complete namespace-visible absolute paths and originating context identity for every result.
- Add unit tests for glob, literal and regex matching; file/directory filtering; case sensitivity; hidden entries; nested directories; Unicode filenames; and invalid patterns.

**Acceptance criteria**

- Nested matches and duplicate basenames produce distinct full-path results.
- Matching directories are returned and nonmatching parent directories are traversed.
- Invalid patterns are rejected before traversal.
- The package has no dependency on `tcell` or `cview`.
- Existing functionality and tests remain intact.

### Increment 2 — Namespace-aware traversal and safety

**Tasks**

- Implement centralized, backend-aware traversal policy and system-tree exclusions.
- Add cycle detection, depth and scanned-entry limits, symlink handling and bounded error reporting.
- Integrate namespace/context identity and backend-aware path semantics.
- Test union-like enumeration, aliases, cycles, permission errors and disappearing directories using appropriate test doubles and disposable filesystems.

**Acceptance criteria**

- Excluded trees are not enumerated by default.
- Directory cycles terminate safely; distinct namespace-visible aliases remain discoverable.
- An inaccessible descendant does not unnecessarily abort the entire search.
- Limit exhaustion and incomplete coverage are reported accurately.
- Identical paths in different contexts cannot be confused.

### Increment 3 — Background execution and cancellation

**Tasks**

- Introduce session identity and the search lifecycle.
- Implement cancellation, bounded result delivery, progress reporting and terminal status.
- Integrate the existing UI event-dispatch mechanism.
- Manage filesystem context lifetime and detachment safely.
- Add tests for cancellation, blocked or slow test backends, session replacement and stale worker events.

**Acceptance criteria**

- Search work does not block the UI event loop.
- Cancellation preserves partial results and reports actual worker status.
- Result queues and retained error details remain bounded.
- Obsolete worker events cannot modify a newer session.
- Context detachment cannot cause fallback to the wrong filesystem.

### Increment 4 — F11 and Search Results panel

**Tasks**

- Add F11 and the configuration dialog.
- Implement the dedicated full-width results panel using Graphite styling and the shared ActionBar.
- Add incremental updates, status counters, sorting, horizontal scrolling and keyboard/mouse navigation.
- Preserve cursor and selection across batch updates, sorting, panel transitions and resizing.
- Add result-session persistence and a discoverable reopen-results action.
- Validate key bindings on native terminals; expose a fallback where necessary.

**Acceptance criteria**

- The full search workflow works at 80×36 and 120×48 and scales at other dimensions.
- The ActionBar spans the available width and uses the existing high-contrast theme.
- Long and Unicode paths retain their complete underlying value.
- Results remain available when switching back to the commander.
- Large result collections do not trigger per-match UI redraws.

### Increment 5 — Navigation, viewer and editor integration

**Tasks**

- Implement Enter navigation in the originating commander pane.
- Integrate F3 View and F4 Edit with original paths and contexts.
- Restore the results panel, selection and scroll position after the viewer/editor closes.
- Refresh metadata after edits and handle stale results or detached contexts.

**Acceptance criteria**

- Files with identical basenames in different directories open correctly.
- Attached-context files cannot be confused with local files at identical paths.
- Directory matches can be located in their containing directories.
- Existing editor, viewer and context restrictions are honored.

### Increment 6 — File operations and multi-selection

**Tasks**

- Implement selection toggling and select-all behavior.
- Integrate F2 Rename, F5 Copy, F6 Move and F8 Delete through `fileops`.
- Refactor shared operation inputs where required to support explicit heterogeneous source paths.
- Reuse confirmation, collision handling, overwrite and cross-context restrictions.
- Normalize parent/child selections and reconcile affected search results after operations.
- Prevent races between active traversal and mutating actions.

**Acceptance criteria**

- Selected entries from different parent directories operate at their actual locations.
- Duplicate basenames trigger existing collision handling.
- Selecting a directory together with its descendants does not cause redundant recursive operations.
- Stale entries, invalid contexts, partial failures and destination collisions are handled safely.
- No search-specific duplicate copy/move/delete implementation is introduced.

### Increment 7 — Native 9front validation and performance

**Tasks**

- Validate the complete workflow on native 9front, including `vt`/drawterm input where applicable.
- Exercise mounted 9P filesystems, disposable bind arrangements, union directories, unavailable servers and context detachment.
- Measure UI responsiveness, cancellation behavior, throughput and memory use for large result sets.
- Resolve or explicitly document blocked filesystem-call limitations and any unsupported terminal key combinations.
- Run host-platform regression tests and Plan 9 build checks.
- Update README, help screens and the implementation log.

**Acceptance criteria**

- Native 9front validation and host-platform tests pass, or any remaining platform-specific limitation is clearly documented with its impact.
- Traversal safeguards prevent uncontrolled enumeration and retained-result growth.
- The UI remains responsive during ordinary searches and slow backend operations.
- Documentation describes actual supported behavior, not unverified claims.

### Milestones

| Milestone | Increments | Deliverable |
|---|---|---|
| Search engine | 1–3 | Tested, namespace-aware background backend. |
| MVP | 1–5 | Usable F11 search with navigation, viewer and editor. |
| Feature complete | 1–6 | Functional virtual file panel with shared file operations. |
| Production ready | 1–7 | Validated native 9front implementation. |

## 10. Testing strategy

Use deterministic unit tests, fake/controlled backends, disposable temporary filesystems, controller tests and native 9front integration tests. Never construct cycle or destructive-operation tests against an uncontrolled live filesystem.

| Scenario | Expected behavior |
|---|---|
| Empty directory | Zero matches, successful completion. |
| Invalid glob or regex | Validation error before traversal. |
| Identical basenames in different directories | Distinct full-path results. |
| Identical absolute paths in different contexts | Distinct context-aware identities. |
| Matching directory | Directory appears in the results. |
| Nonmatching parent directory | Eligible descendants are searched. |
| Nonrecursive query | Only direct children are searched. |
| Case and Unicode matching | Documented mode semantics are respected. |
| Hidden directory excluded | Its subtree is pruned. |
| System-tree exclusion | Excluded subtree is not enumerated; similarly named ordinary directory is allowed. |
| Permission denied | Skip inaccessible descendant and report error. |
| Circular bind arrangement | Terminate safely. |
| Distinct aliases | Preserve visible paths; do not globally suppress aliases. |
| Union directory | Follow backend-visible listing semantics. |
| Symlink cycle on host | Do not follow links under the default policy. |
| Unavailable 9P server | Responsive UI with truthful worker status. |
| Cancellation | Preserve partial results. |
| Session replacement | Ignore stale result batches. |
| Detached namespace | Safely invalidate affected results. |
| File deleted/replaced after search | Report stale result; do not operate silently on a replacement. |
| Directory renamed | Reconcile or invalidate affected descendant paths. |
| Selected directory and child | Avoid duplicate recursive operations. |
| Multiple sources with same basename | Use existing collision handling. |
| Large nonmatching tree | Stop at configured traversal budget. |
| 100,000 matching entries | Bounded result retention and responsive UI. |
| Long Unicode/control-character paths | Preserve original path and render safely. |
| Sort while results arrive | Preserve cursor and selection by identity. |
| Viewer/editor round trip | Restore results panel and selection. |
| Terminal resize | Preserve query, results and selection; full-width ActionBar. |

Native validation should include `ramfs`, disposable bind arrangements and attached 9P exports rather than relying exclusively on macOS/Linux filesystem tests. Run race detection on a supported host where practical, and verify the Plan 9 build using the repository's supported Go toolchain and CI conventions. A cross-build alone is not evidence of native runtime correctness.

## 11. Future scope

The initial implementation is limited to filename/directory-name search. Design the package so these enhancements can be added without replacing the core traversal and result model.

| Enhancement | Priority |
|---|---|
| File-content search (Find in Files) | High |
| Modification date and size filters | High |
| Preserve relative directory structure during bulk copy | High |
| Match full path | Medium |
| Search multiple attached namespaces | Medium |
| Search history | Medium |
| Saved search queries | Medium |
| Export results to a text file | Medium |
| Persistent filesystem indexing | Low |
| Fuzzy filename matching | Low |

File-content searching warrants a separate plan or increment because it introduces blocking reads, encoding, binary detection, large-file handling and synthetic filesystem risks.

## 12. Implementation rules

- Commit after every completed increment.
- Avoid trivial, obvious or otherwise bloated comments.
- Concentrate on quality, DRY code and clear separation of responsibilities.
- Reuse existing filesystem abstractions, ActionBar, Graphite theme and file-operation mechanisms.
- Do not introduce third-party dependencies without demonstrated necessity.
- Prioritize native Plan 9 / 9front functionality; on other operating systems preserve existing functionality and ensure unsupported features fail safely without destructive side effects.
- Run applicable automated tests and regression tests after every increment; record any tests that cannot be executed in the current environment.
- Do not silently expand scope or perform unrelated architectural rewrites.
- Record completed increments, commit identifiers, tests, implementation decisions and unresolved limitations in `9ofm_file_search_log.md`.

## 13. Architectural direction

The Search Results panel should establish a reusable abstraction for a virtual collection of filesystem entries.

| Property | Ordinary commander panel | Virtual search panel |
|---|---|---|
| Data source | Directory listing | Search results |
| Entry locations | One directory | Multiple directories |
| Entry identity | Context + path | Context + path |
| Navigation | Directory hierarchy | Flat result collection |
| File operations | `fileops` | Same `fileops` |
| Viewer/editor | Shared | Shared |
| Selection | Supported | Supported |
| ActionBar | Shared | Shared |

This abstraction may later support temporary panels, bookmarked files, recently modified files and duplicate-file detection. Avoid prematurely generalizing the entire commander architecture. Implement search first and extract shared abstractions where actual duplication occurs.

## 14. Assumptions and verification notes

- F11, the dedicated results panel and preservation of full file and directory paths are explicit requirements.
- The full-width layout, additional shortcuts, search modes, default traversal exclusions and resource limits are proposed design decisions. Verify their compatibility with the current project during implementation.
- The previously reviewed public repository and README establish the general project direction, but individual commander source directories were not available during that review. Exact package names, types, API contracts, and integration points are illustrative until checked against the current source in Increment 1.
- Native 9front behavior, cancellation of blocked filesystem calls, terminal shortcut availability and resource-limit performance remain to be validated. This plan is not a claim that those tests have already passed.

Repository: <https://github.com/mushkevych/9ofm>
