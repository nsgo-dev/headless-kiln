package authormeshchest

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

func mtanTestQuadMesh(mirroredUV bool) render3d.Mesh {
	// glTF layout: V runs down the image, against +Y.
	uvs := []math3d.Vec2{
		{X: 0, Y: 1},
		{X: 1, Y: 1},
		{X: 1, Y: 0},
		{X: 0, Y: 0},
	}
	if mirroredUV {
		uvs = []math3d.Vec2{
			{X: 1, Y: 1},
			{X: 0, Y: 1},
			{X: 0, Y: 0},
			{X: 1, Y: 0},
		}
	}
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1},
			{Z: 1},
			{Z: 1},
			{Z: 1},
		},
		UVs:     uvs,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func mtanTestBuiltWithParts(parts []scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts:  parts,
			},
		},
		Meshes:    1,
		Materials: len(parts),
	}
}

func mtanAssertVec4Near(t *testing.T, label string, got, want math3d.Vec4, tol float64) {
	t.Helper()
	if math.Abs(float64(got.X-want.X)) > tol ||
		math.Abs(float64(got.Y-want.Y)) > tol ||
		math.Abs(float64(got.Z-want.Z)) > tol ||
		math.Abs(float64(got.W-want.W)) > tol {
		t.Fatalf("%s = %+v, want %+v (tol=%g)", label, got, want, tol)
	}
}

func TestMeshTangentsQuadAndMirroredUV(t *testing.T) {
	parts := []scenemodel.Part{
		{
			Mesh:       mtanTestQuadMesh(false),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "pos"},
		},
		{
			Mesh:       mtanTestQuadMesh(true),
			MeshID:     0,
			MaterialID: 1,
			Material:   scenemodel.Material{Name: "neg"},
		},
	}
	built := mtanTestBuiltWithParts(parts)

	rep, err := ComputeMeshTangentsBuilt(built, DefaultMeshTangentsOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentsBuilt: %v", err)
	}
	if rep.Primitives != 2 || rep.PrimitivesUpdated != 2 || rep.Vertices != 8 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.PosHanded != 4 || rep.NegHanded != 4 || rep.FallbackVertices != 0 {
		t.Fatalf("unexpected handedness/fallback: %+v", rep)
	}
	if rep.MaxOrthoError > 1e-6 {
		t.Fatalf("MaxOrthoError = %g, want <= 1e-6", rep.MaxOrthoError)
	}

	posMesh := &built.Drawables[0].Parts[0].Mesh
	for i, tg := range posMesh.Tangents {
		mtanAssertVec4Near(t, "pos tangent", tg, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, 1e-6)
		if i > 0 && tg != posMesh.Tangents[0] {
			t.Fatalf("inconsistent tangent at %d: %+v", i, tg)
		}
	}

	negMesh := &built.Drawables[0].Parts[1].Mesh
	for _, tg := range negMesh.Tangents {
		mtanAssertVec4Near(t, "neg tangent", tg, math3d.Vec4{X: -1, Y: 0, Z: 0, W: -1}, 1e-6)
	}
}

func TestMeshTangentsFlipHandedness(t *testing.T) {
	built := mtanTestBuiltWithParts([]scenemodel.Part{
		{Mesh: mtanTestQuadMesh(false), Material: scenemodel.Material{Name: "quad"}},
	})
	opts := DefaultMeshTangentsOptions()
	opts.FlipHandedness = true

	rep, err := ComputeMeshTangentsBuilt(built, opts)
	if err != nil {
		t.Fatalf("ComputeMeshTangentsBuilt: %v", err)
	}
	if rep.PosHanded != 0 || rep.NegHanded != 4 {
		t.Fatalf("expected all neg-handed, got pos=%d neg=%d", rep.PosHanded, rep.NegHanded)
	}
	for _, tg := range built.Drawables[0].Parts[0].Mesh.Tangents {
		mtanAssertVec4Near(t, "flipped tangent", tg, math3d.Vec4{X: 1, Y: 0, Z: 0, W: -1}, 1e-6)
	}
}

