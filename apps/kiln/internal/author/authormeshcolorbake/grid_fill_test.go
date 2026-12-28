package authormeshcolorbake

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func gfillRequireClosed(t *testing.T, b *scenemodel.Built) {
	t.Helper()
	rep := scenetopology.AnalyzeModel(b)
	if !rep.Watertight || !rep.Manifold || rep.BoundaryEdges != 0 || rep.InconsistentEdges != 0 || rep.DegenerateTriangles != 0 || rep.Volume <= 0 {
		t.Fatalf("expected a closed, consistently wound manifold: %+v", rep)
	}
}

func TestGridFillCylinderHole(t *testing.T) {
	b := mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 16))
	if rep := scenetopology.AnalyzeModel(b); rep.Watertight {
		t.Fatalf("input should be open: %+v", rep)
	}
	before := len(b.Drawables[0].Parts[0].Mesh.Positions)
	rep, err := GridFillBuilt(b, DefaultGridFillOptions())
	if err != nil {
		t.Fatalf("GridFillBuilt: %v", err)
	}
	if rep.DetectedLoops != 1 || rep.FilledLoops != 1 || rep.AddedQuads != 16 || rep.AddedTriangles != 32 ||
		rep.OutputTriangles != rep.InputTriangles+32 || rep.Loops[0].Span != 4 || rep.Loops[0].Rows != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	gfillRequireClosed(t, b)

	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.Positions) != before+25 || len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
		t.Fatalf("attribute lengths: pos=%d norm=%d uv=%d (before %d)", len(m.Positions), len(m.Normals), len(m.UVs), before)
	}
	for i := before; i < len(m.Positions); i++ {
		if math.Abs(float64(m.Positions[i].Y)) > 1e-6 || m.Normals[i].Y < 0.99 {
			t.Fatalf("fill vertex %d off the hole plane or not facing +Y: pos=%v norm=%v", i, m.Positions[i], m.Normals[i])
		}
		if uv := m.UVs[i]; uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
			t.Fatalf("fill vertex %d UV out of [0,1]: %v", i, uv)
		}
	}
}

func TestGridFillSpanAndOffset(t *testing.T) {
	for _, tc := range []struct {
		span, offset, quads int
	}{{1, 0, 7}, {2, 0, 12}, {2, 3, 12}, {6, -1, 12}, {7, 0, 7}} {
		b := mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 16))
		rep, err := GridFillBuilt(b, GridFillOptions{Span: tc.span, Offset: tc.offset, Loop: -1})
		if err != nil {
			t.Fatalf("span %d offset %d: %v", tc.span, tc.offset, err)
		}
		want := ((tc.offset % 16) + 16) % 16
		if rep.AddedQuads != tc.quads || rep.AddedTriangles != 2*tc.quads || rep.Loops[0].Offset != want {
			t.Fatalf("span %d offset %d: %+v", tc.span, tc.offset, rep)
		}
		gfillRequireClosed(t, b)
	}
}

// A rectangular 4x2 rim must snap the auto grid onto its four corners even when the loop does not start at one.
func TestGridFillAutoSpanFindsCorners(t *testing.T) {
	// Rim of a 4x2 rectangle, 12 vertices, starting mid-side so the corners are not at index 0.
	var rim [][2]float64
	for i := 0; i < 4; i++ {
		rim = append(rim, [2]float64{float64(i), 0})
	}
	for j := 0; j < 2; j++ {
		rim = append(rim, [2]float64{4, float64(j)})
	}
	for i := 4; i > 0; i-- {
		rim = append(rim, [2]float64{float64(i), 2})
	}
	for j := 2; j > 0; j-- {
		rim = append(rim, [2]float64{0, float64(j)})
	}
	rim = append(rim[2:], rim[:2]...)
	b := mbrgWrapMeshBuilt(gfillMakeTray(rim))
	rep, err := GridFillBuilt(b, DefaultGridFillOptions())
	if err != nil {
		t.Fatalf("GridFillBuilt: %v", err)
	}
	if l := rep.Loops[0]; l.Vertices != 12 || l.Span*l.Rows != 8 || (l.Span != 4 && l.Span != 2) {
		t.Fatalf("expected a 4x2 grid on the rim corners: %+v", l)
	}
	gfillRequireClosed(t, b)
	// Every fill vertex must sit on the integer lattice of the rectangle.
	m := &b.Drawables[0].Parts[0].Mesh
	for i := len(m.Positions) - 15; i < len(m.Positions); i++ {
		p := m.Positions[i]
		if math.Abs(float64(p.X)-math.Round(float64(p.X))) > 1e-5 || math.Abs(float64(p.Z)-math.Round(float64(p.Z))) > 1e-5 {
			t.Fatalf("fill vertex %d off the lattice: %v", i, p)
		}
	}
}

