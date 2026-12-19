package sceneprojectbake

import (
	"bytes"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// tileBump is a smooth, compactly supported bump of height h and radius r centred at (cx, cz).
type tileBump struct{ cx, cz, r, h float64 }

func (b tileBump) At(x, z float64) float64 {
	d2 := ((x-b.cx)*(x-b.cx) + (z-b.cz)*(z-b.cz)) / (b.r * b.r)
	if d2 >= 1 {
		return 0
	}
	return b.h * (1 - d2) * (1 - d2)
}

// heightfieldMesh samples f on an n x n grid over x0..x1 by z0..z1, facing +Y with normals from f's gradient.
func heightfieldMesh(x0, z0, x1, z1 float64, n int, f func(x, z float64) float64) render3d.Mesh {
	var m render3d.Mesh
	const e = 1e-4
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			x := x0 + (x1-x0)*float64(i)/float64(n)
			z := z0 + (z1-z0)*float64(j)/float64(n)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(f(x, z)), Z: float32(z)})
			nx := -(f(x+e, z) - f(x-e, z)) / (2 * e)
			nz := -(f(x, z+e) - f(x, z-e)) / (2 * e)
			u := scenesculpt.Unit3([3]float64{nx, 1, nz})
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])})
		}
	}
	row := uint32(n + 1)
	for j := range uint32(n) {
		for i := range uint32(n) {
			a, b, c, d := j*row+i, j*row+i+1, (j+1)*row+i+1, (j+1)*row+i
			m.Indices = append(m.Indices, a, c, b, a, d, c)
		}
	}
	return m
}

// tileHighPoly is a flat 1 x 1 m floor at y = 0 with bump patches on top, each patch free to overhang the floor's edges.
func tileHighPoly(bumps ...tileBump) *scenemodel.Built {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("tile")
	_ = root.AddChild(n)
	parts := []scenemodel.Part{{Mesh: heightfieldMesh(0, 0, 1, 1, 1, func(x, z float64) float64 { return 0 })}}
	for _, b := range bumps {
		parts = append(parts, scenemodel.Part{Mesh: heightfieldMesh(b.cx-b.r, b.cz-b.r, b.cx+b.r, b.cz+b.r, 24, b.At)})
	}
	for i := range parts {
		parts[i].Material = scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.5}
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"tile": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "tile", Parts: parts}},
		Meshes:    len(parts),
		Materials: 1,
	}
}

var tileTestMaps = sceneassembly.BakeMapSet{Normal: true, Height: true, AO: true}

