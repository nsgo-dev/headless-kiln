package texsy

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsynth"
)

// stones is a procedural sample that does not tile: a grid of jittered stones brightening from left to right.
func stones(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			cx, cy := x/12, y/12
			jx, jy := (cx*7+cy*3)%5, (cx*2+cy*5)%5
			dx, dy := x%12-6-jx/2, y%12-6-jy/2
			v := 60 + (x*w+y*13)%23
			if dx*dx+dy*dy < 20 {
				v = 140 + (cx*31+cy*17)%60
			}
			v = v * (70 + 30*x/w) / 100
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(v), G: uint8(v * 9 / 10), B: uint8(v * 7 / 10), A: 255})
		}
	}
	return img
}

func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"texsynth"}, args...), nil, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func TestTexsynthQuiltCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sample.png")
	rough := filepath.Join(dir, "rough.png")
	clikittest.WriteNRGBA(t, in, stones(64, 48))
	clikittest.WriteNRGBA(t, rough, clikittest.SolidNRGBA(64, 48, color.NRGBA{R: 90, G: 90, B: 90, A: 255}))
	out := filepath.Join(dir, "tiles", "tile.png")
	preview := filepath.Join(dir, "preview.png")

	stdout, stderr, code := run(t, "-in", in, "-out", out, "-width", "100", "-height", "90", "-patch", "24", "-overlap", "4", "-seed", "3", "-companion", "roughness="+rough, "-preview", preview, "-json")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s, stdout %s", code, stderr, stdout)
	}
	var doc tsynResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	q := doc.Quilt
	if !doc.OK || doc.Command != "texsynth" || doc.Mode != "quilt" || q == nil || q.Width != 100 || q.Height != 90 || q.Patch != 24 || q.Overlap != 4 || q.Seed != 3 {
		t.Fatalf("unexpected doc %s", stdout)
	}
	if q.WrapSeamError > 1.5*q.InteriorSeamError {
		t.Errorf("wrap seam %v, interior %v", q.WrapSeamError, q.InteriorSeamError)
	}
	companion := filepath.Join(dir, "tiles", "tile_roughness.png")
	if len(q.Companions) != 1 || q.Companions[0].Path != companion {
		t.Fatalf("companions %+v", q.Companions)
	}
	for path, size := range map[string][2]int{out: {100, 90}, companion: {100, 90}, preview: {200, 180}} {
		if b := clikittest.ReadNRGBA(t, path).Bounds(); b.Dx() != size[0] || b.Dy() != size[1] {
			t.Errorf("%s is %v, want %v", path, b, size)
		}
	}
	first, _ := os.ReadFile(out)

	stdout, stderr, code = run(t, "-in", in, "-out", out, "-width", "100", "-height", "90", "-patch", "24", "-overlap", "4", "-seed", "3")
	if code != ExitOK || !strings.Contains(stdout, out) || !strings.Contains(stdout, "wrap seam") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if again, _ := os.ReadFile(out); !bytes.Equal(first, again) {
		t.Error("the same seed wrote different bytes")
	}
}

func TestTexsynthStochasticCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tile.png")
	normal := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, in, stones(48, 48))
	clikittest.WriteNRGBA(t, normal, stones(48, 48))
	outDir := filepath.Join(dir, "stochastic")
	preview := filepath.Join(dir, "preview.png")

	stdout, stderr, code := run(t, "-mode", "stochastic", "-in", in, "-out-dir", outDir, "-companion", "normal="+normal, "-shader", "wgsl,glsl,godot,unity-hlsl,unreal-hlsl", "-lut-width", "128", "-bits", "8", "-preview", preview, "-json")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %s, stdout %s", code, stderr, stdout)
	}
	var doc tsynResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	s := doc.Stochastic
	if !doc.OK || doc.Mode != "stochastic" || s == nil || len(s.Maps) != 2 || s.LUTWidth != 128 || s.Bits != 8 {
		t.Fatalf("unexpected doc %s", stdout)
	}
	if s.Maps[0].Name != "base" || !s.Maps[0].SRGB || s.Maps[1].Name != "normal" || s.Maps[1].SRGB || !s.Maps[0].Decorrelated {
		t.Fatalf("maps %+v", s.Maps)
	}
	wantShaders := []string{"shaders/kiln_stochastic.glsl", "shaders/KilnStochastic.hlsl", "shaders/KilnStochasticBase.hlsl", "shaders/KilnStochasticNormal.hlsl", "shaders/KilnStochasticUnreal.md", "shaders/kiln_stochastic.gdshader", "shaders/kiln_stochastic.wgsl"}
	if strings.Join(s.Shaders, " ") != strings.Join(wantShaders, " ") {
		t.Fatalf("shaders %v, want %v", s.Shaders, wantShaders)
	}
	for _, f := range append(wantShaders, "base_gauss.png", "base_lut.png", "normal_gauss.png", "normal_lut.png") {
		if _, err := os.Stat(filepath.Join(outDir, f)); err != nil {
			t.Error(err)
		}
	}
	if b := clikittest.ReadNRGBA(t, filepath.Join(outDir, "base_lut.png")).Bounds(); b.Dx() != 128 || b.Dy() != 1 {
		t.Errorf("LUT is %v", b)
	}
	if b := clikittest.ReadNRGBA(t, preview).Bounds(); b.Dx() != 96 || b.Dy() != 96 {
		t.Errorf("preview is %v", b)
	}
	var man mediatexsynth.StochasticManifest
	data, err := os.ReadFile(filepath.Join(outDir, mediatexsynth.StochasticManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &man); err != nil {
		t.Fatal(err)
	}
	if man.Version != 1 || man.GaussMean != 0.5 || man.Decode == "" || man.Layout == "" || len(man.Maps) != 2 || man.Maps[0].Gauss != "base_gauss.png" {
		t.Fatalf("stochastic.json %s", data)
	}
	if m := man.Maps[0]; m.TStd[0] < 0.16 || m.TStd[0] > 0.17 || m.TMean[0] < 0.49 || m.TMean[0] > 0.51 {
		t.Errorf("T moments %v %v", m.TMean, m.TStd)
	}

	stdout, stderr, code = run(t, "-mode", "stochastic", "-in", in, "-out-dir", outDir)
	if code != ExitOK || !strings.Contains(stdout, "stochastic.json") || !strings.Contains(stdout, "kiln_stochastic.glsl") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestTexsynthUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.png")
	clikittest.WriteNRGBA(t, in, stones(32, 32))
	out := filepath.Join(dir, "out.png")
	for _, args := range [][]string{
		{},
		{"-in", in},
		{"-out", out},
		{"-in", in, "-out", out, "extra"},
		{"-in", in, "-out", out, "-mode", "graph"},
		{"-in", in, "-out", out, "-tolerance", "-1"},
		{"-in", in, "-out", out, "-patch", "-2"},
		{"-in", in, "-out", out, "-shader", "glsl"},
		{"-in", in, "-out", out, "-companion", "nofile"},
		{"-in", in, "-out", out, "-companion", "base=" + in},
		{"-in", in, "-out", out, "-companion", "Normal=" + in},
		{"-in", in, "-out", out, "-companion", "n=" + in, "-companion", "n=" + in},
		{"-mode", "stochastic", "-in", in},
		{"-mode", "stochastic", "-in", in, "-out-dir", dir, "-seed", "2"},
		{"-mode", "stochastic", "-in", in, "-out-dir", dir, "-shader", "hlsl"},
		{"-mode", "stochastic", "-in", in, "-out-dir", dir, "-bits", "12"},
		{"-mode", "stochastic", "-in", in, "-out-dir", dir, "-lut-width", "8"},
	} {
		if _, stderr, code := run(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d; stderr %s", args, code, ExitUsage, stderr)
		}
	}
	if _, _, code := run(t, "-in", in, "-out", out, "-patch", "40"); code != ExitFailed {
		t.Errorf("a patch larger than the sample: exit %d, want %d", code, ExitFailed)
	}
}
