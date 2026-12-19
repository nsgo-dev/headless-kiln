package authormorph

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// cubeCornerError returns the largest distance from a cube corner to the mesh vertex nearest it.
func cubeCornerError(m render3d.Mesh) float64 {
	worst := 0.0
	for _, sx := range []float64{-0.5, 0.5} {
		for _, sy := range []float64{-0.5, 0.5} {
			for _, sz := range []float64{-0.5, 0.5} {
				best := math.Inf(1)
				for _, p := range m.Positions {
					dx, dy, dz := float64(p.X)-sx, float64(p.Y)-sy, float64(p.Z)-sz
					best = math.Min(best, math.Sqrt(dx*dx+dy*dy+dz*dz))
				}
				worst = math.Max(worst, best)
			}
		}
	}
	return worst
}

func TestLoopCutOffsetSharpCubeGridAtDistance(t *testing.T) {
	const d = 0.05
	cube := makeUVCubeMesh()
	out, rep, err := LoopCutMesh(cube, LoopCutOptions{Offset: d})
	if err != nil {
		t.Fatal(err)
	}
	// Three closed rings, two loops each; every face becomes a 3x3 grid on its own UV island.
	if rep.Rings != 3 || rep.ClosedRings != 3 || rep.EdgesCut != 12 || rep.SharpEdges != 12 || rep.ClampedCuts != 0 || rep.Offset != d || rep.Cuts != 0 {
		t.Fatalf("report %+v", rep)
	}
	if len(out.Positions) != 6*16 || len(out.Indices)/3 != 6*18 {
		t.Fatalf("verts=%d tris=%d, want 96 and 108", len(out.Positions), len(out.Indices)/3)
	}
	if closed, _ := loopCutEdgeUse(out); !closed {
		t.Fatal("held cube is not watertight")
	}
	// On the flat faces every coordinate is a face plane or a loop exactly d inside it.
	for i, p := range out.Positions {
		for _, c := range []float32{p.X, p.Y, p.Z} {
			a := math.Abs(float64(c))
			if math.Abs(a-0.5) > 1e-6 && math.Abs(a-(0.5-d)) > 1e-6 {
				t.Fatalf("vertex %d at %v is off the face planes and loops", i, p)
			}
		}
	}
	if v := subdivSignedVolume(out); math.Abs(v-1) > 1e-5 {
		t.Fatalf("volume %v changed", v)
	}
	again, _, _ := LoopCutMesh(makeUVCubeMesh(), LoopCutOptions{Offset: d})
	if !reflect.DeepEqual(out, again) {
		t.Fatal("offset loops are not deterministic")
	}
}

func TestLoopCutOffsetSharpKeepsSubdividedCornersCrisp(t *testing.T) {
	const d = 0.05
	sub := authormeshdecimate.SubdivOptions{Scheme: authormeshdecimate.SubdivCatmull, Levels: 3, CreaseAngleDeg: 180}
	plain, _, err := authormeshdecimate.SubdivMesh(makeUVCubeMesh(), sub)
	if err != nil {
		t.Fatal(err)
	}
	held, _, err := LoopCutMesh(makeUVCubeMesh(), LoopCutOptions{Offset: d})
	if err != nil {
		t.Fatal(err)
	}
	heldSub, _, err := authormeshdecimate.SubdivMesh(held, sub)
	if err != nil {
		t.Fatal(err)
	}
	plainErr, heldErr := cubeCornerError(plain), cubeCornerError(heldSub)
	t.Logf("corner error: plain %.4f, held %.4f; volume: plain %.4f, held %.4f", plainErr, heldErr, subdivSignedVolume(plain), subdivSignedVolume(heldSub))
	// Catmull-Clark pulls an unsupported corner far in; with loops d away the rounding stays within about d of the corner.
	if plainErr < 0.25 {
		t.Fatalf("plain subdivided corner error %v, expected a rounded cube", plainErr)
	}
	if heldErr > 1.5*d {
		t.Fatalf("held subdivided corner error %v, want within %v", heldErr, 1.5*d)
	}
	if v := subdivSignedVolume(heldSub); v < 0.97 {
		t.Fatalf("held subdivided volume %v, want close to 1", v)
	}
	if closed, _ := loopCutEdgeUse(heldSub); !closed {
		t.Fatal("held subdivided cube is not watertight")
	}
}

func TestLoopCutOffsetSharpClampsAndSeams(t *testing.T) {
	// A distance past a third of the rung keeps the two loops ordered and apart.
	out, rep, err := LoopCutMesh(makeUVCubeMesh(), LoopCutOptions{Offset: 0.6})
	if err != nil {
		t.Fatal(err)
	}
	if rep.ClampedCuts != 12 {
		t.Fatalf("clamped %d, want 12", rep.ClampedCuts)
	}
	for _, p := range out.Positions {
		for _, c := range []float32{p.X, p.Y, p.Z} {
			if a := math.Abs(float64(c)); math.Abs(a-0.5) > 1e-6 && math.Abs(a-0.5/3) > 1e-6 {
				t.Fatalf("clamped vertex at %v", p)
			}
		}
	}

	// A flat sheet has no sharp edges; with seams its open border holds loops.
	grid := makePlanarTestGrid(3, 2, 0, 0, 3, 2)
	if _, _, err := LoopCutMesh(grid, LoopCutOptions{Offset: 0.1}); err == nil || !strings.Contains(err.Error(), "sharper than 30 degrees") {
		t.Fatalf("flat sheet error %v", err)
	}
	out, rep, err = LoopCutMesh(grid, LoopCutOptions{Offset: 0.1, Seams: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rings != 4 || rep.ClosedRings != 0 || rep.SharpEdges != 10 {
		t.Fatalf("seams report %+v", rep)
	}
	_, boundary := loopCutEdgeUse(out)
	if math.Abs(boundary-10) > 1e-5 {
		t.Fatalf("border length %v, want 10", boundary)
	}
	for _, p := range out.Positions {
		x, z := float64(p.X), float64(p.Z)
		okX := math.Abs(x-math.Round(x)) < 1e-6 || math.Abs(x-0.1) < 1e-6 || math.Abs(x-2.9) < 1e-6
		okZ := math.Abs(z-math.Round(z)) < 1e-6 || math.Abs(z-0.1) < 1e-6 || math.Abs(z-1.9) < 1e-6
		if !okX || !okZ {
			t.Fatalf("seam loop vertex at %v, want 0.1 inside the border", p)
		}
	}

	for _, bad := range []LoopCutOptions{{Offset: -1}, {Offset: math.NaN()}, {Offset: 1, SharpAngleDeg: 200}} {
		if _, _, err := LoopCutMesh(makeUVCubeMesh(), bad); err == nil {
			t.Fatalf("options %+v accepted", bad)
		}
	}
}
