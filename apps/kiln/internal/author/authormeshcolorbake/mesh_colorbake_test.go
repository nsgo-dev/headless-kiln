package authormeshcolorbake

import (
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

func mcbkTestBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
			m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func mcbkTestPlaneMesh(nx, nz int) render3d.Mesh {
	m := render3d.Mesh{}
	for iz := range nz + 1 {
		for ix := range nx + 1 {
			x := float32(ix) / float32(nx) * 2.0
			z := float32(iz) / float32(nz) * 2.0
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: 0, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(ix) / float32(nx), Y: float32(iz) / float32(nz)})
		}
	}
	stride := uint32(nx + 1)
	for iz := range nz {
		for ix := range nx {
			i0 := uint32(iz)*stride + uint32(ix)
			m.Indices = append(m.Indices, i0, i0+stride, i0+1, i0+1, i0+stride, i0+stride+1)
		}
	}
	return m
}

// mcbkTestLCornerMesh builds an L-shaped concave corner: a horizontal floor panel
// on y=0 (x in [0, 2], z in [0, 2]) meeting a vertical wall on x=0 (y in [0, 2], z in [0, 2]).
func mcbkTestLCornerMesh() render3d.Mesh {
	m := render3d.Mesh{}
	// Floor at y=0, normal +Y.
	floorBase := uint32(len(m.Positions))
	floorPts := [4]math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 2},
		{X: 2, Y: 0, Z: 2},
		{X: 2, Y: 0, Z: 0},
	}
	for _, p := range floorPts {
		m.Positions = append(m.Positions, p)
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
	}
	m.Indices = append(m.Indices, floorBase, floorBase+1, floorBase+2, floorBase, floorBase+2, floorBase+3)

	// Vertical wall at x=0, normal +X.
	wallBase := uint32(len(m.Positions))
	wallPts := [4]math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 0, Y: 2, Z: 0},
		{X: 0, Y: 2, Z: 2},
		{X: 0, Y: 0, Z: 2},
	}
	for _, p := range wallPts {
		m.Positions = append(m.Positions, p)
		m.Normals = append(m.Normals, math3d.Vec3{X: 1})
	}
	m.Indices = append(m.Indices, wallBase, wallBase+1, wallBase+2, wallBase, wallBase+2, wallBase+3)

	// Add an interior crease midpoint along (0, 0, 1) and outer exposed point (2, 0, 1)
	// by subdividing both quads into 2x1 strips so the center crease is well-enclosed.
	sub := render3d.Mesh{}
	addGrid := func(posFn func(u, v float32) math3d.Vec3, norm math3d.Vec3) {
		const n = 4
		base := uint32(len(sub.Positions))
		for iv := range n + 1 {
			for iu := range n + 1 {
				u := float32(iu) / float32(n) * 2.0
				v := float32(iv) / float32(n) * 2.0
				sub.Positions = append(sub.Positions, posFn(u, v))
				sub.Normals = append(sub.Normals, norm)
			}
		}
		stride := uint32(n + 1)
		for iv := range n {
			for iu := range n {
				i0 := base + uint32(iv)*stride + uint32(iu)
				sub.Indices = append(sub.Indices, i0, i0+stride, i0+1, i0+1, i0+stride, i0+stride+1)
			}
		}
	}
	addGrid(func(u, v float32) math3d.Vec3 { return math3d.Vec3{X: u, Y: 0, Z: v} }, math3d.Vec3{Y: 1})
	addGrid(func(u, v float32) math3d.Vec3 { return math3d.Vec3{X: 0, Y: u, Z: v} }, math3d.Vec3{X: 1})
	_ = m
	return sub
}

func mcbkTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	_ = root.AddChild(node)
	parts := make([]scenemodel.Part, len(meshes))
	for i, m := range meshes {
		parts[i] = scenemodel.Part{
			Mesh:       m,
			MeshID:     uint32(i),
			MaterialID: 0,
			Material: scenemodel.Material{
				Name:      "mat0",
				BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
				Roughness: 0.5,
			},
		}
	}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mesh",
			Parts:  parts,
		}},
		Meshes:    len(meshes),
		Materials: 1,
	}
}

func TestMeshColorBakeAOConcaveCorner(t *testing.T) {
	b := mcbkTestWrapBuilt(mcbkTestLCornerMesh())
	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "ao"
	opts.Samples = 64
	opts.ColorA = "#000000"
	opts.ColorB = "#FFFFFF"

	rep, err := ColorBakeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt ao: %v", err)
	}
	if rep.Mode != "ao" || rep.Samples != 64 || rep.PrimitivesProcessed != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	p := &b.Drawables[0].Parts[0]
	var creaseSum, exposedSum float64
	var creaseCount, exposedCount int
	for i, pos := range p.Mesh.Positions {
		val := float64(p.VertexColors[i].X)
		if math.Abs(float64(pos.X)) < 1e-4 && math.Abs(float64(pos.Y)) < 1e-4 {
			creaseSum += val
			creaseCount++
		}
		if math.Abs(float64(pos.X)-2.0) < 1e-4 && math.Abs(float64(pos.Y)) < 1e-4 {
			exposedSum += val
			exposedCount++
		}
	}
	if creaseCount == 0 || exposedCount == 0 {
		t.Fatalf("missing crease (%d) or exposed (%d) vertices", creaseCount, exposedCount)
	}
	creaseMean := creaseSum / float64(creaseCount)
	exposedMean := exposedSum / float64(exposedCount)
	if !(creaseMean < exposedMean-0.1) {
		t.Fatalf("expected inner crease AO (%.4f) strictly lower than outer exposed AO (%.4f)", creaseMean, exposedMean)
	}
}

