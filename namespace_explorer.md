# Process namespace explorer

This document describes the current design and delivery scopes. When a decision changes or an increment is completed, revise the relevant sections in place and remove superseded text. Keep history in a separate file "namespace_explorer_log.md".

## Target behavior

On Plan 9 and 9front, replace the one-row placeholder above the file panes with a keyboard-accessible namespace selector. The header shows the active context, initially **Current namespace**, and opens a process picker by PID and process name. Returning to the current namespace restores its saved pane paths. On other operating systems, omit the selector and collapse the header row. The feature uses Plan 9 process and file namespace semantics.

The selector applies to both panes. Selecting a process first shows its namespace description and whether a browsable tree is available. Once a tree is available, load both panes from the selected namespace's logical root `/`. Commit the switch only after both initial views load. On denial, process exit, or an unavailable export, keep the active context and display the reason. Keep `-a` and `-b` as startup paths for the current namespace.

## What 9front exposes

- `/proc/<pid>/status` provides the process name and user. `/proc/<pid>/ns` describes the process's namespace as text, including a final working-directory entry. The recorded paths can be stale. A readable description alone gives the application no access to the target tree. [9front proc(3)](https://man.aiju.de/3/proc)
- Use `exportfs -R` to expose a tree from within a cooperating process's namespace. The probe verified a private pipe transport on 9front. The first application attachment should accept an explicitly associated, operator-provided read-only export. [9front exportfs(4)](https://man.aiju.de/4/exportfs)
- Reconstruction in a helper is a separate experiment. `newns` accepts the namespace description format, but replay depends on the availability of the original bindings and mount channels. A proposed 9front patch exposes mount channels under `/proc/<pid>/srv`. Verify what the installed kernel supports before depending on that interface. A replayed context should be labeled **Reconstructed** and should report incomplete mounts. [9front ns(1)](https://man.aiju.de/1/ns) · [9fans mount-channel proposal](https://www.mail-archive.com/9fans%409fans.net/msg44615.html)

## Target architecture

- **Application and header.** Replace the placeholder in [application.go](commander/application.go). The application owns the active context and swaps both pane models together on the UI event loop. Fetch process details and load candidate trees off the UI loop. Cancel superseded loads and discard their results. Restore focus when the picker closes.
- **Plan 9 process provider.** Enumerate numeric directories under `/proc` and query details on demand. Revalidate the selected process when opening a session and handle exit, PID reuse, and permission changes. Read the namespace description as data. Keep this provider behind a Plan 9 build constraint.
- **Filesystem session.** Add a small boundary around directory listing and metadata lookup. The local implementation uses the app's current namespace. The attached implementation uses a read-only 9P export through a session-scoped connection or isolated helper. Keep logical paths such as `/dev` separate from transport paths. Resolve all navigation and refreshes through the selected session, and make `..` at its logical root stay there. Reuse the existing tree and rendering model. Keep namespace changes out of the UI process so its terminal and configuration remain accessible.
- **Operations and lifetime.** Disable mutating commands while an attached session is active, including copy, rename, move, mkdir and delete. The export also enforces read-only access. Close failed, superseded, and replaced sessions and any owned helper resources. If an active export disconnects, keep its context visible and offer a return to the local panes. File operations across contexts are outside the initial scopes.

## Increment scopes

1. **Validate native attachment.** Verified `exportfs -R` over a private pipe on 9front amd64 build 11952 in QEMU. The test starts an exporter with `RFNAMEG`, binds a different directory at the same path, and compares both processes' `/proc/<pid>/ns` descriptions. A native mount lists and reads the target through 9ofm's directory model while the caller retains its original view. The export rejects write-open and file creation. The probe covers a cooperating process and a temporary subtree.
2. **Inspect processes.** The Plan 9 header opens the picker with `Ctrl+N`. The picker lists visible PIDs and process names, and shows `/proc/<pid>/ns` including the working-directory entry. `Enter` inspects, `Tab` moves focus between the list and description, and `Esc` restores pane focus. The row is omitted from other builds. Attachment becomes available in increment 4.
3. **Route pane reads through a filesystem session.** Startup, navigation, and refresh now use one rooted `fs.FS` per context. Directory entries and ancestor metadata resolve within that session. Both pane views are prepared before either is replaced, and read-only sessions disable file operations. Tests cover distinct trees at the same logical paths, parent navigation, and a failed second-pane load. The native export probe also verifies that a mounted tree exposes `/marker` without its transport prefix.
4. **Attach and browse a read-only export.** Associate the selected process with an explicit export, open it, and rebuild both panes from its root. Verify return to the local context, repeated switches, denied access, process exit, and connection loss. Confirm that the terminal stays attached and file commands cannot mutate the selected tree.
5. **Evaluate reconstruction.** Prototype replay in a disposable helper only after the live export path works. Use the target installation's supported interfaces and verify unions, mount order, inaccessible mounts, and stale paths. Ship reconstruction only if its behavior and limitations can be presented clearly in the picker.

## Run the attachment probe

On 9front with Go installed, run `go test -v -run '^TestReadOnlyNamespaceExport$' ./commander/model`. Otherwise, cross-compile from the checkout, transfer `namespace.test` to 9front, and run it there.

```sh
GOOS=plan9 GOARCH=amd64 go test -c -o namespace.test ./commander/model
```

```rc
chmod +x namespace.test
./namespace.test -test.v -test.run '^TestReadOnlyNamespaceExport$' -test.timeout 30s
```
