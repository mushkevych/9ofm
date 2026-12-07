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

## Increment 8 · December 6, 2026

F3 opens a topology view of the selected process's recorded namespace operations. It shows each source and destination in description order, with replace, before, or after placement and the original flags. Mounts show their tree specifier where present. Named service paths and unnamed pipe paths are identified where the description provides enough information. The viewer makes no filesystem lookups to check those paths.

The parser keeps the raw description and physical records, decodes Plan 9 single-quoted words and doubled apostrophes, and annotates unknown and malformed lines. Quoted operands that span physical lines are retained in Raw and produce diagnostics in the line-based topology. Ctrl+T and the footer button toggle Raw and Topology, each with its own scroll position. F5 preserves the active view for the same process.

- macOS ARM64 application build and `go test ./...` passed.
- The Plan 9 AMD64 application and commander test binaries cross-compiled, and the full commander suite passed on native 9front AMD64 in QEMU.
- In a native serial smoke test, F3 displayed PID 1's recorded topology, Ctrl+T exposed the original records, F5 retained Raw, and Escape returned to the local panes. Automated modal coverage also verified the clickable toggle and restoration of the topology scroll position.
- Graphical Rio, Drawterm, and `vt` input were unverified for this increment.

## Increment 9 · December 6, 2026

F6 compares 9ofm’s process namespace with the selected process. The structured comparison shows working-directory changes separately and marks additions, removals, changes, and relative reordering in the recorded operations. Matching pairs identical operations first, then pairs unmatched records of the same kind and destination in recorded order. Unknown and malformed records are compared as literal text. Ctrl+T exposes both labeled raw descriptions.

Ctrl+G enables similarity grouping for the current process snapshot. The groups require equality of ordered canonical operations, preserve unknown text literally, and exclude the working directory. Every PID retains a selectable row. Unreadable descriptions stay ungrouped, and the viewer treats the result as description similarity with shared namespace identity unverified.

- macOS ARM64 application build and `go test ./...` passed. Fixtures cover added, removed, reordered, and changed operations, union flags, unknown records, and CWD-only changes.
- The Plan 9 AMD64 application and commander test binaries cross-compiled. The full commander suite passed on native 9front AMD64 in QEMU, including grouping, independent PID selection, raw comparison, and attachment isolation.
- In a native serial smoke test, F6 compared PID 1 with 9ofm, Ctrl+T showed the raw comparison, and Ctrl+G grouped and ungrouped all 37 process rows. Escape returned to the local panes. Graphical Rio, Drawterm, and `vt` input were unverified.

## Increment 10a · December 6, 2026

The Plan 9-only `9ofm-export` command publishes an explicit subtree with native `exportfs -R`. Exporting the namespace root requires `-allow-root`. The helper reserves a mode-0600 `/srv` entry exclusively and holds its remove-on-close descriptor for the lifetime of the foreground publisher. An interrupt stops the exporter and removes the service. The printed endpoint can be entered in the existing Context Viewer.

- macOS ARM64 `go test ./...` passed. The Plan 9 AMD64 helper, helper tests, and native export probe cross-compiled.
- The 9front AMD64 native helper suite verified two independent mounts, write-open and create refusal, root opt-in, permission denial, name collisions, and cleanup. The existing `TestReadOnlyNamespaceExport` probe also passed.
- A native serial smoke test manually attached to both published endpoints and showed their distinct markers in both panes. After returning to the local panes, a separate shutdown check sent an interrupt with a client still mounted. The helper exited cleanly, its endpoint disappeared, and the client could no longer read its export.
- In the existing 9ofm binary, Ctrl+L issued while the process list was still loading had to be retried once loading finished. F10 Quit deadlocked in the serial harness. Both observations concern the existing application. Graphical Rio, Drawterm, and `vt` were unverified for this increment.

## Increment 10b · December 7, 2026

The publisher records its startup PID, service owner, claimed target PID, export root, creation time, lifetime, and read-only intent. It creates the registration exclusively with owner-only permissions and holds it open for removal on close. The Context Viewer checks bounded records against native service metadata, shows available endpoints and unverified PID claims, and fills the editable endpoint field when the operator chooses a registration. Attachment still requires F4 or Confirm.

