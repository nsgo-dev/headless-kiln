package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtrnMakeBoxBuilt(minP, maxP math3d.Vec3) *scenemodel.Built {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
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
	_ = m.GenerateTangents()
	return mtrnWrapMeshBuilt(m)
}

func mtrnWrapMeshBuilt(m render3d.Mesh) *scenemodel.Built {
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

func mtrnSignedVolume(m *render3d.Mesh) float64 {
	tc := mtrnTriCount(m)
	var sum float64
	for t := range tc {
		var i0, i1, i2 uint32
		if len(m.Indices) >= t*3+3 {
			i0, i1, i2 = m.Indices[t*3], m.Indices[t*3+1], m.Indices[t*3+2]
		} else {
			i0, i1, i2 = uint32(t*3), uint32(t*3+1), uint32(t*3+2)
		}
		p0 := m.Positions[i0]
		p1 := m.Positions[i1]
		p2 := m.Positions[i2]
		cx := float64(p1.Y)*float64(p2.Z) - float64(p1.Z)*float64(p2.Y)
		cy := float64(p1.Z)*float64(p2.X) - float64(p1.X)*float64(p2.Z)
		cz := float64(p1.X)*float64(p2.Y) - float64(p1.Y)*float64(p2.X)
		sum += float64(p0.X)*cx + float64(p0.Y)*cy + float64(p0.Z)*cz
	}
	return sum / 6.0
}

func mtrnApproxEq(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestMeshTransformTranslateScaleRotate(t *testing.T) {
	// Single triangle with known vertex (1, 0, 0) and normal (1, 0, 0).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 1, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := mtrnWrapMeshBuilt(m)

	opts := DefaultMeshTransformOptions()
	opts.Scale = [3]float64{2, 2, 2}
	opts.RotateDeg = [3]float64{0, 90, 0}
	opts.Translate = [3]float64{10, 20, 30}

	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	if rep.WindingFlipped {
		t.Fatalf("expected WindingFlipped=false")
	}
	if !mtrnApproxEq(rep.Determinant, 8.0, 1e-9) {
		t.Fatalf("det = %v, want 8", rep.Determinant)
	}

	// (1, 0, 0) -> scale(2) -> (2, 0, 0) -> Ry(+90) -> (0, 0, -2) -> translate -> (10, 20, 28)
	gotP0 := built.Drawables[0].Parts[0].Mesh.Positions[0]
	if !mtrnApproxEq(float64(gotP0.X), 10, 1e-5) ||
		!mtrnApproxEq(float64(gotP0.Y), 20, 1e-5) ||
		!mtrnApproxEq(float64(gotP0.Z), 28, 1e-5) {
		t.Fatalf("pos[0] = %+v, want (10, 20, 28)", gotP0)
	}

	// Normal (1, 0, 0) -> Ry(+90) -> (0, 0, -1)
	gotN0 := built.Drawables[0].Parts[0].Mesh.Normals[0]
	if !mtrnApproxEq(float64(gotN0.X), 0, 1e-5) ||
		!mtrnApproxEq(float64(gotN0.Y), 0, 1e-5) ||
		!mtrnApproxEq(float64(gotN0.Z), -1, 1e-5) {
		t.Fatalf("normal[0] = %+v, want (0, 0, -1)", gotN0)
	}
}

func TestMeshTransformAxisConvertZUpToYUp(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 1, Y: 0, Z: 1},
			{X: 0, Y: 1, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := mtrnWrapMeshBuilt(m)

	opts := DefaultMeshTransformOptions()
	opts.AxisConvert = "z-up-to-y-up"

	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	if rep.WindingFlipped {
		t.Fatalf("z-up-to-y-up should not flip winding")
	}

	// (0, 0, 1) -> (0, 1, 0)
	gotP0 := built.Drawables[0].Parts[0].Mesh.Positions[0]
	if !mtrnApproxEq(float64(gotP0.X), 0, 1e-6) ||
		!mtrnApproxEq(float64(gotP0.Y), 1, 1e-6) ||
		!mtrnApproxEq(float64(gotP0.Z), 0, 1e-6) {
		t.Fatalf("pos[0] = %+v, want (0, 1, 0)", gotP0)
	}
	gotN0 := built.Drawables[0].Parts[0].Mesh.Normals[0]
	if !mtrnApproxEq(float64(gotN0.X), 0, 1e-6) ||
		!mtrnApproxEq(float64(gotN0.Y), 1, 1e-6) ||
		!mtrnApproxEq(float64(gotN0.Z), 0, 1e-6) {
		t.Fatalf("normal[0] = %+v, want (0, 1, 0)", gotN0)
	}

	// Round-trip back with y-up-to-z-up -> (0, 0, 1)
	optsBack := DefaultMeshTransformOptions()
	optsBack.AxisConvert = "y-up-to-z-up"
	if _, err := TransformMeshBuilt(built, optsBack); err != nil {
		t.Fatalf("TransformMeshBuilt back: %v", err)
	}
	gotBack := built.Drawables[0].Parts[0].Mesh.Positions[0]
	if !mtrnApproxEq(float64(gotBack.X), 0, 1e-6) ||
		!mtrnApproxEq(float64(gotBack.Y), 0, 1e-6) ||
		!mtrnApproxEq(float64(gotBack.Z), 1, 1e-6) {
		t.Fatalf("round-trip pos[0] = %+v, want (0, 0, 1)", gotBack)
	}
}

func TestMeshTransformUnitsCMToM(t *testing.T) {
	built := mtrnMakeBoxBuilt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 100, Y: 100, Z: 100})
	opts := DefaultMeshTransformOptions()
	opts.Units = "cm-to-m"

	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	for i := range 3 {
		if !mtrnApproxEq(rep.BoundsBeforeMin[i], 0, 1e-5) || !mtrnApproxEq(rep.BoundsBeforeMax[i], 100, 1e-5) {
			t.Fatalf("unexpected boundsBefore: min=%v max=%v", rep.BoundsBeforeMin, rep.BoundsBeforeMax)
		}
		if !mtrnApproxEq(rep.BoundsAfterMin[i], 0, 1e-5) || !mtrnApproxEq(rep.BoundsAfterMax[i], 1, 1e-5) {
			t.Fatalf("unexpected boundsAfter: min=%v max=%v", rep.BoundsAfterMin, rep.BoundsAfterMax)
		}
	}
}

