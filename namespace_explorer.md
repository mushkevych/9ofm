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

On Plan 9 and 9front, replace the one-row placeholder above the file panes with a keyboard-accessible namespace selector. The header shows the active context, initially **Current namespace**, and opens a process picker by PID and process name. Returning to the current namespace restores its saved pane paths. On other operating systems, omit the selector and collapse the header row; namespace actions must be unavailable and must not fall back to local filesystem operations. The feature uses Plan 9 process and file namespace semantics and does not require an equivalent on other operating systems.

The selector applies to both panes. Selecting a process displays its identity and capability status. Viewing a namespace description or topology never changes the active filesystem context. Only an explicit Attach action, or a future validated Reconstruct action, may prepare a new filesystem session. On first attachment, load both panes from the export's logical root `/`. Commit the context switch only after both initial views load. On denial, process exit, an unavailable export or an incomplete reconstruction, keep the active context and display the reason. Keep `-a` and `-b` as startup paths for the current namespace.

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
| Enter View                 Ctrl+L Local                      Esc Exit |
+-----------------------------------------------------------------------+
```

Display independently scrollable process and namespace-detail areas, visible scroll indicators where space permits, and a footer with keyboard and clickable actions. At narrow sizes, wrap the footer or use a compact layout without hiding critical actions. Use text as well as color for capability states and errors. All example PIDs, paths and statuses above are illustrative.

### Actions and keyboard bindings

| Key | Footer action | Behavior |
| --- | --- | --- |
| F2 | Filter | Focus the process filter; match PID, name or user. |
| F3 / Enter | View | Inspect the selected process's namespace description and, once implemented, its structured topology. Never changes the active context. |
| F4 | Attach | Start the explicit read-only live 9P attachment workflow, using a selected or manually entered export endpoint. |
| F5 | Refresh | Refresh the process list and selected namespace details. Preserve selection and scroll position where possible. |
| F6 | Compare | Compare the selected and current namespace descriptions without attaching. |
| F7 | Reconstruct | Experimental; disabled until the research integration gate is met and runtime capabilities are available. |
| Ctrl+L | Local | Return to the original namespace and restore its saved pane paths. |
| Tab / Shift+Tab | Focus | Cycle through focusable controls. |
| Esc | Exit | Close the viewer or dismiss its active subdialog; restore previous focus. |

Bindings are modal. The main file manager's function-key actions must not receive these events while the Context Viewer is open. Footer clicks and keyboard shortcuts must invoke the same action handlers. In the main process list, Enter is equivalent to F3. In a filter or export input, Enter may apply the filter or validate the endpoint, but cannot implicitly attach. Only the explicit Attach action (F4 or its clickable control, followed by any necessary explicit confirmation in the attachment dialog) may initiate a live attachment. This intentionally supersedes the historical Enter-to-submit attachment behavior from increment 4.

Unavailable actions remain visibly disabled with an explanation; F7 must not run `newns` on user-selected processes before the research gate is satisfied. Distinguish unsupported, unavailable, denied, loading and ready states. An available description does not prove that the target is attachable; a manually entered endpoint is operator-associated, not verified PID identity.

### Three distinct modes

- **View:** Read `/proc/<pid>/ns` as data. Show raw text and, when implemented, a structured mount/bind topology. This is not a filesystem listing or a reconstruction. Do not resolve target paths through 9ofm's own namespace and present the results as target contents.
- **Attach:** Browse the actual tree exposed by a cooperating 9P service through the existing isolated read-only session. Display its source, logical root and identity verification level.
- **Reconstruct:** Experimental isolated replay. Do not provide a browsable reconstructed context until the separate research plan's integration gate has been met. Never silently fall back to the local tree or label an approximation as the live target namespace.


## What 9front exposes

- `/proc/<pid>/status` provides the process name and user. `/proc/<pid>/ns` describes the process's namespace as text, including a final working-directory entry. The recorded paths can be stale. A readable description alone gives the application no access to the target tree. [9front proc(3)](https://man.aiju.de/3/proc)
- Use `srvfs -R` to publish a tree from within a cooperating process's namespace. The operator explicitly associates the selected PID with a `/srv/name` endpoint. The process description carries no proof that the endpoint serves that PID's tree. [9front exportfs(4)](https://man.aiju.de/4/exportfs)
- `newns` accepts the namespace description format. Replay depends on the original bindings and mount channels still being accessible. 9front build 11952 did not expose `/proc/<pid>/srv` in the probe. A proposed patch exposes mount channels there. [9front ns(1)](https://man.aiju.de/1/ns) · [9fans mount-channel proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html)

## Target architecture

- **Application and header.** Replace the placeholder in [application.go](commander/application.go). The application owns the active context and swaps both pane models together on the UI event loop. Fetch process details and load candidate trees off the UI loop. Cancel superseded loads and discard their results. Restore focus when the picker closes.
- **Plan 9 process provider.** Enumerate numeric directories under `/proc` and query details on demand. Revalidate the selected process when opening a session and handle exit, PID reuse, and permission changes. Read the namespace description as data. Keep this provider behind a Plan 9 build constraint.
- **Filesystem session.** Local reads use the app's current namespace. For an attachment, a helper with `RFNAMEG` mounts the posted 9P service in its own namespace and returns directory entries and metadata over private pipes. Pane paths are relative to the export's logical `/`. The UI keeps its original namespace and terminal.
- **Operations and lifetime.** Disable copy, rename, move, mkdir and delete in attached sessions. The helper protocol exposes directory reads and metadata only, and the operator publishes the server in read-only mode. Cancel failed or superseded loads and close replaced sessions. A stalled helper reply has a deadline so a broken export cannot trap the user in the attached context. File operations across contexts are outside the initial scopes.

## Increment scopes

### Completed increments (1–6)

See [namespace_explorer_log.md](namespace_explorer_log.md) for implementation and validation records.

1. **Validate native attachment.** Verified `exportfs -R` over a private pipe on 9front amd64 build 11952 in QEMU. The test starts an exporter with `RFNAMEG`, binds a different directory at the same path, and compares both processes' `/proc/<pid>/ns` descriptions. A native mount lists and reads the target through 9ofm's directory model while the caller retains its original view. The export rejects write-open and file creation. The probe covers a cooperating process and a temporary subtree.
2. **Inspect processes.** The Plan 9 header opens the picker with `Ctrl+N`. The picker lists visible PIDs and process names, and shows `/proc/<pid>/ns` including the working-directory entry. `Enter` inspects, `Tab` moves focus between the list and description, and `Esc` restores pane focus. The row is omitted from other builds. Attachment becomes available in increment 4.
3. **Route pane reads through a filesystem session.** Startup, navigation, and refresh now use one rooted `fs.FS` per context. Directory entries and ancestor metadata resolve within that session. Both pane views are prepared before either is replaced, and read-only sessions disable file operations. Tests cover distinct trees at the same logical paths, parent navigation, and a failed second-pane load. The native export probe also verifies that a mounted tree exposes `/marker` without its transport prefix.
4. **Attach and browse a read-only export.** The picker accepts `/srv/name` after inspection, revalidates the selected process before and after loading both roots, and displays the selected PID in the header. Enter submits the export field. `Ctrl+L` from the picker returns to the saved local paths. Failed attachment keeps the active panes. An active export read failure appears in the header and picker. File-changing commands stay disabled in export views. Live browsing through Drawterm was confirmed with PID 939 and a published test directory.
5. **Evaluate reconstruction.** The native probe reproduced accessible paths but found silent partial replay and an unrecoverable unnamed mount on 9front build 11952. The picker continues to use explicit read-only exports. See the probe results below.

6. **Add Context Viewer actions and scrolling.** The modal provides View, Attach, Local, and Exit, and labels future actions as unavailable. Use F4 to open the export prompt and F4 or the Confirm button to submit it. The process and description regions scroll independently when the terminal delivers wheel events. The keyboard remains available in Rio and native `vt` environments where the terminal input path does not expose mouse reports.

### Pending increments (7–12)

Complete the following in order, with a separate commit per increment. Each increment should leave the application usable and independently testable. Keep unimplemented actions visibly unavailable rather than providing stub actions that appear to succeed.

#### Increment 7 — Process filtering, sorting and refresh

- Implement F2 and F5. Match PID, process name and user; sort numerically by PID by default. Preserve selection by process identity rather than row index; do not silently select a reused PID as the prior process.
- Perform process enumeration and detail reads off the UI event loop; cancel superseded requests, discard stale results and handle exits and permission failures without crashing. Reuse the existing process provider.
- Add status and process counts for filtered and unfiltered results. No-match results and disappearing processes must be handled explicitly.
- **Acceptance:** Test numeric sorting, partial and exact matches, case handling, empty results, refresh under process churn, selection/scroll preservation where possible, and cancellation. UI remains responsive with 200 or more rows.

#### Increment 8 — Structured namespace parser and topology viewer

- Parse supported `/proc/<pid>/ns` records into an ordered representation of bind/mount operations, flags, paths, named/unnamed channels and the working directory. Follow Plan 9 quoting rules; preserve raw lines, order, and unknown/malformed records with diagnostics. Do not execute the text.
- Add raw and topology views to F3. Show mount/bind destinations and union operation ordering; distinguish recorded topology from verified effective resolution. Include source/target paths and inaccessible or unknown records. Avoid pretending unlisted directories are absent.
- **Acceptance:** Fixture tests for quoted paths, union flags/order, unnamed mounts, CWD, unknown/malformed lines and empty input; raw source remains accessible. Inspection does not create a session or change either pane.

#### Increment 9 — Namespace comparison and similarity grouping

- Implement F6 for current-versus-selected descriptions. Compare ordered operations and report added, removed, changed or reordered records and CWD separately. Keep raw comparison available when parsing is incomplete.
- Offer optional grouping by normalized description fingerprint, excluding CWD and preserving operation order. Label groups as similar descriptions, not verified shared namespaces. Do not merge or hide individual processes by default; confirm canonical content equality when grouping by hash.
- **Acceptance:** Test distinct order, union flags, unknown records and CWD-only changes; users can still select each PID independently. No attachment or context change during comparison.

#### Increment 10 — Cooperative export helper and discovery

- Evaluate a small Plan 9 companion utility, provisionally `9ofm-export`, that inherits the cooperating namespace and reuses native `srvfs -R` or `exportfs -R`. Prefer a limited subtree; whole-root export requires explicit consent. Merely providing a target PID does not confer access to that namespace.
- Design a documented service discovery/registration format containing endpoint, publisher identity, claimed target identity, export root, creation/lifetime metadata and read-only intent. Treat external registration as untrusted data; restrict permissions and avoid name collisions.
- Preserve manual endpoint entry as a fallback. Mark automatically discovered but unverified PID associations as claims, not facts.
- **Acceptance:** Multiple exports, distinct namespace fixtures, unavailable/stale registrations, name collisions, permission denial and cleanup. Existing read-only session and native probe continue to pass.

#### Increment 11 — Attachment validation and lifecycle

- Strengthen revalidation at selection and attachment; distinguish verified session/publisher identity from operator-assigned PID and unverifiable target identity. Reject inconsistent metadata and do not claim identity proof the platform cannot supply.
- Define export ownership, expiry, cleanup and cancellation; never delete services owned by another operator. Maintain atomic two-pane switching and prevent late results from replacing newer sessions.
- Enforce read-only operations at the application/session layer and exporter. Review exposure of synthetic/device files: read-only is not synonymous with safe-to-read. Support path restrictions and avoid unsolicited reads of side-effecting files. Apply the same policy to any future file viewer/editor integration.
- **Acceptance:** PID exit/reuse, mismatched metadata, stale/denied service, hung helper, cancellation, replaced session cleanup, failed second-pane load and blocked write operations. Verify current namespace and terminal remain unchanged.

#### Increment 12 — Context navigation history and usability

- Store last valid left/right pane paths per context/session identity (not PID alone). On first attachment start at `/`; on returning to the same valid context restore saved paths where possible, otherwise fall back explicitly to its logical root. Always restore saved local pane paths when switching back.
- Show active context type, identity/verification status and export root in the header. Clearly identify disconnected or unavailable sessions; avoid silent local fallback.
- Review layout, tab order, mouse/keyboard parity, resizing and refresh behavior. Keep both panes on one context; independent per-pane contexts and cross-context file operations are outside this phase.
- **Acceptance:** Switch local → export A → export B → local → A; test unavailable saved paths, changed endpoints, failed initial loads, context labeling, and resource cleanup. Where practical, smoke-test a non-Plan 9 build: namespace actions remain unavailable, unsupported requests fail gracefully, and no unintended filesystem changes occur. Feature parity is not an acceptance criterion.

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

## Browse a published export

In a cooperating 9front shell, publish the directory and keep the shell open. Its PID identifies the context to select.

```rc
echo $pid
srvfs -R 9ofm-example /path/to/tree
```

Open the Context Viewer with `Ctrl+N`. Select the process, then press `F3` or `Enter` to inspect its namespace. Press `F4` to open the attachment prompt and enter `/srv/9ofm-example`. Press `F4` again or activate the Confirm button. Both panes start at the export root on first attachment. To return, open the viewer and press `Ctrl+L`. The shell or service operator owns the published `/srv` entry.
