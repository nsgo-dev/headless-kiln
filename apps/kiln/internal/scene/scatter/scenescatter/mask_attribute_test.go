package scenescatter

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestMaskMeshSurvivesSimplifyAndSubdivide holds that the mask MaskMesh moves into a custom attribute survives NSGo Game's mesh simplification and subdivision, which LODs and subdivided copies go through, with one value per vertex inside the mask's range.
func TestMaskMeshSurvivesSimplifyAndSubdivide(t *testing.T) {
	const n = 8
	var m render3d.Mesh
	for z := range n + 1 {
		for x := range n + 1 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			f := float32(x) / n
			m.LinearColors = append(m.LinearColors, math3d.Vec4{X: f, Y: 1 - f, Z: 0.25, W: 1})
		}
	}
	for z := range n {
		for x := range n {
			i := uint32(z*(n+1) + x)
			m.Indices = append(m.Indices, i, i+n+1, i+1, i+1, i+n+1, i+n+2)
		}
	}
	masked := MaskMesh(m, "_MASK")
	check := func(what string, out render3d.Mesh) {
		t.Helper()
		a, ok := out.Custom["_MASK"]
		if !ok {
			t.Fatalf("%s drops _MASK", what)
		}
		if a.Components != 4 || len(a.Data) != 4*len(out.Positions) {
			t.Fatalf("%s: _MASK has %d components and %d values for %d vertices", what, a.Components, len(a.Data), len(out.Positions))
		}
		for i, v := range a.Data {
			lo, hi := float32(0), float32(1)
			if i%4 == 2 {
				lo, hi = 0.25, 0.25
			}
			if v < lo-1e-5 || v > hi+1e-5 {
				t.Fatalf("%s: _MASK value %d is %v, outside [%v, %v]", what, i, v, lo, hi)
			}
		}
	}
	simple, err := render3d.SimplifyMesh(masked, render3d.SimplifyOptions{Ratio: 0.25})
	if err != nil {
		t.Fatal(err)
	}
	if len(simple.Indices) >= len(masked.Indices) {
		t.Fatalf("simplification kept %d of %d indices", len(simple.Indices), len(masked.Indices))
	}
	check("SimplifyMesh", simple)
	sub, err := masked.Subdivide(1)
	if err != nil {
		t.Fatal(err)
	}
	check("Subdivide", sub)
}
