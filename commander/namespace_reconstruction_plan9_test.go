package commander

import (
	"bytes"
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
)

const reconstructionProbeFlag = "--9ofm-reconstruction-probe"

type reconstructionView struct {
	Cwd, Bind, Union, Lower, Named, Private string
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
	cwd, _ := os.Getwd()
	return reconstructionView{
		Cwd: cwd, Bind: read("alias/marker"), Union: read("union/marker"),
		Lower: read("union/lower"), Named: mountMarker("named", "named-only", "private-only"),
		Private: mountMarker("private", "private-only", "named-only"),
	}
}

func runReconstructionProbe(args []string) (bool, error) {
	if len(args) < 2 || args[0] != reconstructionProbeFlag {
		return false, nil
	}
	root := args[1]
	if len(args) == 3 {
		if err := setUpProbeNamespace(root, args[2]); err != nil {
			return true, err
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(readReconstructionView(root)); err != nil {
		return true, err
	}
	if len(args) == 3 {
		_, err := io.Copy(io.Discard, os.Stdin)
		return true, err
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
	for _, name := range []string{"source", "alias", "front", "union", "named", "private", "export", "unposted"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"source/marker": "bound", "alias/marker": "local", "union/marker": "back",
		"front/marker": "front", "union/lower": "lower",
		"export/named-only": "named export", "unposted/private-only": "unnamed export",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	client := startReconstructionExporter(t, filepath.Join(root, "export"))
	private := startReconstructionExporter(t, filepath.Join(root, "unposted"))

	service := "/srv/" + filepath.Base(filepath.Dir(root))
	post, err := os.OpenFile(service, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(service)
	_, err = fmt.Fprint(post, client.Fd())
	closeErr := post.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("post export: write %v, close %v", err, closeErr)
	}

	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := exec.Command(binary, reconstructionProbeFlag, root, service)
	target.ExtraFiles = []*os.File{private}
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
	stopped := false
	defer func() {
		if !stopped {
			in.Close()
			killNamespaceGroup(target.Process)
			_ = target.Wait()
		}
	}()
	var live reconstructionView
	if err := json.NewDecoder(out).Decode(&live); err != nil {
		t.Fatalf("read target view: %v", err)
	}
	want := reconstructionView{
		Cwd: filepath.Join(root, "alias"), Bind: "bound", Union: "front",
		Lower: "lower", Named: "named export", Private: "unnamed export",
	}
	if live != want {
		t.Fatalf("live view = %+v, want %+v", live, want)
	}

	proc := fmt.Sprintf("/proc/%d", target.Process.Pid)
	info, err := os.Stat(proc)
	if err != nil {
		t.Fatal(err)
	}
	identity := namespaceProcessIdentity(fmt.Sprint(target.Process.Pid), info)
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
	var operations []string
	var privateMount namespaceRecord
	for _, record := range parseNamespaceDescription(string(snapshot)).Records {
		switch {
		case record.Target == filepath.Join(root, "private"):
			if privateMount.Kind != "" {
				t.Fatal("ambiguous private mount in fixture")
			}
			privateMount = record
		case strings.HasPrefix(record.Target, root+"/"):
			operations = append(operations, record.Raw)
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
	if err != nil {
		t.Fatalf("fixture replay: %v\n%s", err, diagnostics)
	}
	if reconstructed.Bind != want.Bind || reconstructed.Union != want.Union ||
		reconstructed.Lower != want.Lower || reconstructed.Named != want.Named ||
		reconstructed.Cwd != want.Cwd {
		t.Fatalf("replay did not reproduce accessible paths: %+v\n%s", reconstructed, diagnostics)
	}
	t.Logf("named channel opened and replayed marker = %q", reconstructed.Named)
	privateReplay := filepath.Join(root, "private-replay")
	if err := os.WriteFile(privateReplay, []byte(privateMount.Raw+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	privateView, diagnostics, err := replayNamespace(binary, root, "-a", "-n", privateReplay)
	t.Logf("private mount replay reproduced target: %t, error %v\n%s", privateView.Private == want.Private, err, diagnostics)
	full, diagnostics, err := replayNamespace(binary, root, "-n", proc+"/ns")
	t.Logf("full replay: %+v, error %v\n%s", full, err, diagnostics)
	if err := identity.validate(); err != nil {
		t.Fatal(err)
	}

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
	degraded, diagnostics, err := replayNamespace(binary, root, "-ad", "-n", replay)
	if err != nil {
		t.Logf("stale bind and denied service rejected: %v\n%s", err, diagnostics)
	} else {
		if degraded.Bind == want.Bind || degraded.Named == want.Named {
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
	if _, err := os.Stat(proc + "/ns"); !os.IsNotExist(err) {
		t.Fatalf("expected the exited process namespace to disappear, got %v", err)
	}
	_, diagnostics, err = replayNamespace(binary, root, "-ad", "-n", proc+"/ns")
	t.Logf("exited process replay error: %v\n%s", err, diagnostics)
	if view := readReconstructionView(root); view.Bind != "local" || view.Union != "back" || view.Named != "" || view.Private != "" {
		t.Fatalf("probe changed the caller's namespace: %+v", view)
	}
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
	t.Helper()
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	cmd := exec.Command("/bin/exportfs", "-R", "-r", directory)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = server, server, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNOTEG}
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
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("/bin/auth/newns", append(options, binary, reconstructionProbeFlag, root)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG | syscall.RFNOTEG}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		return reconstructionView{}, "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return reconstructionView{}, stderr.String(), err
		}
		var view reconstructionView
		err = json.Unmarshal(stdout.Bytes(), &view)
		return view, stderr.String(), err
	case <-timer.C:
		killNamespaceGroup(cmd.Process)
		return reconstructionView{}, "", fmt.Errorf("newns did not finish within %s", 3*time.Second)
	}
}
