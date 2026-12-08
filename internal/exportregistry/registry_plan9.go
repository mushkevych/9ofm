package exportregistry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	directory     = "/tmp"
	prefix        = "9ofm-export-registration-"
	maxRecord     = 4096
	RemoveOnClose = 0x40 // Plan 9 ORCLOSE.
)

type Record struct {
	Version       int       `json:"version"`
	Endpoint      string    `json:"endpoint"`
	PublisherPID  int       `json:"publisher_pid"`
	PublisherQid  uint64    `json:"publisher_qid,omitempty"`
	PublisherUser string    `json:"publisher_user"`
	TargetPID     int       `json:"target_pid"`
	Root          string    `json:"root"`
	Created       time.Time `json:"created"`
	Lifetime      string    `json:"lifetime"`
	ReadOnly      bool      `json:"read_only"`
	ServiceQid    uint64    `json:"service_qid"`
}

func ServicePath(path string) bool {
	name, ok := strings.CutPrefix(path, "/srv/")
	return ok && name != "." && fs.ValidPath(name) && !strings.Contains(name, "/") &&
		strings.TrimSpace(name) == name && safeText(name)
}

func safeText(text string) bool {
	return text != "" && utf8.ValidString(text) &&
		strings.IndexFunc(text, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
		}) < 0
}

func Register(endpoint, root string, publisherPID, targetPID int) (*os.File, error) {
	return register(directory, endpoint, root, publisherPID, targetPID)
}

func register(dir, endpoint, root string, publisherPID, targetPID int) (*os.File, error) {
	service, err := serviceInfo(endpoint, true)
	if err != nil {
		return nil, err
	}
	record := Record{
		Version: 1, Endpoint: endpoint, PublisherPID: publisherPID, PublisherUser: service.Uid,
		TargetPID: targetPID, Root: root, Created: time.Now().UTC(), Lifetime: "publisher",
		ReadOnly: true, ServiceQid: service.Qid.Path,
	}
	publisher, err := publisherInfo(publisherPID, service.Uid)
	if err != nil {
		return nil, err
	}
	record.PublisherQid = publisher.Qid.Path
	data, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	if len(data) > maxRecord || !record.valid(filepath.Base(endpoint)) {
		return nil, fmt.Errorf("invalid export registration metadata")
	}

	path := filepath.Join(dir, prefix+filepath.Base(endpoint))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_CLOEXEC|RemoveOnClose, 0600)
	if err != nil {
		return nil, fmt.Errorf("reserve registration %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return nil, fmt.Errorf("write registration %s: %w", path, err)
	}
	return file, nil
}

func (r Record) valid(name string) bool {
	return r.Version == 1 && ServicePath(r.Endpoint) && r.Endpoint == "/srv/"+name &&
		r.PublisherPID > 0 && safeText(r.PublisherUser) && r.TargetPID > 0 &&
		safeText(r.Root) && filepath.IsAbs(r.Root) && filepath.Clean(r.Root) == r.Root &&
		!r.Created.IsZero() && r.Lifetime == "publisher" && r.ReadOnly
}

// Service identifies the native registry entry, not the 9P server behind it.
type Service struct {
	Device uint32
	Qid    syscall.Qid
	Owner  string
	Mode   uint32
}

func InspectService(endpoint string) (Service, error) {
	dir, err := serviceInfo(endpoint, false)
	if err != nil {
		return Service{}, err
	}
	return Service{Device: dir.Dev, Qid: dir.Qid, Owner: dir.Uid, Mode: dir.Mode}, nil
}

func publisherInfo(pid int, owner string) (*syscall.Dir, error) {
	info, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	if err != nil {
		return nil, fmt.Errorf("publisher PID %d: %w", pid, err)
	}
	dir := info.Sys().(*syscall.Dir)
	if dir.Type != 'p' || !info.IsDir() || dir.Uid != owner {
		return nil, fmt.Errorf("publisher PID %d does not match service owner", pid)
	}
	return dir, nil
}

func Validate(record Record, service Service) error {
	name := filepath.Base(record.Endpoint)
	entry, err := os.Stat(filepath.Join(directory, prefix+name))
	if err != nil {
		return fmt.Errorf("recheck export registration: %w", err)
	}
	current, ok := readRecord(directory, fs.FileInfoToDirEntry(entry), name)
	if !ok || current != record || service.Owner != record.PublisherUser || service.Qid.Path != record.ServiceQid {
		return fmt.Errorf("export registration changed or is unavailable")
	}
	return nil
}

func serviceInfo(endpoint string, ownerOnly bool) (*syscall.Dir, error) {
	if !ServicePath(endpoint) {
		return nil, fmt.Errorf("invalid service path")
	}
	info, err := os.Stat(endpoint)
	if err != nil {
		return nil, err
	}
	dir := info.Sys().(*syscall.Dir)
	if dir.Type != 's' || info.IsDir() || (ownerOnly && info.Mode().Perm() != 0600) {
		return nil, fmt.Errorf("unexpected Plan 9 service metadata at %s", endpoint)
	}
	return dir, nil
}

func Discover(ctx context.Context) ([]Record, error) {
	return discover(ctx, directory)
}

func discover(ctx context.Context, dir string) ([]Record, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var records []Record
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name, ok := strings.CutPrefix(entry.Name(), prefix)
		if !ok || !ServicePath("/srv/"+name) {
			continue
		}
		if record, ok := readRecord(dir, entry, name); ok {
			records = append(records, record)
		}
	}
	return records, nil
}

func privateRecord(info fs.FileInfo) bool {
	return info.Mode() == 0600 && info.Size() > 0 && info.Size() <= maxRecord
}

func readRecord(dir string, entry fs.DirEntry, name string) (Record, bool) {
	var record Record
	info, err := entry.Info()
	if err != nil || !privateRecord(info) {
		return record, false
	}
	file, err := os.Open(filepath.Join(dir, entry.Name()))
	if err != nil {
		return record, false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !privateRecord(opened) {
		return record, false
	}
	data, err := io.ReadAll(io.LimitReader(file, maxRecord+1))
	if err != nil || len(data) > maxRecord || !utf8.Valid(data) ||
		json.Unmarshal(data, &record) != nil || !record.valid(name) {
		return record, false
	}
	service, err := serviceInfo(record.Endpoint, true)
	if err != nil || service.Qid.Path != record.ServiceQid || service.Uid != record.PublisherUser ||
		opened.Sys().(*syscall.Dir).Uid != service.Uid {
		return record, false
	}
	publisher, err := publisherInfo(record.PublisherPID, service.Uid)
	return record, err == nil && (record.PublisherQid == 0 || record.PublisherQid == publisher.Qid.Path)
}
