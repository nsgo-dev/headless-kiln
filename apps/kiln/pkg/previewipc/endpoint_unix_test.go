//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package previewipc

import (
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// leaveStaleEndpoint leaves a socket file nobody listens on, as a crashed server does.
func leaveStaleEndpoint(t *testing.T, dir string) {
	t.Helper()
	if err := ensureDir(dir); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", SocketPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	ln.Close()
	if _, err := os.Stat(SocketPath(dir)); err != nil {
		t.Fatalf("the stale socket is gone: %v", err)
	}
}

func TestListenRefusesOpenDir(t *testing.T) {
	dir := shortDir(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(dir); err == nil || !strings.Contains(err.Error(), "open to other users") {
		t.Fatalf("Listen in a 0755 directory: %v, want a refusal", err)
	}
	// A client must not talk to whatever listens in such a directory either.
	if _, err := Send(dir, Request{Action: ActionOpen, Path: "/a.glb"}, time.Second); err == nil || errors.Is(err, ErrNoInstance) || !strings.Contains(err.Error(), "open to other users") {
		t.Fatalf("Send in a 0755 directory: %v, want a refusal", err)
	}
	if err := PrepareDir(dir); err == nil {
		t.Fatal("PrepareDir accepted a 0755 directory")
	}
}

func TestListenRefusesLongPath(t *testing.T) {
	dir := "/" + strings.Repeat("d", maxSocketPath)
	if _, err := Listen(dir); err == nil || !strings.Contains(err.Error(), DirEnv) {
		t.Fatalf("Listen with a long path: %v, want advice to set %s", err, DirEnv)
	}
}
