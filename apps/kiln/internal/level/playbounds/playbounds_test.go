package playbounds

import (
	"math"
	"reflect"
	"testing"
)

// box returns the 12 outward-facing triangles of the axis-aligned box from lo to hi.
func box(lo, hi [3]float64) [][3][3]float64 {
	c := func(i int) [3]float64 {
		p := lo
		if i&1 != 0 {
			p[0] = hi[0]
		}
		if i&2 != 0 {
			p[1] = hi[1]
		}
		if i&4 != 0 {
			p[2] = hi[2]
		}
		return p
	}
	quads := [][4]int{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}}
	var out [][3][3]float64
	for _, q := range quads {
		out = append(out, [3][3]float64{c(q[0]), c(q[1]), c(q[2])}, [3][3]float64{c(q[0]), c(q[2]), c(q[3])})
	}
	return out
}

// courtyard is a 10 x 10 m floor at y 0 walled on three sides by 3 m walls; its east edge at x 10 drops into the void. south sets the south wall's height.
func courtyard(south float64) [][3][3]float64 {
	var tris [][3][3]float64
	tris = append(tris, box([3]float64{0, -4, 0}, [3]float64{10, 0, 10})...)
	tris = append(tris, box([3]float64{-0.3, -4, -0.3}, [3]float64{0, 3, 10.3})...)
	tris = append(tris, box([3]float64{0, -4, 10}, [3]float64{10, 3, 10.3})...)
	tris = append(tris, box([3]float64{0, -4, -0.3}, [3]float64{10, south, 0})...)
	return tris
}

