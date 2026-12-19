package authormeshlightmap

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

// mjtrMakeSplitCubeBuilt builds a unit cube [0,1]^3 with 24 vertices (4 per face,
// 8 unique corner positions split 3 ways across UV/hard-edge seams).
func mjtrMakeSplitCubeBuilt() *scenemodel.Built {
	type faceSpec struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceSpec{
		// +Z front
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		// -Z back
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		// +X right
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		// -X left
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		// +Y top
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		// -Y bottom
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	faceUVs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, faceUVs[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "rock",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

// mjtrMakeGridBuilt creates an NxN planar grid on the XZ plane at y = 0.5 for noise coherence tests.
func mjtrMakeGridBuilt(n int, size float64) *scenemodel.Built {
	positions := make([]math3d.Vec3, 0, n*n)
	normals := make([]math3d.Vec3, 0, n*n)
	var indices []uint32
	for j := range n {
		for i := range n {
			x := float32(float64(i) / float64(n-1) * size)
			z := float32(float64(j) / float64(n-1) * size)
			positions = append(positions, math3d.Vec3{X: x, Y: 0.5, Z: z})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
		}
	}
	for j := range n - 1 {
		for i := range n - 1 {
			v0 := uint32(j*n + i)
			v1 := v0 + 1
			v2 := v0 + uint32(n)
			v3 := v2 + 1
			indices = append(indices, v0, v2, v1, v1, v2, v3)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "grid",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
					},
				},
			},
		},
		Meshes: 1,
	}
}

func mjtrAssertSeamsWelded(t *testing.T, orig, moved []math3d.Vec3) {
	t.Helper()
	groups := make(map[mjtrPosKey][]int)
	for i, p := range orig {
		k := mjtrQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		groups[k] = append(groups[k], i)
	}
	for k, idxs := range groups {
		first := moved[idxs[0]]
		for _, idx := range idxs[1:] {
			got := moved[idx]
			dx := math.Abs(float64(got.X - first.X))
			dy := math.Abs(float64(got.Y - first.Y))
			dz := math.Abs(float64(got.Z - first.Z))
			if dx > 1e-6 || dy > 1e-6 || dz > 1e-6 {
				t.Fatalf("seam crack at key %+v: vert %d moved to %+v, vert %d moved to %+v",
					k, idxs[0], first, idx, got)
			}
		}
	}
}

func TestMeshJitterModesAndSeamWelding(t *testing.T) {
	for _, mode := range []string{"uniform", "normal", "axes"} {
		t.Run(mode, func(t *testing.T) {
			b := mjtrMakeSplitCubeBuilt()
			orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

			opts := DefaultMeshJitterOptions()
			opts.Mode = mode
			opts.Amount = 0.08
			opts.Seed = 42

			rep, err := JitterMeshBuilt(b, opts)
			if err != nil {
				t.Fatalf("JitterMeshBuilt(%s): %v", mode, err)
			}
			if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 24 || rep.UniquePositions != 8 {
				t.Fatalf("unexpected counts: %+v", rep)
			}
			if rep.MaxDisplacement <= 0 || rep.MeanDisplacement <= 0 {
				t.Fatalf("expected positive displacement, got max=%v mean=%v", rep.MaxDisplacement, rep.MeanDisplacement)
			}

			moved := b.Drawables[0].Parts[0].Mesh.Positions
			mjtrAssertSeamsWelded(t, orig, moved)

			if mode == "uniform" || mode == "normal" {
				if rep.MaxDisplacement > opts.Amount+1e-5 {
					t.Fatalf("%s mode max displacement %v exceeded amount %v", mode, rep.MaxDisplacement, opts.Amount)
				}
			}

			if mode == "normal" {
				// For a unit cube [0,1]^3, each welded corner normal is (+/-1, +/-1, +/-1) / sqrt(3).
				// Displacement must be collinear with the corner normal!
				invSqrt3 := 1.0 / math.Sqrt(3.0)
				for i := range orig {
					o := orig[i]
					m := moved[i]
					dx, dy, dz := float64(m.X-o.X), float64(m.Y-o.Y), float64(m.Z-o.Z)
					nx := invSqrt3
					if o.X < 0.5 {
						nx = -invSqrt3
					}
					ny := invSqrt3
					if o.Y < 0.5 {
						ny = -invSqrt3
					}
					nz := invSqrt3
					if o.Z < 0.5 {
						nz = -invSqrt3
					}
					dot := dx*nx + dy*ny + dz*nz
					px, py, pz := dx-dot*nx, dy-dot*ny, dz-dot*nz
					perp := math.Sqrt(px*px + py*py + pz*pz)
					if perp > 1e-4 {
						t.Fatalf("normal mode vert %d displaced off-normal by %v (delta=(%v,%v,%v), n=(%v,%v,%v))",
							i, perp, dx, dy, dz, nx, ny, nz)
					}
				}
			}
		})
	}
}

func TestMeshJitterAxesMask(t *testing.T) {
	b := mjtrMakeSplitCubeBuilt()
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshJitterOptions()
	opts.Mode = "axes"
	opts.Axes = "XZ"
	opts.Amount = 0.1
	opts.Seed = 7

	rep, err := JitterMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("JitterMeshBuilt: %v", err)
	}
	if rep.Axes != "xz" {
		t.Fatalf("expected canonical axes xz, got %q", rep.Axes)
	}

	moved := b.Drawables[0].Parts[0].Mesh.Positions
	movedXZ := false
	for i := range orig {
		if math.Abs(float64(moved[i].Y-orig[i].Y)) > 1e-6 {
			t.Fatalf("vert %d Y changed with axes=xz: %v -> %v", i, orig[i].Y, moved[i].Y)
		}
		if math.Abs(float64(moved[i].X-orig[i].X)) > 1e-5 || math.Abs(float64(moved[i].Z-orig[i].Z)) > 1e-5 {
			movedXZ = true
		}
	}
	if !movedXZ {
		t.Fatal("expected X/Z movement with axes=xz")
	}
}

