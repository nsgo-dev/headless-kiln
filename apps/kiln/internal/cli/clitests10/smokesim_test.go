package clitests10

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

func TestSmokesimSheetAtlasAndCompanions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "smoke.png")
	doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(out, "-type", "both", "-normals", "-motion-vectors", "-loop", "-warmup", "0", "-atlas-format", "kiln"))
	if !doc.OK || doc.Command != "smokesim" || doc.Frames != 5 || doc.Cols != 3 || doc.Rows != 2 || doc.LoopFrames != 1 || doc.Steps != 6 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	// A 1x2x1 m domain seen from the front is twice as tall as wide.
	if doc.Grid != [3]int{8, 16, 8} || doc.CellWidth != 8 || doc.CellHeight != 16 || doc.Width != 24 || doc.Height != 32 {
		t.Fatalf("unexpected layout: grid %v cell %dx%d sheet %dx%d", doc.Grid, doc.CellWidth, doc.CellHeight, doc.Width, doc.Height)
	}
	for _, p := range []string{out, doc.NormalAtlas, doc.MotionAtlas} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != doc.Width || cfg.Height != doc.Height {
			t.Fatalf("%s: %dx%d, %v; want %dx%d", p, cfg.Width, cfg.Height, err, doc.Width, doc.Height)
		}
	}
	if doc.NormalAtlas != spritesheet.NormalAtlasPath(out) || doc.MotionAtlas != spritesheet.MotionAtlasPath(out) {
		t.Fatalf("companion paths %q and %q", doc.NormalAtlas, doc.MotionAtlas)
	}
	data, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	var at spritesheet.Atlas
	if err := json.Unmarshal(data, &at); err != nil {
		t.Fatalf("atlas: %v", err)
	}
	if at.Image != "smoke.png" || at.NormalAtlas != "smoke_normal.png" || at.MotionAtlas != "smoke_motion.png" || at.MotionRange != 0.1 || at.FPS != 24 || !at.Loop || len(at.Frames) != 5 || len(at.Clips) != 1 || at.Clips[0].Frames != 5 {
		t.Fatalf("unexpected atlas: %+v", at)
	}
	for i, f := range at.Frames {
		if f.X != i%3*8 || f.Y != i/3*16 || f.W != 8 || f.H != 16 || f.Frame != i+1 {
			t.Fatalf("frame %d at %d,%d %dx%d", i, f.X, f.Y, f.W, f.H)
		}
	}
	if _, err := os.Stat(doc.ImportSidecar); err != nil {
		t.Fatalf("import sidecar: %v", err)
	}
}

