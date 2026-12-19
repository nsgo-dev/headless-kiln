package authorbuild

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mexpModMakeBoxMesh builds a 24-vertex, 12-triangle box centered at (cx, cy, cz)
// with half-extents (hx, hy, hz), full outward normals, UVs, tangents, and vertex colors.
func mexpModMakeBoxMesh(cx, cy, cz, hx, hy, hz float32) (render3d.Mesh, []math3d.Vec4) {
	type faceDef struct {
		n math3d.Vec3
		t math3d.Vec4
		v [4]math3d.Vec3
	}
	faces := []faceDef{
		// +X
		{
			n: math3d.Vec3{X: 1}, t: math3d.Vec4{Z: -1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx + hx, Y: cy - hy, Z: cz + hz},
				{X: cx + hx, Y: cy - hy, Z: cz - hz},
				{X: cx + hx, Y: cy + hy, Z: cz - hz},
				{X: cx + hx, Y: cy + hy, Z: cz + hz},
			},
		},
		// -X
		{
			n: math3d.Vec3{X: -1}, t: math3d.Vec4{Z: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx - hx, Y: cy - hy, Z: cz - hz},
				{X: cx - hx, Y: cy - hy, Z: cz + hz},
				{X: cx - hx, Y: cy + hy, Z: cz + hz},
				{X: cx - hx, Y: cy + hy, Z: cz - hz},
			},
		},
		// +Y
		{
			n: math3d.Vec3{Y: 1}, t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx - hx, Y: cy + hy, Z: cz + hz},
				{X: cx + hx, Y: cy + hy, Z: cz + hz},
				{X: cx + hx, Y: cy + hy, Z: cz - hz},
				{X: cx - hx, Y: cy + hy, Z: cz - hz},
			},
		},
		// -Y
		{
			n: math3d.Vec3{Y: -1}, t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx - hx, Y: cy - hy, Z: cz - hz},
				{X: cx + hx, Y: cy - hy, Z: cz - hz},
				{X: cx + hx, Y: cy - hy, Z: cz + hz},
				{X: cx - hx, Y: cy - hy, Z: cz + hz},
			},
		},
		// +Z
		{
			n: math3d.Vec3{Z: 1}, t: math3d.Vec4{X: 1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx - hx, Y: cy - hy, Z: cz + hz},
				{X: cx + hx, Y: cy - hy, Z: cz + hz},
				{X: cx + hx, Y: cy + hy, Z: cz + hz},
				{X: cx - hx, Y: cy + hy, Z: cz + hz},
			},
		},
		// -Z
		{
			n: math3d.Vec3{Z: -1}, t: math3d.Vec4{X: -1, W: 1},
			v: [4]math3d.Vec3{
				{X: cx + hx, Y: cy - hy, Z: cz - hz},
				{X: cx - hx, Y: cy - hy, Z: cz - hz},
				{X: cx - hx, Y: cy + hy, Z: cz - hz},
				{X: cx + hx, Y: cy + hy, Z: cz - hz},
			},
		},
	}

	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	m := render3d.Mesh{}
	vc := make([]math3d.Vec4, 0, 24)
	for fi, f := range faces {
		base := uint32(len(m.Positions))
		for k := range 4 {
			m.Positions = append(m.Positions, f.v[k])
			m.Normals = append(m.Normals, f.n)
			m.Tangents = append(m.Tangents, f.t)
			m.UVs = append(m.UVs, uvs[k])
			vc = append(vc, math3d.Vec4{X: float32(fi+1) / 6.0, Y: 0.5, Z: 0.25, W: 1})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m, vc
}

func mexpModCombineMeshes(meshes ...render3d.Mesh) render3d.Mesh {
	out := render3d.Mesh{}
	for _, m := range meshes {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, m.Positions...)
		out.Normals = append(out.Normals, m.Normals...)
		out.Tangents = append(out.Tangents, m.Tangents...)
		out.UVs = append(out.UVs, m.UVs...)
		for _, idx := range m.Indices {
			out.Indices = append(out.Indices, base+idx)
		}
	}
	return out
}

func mexpModBuildScene(parts ...scenemodel.Part) *scenemodel.Built {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("assembly")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"assembly": node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "assembly",
				Node:   node,
				Parts:  parts,
			},
		},
	}
}

func mexpModPartXBounds(m *render3d.Mesh, start, count int) (float64, float64) {
	minX := math.Inf(1)
	maxX := math.Inf(-1)
	for i := start; i < start+count; i++ {
		x := float64(m.Positions[i].X)
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
	}
	return minX, maxX
}

