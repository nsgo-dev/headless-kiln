package authornormal

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdblVerticalQuadPart(matName string, doubleSided bool) scenemodel.Part {
	return scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 1, Y: 1, Z: 0},
				{X: 0, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0.1, Y: 0.2},
				{X: 0.8, Y: 0.2},
				{X: 0.8, Y: 0.9},
				{X: 0.1, Y: 0.9},
			},
			Tangents: []math3d.Vec4{
				{X: 1, Y: 0, Z: 0, W: 1},
				{X: 1, Y: 0, Z: 0, W: 1},
				{X: 1, Y: 0, Z: 0, W: 1},
				{X: 1, Y: 0, Z: 0, W: 1},
			},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		},
		MeshID:     0,
		MaterialID: 0,
		Material: scenemodel.Material{
			Name:        matName,
			BaseColor:   math3d.Vec4{X: 0.2, Y: 0.7, Z: 0.25, W: 1},
			Roughness:   0.6,
			DoubleSided: doubleSided,
		},
	}
}

func mdblMakeBuilt(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("flag")
	root.AddChild(node)
	for i := range parts {
		parts[i].MeshID = uint32(i)
		parts[i].MaterialID = uint32(i)
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"flag": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "flag",
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
}

func TestMeshDoubleGeometryBasicAndOffset(t *testing.T) {
	built := mdblMakeBuilt(mdblVerticalQuadPart("banner", true))

	opts := DefaultMeshDoubleOptions()
	opts.Offset = 0.01
	rep, err := DoubleSidedMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("DoubleSidedMeshBuilt: %v", err)
	}

	if rep.Mode != "geometry" || rep.InputVertices != 4 || rep.OutputVertices != 8 ||
		rep.InputTriangles != 2 || rep.OutputTriangles != 4 || rep.ModifiedSubmeshes != 1 ||
		math.Abs(rep.Offset-0.01) > 1e-9 || rep.FlipBackU {
		t.Fatalf("unexpected report: %+v", rep)
	}

	part := built.Drawables[0].Parts[0]
	if part.Material.DoubleSided {
		t.Fatalf("geometry mode should set DoubleSided=false")
	}
	m := part.Mesh
	if len(m.Positions) != 8 || len(m.Normals) != 8 || len(m.Indices) != 12 || len(m.Tangents) != 8 {
		t.Fatalf("unexpected mesh counts: pos=%d norm=%d idx=%d tan=%d",
			len(m.Positions), len(m.Normals), len(m.Indices), len(m.Tangents))
	}

	// Front vertices stay at z=0 with normal +Z and tangent W=+1.
	for i := 0; i < 4; i++ {
		if math.Abs(float64(m.Positions[i].Z)) > 1e-6 {
			t.Fatalf("front vertex %d Z=%v, want 0", i, m.Positions[i].Z)
		}
		if math.Abs(float64(m.Normals[i].Z-1)) > 1e-6 {
			t.Fatalf("front normal %d = %+v, want +Z", i, m.Normals[i])
		}
		if math.Abs(float64(m.Tangents[i].W-1)) > 1e-6 {
			t.Fatalf("front tangent %d W=%v, want +1", i, m.Tangents[i].W)
		}
	}

	// Back vertices shift to z=-0.01 with normal -Z and tangent W=-1.
	for i := 4; i < 8; i++ {
		if math.Abs(float64(m.Positions[i].Z-(-0.01))) > 1e-6 {
			t.Fatalf("back vertex %d Z=%v, want -0.01", i, m.Positions[i].Z)
		}
		if math.Abs(float64(m.Normals[i].Z-(-1))) > 1e-6 {
			t.Fatalf("back normal %d = %+v, want -Z", i, m.Normals[i])
		}
		if math.Abs(float64(m.Tangents[i].W-(-1))) > 1e-6 {
			t.Fatalf("back tangent %d W=%v, want -1", i, m.Tangents[i].W)
		}
	}

	// Verify reversed winding on back triangles (indices 6..11).
	wantBackIdx := []uint32{4, 6, 5, 4, 7, 6}
	for i, w := range wantBackIdx {
		if got := m.Indices[6+i]; got != w {
			t.Fatalf("back index[%d] = %d, want %d (all=%v)", i, got, w, m.Indices[6:])
		}
	}
	// Verify geometric face normal of back triangle points -Z.
	p0, p1, p2 := m.Positions[m.Indices[6]], m.Positions[m.Indices[7]], m.Positions[m.Indices[8]]
	e1 := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	e2 := math3d.Vec3{X: p2.X - p0.X, Y: p2.Y - p0.Y, Z: p2.Z - p0.Z}
	crossZ := e1.X*e2.Y - e1.Y*e2.X
	if crossZ >= 0 {
		t.Fatalf("back triangle crossZ = %v, want < 0", crossZ)
	}
}

