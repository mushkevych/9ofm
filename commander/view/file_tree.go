package view

import (
	"fmt"
	"strings"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/commander/system"
)

// FileTreeView holds a directory model and its diff visibility settings.
type FileTreeView struct {
	ModelTree *model.FileTreeModel

	HiddenDiffTypes []bool
}

// NewFileTreeView initializes diff visibility from the configured defaults.
func NewFileTreeView(tree *model.FileTreeModel) (treeViewModel *FileTreeView, err error) {
	treeViewModel = new(FileTreeView)

	treeViewModel.ModelTree = tree
	treeViewModel.HiddenDiffTypes = make([]bool, 4)

	hiddenTypes := system.Config.GetStringSlice("diff.hide", ",")
	for _, hType := range hiddenTypes {
		switch t := strings.ToLower(hType); t {
		case "added":
			treeViewModel.HiddenDiffTypes[model.Added] = true
		case "removed":
			treeViewModel.HiddenDiffTypes[model.Removed] = true
		case "modified":
			treeViewModel.HiddenDiffTypes[model.Modified] = true
		case "unmodified":
			treeViewModel.HiddenDiffTypes[model.Unmodified] = true
		default:
			return nil, fmt.Errorf("unknown diff.hide value: %s", t)
		}
	}

	return treeViewModel, nil
}

// ToggleShowDiffType flips the hidden flag for the given diff type.
func (v *FileTreeView) ToggleShowDiffType(diffType model.DiffType) {
	v.HiddenDiffTypes[diffType] = !v.HiddenDiffTypes[diffType]
}
