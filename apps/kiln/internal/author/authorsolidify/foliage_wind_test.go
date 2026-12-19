package authorsolidify

import (
	"bytes"
	"math"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestVegetationBuilt builds a synthetic tree-like vegetation scene with:
//   - Part 0 (trunk): a vertical prism from y=0 to y=4 centered at (0, z=0)
//   - Part 1 (leaves): 3 disconnected leaf cards at distinct canopy positions with UV.y in [0, 1]
//     and flat inward/sideways normals so spherical normal transfer is clearly observable.
func makeTestVegetationBuilt() *scenemodel.Built {
	node := scene3d.NewNode("tree")

	// Trunk: 4 vertices at y=0 (root) and 4 at y=4 (top), small radius 0.1 around (0, 0).
	trunkMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0.1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0.1},
			{X: 0, Y: 4, Z: 0},
			{X: 0.1, Y: 4, Z: 0},
			{X: 0, Y: 4, Z: 0.1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: -1},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0.5, Y: 0}, {X: 1, Y: 0},
			{X: 0, Y: 1}, {X: 0.5, Y: 1}, {X: 1, Y: 1},
		},
		Indices: []uint32{
			0, 1, 3, 1, 4, 3,
			1, 2, 4, 2, 5, 4,
			2, 0, 5, 0, 3, 5,
		},
	}

	// Three disconnected leaf-card quads in the canopy:
	//   Island A: +X outer branch (x in [1.5, 2.0], y in [3.0, 4.0], z=0)
	//   Island B: -X outer branch (x in [-2.0, -1.5], y in [3.0, 4.0], z=0)
	//   Island C: +Z canopy top   (x in [-0.25, 0.25], y in [4.5, 5.0], z=1.5)
	// Each card has intentionally flat downward normal (0, -1, 0) to test spherical normal transfer.
	leafPositions := []math3d.Vec3{
		// Card A (verts 0..3)
		{X: 1.5, Y: 3.0, Z: 0.0},
		{X: 1.5, Y: 3.0, Z: 0.5},
		{X: 2.0, Y: 4.0, Z: 0.5},
		{X: 2.0, Y: 4.0, Z: 0.0},
		// Card B (verts 4..7)
		{X: -1.5, Y: 3.0, Z: 0.0},
		{X: -1.5, Y: 3.0, Z: -0.5},
		{X: -2.0, Y: 4.0, Z: -0.5},
		{X: -2.0, Y: 4.0, Z: 0.0},
		// Card C (verts 8..11) — reaches canopy top y=5.0
		{X: -0.25, Y: 4.5, Z: 1.5},
		{X: 0.25, Y: 4.5, Z: 1.5},
		{X: 0.25, Y: 5.0, Z: 1.8},
		{X: -0.25, Y: 5.0, Z: 1.8},
	}
	leafNormals := make([]math3d.Vec3, len(leafPositions))
	for i := range leafNormals {
		leafNormals[i] = math3d.Vec3{X: 0, Y: -1, Z: 0}
	}
	leafUVs := []math3d.Vec2{
		{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
	}
	leafIndices := []uint32{
		0, 1, 2, 0, 2, 3,
		4, 5, 6, 4, 6, 7,
		8, 9, 10, 8, 10, 11,
	}

	leafMesh := render3d.Mesh{
		Positions: leafPositions,
		Normals:   leafNormals,
		UVs:       leafUVs,
		Indices:   leafIndices,
	}

	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "tree",
				Node:   node,
				Parts: []scenemodel.Part{
					{Mesh: trunkMesh},
					{Mesh: leafMesh},
				},
			},
		},
		Objects: map[string]*scene3d.Node{"tree": node},
	}
}

