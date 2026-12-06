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
	"syscall"
	"time"

	"github.com/mushkevych/9ofm/commander/model"
)

const namespaceHelperArg = "--9ofm-namespace-helper"
const exportTimeout = 10 * time.Second

type exportRequest struct {
	Path      string
	List      bool
	ReadLimit int64
}

type exportReply struct {
	Entries []exportMetadata
	Data    []byte
	Error   string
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

func exportServicePath(service string) bool {
	name, ok := strings.CutPrefix(service, "/srv/")
	return ok && name != "." && !strings.Contains(name, "/") && fs.ValidPath(name)
}

type namespaceExport struct {
	cmd       *exec.Cmd
	in        *json.Encoder
	out       *json.Decoder
	mount     string
	closeOnce sync.Once
	closed    chan struct{}
	onFailure func(error)
}

func startNamespaceExport(service string) (*namespaceExport, error) {
	if !exportServicePath(service) {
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
	cmd := exec.Command(executable, namespaceHelperArg, service, mount)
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
	return &namespaceExport{cmd: cmd, in: json.NewEncoder(in), out: json.NewDecoder(out), mount: mount, closed: make(chan struct{})}, nil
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
		killNamespaceGroup(e.cmd.Process)
		_ = os.Remove(e.mount)
		go func() { _ = e.cmd.Wait() }()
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

	timer := time.NewTimer(exportTimeout)
	defer timer.Stop()
	select {
	case r := <-replies:
		if r.err != nil {
			e.Close()
			return r.reply, fmt.Errorf("9P export disconnected: %w", r.err)
		}
		if r.reply.Error != "" {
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
	if err != nil && e.onFailure != nil {
		e.onFailure(err)
	}
	return reply.Entries, err
}

func (e *namespaceExport) ReadViewerFile(name string, limit int64) ([]byte, error) {
	reply, err := e.exchange(&exportRequest{Path: name, ReadLimit: limit})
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

func RunNamespaceHelper(args []string) bool {
	if len(args) != 3 || args[0] != namespaceHelperArg || !exportServicePath(args[1]) {
		return false
	}
	encoder := json.NewEncoder(os.Stdout)
	fd, err := syscall.Open(args[1], syscall.O_RDWR)
	if err == nil {
		// Mount consumes the service descriptor on success.
		err = syscall.Mount(fd, -1, args[2], syscall.MREPL, "")
		if err != nil {
			_ = syscall.Close(fd)
		}
	}
	if err != nil {
		_ = encoder.Encode(exportReply{Error: fmt.Sprintf("mount %s: %v", args[1], err)})
		return true
	}
	serveNamespaceExport(os.DirFS(args[2]), os.Stdin, encoder)
	return true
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
		if request.ReadLimit != 0 {
			reply.Data, err = model.ReadViewerFile(root, request.Path, request.ReadLimit)
		} else {
			reply.Entries, err = exportDirectory(root, request)
		}
		if err != nil {
			reply.Error = err.Error()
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
