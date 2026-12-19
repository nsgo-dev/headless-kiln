package authormeshcolorbake

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func vbakTestBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}},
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

func vbakTestLCornerMesh() render3d.Mesh {
	var m render3d.Mesh
	addQuad := func(p0, p1, p2, p3, n math3d.Vec3) {
		base := uint32(len(m.Positions))
		m.Positions = append(m.Positions, p0, p1, p2, p3)
		m.Normals = append(m.Normals, n, n, n, n)
		m.UVs = append(m.UVs, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{X: 0, Y: 1})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	// Floor at y=0, x in [0,1], z in [0,1], normal +Y.
	addQuad(
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 1, Y: 0, Z: 1},
		math3d.Vec3{X: 1, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{Y: 1},
	)
	// Wall at x=0, y in [0,1], z in [0,1], normal +X.
	addQuad(
		math3d.Vec3{X: 0, Y: 0, Z: 1},
		math3d.Vec3{X: 0, Y: 0, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 0},
		math3d.Vec3{X: 0, Y: 1, Z: 1},
		math3d.Vec3{X: 1},
	)
	return m
}

func vbakTestFlatGridMesh() render3d.Mesh {
	var m render3d.Mesh
	// 2x2 quads on y=0 plane with a center vertex at (1,0,1).
	for iz := range 3 {
		for ix := range 3 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(ix), Y: 0, Z: float32(iz)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(ix) * 0.5, Y: float32(iz) * 0.5})
		}
	}
	for iz := range 2 {
		for ix := range 2 {
			i0 := uint32(iz*3 + ix)
			i1 := i0 + 1
			i2 := i0 + 3
			i3 := i2 + 1
			m.Indices = append(m.Indices, i0, i2, i3, i0, i3, i1)
		}
	}
	return m
}

func vbakTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("obj")
	_ = layer.AddChild(node)

	parts := make([]scenemodel.Part, len(meshes))
	mat := scenemodel.Material{
		BaseColor: math3d.Vec4{X: 0.8, Y: 0.7, Z: 0.6, W: 1},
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

func vbakTestWriteGLB(t *testing.T, path string, built *scenemodel.Built) {
	t.Helper()
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestVtxBakeModes(t *testing.T) {
	modes := ListVtxBakeModes()
	if len(modes) != 6 {
		t.Fatalf("ListVtxBakeModes len = %d, want 6", len(modes))
	}
	for _, m := range modes {
		got, err := ParseVtxBakeMode(string(m))
		if err != nil || got != m {
			t.Fatalf("ParseVtxBakeMode(%q) = (%q, %v), want (%q, nil)", m, got, err, m)
		}
	}
	if got, err := ParseVtxBakeMode(""); err != nil || got != VtxBakeModeAO {
		t.Fatalf("ParseVtxBakeMode(\"\") = (%q, %v), want (ao, nil)", got, err)
	}
	if _, err := ParseVtxBakeMode("invalid"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestVtxBakeAO(t *testing.T) {
	// Convex box should be fully unoccluded (~1.0).
	boxBuilt := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1))
	boxRep, err := BakeVertexColorsBuilt(boxBuilt, VtxBakeOptions{Mode: VtxBakeModeAO, Samples: 16})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(ao, box): %v", err)
	}
	if boxRep.Vertices != 24 || boxRep.Triangles != 12 || boxRep.Islands != 1 {
		t.Fatalf("unexpected box report: %+v", boxRep)
	}
	if boxRep.MeanRGBA[0] < 0.95 {
		t.Fatalf("convex box mean AO = %v, want >= 0.95", boxRep.MeanRGBA[0])
	}

	// Concave interior L-corner: crease vertices along x=0,y=0 should be darker than outer tips.
	lBuilt := vbakTestWrapBuilt(vbakTestLCornerMesh())
	lRep, err := BakeVertexColorsBuilt(lBuilt, VtxBakeOptions{Mode: VtxBakeModeAO, Samples: 32, Radius: 1.5})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(ao, L-corner): %v", err)
	}
	if lRep.MeanRGBA[0] >= boxRep.MeanRGBA[0] {
		t.Fatalf("L-corner mean AO (%v) should be darker than convex box (%v)", lRep.MeanRGBA[0], boxRep.MeanRGBA[0])
	}

	p := &lBuilt.Drawables[0].Parts[0]
	var creaseSum, tipSum float64
	var creaseN, tipN int
	for i, pos := range p.Mesh.Positions {
		ao := float64(p.VertexColors[i].X)
		if pos.X < 1e-4 && pos.Y < 1e-4 {
			creaseSum += ao
			creaseN++
		} else if pos.X > 0.99 || pos.Y > 0.99 {
			tipSum += ao
			tipN++
		}
	}
	creaseMean := creaseSum / float64(creaseN)
	tipMean := tipSum / float64(tipN)
	if creaseMean >= tipMean-0.1 {
		t.Fatalf("concave crease AO (%v) should be noticeably darker than outer tip AO (%v)", creaseMean, tipMean)
	}
}

