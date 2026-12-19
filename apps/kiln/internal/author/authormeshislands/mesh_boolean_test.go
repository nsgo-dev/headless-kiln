package authormeshislands

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeTestBoxScene(t *testing.T, name, matName string, sx, sy, sz float64, color math3d.Vec4) *sceneclothedit1.Scene {
	t.Helper()
	pm, err := cadcore.Box(sx, sy, sz)
	if err != nil {
		t.Fatalf("cad.Box(%s): %v", name, err)
	}
	pm.SetDefaultMaterial(matName)
	parts := pm.Triangulate(matName)

	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)

	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: color,
		Roughness: 0.5,
	}
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts:  make([]scenemodel.Part, 0, len(parts)),
	}
	for i, tp := range parts {
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh:       tp.Mesh,
			MeshID:     uint32(i + 1),
			Material:   mat,
			MaterialID: 1,
		})
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: matName},
	}
}

func TestMeshBooleanDifferenceThroughHole(t *testing.T) {
	base := makeTestBoxScene(t, "base", "concrete", 2, 2, 2, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})
	cutter := makeTestBoxScene(t, "cutter", "cutter_mat", 1, 3, 1, math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.4, W: 1})

	res, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:            MeshBooleanDifference,
		AutoUV:        true,
		RecalcNormals: true,
		RepairInputs:  true,
		Name:          "carved",
	})
	if err != nil {
		t.Fatalf("ApplyMeshBoolean difference: %v", err)
	}
	if rep.Op != MeshBooleanDifference {
		t.Fatalf("Op = %q, want difference", rep.Op)
	}
	if !rep.Watertight {
		t.Fatalf("expected watertight result")
	}
	if rep.BaseTriangles != 12 || rep.CutterTriangles != 12 {
		t.Fatalf("input triangles base=%d cutter=%d, want 12 each", rep.BaseTriangles, rep.CutterTriangles)
	}
	if rep.CutFaceTriangles <= 0 {
		t.Fatalf("expected positive CutFaceTriangles, got %d", rep.CutFaceTriangles)
	}
	// 2*2*2 - 1*2*1 = 6.0
	if math.Abs(rep.ResultVolume-6.0) > 1e-3 {
		t.Fatalf("ResultVolume = %v, want ~6.0 (strictly < 8.0)", rep.ResultVolume)
	}
	if rep.ResultVolume >= 8.0 {
		t.Fatalf("difference should strictly reduce volume below 8.0, got %v", rep.ResultVolume)
	}

	// Verify UVs, outward unit normals, and glTF tangents on every part.
	for _, d := range res.Built.Drawables {
		for pi, p := range d.Parts {
			n := len(p.Mesh.Positions)
			if len(p.Mesh.UVs) != n {
				t.Fatalf("part %d: UVs=%d, want %d", pi, len(p.Mesh.UVs), n)
			}
			if len(p.Mesh.Normals) != n {
				t.Fatalf("part %d: Normals=%d, want %d", pi, len(p.Mesh.Normals), n)
			}
			if len(p.Mesh.Tangents) != n {
				t.Fatalf("part %d: Tangents=%d, want %d", pi, len(p.Mesh.Tangents), n)
			}
			for vi, nm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nm.X*nm.X + nm.Y*nm.Y + nm.Z*nm.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("part %d vert %d: normal length = %v, want 1", pi, vi, l)
				}
			}
		}
	}
}

func TestMeshBooleanUnion(t *testing.T) {
	base := makeTestBoxScene(t, "base", "stone", 2, 2, 2, math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1})
	cutter := makeTestBoxScene(t, "cutter", "stone", 2, 2, 2, math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1})

	_, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:            MeshBooleanUnion,
		Offset:        [3]float64{1, 0, 0},
		AutoUV:        true,
		RecalcNormals: true,
		RepairInputs:  true,
	})
	if err != nil {
		t.Fatalf("ApplyMeshBoolean union: %v", err)
	}
	if !rep.Watertight {
		t.Fatalf("expected watertight union")
	}
	// Union of [-1,1]^3 and [0,2]x[-1,1]^2 has volume 3*2*2 = 12.0 (strictly > 8 and < 16).
	if rep.ResultVolume <= 8.0 || rep.ResultVolume >= 16.0 {
		t.Fatalf("union volume = %v, want strictly in (8, 16)", rep.ResultVolume)
	}
	if math.Abs(rep.ResultVolume-12.0) > 1e-3 {
		t.Fatalf("union volume = %v, want ~12.0", rep.ResultVolume)
	}
	if rep.Bounds == nil {
		t.Fatalf("expected bounds")
	}
	if math.Abs(rep.Bounds.Min[0]-(-1.0)) > 1e-3 || math.Abs(rep.Bounds.Max[0]-2.0) > 1e-3 {
		t.Fatalf("union X bounds = [%v, %v], want [-1, 2]", rep.Bounds.Min[0], rep.Bounds.Max[0])
	}
}

