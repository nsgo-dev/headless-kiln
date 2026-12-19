package authormeshcolorbake

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func vcolMakeBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		// +Y (top)
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		// -Y (bottom)
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
		// +X
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		// -X
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		// +Z
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		// -Z
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i, v := range f.verts {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func vcolWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("obj")
	_ = layer.AddChild(node)

	parts := make([]scenemodel.Part, len(meshes))
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 0.5,
	}
	for i, m := range meshes {
		parts[i] = scenemodel.Part{
			Mesh:       m,
			MeshID:     uint32(i + 1),
			Material:   mat,
			MaterialID: 1,
		}
	}
	d := &scenemodel.Drawable{Node: node, Object: "obj", Parts: parts}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"obj": node},
	}
}

// vcolMakeLShapeMesh builds an open interior 90-degree L-corner:
// floor at y=0 (x in [0,1], z in [0,1], normal +Y) meeting a vertical wall at x=0 (y in [0,1], z in [0,1], normal +X).
// The interior crease lies along x=0, y=0; the outer tips lie at x=1, y=0 and x=0, y=1.
func vcolMakeLShapeMesh() render3d.Mesh {
	var m render3d.Mesh
	addQuad := func(p0, p1, p2, p3, n math3d.Vec3) {
		base := uint32(len(m.Positions))
		m.Positions = append(m.Positions, p0, p1, p2, p3)
		m.Normals = append(m.Normals, n, n, n, n)
		m.UVs = append(m.UVs, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	// Floor: y = 0, x in [0,1], z in [0,1], normal +Y.
	addQuad(
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 1, Y: 0, Z: 1},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{Y: 1},
	)
	// Wall: x = 0, y in [0,1], z in [0,1], normal +X (CCW from +X).
	addQuad(
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 1},
		math3d.Vec3{X: 1},
	)
	return m
}

func TestVertexColorHeight(t *testing.T) {
	b := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
	rep, err := BakeVertexColorBuilt(b, VertexColorOptions{Mode: VertexColorHeight})
	if err != nil {
		t.Fatalf("BakeVertexColorBuilt(height): %v", err)
	}
	if rep.VerticesColored != 24 || rep.Islands != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		if pos.Y < 0.01 && math.Abs(float64(c.X)) > 1e-4 {
			t.Errorf("bottom vertex %d (y=%v): R=%v, want ~0", i, pos.Y, c.X)
		}
		if pos.Y > 0.99 && math.Abs(float64(c.X)-1.0) > 1e-4 {
			t.Errorf("top vertex %d (y=%v): R=%v, want ~1", i, pos.Y, c.X)
		}
		if math.Abs(float64(c.W)-1.0) > 1e-4 {
			t.Errorf("vertex %d: A=%v, want 1", i, c.W)
		}
	}

	// Test bottom-color / top-color gradient tinting.
	bTint := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
	bot, err := ParseVertexColorHexRGB("#ff0000")
	if err != nil {
		t.Fatal(err)
	}
	top, err := ParseVertexColorHexRGB("#0000ff")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BakeVertexColorBuilt(bTint, VertexColorOptions{
		Mode:        VertexColorHeight,
		BottomColor: &bot,
		TopColor:    &top,
	}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(height tint): %v", err)
	}
	pt := &bTint.Drawables[0].Parts[0]
	for i, pos := range pt.Mesh.Positions {
		c := pt.VertexColors[i]
		if pos.Y < 0.01 && (c.X < 0.99 || c.Z > 0.01) {
			t.Errorf("bottom tinted vertex %d: got (%v,%v,%v), want red", i, c.X, c.Y, c.Z)
		}
		if pos.Y > 0.99 && (c.Z < 0.99 || c.X > 0.01) {
			t.Errorf("top tinted vertex %d: got (%v,%v,%v), want blue", i, c.X, c.Y, c.Z)
		}
	}
}

func TestVertexColorSlope(t *testing.T) {
	b := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
	if _, err := BakeVertexColorBuilt(b, VertexColorOptions{Mode: VertexColorSlope}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(slope): %v", err)
	}
	p := &b.Drawables[0].Parts[0]
	for i, nm := range p.Mesh.Normals {
		c := p.VertexColors[i]
		if nm.Y > 0.99 && math.Abs(float64(c.X)-1.0) > 1e-4 {
			t.Errorf("top face vertex %d: slope=%v, want ~1", i, c.X)
		}
		if nm.Y < -0.99 && math.Abs(float64(c.X)) > 1e-4 {
			t.Errorf("bottom face vertex %d: slope=%v, want ~0", i, c.X)
		}
	}
}

