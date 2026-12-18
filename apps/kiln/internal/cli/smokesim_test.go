package cli

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/spritesheet"
)

// smokesimTiny is a 16-cell domain baked into five 16-pixel frames, fast enough for every test run.
func smokesimTiny(out string, extra ...string) []string {
	return append([]string{"smokesim", "-o", out, "-res", "16", "-domain", "1,2,1", "-frames", "5", "-cols", "3", "-cell-size", "16", "-json"}, extra...)
}

func runSmokesim(t *testing.T, args []string) smokesimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc smokesimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestSmokesimSheetAtlasAndCompanions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "smoke.png")
	doc := runSmokesim(t, smokesimTiny(out, "-type", "both", "-normals", "-motion-vectors", "-loop", "-atlas-format", "kiln"))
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
	doc := runSmokesim(t, smokesimTiny(filepath.Join(dir, "fx.png"), "-view", "top", "-emitter", "box", "-emitter-size", "0.3,0.1,0.3"))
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
		runSmokesim(t, smokesimTiny(out, "-type", "both", "-seed", "3", "-normals"))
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
	runSmokesim(t, smokesimTiny(other, "-type", "both", "-seed", "4", "-normals"))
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
	doc := runSmokesim(t, smokesimTiny(filepath.Join(dir, "mesh.png"), "-emitter", "mesh:"+mesh, "-emitter-size", "0.4"))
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
		{[]string{"smokesim", "-o", filepath.Join(dir, "s.jpg")}, "must end in .png"},
		{[]string{"smokesim", "-o", out, "extra"}, "no positional arguments"},
		{[]string{"smokesim", "-o", out, "-frames", "0"}, "-frames"},
		{[]string{"smokesim", "-o", out, "-fps", "60", "-substeps", "8"}, "fps*substeps"},
		{[]string{"smokesim", "-o", out, "-view", "iso"}, "-view"},
		{[]string{"smokesim", "-o", out, "-type", "water"}, "flow type"},
		{[]string{"smokesim", "-o", out, "-emitter", "cone"}, "unknown shape"},
		{[]string{"smokesim", "-o", out, "-emitter", "mesh:"}, "needs a file"},
		{[]string{"smokesim", "-o", out, "-domain", "1,0,1"}, "-domain"},
		{[]string{"smokesim", "-o", out, "-res", "512"}, "resolution"},
		{[]string{"smokesim", "-o", out, "-buoyancy-heat", "NaN"}, "buoyancy"},
		{[]string{"smokesim", "-o", out, "-loop-frames", "2"}, "needs -loop"},
		{[]string{"smokesim", "-o", out, "-loop", "-frames", "4", "-loop-frames", "5"}, "-loop-frames"},
		{[]string{"smokesim", "-o", out, "-atlas-format", "xml"}, "-atlas-format"},
		{[]string{"smokesim", "-o", out, "-light", "0,0,0"}, "-light"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(tc.args, nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: exit=%d stderr=%q, want usage error with %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}
