package authormeshcatapult

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mcagHardEdgedUnitCube builds a unit cube [-0.5, 0.5]^3 with 24 split vertices
// (4 per face, distinct UVs and face normals) and 12 triangles.
func mcagHardEdgedUnitCube(scale float32) *scenemodel.Built {
	h := 0.5 * scale
	type faceDef struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}
	faces := []faceDef{
		{ // +Z
			n: math3d.Vec3{Z: 1},
			v: [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}},
		},
		{ // -Z
			n: math3d.Vec3{Z: -1},
			v: [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}},
		},
		{ // +X
			n: math3d.Vec3{X: 1},
			v: [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}},
		},
		{ // -X
			n: math3d.Vec3{X: -1},
			v: [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}},
		},
		{ // +Y
			n: math3d.Vec3{Y: 1},
			v: [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}},
		},
		{ // -Y
			n: math3d.Vec3{Y: -1},
			v: [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}},
		},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)

	for fi, f := range faces {
		base := uint32(fi * 4)
		for _, p := range f.v {
			positions = append(positions, p)
			normals = append(normals, f.n)
		}
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	return mcagWrapSingleMesh("cube", render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	})
}

func mcagWrapSingleMesh(name string, m render3d.Mesh) *scenemodel.Built {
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
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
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

// mcagBumpyCubeHighPoly builds a cube with one corner protruding further out
// to exercise per-vertex high-poly envelope fitting and smoothing.
func mcagBumpyCubeHighPoly(baseScale float32, bumpCorner float32) *scenemodel.Built {
	b := mcagHardEdgedUnitCube(baseScale)
	m := &b.Drawables[0].Parts[0].Mesh
	for i, p := range m.Positions {
		if p.X > 0 && p.Y > 0 && p.Z > 0 {
			m.Positions[i] = math3d.Vec3{
				X: p.X + bumpCorner,
				Y: p.Y + bumpCorner,
				Z: p.Z + bumpCorner,
			}
		}
	}
	return b
}

func mcagMeshBounds(m *render3d.Mesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.Positions {
		v := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		for a := range 3 {
			if v[a] < bMin[a] {
				bMin[a] = v[a]
			}
			if v[a] > bMax[a] {
				bMax[a] = v[a]
			}
		}
	}
	return bMin, bMax
}

func TestMeshCageHardEdgedCubeWeldedTopology(t *testing.T) {
	low := mcagHardEdgedUnitCube(1.0)
	origMesh := low.Drawables[0].Parts[0].Mesh
	origIndices := append([]uint32(nil), origMesh.Indices...)
	origUVs := append([]math3d.Vec2(nil), origMesh.UVs...)
	origMin, origMax := mcagMeshBounds(&origMesh)

	// Record which original vertex indices shared each quantized corner.
	cornerGroups := make(map[mcagPosKey][]int)
	for i, p := range origMesh.Positions {
		k := mcagQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		cornerGroups[k] = append(cornerGroups[k], i)
	}
	if len(cornerGroups) != 8 {
		t.Fatalf("expected 8 unique corners, got %d", len(cornerGroups))
	}

	opts := DefaultMeshCageOptions()
	opts.Push = 0.05
	rep, err := BuildMeshCageBuilt(low, nil, opts)
	if err != nil {
		t.Fatalf("BuildMeshCageBuilt: %v", err)
	}

	if rep.Vertices != 24 || rep.Triangles != 12 {
		t.Fatalf("expected 24 verts and 12 tris, got %d verts and %d tris", rep.Vertices, rep.Triangles)
	}
	if !rep.TopologyPreserved {
		t.Fatalf("expected TopologyPreserved=true")
	}
	if rep.UsedHighPoly {
		t.Fatalf("expected UsedHighPoly=false")
	}
	if math.Abs(rep.MinPush-0.05) > 1e-9 || math.Abs(rep.MaxPush-0.05) > 1e-9 || math.Abs(rep.AvgPush-0.05) > 1e-9 {
		t.Fatalf("unexpected push stats: min=%v max=%v avg=%v", rep.MinPush, rep.MaxPush, rep.AvgPush)
	}

	cage := &low.Drawables[0].Parts[0].Mesh
	if len(cage.Positions) != 24 || len(cage.Indices) != len(origIndices) || len(cage.UVs) != len(origUVs) {
		t.Fatalf("topology or UVs changed: pos=%d idx=%d uv=%d", len(cage.Positions), len(cage.Indices), len(cage.UVs))
	}
	for i := range origIndices {
		if cage.Indices[i] != origIndices[i] {
			t.Fatalf("index[%d] changed from %d to %d", i, origIndices[i], cage.Indices[i])
		}
	}
	for i := range origUVs {
		if cage.UVs[i] != origUVs[i] {
			t.Fatalf("uv[%d] changed from %v to %v", i, origUVs[i], cage.UVs[i])
		}
	}

	// Verify coincident corner vertices remained welded (zero split gaps!).
	for _, group := range cornerGroups {
		ref := cage.Positions[group[0]]
		for _, idx := range group[1:] {
			p := cage.Positions[idx]
			dx := float64(p.X - ref.X)
			dy := float64(p.Y - ref.Y)
			dz := float64(p.Z - ref.Z)
			if math.Sqrt(dx*dx+dy*dy+dz*dz) > 1e-6 {
				t.Fatalf("split gap at corner group %v: %v vs %v", group, ref, p)
			}
		}
	}

	// Verify symmetric outward expansion: each corner moves along (±1,±1,±1)/sqrt(3) by 0.05.
	cageMin, cageMax := mcagMeshBounds(cage)
	expectedDelta := 0.05 / math.Sqrt(3)
	for a := range 3 {
		if math.Abs((origMin[a]-cageMin[a])-expectedDelta) > 1e-4 {
			t.Fatalf("axis %d min expansion got %v, want %v", a, origMin[a]-cageMin[a], expectedDelta)
		}
		if math.Abs((cageMax[a]-origMax[a])-expectedDelta) > 1e-4 {
			t.Fatalf("axis %d max expansion got %v, want %v", a, cageMax[a]-origMax[a], expectedDelta)
		}
	}
}

func TestMeshCageHighPolyAutoFit(t *testing.T) {
	low := mcagHardEdgedUnitCube(1.0)
	high := mcagBumpyCubeHighPoly(1.04, 0.06)

	opts := DefaultMeshCageOptions()
	opts.Push = 0.01
	opts.Margin = 0.01
	opts.SmoothPasses = 0

	rep, err := BuildMeshCageBuilt(low, high, opts)
	if err != nil {
		t.Fatalf("BuildMeshCageBuilt with high-poly: %v", err)
	}
	if !rep.UsedHighPoly {
		t.Fatalf("expected UsedHighPoly=true")
	}
	if rep.TotalHighVerts != 24 {
		t.Fatalf("expected TotalHighVerts=24, got %d", rep.TotalHighVerts)
	}
	if rep.MaxPush <= opts.Push {
		t.Fatalf("expected auto-fit MaxPush > Push (%v), got %v", opts.Push, rep.MaxPush)
	}
	if rep.EnclosedHighVerts != rep.TotalHighVerts {
		t.Fatalf("expected all high-poly verts enclosed (%d/%d)", rep.EnclosedHighVerts, rep.TotalHighVerts)
	}
}

func TestMeshCageRelativeAndSmoothPasses(t *testing.T) {
	// Relative=true scales push by bbox diagonal (sqrt(3) for unit cube).
	lowRel := mcagHardEdgedUnitCube(1.0)
	optsRel := DefaultMeshCageOptions()
	optsRel.Push = 0.1
	optsRel.Relative = true
	repRel, err := BuildMeshCageBuilt(lowRel, nil, optsRel)
	if err != nil {
		t.Fatalf("BuildMeshCageBuilt relative: %v", err)
	}
	wantPush := 0.1 * math.Sqrt(3)
	if math.Abs(repRel.AvgPush-wantPush) > 1e-5 {
		t.Fatalf("relative AvgPush=%v, want %v", repRel.AvgPush, wantPush)
	}

	// SmoothPasses=0 vs SmoothPasses=3 on bumpy high-poly: smoothing reduces peak variance.
	low0 := mcagHardEdgedUnitCube(1.0)
	high := mcagBumpyCubeHighPoly(1.0, 0.08)
	opts0 := DefaultMeshCageOptions()
	opts0.Push = 0.01
	opts0.SmoothPasses = 0
	rep0, err := BuildMeshCageBuilt(low0, high, opts0)
	if err != nil {
		t.Fatalf("SmoothPasses=0: %v", err)
	}

	low3 := mcagHardEdgedUnitCube(1.0)
	opts3 := opts0
	opts3.SmoothPasses = 3
	rep3, err := BuildMeshCageBuilt(low3, high, opts3)
	if err != nil {
		t.Fatalf("SmoothPasses=3: %v", err)
	}

	spread0 := rep0.MaxPush - rep0.MinPush
	spread3 := rep3.MaxPush - rep3.MinPush
	if spread3 >= spread0 {
		t.Fatalf("expected SmoothPasses=3 to reduce push spread: spread0=%v spread3=%v", spread0, spread3)
	}

	// MaxPush clamping.
	lowClamp := mcagHardEdgedUnitCube(1.0)
	optsClamp := opts0
	optsClamp.MaxPush = 0.05
	repClamp, err := BuildMeshCageBuilt(lowClamp, high, optsClamp)
	if err != nil {
		t.Fatalf("MaxPush clamp: %v", err)
	}
	if repClamp.MaxPush > 0.05+1e-9 {
		t.Fatalf("expected MaxPush <= 0.05, got %v", repClamp.MaxPush)
	}
}

func TestMeshCageDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	highPath := filepath.Join(dir, "high.glb")
	out1 := filepath.Join(dir, "cage1.glb")
	out2 := filepath.Join(dir, "cage2.glb")

	lowBytes, _, err := sceneexportglb.ExportGLB(mcagHardEdgedUnitCube(1.0), nil)
	if err != nil {
		t.Fatalf("export low: %v", err)
	}
	if err := os.WriteFile(lowPath, lowBytes, 0o644); err != nil {
		t.Fatalf("write low: %v", err)
	}
	highBytes, _, err := sceneexportglb.ExportGLB(mcagBumpyCubeHighPoly(1.03, 0.05), nil)
	if err != nil {
		t.Fatalf("export high: %v", err)
	}
	if err := os.WriteFile(highPath, highBytes, 0o644); err != nil {
		t.Fatalf("write high: %v", err)
	}

	opts := DefaultMeshCageOptions()
	opts.HighPath = highPath
	opts.Push = 0.02
	opts.SmoothPasses = 2

	rep1, err := BuildMeshCageGLB(lowPath, out1, opts)
	if err != nil {
		t.Fatalf("BuildMeshCageGLB run 1: %v", err)
	}
	rep2, err := BuildMeshCageGLB(lowPath, out2, opts)
	if err != nil {
		t.Fatalf("BuildMeshCageGLB run 2: %v", err)
	}

	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles ||
		rep1.MinPush != rep2.MinPush || rep1.MaxPush != rep2.MaxPush ||
		rep1.AvgPush != rep2.AvgPush || rep1.EnclosedHighVerts != rep2.EnclosedHighVerts {
		t.Fatalf("non-deterministic reports:\nrep1=%+v\nrep2=%+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if len(b1) == 0 || len(b1) != len(b2) {
		t.Fatalf("GLB size mismatch: %d vs %d", len(b1), len(b2))
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("GLB output differs at byte %d", i)
		}
	}
}

func TestMeshCageInvalidOptions(t *testing.T) {
	low := mcagHardEdgedUnitCube(1.0)
	cases := []struct {
		name string
		mod  func(*MeshCageOptions)
	}{
		{"negative push", func(o *MeshCageOptions) { o.Push = -0.01 }},
		{"nan push", func(o *MeshCageOptions) { o.Push = math.NaN() }},
		{"negative margin", func(o *MeshCageOptions) { o.Margin = -0.001 }},
		{"negative max-push", func(o *MeshCageOptions) { o.MaxPush = -0.1 }},
		{"negative search-radius", func(o *MeshCageOptions) { o.SearchRadius = -1 }},
		{"smooth-passes negative", func(o *MeshCageOptions) { o.SmoothPasses = -1 }},
		{"smooth-passes too large", func(o *MeshCageOptions) { o.SmoothPasses = 17 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCageOptions()
			tc.mod(&opts)
			if _, err := BuildMeshCageBuilt(low, nil, opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := BuildMeshCageBuilt(nil, nil, DefaultMeshCageOptions()); err == nil {
		t.Fatalf("expected error for nil low scene")
	}
}
