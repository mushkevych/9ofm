package commander

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/vt"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"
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
	session := model.NewPlan9DirectorySession(second)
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
	report, err := session.Search(filesearch.Query{
		Root: "/", Pattern: "^nested$", Mode: filesearch.MatchRegex,
		Recursive: true, CaseSensitive: true, IncludeDirectories: true,
	})
	if err != nil || !report.Complete || len(report.Results) != 1 ||
		report.Results[0].FullPath != "/right/nested" || report.Results[0].ContextID == 0 {
		t.Fatalf("search attached namespace: %+v, %v", report, err)
	}
	saved := [2]string{"/left", "/right/nested"}
	panes, fallback, err := loadExportPaneViews(session, saved)
	if err != nil || fallback != [2]bool{} || panes[0].ModelTree.GetPwd() != "/left" || panes[1].ModelTree.GetPwd() != "/right/nested" {
		t.Fatalf("restore exported paths, fallback %v: %v", fallback, err)
	}
	t.Run("search actions on live attachment", func(t *testing.T) {
		app, err := NewApplication(tview.NewApplication(), root, root)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(app.Close)
		if err := app.switchFilesystem(session, "/left", "/left"); err != nil {
			t.Fatal(err)
		}
		showSearchFixture(t, app, "/", app.BetaPanel)
		key := func(k tcell.Key) { searchActionKey(app, k, "") }
		key(tcell.KeyDown) // /marker
		key(tcell.KeyF3)
		checkSearchActionPage(t, app, fileViewerPage)
		key(tcell.KeyF10)
		checkSearchActionPage(t, app, fileSearchResultsPage)
		for _, action := range []tcell.Key{tcell.KeyF4, tcell.KeyF2, tcell.KeyF5, tcell.KeyF6, tcell.KeyF8} {
			key(action)
			checkSearchActionPage(t, app, viewerDialogPage)
			key(tcell.KeyEscape)
		}
		key(tcell.KeyEnd) // /right/nested
		key(tcell.KeyEnter)
		checkSearchActionPage(t, app, mainPage)
		if app.activeFilePanel != app.BetaPanel || app.BetaPanel.GetPwd() != "/right" ||
			app.BetaPanel.GetSelectedFileNode().AbsPath() != "/right/nested" {
			t.Fatal("Enter did not locate the directory in the attached pane")
		}
		if err := app.switchFilesystem(model.NewLocalFilesystemSession(), root, root); err != nil {
			t.Fatal(err)
		}
		if app.searches.Session() != nil || app.fileSearch.results != nil {
			t.Fatal("detaching the live 9P context retained its results")
		}
	})
	t.Run("superseded attachment and mutation guards", func(t *testing.T) {
		testNamespaceAttachmentFileCommands(t, identity, service, root)
	})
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

	t.Run("cancel a blocked 9P request", func(t *testing.T) {
		endpoint, relay, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer endpoint.Close()
		defer relay.Close()
		throttledService := service + "-throttled"
		post, err := os.OpenFile(throttledService, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(throttledService)
		_, err = fmt.Fprint(post, endpoint.Fd())
		if closeErr := post.Close(); err != nil || closeErr != nil {
			t.Fatalf("post throttled service: %v, %v", err, closeErr)
		}
		upstream, exportSide, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer upstream.Close()
		proxyExporter := exec.Command("/bin/exportfs", "-R", "-r", root)
		proxyExporter.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNOTEG}
		proxyExporter.Stdin, proxyExporter.Stdout, proxyExporter.Stderr = exportSide, exportSide, os.Stderr
		err = proxyExporter.Start()
		_ = exportSide.Close()
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			killNamespaceGroup(proxyExporter.Process)
			_ = proxyExporter.Wait()
		}()
		var hold atomic.Bool
		arrived, release := make(chan struct{}), make(chan struct{})
		defer close(release)
		go func() {
			buffer := make([]byte, 64*1024)
			for {
				n, err := relay.Read(buffer)
				if err != nil {
					return
				}
				if hold.Load() {
					close(arrived)
					<-release
					return
				}
				if _, err := upstream.Write(buffer[:n]); err != nil {
					return
				}
			}
		}()
		go io.Copy(relay, upstream)

		blocked, err := open(throttledService)
		if err != nil {
			t.Fatal(err)
		}
		blocked.timeout = time.Second
		hold.Store(true)

		updates := make(chan func(), 1)
		search := controller.NewFileSearchController(func(update func()) { updates <- update })
		defer search.Close()
		session := model.NewPlan9DirectorySession(blocked)
		query := filesearch.Query{Root: "/", Pattern: "*", IncludeFiles: true}
		start := time.Now()
		if err := search.Start(session, "alpha", query, nil); err != nil {
			t.Fatal(err)
		}
		deadline := time.After(5 * time.Second)
		select {
		case <-arrived:
		case <-deadline:
			t.Fatal("9P request did not reach the relay")
		}
		select {
		case update := <-updates:
			update()
		case <-deadline:
			t.Fatal("no UI update while the 9P server was stopped")
		}
		if search.Session().Status != controller.SearchRunning || len(blocked.exchangeGate) != 1 {
			t.Fatalf("expected an in-flight request: %+v", search.Session())
		}
		cancelled := time.Now()
		search.Cancel()
		if search.Session().Status != controller.SearchCancelling {
			t.Fatalf("cancellation did not wait for the 9P exchange: %+v", search.Session())
		}
		for search.Session().Status == controller.SearchCancelling {
			select {
			case update := <-updates:
				update()
			case <-deadline:
				t.Fatal("9P timeout did not release the search")
			}
		}
		report := search.Session()
		if report.Status != controller.SearchCancelled || report.Err == nil ||
			!strings.Contains(report.Err.Error(), "9P export timed out") {
			t.Fatalf("blocked search: %+v", report)
		}
		t.Logf("9P exchange timeout %v, first UI update %v, cancel to terminal update %v",
			blocked.timeout, cancelled.Sub(start), time.Since(cancelled))
	})

	if err := identity.validate(); err != nil {
		t.Fatal(err)
	}
	killNamespaceGroup(exporter.Process)
	_ = exporter.Wait()
	killed = true
	if err := identity.validate(); err == nil {
		t.Fatal("exited process retained a valid identity")
	}
	query := filesearch.Query{Root: "/", Pattern: "*", IncludeFiles: true}
	if report, err := session.Search(query); err == nil || report.Complete || len(report.Results) != 0 {
		t.Fatalf("search against disconnected export: %+v, %v", report, err)
	}
}

