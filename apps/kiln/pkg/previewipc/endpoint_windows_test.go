//go:build windows

package previewipc

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// leaveStaleEndpoint leaves an endpoint file naming a port nobody listens on, as a crashed server does.
func leaveStaleEndpoint(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := writeFileAtomic(EndpointPath(dir), endpointFile{Version: Version, Port: port, Token: "stale", PID: 1}); err != nil {
		t.Fatal(err)
	}
}

// TestServerChecksToken sends a request without the token from the endpoint file: the server must refuse it.
func TestServerChecksToken(t *testing.T) {
	dir := shortDir(t)
	s, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := serve(t, s, nil)
	conn, err := net.DialTimeout("tcp", s.ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := WriteRequest(conn, Request{Version: Version, Action: ActionOpen, Path: absPath("a.glb"), Token: "wrong"}); err != nil {
		t.Fatal(err)
	}
	resp, err := ReadResponse(conn)
	if err != nil {
		t.Fatal(err)
	}
	if resp.OK || !strings.Contains(resp.Error, "token") {
		t.Fatalf("response %+v, want a token refusal", resp)
	}
	select {
	case r := <-got:
		t.Fatalf("the handler ran for a request with a wrong token: %+v", r)
	default:
	}
}
