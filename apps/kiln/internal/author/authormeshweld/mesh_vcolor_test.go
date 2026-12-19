package authormeshweld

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

func mvclTestBoxMesh(x0, y0, z0, x1, y1, z1 float32) render3d.Mesh {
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
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func mvclTestWrapBuilt(meshes ...render3d.Mesh) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	_ = root.AddChild(node)
	parts := make([]scenemodel.Part, len(meshes))
	for i, m := range meshes {
		parts[i] = scenemodel.Part{
			Mesh:       m,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material: scenemodel.Material{
				Name:      "mat",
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
		Materials: len(meshes),
	}
}

func mvclNear(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestMeshVColorSolidSRGBToLinear(t *testing.T) {
	b := mvclTestWrapBuilt(mvclTestBoxMesh(0, 0, 0, 1, 1, 1))
	opts := DefaultMeshVColorOptions()
	opts.Mode = "solid"
	opts.ColorA = "#8040ff80"

	rep, err := EditMeshVColorBuilt(b, opts)
	if err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}
	if rep.Vertices != 24 || rep.Triangles != 12 || rep.Mode != "solid" || rep.Blend != "replace" || rep.Channels != "rgba" {
		t.Fatalf("unexpected report: %+v", rep)
	}

	wantR := mvclSRGBToLinear(float64(0x80) / 255.0)
	wantG := mvclSRGBToLinear(float64(0x40) / 255.0)
	wantB := mvclSRGBToLinear(float64(0xff) / 255.0)
	wantA := float64(0x80) / 255.0

	vc := b.Drawables[0].Parts[0].VertexColors
	if len(vc) != 24 {
		t.Fatalf("got %d vertex colors, want 24", len(vc))
	}
	for i, c := range vc {
		if !mvclNear(float64(c.X), wantR, 1e-5) ||
			!mvclNear(float64(c.Y), wantG, 1e-5) ||
			!mvclNear(float64(c.Z), wantB, 1e-5) ||
			!mvclNear(float64(c.W), wantA, 1e-5) {
			t.Fatalf("vertex %d color = %v, want (%v, %v, %v, %v)", i, c, wantR, wantG, wantB, wantA)
		}
	}
	if !mvclNear(rep.MeanRGBA[0], wantR, 1e-5) || !mvclNear(rep.MeanRGBA[3], wantA, 1e-5) {
		t.Fatalf("unexpected MeanRGBA: %+v", rep.MeanRGBA)
	}
}

func TestMeshVColorGradientY(t *testing.T) {
	b := mvclTestWrapBuilt(mvclTestBoxMesh(0, 0, 0, 1, 2, 1))
	opts := DefaultMeshVColorOptions()
	opts.Mode = "gradient"
	opts.Axis = "y"
	opts.ColorA = "#ff0000"
	opts.ColorB = "#0000ff"
	opts.Power = 2.0

	if _, err := EditMeshVColorBuilt(b, opts); err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}

	p := &b.Drawables[0].Parts[0]
	for i, pos := range p.Mesh.Positions {
		c := p.VertexColors[i]
		if pos.Y < 0.01 {
			if !mvclNear(float64(c.X), 1, 1e-5) || !mvclNear(float64(c.Z), 0, 1e-5) {
				t.Fatalf("bottom vertex %d got %v, want red", i, c)
			}
		} else if pos.Y > 1.99 {
			if !mvclNear(float64(c.X), 0, 1e-5) || !mvclNear(float64(c.Z), 1, 1e-5) {
				t.Fatalf("top vertex %d got %v, want blue", i, c)
			}
		}
	}
}

func TestMeshVColorRadial(t *testing.T) {
	// Mesh with a vertex at the bbox center (0,0,0) and corners at (+-1, +-1, +-1).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: -1, Y: -1, Z: -1},
			{X: 1, Y: 1, Z: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	b := mvclTestWrapBuilt(m)
	opts := DefaultMeshVColorOptions()
	opts.Mode = "radial"
	opts.ColorA = "#00ff00"
	opts.ColorB = "#0000ff"

	if _, err := EditMeshVColorBuilt(b, opts); err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}

	vc := b.Drawables[0].Parts[0].VertexColors
	// Center vertex -> ColorA (green).
	if !mvclNear(float64(vc[0].Y), 1, 1e-5) || !mvclNear(float64(vc[0].Z), 0, 1e-5) {
		t.Fatalf("center vertex got %v, want green", vc[0])
	}
	// Corner vertices -> ColorB (blue).
	for _, idx := range []int{1, 2} {
		if !mvclNear(float64(vc[idx].Y), 0, 1e-5) || !mvclNear(float64(vc[idx].Z), 1, 1e-5) {
			t.Fatalf("corner vertex %d got %v, want blue", idx, vc[idx])
		}
	}
}

func TestMeshVColorMaterialID(t *testing.T) {
	b := mvclTestWrapBuilt(
		mvclTestBoxMesh(0, 0, 0, 1, 1, 1),
		mvclTestBoxMesh(2, 0, 0, 3, 1, 1),
	)
	opts := DefaultMeshVColorOptions()
	opts.Mode = "material-id"

	if _, err := EditMeshVColorBuilt(b, opts); err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}

	c0 := b.Drawables[0].Parts[0].VertexColors[0]
	c1 := b.Drawables[0].Parts[1].VertexColors[0]
	dist := math.Abs(float64(c0.X-c1.X)) + math.Abs(float64(c0.Y-c1.Y)) + math.Abs(float64(c0.Z-c1.Z))
	if dist < 0.3 {
		t.Fatalf("expected distinct material-id colors for 2 submeshes, got c0=%v c1=%v", c0, c1)
	}
	// Every vertex within submesh 0 shares the same color.
	for i, c := range b.Drawables[0].Parts[0].VertexColors {
		if c != c0 {
			t.Fatalf("submesh 0 vertex %d color %v != %v", i, c, c0)
		}
	}
}