func TestSmokesimTexturePackerAtlasHasClipTag(t *testing.T) {
	dir := t.TempDir()
	doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "fx.png"), "-view", "top", "-emitter", "box", "-emitter-size", "0.3,0.1,0.3"))
	if doc.CellWidth != 16 || doc.CellHeight != 16 {
		t.Fatalf("top view of a 1x1 m floor: cell %dx%d", doc.CellWidth, doc.CellHeight)
	}
	data, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	var tp struct {
		Frames map[string]json.RawMessage `json:"frames"`
		Meta   struct {
			Image     string `json:"image"`
			FrameTags []struct {
				Name     string `json:"name"`
				From, To int
			} `json:"frameTags"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &tp); err != nil {
		t.Fatal(err)
	}
	if len(tp.Frames) != 5 || tp.Meta.Image != "fx.png" || len(tp.Meta.FrameTags) != 1 || tp.Meta.FrameTags[0].Name != "smoke" || tp.Meta.FrameTags[0].To != 4 {
		t.Fatalf("unexpected texturepacker atlas: %s", data)
	}
}

func TestSmokesimDeterministic(t *testing.T) {
	dir := t.TempDir()
	var sheets [2][]byte
	for i := range sheets {
		out := filepath.Join(dir, "run"+string(rune('a'+i))+".png")
		clitest3.RunSmokesim(t, clitest3.SmokesimTiny(out, "-type", "both", "-seed", "3", "-normals"))
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		sheets[i] = b
	}
	if !bytes.Equal(sheets[0], sheets[1]) {
		t.Fatal("two runs wrote different sheets")
	}
	other := filepath.Join(dir, "other.png")
	clitest3.RunSmokesim(t, clitest3.SmokesimTiny(other, "-type", "both", "-seed", "4", "-normals"))
	if b, _ := os.ReadFile(other); bytes.Equal(b, sheets[0]) {
		t.Fatal("-seed does not change the turbulence")
	}
}

func TestSmokesimMeshEmitter(t *testing.T) {
	dir := t.TempDir()
	mesh := filepath.Join(dir, "cube.obj")
	obj := "v -1 -1 -1\nv 1 -1 -1\nv 1 1 -1\nv -1 1 -1\nv -1 -1 1\nv 1 -1 1\nv 1 1 1\nv -1 1 1\n" +
		"f 1 3 2\nf 1 4 3\nf 5 6 7\nf 5 7 8\nf 1 2 6\nf 1 6 5\nf 4 7 3\nf 4 8 7\nf 1 5 8\nf 1 8 4\nf 2 3 7\nf 2 7 6\n"
	if err := os.WriteFile(mesh, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "mesh.png"), "-emitter", "mesh:"+mesh, "-emitter-size", "0.4"))
	if doc.PeakDensity < 0.5 {
		t.Fatalf("mesh emitter gave peak density %g", doc.PeakDensity)
	}
}

func TestSmokesimUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "s.png")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"smokesim"}, "needs -o"},
		{[]string{"smokesim", "-o", filepath.Join(dir, "s.jpg")}, "must end with .png"},
		{[]string{"smokesim", "-o", out, "extra"}, "no positional arguments"},
		{[]string{"smokesim", "-o", out, "-frames", "0"}, "-frames"},
		{[]string{"smokesim", "-o", out, "-fps", "60", "-substeps", "8"}, "fps*substeps"},
		{[]string{"smokesim", "-o", out, "-view", "iso"}, "-view"},
		{[]string{"smokesim", "-o", out, "-type", "water"}, "flow type"},
		{[]string{"smokesim", "-o", out, "-emitter", "cone"}, "unknown shape"},
		{[]string{"smokesim", "-o", out, "-emitter", "mesh:"}, "needs a file"},
		{[]string{"smokesim", "-o", out, "-domain", "1,0,1"}, "-domain"},
		{[]string{"smokesim", "-o", out, "-resolution", "512"}, "resolution"},
		{[]string{"smokesim", "-o", out, "-buoyancy-heat", "NaN"}, "buoyancy"},
		{[]string{"smokesim", "-o", out, "-loop-frames", "2"}, "needs -loop"},
		{[]string{"smokesim", "-o", out, "-loop", "-frames", "4", "-loop-frames", "5"}, "-loop-frames"},
		{[]string{"smokesim", "-o", out, "-atlas-format", "xml"}, "-atlas-format"},
		{[]string{"smokesim", "-o", out, "-light", "0,0,0"}, "-light"},
		{[]string{"smokesim", "-o", out, "-device", "tpu"}, "-device"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: exit=%d stderr=%q, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}

// TestSmokesimLoopWarmsUp holds that a looping sheet starts two seconds in, where the gas is steady, unless -warmup says otherwise or a burst is to be seen.
func TestSmokesimLoopWarmsUp(t *testing.T) {
	dir := t.TempDir()
	steps := func(name string, extra ...string) int {
		return clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, name+".png"), append(extra, "-fps", "12", "-substeps", "1", "-loop")...)).Steps
	}
	if loop, burst, none := steps("loop"), steps("burst", "-burst", "0.2"), steps("none", "-warmup", "0"); loop != none+24 || burst != none {
		t.Errorf("-loop runs %d steps, %d with a burst and %d without a warm-up, want 24 more without a burst alone", loop, burst, none)
	}
}

// TestSmokesimCLIDevice holds -device to the CPU solver where NSGo Game's GPU gas solver cannot run: auto falls back and says why, and gpu with fire or turbulence is a usage error. internal/cli's tests link no GPU, so auto falls back without them too and must write the cpu's pixels.
func TestSmokesimCLIDevice(t *testing.T) {
	dir := t.TempDir()
	cpu := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "cpu.png"), "-turbulence", "0"))
	if cpu.Device != "cpu" || cpu.DeviceFallback != "" {
		t.Fatalf("default -device: device %q, fallback %q", cpu.Device, cpu.DeviceFallback)
	}
	auto := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "auto.png"), "-turbulence", "0", "-device", "auto"))
	if auto.Device != "cpu" || auto.DeviceFallback == "" || auto.PixelSHA256 != cpu.PixelSHA256 {
		t.Fatalf("-device auto without a GPU: device %q, fallback %q, pixels %s, cpu's %s", auto.Device, auto.DeviceFallback, auto.PixelSHA256, cpu.PixelSHA256)
	}
	if auto.Solver != "sharp" || !strings.Contains(auto.DeviceFallback, "-solver nsgo") {
		t.Fatalf("-device auto ran the %s solver and fell back with %q, want the sharp one and a hint at -solver nsgo", auto.Solver, auto.DeviceFallback)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "emitter turbulence"},
		{[]string{"-turbulence", "0", "-type", "fire"}, "fire"},
		{[]string{"-turbulence", "0", "-emitter-vel", "0,1,0"}, "emitter velocity"},
		{[]string{"-turbulence", "0", "-motion-vectors"}, "motion vectors"},
	} {
		doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(filepath.Join(dir, "fallback.png"), append(tc.args, "-solver", "nsgo", "-device", "auto")...))
		if doc.Device != "cpu" || !strings.Contains(doc.DeviceFallback, tc.want) {
			t.Errorf("-device auto %v: device %q, fallback %q, want one naming %s", tc.args, doc.Device, doc.DeviceFallback, tc.want)
		}
		var stdout, stderr bytes.Buffer
		args := clitest3.SmokesimTiny(filepath.Join(dir, "gpu.png"), append(tc.args, "-device", "gpu")...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String()+stdout.String(), tc.want) {
			t.Errorf("-device gpu %v: exit %d, stderr %q, want a usage error naming %s", tc.args, code, stderr.String(), tc.want)
		}
	}
}
