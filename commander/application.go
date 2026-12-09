package commander

import (
	"fmt"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/filesearch"

	log "github.com/sirupsen/logrus"
)

const (
	mainPage      = "mainLayout"
	namespacePage = "namespace"
)

type Application struct {
	tviewApp        *tview.Application
	theme           view.Theme
	AlphaPanel      *controller.FilePanelController
	BetaPanel       *controller.FilePanelController
	BottomRow       *controller.FxxController
	flexLayout      *fileManagerLayout
	pages           *tview.Pages
	namespaceKey    func(*tcell.EventKey) bool
	closeNamespace  func(<-chan struct{})
	activeFilePanel *controller.FilePanelController
	editorFile      *model.EditorFile
	filesystem      model.FilesystemSession
	searches        *controller.FileSearchController
	fileSearch      fileSearchUI
}

func (app *Application) Renderers() []controller.Renderer {
	return []controller.Renderer{
		app.AlphaPanel,
		app.BetaPanel,
		app.BottomRow,
	}
}

func NewApplication(tviewApp *tview.Application, alphaRoot, betaRoot string) (*Application, error) {
	application, err := buildControllers(tviewApp, alphaRoot, betaRoot)
	if err != nil {
		return nil, err
	}

	err = application.buildLayout()
	if err != nil {
		return nil, err
	}

	err = application.registerGlobalKeymaps()
	if err != nil {
		return nil, err
	}
	return application, nil
}

func buildControllers(tviewApp *tview.Application, alphaRoot, betaRoot string) (*Application, error) {
	theme := view.ThemeFor(tviewApp)
	theme.ApplyDefaults()
	pages := tview.NewPages()
	application := &Application{
		tviewApp:   tviewApp,
		theme:      theme,
		AlphaPanel: controller.NewFilePanelController("alphaFilePanel", theme),
		BetaPanel:  controller.NewFilePanelController("betaFilePanel", theme),
		BottomRow:  controller.NewFxxController(tviewApp, pages),
		flexLayout: &fileManagerLayout{Flex: tview.NewFlex(), theme: theme},
		pages:      pages,
		searches:   controller.NewFileSearchController(func(update func()) { tviewApp.QueueUpdateDraw(update) }),
	}

	if err := application.switchFilesystem(model.NewLocalFilesystemSession(), alphaRoot, betaRoot); err != nil {
		return nil, err
	}

	return application, nil
}

func (app *Application) switchFilesystem(filesystem model.FilesystemSession, alphaRoot, betaRoot string) error {
	if app.BottomRow.BlocksContextChanges() {
		return fmt.Errorf("a file operation is still running")
	}
	views, err := loadPaneViews(filesystem, alphaRoot, betaRoot)
	if err != nil {
		return err
	}
	app.installFilesystem(filesystem, views)
	return nil
}

func loadPaneViews(filesystem model.FilesystemSession, alphaRoot, betaRoot string) ([2]*view.FileTreeView, error) {
	var views [2]*view.FileTreeView
	for i, path := range [...]string{alphaRoot, betaRoot} {
		var err error
		views[i], err = loadPaneView(filesystem, path)
		if err != nil {
			return views, fmt.Errorf("panel %c: %w", 'A'+i, err)
		}
	}
	return views, nil
}

func loadPaneView(filesystem model.FilesystemSession, path string) (*view.FileTreeView, error) {
	tree, err := filesystem.ReadFileTree(path)
	if err != nil {
		return nil, err
	}
	return view.NewFileTreeView(tree)
}

func (app *Application) installFilesystem(filesystem model.FilesystemSession, views [2]*view.FileTreeView) <-chan struct{} {
	var detached <-chan struct{}
	if app.filesystem.ContextID() != filesystem.ContextID() {
		detached = app.searches.Detach(app.filesystem.ContextID())
		app.invalidateFileSearch()
	}
	app.filesystem = filesystem
	for i, panel := range [...]*controller.FilePanelController{app.AlphaPanel, app.BetaPanel} {
		panel.InstallFilesystem(filesystem, views[i])
	}
	return detached
}

func (app *Application) startFileSearch(query filesearch.Query, changed func()) error {
	return app.searches.Start(app.filesystem, app.activeFilePanel.Name(), query, changed)
}

func (app *Application) Run() error {
	app.BottomRow.EnableOperationWorkers()
	return app.tviewApp.Run()
}

func (app *Application) Close() {
	app.BottomRow.StopOperations()
	searchDone := app.searches.Detach(app.filesystem.ContextID())
	app.searches.Close()
	if app.editorFile != nil {
		if err := app.editorFile.Close(); err != nil {
			log.WithError(err).Error("close editor directory")
		}
		app.editorFile = nil
	}
	if app.closeNamespace != nil {
		app.closeNamespace(searchDone)
	}
}

