package authormeshchest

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

func muvpBuildCubeNoUVs(size float32) *scenemodel.Built {
	h := size * 0.5
	positions := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, // 0
		{X: +h, Y: -h, Z: -h}, // 1
		{X: +h, Y: +h, Z: -h}, // 2
		{X: -h, Y: +h, Z: -h}, // 3
		{X: -h, Y: -h, Z: +h}, // 4
		{X: +h, Y: -h, Z: +h}, // 5
		{X: +h, Y: +h, Z: +h}, // 6
		{X: -h, Y: +h, Z: +h}, // 7
	}
	indices := []uint32{
		// +Z (front)
		4, 5, 6, 4, 6, 7,
		// -Z (back)
		1, 0, 3, 1, 3, 2,
		// +X (right)
		5, 1, 2, 5, 2, 6,
		// -X (left)
		0, 4, 7, 0, 7, 3,
		// +Y (top)
		7, 6, 2, 7, 2, 3,
		// -Y (bottom)
		0, 1, 5, 0, 5, 4,
	}
	return muvpWrapMeshBuilt("cube", render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	})
}

func muvpBuildCylinderNoUVs(radius, height float32, segs int) *scenemodel.Built {
	halfH := height * 0.5
	positions := make([]math3d.Vec3, 0, segs*2+2)
	for i := range segs {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		x := float32(math.Sin(ang)) * radius
		z := float32(math.Cos(ang)) * radius
		positions = append(positions, math3d.Vec3{X: x, Y: -halfH, Z: z})
		positions = append(positions, math3d.Vec3{X: x, Y: +halfH, Z: z})
	}
	botCenter := uint32(len(positions))
	positions = append(positions, math3d.Vec3{X: 0, Y: -halfH, Z: 0})
	topCenter := uint32(len(positions))
	positions = append(positions, math3d.Vec3{X: 0, Y: +halfH, Z: 0})

	indices := make([]uint32, 0, segs*12)
	for i := range segs {
		next := (i + 1) % segs
		b0 := uint32(i * 2)
		t0 := uint32(i*2 + 1)
		b1 := uint32(next * 2)
		t1 := uint32(next*2 + 1)
		// Side quad
		indices = append(indices, b0, b1, t1, b0, t1, t0)
		// Top cap
		indices = append(indices, topCenter, t0, t1)
		// Bottom cap
		indices = append(indices, botCenter, b1, b0)
	}
	return muvpWrapMeshBuilt("cylinder", render3d.Mesh{
		Positions: positions,
		Indices:   indices,
	})
}

func muvpWrapMeshBuilt(name string, m render3d.Mesh) *scenemodel.Built {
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
							Name:      "test_mat",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.4, W: 1},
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

func muvpTriUVArea(uv0, uv1, uv2 math3d.Vec2) float64 {
	du1 := float64(uv1.X - uv0.X)
	dv1 := float64(uv1.Y - uv0.Y)
	du2 := float64(uv2.X - uv0.X)
	dv2 := float64(uv2.Y - uv0.Y)
	return 0.5 * math.Abs(du1*dv2-du2*dv1)
}

func TestMeshUVProjectBoxUniformCube(t *testing.T) {
	b := muvpBuildCubeNoUVs(2.0)
	opts := DefaultMeshUVProjectOptions()
	rep, err := UVProjectMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("UVProjectMeshBuilt(box): %v", err)
	}

	if rep.PrimitivesProcessed != 1 || rep.VerticesBefore != 8 || rep.VerticesAfter != 24 || rep.Triangles != 12 {
		t.Fatalf("unexpected box report: %+v", rep)
	}
	if rep.Mode != "box" || rep.Axis != "y" {
		t.Fatalf("unexpected mode/axis: %+v", rep)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("expected %d UVs, got %d", len(m.Positions), len(m.UVs))
	}
	if len(m.Tangents) != len(m.Positions) {
		t.Fatalf("expected %d tangents, got %d", len(m.Positions), len(m.Tangents))
	}

	// Each of the 12 triangles on a 2x2x2 cube has world area 2.0 and scale 1.0 -> UV area 2.0.
	for tri := range 12 {
		i0, i1, i2 := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
		area := muvpTriUVArea(m.UVs[i0], m.UVs[i1], m.UVs[i2])
		if math.Abs(area-2.0) > 1e-4 {
			t.Fatalf("tri %d UV area = %v, want 2.0", tri, area)
		}
	}
}

