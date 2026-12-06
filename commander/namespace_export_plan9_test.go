package commander

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/mushkevych/9ofm/commander/model"
)

func TestMain(m *testing.M) {
	if handled, err := runReconstructionProbe(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if RunNamespaceHelper(os.Args[1:]) {
		return
	}
	os.Exit(m.Run())
}

func TestNamespaceExportHelper(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "marker"), []byte("export"), 0600); err != nil {
		t.Fatal(err)
	}
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	exporter := exec.Command("/bin/exportfs", "-R", "-r", root)
	exporter.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNOTEG}
	exporter.Stdin, exporter.Stdout, exporter.Stderr = server, server, os.Stderr
	err = exporter.Start()
	server.Close()
	if err != nil {
		t.Fatal(err)
	}
	killed := false
	defer func() {
		if !killed {
			killNamespaceGroup(exporter.Process)
			_ = exporter.Wait()
		}
	}()
	info, err := os.Stat(fmt.Sprintf("/proc/%d", exporter.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	identity := processIdentity{pid: fmt.Sprint(exporter.Process.Pid), info: info}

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

	open := func(name string) (*namespaceExport, error) {
		t.Helper()
		session, err := startNamespaceExport(name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(session.Close)
		_, err = session.receive()
		return session, err
	}
	if _, err := open(service + "-missing"); err == nil {
		t.Fatal("missing export attached")
	}
	first, err := open(service)
	if err != nil {
		t.Fatal(err)
	}
	second, err := open(service)
	if err != nil {
		t.Fatal(err)
	}
	first.Close()
	session := model.NewReadOnlyDirectorySession(second)
	tree, err := session.ReadFileTree("/")
	if err != nil {
		t.Fatal(err)
	}
	if marker := tree.GetNodeByName("marker"); marker == nil || marker.AbsPath() != "/marker" {
		t.Fatalf("expected /marker, got %v", marker)
	}
	if _, err := session.ReadViewerFile("/marker", 3); err == nil {
		t.Fatal("exported file exceeded the viewer limit")
	}
	data, err := session.ReadViewerFile("/marker", 6)
	if err != nil || string(data) != "export" {
		t.Fatalf("read exported file: %q, %v", data, err)
	}
	if err := identity.validate(); err != nil {
		t.Fatal(err)
	}
	killNamespaceGroup(exporter.Process)
	_ = exporter.Wait()
	killed = true
	if err := identity.validate(); err == nil {
		t.Fatal("exited process retained a valid identity")
	}
	if _, err := second.ReadDir("."); err == nil {
		t.Fatal("disconnected export remained readable")
	}
}
