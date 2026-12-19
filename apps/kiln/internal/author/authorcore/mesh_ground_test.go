package authorcore

import (
	"bytes"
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

func mgndTestBuiltFromMesh(name string, m render3d.Mesh) *scenemodel.Built {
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

func mgndTestCubeMesh(minX, maxX, minY, maxY, minZ, maxZ float32) render3d.Mesh {
	// 8 corners, 12 triangles (CCW outward).
	pos := []math3d.Vec3{
		{X: minX, Y: minY, Z: minZ}, // 0
		{X: maxX, Y: minY, Z: minZ}, // 1
		{X: maxX, Y: maxY, Z: minZ}, // 2
		{X: minX, Y: maxY, Z: minZ}, // 3
		{X: minX, Y: minY, Z: maxZ}, // 4
		{X: maxX, Y: minY, Z: maxZ}, // 5
		{X: maxX, Y: maxY, Z: maxZ}, // 6
		{X: minX, Y: maxY, Z: maxZ}, // 7
	}
	idx := []uint32{
		// bottom (-Y)
		0, 1, 5, 0, 5, 4,
		// top (+Y)
		3, 7, 6, 3, 6, 2,
		// front (+Z)
		4, 5, 6, 4, 6, 7,
		// back (-Z)
		1, 0, 3, 1, 3, 2,
		// right (+X)
		5, 1, 2, 5, 2, 6,
		// left (-X)
		0, 4, 7, 0, 7, 3,
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	return render3d.Mesh{
		Positions: pos,
		Normals:   nrm,
		Indices:   idx,
	}
}

func mgndTestSlopedTerrain(minX, maxX, minZ, maxZ, slopeX float32) *scenemodel.Built {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: slopeX * minX, Z: minZ},
			{X: maxX, Y: slopeX * maxX, Z: minZ},
			{X: maxX, Y: slopeX * maxX, Z: maxZ},
			{X: minX, Y: slopeX * minX, Z: maxZ},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
	return mgndTestBuiltFromMesh("terrain", m)
}

func mgndTestRoadStripMesh(minX, maxX, minZ, maxZ, y0, thickness float32, segsX int) render3d.Mesh {
	// Subdivided 3D box strip along X so conform bends every vertex.
	cols := segsX + 1
	pos := make([]math3d.Vec3, 0, cols*4)
	for i := range cols {
		t := float32(i) / float32(segsX)
		x := minX + (maxX-minX)*t
		pos = append(pos,
			math3d.Vec3{X: x, Y: y0, Z: minZ},
			math3d.Vec3{X: x, Y: y0, Z: maxZ},
			math3d.Vec3{X: x, Y: y0 + thickness, Z: minZ},
			math3d.Vec3{X: x, Y: y0 + thickness, Z: maxZ},
		)
	}
	idx := make([]uint32, 0, segsX*8*3)
	for i := range segsX {
		a := uint32(i * 4)
		b := uint32((i + 1) * 4)
		// top face
		idx = append(idx, a+2, a+3, b+3, a+2, b+3, b+2)
		// bottom face
		idx = append(idx, a+0, b+1, a+1, a+0, b+0, b+1)
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i := range nrm {
		nrm[i] = math3d.Vec3{Y: 1}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func mgndTestBounds(m *render3d.Mesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64}
	bMax := [3]float64{-math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64}
	for _, p := range m.Positions {
		bMin[0] = min(bMin[0], float64(p.X))
		bMin[1] = min(bMin[1], float64(p.Y))
		bMin[2] = min(bMin[2], float64(p.Z))
		bMax[0] = max(bMax[0], float64(p.X))
		bMax[1] = max(bMax[1], float64(p.Y))
		bMax[2] = max(bMax[2], float64(p.Z))
	}
	return bMin, bMax
}

func mgndNear(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestMeshGroundDropFlat(t *testing.T) {
	src := mgndTestBuiltFromMesh("cube", mgndTestCubeMesh(-0.5, 0.5, 3.0, 4.0, -0.5, 0.5))
	opts := DefaultMeshGroundOptions()
	opts.Mode = "drop"
	opts.GroundY = 0

	rep, err := GroundMeshBuilt(src, nil, opts)
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if rep.Mode != "drop" || rep.UsedTerrain || rep.ComponentsGrounded != 1 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if !mgndNear(rep.MinDeltaY, -3.0, 1e-5) || !mgndNear(rep.MaxDeltaY, -3.0, 1e-5) || !mgndNear(rep.AvgDeltaY, -3.0, 1e-5) {
		t.Fatalf("expected deltaY=-3, got min=%v max=%v avg=%v", rep.MinDeltaY, rep.MaxDeltaY, rep.AvgDeltaY)
	}
	if !mgndNear(rep.BoundsBeforeMin[1], 3.0, 1e-5) || !mgndNear(rep.BoundsAfterMin[1], 0.0, 1e-5) {
		t.Fatalf("unexpected bounds min Y: before=%v after=%v", rep.BoundsBeforeMin[1], rep.BoundsAfterMin[1])
	}

	bMin, bMax := mgndTestBounds(&src.Drawables[0].Parts[0].Mesh)
	if !mgndNear(bMin[1], 0.0, 1e-5) || !mgndNear(bMax[1], 1.0, 1e-5) {
		t.Fatalf("expected y in [0, 1], got [%v, %v]", bMin[1], bMax[1])
	}
}

func TestMeshGroundSinkAndCenterXZ(t *testing.T) {
	src := mgndTestBuiltFromMesh("cube", mgndTestCubeMesh(4.0, 5.0, 3.0, 4.0, -3.0, -2.0))
	opts := DefaultMeshGroundOptions()
	opts.Sink = -0.1
	opts.CenterXZ = true

	rep, err := GroundMeshBuilt(src, nil, opts)
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if !mgndNear(rep.MinDeltaY, -3.1, 1e-5) {
		t.Fatalf("expected MinDeltaY=-3.1, got %v", rep.MinDeltaY)
	}
	bMin, bMax := mgndTestBounds(&src.Drawables[0].Parts[0].Mesh)
	if !mgndNear(bMin[1], -0.1, 1e-5) || !mgndNear(bMax[1], 0.9, 1e-5) {
		t.Fatalf("expected y in [-0.1, 0.9], got [%v, %v]", bMin[1], bMax[1])
	}
	cx := 0.5 * (bMin[0] + bMax[0])
	cz := 0.5 * (bMin[2] + bMax[2])
	if !mgndNear(cx, 0, 1e-5) || !mgndNear(cz, 0, 1e-5) {
		t.Fatalf("expected XZ centered at (0, 0), got (%v, %v)", cx, cz)
	}
}

func TestMeshGroundDropSlopedAlignSlope(t *testing.T) {
	// Cube centered at (2, y, 0) with size 1x1x1 floating at y in [5, 6].
	// Terrain is y = 0.5 * x, so at x=2 terrain height is 1.0.
	// Upward terrain normal is (-0.5, 1, 0) / sqrt(1.25) = (-1/sqrt(5), 2/sqrt(5), 0).
	src := mgndTestBuiltFromMesh("cube", mgndTestCubeMesh(1.5, 2.5, 5.0, 6.0, -0.5, 0.5))
	terrain := mgndTestSlopedTerrain(-10, 10, -10, 10, 0.5)

	opts := DefaultMeshGroundOptions()
	opts.Mode = "drop"
	opts.AlignSlope = 1.0

	rep, err := GroundMeshBuilt(src, terrain, opts)
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if !rep.UsedTerrain || rep.TerrainHits != 1 {
		t.Fatalf("expected UsedTerrain=true and TerrainHits=1, got %+v", rep)
	}

	m := &src.Drawables[0].Parts[0].Mesh
	// Bottom vertices are indices 0,1,4,5; top vertices are 2,3,6,7.
	// Every bottom vertex should lie on the plane y = 0.5 * x.
	for _, idx := range []int{0, 1, 4, 5} {
		p := m.Positions[idx]
		expectedY := 0.5 * float64(p.X)
		if !mgndNear(float64(p.Y), expectedY, 1e-4) {
			t.Fatalf("bottom vertex %d (%v) does not lie on slope y=0.5*x (want y=%v)", idx, p, expectedY)
		}
	}

	// Check vector from bottom center to top center aligns with terrain normal (-1/sqrt(5), 2/sqrt(5), 0).
	var botCenter, topCenter [3]float64
	for _, idx := range []int{0, 1, 4, 5} {
		p := m.Positions[idx]
		botCenter[0] += float64(p.X) * 0.25
		botCenter[1] += float64(p.Y) * 0.25
		botCenter[2] += float64(p.Z) * 0.25
	}
	for _, idx := range []int{2, 3, 6, 7} {
		p := m.Positions[idx]
		topCenter[0] += float64(p.X) * 0.25
		topCenter[1] += float64(p.Y) * 0.25
		topCenter[2] += float64(p.Z) * 0.25
	}
	axis := [3]float64{
		topCenter[0] - botCenter[0],
		topCenter[1] - botCenter[1],
		topCenter[2] - botCenter[2],
	}
	wantNX := -1.0 / math.Sqrt(5.0)
	wantNY := 2.0 / math.Sqrt(5.0)
	if !mgndNear(axis[0], wantNX, 1e-4) || !mgndNear(axis[1], wantNY, 1e-4) || !mgndNear(axis[2], 0, 1e-4) {
		t.Fatalf("expected tilted up axis (%v, %v, 0), got %v", wantNX, wantNY, axis)
	}
	// Rotated normals should also match terrain normal.
	n0 := m.Normals[0]
	if !mgndNear(float64(n0.X), wantNX, 1e-4) || !mgndNear(float64(n0.Y), wantNY, 1e-4) {
		t.Fatalf("expected rotated normal (%v, %v, 0), got %v", wantNX, wantNY, n0)
	}
}

func TestMeshGroundConformSlopedRoad(t *testing.T) {
	road := mgndTestRoadStripMesh(-4, 4, -1, 1, 2.0, 0.25, 8)
	origY := make([]float64, len(road.Positions))
	for i, p := range road.Positions {
		origY[i] = float64(p.Y)
	}
	src := mgndTestBuiltFromMesh("road", road)
	terrain := mgndTestSlopedTerrain(-10, 10, -10, 10, 0.5)

	opts := DefaultMeshGroundOptions()
	opts.Mode = "conform"

	rep, err := GroundMeshBuilt(src, terrain, opts)
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if rep.Mode != "conform" || !rep.UsedTerrain || rep.TerrainHits != len(road.Positions) {
		t.Fatalf("unexpected report: %+v", rep)
	}

	m := &src.Drawables[0].Parts[0].Mesh
	const minY = 2.0
	for i, p := range m.Positions {
		wantY := 0.5*float64(p.X) + (origY[i] - minY)
		if !mgndNear(float64(p.Y), wantY, 1e-4) {
			t.Fatalf("vertex %d at x=%v: got y=%v, want %v", i, p.X, p.Y, wantY)
		}
	}
}

func TestMeshGroundPerComponent(t *testing.T) {
	c1 := mgndTestCubeMesh(-3, -2, 2, 3, -0.5, 0.5)
	c2 := mgndTestCubeMesh(2, 3, 5, 6, -0.5, 0.5)

	combined := render3d.Mesh{
		Positions: append(append([]math3d.Vec3(nil), c1.Positions...), c2.Positions...),
		Normals:   append(append([]math3d.Vec3(nil), c1.Normals...), c2.Normals...),
		Indices:   append([]uint32(nil), c1.Indices...),
	}
	offset := uint32(len(c1.Positions))
	for _, id := range c2.Indices {
		combined.Indices = append(combined.Indices, id+offset)
	}

	src := mgndTestBuiltFromMesh("two_cubes", combined)
	opts := DefaultMeshGroundOptions()
	opts.PerComponent = true
	opts.GroundY = 0

	rep, err := GroundMeshBuilt(src, nil, opts)
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if rep.ComponentsGrounded != 2 {
		t.Fatalf("expected ComponentsGrounded=2, got %d", rep.ComponentsGrounded)
	}
	if !mgndNear(rep.MinDeltaY, -5.0, 1e-5) || !mgndNear(rep.MaxDeltaY, -2.0, 1e-5) {
		t.Fatalf("expected MinDeltaY=-5 MaxDeltaY=-2, got min=%v max=%v", rep.MinDeltaY, rep.MaxDeltaY)
	}

	m := &src.Drawables[0].Parts[0].Mesh
	// First cube vertices [0..8) should be in y ∈ [0, 1], second [8..16) also in y ∈ [0, 1].
	min1, max1 := math.MaxFloat64, -math.MaxFloat64
	for _, p := range m.Positions[:8] {
		min1 = min(min1, float64(p.Y))
		max1 = max(max1, float64(p.Y))
	}
	min2, max2 := math.MaxFloat64, -math.MaxFloat64
	for _, p := range m.Positions[8:] {
		min2 = min(min2, float64(p.Y))
		max2 = max(max2, float64(p.Y))
	}
	if !mgndNear(min1, 0, 1e-5) || !mgndNear(max1, 1, 1e-5) {
		t.Fatalf("cube 1 expected y in [0, 1], got [%v, %v]", min1, max1)
	}
	if !mgndNear(min2, 0, 1e-5) || !mgndNear(max2, 1, 1e-5) {
		t.Fatalf("cube 2 expected y in [0, 1], got [%v, %v]", min2, max2)
	}
}

func TestMeshGroundOverhangPicksHighestHit(t *testing.T) {
	// Two stacked terrain quads at y=1 and y=3; raycast should pick y=3.
	overhang := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -5, Y: 1, Z: -5}, {X: 5, Y: 1, Z: -5}, {X: 5, Y: 1, Z: 5}, {X: -5, Y: 1, Z: 5},
			{X: -5, Y: 3, Z: -5}, {X: 5, Y: 3, Z: -5}, {X: 5, Y: 3, Z: 5}, {X: -5, Y: 3, Z: 5},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1, 4, 7, 6, 4, 6, 5},
	}
	src := mgndTestBuiltFromMesh("cube", mgndTestCubeMesh(-0.5, 0.5, 8, 9, -0.5, 0.5))
	terrain := mgndTestBuiltFromMesh("overhang", overhang)

	rep, err := GroundMeshBuilt(src, terrain, DefaultMeshGroundOptions())
	if err != nil {
		t.Fatalf("GroundMeshBuilt: %v", err)
	}
	if !mgndNear(rep.BoundsAfterMin[1], 3.0, 1e-5) {
		t.Fatalf("expected cube to land on highest overhang y=3, got %v", rep.BoundsAfterMin[1])
	}
}

func TestMeshGroundDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	terrainPath := filepath.Join(dir, "terrain.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	rawProp, _, err := sceneexportglb.ExportGLB(mgndTestBuiltFromMesh("prop", mgndTestCubeMesh(0.5, 1.5, 4, 5, -0.5, 0.5)), nil)
	if err != nil {
		t.Fatalf("export prop: %v", err)
	}
	if err := os.WriteFile(inPath, rawProp, 0o644); err != nil {
		t.Fatalf("write prop: %v", err)
	}

	rawTerrain, _, err := sceneexportglb.ExportGLB(mgndTestSlopedTerrain(-10, 10, -10, 10, 0.5), nil)
	if err != nil {
		t.Fatalf("export terrain: %v", err)
	}
	if err := os.WriteFile(terrainPath, rawTerrain, 0o644); err != nil {
		t.Fatalf("write terrain: %v", err)
	}

	opts := DefaultMeshGroundOptions()
	opts.TerrainPath = terrainPath
	opts.AlignSlope = 0.5
	opts.Sink = -0.05

	rep1, err := GroundMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("GroundMeshGLB run 1: %v", err)
	}
	rep2, err := GroundMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("GroundMeshGLB run 2: %v", err)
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
		t.Fatalf("non-deterministic GLB output: len(out1)=%d len(out2)=%d", len(b1), len(b2))
	}
	if rep1.TerrainHits != 1 || rep2.TerrainHits != 1 || rep1.Vertices != 8 || rep1.Triangles != 12 {
		t.Fatalf("unexpected round-trip report: %+v", rep1)
	}
}

