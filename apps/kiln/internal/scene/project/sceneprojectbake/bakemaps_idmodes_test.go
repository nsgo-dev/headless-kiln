package sceneprojectbake

import (
	"bytes"
	"image"
	"math"
	"sort"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addBakeBox adds a box part to b under its own object.
func addBakeBox(b *scenemodel.Built, name string, pos math3d.Vec3, hx, hy, hz float32, mat scenemodel.Material, matID uint32) {
	n := scene3d.NewNode(name)
	n.SetPosition(pos)
	_ = b.Layers["main"].AddChild(n)
	b.Objects[name] = n
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts:  []scenemodel.Part{{Mesh: makeUnitBoxMesh(hx, hy, hz), MeshID: uint32(len(b.Drawables)), Material: mat, MaterialID: matID}},
	})
}

func unwrappedLowBox(t *testing.T, half float32, size int) *scenemodel.Built {
	t.Helper()
	low := makeBoxBuilt("low", half, half, half, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
	if _, err := scenemeshops.ApplyMeshModifiers(low, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: size, UnwrapAtlasMax: size}); err != nil {
		t.Fatalf("unwrap low: %v", err)
	}
	return low
}

// idColors returns the distinct non-black colours of an id map.
func idColors(img *image.NRGBA) map[[3]uint8]int {
	out := map[[3]uint8]int{}
	for i := 0; i < len(img.Pix); i += 4 {
		c := [3]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}
		if c != ([3]uint8{}) {
			out[c]++
		}
	}
	return out
}

func TestBakeMapsIDModes(t *testing.T) {
	matA := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.1, W: 1}, Roughness: 0.6}
	matB := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.1, Y: 0.6, Z: 0.8, W: 1}, Roughness: 0.3, Metallic: 1}
	// Two materials over three objects: the body and the bottom pad share matA, the top boss uses matB.
	high := makeBoxBuilt("body", 0.5, 0.5, 0.5, matA)
	high.Drawables[0].Parts[0].MaterialID = 0
	addBakeBox(high, "boss", math3d.Vec3{Y: 0.52}, 0.2, 0.03, 0.2, matB, 1)
	addBakeBox(high, "pad", math3d.Vec3{Y: -0.52}, 0.2, 0.03, 0.2, matA, 0)
	high.Materials = 2

	bake := func(mode sceneassembly.BakeIDMode) *image.NRGBA {
		res, err := sceneassembly.BakeMaps(high, unwrappedLowBox(t, 0.5, 64), sceneassembly.BakeMapsOptions{
			Size: 64, Maps: sceneassembly.BakeMapSet{MaterialID: true}, AA: 2,
			CageOffset: 0.1, MaxRayDist: 0.25, IDMode: mode,
		})
		if err != nil {
			t.Fatalf("BakeMaps %s: %v", mode, err)
		}
		return res.Images["material-id"]
	}

	matImg := bake(sceneassembly.BakeIDMaterial)
	matColors := idColors(matImg)
	if len(matColors) != 2 {
		t.Fatalf("material mode: got %d colours %v, want exactly one per material (2)", len(matColors), matColors)
	}
	for _, id := range []int{0, 1} {
		c := sceneassembly.MaterialIDColor(id)
		key := [3]uint8{uint8(math.Round(c[0] * 255)), uint8(math.Round(c[1] * 255)), uint8(math.Round(c[2] * 255))}
		if matColors[key] == 0 {
			t.Errorf("material mode: no texel has material %d's colour %v", id, key)
		}
	}
	if got := idColors(bake(sceneassembly.BakeIDPart)); len(got) != 3 {
		t.Fatalf("part mode: got %d colours, want one per object (3)", len(got))
	}
	islandImg := bake(sceneassembly.BakeIDIsland)
	if got := idColors(islandImg); len(got) < 8 {
		t.Fatalf("island mode: got %d colours, want one per box face island the low box sees (at least 8)", len(got))
	}
	if !bytes.Equal(islandImg.Pix, bake(sceneassembly.BakeIDIsland).Pix) || !bytes.Equal(matImg.Pix, bake(sceneassembly.BakeIDMaterial).Pix) {
		t.Fatal("id map is not deterministic")
	}
	if _, err := sceneassembly.BakeMaps(high, unwrappedLowBox(t, 0.5, 64), sceneassembly.BakeMapsOptions{Size: 64, Maps: sceneassembly.BakeMapSet{MaterialID: true}, IDMode: "uv"}); err == nil {
		t.Fatal("BakeMaps accepted an unknown id mode")
	}
}

