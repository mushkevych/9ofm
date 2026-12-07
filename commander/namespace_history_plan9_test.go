package commander

import (
	"errors"
	"strings"
	"syscall"
	"testing"

	tview "codeberg.org/tslocum/cview"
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
