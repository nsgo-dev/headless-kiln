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

func vcolPaintTestBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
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

func vcolPaintTestGridMesh(nx, nz int) render3d.Mesh {
	m := render3d.Mesh{}
	for iz := range nz + 1 {
		for ix := range nx + 1 {
			x := float32(ix)/float32(nx)*2.0 - 1.0
			z := float32(iz)/float32(nz)*2.0 - 1.0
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

func vcolPaintTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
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
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts:  parts,
			},
		},
		Meshes:    len(meshes),
		Materials: 1,
	}
}

func TestVtxColorHeightAndAxis(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestBoxMesh(0, 0, 0, 2, 4, 6))
	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeHeight
	opts.Axis = VtxColorAxisY

	rep, err := PaintVtxColorBuilt(b, opts)
	if err != nil {
		t.Fatalf("PaintVtxColorBuilt height: %v", err)
	}
	if rep.Vertices != 24 || rep.Primitives != 1 {
		t.Fatalf("report counts = (%d, %d), want (24, 1)", rep.Vertices, rep.Primitives)
	}
	if math.Abs(rep.MinRGBA[0]-0) > 1e-5 || math.Abs(rep.MaxRGBA[0]-1) > 1e-5 {
		t.Fatalf("height min/max R = (%v, %v), want (0, 1)", rep.MinRGBA[0], rep.MaxRGBA[0])
	}

	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		want := float64(pos.Y) / 4.0
		got := float64(p.VertexColors[i].X)
		if math.Abs(got-want) > 1e-5 {
			t.Fatalf("v[%d] y=%v: got %v, want %v", i, pos.Y, got, want)
		}
	}

	// Test X axis with invert and power=2.
	opts.Axis = VtxColorAxisX
	opts.Invert = true
	opts.Power = 2.0
	if _, err := PaintVtxColorBuilt(b, opts); err != nil {
		t.Fatalf("PaintVtxColorBuilt x invert power: %v", err)
	}
	for i, pos := range p.Mesh.Positions {
		tVal := 1.0 - float64(pos.X)/2.0
		want := tVal * tVal
		got := float64(p.VertexColors[i].X)
		if math.Abs(got-want) > 1e-5 {
			t.Fatalf("x-axis v[%d] x=%v: got %v, want %v", i, pos.X, got, want)
		}
	}
}

func TestVtxColorRadial(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestGridMesh(4, 4))
	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeRadial
	opts.Axis = VtxColorAxisY

	rep, err := PaintVtxColorBuilt(b, opts)
	if err != nil {
		t.Fatalf("PaintVtxColorBuilt radial: %v", err)
	}
	if math.Abs(rep.MinRGBA[0]-0) > 1e-5 || math.Abs(rep.MaxRGBA[0]-1) > 1e-5 {
		t.Fatalf("radial min/max = (%v, %v), want (0, 1)", rep.MinRGBA[0], rep.MaxRGBA[0])
	}
	p := &b.Drawables[0].Parts[0]
	// Center vertex (ix=2, iz=2 -> index 12) must have t=0.
	if p.VertexColors[12].X > 1e-5 {
		t.Fatalf("center radial = %v, want 0", p.VertexColors[12].X)
	}
	// Corner vertex (ix=0, iz=0 -> index 0) must have t=1.
	if math.Abs(float64(p.VertexColors[0].X)-1.0) > 1e-5 {
		t.Fatalf("corner radial = %v, want 1", p.VertexColors[0].X)
	}
}

func TestVtxColorSlope(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestBoxMesh(-1, -1, -1, 1, 1, 1))
	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeSlope
	opts.Axis = VtxColorAxisY

	if _, err := PaintVtxColorBuilt(b, opts); err != nil {
		t.Fatalf("PaintVtxColorBuilt slope: %v", err)
	}
	p := &b.Drawables[0].Parts[0]
	for i, n := range p.Mesh.Normals {
		got := float64(p.VertexColors[i].X)
		want := 0.0
		if n.Y > 0.5 {
			want = 1.0
		}
		if math.Abs(got-want) > 1e-5 {
			t.Fatalf("slope v[%d] normal=%v: got %v, want %v", i, n, got, want)
		}
	}
}