func TestMeshIslandsWeldsSplitNormals(t *testing.T) {
	m := makeUnitBoxMesh(0.5, 0.5, 0.5)
	roots := map[int]bool{}
	for _, r := range sceneassembly.MeshIslands(&m, true) {
		roots[r] = true
	}
	if len(roots) != 6 {
		t.Fatalf("a box with one UV square per face has %d UV islands, want 6", len(roots))
	}
	roots = map[int]bool{}
	for _, r := range sceneassembly.MeshIslands(&m, false) {
		roots[r] = true
	}
	if len(roots) != 1 {
		t.Fatalf("without UVs a closed box welded by position is %d islands, want 1", len(roots))
	}
}

// bakeCovered bakes the id map alongside maps with no margin, so a non-black id texel marks a texel the low mesh covers.
func bakeCovered(t *testing.T, high, low *scenemodel.Built, maps sceneassembly.BakeMapSet, opts sceneassembly.BakeMapsOptions) (sceneassembly.BakeMapsResult, []bool) {
	t.Helper()
	maps.MaterialID = true
	opts.Maps = maps
	opts.Margin, opts.MarginSet = 0, true
	res, err := sceneassembly.BakeMaps(high, low, opts)
	if err != nil {
		t.Fatalf("BakeMaps: %v", err)
	}
	id := res.Images["material-id"]
	cov := make([]bool, len(id.Pix)/4)
	n := 0
	for o := range cov {
		cov[o] = id.Pix[4*o] != 0 || id.Pix[4*o+1] != 0 || id.Pix[4*o+2] != 0
		if cov[o] {
			n++
		}
	}
	if n < len(cov)/10 {
		t.Fatalf("only %d of %d texels covered", n, len(cov))
	}
	return res, cov
}

func TestBakeMapsPositionMatchesBounds(t *testing.T) {
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	high := makeBoxBuilt("high", 0.5, 0.25, 1, mat)
	low := makeBoxBuilt("low", 0.5, 0.25, 1, mat)
	if _, err := scenemeshops.ApplyMeshModifiers(low, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 64}); err != nil {
		t.Fatal(err)
	}
	res, cov := bakeCovered(t, high, low, sceneassembly.BakeMapSet{Position: true}, sceneassembly.BakeMapsOptions{Size: 64, CageOffset: 0.05, MaxRayDist: 0.1})
	img := res.Images["position"]
	lo, hi := [3]uint8{255, 255, 255}, [3]uint8{}
	for o, c := range cov {
		if !c {
			continue
		}
		p := img.Pix[4*o : 4*o+3]
		onFace := false
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			onFace = onFace || p[k] <= 1 || p[k] >= 254
		}
		// Every point of a box surface lies on one face, at the bounds' minimum or maximum along that axis.
		if !onFace {
			t.Fatalf("texel %d position %v lies on no face of the bounds", o, p)
		}
	}
	for k := range 3 {
		if lo[k] > 8 || hi[k] < 247 {
			t.Errorf("position channel %d spans %d..%d, want the bounds' corners near 0..255", k, lo[k], hi[k])
		}
	}
}

