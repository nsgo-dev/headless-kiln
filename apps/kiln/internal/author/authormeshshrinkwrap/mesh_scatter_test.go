package authormeshshrinkwrap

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

func msctTestBuilt(name, matName string, m render3d.Mesh) *scenemodel.Built {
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
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      matName,
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
							Roughness: 0.65,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func msctTestWriteGLB(t *testing.T, path string, b *scenemodel.Built) {
	t.Helper()
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

// msctTestFlatPlane creates a horizontal XZ plane at y with upward (+Y) normal (2 triangles).
func msctTestFlatPlane(minX, maxX, minZ, maxZ, y float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: maxZ},
			{X: minX, Y: y, Z: maxZ},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

// msctTestVerticalWall creates a vertical quad in the YZ plane with +X normal (2 triangles).
func msctTestVerticalWall(x, minY, maxY, minZ, maxZ float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: x, Y: minY, Z: minZ},
			{X: x, Y: minY, Z: maxZ},
			{X: x, Y: maxY, Z: maxZ},
			{X: x, Y: maxY, Z: minZ},
		},
		Normals: []math3d.Vec3{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

// msctTestSlopedPlane creates a 45-degree ramp rising along +X from y=0 to y=span with normal (-1/sqrt2, 1/sqrt2, 0).
func msctTestSlopedPlane(span float32) render3d.Mesh {
	inv := float32(1.0 / math.Sqrt2)
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: span, Y: span, Z: 0},
			{X: span, Y: span, Z: span},
			{X: 0, Y: 0, Z: span},
		},
		Normals: []math3d.Vec3{
			{X: -inv, Y: inv, Z: 0},
			{X: -inv, Y: inv, Z: 0},
			{X: -inv, Y: inv, Z: 0},
			{X: -inv, Y: inv, Z: 0},
		},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

// msctTestUnitCube creates a 1x1x1 cube centered at XZ=0 with base at y=0 (12 triangles, 24 verts).
func msctTestUnitCube() render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 0, Z: 0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 0, Z: -0.5}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 0, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestMeshScatterFlatPlaneAndIncludeSurface(t *testing.T) {
	surface := msctTestBuilt("ground", "ground_mat", msctTestFlatPlane(-5, 5, -5, 5, 0))
	prop := msctTestBuilt("cube", "prop_mat", msctTestUnitCube())

	opts := DefaultMeshScatterOptions()
	opts.Count = 16
	opts.Seed = 42

	out, rep, err := ScatterMeshBuilt(surface, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt: %v", err)
	}
	if rep.SurfaceTriangles != 2 || rep.PropTriangles != 12 {
		t.Fatalf("unexpected input triangle counts: %+v", rep)
	}
	if rep.RequestedCount != 16 || rep.PlacedCount != 16 {
		t.Fatalf("expected 16 placed, got %+v", rep)
	}
	if rep.TotalOutputTriangles != 16*12 {
		t.Fatalf("expected %d output triangles, got %d", 16*12, rep.TotalOutputTriangles)
	}
	if rep.IncludeSurface {
		t.Fatalf("expected IncludeSurface=false")
	}
	if len(out.Drawables) != 1 || len(out.Drawables[0].Parts) != 1 {
		t.Fatalf("expected 1 drawable with 1 part, got %d drawables", len(out.Drawables))
	}
	part := out.Drawables[0].Parts[0]
	if part.Material.Name != "prop_mat" {
		t.Fatalf("expected material name prop_mat, got %q", part.Material.Name)
	}
	if len(part.Mesh.UVs) != len(part.Mesh.Positions) || len(part.Mesh.Normals) != len(part.Mesh.Positions) {
		t.Fatalf("expected UVs and normals preserved for all vertices")
	}

	// With IncludeSurface=true.
	opts.IncludeSurface = true
	outWithSurf, repSurf, err := ScatterMeshBuilt(surface, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt IncludeSurface: %v", err)
	}
	if repSurf.PlacedCount != 16 || repSurf.TotalOutputTriangles != 16*12+2 {
		t.Fatalf("expected %d output triangles with surface, got %+v", 16*12+2, repSurf)
	}
	if !repSurf.IncludeSurface || len(outWithSurf.Drawables) != 2 {
		t.Fatalf("expected 2 drawables with IncludeSurface=true, got %d", len(outWithSurf.Drawables))
	}
	if outWithSurf.Drawables[0].Parts[0].Material.Name != "ground_mat" {
		t.Fatalf("expected surface material ground_mat, got %q", outWithSurf.Drawables[0].Parts[0].Material.Name)
	}
}

