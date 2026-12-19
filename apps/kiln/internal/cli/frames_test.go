package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/gif"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
)

// The fixture: a box on a pivot that spins 360 degrees per second about Y, three frames at 12 fps, rendered at 32x18.
const (
	spinScene = "testdata/spin.scene.yaml"
	spinAnim  = "testdata/spin.cutscene.yaml"
	badAnim   = "testdata/bad.cutscene.yaml"
	// spinAnimation is the animation file spinAnim plays, as the manifest names it.
	spinAnimation = "testdata/spin.animation.yaml"
	tinySize      = "32x18"
)

// runApp runs kiln with args on an app whose lookPath is lookPath.
func runApp(t *testing.T, lookPath func(string) (string, error), args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(args, &app{stdin: strings.NewReader(""), stdout: &out, stderr: &errOut, lookPath: lookPath})
	return code, out.String(), errOut.String()
}

// decodeOne decodes stdout as exactly one JSON document into v.
func decodeOne(t *testing.T, stdout string, v any) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(stdout))
	if err := dec.Decode(v); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if dec.More() {
		t.Fatalf("stdout holds more than one JSON value:\n%s", stdout)
	}
}

// readPNG decodes the PNG at path as RGBA.
func readPNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba
}

// frameFiles returns the frame-*.png names in dir, sorted.
func frameFiles(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "frame-*.png"))
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range names {
		names[i] = filepath.Base(n)
	}
	slices.Sort(names)
	return names
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// hashes maps each rendered frame of m to its pixel hash.
func hashes(m mediacore.Manifest) map[int]string {
	h := map[int]string{}
	for _, f := range m.Rendered {
		h[f.Frame] = f.PixelSHA256
	}
	return h
}

// renderFrames runs kiln frames on the fixture into a new directory with extra flags, requires exit 0, and returns the directory and its manifest.
func renderFrames(t *testing.T, extra ...string) (string, mediacore.Manifest) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "out")
	args := append([]string{"frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", dir}, extra...)
	code, stdout, stderr := runCapture(t, args...)
	if code != ExitOK {
		t.Fatalf("kiln %s = exit %d; stderr:\n%s", strings.Join(args, " "), code, stderr)
	}
	if stdout != dir+"\n" {
		t.Errorf("stdout = %q, want the output directory", stdout)
	}
	m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	return dir, m
}

func TestFramesWritesFramesManifestAndSheet(t *testing.T) {
	dir, m := renderFrames(t)
	if got, want := frameFiles(t, dir), []string{"frame-000001.png", "frame-000002.png", "frame-000003.png"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("frames = %v, want %v", got, want)
	}
	if exists(filepath.Join(dir, gifName)) || exists(filepath.Join(dir, mp4Name)) {
		t.Error("wrote a GIF or MP4 that was not asked for")
	}
	sceneData, _ := os.ReadFile(spinScene)
	animData, _ := os.ReadFile(spinAnim)
	if m.Scene != spinScene || m.SceneSHA256 != mediacore.SHA256(sceneData) || m.Anim != spinAnim || m.AnimSHA256 != mediacore.SHA256(animData) {
		t.Errorf("inputs = %q %s %q %s", m.Scene, m.SceneSHA256, m.Anim, m.AnimSHA256)
	}
	spinData, _ := os.ReadFile(spinAnimation)
	if want := []mediacore.InputFile{{File: spinAnimation, SHA256: mediacore.SHA256(spinData)}}; !reflect.DeepEqual(m.AnimFiles, want) {
		t.Errorf("animation files %+v, want %+v", m.AnimFiles, want)
	}
	if m.FPS != 12 || m.Frames != 3 || m.Length != 0.25 || m.Loop || m.Width != 32 || m.Height != 18 || m.SS != 1 {
		t.Errorf("fps %d frames %d length %v loop %v size %dx%d ss %d", m.FPS, m.Frames, m.Length, m.Loop, m.Width, m.Height, m.SS)
	}
	if m.Renderer != mediacore.Renderer || m.GOARCH != runtime.GOARCH || m.GoVersion != runtime.Version() {
		t.Errorf("renderer %q goarch %q go %q", m.Renderer, m.GOARCH, m.GoVersion)
	}
	if m.ContactSheet != contactName || m.GIF != "" || m.MP4 != "" || m.FFmpeg != "" {
		t.Errorf("outputs: sheet %q gif %q mp4 %q ffmpeg %q", m.ContactSheet, m.GIF, m.MP4, m.FFmpeg)
	}
	if len(m.Rendered) != 3 {
		t.Fatalf("rendered %d frames, want 3", len(m.Rendered))
	}
	for i, f := range m.Rendered {
		n := i + 1
		if f.Frame != n || math.Abs(f.T-float64(n-1)/12) > 1e-9 || f.CameraTrack != "" || f.File != mediaexr.FrameName(n) || f.MS < 0 {
			t.Errorf("rendered[%d] = %+v", i, f)
		}
		img := readPNG(t, filepath.Join(dir, f.File))
		if img.Bounds() != image.Rect(0, 0, 32, 18) {
			t.Errorf("%s is %v, want 32x18", f.File, img.Bounds())
		}
		if h := renderanime.PixelHash(img); h != f.PixelSHA256 {
			t.Errorf("%s hashes to %s, manifest says %s", f.File, h, f.PixelSHA256)
		}
	}
	if h := hashes(m); h[1] == h[2] || h[2] == h[3] {
		t.Error("consecutive frames are identical: the animation did not pose the scene")
	}
	cols, rows := mediacore.SheetGrid(3)
	sheet := readPNG(t, filepath.Join(dir, contactName))
	if want := image.Rect(0, 0, cols*32+(cols+1)*2, rows*18+(rows+1)*2); sheet.Bounds() != want {
		t.Errorf("contact sheet is %v, want %v", sheet.Bounds(), want)
	}
}