func TestMeshUVProjectAllModesCubeAndCylinder(t *testing.T) {
	modes := []string{"box", "planar", "cylindrical", "spherical"}
	axes := []string{"x", "y", "z"}

	for _, mode := range modes {
		for _, axis := range axes {
			for _, shape := range []string{"cube", "cylinder"} {
				var b *scenemodel.Built
				if shape == "cube" {
					b = muvpBuildCubeNoUVs(1.0)
				} else {
					b = muvpBuildCylinderNoUVs(0.5, 2.0, 16)
				}
				opts := DefaultMeshUVProjectOptions()
				opts.Mode = mode
				opts.Axis = axis
				rep, err := UVProjectMeshBuilt(b, opts)
				if err != nil {
					t.Fatalf("%s/%s/%s: %v", shape, mode, axis, err)
				}
				m := &b.Drawables[0].Parts[0].Mesh
				if len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s/%s/%s: UV count mismatch", shape, mode, axis)
				}
				if rep.PrimitivesProcessed != 1 || rep.Triangles == 0 {
					t.Fatalf("%s/%s/%s: unexpected report %+v", shape, mode, axis, rep)
				}
				for i, uv := range m.UVs {
					if !muvpIsFiniteFloat(float64(uv.X)) || !muvpIsFiniteFloat(float64(uv.Y)) {
						t.Fatalf("%s/%s/%s: non-finite UV at %d: %+v", shape, mode, axis, i, uv)
					}
				}

				// For cylindrical & spherical on the cylinder along its axis, verify no triangle stretches backward across the seam.
				if shape == "cylinder" && axis == "y" && (mode == "cylindrical" || mode == "spherical") {
					tc := len(m.Indices) / 3
					for tri := range tc {
						i0, i1, i2 := m.Indices[tri*3], m.Indices[tri*3+1], m.Indices[tri*3+2]
						u0, u1, u2 := float64(m.UVs[i0].X), float64(m.UVs[i1].X), float64(m.UVs[i2].X)
						uMin := min(u0, min(u1, u2))
						uMax := max(u0, max(u1, u2))
						if uMax-uMin > 0.5+1e-4 {
							t.Fatalf("%s/%s: seam stretch on tri %d: u=(%v, %v, %v)", shape, mode, tri, u0, u1, u2)
						}
					}
				}
			}
		}
	}
}

