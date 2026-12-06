# Process namespace explorer

This document describes the current design and delivery scopes. When a decision changes or an increment is completed, revise the relevant sections in place and remove superseded text. Keep history in a separate file "namespace_explorer_log.md".

## Target behavior

On Plan 9 and 9front, replace the one-row placeholder above the file panes with a keyboard-accessible namespace selector. The header shows the active context, initially **Current namespace**, and opens a process picker by PID and process name. Returning to the current namespace restores its saved pane paths. On other operating systems, omit the selector and collapse the header row. The feature uses Plan 9 process and file namespace semantics.

The selector applies to both panes. Selecting a process first shows its namespace description and whether a browsable tree is available. Once a tree is available, load both panes from the selected namespace's logical root `/`. Commit the switch only after both initial views load. On denial, process exit, or an unavailable export, keep the active context and display the reason. Keep `-a` and `-b` as startup paths for the current namespace.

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

1. **Validate native attachment.** Verified `exportfs -R` over a private pipe on 9front amd64 build 11952 in QEMU. The test starts an exporter with `RFNAMEG`, binds a different directory at the same path, and compares both processes' `/proc/<pid>/ns` descriptions. A native mount lists and reads the target through 9ofm's directory model while the caller retains its original view. The export rejects write-open and file creation. The probe covers a cooperating process and a temporary subtree.
2. **Inspect processes.** The Plan 9 header opens the picker with `Ctrl+N`. The picker lists visible PIDs and process names, and shows `/proc/<pid>/ns` including the working-directory entry. `Enter` inspects, `Tab` moves focus between the list and description, and `Esc` restores pane focus. The row is omitted from other builds. Attachment becomes available in increment 4.
3. **Route pane reads through a filesystem session.** Startup, navigation, and refresh now use one rooted `fs.FS` per context. Directory entries and ancestor metadata resolve within that session. Both pane views are prepared before either is replaced, and read-only sessions disable file operations. Tests cover distinct trees at the same logical paths, parent navigation, and a failed second-pane load. The native export probe also verifies that a mounted tree exposes `/marker` without its transport prefix.
4. **Attach and browse a read-only export.** The picker accepts `/srv/name` after inspection, revalidates the selected process before and after loading both roots, and displays the selected PID in the header. Enter submits the export field. `Ctrl+L` from the picker returns to the saved local paths. Failed attachment keeps the active panes. An active export read failure appears in the header and picker. File-changing commands stay disabled in export views. Live browsing through Drawterm was confirmed with PID 939 and a published test directory.
5. **Evaluate reconstruction.** The native probe reproduced accessible paths but found silent partial replay and an unrecoverable unnamed mount on 9front build 11952. The picker continues to use explicit read-only exports. See the probe results below.

## Reconstruction probe

The [native probe](commander/namespace_reconstruction_plan9_test.go) compares a cooperating process's live view with native replay in isolated helpers. It ran on 9front amd64 build 11952 in QEMU. Run it on another 9front installation with `go test -v -run '^TestNamespaceReconstruction$' ./commander`, or cross-compile the commander test binary and run it in the guest with the same test filter.

- Replay of the fixture's accessible operations with `auth/newns -a` restored a bind, union precedence and entries from the lower layer, the working directory, and the named service. The caller's namespace stayed intact.
- The unnamed mount appeared in the snapshot as `'#|/data'`. There was no per-process mount-channel registry, and both isolated replay of that mount and replay of the full snapshot hit the probe's three-second deadline.
- After renaming the bind source and removing access to the named service, `newns` still exited successfully. Debug output showed both failures, and the supposedly reconstructed tree exposed the local entry at the failed bind. The command also exited successfully after the target process and its namespace file had disappeared.

Defer a **Browse reconstructed namespace** action until the target build exposes the required channels and replay can report failures reliably. Continue to offer the published export for live views, including Drawterm mounts. The probe has no runtime integration and does not run `newns` against a user-selected process.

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

In 9ofm, open the picker with `Ctrl+N` and inspect that PID. Press `Tab` until the export field has focus, enter `/srv/9ofm-example`, and press `Enter`. Both panes start at the export root. To return, open the picker and press `Ctrl+L`. The shell or service operator owns the published `/srv` entry.
