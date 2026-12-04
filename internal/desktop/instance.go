package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	// AllowMultipleEnv disables the Linux single-instance lock when set to a
	// truthy value ("1", "true", or "yes", case-insensitive), so developers can
	// run multiple akproxy instances side by side.
	AllowMultipleEnv = "AKPROXY_ALLOW_MULTIPLE"

	instanceLockName = "instance.lock"
	instanceSockName = "instance.sock"

	activateRequest  = "activate\n"
	activateResponse = "ok\n"

	defaultActivateTimeout = 500 * time.Millisecond
)

// ErrAlreadyRunning indicates another akproxy desktop instance already holds
// the Linux single-instance lock.
var ErrAlreadyRunning = errors.New("akproxy is already running")

// InstanceLock holds the Linux flock single-instance lock and its local Unix
// socket activation server until Close is called or the process exits.
type InstanceLock struct {
	file     *os.File
	sockPath string

	mu              sync.Mutex
	listener        net.Listener
	listenErr       error
	acceptDone      chan struct{}
	activateCh      chan struct{}
	stopCh          chan struct{}
	closed          bool
	onActivate      func()
	pendingActivate bool

	closeOnce sync.Once
}

func skipSingleInstanceEnv(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// singleInstanceEnabled reports whether this process should enforce the Linux
// single-instance lock. Non-Linux platforms return false early and keep their
// startup path untouched; AKPROXY_ALLOW_MULTIPLE skips the lock for development.
func singleInstanceEnabled(goos, allowMultiple string) bool {
	return goos == "linux" && !skipSingleInstanceEnv(allowMultiple)
}

// HandleSingleInstanceError classifies the error returned by
// AcquireSingleInstance into whether the process should exit immediately (code
// 0) and an optional log message.
//
//   - nil: continue startup silently (exit=false, msg="")
//   - bare ErrAlreadyRunning: another instance was activated; exit silently
//     (exit=true, msg="")
//   - wrapped ErrAlreadyRunning: another instance holds the lock, but notifying
//     it failed; log the reason and exit (exit=true, msg!="")
//   - any other error: lock unavailable; log a warning and continue degraded
//     (exit=false, msg!="")
func HandleSingleInstanceError(err error) (exit bool, logMessage string) {
	if err == nil {
		return false, ""
	}
	if errors.Is(err, ErrAlreadyRunning) {
		if err == ErrAlreadyRunning {
			return true, ""
		}
		return true, fmt.Sprintf("akproxy: %v", err)
	}
	return false, fmt.Sprintf("akproxy: single-instance lock unavailable, continuing without lock: %v", err)
}

// AcquireSingleInstance takes the Linux single-instance lock under Paths.Root.
//
// On macOS and Windows, or when AKPROXY_ALLOW_MULTIPLE is set, it returns
// (nil, nil) without touching the filesystem. When another Linux instance
// already holds the lock, it asks that instance to raise its window and returns
// an error matching ErrAlreadyRunning.
func AcquireSingleInstance() (*InstanceLock, error) {
	allow := os.Getenv(AllowMultipleEnv)
	if !singleInstanceEnabled(runtime.GOOS, allow) {
		return nil, nil
	}
	paths, err := Resolve()
	if err != nil {
		return nil, err
	}
	return acquireSingleInstance(runtime.GOOS, paths.Root, allow, defaultActivateTimeout)
}

func acquireSingleInstance(goos, root, allowMultiple string, activateTimeout time.Duration) (*InstanceLock, error) {
	if !singleInstanceEnabled(goos, allowMultiple) {
		return nil, nil
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("创建单实例锁目录失败: %w", err)
	}
	lockPath := filepath.Join(root, instanceLockName)
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开单实例锁文件失败: %w", err)
	}
	locked, err := tryFlock(file)
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("获取单实例锁失败: %w", err)
	}
	if !locked {
		_ = file.Close()
		sockPath := filepath.Join(root, instanceSockName)
		if err := sendActivate(sockPath, activateTimeout); err != nil {
			return nil, fmt.Errorf("%w: 无法通知已有实例: %v", ErrAlreadyRunning, err)
		}
		return nil, ErrAlreadyRunning
	}

	lock := &InstanceLock{
		file:     file,
		sockPath: filepath.Join(root, instanceSockName),
	}
	lock.startActivationServer()
	return lock, nil
}

