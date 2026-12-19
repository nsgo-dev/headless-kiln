package sceneprojectbake

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bevelBoxCell is the UV cell, in texels of a 128 atlas, each face of bevelBox fills: faces sit in a 4x2 grid of 32-texel cells, inset by 2 texels.
const (
	bevelBoxAtlas = 128
	bevelBoxCell  = 32
	bevelBoxInset = 2
)

// bevelBox is a unit box whose six faces are laid out in a known UV grid, so a test can find a face's centre and edges in the baked map.
func bevelBox(name string) *scenemodel.Built {
	b := makeBoxBuilt(name, 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	m := &b.Drawables[0].Parts[0].Mesh
	span := float32(bevelBoxCell-2*bevelBoxInset) / bevelBoxAtlas
	for i := range m.UVs {
		f := i / 4
		ox := float32((f%4)*bevelBoxCell+bevelBoxInset) / bevelBoxAtlas
		oy := float32((f/4)*bevelBoxCell+bevelBoxInset) / bevelBoxAtlas
		m.UVs[i] = math3d.Vec2{X: ox + m.UVs[i].X*span, Y: oy + m.UVs[i].Y*span}
	}
	return b
}

// bevelBoxTexel is the tangent-space normal of face f at texel offset (dx, dy) from the corner of its cell.
func bevelBoxTexel(img *image.NRGBA, f, dx, dy int) [3]float64 {
	x, y := (f%4)*bevelBoxCell+dx, (f/4)*bevelBoxCell+dy
	return decodeNormalTexel(img, y*img.Rect.Dx()+x)
}

func bakeBevelBox(t *testing.T, high, low *scenemodel.Built, opts sceneassembly.BakeMapsOptions) *image.NRGBA {
	t.Helper()
	opts.Size = bevelBoxAtlas
	opts.Maps = sceneassembly.BakeMapSet{Normal: true}
	res, err := sceneassembly.BakeMaps(high, low, opts)
	if err != nil {
		t.Fatalf("BakeMaps: %v", err)
	}
	return res.Images["normal"]
}

// bakeBevelSelf bakes a fresh bevelBox against itself, as the command does with -low and no high-poly input: BakeMaps binds the maps onto the mesh it baked, so a second bake must not reuse it.
func bakeBevelSelf(t *testing.T, opts sceneassembly.BakeMapsOptions) *image.NRGBA {
	t.Helper()
	low := bevelBox("box")
	return bakeBevelBox(t, low, low, opts)
}

func TestBakeMapsBevelSelfBake(t *testing.T) {
	img := bakeBevelSelf(t, sceneassembly.BakeMapsOptions{BevelRadius: 0.15})

	for f := range 6 {
		mid := bevelBoxCell / 2
		c := bevelBoxTexel(img, f, mid, mid)
		if math.Abs(c[0]) > 0.01 || math.Abs(c[1]) > 0.01 || c[2] < 0.9999 {
			t.Errorf("face %d centre normal = %.4f, want flat (0, 0, 1)", f, c)
		}
		// 7.5 texels (0.27 m) in from the edge, past the 0.15 m radius, the face stays flat.
		if far := bevelBoxTexel(img, f, bevelBoxInset+7, mid); math.Abs(far[0]) > 0.01 || math.Abs(far[1]) > 0.01 {
			t.Errorf("face %d normal beyond the radius = %.4f, want flat", f, far)
		}
		// 1.5 texels (0.05 m) in from each of the four edges, the normal leans toward the neighbouring face.
		in := bevelBoxInset + 1
		out := bevelBoxCell - bevelBoxInset - 2
		for _, e := range [][2]int{{in, mid}, {out, mid}, {mid, in}, {mid, out}} {
			n := bevelBoxTexel(img, f, e[0], e[1])
			if lean := math.Hypot(n[0], n[1]); lean < 0.1 || n[2] < 0.3 {
				t.Errorf("face %d normal at texel %v near an edge = %.4f, want bent toward the edge", f, e, n)
			}
		}
		// The lean grows toward the edge.
		prev := 0.0
		for dx := bevelBoxInset + 3; dx >= bevelBoxInset; dx-- {
			n := bevelBoxTexel(img, f, dx, mid)
			if lean := math.Hypot(n[0], n[1]); lean <= prev {
				t.Errorf("face %d lean %.4f at texel %d is not above %.4f one texel further in", f, lean, dx, prev)
			} else {
				prev = lean
			}
		}
	}

	again := bakeBevelSelf(t, sceneassembly.BakeMapsOptions{BevelRadius: 0.15})
	if !bytes.Equal(img.Pix, again.Pix) {
		t.Fatal("the bevel bake is not deterministic")
	}

	// Golden: the top 128x72 of the map at half size, faces +X, -X, +Y, -Y and the top of +Z, -Z.
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 36))
	for y := range 36 {
		for x := range 64 {
			var sum [4]int
			for _, d := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				p := img.NRGBAAt(2*x+d[0], 2*y+d[1])
				sum[0] += int(p.R)
				sum[1] += int(p.G)
				sum[2] += int(p.B)
				sum[3] += int(p.A)
			}
			o := sheet.PixOffset(x, y)
			for k := range 4 {
				sheet.Pix[o+k] = uint8((sum[k] + 2) / 4)
			}
		}
	}
	path := filepath.Join("testdata", "golden", "bake-bevel-box.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, sheet); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

func TestBakeMapsBevelOffKeepsOutput(t *testing.T) {
	plain := bakeBevelSelf(t, sceneassembly.BakeMapsOptions{})
	for name, opts := range map[string]sceneassembly.BakeMapsOptions{
		"zero radius":           {BevelSamples: 64, BevelSharpAngle: 45},
		"edges below the angle": {BevelRadius: 0.15, BevelSharpAngle: 95},
	} {
		if got := bakeBevelSelf(t, opts); !bytes.Equal(plain.Pix, got.Pix) {
			t.Errorf("%s changed the normal map", name)
		}
	}
	if got := bakeBevelSelf(t, sceneassembly.BakeMapsOptions{BevelRadius: 0.15, BevelSharpAngle: 85}); bytes.Equal(plain.Pix, got.Pix) {
		t.Error("a sharp angle under the box's 90 degree edges left them unbevelled")
	}
}

// TestBakeMapsBevelPerturbsHighPoly bakes a high-poly box whose +Z face has tilted shading normals: the tilt survives untouched at the face centre, and the bevel bends it near the edges.
func TestBakeMapsBevelPerturbsHighPoly(t *testing.T) {
	high := makeBoxBuilt("high", 0.5, 0.5, 0.5, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	hm := &high.Drawables[0].Parts[0].Mesh
	tilt := math3d.Vec3{X: 0.3, Z: 1}.Norm()
	for i := 16; i < 20; i++ { // the +Z face
		hm.Normals[i] = tilt
	}
	plain := bakeBevelBox(t, high, bevelBox("low"), sceneassembly.BakeMapsOptions{})
	bev := bakeBevelBox(t, high, bevelBox("low"), sceneassembly.BakeMapsOptions{BevelRadius: 0.15})

	mid := bevelBoxCell / 2
	c0, c1 := bevelBoxTexel(plain, 4, mid, mid), bevelBoxTexel(bev, 4, mid, mid)
	if math.Hypot(c0[0], c0[1]) < 0.2 {
		t.Fatalf("the tilted high-poly normal did not bake: %.4f", c0)
	}
	if c0 != c1 {
		t.Errorf("the bevel changed the face centre: %.4f, want %.4f", c1, c0)
	}
	e0, e1 := bevelBoxTexel(plain, 4, mid, bevelBoxInset+1), bevelBoxTexel(bev, 4, mid, bevelBoxInset+1)
	if d := math.Hypot(math.Hypot(e0[0]-e1[0], e0[1]-e1[1]), e0[2]-e1[2]); d < 0.1 {
		t.Errorf("the bevel left the edge normal %.4f nearly unchanged (%.4f)", e0, e1)
	}
}

func TestBakeMapsBevelRejectsBadOptions(t *testing.T) {
	low := bevelBox("box")
	for name, opts := range map[string]sceneassembly.BakeMapsOptions{
		"negative radius":  {BevelRadius: -1},
		"too few samples":  {BevelRadius: 0.1, BevelSamples: 4},
		"too many samples": {BevelRadius: 0.1, BevelSamples: 257},
		"angle too wide":   {BevelRadius: 0.1, BevelSharpAngle: 180},
	} {
		opts.Size = 64
		if _, err := sceneassembly.BakeMaps(low, low, opts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
