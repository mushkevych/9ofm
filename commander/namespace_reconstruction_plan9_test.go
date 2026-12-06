package commander

import (
	"bytes"
	"encoding/json"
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
		if err != nil {
			return ""
		}
		return string(data)
	}
	cwd, _ := os.Getwd()
	return reconstructionView{
		Cwd: cwd, Bind: read("alias/marker"), Union: read("union/marker"),
		Lower: read("union/lower"), Named: read("named/marker"), Private: read("private/marker"),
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
	for _, name := range []string{"source", "alias", "front", "union", "named", "private", "export"} {
		if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"source/marker": "bound", "alias/marker": "local", "union/marker": "back",
		"front/marker": "front", "union/lower": "lower", "export/marker": "mounted",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	client := startReconstructionExporter(t, filepath.Join(root, "export"))
	private := startReconstructionExporter(t, filepath.Join(root, "export"))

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
		Lower: "lower", Named: "mounted", Private: "mounted",
	}
	if live != want {
		t.Fatalf("live view = %+v, want %+v", live, want)
	}

	proc := fmt.Sprintf("/proc/%d", target.Process.Pid)
	snapshot, err := os.ReadFile(proc + "/ns")
	if err != nil {
		t.Fatal(err)
	}
	endpoints, srvErr := os.ReadDir(proc + "/srv")
	t.Logf("process mount channels: %d entries, error %v", len(endpoints), srvErr)

	// Replay only fixture operations onto the caller's base namespace. The full
	// snapshot is also probed, but it can contain unrelated boot or terminal mounts.
	var operations []string
	var privateMount string
	for line := range strings.SplitSeq(string(snapshot), "\n") {
		switch {
		case strings.Contains(line, filepath.Join(root, "private")):
			privateMount = line
		case strings.Contains(line, root+"/"):
			operations = append(operations, line)
		}
	}
	if privateMount == "" {
		t.Fatal("namespace description omitted the private mount")
	}
	t.Logf("private mount description: %s", privateMount)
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
	privateReplay := filepath.Join(root, "private-replay")
	if err := os.WriteFile(privateReplay, []byte(privateMount+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	privateView, diagnostics, err := replayNamespace(binary, root, "-a", "-n", privateReplay)
	t.Logf("private mount replay reproduced target: %t, error %v\n%s", privateView.Private == want.Private, err, diagnostics)
	full, diagnostics, err := replayNamespace(binary, root, "-n", proc+"/ns")
	t.Logf("full replay: %+v, error %v\n%s", full, err, diagnostics)

	if err := os.Rename(filepath.Join(root, "source"), filepath.Join(root, "renamed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(service, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(service, 0600)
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
	if _, err := os.Stat(proc + "/ns"); !os.IsNotExist(err) {
		t.Fatalf("expected the exited process namespace to disappear, got %v", err)
	}
	_, diagnostics, err = replayNamespace(binary, root, "-ad", "-n", proc+"/ns")
	t.Logf("exited process replay error: %v\n%s", err, diagnostics)
	if view := readReconstructionView(root); view.Bind != "local" || view.Union != "back" || view.Named != "" || view.Private != "" {
		t.Fatalf("probe changed the caller's namespace: %+v", view)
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