func TestMeshScatterSlopeFilterOnVerticalWall(t *testing.T) {
	wall := msctTestBuilt("wall", "wall_mat", msctTestVerticalWall(0, 0, 10, 0, 10))
	prop := msctTestBuilt("cube", "prop_mat", msctTestUnitCube())

	opts := DefaultMeshScatterOptions()
	opts.Count = 10
	opts.MaxSlope = 10

	_, rep, err := ScatterMeshBuilt(wall, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt: %v", err)
	}
	if rep.PlacedCount != 0 {
		t.Fatalf("expected 0 placed on vertical wall with MaxSlope=10, got %d", rep.PlacedCount)
	}
	if rep.RejectedSlope == 0 {
		t.Fatalf("expected RejectedSlope > 0, got %d", rep.RejectedSlope)
	}
	if rep.TotalOutputTriangles != 0 {
		t.Fatalf("expected 0 output triangles, got %d", rep.TotalOutputTriangles)
	}
}

func TestMeshScatterPoissonMinDistance(t *testing.T) {
	surface := msctTestBuilt("ground", "ground_mat", msctTestFlatPlane(-5, 5, -5, 5, 0))
	// Single-triangle prop centered at origin so each instance's centroid equals its placement position.
	propMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0.01, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0.01},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 2, 1},
	}
	prop := msctTestBuilt("tri", "prop_mat", propMesh)

	opts := DefaultMeshScatterOptions()
	opts.Count = 20
	opts.MinDistance = 1.5
	opts.RandomYaw = false
	opts.ScaleMin = 1.0
	opts.ScaleMax = 1.0
	opts.Seed = 7

	out, rep, err := ScatterMeshBuilt(surface, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt: %v", err)
	}
	if rep.PlacedCount < 5 {
		t.Fatalf("expected multiple placed instances, got %d", rep.PlacedCount)
	}

	// Vertex 0 of each 3-vertex prop copy is at the exact placement center (prop local origin).
	positions := out.Drawables[0].Parts[0].Mesh.Positions
	centers := make([][3]float64, rep.PlacedCount)
	for i := range rep.PlacedCount {
		p := positions[i*3]
		centers[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	for i := range centers {
		for j := i + 1; j < len(centers); j++ {
			dx := centers[i][0] - centers[j][0]
			dy := centers[i][1] - centers[j][1]
			dz := centers[i][2] - centers[j][2]
			dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if dist < opts.MinDistance-1e-4 {
				t.Fatalf("instances %d and %d too close: dist=%v < minDist=%v", i, j, dist, opts.MinDistance)
			}
		}
	}
}

func TestMeshScatterElevationFilter(t *testing.T) {
	ramp := msctTestBuilt("ramp", "ramp_mat", msctTestSlopedPlane(10))
	propMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0.01, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0.01},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 2, 1},
	}
	prop := msctTestBuilt("tri", "prop_mat", propMesh)

	opts := DefaultMeshScatterOptions()
	opts.Count = 24
	opts.MinY = 3.0
	opts.HasMinY = true
	opts.MaxY = 7.0
	opts.HasMaxY = true
	opts.ScaleMin = 1.0
	opts.ScaleMax = 1.0
	opts.RandomYaw = false
	opts.Seed = 99

	out, rep, err := ScatterMeshBuilt(ramp, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt: %v", err)
	}
	if rep.PlacedCount != 24 {
		t.Fatalf("expected 24 placed within [3, 7], got %d", rep.PlacedCount)
	}
	if rep.RejectedHeight == 0 {
		t.Fatalf("expected RejectedHeight > 0 on ramp spanning [0, 10], got 0")
	}

	positions := out.Drawables[0].Parts[0].Mesh.Positions
	for i := range rep.PlacedCount {
		y := float64(positions[i*3].Y)
		if y < opts.MinY-1e-4 || y > opts.MaxY+1e-4 {
			t.Fatalf("instance %d Y=%v outside [%v, %v]", i, y, opts.MinY, opts.MaxY)
		}
	}
}

