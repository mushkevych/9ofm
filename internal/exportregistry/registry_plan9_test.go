package exportregistry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverRegistrations(t *testing.T) {
	directory := t.TempDir()
	pid := os.Getpid()
	name := fmt.Sprintf("9ofm-registry-test-%d", pid)
	endpoint := "/srv/" + name
	post := func() *os.File {
		t.Helper()
		service, err := os.OpenFile(endpoint, os.O_CREATE|os.O_EXCL|os.O_WRONLY|RemoveOnClose, 0600)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { service.Close() })
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		t.Cleanup(func() { writer.Close() })
		if _, err := fmt.Fprint(service, reader.Fd()); err != nil {
			t.Fatal(err)
		}
		return service
	}
	service := post()
	registration, err := register(directory, endpoint, "/first root", pid, 123)
	if err != nil {
		t.Fatal(err)
	}
	defer registration.Close()
	path := filepath.Join(directory, prefix+name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var original Record
	if err := json.Unmarshal(data, &original); err != nil {
		t.Fatal(err)
	}
	assertCount := func(count int) {
		t.Helper()
		records, err := discover(context.Background(), directory)
		if err != nil || len(records) != count {
			t.Fatalf("discover = %+v, %v, want %d records", records, err, count)
		}
		if count == 1 && records[0] != original {
			t.Fatalf("record = %+v, want %+v", records[0], original)
		}
	}
	assertCount(1)
	if _, err := register(directory, endpoint, "/other", pid, 456); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("duplicate registration = %v", err)
	}
	assertCount(1)

	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); !os.IsPermission(err) {
		t.Fatalf("unreadable registration = %v", err)
	}
	assertCount(0)
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	assertCount(0)
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	for _, payload := range [][]byte{[]byte("{"), make([]byte, maxRecord+1), append(append([]byte{}, data...), []byte("{}")...)} {
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		assertCount(0)
	}
	for _, change := range []func(*Record){
		func(r *Record) { r.PublisherQid++ },
		func(r *Record) { r.PublisherUser += "-other" },
		func(r *Record) { r.ReadOnly = false },
	} {
		record := original
		change(&record)
		payload, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		assertCount(0)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	assertCount(1)
	service.Close()
	assertCount(0)
	post()
	assertCount(0) // Reusing the endpoint name leaves the old record stale.

	if err := registration.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("closed registration left %s: %v", path, err)
	}
	if err := os.Chmod(directory, 0500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(directory, 0700)
	if _, err := register(directory, endpoint, "/first", pid, 123); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("denied registration = %v", err)
	}
}