func TestMeshJitterLockBase(t *testing.T) {
	b := mjtrMakeSplitCubeBuilt()
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshJitterOptions()
	opts.Amount = 0.1
	opts.LockBase = true
	opts.Seed = 11

	rep, err := JitterMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("JitterMeshBuilt: %v", err)
	}
	// Bottom 4 corners appear 3 times each in the 24-vertex split cube = 12 locked vertices.
	if rep.VerticesLocked != 12 {
		t.Fatalf("expected 12 locked base vertices, got %d", rep.VerticesLocked)
	}

	moved := b.Drawables[0].Parts[0].Mesh.Positions
	topMoved := false
	for i := range orig {
		if orig[i].Y <= 1e-5 {
			if moved[i] != orig[i] {
				t.Fatalf("base vert %d moved despite LockBase: %+v -> %+v", i, orig[i], moved[i])
			}
		} else if moved[i] != orig[i] {
			topMoved = true
		}
	}
	if !topMoved {
		t.Fatal("expected top vertices to displace when LockBase=true")
	}
}

func TestMeshJitterUniformityCoherence(t *testing.T) {
	// Compare adjacent-vertex displacement difference at Uniformity=1.0 (smooth noise)
	// vs Uniformity=0.0 (sharp per-vertex hash) on a dense planar grid.
	avgNeighborDiff := func(uniformity float64) float64 {
		const n = 12
		b := mjtrMakeGridBuilt(n, 1.0)
		orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

		opts := DefaultMeshJitterOptions()
		opts.Mode = "axes"
		opts.Axes = "y"
		opts.Amount = 0.2
		opts.Uniformity = uniformity
		opts.Frequency = 1.5
		opts.Seed = 99

		if _, err := JitterMeshBuilt(b, opts); err != nil {
			t.Fatalf("JitterMeshBuilt(uniformity=%v): %v", uniformity, err)
		}
		moved := b.Drawables[0].Parts[0].Mesh.Positions
		var sumDiff float64
		count := 0
		for j := range n {
			for i := range n - 1 {
				idx0 := j*n + i
				idx1 := idx0 + 1
				d0 := float64(moved[idx0].Y - orig[idx0].Y)
				d1 := float64(moved[idx1].Y - orig[idx1].Y)
				sumDiff += math.Abs(d1 - d0)
				count++
			}
		}
		return sumDiff / float64(count)
	}

	sharpDiff := avgNeighborDiff(0.0)
	smoothDiff := avgNeighborDiff(1.0)
	if smoothDiff >= sharpDiff*0.5 {
		t.Fatalf("expected uniformity=1.0 smooth noise to be much more spatially coherent than uniformity=0.0: smoothDiff=%v sharpDiff=%v",
			smoothDiff, sharpDiff)
	}
}

func TestMeshJitterDeterminismAndSeeds(t *testing.T) {
	run := func(seed int64) []math3d.Vec3 {
		b := mjtrMakeSplitCubeBuilt()
		opts := DefaultMeshJitterOptions()
		opts.Amount = 0.07
		opts.Uniformity = 0.35
		opts.Seed = seed
		if _, err := JitterMeshBuilt(b, opts); err != nil {
			t.Fatalf("JitterMeshBuilt(seed=%d): %v", seed, err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}

	a1 := run(123)
	a2 := run(123)
	b1 := run(456)

	for i := range a1 {
		if a1[i] != a2[i] {
			t.Fatalf("non-deterministic output at vert %d: %+v vs %+v", i, a1[i], a2[i])
		}
	}
	differs := false
	for i := range a1 {
		if a1[i] != b1[i] {
			differs = true
			break
		}
	}
	if !differs {
		t.Fatal("different seeds produced identical vertex positions")
	}
}

func TestMeshJitterInvalidOptions(t *testing.T) {
	b := mjtrMakeSplitCubeBuilt()

	if _, err := JitterMeshBuilt(nil, DefaultMeshJitterOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	badCases := []struct {
		name   string
		mutate func(*MeshJitterOptions)
	}{
		{"zero amount", func(o *MeshJitterOptions) { o.Amount = 0 }},
		{"negative amount", func(o *MeshJitterOptions) { o.Amount = -0.1 }},
		{"nan amount", func(o *MeshJitterOptions) { o.Amount = math.NaN() }},
		{"bad mode", func(o *MeshJitterOptions) { o.Mode = "spiral" }},
		{"bad axes", func(o *MeshJitterOptions) { o.Axes = "xyw" }},
		{"uniformity < 0", func(o *MeshJitterOptions) { o.Uniformity = -0.01 }},
		{"uniformity > 1", func(o *MeshJitterOptions) { o.Uniformity = 1.01 }},
		{"zero frequency", func(o *MeshJitterOptions) { o.Frequency = 0 }},
		{"negative frequency", func(o *MeshJitterOptions) { o.Frequency = -2.0 }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshJitterOptions()
			tc.mutate(&opts)
			if _, err := JitterMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := JitterMeshGLB("", "out.glb", DefaultMeshJitterOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := JitterMeshGLB("in.glb", "", DefaultMeshJitterOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}

func TestMeshJitterGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-jittered.glb")

	glb, _, err := sceneexportglb.ExportGLB(mjtrMakeSplitCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshJitterOptions()
	opts.Amount = 0.06
	opts.LockBase = true
	opts.Seed = 21

	rep, err := JitterMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("JitterMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.VerticesProcessed != 24 || rep.UniquePositions != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}