func TestMeshScatterAlignNormalAndSink(t *testing.T) {
	ramp := msctTestBuilt("ramp", "ramp_mat", msctTestSlopedPlane(10))
	// Single triangle at origin with +Y normal.
	propMesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 0.1, Y: 0, Z: 0},
			{X: 0, Y: 0, Z: 0.1},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 2, 1},
	}
	prop := msctTestBuilt("tri", "prop_mat", propMesh)

	opts := DefaultMeshScatterOptions()
	opts.Count = 8
	opts.AlignNormal = 1.0
	opts.RandomYaw = false
	opts.ScaleMin = 1.0
	opts.ScaleMax = 1.0
	opts.Sink = 0.0
	opts.Seed = 11

	outAlign, repAlign, err := ScatterMeshBuilt(ramp, prop, opts)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt align: %v", err)
	}
	if repAlign.PlacedCount != 8 {
		t.Fatalf("expected 8 placed, got %d", repAlign.PlacedCount)
	}

	invSqrt2 := 1.0 / math.Sqrt2
	normals := outAlign.Drawables[0].Parts[0].Mesh.Normals
	for i, n := range normals {
		if math.Abs(float64(n.X)-(-invSqrt2)) > 1e-4 ||
			math.Abs(float64(n.Y)-invSqrt2) > 1e-4 ||
			math.Abs(float64(n.Z)) > 1e-4 {
			t.Fatalf("normal[%d] = (%v,%v,%v), want (%v,%v,0)", i, n.X, n.Y, n.Z, -invSqrt2, invSqrt2)
		}
	}

	// Verify Sink shifts positions along the surface normal (-1/sqrt2, 1/sqrt2, 0).
	optsSink := opts
	optsSink.Sink = -0.5
	outSink, _, err := ScatterMeshBuilt(ramp, prop, optsSink)
	if err != nil {
		t.Fatalf("ScatterMeshBuilt sink: %v", err)
	}
	posNoSink := outAlign.Drawables[0].Parts[0].Mesh.Positions
	posWithSink := outSink.Drawables[0].Parts[0].Mesh.Positions
	wantDX := -invSqrt2 * (-0.5)
	wantDY := invSqrt2 * (-0.5)
	for i := range posNoSink {
		dx := float64(posWithSink[i].X - posNoSink[i].X)
		dy := float64(posWithSink[i].Y - posNoSink[i].Y)
		dz := float64(posWithSink[i].Z - posNoSink[i].Z)
		if math.Abs(dx-wantDX) > 1e-4 || math.Abs(dy-wantDY) > 1e-4 || math.Abs(dz) > 1e-4 {
			t.Fatalf("vertex %d sink delta = (%v,%v,%v), want (%v,%v,0)", i, dx, dy, dz, wantDX, wantDY)
		}
	}
}

func TestMeshScatterGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	surfPath := filepath.Join(dir, "surface.glb")
	propPath := filepath.Join(dir, "prop.glb")
	outA := filepath.Join(dir, "scatter_a.glb")
	outB := filepath.Join(dir, "scatter_b.glb")
	outC := filepath.Join(dir, "scatter_c.glb")

	msctTestWriteGLB(t, surfPath, msctTestBuilt("ground", "ground_mat", msctTestFlatPlane(-5, 5, -5, 5, 0)))
	msctTestWriteGLB(t, propPath, msctTestBuilt("cube", "prop_mat", msctTestUnitCube()))

	opts := DefaultMeshScatterOptions()
	opts.Count = 12
	opts.MinDistance = 0.5
	opts.AlignNormal = 0.5
	opts.Sink = -0.05
	opts.IncludeSurface = true
	opts.Seed = 12345

	repA, err := ScatterMeshGLB(surfPath, propPath, outA, opts)
	if err != nil {
		t.Fatalf("ScatterMeshGLB A: %v", err)
	}
	repB, err := ScatterMeshGLB(surfPath, propPath, outB, opts)
	if err != nil {
		t.Fatalf("ScatterMeshGLB B: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
	if repA.PlacedCount != repB.PlacedCount || repA.TotalOutputTriangles != repB.TotalOutputTriangles {
		t.Fatalf("reports differ for same seed: %+v vs %+v", repA, repB)
	}

	// Verify GLB round-trip load.
	if _, err := gltf.Load(rawA, nil); err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}

	// Different seed should produce different bytes.
	optsC := opts
	optsC.Seed = 54321
	if _, err := ScatterMeshGLB(surfPath, propPath, outC, optsC); err != nil {
		t.Fatalf("ScatterMeshGLB C: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("expected different GLB output for different seed")
	}
}

func TestMeshScatterInvalidOptions(t *testing.T) {
	surface := msctTestBuilt("ground", "ground_mat", msctTestFlatPlane(-1, 1, -1, 1, 0))
	prop := msctTestBuilt("cube", "prop_mat", msctTestUnitCube())

	if _, _, err := ScatterMeshBuilt(nil, prop, DefaultMeshScatterOptions()); err == nil {
		t.Fatalf("expected error for nil surface")
	}
	if _, _, err := ScatterMeshBuilt(surface, nil, DefaultMeshScatterOptions()); err == nil {
		t.Fatalf("expected error for nil prop")
	}

	cases := []struct {
		name   string
		mutate func(*MeshScatterOptions)
	}{
		{"count-zero", func(o *MeshScatterOptions) { o.Count = 0 }},
		{"count-neg", func(o *MeshScatterOptions) { o.Count = -3 }},
		{"min-dist-neg", func(o *MeshScatterOptions) { o.MinDistance = -0.1 }},
		{"min-dist-nan", func(o *MeshScatterOptions) { o.MinDistance = math.NaN() }},
		{"max-slope-neg", func(o *MeshScatterOptions) { o.MaxSlope = -1 }},
		{"max-slope-gt-180", func(o *MeshScatterOptions) { o.MaxSlope = 181 }},
		{"min-y-gt-max-y", func(o *MeshScatterOptions) { o.HasMinY = true; o.MinY = 5; o.HasMaxY = true; o.MaxY = 2 }},
		{"min-y-nan", func(o *MeshScatterOptions) { o.HasMinY = true; o.MinY = math.NaN() }},
		{"align-normal-neg", func(o *MeshScatterOptions) { o.AlignNormal = -0.1 }},
		{"align-normal-gt-1", func(o *MeshScatterOptions) { o.AlignNormal = 1.1 }},
		{"scale-min-zero", func(o *MeshScatterOptions) { o.ScaleMin = 0 }},
		{"scale-max-lt-min", func(o *MeshScatterOptions) { o.ScaleMin = 1.5; o.ScaleMax = 1.0 }},
		{"sink-inf", func(o *MeshScatterOptions) { o.Sink = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshScatterOptions()
			tc.mutate(&o)
			if _, _, err := ScatterMeshBuilt(surface, prop, o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
