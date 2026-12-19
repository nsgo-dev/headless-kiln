package authormeshcolorbake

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
	"github.com/nsgo-dev/nsgo/core"
)

// mnfdTestSplitBoxMesh builds a unit cube [0,1]^3 with 24 split-normal/UV vertices (4 per face, 12 outward CCW triangles).
func mnfdTestSplitBoxMesh(offset math3d.Vec3) render3d.Mesh {
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		// +Z front
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		// -Z back
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		// +X right
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		// -X left
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		// +Y top
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		// -Y bottom
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			v := f.verts[i]
			m.Positions = append(m.Positions, math3d.Vec3{X: v.X + offset.X, Y: v.Y + offset.Y, Z: v.Z + offset.Z})
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvQuad[i])
			m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
			m.Colors = append(m.Colors, core.Color(0xffffffff))
			m.LinearColors = append(m.LinearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func mnfdTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Materials: 1,
		Objects:   make(map[string]*scene3d.Node),
	}
	var meshID uint32 = 1
	for idx, m := range meshes {
		node := scene3d.NewNode("part")
		root.AddChild(node)
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: "part",
			Parts: []scenemodel.Part{{
				MeshID:     meshID,
				MaterialID: 1,
				Mesh:       m,
				Material: scenemodel.Material{
					Name:      "mat",
					BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
					Metallic:  0,
					Roughness: 0.5,
					AlphaMode: render3d.AlphaOpaque,
				},
			}},
		})
		meshID++
		_ = idx
	}
	b.Meshes = int(meshID - 1)
	return b
}

func TestManifoldClosedBox(t *testing.T) {
	b := mnfdTestWrapBuilt(mnfdTestSplitBoxMesh(math3d.Vec3{}))
	rep, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt: %v", err)
	}
	if !rep.Watertight {
		t.Fatalf("expected Watertight=true, got %+v", rep)
	}
	if !rep.Manifold {
		t.Fatalf("expected Manifold=true, got %+v", rep)
	}
	if rep.Vertices != 24 || rep.UniquePositions != 8 {
		t.Fatalf("expected Vertices=24 UniquePositions=8, got %d / %d", rep.Vertices, rep.UniquePositions)
	}
	if rep.Triangles != 12 || rep.Edges != 18 {
		t.Fatalf("expected Triangles=12 Edges=18, got %d / %d", rep.Triangles, rep.Edges)
	}
	if rep.BoundaryEdges != 0 || rep.NonManifoldEdges != 0 || rep.InconsistentEdges != 0 {
		t.Fatalf("expected zero edge defects, got %+v", rep)
	}
	if rep.Shells != 1 {
		t.Fatalf("expected Shells=1, got %d", rep.Shells)
	}
	if rep.EulerChar != 2 {
		t.Fatalf("expected EulerChar=2, got %d", rep.EulerChar)
	}
	if math.Abs(rep.SignedVolume-1.0) > 1e-5 {
		t.Fatalf("expected SignedVolume≈1.0, got %v", rep.SignedVolume)
	}
}

func TestManifoldOpenTopBox(t *testing.T) {
	m := mnfdTestSplitBoxMesh(math3d.Vec3{})
	// Remove the +Y top face (face index 4 -> triangles 8 and 9 -> indices 24..29).
	m.Indices = append(m.Indices[:24], m.Indices[30:]...)

	b := mnfdTestWrapBuilt(m)
	rep, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt: %v", err)
	}
	if rep.Watertight {
		t.Fatalf("expected Watertight=false for open-top box, got %+v", rep)
	}
	if !rep.Manifold {
		t.Fatalf("expected Manifold=true for open manifold with boundary, got %+v", rep)
	}
	if rep.BoundaryEdges != 4 {
		t.Fatalf("expected BoundaryEdges=4, got %d", rep.BoundaryEdges)
	}
	if rep.EulerChar != 1 {
		t.Fatalf("expected EulerChar=1 for open topological disk, got %d", rep.EulerChar)
	}
}

func TestManifoldTJunction(t *testing.T) {
	m := mnfdTestSplitBoxMesh(math3d.Vec3{})
	// Add a 3rd fin triangle attached to edge (0,0,1)-(1,0,1) creating a non-manifold T-junction.
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions,
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 1, Y: 0, Z: 1},
		math3d.Vec3{X: 0.5, Y: 0, Z: 2},
	)
	m.Indices = append(m.Indices, base, base+1, base+2)

	b := mnfdTestWrapBuilt(m)
	rep, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt: %v", err)
	}
	if rep.NonManifoldEdges < 1 {
		t.Fatalf("expected NonManifoldEdges>=1, got %+v", rep)
	}
	if rep.Watertight || rep.Manifold {
		t.Fatalf("expected Watertight=false and Manifold=false, got %+v", rep)
	}
}