// TestFramesSelection checks -only and -range render just their frames under their own numbers, with the same pixels as a full run: each frame depends only on its number.
func TestFramesSelection(t *testing.T) {
	_, full := renderFrames(t)
	want := hashes(full)
	tests := []struct {
		flags  []string
		frames []int
	}{
		{[]string{"-only", "3,1,3"}, []int{1, 3}},
		{[]string{"-only", "2"}, []int{2}},
		{[]string{"-range", "2:3"}, []int{2, 3}},
		{[]string{"-range", "1:3"}, []int{1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.flags, " "), func(t *testing.T) {
			dir, m := renderFrames(t, tt.flags...)
			var names []string
			for _, n := range tt.frames {
				names = append(names, mediaexr.FrameName(n))
			}
			if got := frameFiles(t, dir); !reflect.DeepEqual(got, names) {
				t.Errorf("frames = %v, want %v", got, names)
			}
			var got []int
			for _, f := range m.Rendered {
				got = append(got, f.Frame)
				if f.PixelSHA256 != want[f.Frame] {
					t.Errorf("frame %d hash %s, full run %s", f.Frame, f.PixelSHA256, want[f.Frame])
				}
			}
			if !reflect.DeepEqual(got, tt.frames) || m.Frames != 3 {
				t.Errorf("rendered %v of %d, want %v of 3", got, m.Frames, tt.frames)
			}
		})
	}
}

func TestFramesGIFAndNoSheet(t *testing.T) {
	dir, m := renderFrames(t, "-gif", "-sheet=false")
	if m.GIF != gifName || m.ContactSheet != "" || exists(filepath.Join(dir, contactName)) {
		t.Errorf("gif %q sheet %q", m.GIF, m.ContactSheet)
	}
	f, err := os.Open(filepath.Join(dir, gifName))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 || g.Config.Width != 32 || g.Config.Height != 18 {
		t.Errorf("GIF has %d frames at %dx%d, want 3 at 32x18", len(g.Image), g.Config.Width, g.Config.Height)
	}
	// The fixture does not loop, and the delay is round(100/12) hundredths.
	if g.LoopCount != -1 || g.Delay[0] != 8 {
		t.Errorf("loop count %d, delay %d", g.LoopCount, g.Delay[0])
	}
}

