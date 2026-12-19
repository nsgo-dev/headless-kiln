package authormeshchair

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

func symmTestMakeBoxMesh(minP, maxP [3]float32) render3d.Mesh {
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]

	// 6 faces, 4 vertices per face, CCW outward winding.
	positions := []math3d.Vec3{
		// +X face
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		// -X face
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		// +Y face
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		// -Y face
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		// +Z face
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		// -Z face
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	normals := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	uvs := make([]math3d.Vec2, 24)
	for f := range 6 {
		base := f * 4
		uvs[base+0] = math3d.Vec2{X: 0.1, Y: 0}
		uvs[base+1] = math3d.Vec2{X: 0.8, Y: 0}
		uvs[base+2] = math3d.Vec2{X: 0.8, Y: 1}
		uvs[base+3] = math3d.Vec2{X: 0.1, Y: 1}
	}
	indices := make([]uint32, 0, 36)
	for f := range 6 {
		base := uint32(f * 4)
		indices = append(indices, base+0, base+1, base+2, base+0, base+2, base+3)
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

func symmTestMakeBuiltBox(minP, maxP [3]float32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh:       symmTestMakeBoxMesh(minP, maxP),
				Material:   scenemodel.Material{Roughness: 0.5},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func symmTestSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		// dot(a, cross(b, c))
		cx := float64(b.Y)*float64(c.Z) - float64(b.Z)*float64(c.Y)
		cy := float64(b.Z)*float64(c.X) - float64(b.X)*float64(c.Z)
		cz := float64(b.X)*float64(c.Y) - float64(b.Y)*float64(c.X)
		vol6 += float64(a.X)*cx + float64(a.Y)*cy + float64(a.Z)*cz
	}
	return vol6 / 6.0
}

func symmTestAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s: got %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestSymmetrizeParseAndList(t *testing.T) {
	dirs := ListSymmetrizeDirs()
	if len(dirs) != 6 {
		t.Fatalf("expected 6 directions, got %d", len(dirs))
	}
	for _, d := range dirs {
		parsed, err := ParseSymmetrizeDir(string(d))
		if err != nil {
			t.Fatalf("ParseSymmetrizeDir(%q): %v", d, err)
		}
		if parsed != d {
			t.Fatalf("ParseSymmetrizeDir(%q) = %q", d, parsed)
		}
	}
	// Default empty string -> x-to-neg-x.
	def, err := ParseSymmetrizeDir("")
	if err != nil || def != SymmetrizeXToNegX {
		t.Fatalf("empty dir: got %q, %v", def, err)
	}
	// Shorthand aliases.
	for alias, want := range map[string]SymmetrizeDir{
		"-x-to-x": SymmetrizeNegXToX,
		"-y-to-y": SymmetrizeNegYToY,
		"-z-to-z": SymmetrizeNegZToZ,
	} {
		got, err := ParseSymmetrizeDir(alias)
		if err != nil || got != want {
			t.Fatalf("ParseSymmetrizeDir(%q) = %q, %v; want %q", alias, got, err, want)
		}
	}
	if _, err := ParseSymmetrizeDir("invalid"); err == nil {
		t.Fatalf("expected error for invalid direction")
	}
}

func TestSymmetrizeXDirectionsAndVolume(t *testing.T) {
	// Asymmetric box: X in [-0.5, 2.0], Y in [0, 1], Z in [0, 1].
	bPos := symmTestMakeBuiltBox([3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})
	opts := DefaultSymmetrizeOptions()
	opts.Direction = SymmetrizeXToNegX
	rep, err := SymmetrizeBuilt(bPos, opts)
	if err != nil {
		t.Fatalf("SymmetrizeBuilt x-to-neg-x: %v", err)
	}

	symmTestAssertNear(t, "x-to-neg-x minX", rep.BoundsMin[0], -2.0, 1e-4)
	symmTestAssertNear(t, "x-to-neg-x maxX", rep.BoundsMax[0], 2.0, 1e-4)
	symmTestAssertNear(t, "x-to-neg-x minY", rep.BoundsMin[1], 0.0, 1e-4)
	symmTestAssertNear(t, "x-to-neg-x maxY", rep.BoundsMax[1], 1.0, 1e-4)
	symmTestAssertNear(t, "x-to-neg-x minZ", rep.BoundsMin[2], 0.0, 1e-4)
	symmTestAssertNear(t, "x-to-neg-x maxZ", rep.BoundsMax[2], 1.0, 1e-4)

	volPos := symmTestSignedVolume(bPos.Drawables[0].Parts[0].Mesh)
	symmTestAssertNear(t, "x-to-neg-x signed volume", volPos, 4.0, 1e-3)
	if rep.SeamVerticesWelded == 0 {
		t.Fatalf("expected SeamVerticesWelded > 0, got 0")
	}

	// neg-x-to-x: keeps [-0.5, 0], mirrors to [-0.5, 0.5], volume = 1.0.
	bNeg := symmTestMakeBuiltBox([3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})
	opts.Direction = SymmetrizeNegXToX
	repNeg, err := SymmetrizeBuilt(bNeg, opts)
	if err != nil {
		t.Fatalf("SymmetrizeBuilt neg-x-to-x: %v", err)
	}
	symmTestAssertNear(t, "neg-x-to-x minX", repNeg.BoundsMin[0], -0.5, 1e-4)
	symmTestAssertNear(t, "neg-x-to-x maxX", repNeg.BoundsMax[0], 0.5, 1e-4)
	volNeg := symmTestSignedVolume(bNeg.Drawables[0].Parts[0].Mesh)
	symmTestAssertNear(t, "neg-x-to-x signed volume", volNeg, 1.0, 1e-3)
}

func TestSymmetrizeYAndZDirections(t *testing.T) {
	// Y directions: Y in [-0.25, 1.5]
	opts := DefaultSymmetrizeOptions()
	opts.Direction = SymmetrizeYToNegY
	bYPos := symmTestMakeBuiltBox([3]float32{0, -0.25, 0}, [3]float32{1, 1.5, 1})
	repYPos, err := SymmetrizeBuilt(bYPos, opts)
	if err != nil {
		t.Fatalf("y-to-neg-y: %v", err)
	}
	symmTestAssertNear(t, "y-to-neg-y minY", repYPos.BoundsMin[1], -1.5, 1e-4)
	symmTestAssertNear(t, "y-to-neg-y maxY", repYPos.BoundsMax[1], 1.5, 1e-4)
	symmTestAssertNear(t, "y-to-neg-y vol", symmTestSignedVolume(bYPos.Drawables[0].Parts[0].Mesh), 3.0, 1e-3)

	opts.Direction = SymmetrizeNegYToY
	bYNeg := symmTestMakeBuiltBox([3]float32{0, -0.25, 0}, [3]float32{1, 1.5, 1})
	repYNeg, err := SymmetrizeBuilt(bYNeg, opts)
	if err != nil {
		t.Fatalf("neg-y-to-y: %v", err)
	}
	symmTestAssertNear(t, "neg-y-to-y minY", repYNeg.BoundsMin[1], -0.25, 1e-4)
	symmTestAssertNear(t, "neg-y-to-y maxY", repYNeg.BoundsMax[1], 0.25, 1e-4)
	symmTestAssertNear(t, "neg-y-to-y vol", symmTestSignedVolume(bYNeg.Drawables[0].Parts[0].Mesh), 0.5, 1e-3)

	// Z directions: Z in [-0.4, 1.2]
	opts.Direction = SymmetrizeZToNegZ
	bZPos := symmTestMakeBuiltBox([3]float32{0, 0, -0.4}, [3]float32{1, 1, 1.2})
	repZPos, err := SymmetrizeBuilt(bZPos, opts)
	if err != nil {
		t.Fatalf("z-to-neg-z: %v", err)
	}
	symmTestAssertNear(t, "z-to-neg-z minZ", repZPos.BoundsMin[2], -1.2, 1e-4)
	symmTestAssertNear(t, "z-to-neg-z maxZ", repZPos.BoundsMax[2], 1.2, 1e-4)
	symmTestAssertNear(t, "z-to-neg-z vol", symmTestSignedVolume(bZPos.Drawables[0].Parts[0].Mesh), 2.4, 1e-3)

	opts.Direction = SymmetrizeNegZToZ
	bZNeg := symmTestMakeBuiltBox([3]float32{0, 0, -0.4}, [3]float32{1, 1, 1.2})
	repZNeg, err := SymmetrizeBuilt(bZNeg, opts)
	if err != nil {
		t.Fatalf("neg-z-to-z: %v", err)
	}
	symmTestAssertNear(t, "neg-z-to-z minZ", repZNeg.BoundsMin[2], -0.4, 1e-4)
	symmTestAssertNear(t, "neg-z-to-z maxZ", repZNeg.BoundsMax[2], 0.4, 1e-4)
	symmTestAssertNear(t, "neg-z-to-z vol", symmTestSignedVolume(bZNeg.Drawables[0].Parts[0].Mesh), 0.8, 1e-3)
}

func TestSymmetrizeOffset(t *testing.T) {
	// Box X in [-0.5, 2.0], offset = 1.0, x-to-neg-x keeps [1.0, 2.0] and mirrors to [0.0, 2.0].
	b := symmTestMakeBuiltBox([3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})
	opts := DefaultSymmetrizeOptions()
	opts.Direction = SymmetrizeXToNegX
	opts.Offset = 1.0

	rep, err := SymmetrizeBuilt(b, opts)
	if err != nil {
		t.Fatalf("SymmetrizeBuilt offset: %v", err)
	}
	symmTestAssertNear(t, "offset minX", rep.BoundsMin[0], 0.0, 1e-4)
	symmTestAssertNear(t, "offset maxX", rep.BoundsMax[0], 2.0, 1e-4)
	symmTestAssertNear(t, "offset volume", symmTestSignedVolume(b.Drawables[0].Parts[0].Mesh), 2.0, 1e-3)
}

func TestSymmetrizeMirrorUV(t *testing.T) {
	// Single triangle strictly in +X with known UVs [0.1, 0.3, 0.2].
	makeTri := func() *scenemodel.Built {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("tri")
		_ = root.AddChild(node)
		return &scenemodel.Built{
			Layers:  map[string]*scene3d.Node{"main": root},
			Objects: map[string]*scene3d.Node{"tri": node},
			Drawables: []*scenemodel.Drawable{{
				Node:   node,
				Object: "tri",
				Parts: []scenemodel.Part{{
					Mesh: render3d.Mesh{
						Positions: []math3d.Vec3{
							{X: 0.5, Y: 0, Z: 0},
							{X: 1.5, Y: 0, Z: 0},
							{X: 1.0, Y: 1, Z: 0},
						},
						Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
						UVs: []math3d.Vec2{
							{X: 0.1, Y: 0.0},
							{X: 0.3, Y: 0.0},
							{X: 0.2, Y: 1.0},
						},
						Indices: []uint32{0, 1, 2},
					},
					Material:   scenemodel.Material{Roughness: 0.5},
					MeshID:     1,
					MaterialID: 1,
				}},
			}},
			Meshes:    1,
			Materials: 1,
		}
	}

	// MirrorUV = false: mirrored UVs overlap original [0.1, 0.3].
	bOverlap := makeTri()
	opts := DefaultSymmetrizeOptions()
	opts.MirrorUV = false
	if _, err := SymmetrizeBuilt(bOverlap, opts); err != nil {
		t.Fatalf("MirrorUV=false: %v", err)
	}
	for _, uv := range bOverlap.Drawables[0].Parts[0].Mesh.UVs {
		if uv.X > 0.35 {
			t.Fatalf("expected overlapping UV.u <= 0.35 when MirrorUV=false, got %.3f", uv.X)
		}
	}

	// MirrorUV = true: mirrored UVs flipped to [0.7, 0.9].
	bFlip := makeTri()
	opts.MirrorUV = true
	if _, err := SymmetrizeBuilt(bFlip, opts); err != nil {
		t.Fatalf("MirrorUV=true: %v", err)
	}
	foundFlipped := false
	for _, uv := range bFlip.Drawables[0].Parts[0].Mesh.UVs {
		if math.Abs(float64(uv.X)-0.9) < 1e-4 {
			foundFlipped = true
		}
	}
	if !foundFlipped {
		t.Fatalf("expected flipped UV.u ~0.9 when MirrorUV=true, got %+v", bFlip.Drawables[0].Parts[0].Mesh.UVs)
	}
}

func TestSymmetrizeSeamWeldingReducesCenterVertices(t *testing.T) {
	// Two triangles meeting on x=0 with duplicate seam vertices (unindexed).
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("strip")
	_ = root.AddChild(node)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"strip": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "strip",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{
						{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0},
						{X: 0, Y: 1, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0},
					},
					Normals: []math3d.Vec3{
						{Z: 1}, {Z: 1}, {Z: 1},
						{Z: 1}, {Z: 1}, {Z: 1},
					},
					UVs: []math3d.Vec2{
						{X: 0.5, Y: 0}, {X: 1, Y: 0}, {X: 0.5, Y: 1},
						{X: 0.5, Y: 1}, {X: 1, Y: 0}, {X: 1, Y: 1},
					},
					Indices: []uint32{0, 1, 2, 3, 4, 5},
				},
				Material:   scenemodel.Material{Roughness: 0.5},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	opts := DefaultSymmetrizeOptions()
	rep, err := SymmetrizeBuilt(b, opts)
	if err != nil {
		t.Fatalf("SymmetrizeBuilt seam weld: %v", err)
	}
	if rep.SeamVerticesWelded < 3 {
		t.Fatalf("expected at least 3 seam vertices welded, got %d", rep.SeamVerticesWelded)
	}
	// Count vertices on x == 0: should be exactly 2 ((0,0,0) and (0,1,0)), not 4 or 6.
	centerVerts := 0
	for _, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.X)) < 1e-5 {
			centerVerts++
		}
	}
	if centerVerts != 2 {
		t.Fatalf("expected 2 welded center-plane vertices, got %d", centerVerts)
	}
}

func TestSymmetrizeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "asym_box.glb")
	out1 := filepath.Join(dir, "symm1.glb")
	out2 := filepath.Join(dir, "symm2.glb")

	b := symmTestMakeBuiltBox([3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})
	rawIn, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB input: %v", err)
	}
	if err := os.WriteFile(inPath, rawIn, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}

	opts := DefaultSymmetrizeOptions()
	rep1, err := SymmetrizeGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SymmetrizeGLB run 1: %v", err)
	}
	rep2, err := SymmetrizeGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SymmetrizeGLB run 2: %v", err)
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
		t.Fatalf("SymmetrizeGLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatalf("expected at least 1 mesh in output GLB")
	}
	symmTestAssertNear(t, "rep1 minX", rep1.BoundsMin[0], -2.0, 1e-4)
	symmTestAssertNear(t, "rep1 maxX", rep1.BoundsMax[0], 2.0, 1e-4)
	if rep1.TrianglesAfter != rep2.TrianglesAfter || rep1.VerticesAfter != rep2.VerticesAfter {
		t.Fatalf("reports differ across runs: %+v vs %+v", rep1, rep2)
	}
}