func TestVertexColorWind(t *testing.T) {
	// Box centered at XZ=(0,0) with corners at radius sqrt(2) and height y in [0, 2].
	// Add a center vertex at (0, 1, 0) via a second mesh or check bottom vs top and center vs corner.
	m := vcolMakeBoxMesh(-1, 0, -1, 1, 2, 1)
	// Add a small triangle near the XZ center axis at y=1.
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions,
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0.05, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0.05},
	)
	m.Normals = append(m.Normals, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
	m.UVs = append(m.UVs, math3d.Vec2{}, math3d.Vec2{X: 1}, math3d.Vec2{Y: 1})
	m.Indices = append(m.Indices, base, base+1, base+2)

	b := vcolWrapBuilt(m)
	if _, err := BakeVertexColorBuilt(b, VertexColorOptions{Mode: VertexColorWind}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(wind): %v", err)
	}
	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		wantR := float64(pos.Y) / 2.0
		if math.Abs(float64(c.X)-wantR) > 1e-4 {
			t.Errorf("vert %d (y=%v): wind R=%v, want %v", i, pos.Y, c.X, wantR)
		}
		if math.Abs(float64(c.W)-1.0) > 1e-4 {
			t.Errorf("vert %d: wind A=%v, want 1", i, c.W)
		}
	}
	// Center vertex should have G ≈ 0, corner vertex should have G ≈ 1.
	centerG := p.VertexColors[base].Y
	cornerG := p.VertexColors[0].Y
	if centerG > 0.01 {
		t.Errorf("center vertex radial G=%v, want ~0", centerG)
	}
	if cornerG < 0.99 {
		t.Errorf("corner vertex radial G=%v, want ~1", cornerG)
	}
}

func TestVertexColorAO(t *testing.T) {
	b := vcolWrapBuilt(vcolMakeLShapeMesh())
	if _, err := BakeVertexColorBuilt(b, VertexColorOptions{
		Mode:    VertexColorAO,
		Samples: 32,
		Radius:  0.8,
	}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(ao): %v", err)
	}
	p := &b.Drawables[0].Parts[0]
	var creaseSum, tipSum float64
	var creaseN, tipN int
	for i, pos := range p.Mesh.Positions {
		ao := float64(p.VertexColors[i].X)
		if pos.X < 0.01 && pos.Y < 0.01 {
			creaseSum += ao
			creaseN++
		} else if pos.X > 0.99 || pos.Y > 0.99 {
			tipSum += ao
			tipN++
		}
	}
	if creaseN == 0 || tipN == 0 {
		t.Fatalf("unexpected vertex classification: creaseN=%d tipN=%d", creaseN, tipN)
	}
	creaseMean := creaseSum / float64(creaseN)
	tipMean := tipSum / float64(tipN)
	if creaseMean >= tipMean-0.15 {
		t.Errorf("expected interior crease AO (%v) to be noticeably darker than outer tips (%v)", creaseMean, tipMean)
	}
}

func TestVertexColorCurvature(t *testing.T) {
	// Concave L-shape crease should have curvature < 0.5.
	bConcave := vcolWrapBuilt(vcolMakeLShapeMesh())
	if _, err := BakeVertexColorBuilt(bConcave, VertexColorOptions{Mode: VertexColorCurvature}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(curvature concave): %v", err)
	}
	pConcave := &bConcave.Drawables[0].Parts[0]
	var creaseCurv float64
	var creaseN int
	for i, pos := range pConcave.Mesh.Positions {
		if pos.X < 0.01 && pos.Y < 0.01 {
			creaseCurv += float64(pConcave.VertexColors[i].X)
			creaseN++
		}
	}
	creaseMean := creaseCurv / float64(creaseN)
	if creaseMean >= 0.45 {
		t.Errorf("concave L-crease curvature = %v, want < 0.45", creaseMean)
	}

	// Convex unit cube corners should have curvature > 0.5.
	bConvex := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
	if _, err := BakeVertexColorBuilt(bConvex, VertexColorOptions{Mode: VertexColorCurvature}); err != nil {
		t.Fatalf("BakeVertexColorBuilt(curvature convex): %v", err)
	}
	pConvex := &bConvex.Drawables[0].Parts[0]
	for i, c := range pConvex.VertexColors {
		if c.X <= 0.55 {
			t.Errorf("convex cube vertex %d curvature = %v, want > 0.55", i, c.X)
		}
	}
}

