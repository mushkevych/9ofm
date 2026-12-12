# 9ofm

[![CI](https://github.com/mushkevych/9ofm/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/mushkevych/9ofm/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/mushkevych/9ofm?logo=go)](https://github.com/mushkevych/9ofm/blob/master/go.mod)
[![Platform](https://img.shields.io/badge/platform-9front-blue.svg)](https://9front.org/)
[![License](https://img.shields.io/github/license/mushkevych/9ofm)](https://github.com/mushkevych/9ofm/blob/master/LICENSE)

**An orthodox file manager for 9front/plan9**

To start up
```bash
9ofm [-a path] [-b path] [starting_path]
```

Both panes start at `/` by default. A positional path sets both panes, and
`-a` and `-b` override the left and right panes respectively.

Graphite is the default theme. Headers and function-key bars use white on
dark teal where supported and black on turquoise in native 9front `vt`.
Other indexed palettes use a high-contrast fallback. The active pane has
a turquoise selection and a `>` path marker. Monochrome terminals use
text markers and selection attributes.

The minimum supported terminal size is **80 columns × 36 rows**. Use
**120 × 48** for the reference layout, which usually fits Name, Size,
Permission, and UID:GID in both panes. The status line shows the selected
entry’s exact size and metadata. At smaller sizes, the UI compacts the footer
and keeps keyboard shortcuts available. In 9front rio or Drawterm, size a
window for `vt -xbr` and check its cell dimensions with `echo $COLS $LINES`
in the `vt` shell before launching 9ofm. 9ofm follows the reported size as
the window changes.

![Graphite file manager in native 9front vt](agentic_knowledge/components/terminal-ui/screenshots/graphite-file-manager.png)

[View the read-only viewer in native 9front vt](agentic_knowledge/components/terminal-ui/screenshots/graphite-viewer.png).
Both images were captured from native 9front `vt -xbr` in rio.

On 9front, use paths visible under `/` in your current namespace. To browse a
device tree by its `#` name, bind it to a directory first and open that directory.

## Viewer and editor

Press `F3` or click **VIEW** to open the selected UTF-8 file in the read-only
viewer. In both the Viewer and Editor, press `F3` (**Find**) or `Ctrl+F` to
find case-sensitive literal text. Use `F7` and `F8` to move between matches,
and `F10`, `Esc`, or **EXIT** to return.
`Ctrl+E` opens the static editor preview.

In both the viewer and editor, use `F5`, `Ctrl+G`, or **GOTO** to jump
to a line. Long lines scroll horizontally as you move the cursor. The
viewport shows line numbers when there is room, and narrower footers
keep their hidden actions available by keyboard.

Both modes use the editor's embedded micro syntax grammars for Go, C,
Python (`.py`), JSON, YAML, TOML, Markdown, and INI. Other files,
including Plan 9 rc scripts, display as plain text. Syntax coloring
works offline. See [third-party notices](THIRD_PARTY_NOTICES.md) for the
editor and grammar licenses.

The viewer reads up to 4 MiB by default. Set `9OFM_VIEW_MAX_BYTES` to a positive
integer to change the limit. It rejects directories, non-regular files, and
text containing NUL bytes or bare carriage returns. The viewer displays CRLF
as a line break and leaves the source bytes intact.

The viewer rejects known device, control, and stream paths, including
`/dev`, `/proc`, and, on Plan 9, `/net`, `/net.alt`, `/srv`, `/env`, and `/fd`.
The attached 9P helper times out active requests after 10 seconds.
A directly mounted filesystem can expose a blocking read as a regular file
at an ordinary path. Those local reads are synchronous and have no timeout.

Press `F4` or click **EDIT** to edit the selected file in memory. Use
`Ctrl+Z` and `Ctrl+Y` for undo and redo, `Ctrl+V` to paste from the system
clipboard, and `F4` inside the editor for literal replace-all. Bracketed
terminal paste is currently unsupported. The editor
marks modified buffers with **[MOD]**. On supported filesystems, press `F2`
or `Ctrl+S`, or click **SAVE**. Exiting a modified buffer offers **Save**,
**Discard**, and **Cancel**.

Opening and saving in the editor use the same size limit as viewing. It requires a writable
filesystem session and file write-permission bits. The editor rejects
special mode bits, mixed line endings, and combining Unicode marks. F3 is
available for viewing mixed line endings and text with combining marks.

Saving uses a synced temporary file in the original directory and replaces
the existing file on local APFS and HFS filesystems on macOS, and on ext2/3/4,
XFS, Btrfs, tmpfs, and OverlayFS on Linux. It preserves permission
bits, owner, and group. The replacement has a new file identity. Files
with multiple hard links, special permission bits, or unsupported access
controls or extended attributes are ineligible for replacement.

The editor checks the path, identity, metadata, and bytes against the
loaded or last-saved version. The check is optimistic. Another process can
still change the file between the final check and replacement. A reported
conflict leaves the buffer available so you can recover your edits.

On 9front, the editor saves eligible files in the current namespace using
the same backup and recovery journal as F6 Replace. The save stages a
sibling file, checks that its bytes, permissions, owner, and group are
correct, moves the original to a backup, then publishes the staged file.
This sequence is non-atomic. If publication fails and the original name is
available, 9ofm attempts to restore the backup. Recovery messages identify
any retained paths. The journal location is set by `9OFM_RECOVERY_DIR`.

Read-only attached exports, separately bound files, and synthetic entries
are ineligible for saving. A writable 9P server must support the staging
and exclusive rename operations. If a save cannot be verified, the
Editor retains your modified buffer.

## File Search

Press **F11 Search** in the file manager to find file and directory names
in the active filesystem context. Choose a root, a glob, literal substring,
or regular expression, and whether to include subdirectories, hidden
entries, and system or device trees. Press **Enter** in the root or pattern
field or choose **Start Search**. The full-width results panel updates as
matches arrive.

In results, **Enter** locates the current entry in its originating pane.
**F3 View** and **F4 Edit** open that entry. **F9 Sort** changes the order,
and **Left/Right** scroll long paths. **F10 Back** returns to the file
manager and leaves the search running. Use **F9 Results** in the file
manager to reopen it, including in 9front `vt` and Drawterm. **Ctrl+F11**
also works if the terminal sends that combination. **F11 Search** from
results reopens the previous query.

**Insert** toggles the current row's mark and **Ctrl+A** marks the results
received so far. **F2 Rename** applies to one entry. **F5 Copy**, **F6 Move**,
and **F8 Delete** act on marked entries, or on the current row when nothing
is marked. Copy and Move default to the opposite pane. File changes require
the search to finish or cancel first. Attached read-only 9P contexts allow
locating and viewing. Detaching the context discards its results.

**Esc** requests cancellation and keeps the results already received.
The UI shows **Cancelling** until the current filesystem request returns.
A blocked native namespace call can leave cancellation pending indefinitely.
The attached 9P helper times out after 10 seconds per active request and
shares its request queue with pane reads. Its directory listing is read in
full before search limits apply. Search retains up to 100,000 matches and
stops at one million entries or 100,000 directories. Paths deeper than 128
levels below the root are pruned.

## Moving files

Press `F6` or click **MOVE** to move the selected entry to the other pane.
The confirmation lets you edit the destination. An occupied destination is
refused unless it resolves to the same entry. On 9front, moves within the
same directory use native rename.
9ofm refuses a move to an absent destination through a different parent
path when both parents report the same identity. Two 9front unions can
share a first directory and resolve the rest of their entries differently.
Moving a regular file to another directory requires enough free space for a
full copy. 9ofm checks the copy's bytes, permissions, and modification time
before publishing it, then checks the source again before removing it. If
publication changes the timestamp on 9front, 9ofm restores it and verifies
the destination bytes again before removing the source.
Ownership, ACLs, and extended attributes are outside this copy's metadata
policy. If the destination cannot preserve permissions or modification time,
the source stays in place.

On 9front, the copy-and-remove path requires a regular file on the same
mounted filesystem as its parent. It refuses special modes, common control
file names, and standard synthetic namespaces. A 9P server can still present
a synthetic entry as an ordinary file. Use cross-directory Move only on
trusted storage mounts and avoid editing either entry during the move.

If 9ofm reports an incomplete move after publishing the copy, inspect both
paths before retrying. The dialog reports any staging path that may need
inspection. Copy, Move, and Replace use a shared progress dialog after
confirmation. Press **Cancel** or `Esc` to request cancellation. 9ofm
finishes the current filesystem step before acting on the request. Cancel
before publication preserves the source and cleans up owned staging
entries. Cancel after publication can leave both paths, or a partially
removed source for a tree move. Wait for the result before switching
filesystem contexts or quitting.

### Moving directory trees

Same-directory directory moves use native rename. When a directory needs
copy-and-remove, 9ofm stages the tree, verifies the directory entries and
file contents, then publishes the root. It rejects nested mounts, ambiguous
bind or union paths, symlinks, and special files on this path. Existing
destination directories are refused, without merging their contents.
A failure during source removal leaves the published tree available and
reports how many source entries were removed before the failure. A partially
removed source tree should be inspected before retrying.

### Replacing an existing file

In the F6 dialog, enter an existing regular file and choose **Replace…**.
Review the two paths in the separate confirmation before choosing **OK**.
Replace moves the old destination to a sibling backup, then publishes the
incoming file. This sequence is non-atomic. A cross-directory replacement
also needs space for a full staged copy.

Interrupted operations and cleanup failures can leave a
`.9ofm-backup-*` sibling and a JSON-lines record under
`$HOME/.9ofm/recovery` (the Plan 9 home directory on 9front). Set
`9OFM_RECOVERY_DIR` to use another absolute private directory. The record
lists the original paths, native file identities, and the last completed or
attempted phase. A phase marked `before-*` can mean that its mutation took
effect before the next record was written.

Inspect the paths in the same namespace and on the original mounts. Check
the backup and source against the record's identities and compare file
contents. If the original destination is absent and the backup is verified,
use F2 to rename the backup to the original name with collision protection.
If the destination already exists or any identity is uncertain, keep the
entries and record while checking their contents. Recovery is manual. The
journal does not guarantee that records or file data survive power loss.

## Installation

**macOS on Apple Silicon**

From the repository checkout, build with Go 1.27.1 or later.

```bash
go build -o bin/darwin/arm64/9ofm .
./bin/darwin/arm64/9ofm
```

**Ubuntu/Debian**
```bash
wget https://github.com/mushkevych/9ofm/releases/download/
```


**9Front**
```rc
vt -xbr 9ofm
```

9ofm follows the window dimensions exported by `vt`. Set `TCELL_COLS` or
`TCELL_LINES` only to keep that dimension fixed. Use keyboard shortcuts
for viewer and editor actions in native `vt`, which handles the mouse
locally.

On 9front, press `Ctrl+N` to open the Context Viewer. Press `F3` or
`Enter` to inspect a process, `Tab` to switch focus, and `Esc` to return.

### Browse a read-only namespace export

Run this command from the namespace whose tree you want to share.

```rc
srvfs -R 9ofm-example /path/to/tree
```

In the Context Viewer, select and inspect a process, then press `F4` to
open the attachment prompt. Type `/srv/9ofm-example` in the endpoint field
and press `F4` again or choose **Confirm**. The service must be visible in
9ofm's `/srv`. On the first attachment, both panes start at the root of the
exported tree.

To list the export in the attachment prompt, build the companion publisher
with `go build -o 9ofm-export ./cmd/9ofm-export` and
run `./9ofm-export name /path/to/tree` from the namespace you want to share.
Use `F4` to open the attachment prompt and confirm the printed endpoint.
See [publishing and browsing an export](agentic_knowledge/project/publish-namespace-export.md)
for startup and cleanup details.
See [Drawterm setup](agentic_knowledge/project/drawterm.md) for the macOS connection.
See [viewer and editor validation](agentic_knowledge/operational/viewer-editor.md) for tested
prior terminal capabilities and outstanding runtime checks.
See [Graphite validation](agentic_knowledge/operational/terminal-ui.md) for
the UI geometry, color, and native 9front results.

## Development checks

Component design, project guidance, and operational records are indexed in the
[project knowledge base](agentic_knowledge/README.md).

Run these commands from the repository root in a host shell.

```sh
make build
go test ./...
make test-static-analysis
make test
./scripts/test-coverage.sh --html
GOOS=plan9 GOARCH=amd64 go build ./...
make build GOOS=plan9 GOARCH=amd64
```

`make build` writes to `bin/<GOOS>/<GOARCH>/9ofm` and uses the Go
environment's target by default. Static analysis runs `go vet` for the
host and Plan 9 AMD64. Coverage writes `.cover/cover.out` for the host
suite, including controller code exercised through commander tests.
The HTML report is `.cover/cover.html`.

### Native 9front tests

Run from the repository root on a Linux or macOS host with the Go toolchain
from `go.mod`, Python 3, `qemu-system-x86_64`, and `bsdtar` with ISO-9660
write support. On Ubuntu, the last two tools come from `qemu-system-x86`
and `libarchive-tools`. The runner uses QEMU software emulation, so it works
without hardware virtualization.

Download the pinned AMD64 release once. You can also supply an existing copy
of the same ISO, compressed or uncompressed. The runner checks the SHA-256 of
the original ISO and configures serial boot on a disposable copy.
[9front release archive](https://build.9front.org/release/)

```sh
boot_iso="$HOME/.cache/9ofm/9front-11952.amd64.iso.gz"
mkdir -p "$(dirname "$boot_iso")"
curl -fL https://build.9front.org/release/9front-11952.amd64.iso.gz -o "$boot_iso"
python3 scripts/test-9front.py "$boot_iso"
```

The runner cross-compiles and discovers the nine native test binaries, boots
the guest, mounts a read-only CD containing the tests and golden fixtures,
and runs the binaries from a disposable `ramfs`. For a single task, pass the
binary name without `.test` and an optional Go test filter. A filter that
matches zero tests fails the run.

```sh
python3 scripts/test-9front.py "$boot_iso" \
  --suite fileops --run '^TestMovePlan9BindAlias$'
```

The runner prints the serial log path and a `BEGIN` marker when each suite
starts, followed by `OK` or `FAILED` when it finishes. To watch the guest,
run `tail -f` on the printed path in another terminal. Use `--log PATH` to
choose the log location. Each suite has a 90-second Go test timeout. The
runner also bounds boot and serial waits and exits nonzero on failures or
missing results. Press Ctrl+C to stop the guest. Its temporary images and
RAM fixtures are removed, and the serial log remains available.

On an existing 9front AMD64 guest, you can instead copy the cross-compiled
binaries and `commander/view/testdata` to a disposable directory. Preserve
the case of the golden filenames. In `rc`, run each binary from that
directory with `-test.timeout 90s` and, for a focused run, `-test.v -test.run`.
Build the transferable binaries on the host with
`GOOS=plan9 GOARCH=amd64 go test -c -o bin/plan9/amd64/ ./...` after creating
the output directory.

Record host coverage and native test results separately in the
[file operation safety log](agentic_knowledge/operational/file-operations.md).
Use disposable fixtures for file mutation tests. The mock-terminal tests
exercise key and mouse dispatch. A serial or graphical terminal smoke test
exercises the terminal's own input and restoration behavior.

### Native validation in GitHub Actions

Once the workflow is on the default branch, anyone with write access can
open **Actions → Native 9front tests → Run workflow**. It uses the same runner
on standard Ubuntu, caches the 239 MiB compressed boot image by release, and
keeps the serial transcript as a seven-day artifact.
[Workflow](.github/workflows/9front.yml)

Standard runner compute is free for public repositories.
[GitHub Actions billing](https://docs.github.com/en/actions/concepts/billing-and-usage)

### File operation tests

`fileops` owns filesystem primitives, verification, cleanup, and the
replacement journal. The controller captures the selected paths and
filesystem context, runs long operations on a worker, and applies progress
and pane updates on the UI event loop.