func TestMeshExplodeLooseRadialTwoCubes(t *testing.T) {
	left, _ := mexpModMakeBoxMesh(-1, 0, 0, 0.25, 0.25, 0.25)
	right, _ := mexpModMakeBoxMesh(1, 0, 0, 0.25, 0.25, 0.25)
	combined := mexpModCombineMeshes(left, right)
	origNormals := append([]math3d.Vec3(nil), combined.Normals...)
	origUVs := append([]math3d.Vec2(nil), combined.UVs...)
	origTangents := append([]math3d.Vec4(nil), combined.Tangents...)

	b := mexpModBuildScene(scenemodel.Part{
		Mesh:     combined,
		Material: scenemodel.Material{Name: "steel"},
	})

	opts := DefaultMeshExplodeOptions()
	opts.Group = "loose"
	opts.Mode = "radial"
	opts.Distance = 1.0

	rep, err := MeshExplodeBuilt(b, opts)
	if err != nil {
		t.Fatalf("MeshExplodeBuilt: %v", err)
	}
	if rep.PartCount != 2 || rep.MovedParts != 2 {
		t.Fatalf("expected 2 parts / 2 moved, got %d / %d", rep.PartCount, rep.MovedParts)
	}
	if rep.Triangles != 24 {
		t.Fatalf("expected 24 triangles, got %d", rep.Triangles)
	}
	if len(rep.Parts) != 2 {
		t.Fatalf("expected 2 part reports, got %d", len(rep.Parts))
	}

	// Left cube center should shift from -1 to -2; right cube from +1 to +2.
	m := &b.Drawables[0].Parts[0].Mesh
	lMin, lMax := mexpModPartXBounds(m, 0, 24)
	rMin, rMax := mexpModPartXBounds(m, 24, 24)
	lCenter := (lMin + lMax) * 0.5
	rCenter := (rMin + rMax) * 0.5
	if math.Abs(lCenter-(-2.0)) > 1e-5 {
		t.Fatalf("left cube center = %.6f, want -2.0", lCenter)
	}
	if math.Abs(rCenter-2.0) > 1e-5 {
		t.Fatalf("right cube center = %.6f, want +2.0", rCenter)
	}

	// Bounding box X-size grows by exact +2.0.
	growthX := rep.BoundsAfterSize[0] - rep.BoundsBeforeSize[0]
	if math.Abs(growthX-2.0) > 1e-5 {
		t.Fatalf("X-size growth = %.6f (before %.6f -> after %.6f), want +2.0",
			growthX, rep.BoundsBeforeSize[0], rep.BoundsAfterSize[0])
	}

	// Normals, UVs, tangents, and material preserved intact.
	for i := range origNormals {
		if m.Normals[i] != origNormals[i] {
			t.Fatalf("normal[%d] changed", i)
		}
		if m.UVs[i] != origUVs[i] {
			t.Fatalf("uv[%d] changed", i)
		}
		if m.Tangents[i] != origTangents[i] {
			t.Fatalf("tangent[%d] changed", i)
		}
	}
	if b.Drawables[0].Parts[0].Material.Name != "steel" {
		t.Fatalf("material name changed: %q", b.Drawables[0].Parts[0].Material.Name)
	}
}

func TestMeshExplodeKeepCenterThreeCubes(t *testing.T) {
	cLeft, _ := mexpModMakeBoxMesh(-1, 0, 0, 0.2, 0.2, 0.2)
	cMid, _ := mexpModMakeBoxMesh(0, 0, 0, 0.2, 0.2, 0.2)
	cRight, _ := mexpModMakeBoxMesh(1, 0, 0, 0.2, 0.2, 0.2)
	combined := mexpModCombineMeshes(cLeft, cMid, cRight)

	b := mexpModBuildScene(scenemodel.Part{Mesh: combined})
	opts := DefaultMeshExplodeOptions()
	opts.Group = "loose"
	opts.Mode = "radial"
	opts.Distance = 0.75
	opts.KeepCenter = true

	rep, err := MeshExplodeBuilt(b, opts)
	if err != nil {
		t.Fatalf("MeshExplodeBuilt: %v", err)
	}
	if rep.PartCount != 3 || rep.MovedParts != 2 {
		t.Fatalf("expected 3 parts / 2 moved, got %d / %d", rep.PartCount, rep.MovedParts)
	}

	// Parts are sorted by center X: 0=left, 1=center, 2=right.
	if rep.Parts[1].Offset != [3]float64{0, 0, 0} {
		t.Fatalf("center part offset = %v, want [0, 0, 0]", rep.Parts[1].Offset)
	}
	if math.Abs(rep.Parts[0].Offset[0]-(-0.75)) > 1e-6 {
		t.Fatalf("left part offset = %v, want [-0.75, 0, 0]", rep.Parts[0].Offset)
	}
	if math.Abs(rep.Parts[2].Offset[0]-0.75) > 1e-6 {
		t.Fatalf("right part offset = %v, want [+0.75, 0, 0]", rep.Parts[2].Offset)
	}

	// Verify center cube vertices stayed at x=0.
	m := &b.Drawables[0].Parts[0].Mesh
	mMin, mMax := mexpModPartXBounds(m, 24, 24)
	if math.Abs((mMin+mMax)*0.5) > 1e-5 {
		t.Fatalf("center cube moved to %.6f", (mMin+mMax)*0.5)
	}
}

