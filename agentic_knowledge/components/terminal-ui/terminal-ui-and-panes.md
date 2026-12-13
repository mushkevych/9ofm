# Terminal UI and panes

9ofm uses cview and tcell. The application owns layout, focus and modal routing. File pane controllers manage directory navigation and selection. The semantic Graphite theme owns colors and styles, and the shared ActionBar owns presentation and hit testing. Keep action validation and side effects in the owning controller or page. [Application](../../../commander/application.go) · [Pane controller](../../../commander/controller/file_panel.go) · [Theme](../../../commander/view/theme.go) · [ActionBar](../../../commander/view/action_bar.go)

## Layout and input

- Use terminal cells and the actual reported dimensions. Support 80 × 36 or larger. Use 120 × 48 as the reference review size. At smaller sizes, keep exit and cancel available, and prevent obscured or stale targets from invoking destructive actions.
- Use visible cell width for labels, paths and text. Keep active pane, selection, scroll, search state and dirty edit state when resizing where the layout permits. Enter opens directories and preserves the selected row and scroll on a regular file. Returning via `..` reselects the directory just left.
- Route shortcuts to the active modal or page. Mouse and keyboard routes share the same action and enabled state. Keep all primary actions available from the keyboard because native `vt` can handle mouse input locally.
- Use text or styles as well as color for focus, warnings and disabled actions. Graphite uses white on dark teal in capable terminals and black on turquoise in native reduced-color `vt`. Native `vt` brightens black when bold is set, so avoid bold on those header and action text styles.

The 9front adapter reads the dimensions published by `vt` and filters cursor-shape escapes that produce stray output. For live resize checks leave `TCELL_COLS` and `TCELL_LINES` unset. [Plan 9 adapter](../../../terminal_plan9.go) · [Graphical smoke procedure](../../project/validation.md#graphical-terminal-smoke-test) · [Validation record](../../operational/terminal-ui.md)
