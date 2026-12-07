package commander

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/internal/exportregistry"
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
	for _, dir := range []string{"left", "right/nested"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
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
	identity := namespaceProcessIdentity(fmt.Sprint(exporter.Process.Pid), info)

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
		snapshot, err := exportregistry.InspectService(name)
		if err != nil {
			return nil, err
		}
		session, err := startNamespaceExport(name, snapshot)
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
	waitForExportCleanup(t, first)
	if _, err := os.Stat(service); err != nil {
		t.Fatalf("closing a client removed its service: %v", err)
	}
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
	saved := [2]string{"/left", "/right/nested"}
	panes, fallback, err := loadExportPaneViews(session, saved)
	if err != nil || fallback != [2]bool{} || panes[0].ModelTree.GetPwd() != "/left" || panes[1].ModelTree.GetPwd() != "/right/nested" {
		t.Fatalf("restore exported paths, fallback %v: %v", fallback, err)
	}
	if err := os.RemoveAll(filepath.Join(root, "right")); err != nil {
		t.Fatal(err)
	}
	panes, fallback, err = loadExportPaneViews(session, saved)
	if err != nil || fallback != [2]bool{false, true} || panes[0].ModelTree.GetPwd() != "/left" || panes[1].ModelTree.GetPwd() != "/" {
		t.Fatalf("restore after removing right path, fallback %v: %v", fallback, err)
	}
	if err := os.WriteFile(filepath.Join(root, "right"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	panes, fallback, err = loadExportPaneViews(session, saved)
	if err != nil || fallback != [2]bool{false, true} || panes[1].ModelTree.GetPwd() != "/" {
		t.Fatalf("restore after replacing directory with file, fallback %v: %v", fallback, err)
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

func waitForExportCleanup(t *testing.T, export *namespaceExport) {
	t.Helper()
	select {
	case <-export.done:
	case <-time.After(5 * time.Second):
		t.Fatal("namespace helper was not reaped")
	}
	if _, err := os.Stat(export.mount); !os.IsNotExist(err) {
		t.Fatalf("namespace helper left its mount directory: %v", err)
	}
}

func TestNamespaceExportStalledService(t *testing.T) {
	service := fmt.Sprintf("/srv/9ofm-stalled-%d", os.Getpid())
	post, err := os.OpenFile(service, os.O_CREATE|os.O_EXCL|os.O_WRONLY|exportregistry.RemoveOnClose, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer post.Close()
	client, server, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	defer client.Close()
	if _, err := fmt.Fprint(post, client.Fd()); err != nil {
		t.Fatal(err)
	}
	expected, err := exportregistry.InspectService(service)
	if err != nil {
		t.Fatal(err)
	}
	changed := expected
	changed.Qid.Path++
	wrong, err := startNamespaceExport(service, changed)
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	if _, err := wrong.receive(); err == nil || !strings.Contains(err.Error(), "changed during attachment") {
		t.Fatalf("mismatched service validation returned %v", err)
	}

	if err := os.Chmod(service, 0); err != nil {
		t.Fatal(err)
	}
	deniedIdentity, err := exportregistry.InspectService(service)
	if err != nil {
		t.Fatal(err)
	}
	denied, err := startNamespaceExport(service, deniedIdentity)
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	if _, err := denied.receive(); err == nil || !strings.Contains(strings.ToLower(err.Error()), "permission denied") {
		t.Fatalf("denied service returned %v", err)
	}
	if err := os.Chmod(service, 0600); err != nil {
		t.Fatal(err)
	}
	expected, err = exportregistry.InspectService(service)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		timeout time.Duration
		want    string
	}{
		{"timeout", 150 * time.Millisecond, "timed out"},
		{"cancel", exportTimeout, "closed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			session, err := startNamespaceExport(service, expected)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(session.Close)
			session.timeout = test.timeout
			if test.name == "cancel" {
				ctx, cancel := context.WithCancel(context.Background())
				t.Cleanup(cancel)
				stop := context.AfterFunc(ctx, session.Close)
				defer stop()
				time.AfterFunc(150*time.Millisecond, cancel)
			}
			if _, err := session.receive(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("stalled service returned %v, want %q", err, test.want)
			}
			waitForExportCleanup(t, session)
			if err := inspectNamespaceService(service, expected); err != nil {
				t.Fatalf("cleanup changed the posted service: %v", err)
			}
		})
	}
}

func TestNamespaceContentRestrictions(t *testing.T) {
	t.Setenv("9OFM_EXPORT_VIEW_PREFIX", "/docs")
	for _, name := range []string{"outside", "docs-backup/text", "docs/nested/dev/keyboard", "docs/nested/event"} {
		if _, err := readNamespaceFile(nil, name, 64); err == nil {
			t.Errorf("restricted export path %q was readable", name)
		}
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "text"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := readNamespaceFile(os.DirFS(root), "docs/text", 64)
	if err != nil || string(data) != "sample" {
		t.Fatalf("read allowed export path: %q, %v", data, err)
	}
}