func TestMeshExplodeFaceMode(t *testing.T) {
	cube, vc := mexpModMakeBoxMesh(0, 0, 0, 0.5, 0.5, 0.5)
	b := mexpModBuildScene(scenemodel.Part{
		Mesh:         cube,
		VertexColors: vc,
		Material:     scenemodel.Material{Name: "ceramic"},
	})

	opts := DefaultMeshExplodeOptions()
	opts.Group = "face"
	opts.Mode = "radial"
	opts.Distance = 0.2

	rep, err := MeshExplodeBuilt(b, opts)
	if err != nil {
		t.Fatalf("MeshExplodeBuilt face: %v", err)
	}
	if rep.PartCount != 12 || rep.MovedParts != 12 || rep.Triangles != 12 {
		t.Fatalf("unexpected face report counts: %+v", rep)
	}
	if len(rep.Parts) != 0 {
		t.Fatalf("face mode should omit per-part list, got %d", len(rep.Parts))
	}

	// Cube of size 1.0 pushed outward by 0.2 on every face -> size becomes 1.4 on all axes.
	for ax := range 3 {
		if math.Abs(rep.BoundsBeforeSize[ax]-1.0) > 1e-5 {
			t.Fatalf("before size[%d] = %.6f, want 1.0", ax, rep.BoundsBeforeSize[ax])
		}
		if math.Abs(rep.BoundsAfterSize[ax]-1.4) > 1e-5 {
			t.Fatalf("after size[%d] = %.6f, want 1.4", ax, rep.BoundsAfterSize[ax])
		}
	}

	// Unwelded: 12 triangles * 3 = 36 vertices, attributes preserved.
	part := b.Drawables[0].Parts[0]
	if len(part.Mesh.Positions) != 36 || len(part.Mesh.Normals) != 36 || len(part.Mesh.UVs) != 36 || len(part.Mesh.Tangents) != 36 || len(part.VertexColors) != 36 {
		t.Fatalf("expected 36 unwelded vertices with full attributes, got pos=%d n=%d uv=%d t=%d vc=%d",
			len(part.Mesh.Positions), len(part.Mesh.Normals), len(part.Mesh.UVs), len(part.Mesh.Tangents), len(part.VertexColors))
	}
}

func TestMeshExplodeAxisY(t *testing.T) {
	low, _ := mexpModMakeBoxMesh(0, 0, 0, 0.2, 0.2, 0.2)
	high, _ := mexpModMakeBoxMesh(0, 1, 0, 0.2, 0.2, 0.2)
	b := mexpModBuildScene(scenemodel.Part{Mesh: mexpModCombineMeshes(low, high)})

	opts := DefaultMeshExplodeOptions()
	opts.Group = "loose"
	opts.Mode = "axis"
	opts.Axis = "y"
	opts.Distance = 1.0

	rep, err := MeshExplodeBuilt(b, opts)
	if err != nil {
		t.Fatalf("MeshExplodeBuilt axis y: %v", err)
	}
	if rep.PartCount != 2 || rep.MovedParts != 2 {
		t.Fatalf("expected 2 parts / 2 moved, got %d / %d", rep.PartCount, rep.MovedParts)
	}
	// Part 0 shifted by -0.5 in Y, Part 1 shifted by +0.5 in Y -> Y-size grows by +1.0.
	if math.Abs(rep.Parts[0].Offset[1]-(-0.5)) > 1e-6 || math.Abs(rep.Parts[1].Offset[1]-0.5) > 1e-6 {
		t.Fatalf("unexpected Y offsets: %+v", rep.Parts)
	}
	if math.Abs((rep.BoundsAfterSize[1]-rep.BoundsBeforeSize[1])-1.0) > 1e-5 {
		t.Fatalf("expected Y-size growth +1.0, got %.6f", rep.BoundsAfterSize[1]-rep.BoundsBeforeSize[1])
	}
}

