//go:build windows

package previewipc

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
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
	endpointName = "preview-endpoint.json"
	lockName     = "preview.lock"
)

// errorSharingViolation is ERROR_SHARING_VIOLATION: another process has the lock file open without sharing it.
const errorSharingViolation syscall.Errno = 32

var procAllowSetForegroundWindow = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// endpointFile is what the server writes to preview-endpoint.json: where it listens, the token a client must send, and its process ID.
type endpointFile struct {
	Version int    `json:"version"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
	PID     int    `json:"pid"`
}

func defaultDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "kiln", "preview"), nil
}

// EndpointPath returns the path of the file in dir that names the server's port and token.
func EndpointPath(dir string) string { return filepath.Join(dir, endpointName) }

// lockFile opens path with no sharing, so a second opener fails until this handle closes, which Windows does when the process exits however it exits.
func lockFile(path string) (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	return syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
}

func listen(dir string) (*Server, error) {
	// %LocalAppData% is readable only by the user, which keeps the token private.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	lock, err := lockFile(filepath.Join(dir, lockName))
	if err != nil {
		if errors.Is(err, errorSharingViolation) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("locking the preview endpoint: %w", err)
	}
	release := func() { syscall.CloseHandle(lock) }
	// Holding the lock means no kiln-preview serves here, so an endpoint file left in place belongs to a crashed one. Unlike a Unix socket its port may since have gone to an unrelated program, so the file is replaced without probing the port.
	path := EndpointPath(dir)
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		release()
		return nil, fmt.Errorf("removing stale preview endpoint: %w", err)
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		release()
		return nil, err
	}
	token := hex.EncodeToString(raw[:])
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		release()
		return nil, err
	}
	ep := endpointFile{Version: Version, Port: ln.Addr().(*net.TCPAddr).Port, Token: token, PID: os.Getpid()}
	if err := writeFileAtomic(path, ep); err != nil {
		ln.Close()
		release()
		return nil, err
	}
	return &Server{ln: ln, token: token, release: func() {
		os.Remove(path)
		release()
	}}, nil
}

// writeFileAtomic writes ep to a temporary file in path's directory and renames it over path, so a client never reads half a file.
func writeFileAtomic(path string, ep endpointFile) error {
	data, err := json.Marshal(ep)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), endpointName+".*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func dial(dir string, timeout time.Duration) (net.Conn, string, error) {
	data, err := os.ReadFile(EndpointPath(dir))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", fmt.Errorf("%w (no %s)", ErrNoInstance, endpointName)
		}
		return nil, "", err
	}
	var ep endpointFile
	if err := json.Unmarshal(data, &ep); err != nil || ep.Version != Version || ep.Port <= 0 || ep.Token == "" {
		return nil, "", fmt.Errorf("%w (unreadable %s)", ErrNoInstance, endpointName)
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(ep.Port)), timeout)
	if err != nil {
		if errors.Is(err, syscall.Errno(10061)) { // WSAECONNREFUSED: the file outlived its server
			return nil, "", fmt.Errorf("%w (%v)", ErrNoInstance, err)
		}
		return nil, "", err
	}
	// Windows lets a background process take the foreground only when the foreground process allows it; the client runs in the terminal the user is typing in, so it passes that right to the window it is about to raise.
	if ep.PID > 0 {
		procAllowSetForegroundWindow.Call(uintptr(ep.PID))
	}
	return conn, ep.Token, nil
}

// prepareDir creates dir; %LocalAppData% is readable only by the user.
func prepareDir(dir string) error { return os.MkdirAll(dir, 0o700) }
