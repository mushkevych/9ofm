# 9ofm — UI refinement implementation plan

## 1. Objective

Refine the user interface of [9ofm](https://github.com/mushkevych/9ofm) into a consistent, readable, keyboard-oriented orthodox file manager for Plan 9 and 9front. Preserve the dual-pane navigation model and existing file operations, namespace exploration, viewer and editor functionality.

The primary changes are:

- Adopt **Plan 9 Graphite** as the default color scheme.
- Centralize semantic UI styles in a shared `Theme` abstraction.
- Introduce a reusable, responsive `ActionBar` for function-key footers.
- Standardize headers, status lines, pane selection and dialogs.
- Make file panels and the viewer/editor scale with terminal dimensions.

This is an independent scope of work. Do not reopen completed file-operation or namespace implementation increments solely to accomplish visual changes.

## 2. Implementation rules

- Commit after every completed increment, including its tests and documentation. Keep commits focused and independently reviewable.
- Concentrate on quality, DRY code, clear ownership and idiomatic Go. Avoid trivial, obvious or otherwise bloated comments.
- Reuse the existing `tcell/v3`, `cview` and `malivvan/editor` integration. Do not introduce another UI framework or theme dependency.
- Keep UI layout and styling separate from file operations, namespace semantics, editor persistence and keyboard command handling.
- Preserve existing function-key bindings and operation safety. Do not add new operations, change overwrite semantics or bypass confirmations in this work.
- Plan 9/9front is the primary target. Other supported operating systems must continue to build and must not crash, corrupt data or perform unsafe filesystem operations due to UI changes. Do not require Plan 9-specific functionality to behave identically on other platforms.
- Inspect the current repository before editing. Use the existing architecture, names and test harness; proposed file paths and types below are illustrative, not mandates to duplicate existing abstractions.
- Validate each increment before committing. Report any unavailable native 9front tests explicitly; do not represent mock-terminal tests as native validation.

## 3. Terminal geometry and responsiveness

All dimensions in this document are **terminal character cells (columns × rows)**, not pixels.

| Geometry | Requirement |
|---|---|
| **80 × 36** | Minimum fully supported application geometry. All primary modes must remain usable and all existing commands accessible. |
| **120 × 48** | Desired default/reference geometry for screenshots, manual verification and visual design. |
| 100 × 40 | Representative intermediate geometry. |
| 160 × 60 | Representative larger geometry. |
| Other geometries at or above 80 × 36 | Scale continuously with the actual available width and height. |
| Below 80 × 36 | Best-effort compact rendering; no panic, negative rectangle, out-of-bounds draw or destructive action caused by layout. Display a clear size warning if the primary UI cannot be presented safely. |

The minimum applies independently to both width and height: a 160 × 24 terminal is below the supported height even though it has ample width. Do not hard-code either reference geometry into layout calculations.

The application should use the terminal size reported by `tcell`. The 120 × 48 target is a desired launch geometry where the terminal host permits configuring it, not a requirement to forcibly resize a `rio`, `vt`, drawterm or other terminal window. Document how to obtain the desired geometry on the native test setup if supported.

### Layout rules

- Allocate header, status and action bars as fixed-height rows; distribute remaining rows to content.
- At supported sizes, use a one-row action bar. Keep labels on a single line; use compact labels when needed.
- Divide the file-panel area approximately equally, assigning any remainder deterministically. Both panels must fill the available content area.
- Use the full available width for bars, pane paths, selections and file tables, within their containing rectangles.
- Recompute rectangles when the application receives a terminal resize event. Preserve the active pane, selected entries, scroll offsets where possible, editor buffer, cursor, search state and modal state.
- Do not rely on a fixed screen size or pixel-based measurements. Measure visible terminal cell widths, not UTF-8 byte lengths; handle wide and combining characters according to the existing terminal library capabilities.
- Truncate long paths or labels within their bounds; preserve meaningful path suffixes where practical. Do not let content obscure essential mode or action indicators.
- For below-minimum sizes, keep exit/cancel available. Do not bind invisible or overlapping mouse targets to destructive operations. Restore the normal layout automatically when the window becomes large enough.

## 4. Plan 9 Graphite theme

Graphite retains the existing black terminal background and turquoise accents while replacing the low-contrast green action bars with a subdued, high-contrast presentation. Green is reserved for success, yellow for warnings and red for errors.

### 4.1 Reference palette

These RGB values specify the intended appearance on terminals with sufficiently capable color rendering. The terminal palette, rather than an exact RGB match, is authoritative on native Plan 9/9front systems that expose fewer colors.

| Semantic role | Reference color | Usage |
|---|---|---|
| Background | `#000000` | File panels, viewer, editor |
| Foreground | `#AAAAAA` | Ordinary text and metadata |
| Primary text | `#FFFFFF` | Filenames, editor text, important labels |
| Muted text | `#888888` | Secondary metadata, line numbers on dark backgrounds |
| Accent | `#55AAAA` | Active borders, column headings, focus indicators |
| Inactive border | `#777777` | Inactive pane outline |
| Header / action bar background | `#005555` | Shared header and footer |
| Header / action bar foreground | `#FFFFFF` | Enabled action labels and header text |
| Status / gutter background | `#151515` | Status rows, editor line-number gutter |
| Active selection | `#000000` on `#55AAAA` | Selected row in active pane |
| Inactive selection | `#000000` on `#AAAAAA` | Selected row in inactive pane |
| Disabled action | `#AAAAAA` on `#005555` | Non-invokable action; distinguish by presentation and state |
| Focused action | `#000000` on `#55AAAA` | Keyboard-focused or pressed action |
| Warning / modified | `#FFFF55` | Warnings and unsaved-change indicators |
| Error | `#FF5555` | Errors and destructive-operation notices |
| Success | `#55FF55` | Successful operations |

The currently observed gray-on-green footer (`#7F7F7F` on approximately `#04AA02`) is low contrast. Aim for at least 4.5:1 contrast for essential text where the palette permits; prefer 7:1 or more. Disabled actions may have lower contrast but should remain legible. Do not use color alone to convey state: use focus markers, explicit status text, disabled-state behavior and mode labels.

### 4.2 Terminal capability handling

- Support native 16-color rendering without requiring true color or 256-color support.
- Provide an explicit reduced-palette mapping: for example, black content background, bright white primary text, silver metadata, dark cyan/teal bars and aqua/cyan accent. Use black foreground on bright cyan selections. Choose actual `tcell` constants and verify their native rendering rather than assuming a universal terminal RGB palette.
- On monochrome terminals, use reverse video, underline, bold and/or explicit textual indicators where supported. Keep focus, selection, disabled actions and warnings distinguishable even without color.
- Do not depend on arbitrary RGB values being rendered faithfully by `vt` or drawterm. Verify the resulting contrast and state differentiation on native 9front.
- Resolve the palette once per UI/session as appropriate, not during every cell draw. Re-evaluate only when necessary.
- Graphite is the sole required theme for this scope. Design the abstraction so additional themes can be introduced later; defer a theme selector, configuration UI and Classic Commander theme until separately requested. Monochrome fallback is required, not an optional theme.

### 4.3 Shared theme abstraction

Introduce a central semantic theme definition, for example in `commander/view/theme.go` or the existing common UI package if dependency direction favors that location.

Illustrative Go interface (adapt to current library APIs):

```go
type Theme struct {
    Background        tcell.Color
    Foreground        tcell.Color
    PrimaryText       tcell.Color
    MutedText         tcell.Color
    Accent            tcell.Color

    Header            tcell.Style
    Footer            tcell.Style
    StatusLine        tcell.Style
    ColumnHeader      tcell.Style
    ActiveBorder      tcell.Style
    InactiveBorder    tcell.Style
    ActiveSelection   tcell.Style
    InactiveSelection tcell.Style
    DisabledAction    tcell.Style
    FocusedAction     tcell.Style
    EditorGutter      tcell.Style

    Warning           tcell.Style
    Error             tcell.Style
    Success           tcell.Style
}
```

Initialize the theme before constructing UI primitives. Apply shared `cview` styles where appropriate; explicitly style custom primitives and editor rendering where needed. Do not scatter hard-coded color values across controllers, views or dialogs. Existing syntax-highlighting colors should be retained where compatible and mapped through the theme/capability policy; do not implement a new syntax engine.

## 5. Shared ActionBar

### 5.1 Motivation

The previous source review identified two different footer implementations:

- The file manager uses a proportional `cview.Flex` through `FxxController`.
- `EditorPage.SetRect()` assigns button widths based on `len(button.GetLabel())`, leaving the viewer/editor footer only partially filled and positioning EXIT immediately after the other actions.

Reconfirm these details against the current checkout before implementing. Replace the duplicated layout and styling logic with a common `ActionBar`, rather than fixing the editor footer in isolation.

### 5.2 Responsibilities and API

The shared component owns presentation, sizing, enabled/disabled/focused styling and mouse hit testing. Existing controllers and mode-specific handlers retain command semantics, validation, keyboard routing and filesystem safety.

A possible action descriptor:

```go
type Action struct {
    Key        tcell.Key
    Label      string
    ShortLabel string
    Enabled    bool
    Handler    func()
}
```

Adapt this contract to existing action/controller types to avoid duplicate command registries. The footer must display the same actions and enabled state as the authoritative command routing. A disabled action must not execute through either mouse or keyboard; avoid changing established keyboard semantics except to maintain this consistency.

### 5.3 Layout algorithm

1. Resolve the ordered actions for the active mode.
2. Fill the entire bar rectangle with the themed footer background, including gaps and unused cells.
3. At wide widths, use full action labels and distribute available width across actions, with deterministic handling of leftover cells.
4. At narrower widths, shorten labels based on measured display width, then distribute available space. Preserve the function-key identifier whenever possible.
5. If necessary below the minimum geometry, retain essential visible actions (especially EXIT/CANCEL), omit lower-priority labels without changing their valid keyboard commands, and never create invalid rectangles or overlapping hit targets.
6. Draw labels centered or consistently padded inside their allocated cells. Use subtle separators only if sufficient space exists. Keep EXIT at the right edge at supported sizes.
7. Use the same computed rectangles for drawing and mouse hit testing. Ignore clicks on separators, blank space without an assigned action, and disabled actions.
8. Re-layout when actions, enabled states, labels or geometry change; preserve focus where applicable.

Do not use `len(string)` as a terminal display-width calculation. Do not add an event loop or second screen owner.

### 5.4 Mode examples

Preserve actual bindings in the checkout; the following illustrate the intended appearance, not a request to add commands.

```text
File manager:
 F2 Rename | F3 View | F4 Edit | F5 Copy | F6 Move | F7 Mkdir | F8 RM | F10 Exit

Viewer:
 F3 Search      | F5 Goto       | F7 Next       | F8 Prev       | F10 Exit

Editor (illustrative; show only implemented commands):
 F2 Save | F3 Search | F4 Replace | F5 Goto | F7 Next | F8 Prev | F10 Exit
```

An unused `F9: OFF` slot should not look like an executable action. Omit it unless it represents a real mode/state; preserve the underlying binding or toggle if one exists.

## 6. Viewer/editor layout

Use the existing editor integration and preserve the difference between read-only VIEW and writable EDIT. Introduce consistent fixed-height chrome and a full-width action bar.

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ VIEW [RO] — /usr/glenda/lib/plumbing                                          │
│ 1  # to update: cp /usr/glenda/lib/plumbing /mnt/plumb/rules                  │
│ 2                                                                            │
│ 3  editor = sam                                                              │
│ 4  browser = mothra                                                          │
│ 5                                                                            │
│ 6  include basic                                                             │
│    ...                                                                       │
│                                                                              │
│ Read-only | Plain text                                      Ln 2/8  Col 1   │
│ F3 Search    │ F5 Goto      │ F7 Next      │ F8 Prev      │ F10 Exit          │
└──────────────────────────────────────────────────────────────────────────────┘
```

Conceptual sketch only; the actual terminal uses the full available rectangle and scales to the host geometry.

| Region | Responsibility |
|---|---|
| Header (1 row) | VIEW/EDIT, read-only marker, file path, unsaved-change marker |
| Content (flexible) | Editor/viewer text, cursor, selection, scrolling and existing syntax highlighting |
| Status line (1 row) | Cursor position, search result, encoding or file type when known, operational messages |
| ActionBar (1 row) | Existing function keys and enabled states; full-width presentation |

- Keep cursor position visible even when the path is long. Prioritize mode and modification state in the header, cursor and important messages in the status line.
- In editor mode, show an explicit `MOD` or equivalent indicator whenever the buffer has unsaved changes. Reflect real save availability; do not advertise disabled save as an executable action.
- In viewer mode, retain `[RO]`, suppress write actions, and preserve existing read-only enforcement.
- Keep the line-number gutter aligned with content and sized by the number of digits actually needed. Preserve existing wrapping/scrolling semantics.
- Do not claim an encoding, file type, line ending or syntax mode unless the implementation knows it. Omit unknown metadata rather than inventing it.
- Preserve file path, editor buffer, dirty state, cursor, scroll position, search state and return-to-pane behavior through resizing and theme changes.
- Do not add search/replace, syntax highlighting or editor features merely because they appear in a mockup; surface existing capabilities only.

## 7. File manager layout

Use a compact global header for current namespace context and its existing navigation shortcut. Show each pane's current directory above its own table, along with a distinct active/inactive state.

```text
┌──────────────────────────────────────────────────────────────────────────────┐
│ 9ofm | Current namespace: Local                              Ctrl+N Context │
├───────────────────────────────────────┬──────────────────────────────────────┤
│ A: /usr/glenda/lib                    │ B: /sys/src                          │
│ Name           Size  Permission       │ Name          Size  Permission      │
│ ../            DIR   drwxr-xr-x       │ ../           DIR   drwxr-xr-x      │
│ acme/          DIR   drwxr-xr-x       │ 9/            DIR   drwxr-xr-x      │
│ plumbing       846   -rw-r--r--       │ ape/          DIR   drwxr-xr-x      │
│ ...                                   │ ...                                  │
├───────────────────────────────────────┴──────────────────────────────────────┤
│ plumbing | 846 bytes | glenda:glenda                                         │
│ F2 Rename F3 View F4 Edit F5 Copy F6 Move F7 Mkdir F8 RM F10 Exit              │
└──────────────────────────────────────────────────────────────────────────────┘
```

The active pane uses a turquoise path/header or border and turquoise selection; the inactive pane uses a muted border and gray selection. Use an additional non-color focus indicator for monochrome rendering. Selection must extend across the available table width, not just across populated cells.

### 7.1 Adaptive columns

Preferred column order:

```text
Name | Size | Permission | UID:GID
```

- `Name` is primary and absorbs available remaining width. Use readable truncation rather than clipping into adjacent columns.
- `Size` is right-aligned; display `DIR` for directories instead of a misleading zero. Human-readable sizes are presentation only; preserve exact underlying lengths and sorting behavior.
- Preserve Plan 9-specific mode/permission representation, including meaningful special mode flags. Do not silently coerce it to a Unix-only model.
- At 120 × 48, aim to display all four columns in both panes. At 80 × 36, retain at least Name and Size; show Permission and UID:GID as space permits, dropping UID:GID first and Permission next. Determine thresholds from the actual inner pane width and display-width requirements, not just the global screen width.
- Hidden/truncated metadata must remain inspectable for the selected entry through the status line or existing file information mechanism. Do not remove data from the underlying model.
- Keep header and row columns synchronized; preserve sorting, navigation, selection, scrolling, directory refresh and namespace-specific metadata.
- Directory markers or colors must not become part of the actual filename. Any displayed slash is a presentation marker only.

### 7.2 Status line

Use a full-width status line above the ActionBar to show the selected entry's relevant details (exact size when available, ownership and permissions) or the current operation message. Long messages must not overwrite the action bar. Reuse existing progress and notification mechanisms; do not change operation lifecycle semantics.

## 8. Namespace viewer, dialogs and other UI

Apply the same theme, layout principles and ActionBar where appropriate to the existing namespace/context viewer and related dialogs. Preserve all implemented namespace actions, including their existing keyboard bindings and safety boundaries. Do not expand namespace reconstruction or attachment capabilities in this work.

- Clearly identify active namespace/context, current selection and experimental or read-only status where the current model exposes them.
- Use consistent dialog borders, title styles, input fields, focus states and confirmation buttons.
- Use red for error/destructive-operation notices, yellow for warnings and green for success, accompanied by explicit text.
- Keep modal dialogs within screen bounds. Preserve cancel/escape behavior and safe default actions. Resizing must not accidentally accept a confirmation or invoke an operation.
- Apply the shared theme to progress indicators and operation messages without modifying operation execution, cancellation or rollback behavior.

## 9. Implementation increments

### Increment 1 — Centralized theme and Graphite palette

**Work**

- Audit current color/style definitions and relevant UI construction paths, including editor colors, cview defaults, namespace controls and monochrome handling.
- Add the shared theme and terminal-capability mapping; initialize it before UI primitives are constructed.
- Apply Graphite to the main window and current footer/header components as far as their existing structure permits.
- Preserve editor syntax-color behavior and explicit read-only/modified indicators.

**Acceptance criteria**

- No gray-on-green header/footer combination remains in the primary application UI.
- Essential text, active/inactive selections and disabled states are distinguishable in supported color modes.
- Theme values are centralized; no new scattered color literals.
- Existing tests pass; add focused tests for semantic roles and capability fallback where practical.

**Suggested commit:** `ui: introduce shared Graphite theme`

### Increment 2 — Shared responsive ActionBar

**Work**

- Implement a reusable ActionBar with explicit style and geometry inputs.
- Integrate it with the file manager's existing function-key controller.
- Replace the viewer/editor's label-length footer layout with the same component.
- Test proportional distribution, compact labels, deterministic remainder handling, disabled actions, exit placement, Unicode display width and mouse hit rectangles.

**Acceptance criteria**

- All primary footers fill 100% of their available width at 80 × 36 and 120 × 48, including blank cells.
- EXIT is rightmost and visible at supported geometries; no label overlap or out-of-bounds rectangles.
- Keyboard and mouse invoke the same existing command handlers, exactly once per activation; disabled actions cannot invoke operations.
- Resizing updates geometry without duplicate event handlers or changes to command semantics.

**Suggested commit:** `ui: share responsive function-key action bar`

### Increment 3 — Viewer/editor chrome and status line

**Work**

- Separate header, flexible content, status line and ActionBar in the editor page.
- Introduce consistent mode/path/dirty-state presentation and cursor/status text.
- Apply theme roles to gutter, content, selection, syntax colors and operational messages.
- Ensure resize calculations preserve editor state and leave the content viewport correctly bounded.

**Acceptance criteria**

- VIEW and EDIT are usable at the minimum geometry, with visible mode, status and full-width footer.
- Long paths and messages do not obscure the action bar or essential state.
- Read-only, save eligibility and dirty-state behavior are unchanged and accurately displayed.
- Repeated resizing preserves editor contents and search/cursor state, and does not trigger a save.

**Suggested commit:** `ui: refine viewer and editor layout`

### Increment 4 — Responsive dual-pane file manager

**Work**

- Add or refine persistent pane path headers and explicit active/inactive styles.
- Reorder table columns, allocate residual width to Name and implement adaptive metadata visibility.
- Extend row selection across the table width; right-align sizes and render directories distinctly.
- Add/refine the selected-entry status line, maintaining access to hidden metadata.

**Acceptance criteria**

- At 80 × 36, both panes remain navigable and show readable filenames and sizes; omitted metadata is still inspectable.
- At 120 × 48, all four columns are visible in both panes for ordinary entries, subject to reasonable truncation of unusually long values.
- Wider terminals allocate additional space to content; no fixed-width unused strip remains within panes.
- Sorting, navigation, selection and file operations continue to operate on original data, not display strings.

**Suggested commit:** `ui: improve responsive file panels`

### Increment 5 — Namespace UI, dialogs and operation feedback

**Work**

- Apply theme roles and the shared ActionBar to existing applicable namespace/context screens.
- Standardize modal sizing, focus, confirmations and status/progress/error presentation.
- Verify non-color state cues and safe modal behavior when resizing.

**Acceptance criteria**

- Namespace screens and dialogs are visually consistent with the main window and viewer/editor.
- No namespace capability, command binding or filesystem safety policy changes.
- Warnings, confirmations and error messages remain readable; cancel and safe defaults are preserved.

**Suggested commit:** `ui: unify namespace and dialog presentation`

### Increment 6 — Compatibility, regression tests and documentation

**Work**

- Extend existing mock-terminal/golden tests and native 9front validation procedures.
- Run the geometry and capability matrix below, including dynamic resize where the terminal supports it.
- Verify existing file-operation, namespace and editor regressions; run existing CI/build checks.
- Document Graphite, minimum and desired terminal geometry, capability fallback, and any verified native terminal limitations. Update README screenshots using actual application output at the desired geometry where possible.

**Acceptance criteria**

- All automated checks pass on supported build targets, or pre-existing/unavailable checks are explicitly documented.
- Native 9front results are recorded separately from simulated results, including terminal type, dimensions and color capability.
- No new crash, data-loss or unintended-operation regression is introduced.
- Any limitation in native resize event delivery is documented accurately; the layout remains correct when a valid resize event is received. Do not treat upstream terminal behavior as solved by this UI work.

**Suggested commit:** `test: validate Graphite UI and terminal responsiveness`

## 10. Verification matrix

| Geometry | Expected result |
|---|---|
| 80 × 36 | Minimum fully supported: two panes, mode chrome, readable controls and accessible metadata |
| 81 × 37 | Odd dimensions; deterministic pane and ActionBar remainder allocation |
| 100 × 40 | Intermediate size; adaptive columns and labels |
| 120 × 48 | Desired default/reference; full primary metadata and action labels under ordinary conditions |
| 160 × 60 | Larger geometry; content consumes available space |
| 160 × 24 | Below minimum height; graceful compact/degraded rendering |
| 60 × 20 | Below minimum width and height; safe fallback and exit/cancel available |
| 1 × 1 or zero-sized transient layout | Unit-level geometry safety; no invalid draws or panic (not a usable UI requirement) |

Test primary geometries in monochrome, 16-color and extended-color modes where supported by the existing test harness. Use simulated screens to verify style attributes, exact rectangles and cell contents. Native 9front tests should cover the actual `rio`/`vt`/drawterm workflow, according to the available environment.

### Regression scenarios

- Start at 120 × 48; resize to 80 × 36, below minimum and back to 120 × 48.
- Navigate both panes; verify active/inactive selections, long and Unicode names, large sizes, ownership and mode flags.
- Open F3 VIEW; search, navigate and exit without modifying the file.
- Open F4 EDIT; exercise existing save, dirty-state, search and cancel/exit behavior, including resize with unsaved changes.
- Verify mouse clicks at each ActionBar boundary, unused cells, separators and disabled actions. Verify existing keyboard shortcuts independently.
- Open a namespace/context screen and a modal confirmation; resize, cancel and return without triggering an operation.
- Verify file-operation safety using isolated test directories, never live user/system data.
- Check full-width footer coverage, readable contrast, clipping, cursor placement, scroll behavior and absence of stale cells after shrinking or enlarging the UI.

## 11. Expected deliverables and non-goals

Expected deliverables are the centralized Graphite theme, shared ActionBar, responsive viewer/editor and dual-pane layouts, consistent namespace/dialog presentation, tests, updated documentation and one focused commit per increment.

Non-goals: replacing terminal/editor libraries, implementing new filesystem operations, changing namespace attachment or reconstruction semantics, introducing a theme customization UI, implementing a new syntax engine, or modifying upstream `tcell`/`cview` solely to compensate for unverified terminal-host resize limitations. If an upstream defect prevents native validation, isolate it and document a separate issue.

### Definition of done

Graphite is the default presentation; the file manager, viewer and editor have consistent full-width action bars; 80 × 36 is fully supported; 120 × 48 is the documented desired reference geometry; other sizes scale gracefully; existing operations and safety guarantees remain intact; and completed increments have their own commits with recorded validation results.
