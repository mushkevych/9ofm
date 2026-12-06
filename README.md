# 9ofm
[![Go Report Card](https://goreportcard.com/badge/github.com/mushkevych/9ofm)](https://goreportcard.com/report/github.com/mushkevych/9ofm)
[![Pipeline Status](https://circleci.com/gh/mushkevych/9ofm.svg?style=svg)](https://circleci.com/gh/mushkevych/9ofm)

**An orthodox file manager for 9front/plan9**

To start up
```bash
9ofm [-a path] [-b path] [starting_path]
```

Both panes start at `/` by default. A positional path sets both panes, and
`-a` and `-b` override the left and right panes respectively.

On 9front, use paths visible under `/` in your current namespace. To browse a
device tree by its `#` name, bind it to a directory first and open that directory.

Press `F3` or click **VIEW** to open the selected UTF-8 file in the read-only
viewer. Press `F3` or `Ctrl+F` for case-sensitive literal search. Use `F7` and
`F8` to move between matches, and `F10`, `Esc`, or **EXIT** to return.
`Ctrl+E` opens the static editor preview.

The viewer reads up to 4 MiB by default. Set `9OFM_VIEW_MAX_BYTES` to a positive
integer to change the limit. It rejects directories, non-regular files, and
text containing NUL bytes or bare carriage returns. The editor displays CRLF
as a line break and the
viewer leaves the source bytes intact.

The viewer rejects known device, control, and stream paths, including
`/dev`, `/proc`, and, on Plan 9, `/net`, `/net.alt`, `/srv`, `/env`, and `/fd`.
The reconstructed namespace helper applies its existing 10-second timeout.
A directly mounted filesystem can expose a blocking read as a regular file
at an ordinary path. Those local reads are synchronous and have no timeout.

Press `F4` or click **EDIT** to edit the selected file in memory. Use
`Ctrl+Z` and `Ctrl+Y` for undo and redo, `Ctrl+V` to paste from the system
clipboard, and `F4` inside the editor for literal replace-all. Bracketed
terminal paste requires a paste-event route in cview. The editor
marks modified buffers with **[MOD]**. Exiting a modified buffer offers
**Discard** and **Cancel**. Saving is deferred to a later increment.

Editing uses the same size limit as viewing. It requires a writable
filesystem session and file write-permission bits. The editor rejects
special mode bits, mixed line endings, and combining Unicode marks. F3 is
available for viewing mixed line endings and text with combining marks.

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

or
```rc
vt -xbr rc -c 'TCELL_COLS=$COLS TCELL_LINES=$LINES exec 9ofm'
```

On 9front, press `Ctrl+N` to open the process namespace inspector. Press
`Enter` to inspect a process, `Tab` to switch focus, and `Esc` to return.
See [Drawterm setup](DRAWTERM_SETUP.md) for the macOS connection.