func TestMeshColorBakeHeightGradient(t *testing.T) {
	b := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 2, 1))
	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "height"
	opts.ColorA = "#102030"
	opts.ColorB = "#A0B0C0"

	rep, err := ColorBakeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt height: %v", err)
	}
	if math.Abs(rep.MinValue-0) > 1e-5 || math.Abs(rep.MaxValue-1) > 1e-5 {
		t.Fatalf("height min/max = (%.4f, %.4f), want (0, 1)", rep.MinValue, rep.MaxValue)
	}

	colA, _ := mcbkParseHexRGB(opts.ColorA)
	colB, _ := mcbkParseHexRGB(opts.ColorB)
	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		if pos.Y < 0.01 {
			if math.Abs(float64(c.X)-colA[0]) > 1e-4 || math.Abs(float64(c.Y)-colA[1]) > 1e-4 || math.Abs(float64(c.Z)-colA[2]) > 1e-4 {
				t.Fatalf("bottom v[%d] = %v, want %v", i, c, colA)
			}
		} else if pos.Y > 1.99 {
			if math.Abs(float64(c.X)-colB[0]) > 1e-4 || math.Abs(float64(c.Y)-colB[1]) > 1e-4 || math.Abs(float64(c.Z)-colB[2]) > 1e-4 {
				t.Fatalf("top v[%d] = %v, want %v", i, c, colB)
			}
		}
	}
}

func TestMeshColorBakeSlopeMask(t *testing.T) {
	b := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 1, 1))
	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "slope"
	opts.ColorA = "#000000"
	opts.ColorB = "#FFFFFF"

	rep, err := ColorBakeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt slope: %v", err)
	}
	if math.Abs(rep.MinValue-0) > 1e-5 || math.Abs(rep.MaxValue-1) > 1e-5 {
		t.Fatalf("slope min/max = (%.4f, %.4f), want (0, 1)", rep.MinValue, rep.MaxValue)
	}

	p := &b.Drawables[0].Parts[0]
	for i, nm := range p.Mesh.Normals {
		got := float64(p.VertexColors[i].X)
		if nm.Y > 0.99 {
			if math.Abs(got-1.0) > 1e-5 {
				t.Fatalf("top face v[%d] slope = %v, want 1.0", i, got)
			}
		} else {
			if math.Abs(got-0.0) > 1e-5 {
				t.Fatalf("side/bottom face v[%d] normal=%v slope = %v, want 0.0", i, nm, got)
			}
		}
	}
}

func TestMeshColorBakeCurvatureCubeVsPlane(t *testing.T) {
	planeBuilt := mcbkTestWrapBuilt(mcbkTestPlaneMesh(4, 4))
	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "curvature"
	opts.ColorA = "#000000"
	opts.ColorB = "#FFFFFF"

	planeRep, err := ColorBakeMeshBuilt(planeBuilt, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt curvature plane: %v", err)
	}
	if math.Abs(planeRep.MeanValue-0.5) > 1e-5 || math.Abs(planeRep.MinValue-0.5) > 1e-5 || math.Abs(planeRep.MaxValue-0.5) > 1e-5 {
		t.Fatalf("flat plane curvature = min %.4f max %.4f mean %.4f, want 0.5", planeRep.MinValue, planeRep.MaxValue, planeRep.MeanValue)
	}

	cubeBuilt := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 1, 1))
	cubeRep, err := ColorBakeMeshBuilt(cubeBuilt, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt curvature cube: %v", err)
	}
	if !(cubeRep.MeanValue > 0.6) {
		t.Fatalf("expected convex cube curvature mean > 0.6, got %.4f", cubeRep.MeanValue)
	}
}