func analyze(t *testing.T, tris [][3][3]float64, o Options) *Result {
	t.Helper()
	res, err := Analyze(tris, nil, o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestOpenEdgeGetsAVolume(t *testing.T) {
	res := analyze(t, courtyard(3), DefaultOptions())
	if !near(res.LowestFloor, 0, 1e-6) || !near(res.KillZ, -DefaultKillMargin, 1e-6) {
		t.Errorf("lowest floor %v, kill-Z %v", res.LowestFloor, res.KillZ)
	}
	if !res.Sealed {
		t.Error("a 4 m volume should stop a 1.2 m jump")
	}
	if len(res.OutOfBounds) != 1 || len(res.Volumes) != 1 {
		t.Fatalf("leaks %+v volumes %+v", res.OutOfBounds, res.Volumes)
	}
	lk, v := res.OutOfBounds[0], res.Volumes[0]
	if lk.Kind != LeakWalkOff || lk.Landing != nil || !near(lk.A[0], 10, 1e-6) || !near(lk.B[0], 10, 1e-6) {
		t.Errorf("leak %+v, want a walk-off into the void along x 10", lk)
	}
	// The eroded floor stops 0.4 m short of the walls, so the opening runs from z 0.4 to 9.6.
	if !near(lk.Length, 9.2, 0.05) || !near(v.Size[0], lk.Length, 1e-9) {
		t.Errorf("leak %.3f m, volume %v", lk.Length, v.Size)
	}
	if !near(v.Center[0], 10+DefaultVolumeThickness/2, 1e-6) || !near(v.Center[2], 5, 0.05) || !near(v.Size[1], DefaultVolumeHeight+DefaultVolumeThickness, 1e-9) || !near(v.Center[1]-v.Size[1]/2, -DefaultVolumeThickness, 1e-9) {
		t.Errorf("volume %+v", v)
	}
	if !near(math.Abs(v.Yaw), math.Pi/2, 1e-9) {
		t.Errorf("yaw %v, want the volume's length along z", v.Yaw)
	}
	b := res.Boundary
	if !near(b.WalkOff, 9.2, 0.05) || !near(b.Wall, 3*9.2, 0.3) || b.JumpOver != 0 || b.Drop != 0 {
		t.Errorf("boundary %+v", b)
	}
	if len(res.Stuck) != 0 || len(res.Regions) != 1 || res.StartRegion != 0 {
		t.Errorf("regions %+v stuck %v start %d", res.Regions, res.Stuck, res.StartRegion)
	}
}

func TestLowWallLeaksByJumping(t *testing.T) {
	res := analyze(t, courtyard(1), DefaultOptions())
	var jump []Leak
	for _, lk := range res.OutOfBounds {
		if lk.Kind == LeakJumpOver {
			jump = append(jump, lk)
		}
	}
	if len(jump) != 1 {
		t.Fatalf("leaks %+v, want one over the 1 m south wall", res.OutOfBounds)
	}
	lk := jump[0]
	if !near(lk.A[2], 0, 1e-6) || lk.Barrier < 0.7 || lk.Barrier > 1 || lk.Landing == nil || !near(*lk.Landing, 1, 1e-6) {
		t.Errorf("leak %+v, want a barrier under 1 m and a landing on the wall top", lk)
	}
	// Raising the jump's reach below the wall closes the leak.
	o := DefaultOptions()
	o.JumpHeight = 0.4
	for _, lk := range analyze(t, courtyard(1), o).OutOfBounds {
		if lk.Kind == LeakJumpOver {
			t.Errorf("a 0.4 m jump should not clear a 1 m wall: %+v", lk)
		}
	}
	o = DefaultOptions()
	o.VolumeHeight = 1
	if analyze(t, courtyard(3), o).Sealed {
		t.Error("a 1 m volume should not stop a 1.2 m jump")
	}
}

// sunken adds to the courtyard a 4 x 4 m pit floor 3 m down beyond its east edge, walled to above the courtyard, that the player drops into.
func sunken() [][3][3]float64 {
	tris := courtyard(3)
	tris = append(tris, box([3]float64{10, -3.2, 3}, [3]float64{14, -3, 7})...)
	tris = append(tris, box([3]float64{10, -3.2, 2.7}, [3]float64{14.3, 3, 3})...)
	tris = append(tris, box([3]float64{10, -3.2, 7}, [3]float64{14.3, 3, 7.3})...)
	tris = append(tris, box([3]float64{14, -3.2, 3}, [3]float64{14.3, 3, 7})...)
	return tris
}

func TestDropIntoPitIsStuck(t *testing.T) {
	res := analyze(t, sunken(), DefaultOptions())
	if len(res.Regions) != 2 {
		t.Fatalf("regions %+v", res.Regions)
	}
	pit := 1 - res.StartRegion
	if res.Regions[res.StartRegion].Area < res.Regions[pit].Area {
		t.Fatalf("start region %d is not the courtyard: %+v", res.StartRegion, res.Regions)
	}
	if !reflect.DeepEqual(res.Stuck, []int{pit}) || len(res.Unreachable) != 0 {
		t.Errorf("stuck %v unreachable %v, want the pit %d stuck", res.Stuck, res.Unreachable, pit)
	}
	if res.Boundary.Drop < 3 {
		t.Errorf("boundary %+v, want the drop into the pit", res.Boundary)
	}
	if !near(res.LowestFloor, -3, 1e-6) {
		t.Errorf("lowest floor %v", res.LowestFloor)
	}
	for _, lk := range res.OutOfBounds {
		if lk.A[2] > 3.5 && lk.A[2] < 6.5 && lk.B[2] > 3.5 && lk.B[2] < 6.5 {
			t.Errorf("leak %+v over the pit, which the player survives", lk)
		}
	}
	// A player who jumps 3.5 m climbs back out.
	o := DefaultOptions()
	o.JumpHeight = 3.5
	o.VolumeHeight = 5
	res = analyze(t, sunken(), o)
	if len(res.Stuck) != 0 {
		t.Errorf("stuck %v with a 3.5 m jump; links %+v", res.Stuck, res.Links)
	}
	// A fall deeper than the player survives leaks instead.
	o = DefaultOptions()
	o.MaxDrop = 2
	res = analyze(t, sunken(), o)
	if len(res.Stuck) != 0 || len(res.Unreachable) != 1 || res.Boundary.Drop != 0 {
		t.Errorf("stuck %v unreachable %v boundary %+v with a 2 m fall", res.Stuck, res.Unreachable, res.Boundary)
	}
}

func TestHolesAndObstaclesStayOpen(t *testing.T) {
	tris := courtyard(3)[12:]
	// The floor around a 2 x 2 m hole at x, z in [4, 6].
	tris = append(tris, box([3]float64{0, -4, 0}, [3]float64{4, 0, 10})...)
	tris = append(tris, box([3]float64{6, -4, 0}, [3]float64{10, 0, 10})...)
	tris = append(tris, box([3]float64{4, -4, 0}, [3]float64{6, 0, 4})...)
	tris = append(tris, box([3]float64{4, -4, 6}, [3]float64{6, 0, 10})...)
	// A 1 m crate the player may jump onto.
	tris = append(tris, box([3]float64{1.5, 0, 6.5}, [3]float64{2.5, 1, 7.5})...)
	res := analyze(t, tris, DefaultOptions())
	if res.Boundary.Pit < 2 {
		t.Errorf("boundary %+v, want the hole as a pit", res.Boundary)
	}
	for _, lk := range res.OutOfBounds {
		if lk.A[0] < 9.9 || lk.B[0] < 9.9 {
			t.Errorf("leak %+v away from the open east edge", lk)
		}
	}
	if len(res.Volumes) == 0 {
		t.Error("the east edge should still be sealed")
	}
}

func TestStartAndDeterminism(t *testing.T) {
	o := DefaultOptions()
	start := [3]float64{12, -3, 5}
	o.Start = &start
	a := analyze(t, sunken(), o)
	if len(a.Stuck) != 0 || len(a.Unreachable) != 1 {
		t.Errorf("starting in the pit: stuck %v unreachable %v", a.Stuck, a.Unreachable)
	}
	b := analyze(t, sunken(), o)
	if !reflect.DeepEqual(a, b) {
		t.Error("two runs differ")
	}
	off := [3]float64{50, 0, 50}
	o.Start = &off
	if _, err := Analyze(sunken(), nil, o); err == nil {
		t.Error("a start off the floor should fail")
	}
	if _, err := Analyze(nil, nil, DefaultOptions()); err == nil {
		t.Error("an empty level should fail")
	}
	bad := DefaultOptions()
	bad.JumpHeight = 0
	if err := bad.Validate(); err == nil {
		t.Error("a zero jump height should fail")
	}
}