func TestMeshTransformNegativeScaleWindingAndVolume(t *testing.T) {
	built := mtrnMakeBoxBuilt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 2, Y: 3, Z: 4})
	mesh := &built.Drawables[0].Parts[0].Mesh
	volBefore := mtrnSignedVolume(mesh)
	if !mtrnApproxEq(volBefore, 24.0, 1e-4) {
		t.Fatalf("volBefore = %v, want 24", volBefore)
	}
	origW := make([]float32, len(mesh.Tangents))
	for i, tan := range mesh.Tangents {
		origW[i] = tan.W
	}

	opts := DefaultMeshTransformOptions()
	opts.Scale = [3]float64{-1, 1, 1}
	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	if !rep.WindingFlipped {
		t.Fatalf("expected WindingFlipped=true for negative scale")
	}
	if !mtrnApproxEq(rep.Determinant, -1.0, 1e-9) {
		t.Fatalf("det = %v, want -1", rep.Determinant)
	}

	volAfter := mtrnSignedVolume(mesh)
	if !mtrnApproxEq(volAfter, 24.0, 1e-4) {
		t.Fatalf("volAfter = %v, want +24 (outward winding preserved)", volAfter)
	}
	for i, tan := range mesh.Tangents {
		if tan.W != -origW[i] {
			t.Fatalf("tangent[%d].W = %v, want %v", i, tan.W, -origW[i])
		}
	}
}

