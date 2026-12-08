package commander

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/view"
	"github.com/mushkevych/9ofm/internal/exportregistry"
)

var errExportPathUnavailable = errors.New("export path unavailable")

type namespaceHistoryEntry struct {
	service exportregistry.Service
	paths   [2]string
}

func (entry namespaceHistoryEntry) pathsFor(service exportregistry.Service) [2]string {
	if entry.service != service || entry.paths[0] == "" || entry.paths[1] == "" {
		return [2]string{"/", "/"}
	}
	return entry.paths
}

func loadExportPaneViews(filesystem model.FilesystemSession, paths [2]string) ([2]*view.FileTreeView, [2]bool, error) {
	var views [2]*view.FileTreeView
	var fallback [2]bool
	for i, path := range paths {
		pane, err := loadPaneView(filesystem, path)
		if err != nil && path != "/" && (errors.Is(err, errExportPathUnavailable) ||
			errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, model.ErrNotDirectory)) {
			fallback[i] = true
			pane, err = loadPaneView(filesystem, "/")
		}
		if err != nil {
			return views, fallback, fmt.Errorf("panel %c: %w", 'A'+i, err)
		}
		views[i] = pane
	}
	return views, fallback, nil
}
