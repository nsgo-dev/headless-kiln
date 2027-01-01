package clitests5

import (
	"errors"
	"image"
	"image/gif"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
)

func TestFramesWritesFramesManifestAndSheet(t *testing.T) {
	dir, m := clitest3.RenderFrames(t)
	if got, want := clitest1.FrameFiles(t, dir), []string{"frame-000001.png", "frame-000002.png", "frame-000003.png"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("frames = %v, want %v", got, want)
	}
	if clitest1.Exists(filepath.Join(dir, cliassemble3.GifName)) || clitest1.Exists(filepath.Join(dir, cliassemble3.Mp4Name)) {
		t.Error("wrote a GIF or MP4 that was not asked for")
	}
	sceneData, _ := os.ReadFile(clitest1.SpinScene)
	animData, _ := os.ReadFile(clitest1.SpinAnim)
	if m.Scene != clitest1.SpinScene || m.SceneSHA256 != mediacore.SHA256(sceneData) || m.Anim != clitest1.SpinAnim || m.AnimSHA256 != mediacore.SHA256(animData) {
		t.Errorf("inputs = %q %s %q %s", m.Scene, m.SceneSHA256, m.Anim, m.AnimSHA256)
	}
	spinData, _ := os.ReadFile(clitest1.SpinAnimation)
	if want := []mediacore.InputFile{{File: clitest1.SpinAnimation, SHA256: mediacore.SHA256(spinData)}}; !reflect.DeepEqual(m.AnimFiles, want) {
		t.Errorf("animation files %+v, want %+v", m.AnimFiles, want)
	}
	if m.FPS != 12 || m.Frames != 3 || m.Length != 0.25 || m.Loop || m.Width != 32 || m.Height != 18 || m.SS != 1 {
		t.Errorf("fps %d frames %d length %v loop %v size %dx%d ss %d", m.FPS, m.Frames, m.Length, m.Loop, m.Width, m.Height, m.SS)
	}
	if m.Renderer != mediacore.Renderer || m.GOARCH != runtime.GOARCH || m.GoVersion != runtime.Version() {
		t.Errorf("renderer %q goarch %q go %q", m.Renderer, m.GOARCH, m.GoVersion)
	}
	if m.ContactSheet != cliassemble3.ContactName || m.GIF != "" || m.MP4 != "" || m.FFmpeg != "" {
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
		img := clitest1.ReadPNG(t, filepath.Join(dir, f.File))
		if img.Bounds() != image.Rect(0, 0, 32, 18) {
			t.Errorf("%s is %v, want 32x18", f.File, img.Bounds())
		}
		if h := renderanime.PixelHash(img); h != f.PixelSHA256 {
			t.Errorf("%s hashes to %s, manifest says %s", f.File, h, f.PixelSHA256)
		}
	}
	if h := clitest1.Hashes(m); h[1] == h[2] || h[2] == h[3] {
		t.Error("consecutive frames are identical: the animation did not pose the scene")
	}
	cols, rows := mediacore.SheetGrid(3)
	sheet := clitest1.ReadPNG(t, filepath.Join(dir, cliassemble3.ContactName))
	if want := image.Rect(0, 0, cols*32+(cols+1)*2, rows*18+(rows+1)*2); sheet.Bounds() != want {
		t.Errorf("contact sheet is %v, want %v", sheet.Bounds(), want)
	}
}

// TestFramesSelection checks -only and -range render just their frames under their own numbers, with the same pixels as a full run: each frame depends only on its number.
func TestFramesSelection(t *testing.T) {
	_, full := clitest3.RenderFrames(t)
	want := clitest1.Hashes(full)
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
			dir, m := clitest3.RenderFrames(t, tt.flags...)
			var names []string
			for _, n := range tt.frames {
				names = append(names, mediaexr.FrameName(n))
			}
			if got := clitest1.FrameFiles(t, dir); !reflect.DeepEqual(got, names) {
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
	dir, m := clitest3.RenderFrames(t, "-gif", "-sheet=false")
	if m.GIF != cliassemble3.GifName || m.ContactSheet != "" || clitest1.Exists(filepath.Join(dir, cliassemble3.ContactName)) {
		t.Errorf("gif %q sheet %q", m.GIF, m.ContactSheet)
	}
	f, err := os.Open(filepath.Join(dir, cliassemble3.GifName))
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
	dir, m := clitest3.RenderFrames(t, "-fps", "24", "-loop", "-gif", "-sheet=false")
	if m.FPS != 24 || m.Frames != 6 || !m.Loop || len(m.Rendered) != 6 || math.Abs(m.Rendered[1].T-1.0/24) > 1e-9 {
		t.Fatalf("fps %d frames %d loop %v rendered %d", m.FPS, m.Frames, m.Loop, len(m.Rendered))
	}
	f, err := os.Open(filepath.Join(dir, cliassemble3.GifName))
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
	code, stdout, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", dir, "-only", "1", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d; stderr:\n%s", code, stderr)
	}
	var doc cliassemble3.FramesResult
	clitest1.DecodeOne(t, stdout, &doc)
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
	if code, _, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", t.TempDir(), "-only", "1"); code != clicore.ExitOK || strings.Contains(stderr, "kiln frames: frame-") {
		t.Errorf("off a terminal: exit %d, stderr %q, want no line for each frame", code, stderr)
	}
}

