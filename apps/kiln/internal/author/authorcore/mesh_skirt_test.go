package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mskrBuildQuadScene(y0, y1, y2, y3 float32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("terrain")
	root.AddChild(node)

	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"terrain": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "terrain",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: []math3d.Vec3{
								{X: 0, Y: y0, Z: 0},
								{X: 0, Y: y1, Z: 1},
								{X: 1, Y: y2, Z: 1},
								{X: 1, Y: y3, Z: 0},
							},
							Normals: []math3d.Vec3{
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
							},
							UVs: []math3d.Vec2{
								{X: 0, Y: 0},
								{X: 0, Y: 1},
								{X: 1, Y: 1},
								{X: 1, Y: 0},
							},
							Indices: []uint32{0, 1, 2, 0, 2, 3},
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "grass",
							BaseColor: math3d.Vec4{X: 0.2, Y: 0.55, Z: 0.2, W: 1},
							Roughness: 0.85,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mskrBuildTwoTierQuadsScene() *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("building")
	root.AddChild(node)

	// Lower floor quad at Y=0 and upper roof quad at Y=3.0 (both open with 4 boundary edges each).
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"building": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "building",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: []math3d.Vec3{
								// Lower quad (Y=0)
								{X: 0, Y: 0, Z: 0},
								{X: 0, Y: 0, Z: 2},
								{X: 2, Y: 0, Z: 2},
								{X: 2, Y: 0, Z: 0},
								// Upper roof quad (Y=3)
								{X: 0, Y: 3, Z: 0},
								{X: 0, Y: 3, Z: 2},
								{X: 2, Y: 3, Z: 2},
								{X: 2, Y: 3, Z: 0},
							},
							Normals: []math3d.Vec3{
								{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
								{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
							},
							Indices: []uint32{
								0, 1, 2, 0, 2, 3,
								4, 5, 6, 4, 6, 7,
							},
						},
						MeshID:     0,
						MaterialID: 0,
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshSkirtFlatQuad(t *testing.T) {
	b := mskrBuildQuadScene(0, 0, 0, 0)
	opts := DefaultMeshSkirtOptions()
	opts.Depth = 0.75

	rep, err := SkirtMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 {
		t.Fatalf("PrimitivesProcessed = %d, want 1", rep.PrimitivesProcessed)
	}
	if rep.BoundaryEdgesFound != 4 || rep.EdgesSkirted != 4 {
		t.Fatalf("boundary edges = %d/%d, want 4/4", rep.EdgesSkirted, rep.BoundaryEdgesFound)
	}
	if rep.SkirtTrianglesAdded != 8 {
		t.Fatalf("SkirtTrianglesAdded = %d, want 8", rep.SkirtTrianglesAdded)
	}
	if rep.TrianglesBefore != 2 || rep.TrianglesAfter != 10 {
		t.Fatalf("triangles = %d->%d, want 2->10", rep.TrianglesBefore, rep.TrianglesAfter)
	}
	if math.Abs(rep.BottomElevation-(-0.75)) > 1e-5 {
		t.Fatalf("BottomElevation = %v, want -0.75", rep.BottomElevation)
	}
	if math.Abs(rep.BoundsMin[1]-(-0.75)) > 1e-5 || math.Abs(rep.BoundsMax[1]) > 1e-5 {
		t.Fatalf("Y bounds = [%v, %v], want [-0.75, 0]", rep.BoundsMin[1], rep.BoundsMax[1])
	}

	// Verify skirt normals are strictly horizontal and outward-facing.
	mesh := &b.Drawables[0].Parts[0].Mesh
	if len(mesh.Normals) != len(mesh.Positions) || len(mesh.UVs) != len(mesh.Positions) {
		t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
	}
	for i := 4; i < len(mesh.Normals); i++ {
		n := mesh.Normals[i]
		p := mesh.Positions[i]
		if math.Abs(float64(n.Y)) > 1e-5 {
			t.Fatalf("skirt vertex %d normal not horizontal: %+v", i, n)
		}
		// Outward normal dotted with (p - center) in XZ should be > 0.
		dot := float64(n.X)*(float64(p.X)-0.5) + float64(n.Z)*(float64(p.Z)-0.5)
		if dot <= 0 {
			t.Fatalf("skirt vertex %d normal %+v does not point outward at %+v (dot=%v)", i, n, p, dot)
		}
	}
}

func TestMeshSkirtTiltedQuadFlatVsContour(t *testing.T) {
	// Tilted terrain quad: left side at Y=0, right side at Y=1.
	bFlat := mskrBuildQuadScene(0, 0, 1, 1)
	flatOpts := DefaultMeshSkirtOptions()
	flatOpts.Depth = 0.5
	flatOpts.FlatBottom = true

	repFlat, err := SkirtMeshBuilt(bFlat, flatOpts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt flat: %v", err)
	}
	if math.Abs(repFlat.BottomElevation-(-0.5)) > 1e-5 {
		t.Fatalf("flat BottomElevation = %v, want -0.5", repFlat.BottomElevation)
	}
	// Every skirt bottom vertex (indices 4+1, 4+2, 8+1, 8+2, ...) must be at Y = -0.5.
	flatMesh := &bFlat.Drawables[0].Parts[0].Mesh
	for q := 4; q+3 < len(flatMesh.Positions); q += 4 {
		if math.Abs(float64(flatMesh.Positions[q+1].Y)-(-0.5)) > 1e-5 ||
			math.Abs(float64(flatMesh.Positions[q+2].Y)-(-0.5)) > 1e-5 {
			t.Fatalf("flat bottom vertex not aligned to -0.5: %+v %+v", flatMesh.Positions[q+1], flatMesh.Positions[q+2])
		}
	}

	// Contour mode: each boundary vertex drops by constant -Depth from its own Y.
	bContour := mskrBuildQuadScene(0, 0, 1, 1)
	contourOpts := DefaultMeshSkirtOptions()
	contourOpts.Depth = 0.5
	contourOpts.FlatBottom = false

	repContour, err := SkirtMeshBuilt(bContour, contourOpts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt contour: %v", err)
	}
	if math.Abs(repContour.BottomElevation-(-0.5)) > 1e-5 {
		t.Fatalf("contour BottomElevation = %v, want -0.5", repContour.BottomElevation)
	}
	contourMesh := &bContour.Drawables[0].Parts[0].Mesh
	sawHighBottom := false
	for q := 4; q+3 < len(contourMesh.Positions); q += 4 {
		topA := contourMesh.Positions[q]
		botA := contourMesh.Positions[q+1]
		if math.Abs(float64(topA.Y-botA.Y)-0.5) > 1e-5 {
			t.Fatalf("contour drop = %v, want 0.5 (top=%+v bot=%+v)", topA.Y-botA.Y, topA, botA)
		}
		if math.Abs(float64(botA.Y)-0.5) < 1e-4 {
			sawHighBottom = true
		}
	}
	if !sawHighBottom {
		t.Fatal("expected contour mode to keep high edge bottom at Y=0.5")
	}
}

func TestMeshSkirtCapBottom(t *testing.T) {
	b := mskrBuildQuadScene(0, 0, 0, 0)
	opts := DefaultMeshSkirtOptions()
	opts.Depth = 0.5
	opts.FlatBottom = true
	opts.CapBottom = true

	rep, err := SkirtMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt cap: %v", err)
	}
	// 8 skirt wall tris + 4 bottom cap fan tris = 12 added tris.
	if rep.SkirtTrianglesAdded != 12 || rep.TrianglesAfter != 14 {
		t.Fatalf("cap tris = +%d (%d total), want +12 (14 total)", rep.SkirtTrianglesAdded, rep.TrianglesAfter)
	}

	// Check that bottom cap vertices have downward (-Y) normals and lie at Y = -0.5.
	mesh := &b.Drawables[0].Parts[0].Mesh
	downCount := 0
	for i := 4; i < len(mesh.Normals); i++ {
		if mesh.Normals[i].Y < -0.99 {
			downCount++
			if math.Abs(float64(mesh.Positions[i].Y)-(-0.5)) > 1e-5 {
				t.Fatalf("cap vertex %d Y = %v, want -0.5", i, mesh.Positions[i].Y)
			}
		}
	}
	if downCount == 0 {
		t.Fatal("expected downward-facing cap vertices")
	}

	// When FlatBottom is false, CapBottom is ignored.
	bNoCap := mskrBuildQuadScene(0, 0, 0, 0)
	opts.FlatBottom = false
	repNoCap, err := SkirtMeshBuilt(bNoCap, opts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt contour+cap: %v", err)
	}
	if repNoCap.SkirtTrianglesAdded != 8 {
		t.Fatalf("contour mode with CapBottom=true added %d tris, want 8", repNoCap.SkirtTrianglesAdded)
	}
}

func TestMeshSkirtMaxHeightFilter(t *testing.T) {
	b := mskrBuildTwoTierQuadsScene()
	opts := DefaultMeshSkirtOptions()
	opts.Depth = 0.4
	opts.MaxHeight = 0.5

	rep, err := SkirtMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt max-height: %v", err)
	}
	// Total open edges: 4 on lower quad + 4 on upper roof quad = 8.
	// Only the 4 lower edges (Y=0 <= 0.5) should be skirted.
	if rep.BoundaryEdgesFound != 8 {
		t.Fatalf("BoundaryEdgesFound = %d, want 8", rep.BoundaryEdgesFound)
	}
	if rep.EdgesSkirted != 4 {
		t.Fatalf("EdgesSkirted = %d, want 4", rep.EdgesSkirted)
	}
	if rep.SkirtTrianglesAdded != 8 {
		t.Fatalf("SkirtTrianglesAdded = %d, want 8", rep.SkirtTrianglesAdded)
	}
	if math.Abs(rep.BoundsMin[1]-(-0.4)) > 1e-5 {
		t.Fatalf("BoundsMin[1] = %v, want -0.4", rep.BoundsMin[1])
	}
}

