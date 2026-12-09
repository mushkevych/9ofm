package commander

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/mushkevych/9ofm/commander/model"
	"github.com/mushkevych/9ofm/internal/exportregistry"
)

const namespaceHelperArg = "--9ofm-namespace-helper"
const exportTimeout = 10 * time.Second

type exportRequest struct {
	Path      string
	List      bool
	ReadLimit int64
}

type exportReply struct {
	Entries         []exportMetadata
	Data            []byte
	Error           string
	PathUnavailable bool
}

type exportMetadata struct {
	Dir      syscall.Dir
	FileMode fs.FileMode
}

func (m exportMetadata) Name() string       { return m.Dir.Name }
func (m exportMetadata) Size() int64        { return m.Dir.Length }
func (m exportMetadata) Mode() fs.FileMode  { return m.FileMode }
func (m exportMetadata) IsDir() bool        { return m.FileMode.IsDir() }
func (m exportMetadata) ModTime() time.Time { return time.Unix(int64(m.Dir.Mtime), 0) }
func (m exportMetadata) Sys() any           { return &m.Dir }

type namespaceExport struct {
	cmd            *exec.Cmd
	in             *json.Encoder
	out            *json.Decoder
	mount          string
	closeOnce      sync.Once
	closed         chan struct{}
	done           chan struct{}
	exchangeGate   chan struct{}
	timeout        time.Duration
	onAvailability func(error)
	unavailable    atomic.Bool
}

func startNamespaceExport(service string, expected exportregistry.Service) (*namespaceExport, error) {
	if !exportregistry.ServicePath(service) {
		return nil, fmt.Errorf("enter a service path of the form /srv/name")
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	mount, err := os.MkdirTemp("", "9ofm-namespace-")
	if err != nil {
		return nil, err
	}
	identity, err := json.Marshal(expected)
	if err != nil {
		_ = os.Remove(mount)
		return nil, err
	}
	cmd := exec.Command(executable, namespaceHelperArg, service, mount, string(identity))
	cmd.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG | syscall.RFNOTEG}
	in, err := cmd.StdinPipe()
	if err != nil {
		os.Remove(mount)
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		os.Remove(mount)
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		in.Close()
		out.Close()
		os.Remove(mount)
		return nil, err
	}
	return &namespaceExport{cmd: cmd, in: json.NewEncoder(in), out: json.NewDecoder(out), mount: mount, closed: make(chan struct{}), done: make(chan struct{}), exchangeGate: make(chan struct{}, 1), timeout: exportTimeout}, nil
}

func killNamespaceGroup(process *os.Process) {
	file, err := os.OpenFile(fmt.Sprintf("/proc/%d/notepg", process.Pid), os.O_WRONLY, 0)
	if err == nil {
		_, err = file.WriteString("kill")
		_ = file.Close()
	}
	if err != nil {
		_ = process.Kill()
	}
}

func (e *namespaceExport) Close() {
	e.closeOnce.Do(func() {
		close(e.closed)
		go func() {
			defer close(e.done)
			killNamespaceGroup(e.cmd.Process)
			_ = e.cmd.Wait()
			_ = os.Remove(e.mount)
		}()
	})
}

// A native mount can remain blocked after a server stops responding. Keep pipe
// I/O separate from the caller so closing the session always releases the UI.
func (e *namespaceExport) exchange(request *exportRequest) (exportReply, error) {
	type result struct {
		reply exportReply
		err   error
	}
	select {
	case <-e.closed:
		return exportReply{}, errors.New("9P export is closed")
	case e.exchangeGate <- struct{}{}:
	}
	defer func() { <-e.exchangeGate }()
	select {
	case <-e.closed:
		return exportReply{}, errors.New("9P export is closed")
	default:
	}
	replies := make(chan result, 1)
	go func() {
		var r result
		if request != nil {
			r.err = e.in.Encode(*request)
		}
		if r.err == nil {
			r.err = e.out.Decode(&r.reply)
		}
		replies <- r
	}()

	timer := time.NewTimer(e.timeout)
	defer timer.Stop()
	select {
	case r := <-replies:
		select {
		case <-e.closed:
			return exportReply{}, errors.New("9P export is closed")
		default:
		}
		if r.err != nil {
			e.Close()
			return r.reply, fmt.Errorf("9P export disconnected: %w", r.err)
		}
		if r.reply.Error != "" {
			if r.reply.PathUnavailable {
				return r.reply, fmt.Errorf("%s: %w", r.reply.Error, errExportPathUnavailable)
			}
			return r.reply, errors.New(r.reply.Error)
		}
		return r.reply, nil
	case <-e.closed:
		return exportReply{}, errors.New("9P export is closed")
	case <-timer.C:
		e.Close()
		return exportReply{}, errors.New("9P export timed out")
	}
}

func (e *namespaceExport) receive() (exportReply, error) {
	return e.exchange(nil)
}

func (e *namespaceExport) request(name string, list bool) ([]exportMetadata, error) {
	reply, err := e.exchange(&exportRequest{Path: name, List: list})
	if name == "." || !errors.Is(err, errExportPathUnavailable) {
		e.reportAvailability(err)
	}
	return reply.Entries, err
}

func (e *namespaceExport) reportAvailability(err error) {
	if e.onAvailability != nil && e.unavailable.Swap(err != nil) != (err != nil) {
		e.onAvailability(err)
	}
}

func (e *namespaceExport) ReadViewerFile(name string, limit int64) ([]byte, error) {
	if err := checkExportViewerLimit(limit); err != nil {
		return nil, err
	}
	reply, err := e.exchange(&exportRequest{Path: name, ReadLimit: limit})
	if err != nil {
		select {
		case <-e.closed:
			e.reportAvailability(err)
		default:
		}
	}
	return reply.Data, err
}

