package blendgpmod

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// lineartGolden is what testdata/gen/make_lineart_fixture.py records: the strokes Blender's Line Art makes for each object, each point's position, radius and opacity.
type lineartGolden struct {
	Objects map[string][]struct {
		Cyclic   bool
		Material int
		Points   [][]float64
	}
}

// polylines returns the strokes' points and their total length.
func lineLength(lines [][][3]float64) float64 {
	total := 0.0
	for _, l := range lines {
		for i := 1; i < len(l); i++ {
			total += vlen(vsub(l[i], l[i-1]))
		}
	}
	return total
}

// drawnCells returns how many cells of a grid of the given size the lines pass through, which counts a stretch drawn twice once however the lines are split into strokes.
func drawnCells(lines [][][3]float64, cell float64) int {
	cells := map[[3]int64]bool{}
	for _, l := range lines {
		for i := 1; i < len(l); i++ {
			n := max(1, int(math.Ceil(4*vlen(vsub(l[i], l[i-1]))/cell)))
			for k := range n + 1 {
				p := vadd(l[i-1], vscale(vsub(l[i], l[i-1]), float64(k)/float64(n)))
				cells[[3]int64{int64(math.Floor(p[0] / cell)), int64(math.Floor(p[1] / cell)), int64(math.Floor(p[2] / cell))}] = true
			}
		}
	}
	return len(cells)
}

// covered returns the share of the length of lines a that lies within tol of lines b, sampled every step.
func covered(a, b [][][3]float64, step, tol float64) float64 {
	var in, all float64
	for _, l := range a {
		for i := 1; i < len(l); i++ {
			d := vlen(vsub(l[i], l[i-1]))
			n := max(1, int(math.Ceil(d/step)))
			for k := range n {
				p := vadd(l[i-1], vscale(vsub(l[i], l[i-1]), (float64(k)+0.5)/float64(n)))
				all += d / float64(n)
				if nearLines(p, b, tol) {
					in += d / float64(n)
				}
			}
		}
	}
	if all == 0 {
		return 1
	}
	return in / all
}

func nearLines(p [3]float64, lines [][][3]float64, tol float64) bool {
	for _, l := range lines {
		for i := 1; i < len(l); i++ {
			if segDist(p, l[i-1], l[i]) <= tol {
				return true
			}
		}
	}
	return false
}

// TestLineArtMatchesBlender evaluates every Line Art object of the fixtures, the second with materials whose occlusion effectiveness is 0, 2 and 3, and holds its lines to Blender's: the cells of a fine grid they pass through, a measure of the length they cover, within 2%, and nearly all of each set within a hair of the other. Through the orthographic camera, where Blender puts some points at another depth along the view, the lines are compared as the camera sees them. Blender draws some stretches twice, where a line where faces cross runs along an edge, and chains the lines into strokes in its own way, so the stroke count and the total length are only logged.
func TestLineArtMatchesBlender(t *testing.T) {
	for _, fixture := range []string{"lineart_b52", "lineart_occlusion_b52"} {
		t.Run(fixture, func(t *testing.T) { lineartMatchesBlender(t, fixture) })
	}
}

func lineartMatchesBlender(t *testing.T, fixture string) {
	data, err := os.ReadFile("testdata/" + fixture + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var g lineartGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("testdata/" + fixture + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range sc.Objects {
		want, ok := g.Objects[o.Name]
		if !ok {
			continue
		}
		t.Run(o.Name, func(t *testing.T) {
			d, notes := Apply(o, 0, &blend.Drawing{}, Key{Shown: true, Frame: 1, Start: 1})
			flat := func(p [3]float64) [3]float64 { return p }
			if o.Name == "OrthoCamera" {
				for _, c := range sc.Objects {
					if c.Name == "Ortho" {
						f := newLineartCamera(c, sc, 0).forward
						flat = func(p [3]float64) [3]float64 { return vsub(p, vscale(f, vdot(p, f))) }
					}
				}
			}
			var got, ref [][][3]float64
			for _, s := range d.Strokes {
				var l [][3]float64
				for _, p := range s.Positions {
					l = append(l, flat([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}))
				}
				got = append(got, l)
			}
			for _, s := range want {
				var l [][3]float64
				for _, p := range s.Points {
					l = append(l, flat([3]float64{p[0], p[1], p[2]}))
				}
				ref = append(ref, l)
			}
			gc, rc := drawnCells(got, 0.01), drawnCells(ref, 0.01)
			t.Logf("notes %q: %d strokes, length %.4f, %d cells; Blender %d, %.4f, %d cells", notes, len(got), lineLength(got), gc, len(ref), lineLength(ref), rc)
			if math.Abs(float64(gc-rc)) > 0.02*float64(rc) {
				t.Errorf("the lines pass through %d cells, Blender's %d", gc, rc)
			}
			if len(want) == 0 {
				return
			}
			for _, s := range d.Strokes {
				for i := range s.Positions {
					if math.Abs(float64(s.Radius[i])-want[0].Points[0][3]) > 1e-5 || math.Abs(float64(s.Opacity[i])-want[0].Points[0][4]) > 1e-5 || s.Material != want[0].Material {
						t.Fatalf("radius %g, opacity %g, material %d; Blender %g, %g, %d", s.Radius[i], s.Opacity[i], s.Material, want[0].Points[0][3], want[0].Points[0][4], want[0].Material)
					}
				}
			}
			if c := covered(ref, got, 0.01, 0.005); c < 0.98 {
				t.Errorf("%.4f of Blender's lines lie on ours", c)
			}
			if c := covered(got, ref, 0.01, 0.005); c < 0.98 {
				t.Errorf("%.4f of our lines lie on Blender's", c)
			}
		})
	}
}