func TestVtxBakeCurvature(t *testing.T) {
	// Convex box corners -> > 0.5.
	boxBuilt := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1))
	boxRep, err := BakeVertexColorsBuilt(boxBuilt, VtxBakeOptions{Mode: VtxBakeModeCurvature})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(curvature, box): %v", err)
	}
	if boxRep.MeanRGBA[0] <= 0.6 {
		t.Fatalf("convex box mean curvature = %v, want > 0.6", boxRep.MeanRGBA[0])
	}

	// Flat grid -> exactly 0.5.
	flatBuilt := vbakTestWrapBuilt(vbakTestFlatGridMesh())
	flatRep, err := BakeVertexColorsBuilt(flatBuilt, VtxBakeOptions{Mode: VtxBakeModeCurvature})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(curvature, flat): %v", err)
	}
	if math.Abs(flatRep.MeanRGBA[0]-0.5) > 1e-5 {
		t.Fatalf("flat grid mean curvature = %v, want 0.5", flatRep.MeanRGBA[0])
	}

	// Concave L-corner crease -> < 0.5.
	lBuilt := vbakTestWrapBuilt(vbakTestLCornerMesh())
	if _, err := BakeVertexColorsBuilt(lBuilt, VtxBakeOptions{Mode: VtxBakeModeCurvature}); err != nil {
		t.Fatalf("BakeVertexColorsBuilt(curvature, L-corner): %v", err)
	}
	p := &lBuilt.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		if pos.X < 1e-4 && pos.Y < 1e-4 {
			if c := float64(p.VertexColors[i].X); c >= 0.45 {
				t.Fatalf("concave crease vert %d curvature = %v, want < 0.45", i, c)
			}
		}
	}
}

func TestVtxBakeHeight(t *testing.T) {
	b := vbakTestWrapBuilt(vbakTestBoxMesh(0, -1, 0, 1, 3, 1))
	rep, err := BakeVertexColorsBuilt(b, VtxBakeOptions{Mode: VtxBakeModeHeight})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(height): %v", err)
	}
	if rep.MinRGBA[0] > 1e-5 || math.Abs(rep.MaxRGBA[0]-1.0) > 1e-5 {
		t.Fatalf("height range = [%v, %v], want [0, 1]", rep.MinRGBA[0], rep.MaxRGBA[0])
	}
	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		want := (float64(pos.Y) - (-1.0)) / 4.0
		if math.Abs(float64(p.VertexColors[i].X)-want) > 1e-5 {
			t.Fatalf("vert %d y=%v: got %v, want %v", i, pos.Y, p.VertexColors[i].X, want)
		}
	}

	// Invert flips bottom to 1 and top to 0.
	bInv := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1))
	if _, err := BakeVertexColorsBuilt(bInv, VtxBakeOptions{Mode: VtxBakeModeHeight, Invert: true}); err != nil {
		t.Fatalf("BakeVertexColorsBuilt(height, invert): %v", err)
	}
	pInv := &bInv.Drawables[0].Parts[0]
	for i, pos := range pInv.Mesh.Positions {
		want := 1.0 - float64(pos.Y)
		if math.Abs(float64(pInv.VertexColors[i].X)-want) > 1e-5 {
			t.Fatalf("inverted vert %d y=%v: got %v, want %v", i, pos.Y, pInv.VertexColors[i].X, want)
		}
	}
}