func (e *namespaceExport) Stat(name string) (fs.FileInfo, error) {
	entries, err := e.request(name, false)
	if err != nil {
		return nil, err
	}
	if len(entries) != 1 {
		return nil, errors.New("invalid namespace stat response")
	}
	return entries[0], nil
}

func (e *namespaceExport) Lstat(name string) (fs.FileInfo, error) {
	return e.Stat(name)
}

func (e *namespaceExport) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := e.request(name, true)
	if err != nil {
		return nil, err
	}
	result := make([]fs.DirEntry, len(entries))
	for i, entry := range entries {
		result[i] = fs.FileInfoToDirEntry(entry)
	}
	return result, nil
}

func inspectNamespaceService(endpoint string, expected exportregistry.Service) error {
	current, err := exportregistry.InspectService(endpoint)
	if err != nil {
		return err
	}
	if current != expected {
		return fmt.Errorf("service %s changed during attachment", endpoint)
	}
	return nil
}

func mountNamespaceService(endpoint, mount string, expected exportregistry.Service) error {
	if err := inspectNamespaceService(endpoint, expected); err != nil {
		return err
	}
	fd, err := syscall.Open(endpoint, syscall.O_RDWR|syscall.O_CLOEXEC)
	if err != nil {
		return err
	}
	// Opening /srv returns the posted transport, whose stat does not identify
	// the registry entry. Recheck the entry before handing the transport to mount.
	err = inspectNamespaceService(endpoint, expected)
	if err == nil {
		err = syscall.Mount(fd, -1, mount, syscall.MREPL, "")
	}
	if err != nil {
		_ = syscall.Close(fd)
	}
	return err
}

func RunNamespaceHelper(args []string) bool {
	if len(args) != 4 || args[0] != namespaceHelperArg || !exportregistry.ServicePath(args[1]) {
		return false
	}
	encoder := json.NewEncoder(os.Stdout)
	var expected exportregistry.Service
	err := json.Unmarshal([]byte(args[3]), &expected)
	if err == nil {
		err = mountNamespaceService(args[1], args[2], expected)
	}
	if err != nil {
		_ = encoder.Encode(exportReply{Error: fmt.Sprintf("mount %s: %v", args[1], err)})
		return true
	}
	serveNamespaceExport(os.DirFS(args[2]), os.Stdin, encoder)
	return true
}

func readNamespaceFile(root fs.FS, name string, limit int64) ([]byte, error) {
	prefix := os.Getenv("9OFM_EXPORT_VIEW_PREFIX")
	if prefix != "" && prefix != "/" {
		relative, absolute := strings.CutPrefix(prefix, "/")
		if !absolute || relative == "." || !fs.ValidPath(relative) {
			return nil, errors.New("9OFM_EXPORT_VIEW_PREFIX must be a clean absolute export path")
		}
		if name != relative && !strings.HasPrefix(name, relative+"/") {
			return nil, fmt.Errorf("export file contents are restricted to %s", prefix)
		}
	}
	for component := range strings.SplitSeq(name, "/") {
		switch component {
		case "dev", "proc", "net", "net.alt", "srv", "env", "fd", "ctl", "cons", "consctl", "wctl", "event":
			return nil, fmt.Errorf("viewing export contents through %q is disabled", component)
		}
	}
	if err := checkExportViewerLimit(limit); err != nil {
		return nil, err
	}
	info, err := fs.Stat(root, name)
	if err != nil {
		return nil, err
	}
	if info.Mode()&(fs.ModeAppend|fs.ModeExclusive|fs.ModeTemporary) != 0 {
		return nil, errors.New("special export files cannot be opened")
	}
	return model.ReadViewerFile(root, name, limit)
}

func checkExportViewerLimit(limit int64) error {
	if limit <= 0 || limit > model.DefaultViewerLimit {
		return fmt.Errorf("export viewer limit must be between 1 and %d bytes", model.DefaultViewerLimit)
	}
	return nil
}

func serveNamespaceExport(root fs.FS, input io.Reader, output *json.Encoder) {
	if output.Encode(exportReply{}) != nil {
		return
	}
	decoder := json.NewDecoder(input)
	for {
		var request exportRequest
		if decoder.Decode(&request) != nil {
			return
		}
		var reply exportReply
		var err error
		switch {
		case !fs.ValidPath(request.Path) || (request.List && request.ReadLimit != 0):
			err = errors.New("invalid export request")
		case request.ReadLimit != 0:
			reply.Data, err = readNamespaceFile(root, request.Path, request.ReadLimit)
		default:
			reply.Entries, err = exportDirectory(root, request)
		}
		if err != nil {
			reply.Error = err.Error()
			var native syscall.ErrorString
			reply.PathUnavailable = errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) ||
				(errors.As(err, &native) && strings.HasPrefix(native.Error(), syscall.ENOTDIR.Error()))
		}
		if output.Encode(reply) != nil {
			return
		}
	}
}

func exportDirectory(root fs.FS, request exportRequest) ([]exportMetadata, error) {
	metadata := func(info fs.FileInfo, name string) exportMetadata {
		dir := *info.Sys().(*syscall.Dir)
		dir.Name = name
		return exportMetadata{Dir: dir, FileMode: info.Mode()}
	}
	if !request.List {
		info, err := fs.Stat(root, request.Path)
		if err != nil {
			return nil, err
		}
		return []exportMetadata{metadata(info, filepath.Base(request.Path))}, nil
	}
	entries, err := fs.ReadDir(root, request.Path)
	if err != nil {
		return nil, err
	}
	result := make([]exportMetadata, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		result = append(result, metadata(info, entry.Name()))
	}
	return result, nil
}