func TestMeshDoubleFlipBackU(t *testing.T) {
	built := mdblMakeBuilt(mdblVerticalQuadPart("flag_cloth", false))

	opts := DefaultMeshDoubleOptions()
	opts.FlipBackU = true
	rep, err := DoubleSidedMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("DoubleSidedMeshBuilt: %v", err)
	}
	if !rep.FlipBackU {
		t.Fatalf("expected report FlipBackU=true")
	}

	uvs := built.Drawables[0].Parts[0].Mesh.UVs
	if len(uvs) != 8 {
		t.Fatalf("len(UVs) = %d, want 8", len(uvs))
	}
	for i := 0; i < 4; i++ {
		front := uvs[i]
		back := uvs[4+i]
		if math.Abs(float64(back.X-(1-front.X))) > 1e-6 {
			t.Fatalf("back UV[%d].X = %v, want 1-%v = %v", i, back.X, front.X, 1-front.X)
		}
		if math.Abs(float64(back.Y-front.Y)) > 1e-6 {
			t.Fatalf("back UV[%d].Y = %v, want %v", i, back.Y, front.Y)
		}
	}
}

func TestMeshDoubleMaterialMode(t *testing.T) {
	built := mdblMakeBuilt(mdblVerticalQuadPart("leaf_card", false))

	opts := MeshDoubleOptions{Mode: "material"}
	rep, err := DoubleSidedMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("DoubleSidedMeshBuilt: %v", err)
	}

	if rep.Mode != "material" || rep.InputVertices != 4 || rep.OutputVertices != 4 ||
		rep.InputTriangles != 2 || rep.OutputTriangles != 2 || rep.ModifiedSubmeshes != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !built.Drawables[0].Parts[0].Material.DoubleSided {
		t.Fatalf("material mode should set DoubleSided=true")
	}
}

func TestMeshDoubleMatchFilter(t *testing.T) {
	// Geometry mode with Match.
	builtGeom := mdblMakeBuilt(
		mdblVerticalQuadPart("Oak_Leaf_Card", false),
		mdblVerticalQuadPart("Oak_Trunk_Bark", false),
	)
	repGeom, err := DoubleSidedMeshBuilt(builtGeom, MeshDoubleOptions{
		Mode:  "geometry",
		Match: "leaf",
	})
	if err != nil {
		t.Fatalf("DoubleSidedMeshBuilt geometry match: %v", err)
	}
	if repGeom.ModifiedSubmeshes != 1 || repGeom.InputVertices != 8 || repGeom.OutputVertices != 12 ||
		repGeom.InputTriangles != 4 || repGeom.OutputTriangles != 6 {
		t.Fatalf("unexpected geometry match report: %+v", repGeom)
	}
	if len(builtGeom.Drawables[0].Parts[0].Mesh.Positions) != 8 {
		t.Fatalf("matched leaf part verts = %d, want 8", len(builtGeom.Drawables[0].Parts[0].Mesh.Positions))
	}
	if len(builtGeom.Drawables[0].Parts[1].Mesh.Positions) != 4 {
		t.Fatalf("unmatched trunk part verts = %d, want 4", len(builtGeom.Drawables[0].Parts[1].Mesh.Positions))
	}

	// Material mode with Match.
	builtMat := mdblMakeBuilt(
		mdblVerticalQuadPart("Oak_Leaf_Card", false),
		mdblVerticalQuadPart("Oak_Trunk_Bark", false),
	)
	repMat, err := DoubleSidedMeshBuilt(builtMat, MeshDoubleOptions{
		Mode:  "material",
		Match: "LEAF",
	})
	if err != nil {
		t.Fatalf("DoubleSidedMeshBuilt material match: %v", err)
	}
	if repMat.ModifiedSubmeshes != 1 || repMat.InputTriangles != 4 || repMat.OutputTriangles != 4 {
		t.Fatalf("unexpected material match report: %+v", repMat)
	}
	if !builtMat.Drawables[0].Parts[0].Material.DoubleSided {
		t.Fatalf("matched leaf part should have DoubleSided=true")
	}
	if builtMat.Drawables[0].Parts[1].Material.DoubleSided {
		t.Fatalf("unmatched trunk part should remain DoubleSided=false")
	}
}

func TestMeshDoubleDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	built := mdblMakeBuilt(mdblVerticalQuadPart("cape_cloth", false))
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	outA := filepath.Join(dir, "outA.glb")
	outB := filepath.Join(dir, "outB.glb")
	opts := MeshDoubleOptions{
		Mode:      "geometry",
		Offset:    0.005,
		FlipBackU: true,
	}
	repA, err := DoubleSidedMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("DoubleSidedMeshGLB A: %v", err)
	}
	repB, err := DoubleSidedMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("DoubleSidedMeshGLB B: %v", err)
	}
	if repA.OutputVertices != 8 || repA.OutputTriangles != 4 || repB.OutputTriangles != 4 {
		t.Fatalf("unexpected reports: A=%+v B=%+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("DoubleSidedMeshGLB output is not deterministic")
	}

	// Reload geometry output and verify round-trip.
	scGeom, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "outA.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("reload outA.glb: %v", err)
	}
	partG := scGeom.Built.Drawables[0].Parts[0]
	if len(partG.Mesh.Positions) != 8 || len(partG.Mesh.Indices) != 12 {
		t.Fatalf("reloaded geometry counts: pos=%d idx=%d", len(partG.Mesh.Positions), len(partG.Mesh.Indices))
	}
	if partG.Material.DoubleSided {
		t.Fatalf("reloaded geometry mode should have DoubleSided=false")
	}

	// Material mode round-trip.
	outMat := filepath.Join(dir, "outMat.glb")
	repMat, err := DoubleSidedMeshGLB(inPath, outMat, MeshDoubleOptions{Mode: "material"})
	if err != nil {
		t.Fatalf("DoubleSidedMeshGLB material: %v", err)
	}
	if repMat.OutputTriangles != 2 || repMat.ModifiedSubmeshes != 1 {
		t.Fatalf("unexpected material report: %+v", repMat)
	}
	scMat, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "outMat.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("reload outMat.glb: %v", err)
	}
	if !scMat.Built.Drawables[0].Parts[0].Material.DoubleSided {
		t.Fatalf("reloaded material mode lost DoubleSided=true")
	}
}

func TestMeshDoubleInvalidOptions(t *testing.T) {
	built := mdblMakeBuilt(mdblVerticalQuadPart("leaf", false))

	if _, err := DoubleSidedMeshBuilt(nil, DefaultMeshDoubleOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	if _, err := DoubleSidedMeshBuilt(built, MeshDoubleOptions{Mode: "bogus"}); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
	if _, err := DoubleSidedMeshBuilt(built, MeshDoubleOptions{Mode: "geometry", Offset: -0.01}); err == nil {
		t.Fatalf("expected error for negative offset")
	}
	if _, err := DoubleSidedMeshBuilt(built, MeshDoubleOptions{Mode: "geometry", Offset: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN offset")
	}
	if _, err := DoubleSidedMeshBuilt(built, MeshDoubleOptions{Mode: "geometry", Offset: math.Inf(1)}); err == nil {
		t.Fatalf("expected error for Inf offset")
	}
	if _, err := DoubleSidedMeshGLB("", "out.glb", DefaultMeshDoubleOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := DoubleSidedMeshGLB("in.glb", "", DefaultMeshDoubleOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
