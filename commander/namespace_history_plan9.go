package commander

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/mushkevych/9ofm/commander/model"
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

func loadExportPaneTrees(filesystem model.FilesystemSession, paths [2]string) ([2]*model.FileTreeModel, [2]bool, error) {
	var trees [2]*model.FileTreeModel
	var fallback [2]bool
	for i, path := range paths {
		pane, err := filesystem.ReadFileTree(path)
		if err != nil && path != "/" && (errors.Is(err, errExportPathUnavailable) ||
			errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, model.ErrNotDirectory)) {
			fallback[i] = true
			pane, err = filesystem.ReadFileTree("/")
		}
		if err != nil {
			return trees, fallback, fmt.Errorf("panel %c: %w", 'A'+i, err)
		}
		trees[i] = pane
	}
	return trees, fallback, nil
}