func TestVtxColorNoiseDeterministicAndSeed(t *testing.T) {
	b1 := vcolPaintTestWrapBuilt(vcolPaintTestGridMesh(6, 6))
	b2 := vcolPaintTestWrapBuilt(vcolPaintTestGridMesh(6, 6))
	b3 := vcolPaintTestWrapBuilt(vcolPaintTestGridMesh(6, 6))

	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeNoise
	opts.Scale = 2.5
	opts.Seed = 42

	if _, err := PaintVtxColorBuilt(b1, opts); err != nil {
		t.Fatalf("noise run 1: %v", err)
	}
	if _, err := PaintVtxColorBuilt(b2, opts); err != nil {
		t.Fatalf("noise run 2: %v", err)
	}
	opts.Seed = 99
	if _, err := PaintVtxColorBuilt(b3, opts); err != nil {
		t.Fatalf("noise run 3: %v", err)
	}

	c1 := b1.Drawables[0].Parts[0].VertexColors
	c2 := b2.Drawables[0].Parts[0].VertexColors
	c3 := b3.Drawables[0].Parts[0].VertexColors

	diffSeed := 0
	for i := range c1 {
		if c1[i] != c2[i] {
			t.Fatalf("noise not deterministic at v[%d]: %v vs %v", i, c1[i], c2[i])
		}
		if math.Abs(float64(c1[i].X-c3[i].X)) > 1e-4 {
			diffSeed++
		}
	}
	if diffSeed == 0 {
		t.Fatal("different noise seeds produced identical colors")
	}
}

func TestVtxColorSolidAndChecker(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestGridMesh(4, 4))
	colB, err := ParseVtxColorHex("#336699cc")
	if err != nil {
		t.Fatalf("ParseVtxColorHex: %v", err)
	}
	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeSolid
	opts.ColorB = colB
	opts.ColorBSet = true

	if _, err := PaintVtxColorBuilt(b, opts); err != nil {
		t.Fatalf("solid: %v", err)
	}
	for i, c := range b.Drawables[0].Parts[0].VertexColors {
		if math.Abs(float64(c.X)-colB[0]) > 1e-4 ||
			math.Abs(float64(c.Y)-colB[1]) > 1e-4 ||
			math.Abs(float64(c.Z)-colB[2]) > 1e-4 ||
			math.Abs(float64(c.W)-colB[3]) > 1e-4 {
			t.Fatalf("solid v[%d] = %v, want %v", i, c, colB)
		}
	}

	optsChk := DefaultVtxColorOptions()
	optsChk.Mode = VtxColorModeChecker
	optsChk.Scale = 2.0
	rep, err := PaintVtxColorBuilt(b, optsChk)
	if err != nil {
		t.Fatalf("checker: %v", err)
	}
	if rep.MinRGBA[0] > 1e-5 || rep.MaxRGBA[0] < 1-1e-5 {
		t.Fatalf("checker should produce both 0 and 1, got min=%v max=%v", rep.MinRGBA[0], rep.MaxRGBA[0])
	}
}

func TestVtxColorChannelPackingAndBlending(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestBoxMesh(0, 0, 0, 1, 2, 1))

	// Pass 1: height into R.
	oR := DefaultVtxColorOptions()
	oR.Mode = VtxColorModeHeight
	oR.Channel = VtxColorChannelR
	if _, err := PaintVtxColorBuilt(b, oR); err != nil {
		t.Fatalf("pass R: %v", err)
	}

	// Pass 2: slope into G (must preserve R).
	oG := DefaultVtxColorOptions()
	oG.Mode = VtxColorModeSlope
	oG.Channel = VtxColorChannelG
	if _, err := PaintVtxColorBuilt(b, oG); err != nil {
		t.Fatalf("pass G: %v", err)
	}

	// Pass 3: solid 0.25 into B using color-b.
	oB := DefaultVtxColorOptions()
	oB.Mode = VtxColorModeSolid
	oB.Channel = VtxColorChannelB
	oB.ColorB = [4]float64{0.25, 0.25, 0.25, 1}
	oB.ColorBSet = true
	if _, err := PaintVtxColorBuilt(b, oB); err != nil {
		t.Fatalf("pass B: %v", err)
	}

	// Pass 4: height into A (must preserve R, G, B).
	oA := DefaultVtxColorOptions()
	oA.Mode = VtxColorModeHeight
	oA.Channel = VtxColorChannelA
	oA.Invert = true
	if _, err := PaintVtxColorBuilt(b, oA); err != nil {
		t.Fatalf("pass A: %v", err)
	}

	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		wantR := float64(pos.Y) / 2.0
		wantG := 0.0
		if p.Mesh.Normals[i].Y > 0.5 {
			wantG = 1.0
		}
		wantB := 0.25
		wantA := 1.0 - wantR
		if math.Abs(float64(c.X)-wantR) > 1e-5 ||
			math.Abs(float64(c.Y)-wantG) > 1e-5 ||
			math.Abs(float64(c.Z)-wantB) > 1e-5 ||
			math.Abs(float64(c.W)-wantA) > 1e-5 {
			t.Fatalf("v[%d] = %v, want (%v,%v,%v,%v)", i, c, wantR, wantG, wantB, wantA)
		}
	}

	// Multiply blend with opacity 0.5 on B channel: base 0.25, src 0.5 -> lerp(0.25, 0.125, 0.5) = 0.1875.
	oMul := DefaultVtxColorOptions()
	oMul.Mode = VtxColorModeSolid
	oMul.Channel = VtxColorChannelB
	oMul.Blend = VtxColorBlendMultiply
	oMul.Opacity = 0.5
	oMul.OpacitySet = true
	oMul.ColorB = [4]float64{0.5, 0.5, 0.5, 1}
	oMul.ColorBSet = true
	if _, err := PaintVtxColorBuilt(b, oMul); err != nil {
		t.Fatalf("multiply blend: %v", err)
	}
	if math.Abs(float64(p.VertexColors[0].Z)-0.1875) > 1e-5 {
		t.Fatalf("multiply B = %v, want 0.1875", p.VertexColors[0].Z)
	}

	// Add blend on B channel: 0.1875 + 0.5*0.5 = 0.4375.
	oAdd := oMul
	oAdd.Blend = VtxColorBlendAdd
	if _, err := PaintVtxColorBuilt(b, oAdd); err != nil {
		t.Fatalf("add blend: %v", err)
	}
	if math.Abs(float64(p.VertexColors[0].Z)-0.4375) > 1e-5 {
		t.Fatalf("add B = %v, want 0.4375", p.VertexColors[0].Z)
	}

	// Lerp blend on B channel: lerp(0.4375, 1.0, 0.5) = 0.71875.
	oLerp := DefaultVtxColorOptions()
	oLerp.Mode = VtxColorModeSolid
	oLerp.Channel = VtxColorChannelB
	oLerp.Blend = VtxColorBlendLerp
	oLerp.Opacity = 0.5
	oLerp.OpacitySet = true
	if _, err := PaintVtxColorBuilt(b, oLerp); err != nil {
		t.Fatalf("lerp blend: %v", err)
	}
	if math.Abs(float64(p.VertexColors[0].Z)-0.71875) > 1e-5 {
		t.Fatalf("lerp B = %v, want 0.71875", p.VertexColors[0].Z)
	}
}