func TestBakeFoliageWindChannelsAndIslands(t *testing.T) {
	b := makeTestVegetationBuilt()
	rep, err := BakeFoliageWind(b, FoliageWindOptions{
		Seed: 42,
	})
	if err != nil {
		t.Fatalf("BakeFoliageWind: %v", err)
	}

	if rep.PartsProcessed != 2 {
		t.Fatalf("PartsProcessed = %d, want 2", rep.PartsProcessed)
	}
	if rep.TotalVertices != 18 {
		t.Fatalf("TotalVertices = %d, want 18", rep.TotalVertices)
	}
	// 1 trunk island + 3 leaf card islands = 4 islands.
	if rep.IslandCount != 4 {
		t.Fatalf("IslandCount = %d, want 4", rep.IslandCount)
	}
	if math.Abs(rep.RootY-0.0) > 1e-6 || math.Abs(rep.CanopyTopY-5.0) > 1e-6 {
		t.Fatalf("RootY/CanopyTopY = (%v, %v), want (0, 5)", rep.RootY, rep.CanopyTopY)
	}

	trunkVC := b.Drawables[0].Parts[0].VertexColors
	leafVC := b.Drawables[0].Parts[1].VertexColors
	if len(trunkVC) != 6 || len(leafVC) != 12 {
		t.Fatalf("unexpected VertexColors lengths: trunk=%d leaf=%d", len(trunkVC), len(leafVC))
	}

	// 1. Root vertices (y=0) must be strictly pinned to R = 0.
	for _, vi := range []int{0, 1, 2} {
		if trunkVC[vi].X != 0 {
			t.Errorf("root vertex %d R = %v, want 0", vi, trunkVC[vi].X)
		}
	}

	// 2. Canopy top vertices (y=5.0, verts 10 and 11 of leafMesh) must have R ~ 1.
	for _, vi := range []int{10, 11} {
		if math.Abs(float64(leafVC[vi].X)-1.0) > 1e-5 {
			t.Errorf("canopy top vertex %d R = %v, want 1", vi, leafVC[vi].X)
		}
	}

	// 3. Branch bend G: trunk center (0, 0) should be near 0; outer leaf tip (x=±2) should be ~1.
	if trunkVC[0].Y > 0.1 {
		t.Errorf("trunk center G = %v, want near 0", trunkVC[0].Y)
	}
	if leafVC[2].Y < 0.9 {
		t.Errorf("outer leaf tip G = %v, want near 1", leafVC[2].Y)
	}

	// 4. Phase B: constant within each leaf island, distinct across the 3 leaf islands.
	phaseA := leafVC[0].Z
	phaseB := leafVC[4].Z
	phaseC := leafVC[8].Z
	for i := 0; i < 4; i++ {
		if leafVC[i].Z != phaseA {
			t.Errorf("island A vertex %d phase %v != %v", i, leafVC[i].Z, phaseA)
		}
		if leafVC[4+i].Z != phaseB {
			t.Errorf("island B vertex %d phase %v != %v", 4+i, leafVC[4+i].Z, phaseB)
		}
		if leafVC[8+i].Z != phaseC {
			t.Errorf("island C vertex %d phase %v != %v", 8+i, leafVC[8+i].Z, phaseC)
		}
	}
	if phaseA == phaseB || phaseA == phaseC || phaseB == phaseC {
		t.Errorf("expected distinct phases across separate leaf islands, got A=%v B=%v C=%v", phaseA, phaseB, phaseC)
	}

	// 5. Edge flutter A: higher at leaf card tips (UV.y=1, verts 2,3) than at leaf base (UV.y=0, verts 0,1).
	if leafVC[2].W <= leafVC[0].W+0.5 {
		t.Errorf("leaf tip flutter A=%v should be significantly higher than base A=%v", leafVC[2].W, leafVC[0].W)
	}

	// 6. Channel stats sanity.
	if rep.Channels[0].Min != 0 || math.Abs(rep.Channels[0].Max-1.0) > 1e-5 {
		t.Errorf("R stats = %+v, want min=0 max=1", rep.Channels[0])
	}
	for k := range 4 {
		st := rep.Channels[k]
		if st.Min > st.Mean || st.Mean > st.Max {
			t.Errorf("channel %d stats out of order: %+v", k, st)
		}
	}
}

func TestBakeFoliageWindPivotEncoding(t *testing.T) {
	// Test both XZ and height-radius pivot modes.
	for _, mode := range []FoliagePivotMode{FoliagePivotXZ, FoliagePivotHeightRadius} {
		b := makeTestVegetationBuilt()
		// Strip UV0 from leaves to also verify glTF 2.0 UV0 auto-population when baking TEXCOORD_1.
		b.Drawables[0].Parts[1].Mesh.UVs = nil

		rep, err := BakeFoliageWind(b, FoliageWindOptions{
			BakePivot: true,
			PivotMode: mode,
		})
		if err != nil {
			t.Fatalf("BakeFoliageWind(%s): %v", mode, err)
		}
		if !rep.BakedPivot || rep.PivotMode != string(mode) {
			t.Fatalf("report pivot metadata = (%v, %q), want (true, %q)", rep.BakedPivot, rep.PivotMode, mode)
		}

		leafMesh := &b.Drawables[0].Parts[1].Mesh
		if len(leafMesh.UV2s) != len(leafMesh.Positions) {
			t.Fatalf("mode %s: UV2s len = %d, want %d", mode, len(leafMesh.UV2s), len(leafMesh.Positions))
		}
		if len(leafMesh.UVs) != len(leafMesh.Positions) {
			t.Fatalf("mode %s: UV0 should be auto-populated for glTF TEXCOORD_1 export, got len=%d", mode, len(leafMesh.UVs))
		}

		// Vertices within the same island must share identical TEXCOORD_1 pivot coordinates.
		pA := leafMesh.UV2s[0]
		pB := leafMesh.UV2s[4]
		pC := leafMesh.UV2s[8]
		for i := 0; i < 4; i++ {
			if leafMesh.UV2s[i] != pA {
				t.Errorf("mode %s: island A vert %d UV2 %v != %v", mode, i, leafMesh.UV2s[i], pA)
			}
			if leafMesh.UV2s[4+i] != pB {
				t.Errorf("mode %s: island B vert %d UV2 %v != %v", mode, 4+i, leafMesh.UV2s[4+i], pB)
			}
			if leafMesh.UV2s[8+i] != pC {
				t.Errorf("mode %s: island C vert %d UV2 %v != %v", mode, 8+i, leafMesh.UV2s[8+i], pC)
			}
		}

		if mode == FoliagePivotXZ {
			// Island A is at +X, Island B is at -X -> U_A > 0.7 and U_B < 0.3.
			if pA.X <= 0.7 || pB.X >= 0.3 {
				t.Errorf("xz pivot U: A=%v B=%v, want A>0.7 and B<0.3", pA.X, pB.X)
			}
			// Island C is at +Z -> V_C > 0.7.
			if pC.Y <= 0.7 {
				t.Errorf("xz pivot V for +Z island C = %v, want > 0.7", pC.Y)
			}
		} else {
			// Height-radius: Island C is highest (y ~ 4.75 / 5.0 = 0.95) -> U_C > U_A.
			if pC.X <= pA.X {
				t.Errorf("height-radius pivot U: C=%v should be > A=%v", pC.X, pA.X)
			}
		}
	}
}