func TestManifoldFlippedFace(t *testing.T) {
	m := mnfdTestSplitBoxMesh(math3d.Vec3{})
	// Flip winding of the first triangle on the +Z face.
	m.Indices[1], m.Indices[2] = m.Indices[2], m.Indices[1]

	b := mnfdTestWrapBuilt(m)
	rep, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt: %v", err)
	}
	if rep.InconsistentEdges == 0 {
		t.Fatalf("expected InconsistentEdges>0, got %+v", rep)
	}
	if rep.Manifold {
		t.Fatalf("expected Manifold=false for flipped-face box, got %+v", rep)
	}
}

func TestManifoldDegenerateDuplicateAndNaNRepair(t *testing.T) {
	m := mnfdTestSplitBoxMesh(math3d.Vec3{})
	// Attach skinning and vertex colors to verify preservation across repair.
	n := len(m.Positions)
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, n),
		Weights: make([]math3d.Vec4, n),
	}
	vcols := make([]math3d.Vec4, n)
	for i := range n {
		skin.Joints[i] = [4]uint16{1, 0, 0, 0}
		skin.Weights[i] = math3d.Vec4{X: 1}
		vcols[i] = math3d.Vec4{X: 0.25, Y: 0.5, Z: 0.75, W: 1}
	}

	// Append a NaN vertex + degenerate triangle referencing it.
	nanIdx := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: float32(math.NaN()), Y: 0, Z: 0})
	m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
	m.UVs = append(m.UVs, math3d.Vec2{})
	m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, W: 1})
	m.Colors = append(m.Colors, core.Color(0xffffffff))
	m.LinearColors = append(m.LinearColors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	skin.Joints = append(skin.Joints, [4]uint16{0, 0, 0, 0})
	skin.Weights = append(skin.Weights, math3d.Vec4{X: 1})
	vcols = append(vcols, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})

	// Add: (1) zero-area degenerate triangle, (2) NaN triangle, (3) duplicate of first triangle.
	m.Indices = append(m.Indices,
		0, 0, 1, // repeated index degenerate
		0, 1, nanIdx, // NaN vertex degenerate
		m.Indices[0], m.Indices[1], m.Indices[2], // exact duplicate
	)

	b := mnfdTestWrapBuilt(m)
	b.Drawables[0].Parts[0].Skin = skin
	b.Drawables[0].Parts[0].VertexColors = vcols

	// Audit before repair.
	before, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt before: %v", err)
	}
	if before.DegenerateTriangles != 2 || before.DuplicateTriangles != 1 || before.NaNVertices != 1 {
		t.Fatalf("expected 2 degen, 1 dup, 1 nan; got %+v", before)
	}
	if before.Watertight || before.Manifold {
		t.Fatalf("expected Watertight=false Manifold=false before repair, got %+v", before)
	}

	// Repair in place.
	opts := DefaultManifoldOptions()
	opts.Repair = true
	after, err := AuditManifoldBuilt(b, opts)
	if err != nil {
		t.Fatalf("AuditManifoldBuilt repair: %v", err)
	}
	if after.RemovedTriangles != 3 {
		t.Fatalf("expected RemovedTriangles=3, got %d", after.RemovedTriangles)
	}
	if after.DegenerateTriangles != 0 || after.DuplicateTriangles != 0 || after.NaNVertices != 0 {
		t.Fatalf("expected 0 defects after repair, got %+v", after)
	}
	if !after.Watertight || !after.Manifold || after.Triangles != 12 {
		t.Fatalf("expected clean watertight manifold with 12 tris after repair, got %+v", after)
	}

	p := &b.Drawables[0].Parts[0]
	if len(p.Mesh.Positions) != 24 || len(p.Mesh.UVs) != 24 || len(p.Mesh.Normals) != 24 || len(p.Mesh.Tangents) != 24 {
		t.Fatalf("expected vertex attributes compacted to 24, got pos=%d uv=%d norm=%d tan=%d",
			len(p.Mesh.Positions), len(p.Mesh.UVs), len(p.Mesh.Normals), len(p.Mesh.Tangents))
	}
	if p.Skin == nil || len(p.Skin.Joints) != 24 || len(p.Skin.Weights) != 24 {
		t.Fatalf("expected skin preserved with 24 vertices, got %+v", p.Skin)
	}
	if len(p.VertexColors) != 24 || p.VertexColors[0].X != 0.25 {
		t.Fatalf("expected vertex colors preserved, got len=%d", len(p.VertexColors))
	}
}