func TestVertexColorIsland(t *testing.T) {
	boxA := vcolMakeBoxMesh(0, 0, 0, 1, 1, 1)
	boxB := vcolMakeBoxMesh(5, 0, 0, 6, 1, 1)
	b := vcolWrapBuilt(boxA, boxB)
	rep, err := BakeVertexColorBuilt(b, VertexColorOptions{Mode: VertexColorIsland})
	if err != nil {
		t.Fatalf("BakeVertexColorBuilt(island): %v", err)
	}
	if rep.Islands != 2 {
		t.Fatalf("islands = %d, want 2", rep.Islands)
	}
	cA := b.Drawables[0].Parts[0].VertexColors[0]
	cB := b.Drawables[0].Parts[1].VertexColors[0]
	if cA == cB {
		t.Errorf("expected distinct island colors, both got %v", cA)
	}
	if math.Abs(float64(cA.W)-0.0) > 1e-4 || math.Abs(float64(cB.W)-1.0) > 1e-4 {
		t.Errorf("expected normalized island A ids 0 and 1, got %v and %v", cA.W, cB.W)
	}
}

func TestVertexColorChannelPacking(t *testing.T) {
	b := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
	// Pass 1: height -> R.
	if _, err := BakeVertexColorBuilt(b, VertexColorOptions{
		Mode:    VertexColorHeight,
		Channel: VertexColorChannelR,
	}); err != nil {
		t.Fatalf("pass 1 height->r: %v", err)
	}
	// Pass 2: slope -> G.
	if _, err := BakeVertexColorBuilt(b, VertexColorOptions{
		Mode:    VertexColorSlope,
		Channel: VertexColorChannelG,
	}); err != nil {
		t.Fatalf("pass 2 slope->g: %v", err)
	}

	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		nm := p.Mesh.Normals[i]
		// R must still match height.
		if math.Abs(float64(c.X)-float64(pos.Y)) > 1e-4 {
			t.Errorf("vert %d: R=%v, want height %v", i, c.X, pos.Y)
		}
		// G must match slope (1 for +Y, 0 for -Y).
		if nm.Y > 0.99 && math.Abs(float64(c.Y)-1.0) > 1e-4 {
			t.Errorf("top vert %d: G=%v, want 1", i, c.Y)
		}
		if nm.Y < -0.99 && math.Abs(float64(c.Y)) > 1e-4 {
			t.Errorf("bottom vert %d: G=%v, want 0", i, c.Y)
		}
		// Unwritten B and A must remain 1.0.
		if math.Abs(float64(c.Z)-1.0) > 1e-4 || math.Abs(float64(c.W)-1.0) > 1e-4 {
			t.Errorf("vert %d: unwritten B,A=(%v,%v), want (1,1)", i, c.Z, c.W)
		}
	}
}

func TestVertexColorGLBRoundTripAndDeterminism(t *testing.T) {
	runOnce := func() []byte {
		b := vcolWrapBuilt(vcolMakeBoxMesh(0, 0, 0, 1, 1, 1))
		if _, err := BakeVertexColorBuilt(b, VertexColorOptions{
			Mode:    VertexColorAO,
			Samples: 16,
		}); err != nil {
			t.Fatalf("BakeVertexColorBuilt: %v", err)
		}
		glb, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatalf("ExportGLB: %v", err)
		}
		return glb
	}

	glb1 := runOnce()
	glb2 := runOnce()
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("GLB output is not byte-deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}

	doc, err := gltf.LoadFS(fstest.MapFS{"baked.glb": {Data: glb1}}, "baked.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("loaded GLB has no mesh primitives")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != len(prim.Positions) || len(prim.Colors0) == 0 {
		t.Fatalf("COLOR_0 count = %d, positions = %d", len(prim.Colors0), len(prim.Positions))
	}
}
