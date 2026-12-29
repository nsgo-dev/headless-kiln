package clitests8

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
)

// previewEnv is a sandbox for kiln preview: its own endpoint directory, a directory standing in for kiln's install, and a PATH that finds nothing unless the test says so.
type previewEnv struct {
	dir    string // endpoint directory
	binDir string // where the fake kiln lives
	record string // where a fake kiln-preview records its launch
	app    *cliassemble2.App
	stdout *bytes.Buffer
	stderr *bytes.Buffer
}

func newPreviewEnv(t *testing.T) *previewEnv {
	t.Helper()
	root, err := os.MkdirTemp("", "kpc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	e := &previewEnv{
		dir:    filepath.Join(root, "ep"),
		binDir: filepath.Join(root, "bin"),
		record: filepath.Join(root, "launch.json"),
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
	}
	if err := os.MkdirAll(e.binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	kiln := filepath.Join(e.binDir, "kiln"+exeSuffix())
	e.app = &cliassemble2.App{
		Stdin:      strings.NewReader(""),
		Stdout:     e.stdout,
		Stderr:     e.stderr,
		PreviewDir: e.dir,
		Executable: func() (string, error) { return kiln, nil },
		LookPath:   func(string) (string, error) { return "", errors.New("not on PATH") },
	}
	t.Setenv(clitest2.FakePreviewRecord, e.record)
	t.Setenv(clitest2.FakePreviewExit, "")
	t.Setenv(clitest2.FakePreviewStderr, "")
	return e
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// installFake puts the test binary at dir/kiln-preview, as a fake kiln-preview, and returns its path.
func installFake(t *testing.T, dir string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, clicore.PreviewBinary+exeSuffix())
	if err := os.Link(self, dst); err == nil {
		return dst
	}
	src, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return dst
}

func (e *previewEnv) Run(args ...string) int {
	e.stdout.Reset()
	e.stderr.Reset()
	return cliassetgraph.InternalRun(append([]string{"preview"}, args...), e.app)
}

// launched waits for the fake kiln-preview's record, since a slow start can outlast kiln's wait for it.
func (e *previewEnv) launched(t *testing.T) clitest2.FakeLaunch {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		data, err := os.ReadFile(e.record)
		if err == nil && len(data) > 0 {
			var l clitest2.FakeLaunch
			if err := json.Unmarshal(data, &l); err == nil {
				return l
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake kiln-preview never ran")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// decodePreview checks that stdout holds exactly one JSON document that starts with the fields every kiln document has, and returns it.
func decodePreview(t *testing.T, stdout string) (clicore.PreviewResult, map[string]any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON document:\n%s", stdout)
	}
	for _, k := range []string{"version", "command", "ok", "diagnostics"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("JSON lacks %q:\n%s", k, stdout)
		}
	}
	if raw["command"] != "preview" {
		t.Errorf("command = %v, want preview", raw["command"])
	}
	var doc clicore.PreviewResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	return doc, raw
}

// previewAsset returns the absolute paths of an example scene and its cutscene.
func previewAsset(t *testing.T) (scene, anim string) {
	t.Helper()
	scene, err := filepath.Abs(filepath.Join(clitest1.ModuleRoot, "examples/pelican/pelican.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	anim, err = filepath.Abs(filepath.Join(clitest1.ModuleRoot, "examples/pelican/pelican.cutscene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return scene, anim
}

// startServer runs a fake window: a previewipc server in this process that records the requests it gets.
func startServer(t *testing.T, dir string) <-chan previewipc.Request {
	t.Helper()
	s, err := previewipc.Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan previewipc.Request, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Serve(func(r previewipc.Request) error {
			got <- r
			return nil
		})
	}()
	t.Cleanup(func() {
		s.Close()
		<-done
	})
	return got
}

func TestPreviewLaunchesSibling(t *testing.T) {
	e := newPreviewEnv(t)
	fake := installFake(t, e.binDir)
	scene, anim := previewAsset(t)
	if code := e.Run(scene, "-anim", anim, "-json"); code != clicore.ExitOK {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, e.stdout, e.stderr)
	}
	doc, _ := decodePreview(t, e.stdout.String())
	if !doc.OK || doc.Mode != clicore.PreviewLaunched || doc.Binary != fake || doc.PID <= 0 || doc.Path != scene || doc.Anim != anim {
		t.Fatalf("result %+v, want ok, launched %s", doc, fake)
	}
	if doc.Log != filepath.Join(e.dir, clicore.PreviewLogName) {
		t.Errorf("log = %q", doc.Log)
	}
	l := e.launched(t)
	if want := []string{"-anim", anim, "-device", "auto", "--", scene}; !slices.Equal(l.Args, want) {
		t.Errorf("kiln-preview args %q, want %q", l.Args, want)
	}
	if l.Dir != e.dir {
		t.Errorf("kiln-preview endpoint dir %q, want %q", l.Dir, e.dir)
	}
}

func TestPreviewLaunchesFromPath(t *testing.T) {
	e := newPreviewEnv(t)
	pathDir := filepath.Join(filepath.Dir(e.binDir), "path")
	if err := os.MkdirAll(pathDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := installFake(t, pathDir)
	e.app.LookPath = func(name string) (string, error) {
		if name != clicore.PreviewBinary {
			t.Errorf("looked up %q on PATH", name)
		}
		return fake, nil
	}
	scene, _ := previewAsset(t)
	if code := e.Run(scene); code != clicore.ExitOK {
		t.Fatalf("exit %d\nstderr: %s", code, e.stderr)
	}
	if !strings.Contains(e.stdout.String(), "launched "+fake) {
		t.Errorf("stdout %q does not name %s", e.stdout, fake)
	}
	e.launched(t)
}

func TestPreviewReusesRunningWindow(t *testing.T) {
	e := newPreviewEnv(t)
	got := startServer(t, e.dir)
	scene, anim := previewAsset(t)
	// A relative path reaches the window as an absolute one.
	wd, _ := os.Getwd()
	rel, err := filepath.Rel(wd, scene)
	if err != nil {
		t.Fatal(err)
	}
	if code := e.Run(rel, "-anim", anim, "-json"); code != clicore.ExitOK {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, e.stdout, e.stderr)
	}
	doc, _ := decodePreview(t, e.stdout.String())
	if !doc.OK || doc.Mode != clicore.PreviewReused || doc.PID != os.Getpid() || doc.Binary != "" {
		t.Fatalf("result %+v, want ok, reused by pid %d", doc, os.Getpid())
	}
	select {
	case r := <-got:
		if r.Action != previewipc.ActionOpen || r.Path != scene || r.Anim != anim {
			t.Fatalf("window received %+v, want open %s with %s", r, scene, anim)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window received nothing")
	}
	if _, err := os.Stat(e.record); err == nil {
		t.Error("kiln preview launched kiln-preview although a window was running")
	}
}

func TestPreviewNewWindow(t *testing.T) {
	e := newPreviewEnv(t)
	got := startServer(t, e.dir)
	installFake(t, e.binDir)
	scene, _ := previewAsset(t)
	if code := e.Run("-new-window", scene, "-json"); code != clicore.ExitOK {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, e.stdout, e.stderr)
	}
	doc, _ := decodePreview(t, e.stdout.String())
	if doc.Mode != clicore.PreviewLaunched {
		t.Fatalf("mode %q, want launched", doc.Mode)
	}
	if l := e.launched(t); !slices.Contains(l.Args, "-new-window") {
		t.Errorf("kiln-preview args %q lack -new-window", l.Args)
	}
	select {
	case r := <-got:
		t.Fatalf("-new-window still sent %+v to the running window", r)
	default:
	}
}

func TestPreviewNotInstalled(t *testing.T) {
	e := newPreviewEnv(t)
	scene, _ := previewAsset(t)
	if code := e.Run(scene, "-json"); code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d\nstdout: %s", code, clicore.ExitFailed, e.stdout)
	}
	doc, raw := decodePreview(t, e.stdout.String())
	if doc.OK || raw["ok"] != false || !strings.Contains(doc.Error, "kiln-preview is not installed") || !strings.Contains(doc.Error, "headless-kiln/releases") || !strings.Contains(doc.Error, "go install ./cmd/kiln-preview") {
		t.Fatalf("result %+v, want a not-installed failure that says how to install", doc)
	}
	if code := e.Run(scene); code != clicore.ExitFailed {
		t.Fatalf("exit %d without -json, want %d", code, clicore.ExitFailed)
	}
	if e.stdout.Len() != 0 || !strings.Contains(e.stderr.String(), "kiln-preview is not installed") {
		t.Errorf("without -json: stdout %q, stderr %q", e.stdout, e.stderr)
	}
}

func TestPreviewLaunchFailure(t *testing.T) {
	e := newPreviewEnv(t)
	installFake(t, e.binDir)
	t.Setenv(clitest2.FakePreviewExit, "1")
	t.Setenv(clitest2.FakePreviewStderr, "kiln-preview: cannot load the asset")
	scene, _ := previewAsset(t)
	code := e.Run(scene, "-json")
	doc, _ := decodePreview(t, e.stdout.String())
	if code != clicore.ExitFailed || doc.OK || !strings.Contains(doc.Error, "cannot load the asset") {
		// A start slower than kiln's wait reports launched; only an early exit can be seen.
		if code == clicore.ExitOK && doc.Mode == clicore.PreviewLaunched {
			t.Skipf("the fake kiln-preview started slower than %v", clicore.PreviewLaunchWait)
		}
		t.Fatalf("exit %d, result %+v; want the failure quoting kiln-preview's stderr", code, doc)
	}
}

func TestPreviewInputErrors(t *testing.T) {
	e := newPreviewEnv(t)
	for _, tt := range []struct {
		name string
		args []string
		code int
	}{
		{"missing file", []string{filepath.Join(e.dir, "nope.glb"), "-json"}, clicore.ExitFailed},
		{"missing anim", []string{"-anim", filepath.Join(e.dir, "nope.cutscene.yaml"), filepath.Join(clitest1.ModuleRoot, "examples/pelican/pelican.scene.yaml"), "-json"}, clicore.ExitFailed},
		{"directory", []string{clitest1.ModuleRoot, "-json"}, clicore.ExitFailed},
		{"no path", []string{"-json"}, clicore.ExitUsage},
		{"two paths", []string{"a.glb", "b.glb", "-json"}, clicore.ExitUsage},
		{"unknown flag", []string{"-bogus", "-json"}, clicore.ExitUsage},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if code := e.Run(tt.args...); code != tt.code {
				t.Fatalf("exit %d, want %d\nstderr: %s", code, tt.code, e.stderr)
			}
			doc, _ := decodePreview(t, e.stdout.String())
			if doc.OK || doc.Error == "" {
				t.Fatalf("result %+v, want a failure", doc)
			}
		})
	}
}
