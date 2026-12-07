package commander

import (
	"fmt"

	tview "codeberg.org/tslocum/cview"
	"github.com/gdamore/tcell/v3"
	"github.com/mushkevych/9ofm/commander/controller"
	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"

	log "github.com/sirupsen/logrus"
)

const (
	mainPage      = "mainLayout"
	namespacePage = "namespace"
)

type Application struct {
	tviewApp        *tview.Application
	AlphaPanel      *controller.FilePanelController
	BetaPanel       *controller.FilePanelController
	BottomRow       *controller.FxxController
	flexLayout      *tview.Flex
	pages           *tview.Pages
	namespaceKey    func(*tcell.EventKey) bool
	closeNamespace  func()
	activeFilePanel *controller.FilePanelController
	editorFile      *model.EditorFile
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
	pages := tview.NewPages()
	application := &Application{
		tviewApp:   tviewApp,
		AlphaPanel: controller.NewFilePanelController("alphaFilePanel"),
		BetaPanel:  controller.NewFilePanelController("betaFilePanel"),
		BottomRow:  controller.NewFxxController(tviewApp, pages),
		flexLayout: tview.NewFlex(),
		pages:      pages,
	}

	if err := application.switchFilesystem(model.NewLocalFilesystemSession(), alphaRoot, betaRoot); err != nil {
		return nil, err
	}

	return application, nil
}

func (app *Application) switchFilesystem(filesystem model.FilesystemSession, alphaRoot, betaRoot string) error {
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

func (app *Application) installFilesystem(filesystem model.FilesystemSession, views [2]*view.FileTreeView) {
	for i, panel := range [...]*controller.FilePanelController{app.AlphaPanel, app.BetaPanel} {
		panel.InstallFilesystem(filesystem, views[i])
	}
}

func (app *Application) Close() {
	if app.editorFile != nil {
		if err := app.editorFile.Close(); err != nil {
			log.WithError(err).Error("close editor directory")
		}
		app.editorFile = nil
	}
	if app.closeNamespace != nil {
		app.closeNamespace()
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
	app.flexLayout.AddItem(app.BottomRow.GraphicElement(), 1, 1, false)

	app.pages.AddPage(mainPage, app.flexLayout, true, true)
	app.tviewApp.SetRoot(app.pages, true)
	app.tviewApp.EnableMouse(true)

	app.activeFilePanel = app.AlphaPanel
	app.tviewApp.SetAfterFocusFunc(func(focus tview.Primitive) {
		switch focus {
		case app.AlphaPanel.GraphicElement():
			app.activeFilePanel = app.AlphaPanel
		case app.BetaPanel.GraphicElement():
			app.activeFilePanel = app.BetaPanel
		}
	})
	app.BottomRow.SetFileActions(app.openFileViewer, app.openFileEditor)
	app.tviewApp.SetFocus(app.AlphaPanel.GraphicElement())
	app.BottomRow.SetFilePanels(app.AlphaPanel, app.BetaPanel)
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
		name, _ := app.pages.GetFrontPage()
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
		if app.namespaceKey != nil && app.namespaceKey(event) {
			return nil
		}
		if name == namespacePage {
			return event
		}
		var err error
		switch event.Key() {
		case tcell.KeyF3, tcell.KeyF4:
			if name == mainPage {
				app.openSelectedText(event.Key() == tcell.KeyF4)
				return nil
			}
		case tcell.KeyCtrlE:
			if name == mainPage {
				app.openEditorPreview()
				return nil
			}
		case tcell.KeyTab:
			err = app.ToggleActiveFilePanel()
		default:
			// adding F1-F12 key hook to the global keymaps
			fxxEventHandler := app.BottomRow.GraphicElement().GetInputCapture()
			fxxEventHandler(event)
		}

		if err != nil {
			log.WithError(err)
		}
		return event
	})
	return nil
}

// ToggleActiveFilePanel switches between the two file panels
func (app *Application) ToggleActiveFilePanel() (err error) {
	v := app.tviewApp.GetFocus()
	if v == nil || v == app.AlphaPanel.GraphicElement() {
		app.BottomRow.SetFilePanels(app.BetaPanel, app.AlphaPanel)
		app.tviewApp.SetFocus(app.BetaPanel.GraphicElement())
	} else {
		app.BottomRow.SetFilePanels(app.AlphaPanel, app.BetaPanel)
		app.tviewApp.SetFocus(app.AlphaPanel.GraphicElement())
	}

	return app.Render()
}