func TestMeshColorBakeAOHeightInvertAndMix(t *testing.T) {
	b1 := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 2, 1))
	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "ao-height"
	opts.Samples = 16
	opts.ColorA = "#000000"
	opts.ColorB = "#FFFFFF"

	rep1, err := ColorBakeMeshBuilt(b1, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt ao-height: %v", err)
	}
	if rep1.MinValue > 0.01 || rep1.MaxValue < 0.9 {
		t.Fatalf("unexpected ao-height range: min=%.4f max=%.4f", rep1.MinValue, rep1.MaxValue)
	}

	b2 := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 2, 1))
	invOpts := opts
	invOpts.Invert = true
	rep2, err := ColorBakeMeshBuilt(b2, invOpts)
	if err != nil {
		t.Fatalf("ColorBakeMeshBuilt ao-height invert: %v", err)
	}
	if math.Abs((rep1.MeanValue+rep2.MeanValue)-1.0) > 1e-5 {
		t.Fatalf("invert mean mismatch: %.5f + %.5f != 1.0", rep1.MeanValue, rep2.MeanValue)
	}

	// Test Mix blending with existing COLOR_0.
	b3 := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 2, 1))
	p3 := &b3.Drawables[0].Parts[0]
	n := len(p3.Mesh.Positions)
	p3.VertexColors = make([]math3d.Vec4, n)
	for i := range n {
		p3.VertexColors[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
	}
	mixOpts := DefaultMeshColorBakeOptions()
	mixOpts.Mode = "height"
	mixOpts.ColorA = "#000000"
	mixOpts.ColorB = "#0000FF"
	mixOpts.Mix = 0.5
	mixOpts.MixSet = true
	if _, err := ColorBakeMeshBuilt(b3, mixOpts); err != nil {
		t.Fatalf("ColorBakeMeshBuilt mix: %v", err)
	}
	for i, pos := range p3.Mesh.Positions {
		if pos.Y > 1.99 {
			c := p3.VertexColors[i]
			if math.Abs(float64(c.X)-0.5) > 1e-4 || math.Abs(float64(c.Z)-0.5) > 1e-4 {
				t.Fatalf("mix top v[%d] = %v, want ~(0.5, 0, 0.5, 1)", i, c)
			}
		}
	}
}

func TestMeshColorBakeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 2, 1))
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write in.glb: %v", err)
	}

	opts := DefaultMeshColorBakeOptions()
	opts.Mode = "ao"
	opts.Samples = 24
	opts.Contrast = 1.5

	rep1, err := ColorBakeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshGLB run 1: %v", err)
	}
	rep2, err := ColorBakeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("ColorBakeMeshGLB run 2: %v", err)
	}
	if rep1.MinValue != rep2.MinValue || rep1.MaxValue != rep2.MaxValue || rep1.MeanValue != rep2.MeanValue {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	bytes1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	bytes2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if len(bytes1) != len(bytes2) {
		t.Fatalf("non-deterministic GLB byte length: %d vs %d", len(bytes1), len(bytes2))
	}
	for i := range bytes1 {
		if bytes1[i] != bytes2[i] {
			t.Fatalf("non-deterministic GLB byte at offset %d", i)
		}
	}

	doc, err := gltf.Load(bytes1, nil)
	if err != nil {
		t.Fatalf("gltf.Load out1: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected mesh/primitive count: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 24 || len(prim.Normals) != 24 || len(prim.TexCoords0) != 24 || len(prim.Colors0) != 24 {
		t.Fatalf("attribute counts pos=%d norm=%d uv=%d col=%d, want 24",
			len(prim.Positions), len(prim.Normals), len(prim.TexCoords0), len(prim.Colors0))
	}
	for i, c := range prim.Colors0 {
		for k, v := range [4]float32{c.X, c.Y, c.Z, c.W} {
			if v < 0 || v > 1 {
				t.Fatalf("COLOR_0[%d][%d] = %v out of [0, 1]", i, k, v)
			}
		}
	}
}

func TestMeshColorBakeValidationErrors(t *testing.T) {
	b := mcbkTestWrapBuilt(mcbkTestBoxMesh(0, 0, 0, 1, 1, 1))

	if _, err := ColorBakeMeshBuilt(nil, DefaultMeshColorBakeOptions()); err == nil {
		t.Fatal("expected error for nil built")
	}

	cases := []struct {
		name string
		edit func(*MeshColorBakeOptions)
	}{
		{"bad mode", func(o *MeshColorBakeOptions) { o.Mode = "bogus" }},
		{"samples too low", func(o *MeshColorBakeOptions) { o.Samples = 4 }},
		{"samples too high", func(o *MeshColorBakeOptions) { o.Samples = 256 }},
		{"negative radius", func(o *MeshColorBakeOptions) { o.Radius = -0.5 }},
		{"contrast too low", func(o *MeshColorBakeOptions) { o.Contrast = 0.05 }},
		{"contrast too high", func(o *MeshColorBakeOptions) { o.Contrast = 10.0 }},
		{"bad color-a", func(o *MeshColorBakeOptions) { o.ColorA = "#12345" }},
		{"bad color-b", func(o *MeshColorBakeOptions) { o.ColorB = "ZZZZZZ" }},
		{"mix negative", func(o *MeshColorBakeOptions) { o.Mix = -0.1; o.MixSet = true }},
		{"mix above 1", func(o *MeshColorBakeOptions) { o.Mix = 1.2; o.MixSet = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshColorBakeOptions()
			tc.edit(&opts)
			if _, err := ColorBakeMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := ColorBakeMeshGLB("", "out.glb", DefaultMeshColorBakeOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ColorBakeMeshGLB("in.glb", "", DefaultMeshColorBakeOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
