# Process namespace explorer log

## Increment 6 · December 6, 2026

The Context Viewer dispatches its footer buttons and keyboard actions through the same handlers. View reads the selected process description. Invoke Attach to open the endpoint field, then explicitly confirm the endpoint with F4 or the Confirm button. Escape dismisses that prompt before closing the viewer. The main page stays hidden while the viewer is open, and closing the viewer restores its previous focus.

cview 1.6.5 scrolls the list and description independently and draws their scrollbars. The process list keeps selection stable while scrolling and clamps the offset on resize. Keyboard navigation brings the selected process back into view.

Cocoa Drawterm's `scrollWheel:` handler sends Plan 9 mouse button masks 8 and 16. Rio exposes pointer input through `/dev/mouse`. The tcell 3.6.0 Plan 9 TTY reads `/dev/cons` and uses `/dev/consctl` and `/dev/wctl`. It has no `/dev/mouse` reader. Native `vt` reads its own `/dev/mouse` and handles pointer input locally. tcell can provide wheel events when a terminal supplies mouse reports through the console stream. Graphical input in Rio, Drawterm, and `vt` was unverified for this increment.

- macOS ARM64 `go test ./...` and application build passed.
- Plan 9 AMD64 application and commander test binaries cross-compiled.
- The commander suite passed on a 9front AMD64 QEMU guest. The Context Viewer test exercised 200 process rows, independent wheel routing, empty and short lists, list boundaries and resize clamping, keyboard focus, modal event isolation, and footer hit targets at 30 columns.
- A native serial smoke test opened the viewer with Ctrl+N, read PID 1 with F3, and opened the attachment prompt with F4. Enter retained the prompt. Explicit F4 confirmation of an absent service showed an error, and Escape restored the local panes.
