package clitests13

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodpop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// popSphere writes a 960-triangle sphere and loads it as lodgen does.
func popSphere(t *testing.T) (string, *scenemodel.Built) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "orb.glb")
	clitest2.WriteTransformedTestGLB(t, path, "orb", clitest2.MakeCLILODSphereMesh(20, 24, 1.0), math3d.TransformIdentity())
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	return path, sc.Built
}

func popChain(t *testing.T, b *scenemodel.Built, ratios ...float64) *scenelod.LODGenChain {
	t.Helper()
	chain, err := scenemeshops.BuildLODChain(context.Background(), b, scenelod.LODGenOptions{Ratios: ratios})
	if err != nil {
		t.Fatalf("BuildLODChain %v: %v", ratios, err)
	}
	return chain
}

func popMeasure(t *testing.T, b *scenemodel.Built, chain *scenelod.LODGenChain, o scenelodpop.Options) []scenelodpop.Level {
	t.Helper()
	levels, err := scenelodpop.Measure(context.Background(), b, chain, o)
	if err != nil {
		t.Fatalf("Measure: %v", err)
	}
	return levels
}

func TestLODPixelPopIdenticalLevelsNeverPop(t *testing.T) {
	_, b := popSphere(t)
	chain := popChain(t, b, 1.0, 0.5)
	chain.Levels[1].Parts = chain.Levels[0].Parts
	levels := popMeasure(t, b, chain, scenelodpop.Options{Pixels: 1, Views: 2, Steps: 5})
	sizes := scenelodpop.ScreenSizes(5)
	if len(levels) != 1 || len(levels[0].Samples) != len(sizes) {
		t.Fatalf("levels = %+v, want one level sampled at all of %v", levels, sizes)
	}
	for i, s := range levels[0].Samples {
		if s.Pixels != 0 || s.ScreenSize != sizes[i] {
			t.Fatalf("sample %d = %+v, want 0 pixels at %g", i, s, sizes[i])
		}
	}
	// A level that never pops can switch as early as measured: at the largest size.
	if levels[0].ScreenSize != 1 || levels[0].Limited {
		t.Fatalf("identical level switches at %g (limited %v), want 1", levels[0].ScreenSize, levels[0].Limited)
	}
}

func TestLODPixelPopHeavyDecimationSwitchesSmaller(t *testing.T) {
	_, b := popSphere(t)
	o := scenelodpop.Options{Pixels: 40, Views: 3, Steps: 7}
	light := popMeasure(t, b, popChain(t, b, 1.0, 0.8), o)[0]
	heavy := popMeasure(t, b, popChain(t, b, 1.0, 0.1), o)[0]
	t.Logf("light %+v\nheavy %+v", light, heavy)
	if heavy.ScreenSize >= light.ScreenSize {
		t.Fatalf("heavy decimation switches at %g, light at %g: want the heavier one to switch at a smaller screen size\nheavy %+v\nlight %+v", heavy.ScreenSize, light.ScreenSize, heavy.Samples, light.Samples)
	}
	if light.Limited {
		t.Fatalf("light decimation pops %d px even at the smallest size", light.Samples[0].Pixels)
	}
	// The pop grows with the screen size the level is drawn at.
	for i := 1; i < len(heavy.Samples); i++ {
		if heavy.Samples[i].Pixels < heavy.Samples[i-1].Pixels {
			t.Fatalf("heavy pop shrinks from %+v to %+v", heavy.Samples[i-1], heavy.Samples[i])
		}
	}
}