func TestManifoldTwoDisconnectedShells(t *testing.T) {
	m1 := mnfdTestSplitBoxMesh(math3d.Vec3{X: 0, Y: 0, Z: 0})
	m2 := mnfdTestSplitBoxMesh(math3d.Vec3{X: 5, Y: 0, Z: 0})
	b := mnfdTestWrapBuilt(m1, m2)

	rep, err := AuditManifoldBuilt(b, DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldBuilt: %v", err)
	}
	if rep.Shells != 2 {
		t.Fatalf("expected Shells=2, got %d", rep.Shells)
	}
	if !rep.Watertight || !rep.Manifold {
		t.Fatalf("expected Watertight=true Manifold=true, got %+v", rep)
	}
	if rep.EulerChar != 4 {
		t.Fatalf("expected EulerChar=4 for 2 closed cubes, got %d", rep.EulerChar)
	}
	if math.Abs(rep.SignedVolume-2.0) > 1e-5 {
		t.Fatalf("expected SignedVolume≈2.0, got %v", rep.SignedVolume)
	}
}

func TestManifoldGLBRoundTripAndDeterminism(t *testing.T) {
	m := mnfdTestSplitBoxMesh(math3d.Vec3{})
	// Add a zero-area degenerate triangle and a duplicate triangle.
	m.Indices = append(m.Indices,
		0, 0, 1,
		m.Indices[0], m.Indices[1], m.Indices[2],
	)
	b := mnfdTestWrapBuilt(m)
	rawIn, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "broken.glb")
	out1 := filepath.Join(dir, "repaired1.glb")
	out2 := filepath.Join(dir, "repaired2.glb")
	if err := os.WriteFile(inPath, rawIn, 0o644); err != nil {
		t.Fatalf("WriteFile input: %v", err)
	}

	// Audit-only check.
	auditRep, err := AuditManifoldGLB(inPath, "", DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("AuditManifoldGLB audit: %v", err)
	}
	if auditRep.DegenerateTriangles != 1 || auditRep.DuplicateTriangles != 1 {
		t.Fatalf("expected 1 degen and 1 dup in input GLB, got %+v", auditRep)
	}

	// Repair run 1 and run 2 for byte determinism.
	repairOpts := DefaultManifoldOptions()
	repairOpts.Repair = true
	rep1, err := AuditManifoldGLB(inPath, out1, repairOpts)
	if err != nil {
		t.Fatalf("AuditManifoldGLB repair 1: %v", err)
	}
	rep2, err := AuditManifoldGLB(inPath, out2, repairOpts)
	if err != nil {
		t.Fatalf("AuditManifoldGLB repair 2: %v", err)
	}
	if rep1.RemovedTriangles != 2 || !rep1.Watertight || !rep1.Manifold {
		t.Fatalf("expected repaired watertight manifold with 2 removed tris, got %+v", rep1)
	}
	if rep1.Triangles != rep2.Triangles || rep1.EulerChar != rep2.EulerChar || rep1.SignedVolume != rep2.SignedVolume {
		t.Fatalf("reports diverged: %+v vs %+v", rep1, rep2)
	}

	bytes1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("ReadFile out1: %v", err)
	}
	bytes2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("ReadFile out2: %v", err)
	}
	if !bytes.Equal(bytes1, bytes2) {
		t.Fatalf("repaired GLB output is not byte-deterministic (%d vs %d bytes)", len(bytes1), len(bytes2))
	}

	// Validate repaired GLB loads cleanly via gltf.Load and re-audits cleanly.
	doc, err := gltf.Load(bytes1, nil)
	if err != nil {
		t.Fatalf("gltf.Load repaired.glb: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected meshes in repaired.glb")
	}

	reAudit, err := AuditManifoldGLB(out1, "", DefaultManifoldOptions())
	if err != nil {
		t.Fatalf("re-audit repaired.glb: %v", err)
	}
	if !reAudit.Watertight || !reAudit.Manifold || reAudit.Triangles != 12 || reAudit.EulerChar != 2 {
		t.Fatalf("expected clean watertight manifold on re-audit, got %+v", reAudit)
	}
}

func TestManifoldOptionValidation(t *testing.T) {
	if _, err := AuditManifoldBuilt(nil, DefaultManifoldOptions()); err == nil {
		t.Fatalf("expected error for nil Built")
	}
	b := mnfdTestWrapBuilt(mnfdTestSplitBoxMesh(math3d.Vec3{}))
	if _, err := AuditManifoldBuilt(b, ManifoldOptions{WeldTol: -1}); err == nil {
		t.Fatalf("expected error for negative WeldTol")
	}
	if _, err := AuditManifoldBuilt(b, ManifoldOptions{MinArea: -1}); err == nil {
		t.Fatalf("expected error for negative MinArea")
	}
	if _, err := AuditManifoldBuilt(b, ManifoldOptions{WeldTol: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN WeldTol")
	}
}
