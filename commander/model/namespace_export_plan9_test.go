package model

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestReadOnlyNamespaceExport(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "local")
	target := filepath.Join(root, "target")
	mountpoint := filepath.Join(root, "attached")
	for _, dir := range []string{local, target, mountpoint} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{local, target} {
		if err := os.WriteFile(filepath.Join(dir, "marker"), []byte(filepath.Base(dir)), 0600); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	exporter := exec.CommandContext(ctx, "/bin/rc", "-c",
		"bind $probe_target $probe_local || exit bind; exec /bin/exportfs -R -r $probe_local")
	exporter.Env = []string{"probe_target=" + target, "probe_local=" + local}
	exporter.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG}
	exporter.Stdin, exporter.Stdout, exporter.Stderr = server, server, os.Stderr
	err = exporter.Start()
	server.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = exporter.Process.Kill()
		_ = exporter.Wait()
	}()

	// A successful Plan 9 mount consumes the descriptor passed to it.
	mountFD, err := syscall.Dup(int(client.Fd()), -1)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount(mountFD, -1, mountpoint, syscall.MREPL|syscall.MCREATE, ""); err != nil {
		_ = syscall.Close(mountFD)
		t.Fatalf("attach to exportfs: %v", err)
	}
	defer func() {
		if err := syscall.Unmount("", mountpoint); err != nil {
			t.Error(err)
		}
	}()

	localNS := processNamespace(t, os.Getpid())
	targetNS := processNamespace(t, exporter.Process.Pid)
	if localNS == targetNS || !strings.Contains(targetNS, target) || !strings.Contains(targetNS, local) {
		t.Fatalf("exporter namespace lacks the expected bind:\n%s", targetNS)
	}
	t.Logf("PID %d and exporter PID %d have distinct namespace descriptions", os.Getpid(), exporter.Process.Pid)

	localMarker := filepath.Join(local, "marker")
	targetMarker := filepath.Join(target, "marker")
	exportedMarker := filepath.Join(mountpoint, "marker")
	checkNamespaceMarker(t, localMarker, "local")
	checkNamespaceMarker(t, exportedMarker, "target")

	session := NewReadOnlyFilesystemSession(os.DirFS(mountpoint))
	tree, err := session.ReadFileTree("/")
	if err != nil {
		t.Fatalf("list mounted namespace: %v", err)
	}
	marker := tree.GetNodeByName("marker")
	if marker == nil || marker.AbsPath() != "/marker" {
		t.Fatalf("mounted namespace did not expose the logical path /marker: %v", marker)
	}

	if writable, err := os.OpenFile(targetMarker, os.O_WRONLY, 0); err != nil {
		t.Fatalf("open underlying marker for writing: %v", err)
	} else {
		writable.Close()
	}
	for _, attempt := range []struct {
		path string
		mode int
	}{
		{exportedMarker, os.O_WRONLY},
		{filepath.Join(mountpoint, "new"), os.O_WRONLY | os.O_CREATE | os.O_EXCL},
	} {
		if f, err := os.OpenFile(attempt.path, attempt.mode, 0600); err == nil {
			f.Close()
			t.Errorf("read-only export allowed %s", attempt.path)
		} else if !strings.Contains(strings.ToLower(err.Error()), "read only") {
			t.Errorf("expected a read-only error for %s: %v", attempt.path, err)
		} else {
			t.Logf("export rejected %s: %v", filepath.Base(attempt.path), err)
		}
	}
	checkNamespaceMarker(t, targetMarker, "target")
	if _, err := os.Stat(filepath.Join(target, "new")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("checking attempted creation in source: %v", err)
	}
}

func processNamespace(t *testing.T, pid int) string {
	t.Helper()
	path := filepath.Join("/proc", strconv.Itoa(pid), "ns")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read process namespace: %v", err)
	}
	return string(data)
}

func checkNamespaceMarker(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("read %s: got %q, want %q (%v)", path, data, want, err)
	}
}