// TestFramesFPSAndLoop checks that -fps sets the frame count and times and -loop makes the GIF repeat.
func TestFramesFPSAndLoop(t *testing.T) {
	dir, m := renderFrames(t, "-fps", "24", "-loop", "-gif", "-sheet=false")
	if m.FPS != 24 || m.Frames != 6 || !m.Loop || len(m.Rendered) != 6 || math.Abs(m.Rendered[1].T-1.0/24) > 1e-9 {
		t.Fatalf("fps %d frames %d loop %v rendered %d", m.FPS, m.Frames, m.Loop, len(m.Rendered))
	}
	f, err := os.Open(filepath.Join(dir, gifName))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if g.LoopCount != 0 || g.Delay[0] != 4 {
		t.Errorf("loop count %d, delay %d", g.LoopCount, g.Delay[0])
	}
}

func TestFramesJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	code, stdout, stderr := runCapture(t, "frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", dir, "-only", "1", "-json")
	if code != ExitOK {
		t.Fatalf("exit %d; stderr:\n%s", code, stderr)
	}
	var doc framesResult
	decodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "frames" || doc.Version != 1 || doc.Dir != dir || doc.Diagnostics == nil || doc.Manifest == nil {
		t.Fatalf("document = %+v", doc)
	}
	m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*doc.Manifest, m) {
		t.Errorf("JSON manifest differs from manifest.json:\n%+v\n%+v", *doc.Manifest, m)
	}
	if strings.Contains(stderr, "kiln frames: frame-") {
		t.Errorf("-json printed per-frame progress on stderr: %q", stderr)
	}
	if code, _, stderr := runCapture(t, "frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", t.TempDir(), "-only", "1"); code != ExitOK || !strings.Contains(stderr, "kiln frames: frame-000001.png (1/1)") {
		t.Errorf("without -json: exit %d, no progress on stderr: %q", code, stderr)
	}
}

func TestFramesUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no scene", []string{"-anim", spinAnim}, "frames takes one scene file, got 0 arguments"},
		{"two scenes", []string{spinScene, spinScene, "-anim", spinAnim}, "frames takes one scene file, got 2 arguments"},
		{"no anim", []string{spinScene}, "frames needs -anim"},
		{"range and only", []string{spinScene, "-anim", spinAnim, "-range", "1:2", "-only", "1"}, "-range and -only are mutually exclusive"},
		{"range syntax", []string{spinScene, "-anim", spinAnim, "-range", "1-2"}, "-range wants A:B"},
		{"range reversed", []string{spinScene, "-anim", spinAnim, "-range", "3:2"}, "1 <= A <= B"},
		{"range zero", []string{spinScene, "-anim", spinAnim, "-range", "0:2"}, "1 <= A <= B"},
		{"range past end", []string{spinScene, "-anim", spinAnim, "-range", "2:4"}, "-range 2:4 ends past the last frame, 3"},
		{"only syntax", []string{spinScene, "-anim", spinAnim, "-only", "1,,2"}, "-only wants comma-separated"},
		{"only zero", []string{spinScene, "-anim", spinAnim, "-only", "0"}, "1-based"},
		{"only past end", []string{spinScene, "-anim", spinAnim, "-only", "1,4"}, "-only frame 4 is past the last frame, 3"},
		{"mp4 with gaps", []string{spinScene, "-anim", spinAnim, "-only", "1,3", "-mp4"}, "-mp4 needs consecutive frames, got 1,3"},
		{"bad size", []string{spinScene, "-anim", spinAnim, "-size", "0x5"}, "invalid value"},
		{"fps zero", []string{spinScene, "-anim", spinAnim, "-fps", "0"}, "-fps"},
		{"fps too high", []string{spinScene, "-anim", spinAnim, "-fps", "241"}, "-fps"},
		{"loop with a fractional frame count", []string{spinScene, "-anim", spinAnim, "-fps", "10", "-loop"}, "-loop needs a length that is a whole number of frames"},
		{"less than a frame", []string{spinScene, "-anim", spinAnim, "-fps", "1"}, "less than one frame at -fps 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			args := append([]string{"frames", "-o", dir, "-size", tinySize}, tt.args...)
			code, stdout, stderr := runCapture(t, args...)
			if code != ExitUsage || stdout != "" || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, stdout %q, stderr:\n%s\nwant exit 2 and %q", code, stdout, stderr, tt.want)
			}
			if exists(dir) {
				t.Error("a usage error created the output directory")
			}
		})
	}
}

func TestFramesAnimErrorsRenderNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	code, stdout, stderr := runCapture(t, "frames", spinScene, "-anim", badAnim, "-size", tinySize, "-o", dir, "-json")
	if code != ExitFailed {
		t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
	}
	var doc framesResult
	decodeOne(t, stdout, &doc)
	if doc.OK || doc.Manifest != nil || len(doc.Diagnostics) == 0 || doc.Diagnostics[0].Code != diag.CodeAnimNodeMissing || doc.Diagnostics[0].Line != 8 {
		t.Errorf("document = %+v", doc)
	}
	if exists(dir) {
		t.Error("rendered although the animation has errors")
	}
	// Without -json the same diagnostic goes to stderr as a line.
	code, stdout, stderr = runCapture(t, "frames", spinScene, "-anim", badAnim, "-o", dir)
	if code != ExitFailed || stdout != "" || !strings.Contains(stderr, "testdata/bad.cutscene.yaml:8:") || !strings.Contains(stderr, "error anim-node-missing") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestFramesEmptyRender(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	code, stdout, stderr := runCapture(t, "frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", dir, "-camera", "cam_up", "-json")
	if code != ExitFailed {
		t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
	}
	var doc framesResult
	decodeOne(t, stdout, &doc)
	i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeEmptyRender })
	if doc.OK || i < 0 {
		t.Fatalf("document = %+v", doc)
	}
	if d := doc.Diagnostics[i]; d.Severity != diag.Error || d.Stage != diag.StageRender || !reflect.DeepEqual(d.Frames, [][2]int{{1, 3}}) {
		t.Errorf("empty-render = %+v", d)
	}
	// The frames are still written, so the agent can look at what the camera sees.
	if doc.Manifest == nil || len(doc.Manifest.Rendered) != 3 || len(frameFiles(t, dir)) != 3 {
		t.Errorf("manifest %+v, files %v", doc.Manifest, frameFiles(t, dir))
	}
}

func TestFramesMP4WithoutFFmpeg(t *testing.T) {
	noFFmpeg := func(string) (string, error) { return "", errors.New("not here") }
	for _, asJSON := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "json"}[asJSON], func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			args := []string{"frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", dir, "-range", "2:3", "-mp4"}
			if asJSON {
				args = append(args, "-json")
			}
			code, stdout, stderr := runApp(t, noFFmpeg, args...)
			if code != ExitFailed {
				t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
			}
			m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
			if err != nil {
				t.Fatal(err)
			}
			if want := mediaexr.FFmpegCommand(dir, 2, 12, filepath.Join(dir, mp4Name)); m.FFmpeg != want {
				t.Errorf("manifest ffmpeg = %q, want %q", m.FFmpeg, want)
			}
			if m.MP4 != "" || exists(filepath.Join(dir, mp4Name)) || len(frameFiles(t, dir)) != 2 {
				t.Errorf("mp4 %q, frames %v", m.MP4, frameFiles(t, dir))
			}
			if !strings.Contains(stderr, mediaexr.ErrNoFFmpeg.Error()) || !strings.Contains(stderr, m.FFmpeg) {
				t.Errorf("stderr does not say ffmpeg is missing with the command:\n%s", stderr)
			}
			if asJSON {
				var doc framesResult
				decodeOne(t, stdout, &doc)
				if doc.OK || !strings.Contains(doc.Error, mediaexr.ErrNoFFmpeg.Error()) || doc.Manifest == nil || doc.Manifest.FFmpeg != m.FFmpeg {
					t.Errorf("document = %+v", doc)
				}
			}
		})
	}
}

