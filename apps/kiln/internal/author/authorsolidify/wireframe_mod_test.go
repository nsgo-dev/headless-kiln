package authorsolidify

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeWireTestCube(size float32) render3d.Mesh {
	h := size * 0.5
	corners := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	faces := []struct {
		v [4]int
		n math3d.Vec3
	}{
		{[4]int{0, 3, 2, 1}, math3d.Vec3{Z: -1}},
		{[4]int{4, 5, 6, 7}, math3d.Vec3{Z: 1}},
		{[4]int{0, 1, 5, 4}, math3d.Vec3{Y: -1}},
		{[4]int{3, 7, 6, 2}, math3d.Vec3{Y: 1}},
		{[4]int{0, 4, 7, 3}, math3d.Vec3{X: -1}},
		{[4]int{1, 2, 6, 5}, math3d.Vec3{X: 1}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var pos, nrm []math3d.Vec3
	var uv []math3d.Vec2
	var idx []uint32
	for _, f := range faces {
		off := uint32(len(pos))
		for k, ci := range f.v {
			pos = append(pos, corners[ci])
			nrm = append(nrm, f.n)
			uv = append(uv, uvs[k])
		}
		idx = append(idx, off+0, off+1, off+2, off+0, off+2, off+3)
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}

func makeWireTestFlatQuad() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5},
			{X: -0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: 0.5},
			{X: 0.5, Y: 0, Z: -0.5},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func assertValidWireMesh(t *testing.T, m render3d.Mesh) {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Indices) == 0 {
		t.Fatalf("empty wireframe mesh: pos=%d idx=%d", n, len(m.Indices))
	}
	if len(m.Normals) != n {
		t.Fatalf("Normals len=%d, want %d", len(m.Normals), n)
	}
	if len(m.UVs) != n {
		t.Fatalf("UVs len=%d, want %d", len(m.UVs), n)
	}
	if len(m.Tangents) != n {
		t.Fatalf("Tangents len=%d, want %d", len(m.Tangents), n)
	}
	if len(m.Indices)%3 != 0 {
		t.Fatalf("Indices len=%d not divisible by 3", len(m.Indices))
	}
	for i, norm := range m.Normals {
		l := math.Sqrt(float64(norm.X)*float64(norm.X) + float64(norm.Y)*float64(norm.Y) + float64(norm.Z)*float64(norm.Z))
		if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
			t.Fatalf("vertex %d normal not unit length: %v (len=%v)", i, norm, l)
		}
	}
	for ti := 0; ti < len(m.Indices); ti += 3 {
		i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			t.Fatalf("tri %d out of range index: %d %d %d (n=%d)", ti/3, i0, i1, i2, n)
		}
		fn, area := authormeshchair.TriNormal64(m.Positions[i0], m.Positions[i1], m.Positions[i2])
		if area <= 1e-12 {
			t.Fatalf("tri %d degenerate area=%g", ti/3, area)
		}
		// Geometric face normal must agree with outward vertex normals.
		n0 := m.Normals[i0]
		n1 := m.Normals[i1]
		n2 := m.Normals[i2]
		avg := [3]float64{
			float64(n0.X + n1.X + n2.X),
			float64(n0.Y + n1.Y + n2.Y),
			float64(n0.Z + n1.Z + n2.Z),
		}
		if authormeshchair.Dot64(fn, avg) <= 0 {
			t.Fatalf("tri %d has inward winding: fn=%v avgN=%v", ti/3, fn, avg)
		}
	}
}

