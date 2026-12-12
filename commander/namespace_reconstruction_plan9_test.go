package commander

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mushkevych/9ofm/internal/exportregistry"
)

const reconstructionProbeFlag = "--9ofm-reconstruction-probe"
const strictReplayFlag = "--9ofm-strict-replay"

var errFailedReplayView = errors.New("failed replay emitted a filesystem view")

type reconstructionView struct {
	Cwd, Bind, Nested, Union, Lower, Named, Private                         string
	AliasEntries, NestedEntries, UnionEntries, NamedEntries, PrivateEntries string
}

func readReconstructionView(root string) reconstructionView {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(root, name))
		if os.IsNotExist(err) {
			return ""
		}
		if err != nil {
			return err.Error()
		}
		return string(data)
	}
	mountMarker := func(dir, marker, other string) string {
		_, err := os.Stat(filepath.Join(root, dir, other))
		if !os.IsNotExist(err) {
			return fmt.Sprintf("unexpected lookup of %s/%s: %v", dir, other, err)
		}
		return read(filepath.Join(dir, marker))
	}
	list := func(dir string) string {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			return err.Error()
		}
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return strings.Join(names, ",")
	}
	cwd, _ := os.Getwd()
	return reconstructionView{
		Cwd: cwd, Bind: read("alias/marker"), Union: read("union/marker"),
		Lower: read("union/lower"), Named: mountMarker("named", "named-only", "private-only"),
		Private: mountMarker("private", "private-only", "named-only"),
		Nested:  read("alias/nested dir/marker"), AliasEntries: list("alias"),
		NestedEntries: list("alias/nested dir"), UnionEntries: list("union"),
		NamedEntries: list("named"), PrivateEntries: list("private"),
	}
}

func runReconstructionProbe(args []string) (bool, error) {
	if len(args) == 3 && args[0] == strictReplayFlag {
		if err := applyFixtureReplay(args[2]); err != nil {
			return true, err
		}
		return true, json.NewEncoder(os.Stdout).Encode(readReconstructionView(args[1]))
	}
	if len(args) == 3 && args[0] == "--9ofm-replay-export" {
		if err := applyFixtureReplay(args[2]); err != nil {
			return true, err
		}
		const exporter = "/bin/exportfs"
		return true, syscall.Exec(exporter, []string{exporter, "-R", "-r", args[1]}, nil)
	}
	if len(args) == 3 && args[0] == "--9ofm-replay-write-check" {
		return true, checkReplayExportWrites(args[1], args[2])
	}
	if len(args) < 2 || args[0] != reconstructionProbeFlag {
		return false, nil
	}
	root := args[1]
	if len(args) == 3 {
		if err := setUpProbeNamespace(root, args[2]); err != nil {
			return true, err
		}
	}
	encoder := json.NewEncoder(os.Stdout)
	if err := encoder.Encode(readReconstructionView(root)); err != nil {
		return true, err
	}
	if len(args) == 3 {
		requests := bufio.NewScanner(os.Stdin)
		for requests.Scan() {
			switch requests.Text() {
			case "view":
			case "change nested bind":
				if err := syscall.Bind(filepath.Join(root, "front"), filepath.Join(root, "alias/nested dir"), syscall.MREPL); err != nil {
					return true, err
				}
			default:
				return true, fmt.Errorf("unknown fixture request %q", requests.Text())
			}
			if err := encoder.Encode(readReconstructionView(root)); err != nil {
				return true, err
			}
		}
		return true, requests.Err()
	}
	return true, nil
}