func (l *InstanceLock) startActivationServer() {
	// We hold the exclusive flock on instance.lock, so any existing socket file
	// is leftover from a previous crashed process and safe to remove.
	_ = os.Remove(l.sockPath)
	ln, err := net.Listen("unix", l.sockPath)
	if err != nil {
		l.listenErr = err
		log.Printf("akproxy: activation socket unavailable at %s: %v", l.sockPath, err)
		return
	}
	_ = os.Chmod(l.sockPath, 0o600)

	l.listener = ln
	l.acceptDone = make(chan struct{})
	l.activateCh = make(chan struct{}, 1)
	l.stopCh = make(chan struct{})

	go l.dispatchLoop()
	go l.acceptLoop(ln)
}

// OnActivate registers the callback invoked when a second instance asks to
// bring the existing window to the front. If an activation arrived before this
// call, fn is scheduled immediately.
func (l *InstanceLock) OnActivate(fn func()) {
	if l == nil {
		return
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.onActivate = fn
	pending := l.pendingActivate
	l.pendingActivate = false
	activateCh := l.activateCh
	l.mu.Unlock()

	if pending && fn != nil {
		if activateCh != nil {
			select {
			case activateCh <- struct{}{}:
			default:
			}
		} else {
			go fn()
		}
	}
}

// Close stops the activation server, removes the socket file while still
// holding the flock, and releases the flock without unlinking instance.lock.
func (l *InstanceLock) Close() error {
	if l == nil {
		return nil
	}
	var closeErr error
	l.closeOnce.Do(func() {
		l.mu.Lock()
		l.closed = true
		ln := l.listener
		acceptDone := l.acceptDone
		stopCh := l.stopCh
		l.listener = nil
		l.onActivate = nil
		l.pendingActivate = false
		l.mu.Unlock()

		if ln != nil {
			_ = ln.Close()
			<-acceptDone
			// Remove the socket before unlocking instance.lock so we can never
			// unlink a socket created by a subsequent instance.
			_ = os.Remove(l.sockPath)
		}
		if stopCh != nil {
			close(stopCh)
		}
		if l.file != nil {
			_ = unlockFlock(l.file)
			closeErr = l.file.Close()
			l.file = nil
		}
	})
	return closeErr
}

func (l *InstanceLock) acceptLoop(ln net.Listener) {
	defer close(l.acceptDone)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		l.handleActivationConn(conn)
	}
}

func (l *InstanceLock) handleActivationConn(conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, len(activateRequest))
	n, err := io.ReadFull(conn, buf)
	if err != nil || n != len(activateRequest) || string(buf) != activateRequest {
		_ = conn.Close()
		return
	}
	_, _ = io.WriteString(conn, activateResponse)
	_ = conn.Close()
	l.enqueueActivate()
}

func (l *InstanceLock) enqueueActivate() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	if l.onActivate == nil {
		l.pendingActivate = true
		l.mu.Unlock()
		return
	}
	activateCh := l.activateCh
	l.mu.Unlock()

	if activateCh != nil {
		select {
		case activateCh <- struct{}{}:
		default:
		}
	}
}

func (l *InstanceLock) dispatchLoop() {
	for {
		select {
		case <-l.stopCh:
			return
		case <-l.activateCh:
			l.mu.Lock()
			if l.closed {
				l.mu.Unlock()
				return
			}
			fn := l.onActivate
			l.mu.Unlock()
			if fn != nil {
				fn()
			}
		}
	}
}

func sendActivate(sockPath string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = defaultActivateTimeout
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if lastErr == nil {
				lastErr = context.DeadlineExceeded
			}
			return lastErr
		}
		dialTimeout := 200 * time.Millisecond
		if remaining < dialTimeout {
			dialTimeout = remaining
		}
		conn, err := net.DialTimeout("unix", sockPath, dialTimeout)
		if err == nil {
			err = exchangeActivate(conn, deadline)
			_ = conn.Close()
			if err == nil {
				return nil
			}
		}
		lastErr = err
		left := time.Until(deadline)
		if left <= 0 {
			return lastErr
		}
		sleep := 25 * time.Millisecond
		if left < sleep {
			sleep = left
		}
		time.Sleep(sleep)
	}
}

func exchangeActivate(conn net.Conn, deadline time.Time) error {
	_ = conn.SetDeadline(deadline)
	if _, err := io.WriteString(conn, activateRequest); err != nil {
		return err
	}
	resp := make([]byte, len(activateResponse))
	if _, err := io.ReadFull(conn, resp); err != nil {
		return err
	}
	if string(resp) != activateResponse {
		return fmt.Errorf("unexpected activation response %q", string(resp))
	}
	return nil
}