func TestWireframeCubeSkipDiagonals(t *testing.T) {
	cube := makeWireTestCube(1.0)

	meshSkip, repSkip, err := WireframeMesh(cube, WireframeOptions{
		Thickness:     0.02,
		Sides:         6,
		SkipDiagonals: true,
		Joints:        true,
		Replace:       true,
	})
	if err != nil {
		t.Fatalf("WireframeMesh skip-diagonals=true: %v", err)
	}
	if repSkip.SourceEdges != 18 || repSkip.SkippedDiagonals != 6 || repSkip.Struts != 12 || repSkip.Joints != 8 {
		t.Fatalf("unexpected skip-diagonals=true report: %+v", repSkip)
	}
	assertValidWireMesh(t, meshSkip)

	meshAll, repAll, err := WireframeMesh(cube, WireframeOptions{
		Thickness:     0.02,
		Sides:         6,
		SkipDiagonals: false,
		Joints:        true,
		Replace:       true,
	})
	if err != nil {
		t.Fatalf("WireframeMesh skip-diagonals=false: %v", err)
	}
	if repAll.SourceEdges != 18 || repAll.SkippedDiagonals != 0 || repAll.Struts != 18 || repAll.Joints != 8 {
		t.Fatalf("unexpected skip-diagonals=false report: %+v", repAll)
	}
	assertValidWireMesh(t, meshAll)

	if repAll.After.Triangles <= repSkip.After.Triangles {
		t.Fatalf("expected 18 struts to have more triangles than 12 struts (%d vs %d)", repAll.After.Triangles, repSkip.After.Triangles)
	}
}

func TestWireframeSidesAndJoints(t *testing.T) {
	cube := makeWireTestCube(1.0)

	for _, sides := range []int{4, 6, 8} {
		mWith, repWith, err := WireframeMesh(cube, WireframeOptions{
			Thickness:     0.015,
			Sides:         sides,
			SkipDiagonals: true,
			Joints:        true,
		})
		if err != nil {
			t.Fatalf("sides=%d with joints: %v", sides, err)
		}
		assertValidWireMesh(t, mWith)
		if repWith.Struts != 12 || repWith.Joints != 8 {
			t.Fatalf("sides=%d report=%+v", sides, repWith)
		}

		mNoJoints, repNoJoints, err := WireframeMesh(cube, WireframeOptions{
			Thickness:     0.015,
			Sides:         sides,
			SkipDiagonals: true,
			Joints:        false,
		})
		if err != nil {
			t.Fatalf("sides=%d without joints: %v", sides, err)
		}
		assertValidWireMesh(t, mNoJoints)
		if repNoJoints.Struts != 12 || repNoJoints.Joints != 0 {
			t.Fatalf("sides=%d no-joints report=%+v", sides, repNoJoints)
		}
		if repWith.After.Triangles <= repNoJoints.After.Triangles {
			t.Fatalf("sides=%d: expected joints to add triangles (%d vs %d)", sides, repWith.After.Triangles, repNoJoints.After.Triangles)
		}
	}
}

func TestWireframeMinAngleFilter(t *testing.T) {
	cube := makeWireTestCube(1.0)

	// Without skip-diagonals, min-angle 15 filters out the 6 coplanar (0 deg) face diagonals.
	m15, rep15, err := WireframeMesh(cube, WireframeOptions{
		Thickness:     0.02,
		Sides:         4,
		SkipDiagonals: false,
		MinAngleDeg:   15,
		Joints:        true,
	})
	if err != nil {
		t.Fatalf("min-angle 15: %v", err)
	}
	if rep15.Struts != 12 || rep15.FilteredEdges != 6 {
		t.Fatalf("min-angle 15 report=%+v, want Struts=12 FilteredEdges=6", rep15)
	}
	assertValidWireMesh(t, m15)

	// Min-angle above 90 filters every edge on a closed cube.
	m100, rep100, err := WireframeMesh(cube, WireframeOptions{
		Thickness:     0.02,
		Sides:         4,
		SkipDiagonals: true,
		MinAngleDeg:   100,
		Joints:        true,
	})
	if err != nil {
		t.Fatalf("min-angle 100: %v", err)
	}
	if rep100.Struts != 0 || rep100.FilteredEdges != 12 || len(m100.Positions) != 0 {
		t.Fatalf("min-angle 100 report=%+v pos=%d, want 0 struts", rep100, len(m100.Positions))
	}

	// On an open flat quad, boundary edges survive min-angle while the flat internal diagonal is filtered.
	quad := makeWireTestFlatQuad()
	mQuad, repQuad, err := WireframeMesh(quad, WireframeOptions{
		Thickness:     0.02,
		Sides:         6,
		SkipDiagonals: false,
		MinAngleDeg:   15,
		Joints:        true,
	})
	if err != nil {
		t.Fatalf("quad min-angle 15: %v", err)
	}
	if repQuad.Struts != 4 || repQuad.FilteredEdges != 1 {
		t.Fatalf("quad min-angle 15 report=%+v, want Struts=4 FilteredEdges=1", repQuad)
	}
	assertValidWireMesh(t, mQuad)
}

