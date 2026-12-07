package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type endpointNotice chan string

func (n endpointNotice) Write(data []byte) (int, error) {
	n <- strings.TrimSpace(string(data))
	return len(data), nil
}

func TestPublishReadOnlyExports(t *testing.T) {
	var endpoints []string
	var mounts []string
	for i, content := range []string{"first", "second"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "marker"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("9ofm-test-%d-%d", os.Getpid(), i)
		ctx, cancel := context.WithCancel(context.Background())
		notice, done := make(endpointNotice, 1), make(chan error, 1)
		go func() { done <- publish(ctx, name, root, false, notice) }()
		endpoint := "/srv/" + name
		t.Cleanup(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(5 * time.Second):
				t.Error("publisher did not stop")
			}
			if _, err := os.Stat(endpoint); !os.IsNotExist(err) {
				t.Errorf("stopped publisher left %s: %v", endpoint, err)
			}
		})
		select {
		case got := <-notice:
			if got != endpoint {
				t.Fatalf("endpoint = %q, want %q", got, endpoint)
			}
		case err := <-done:
			done <- err
			t.Fatalf("publisher exited before posting: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("publisher did not announce the endpoint")
		}
		if _, err := os.Stat(endpoint); err != nil {
			t.Fatal(err)
		}
		if err := publish(ctx, name, root, false, io.Discard); err == nil || !strings.Contains(err.Error(), "reserve") {
			t.Fatalf("duplicate publication returned %v", err)
		}
		endpoints = append(endpoints, endpoint)
		mounts = append(mounts, t.TempDir())
	}

	for i, endpoint := range endpoints {
		mount := mounts[i]
		file, err := os.OpenFile(endpoint, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = syscall.Mount(int(file.Fd()), -1, mount, syscall.MREPL|syscall.MCREATE, "")
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Unmount("", mount) })
		path := filepath.Join(mount, "marker")
		data, err := os.ReadFile(path)
		if err != nil || string(data) != []string{"first", "second"}[i] {
			t.Fatalf("marker in %s = %q, %v", endpoint, data, err)
		}
		if file, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			file.Close()
			t.Fatal("export allowed write-open")
		}
		if file, err := os.OpenFile(filepath.Join(mount, "new"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600); err == nil {
			file.Close()
			t.Fatal("export allowed creation")
		}
	}
}

func TestExportRoot(t *testing.T) {
	if _, err := exportRoot("/tmp/..", false); err == nil {
		t.Fatal("namespace root accepted without opt-in")
	}
	if got, err := exportRoot("/", true); err != nil || got != "/" {
		t.Fatalf("explicit root = %q, %v", got, err)
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(root, 0700)
	if err := publish(context.Background(), "9ofm-denied", root, false, io.Discard); !os.IsPermission(err) {
		t.Fatalf("unreadable root error = %v, want permission denied", err)
	}
}
