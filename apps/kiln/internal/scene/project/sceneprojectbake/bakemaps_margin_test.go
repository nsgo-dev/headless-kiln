package sceneprojectbake

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeMarginBox bakes an object-space normal map of a box onto its unwrapped self, whose faces meet across UV seams at right angles, so a margin texel shows which face it was filled from.
func bakeMarginBox(t *testing.T, mt sceneassembly.BakeMarginType) (sceneassembly.BakeMapsResult, *scenemodel.Built) {
	t.Helper()
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	high := makeBoxBuilt("box_high", 0.5, 0.5, 0.5, mat)
	low := makeBoxBuilt("box_low", 0.5, 0.5, 0.5, mat)
	if _, err := scenemeshops.ApplyMeshModifiers(low, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 64, UnwrapAtlasMax: 128}); err != nil {
		t.Fatalf("unwrap: %v", err)
	}
	res, err := sceneassembly.BakeMaps(high, low, sceneassembly.BakeMapsOptions{Size: 64, Maps: sceneassembly.BakeMapSet{ObjectNormal: true, MaterialID: true}, Margin: 3, MarginSet: true, MarginType: mt})
	if err != nil {
		t.Fatalf("BakeMaps %s: %v", mt, err)
	}
	return res, low
}

func decodeNormalTexel(img *image.NRGBA, o int) [3]float64 {
	p := img.Pix[4*o:]
	n := [3]float64{float64(p[0])/127.5 - 1, float64(p[1])/127.5 - 1, float64(p[2])/127.5 - 1}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}
}

func TestBakeMapsAdjacentMarginCrossesSeams(t *testing.T) {
	ext, _ := bakeMarginBox(t, sceneassembly.BakeMarginExtend)
	adj, low := bakeMarginBox(t, sceneassembly.BakeMarginAdjacent)
	if ext.MarginType != "" || adj.MarginType != sceneassembly.BakeMarginAdjacent {
		t.Fatalf("MarginType = %q / %q", ext.MarginType, adj.MarginType)
	}

	var meshes []render3d.Mesh
	for _, d := range low.Drawables {
		for _, p := range d.Parts {
			meshes = append(meshes, p.Mesh)
		}
	}
	owner, tris := scenesculpt.RasterizeAtlas(64, meshes)
	plan := sceneassembly.PlanAdjacentMargin(64, meshes, owner, tris, 3)
	if len(plan.Fills) < 20 {
		t.Fatalf("expected margin texels across seams, got %d", len(plan.Fills))
	}
	faceNormal := func(ti int32) [3]float64 {
		tr := tris[ti]
		m := &meshes[tr.Mesh]
		a, b, c := m.Positions[tr.Idx[0]], m.Positions[tr.Idx[1]], m.Positions[tr.Idx[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		return [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
	}
	dot := func(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
	adjMatch, extMatch := 0, 0
	for _, f := range plan.Fills {
		want := faceNormal(f.Tri)
		if dot(decodeNormalTexel(adj.Images["object-normal"], f.O), want) > 0.95 {
			adjMatch++
		}
		if dot(decodeNormalTexel(ext.Images["object-normal"], f.O), want) > 0.95 {
			extMatch++
		}
	}
	n := len(plan.Fills)
	t.Logf("seam texels %d: adjacent matches %d, extend matches %d", n, adjMatch, extMatch)
	if adjMatch < n*9/10 {
		t.Fatalf("adjacent margin matched the 3D-adjacent face on %d of %d seam texels", adjMatch, n)
	}
	if extMatch > n/10 {
		t.Fatalf("extend margin unexpectedly matched the 3D-adjacent face on %d of %d seam texels", extMatch, n)
	}

	// Covered texels are untouched; only margin texels change.
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		if !bytes.Equal(ext.Images["object-normal"].Pix[4*o:4*o+4], adj.Images["object-normal"].Pix[4*o:4*o+4]) {
			t.Fatalf("covered texel %d differs between margin types", o)
		}
	}

	// The material-id map copies flat colours across seams, never blending them.
	ids := map[[3]uint8]bool{}
	for o, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			p := adj.Images["material-id"].Pix[4*o:]
			ids[[3]uint8{p[0], p[1], p[2]}] = true
		}
	}
	for _, f := range plan.Fills {
		p := adj.Images["material-id"].Pix[4*f.O:]
		if !ids[[3]uint8{p[0], p[1], p[2]}] {
			t.Fatalf("material-id margin texel %d holds a blended colour %v", f.O, p[:3])
		}
	}

	again, _ := bakeMarginBox(t, sceneassembly.BakeMarginAdjacent)
	for name, img := range adj.Images {
		if !bytes.Equal(img.Pix, again.Images[name].Pix) {
			t.Fatalf("adjacent margin %s map is not deterministic", name)
		}
	}

	// Golden: the top-left 32x36 of the object-space normal map, extend on the left and adjacent on the right.
	sheet := image.NewNRGBA(image.Rect(0, 0, 64, 36))
	for y := range 36 {
		for x := range 32 {
			sheet.SetNRGBA(x, y, ext.Images["object-normal"].NRGBAAt(x, y))
			sheet.SetNRGBA(32+x, y, adj.Images["object-normal"].NRGBAAt(x, y))
		}
	}
	path := filepath.Join("testdata", "golden", "bake-margin-adjacent.png")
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

func TestBakeMapsExtendMarginUnchanged(t *testing.T) {
	def, _ := bakeMarginBox(t, "")
	ext, _ := bakeMarginBox(t, sceneassembly.BakeMarginExtend)
	for name, img := range def.Images {
		if !bytes.Equal(img.Pix, ext.Images[name].Pix) {
			t.Fatalf("explicit extend changed the %s map", name)
		}
	}
}
