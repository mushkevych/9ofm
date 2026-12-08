# Process namespace explorer

This document describes the current design and delivery scopes. When a decision changes or an increment is completed, revise the relevant sections in place and remove superseded text. Keep history in a separate file "namespace_explorer_log.md".

## Rules

- Commit after every completed increment. Review the diff, run the relevant tests and record their results before committing; use one focused commit per increment, with an informative commit message. Do not include unrelated changes or claim unexecuted tests passed. If an increment is blocked, document the blocker rather than marking it complete.
- Avoid trivial, obvious, redundant or otherwise bloated comments. Comments should explain non-obvious intent, invariants, platform quirks or design constraints, not restate the code. Keep required Go documentation and build directives.
- Concentrate on quality and DRY code. Reuse the existing session abstraction, UI primitives, event routing and test fixtures where appropriate. Prefer small cohesive functions, idiomatic Go, explicit error handling and clear ownership of resources. Avoid speculative abstractions, unnecessary dependencies and duplicated logic.
- **Plan 9/9front first.** 9ofm is primarily a Plan 9/9front file manager. Preserve completed functionality on the target platforms; prioritize native namespace semantics, correctness, usability and performance over portability. Do not introduce abstractions, dependencies or feature-parity requirements solely to support other operating systems.
- **Other operating systems: best-effort compatibility and mandatory safety.** Keep existing non-Plan 9 builds viable where practical. Namespace-specific features must be omitted or explicitly unavailable outside Plan 9; do not emulate them. Unsupported operations must fail gracefully, without panics, unintended filesystem mutations, data loss or destructive fallback to the local filesystem. No feature parity or extensive non-Plan 9 testing is required.
- Run formatting, relevant automated tests, Plan 9 cross-builds and native checks appropriate to the increment. Use lightweight non-Plan 9 build and smoke checks where practical, especially for shared filesystem-operation code; exercise destructive-operation safeguards only in disposable test directories or fixtures. Record native checks that could not be run and any known compatibility limitations.
- Update this plan and `namespace_explorer_log.md` as each increment is completed. Keep reconstruction experiments in [namespace_reconstruction_research.md](namespace_reconstruction_research.md); do not promote experimental capabilities to production without meeting its integration gate.

## Target behavior

On Plan 9 and 9front, show a keyboard-accessible namespace selector above the file panes. The header shows the active context, initially **Current namespace**, and opens a process picker by PID and process name. Returning to the current namespace restores its saved pane paths. On other operating systems, omit the selector and collapse the header rows; namespace actions must be unavailable and must not fall back to local filesystem operations. The feature uses Plan 9 process and file namespace semantics and does not require an equivalent on other operating systems.

The selector applies to both panes. Selecting a process displays its identity and capability status. Viewing a namespace description or topology never changes the active filesystem context. Only an explicit Attach action, or a future validated Reconstruct action, may prepare a new filesystem session. On first attachment, load both panes from the export’s logical root `/`. On reattachment to the same live service, restore each pane’s saved path where possible. Commit the context switch only after both views load. On denial, process exit, an unavailable export or an incomplete reconstruction, keep the active context and display the reason. Keep `-a` and `-b` as startup paths for the current namespace.

## Context Viewer (Ctrl+N)

The process picker evolves into a modal Context Viewer. Use the existing cview and tcell dependencies; do not introduce a second UI framework. The following layout is illustrative; adapt it to the actual terminal size and existing application styling.

```text
+----------------------- Context Viewer (Ctrl+N) -----------------------+
| Filter: rc_                                                          |
+--------------------------------+--------------------------------------+
| Processes                      | Namespace details                    |
| PID    NAME        USER        | PID: 939    Process: rc              |
| 102    rc          glenda    ^ | User: glenda                         |
| 341    rc          glenda    | | CWD: /usr/glenda                     |
| 582    rc          glenda    # |                                      |
|>939    rc          glenda    # | Inspection: Available                |
| 942    rc          glenda    | | Attachment: Available                |
| 961    rc          glenda    | | Reconstruction: Unsupported          |
| 984    rc          glenda    v | Export: /srv/9ofm-939                 |
| 7 of 248 processes             |                                      |
+--------------------------------+--------------------------------------+
| F2 Filter  F3 View  F4 Attach  F5 Refresh  F6 Compare  F7 Reconstruct   |
| Ctrl+T Raw / View   Ctrl+G Group   Ctrl+L Local               Esc Exit |
+-----------------------------------------------------------------------+
```

