package animimport

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestCameraCuts checks the cut rules on bare tracks: the last track in file order to have started wins, a later track that starts earlier is covered by an earlier one that starts later only from that start, a track left out of kept leaves its span uncut, and a track starting at or past the end never cuts in.
func TestCameraCuts(t *testing.T) {
	clip := func(start, dur string, action cutscene.Action) cutscene.Clip {
		s, _ := time.ParseDuration(start)
		d, _ := time.ParseDuration(dur)
		return cutscene.Clip{Start: cutscene.Duration(s), Duration: cutscene.Duration(d), Action: action}
	}
	cs := cutscene.Cutscene{Tracks: []cutscene.Track{
		{ID: "a", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip("1s", "1s", cutscene.ActionShot)}},
		{ID: "b", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip("0.5s", "1s", cutscene.ActionShake), clip("2s", "1s", cutscene.ActionShot)}},
		{ID: "c", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip("3s", "1s", cutscene.ActionShot)}},
		{ID: "d", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{clip("4s", "1s", cutscene.ActionShot)}},
	}}
	all := map[string]bool{"a": true, "b": true, "c": true, "d": true}
	got := cameraCuts(cs, 4*time.Second, all)
	want := []CameraCut{{"a", 1, 2}, {"b", 2, 3}, {"c", 3, 4}}
	if !slices.Equal(got, want) {
		t.Errorf("cuts %v, want %v", got, want)
	}
	got = cameraCuts(cs, 4*time.Second, map[string]bool{"a": true, "c": true})
	want = []CameraCut{{"a", 1, 2}, {"c", 3, 4}}
	if !slices.Equal(got, want) {
		t.Errorf("cuts without b %v, want %v", got, want)
	}
}

// TestSequenceFrames checks the cameras' frame changes: Unity's rotation looks down +Z where the mirrored NSGo forward points, and Unreal's rotator points its X axis along the forward with Y and Z swapped and its Z axis along the up.
func TestSequenceFrames(t *testing.T) {
	for _, q := range []math3d.Quat{
		math3d.QuatIdentity(),
		math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 1.1),
		math3d.QuatFromEuler(-0.4, 2.5, 0.3),
		math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, -math.Pi/2+0.01),
	} {
		s := seqQ(q.Norm())
		fwd := s.Rotate([3]float64{0, 0, -1})
		up := s.Rotate([3]float64{0, 1, 0})
		u := unityCameraRot(s)
		uf := u.Rotate([3]float64{0, 0, 1})
		uu := u.Rotate([3]float64{0, 1, 0})
		if !nearArr(uf, [3]float64{-fwd[0], fwd[1], fwd[2]}) || !nearArr(uu, [3]float64{-up[0], up[1], up[2]}) {
			t.Errorf("%v: Unity forward %v up %v, want the mirrored %v %v", q, uf, uu, fwd, up)
		}
		p, y, r := unrealCameraRot(s)
		p, y, r = p*math.Pi/180, y*math.Pi/180, r*math.Pi/180
		sp, cp := math.Sincos(p)
		sy, cy := math.Sincos(y)
		sr, cr := math.Sincos(r)
		// FRotationMatrix's X and Z axes.
		x := [3]float64{cp * cy, cp * sy, sp}
		z := [3]float64{-(cr*sp*cy + sr*sy), cy*sr - cr*sp*sy, cr * cp}
		if !nearArr(x, [3]float64{fwd[0], fwd[2], fwd[1]}) || !nearArr(z, [3]float64{up[0], up[2], up[1]}) {
			t.Errorf("%v: Unreal rotator (%v, %v, %v) gives X %v Z %v, want %v %v", q, p, y, r, x, z, fwd, up)
		}
	}
	if p, y, r := unrealCameraRot(seqQ(math3d.QuatIdentity())); math.Abs(p) > 1e-9 || math.Abs(y+90) > 1e-9 || math.Abs(r) > 1e-9 {
		t.Errorf("identity camera: rotator (%v, %v, %v), want yaw -90, looking down Unreal -Y", p, y, r)
	}
	if got := unwrapDegrees(-179, 179); got != 181 {
		t.Errorf("unwrap -179 after 179 = %v, want 181", got)
	}
}

func nearArr(a, b [3]float64) bool {
	for i := range a {
		if math.Abs(a[i]-b[i]) > 1e-6 {
			return false
		}
	}
	return true
}
