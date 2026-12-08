package fileops

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type replaceJournal struct {
	path, id string
	info     os.FileInfo
}

type journalEvent struct {
	Operation string         `json:"operation"`
	Time      time.Time      `json:"time"`
	Phase     string         `json:"phase"`
	Path      string         `json:"path,omitempty"`
	Entries   []journalEntry `json:"entries,omitempty"`
}

type journalEntry struct {
	Path string `json:"path"`
	Stat string `json:"native_stat"`
}

// RecoveryDirectory resolves the shared replacement journal location.
func RecoveryDirectory() (string, error) {
	if directory := os.Getenv("9OFM_RECOVERY_DIR"); directory != "" {
		return directory, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".9ofm", "recovery"), nil
}

func newReplaceJournal(directory string, x replacement) (replaceJournal, error) {
	if !filepath.IsAbs(directory) {
		return replaceJournal{}, errors.New("replacement requires an absolute recovery directory")
	}
	// The journal directory must be outside the affected entries.
	if err := os.MkdirAll(directory, 0700); err != nil {
		return replaceJournal{}, err
	}
	dir, err := os.Lstat(directory)
	if err != nil {
		return replaceJournal{}, err
	}
	if !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return replaceJournal{}, fmt.Errorf("recovery directory %q must be private", directory)
	}
	id := rand.Text()
	path := filepath.Join(directory, "replace-"+id+".jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return replaceJournal{}, err
	}
	info, statErr := file.Stat()
	var writeErr error
	if statErr == nil {
		event := journalEvent{Operation: id, Time: time.Now(), Phase: "prepared"}
		for _, entry := range []*copyArtifact{x.from, x.to, x.old, x.incoming} {
			event.Entries = append(event.Entries, journalEntry{entry.path, fmt.Sprintf("%+v", entry.info.Sys())})
		}
		event.Entries = append(event.Entries, journalEntry{x.request.Source, fmt.Sprintf("%+v", x.request.ExpectedSource.Sys())})
		writeErr = json.NewEncoder(file).Encode(event)
	}
	if err := errors.Join(statErr, writeErr, file.Close()); err != nil {
		return replaceJournal{}, fmt.Errorf("initialize recovery record %q: %w", path, err)
	}
	return replaceJournal{path, id, info}, nil
}

// Close each event before the next mutation. This does not imply power-loss
// durability on 9P or make a record safe to replay in another namespace.
func (j replaceJournal) append(phase, path string) error {
	file, err := os.OpenFile(j.path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err == nil && !os.SameFile(info, j.info) {
		err = fmt.Errorf("recovery record %q was replaced", j.path)
	}
	if err == nil {
		err = json.NewEncoder(file).Encode(journalEvent{Operation: j.id, Time: time.Now(), Phase: phase, Path: path})
	}
	return errors.Join(err, file.Close())
}

func (j replaceJournal) remove() error {
	if err := checkSource(j.path, j.info, os.Lstat); err != nil {
		return err
	}
	return os.Remove(j.path)
}
