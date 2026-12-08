package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mushkevych/9ofm/internal/exportregistry"
)

type endpointNotice chan string

func (n endpointNotice) Write(data []byte) (int, error) {
	n <- strings.TrimSpace(string(data))
	return len(data), nil
}

func TestPublishReadOnlyExports(t *testing.T) {
	var endpoints []string
	var mounts []string
	var roots []string
	for i, content := range []string{"first", "second"} {
		root := t.TempDir()
		roots = append(roots, root)
		if err := os.WriteFile(filepath.Join(root, "marker"), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("9ofm-test-%d-%d", publisherPID, i)
		ctx, cancel := context.WithCancel(context.Background())
		notice, done := make(endpointNotice, 1), make(chan error, 1)
		go func() { done <- publish(ctx, name, root, false, publisherPID, notice) }()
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
			records, err := exportregistry.Discover(context.Background())
			if err != nil || slices.ContainsFunc(records, func(r exportregistry.Record) bool { return r.Endpoint == endpoint }) {
				t.Errorf("discover after cleanup of %s: %v, %v", endpoint, records, err)
			}
			registration := filepath.Join("/tmp", "9ofm-export-registration-"+name)
			if _, err := os.Stat(registration); !os.IsNotExist(err) {
				t.Errorf("stopped publisher left %s: %v", registration, err)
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
		if err := publish(ctx, name, root, false, publisherPID, io.Discard); err == nil || !strings.Contains(err.Error(), "reserve") {
			t.Fatalf("duplicate publication returned %v", err)
		}
		endpoints = append(endpoints, endpoint)
		mounts = append(mounts, t.TempDir())
	}

	records, err := exportregistry.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i, endpoint := range endpoints {
		index := slices.IndexFunc(records, func(r exportregistry.Record) bool {
			return r.Endpoint == endpoint && r.Root == roots[i] && r.PublisherPID == publisherPID && r.TargetPID == publisherPID
		})
		if index < 0 {
			t.Fatalf("missing discovery for %s at %s: %+v", endpoint, roots[i], records)
		}
		identity, err := exportregistry.InspectService(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		record := records[index]
		if err := exportregistry.Validate(record, identity); err != nil {
			t.Fatal(err)
		}
		record.Root = "/different-root"
		if err := exportregistry.Validate(record, identity); err == nil {
			t.Fatal("changed registration metadata was accepted")
		}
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
	if err := publish(context.Background(), "9ofm-denied", root, false, publisherPID, io.Discard); !os.IsPermission(err) {
		t.Fatalf("unreadable root error = %v, want permission denied", err)
	}
}
