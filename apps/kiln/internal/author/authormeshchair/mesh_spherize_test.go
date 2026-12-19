package authormeshchair

import (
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

// msphMakeCubeBuilt creates a centered unit cube [-1, 1]^3 with 8 vertices and 12 triangles.
func msphMakeCubeBuilt(offset math3d.Vec3) *scenemodel.Built {
	positions := []math3d.Vec3{
		{X: -1 + offset.X, Y: -1 + offset.Y, Z: -1 + offset.Z},
		{X: 1 + offset.X, Y: -1 + offset.Y, Z: -1 + offset.Z},
		{X: 1 + offset.X, Y: 1 + offset.Y, Z: -1 + offset.Z},
		{X: -1 + offset.X, Y: 1 + offset.Y, Z: -1 + offset.Z},
		{X: -1 + offset.X, Y: -1 + offset.Y, Z: 1 + offset.Z},
		{X: 1 + offset.X, Y: -1 + offset.Y, Z: 1 + offset.Z},
		{X: 1 + offset.X, Y: 1 + offset.Y, Z: 1 + offset.Z},
		{X: -1 + offset.X, Y: 1 + offset.Y, Z: 1 + offset.Z},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
	}
	return msphWrapMeshBuilt(positions, indices)
}

// msphMakeOctaSphereBuilt creates a subdivided octahedron-like mesh with vertices on a unit sphere.
func msphMakeUnitSphereBuilt() *scenemodel.Built {
	// 6 axis poles + 8 normalized corners = 14 vertices on the unit sphere, triangulated around the equator/poles.
	inv3 := float32(1.0 / math.Sqrt(3))
	positions := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: -1, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: -1, Y: 0, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 0, Y: 0, Z: -1},
		{X: inv3, Y: inv3, Z: inv3},
		{X: -inv3, Y: inv3, Z: inv3},
		{X: -inv3, Y: inv3, Z: -inv3},
		{X: inv3, Y: inv3, Z: -inv3},
		{X: inv3, Y: -inv3, Z: inv3},
		{X: -inv3, Y: -inv3, Z: inv3},
		{X: -inv3, Y: -inv3, Z: -inv3},
		{X: inv3, Y: -inv3, Z: -inv3},
	}
	indices := []uint32{
		0, 6, 2, 0, 4, 6, 0, 7, 4, 0, 3, 7,
		0, 8, 3, 0, 5, 8, 0, 9, 5, 0, 2, 9,
		1, 2, 10, 1, 10, 4, 1, 4, 11, 1, 11, 3,
		1, 3, 12, 1, 12, 5, 1, 5, 13, 1, 13, 2,
	}
	return msphWrapMeshBuilt(positions, indices)
}

func msphWrapMeshBuilt(positions []math3d.Vec3, indices []uint32) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshSpherizeSphereExactRadius(t *testing.T) {
	b := msphMakeCubeBuilt(math3d.Vec3{X: 2, Y: -3, Z: 4})
	opts := DefaultMeshSpherizeOptions()
	opts.Shape = "sphere"
	opts.Factor = 1.0
	opts.Radius = 1.0
	opts.Center = "bounds"

	rep, err := SpherizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshBuilt: %v", err)
	}
	if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 8 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if math.Abs(rep.TargetRadius-1.0) > 1e-6 {
		t.Fatalf("expected TargetRadius=1.0, got %v", rep.TargetRadius)
	}
	if math.Abs(rep.MeanRadiusBefore-math.Sqrt(3)) > 1e-5 {
		t.Fatalf("expected MeanRadiusBefore=sqrt(3), got %v", rep.MeanRadiusBefore)
	}
	if math.Abs(rep.MeanRadiusAfter-1.0) > 1e-5 {
		t.Fatalf("expected MeanRadiusAfter=1.0, got %v", rep.MeanRadiusAfter)
	}
	if rep.MaxDisplacement <= 0.7 {
		t.Fatalf("expected MaxDisplacement ~ sqrt(3)-1, got %v", rep.MaxDisplacement)
	}

	center := [3]float64{2, -3, 4}
	positions := b.Drawables[0].Parts[0].Mesh.Positions
	for i, p := range positions {
		dx := float64(p.X) - center[0]
		dy := float64(p.Y) - center[1]
		dz := float64(p.Z) - center[2]
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if math.Abs(dist-1.0) > 1e-5 {
			t.Fatalf("vertex %d distance from center = %v, want 1.0 (pos=%v)", i, dist, p)
		}
	}
	if len(b.Drawables[0].Parts[0].Mesh.Normals) != len(positions) {
		t.Fatalf("expected recomputed normals for all %d vertices, got %d", len(positions), len(b.Drawables[0].Parts[0].Mesh.Normals))
	}
}

func TestMeshSpherizeCylinderPreservesAxis(t *testing.T) {
	b := msphMakeCubeBuilt(math3d.Vec3{})
	origY := make([]float32, len(b.Drawables[0].Parts[0].Mesh.Positions))
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		origY[i] = p.Y
	}

	opts := DefaultMeshSpherizeOptions()
	opts.Shape = "cylinder"
	opts.Axis = "y"
	opts.Factor = 1.0
	opts.Radius = 2.0

	rep, err := SpherizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshBuilt cylinder: %v", err)
	}
	if math.Abs(rep.MeanRadiusAfter-2.0) > 1e-5 {
		t.Fatalf("expected MeanRadiusAfter=2.0, got %v", rep.MeanRadiusAfter)
	}

	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if math.Abs(float64(p.Y-origY[i])) > 1e-6 {
			t.Fatalf("vertex %d Y changed: got %v, want %v", i, p.Y, origY[i])
		}
		rXZ := math.Hypot(float64(p.X), float64(p.Z))
		if math.Abs(rXZ-2.0) > 1e-5 {
			t.Fatalf("vertex %d radial XZ distance = %v, want 2.0", i, rXZ)
		}
	}
}

