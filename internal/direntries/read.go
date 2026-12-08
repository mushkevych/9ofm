package direntries

import (
	"io/fs"
	"path"
)

type Reader interface {
	Lstat(string) (fs.FileInfo, error)
	ReadDir(string) ([]fs.DirEntry, error)
}

type Entry struct {
	Name string
	Info fs.FileInfo
}

// Read resolves duplicate names in a union through the directory reader.
func Read(fsys Reader, dir string) ([]Entry, error) {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := make([]Entry, 0, len(entries))
	for i := 0; i < len(entries); {
		entry := entries[i]
		name := entry.Name()
		i++
		var info fs.FileInfo
		if i < len(entries) && entries[i].Name() == name {
			// A union can list a name more than once. Resolve it through the namespace.
			for i < len(entries) && entries[i].Name() == name {
				i++
			}
			info, err = fsys.Lstat(path.Join(dir, name))
		} else {
			info, err = entry.Info()
		}
		if err != nil {
			return nil, err
		}
		result = append(result, Entry{name, info})
	}
	return result, nil
}
