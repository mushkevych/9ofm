# 9ofm

[![CI](https://github.com/mushkevych/9ofm/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/mushkevych/9ofm/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/mushkevych/9ofm?logo=go)](https://github.com/mushkevych/9ofm/blob/master/go.mod)
[![Platform](https://img.shields.io/badge/platform-9front-blue.svg)](https://9front.org/)
[![License](https://img.shields.io/github/license/mushkevych/9ofm)](https://github.com/mushkevych/9ofm/blob/master/LICENSE)

**An orthodox dual-pane file manager for 9front and Plan 9**

![9ofm file panels browsing the current 9front namespace](agentic_knowledge/components/terminal-ui/screenshots/9ofm-file-panels.png)

## Installation

Build the 9front AMD64 executable from a checkout on a macOS or Linux host
with Go 1.27.1 or later.

```sh
make build GOOS=plan9 GOARCH=amd64
```

Transfer `bin/plan9/amd64/9ofm` to your 9front system. In a Drawterm session,
the host files are available under `/mnt/term`. If `$home/bin/amd64` is on
your rc `$path`, you can install it there. Substitute the path to your
checkout in the first command.

```rc
cp /mnt/term/path/to/checkout/bin/plan9/amd64/9ofm $home/bin/amd64/9ofm
chmod +x $home/bin/amd64/9ofm
9ofm -version
```

## Startup

From rio or Drawterm, launch 9ofm inside `vt`.

```rc
vt -xbr rc -c 'TCELL_COLS=$COLS TCELL_LINES=$LINES exec 9ofm'
```

This command uses the character dimensions reported by `vt` at startup.
For live resizing, use `vt -xbr 9ofm` with `TCELL_COLS` and `TCELL_LINES` unset.
Use a window of at least **80 columns × 36 rows**. At **120 × 48**, both panes
usually fit the name, size, permissions, and UID:GID columns. Use keyboard
shortcuts in native `vt`, which handles mouse input locally.

Both panes start at `/`. Pass a positional path to set both panes, or use
`-a path` and `-b path` for the left and right panes. With the startup command
above, place arguments after `9ofm` inside the quotes. Use paths visible in
your current namespace. To browse a device tree by its `#` name, bind it
to a directory first.

## Viewer and editor

![9ofm editor showing a C header with syntax highlighting and editing shortcuts](agentic_knowledge/components/terminal-ui/screenshots/9ofm-rich-editor.png)

- **F3** opens the selected UTF-8 file in the read-only viewer. **F4** opens
  it in the editor.
- In either mode, use **F3** or **Ctrl+F** to find literal text, **F7/F8**
  to move between matches, and **F5** or **Ctrl+G** to go to a line.
  **F10** or **Esc** returns to the previous screen.
- In the editor, **F2** or **Ctrl+S** saves, **F4** replaces all literal
  matches, and **Ctrl+Z/Ctrl+Y** undo and redo. Exiting a modified buffer
  offers **Save**, **Discard**, and **Cancel**.

The default text limit is 4 MiB. Set `9OFM_VIEW_MAX_BYTES` to adjust it for
local files. Attached read-only 9P exports have a 4 MiB cap. Some native
filesystem reads can block. On 9front, saving an eligible file uses a
staged sibling and the same recovery journal as F6 Replace. A conflict or
unverified save leaves the modified buffer available.

[Viewer screenshot](agentic_knowledge/components/terminal-ui/screenshots/graphite-viewer.png) ·
[Viewer and editor guide](agentic_knowledge/components/viewer-editor/viewer-and-editor.md) ·
[Third-party notices](THIRD_PARTY_NOTICES.md)

## File Search

Press **F11 Search** to find file and directory names by glob, literal
substring, or regular expression. In the results, **Enter** locates an
entry in its pane, **F3/F4** opens it, and **F9** changes the sort order.
**F10 Back** leaves the search running. Use **F9 Results** in the file
manager to reopen it.

**Insert** marks a result and **Ctrl+A** marks the results received so far.
After the search finishes, **F2** renames one entry and **F5 Copy**,
**F6 Move**, and **F8 Delete** act on marked entries or the current row.
**Esc** requests cancellation and keeps results already received.
Cancellation waits for the current filesystem request to return.
If a batch Copy or Move leaves paths to inspect, open **Recovery details**
in the error dialog and scroll with the arrow keys or **Page Up / Page Down**.
[File search guide](agentic_knowledge/components/file-search/file-search.md)

## Moving files

**F6 Move** defaults to the opposite pane and lets you edit the destination.
Choose **OK** to continue.

| Source | Destination | F6 behavior |
| --- | --- | --- |
| File or directory | Vacant name | Moves the entry. A directory moves as a whole tree, including nested entries. |
| Regular file | Existing, distinct regular file | Opens **Confirm Replace**. |
| File or directory | The same entry | Leaves the entry in place. |
| Directory | Existing, distinct directory | Reports a collision. |
| File or directory | Existing entry of the other type | Reports a collision. |

F6 checks the destination when you choose **OK**. If a vacant name becomes
occupied after that check, Move reports a collision. Batch moves from
Search Results keep existing destination entries.
A move within one directory uses native rename. When a move requires
copying a file or directory tree, allow space for a full copy. Use this
operation on trusted storage mounts.

**Esc** or **Cancel** requests cancellation of Copy, Move, or Replace.
After publication, an incomplete operation can leave both paths or a
partially removed source tree. Inspect the reported paths before retrying.
[File operation guide](agentic_knowledge/components/file-operations/file-operation-safety.md)

### Replacing an existing file

To replace a regular file, enter its path in the F6 Move dialog and choose
**OK**. Review both paths in **Confirm Replace** before approving the overwrite.
Replace moves the old destination to a sibling backup, then publishes the
incoming file in a separate step. On 9front, Replace refuses distinct parent paths
that report the same directory identity because they can expose different
union layers.

An interruption can leave a `.9ofm-backup-*` file and a JSON-lines record
under `$home/.9ofm/recovery`. Set `9OFM_RECOVERY_DIR` to use another absolute
private directory. A `before-*` phase can mean the mutation took effect
before the next journal entry was written.

Inspect the paths on their original mounts in the same namespace. Compare
the files and check their identities against the journal. If the original
destination is absent and the backup is verified, use **F2** to rename the
backup to the original name. If the destination exists or an identity is
uncertain, preserve the files and journal for inspection. Recovery is
manual and the journal offers no guarantee against power loss.

## Namespace browser

On 9front, **Ctrl+N** opens the Context Viewer. Use **F3** or **Enter** to
inspect the selected process and **F4** to attach a read-only export.
**Esc** returns to the file manager.

![9ofm Context Viewer showing a process list and the selected process's recorded namespace operations](agentic_knowledge/components/terminal-ui/screenshots/9ofm-process-namespace-inspector.png)

### Browse a read-only namespace export

From the namespace you want to share, run the following command.

```rc
srvfs -R 9ofm-example /path/to/tree
```

Inspect a process in the Context Viewer, press **F4**, enter
`/srv/9ofm-example`, then press **F4** again to confirm. The service must be
visible in 9ofm's `/srv`. To make an export discoverable in the attachment
prompt, use the optional `9ofm-export` companion.
[Build and use the export companion](agentic_knowledge/project/publish-namespace-export.md) ·
[Drawterm setup](agentic_knowledge/project/drawterm.md)

## Development checks

macOS and Linux builds are used for development and testing. Run these
commands from the checkout on a host.

```sh
go test ./...
make test-race
make test-static-analysis
GOOS=plan9 GOARCH=amd64 go build ./...
```

Run `make test` for host coverage or `./scripts/test-coverage.sh --html` for
the HTML report. Design notes, walkthroughs, and operational records are
linked from the [project knowledge base](agentic_knowledge/README.md).

### Native 9front tests

The runner requires Go, Python 3, `qemu-system-x86_64`, and `bsdtar` with
ISO-9660 write support. Run it from the checkout with the pinned 9front
AMD64 image.

```sh
boot_iso="${TMPDIR:-/tmp}/9front-11952.amd64.iso.gz"
curl -fL https://build.9front.org/release/9front-11952.amd64.iso.gz -o "$boot_iso"
python3 scripts/test-9front.py "$boot_iso"
```

Reuse an existing copy of the pinned ISO if available. Use `--suite fileops`
and optionally `--run '^TestMovePlan9BindAlias$'` for a focused run.
The runner prints the serial log path and uses a disposable guest.
[Native and graphical verification guide](agentic_knowledge/project/validation.md)

### Native validation in GitHub Actions

Open **Actions → Native 9front tests → Run workflow** to run the same
suite and collect its serial transcript.
[Workflow](.github/workflows/9front.yml)
