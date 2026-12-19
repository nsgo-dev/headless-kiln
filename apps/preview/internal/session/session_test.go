package session

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/loader"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/viewport"
	"github.com/nsgo-dev/headless-kiln/apps/preview/internal/watcher"
)

// writeBox writes a CAD box of the given width to dir/name and returns its absolute path.
func writeBox(t *testing.T, dir, name string, width float64) string {
	t.Helper()
	p := filepath.Join(dir, name)
	yaml := "version: 1\nname: box\nunits: m\nparts:\n  - name: body\n    primitive: box\n    size: [" + strconv.FormatFloat(width, 'f', -1, 64) + ", 0.5, 0.5]\n"
	if err := os.WriteFile(p, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func load(t *testing.T, p string) *loader.Asset {
	t.Helper()
	a, err := loader.Load(p, "")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// waitFor polls cond until it holds or the test times out.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// quietOpts polls rarely, so only the session's own triggers load anything during a test.
var quietOpts = watcher.ReloaderOptions{Watcher: watcher.Options{PollInterval: time.Hour, Debounce: time.Millisecond}}

func sceneRev(st *viewport.State) uint64 {
	_, _, opts, _ := st.UISnapshot()
	return opts.SceneRev
}

func TestOpenSwitchesAssetAndFramesIt(t *testing.T) {
	dir := t.TempDir()
	small := writeBox(t, dir, "small.cad.yaml", 1)
	big := writeBox(t, dir, "big.cad.yaml", 6)
	st := viewport.NewState(load(t, small))
	s := New(quietOpts)
	s.Attach(st, small, "")
	defer s.Close()
	var fronts atomic.Int32
	s.SetFront(func() { fronts.Add(1) })

	st.SetOrthographic(true)
	st.OrbitPixels(40, 10)
	before, _, _ := st.Snapshot()

	s.Open(big, "")
	waitFor(t, "the big box", func() bool { return st.DisplayName() == "big.cad.yaml" })
	after, _, _ := st.Snapshot()
	if !after.Orthographic {
		t.Error("switching asset dropped the orthographic projection")
	}
	if after == before {
		t.Error("switching to a larger asset kept the old camera instead of framing the new one")
	}
	if fronts.Load() != 1 {
		t.Errorf("front called %d times, want 1", fronts.Load())
	}
	if a, _ := s.Current(); a != big {
		t.Errorf("Current = %q, want %q", a, big)
	}
}

func TestOpenSameAssetReloadsInPlace(t *testing.T) {
	dir := t.TempDir()
	p := writeBox(t, dir, "box.cad.yaml", 1)
	st := viewport.NewState(load(t, p))
	s := New(quietOpts)
	s.Attach(st, p, "")
	defer s.Close()

	st.OrbitPixels(55, -25)
	cam, _, _ := st.Snapshot()
	rev := sceneRev(st)
	s.Open(filepath.Join(dir, ".", "box.cad.yaml"), "")
	waitFor(t, "the reload", func() bool { return sceneRev(st) > rev })
	if got, _, _ := st.Snapshot(); got != cam {
		t.Errorf("reloading the same asset moved the camera:\ngot  %+v\nwant %+v", got, cam)
	}
}

func TestOpenFailureKeepsLastAsset(t *testing.T) {
	dir := t.TempDir()
	p := writeBox(t, dir, "box.cad.yaml", 1)
	st := viewport.NewState(load(t, p))
	s := New(quietOpts)
	s.Attach(st, p, "")
	defer s.Close()

	s.Open(filepath.Join(dir, "missing.cad.yaml"), "")
	waitFor(t, "the error banner", func() bool {
		_, visible := st.ReloadErrorSnapshot()
		return visible
	})
	if st.DisplayName() != "box.cad.yaml" {
		t.Errorf("a failed open replaced the asset with %q", st.DisplayName())
	}
	// Fixing the file opens it as a new asset.
	good := writeBox(t, dir, "missing.cad.yaml", 2)
	s.Open(good, "")
	waitFor(t, "the fixed asset", func() bool { return st.DisplayName() == "missing.cad.yaml" })
	if _, visible := st.ReloadErrorSnapshot(); visible {
		t.Error("the error banner stayed after the asset loaded")
	}
}

func TestRequestBeforeAttachWaits(t *testing.T) {
	dir := t.TempDir()
	first := writeBox(t, dir, "first.cad.yaml", 1)
	second := writeBox(t, dir, "second.cad.yaml", 2)
	s := New(quietOpts)
	defer s.Close()
	if err := s.Handle(previewipc.Request{Version: previewipc.Version, Action: previewipc.ActionOpen, Path: second}); err != nil {
		t.Fatal(err)
	}
	st := viewport.NewState(load(t, first))
	s.Attach(st, first, "")
	waitFor(t, "the asset requested while loading", func() bool { return st.DisplayName() == "second.cad.yaml" })
}

// TestStaleLoadIsDropped switches asset while the previous one is still loading: the slow result must not replace the newer asset.
func TestStaleLoadIsDropped(t *testing.T) {
	dir := t.TempDir()
	a := writeBox(t, dir, "a.cad.yaml", 1)
	b := writeBox(t, dir, "b.cad.yaml", 2)
	release := make(chan struct{})
	var once sync.Once
	var slowStarted atomic.Bool
	opts := quietOpts
	opts.Load = func(assetPath, animPath string) (*loader.Asset, error) {
		if assetPath == a {
			slowStarted.Store(true)
			<-release
		}
		return loader.Load(assetPath, animPath)
	}
	st := viewport.NewState(load(t, a))
	s := New(opts)
	s.Attach(st, a, "")
	defer s.Close()
	defer once.Do(func() { close(release) })

	s.Open(a, "") // reload of a, held in the loader
	waitFor(t, "the slow load to start", slowStarted.Load)
	s.Open(b, "")
	waitFor(t, "b", func() bool { return st.DisplayName() == "b.cad.yaml" })
	rev := sceneRev(st)
	once.Do(func() { close(release) })
	time.Sleep(200 * time.Millisecond)
	if st.DisplayName() != "b.cad.yaml" || sceneRev(st) != rev {
		t.Fatalf("the stale load of a replaced b: showing %s", st.DisplayName())
	}
}

func TestClosedSessionIgnoresRequests(t *testing.T) {
	dir := t.TempDir()
	p := writeBox(t, dir, "box.cad.yaml", 1)
	st := viewport.NewState(load(t, p))
	s := New(quietOpts)
	s.Attach(st, p, "")
	s.Close()
	var fronts atomic.Int32
	s.SetFront(func() { fronts.Add(1) })
	s.Open(writeBox(t, dir, "other.cad.yaml", 2), "")
	time.Sleep(100 * time.Millisecond)
	if st.DisplayName() != "box.cad.yaml" || fronts.Load() != 0 {
		t.Fatal("a closed session acted on a request")
	}
}

// shortDir returns an endpoint directory whose path fits a Unix socket.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "kps")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "ep")
}

func TestClaimBecomesServer(t *testing.T) {
	dir := shortDir(t)
	req := previewipc.Request{Action: previewipc.ActionOpen, Path: filepath.Join(os.TempDir(), "a.glb")}
	srv, resp, err := Claim(dir, req, false, time.Second)
	if err != nil || resp != nil || srv == nil {
		t.Fatalf("Claim = %v, %v, %v; want a server", srv, resp, err)
	}
	srv.Close()
}

func TestClaimForwardsToRunningWindow(t *testing.T) {
	dir := shortDir(t)
	owner, err := previewipc.Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan previewipc.Request, 1)
	go owner.Serve(func(r previewipc.Request) error {
		got <- r
		return nil
	})
	defer owner.Close()

	req := previewipc.Request{Action: previewipc.ActionOpen, Path: filepath.Join(os.TempDir(), "a.glb"), Anim: filepath.Join(os.TempDir(), "a.cutscene.yaml")}
	srv, resp, err := Claim(dir, req, false, 2*time.Second)
	if err != nil || srv != nil || resp == nil || !resp.OK {
		t.Fatalf("Claim = %v, %+v, %v; want the request forwarded", srv, resp, err)
	}
	if r := <-got; r.Path != req.Path || r.Anim != req.Anim {
		t.Fatalf("the running window received %+v", r)
	}

	// -new-window opens a window of its own and leaves the running one alone.
	srv, resp, err = Claim(dir, req, true, 2*time.Second)
	if err != nil || srv != nil || resp != nil {
		t.Fatalf("Claim with newWindow = %v, %+v, %v; want a standalone window", srv, resp, err)
	}
	select {
	case r := <-got:
		t.Fatalf("-new-window forwarded %+v", r)
	default:
	}
}

// TestClaimTakesOverWhenOwnerQuits starts a claim while another process holds the endpoint without serving it, then releases it: the claim must become the server rather than give up.
func TestClaimTakesOverWhenOwnerQuits(t *testing.T) {
	dir := shortDir(t)
	owner, err := previewipc.Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		owner.Close()
	}()
	req := previewipc.Request{Action: previewipc.ActionOpen, Path: filepath.Join(os.TempDir(), "a.glb")}
	srv, resp, err := Claim(dir, req, false, 5*time.Second)
	if err != nil || srv == nil || resp != nil {
		t.Fatalf("Claim = %v, %+v, %v; want to take over the endpoint", srv, resp, err)
	}
	srv.Close()
}