func TestLODPixelPopMonotonicInBudget(t *testing.T) {
	_, b := popSphere(t)
	chain := popChain(t, b, 1.0, 0.5, 0.2, 0.08)
	sizes := scenelodpop.ScreenSizes(6)
	var prevRaw, prevFinal []float64
	for _, n := range []int{1, 8, 64, 512, 4096, 1 << 22} {
		levels := popMeasure(t, b, chain, scenelodpop.Options{Pixels: n, Views: 2, Steps: 6})
		c := *chain
		c.Reports = slices.Clone(chain.Reports)
		c.Levels = slices.Clone(chain.Levels)
		scenelodpop.Apply(&c, levels, sizes)
		var raw, final []float64
		for i, m := range levels {
			raw = append(raw, m.ScreenSize)
			final = append(final, c.Reports[i+1].ScreenSize)
			if c.Reports[i+1].ScreenSize >= c.Reports[i].ScreenSize {
				t.Fatalf("N=%d: LOD%d screenSize %g not below LOD%d's %g", n, i+1, c.Reports[i+1].ScreenSize, i, c.Reports[i].ScreenSize)
			}
		}
		for i := range raw {
			if prevRaw != nil && (raw[i] < prevRaw[i] || final[i] < prevFinal[i]) {
				t.Fatalf("N=%d: LOD%d switches at %g (measured %g), below %g (measured %g) for a smaller budget", n, i+1, final[i], raw[i], prevFinal[i], prevRaw[i])
			}
		}
		prevRaw, prevFinal = raw, final
	}
	if prevRaw[len(prevRaw)-1] != 1 {
		t.Fatalf("an unreachable budget measures %v, want every level to pass at the full screen height", prevRaw)
	}
}

func TestLODPixelPopDeterministic(t *testing.T) {
	_, b := popSphere(t)
	chain := popChain(t, b, 1.0, 0.4, 0.1)
	o := scenelodpop.Options{Pixels: 30, Views: 3, Steps: 5}
	first := popMeasure(t, b, chain, o)
	second := popMeasure(t, b, chain, o)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("measurements differ:\n%+v\n%+v", first, second)
	}
}

// popStrip draws LOD0, the coarse level and their changed pixels, red over a faded LOD0, side by side.
func popStrip(t *testing.T, a, b *image.RGBA) *image.RGBA {
	t.Helper()
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	out := image.NewRGBA(image.Rect(0, 0, 3*w, h))
	for y := range h {
		for x := range w {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			out.SetRGBA(x, y, ca)
			out.SetRGBA(w+x, y, cb)
			d := color.RGBA{ca.R / 3, ca.G / 3, ca.B / 3, max(ca.A, cb.A)}
			for _, p := range [][2]uint8{{ca.R, cb.R}, {ca.G, cb.G}, {ca.B, cb.B}, {ca.A, cb.A}} {
				if max(p[0], p[1])-min(p[0], p[1]) > scenelodpop.ShadeTolerance {
					d = color.RGBA{255, 40, 40, 255}
				}
			}
			out.SetRGBA(2*w+x, y, d)
		}
	}
	return out
}

