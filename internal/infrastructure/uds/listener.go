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

// Listener owns the home lock and the socket file of one daemon. It deliberately is not a net.Listener:
// pass NetListener to the HTTP server, because net/http closes whatever it serves at the start of a shutdown,
// and the lock and socket must outlive that until Close is called explicitly.
type Listener struct {
	inner      net.Listener
	socketPath string
	socketInfo os.FileInfo
	lockFile   *os.File
}

// NetListener is the plain socket listener to serve on; closing it releases neither the lock nor the socket file.
func (l *Listener) NetListener() net.Listener {
	return l.inner
}

// Listen takes the home lock, reclaims any stale socket file and listens on a 0600 socket.
func Listen(socketPath, lockPath string) (*Listener, error) {
	if len(socketPath) > maxSocketPathLength {
		return nil, fmt.Errorf("socket path is too long (%d bytes, limit %d): %s", len(socketPath), maxSocketPathLength, socketPath)
	}
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600) // #nosec G304 -- the lock path is derived from the daemon home, not from a request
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
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	if err != nil {
		_ = lockFile.Close()
		return nil, fmt.Errorf("listen on %s: %w", socketPath, err)
	}
	// The socket file is removed only by Listener.Close, which checks it is still ours; never by the net package.
	listener.SetUnlinkOnClose(false)
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = listener.Close()
		_ = lockFile.Close()
		return nil, fmt.Errorf("restrict socket %s: %w", socketPath, err)
	}
	socketInfo, err := os.Lstat(socketPath)
	if err != nil {
		_ = listener.Close()
		_ = lockFile.Close()
		return nil, fmt.Errorf("inspect socket %s: %w", socketPath, err)
	}
	return &Listener{inner: listener, socketPath: socketPath, socketInfo: socketInfo, lockFile: lockFile}, nil
}

// Close stops listening, removes the socket file if it is still the one this listener created, and releases the
// lock. The lock file itself stays.
func (l *Listener) Close() error {
	err := l.inner.Close()
	if errors.Is(err, net.ErrClosed) {
		err = nil
	}
	current, statErr := os.Lstat(l.socketPath)
	if statErr == nil && os.SameFile(current, l.socketInfo) {
		if removeErr := os.Remove(l.socketPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, removeErr)
		}
	}
	return errors.Join(err, l.lockFile.Close())
}