func TestMeshBooleanIntersect(t *testing.T) {
	base := makeTestBoxScene(t, "base", "metal", 2, 2, 2, math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1})
	cutter := makeTestBoxScene(t, "cutter", "metal", 2, 2, 2, math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1})

	_, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:            MeshBooleanIntersect,
		Offset:        [3]float64{1, 0, 0},
		AutoUV:        true,
		RecalcNormals: true,
		RepairInputs:  true,
	})
	if err != nil {
		t.Fatalf("ApplyMeshBoolean intersect: %v", err)
	}
	if !rep.Watertight {
		t.Fatalf("expected watertight intersect")
	}
	// Overlap is [0,1]x[-1,1]x[-1,1] -> volume 4.0.
	if math.Abs(rep.ResultVolume-4.0) > 1e-3 {
		t.Fatalf("intersect volume = %v, want ~4.0", rep.ResultVolume)
	}
	if rep.Bounds == nil {
		t.Fatalf("expected bounds")
	}
	if math.Abs(rep.Bounds.Min[0]-0.0) > 1e-3 || math.Abs(rep.Bounds.Max[0]-1.0) > 1e-3 {
		t.Fatalf("intersect X bounds = [%v, %v], want [0, 1]", rep.Bounds.Min[0], rep.Bounds.Max[0])
	}
}

func TestMeshBooleanCutterTransformAndCutMaterial(t *testing.T) {
	base := makeTestBoxScene(t, "wall", "wall", 2, 2, 2, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})
	cutter := makeTestBoxScene(t, "cutter", "default", 1, 1, 1, math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})

	res, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:            MeshBooleanDifference,
		Offset:        [3]float64{0.2, 0, 0},
		RotDeg:        [3]float64{0, 45, 0},
		Scale:         [3]float64{0.5, 3.0, 0.5},
		CutMaterial:   "bore",
		CutColor:      "#CC4422",
		AutoUV:        true,
		RecalcNormals: true,
		RepairInputs:  true,
		Name:          "wall_cut",
	})
	if err != nil {
		t.Fatalf("ApplyMeshBoolean: %v", err)
	}
	// Rotated 0.5x0.5 square bore through height 2 removes 0.5*0.5*2 = 0.5 volume -> 7.5.
	if math.Abs(rep.ResultVolume-7.5) > 1e-3 {
		t.Fatalf("ResultVolume = %v, want ~7.5", rep.ResultVolume)
	}
	if !slices.Contains(rep.Materials, "wall") || !slices.Contains(rep.Materials, "bore") {
		t.Fatalf("Materials = %v, want both wall and bore", rep.Materials)
	}
	wantCol, err := ParseBooleanHexColor("#CC4422")
	if err != nil {
		t.Fatalf("ParseBooleanHexColor: %v", err)
	}
	foundBore := false
	for _, p := range res.Built.Drawables[0].Parts {
		if p.Material.Name == "bore" {
			foundBore = true
			if math.Abs(float64(p.Material.BaseColor.X-wantCol.X)) > 1e-4 ||
				math.Abs(float64(p.Material.BaseColor.Y-wantCol.Y)) > 1e-4 ||
				math.Abs(float64(p.Material.BaseColor.Z-wantCol.Z)) > 1e-4 {
				t.Fatalf("bore BaseColor = %+v, want %+v", p.Material.BaseColor, wantCol)
			}
			if len(p.Mesh.Indices)/3 != rep.CutFaceTriangles {
				t.Fatalf("bore tris = %d, want CutFaceTriangles = %d", len(p.Mesh.Indices)/3, rep.CutFaceTriangles)
			}
		}
	}
	if !foundBore {
		t.Fatalf("bore material part not found in result scene")
	}

	// Verify GLB round-trip & determinism.
	glb1, err := sceneexportglb.EncodeGLBFull(res.Built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull run 1: %v", err)
	}
	res2, rep2, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:            MeshBooleanDifference,
		Offset:        [3]float64{0.2, 0, 0},
		RotDeg:        [3]float64{0, 45, 0},
		Scale:         [3]float64{0.5, 3.0, 0.5},
		CutMaterial:   "bore",
		CutColor:      "#CC4422",
		AutoUV:        true,
		RecalcNormals: true,
		RepairInputs:  true,
		Name:          "wall_cut",
	})
	if err != nil {
		t.Fatalf("ApplyMeshBoolean run 2: %v", err)
	}
	glb2, err := sceneexportglb.EncodeGLBFull(res2.Built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull run 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not deterministic across identical runs (%d vs %d bytes)", len(glb1), len(glb2))
	}
	if rep.ResultTriangles != rep2.ResultTriangles || rep.CutFaceTriangles != rep2.CutFaceTriangles || rep.ResultVolume != rep2.ResultVolume {
		t.Fatalf("report mismatch between runs: %+v vs %+v", rep, rep2)
	}
}

func TestMeshBooleanValidationErrors(t *testing.T) {
	base := makeTestBoxScene(t, "base", "mat", 2, 2, 2, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})
	cutter := makeTestBoxScene(t, "cutter", "mat", 1, 1, 1, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1})

	if _, _, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{Op: "bogus"}); err == nil {
		t.Errorf("expected error for invalid op")
	}
	if _, _, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:    MeshBooleanDifference,
		Scale: [3]float64{1, 0, 1},
	}); err == nil {
		t.Errorf("expected error for zero scale component")
	}
	if _, _, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:       MeshBooleanDifference,
		CutColor: "not-a-color",
	}); err == nil {
		t.Errorf("expected error for invalid cut color")
	}
	if _, _, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op:     MeshBooleanIntersect,
		Offset: [3]float64{10, 0, 0},
	}); err == nil {
		t.Errorf("expected error for disjoint intersect")
	}
}
