package scenemask

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// jointWeightAt returns the weight vertex v gives joint j in b's first part.
func jointWeightAt(b *scenemodel.Built, v int, j uint16) float64 {
	ps := b.Drawables[0].Parts[0].Skin
	w := 0.0
	for _, e := range scenecore6.UnpackInfluences(ps.Joints[v], ps.Weights[v]) {
		if e.Joint == j {
			w += e.Weight
		}
	}
	return w
}

func checkWeights(t *testing.T, b *scenemodel.Built, v int, want map[uint16]float64) {
	t.Helper()
	ps := b.Drawables[0].Parts[0].Skin
	if s := weightSum(ps.Weights[v]); math.Abs(float64(s)-1) > 1e-6 {
		t.Errorf("v%d sum = %g, want 1", v, s)
	}
	for j, w := range want {
		if got := jointWeightAt(b, v, j); math.Abs(got-w) > 1e-5 {
			t.Errorf("v%d joint %d = %.6f, want %.6f (%v %v)", v, j, got, w, ps.Joints[v], ps.Weights[v])
		}
	}
}

func lockScene(joints [][4]uint16, weights []math3d.Vec4) *scenemodel.Built {
	pos := make([]math3d.Vec3, len(joints))
	for i := range pos {
		pos[i] = math3d.Vec3{X: float32(i)}
	}
	return makeTestSkinnedScene([]string{"J0", "J1", "J2", "J3"}, pos, nil, joints, weights)
}

func TestNormalizeSkinWeightsLocked(t *testing.T) {
	b := lockScene(
		[][4]uint16{{0, 1, 2, 0}, {0, 1, 0, 0}, {0, 0, 0, 0}},
		[]math3d.Vec4{{X: 0.4, Y: 0.3, Z: 0.1}, {X: 1.2, Y: 0.3}, {X: 0.5}},
	)
	if _, err := scenelod.NormalizeSkinWeightsLocked(b, []string{"Nope"}); err == nil {
		t.Fatal("expected an error for a lock naming no joint")
	}
	rep, err := scenelod.NormalizeSkinWeightsLocked(b, []string{"J0"})
	if err != nil {
		t.Fatal(err)
	}
	// The locked J0 keeps 0.4; J1 and J2 share the remaining 0.6 in their 3:1 ratio.
	checkWeights(t, b, 0, map[uint16]float64{0: 0.4, 1: 0.45, 2: 0.15})
	// A locked total past 1, and a vertex with nothing unlocked, cannot keep their locks.
	checkWeights(t, b, 1, map[uint16]float64{0: 0.8, 1: 0.2})
	checkWeights(t, b, 2, map[uint16]float64{0: 1})
	if rep.LockConflicts != 2 || rep.Normalized != 3 {
		t.Fatalf("report = %+v, want lockConflicts=2 normalized=3", rep)
	}
}

func TestCleanAndLimitSkinWeightsLocked(t *testing.T) {
	b := lockScene(
		[][4]uint16{{0, 1, 2, 0}},
		[]math3d.Vec4{{X: 0.02, Y: 0.95, Z: 0.03}},
	)
	if _, err := scenelod.CleanSkinWeightsLocked(b, 0.05, []string{"J0"}); err != nil {
		t.Fatal(err)
	}
	// J0 is under the threshold but locked, so it stays at 0.02; only J2 goes.
	checkWeights(t, b, 0, map[uint16]float64{0: 0.02, 1: 0.98, 2: 0})

	b = lockScene(
		[][4]uint16{{0, 1, 2, 3}},
		[]math3d.Vec4{{X: 0.05, Y: 0.5, Z: 0.3, W: 0.15}},
	)
	rep, err := scenelod.LimitSkinWeightsLocked(b, 2, []string{"J0"})
	if err != nil {
		t.Fatal(err)
	}
	// The locked J0 takes a slot ahead of the stronger J2 and keeps its weight.
	checkWeights(t, b, 0, map[uint16]float64{0: 0.05, 1: 0.95})
	if rep.Limited != 2 || rep.MaxInfluences != 2 {
		t.Fatalf("report = %+v, want limited=2 maxInfluences=2", rep)
	}
}

