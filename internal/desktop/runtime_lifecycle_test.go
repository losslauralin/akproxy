package desktop

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRuntimeLifecycleOldExitDoesNotClearNewRun(t *testing.T) {
	oldDone := make(chan struct{})
	newDone := make(chan struct{})
	r := &Runtime{done: newDone, running: true, cancel: func() {}, emit: func(string, any) {}}
	close(oldDone)
	r.watchExit(oldDone, make(chan error, 1))
	if !r.running || r.done != newDone || r.cancel == nil {
		t.Fatal("old exit cleared the current run")
	}
}

func TestRuntimeLifecycleConcurrentStartOwnsOneListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	root := t.TempDir()
	authDir := filepath.Join(root, "auths")
	if err := os.Mkdir(authDir, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "config.yaml")
	body := strings.Replace(defaultConfig(authDir, "sk-test"), "port: 8317", "port: "+strconv.Itoa(port), 1)
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &Runtime{paths: Paths{Config: configPath, Auth: authDir}, emit: func(string, any) {}}
	gate := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-gate
			results <- r.Start()
		}()
	}
	close(gate)
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("start successes = %d, want 1", successes)
	}
	t.Cleanup(func() { _ = r.Stop() })
	status, err := r.Status()
	if err != nil || !status.Running {
		t.Fatalf("listener status: %+v, %v", status, err)
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		t.Fatalf("running service is not listening: %v", err)
	}
	_ = connection.Close()
}

func TestRuntimeStartFailsWithoutFalseRunningWhenPortOccupied(t *testing.T) {
	occupier, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = occupier.Close() }()
	port := occupier.Addr().(*net.TCPAddr).Port

	root := t.TempDir()
	authDir := filepath.Join(root, "auths")
	if err := os.Mkdir(authDir, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "config.yaml")
	body := strings.Replace(defaultConfig(authDir, "sk-test"), "port: 8317", "port: "+strconv.Itoa(port), 1)
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var emitted []Status
	r := &Runtime{
		paths: Paths{Root: root, Config: configPath, Auth: authDir},
		emit: func(event string, data any) {
			if event != "server:status" {
				return
			}
			if status, ok := data.(Status); ok {
				mu.Lock()
				emitted = append(emitted, status)
				mu.Unlock()
			}
		},
	}

	if err := r.Start(); err == nil {
		_ = r.Stop()
		t.Fatal("Start() succeeded even though another listener occupied the port")
	}

	mu.Lock()
	for i, status := range emitted {
		if status.Running {
			mu.Unlock()
			t.Fatalf("emitted status[%d] reported Running=true while port was occupied: %+v", i, status)
		}
	}
	if len(emitted) == 0 {
		mu.Unlock()
		t.Fatal("expected at least one server:status event with failure details")
	}
	mu.Unlock()

	status, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Running || status.Action != "start" || status.Error == "" {
		t.Fatalf("status after occupied-port failure = %+v, want stopped with error", status)
	}

	// Once the occupying listener releases the port, Start must succeed.
	if err := occupier.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(); err != nil {
		t.Fatalf("Start() after port release failed: %v", err)
	}
	t.Cleanup(func() { _ = r.Stop() })

	status, err = r.Status()
	if err != nil || !status.Running || status.Error != "" {
		t.Fatalf("status after successful start = %+v, %v", status, err)
	}
}

func TestWaitUntilListeningRejectsForeignListenerWhenServiceErrors(t *testing.T) {
	foreign, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = foreign.Close() }()
	port := foreign.Addr().(*net.TCPAddr).Port

	bindErr := errors.New("listen tcp: address already in use")
	listen := Listen{Host: "127.0.0.1", Port: port}

	t.Run("before afterStart", func(t *testing.T) {
		afterStart := make(chan struct{})
		runErr := make(chan error, 1)
		runErr <- bindErr
		err := waitUntilListening(context.Background(), listen, afterStart, runErr)
		if !errors.Is(err, bindErr) {
			t.Fatalf("waitUntilListening error = %v, want %v", err, bindErr)
		}
	})

	t.Run("after afterStart", func(t *testing.T) {
		afterStart := make(chan struct{})
		close(afterStart)
		runErr := make(chan error, 1)
		runErr <- bindErr
		err := waitUntilListening(context.Background(), listen, afterStart, runErr)
		if !errors.Is(err, bindErr) {
			t.Fatalf("waitUntilListening error = %v, want %v", err, bindErr)
		}
	})
}