Display independently scrollable process and namespace-detail areas, visible scroll indicators where space permits, and a footer with keyboard and clickable actions. At narrow sizes, wrap the footer or use a compact layout without hiding critical actions. Use text as well as color for capability states and errors. All example PIDs, paths and statuses above are illustrative.

### Actions and keyboard bindings

| Key | Footer action | Behavior |
| --- | --- | --- |
| F2 | Filter | Focus the process filter; match PID, name or user. |
| F3 / Enter | View | Inspect the selected process and show its recorded mount and bind topology. Never changes the active context. |
| F4 | Attach | Start the explicit read-only live 9P attachment workflow, using a selected or manually entered export endpoint. |
| F5 | Refresh | Refresh the process list and selected namespace details. Preserve selection and scroll position where possible. |
| F6 | Compare | Compare the selected description with 9ofm’s own process namespace. Show operation changes and working-directory changes separately. |
| F7 | Reconstruct | Experimental; disabled until the research integration gate is met and runtime capabilities are available. |
| Ctrl+T | Raw / View | Switch between structured records or changes and their original descriptions. |
| Ctrl+G | Group | Toggle groups of similar recorded descriptions. Each PID remains individually selectable. |
| Ctrl+L | Local | Return to the original namespace and restore its saved pane paths. |
| Tab / Shift+Tab | Focus | Cycle through focusable controls. |
| Esc | Exit | Close the viewer or dismiss its active subdialog; restore previous focus. |

Bindings are modal. The main file manager's function-key actions must not receive these events while the Context Viewer is open. Footer clicks and keyboard shortcuts must invoke the same action handlers. In the main process list, Enter is equivalent to F3. In a filter or export input, Enter may apply the filter or validate the endpoint, but cannot implicitly attach. Only the explicit Attach action (F4 or its clickable control, followed by any necessary explicit confirmation in the attachment dialog) may initiate a live attachment. This intentionally supersedes the historical Enter-to-submit attachment behavior from increment 4.

Unavailable actions remain visibly disabled with an explanation; F7 must not run `newns` on user-selected processes before the research gate is satisfied. Distinguish unsupported, unavailable, denied, loading and ready states. An available description does not prove that the target is attachable; a manually entered endpoint is operator-associated, not verified PID identity.

### Three distinct modes

- **View:** Read `/proc/<pid>/ns` as data. Show the original text and a structured mount/bind topology in recorded order. Highlight unknown records and identify named service paths and unnamed pipe channels where the description permits. This is not a filesystem listing or a reconstruction. Do not resolve target paths through 9ofm's own namespace and present the results as target contents.
- **Attach:** Browse the actual tree exposed by a cooperating 9P service through the existing isolated read-only session. Display its source, logical root and identity verification level.
- **Reconstruct:** Experimental isolated replay. Do not provide a browsable reconstructed context until the separate research plan's integration gate has been met. Never silently fall back to the local tree or label an approximation as the live target namespace.


## What 9front exposes

