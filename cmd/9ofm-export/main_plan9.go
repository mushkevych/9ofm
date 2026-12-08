package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/mushkevych/9ofm/internal/exportregistry"
)

// Plan 9's Go runtime uses several PIDs. Package initialization runs on the startup thread.
var publisherPID = os.Getpid()

func main() {
	allowRoot := flag.Bool("allow-root", false, "allow exporting the whole namespace root")
	targetPID := flag.Int("target-pid", publisherPID, "unverified target PID claim (default: publisher PID)")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: 9ofm-export [-allow-root] [-target-pid pid] name directory")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 || *targetPID <= 0 {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := publish(ctx, flag.Arg(0), flag.Arg(1), *allowRoot, *targetPID, os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "9ofm-export:", err)
		os.Exit(1)
	}
}

func exportRoot(path string, allowRoot bool) (string, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	dir, err := os.Open(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", root)
	}
	if !allowRoot {
		namespaceRoot, err := os.Stat("/")
		if err != nil {
			return "", err
		}
		if root == "/" || os.SameFile(info, namespaceRoot) {
			return "", fmt.Errorf("exporting the namespace root requires -allow-root")
		}
	}
	return root, nil
}

func publish(ctx context.Context, name, path string, allowRoot bool, targetPID int, output io.Writer) error {
	endpoint := "/srv/" + name
	if !exportregistry.ServicePath(endpoint) {
		return fmt.Errorf("expected a single service name under /srv")
	}
	root, err := exportRoot(path, allowRoot)
	if err != nil {
		return err
	}
	registry, err := os.Stat("/srv")
	if err != nil {
		return err
	}
	if registry.Sys().(*syscall.Dir).Type != 's' {
		return fmt.Errorf("/srv is not a Plan 9 service registry")
	}

	// Remove the entry through its descriptor so cleanup cannot remove a replacement with the same name.
	post, err := os.OpenFile(endpoint, os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_CLOEXEC|exportregistry.RemoveOnClose, 0600)
	if err != nil {
		return fmt.Errorf("reserve %s: %w", endpoint, err)
	}
	defer post.Close()

	client, server, err := os.Pipe()
	if err != nil {
		return err
	}
	defer client.Close()
	defer server.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	exporter := exec.CommandContext(ctx, "/bin/exportfs", "-R", "-r", root)
	exporter.SysProcAttr = &syscall.SysProcAttr{Rfork: syscall.RFNAMEG | syscall.RFNOTEG}
	exporter.Stdin, exporter.Stdout, exporter.Stderr = server, server, os.Stderr
	exporter.Cancel = func() error { return stopExporter(exporter.Process) }
	if err := exporter.Start(); err != nil {
		return err
	}
	_ = server.Close()
	_, err = fmt.Fprint(post, client.Fd())
	_ = client.Close()
	if err == nil {
		var registration *os.File
		registration, err = exportregistry.Register(endpoint, root, publisherPID, targetPID)
		if err == nil {
			defer registration.Close()
			_, err = fmt.Fprintln(output, endpoint)
		}
	}
	if err != nil {
		cancel()
	}
	waitErr := exporter.Wait()
	// An interrupt can break Plan 9's await before Go delivers the note to the context.
	if errors.Is(waitErr, syscall.EINTR) {
		waitErr = stopExporter(exporter.Process)
		if os.IsNotExist(waitErr) || errors.Is(waitErr, os.ErrProcessDone) {
			waitErr = nil
		}
	}
	if err != nil {
		return err
	}
	if waitErr != nil && ctx.Err() != nil {
		return nil
	}
	return waitErr
}

func stopExporter(process *os.Process) error {
	notes, err := os.OpenFile(fmt.Sprintf("/proc/%d/notepg", process.Pid), os.O_WRONLY, 0)
	if err == nil {
		_, err = notes.WriteString("kill")
		_ = notes.Close()
	}
	if err != nil {
		return process.Kill()
	}
	return nil
}