func TestVtxBakeSlope(t *testing.T) {
	b := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1))
	rep, err := BakeVertexColorsBuilt(b, VtxBakeOptions{Mode: VtxBakeModeSlope})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(slope): %v", err)
	}
	if rep.MinRGBA[0] > 1e-5 || math.Abs(rep.MaxRGBA[0]-1.0) > 1e-5 {
		t.Fatalf("slope range = [%v, %v], want [0, 1]", rep.MinRGBA[0], rep.MaxRGBA[0])
	}
	p := &b.Drawables[0].Parts[0]
	for i, nm := range p.Mesh.Normals {
		got := float64(p.VertexColors[i].X)
		want := math.Max(0, float64(nm.Y))
		if math.Abs(got-want) > 1e-5 {
			t.Fatalf("vert %d normal.Y=%v: got %v, want %v", i, nm.Y, got, want)
		}
	}
}

func TestVtxBakeIsland(t *testing.T) {
	c1 := vbakTestBoxMesh(0, 0, 0, 1, 1, 1)
	c2 := vbakTestBoxMesh(5, 0, 0, 6, 1, 1)
	b := vbakTestWrapBuilt(c1, c2)
	rep, err := BakeVertexColorsBuilt(b, VtxBakeOptions{Mode: VtxBakeModeIsland, Seed: 42})
	if err != nil {
		t.Fatalf("BakeVertexColorsBuilt(island): %v", err)
	}
	if rep.Islands != 2 {
		t.Fatalf("Islands = %d, want 2", rep.Islands)
	}

	col1 := b.Drawables[0].Parts[0].VertexColors[0]
	col2 := b.Drawables[0].Parts[1].VertexColors[0]
	for i, c := range b.Drawables[0].Parts[0].VertexColors {
		if c != col1 {
			t.Fatalf("island 0 vert %d color %v != %v", i, c, col1)
		}
	}
	for i, c := range b.Drawables[0].Parts[1].VertexColors {
		if c != col2 {
			t.Fatalf("island 1 vert %d color %v != %v", i, c, col2)
		}
	}
	diff := math.Abs(float64(col1.X-col2.X)) + math.Abs(float64(col1.Y-col2.Y)) + math.Abs(float64(col1.Z-col2.Z))
	if diff < 0.2 {
		t.Fatalf("two disconnected islands have nearly identical colors: %v vs %v", col1, col2)
	}

	// Different seed produces different island colors.
	b2 := vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1), vbakTestBoxMesh(5, 0, 0, 6, 1, 1))
	if _, err := BakeVertexColorsBuilt(b2, VtxBakeOptions{Mode: VtxBakeModeIsland, Seed: 99}); err != nil {
		t.Fatalf("BakeVertexColorsBuilt(island, seed=99): %v", err)
	}
	if b2.Drawables[0].Parts[0].VertexColors[0] == col1 {
		t.Fatalf("expected different seed to change island color")
	}
}

