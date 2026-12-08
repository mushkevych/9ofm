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
Remove, and quit. The source fixture was unchanged. The original README images
rendered the captured serial stream at its actual cell dimensions. A second
serial run changed `/env/COLS` and `/env/LINES` while the app was running.
The adapter rendered 120 × 48, 80 × 36, 80 × 24 with the size warning, and
120 × 48 again. This verified the native size polling path.

The initial run verified the serial path. The contrast correction below
adds graphical rio coverage.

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

## Graphite contrast correction

The original theme paired indexed white with ANSI cyan. On an eight-color
`xterm` path, tcell reduced white to ANSI color 7, and native `vt` used its
own gray for that index and bright turquoise for ANSI cyan. The reported
gray-on-turquoise pair measured about 1.40:1. ActionBar draws tcell styles
directly. The namespace header's cview button uses the explicitly assigned
label and background colors. A regression test constructs a button with
conflicting cview defaults and checks the rendered colors after styling.

Graphite now uses black on native `vt` turquoise. It omits bold on native
headers and focused actions because `vt` brightens ANSI black when bold
is set. True-color terminals retain white on `#005555` (8.64:1), and the
256-color fallback uses white on `#005F5F` (7.49:1 in the standard palette).
Other reduced palettes use bright cyan where available, or a high-contrast
neutral pair when standard eight-color cyan falls below 4.5:1. Simulated
ANSI tests check the rendered header, enabled action, and unfocused and
focused cview button at 8, 16, 88, 256, and 24-bit color capability.

On December 7, 2026, the corrected application ran inside native
`vt -xbr` in rio on an isolated 9front AMD64 QEMU guest. I sampled glyph
and background pixels from the framebuffer. The file manager, VIEW, and
EDIT headers and the enabled labels in all three footers and the Context
Viewer measured black on `#00AAAD`, or **7.35:1**. A keyboard-focused
Context Viewer action measured black on `#7B7D7B`, or **5.06:1**. The
README images are cropped from the native 120 × 45 framebuffer captures.
The host race suite, host and Plan 9 static analysis, Linux cross-build,
and all eight native test binaries passed after the correction. Drawterm
was outside this graphical run.
