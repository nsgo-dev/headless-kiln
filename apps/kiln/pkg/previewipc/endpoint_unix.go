//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package previewipc

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Names of the files in the endpoint directory.
const (
	socketName = "preview.sock"
	lockName   = "preview.lock"
)

// maxSocketPath is the longest socket path every supported system binds: sockaddr_un holds 104 bytes on macOS and the BSDs, 108 on Linux, including the terminating NUL.
const maxSocketPath = 103

// probeTimeout bounds the check that a leftover socket is dead.
const probeTimeout = 250 * time.Millisecond

func defaultDir() (string, error) {
	if run := os.Getenv("XDG_RUNTIME_DIR"); run != "" && filepath.IsAbs(run) {
		return filepath.Join(run, "kiln"), nil
	}
	return filepath.Join(os.TempDir(), "kiln-"+strconv.Itoa(os.Getuid())), nil
}

// SocketPath returns the path of the Unix domain socket in dir.
func SocketPath(dir string) string { return filepath.Join(dir, socketName) }

// ensureDir creates dir with mode 0700 when missing, and refuses one another user could reach into.
func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return checkDir(dir)
}

// checkDir refuses a directory another user could reach into: a symlink, a directory owned by someone else, or one others can read or write. Where /tmp is shared, another user could otherwise make the directory first and listen in it.
func checkDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("preview endpoint directory %s is not a directory", dir)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("preview endpoint directory %s belongs to another user", dir)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("preview endpoint directory %s is open to other users (mode %v); make it 0700", dir, info.Mode().Perm())
	}
	return nil
}

func listen(dir string) (*Server, error) {
	sock := SocketPath(dir)
	if len(sock) > maxSocketPath {
		return nil, fmt.Errorf("preview socket path %s is longer than %d bytes; set %s to a shorter directory", sock, maxSocketPath, DirEnv)
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	// The lock is held for the server's whole life; the kernel drops it when the process exits however it exits.
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("locking %s: %w", lock.Name(), err)
	}
	// Holding the lock means no kiln-preview serves here, so a socket left in place belongs to a crashed one. It is removed only once nothing answers on it, in case a server that does not take the lock is listening.
	if conn, err := net.DialTimeout("unix", sock, probeTimeout); err == nil {
		conn.Close()
		lock.Close()
		return nil, ErrBusy
	}
	if err := os.Remove(sock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		lock.Close()
		return nil, fmt.Errorf("removing stale preview socket: %w", err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		lock.Close()
		return nil, err
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(true)
	return &Server{ln: ln, release: func() { lock.Close() }}, nil
}

func dial(dir string, timeout time.Duration) (net.Conn, string, error) {
	if err := checkDir(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("%w (no %s)", ErrNoInstance, dir)
		}
		return nil, "", err
	}
	conn, err := net.DialTimeout("unix", SocketPath(dir), timeout)
	if err != nil {
		// A missing socket and one nobody accepts on (ECONNREFUSED, left by a crash) both mean no instance.
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENOENT) {
			return nil, "", fmt.Errorf("%w (%v)", ErrNoInstance, err)
		}
		return nil, "", err
	}
	return conn, "", nil
}

func prepareDir(dir string) error { return ensureDir(dir) }