// TestFramesModelClip renders a model's own clip without a cutscene, named with -clip or as its only one, and refuses a clip it does not have, a scene and a cutscene beside -clip.
func TestFramesModelClip(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	var first map[int]string
	for i, clip := range [][]string{{"-clip", "walk"}, nil} {
		out := filepath.Join(dir, "frames"+strconv.Itoa(i))
		code, stdout, stderr := clitest1.RunCapture(t, slices.Concat([]string{"frames", walk, "-fps", "10", "-only", "1,4", "-device", "cpu", "-size", clitest1.TinySize, "-o", out, "-json"}, clip)...)
		var doc cliassemble3.FramesResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitOK || doc.Manifest == nil {
			t.Fatalf("%v: exit %d, %+v, stderr %s", clip, code, doc, stderr)
		}
		if m := doc.Manifest; m.Clip != "walk" || m.Anim != "" || m.AnimSHA256 != "" || m.Frames != 10 || m.Length != 1 {
			t.Errorf("%v: clip %q, anim %q %q, %d frames, length %v; want walk's 10 frames in 1 s", clip, m.Clip, m.Anim, m.AnimSHA256, m.Frames, m.Length)
		}
		if got, want := clitest1.FrameFiles(t, out), []string{"frame-000001.png", "frame-000004.png"}; !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: frames %v, want %v", clip, got, want)
		}
		h := clitest1.Hashes(*doc.Manifest)
		if h[1] == h[4] {
			t.Errorf("%v: the clip did not pose the model", clip)
		}
		if first == nil {
			first = h
		} else if !maps.Equal(first, h) {
			t.Errorf("the only clip renders other frames than -clip walk: %v, %v", h, first)
		}
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{walk, "-clip", "run"}, `clip "run" not found; the model's clips are walk`},
		{[]string{walk, "-clip", "walk", "-anim", clitest1.SpinAnim}, "give one of them"},
		{[]string{clitest1.SpinScene, "-clip", "walk"}, "is a scene"},
		{[]string{filepath.Join("testdata", "assets-tiny.glb")}, "has no animation clip to play"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"frames", "-o", filepath.Join(dir, "none")}, tc.args...)...); code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("frames %v: exit %d, stderr %q; want %q", tc.args, code, stderr, tc.want)
		}
	}
}

// TestFramesModelSameOnReplicas renders a model on the studio's paper serially and on replicas, which the paper must light as it does the first scene: the frames are the same bytes, whatever the number of cores that chose the workers.
func TestFramesModelSameOnReplicas(t *testing.T) {
	dir := t.TempDir()
	walk := filepath.Join(dir, "walk.glb")
	clitest4.WritePlantedWalkGLB(t, walk)
	var want map[int]string
	for _, workers := range []string{"1", "3"} {
		out := filepath.Join(dir, "w"+workers)
		if code, _, stderr := clitest1.RunCapture(t, "frames", walk, "-fps", "6", "-device", "cpu", "-size", clitest1.TinySize, "-workers", workers, "-o", out); code != clicore.ExitOK {
			t.Fatalf("-workers %s: exit %d, stderr %s", workers, code, stderr)
		}
		m, err := mediacore.ReadManifest(filepath.Join(out, mediacore.ManifestName))
		if err != nil {
			t.Fatal(err)
		}
		if h := clitest1.Hashes(m); want == nil {
			want = h
		} else if !maps.Equal(want, h) {
			t.Errorf("-workers 1 and %s render different frames:\n%v\n%v", workers, want, h)
		}
	}
}

func TestFramesUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no scene", []string{"-anim", clitest1.SpinAnim}, "frames takes one scene or model file, got 0 arguments"},
		{"two scenes", []string{clitest1.SpinScene, clitest1.SpinScene, "-anim", clitest1.SpinAnim}, "frames takes one scene or model file, got 2 arguments"},
		{"no anim", []string{clitest1.SpinScene}, "frames needs -anim"},
		{"range and only", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-range", "1:2", "-only", "1"}, "-range and -only are mutually exclusive"},
		{"range syntax", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-range", "1-2"}, "-range wants A:B"},
		{"range reversed", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-range", "3:2"}, "1 <= A <= B"},
		{"range zero", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-range", "0:2"}, "1 <= A <= B"},
		{"range past end", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-range", "2:4"}, "-range 2:4 ends past the last frame, 3"},
		{"only syntax", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-only", "1,,2"}, "-only wants comma-separated"},
		{"only negative", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-only", "-1"}, "numbers from 1"},
		{"only past end", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-only", "1,4"}, "-only frame 4 is past the last frame, 3"},
		{"mp4 with gaps", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-only", "1,3", "-mp4"}, "-mp4 needs consecutive frames, got 1,3"},
		{"bad size", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", "0x5"}, "invalid value"},
		{"fps zero", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-fps", "0"}, "-fps"},
		{"fps too high", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-fps", "241"}, "-fps"},
		{"less than a frame", []string{clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-fps", "1"}, "less than one frame at -fps 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			args := append([]string{"frames", "-o", dir, "-size", clitest1.TinySize}, tt.args...)
			code, stdout, stderr := clitest1.RunCapture(t, args...)
			if code != clicore.ExitUsage || stdout != "" || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, stdout %q, stderr:\n%s\nwant exit 2 and %q", code, stdout, stderr, tt.want)
			}
			if clitest1.Exists(dir) {
				t.Error("a usage error created the output directory")
			}
		})
	}
}

func TestFramesAnimErrorsRenderNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	code, stdout, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.BadAnim, "-size", clitest1.TinySize, "-o", dir, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
	}
	var doc cliassemble3.FramesResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.OK || doc.Manifest != nil || len(doc.Diagnostics) == 0 || doc.Diagnostics[0].Code != diag.CodeAnimNodeMissing || doc.Diagnostics[0].Line != 8 {
		t.Errorf("document = %+v", doc)
	}
	if clitest1.Exists(dir) {
		t.Error("rendered although the animation has errors")
	}
	// Without -json the same diagnostic goes to stderr as a line.
	code, stdout, stderr = clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.BadAnim, "-o", dir)
	if code != clicore.ExitFailed || stdout != "" || !strings.Contains(stderr, "testdata/bad.cutscene.yaml:8:") || !strings.Contains(stderr, "error anim-node-missing") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestFramesEmptyRender(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	code, stdout, stderr := clitest1.RunCapture(t, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", dir, "-camera", "cam_up", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
	}
	var doc cliassemble3.FramesResult
	clitest1.DecodeOne(t, stdout, &doc)
	i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeEmptyRender })
	if doc.OK || i < 0 {
		t.Fatalf("document = %+v", doc)
	}
	if d := doc.Diagnostics[i]; d.Severity != diag.Error || d.Stage != diag.StageRender || !reflect.DeepEqual(d.Frames, [][2]int{{1, 3}}) {
		t.Errorf("empty-render = %+v", d)
	}
	// The frames are still written, so the agent can look at what the camera sees.
	if doc.Manifest == nil || len(doc.Manifest.Rendered) != 3 || len(clitest1.FrameFiles(t, dir)) != 3 {
		t.Errorf("manifest %+v, files %v", doc.Manifest, clitest1.FrameFiles(t, dir))
	}
}

func TestFramesMP4WithoutFFmpeg(t *testing.T) {
	noFFmpeg := func(string) (string, error) { return "", errors.New("not here") }
	for _, asJSON := range []bool{false, true} {
		t.Run(map[bool]string{false: "text", true: "json"}[asJSON], func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			args := []string{"frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", dir, "-range", "2:3", "-mp4"}
			if asJSON {
				args = append(args, "-json")
			}
			code, stdout, stderr := clitest1.RunApp(t, noFFmpeg, args...)
			if code != clicore.ExitFailed {
				t.Fatalf("exit %d, want 1; stderr:\n%s", code, stderr)
			}
			m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
			if err != nil {
				t.Fatal(err)
			}
			if want := mediaexr.FFmpegCommand(dir, 2, 12, filepath.Join(dir, cliassemble3.Mp4Name)); m.FFmpeg != want {
				t.Errorf("manifest ffmpeg = %q, want %q", m.FFmpeg, want)
			}
			if m.MP4 != "" || clitest1.Exists(filepath.Join(dir, cliassemble3.Mp4Name)) || len(clitest1.FrameFiles(t, dir)) != 2 {
				t.Errorf("mp4 %q, frames %v", m.MP4, clitest1.FrameFiles(t, dir))
			}
			if !strings.Contains(stderr, mediaexr.ErrNoFFmpeg.Error()) || !strings.Contains(stderr, m.FFmpeg) {
				t.Errorf("stderr does not say ffmpeg is missing with the command:\n%s", stderr)
			}
			if asJSON {
				var doc cliassemble3.FramesResult
				clitest1.DecodeOne(t, stdout, &doc)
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
	code, _, stderr := clitest1.RunApp(t, look, "frames", clitest1.SpinScene, "-anim", clitest1.SpinAnim, "-size", clitest1.TinySize, "-o", dir, "-range", "1:2", "-mp4")
	if code != clicore.ExitFailed || !strings.Contains(stderr, stale) || called {
		t.Errorf("exit %d, looked for ffmpeg %v, stderr:\n%s", code, called, stderr)
	}
	if clitest1.Exists(filepath.Join(dir, mediaexr.FrameName(1))) {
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
		{"", "0,3", 4, []int{1, 4}},
	}
	for _, tt := range tests {
		s, err := cliassemble3.ParseSelection(tt.span, tt.only)
		if err != nil {
			t.Fatalf("parseSelection(%q, %q): %v", tt.span, tt.only, err)
		}
		got, err := s.InternalFrames(tt.total)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseSelection(%q, %q).frames(%d) = %v, %v; want %v", tt.span, tt.only, tt.total, got, err, tt.want)
		}
	}
	for _, bad := range [][2]string{{"1:", ""}, {":2", ""}, {"a:b", ""}, {"", "x"}, {"", "-1"}, {"", ","}} {
		if _, err := cliassemble3.ParseSelection(bad[0], bad[1]); err == nil {
			t.Errorf("parseSelection(%q, %q) succeeded", bad[0], bad[1])
		} else if _, ok := errors.AsType[*clicore.UsageError](err); !ok {
			t.Errorf("parseSelection(%q, %q) = %v, not a usage error", bad[0], bad[1], err)
		}
	}
}

// The timeline holds the light still so only the cloth can change the pixels.
func TestClothFrames(t *testing.T) {
	dir := t.TempDir()
	src := clitest1.WriteTestFile(t, filepath.Join(dir, "fabric.scene.yaml"), `version: 4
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
	clitest1.WriteTestFile(t, filepath.Join(dir, "hold.animation.yaml"), `type: animation
version: 1
length: 1
tracks:
  - property: "x"
    keys: [{time: 0, value: 0}, {time: 1, value: 0}]
`)
	cut := clitest1.WriteTestFile(t, filepath.Join(dir, "fabric.cutscene.yaml"), `version: 2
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
		code, _, msg := clitest1.RunCapture(t, append([]string{op, src, "-anim", cut, "-fps", "4", "-size", "96x64", "-device", "cpu", "-o", out}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("%s: %d %s", op, code, msg)
		}
	}
	one, many := t.TempDir(), t.TempDir()
	run("frames", one, "-workers", "1")
	run("frames", many, "-workers", "3")
	single := filepath.Join(dir, "pose.png")
	run("render", single, "-t", "0.5")
	frames := clitest1.FrameFiles(t, one)
	if len(frames) != 4 {
		t.Fatalf("frames: %v", frames)
	}
	for _, name := range frames {
		if !reflect.DeepEqual(clitest1.ReadPNG(t, filepath.Join(one, name)), clitest1.ReadPNG(t, filepath.Join(many, name))) {
			t.Fatalf("%s depends on worker count", name)
		}
	}
	posed := clitest1.ReadPNG(t, single)
	if !reflect.DeepEqual(posed, clitest1.ReadPNG(t, filepath.Join(one, frames[2]))) {
		t.Fatal("single frame differs from sequential rendering")
	}
	if reflect.DeepEqual(posed, clitest1.ReadPNG(t, filepath.Join(one, frames[0]))) {
		t.Fatal("cloth stayed at rest")
	}
}
