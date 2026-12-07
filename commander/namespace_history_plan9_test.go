package commander

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"

	tview "codeberg.org/tslocum/cview"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/internal/exportregistry"
)

func TestNamespaceHistoryServiceIdentity(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	app, err := NewApplication(tview.NewApplication(), left, right)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	e := &namespaceExplorer{app: app, history: make(map[string]namespaceHistoryEntry)}
	e.rememberPaths()
	if e.local != [2]string{left, right} {
		t.Fatalf("local paths = %v", e.local)
	}

	e.active = &namespaceExport{}
	e.activeEndpoint = "/srv/a"
	e.activeService = exportregistry.Service{Qid: syscall.Qid{Path: 11}}
	e.rememberPaths()
	e.activeEndpoint = "/srv/b"
	e.activeService = exportregistry.Service{Qid: syscall.Qid{Path: 12}}
	e.rememberPaths()
	if got := e.history["/srv/a"].pathsFor(exportregistry.Service{Qid: syscall.Qid{Path: 11}}); got != e.local {
		t.Fatalf("original export paths = %v", got)
	}
	for _, endpoint := range []string{"/srv/a", "/srv/unknown"} {
		if got := e.history[endpoint].pathsFor(e.activeService); got != [2]string{"/", "/"} {
			t.Fatalf("different service at %s restored %v", endpoint, got)
		}
	}
}

func TestNamespaceHeaderLabels(t *testing.T) {
	e := &namespaceExplorer{header: tview.NewButton(""), headerRoot: tview.NewButton("")}
	e.updateHeader()
	if !strings.Contains(e.header.GetLabel(), "Current namespace") {
		t.Fatal("local context is unlabeled")
	}
	e.active = &namespaceExport{}
	e.activePID, e.activeEndpoint = "42", "/srv/example"
	e.updateHeader()
	if e.headerRoot.GetLabel() != "Root / · /srv/example" ||
		!strings.Contains(e.header.GetLabel(), "PID 42 unverified") {
		t.Fatal("manual export identity or logical root is missing")
	}
	e.activeRoot, e.fallback = "/published", "B reset to /"
	e.readError = errors.New("connection closed")
	e.updateHeader()
	if e.headerRoot.GetLabel() != "B reset to / · Claimed root /published · /srv/example" ||
		!strings.Contains(e.header.GetLabel(), "9P unavailable") {
		t.Fatal("export fallback, claimed root, or availability is missing")
	}
}

type namespaceHistoryFixture struct {
	fstest.MapFS
	errors map[string]error
}

func (f namespaceHistoryFixture) Open(name string) (fs.File, error) {
	if err := f.errors[name]; err != nil {
		return nil, err
	}
	return f.MapFS.Open(name)
}

func (f namespaceHistoryFixture) Stat(name string) (fs.FileInfo, error) {
	if err := f.errors[name]; err != nil {
		return nil, err
	}
	return f.MapFS.Stat(name)
}

func TestNamespaceHistoryFallbackPolicy(t *testing.T) {
	disconnected := errors.New("export disconnected")
	for _, tc := range []struct {
		name     string
		faults   map[string]error
		wantPath string
		fallback bool
		wantErr  error
	}{
		{name: "valid", wantPath: "/right"},
		{name: "denied saved path", faults: map[string]error{"right": fs.ErrPermission}, wantPath: "/", fallback: true},
		{name: "missing saved path", faults: map[string]error{"right": errExportPathUnavailable}, wantPath: "/", fallback: true},
		{name: "lost transport", faults: map[string]error{"right": disconnected}, wantErr: disconnected},
		{name: "fallback root denied", faults: map[string]error{"right": fs.ErrNotExist, ".": fs.ErrPermission}, fallback: true, wantErr: fs.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := namespaceHistoryFixture{
				MapFS:  fstest.MapFS{"left/item": {}, "right/item": {}},
				errors: tc.faults,
			}
			session := model.NewReadOnlyFilesystemSession(root)
			panes, fallback, err := loadExportPaneViews(session, [2]string{"/left", "/right"})
			if !errors.Is(err, tc.wantErr) || fallback != [2]bool{false, tc.fallback} {
				t.Fatalf("load error = %v, fallback = %v", err, fallback)
			}
			if tc.wantErr != nil {
				if panes[1] != nil || !strings.HasPrefix(err.Error(), "panel B: ") {
					t.Fatalf("failed right pane returned a view or lost its error context: %v", err)
				}
				return
			}
			if left, right := panes[0].ModelTree.GetPwd(), panes[1].ModelTree.GetPwd(); left != "/left" || right != tc.wantPath {
				t.Fatalf("pane paths = %q, %q, want /left, %q", left, right, tc.wantPath)
			}
		})
	}
}