func TestMeshTangentsAngleWeightVsAreaWeight(t *testing.T) {
	// Two triangles sharing vertex 0 on the XY plane:
	// Tri 0: small right triangle (corner angle 45 deg, small area 0.5) with tangent along +X.
	// Tri 1: long skinny triangle (small corner angle, much larger area) with tangent rotated 90 deg (+Y).
	makeMesh := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 1, Y: 1, Z: 0},
				{X: 10, Y: 1, Z: 0},
				{X: 10, Y: 2, Z: 0},
			},
			Normals: []math3d.Vec3{
				{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 1, Y: 1},
				// Rotated UVs for tri (0, 3, 4) so dP/du points roughly along +Y.
				{X: 0, Y: 10},
				{X: 1, Y: 10},
			},
			Indices: []uint32{0, 1, 2, 0, 3, 4},
		}
	}

	bAngle := mtanTestBuiltWithParts([]scenemodel.Part{{Mesh: makeMesh(), Material: scenemodel.Material{Name: "a"}}})
	optsAngle := DefaultMeshTangentsOptions()
	optsAngle.AngleWeight = true
	if _, err := ComputeMeshTangentsBuilt(bAngle, optsAngle); err != nil {
		t.Fatalf("angle-weighted: %v", err)
	}

	bArea := mtanTestBuiltWithParts([]scenemodel.Part{{Mesh: makeMesh(), Material: scenemodel.Material{Name: "b"}}})
	optsArea := DefaultMeshTangentsOptions()
	optsArea.AngleWeight = false
	if _, err := ComputeMeshTangentsBuilt(bArea, optsArea); err != nil {
		t.Fatalf("area-weighted: %v", err)
	}

	tAngle := bAngle.Drawables[0].Parts[0].Mesh.Tangents[0]
	tArea := bArea.Drawables[0].Parts[0].Mesh.Tangents[0]
	// Angle-weighted favors tri 0 (+X, larger corner angle at v0) more than area-weighted (tri 1 has 10x area).
	if tAngle.X <= tArea.X {
		t.Fatalf("expected angle-weighted T.X (%g) > area-weighted T.X (%g)", tAngle.X, tArea.X)
	}
}

func TestMeshTangentsFallbackMissingAndDegenerateUVs(t *testing.T) {
	noUV := mtanTestQuadMesh(false)
	noUV.UVs = nil

	degenUV := mtanTestQuadMesh(false)
	for i := range degenUV.UVs {
		degenUV.UVs[i] = math3d.Vec2{X: 0.5, Y: 0.5}
	}

	built := mtanTestBuiltWithParts([]scenemodel.Part{
		{Mesh: noUV, Material: scenemodel.Material{Name: "nouv"}},
		{Mesh: degenUV, Material: scenemodel.Material{Name: "degen"}},
	})

	rep, err := ComputeMeshTangentsBuilt(built, DefaultMeshTangentsOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentsBuilt: %v", err)
	}
	if rep.FallbackVertices != 8 || rep.Vertices != 8 || rep.MaxOrthoError > 1e-6 {
		t.Fatalf("unexpected fallback report: %+v", rep)
	}
	for pi := range 2 {
		m := &built.Drawables[0].Parts[pi].Mesh
		if len(m.Tangents) != 4 {
			t.Fatalf("part %d tangents len = %d, want 4", pi, len(m.Tangents))
		}
		for i, tg := range m.Tangents {
			l := math.Sqrt(float64(tg.X*tg.X + tg.Y*tg.Y + tg.Z*tg.Z))
			if math.Abs(l-1) > 1e-5 {
				t.Fatalf("part %d vert %d tangent len = %g, want 1", pi, i, l)
			}
			if tg.W != 1 && tg.W != -1 {
				t.Fatalf("part %d vert %d tangent w = %g, want +/-1", pi, i, tg.W)
			}
		}
	}
}

func TestMeshTangentsOverwriteFalseAndRecomputeNormals(t *testing.T) {
	pExisting := mtanTestQuadMesh(false)
	sentinel := math3d.Vec4{X: 0, Y: 1, Z: 0, W: -1}
	pExisting.Tangents = []math3d.Vec4{sentinel, sentinel, sentinel, sentinel}

	pMissing := mtanTestQuadMesh(false)
	pMissing.Normals = nil // missing normals should be computed automatically

	built := mtanTestBuiltWithParts([]scenemodel.Part{
		{Mesh: pExisting, Material: scenemodel.Material{Name: "existing"}},
		{Mesh: pMissing, Material: scenemodel.Material{Name: "missing"}},
	})

	opts := DefaultMeshTangentsOptions()
	opts.Overwrite = false
	rep, err := ComputeMeshTangentsBuilt(built, opts)
	if err != nil {
		t.Fatalf("ComputeMeshTangentsBuilt: %v", err)
	}
	if rep.Primitives != 2 || rep.PrimitivesUpdated != 1 {
		t.Fatalf("expected 1/2 primitives updated, got %+v", rep)
	}
	for _, tg := range built.Drawables[0].Parts[0].Mesh.Tangents {
		if tg != sentinel {
			t.Fatalf("existing tangent overwritten: got %+v want %+v", tg, sentinel)
		}
	}
	for _, tg := range built.Drawables[0].Parts[1].Mesh.Tangents {
		mtanAssertVec4Near(t, "computed tangent", tg, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}, 1e-6)
	}
	if len(built.Drawables[0].Parts[1].Mesh.Normals) != 4 {
		t.Fatalf("expected missing normals to be generated")
	}

	// Now test RecomputeNormals=true on a mesh with bogus normals.
	pBadNorm := mtanTestQuadMesh(false)
	for i := range pBadNorm.Normals {
		pBadNorm.Normals[i] = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	built2 := mtanTestBuiltWithParts([]scenemodel.Part{{Mesh: pBadNorm, Material: scenemodel.Material{Name: "badnorm"}}})
	opts2 := DefaultMeshTangentsOptions()
	opts2.RecomputeNormals = true
	if _, err := ComputeMeshTangentsBuilt(built2, opts2); err != nil {
		t.Fatalf("recompute normals: %v", err)
	}
	for _, n := range built2.Drawables[0].Parts[0].Mesh.Normals {
		if math.Abs(float64(n.Z-1)) > 1e-6 {
			t.Fatalf("expected recomputed normal (0,0,1), got %+v", n)
		}
	}
}