- macOS ARM64 `go test ./...` and the application build and version command passed. The Plan 9 AMD64 application, publisher, and test binaries cross-built.
- On 9front AMD64 in QEMU, the registry and publisher suites passed. They covered two simultaneous exports with distinct roots, absent and replaced services, malformed and oversized records, collisions, read and write permission denial, and cleanup of services and registrations. The existing read-only export probe and the full commander suite passed.
- The 9front serial smoke test discovered both publishers, selected each registration and confirmed with F4, restored the local panes, and attached to a manually entered `srvfs -R` endpoint. Interrupting the publishers removed both registrations and services. The default publisher PID matched the PID reported by rc.
- Ctrl+L during process-list loading and the serial F10 Quit deadlock remain open. Graphical Rio, Drawterm, and `vt` were unverified.

## Increment 11 · December 7, 2026

Attachment checks the selected process and the native service entry before mounting and after both pane views load. The isolated helper also checks the service entry around opening its posted transport. For a discovered endpoint, the app rereads the registration, checks the claimed publisher’s live process directory and owner, and requires the target PID claim to match the inspected PID. The registration’s new optional publisher Qid detects replacement of that process directory. Ownership of the actual 9P server and the selected PID’s relationship to the exported tree remain unverified.

The UI takes ownership of a candidate helper only when its queued context switch runs. Canceling a pending request or replacing a session closes its helper and reaps its mount without modifying the service entry. The publisher continues to use native read-only export. Explicit F3 reads stay within the helper’s byte limit and path policy, including the optional content prefix.

- macOS ARM64 tests, build, and version command passed. The Plan 9 AMD64 application, publisher, and test binaries cross-built.
- Native 9front AMD64 registry, publisher, commander, and read-only probe tests passed. Coverage included PID exit and reuse detection, inconsistent metadata, missing and denied services, timed-out and canceled helpers, client cleanup with the owner’s service still posted, second-pane load failure, denied mutations, and restricted content paths.
- A 9front serial smoke test attached to two discovered exports in succession, returned to Local with one Ctrl+L issued during process-list loading, and attached to a manually entered endpoint. Ctrl+C restored the shell, and interrupting the publishers removed their registrations and services.
- Serial F10 Quit and graphical Rio, Drawterm, and `vt` were unverified for this increment.

## Increment 12 · December 7, 2026

The explorer keeps an in-memory pair of pane paths for Local and for each endpoint’s native service identity. Reattaching to a matching service restores each pane independently. A missing, inaccessible, or replaced saved directory resets that pane to the export root. Both views must load before the application switches contexts.

The two-row header shows the context type, endpoint, claimed source root for a registration, PID verification level, and path reset feedback. Directory access updates the availability indicator. Both header rows open the viewer by click, and returning from the viewer restores pane focus. On application exit, an active helper has a bounded interval to finish cleanup.

- On 9front AMD64, the full commander, publisher, and registry suites passed alongside the native read-only export probe. Tests covered service identity changes, missing saved paths and paths with an ancestor replaced by a file, failed second-pane loads, context labels, and narrow Context Viewer scrolling, refresh, and mouse and keyboard actions.
- The 9front serial smoke test completed Local → export A → export B → Local → export A. Both distinct saved Local paths and both distinct saved A paths were restored. Exiting with A active left no helper mount directories. Interrupting the publishers removed both service entries and registrations.
- Plan 9 AMD64 cross-builds and macOS ARM64 tests and build passed. A macOS pseudo-terminal smoke test confirmed that Ctrl+N left the file panes active, the helper invocation was rejected, and the disposable pane files were unchanged. The harness terminated the app after those checks.
- F10 Quit in the serial harness and graphical Rio, Drawterm, and `vt` were unverified for this increment.

## Follow-up validation · December 7, 2026

The user confirmed that 9ofm starts and runs in Rio. This confirms launch and basic operation. The report did not cover the full Context Viewer workflow in Rio.

The new unit tests distinguish recoverable saved-path failures from transport errors and check that a failed root fallback reports the affected pane. The picker tests reject a registration claiming a different PID and check that editing the endpoint clears the chosen registration without submitting the attachment.

macOS `go test ./...` passed. The Plan 9 AMD64 binaries cross-built, and the full commander, publisher, and registry suites and the native read-only export probe passed on 9front.