func setUpProbeNamespace(root, service string) error {
	bind := func(source, dest string, flags int) error {
		return syscall.Bind(filepath.Join(root, source), filepath.Join(root, dest), flags)
	}
	if err := bind("source", "alias", syscall.MREPL); err != nil {
		return fmt.Errorf("bind alias: %w", err)
	}
	if err := bind("nested source's", "alias/nested dir", syscall.MREPL); err != nil {
		return fmt.Errorf("bind nested directory: %w", err)
	}
	if err := bind("front", "union", syscall.MBEFORE); err != nil {
		return fmt.Errorf("bind union: %w", err)
	}
	fd, err := syscall.Open(service, syscall.O_RDWR)
	if err != nil {
		return err
	}
	if err := syscall.Mount(fd, -1, filepath.Join(root, "named"), syscall.MREPL, ""); err != nil {
		_ = syscall.Close(fd)
		return fmt.Errorf("mount named service: %w", err)
	}
	if err := syscall.Mount(3, -1, filepath.Join(root, "private"), syscall.MREPL, ""); err != nil {
		return fmt.Errorf("mount private channel: %w", err)
	}
	return os.Chdir(filepath.Join(root, "alias"))
}

func TestNamespaceReconstruction(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"source", "source/nested dir", "alias", "nested source's", "front", "union", "named", "private", "export", "unposted", "replacement", "replacement/nested dir"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"source/marker": "bound", "alias/marker": "local", "union/marker": "back",
		"front/marker": "front", "union/lower": "lower",
		"export/named-only": "named export", "unposted/private-only": "unnamed export",
		"named/local-only": "local mount target", "nested source's/marker": "nested original",
		"replacement/marker": "replacement",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	client := startReconstructionExporter(t, filepath.Join(root, "export"))
	private := startReconstructionExporter(t, filepath.Join(root, "unposted"))

	service := "/srv/" + filepath.Base(filepath.Dir(root))
	postReconstructionService(t, service, client)

	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := exec.Command(binary, reconstructionProbeFlag, root, service)
	sentinelPath := filepath.Join(root, "target-only-fd")
	sentinel, err := os.OpenFile(sentinelPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer sentinel.Close()
	target.ExtraFiles = []*os.File{private, sentinel}
	target.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG | syscall.RFNOTEG}
	target.Stderr = os.Stderr
	in, err := target.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := target.StdoutPipe()
	if err != nil {
		in.Close()
		t.Fatal(err)
	}
	if err := target.Start(); err != nil {
		t.Fatal(err)
	}
	_ = sentinel.Close()
	stopped := false
	defer func() {
		if !stopped {
			in.Close()
			killNamespaceGroup(target.Process)
			_ = target.Wait()
		}
	}()
	var live reconstructionView
	decoder := json.NewDecoder(out)
	if err := decoder.Decode(&live); err != nil {
		t.Fatalf("read target view: %v", err)
	}
	if live.Cwd != filepath.Join(root, "alias") || live.Bind != "bound" || live.Nested != "nested original" ||
		live.Union != "front" || live.Lower != "lower" || live.Named != "named export" || live.Private != "unnamed export" ||
		live.AliasEntries != "marker,nested dir" || live.NestedEntries != "marker" ||
		live.NamedEntries != "named-only" || live.PrivateEntries != "private-only" {
		t.Fatalf("unexpected live fixture view: %+v", live)
	}

	proc := fmt.Sprintf("/proc/%d", target.Process.Pid)
	info, err := os.Stat(proc)
	if err != nil {
		t.Fatal(err)
	}
	identity := namespaceProcessIdentity(fmt.Sprint(target.Process.Pid), info)
	staleIdentity := identity
	staleIdentity.qid.Vers++
	if err := staleIdentity.validate(); err == nil {
		t.Fatal("mismatched process Qid accepted")
	}
	snapshot, err := os.ReadFile(proc + "/ns")
	if err != nil {
		t.Fatal(err)
	}
	registry := proc + "/srv"
	entries, err := os.ReadDir(registry)
	switch {
	case err == nil:
		t.Logf("mount-channel registry readable: %d entries", len(entries))
	case errors.Is(err, os.ErrNotExist):
		t.Logf("mount-channel registry absent: %v", err)
	case errors.Is(err, os.ErrPermission):
		t.Logf("mount-channel registry access denied: %v", err)
	default:
		t.Fatalf("indeterminate registry lookup: %v", err)
	}

	// Replay only fixture operations onto the caller's base namespace. The full
	// snapshot is also probed, but it can contain unrelated boot or terminal mounts.
	var operations, fixture []string
	privateLine := 0
	var privateMount namespaceRecord
	for _, record := range parseNamespaceDescription(string(snapshot)).Records {
		switch {
		case record.Target == filepath.Join(root, "private"):
			if privateMount.Kind != "" {
				t.Fatal("ambiguous private mount in fixture")
			}
			privateMount = record
			fixture = append(fixture, record.Raw)
			privateLine = len(fixture)
		case strings.HasPrefix(record.Target, root+"/"):
			operations = append(operations, record.Raw)
			fixture = append(fixture, record.Raw)
		}
	}
	if privateMount.Kind != "mount" || privateMount.Diagnostic != "" {
		t.Fatalf("missing or invalid private mount: %+v", privateMount)
	}
	t.Logf("private mount description: %s", privateMount.Raw)
	if source := privateMount.Source; filepath.Dir(source) == registry && filepath.Clean(source) == source {
		err := openProbeChannel(source, os.O_RDONLY)
		t.Logf("open recorded private channel: %s", probeOpenResult(err))
	} else {
		t.Log("no per-process channel path recorded for the private mount")
	}
	if err := openProbeChannel(service, os.O_RDWR); err != nil {
		t.Fatalf("open fixture's named service: %v", err)
	}
	t.Logf("public fixture namespace:\n%s", strings.Join(operations, "\n"))
	replay := filepath.Join(root, "replay")
	if err := os.WriteFile(replay, []byte(strings.Join(operations, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	reconstructed, diagnostics, err := replayNamespace(binary, root, "-a", "-n", replay)
	t.Logf("newns accessible replay: %+v, error %v\n%s", reconstructed, err, diagnostics)
	raw := strings.Join(operations, "\n")
	strictView, outcomes, err := strictReplay(binary, root, raw)
	accessible := live
	accessible.Private, accessible.PrivateEntries = "", ""
	if err != nil || strictView != accessible || strings.Count(outcomes, "applied line ") != len(operations) {
		t.Fatalf("strict replay: view %+v, want %+v, error %v\n%s", strictView, accessible, err, outcomes)
	}
	t.Logf("strict replay matched the accessible live view: %+v\n%s", strictView, outcomes)
	exported := startReplayedFixtureExport(t, binary, root, raw, service+"-replayed", proc, sentinelPath)
	checkReplayedFixtureRead(t, exported)
	t.Run("strict failures", func(t *testing.T) {
		bindLine := operations[0]
		mountLine := "mount " + service + " " + filepath.Join(root, "named")
		for _, tc := range []struct{ name, line, diagnostic string }{
			{"unknown operation", "unknown", "unrecognized record"},
			{"missing working directory", "cd " + filepath.Join(root, "missing"), "file does not exist"},
			{"missing mount target", "mount " + service + " " + filepath.Join(root, "missing"), "mount service"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				checkStrictFailure(t, binary, root, bindLine+"\n"+tc.line, 2, tc.diagnostic)
			})
		}
		t.Run("full fixture with unnamed mount", func(t *testing.T) {
			checkStrictFailure(t, binary, root, strings.Join(fixture, "\n"), privateLine, "unsupported mount channel")
		})
		t.Run("denied service", func(t *testing.T) {
			if err := os.Chmod(service, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(service, 0600); err != nil {
					t.Error(err)
				}
			})
			checkStrictFailure(t, binary, root, bindLine+"\n"+mountLine, 2, "permission denied")
		})
		t.Run("stalled mount", func(t *testing.T) {
			client, server, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			defer server.Close()
			stalled := service + "-stalled"
			postReconstructionService(t, stalled, client)
			checkStrictFailure(t, binary, root, bindLine+"\nmount "+stalled+" "+filepath.Join(root, "named"), 2, "context deadline exceeded")
		})
		t.Run("cancel blocked replay", func(t *testing.T) {
			checkReplayCancellation(t, binary, root, bindLine, service+"-cancel")
		})
	})
	privateReplay := filepath.Join(root, "private-replay")
	if err := os.WriteFile(privateReplay, []byte(privateMount.Raw+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	privateView, diagnostics, err := replayNamespace(binary, root, "-a", "-n", privateReplay)
	t.Logf("private mount replay reproduced target: %t, error %v\n%s", privateView.Private == live.Private, err, diagnostics)
	full, diagnostics, err := replayNamespace(binary, root, "-n", proc+"/ns")
	t.Logf("full replay: %+v, error %v\n%s", full, err, diagnostics)
	if err := identity.validate(); err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(filepath.Join(root, "source"), filepath.Join(root, "renamed")); err != nil {
		t.Fatal(err)
	}
	t.Run("strict stale bind", func(t *testing.T) {
		checkStrictFailure(t, binary, root, raw, 1, "file does not exist")
	})
	if err := os.Rename(filepath.Join(root, "replacement"), filepath.Join(root, "source")); err != nil {
		t.Fatal(err)
	}
	t.Run("same path replacement", func(t *testing.T) {
		afterReplacement := requestReconstructionView(t, in, decoder, "view")
		current, err := os.ReadFile(proc + "/ns")
		if err != nil {
			t.Fatal(err)
		}
		replayed, outcomes, err := strictReplay(binary, root, raw)
		expected := accessible
		expected.Bind = "replacement"
		if afterReplacement != live || err != nil || replayed != expected {
			t.Fatalf("replacement: live %+v, replay %+v, error %v\n%s", afterReplacement, replayed, err, outcomes)
		}
		t.Logf("namespace text unchanged: %t; same listings and CWD, different bind contents: live %q, replay %q",
			bytes.Equal(snapshot, current), afterReplacement.Bind, replayed.Bind)
	})
	if err := os.Rename(filepath.Join(root, "source"), filepath.Join(root, "replacement")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "renamed"), filepath.Join(root, "source")); err != nil {
		t.Fatal(err)
	}
	t.Run("target topology change", func(t *testing.T) {
		changed := requestReconstructionView(t, in, decoder, "change nested bind")
		expected := live
		expected.Nested = "front"
		if changed != expected {
			t.Fatalf("live topology change: got %+v, want %+v", changed, expected)
		}
		current, err := os.ReadFile(proc + "/ns")
		if err != nil || bytes.Equal(snapshot, current) {
			t.Fatalf("topology change was absent from a fresh namespace read: %v", err)
		}
		replayed, outcomes, err := strictReplay(binary, root, raw)
		if err != nil || replayed != accessible {
			t.Fatalf("old snapshot replay: view %+v, want %+v, error %v\n%s", replayed, accessible, err, outcomes)
		}
		t.Logf("fresh namespace text changed; replay of the old text still succeeded with nested marker %q instead of %q", replayed.Nested, changed.Nested)
		checkReplayedFixtureRead(t, exported)
	})
	if err := os.Rename(filepath.Join(root, "source"), filepath.Join(root, "renamed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(service, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(service, 0600)
	if err := openProbeChannel(service, os.O_RDWR); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected permission denial opening live named service: %v", err)
	} else {
		t.Logf("named channel after chmod: %s", probeOpenResult(err))
	}
	// An established export is separate from later changes to the input service.
	checkReplayedFixtureRead(t, exported)
	degraded, diagnostics, err := replayNamespace(binary, root, "-ad", "-n", replay)
	if err != nil {
		t.Logf("stale bind and denied service rejected: %v\n%s", err, diagnostics)
	} else {
		if degraded.Bind != "local" || degraded.NamedEntries != "local-only" {
			t.Fatalf("failure fixture did not exercise both errors: %+v", degraded)
		}
		t.Logf("stale bind and denied service still exited successfully: %+v\n%s", degraded, diagnostics)
	}

	in.Close()
	if err := target.Wait(); err != nil {
		t.Fatal(err)
	}
	stopped = true
	if err := identity.validate(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected target identity to disappear after wait: %v", err)
	}
	t.Log("target exited and its process directory disappeared")
	checkReplayedFixtureRead(t, exported)
	exported.Close()
	waitForExportCleanup(t, exported)
	if _, err := exported.ReadViewerFile("marker", 64); err == nil {
		t.Fatal("closed replayed view still allows reads")
	}
	if _, err := os.Stat(proc + "/ns"); !os.IsNotExist(err) {
		t.Fatalf("expected the exited process namespace to disappear, got %v", err)
	}
	_, diagnostics, err = replayNamespace(binary, root, "-ad", "-n", proc+"/ns")
	t.Logf("exited process replay error: %v\n%s", err, diagnostics)
	if view := readReconstructionView(root); view.Bind != "local" || view.Union != "back" || view.NamedEntries != "local-only" || view.Private != "" {
		t.Fatalf("probe changed the caller's namespace: %+v", view)
	}
}

func startReplayedFixtureExport(t *testing.T, binary, root, raw, endpoint, targetProc, sentinel string) *namespaceExport {
	t.Helper()
	cmd := exec.Command(binary, "--9ofm-replay-export", filepath.Join(root, "alias"), raw)
	client := startReconstructionServer(t, cmd, syscall.RFNAMEG|syscall.RFNOTEG)
	postReconstructionService(t, endpoint, client)
	service, err := exportregistry.InspectService(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := startNamespaceExport(endpoint, service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		exported.Close()
		waitForExportCleanup(t, exported)
	})
	if _, err := exported.receive(); err != nil {
		t.Fatal(err)
	}
	for _, proc := range []string{targetProc, fmt.Sprintf("/proc/%d", cmd.Process.Pid), fmt.Sprintf("/proc/%d", exported.cmd.Process.Pid)} {
		fds, err := os.ReadFile(proc + "/fd")
		if err != nil || bytes.Contains(fds, []byte(sentinel)) != (proc == targetProc) {
			t.Fatalf("target-only descriptor check at %s: %v\n%s", proc, err, fds)
		}
	}
	_, diagnostics, err := runReplayCommand(exec.Command(binary, "--9ofm-replay-write-check", endpoint, t.TempDir()))
	if err != nil {
		t.Fatalf("read-only wire check: %v\n%s", err, diagnostics)
	}
	t.Log("stock export rejected write-open and create; target-only descriptor stayed in the target")
	return exported
}

func checkReplayExportWrites(endpoint, mount string) error {
	fd, err := syscall.Open(endpoint, syscall.O_RDWR|syscall.O_CLOEXEC)
	if err != nil {
		return err
	}
	// Let the kernel send creation requests so this checks exportfs policy.
	if err := syscall.Mount(fd, -1, mount, syscall.MREPL|syscall.MCREATE, ""); err != nil {
		_ = syscall.Close(fd)
		return err
	}
	for _, attempt := range []struct {
		name string
		mode int
	}{
		{"marker", os.O_WRONLY},
		{"new", os.O_WRONLY | os.O_CREATE | os.O_EXCL},
	} {
		file, err := os.OpenFile(filepath.Join(mount, attempt.name), attempt.mode, 0600)
		if err == nil {
			file.Close()
			return fmt.Errorf("replayed export allowed write-open of %q", attempt.name)
		}
		if !strings.Contains(strings.ToLower(err.Error()), "read only") {
			return fmt.Errorf("expected read-only error for %q: %w", attempt.name, err)
		}
	}
	return json.NewEncoder(os.Stdout).Encode(reconstructionView{})
}

func checkReplayedFixtureRead(t *testing.T, exported *namespaceExport) {
	t.Helper()
	for _, file := range []struct{ path, content string }{
		{"marker", "bound"},
		{"nested dir/marker", "nested original"},
	} {
		data, err := exported.ReadViewerFile(file.path, 64)
		if err != nil || string(data) != file.content {
			t.Fatalf("read replayed %q: %q, %v", file.path, data, err)
		}
	}
	for _, file := range []struct{ path, diagnostic string }{
		{"../private/private-only", "invalid export request"},
		{"nested dir/dev/cons", "disabled"},
	} {
		_, err := exported.ReadViewerFile(file.path, 64)
		if err == nil || !strings.Contains(err.Error(), file.diagnostic) {
			t.Fatalf("expected policy rejection for %q: %v", file.path, err)
		}
	}
}

func checkReplayCancellation(t *testing.T, binary, root, bindLine, endpoint string) {
	t.Helper()
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	defer server.Close()
	postReconstructionService(t, endpoint, client)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		var header [1]byte
		if _, err := server.Read(header[:]); err == nil {
			cancel()
		}
	}()
	raw := bindLine + "\nmount " + endpoint + " " + filepath.Join(root, "named")
	cmd := exec.Command(binary, strictReplayFlag, root, raw)
	view, diagnostics, err := runReplayCommandContext(ctx, cmd)
	if !errors.Is(err, context.Canceled) || view != (reconstructionView{}) ||
		!strings.Contains(diagnostics, "applying line 2:") || strings.Contains(diagnostics, "applied line 2") {
		t.Fatalf("cancel blocked replay: %+v, %v\n%s", view, err, diagnostics)
	}
	if _, err := os.Stat(fmt.Sprintf("/proc/%d", cmd.Process.Pid)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled replay helper survived cleanup: %v", err)
	}
}

func requestReconstructionView(t *testing.T, input io.Writer, decoder *json.Decoder, request string) reconstructionView {
	t.Helper()
	if _, err := fmt.Fprintln(input, request); err != nil {
		t.Fatal(err)
	}
	var view reconstructionView
	if err := decoder.Decode(&view); err != nil {
		t.Fatal(err)
	}
	return view
}

func postReconstructionService(t *testing.T, service string, client *os.File) {
	t.Helper()
	post, err := os.OpenFile(service, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(service); err != nil {
			t.Error(err)
		}
	})
	_, err = fmt.Fprint(post, client.Fd())
	closeErr := post.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("post export: write %v, close %v", err, closeErr)
	}
}