func TestMeshSpherizeCuboidLInfNorm(t *testing.T) {
	b := msphMakeUnitSphereBuilt()
	opts := DefaultMeshSpherizeOptions()
	opts.Shape = "cuboid"
	opts.Factor = 1.0
	opts.Radius = 1.5
	opts.Center = "origin"

	rep, err := SpherizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshBuilt cuboid: %v", err)
	}
	if math.Abs(rep.MeanRadiusAfter-1.5) > 1e-5 {
		t.Fatalf("expected MeanRadiusAfter=1.5, got %v", rep.MeanRadiusAfter)
	}

	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		linf := max(math.Abs(float64(p.X)), max(math.Abs(float64(p.Y)), math.Abs(float64(p.Z))))
		if math.Abs(linf-1.5) > 1e-5 {
			t.Fatalf("vertex %d L-inf norm = %v, want 1.5 (pos=%v)", i, linf, p)
		}
	}
}

func TestMeshSpherizeFactorZeroIdentity(t *testing.T) {
	b := msphMakeCubeBuilt(math3d.Vec3{X: 1, Y: 2, Z: 3})
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := MeshSpherizeOptions{
		Shape:            "sphere",
		Factor:           0.0,
		Radius:           5.0,
		RecomputeNormals: false,
	}
	rep, err := SpherizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshBuilt factor=0: %v", err)
	}
	if rep.MaxDisplacement != 0 {
		t.Fatalf("expected MaxDisplacement=0, got %v", rep.MaxDisplacement)
	}
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if p != orig[i] {
			t.Fatalf("vertex %d modified with factor=0: got %v, want %v", i, p, orig[i])
		}
	}
}

func TestMeshSpherizeAxesMask(t *testing.T) {
	b := msphMakeCubeBuilt(math3d.Vec3{})
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshSpherizeOptions()
	opts.Shape = "sphere"
	opts.Factor = 1.0
	opts.Radius = 1.0
	opts.Axes = "xz"

	rep, err := SpherizeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshBuilt axes=xz: %v", err)
	}
	if rep.Axes != "xz" {
		t.Fatalf("expected canonical axes=xz, got %q", rep.Axes)
	}

	expectedXZ := 1.0 / math.Sqrt(3)
	for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
		if p.Y != orig[i].Y {
			t.Fatalf("vertex %d Y changed despite axes=xz: got %v, want %v", i, p.Y, orig[i].Y)
		}
		if math.Abs(math.Abs(float64(p.X))-expectedXZ) > 1e-5 || math.Abs(math.Abs(float64(p.Z))-expectedXZ) > 1e-5 {
			t.Fatalf("vertex %d X/Z not projected as expected: pos=%v", i, p)
		}
	}
}

func TestMeshSpherizeAutoRadiusAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(msphMakeCubeBuilt(math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}), nil)
	if err != nil {
		t.Fatalf("export glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}

	opts := DefaultMeshSpherizeOptions()
	opts.Shape = "sphere"
	opts.Factor = 0.75
	opts.Radius = 0 // auto mean radius
	opts.Center = "centroid"

	rep1, err := SpherizeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshGLB run 1: %v", err)
	}
	rep2, err := SpherizeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("SpherizeMeshGLB run 2: %v", err)
	}
	if math.Abs(rep1.TargetRadius-rep1.MeanRadiusBefore) > 1e-6 {
		t.Fatalf("expected auto TargetRadius == MeanRadiusBefore, got %v vs %v", rep1.TargetRadius, rep1.MeanRadiusBefore)
	}
	if rep1.MeanRadiusAfter != rep2.MeanRadiusAfter || rep1.MaxDisplacement != rep2.MaxDisplacement {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if string(b1) != string(b2) {
		t.Fatalf("non-deterministic GLB output bytes (%d vs %d)", len(b1), len(b2))
	}
}

func TestMeshSpherizeInvalidOptions(t *testing.T) {
	b := msphMakeCubeBuilt(math3d.Vec3{})

	if _, err := SpherizeMeshBuilt(nil, DefaultMeshSpherizeOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badOpts := []MeshSpherizeOptions{
		{Shape: "torus", Factor: 1},
		{Shape: "sphere", Factor: -1.1},
		{Shape: "sphere", Factor: 2.1},
		{Shape: "sphere", Factor: math.NaN()},
		{Shape: "sphere", Factor: math.Inf(1)},
		{Shape: "sphere", Factor: 1, Radius: -0.5},
		{Shape: "sphere", Factor: 1, Radius: math.NaN()},
		{Shape: "cylinder", Factor: 1, Axis: "w"},
		{Shape: "sphere", Factor: 1, Axes: "xyw"},
		{Shape: "sphere", Factor: 1, Center: "cursor"},
	}
	for i, opts := range badOpts {
		if _, err := SpherizeMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := SpherizeMeshGLB("", "out.glb", DefaultMeshSpherizeOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := SpherizeMeshGLB("in.glb", "", DefaultMeshSpherizeOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
