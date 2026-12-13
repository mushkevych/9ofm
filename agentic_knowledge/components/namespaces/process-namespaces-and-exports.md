# Process namespaces and read-only exports

The Context Viewer is available on Plan 9 and 9front. It inspects recorded namespace descriptions and can attach a live tree from a cooperating read-only 9P service. The application owns the active context for both panes. Paths inside an attachment are relative to its logical root, and the app keeps its own namespace and terminal. [Context Viewer](../../../commander/namespace_plan9.go) · [Filesystem sessions](../../../commander/model/filesystem.go) · [Publish and attach](../../project/publish-namespace-export.md)

## Inspection and attachment

- F3 or Enter reads the selected process's recorded namespace from `/proc/<pid>/ns`. Display records as data in their recorded order. F6 compares the recorded operations and reports CWD separately. Ctrl+G groups similar descriptions while preserving the ability to select each PID. Similar records do not establish shared namespace identity.
- F4 explicitly attaches an endpoint. Inspecting a process, selecting an export suggestion, and editing the endpoint do not switch the active context. An endpoint selected by the operator is an unverified PID association even when its registration matches the PID claim.
- Start the attachment in a helper with a separate mount namespace. Read through the helper's bounded protocol. Prepare both pane views before committing the switch on the UI event loop. Reject stale results from canceled or superseded attempts. Disable file mutations in attached read-only contexts.
- Keep Plan 9 process inspection behind the platform boundary. On other systems the selector is unavailable. An unavailable or failed attachment leaves both panes on the active filesystem context. [Process provider](../../../commander/namespace_process_plan9.go) · [Attachment helper](../../../commander/namespace_export_plan9.go) · [Publisher](../../../cmd/9ofm-export)

## Registration format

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

## Attachment validation and lifetime

When you choose a registration, its target PID claim must match the inspected process. Editing the endpoint returns to manual entry. The viewer still treats the PID association as unverified. It checks the selected process identity and the service entry before and after loading both panes. For a discovered endpoint, it also rereads the registration and checks the claimed publisher’s process directory against the native owner and recorded Qid. Older registrations without a publisher Qid can be checked for a live PID and matching owner. The kernel registry exposes service entry metadata. It does not attest which process posted the descriptor or which namespace the 9P server serves. The service entry checks around opening the posted transport are separate kernel operations.

A registration expires when the publisher closes it, the claimed publisher can no longer be checked, or the service entry disappears or changes. The attachment helper owns its mount and private pipes. Closing the viewer during attachment, choosing Local, replacing a context, or exiting the application cancels the applicable helper. A stalled reply times out after 10 seconds. The viewer never removes the publisher’s registration or service. A failed attachment leaves both panes on their active context.

The publisher uses `exportfs -R`. The attachment helper exposes directory listing, stat, and explicit F3 content reads. It caps each content read at 4 MiB and rejects known device, process, network and control paths, including nested occurrences. Set `9OFM_EXPORT_VIEW_PREFIX` to a clean absolute export path such as `/docs` to restrict F3 to that subtree. Plan 9 mounts can hide synthetic files under ordinary names. A publisher should expose only a subtree intended for browsing.

## Returning to a context

Pane history lasts for the current 9ofm process. Local has its own pair of paths. Export history is keyed by the endpoint and native service identity, so selecting the same PID or reusing an endpoint name for a replacement service starts with fresh paths. A first attachment opens both panes at logical `/`.

If a saved export directory is missing, inaccessible, or replaced by a file, 9ofm tries logical `/` for that pane and displays which pane was reset. The other pane keeps its saved path if it loads successfully. A transport failure or failed root load leaves the previous context active. Returning to Local loads the saved Local paths as a pair and reports an error if either cannot be loaded.

The header shows Local or the 9P context, the operator-associated PID and its unverified status, and the endpoint and claimed source root when registered. For manual endpoints, the header shows the logical root `/`. The 9P header reports unavailability when directory access detects it. Both header rows open the viewer with a click. Ctrl+N opens it from a pane or header and focus returns to the pane when the viewer closes. F5 refreshes the process list and inspected details. Reopening the attachment prompt scans registrations again.

## Reconstruction criteria

Production reconstruction is deferred and F7 remains disabled. On stock 9front build 11952, strict replay matched a stable fixture with accessible named services, but could not recover the unnamed mount and could silently bind a replacement source at the recorded path. Read-only serving and helper cleanup were demonstrated for the controlled fixture. Production requires stock Plan 9 or 9front interfaces that can establish channel access, source identity and namespace consistency on the target build. [R6 decision and native evidence](../../operational/namespace-reconstruction.md#r6--production-decision--december-12-2026)

Require evidence for the target build and supported namespace class before enabling reconstruction:

- Verify access to the required named and unnamed mount channels and the selected process's identity and permissions.
- Require observable outcomes for every bind, mount and working-directory operation. Treat unknown, inaccessible, incomplete, ambiguous and timed-out replay as failures. Parse namespace text as data.
- Compare the resulting tree with a cooperating process's live view. Include nested and quoted binds, union precedence and lower layers, vanished sources, PID reuse, permission changes, and local entries that could mask failures.
- Establish consistency under the mutations the supported class permits. Use a bounded, cancellable helper with a private mount namespace and deterministic cleanup.
- Review the read-only policy and resource lifecycle. Switch both panes only after successful validation, and label a reconstructed context distinctly from a live export.

[Namespace operational log](../../operational/namespaces.md)