func TestMeshTangentsPreservesAttributesAndGLBRoundTrip(t *testing.T) {
	m := mtanTestQuadMesh(false)
	n := len(m.Positions)
	vcols := make([]math3d.Vec4, n)
	joints := make([][4]uint16, n)
	weights := make([]math3d.Vec4, n)
	for i := range n {
		vcols[i] = math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.6, W: 1}
		joints[i] = [4]uint16{0, 1, 0, 0}
		weights[i] = math3d.Vec4{X: 0.75, Y: 0.25, Z: 0, W: 0}
	}
	m.LinearColors = append([]math3d.Vec4(nil), vcols...)

	part := scenemodel.Part{
		Mesh:         m,
		VertexColors: vcols,
		LODs:         []scenemodel.PartLOD{{Mesh: mtanTestQuadMesh(true)}},
		MeshID:       0,
		MaterialID:   0,
		Material: scenemodel.Material{
			Name:      "pbr",
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.7, Z: 0.6, W: 1},
			Metallic:  0.5,
			Roughness: 0.4,
		},
		Skin: &scenemodel.PartSkin{Joints: joints, Weights: weights},
	}
	built := mtanTestBuiltWithParts([]scenemodel.Part{part})

	if _, err := ComputeMeshTangentsBuilt(built, DefaultMeshTangentsOptions()); err != nil {
		t.Fatalf("ComputeMeshTangentsBuilt: %v", err)
	}

	gotPart := &built.Drawables[0].Parts[0]
	if len(gotPart.Mesh.Positions) != n || len(gotPart.Mesh.UVs) != n || len(gotPart.Mesh.Indices) != 6 {
		t.Fatalf("geometry altered")
	}
	if len(gotPart.VertexColors) != n || gotPart.VertexColors[0] != vcols[0] {
		t.Fatalf("vertex colors altered")
	}
	if gotPart.Skin == nil || len(gotPart.Skin.Joints) != n || gotPart.Skin.Weights[0] != weights[0] {
		t.Fatalf("skinning altered")
	}
	if len(gotPart.LODs) != 1 || len(gotPart.LODs[0].Mesh.Tangents) != n {
		t.Fatalf("LOD tangents not computed")
	}

	// GLB round-trip + determinism check (without skin so ExportGLB writes a clean standalone mesh).
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "out_a.glb")
	outB := filepath.Join(dir, "out_b.glb")

	plainBuilt := mtanTestBuiltWithParts([]scenemodel.Part{
		{
			Mesh:       mtanTestQuadMesh(false),
			MeshID:     0,
			MaterialID: 0,
			Material:   scenemodel.Material{Name: "pbr", Roughness: 0.5},
		},
	})
	inBytes, _, err := sceneexportglb.ExportGLB(plainBuilt, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, inBytes, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	repA, err := ComputeMeshTangentsGLB(inPath, outA, DefaultMeshTangentsOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentsGLB A: %v", err)
	}
	repB, err := ComputeMeshTangentsGLB(inPath, outB, DefaultMeshTangentsOptions())
	if err != nil {
		t.Fatalf("ComputeMeshTangentsGLB B: %v", err)
	}
	if repA.Output != outA || repB.Output != outB || repA.PrimitivesUpdated != 1 || repA.PosHanded != 4 {
		t.Fatalf("unexpected GLB reports: A=%+v B=%+v", repA, repB)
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
		t.Fatalf("ComputeMeshTangentsGLB is not deterministic across runs")
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("output glb missing meshes")
	}
	if len(doc.Meshes[0].Primitives[0].Tangents) != 4 {
		t.Fatalf("output glb TANGENT count = %d, want 4", len(doc.Meshes[0].Primitives[0].Tangents))
	}
}

func TestMeshTangentsErrors(t *testing.T) {
	if _, err := ComputeMeshTangentsBuilt(nil, DefaultMeshTangentsOptions()); err == nil {
		t.Fatalf("expected error on nil built scene")
	}
	if _, err := ComputeMeshTangentsGLB("", "/tmp/out.glb", DefaultMeshTangentsOptions()); err == nil {
		t.Fatalf("expected error on empty input path")
	}
	if _, err := ComputeMeshTangentsGLB("/tmp/in.glb", "", DefaultMeshTangentsOptions()); err == nil {
		t.Fatalf("expected error on empty output path")
	}
	if _, err := ComputeMeshTangentsGLB("/nonexistent/path/mesh.glb", filepath.Join(t.TempDir(), "out.glb"), DefaultMeshTangentsOptions()); err == nil {
		t.Fatalf("expected error on missing input file")
	}
}
