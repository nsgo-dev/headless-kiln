package authormeshcatapult

import (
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

func mcapWrapBuilt(name string, mesh render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: name,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mcapTestCubeMesh builds a unit cube [0,1]^3 with outward CCW faces.
// If omitTop is true, the top (+Y) face is omitted, leaving 10 triangles and a 4-edge open loop.
func mcapTestCubeMesh(omitTop bool) render3d.Mesh {
	type faceSpec struct {
		verts  [4]math3d.Vec3
		normal math3d.Vec3
	}
	faces := []faceSpec{
		// Bottom (-Y)
		{
			verts:  [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}},
			normal: math3d.Vec3{Y: -1},
		},
		// Front (+Z)
		{
			verts:  [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}},
			normal: math3d.Vec3{Z: 1},
		},
		// Back (-Z)
		{
			verts:  [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}},
			normal: math3d.Vec3{Z: -1},
		},
		// Right (+X)
		{
			verts:  [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}},
			normal: math3d.Vec3{X: 1},
		},
		// Left (-X)
		{
			verts:  [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}},
			normal: math3d.Vec3{X: -1},
		},
	}
	if !omitTop {
		faces = append(faces, faceSpec{
			verts:  [4]math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}},
			normal: math3d.Vec3{Y: 1},
		})
	}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		positions = append(positions, f.verts[:]...)
		for range 4 {
			normals = append(normals, f.normal)
		}
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

