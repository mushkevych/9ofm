# Graphite UI validation

## Automated checks

The December 7, 2026 host run used Go 1.27.4 on macOS ARM64. Host
tests, race-enabled tests, host and Plan 9 static analysis, and cross-builds
for Plan 9 AMD64 and Linux AMD64 passed.

The mock terminal matrix draws the file manager, VIEW, and EDIT in monochrome,
16-color, and 24-bit color. It covers 80 × 36, 81 × 37, 100 × 40, 120 × 48,
160 × 60, 160 × 24, 60 × 20, 1 × 1, and a transient zero-sized layout.
A separate test feeds real resize events from a mock TTY through the cview
application loop and checks the completed frames. Other UI tests cover
full-row selections, metadata column thresholds, Unicode and long paths,
ActionBar hit boundaries, unsaved buffers and search state, and cancellation
when a confirmation becomes too small to display. Mouse presses interrupted
by a resize cannot activate the new layout.

## Native 9front

The test binaries ran on 9front AMD64 in an isolated QEMU guest. The
commander, controller, model, fileops, export, registry, view, and terminal
suites passed. The filesystem and namespace tests use disposable fixtures.
The mock UI tests in these binaries still use simulated terminals. Preserve
the case of the golden filenames when transferring `commander/view/testdata`.
A tar archive preserves the names when transferring through an ISO.

A separate 120 × 48 serial smoke test used `TERM=xterm` through the Plan 9
terminal adapter. The stream used the standard eight indexed ANSI colors.
Keyboard input opened VIEW, searched and advanced through matches, opened
EDIT, preserved its dirty buffer when save was unavailable, canceled and
discarded changes, opened and dismissed the Context Viewer, canceled
Remove, and quit. The source fixture was unchanged. The README images
render the captured serial stream at its actual cell dimensions. A second
serial run changed `/env/COLS` and `/env/LINES` while the app was running.
The adapter rendered 120 × 48, 80 × 36, 80 × 24 with the size warning, and
120 × 48 again. This verified the native size polling path.

The isolated graphical guest booted into rio, but the QEMU input path did
not deliver the window input needed to exercise `vt` there. Graphical
contrast, live rio window resizing, and Drawterm were unverified for this
refinement.

## Reference geometry

In rio or Drawterm, start a `vt -xbr` shell and adjust the window until
`echo $COLS $LINES` reports 120 and 48. The required pixel rectangle depends
on the font, border, and host display scaling. The application uses the
terminal's reported columns and rows.

For interactive coverage, resize from 120 × 48 to 80 × 36, then below
minimum and back. Verify the active pane and selected entry, search in VIEW,
and resize with an unsaved EDIT buffer. Open a remove or replacement
confirmation for a disposable entry and cancel with Escape after resize.
In the Context Viewer, repeat while its attachment prompt is open. Check
the displayed context and that cancel restores the previous focus.

The native adapter polls the dimensions published by `vt`. Updates depend
on the host publishing the new dimensions. Explicit `TCELL_COLS` and
`TCELL_LINES` overrides fix the dimensions for test transports such as serial
and should be left unset during a native resize test. Native `vt` handles
mouse input locally in the previously tested setup. Use the function keys
and Escape in that environment. See [earlier native viewer and editor
validation](viewer_editor_validation.md).
