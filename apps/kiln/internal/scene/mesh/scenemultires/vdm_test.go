package scenemultires

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestVDMRoundTrip(t *testing.T) {
	const level = 3
	layer, _ := captureTest(t, level)
	want := reconstructTest(t, testCube(0.8), layer, level)
	for _, space := range []VDMSpace{VDMTangent, VDMObject} {
		vdm, rep, err := BakeVDM(testBuilt("cage", testCube(0.8)), layer, level, 256, space)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Coverage < 0.5 || rep.MaxDisplacement < 0.1 {
			t.Errorf("%s: coverage %g and largest vector %g; the cube's charts fill most of the map and the sphere sits well off the subdivided cube", space, rep.Coverage, rep.MaxDisplacement)
		}
		// The map rebuilds the level to within about a texel's worth of its displacement: a 256 texel map spreads each cube face over some 80 texels.
		if rep.MaxRoundTripError > 0.02*rep.MaxDisplacement || rep.MeanRoundTripError > 0.004*rep.MaxDisplacement {
			t.Errorf("%s: round trip error up to %g (mean %g) for vectors up to %g", space, rep.MaxRoundTripError, rep.MeanRoundTripError, rep.MaxDisplacement)
		}

		b := testBuilt("cage", testCube(0.8))
		if _, err := ApplyVDM(b, vdm, level); err != nil {
			t.Fatal(err)
		}
		got := b.Drawables[0].Parts[0].Mesh
		if len(got.Positions) != len(want.Positions) {
			t.Fatalf("%s: the map rebuilt %d vertices, the layer %d", space, len(got.Positions), len(want.Positions))
		}
		far := 0.0
		for i := range got.Positions {
			far = max(far, float64(got.Positions[i].Sub(want.Positions[i]).Len()))
		}
		if far > rep.MaxRoundTripError+1e-6 {
			t.Errorf("%s: ApplyVDM lands up to %g from the level, more than the bake's round trip error %g", space, far, rep.MaxRoundTripError)
		}

		again, _, err := BakeVDM(testBuilt("cage", testCube(0.8)), layer, level, 256, space)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(vdm.Pix, again.Pix) || !slices.Equal(vdm.Covered, again.Covered) {
			t.Errorf("%s: two bakes of the same layer differ", space)
		}

		// A finer map rebuilds the level more closely.
		_, fine, err := BakeVDM(testBuilt("cage", testCube(0.8)), layer, level, 1024, space)
		if err != nil {
			t.Fatal(err)
		}
		if !(fine.MaxRoundTripError < rep.MaxRoundTripError/2) {
			t.Errorf("%s: round trip error %g at 1024 texels, %g at 256", space, fine.MaxRoundTripError, rep.MaxRoundTripError)
		}
	}
}

func TestVDMNeedsUVs(t *testing.T) {
	layer, _ := captureTest(t, 1)
	cage := testCube(0.8)
	cage.UVs = nil
	if _, _, err := BakeVDM(testBuilt("cage", cage), layer, 1, 64, VDMTangent); err == nil || !strings.Contains(err.Error(), "UVs") {
		t.Fatalf("BakeVDM without UVs: %v", err)
	}
	if _, _, err := BakeVDM(testBuilt("cage", testCube(0.8)), layer, 1, 100, VDMTangent); err == nil {
		t.Fatal("BakeVDM accepted a size that is not a power of two")
	}
	if _, err := ParseVDMSpace("world"); err == nil {
		t.Fatal("ParseVDMSpace accepted world")
	}
}

func TestVDMRefusesOverlappingOrOutsideUVs(t *testing.T) {
	layer, _ := captureTest(t, 1)
	// Every face laid over the same whole square, as mirrored halves or parts sharing one square are.
	stacked := testCube(0.8)
	for i, uv := range stacked.UVs {
		stacked.UVs[i] = math3d.Vec2{X: float32(math.Mod(float64(uv.X)*3, 1)), Y: float32(math.Mod(float64(uv.Y)*2, 1))}
	}
	if _, _, err := BakeVDM(testBuilt("cage", stacked), layer, 1, 64, VDMTangent); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Fatalf("BakeVDM over overlapping UVs: %v", err)
	}
	outside := testCube(0.8)
	outside.UVs[0].X = 1.5
	if _, _, err := BakeVDM(testBuilt("cage", outside), layer, 1, 64, VDMTangent); err == nil || !strings.Contains(err.Error(), "outside 0 to 1") {
		t.Fatalf("BakeVDM over UVs outside 0 to 1: %v", err)
	}
}