func TestLODPixelPopGolden(t *testing.T) {
	_, b := popSphere(t)
	chain := popChain(t, b, 1.0, 0.1)
	scenelod.RestoreLODParts(chain.Levels[0].Parts)
	rig, err := scenelodpop.NewRig(b, 1, scenelod.DefaultLODReferenceHeight)
	if err != nil {
		t.Fatal(err)
	}
	s := 18 / scenelod.DefaultLODReferenceHeight
	lod0, err := rig.Render(b, 0, s)
	if err != nil {
		t.Fatal(err)
	}
	scenelod.RestoreLODParts(chain.Levels[1].Parts)
	lod1, err := rig.Render(b, 0, s)
	if err != nil {
		t.Fatal(err)
	}
	if lod0.Bounds().Dx() != rig.Edge(s) || rig.Edge(s) != 20 {
		t.Fatalf("frame %v, want 20 px square", lod0.Bounds())
	}
	strip := popStrip(t, lod0, lod1)
	// Decimating the sphere to a tenth breaks near-ties between collapses on the last bits of a float, so arm64 (fused multiply-adds) and amd64 keep different edges and draw a different coarse silhouette, each the same on every run and system: each architecture has its golden, and -update-golden writes only the one for the architecture it runs on.
	golden := "lodgen-pixel-pop.png"
	if runtime.GOARCH == "amd64" {
		golden = "lodgen-pixel-pop.amd64.png"
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", golden), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

func runLodgen(t *testing.T, args ...string) (cliuv.LodgenResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"lodgen"}, args...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lodgen %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc cliuv.LodgenResult
	if slices.Contains(args, "-json") {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
	}
	return doc, stdout.String()
}

func TestLODGenCLIPixelPop(t *testing.T) {
	in, _ := popSphere(t)
	dir := t.TempDir()
	base, _ := runLodgen(t, in, "-ratios", "1.0,0.5,0.15", "-out-dir", filepath.Join(dir, "base"), "-json")
	outDir := filepath.Join(dir, "lods")
	args := []string{in, "-ratios", "1.0,0.5,0.15", "-pixel-pop", "40", "-pixel-views", "2", "-pixel-steps", "5", "-out-dir", outDir, "-o", filepath.Join(dir, "combined.glb"), "-json"}
	doc, stdout := runLodgen(t, args...)
	want := scenelodpop.Settings{Pixels: 40, Views: 2, Steps: 5, ReferenceHeight: 1080, Shading: "clay", ShadeTolerance: scenelodpop.ShadeTolerance}
	if doc.PixelPop == nil || *doc.PixelPop != want {
		t.Fatalf("pixelPop = %+v, want %+v", doc.PixelPop, want)
	}
	if len(doc.Levels) != 3 || doc.Levels[0].ScreenSize != 1 || doc.Levels[0].PixelErrors != nil {
		t.Fatalf("levels = %+v", doc.Levels)
	}
	sizes := scenelodpop.ScreenSizes(5)
	for i := 1; i < 3; i++ {
		lv := doc.Levels[i]
		if lv.DeviationScreenSize != base.Levels[i].ScreenSize {
			t.Fatalf("LOD%d deviationScreenSize %g, want the deviation-based %g", i, lv.DeviationScreenSize, base.Levels[i].ScreenSize)
		}
		if !slices.Contains(sizes, lv.PixelScreenSize) || !slices.Contains(sizes, lv.ScreenSize) || lv.ScreenSize > lv.PixelScreenSize || len(lv.PixelErrors) == 0 {
			t.Fatalf("LOD%d = %+v, want a measured size from %v", i, lv, sizes)
		}
		if lv.ScreenSize >= doc.Levels[i-1].ScreenSize {
			t.Fatalf("LOD%d screenSize %g not below LOD%d's %g", i, lv.ScreenSize, i-1, doc.Levels[i-1].ScreenSize)
		}
	}
	data, err := os.ReadFile(filepath.Join(outDir, "lods.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest cliuv.LodgenManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	for i, lv := range manifest.Levels {
		if lv.ScreenSize != doc.Levels[i].ScreenSize || lv.PixelScreenSize != doc.Levels[i].PixelScreenSize || lv.DeviationScreenSize != doc.Levels[i].DeviationScreenSize {
			t.Fatalf("lods.json LOD%d = %+v, want the -json sizes %+v", i, lv, doc.Levels[i])
		}
	}

	again, stdout2 := runLodgen(t, args...)
	if stdout2 != stdout || !reflect.DeepEqual(again, doc) {
		t.Fatalf("second run differs:\n%s\n%s", stdout, stdout2)
	}

	_, text := runLodgen(t, in, "-ratios", "1.0,0.15", "-pixel-pop", "40", "-pixel-views", "1", "-pixel-steps", "3", "-out-dir", filepath.Join(dir, "text"))
	if !strings.Contains(text, "LOD1 (ratio 0.15)") || !strings.Contains(text, "(deviation ") || !strings.Contains(text, ", pixel pop ") {
		t.Fatalf("text output lacks the pixel pop report:\n%s", text)
	}
}

func TestLODGenCLIPixelPopUsage(t *testing.T) {
	in, _ := popSphere(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-pixel-views", "2"}, "-pixel-views needs -pixel-pop"},
		{[]string{"-pixel-steps", "4", "-pixel-views", "2"}, "-pixel-steps and -pixel-views needs -pixel-pop"},
		{[]string{"-pixel-pop", "-1"}, "-pixel-pop must be at least 0"},
		{[]string{"-pixel-pop", "10", "-pixel-steps", "1"}, "-pixel-steps must be between 2 and 16"},
		{[]string{"-pixel-pop", "10", "-pixel-views", "0"}, "-pixel-views must be between 1 and 16"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"lodgen", in, "-out-dir", t.TempDir()}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("%v: exit %d stderr %q, want usage error %q", tc.args, code, stderr.String(), tc.want)
		}
	}
}