func TestMeshSkirtTaper(t *testing.T) {
	// Quad spans [0, 1] x [0, 1], center (0.5, 0.5). With Taper=0.2, bottom spans [-0.1, 1.1].
	b := mskrBuildQuadScene(0, 0, 0, 0)
	opts := DefaultMeshSkirtOptions()
	opts.Depth = 0.5
	opts.Taper = 0.2

	rep, err := SkirtMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SkirtMeshBuilt taper: %v", err)
	}
	if math.Abs(rep.BoundsMin[0]-(-0.1)) > 1e-4 || math.Abs(rep.BoundsMax[0]-1.1) > 1e-4 ||
		math.Abs(rep.BoundsMin[2]-(-0.1)) > 1e-4 || math.Abs(rep.BoundsMax[2]-1.1) > 1e-4 {
		t.Fatalf("tapered XZ bounds = [%v..%v, %v..%v], want [-0.1..1.1, -0.1..1.1]",
			rep.BoundsMin[0], rep.BoundsMax[0], rep.BoundsMin[2], rep.BoundsMax[2])
	}
}

func TestMeshSkirtGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mskrBuildQuadScene(0, 0.2, 0.4, 0.1), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshSkirtOptions()
	opts.Depth = 0.6
	opts.Taper = 0.1
	opts.CapBottom = true

	rep1, err := SkirtMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SkirtMeshGLB run 1: %v", err)
	}
	rep2, err := SkirtMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SkirtMeshGLB run 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("SkirtMeshGLB is not byte-deterministic across identical runs")
	}
	if rep1.SkirtTrianglesAdded != rep2.SkirtTrianglesAdded || rep1.TrianglesAfter != 14 {
		t.Fatalf("unexpected reports: rep1=%+v rep2=%+v", rep1, rep2)
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshSkirtInvalidOptions(t *testing.T) {
	if _, err := SkirtMeshBuilt(nil, DefaultMeshSkirtOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	b := mskrBuildQuadScene(0, 0, 0, 0)
	badOpts := []MeshSkirtOptions{
		{Depth: 0, FlatBottom: true},
		{Depth: -0.5, FlatBottom: true},
		{Depth: math.NaN(), FlatBottom: true},
		{Depth: math.Inf(1), FlatBottom: true},
		{Depth: 0.5, Taper: -0.6},
		{Depth: 0.5, Taper: 0.6},
		{Depth: 0.5, Taper: math.NaN()},
		{Depth: 0.5, MaxHeight: -0.1},
		{Depth: 0.5, MaxHeight: math.Inf(1)},
	}
	for i, opts := range badOpts {
		if _, err := SkirtMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := SkirtMeshGLB("", "out.glb", DefaultMeshSkirtOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := SkirtMeshGLB("in.glb", "", DefaultMeshSkirtOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
