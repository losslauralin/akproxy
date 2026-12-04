package desktop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSingleInstanceEnabledOnlyOnLinuxUnlessBypassed(t *testing.T) {
	for _, tc := range []struct {
		goos  string
		allow string
		want  bool
	}{
		{"linux", "", true},
		{"linux", "0", true},
		{"linux", "false", true},
		{"linux", "1", false},
		{"linux", "true", false},
		{"linux", "YES", false},
		{"darwin", "", false},
		{"windows", "", false},
		{"freebsd", "", false},
	} {
		if got := singleInstanceEnabled(tc.goos, tc.allow); got != tc.want {
			t.Errorf("singleInstanceEnabled(%q, %q) = %t, want %t", tc.goos, tc.allow, got, tc.want)
		}
	}
}

func TestSingleInstanceDisabledOnNonLinuxDoesNotTouchDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "non-linux-root")
	for _, goos := range []string{"darwin", "windows"} {
		lock, err := acquireSingleInstance(goos, root, "", 100*time.Millisecond)
		if err != nil {
			t.Fatalf("acquireSingleInstance(%q) unexpected error: %v", goos, err)
		}
		if lock != nil {
			_ = lock.Close()
			t.Fatalf("acquireSingleInstance(%q) returned non-nil lock", goos)
		}
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("acquireSingleInstance(%q) created %s: %v", goos, root, err)
		}
	}
}

func TestSingleInstanceLockSecondAttemptActivatesAndReacquiresAfterRelease(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("flock single-instance lock only runs on linux")
	}

	root := t.TempDir()

	first, err := acquireSingleInstance("linux", root, "", 200*time.Millisecond)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	t.Cleanup(func() { _ = first.Close() })

	activated := make(chan struct{}, 1)
	first.OnActivate(func() {
		select {
		case activated <- struct{}{}:
		default:
		}
	})

	second, err := acquireSingleInstance("linux", root, "", 200*time.Millisecond)
	if !errors.Is(err, ErrAlreadyRunning) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("second acquire error = %v, want ErrAlreadyRunning", err)
	}
	if err != ErrAlreadyRunning {
		t.Fatalf("second acquire had activation failure: %v", err)
	}
	if second != nil {
		t.Fatal("second acquire returned non-nil lock")
	}

	select {
	case <-activated:
	case <-time.After(2 * time.Second):
		t.Fatal("first instance was not activated by second attempt")
	}

	// Second attempt must not create config.yaml or auths/.
	for _, name := range []string{"config.yaml", "auths"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s created by lock acquisition: %v", name, err)
		}
	}

	// Allow-multiple env bypasses the lock even while the first instance holds it.
	bypass, err := acquireSingleInstance("linux", root, "1", 200*time.Millisecond)
	if err != nil || bypass != nil {
		if bypass != nil {
			_ = bypass.Close()
		}
		t.Fatalf("bypass acquire = (%v, %v), want (nil, nil)", bypass, err)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("first close failed: %v", err)
	}

	// After release, a new instance can acquire the lock again.
	third, err := acquireSingleInstance("linux", root, "", 200*time.Millisecond)
	if err != nil {
		t.Fatalf("reacquire after release failed: %v", err)
	}
	t.Cleanup(func() { _ = third.Close() })
	if third == nil {
		t.Fatal("reacquire returned nil lock")
	}
}

func TestSingleInstancePendingActivationRunsWhenHandlerRegistered(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("flock single-instance lock only runs on linux")
	}

	root := t.TempDir()
	first, err := acquireSingleInstance("linux", root, "", 200*time.Millisecond)
	if err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	t.Cleanup(func() { _ = first.Close() })

	// Second instance arrives before OnActivate is registered.
	_, err = acquireSingleInstance("linux", root, "", 200*time.Millisecond)
	if !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second acquire error = %v, want ErrAlreadyRunning", err)
	}

	activated := make(chan struct{}, 1)
	first.OnActivate(func() {
		select {
		case activated <- struct{}{}:
		default:
		}
	})

	select {
	case <-activated:
	case <-time.After(2 * time.Second):
		t.Fatal("pending activation did not fire after OnActivate registration")
	}
}

func TestSingleInstanceStillBlocksWhenActivationSocketUnavailable(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("flock single-instance lock only runs on linux")
	}

	root := t.TempDir()
	lockPath := filepath.Join(root, instanceLockName)
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = unlockFlock(file)
		_ = file.Close()
	})
	locked, err := tryFlock(file)
	if err != nil || !locked {
		t.Fatalf("tryFlock = (%t, %v), want (true, nil)", locked, err)
	}

	// No instance.sock exists, yet second instance must still report ErrAlreadyRunning.
	second, err := acquireSingleInstance("linux", root, "", 80*time.Millisecond)
	if !errors.Is(err, ErrAlreadyRunning) {
		if second != nil {
			_ = second.Close()
		}
		t.Fatalf("acquire without socket error = %v, want ErrAlreadyRunning", err)
	}
	if err == ErrAlreadyRunning {
		t.Fatal("expected wrapped activation error when socket is absent")
	}

	exit, msg := HandleSingleInstanceError(err)
	if !exit || msg == "" || !strings.Contains(msg, "无法通知已有实例") {
		t.Fatalf("HandleSingleInstanceError(%v) = (%t, %q), want exit=true with activation failure message", err, exit, msg)
	}
}

func TestHandleSingleInstanceError(t *testing.T) {
	t.Run("nil continues silently", func(t *testing.T) {
		exit, msg := HandleSingleInstanceError(nil)
		if exit || msg != "" {
			t.Fatalf("HandleSingleInstanceError(nil) = (%t, %q), want (false, \"\")", exit, msg)
		}
	})

	t.Run("bare ErrAlreadyRunning exits silently", func(t *testing.T) {
		exit, msg := HandleSingleInstanceError(ErrAlreadyRunning)
		if !exit || msg != "" {
			t.Fatalf("HandleSingleInstanceError(ErrAlreadyRunning) = (%t, %q), want (true, \"\")", exit, msg)
		}
	})

	t.Run("wrapped ErrAlreadyRunning logs reason and exits", func(t *testing.T) {
		wrapped := fmt.Errorf("%w: 无法通知已有实例: dial unix: no such file", ErrAlreadyRunning)
		exit, msg := HandleSingleInstanceError(wrapped)
		if !exit {
			t.Fatalf("HandleSingleInstanceError(wrapped) exit = false, want true")
		}
		if msg == "" || !strings.Contains(msg, "无法通知已有实例") || !strings.Contains(msg, "no such file") {
			t.Fatalf("HandleSingleInstanceError(wrapped) msg = %q, want non-empty message with failure reason", msg)
		}
	})

	t.Run("other error logs warning and continues", func(t *testing.T) {
		other := errors.New("read-only file system")
		exit, msg := HandleSingleInstanceError(other)
		if exit {
			t.Fatalf("HandleSingleInstanceError(other) exit = true, want false")
		}
		if msg == "" || !strings.Contains(msg, "read-only file system") {
			t.Fatalf("HandleSingleInstanceError(other) msg = %q, want non-empty warning with error reason", msg)
		}
	})
}
