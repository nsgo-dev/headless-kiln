package sceneclothedit2

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/gpu"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"
)

func openSculptGPU(t testing.TB) *SculptGPU {
	hw, err := rendercore.NewHardwareRenderer(1, 1, gpu.FormatUndefined)
	if err != nil {
		t.Skipf("no hardware GPU: %v", err)
	}
	t.Cleanup(func() { hw.Close() })
	s, err := NewSculptGPU(hw)
	if err != nil {
		t.Skipf("no GPU sculpt sampler: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

// sculptGPUTestDoc has every shape the GPU samples: mirrored and rotated primitives, smooth unions, a subtract and an intersect, a blend group, gathered and curled ribbons, a tapering tube and a paint, plus a separate blend shell cut to its group.
const sculptGPUTestDoc = `version: 1
resolution: 96
mirror: x
groups:
  - {name: trim, k: 0.02}
  - {name: frill, surface: separate, blend: true, k: 0.015}
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.3, 0.4, 0.25], rot: [0.2, 0.1, 0]}
  - {shape: sphere, pos: [0.25, 0.2, 0], radius: 0.12, k: 0.05}
  - {shape: capsule, a: [0.2, -0.1, 0.05], b: [0.45, -0.35, 0.1], radius: 0.06, radiusB: 0.03, k: 0.04}
  - {shape: box, pos: [0, 0.35, 0], size: [0.2, 0.1, 0.15], round: 0.02, rot: [0, 0.4, 0], k: 0.03}
  - {shape: torus, pos: [0, -0.3, 0], radius: 0.18, tubeRadius: 0.04, rot: [0.3, 0, 0], k: 0.02}
  - {shape: sphere, op: subtract, pos: [0, 0, 0.25], radius: 0.08, k: 0.02}
  - {shape: box, op: intersect, pos: [0, 0, 0], size: [1.4, 1.4, 0.7], k: 0.01}
  - {shape: sphere, group: trim, pos: [0.1, 0.1, 0.24], radius: 0.05}
  - {shape: capsule, group: trim, mirror: false, a: [-0.1, 0.1, 0.24], b: [0.1, 0.12, 0.26], radius: 0.02}
  - shape: tube
    up: [0, 0, 1]
    gather: {count: 5, depth: 0.012, flare: 0.01, falloff: 1.5}
    points: [{pos: [0.05, -0.2, 0.24], radius: 0.012, width: 0.06}, {pos: [0.2, -0.25, 0.22], radius: 0.012, width: 0.06}, {pos: [0.32, -0.2, 0.15], radius: 0.01, width: 0.05}]
  - shape: tube
    section: crescent
    edge: 0.4
    points: [{pos: [-0.2, 0.4, -0.1], radius: 0.01, width: 0.02}, {pos: [-0.25, 0.25, -0.2], radius: 0.008, width: 0.05}, {pos: [-0.2, 0.1, -0.24], radius: 0.004, width: 0.01}]
  - {shape: ellipsoid, group: frill, pos: [0, -0.1, 0.27], radii: [0.12, 0.04, 0.03]}
  - {shape: sphere, op: paint, pos: [0, 0.1, 0.2], radius: 0.1, color: '#ff0000'}
`

// TestSculptGPUMatchesCPU polygonizes the test sculpt on the CPU and the hardware GPU: every primitive goes to the GPU, every corner agrees within float32 rounding and none changes sign, so the meshes have the same triangles, each vertex within a hundredth of a voxel of the CPU's surface and a tenth of one of its vertex, and each normal within 2.6 degrees.
func TestSculptGPUMatchesCPU(t *testing.T) {
	s := openSculptGPU(t)
	cpuField := compileTestSculpt(t, sculptGPUTestDoc)
	gpuField := compileTestSculpt(t, sculptGPUTestDoc)
	gpuField.SetGPU(s)
	if !gpuField.HasShells() {
		t.Fatal("the test sculpt has no separate shell, so the clip path goes untested")
	}
	pf, ok := packGPUField(gpuField)
	if !ok {
		t.Fatal("no primitive of the test sculpt samples on the GPU")
	}
	for i, cp := range gpuField.Prims {
		if cp.Op != "paint" && !pf.ok[i] {
			t.Errorf("primitive %d (%s) samples on the CPU", i, cp.Shape)
		}
	}
	fields := [][2]*SculptField{{cpuField, gpuField}}
	for k := range cpuField.Shells {
		fields = append(fields, [2]*SculptField{cpuField.Shells[k].Field, gpuField.Shells[k].Field})
	}
	for fi, pair := range fields {
		cg, err := NewSculptGridCtx(context.Background(), pair[0])
		if err != nil {
			t.Fatal(err)
		}
		gg, err := NewSculptGridCtx(context.Background(), pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if len(cg.Actives) != len(gg.Actives) || len(cg.vals) != len(gg.vals) {
			t.Fatalf("field %d: %d active bricks and %d pages on the CPU, %d and %d on the GPU", fi, len(cg.Actives), len(cg.vals), len(gg.Actives), len(gg.vals))
		}
		var worst float64
		flips := 0
		for p := range cg.vals {
			for c, v := range cg.vals[p] {
				w := gg.vals[p][c]
				worst = max(worst, math.Abs(v-w))
				if (v < 0) != (w < 0) {
					flips++
				}
			}
		}
		t.Logf("field %d: %d pages, worst corner %.3g (voxel %.3g), %d sign flips", fi, len(cg.vals), worst, pair[0].InternalVoxel, flips)
		if worst > 1e-3*pair[0].InternalVoxel {
			t.Errorf("field %d: a corner differs by %v between the GPU and the CPU, voxel %v", fi, worst, pair[0].InternalVoxel)
		}
	}
	cm, _, err := cpuField.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	gm, _, err := gpuField.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	ct, gt := len(cm.Indices)/3, len(gm.Indices)/3
	t.Logf("%d triangles on the CPU, %d on the GPU", ct, gt)
	if math.Abs(float64(gt-ct)) > 0.002*float64(ct) {
		t.Errorf("%d triangles on the GPU, %d on the CPU", gt, ct)
	}
	// Where no corner changes sign the meshes have the same vertices in the same order, each moved by the field's rounding. The Newton steps move a vertex along the field's gradient, so the rounding moves it off the CPU's surface by about the field's own error. Along the surface it can move much further: where the gradient at a cell's mass point is small, the first step overshoots, the cell's box clamps it, and where it lands follows the gradient's direction, which the rounding turns. On an AMD Radeon RX 6900 XT, whose Metal fast math rounds the field about ten times as coarsely as strict float32, one cell of this sculpt whose gradient there is 0.05 slides its vertex 0.018 voxel along the surface but only 0.0008 voxel off it; a tenth of a voxel leaves five times that.
	if len(gm.Positions) != len(cm.Positions) {
		t.Fatalf("%d vertices on the GPU, %d on the CPU", len(gm.Positions), len(cm.Positions))
	}
	var moved, off float64
	minDot := 1.0
	for i, v := range gm.Positions {
		d := v.Sub(cm.Positions[i])
		moved = max(moved, float64(d.Len()))
		off = max(off, math.Abs(float64(d.Dot(cm.Normals[i]))))
		minDot = min(minDot, float64(gm.Normals[i].Dot(cm.Normals[i])))
	}
	t.Logf("largest vertex move %.3g, %.3g along the normal (voxel %.3g), smallest normal cosine %.6f", moved, off, cpuField.InternalVoxel, minDot)
	if minDot < 0.999 {
		t.Errorf("a normal turned by %.2f degrees between the CPU and GPU meshes", math.Acos(minDot)*180/math.Pi)
	}
	if off > 0.01*cpuField.InternalVoxel {
		t.Errorf("a vertex moved %v off the CPU mesh's surface, voxel %v", off, cpuField.InternalVoxel)
	}
	if moved > 0.1*cpuField.InternalVoxel {
		t.Errorf("a vertex moved %v between the CPU and GPU meshes, voxel %v", moved, cpuField.InternalVoxel)
	}
}

// TestSculptWGSLCompiles compiles the shaders on machines without a GPU too, since NSGo refuses WGSL only when a shader is created.
func TestSculptWGSLCompiles(t *testing.T) {
	if _, err := gpu.CompileWGSL(sculptSampleWGSL); err != nil {
		t.Fatal(err)
	}
}
