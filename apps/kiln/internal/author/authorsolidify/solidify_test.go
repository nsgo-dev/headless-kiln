package authorsolidify

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeSolidifyLBracket builds a 90-degree open L-bracket with hard-edge split vertices at the crease (x=0, y=0):
// - Horizontal panel: x in [-1, 0], y = 0, z in [-0.5, 0.5], outward normal +Y.
// - Vertical panel:   x = 0, y in [-1, 0], z in [-0.5, 0.5], outward normal +X.
func makeSolidifyLBracket() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			// Horizontal panel (+Y normal)
			{X: -1, Y: 0, Z: -0.5}, // 0
			{X: -1, Y: 0, Z: 0.5},  // 1
			{X: 0, Y: 0, Z: 0.5},   // 2 (crease)
			{X: 0, Y: 0, Z: -0.5},  // 3 (crease)
			// Vertical panel (+X normal), split vertices at crease (0, 0, ±0.5)
			{X: 0, Y: 0, Z: -0.5},  // 4 (crease, coincident with 3)
			{X: 0, Y: 0, Z: 0.5},   // 5 (crease, coincident with 2)
			{X: 0, Y: -1, Z: 0.5},  // 6
			{X: 0, Y: -1, Z: -0.5}, // 7
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
			{X: 1}, {X: 1}, {X: 1}, {X: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0.5, Y: 1}, {X: 0.5, Y: 0},
			{X: 0.5, Y: 0}, {X: 0.5, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 5, 6, 4, 6, 7,
		},
	}
}

func TestSolidifyEvenThicknessLBracket(t *testing.T) {
	bracket := makeSolidifyLBracket()
	thickness := 0.1

	// Even = true: inner crease vertex must sit at (-thickness, -thickness, ±0.5),
	// preserving exact wall thickness of 0.1 on both legs, and split crease vertices must stay watertight.
	optsEven := DefaultSolidifyOptions()
	optsEven.Thickness = thickness
	optsEven.Offset = -1.0
	optsEven.Even = true
	outEven, repEven, err := SolidifyMesh(bracket, optsEven)
	if err != nil {
		t.Fatalf("SolidifyMesh(even=true): %v", err)
	}
	// Outer L-bracket has 6 geometric boundary edges (2 on horizontal end/sides + 2 on vertical end/sides; crease is shared!).
	if repEven.BoundaryEdges != 6 || repEven.RimQuads != 6 {
		t.Fatalf("L-bracket boundaryEdges=%d rimQuads=%d, want 6 and 6", repEven.BoundaryEdges, repEven.RimQuads)
	}

	// Inner crease vertices are origN + 2 (horizontal crease) and origN + 5 (vertical crease).
	origN := len(bracket.Positions)
	innerCreaseH := outEven.Positions[origN+2]
	innerCreaseV := outEven.Positions[origN+5]
	// Both split vertices at the crease must displace identically (watertight corner, no tearing).
	if math.Abs(float64(innerCreaseH.X-innerCreaseV.X)) > 1e-5 ||
		math.Abs(float64(innerCreaseH.Y-innerCreaseV.Y)) > 1e-5 ||
		math.Abs(float64(innerCreaseH.Z-innerCreaseV.Z)) > 1e-5 {
		t.Fatalf("even=true crease tore apart: H=%v V=%v", innerCreaseH, innerCreaseV)
	}
	if math.Abs(float64(innerCreaseH.X)-(-thickness)) > 1e-4 || math.Abs(float64(innerCreaseH.Y)-(-thickness)) > 1e-4 {
		t.Fatalf("even=true inner crease = (%v, %v), want (-%v, -%v)", innerCreaseH.X, innerCreaseH.Y, thickness, thickness)
	}

	// Even = false: inner crease vertex only displaces by thickness/sqrt(2) (~0.0707), pinching the corner.
	optsUneven := optsEven
	optsUneven.Even = false
	outUneven, _, err := SolidifyMesh(bracket, optsUneven)
	if err != nil {
		t.Fatalf("SolidifyMesh(even=false): %v", err)
	}
	pinched := outUneven.Positions[origN+2]
	wantPinch := -thickness / math.Sqrt2
	if math.Abs(float64(pinched.X)-wantPinch) > 1e-4 || math.Abs(float64(pinched.Y)-wantPinch) > 1e-4 {
		t.Fatalf("even=false inner crease = (%v, %v), want (%v, %v)", pinched.X, pinched.Y, wantPinch, wantPinch)
	}
}