// TestFramesMP4RefusesStaleFrame checks that a frame left right after the selection, which ffmpeg would encode too, stops the run before anything renders.
func TestFramesMP4RefusesStaleFrame(t *testing.T) {
	dir := t.TempDir()
	stale := filepath.Join(dir, mediaexr.FrameName(3))
	if err := os.WriteFile(stale, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	called := false
	look := func(string) (string, error) { called = true; return "", errors.New("not here") }
	code, _, stderr := runApp(t, look, "frames", spinScene, "-anim", spinAnim, "-size", tinySize, "-o", dir, "-range", "1:2", "-mp4")
	if code != ExitFailed || !strings.Contains(stderr, stale) || called {
		t.Errorf("exit %d, looked for ffmpeg %v, stderr:\n%s", code, called, stderr)
	}
	if exists(filepath.Join(dir, mediaexr.FrameName(1))) {
		t.Error("rendered before refusing")
	}
}

func TestParseSelection(t *testing.T) {
	tests := []struct {
		span, only string
		total      int
		want       []int
	}{
		{"", "", 4, []int{1, 2, 3, 4}},
		{"2:2", "", 4, []int{2}},
		{"1:4", "", 4, []int{1, 2, 3, 4}},
		{"", "4, 2,2", 4, []int{2, 4}},
	}
	for _, tt := range tests {
		s, err := parseSelection(tt.span, tt.only)
		if err != nil {
			t.Fatalf("parseSelection(%q, %q): %v", tt.span, tt.only, err)
		}
		got, err := s.frames(tt.total)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseSelection(%q, %q).frames(%d) = %v, %v; want %v", tt.span, tt.only, tt.total, got, err, tt.want)
		}
	}
	for _, bad := range [][2]string{{"1:", ""}, {":2", ""}, {"a:b", ""}, {"", "x"}, {"", "-1"}, {"", ","}} {
		if _, err := parseSelection(bad[0], bad[1]); err == nil {
			t.Errorf("parseSelection(%q, %q) succeeded", bad[0], bad[1])
		} else if _, ok := errors.AsType[*usageError](err); !ok {
			t.Errorf("parseSelection(%q, %q) = %v, not a usage error", bad[0], bad[1], err)
		}
	}
}

// The timeline holds the light still so only the cloth can change the pixels.
func TestClothFrames(t *testing.T) {
	dir := t.TempDir()
	src := writeTestFile(t, filepath.Join(dir, "fabric.scene.yaml"), `version: 4
name: Fabric
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.5
        posZ: 3
        rotX: -0.2
        camera: {fov: 45, current: true}
      - id: sun
        rotX: -0.8
        light: {kind: directional}
      - id: sheet
        "y": 1.2
        components:
          cloth3d: {width: 1.6, height: 1.4, cols: 8, rows: 8, pins: [topLeft, topRight]}
`)
	writeTestFile(t, filepath.Join(dir, "hold.animation.yaml"), `type: animation
version: 1
length: 1
tracks:
  - property: "x"
    keys: [{time: 0, value: 0}, {time: 1, value: 0}]
`)
	cut := writeTestFile(t, filepath.Join(dir, "fabric.cutscene.yaml"), `version: 2
kind: timeline
scene: fabric.scene.yaml
length: 1s
tracks:
  - id: hold
    kind: animation
    target: sun
    clips:
      - {start: 0s, duration: 1s, animation: hold.animation.yaml}
`)
	run := func(op, out string, args ...string) {
		t.Helper()
		code, _, msg := runCapture(t, append([]string{op, src, "-anim", cut, "-fps", "4", "-size", "96x64", "-device", "cpu", "-o", out}, args...)...)
		if code != ExitOK {
			t.Fatalf("%s: %d %s", op, code, msg)
		}
	}
	one, many := t.TempDir(), t.TempDir()
	run("frames", one, "-workers", "1")
	run("frames", many, "-workers", "3")
	single := filepath.Join(dir, "pose.png")
	run("render", single, "-t", "0.5")
	frames := frameFiles(t, one)
	if len(frames) != 4 {
		t.Fatalf("frames: %v", frames)
	}
	for _, name := range frames {
		if !reflect.DeepEqual(readPNG(t, filepath.Join(one, name)), readPNG(t, filepath.Join(many, name))) {
			t.Fatalf("%s depends on worker count", name)
		}
	}
	posed := readPNG(t, single)
	if !reflect.DeepEqual(posed, readPNG(t, filepath.Join(one, frames[2]))) {
		t.Fatal("single frame differs from sequential rendering")
	}
	if reflect.DeepEqual(posed, readPNG(t, filepath.Join(one, frames[0]))) {
		t.Fatal("cloth stayed at rest")
	}
}
