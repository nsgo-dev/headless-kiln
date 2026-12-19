package authormorph

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func bshapeTestMakeCube(half float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{X: 0, Y: 0, Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{X: 0, Y: 0, Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1, Y: 0, Z: 0}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1, Y: 0, Z: 0}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 0, Y: 1, Z: 0}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 0, Y: -1, Z: 0}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var colors []math3d.Vec4
	var idx []uint32

	for fi, f := range faces {
		base := uint32(len(pos))
		for vi := range 4 {
			pos = append(pos, f.verts[vi])
			nrm = append(nrm, f.n)
			uvs = append(uvs, uvQuad[vi])
			colors = append(colors, math3d.Vec4{X: float32(fi+1) / 6.0, Y: 0.5, Z: 0.25, W: 1.0})
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions:    pos,
		Normals:      nrm,
		UVs:          uvs,
		LinearColors: colors,
		Indices:      idx,
	}
}

func bshapeTestWrapMesh(name string, m render3d.Mesh) *scenemodel.Built {
	node := scene3d.NewNode(name)
	node.LocalBounds = m.Bounds()
	d := &scenemodel.Drawable{
		Node:   node,
		Object: name,
		Parts: []scenemodel.Part{{
			Mesh:         m,
			VertexColors: slices.Clone(m.LinearColors),
		}},
	}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
	}
}

func bshapeTestDeformBulge(base render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{
		Positions:    slices.Clone(base.Positions),
		Normals:      slices.Clone(base.Normals),
		UVs:          slices.Clone(base.UVs),
		LinearColors: slices.Clone(base.LinearColors),
		Indices:      slices.Clone(base.Indices),
	}
	for i, p := range out.Positions {
		// Expand outward radially by 0.25 along normalized position and tilt normals slightly toward radial.
		dir := p.Norm()
		out.Positions[i] = p.Add(dir.Scale(0.25))
		out.Normals[i] = out.Normals[i].Add(dir.Scale(0.2)).Norm()
	}
	return out
}

func bshapeTestDeformSquash(base render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{
		Positions:    slices.Clone(base.Positions),
		Normals:      slices.Clone(base.Normals),
		UVs:          slices.Clone(base.UVs),
		LinearColors: slices.Clone(base.LinearColors),
		Indices:      slices.Clone(base.Indices),
	}
	for i, p := range out.Positions {
		out.Positions[i] = math3d.Vec3{X: p.X * 1.2, Y: p.Y * 0.6, Z: p.Z * 1.2}
		n := out.Normals[i]
		out.Normals[i] = math3d.Vec3{X: n.X / 1.2, Y: n.Y / 0.6, Z: n.Z / 1.2}.Norm()
	}
	return out
}

