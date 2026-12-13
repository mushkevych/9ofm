# Measure search performance on 9front

The fixture is a recursive glob `*` over empty files in a disposable local `ramfs`, with at most
512 files per directory. Fixture creation is outside the reported search
time. Compile from the repository root on the host.

```sh
GOOS=plan9 GOARCH=amd64 go test -c -o controller.test ./commander/controller
```

Transfer `controller.test` to the guest and make it executable. Run the
probe from its directory with a fresh mount per invocation.

```rc
mkdir /tmp/search-perf
ramfs -m /tmp/search-perf
9OFM_SEARCH_PERF_ROOT=/tmp/search-perf 9OFM_SEARCH_PERF_FILES=100001 ./controller.test -test.run TestNativeSearchPerformance -test.v -test.timeout 6m
unmount /tmp/search-perf
```

The performance probe uses a six-minute timeout and an explicit fixture. Record both the 9front build and emulator configuration when comparing runs. [Native test runner](../../README.md#native-9front-tests) · [Baseline measurements](../operational/file-search.md#performance-measurements)