func TestBakeMapsHeightSigned(t *testing.T) {
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	opts := sceneassembly.BakeMapsOptions{Size: 64, CageOffset: 0.1, MaxRayDist: 0.25, BitDepth: 16}
	height := func(highHalf float32) (*image.NRGBA, *image.NRGBA64, []bool) {
		res, cov := bakeCovered(t, makeBoxBuilt("high", highHalf, highHalf, highHalf, mat), unwrappedLowBox(t, 0.5, 64), sceneassembly.BakeMapSet{Height: true}, opts)
		return res.Images["height"], res.Images16["height"], cov
	}

	img, img16, cov := height(0.5)
	if img16 == nil {
		t.Fatal("-bit-depth 16 wrote no 16-bit height map")
	}
	for o, c := range cov {
		if !c {
			continue
		}
		if v := img.Pix[4*o]; v < 127 || v > 128 {
			t.Fatalf("identical high and low: texel %d height %d, want zero displacement (127..128)", o, v)
		}
		if v := int(img16.Pix[8*o])<<8 | int(img16.Pix[8*o+1]); v < 32700 || v > 32835 {
			t.Fatalf("identical high and low: texel %d 16-bit height %d, want about 32768", o, v)
		}
	}

	// A shell 0.05 out of (or into) the low box reads 0.5 +- 0.5*d/0.25 (153 or 102 for d = 0.05 straight out of a face); d is measured along the cage ray, whose smoothed normal tilts toward the box's edges, so texels there read further.
	median := func(half float32) int {
		img, _, cov := height(half)
		var vs []int
		for o, c := range cov {
			if !c {
				continue
			}
			v := int(img.Pix[4*o])
			if half > 0.5 && v <= 128 || half < 0.5 && v >= 128 {
				t.Fatalf("shell %.2f: texel %d height %d has the wrong sign", half, o, v)
			}
			vs = append(vs, v)
		}
		sort.Ints(vs)
		return vs[len(vs)/2]
	}
	out, in := median(0.55), median(0.45)
	if out < 152 || out > 163 || in < 92 || in > 103 {
		t.Errorf("shell medians %d (out) and %d (in), want about 153..163 and 92..102", out, in)
	}
	if d := (out - 128) - (128 - in); d < -2 || d > 2 {
		t.Errorf("an outer and an inner shell at the same distance read %d and %d, not mirror images about 128", out, in)
	}
}

func TestBakeMapsBentNormalUnoccludedPlane(t *testing.T) {
	quad := func(name string) *scenemodel.Built {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{{X: -0.5, Z: 0.5}, {X: 0.5, Z: 0.5}, {X: 0.5, Z: -0.5}, {X: -0.5, Z: -0.5}},
			Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
			UVs:       []math3d.Vec2{{X: 0.02, Y: 0.98}, {X: 0.98, Y: 0.98}, {X: 0.98, Y: 0.02}, {X: 0.02, Y: 0.02}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
		b := makeBoxBuilt(name, 1, 1, 1, scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}})
		b.Drawables[0].Parts[0].Mesh = m
		return b
	}
	opts := sceneassembly.BakeMapsOptions{Size: 64, CageOffset: 0.05, MaxRayDist: 0.1, AOSamples: 64}
	res, cov := bakeCovered(t, quad("high"), quad("low"), sceneassembly.BakeMapSet{BentNormal: true, AO: true}, opts)
	bent, ao := res.Images["bent-normal"], res.Images["ao"]
	for o, c := range cov {
		if !c {
			continue
		}
		p := bent.Pix[4*o : 4*o+3]
		if math.Abs(float64(p[0])-127.5) > 3 || math.Abs(float64(p[1])-127.5) > 3 || p[2] < 253 {
			t.Fatalf("texel %d bent normal %v, want the plane's normal (128, 128, 255)", o, p)
		}
		if ao.Pix[4*o] != 255 {
			t.Fatalf("texel %d AO %d on an unoccluded plane, want 255", o, ao.Pix[4*o])
		}
	}
	res2, _ := bakeCovered(t, quad("high"), quad("low"), sceneassembly.BakeMapSet{BentNormal: true, AO: true}, opts)
	if !bytes.Equal(bent.Pix, res2.Images["bent-normal"].Pix) {
		t.Fatal("bent normal map is not deterministic")
	}
}