func TestSmoothSkinWeightsLocked(t *testing.T) {
	// Two quads along X; the left column is J0 0.6 + J1 0.4, the right J0 0.2 + J2 0.8.
	positions := []math3d.Vec3{{X: 0}, {X: 1}, {X: 2}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1}}
	indices := []uint32{0, 1, 4, 0, 4, 3, 1, 2, 5, 1, 5, 4}
	left, right := [4]uint16{0, 1, 0, 0}, [4]uint16{0, 2, 0, 0}
	lw, rw := math3d.Vec4{X: 0.6, Y: 0.4}, math3d.Vec4{X: 0.2, Y: 0.8}
	joints := [][4]uint16{left, left, right, left, left, right}
	weights := []math3d.Vec4{lw, lw, rw, lw, lw, rw}
	build := func() *scenemodel.Built {
		return makeTestSkinnedScene([]string{"J0", "J1", "J2"}, positions, indices, append([][4]uint16(nil), joints...), append([]math3d.Vec4(nil), weights...))
	}

	free := build()
	if _, err := scenelod.SmoothSkinWeights(free, 3, 0.5); err != nil {
		t.Fatal(err)
	}
	if got := jointWeightAt(free, 1, 0); math.Abs(got-0.6) < 1e-3 {
		t.Fatalf("unlocked smoothing left J0 at %.4f on the centre vertex; the test needs it to move", got)
	}

	b := build()
	rep, err := scenelod.SmoothSkinWeightsLocked(b, 3, 0.5, []string{"J0"})
	if err != nil {
		t.Fatal(err)
	}
	for v := range positions {
		checkWeights(t, b, v, map[uint16]float64{0: float64(weights[v].X)})
	}
	if jointWeightAt(b, 1, 2) <= 0 || jointWeightAt(b, 1, 1) <= 0 {
		t.Errorf("centre vertex should blend J1 and J2: %v %v", b.Drawables[0].Parts[0].Skin.Joints[1], b.Drawables[0].Parts[0].Skin.Weights[1])
	}
	if rep.LockConflicts != 0 || rep.Smoothed != len(positions) {
		t.Fatalf("report = %+v", rep)
	}
}

func TestLevelSkinWeights(t *testing.T) {
	mk := func() *scenemodel.Built {
		return lockScene([][4]uint16{{0, 1, 2, 0}}, []math3d.Vec4{{X: 0.2, Y: 0.3, Z: 0.5}})
	}
	for _, c := range []struct {
		name          string
		offset, gain  float64
		bones, locked []string
		want          map[uint16]float64
	}{
		// J1 doubles to 0.6 and holds; J0 and J2 share 0.4 in their 2:5 ratio.
		{"bone", 0, 2, []string{"J1"}, nil, map[uint16]float64{0: 0.4 * 2 / 7, 1: 0.6, 2: 0.4 * 5 / 7}},
		// With J0 locked too, J2 alone takes up the rest.
		{"bone locked", 0, 2, []string{"J1"}, []string{"J0"}, map[uint16]float64{0: 0.2, 1: 0.6, 2: 0.2}},
		// Every bone shifted down by 0.1, then renormalized.
		{"all", -0.1, 1, nil, nil, map[uint16]float64{0: 0.1 / 0.7, 1: 0.2 / 0.7, 2: 0.4 / 0.7}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := mk()
			rep, err := scenelod.LevelSkinWeights(b, c.offset, c.gain, c.bones, c.locked)
			if err != nil {
				t.Fatal(err)
			}
			checkWeights(t, b, 0, c.want)
			if rep.Levelled == 0 || rep.LockConflicts != 0 {
				t.Fatalf("report = %+v", rep)
			}
		})
	}
	for _, bad := range [][2]float64{{-2, 1}, {0, -1}, {math.NaN(), 1}} {
		if _, err := scenelod.LevelSkinWeights(mk(), bad[0], bad[1], nil, nil); err == nil {
			t.Errorf("offset %g gain %g: expected an error", bad[0], bad[1])
		}
	}
	if _, err := scenelod.LevelSkinWeights(mk(), 0, 2, []string{"Nope"}, nil); err == nil {
		t.Error("expected an error for a bone naming no joint")
	}
}