func testNamespaceAttachmentFileCommands(t *testing.T, identity processIdentity, service, root string) {
	t.Helper()
	app, left, right := operationFixture(t)
	mounts := t.TempDir()
	t.Setenv("TMPDIR", mounts)
	explorer := &namespaceExplorer{
		app: app, header: tview.NewButton(""),
	}
	pickerCtx, closePicker := context.WithCancel(context.Background())
	defer closePicker()
	picker := &namespacePicker{
		explorer: explorer, ctx: pickerCtx, close: closePicker,
		status: tview.NewTextView(), previous: app.BetaPanel.GraphicElement(),
	}
	explorer.picker = picker

	// Keep the UI stopped until both candidates have loaded. The first
	// queued result must be discarded when the second request supersedes it.
	ctx, cancel := context.WithCancel(pickerCtx)
	picker.cancelLoad = cancel
	picker.openExport(ctx, identity, service, nil, namespaceHistoryEntry{})
	entries, err := os.ReadDir(mounts)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected one loaded attachment before cancellation: %v, %v", entries, err)
	}
	canceledMount := filepath.Join(mounts, entries[0].Name())
	picker.stopLoad()
	var retainedLocal bool
	app.tviewApp.QueueUpdate(func() {
		retainedLocal = explorer.picker == picker && explorer.active == nil &&
			app.AlphaPanel.GetPwd() == left && app.BetaPanel.GetPwd() == right
	})
	ctx, cancel = context.WithCancel(pickerCtx)
	defer cancel()
	picker.cancelLoad = cancel
	picker.openExport(ctx, identity, service, nil, namespaceHistoryEntry{})

	screen, err := tcell.NewTerminfoScreenFromTty(vt.NewMockTerm(vt.MockOptSize{X: 99, Y: 24}))
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	app.tviewApp.SetScreen(screen)
	app.tviewApp.QueueUpdate(app.tviewApp.Stop)
	if err := app.tviewApp.Run(); err != nil {
		t.Fatal(err)
	}
	if explorer.active == nil {
		t.Fatalf("second attachment did not install: %s", picker.status.GetText(true))
	}
	t.Cleanup(func() {
		explorer.active.Close()
		waitForExportCleanup(t, explorer.active)
	})
	if !retainedLocal {
		t.Fatal("the superseded result changed the active context or closed the picker")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(canceledMount); os.IsNotExist(err) {
			break
		} else if err != nil || time.Now().After(deadline) {
			t.Fatalf("superseded helper left mount %s: %v", canceledMount, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(service); err != nil {
		t.Fatalf("canceling an attachment removed its service: %v", err)
	}

	screen = operationScreen(t, app)
	for _, pane := range []*tview.Table{
		app.AlphaPanel.GraphicElement().(*tview.Table),
		app.BetaPanel.GraphicElement().(*tview.Table),
	} {
		app.tviewApp.SetFocus(pane)
		row := 2
		for row < pane.GetRowCount() && string(pane.GetCell(row, 0).Text) != "marker" {
			row++
		}
		if row == pane.GetRowCount() {
			t.Fatal("attached pane did not list the exported marker")
		}
		pane.Select(row, 0)
		for _, key := range []tcell.Key{tcell.KeyF2, tcell.KeyF4, tcell.KeyF5, tcell.KeyF6, tcell.KeyF7, tcell.KeyF8} {
			for _, mouse := range []bool{false, true} {
				if mouse {
					app.pages.Draw(screen)
					x, y, w, _ := app.BottomRow.GraphicElement().(*view.ActionBar).ActionRect(key)
					clickFileOperation(app, x+w/2, y)
				} else {
					fileOperationKey(app, key)
				}
				wantPage := "fileOperationError"
				if key == tcell.KeyF4 {
					wantPage = viewerDialogPage
				}
				if page, _ := app.pages.GetFrontPage(); page != wantPage {
					t.Fatalf("key %v, mouse %v opened %q, want %q", key, mouse, page, wantPage)
				}
				app.pages.Draw(screen)
				if got := operationDialogText(app, screen); !strings.Contains(strings.ReplaceAll(got, "- ", "-"), "read-only") {
					t.Fatalf("key %v, mouse %v showed %q", key, mouse, got)
				}
				fileOperationKey(app, tcell.KeyEscape)
				if page, _ := app.pages.GetFrontPage(); page != mainPage || app.tviewApp.GetFocus() != pane {
					t.Fatalf("dismissing key %v error did not restore the active pane", key)
				}
			}
		}
	}
	assertOperationFile(t, filepath.Join(root, "marker"), "export")
	assertOperationFile(t, filepath.Join(left, "left-entry"), "fixture")
	assertOperationFile(t, filepath.Join(right, "right-entry"), "fixture")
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