func applyFixtureReplay(raw string) error {
	records := parseNamespaceDescription(raw).Records
	if len(records) == 0 {
		return errors.New("empty replay")
	}
	for _, record := range records {
		fmt.Fprintf(os.Stderr, "applying line %d: %s\n", record.Line, record.Raw)
		if err := applyFixtureNamespaceRecord(record); err != nil {
			return fmt.Errorf("line %d (%s): %w", record.Line, record.Kind, err)
		}
		fmt.Fprintf(os.Stderr, "applied line %d\n", record.Line)
	}
	return nil
}

func applyFixtureNamespaceRecord(record namespaceRecord) error {
	if record.Diagnostic != "" {
		return errors.New(record.Diagnostic)
	}
	if !filepath.IsAbs(record.Target) {
		return errors.New("absolute target required")
	}
	flags := syscall.MREPL
	for _, flag := range record.Flags {
		switch flag {
		case 'a':
			flags |= syscall.MAFTER
		case 'b':
			flags |= syscall.MBEFORE
		case 'c':
			flags |= syscall.MCREATE
		case 'C':
			flags |= syscall.MCACHE
		}
	}
	switch record.Kind {
	case "bind":
		if !filepath.IsAbs(record.Source) {
			return errors.New("absolute bind source required")
		}
		return syscall.Bind(record.Source, record.Target, flags)
	case "mount":
		if filepath.Dir(record.Source) != "/srv" || filepath.Clean(record.Source) != record.Source {
			return fmt.Errorf("unsupported mount channel %q", record.Source)
		}
		fd, err := syscall.Open(record.Source, syscall.O_RDWR)
		if err != nil {
			return fmt.Errorf("open service %q: %w", record.Source, err)
		}
		if err := syscall.Mount(fd, -1, record.Target, flags, record.Spec); err != nil {
			_ = syscall.Close(fd)
			return fmt.Errorf("mount service %q: %w", record.Source, err)
		}
		return nil
	case "cd":
		return os.Chdir(record.Target)
	default:
		return errors.New("unsupported operation")
	}
}