func TestWireframeBuiltReplaceFalseAndMaterial(t *testing.T) {
	root := scene3d.NewNode("root")
	cubeNode := scene3d.NewNode("cube")
	_ = root.AddChild(cubeNode)
	origMat := scenemodel.Material{
		Name:      "glass",
		BaseColor: math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1},
		Roughness: 0.1,
		Metallic:  0.0,
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": cubeNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   cubeNode,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:       makeWireTestCube(1.0),
				MeshID:     1,
				Material:   origMat,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	rep, err := WireframeBuilt(b, WireframeOptions{
		Thickness:     0.015,
		Sides:         6,
		SkipDiagonals: true,
		Joints:        true,
		Replace:       false,
		Color:         "#00e5ff",
		Metallic:      0.2,
		Roughness:     0.15,
		Emissive:      2.5,
	})
	if err != nil {
		t.Fatalf("WireframeBuilt replace=false: %v", err)
	}
	if rep.Parts != 1 || rep.Struts != 12 || rep.Joints != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	parts := b.Drawables[0].Parts
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts (original + wireframe), got %d", len(parts))
	}
	if parts[0].Material.Name != "glass" || parts[0].MaterialID != 1 {
		t.Fatalf("original part material altered: %+v (id=%d)", parts[0].Material, parts[0].MaterialID)
	}
	if parts[1].Material.Name != "wireframe" || parts[1].MaterialID == parts[0].MaterialID {
		t.Fatalf("expected distinct wireframe material slot, got name=%q id=%d", parts[1].Material.Name, parts[1].MaterialID)
	}
	if parts[1].Material.Emissive.Z <= 1.0 || parts[1].Material.Emissive.Y <= 1.0 {
		t.Fatalf("expected glowing cyan emissive, got %+v", parts[1].Material.Emissive)
	}
	if rep.After.Triangles != len(parts[0].Mesh.Indices)/3+len(parts[1].Mesh.Indices)/3 {
		t.Fatalf("After.Triangles=%d does not match combined parts (%d + %d)",
			rep.After.Triangles, len(parts[0].Mesh.Indices)/3, len(parts[1].Mesh.Indices)/3)
	}
}

func TestWireframeDeterminism(t *testing.T) {
	cube := makeWireTestCube(1.0)
	opts := WireframeOptions{
		Thickness:     0.02,
		Sides:         8,
		SkipDiagonals: true,
		Joints:        true,
		Replace:       true,
	}
	m1, r1, err := WireframeMesh(cube, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	m2, r2, err := WireframeMesh(cube, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1 != r2 {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}
	if !slices.Equal(m1.Positions, m2.Positions) ||
		!slices.Equal(m1.Normals, m2.Normals) ||
		!slices.Equal(m1.UVs, m2.UVs) ||
		!slices.Equal(m1.Tangents, m2.Tangents) ||
		!slices.Equal(m1.Indices, m2.Indices) {
		t.Fatalf("wireframe output not deterministic")
	}
}

func TestWireframeValidationErrors(t *testing.T) {
	cube := makeWireTestCube(1.0)
	cases := []struct {
		name string
		opts WireframeOptions
	}{
		{"negative thickness", WireframeOptions{Thickness: -0.01}},
		{"sides too low", WireframeOptions{Thickness: 0.01, Sides: 2}},
		{"sides too high", WireframeOptions{Thickness: 0.01, Sides: 64}},
		{"min-angle out of range", WireframeOptions{Thickness: 0.01, MinAngleDeg: 190}},
		{"metallic out of range", WireframeOptions{Thickness: 0.01, Metallic: 1.5}},
		{"roughness out of range", WireframeOptions{Thickness: 0.01, Roughness: -0.1}},
		{"emissive negative", WireframeOptions{Thickness: 0.01, Emissive: -1}},
		{"bad hex color", WireframeOptions{Thickness: 0.01, Color: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := WireframeMesh(cube, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WireframeBuilt(nil, WireframeOptions{Thickness: 0.01}); err == nil {
		t.Fatal("expected error for nil built scene")
	}
}