func TestBlendShapePackListBakeAndDeterminism(t *testing.T) {
	baseMesh := bshapeTestMakeCube(0.5)
	bulgeMesh := bshapeTestDeformBulge(baseMesh)
	squashMesh := bshapeTestDeformSquash(baseMesh)

	base := bshapeTestWrapMesh("cube", baseMesh)
	bulge := bshapeTestWrapMesh("cube_bulge", bulgeMesh)
	squash := bshapeTestWrapMesh("cube_squash", squashMesh)

	rep, err := PackBlendShapes(base, []BlendShapeInput{
		{Name: "bulge", Built: bulge},
		{Name: "squash", Built: squash},
	}, BlendShapePackOptions{})
	if err != nil {
		t.Fatalf("PackBlendShapes: %v", err)
	}
	if rep.Mode != BlendShapeModePack || rep.Meshes != 1 || rep.TargetsTotal != 2 || rep.TargetsAdded != 2 {
		t.Fatalf("unexpected pack report: %+v", rep)
	}
	if len(rep.Targets) != 2 || rep.Targets[0].Name != "bulge" || rep.Targets[1].Name != "squash" {
		t.Fatalf("unexpected targets in pack report: %+v", rep.Targets)
	}
	if math.Abs(rep.Targets[0].MaxDelta-0.25) > 1e-4 {
		t.Fatalf("bulge MaxDelta = %v, want ~0.25", rep.Targets[0].MaxDelta)
	}
	if rep.Targets[0].ActiveVertices != len(baseMesh.Positions) {
		t.Fatalf("bulge ActiveVertices = %d, want %d", rep.Targets[0].ActiveVertices, len(baseMesh.Positions))
	}

	// Export GLB twice and verify byte determinism.
	glb1, _, err := sceneexportglb.ExportGLB(base, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(base, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("ExportGLB output is not byte-deterministic")
	}

	// Round-trip through gltf.Load and verify targetNames, weights, POSITION deltas, NORMAL deltas, UVs, and COLOR_0.
	doc, err := gltf.Load(glb1, nil)
	if err != nil {
		t.Fatalf("gltf.Load packed GLB: %v", err)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("expected 1 glTF mesh, got %d", len(doc.Meshes))
	}
	mesh := doc.Meshes[0]
	wantNames := []string{"bulge", "squash"}
	if got := mesh.TargetNames(); !slices.Equal(got, wantNames) {
		t.Fatalf("mesh.TargetNames() = %v, want %v", got, wantNames)
	}
	if len(mesh.Weights) != 2 || mesh.Weights[0] != 0 || mesh.Weights[1] != 0 {
		t.Fatalf("mesh.Weights = %v, want [0 0]", mesh.Weights)
	}
	prim := mesh.Primitives[0]
	if len(prim.Targets) != 2 {
		t.Fatalf("expected 2 morph targets on primitive, got %d", len(prim.Targets))
	}
	if len(prim.TexCoords0) != len(baseMesh.UVs) {
		t.Fatalf("UVs lost on round-trip: got %d, want %d", len(prim.TexCoords0), len(baseMesh.UVs))
	}
	if len(prim.Colors0) != len(baseMesh.LinearColors) {
		t.Fatalf("COLOR_0 lost on round-trip: got %d, want %d", len(prim.Colors0), len(baseMesh.LinearColors))
	}
	for v := range baseMesh.Positions {
		wantPos := bulgeMesh.Positions[v].Sub(baseMesh.Positions[v])
		gotPos := prim.Targets[0].Positions[v]
		if gotPos.Sub(wantPos).Len() > 1e-5 {
			t.Fatalf("target[0] vertex %d pos delta = %v, want %v", v, gotPos, wantPos)
		}
		wantNrm := bulgeMesh.Normals[v].Sub(baseMesh.Normals[v])
		gotNrm := prim.Targets[0].Normals[v]
		if gotNrm.Sub(wantNrm).Len() > 1e-5 {
			t.Fatalf("target[0] vertex %d normal delta = %v, want %v", v, gotNrm, wantNrm)
		}
	}

	// Verify ListBlendShapes on packed scene.
	listRep, err := ListBlendShapes(base)
	if err != nil {
		t.Fatalf("ListBlendShapes: %v", err)
	}
	if listRep.Mode != BlendShapeModeList || listRep.TargetsTotal != 2 || len(listRep.Targets) != 2 {
		t.Fatalf("unexpected list report: %+v", listRep)
	}
	if listRep.Targets[0].Index != 0 || listRep.Targets[0].Name != "bulge" || math.Abs(listRep.Targets[0].MaxDelta-0.25) > 1e-4 {
		t.Fatalf("unexpected list target[0]: %+v", listRep.Targets[0])
	}
	if listRep.Targets[1].Index != 1 || listRep.Targets[1].Name != "squash" {
		t.Fatalf("unexpected list target[1]: %+v", listRep.Targets[1])
	}

	// Verify BakeBlendShapes("bulge=0.5") shifts base vertices by exact 0.5 * delta and strips targets.
	bakeRep, err := BakeBlendShapes(base, []BlendShapeWeight{{Name: "bulge", Weight: 0.5}}, BlendShapeBakeOptions{})
	if err != nil {
		t.Fatalf("BakeBlendShapes: %v", err)
	}
	if bakeRep.Mode != BlendShapeModeBake || bakeRep.TargetsTotal != 0 || len(bakeRep.Targets) != 1 {
		t.Fatalf("unexpected bake report: %+v", bakeRep)
	}
	if math.Abs(bakeRep.Targets[0].MaxDelta-0.125) > 1e-4 {
		t.Fatalf("baked bulge MaxDelta = %v, want ~0.125", bakeRep.Targets[0].MaxDelta)
	}
	if got := base.Drawables[0].MorphTargetNames(); len(got) != 0 {
		t.Fatalf("expected targets stripped after bake, got %v", got)
	}

	bakedPos := base.Drawables[0].Parts[0].Mesh.Positions
	bakedNrm := base.Drawables[0].Parts[0].Mesh.Normals
	for v := range baseMesh.Positions {
		delta := bulgeMesh.Positions[v].Sub(baseMesh.Positions[v]).Scale(0.5)
		wantP := baseMesh.Positions[v].Add(delta)
		if bakedPos[v].Sub(wantP).Len() > 1e-5 {
			t.Fatalf("baked vertex %d pos = %v, want %v", v, bakedPos[v], wantP)
		}
		nDelta := bulgeMesh.Normals[v].Sub(baseMesh.Normals[v]).Scale(0.5)
		wantN := baseMesh.Normals[v].Add(nDelta).Norm()
		if bakedNrm[v].Sub(wantN).Len() > 1e-5 {
			t.Fatalf("baked vertex %d normal = %v, want %v", v, bakedNrm[v], wantN)
		}
	}

	// Verify baked GLB round-trips with 0 morph targets.
	bakedGLB, _, err := sceneexportglb.ExportGLB(base, nil)
	if err != nil {
		t.Fatalf("ExportGLB baked: %v", err)
	}
	bakedDoc, err := gltf.Load(bakedGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB: %v", err)
	}
	if len(bakedDoc.Meshes[0].Primitives[0].Targets) != 0 {
		t.Fatalf("expected 0 morph targets in baked GLB, got %d", len(bakedDoc.Meshes[0].Primitives[0].Targets))
	}
}

func TestBlendShapePackOptionsAndKeepExisting(t *testing.T) {
	baseMesh := bshapeTestMakeCube(0.5)
	bulgeMesh := bshapeTestDeformBulge(baseMesh)
	squashMesh := bshapeTestDeformSquash(baseMesh)

	base := bshapeTestWrapMesh("cube", baseMesh)
	bulge := bshapeTestWrapMesh("cube_bulge", bulgeMesh)
	squash := bshapeTestWrapMesh("cube_squash", squashMesh)

	// Pack first with scale=0.5 and IncludeNormals=false.
	rep1, err := PackBlendShapes(base, []BlendShapeInput{{Name: "bulge", Built: bulge}}, BlendShapePackOptions{
		IncludeNormals:    false,
		IncludeNormalsSet: true,
		Scale:             0.5,
		ScaleSet:          true,
	})
	if err != nil {
		t.Fatalf("PackBlendShapes 1: %v", err)
	}
	if math.Abs(rep1.Targets[0].MaxDelta-0.125) > 1e-4 {
		t.Fatalf("scaled MaxDelta = %v, want ~0.125", rep1.Targets[0].MaxDelta)
	}
	ts := base.Drawables[0].MorphTargets(0)
	if len(ts) != 1 || ts[0].Normals != nil {
		t.Fatalf("expected nil normals when IncludeNormals=false, got %v", ts[0].Normals != nil)
	}

	// Append second target with KeepExisting=true (default).
	rep2, err := PackBlendShapes(base, []BlendShapeInput{{Name: "squash", Built: squash}}, BlendShapePackOptions{})
	if err != nil {
		t.Fatalf("PackBlendShapes 2: %v", err)
	}
	if rep2.TargetsTotal != 2 || rep2.TargetsAdded != 1 {
		t.Fatalf("expected 2 total targets (1 added), got %+v", rep2)
	}
	if got := base.Drawables[0].MorphTargetNames(); !slices.Equal(got, []string{"bulge", "squash"}) {
		t.Fatalf("target names = %v, want [bulge squash]", got)
	}

	// Bake with StripTargets=false keeps targets intact.
	bakeRep, err := BakeBlendShapes(base, []BlendShapeWeight{{Name: "bulge", Weight: 1.0}}, BlendShapeBakeOptions{
		StripTargets:    false,
		StripTargetsSet: true,
	})
	if err != nil {
		t.Fatalf("BakeBlendShapes keep targets: %v", err)
	}
	if bakeRep.TargetsTotal != 2 || len(base.Drawables[0].MorphTargetNames()) != 2 {
		t.Fatalf("expected 2 targets preserved when StripTargets=false, got report=%+v names=%v", bakeRep, base.Drawables[0].MorphTargetNames())
	}

	// Repack with KeepExisting=false replaces existing targets.
	rep3, err := PackBlendShapes(base, []BlendShapeInput{{Name: "only_squash", Built: squash}}, BlendShapePackOptions{
		KeepExisting:    false,
		KeepExistingSet: true,
	})
	if err != nil {
		t.Fatalf("PackBlendShapes replace: %v", err)
	}
	if rep3.TargetsTotal != 1 || !slices.Equal(base.Drawables[0].MorphTargetNames(), []string{"only_squash"}) {
		t.Fatalf("expected 1 target [only_squash], got report=%+v names=%v", rep3, base.Drawables[0].MorphTargetNames())
	}
}

func TestBlendShapeTopologyMismatchErrors(t *testing.T) {
	baseCube := bshapeTestWrapMesh("cube", bshapeTestMakeCube(0.5))

	// Different vertex count.
	smallTri := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Normals:   []math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	_, err := PackBlendShapes(baseCube, []BlendShapeInput{
		{Name: "wrong_verts", Built: bshapeTestWrapMesh("tri", smallTri)},
	}, BlendShapePackOptions{})
	if err == nil || !strings.Contains(err.Error(), "vertex count mismatch") {
		t.Fatalf("expected vertex count mismatch error, got %v", err)
	}

	// Different primitive count.
	twoPrims := bshapeTestWrapMesh("two_prims", bshapeTestMakeCube(0.5))
	twoPrims.Drawables[0].Parts = append(twoPrims.Drawables[0].Parts, scenemodel.Part{Mesh: smallTri})
	_, err = PackBlendShapes(baseCube, []BlendShapeInput{
		{Name: "wrong_prims", Built: twoPrims},
	}, BlendShapePackOptions{})
	if err == nil || !strings.Contains(err.Error(), "primitive count mismatch") {
		t.Fatalf("expected primitive count mismatch error, got %v", err)
	}

	// Different mesh count.
	twoMeshes := bshapeTestWrapMesh("two_meshes", bshapeTestMakeCube(0.5))
	twoMeshes.Drawables = append(twoMeshes.Drawables, bshapeTestWrapMesh("extra", smallTri).Drawables[0])
	_, err = PackBlendShapes(baseCube, []BlendShapeInput{
		{Name: "wrong_meshes", Built: twoMeshes},
	}, BlendShapePackOptions{})
	if err == nil || !strings.Contains(err.Error(), "mesh count mismatch") {
		t.Fatalf("expected mesh count mismatch error, got %v", err)
	}

	// Unknown target on bake.
	_, err = BakeBlendShapes(baseCube, []BlendShapeWeight{{Name: "missing", Weight: 0.5}}, BlendShapeBakeOptions{})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not found error, got %v", err)
	}
}