func TestMeshVColorInvert(t *testing.T) {
	m := mvclTestBoxMesh(0, 0, 0, 1, 1, 1)
	initCol := math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.9, W: 0.4}
	vc := make([]math3d.Vec4, len(m.Positions))
	for i := range vc {
		vc[i] = initCol
	}
	b := mvclTestWrapBuilt(m)
	b.Drawables[0].Parts[0].VertexColors = vc
	b.Drawables[0].Parts[0].Mesh.LinearColors = vc

	opts := DefaultMeshVColorOptions()
	opts.Mode = "invert"
	if _, err := EditMeshVColorBuilt(b, opts); err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}
	got := b.Drawables[0].Parts[0].VertexColors[0]
	if !mvclNear(float64(got.X), 0.8, 1e-5) ||
		!mvclNear(float64(got.Y), 0.4, 1e-5) ||
		!mvclNear(float64(got.Z), 0.1, 1e-5) ||
		!mvclNear(float64(got.W), 0.4, 1e-5) {
		t.Fatalf("invert got %v, want (0.8, 0.4, 0.1, 0.4)", got)
	}
}

func TestMeshVColorChannelMaskOnlyRed(t *testing.T) {
	m := mvclTestBoxMesh(0, 0, 0, 1, 1, 1)
	initCol := math3d.Vec4{X: 0.1, Y: 0.45, Z: 0.75, W: 0.35}
	vc := make([]math3d.Vec4, len(m.Positions))
	for i := range vc {
		vc[i] = initCol
	}
	b := mvclTestWrapBuilt(m)
	b.Drawables[0].Parts[0].VertexColors = vc
	b.Drawables[0].Parts[0].Mesh.LinearColors = vc

	opts := DefaultMeshVColorOptions()
	opts.Mode = "solid"
	opts.ColorA = "#ffffff"
	opts.Channels = "r"

	rep, err := EditMeshVColorBuilt(b, opts)
	if err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}
	if rep.Channels != "r" {
		t.Fatalf("got channels %q, want %q", rep.Channels, "r")
	}

	got := b.Drawables[0].Parts[0].VertexColors[0]
	if !mvclNear(float64(got.X), 1.0, 1e-5) ||
		!mvclNear(float64(got.Y), 0.45, 1e-5) ||
		!mvclNear(float64(got.Z), 0.75, 1e-5) ||
		!mvclNear(float64(got.W), 0.35, 1e-5) {
		t.Fatalf("channel mask r got %v, want (1.0, 0.45, 0.75, 0.35)", got)
	}
}

