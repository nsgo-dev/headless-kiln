package scene

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// densityStripMesh returns a 10x10 m floor as two unwelded 5x10 m halves, x < 0 with factor left and x > 0 with factor right.
func densityStripMesh(left, right float64) ([][3]float64, [][3]int32, []float64) {
	verts := [][3]float64{
		{-5, 0, -5}, {-5, 0, 5}, {0, 0, 5}, {0, 0, -5},
		{0, 0, -5}, {0, 0, 5}, {5, 0, 5}, {5, 0, -5},
	}
	tris := [][3]int32{{0, 1, 2}, {0, 2, 3}, {4, 5, 6}, {4, 6, 7}}
	vals := []float64{left, left, left, left, right, right, right, right}
	return verts, tris, vals
}

func TestScatterDensityFieldZeroRegionGetsNoPoints(t *testing.T) {
	verts, tris, vals := densityStripMesh(0, 1)
	pts, stats, err := ScatterPoints(verts, tris, ScatterOptions{
		Density:      4,
		MinDist:      0.2,
		Seed:         7,
		DensityField: &ScatterDensityField{Values: vals},
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats.WeightedArea != 50 || stats.TargetCount != 200 {
		t.Fatalf("weighted area %v target %d, want 50 and 200", stats.WeightedArea, stats.TargetCount)
	}
	if len(pts) < 190 {
		t.Fatalf("placed %d of 200", len(pts))
	}
	for i, p := range pts {
		if p.Pos[0] < 0 || p.Density != 1 {
			t.Fatalf("point %d at %v with density %v landed in the zero-density half", i, p.Pos, p.Density)
		}
	}
}

func TestScatterDensityFieldCountScalesWithMeanDensity(t *testing.T) {
	run := func(v float64) int {
		verts, tris, vals := densityStripMesh(v, v)
		pts, _, err := ScatterPoints(verts, tris, ScatterOptions{Density: 3, Seed: 3, DensityField: &ScatterDensityField{Values: vals}})
		if err != nil {
			t.Fatal(err)
		}
		return len(pts)
	}
	if full, quarter := run(1), run(0.25); full != 300 || quarter != 75 {
		t.Fatalf("density 3/m^2 placed %d at factor 1 and %d at factor 0.25, want 300 and 75", full, quarter)
	}

	// With a fixed count the factor shifts placement: a 1:3 split puts about a quarter of the points on the low side.
	verts, tris, vals := densityStripMesh(0.25, 0.75)
	pts, _, err := ScatterPoints(verts, tris, ScatterOptions{Count: 400, Seed: 5, DensityField: &ScatterDensityField{Values: vals}})
	if err != nil {
		t.Fatal(err)
	}
	low := 0
	for _, p := range pts {
		if p.Pos[0] < 0 {
			low++
		}
	}
	if len(pts) != 400 || low < 70 || low > 130 {
		t.Fatalf("placed %d with %d on the 0.25 side, want 400 with about 100", len(pts), low)
	}
}

func TestScatterDensityFieldThreshold(t *testing.T) {
	// One 10x10 quad whose factor ramps from 0 at x = -5 to 1 at x = 5.
	verts := [][3]float64{{-5, 0, -5}, {-5, 0, 5}, {5, 0, 5}, {5, 0, -5}}
	tris := [][3]int32{{0, 1, 2}, {0, 2, 3}}
	vals := []float64{0, 0, 1, 1}
	pts, stats, err := ScatterPoints(verts, tris, ScatterOptions{Count: 150, Seed: 11, DensityField: &ScatterDensityField{Values: vals, Threshold: 0.6}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 150 {
		t.Fatalf("placed %d of 150 (stats %+v)", len(pts), stats)
	}
	for i, p := range pts {
		if p.Density < 0.6 || p.Pos[0] < 1-1e-6 {
			t.Fatalf("point %d at %v has density %v below the 0.6 threshold", i, p.Pos, p.Density)
		}
	}

	// A threshold above every factor places nothing.
	none, _, err := ScatterPoints(verts, tris, ScatterOptions{Count: 20, Seed: 11, DensityField: &ScatterDensityField{Values: []float64{0.2, 0.2, 0.3, 0.3}, Threshold: 0.5}})
	if err != nil || len(none) != 0 {
		t.Fatalf("threshold above all factors placed %d (err %v)", len(none), err)
	}
}

func TestScatterDensityFieldDeterministicAndValidated(t *testing.T) {
	verts, tris, vals := densityStripMesh(0.3, 0.9)
	opts := ScatterOptions{Density: 2, MinDist: 0.3, Seed: 21, YawRandom: true, NormalAlign: 1, ScaleMin: 0.5, ScaleMax: 1.5, DensityField: &ScatterDensityField{Values: vals}}
	a, sa, err := ScatterPoints(verts, tris, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, sb, _ := ScatterPoints(verts, tris, opts)
	if sa != sb || len(a) != len(b) || len(a) == 0 {
		t.Fatalf("stats %+v vs %+v", sa, sb)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("point %d differs across identical seeds", i)
		}
	}
	opts.Seed = 22
	c, _, _ := ScatterPoints(verts, tris, opts)
	if len(c) == len(a) && c[0] == a[0] {
		t.Fatal("a different seed gave the same first point")
	}

	for _, f := range []*ScatterDensityField{
		{Values: vals[:3]},
		{Values: vals, Threshold: 1.5},
		{Sample: func(u, v float64) float64 { return 1 }},
	} {
		if _, _, err := ScatterPoints(verts, tris, ScatterOptions{Count: 5, DensityField: f}); err == nil {
			t.Errorf("field %+v: want a validation error", f)
		}
	}
}

func TestParseScatterDensityAttr(t *testing.T) {
	for in, want := range map[string]ScatterDensityAttr{
		"color:g":         {Kind: ScatterDensityColor, Channel: 1},
		"texture:A":       {Kind: ScatterDensityTexture, Channel: 3},
		"weight:spine.01": {Kind: ScatterDensityWeight, Joint: "spine.01"},
	} {
		got, err := ParseScatterDensityAttr(in)
		if err != nil || got != want {
			t.Errorf("%q: got %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "color", "color:x", "texture:rg", "weight:", "group:a"} {
		if _, err := ParseScatterDensityAttr(in); err == nil {
			t.Errorf("%q: want an error", in)
		}
	}
}

// densityPlaneScene is a 10x10 floor quad in one rigid part with per-vertex colours and UVs, u = (x+5)/10.
func densityPlaneScene(colors []math3d.Vec4) *Scene {
	sc := makeUnitBoxScene("floor", math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	p := &sc.Built.Drawables[0].Parts[0]
	p.Mesh.Positions = []math3d.Vec3{{X: -5, Z: -5}, {X: -5, Z: 5}, {X: 5, Z: 5}, {X: 5, Z: -5}}
	p.Mesh.UVs = []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}
	p.Mesh.Indices = []uint32{0, 1, 2, 0, 2, 3}
	p.VertexColors = colors
	return sc
}

func TestScatterPointsFromSceneColorAndTextureDensity(t *testing.T) {
	// Red is 0 at x = -5 and 1 at x = 5; green stays 0 everywhere.
	sc := densityPlaneScene([]math3d.Vec4{{W: 1}, {W: 1}, {X: 1, W: 1}, {X: 1, W: 1}})
	pts, _, err := ScatterPointsFromScene(sc, ScatterOptions{Count: 60, Seed: 2, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityColor, Channel: 0, Threshold: 0.5}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 60 {
		t.Fatalf("placed %d of 60", len(pts))
	}
	for _, p := range pts {
		if p.Pos[0] < -1e-6 {
			t.Fatalf("point at %v is below the red threshold", p.Pos)
		}
	}
	green, _, err := ScatterPointsFromScene(sc, ScatterOptions{Count: 10, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityColor, Channel: 1}})
	if err != nil || len(green) != 0 {
		t.Fatalf("all-zero green channel placed %d (err %v)", len(green), err)
	}

	// A 16x1 mask, black on the left half and white on the right: away from the wrapped edge texel, the black half gets nothing.
	img := image.NewGray(image.Rect(0, 0, 16, 1))
	for x := 8; x < 16; x++ {
		img.SetGray(x, 0, color.Gray{Y: 255})
	}
	tex, _, err := ScatterPointsFromScene(sc, ScatterOptions{Count: 80, Seed: 4, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityTexture, Texture: img}})
	if err != nil {
		t.Fatal(err)
	}
	if len(tex) != 80 {
		t.Fatalf("texture density placed %d of 80", len(tex))
	}
	for _, p := range tex {
		if u := (p.Pos[0] + 5) / 10; u > 1.0/32 && u < 15.0/32 {
			t.Fatalf("point at u=%v landed on black texels", u)
		}
	}

	if _, _, err := ScatterPointsFromScene(densityPlaneScene(nil), ScatterOptions{Count: 5, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityColor}}); err == nil {
		t.Fatal("a surface without COLOR_0 must be an error")
	}
}

func TestScatterPointsFromSceneWeightDensity(t *testing.T) {
	// A 10x10 quad skinned to two joints: "moss" weighs the x = 5 edge fully and the x = -5 edge not at all.
	positions := []math3d.Vec3{{X: -5, Z: -5}, {X: -5, Z: 5}, {X: 5, Z: 5}, {X: 5, Z: -5}}
	joints := [][4]uint16{{0, 1}, {0, 1}, {0, 1}, {0, 1}}
	weights := []math3d.Vec4{{X: 1}, {X: 1}, {Y: 1}, {Y: 1}}
	sc := &Scene{Built: makeTestSkinnedScene([]string{"root", "moss"}, positions, []uint32{0, 1, 2, 0, 2, 3}, joints, weights)}
	pts, _, err := ScatterPointsFromScene(sc, ScatterOptions{Count: 50, Seed: 9, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityWeight, Joint: "moss", Threshold: 0.75}})
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 50 {
		t.Fatalf("placed %d of 50", len(pts))
	}
	for _, p := range pts {
		if p.Pos[0] < 2.5-1e-6 {
			t.Fatalf("point at %v has moss weight below 0.75", p.Pos)
		}
	}
	if _, _, err := ScatterPointsFromScene(sc, ScatterOptions{Count: 5, DensityAttr: &ScatterDensityAttr{Kind: ScatterDensityWeight, Joint: "nope"}}); err == nil {
		t.Fatal("an unknown joint must be an error")
	}
}