func TestMeshUVProjectNormalizeAndScale(t *testing.T) {
	// Scale=2.0 doubles UV span relative to Scale=1.0.
	for _, mode := range []string{"box", "planar"} {
		b1 := muvpBuildCubeNoUVs(2.0)
		o1 := DefaultMeshUVProjectOptions()
		o1.Mode = mode
		o1.Scale = 1.0
		r1, err := UVProjectMeshBuilt(b1, o1)
		if err != nil {
			t.Fatalf("%s scale=1: %v", mode, err)
		}

		b2 := muvpBuildCubeNoUVs(2.0)
		o2 := DefaultMeshUVProjectOptions()
		o2.Mode = mode
		o2.Scale = 2.0
		r2, err := UVProjectMeshBuilt(b2, o2)
		if err != nil {
			t.Fatalf("%s scale=2: %v", mode, err)
		}

		spanU1 := r1.UVMax[0] - r1.UVMin[0]
		spanV1 := r1.UVMax[1] - r1.UVMin[1]
		spanU2 := r2.UVMax[0] - r2.UVMin[0]
		spanV2 := r2.UVMax[1] - r2.UVMin[1]
		if math.Abs(spanU2-2*spanU1) > 1e-4 || math.Abs(spanV2-2*spanV1) > 1e-4 {
			t.Fatalf("%s: expected scale=2 to double span: (%v,%v) vs (%v,%v)", mode, spanU1, spanV1, spanU2, spanV2)
		}
	}

	// Normalize=true bounds UVs strictly within [0, 1]^2 for all modes.
	for _, mode := range []string{"box", "planar", "cylindrical", "spherical"} {
		b := muvpBuildCylinderNoUVs(1.5, 3.0, 12)
		opts := DefaultMeshUVProjectOptions()
		opts.Mode = mode
		opts.Scale = 3.5
		opts.Normalize = true
		rep, err := UVProjectMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("normalize %s: %v", mode, err)
		}
		if rep.UVMin[0] < -1e-6 || rep.UVMin[1] < -1e-6 || rep.UVMax[0] > 1+1e-6 || rep.UVMax[1] > 1+1e-6 {
			t.Fatalf("normalize %s: UV bounds out of [0,1]: min=%v max=%v", mode, rep.UVMin, rep.UVMax)
		}
		for i, uv := range b.Drawables[0].Parts[0].Mesh.UVs {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Fatalf("normalize %s: vertex %d UV out of [0,1]: %+v", mode, i, uv)
			}
		}
	}
}

func TestMeshUVProjectGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outA := filepath.Join(dir, "out_a.glb")
	outB := filepath.Join(dir, "out_b.glb")

	b := muvpBuildCubeNoUVs(2.0)
	rawGLB, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, rawGLB, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshUVProjectOptions()
	opts.Mode = "box"
	opts.Scale = 1.5
	opts.RecomputeTangents = true

	repA, err := UVProjectMeshGLB(inPath, outA, opts)
	if err != nil {
		t.Fatalf("UVProjectMeshGLB A: %v", err)
	}
	repB, err := UVProjectMeshGLB(inPath, outB, opts)
	if err != nil {
		t.Fatalf("UVProjectMeshGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB output across runs")
	}

	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("reload glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected mesh count: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != len(prim.Positions) || len(prim.TexCoords0) == 0 {
		t.Fatalf("expected TEXCOORD_0 in exported GLB, got %d UVs for %d positions", len(prim.TexCoords0), len(prim.Positions))
	}
	if len(prim.Tangents) != len(prim.Positions) {
		t.Fatalf("expected TANGENT in exported GLB, got %d tangents for %d positions", len(prim.Tangents), len(prim.Positions))
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "test_mat" {
		t.Fatalf("expected material preserved, got %+v", doc.Materials)
	}
	if repA.VerticesAfter != repB.VerticesAfter || repA.Triangles != 12 {
		t.Fatalf("unexpected reports: A=%+v B=%+v", repA, repB)
	}
}

func TestMeshUVProjectInvalidOptions(t *testing.T) {
	b := muvpBuildCubeNoUVs(1.0)

	if _, err := UVProjectMeshBuilt(nil, DefaultMeshUVProjectOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badMode := DefaultMeshUVProjectOptions()
	badMode.Mode = "triplanar_invalid"
	if _, err := UVProjectMeshBuilt(b, badMode); err == nil {
		t.Fatalf("expected error for invalid mode")
	}

	badAxis := DefaultMeshUVProjectOptions()
	badAxis.Axis = "w"
	if _, err := UVProjectMeshBuilt(b, badAxis); err == nil {
		t.Fatalf("expected error for invalid axis")
	}

	for _, sc := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		badScale := DefaultMeshUVProjectOptions()
		badScale.Scale = sc
		if _, err := UVProjectMeshBuilt(b, badScale); err == nil {
			t.Fatalf("expected error for scale=%v", sc)
		}
	}

	if _, err := UVProjectMeshGLB("", "out.glb", DefaultMeshUVProjectOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := UVProjectMeshGLB("in.glb", "", DefaultMeshUVProjectOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