func (app *Application) buildLayout() error {
	app.flexLayout.SetDirection(tview.FlexRow)

	app.addNamespaceHeader()

	// panels
	panels := tview.NewFlex()
	panels.SetDirection(tview.FlexColumn)
	panels.AddItem(app.AlphaPanel.GraphicElement(), 0, 1, false)
	panels.AddItem(app.BetaPanel.GraphicElement(), 0, 1, false)
	app.flexLayout.AddItem(panels, 0, 8, false)

	// bottom row with F1-F12 buttons
	status := tview.NewBox()
	status.SetDrawFunc(func(screen tcell.Screen, x, y, width, height int) (int, int, int, int) {
		_, _, w, h := app.flexLayout.GetRect()
		if view.BelowMinimum(w, h) {
			view.DrawLine(screen, x, y, width, view.SizeWarning, app.theme.Warning)
		} else if app.activeFilePanel != nil {
			view.DrawLine(screen, x, y, width, app.activeFilePanel.SelectionDetails(width), app.theme.StatusLine)
		}
		return x, y, width, height
	})
	app.flexLayout.AddItem(status, 1, 0, false)
	app.flexLayout.AddItem(app.BottomRow.GraphicElement(), 1, 0, false)
	app.flexLayout.exit = view.NewActionBar(app.theme, view.Action{
		Key: tcell.KeyF10, Label: "F10 Exit", ShortLabel: "Exit",
		Run: func() { app.BottomRow.HandleKey(tcell.KeyF10) },
	})

	app.flexLayout.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if name, _ := app.pages.GetFrontPage(); name != mainPage {
			return action, nil
		}
		return action, event
	})
	app.pages.AddPage(mainPage, app.flexLayout, true, true)
	app.tviewApp.SetRoot(app.pages, true)
	app.tviewApp.EnableMouse(true)
	var resizedSincePress bool
	app.tviewApp.SetAfterResizeFunc(func(int, int) { resizedSincePress = true })
	app.tviewApp.SetMouseCapture(func(event *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		switch action {
		case tview.MouseLeftDown:
			resizedSincePress = false
		case tview.MouseLeftClick, tview.MouseLeftDoubleClick:
			if resizedSincePress {
				return nil, action
			}
		}
		return event, action
	})

	app.tviewApp.SetAfterFocusFunc(func(focus tview.Primitive) {
		switch focus {
		case app.AlphaPanel.GraphicElement():
			app.AlphaPanel.SetActive(true)
			app.BetaPanel.SetActive(false)
			app.activeFilePanel = app.AlphaPanel
			app.BottomRow.SetFilePanels(app.AlphaPanel, app.BetaPanel)
		case app.BetaPanel.GraphicElement():
			app.BetaPanel.SetActive(true)
			app.AlphaPanel.SetActive(false)
			app.activeFilePanel = app.BetaPanel
			app.BottomRow.SetFilePanels(app.BetaPanel, app.AlphaPanel)
		}
	})
	app.BottomRow.SetFileActions(app.openFileViewer, app.openFileEditor)
	app.BottomRow.SetMutationGuard(app.guardSearchMutation)
	app.updateSearchActions()
	app.tviewApp.SetFocus(app.AlphaPanel.GraphicElement())
	return nil
}

// Render flushes the state objects to the screen.
func (app *Application) Render() error {
	for _, renderer := range app.Renderers() {
		if renderer.IsVisible() {
			err := renderer.Render()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (app *Application) registerGlobalKeymaps() error {
	app.tviewApp.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		name, front := app.pages.GetFrontPage()
		if !event.Pressed() {
			return nil
		}
		if dialog, ok := front.(*view.Dialog); ok && dialog.BlocksInput(event.Key()) {
			return nil
		}
		if app.BottomRow.BlocksContextChanges() {
			if app.BottomRow.HandleKey(event.Key()) {
				return nil
			}
			return event
		}
		if name == editorPreviewPage || name == fileViewerPage || name == fileEditorPage || name == viewerDialogPage {
			if event.Key() == tcell.KeyCtrlC {
				if name == fileEditorPage {
					if focus := app.tviewApp.GetFocus(); focus != nil {
						if handler := focus.InputHandler(); handler != nil {
							handler(event, app.tviewApp.SetFocus)
						}
					}
				}
				return nil
			}
			return event
		}
		if event.Key() == tcell.KeyF11 && event.Modifiers()&tcell.ModCtrl != 0 {
			switch name {
			case mainPage:
				app.reopenFileSearch()
				return nil
			case fileSearchResultsPage:
				return nil
			}
		}
		if isFileSearchPage(name) {
			if event.Key() == tcell.KeyCtrlC {
				return nil
			}
			return event
		}
		if app.namespaceKey != nil && app.namespaceKey(event) {
			return nil
		}
		if name == namespacePage {
			return event
		}
		if app.BottomRow.HandleKey(event.Key()) {
			return nil
		}
		if name != mainPage {
			return event
		}
		switch event.Key() {
		case tcell.KeyCtrlE:
			app.openEditorPreview()
			return nil
		case tcell.KeyTab:
			if err := app.ToggleActiveFilePanel(); err != nil {
				log.WithError(err).Error("switch file panes")
			}
			return nil
		}

		return event
	})
	return nil
}

// ToggleActiveFilePanel switches between the two file panels
func (app *Application) ToggleActiveFilePanel() (err error) {
	if app.BottomRow.BlocksContextChanges() {
		return fmt.Errorf("a file operation is still running")
	}
	if app.activeFilePanel == app.AlphaPanel {
		app.tviewApp.SetFocus(app.BetaPanel.GraphicElement())
	} else {
		app.tviewApp.SetFocus(app.AlphaPanel.GraphicElement())
	}

	return app.Render()
}