func TestMeshExplodeSubmeshAndProportional(t *testing.T) {
	// Two overlapping submeshes at x=-1 and x=+2 (different distances from assembly center).
	p1, _ := mexpModMakeBoxMesh(-1, 0, 0, 0.25, 0.25, 0.25)
	p2, _ := mexpModMakeBoxMesh(2, 0, 0, 0.25, 0.25, 0.25)
	b := mexpModBuildScene(
		scenemodel.Part{Mesh: p1, Material: scenemodel.Material{Name: "a"}},
		scenemodel.Part{Mesh: p2, Material: scenemodel.Material{Name: "b"}},
	)

	opts := DefaultMeshExplodeOptions()
	opts.Group = "submesh"
	opts.Mode = "radial"
	opts.Distance = 0.5
	opts.Proportional = true

	rep, err := MeshExplodeBuilt(b, opts)
	if err != nil {
		t.Fatalf("MeshExplodeBuilt submesh: %v", err)
	}
	if rep.PartCount != 2 || rep.MovedParts != 2 {
		t.Fatalf("expected 2 submesh parts, got %d / %d", rep.PartCount, rep.MovedParts)
	}
	// Assembly center X = 0.5; p1 delta = -1.5, p2 delta = +1.5; proportional 0.5 -> offsets -0.75 and +0.75.
	if math.Abs(rep.Parts[0].Offset[0]-(-0.75)) > 1e-6 || math.Abs(rep.Parts[1].Offset[0]-0.75) > 1e-6 {
		t.Fatalf("unexpected proportional offsets: %+v", rep.Parts)
	}
}

func TestMeshExplodeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	left, _ := mexpModMakeBoxMesh(-1, 0, 0, 0.25, 0.25, 0.25)
	right, _ := mexpModMakeBoxMesh(1, 0, 0, 0.25, 0.25, 0.25)
	b := mexpModBuildScene(scenemodel.Part{
		Mesh:     mexpModCombineMeshes(left, right),
		Material: scenemodel.Material{Name: "body"},
	})
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshExplodeOptions()
	opts.Distance = 1.0

	rep1, err := MeshExplodeGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("MeshExplodeGLB 1: %v", err)
	}
	rep2, err := MeshExplodeGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("MeshExplodeGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("ReadFile 1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("ReadFile 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.PartCount != 2 || rep2.PartCount != 2 {
		t.Fatalf("unexpected part counts: %d, %d", rep1.PartCount, rep2.PartCount)
	}
	if math.Abs((rep1.BoundsAfterSize[0]-rep1.BoundsBeforeSize[0])-2.0) > 1e-4 {
		t.Fatalf("expected X-size growth +2.0 after GLB round-trip, got %.6f", rep1.BoundsAfterSize[0]-rep1.BoundsBeforeSize[0])
	}
}

func TestMeshExplodeInvalidOptions(t *testing.T) {
	cube, _ := mexpModMakeBoxMesh(0, 0, 0, 0.5, 0.5, 0.5)
	b := mexpModBuildScene(scenemodel.Part{Mesh: cube})

	if _, err := MeshExplodeBuilt(nil, DefaultMeshExplodeOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	if _, err := MeshExplodeBuilt(&scenemodel.Built{}, DefaultMeshExplodeOptions()); err == nil {
		t.Fatal("expected error for empty scene")
	}

	cases := []MeshExplodeOptions{
		{Group: "bogus", Mode: "radial", Axis: "y", Distance: 0.5},
		{Group: "loose", Mode: "bogus", Axis: "y", Distance: 0.5},
		{Group: "loose", Mode: "axis", Axis: "w", Distance: 0.5},
		{Group: "loose", Mode: "radial", Axis: "y", Distance: -0.1},
		{Group: "loose", Mode: "radial", Axis: "y", Distance: math.NaN()},
		{Group: "loose", Mode: "radial", Axis: "y", Distance: math.Inf(1)},
	}
	for i, tc := range cases {
		if _, err := MeshExplodeBuilt(b, tc); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, tc)
		}
	}

	if _, err := MeshExplodeGLB("", "out.glb", DefaultMeshExplodeOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := MeshExplodeGLB("in.glb", "", DefaultMeshExplodeOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