// bakeTile bakes high onto the 1 x 1 m plane at y = 0.05, wrapping the axes u and v; cage and ray distances of zero let a tiling bake size them.
func bakeTile(t *testing.T, high *scenemodel.Built, u, v bool, cage, ray float64) sceneassembly.BakeMapsResult {
	t.Helper()
	low, err := BuildBakeTilePlane("tile", 0, 0, 1, 1, 0.05)
	if err != nil {
		t.Fatal(err)
	}
	opts := sceneassembly.BakeMapsOptions{Size: 64, Maps: tileTestMaps, AOSamples: 16, CageOffset: cage, MaxRayDist: ray, AODistance: 0.2}
	if u || v {
		tl, err := sceneassembly.BakeTilePlane(low.Built, u, v)
		if err != nil {
			t.Fatal(err)
		}
		opts.Tiling = &tl
	}
	res, err := sceneassembly.BakeMaps(high, low.Built, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func px(img *image.NRGBA, x, y int) [3]float64 {
	o := img.PixOffset(x, y)
	return [3]float64{float64(img.Pix[o]), float64(img.Pix[o+1]), float64(img.Pix[o+2])}
}

func pxDiff(a, b [3]float64) float64 {
	return max(math.Abs(a[0]-b[0]), math.Abs(a[1]-b[1]), math.Abs(a[2]-b[2]))
}

func TestBakeTilePlanePeriods(t *testing.T) {
	low, err := BuildBakeTilePlane("tile", -1, 2, 3, 4, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	tl, err := sceneassembly.BakeTilePlane(low.Built, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if pxDiff(tl.PeriodU, [3]float64{4, 0, 0}) > 1e-6 || pxDiff(tl.PeriodV, [3]float64{0, 0, 2}) > 1e-6 || pxDiff(tl.Normal, [3]float64{0, 1, 0}) > 1e-6 {
		t.Fatalf("periods %v %v normal %v", tl.PeriodU, tl.PeriodV, tl.Normal)
	}
	if tl, _ := sceneassembly.BakeTilePlane(low.Built, true, false); tl.PeriodV != ([3]float64{}) {
		t.Fatalf("x-only tiling wraps V by %v", tl.PeriodV)
	}
	bent := makeBoxBuilt("box", 1, 1, 1, scenemodel.Material{})
	bent.Drawables[0].Parts[0].Mesh.UVs = make([]math3d.Vec2, len(bent.Drawables[0].Parts[0].Mesh.Positions))
	for i, p := range bent.Drawables[0].Parts[0].Mesh.Positions {
		bent.Drawables[0].Parts[0].Mesh.UVs[i] = math3d.Vec2{X: p.X, Y: p.Z}
	}
	if _, err := sceneassembly.BakeTilePlane(bent, true, true); err == nil {
		t.Fatal("a box accepted as a tile plane")
	}
}

// TestBakeTileWrapsEdgeBump checks that a bump overhanging the right edge bakes onto the left edge only when the bake wraps U.
func TestBakeTileWrapsEdgeBump(t *testing.T) {
	high := tileHighPoly(tileBump{cx: 0.95, cz: 0.5, r: 0.15, h: 0.1})
	tiled := bakeTile(t, high, true, false, 0, 0)
	flat := bakeTile(t, high, false, false, tiled.CageOffset, tiled.MaxRayDist)
	y := 32
	floor := px(tiled.Images["height"], 32, 5)[0]
	if got := px(tiled.Images["height"], 1, y)[0]; got < floor+10 {
		t.Fatalf("tiled height at the left edge %v, floor %v: the bump does not wrap", got, floor)
	}
	if got := px(flat.Images["height"], 1, y)[0]; math.Abs(got-floor) > 1 {
		t.Fatalf("untiled height at the left edge %v, floor %v", got, floor)
	}
	if d := pxDiff(px(tiled.Images["normal"], 1, y), px(flat.Images["normal"], 1, y)); d < 10 {
		t.Fatalf("tiled normal at the left edge matches the flat bake (diff %v)", d)
	}
}

// assertSeamless checks that every map's wrapped edges join no harder than neighbouring texels inside the map.
func assertSeamless(t *testing.T, res sceneassembly.BakeMapsResult, u, v bool) {
	t.Helper()
	for _, name := range []string{"normal", "height", "ao"} {
		img := res.Images[name]
		n := img.Bounds().Dx()
		inner, seamU, seamV := 0.0, 0.0, 0.0
		for a := range n {
			for b := 0; b+1 < n; b++ {
				inner = max(inner, pxDiff(px(img, b, a), px(img, b+1, a)), pxDiff(px(img, a, b), px(img, a, b+1)))
			}
			seamU = max(seamU, pxDiff(px(img, 0, a), px(img, n-1, a)))
			seamV = max(seamV, pxDiff(px(img, a, 0), px(img, a, n-1)))
		}
		const tol = 4
		if u && seamU > inner+tol {
			t.Errorf("%s: left/right seam %v exceeds the largest inner step %v", name, seamU, inner)
		}
		if v && seamV > inner+tol {
			t.Errorf("%s: top/bottom seam %v exceeds the largest inner step %v", name, seamV, inner)
		}
	}
}

func TestBakeTileSeamless(t *testing.T) {
	high := tileHighPoly(tileBump{cx: 0.95, cz: 0.95, r: 0.2, h: 0.1}, tileBump{cx: 0.4, cz: 0.02, r: 0.15, h: 0.08})
	res := bakeTile(t, high, true, true, 0, 0)
	assertSeamless(t, res, true, true)
	// The corner bump lands in all four corners.
	floor := px(res.Images["height"], 32, 32)[0]
	for _, c := range [][2]int{{0, 0}, {63, 0}, {0, 63}, {63, 63}} {
		if got := px(res.Images["height"], c[0], c[1])[0]; got < floor+10 {
			t.Errorf("corner %v height %v, floor %v", c, got, floor)
		}
	}
	// Shifting the geometry by half a tile rolls the maps by half their width.
	shifted := bakeTile(t, tileHighPoly(tileBump{cx: 0.45, cz: 0.95, r: 0.2, h: 0.1}, tileBump{cx: 0.9, cz: 0.02, r: 0.15, h: 0.08}), true, true, res.CageOffset, res.MaxRayDist)
	for _, name := range []string{"normal", "height"} {
		worst := 0.0
		for y := range 64 {
			for x := range 64 {
				worst = max(worst, pxDiff(px(res.Images[name], x, y), px(shifted.Images[name], (x+32)%64, y)))
			}
		}
		if worst > 6 {
			t.Errorf("%s: half-tile shift differs from the rolled map by %v", name, worst)
		}
	}
}

func TestBakeTileCenterMatchesUntiled(t *testing.T) {
	high := tileHighPoly(tileBump{cx: 0.5, cz: 0.5, r: 0.2, h: 0.1})
	tiled := bakeTile(t, high, true, true, 0, 0)
	flat := bakeTile(t, high, false, false, tiled.CageOffset, tiled.MaxRayDist)
	for _, name := range []string{"normal", "height", "ao"} {
		a, b := tiled.Images[name], flat.Images[name]
		for i := range a.Pix {
			if d := math.Abs(float64(a.Pix[i]) - float64(b.Pix[i])); d > 1 {
				t.Fatalf("%s: byte %d differs by %v between the tiled and untiled bakes", name, i, d)
			}
		}
	}
}

func TestBakeTileDeterministic(t *testing.T) {
	high := tileHighPoly(tileBump{cx: 0.95, cz: 0.1, r: 0.2, h: 0.1})
	a := bakeTile(t, high, true, true, 0, 0)
	b := bakeTile(t, high, true, true, 0, 0)
	for _, name := range []string{"normal", "height", "ao"} {
		if !bytes.Equal(a.Images[name].Pix, b.Images[name].Pix) {
			t.Fatalf("%s differs between identical tiling bakes", name)
		}
	}
}
