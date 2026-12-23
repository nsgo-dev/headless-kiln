package blendshader

import (
	"compress/gzip"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// worldGolden is what testdata/gen/make_world.py records from Cycles: each world rendered through an equirectangular camera, RGB per pixel, rows top down.
type worldGolden struct {
	Blender       string `json:"blender"`
	Width, Height int
	Worlds        []struct {
		World  string       `json:"world"`
		Pixels [][3]float32 `json:"pixels"`
	} `json:"worlds"`
}

func loadWorldFixture(t *testing.T) (*blend.File, *blend.Scene, worldGolden) {
	t.Helper()
	data, err := os.ReadFile("testdata/world_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	f, err := blend.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := f.Scene()
	if err != nil {
		t.Fatal(err)
	}
	gf, err := os.Open("testdata/world_golden.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer gf.Close()
	zr, err := gzip.NewReader(gf)
	if err != nil {
		t.Fatal(err)
	}
	var g worldGolden
	if err := json.NewDecoder(zr).Decode(&g); err != nil {
		t.Fatal(err)
	}
	return f, sc, g
}

// fixtureWorlds reads every world of the file by name.
func fixtureWorlds(f *blend.File) map[string]*blend.World {
	out := map[string]*blend.World{}
	for _, b := range f.BlocksByCode(blend.IDCode("WO")) {
		w := blend.ReadWorld(f.View(b), f.Version)
		out[w.Name] = w
	}
	return out
}

func TestWorldMatchesCycles(t *testing.T) {
	f, sc, g := loadWorldFixture(t)
	if sc.World == nil || sc.World.Name != "hdri" {
		t.Fatalf("scene world = %+v, want hdri", sc.World)
	}
	worlds := fixtureWorlds(f)
	for _, gw := range g.Worlds {
		t.Run(gw.World, func(t *testing.T) {
			w := worlds[gw.World]
			if w == nil || !w.Nodes {
				t.Fatalf("world %s with nodes missing", gw.World)
			}
			cw := CompileWorld(w, Options{Image: decodePacked, Warn: func(kind, detail string) { t.Errorf("%s: %s", kind, detail) }})
			pix := cw.Equirect(g.Width, g.Height)
			var sum float64
			// off counts the pixels more than 2% off: a pixel whose centre lies on the edge between two texels of an image sampled at the closest texel can take either, as Cycles' sample sits a hundredth of a pixel from the centre.
			off := 0
			for i, want := range gw.Pixels {
				top := float64(max(want[0], want[1], want[2]))
				worst := 0.0
				for k := range 3 {
					got := float64(pix[i*4+k])
					// Relative to the pixel's brightest channel, so a dark channel next to a bright one does not dominate.
					d := math.Abs(got-float64(want[k])) / max(top, 1e-3)
					sum += d
					worst = max(worst, d)
				}
				if worst > 2e-2 {
					off++
				}
			}
			mean := sum / float64(3*len(gw.Pixels))
			t.Logf("mean relative error %.2e, %d pixels more than 2%% off", mean, off)
			if mean > 1e-3 || off > len(gw.Pixels)/200 {
				t.Errorf("mean relative error %.2e (limit 1e-3), %d pixels more than 2%% off (limit %d)", mean, off, len(gw.Pixels)/200)
			}
		})
	}
}

func TestWorldConstant(t *testing.T) {
	w := &blend.World{Name: "plain", Color: [3]float32{0.05, 0.1, 0.2}}
	cw := CompileWorld(w, Options{})
	c, ok := cw.Constant()
	if !ok || c != w.Color {
		t.Fatalf("Constant() = %v, %v; want %v, true", c, ok, w.Color)
	}
	if got := cw.Eval([3]float32{0, 0, 1}); got != w.Color {
		t.Fatalf("Eval = %v, want %v", got, w.Color)
	}
	_, sc, _ := loadWorldFixture(t)
	if _, ok := CompileWorld(sc.World, Options{Image: decodePacked}).Constant(); ok {
		t.Fatal("the HDRI world reads as constant")
	}
}

func TestLightEmission(t *testing.T) {
	_, sc, _ := loadWorldFixture(t)
	cases := map[string]struct {
		want [3]float32
		warn string
	}{
		"lamp_colored": {want: [3]float32{2.5, 1.25, 0.625}},
		"lamp_falloff": {want: [3]float32{50, 50, 50}, warn: "LightFalloff"},
		"lamp_ies":     {want: [3]float32{3, 3, 3}, warn: "photometric profile"},
	}
	seen := 0
	for _, o := range sc.Objects {
		c, ok := cases[o.Name]
		if !ok || o.Light == nil {
			continue
		}
		seen++
		var warns []string
		got := LightEmission(o.Light, Options{Warn: func(kind, detail string) { warns = append(warns, detail) }})
		for i := range 3 {
			if math.Abs(float64(got[i]-c.want[i])) > 1e-5 {
				t.Errorf("%s: LightEmission = %v, want %v", o.Name, got, c.want)
				break
			}
		}
		joined := strings.Join(warns, "\n")
		if c.warn == "" && joined != "" || c.warn != "" && !strings.Contains(joined, c.warn) {
			t.Errorf("%s: warnings %q, want one with %q", o.Name, joined, c.warn)
		}
	}
	if seen != len(cases) {
		t.Fatalf("found %d of the %d lights", seen, len(cases))
	}
}