func TestMeshTransformFlipZWindingAndVolume(t *testing.T) {
	built := mtrnMakeBoxBuilt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 2, Z: 3})
	opts := DefaultMeshTransformOptions()
	opts.AxisConvert = "flip-z"

	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	if !rep.WindingFlipped || !mtrnApproxEq(rep.Determinant, -1.0, 1e-9) {
		t.Fatalf("expected WindingFlipped=true and det=-1, got %+v", rep)
	}
	volAfter := mtrnSignedVolume(&built.Drawables[0].Parts[0].Mesh)
	if !mtrnApproxEq(volAfter, 6.0, 1e-4) {
		t.Fatalf("volAfter = %v, want +6", volAfter)
	}
}

func TestMeshTransformNonUniformScaleInverseTransposeNormals(t *testing.T) {
	// Triangle lying on the diagonal plane x + y = 1 with unit normal (1/sqrt(2), 1/sqrt(2), 0).
	invSqrt2 := float32(1.0 / math.Sqrt2)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: invSqrt2, Y: invSqrt2, Z: 0},
			{X: invSqrt2, Y: invSqrt2, Z: 0},
			{X: invSqrt2, Y: invSqrt2, Z: 0},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := mtrnWrapMeshBuilt(m)

	opts := DefaultMeshTransformOptions()
	opts.Scale = [3]float64{2, 1, 1}
	if _, err := TransformMeshBuilt(built, opts); err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}

	out := &built.Drawables[0].Parts[0].Mesh
	e01 := [3]float64{
		float64(out.Positions[1].X - out.Positions[0].X),
		float64(out.Positions[1].Y - out.Positions[0].Y),
		float64(out.Positions[1].Z - out.Positions[0].Z),
	}
	e02 := [3]float64{
		float64(out.Positions[2].X - out.Positions[0].X),
		float64(out.Positions[2].Y - out.Positions[0].Y),
		float64(out.Positions[2].Z - out.Positions[0].Z),
	}
	n := [3]float64{float64(out.Normals[0].X), float64(out.Normals[0].Y), float64(out.Normals[0].Z)}
	nLen := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if !mtrnApproxEq(nLen, 1.0, 1e-5) {
		t.Fatalf("transformed normal length = %v, want 1", nLen)
	}
	dot1 := e01[0]*n[0] + e01[1]*n[1] + e01[2]*n[2]
	dot2 := e02[0]*n[0] + e02[1]*n[1] + e02[2]*n[2]
	if math.Abs(dot1) > 1e-5 || math.Abs(dot2) > 1e-5 {
		t.Fatalf("transformed normal not orthogonal to edges: dot1=%v dot2=%v (n=%v)", dot1, dot2, n)
	}
}

func TestMeshTransformGround(t *testing.T) {
	built := mtrnMakeBoxBuilt(math3d.Vec3{X: -1, Y: -3.5, Z: -1}, math3d.Vec3{X: 1, Y: 1.5, Z: 1})
	opts := DefaultMeshTransformOptions()
	opts.Translate = [3]float64{0, 2, 0}
	opts.Ground = true

	rep, err := TransformMeshBuilt(built, opts)
	if err != nil {
		t.Fatalf("TransformMeshBuilt: %v", err)
	}
	if !mtrnApproxEq(rep.BoundsAfterMin[1], 0, 1e-5) {
		t.Fatalf("BoundsAfterMin[1] = %v, want 0", rep.BoundsAfterMin[1])
	}
	if !mtrnApproxEq(rep.BoundsAfterMax[1], 5.0, 1e-5) {
		t.Fatalf("BoundsAfterMax[1] = %v, want 5", rep.BoundsAfterMax[1])
	}
}

func TestMeshTransformGLBDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	built := mtrnMakeBoxBuilt(math3d.Vec3{X: 0, Y: 10, Z: 0}, math3d.Vec3{X: 100, Y: 210, Z: 50})
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export fixture: %v", err)
	}
	if err := os.WriteFile(inPath, raw, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	opts := DefaultMeshTransformOptions()
	opts.Units = "cm-to-m"
	opts.AxisConvert = "z-up-to-y-up"
	opts.Scale = [3]float64{2, 1, 1}
	opts.RotateDeg = [3]float64{0, 45, 0}
	opts.Translate = [3]float64{1, 2, 3}
	opts.Ground = true

	rep1, err := TransformMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("TransformMeshGLB run 1: %v", err)
	}
	rep2, err := TransformMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("TransformMeshGLB run 2: %v", err)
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
		t.Fatalf("non-deterministic GLB output across identical runs")
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if rep1.Vertices != 24 || rep1.Triangles != 12 || !mtrnApproxEq(rep1.BoundsAfterMin[1], 0, 1e-5) {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.Determinant != rep2.Determinant || rep1.BoundsAfterMax != rep2.BoundsAfterMax {
		t.Fatalf("reports diverged: %+v vs %+v", rep1, rep2)
	}
}

func TestMeshTransformInvalidOptions(t *testing.T) {
	built := mtrnMakeBoxBuilt(math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	if _, err := TransformMeshBuilt(nil, DefaultMeshTransformOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	badScale := DefaultMeshTransformOptions()
	badScale.Scale = [3]float64{1, 0, 1}
	if _, err := TransformMeshBuilt(built, badScale); err == nil {
		t.Fatalf("expected error for zero scale")
	}

	nanScale := DefaultMeshTransformOptions()
	nanScale.Scale = [3]float64{math.NaN(), 1, 1}
	if _, err := TransformMeshBuilt(built, nanScale); err == nil {
		t.Fatalf("expected error for NaN scale")
	}

	badAxis := DefaultMeshTransformOptions()
	badAxis.AxisConvert = "x-up-to-y-up"
	if _, err := TransformMeshBuilt(built, badAxis); err == nil {
		t.Fatalf("expected error for unknown axis-convert")
	}

	badUnits := DefaultMeshTransformOptions()
	badUnits.Units = "km-to-m"
	if _, err := TransformMeshBuilt(built, badUnits); err == nil {
		t.Fatalf("expected error for unknown units")
	}

	if _, err := TransformMeshGLB("", "out.glb", DefaultMeshTransformOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TransformMeshGLB("in.glb", "", DefaultMeshTransformOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

// TestMeshTransformPivots doubles a 4x2x4 box and turns it a quarter about Y around the origin, the bounding-box center and its bottom center; the last two stay where they were.
func TestMeshTransformPivots(t *testing.T) {
	for _, tc := range []struct {
		pivot      string
		wantMin    [3]float64
		wantMax    [3]float64
		wantPoint  [3]float64
		pointInRep bool
	}{
		{MeshTransformPivotOrigin, [3]float64{8, 4, -12}, [3]float64{16, 8, -4}, [3]float64{}, false},
		{MeshTransformPivotCenter, [3]float64{0, 1, 2}, [3]float64{8, 5, 10}, [3]float64{4, 3, 6}, true},
		{MeshTransformPivotBottomCenter, [3]float64{0, 2, 2}, [3]float64{8, 6, 10}, [3]float64{4, 2, 6}, true},
	} {
		t.Run(tc.pivot, func(t *testing.T) {
			b := mtrnMakeBoxBuilt(math3d.Vec3{X: 2, Y: 2, Z: 4}, math3d.Vec3{X: 6, Y: 4, Z: 8})
			opts := DefaultMeshTransformOptions()
			opts.Scale = [3]float64{2, 2, 2}
			opts.RotateDeg = [3]float64{0, 90, 0}
			opts.Pivot = tc.pivot
			rep, err := TransformMeshBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			for k := range 3 {
				if !mtrnApproxEq(rep.BoundsAfterMin[k], tc.wantMin[k], 1e-4) || !mtrnApproxEq(rep.BoundsAfterMax[k], tc.wantMax[k], 1e-4) {
					t.Fatalf("bounds after %v..%v, want %v..%v", rep.BoundsAfterMin, rep.BoundsAfterMax, tc.wantMin, tc.wantMax)
				}
			}
			if (rep.PivotPoint != nil) != tc.pointInRep {
				t.Fatalf("pivot point %v, want reported %t", rep.PivotPoint, tc.pointInRep)
			}
			if tc.pointInRep && (*rep.PivotPoint != tc.wantPoint || rep.Pivot != tc.pivot) {
				t.Fatalf("pivot %q at %v, want %q at %v", rep.Pivot, *rep.PivotPoint, tc.pivot, tc.wantPoint)
			}
		})
	}
	if _, err := ParseMeshTransformPivot("top-center"); err == nil {
		t.Fatal("pivot top-center accepted")
	}
}

// TestMeshTransformCardinalPresetsAndUnits turns by the cardinal presets and converts feet and millimetres.
func TestMeshTransformCardinalPresetsAndUnits(t *testing.T) {
	for _, tc := range []struct {
		axis, units      string
		wantMin, wantMax [3]float64
	}{
		{"flip-front", "none", [3]float64{-1, 0, -3}, [3]float64{0, 2, 0}},
		{"quarter-y", "none", [3]float64{0, 0, -1}, [3]float64{3, 2, 0}},
		{"neg-quarter-y", "none", [3]float64{-3, 0, 0}, [3]float64{0, 2, 1}},
		{"none", "ft-to-m", [3]float64{0, 0, 0}, [3]float64{0.3048, 0.6096, 0.9144}},
		{"none", "m-to-mm", [3]float64{0, 0, 0}, [3]float64{1000, 2000, 3000}},
	} {
		t.Run(tc.axis+"/"+tc.units, func(t *testing.T) {
			b := mtrnMakeBoxBuilt(math3d.Vec3{}, math3d.Vec3{X: 1, Y: 2, Z: 3})
			opts := DefaultMeshTransformOptions()
			opts.AxisConvert = tc.axis
			opts.Units = tc.units
			rep, err := TransformMeshBuilt(b, opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.WindingFlipped {
				t.Fatal("a turn or unit conversion flipped the winding")
			}
			for k := range 3 {
				if !mtrnApproxEq(rep.BoundsAfterMin[k], tc.wantMin[k], 1e-4) || !mtrnApproxEq(rep.BoundsAfterMax[k], tc.wantMax[k], 1e-3) {
					t.Fatalf("bounds after %v..%v, want %v..%v", rep.BoundsAfterMin, rep.BoundsAfterMax, tc.wantMin, tc.wantMax)
				}
			}
		})
	}
}

// TestMeshTransformSimilarity accepts a uniform scale with any turn and rejects an uneven or mirroring scale, which a rig cannot follow.
func TestMeshTransformSimilarity(t *testing.T) {
	opts := DefaultMeshTransformOptions()
	opts.Units = "m-to-cm"
	opts.Scale = [3]float64{2, 2, 2}
	opts.AxisConvert = "quarter-y"
	s, q, ok, err := MeshTransformSimilarity(opts)
	if err != nil || !ok {
		t.Fatalf("uniform turn rejected: ok=%t err=%v", ok, err)
	}
	h := math.Sqrt(0.5)
	if !mtrnApproxEq(s, 200, 1e-9) || !mtrnApproxEq(q[1], h, 1e-9) || !mtrnApproxEq(q[3], h, 1e-9) || !mtrnApproxEq(q[0], 0, 1e-9) || !mtrnApproxEq(q[2], 0, 1e-9) {
		t.Fatalf("got scale %g rotation %v, want 200 and a quarter turn about +Y", s, q)
	}
	for _, scale := range [][3]float64{{1, 2, 1}, {-1, -1, -1}} {
		opts := DefaultMeshTransformOptions()
		opts.Scale = scale
		if _, _, ok, err := MeshTransformSimilarity(opts); err != nil || ok {
			t.Fatalf("scale %v: ok=%t err=%v, want rejected", scale, ok, err)
		}
	}
}