func TestMeshGroundInvalidOptions(t *testing.T) {
	src := mgndTestBuiltFromMesh("cube", mgndTestCubeMesh(-0.5, 0.5, 1, 2, -0.5, 0.5))

	if _, err := GroundMeshBuilt(nil, nil, DefaultMeshGroundOptions()); err == nil {
		t.Fatalf("expected error for nil source")
	}

	emptyTerrain := &scenemodel.Built{}
	if _, err := GroundMeshBuilt(src, emptyTerrain, DefaultMeshGroundOptions()); err == nil {
		t.Fatalf("expected error for empty terrain")
	}

	badModes := []string{"snap", "gravity", "project"}
	for _, m := range badModes {
		o := DefaultMeshGroundOptions()
		o.Mode = m
		if _, err := GroundMeshBuilt(src, nil, o); err == nil {
			t.Fatalf("expected error for invalid mode %q", m)
		}
	}

	o := DefaultMeshGroundOptions()
	o.AlignSlope = -0.1
	if _, err := GroundMeshBuilt(src, nil, o); err == nil {
		t.Fatalf("expected error for negative align-slope")
	}
	o.AlignSlope = 1.5
	if _, err := GroundMeshBuilt(src, nil, o); err == nil {
		t.Fatalf("expected error for align-slope > 1")
	}

	o = DefaultMeshGroundOptions()
	o.GroundY = math.NaN()
	if _, err := GroundMeshBuilt(src, nil, o); err == nil {
		t.Fatalf("expected error for NaN ground-y")
	}

	o = DefaultMeshGroundOptions()
	o.Sink = math.Inf(1)
	if _, err := GroundMeshBuilt(src, nil, o); err == nil {
		t.Fatalf("expected error for Inf sink")
	}

	if _, err := GroundMeshGLB("", "out.glb", DefaultMeshGroundOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := GroundMeshGLB("in.glb", "", DefaultMeshGroundOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