- `/proc/<pid>/status` provides the process name and user. `/proc/<pid>/ns` describes the process's namespace as text, including a final working-directory entry. The recorded paths can be stale. A readable description alone gives the application no access to the target tree. [9front proc(3)](https://man.aiju.de/3/proc)
- Use `srvfs -R` to publish a tree from within a cooperating process's namespace. The operator explicitly associates the selected PID with a `/srv/name` endpoint. The process description carries no proof that the endpoint serves that PID's tree. [9front exportfs(4)](https://man.aiju.de/4/exportfs)
- `newns` accepts the namespace description format. Replay depends on the original bindings and mount channels still being accessible. 9front build 11952 did not expose `/proc/<pid>/srv` in the probe. A proposed patch exposes mount channels there. [9front ns(1)](https://man.aiju.de/1/ns) · [9fans mount-channel proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html)

## Target architecture

- **Application and header.** Replace the placeholder in [application.go](../commander/application.go). The application owns the active context and swaps both pane models together on the UI event loop. Fetch process details and load candidate trees off the UI loop. Cancel superseded loads and discard their results. Restore focus when the picker closes.
- **Plan 9 process provider.** Enumerate numeric directories under `/proc` and query details on demand. Revalidate the selected process when opening a session and handle exit, PID reuse, and permission changes. Read the namespace description as data. Keep this provider behind a Plan 9 build constraint.
- **Filesystem session.** Local reads use the app's current namespace. For an attachment, a helper with `RFNAMEG` mounts the posted 9P service in its own namespace and returns directory entries and metadata over private pipes. Pane paths are relative to the export's logical `/`. The UI keeps its original namespace and terminal.
- **Operations and lifetime.** Disable copy, rename, move, mkdir and delete in attached sessions. The helper protocol exposes directory reads and metadata only, and the operator publishes the server in read-only mode. Cancel failed or superseded loads and close replaced sessions. A stalled helper reply has a deadline so a broken export cannot trap the user in the attached context. File operations across contexts are outside the initial scopes.

## Increment scopes

### Completed increments (1–12)

See [namespace_explorer_log.md](namespace_explorer_log.md) for implementation and validation records.

1. **Validate native attachment.** Verified `exportfs -R` over a private pipe on 9front amd64 build 11952 in QEMU. The test starts an exporter with `RFNAMEG`, binds a different directory at the same path, and compares both processes' `/proc/<pid>/ns` descriptions. A native mount lists and reads the target through 9ofm's directory model while the caller retains its original view. The export rejects write-open and file creation. The probe covers a cooperating process and a temporary subtree.
2. **Inspect processes.** The Plan 9 header opens the picker with `Ctrl+N`. The picker lists visible PIDs and process names, and shows `/proc/<pid>/ns` including the working-directory entry. `Enter` inspects, `Tab` moves focus between the list and description, and `Esc` restores pane focus. The row is omitted from other builds. Attachment becomes available in increment 4.
3. **Route pane reads through a filesystem session.** Startup, navigation, and refresh now use one rooted `fs.FS` per context. Directory entries and ancestor metadata resolve within that session. Both pane views are prepared before either is replaced, and read-only sessions disable file operations. Tests cover distinct trees at the same logical paths, parent navigation, and a failed second-pane load. The native export probe also verifies that a mounted tree exposes `/marker` without its transport prefix.
4. **Attach and browse a read-only export.** The picker accepts `/srv/name` after inspection, revalidates the selected process before and after loading both roots, and displays the selected PID in the header. Enter submits the export field. `Ctrl+L` from the picker returns to the saved local paths. Failed attachment keeps the active panes. An active export read failure appears in the header and picker. File-changing commands stay disabled in export views. Live browsing through Drawterm was confirmed with PID 939 and a published test directory.
5. **Evaluate reconstruction.** The native probe reproduced accessible paths but found silent partial replay and an unrecoverable unnamed mount on 9front build 11952. The picker continues to use explicit read-only exports. See the probe results below.

6. **Add Context Viewer actions and scrolling.** The modal provides View, Attach, Local, and Exit, and labels future actions as unavailable. Use F4 to open the export prompt and F4 or the Confirm button to submit it. The process and description regions scroll independently when the terminal delivers wheel events. The keyboard remains available in Rio and native `vt` environments where the terminal input path does not expose mouse reports.

7. **Filter and refresh processes.** F2 focuses a live, case-insensitive filter for PID, name, and user. The list is ordered by numeric PID and displays its result count. F5 refreshes the process snapshot and the selected description asynchronously. Selection follows the process directory identity across snapshots. If it disappears or changes, select a process explicitly before inspecting or attaching.

8. **Show recorded namespace topology.** F3 opens the ordered mount and bind records with destinations, sources, placement flags, and the working directory. Ctrl+T or its footer button switches to the raw description. Unknown and malformed records remain visible with line-level diagnostics. Channel labels describe recorded paths and leave accessibility and effective resolution unverified.

9. **Compare and group namespace descriptions.** F6 reports added, removed, changed and reordered records against 9ofm's process namespace. The comparison reports working-directory changes separately and provides both raw descriptions. Ctrl+G groups similar descriptions by canonical content, preserving the order of operations and excluding the working directory. Shared namespace identity remains unverified.

10a. **Publish a cooperative read-only export.** The Plan 9 `9ofm-export` helper publishes a directory from the caller's namespace and prints its manual attachment endpoint. It reserves the service name exclusively and holds it until the publisher stops. Exporting the namespace root requires explicit opt-in.

10b. **Register and discover cooperative exports.** The helper registers its endpoint for the publisher lifetime. The Context Viewer offers discovered endpoints in the F4 prompt and labels PID claims as unverified.

11. **Validate and manage attachment lifetime.** The viewer checks selected processes, registered publisher metadata, and native service entries through attachment. Both panes switch only after loading successfully. Canceling or replacing a session closes its helper. The helper restricts explicit viewer reads of export contents.

12. **Restore paths per namespace context.** The application remembers both panes for each export endpoint and native service identity. The header shows the context type, PID verification status, export root and availability. When a saved export path becomes unavailable, its pane starts at the export root and reports the reset.

## Reconstruction status

Increment 5 established that native replay can silently expose incorrect local files and cannot recover an unnamed mount on the tested 9front build 11952. Production reconstruction remains deferred. Keep the native probe as a regression test. See [namespace_reconstruction_research.md](namespace_reconstruction_research.md) for the original findings, research increments and explicit production integration gate. F7 is reserved but disabled until that gate is satisfied and the current system supports the required capabilities.

## Run the attachment probe

On 9front with Go installed, run `go test -v -run '^TestReadOnlyNamespaceExport$' ./commander/model`. Otherwise, cross-compile from the checkout, transfer `namespace.test` to 9front, and run it there.

```sh
GOOS=plan9 GOARCH=amd64 go test -c -o namespace.test ./commander/model
```

```rc
chmod +x namespace.test
./namespace.test -test.v -test.run '^TestReadOnlyNamespaceExport$' -test.timeout 30s
```

## Publish and browse an export

Build the companion on 9front with `go build -o 9ofm-export ./cmd/9ofm-export`. For an AMD64 cross-build, set `GOOS=plan9 GOARCH=amd64` and transfer the binary to the guest.

Run the helper from the cooperating namespace. Choose a directory whose contents you intend to share. The endpoint is owner-only and remains available while the foreground helper runs.

```rc
./9ofm-export 9ofm-example /path/to/tree
```

The helper prints `/srv/9ofm-example`. Supply `-allow-root` before the name to opt in to exporting `/`. The claimed target PID defaults to the publisher’s startup PID. Use `-target-pid pid` to supply another claim. The helper always exports from its own inherited namespace. Use a distinct name for each publisher. The native alternative is `srvfs -R 9ofm-example /path/to/tree`, with manual endpoint entry.

Open the Context Viewer with `Ctrl+N`, select the PID you want to associate with the export, and press `F3` or `Enter` to inspect it. Press `F4` to see registered exports. Tab from the endpoint field to the list and use the arrow keys and Enter to copy an endpoint into the field, or click an export. You can also type or replace the endpoint directly. Press `F4` again or activate Confirm to attach. On first attachment, both panes start at the export root. The registration’s claimed PID and the association chosen in the viewer are both unverified. After the process list loads, press `Ctrl+L` to restore the local paths.

Stop a foreground helper with the terminal interrupt. For a background helper, send an interrupt with `echo interrupt >/proc/publisher-pid/note`. The helper stops its exporter. Its registration and service are removed on descriptor close.

### Registration format

The publisher creates `/tmp/9ofm-export-registration-<service-name>` in its namespace. Discovery requires a shared view of that directory and the matching `/srv` registry. Both entries are created exclusively with mode `0600` and remove-on-close. An existing entry causes publication to fail and is preserved.

A registration is a UTF-8 JSON object, at most 4096 bytes. Version 1 includes these fields.

| Field | Meaning |
| --- | --- |
| `version` | Format version, currently `1`. |
| `endpoint` | Single-entry `/srv/name` path matching the registration filename. |
| `publisher_pid`, `publisher_user` | Startup PID and service owner reported by the publisher. |
| `publisher_qid` | Optional process directory Qid path, used to detect a replaced publisher PID. |
| `target_pid` | Unverified claimed target PID. |
| `root` | Absolute, cleaned path to the published directory in the publisher’s namespace. |
| `created`, `lifetime` | RFC 3339 creation time and `"publisher"` lifetime. |
| `read_only` | Read-only intent, currently `true`. |
| `service_qid` | Numeric Qid path of the posted service, used to skip registrations for removed or replaced entries. |

Discovery skips unreadable, malformed, or stale records. It checks owner-only permissions and compares the recorded service Qid and owner to native service metadata. These checks are used to select suggestions. The endpoint, root, read-only intent, and PID claims remain untrusted. Discovery does not mount the service or read the claimed root. Explicit attachment uses the existing isolated read-only session.

### Attachment validation and lifetime

When you choose a registration, its target PID claim must match the inspected process. Editing the endpoint returns to manual entry. The viewer still treats the PID association as unverified. It checks the selected process identity and the service entry before and after loading both panes. For a discovered endpoint, it also rereads the registration and checks the claimed publisher’s process directory against the native owner and recorded Qid. Older registrations without a publisher Qid can be checked for a live PID and matching owner. The kernel registry exposes service entry metadata. It does not attest which process posted the descriptor or which namespace the 9P server serves. The service entry checks around opening the posted transport are separate kernel operations.

A registration expires when the publisher closes it, the claimed publisher can no longer be checked, or the service entry disappears or changes. The attachment helper owns its mount and private pipes. Closing the viewer during attachment, choosing Local, replacing a context, or exiting the application cancels the applicable helper. A stalled reply times out after 10 seconds. The viewer never removes the publisher’s registration or service. A failed attachment leaves both panes on their active context.

The publisher uses `exportfs -R`. The attachment helper exposes directory listing, stat, and explicit F3 content reads. It caps each content read at 4 MiB and rejects known device, process, network and control paths, including nested occurrences. Set `9OFM_EXPORT_VIEW_PREFIX` to a clean absolute export path such as `/docs` to restrict F3 to that subtree. Plan 9 mounts can hide synthetic files under ordinary names. A publisher should expose only a subtree intended for browsing.

### Returning to a context

Pane history lasts for the current 9ofm process. Local has its own pair of paths. Export history is keyed by the endpoint and native service identity, so selecting the same PID or reusing an endpoint name for a replacement service starts with fresh paths. A first attachment opens both panes at logical `/`.

If a saved export directory is missing, inaccessible, or replaced by a file, 9ofm tries logical `/` for that pane and displays which pane was reset. The other pane keeps its saved path if it loads successfully. A transport failure or failed root load leaves the previous context active. Returning to Local loads the saved Local paths as a pair and reports an error if either cannot be loaded.

The header shows Local or the 9P context, the operator-associated PID and its unverified status, and the endpoint and claimed source root when registered. For manual endpoints, the header shows the logical root `/`. The 9P header reports unavailability when directory access detects it. Both header rows open the viewer with a click. Ctrl+N opens it from a pane or header and focus returns to the pane when the viewer closes. F5 refreshes the process list and inspected details. Reopening the attachment prompt scans registrations again.
