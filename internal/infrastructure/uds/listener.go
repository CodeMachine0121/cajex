// Package uds serves HTTP over an owner-only Unix Domain Socket guarded by a per-home lock.
package uds

import (
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// maxSocketPathLength is the smallest sun_path limit among supported systems (macOS: 104 bytes incl. NUL).
const maxSocketPathLength = 103

// ErrAlreadyRunning means another daemon holds the lock of this home folder.
var ErrAlreadyRunning = errors.New("a cajex daemon is already running")

// Listener is a locked, owner-only Unix socket listener.
type Listener struct {
	net.Listener
	socketPath string
	lockFile   *os.File
}

// Listen takes the home lock, reclaims any stale socket file and listens on a 0600 socket.
func Listen(socketPath, lockPath string) (*Listener, error) {
	if len(socketPath) > maxSocketPathLength {
		return nil, fmt.Errorf("socket path is too long (%d bytes, limit %d): %s", len(socketPath), maxSocketPathLength, socketPath)
	}
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = lockFile.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("lock %s: %w", lockPath, err)
	}
	if err := os.Remove(socketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = lockFile.Close()
		return nil, fmt.Errorf("remove stale socket: %w", err)
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		_ = lockFile.Close()
		return nil, fmt.Errorf("listen on %s: %w", socketPath, err)
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = listener.Close()
		_ = lockFile.Close()
		return nil, fmt.Errorf("restrict socket %s: %w", socketPath, err)
	}
	return &Listener{Listener: listener, socketPath: socketPath, lockFile: lockFile}, nil
}

// Close stops listening, removes the socket file and releases the lock. The lock file itself stays.
func (l *Listener) Close() error {
	err := l.Listener.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}
	if removeErr := os.Remove(l.socketPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
		err = errors.Join(err, removeErr)
	}
	return errors.Join(err, l.lockFile.Close())
}