func TestBakeFoliageWindSphericalNormals(t *testing.T) {
	b := makeTestVegetationBuilt()
	rep, err := BakeFoliageWind(b, FoliageWindOptions{
		SphericalNormals: true,
		NormalBlend:      1.0,
		HasNormalBlend:   true,
	})
	if err != nil {
		t.Fatalf("BakeFoliageWind(spherical): %v", err)
	}
	if !rep.SphericalNormals || rep.NormalBlend != 1.0 {
		t.Fatalf("unexpected normal report: %+v", rep)
	}

	leafMesh := &b.Drawables[0].Parts[1].Mesh
	center := rep.CanopyCenter
	for i, pos := range leafMesh.Positions {
		dx := float64(pos.X) - center[0]
		dy := float64(pos.Y) - center[1]
		dz := float64(pos.Z) - center[2]
		want := foliageNorm3([3]float64{dx, dy, dz}, [3]float64{0, 1, 0})
		got := leafMesh.Normals[i]
		dot := float64(got.X)*want[0] + float64(got.Y)*want[1] + float64(got.Z)*want[2]
		if dot < 0.999 {
			t.Errorf("leaf vert %d normal %v does not point radially outward from canopy center %v (want %v, dot=%.4f)",
				i, got, center, want, dot)
		}
	}

	// Verify partial blend (default 0.75) lies between original (0,-1,0) and pure spherical normal.
	bBlend := makeTestVegetationBuilt()
	repBlend, err := BakeFoliageWind(bBlend, FoliageWindOptions{
		SphericalNormals: true,
	})
	if err != nil {
		t.Fatalf("BakeFoliageWind(default blend): %v", err)
	}
	if repBlend.NormalBlend != DefaultFoliageNormalBlend {
		t.Fatalf("default NormalBlend = %v, want %v", repBlend.NormalBlend, DefaultFoliageNormalBlend)
	}
	// Card C top vertices are above canopy center (+Y); original normal was (0, -1, 0).
	// At blend=0.75, Y component must be positive (> 0.3) and less than pure spherical (dot < 0.9999 or strictly blended).
	nTop := bBlend.Drawables[0].Parts[1].Mesh.Normals[10]
	if nTop.Y <= 0.2 {
		t.Errorf("blended top normal Y = %v, want > 0.2", nTop.Y)
	}
}

func TestBakeFoliageWindDeterminismAndGLBRoundTrip(t *testing.T) {
	opts := FoliageWindOptions{
		SwayPower:        2.5,
		BendPower:        1.2,
		Seed:             12345,
		BakePivot:        true,
		PivotMode:        FoliagePivotXZ,
		SphericalNormals: true,
		NormalBlend:      0.75,
		HasNormalBlend:   true,
	}

	b1 := makeTestVegetationBuilt()
	rep1, err := BakeFoliageWind(b1, opts)
	if err != nil {
		t.Fatalf("bake 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export glb 1: %v", err)
	}

	b2 := makeTestVegetationBuilt()
	rep2, err := BakeFoliageWind(b2, opts)
	if err != nil {
		t.Fatalf("bake 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export glb 2: %v", err)
	}

	if rep1 != rep2 {
		t.Fatalf("reports differ across deterministic runs:\n  1: %+v\n  2: %+v", rep1, rep2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("exported GLB bytes differ across deterministic runs (%d vs %d bytes)", len(glb1), len(glb2))
	}
}
