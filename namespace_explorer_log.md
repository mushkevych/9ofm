# Process namespace explorer log

## Increment 6 · December 6, 2026

The Context Viewer dispatches its footer buttons and keyboard actions through the same handlers. View reads the selected process description. Invoke Attach to open the endpoint field, then explicitly confirm the endpoint with F4 or the Confirm button. Escape dismisses that prompt before closing the viewer. The main page stays hidden while the viewer is open, and closing the viewer restores its previous focus.

cview 1.6.5 scrolls the list and description independently and draws their scrollbars. The process list keeps selection stable while scrolling and clamps the offset on resize. Keyboard navigation brings the selected process back into view.

Cocoa Drawterm's `scrollWheel:` handler sends Plan 9 mouse button masks 8 and 16. Rio exposes pointer input through `/dev/mouse`. The tcell 3.6.0 Plan 9 TTY reads `/dev/cons` and uses `/dev/consctl` and `/dev/wctl`. It has no `/dev/mouse` reader. Native `vt` reads its own `/dev/mouse` and handles pointer input locally. tcell can provide wheel events when a terminal supplies mouse reports through the console stream. Graphical input in Rio, Drawterm, and `vt` was unverified for this increment.

- macOS ARM64 `go test ./...` and application build passed.
- Plan 9 AMD64 application and commander test binaries cross-compiled.
- The commander suite passed on a 9front AMD64 QEMU guest. The Context Viewer test exercised 200 process rows, independent wheel routing, empty and short lists, list boundaries and resize clamping, keyboard focus, modal event isolation, and footer hit targets at 30 columns.
- A native serial smoke test opened the viewer with Ctrl+N, read PID 1 with F3, and opened the attachment prompt with F4. Enter retained the prompt. Explicit F4 confirmation of an absent service showed an error, and Escape restored the local panes.

## Increment 7 · December 6, 2026

F2 focuses a live, case-insensitive substring filter over PID, process name, and user. The list sorts by numeric PID and reports matching and total counts. F5 enumerates a fresh process list and rereads the selected description off the UI loop. Superseded requests are canceled and their results are discarded. Filtering and refresh retain selection and scroll position where possible. Losing the selection requires an explicit choice before a replacement can be inspected or attached.

Process identity uses the process directory's 9P device and Qid and is checked before and after namespace inspection. On the tested 9front build the Qid encodes the process slot and PID. An exact reuse of both identifiers would be indistinguishable through that metadata.

- macOS ARM64 tests, application build, and version command passed.
- Plan 9 AMD64 application and commander test binaries cross-compiled.
- The full commander suite passed in a native 9front AMD64 guest. New tests cover status field parsing, numeric sort, case-insensitive partial and exact matches, empty results, selection across reordered snapshots, a reused PID with a different Qid, and canceled reads.
- The 9front serial smoke test loaded 237 processes, filtered to 200 using uppercase `SLEEP`, and preserved the inspected PID across repeated F5 refreshes. After the 200 processes exited, F5 reported zero matches and cleared the stale description. Graphical Rio and Drawterm were unverified for this increment.