// mcapTestOpenTubeMesh builds an open-ended cylindrical tube along Y in [0, 2]
// with sides segments (2*sides triangles, 2 open loops of sides edges each).
func mcapTestOpenTubeMesh(sides int) render3d.Mesh {
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for i := range sides {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64((i+1)%sides) / float64(sides)
		c0, s0 := float32(math.Cos(a0)), float32(math.Sin(a0))
		c1, s1 := float32(math.Cos(a1)), float32(math.Sin(a1))

		// Outward-facing quad around Y axis (CCW looking from outside).
		base := uint32(len(positions))
		positions = append(positions,
			math3d.Vec3{X: c0, Y: 0, Z: -s0},
			math3d.Vec3{X: c1, Y: 0, Z: -s1},
			math3d.Vec3{X: c1, Y: 2, Z: -s1},
			math3d.Vec3{X: c0, Y: 2, Z: -s0},
		)
		normals = append(normals,
			math3d.Vec3{X: c0, Y: 0, Z: -s0},
			math3d.Vec3{X: c1, Y: 0, Z: -s1},
			math3d.Vec3{X: c1, Y: 0, Z: -s1},
			math3d.Vec3{X: c0, Y: 0, Z: -s0},
		)
		u0 := float32(i) / float32(sides)
		u1 := float32(i+1) / float32(sides)
		uvs = append(uvs,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: 1},
			math3d.Vec2{X: u0, Y: 1},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

// mcapTestConcaveLPrismMesh builds an open-top L-shaped wall prism on Y in [0, 1]
// whose top opening is a 6-vertex concave L-polygon of area 3.0.
func mcapTestConcaveLPrismMesh() render3d.Mesh {
	// L-shape in XZ (CCW looking from +Y): area = 2*2 - 1*1 = 3.0
	poly := [][2]float32{
		{0, 0},
		{0, 2},
		{1, 2},
		{1, 1},
		{2, 1},
		{2, 0},
	}
	n := len(poly)
	var positions []math3d.Vec3
	var indices []uint32

	// Side walls: for each edge poly[i] -> poly[i+1] (CCW from +Y),
	// the outward wall has bottom edge poly[i] -> poly[i+1]? Let's check:
	// edge (0,0) -> (0,2) has direction +Z; outward normal is -X.
	// Triangle (0,0,0) -> (0,0,2) -> (0,1,2): e1=(0,0,2), e2=(0,1,2), e1 x e2 = (-2, 0, 0) = -X!
	// Its top edge is (0,1,2) -> (0,1,0), so cap reverses it to (0,1,0) -> (0,1,2) (+Y normal)!
	for i := range n {
		a := poly[i]
		b := poly[(i+1)%n]
		base := uint32(len(positions))
		positions = append(positions,
			math3d.Vec3{X: a[0], Y: 0, Z: a[1]},
			math3d.Vec3{X: b[0], Y: 0, Z: b[1]},
			math3d.Vec3{X: b[0], Y: 1, Z: b[1]},
			math3d.Vec3{X: a[0], Y: 1, Z: a[1]},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	return render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	}
}

func TestMeshCapOpenTopCubeFanAndEarclip(t *testing.T) {
	t.Run("fan", func(t *testing.T) {
		built := mcapWrapBuilt("box", mcapTestCubeMesh(true))
		opts := DefaultMeshCapOptions()
		opts.Method = "fan"

		rep, err := CapMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("CapMeshBuilt(fan): %v", err)
		}
		if rep.PrimitivesProcessed != 1 || rep.LoopsFound != 1 || rep.LoopsCapped != 1 || rep.LoopsSkipped != 0 ||
			rep.TrianglesBefore != 10 || rep.CapTrianglesAdded != 4 || rep.TrianglesAfter != 14 ||
			rep.OpenEdgesBefore != 4 || rep.OpenEdgesAfter != 0 {
			t.Fatalf("unexpected fan report: %+v", rep)
		}

		m := &built.Drawables[0].Parts[0].Mesh
		if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
			t.Fatalf("attribute length mismatch: pos=%d norm=%d uv=%d", len(m.Positions), len(m.Normals), len(m.UVs))
		}
		// Original open-top cube has 20 vertices; fan adds 4 ring + 1 centroid = 25 vertices.
		if len(m.Positions) != 25 {
			t.Fatalf("expected 25 vertices for fan cap, got %d", len(m.Positions))
		}
		for i := 20; i < 25; i++ {
			if m.Normals[i].Y < 0.99 {
				t.Fatalf("cap vertex %d normal = %+v, want +Y", i, m.Normals[i])
			}
			if m.UVs[i].X < -1e-5 || m.UVs[i].X > 1+1e-5 || m.UVs[i].Y < -1e-5 || m.UVs[i].Y > 1+1e-5 {
				t.Fatalf("cap vertex %d UV out of [0,1]: %+v", i, m.UVs[i])
			}
		}
	})

	t.Run("earclip", func(t *testing.T) {
		built := mcapWrapBuilt("box", mcapTestCubeMesh(true))
		opts := DefaultMeshCapOptions()
		opts.Method = "earclip"

		rep, err := CapMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("CapMeshBuilt(earclip): %v", err)
		}
		if rep.PrimitivesProcessed != 1 || rep.LoopsFound != 1 || rep.LoopsCapped != 1 || rep.LoopsSkipped != 0 ||
			rep.TrianglesBefore != 10 || rep.CapTrianglesAdded != 2 || rep.TrianglesAfter != 12 ||
			rep.OpenEdgesBefore != 4 || rep.OpenEdgesAfter != 0 {
			t.Fatalf("unexpected earclip report: %+v", rep)
		}

		m := &built.Drawables[0].Parts[0].Mesh
		// Earclip adds 4 ring vertices (no centroid vertex).
		if len(m.Positions) != 24 {
			t.Fatalf("expected 24 vertices for earclip cap, got %d", len(m.Positions))
		}
		for i := 20; i < 24; i++ {
			if m.Normals[i].Y < 0.99 {
				t.Fatalf("cap vertex %d normal = %+v, want +Y", i, m.Normals[i])
			}
		}
	})

	t.Run("flip", func(t *testing.T) {
		built := mcapWrapBuilt("box", mcapTestCubeMesh(true))
		opts := DefaultMeshCapOptions()
		opts.Method = "earclip"
		opts.Flip = true

		rep, err := CapMeshBuilt(built, opts)
		if err != nil {
			t.Fatalf("CapMeshBuilt(flip): %v", err)
		}
		if rep.LoopsCapped != 1 || rep.CapTrianglesAdded != 2 {
			t.Fatalf("unexpected flip report: %+v", rep)
		}
		m := &built.Drawables[0].Parts[0].Mesh
		if m.Normals[20].Y > -0.99 {
			t.Fatalf("expected flipped cap normal -Y, got %+v", m.Normals[20])
		}
	})
}