func TestVtxColorGLBRoundTripPreservesAttributes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")

	b := vcolPaintTestWrapBuilt(vcolPaintTestBoxMesh(0, 0, 0, 1, 2, 1))
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glbBytes, 0o644); err != nil {
		t.Fatalf("write in.glb: %v", err)
	}

	opts := DefaultVtxColorOptions()
	opts.Mode = VtxColorModeHeight
	opts.ColorA = [4]float64{0.1, 0.2, 0.3, 1}
	opts.ColorASet = true
	opts.ColorB = [4]float64{0.9, 0.8, 0.7, 1}
	opts.ColorBSet = true

	rep, err := PaintVtxColorGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("PaintVtxColorGLB: %v", err)
	}
	if rep.Output != outPath || rep.Vertices != 24 || rep.Primitives != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out.glb: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load out.glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected mesh/primitive counts: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Positions) != 24 || len(prim.Normals) != 24 || len(prim.TexCoords0) != 24 || len(prim.Colors0) != 24 {
		t.Fatalf("attribute counts pos=%d norm=%d uv=%d col=%d, want 24",
			len(prim.Positions), len(prim.Normals), len(prim.TexCoords0), len(prim.Colors0))
	}
	for i, c := range prim.Colors0 {
		for k, v := range [4]float32{c.X, c.Y, c.Z, c.W} {
			if v < 0 || v > 1 {
				t.Fatalf("COLOR_0[%d][%d] = %v out of [0,1]", i, k, v)
			}
		}
	}
}

func TestVtxColorValidationErrors(t *testing.T) {
	b := vcolPaintTestWrapBuilt(vcolPaintTestBoxMesh(0, 0, 0, 1, 1, 1))
	if _, err := PaintVtxColorBuilt(nil, DefaultVtxColorOptions()); err == nil {
		t.Fatal("expected error for nil built")
	}
	if _, err := ParseVtxColorMode("bogus"); err == nil {
		t.Fatal("expected error for bogus mode")
	}
	if _, err := ParseVtxColorChannel("xyz"); err == nil {
		t.Fatal("expected error for bogus channel")
	}
	if _, err := ParseVtxColorBlend("overlay"); err == nil {
		t.Fatal("expected error for bogus blend")
	}
	if _, err := ParseVtxColorAxis("w"); err == nil {
		t.Fatal("expected error for bogus axis")
	}
	if _, err := ParseVtxColorHex("#12345"); err == nil {
		t.Fatal("expected error for invalid hex")
	}
	bad := DefaultVtxColorOptions()
	bad.Opacity = 1.5
	if _, err := PaintVtxColorBuilt(b, bad); err == nil {
		t.Fatal("expected error for opacity > 1")
	}
	bad = DefaultVtxColorOptions()
	bad.Power = -1
	if _, err := PaintVtxColorBuilt(b, bad); err == nil {
		t.Fatal("expected error for power <= 0")
	}
	if _, err := PaintVtxColorGLB("", "out.glb", DefaultVtxColorOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
}
