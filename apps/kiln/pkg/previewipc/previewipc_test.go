package previewipc

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// shortDir returns a fresh endpoint directory with a short path, since a Unix socket path must fit in about 100 bytes and t.TempDir's include the test name.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "kp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "ep")
}

// absPath returns an absolute path for name on every OS.
func absPath(name string) string {
	return filepath.Join(os.TempDir(), name)
}

func TestRequestRoundTrip(t *testing.T) {
	want := Request{Version: Version, Action: ActionOpen, Path: absPath("a.glb"), Anim: absPath("a.cutscene.yaml"), Token: "t"}
	var buf bytes.Buffer
	if err := WriteRequest(&buf, want); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(buf.String(), "\n") || strings.Count(buf.String(), "\n") != 1 {
		t.Fatalf("request is not one line: %q", buf.String())
	}
	got, err := ReadRequest(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReadRequestRejects(t *testing.T) {
	abs := absPath("a.glb")
	for _, tt := range []struct {
		name, line, want string
	}{
		{"empty", "", "empty message"},
		{"not json", "hello\n", "decoding message"},
		{"version", `{"version":2,"action":"open","path":"` + jsonPath(abs) + `"}`, "protocol version 2"},
		{"action", `{"version":1,"action":"quit","path":"` + jsonPath(abs) + `"}`, `unknown action "quit"`},
		{"relative path", `{"version":1,"action":"open","path":"a.glb"}`, "path must be absolute"},
		{"relative anim", `{"version":1,"action":"open","path":"` + jsonPath(abs) + `","anim":"c.yaml"}`, "anim must be absolute"},
		{"too long", strings.Repeat("x", maxMessage+10), "longer than"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadRequest(strings.NewReader(tt.line))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

// jsonPath escapes the backslashes of a Windows path for a JSON string.
func jsonPath(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }

func TestResponseRoundTrip(t *testing.T) {
	want := Response{Version: Version, OK: false, Error: "no such file", PID: 42}
	var buf bytes.Buffer
	if err := WriteResponse(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadResponse(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := ReadResponse(strings.NewReader(`{"version":9,"ok":true}`)); err == nil {
		t.Fatal("a response of another version was accepted")
	}
}

// serve starts s in the background, sending every request it receives on the returned channel, and closes it when the test ends.
func serve(t *testing.T, s *Server, fail error) <-chan Request {
	t.Helper()
	got := make(chan Request, 8)
	done := make(chan error, 1)
	go func() {
		done <- s.Serve(func(r Request) error {
			got <- r
			return fail
		})
	}()
	t.Cleanup(func() {
		s.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve returned %v after Close", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return after Close")
		}
	})
	return got
}

func TestServeAndSend(t *testing.T) {
	dir := shortDir(t)
	s, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := serve(t, s, nil)
	req := Request{Action: ActionOpen, Path: absPath("model.glb"), Anim: absPath("walk.cutscene.yaml")}
	resp, err := Send(dir, req, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.PID != os.Getpid() || resp.Version != Version {
		t.Fatalf("response %+v, want ok from pid %d", resp, os.Getpid())
	}
	select {
	case r := <-got:
		if r.Path != req.Path || r.Anim != req.Anim || r.Action != ActionOpen || r.Version != Version {
			t.Fatalf("server received %+v, want %+v", r, req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the server never received the request")
	}
}

func TestSendReportsHandlerError(t *testing.T) {
	dir := shortDir(t)
	s, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	serve(t, s, errors.New("cannot open that"))
	resp, err := Send(dir, Request{Action: ActionOpen, Path: absPath("x.glb")}, 2*time.Second)
	if err == nil || !strings.Contains(err.Error(), "cannot open that") || resp.OK {
		t.Fatalf("Send = %+v, %v; want the handler's error", resp, err)
	}
}

func TestSendValidates(t *testing.T) {
	if _, err := Send(shortDir(t), Request{Action: ActionOpen, Path: "relative.glb"}, time.Second); err == nil || errors.Is(err, ErrNoInstance) {
		t.Fatalf("Send with a relative path: %v, want a validation error", err)
	}
}

func TestSendNoInstance(t *testing.T) {
	dir := shortDir(t)
	if _, err := Send(dir, Request{Action: ActionOpen, Path: absPath("a.glb")}, time.Second); !errors.Is(err, ErrNoInstance) {
		t.Fatalf("Send to an empty directory: %v, want ErrNoInstance", err)
	}
}

func TestListenBusyAndRelease(t *testing.T) {
	dir := shortDir(t)
	s, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(dir); !errors.Is(err, ErrBusy) {
		t.Fatalf("second Listen: %v, want ErrBusy", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Send(dir, Request{Action: ActionOpen, Path: absPath("a.glb")}, time.Second); !errors.Is(err, ErrNoInstance) {
		t.Fatalf("Send after Close: %v, want ErrNoInstance", err)
	}
	s2, err := Listen(dir)
	if err != nil {
		t.Fatalf("Listen after Close: %v", err)
	}
	s2.Close()
}

// TestListenRace starts many servers at once: exactly one may own the endpoint.
func TestListenRace(t *testing.T) {
	dir := shortDir(t)
	const n = 16
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		winners []*Server
		others  []error
	)
	start := make(chan struct{})
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			s, err := Listen(dir)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				winners = append(winners, s)
			} else {
				others = append(others, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	for _, s := range winners {
		defer s.Close()
	}
	if len(winners) != 1 {
		t.Fatalf("%d servers own the endpoint, want 1", len(winners))
	}
	for _, err := range others {
		if !errors.Is(err, ErrBusy) {
			t.Errorf("losing Listen: %v, want ErrBusy", err)
		}
	}
}

// TestStaleEndpoint leaves an endpoint behind as a crashed server would: Send sees no instance, and the next Listen removes it and serves.
func TestStaleEndpoint(t *testing.T) {
	dir := shortDir(t)
	leaveStaleEndpoint(t, dir)
	req := Request{Action: ActionOpen, Path: absPath("a.glb")}
	if _, err := Send(dir, req, time.Second); !errors.Is(err, ErrNoInstance) {
		t.Fatalf("Send to a stale endpoint: %v, want ErrNoInstance", err)
	}
	s, err := Listen(dir)
	if err != nil {
		t.Fatalf("Listen over a stale endpoint: %v", err)
	}
	got := serve(t, s, nil)
	if _, err := Send(dir, req, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if r := <-got; r.Path != req.Path {
		t.Fatalf("server received %+v", r)
	}
}

func TestDefaultDirEnv(t *testing.T) {
	want := absPath("kiln-preview-test")
	t.Setenv(DirEnv, want)
	got, err := DefaultDir()
	if err != nil || got != want {
		t.Fatalf("DefaultDir = %q, %v; want %q", got, err, want)
	}
	t.Setenv(DirEnv, "")
	got, err = DefaultDir()
	if err != nil || !filepath.IsAbs(got) {
		t.Fatalf("DefaultDir = %q, %v; want an absolute path", got, err)
	}
}