func strictReplay(binary, root, raw string) (reconstructionView, string, error) {
	return runReplayCommand(exec.Command(binary, strictReplayFlag, root, raw))
}

func checkStrictFailure(t *testing.T, binary, root, raw string, line int, diagnostic string) {
	t.Helper()
	view, outcomes, err := strictReplay(binary, root, raw)
	if err == nil || errors.Is(err, errFailedReplayView) || view != (reconstructionView{}) ||
		strings.Count(outcomes, "applied line ") != line-1 ||
		strings.Count(outcomes, "applying line ") != line ||
		!strings.Contains(outcomes, fmt.Sprintf("applying line %d:", line)) ||
		strings.Contains(outcomes, fmt.Sprintf("applied line %d\n", line)) ||
		!strings.Contains(outcomes+err.Error(), diagnostic) {
		t.Fatalf("expected line %d to fail with %q, got %+v, %v\n%s", line, diagnostic, view, err, outcomes)
	}
	t.Logf("%v\n%s", err, outcomes)
}

func openProbeChannel(path string, mode int) error {
	f, err := os.OpenFile(path, mode, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

func probeOpenResult(err error) string {
	switch {
	case err == nil:
		return "opened"
	case errors.Is(err, os.ErrPermission):
		return "access denied: " + err.Error()
	case errors.Is(err, os.ErrNotExist):
		return "absent: " + err.Error()
	default:
		return "indeterminate: " + err.Error()
	}
}

func startReconstructionExporter(t *testing.T, directory string) *os.File {
	return startReconstructionServer(t, exec.Command("/bin/exportfs", "-R", "-r", directory), syscall.RFNOTEG)
}

func startReconstructionServer(t *testing.T, cmd *exec.Cmd, flags int) *os.File {
	t.Helper()
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	cmd.Stdin, cmd.Stdout, cmd.Stderr = server, server, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: flags}
	err = cmd.Start()
	_ = server.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		killNamespaceGroup(cmd.Process)
		_ = cmd.Wait()
	})
	return client
}

func replayNamespace(binary, root string, options ...string) (reconstructionView, string, error) {
	cmd := exec.Command("/bin/auth/newns", append(options, binary, reconstructionProbeFlag, root)...)
	return runReplayCommand(cmd)
}

func runReplayCommand(cmd *exec.Cmd) (reconstructionView, string, error) {
	return runReplayCommandContext(context.Background(), cmd)
}

func runReplayCommandContext(ctx context.Context, cmd *exec.Cmd) (reconstructionView, string, error) {
	var stdout, stderr bytes.Buffer
	cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG | syscall.RFNOTEG}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return reconstructionView{}, "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	select {
	case err := <-done:
		if err != nil {
			if stdout.Len() != 0 {
				return reconstructionView{}, stderr.String(), errFailedReplayView
			}
			return reconstructionView{}, stderr.String(), err
		}
		var view reconstructionView
		err = json.Unmarshal(stdout.Bytes(), &view)
		return view, stderr.String(), err
	case <-ctx.Done():
		killNamespaceGroup(cmd.Process)
		<-done
		if stdout.Len() != 0 {
			return reconstructionView{}, stderr.String(), errFailedReplayView
		}
		return reconstructionView{}, stderr.String(), ctx.Err()
	}
}