func TestMeshCapOpenTube(t *testing.T) {
	const sides = 8
	for _, method := range []string{"fan", "earclip"} {
		t.Run(method, func(t *testing.T) {
			built := mcapWrapBuilt("pipe", mcapTestOpenTubeMesh(sides))
			opts := DefaultMeshCapOptions()
			opts.Method = method

			rep, err := CapMeshBuilt(built, opts)
			if err != nil {
				t.Fatalf("CapMeshBuilt(%s): %v", method, err)
			}
			wantAdded := 2 * sides
			if method == "earclip" {
				wantAdded = 2 * (sides - 2)
			}
			if rep.LoopsFound != 2 || rep.LoopsCapped != 2 || rep.LoopsSkipped != 0 ||
				rep.OpenEdgesBefore != 2*sides || rep.OpenEdgesAfter != 0 ||
				rep.CapTrianglesAdded != wantAdded || rep.TrianglesAfter != 2*sides+wantAdded {
				t.Fatalf("unexpected tube(%s) report: %+v", method, rep)
			}
		})
	}
}

func TestMeshCapConcaveEarclipArea(t *testing.T) {
	built := mcapWrapBuilt("lprism", mcapTestConcaveLPrismMesh())
	opts := MeshCapOptions{Method: "earclip"}

	rep, err := CapMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("CapMeshBuilt(concave): %v", err)
	}
	// Open top AND open bottom -> 2 concave 6-edge loops, each triangulated into 4 triangles = 8 cap tris.
	if rep.LoopsFound != 2 || rep.LoopsCapped != 2 || rep.CapTrianglesAdded != 8 || rep.OpenEdgesAfter != 0 {
		t.Fatalf("unexpected concave report: %+v", rep)
	}

	// Verify total area of the cap triangles equals 2 * 3.0 = 6.0 (proving concave notch wasn't bridged).
	m := &built.Drawables[0].Parts[0].Mesh
	tris := mcapExtractTriangles(m)
	capArea := 0.0
	for _, tri := range tris[rep.TrianglesBefore:] {
		p0, p1, p2 := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		capArea += 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
	}
	if math.Abs(capArea-6.0) > 1e-4 {
		t.Fatalf("concave cap area = %.6f, want 6.0", capArea)
	}
}

func TestMeshCapMaxSidesAndClosedMesh(t *testing.T) {
	// -max-sides 3 must skip the 4-edge hole on an open-top cube.
	openCube := mcapWrapBuilt("openbox", mcapTestCubeMesh(true))
	repSkip, err := CapMeshBuilt(openCube, MeshCapOptions{MaxSides: 3, Method: "fan"})
	if err != nil {
		t.Fatalf("CapMeshBuilt(MaxSides=3): %v", err)
	}
	if repSkip.LoopsFound != 1 || repSkip.LoopsCapped != 0 || repSkip.LoopsSkipped != 1 ||
		repSkip.CapTrianglesAdded != 0 || repSkip.TrianglesAfter != 10 ||
		repSkip.OpenEdgesBefore != 4 || repSkip.OpenEdgesAfter != 4 {
		t.Fatalf("unexpected max-sides skip report: %+v", repSkip)
	}

	// Already-closed cube has 0 open loops.
	closedCube := mcapWrapBuilt("closedbox", mcapTestCubeMesh(false))
	repClosed, err := CapMeshBuilt(closedCube, DefaultMeshCapOptions())
	if err != nil {
		t.Fatalf("CapMeshBuilt(closed): %v", err)
	}
	if repClosed.LoopsFound != 0 || repClosed.LoopsCapped != 0 || repClosed.LoopsSkipped != 0 ||
		repClosed.OpenEdgesBefore != 0 || repClosed.OpenEdgesAfter != 0 ||
		repClosed.TrianglesBefore != 12 || repClosed.TrianglesAfter != 12 || repClosed.CapTrianglesAdded != 0 {
		t.Fatalf("unexpected closed cube report: %+v", repClosed)
	}
}