// gfillMakeTray extrudes a closed rim polygon in the XZ plane down by one unit and caps the bottom, leaving the rim at y=0 open; the rim runs from +X towards +Z like mbrgMakeHalfCylinder.
func gfillMakeTray(rim [][2]float64) render3d.Mesh {
	var m render3d.Mesh
	n := len(rim)
	var cx, cz float64
	for _, y := range []float32{-1, 0} {
		for _, p := range rim {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(p[0]), Y: y, Z: float32(p[1])})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{})
		}
	}
	for _, p := range rim {
		cx += p[0] / float64(n)
		cz += p[1] / float64(n)
	}
	for i := 0; i < n; i++ {
		c0, c1 := uint32(i), uint32((i+1)%n)
		o0, o1 := uint32(n+i), uint32(n+(i+1)%n)
		m.Indices = append(m.Indices, c0, o0, o1, c0, o1, c1)
	}
	center := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: float32(cx), Y: -1, Z: float32(cz)})
	m.Normals = append(m.Normals, math3d.Vec3{Y: -1})
	m.UVs = append(m.UVs, math3d.Vec2{})
	for i := 0; i < n; i++ {
		m.Indices = append(m.Indices, center, uint32(i), uint32((i+1)%n))
	}
	return m
}

func TestGridFillLoopSelectionAndErrors(t *testing.T) {
	two := func(sidesA, sidesB int) *scenemodel.Built {
		return mbrgWrapMeshBuilt(mbrgMergeMeshes(
			mbrgMakeHalfCylinder(0, 0, 1, -1, 0, sidesA),
			mbrgMakeHalfCylinder(0, 0, 1, 3, 2, sidesB),
		))
	}
	b := two(12, 12)
	rep, err := GridFillBuilt(b, GridFillOptions{Loop: 1})
	if err != nil {
		t.Fatalf("GridFillBuilt(loop 1): %v", err)
	}
	if rep.DetectedLoops != 2 || rep.FilledLoops != 1 || rep.Loops[0].Index != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if open := mbrgCountOpenBoundaryEdges(&b.Drawables[0].Parts[0].Mesh); open != 12 {
		t.Fatalf("expected the other loop to stay open (12 edges), got %d", open)
	}

	b = two(12, 12)
	if _, err := GridFillBuilt(b, DefaultGridFillOptions()); err != nil {
		t.Fatalf("GridFillBuilt(all): %v", err)
	}
	gfillRequireClosed(t, b)

	bad := []struct {
		name string
		b    *scenemodel.Built
		opts GridFillOptions
	}{
		{"nil", nil, DefaultGridFillOptions()},
		{"odd loop", mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 7)), DefaultGridFillOptions()},
		{"span too large", mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 16)), GridFillOptions{Span: 8, Loop: -1}},
		{"negative span", mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 16)), GridFillOptions{Span: -1, Loop: -1}},
		{"loop out of range", two(12, 12), GridFillOptions{Loop: 2}},
		{"closed mesh", two(12, 12), DefaultGridFillOptions()},
	}
	// Close the last case first so it has no loops left.
	if _, err := GridFillBuilt(bad[len(bad)-1].b, DefaultGridFillOptions()); err != nil {
		t.Fatalf("pre-fill closed case: %v", err)
	}
	for _, tc := range bad {
		before := 0
		if tc.b != nil {
			before = len(tc.b.Drawables[0].Parts[0].Mesh.Indices)
		}
		if _, err := GridFillBuilt(tc.b, tc.opts); err == nil {
			t.Fatalf("%s: expected an error", tc.name)
		}
		if tc.b != nil && len(tc.b.Drawables[0].Parts[0].Mesh.Indices) != before {
			t.Fatalf("%s: failed fill changed the mesh", tc.name)
		}
	}
}

func TestGridFillGLBDeterminism(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "cup.glb")
	glb, _, err := sceneexportglb.ExportGLB(mbrgWrapMeshBuilt(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12)), nil)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	var outs [][]byte
	for i := 0; i < 2; i++ {
		out := filepath.Join(dir, "filled"+string(rune('a'+i))+".glb")
		rep, err := GridFillGLB(in, out, GridFillOptions{Span: 2, Offset: 1, Loop: -1})
		if err != nil {
			t.Fatalf("GridFillGLB: %v", err)
		}
		if rep.Input != in || rep.Output != out || rep.AddedQuads != 8 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, data)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatalf("GridFillGLB output is not deterministic")
	}
	if _, err := GridFillGLB("", filepath.Join(dir, "x.glb"), DefaultGridFillOptions()); err == nil {
		t.Fatalf("expected error for empty input")
	}
	if _, err := GridFillGLB(filepath.Join(dir, "missing.glb"), filepath.Join(dir, "x.glb"), DefaultGridFillOptions()); err == nil {
		t.Fatalf("expected error for missing input")
	}
}