func TestVtxBakePack(t *testing.T) {
	makeBuilt := func() *scenemodel.Built { return vbakTestWrapBuilt(vbakTestLCornerMesh()) }

	bPack := makeBuilt()
	if _, err := BakeVertexColorsBuilt(bPack, VtxBakeOptions{Mode: VtxBakeModePack, Samples: 16, Radius: 1.2}); err != nil {
		t.Fatalf("BakeVertexColorsBuilt(pack): %v", err)
	}
	bAO := makeBuilt()
	_, _ = BakeVertexColorsBuilt(bAO, VtxBakeOptions{Mode: VtxBakeModeAO, Samples: 16, Radius: 1.2})
	bCurv := makeBuilt()
	_, _ = BakeVertexColorsBuilt(bCurv, VtxBakeOptions{Mode: VtxBakeModeCurvature})
	bHeight := makeBuilt()
	_, _ = BakeVertexColorsBuilt(bHeight, VtxBakeOptions{Mode: VtxBakeModeHeight})
	bSlope := makeBuilt()
	_, _ = BakeVertexColorsBuilt(bSlope, VtxBakeOptions{Mode: VtxBakeModeSlope})

	packCols := bPack.Drawables[0].Parts[0].VertexColors
	aoCols := bAO.Drawables[0].Parts[0].VertexColors
	curvCols := bCurv.Drawables[0].Parts[0].VertexColors
	heightCols := bHeight.Drawables[0].Parts[0].VertexColors
	slopeCols := bSlope.Drawables[0].Parts[0].VertexColors

	for i := range packCols {
		if math.Abs(float64(packCols[i].X-aoCols[i].X)) > 1e-6 {
			t.Fatalf("vert %d pack.R (%v) != ao (%v)", i, packCols[i].X, aoCols[i].X)
		}
		if math.Abs(float64(packCols[i].Y-curvCols[i].X)) > 1e-6 {
			t.Fatalf("vert %d pack.G (%v) != curvature (%v)", i, packCols[i].Y, curvCols[i].X)
		}
		if math.Abs(float64(packCols[i].Z-heightCols[i].X)) > 1e-6 {
			t.Fatalf("vert %d pack.B (%v) != height (%v)", i, packCols[i].Z, heightCols[i].X)
		}
		if math.Abs(float64(packCols[i].W-slopeCols[i].X)) > 1e-6 {
			t.Fatalf("vert %d pack.A (%v) != slope (%v)", i, packCols[i].W, slopeCols[i].X)
		}
	}
}

func TestVtxBakeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	vbakTestWriteGLB(t, inPath, vbakTestWrapBuilt(vbakTestBoxMesh(0, 0, 0, 1, 1, 1)))

	opts := VtxBakeOptions{Mode: VtxBakeModePack, Samples: 16, Contrast: 1.2}
	rep1, err := BakeVertexColorsGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BakeVertexColorsGLB run1: %v", err)
	}
	rep2, err := BakeVertexColorsGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BakeVertexColorsGLB run2: %v", err)
	}
	if rep1.Vertices != 24 || rep1.Triangles != 12 || rep1.Islands != 1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.MeanRGBA != rep2.MeanRGBA || rep1.MinRGBA != rep2.MinRGBA || rep1.MaxRGBA != rep2.MaxRGBA {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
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
		t.Fatalf("BakeVertexColorsGLB output is not byte-for-byte deterministic")
	}

	doc, err := gltf.LoadFS(fstest.MapFS{"out.glb": {Data: b1}}, "out.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("no mesh primitives in output GLB")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != 24 {
		t.Fatalf("COLOR_0 len = %d, want 24", len(prim.Colors0))
	}
	if len(prim.Positions) != 24 || len(prim.Normals) != 24 || len(prim.TexCoords0) != 24 {
		t.Fatalf("attributes not preserved: pos=%d norm=%d uv=%d", len(prim.Positions), len(prim.Normals), len(prim.TexCoords0))
	}
	for i, c := range prim.Colors0 {
		for k, v := range [4]float32{c.X, c.Y, c.Z, c.W} {
			if v < 0 || v > 1 || math.IsNaN(float64(v)) {
				t.Fatalf("COLOR_0[%d][%d] = %v out of [0, 1]", i, k, v)
			}
		}
	}
}