// TestClaimRace starts several kiln-previews at once: one serves, and every other hands its asset to it.
func TestClaimRace(t *testing.T) {
	dir := shortDir(t)
	const n = 6
	type outcome struct {
		srv  *previewipc.Server
		resp *previewipc.Response
		err  error
	}
	results := make(chan outcome, n)
	start := make(chan struct{})
	var servers sync.WaitGroup
	received := make(chan previewipc.Request, n)
	for i := range n {
		go func() {
			<-start
			req := previewipc.Request{Action: previewipc.ActionOpen, Path: filepath.Join(os.TempDir(), "a"+strconv.Itoa(i)+".glb")}
			srv, resp, err := Claim(dir, req, false, 5*time.Second)
			if srv != nil {
				servers.Add(1)
				go func() {
					defer servers.Done()
					srv.Serve(func(r previewipc.Request) error {
						received <- r
						return nil
					})
				}()
			}
			results <- outcome{srv, resp, err}
		}()
	}
	close(start)
	var owners []*previewipc.Server
	forwarded := 0
	for range n {
		o := <-results
		switch {
		case o.err != nil:
			t.Errorf("Claim: %v", o.err)
		case o.srv != nil:
			owners = append(owners, o.srv)
		case o.resp != nil:
			forwarded++
		}
	}
	for _, s := range owners {
		s.Close()
	}
	servers.Wait()
	if len(owners) != 1 || forwarded != n-1 {
		t.Fatalf("%d servers and %d forwarded, want 1 and %d", len(owners), forwarded, n-1)
	}
	if len(received) != n-1 {
		t.Fatalf("the server received %d requests, want %d", len(received), n-1)
	}
}

func TestClaimReportsUnusableEndpoint(t *testing.T) {
	// A file where the endpoint directory should be makes the endpoint unusable.
	dir := shortDir(t)
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	req := previewipc.Request{Action: previewipc.ActionOpen, Path: filepath.Join(os.TempDir(), "a.glb")}
	srv, resp, err := Claim(dir, req, false, time.Second)
	if srv != nil || resp != nil || err == nil || errors.Is(err, previewipc.ErrBusy) {
		t.Fatalf("Claim = %v, %+v, %v; want an error and a standalone window", srv, resp, err)
	}
}