func TestMeshCapDeterminismAndGLBRoundTrip(t *testing.T) {
	b1 := mcapWrapBuilt("pipe", mcapTestOpenTubeMesh(8))
	b2 := mcapWrapBuilt("pipe", mcapTestOpenTubeMesh(8))
	opts := MeshCapOptions{Method: "earclip"}

	r1, err := CapMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := CapMeshBuilt(b2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("non-deterministic reports: %+v vs %+v", r1, r2)
	}
	m1 := &b1.Drawables[0].Parts[0].Mesh
	m2 := &b2.Drawables[0].Parts[0].Mesh
	if len(m1.Positions) != len(m2.Positions) || len(m1.Indices) != len(m2.Indices) {
		t.Fatalf("non-deterministic geometry sizes")
	}
	for i := range m1.Positions {
		if m1.Positions[i] != m2.Positions[i] || m1.Normals[i] != m2.Normals[i] || m1.UVs[i] != m2.UVs[i] {
			t.Fatalf("non-deterministic vertex %d", i)
		}
	}
	for i := range m1.Indices {
		if m1.Indices[i] != m2.Indices[i] {
			t.Fatalf("non-deterministic index %d: %d vs %d", i, m1.Indices[i], m2.Indices[i])
		}
	}

	// GLB round-trip test.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "open.glb")
	outPath := filepath.Join(dir, "capped.glb")

	glbBytes, _, err := sceneexportglb.ExportGLB(mcapWrapBuilt("openbox", mcapTestCubeMesh(true)), nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write inPath: %v", err)
	}

	rep, err := CapMeshGLB(inPath, outPath, MeshCapOptions{Method: "fan"})
	if err != nil {
		t.Fatalf("CapMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.LoopsCapped != 1 || rep.OpenEdgesAfter != 0 {
		t.Fatalf("unexpected GLB report: %+v", rep)
	}

	// Re-load exported GLB and confirm it is now watertight (0 open loops).
	reloaded, _, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), filepath.Base(outPath), scenecore2.ImportOptions{})
	if err != nil || reloaded == nil || reloaded.Built == nil {
		t.Fatalf("reload capped GLB failed: %v", err)
	}
	verifyRep, err := CapMeshBuilt(reloaded.Built, DefaultMeshCapOptions())
	if err != nil {
		t.Fatalf("verify reloaded GLB: %v", err)
	}
	if verifyRep.LoopsFound != 0 || verifyRep.OpenEdgesBefore != 0 || verifyRep.TrianglesBefore != 14 {
		t.Fatalf("reloaded GLB not watertight: %+v", verifyRep)
	}
}

func TestMeshCapValidationErrors(t *testing.T) {
	if _, err := CapMeshBuilt(nil, DefaultMeshCapOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}
	badOpts := []MeshCapOptions{
		{MaxSides: -1, Method: "fan"},
		{MaxSides: 0, Method: "quad"},
		{MaxSides: 0, Method: "unknown"},
	}
	for _, bo := range badOpts {
		if _, err := CapMeshBuilt(mcapWrapBuilt("box", mcapTestCubeMesh(true)), bo); err == nil {
			t.Fatalf("expected validation error for %+v", bo)
		}
	}
	if _, err := CapMeshGLB("", "out.glb", DefaultMeshCapOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := CapMeshGLB("in.glb", "", DefaultMeshCapOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
