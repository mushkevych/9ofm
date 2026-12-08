# Viewer/editor compatibility — Increment 0

The root application and isolated editor adapter built on macOS ARM64 and for Plan 9 AMD64 with Go 1.27.4. This establishes compile-time compatibility. Deploying the editor in the root module would raise its minimum Go version from 1.26.0 to at least 1.27.1. The editor's `Readonly` flag alone allows Backtab to modify an indented buffer.

## Checkout architecture

The audit used branch `modernization` at `69398042027b0d4849e705b9344f9fb3f79d4fe0`.

- `main.go` creates one cview application and runs its event loop. `commander/application.go` installs a `Pages` root containing `mainLayout`, enables mouse events and tracks the active pane. Its global input capture handles Tab and forwards function keys to the commander footer, with an exception for the namespace inspector. An editor page will need equivalent routing so commander actions cannot fire underneath it.
- `commander/controller/fxx.go` declares F3 and F4 footer buttons with nil callbacks. The key switch has no F3/F4 cases. Existing modal helpers add and remove pages and return focus to the source panel.
- `FilePanelController.GetSelectedFileNode()` obtains the selected `*model.FileNode` from the table cell reference. Each pane uses a `model.FilesystemSession`. The local session lists from `os.DirFS("/")` in the current process namespace. Reconstructed namespace sessions use the read-only `DirectoryReader` contract, which exposes only stat and directory operations. A file-open path will need to preserve the source session and its logical path, including for reconstructed namespaces.
- The app uses Logrus and the system message bus, which writes to stdout/stderr. Tests use Go's `testing` package, file tree golden fixtures and Plan 9-specific namespace/filesystem tests.

## Pins and API findings

- [editor v1.0.0](https://github.com/malivvan/editor/tree/8aa8aac1d09c61d7e97db69eac7d432d94bed4cf) resolves to `8aa8aac1d09c61d7e97db69eac7d432d94bed4cf` according to the Go module proxy. It declares Go 1.27.1 and has an MIT license with separate third-party notices. It requires tcell/v3 v3.5.0, runewidth v0.0.30, clipboard v0.1.4 and go-diff v1.4.0. The isolated module adds clipboard and selects go-diff v1.4.0, while the root uses go-diff v1.1.0.
- cview v1.6.5 declares Go 1.26.0 and requires tcell/v3 v3.6.0. The spike selects the same tcell, runewidth v0.0.31 and terminal-related indirect versions as the root. The spike's go.mod and go.sum record the build dependencies and checksums.
- cview's `Primitive.Draw(tcell.Screen)` can call `(*editor.View).Draw(editor.Screen)` directly. The compiler checks that a tcell screen satisfies the editor's five-method surface. cview's keyboard and mouse handlers can pass their v3 event pointers to `(*editor.View).HandleEvent(tcell.Event) bool`. The editor takes absolute mouse coordinates and subtracts its rectangle origin. It classifies raw events itself. Real routing will need to account for cview's own mouse action classification. The view supports `SetRect` and focus state without taking ownership of the screen.
- `NewBufferFromString(text, path)` accepts host-supplied text. Buffer mutations are exposed through the embedded `EventHandler`, including insert, remove, replace and undo/redo. `Modified()` uses a hash or a sticky modified flag, depending on the fast-dirty setting. The sticky flag should not be assumed to clear when undo returns to the original bytes. The buffer detects LF and CRLF. Mixed endings and exact byte round trips still require validation.
- The editor core exposes no file save hook or default save binding. The demo implements its own write. Use host-owned load/save with the view's key capture. `HandleEvent` accepts key and mouse events and ignores standalone paste events. Clipboard actions can do I/O through the clipboard dependency, whose Plan 9 implementation uses `/dev/snarf`.
- `runtime.Files` embeds grammars and colorschemes. The bundle includes Go, C, Python 2/3, JSON, YAML, TOML, Markdown, INI and shell grammars. The source audit found no dedicated rc grammar. No platform-specific editor core files were required for the checked targets. The Plan 9-specific tcell and clipboard backends were selected by the cross-build.

## Checks run

The checkout's deployment guide identifies an AMD64 9front VM in UTM, which matches the cross-build script. The running VM's architecture was not independently inspected.

| Directory | Check | Result |
|---|---|---|
| Repository root | `go test ./...` | Passed |
| Repository root | `go build ./...` | Passed |
| Repository root | `GOOS=plan9 GOARCH=amd64 go build ./...` | Passed |
| Spike | `go build -mod=readonly ./...` | Passed |
| Spike | `GOOS=plan9 GOARCH=amd64 go build -mod=readonly ./...` | Passed |
| Spike | `go test -mod=readonly github.com/malivvan/editor/...` | Passed on macOS ARM64 |

The root checks used a writable temporary Go build cache after the default cache failed with a sandbox permission error. The spike used a temporary module cache populated from the public Go proxy. Both spike builds and the upstream tests ran with `GOPROXY=off`. The compile-time assertions in `adapter.go` guard the two interface contracts. The spike is a library with no application entry point.

A separate native probe created a buffer containing `"\ttext\n"`, set `view.Readonly = true` and sent Backtab to `HandleEvent`. The resulting buffer contained `"text\n"`. The pinned editor filters bound actions using name substrings, and Backtab dispatches outdent actions that escape this filter. Undo and redo also fall outside that name filter. For F3, the minimal remedy is to allowlist audited navigation and selection operations at the host boundary, use host-owned search input and test that blocked input leaves bytes intact. If that guarantee cannot be established, stop F3 integration and review cview.TextView as a separate fallback.

## Readiness

Increment 0 acceptance is met. Increment 1's static-buffer scope is technically feasible once the project decides whether to adopt Go 1.27.1 for the production module. Production integration will also need to scope commander capture to the commander page and verify focus, clipping, mouse dispatch and small rectangles.

A real 9front run under the intended `vt` setup remains outstanding. Check function keys, Escape, cursor behavior, resize, Unicode, paste and `/dev/snarf`, mouse support and terminal restoration. The [tcell Plan 9 backend](https://github.com/gdamore/tcell/blob/v3.6.0/README-plan9.md) describes best-effort support and suggests testing `vt -x` with `TERM=xterm`. Local and mounted 9P file behavior and save semantics remain future checks.
