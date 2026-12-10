# Publish and browse a namespace export

Build the companion on 9front with `go build -o 9ofm-export ./cmd/9ofm-export`. For an AMD64 cross-build, set `GOOS=plan9 GOARCH=amd64` and transfer the binary to the guest.

Run the helper from the cooperating namespace. Choose a directory whose contents you intend to share. The endpoint is owner-only and remains available while the foreground helper runs.

```rc
./9ofm-export 9ofm-example /path/to/tree
```

The helper prints `/srv/9ofm-example`. Supply `-allow-root` before the name to opt in to exporting `/`. The claimed target PID defaults to the publisher’s startup PID. Use `-target-pid pid` to supply another claim. The helper always exports from its own inherited namespace. Use a distinct name for each publisher. The native alternative is `srvfs -R 9ofm-example /path/to/tree`, with manual endpoint entry.

Open the Context Viewer with `Ctrl+N`, select the PID you want to associate with the export, and press `F3` or `Enter` to inspect it. Press `F4` to see registered exports. Tab from the endpoint field to the list and use the arrow keys and Enter to copy an endpoint into the field, or click an export. You can also type or replace the endpoint directly. Press `F4` again or activate Confirm to attach. On first attachment, both panes start at the export root. The registration’s claimed PID and the association chosen in the viewer are both unverified. After the process list loads, press `Ctrl+L` to restore the local paths.

Stop a foreground helper with the terminal interrupt. For a background helper, send an interrupt with `echo interrupt >/proc/publisher-pid/note`. The helper stops its exporter. Its registration and service are removed on descriptor close.

See the [namespace component guide](../components/namespaces/process-namespaces-and-exports.md) for registration, helper lifetime, and trust boundaries.