// Bridging the open ends of two separate cylinder parts closes them into one watertight solid.
func TestMeshBridgeTwoPartsWatertight(t *testing.T) {
	b := gfillTwoParts(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12), mbrgMakeHalfCylinder(0, 0, 1, 3, 2, 12))
	opts := DefaultMeshBridgeOptions()
	opts.Segments = 3
	rep, err := BridgeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("BridgeMeshBuilt: %v", err)
	}
	if rep.AddedTriangles != 72 {
		t.Fatalf("expected 3 cuts x 12 quads x 2 = 72 triangles: %+v", rep)
	}
	gfillRequireClosed(t, b)
}

func TestMeshBridgeMerge(t *testing.T) {
	b := gfillTwoParts(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12), mbrgMakeHalfCylinder(0, 0, 1, 3, 2, 12))
	opts := DefaultMeshBridgeOptions()
	opts.Merge = true
	rep, err := BridgeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("BridgeMeshBuilt(merge): %v", err)
	}
	if rep.AddedTriangles != 0 || rep.OutputTriangles != rep.InputTriangles || rep.MergedVertices != 24 {
		t.Fatalf("unexpected merge report: %+v", rep)
	}
	gfillRequireClosed(t, b)
	for _, d := range b.Drawables {
		for _, p := range d.Parts[0].Mesh.Positions {
			if y := float64(p.Y); y > -0.5 && y < 2.5 && math.Abs(y-1) > 1e-6 {
				t.Fatalf("merged ring vertex not at the midpoint y=1: %v", p)
			}
		}
	}

	mismatched := gfillTwoParts(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12), mbrgMakeHalfCylinder(0, 0, 1, 3, 2, 8))
	if _, err := BridgeMeshBuilt(mismatched, opts); err == nil {
		t.Fatalf("expected merge of 12- and 8-vertex loops to fail")
	}
	opts.MergeFactor = 1.5
	if _, err := BridgeMeshBuilt(gfillTwoParts(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12), mbrgMakeHalfCylinder(0, 0, 1, 3, 2, 12)), opts); err == nil {
		t.Fatalf("expected merge factor 1.5 to fail")
	}
}

func gfillTwoParts(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	for i, m := range meshes {
		name := string(rune('a' + i))
		node := scene3d.NewNode(name)
		root.AddChild(node)
		b.Objects[name] = node
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: name,
			Parts:  []scenemodel.Part{{Mesh: m, MeshID: uint32(i), Material: scenemodel.Material{Name: "m", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}}},
		})
	}
	b.Meshes = len(meshes)
	b.Materials = 1
	return b
}

// gfillSplitCap returns the cylinder m of mbrgMakeHalfCylinder with its closed end as a part of its own, as a model with another material there is.
func gfillSplitCap(m render3d.Mesh, sides int) []scenemodel.Part {
	wall, end := m, m
	wall.Indices, end.Indices = m.Indices[:sides*6], m.Indices[sides*6:]
	return []scenemodel.Part{{Mesh: wall}, {Mesh: end, MeshID: 1, MaterialID: 1}}
}

// TestGridFillLeavesMaterialBorders fills the one hole of a cylinder of two materials, and not the border between them.
func TestGridFillLeavesMaterialBorders(t *testing.T) {
	b := mbrgWrapMeshBuilt(render3d.Mesh{})
	b.Drawables[0].Parts = gfillSplitCap(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 16), 16)
	rep, err := GridFillBuilt(b, DefaultGridFillOptions())
	if err != nil {
		t.Fatalf("GridFillBuilt: %v", err)
	}
	if rep.DetectedLoops != 1 || rep.AddedTriangles != 32 {
		t.Fatalf("report %+v, want one loop of 16 edges filled", rep)
	}
	gfillRequireClosed(t, b)
	if _, err := GridFillBuilt(b, DefaultGridFillOptions()); err == nil {
		t.Error("the closed cylinder still has a loop to fill")
	}
}

// TestMeshBridgeLeavesMaterialBorders bridges the open ends of two cylinders of two materials each, and not the border between the materials, whose two loops are the closest.
func TestMeshBridgeLeavesMaterialBorders(t *testing.T) {
	b := gfillTwoParts(render3d.Mesh{}, render3d.Mesh{})
	b.Drawables[0].Parts = gfillSplitCap(mbrgMakeHalfCylinder(0, 0, 1, -1, 0, 12), 12)
	b.Drawables[1].Parts = gfillSplitCap(mbrgMakeHalfCylinder(0, 0, 1, 3, 2, 12), 12)
	rep, err := BridgeMeshBuilt(b, DefaultMeshBridgeOptions())
	if err != nil {
		t.Fatalf("BridgeMeshBuilt: %v", err)
	}
	if rep.DetectedLoops != 2 || rep.BridgedPairs != 1 {
		t.Fatalf("report %+v, want the two open ends bridged", rep)
	}
	gfillRequireClosed(t, b)
}