func TestMeshVColorBlendMultiply(t *testing.T) {
	m := mvclTestBoxMesh(0, 0, 0, 1, 1, 1)
	initCol := math3d.Vec4{X: 0.5, Y: 0.8, Z: 0.6, W: 0.9}
	vc := make([]math3d.Vec4, len(m.Positions))
	for i := range vc {
		vc[i] = initCol
	}
	b := mvclTestWrapBuilt(m)
	b.Drawables[0].Parts[0].VertexColors = vc
	b.Drawables[0].Parts[0].Mesh.LinearColors = vc

	opts := DefaultMeshVColorOptions()
	opts.Mode = "solid"
	opts.Blend = "multiply"
	opts.ColorA = "#ff8000" // linear R=1, G=mvclSRGBToLinear(128/255), B=0, A=1

	if _, err := EditMeshVColorBuilt(b, opts); err != nil {
		t.Fatalf("EditMeshVColorBuilt: %v", err)
	}
	linG := mvclSRGBToLinear(float64(0x80) / 255.0)
	got := b.Drawables[0].Parts[0].VertexColors[0]
	if !mvclNear(float64(got.X), 0.5, 1e-5) ||
		!mvclNear(float64(got.Y), 0.8*linG, 1e-5) ||
		!mvclNear(float64(got.Z), 0.0, 1e-5) ||
		!mvclNear(float64(got.W), 0.9, 1e-5) {
		t.Fatalf("multiply got %v, want (0.5, %v, 0, 0.9)", got, 0.8*linG)
	}
}

func TestMeshVColorGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	b := mvclTestWrapBuilt(mvclTestBoxMesh(0, 0, 0, 1, 1, 1))
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	opts := DefaultMeshVColorOptions()
	opts.Mode = "gradient"
	opts.Axis = "y"
	opts.ColorA = "#ff0000"
	opts.ColorB = "#00ff00"

	rep1, err := EditMeshVColorGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("EditMeshVColorGLB 1: %v", err)
	}
	rep2, err := EditMeshVColorGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("EditMeshVColorGLB 2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("ReadFile out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("ReadFile out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output")
	}
	if rep1.MeanRGBA != rep2.MeanRGBA || rep1.Vertices != 24 || rep1.Triangles != 12 {
		t.Fatalf("unexpected reports: rep1=%+v rep2=%+v", rep1, rep2)
	}

	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected gltf meshes: %d", len(gdoc.Meshes))
	}
	prim := gdoc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != 24 {
		t.Fatalf("got %d COLOR_0 entries, want 24", len(prim.Colors0))
	}
}

func TestMeshVColorInvalidOptions(t *testing.T) {
	b := mvclTestWrapBuilt(mvclTestBoxMesh(0, 0, 0, 1, 1, 1))

	if _, err := EditMeshVColorBuilt(nil, DefaultMeshVColorOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	if _, err := EditMeshVColorGLB("", "out.glb", DefaultMeshVColorOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := EditMeshVColorGLB("in.glb", "", DefaultMeshVColorOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}

	badOpts := []MeshVColorOptions{
		{Mode: "bogus"},
		{Mode: "solid", Blend: "screen"},
		{Mode: "gradient", Axis: "w"},
		{Mode: "solid", ColorA: "#12345"},
		{Mode: "solid", ColorB: "zzzzzz"},
		{Mode: "gradient", Power: -1.0},
		{Mode: "solid", Mix: 1.5, MixSet: true},
		{Mode: "solid", Mix: -0.1, MixSet: true},
		{Mode: "solid", Channels: "rx"},
	}
	for i, opts := range badOpts {
		if _, err := EditMeshVColorBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
}
