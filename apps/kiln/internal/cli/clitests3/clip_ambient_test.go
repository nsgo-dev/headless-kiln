package clitests3

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestClipAmbientActions(t *testing.T) {
	dir := clitest3.ClipRig(t)
	cases := []struct {
		op     string
		args   []string
		events []string
	}{
		{"stand", nil, nil},
		{"stand", []string{"-side", "left", "-name", "stand_left"}, nil},
		{"sit", nil, nil},
		{"wave", nil, []string{"wave_peak"}},
		{"wave", []string{"-side", "left", "-name", "wave_left"}, []string{"wave_peak"}},
		{"cheer", nil, []string{"cheer_peak"}},
		{"talk", nil, nil},
		{"sleep", nil, nil},
		{"patrol_look", nil, nil},
		{"guard_salute", nil, []string{"salute_hold"}},
		{"guard_salute", []string{"-side", "left", "-name", "salute_left"}, []string{"salute_hold"}},
		{"pickup_ground", nil, []string{"pickup_grab"}},
		{"pickup_ground", []string{"-side", "left", "-name", "pickup_left"}, []string{"pickup_grab"}},
	}
	for _, tc := range cases {
		args := append([]string{tc.op}, tc.args...)
		r := clitest3.ClipRun(t, dir, args...)
		if r.Gait == nil {
			t.Fatalf("%s: missing gait report", tc.op)
		}
		if r.Gait.Frames < 4 || r.Gait.PlantError > 1e-5 {
			t.Errorf("%s report = %+v, want >= 4 frames and plantError <= 1e-5", tc.op, r.Gait)
		}
		got := clitest1.ClipEvents(t, dir, r.Clip)
		if len(got) != len(tc.events) || len(r.Gait.Events) != len(tc.events) {
			t.Fatalf("%s (%s): events = %+v (report %+v), want %v", tc.op, r.Clip, got, r.Gait.Events, tc.events)
		}
		for i, want := range tc.events {
			if got[i].Name != want || r.Gait.Events[i].Name != want {
				t.Errorf("%s (%s): event %d = %q / %q, want %q", tc.op, r.Clip, i, got[i].Name, r.Gait.Events[i].Name, want)
			}
		}
	}
}

func TestClipAmbientFlags(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"sit", "-side", "left", rig}, clicore.ExitUsage, "does not take -side"},
		{[]string{"cheer", "-side", "right", rig}, clicore.ExitUsage, "does not take -side"},
		{[]string{"sleep", "-in-place", rig}, clicore.ExitUsage, "does not take -in-place"},
		{[]string{"patrol_look", "-distance", "1", rig}, clicore.ExitUsage, "does not take -distance"},
		{[]string{"wave", "-side", "up", rig}, clicore.ExitUsage, "-side must be left or right"},
		{[]string{"pickup_ground", "-side", "both", rig}, clicore.ExitUsage, "-side must be left or right"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code != tc.code || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant exit %d mentioning %q", tc.args, code, st, stderr, tc.code, tc.msg)
		}
	}
}

// TestClipWaveProportions waves, cheers and salutes with figures from a big head on short arms to long limbs, and with a grown figure of three sizes of head: the waving hand keeps off the head, above the shoulder and as high as the top of the head where the arm is long enough, the forearm swinging some 50 degrees, cheering hands go past the head, and a saluting one comes to it.
func TestClipWaveProportions(t *testing.T) {
	figures := slices.Clone(clipFigures)
	for _, head := range []float64{0.17, 0.24} {
		f := clipFigures[0]
		f.name, f.head = fmt.Sprintf("adult with a %.2f m head", 2*head), head
		figures = append(figures, f)
	}
	for _, f := range figures {
		dir := clipFigureRig(t, f)
		neck := 1.09*f.leg + f.trunk
		shoulder := neck - 0.4*f.limb - 0.03
		// The figure's hand is a capsule down from the wrist, and its head a ball on the neck.
		r := 0.8 * f.limb
		wrist, knuckles := math3d.Vec3{X: float32(-f.shoulders), Y: float32(shoulder - f.arm)}, math3d.Vec3{X: float32(-f.shoulders), Y: float32(shoulder - 1.1*f.arm)}
		ball := math3d.Vec3{Y: float32(neck + f.head)}
		long := 0.1*f.arm + r
		for _, op := range []string{"wave", "cheer", "guard_salute"} {
			g := clitest3.ClipRun(t, dir, op).Gait
			_, sc, c := clitest3.PlayClip(t, dir, op, time.Duration(g.Duration*float64(time.Second)))
			gap, low, high := math.Inf(1), math.Inf(1), math.Inf(-1)
			elbow := math.Inf(1)
			in, out := math.Inf(1), math.Inf(-1)
			var path []math3d.Vec3
			for n := range c.Frames {
				c.Pose(c.Time(n))
				head := clitest3.HeroPoint(sc, "head", ball)
				a, b := clitest3.HeroPoint(sc, "hand_r", wrist), clitest3.HeroPoint(sc, "hand_r", knuckles)
				along := min(1, max(0, head.Sub(a).Dot(b.Sub(a))/b.Sub(a).LenSq()))
				gap = min(gap, float64(head.Sub(a.Lerp(b, along)).Len())-f.head-r)
				high = max(high, float64(b.Y-head.Y))
				if x := c.Time(n).Seconds() / g.Duration; x > 0.17 && x < 0.81 {
					path = append(path, b.Add(b.Sub(a).Norm().Scale(float32(r))))
					low = min(low, float64(b.Y)-shoulder)
					fore := a.Sub(clitest3.HeroPoint(sc, "lowerarm_r", math3d.Vec3{X: float32(-f.shoulders), Y: float32(shoulder - 0.52*f.arm)}))
					lean := math.Atan2(-float64(fore.X), float64(fore.Y)) * 180 / math.Pi
					in, out = min(in, lean), max(out, lean)
				}
				if x := c.Time(n).Seconds() / g.Duration; x > 0.35 && x < 0.6 {
					// How far to its side the upper arm, which hangs straight down at rest, points.
					top := math3d.Vec3{X: float32(-f.shoulders), Y: float32(shoulder)}
					arm := clitest3.HeroPoint(sc, "upperarm_r", top.Sub(math3d.Vec3{Y: 1})).Sub(clitest3.HeroPoint(sc, "upperarm_r", top))
					elbow = min(elbow, -float64(arm.X))
				}
			}
			wide := 0.0
			for i, p := range path {
				for _, q := range path[:i] {
					wide = max(wide, float64(p.Sub(q).Len()))
				}
			}
			t.Logf("%s %s: the hand, %.3f m long, passes %.3f m from the head, %.3f m above the shoulder, on a path %.3f m wide by a head of %.3f m; the forearm leans %.0f to %.0f degrees", f.name, op, long, gap, low, wide, 2*f.head, in, out)
			switch op {
			case "wave":
				if high := min(neck+2*f.head-shoulder, 0.6*f.arm); gap < 0.2*long || low < high {
					t.Errorf("%s: the waving hand passes %.3f m from the head and %.3f m above the shoulder; want %.3f off it and %.3f up", f.name, gap, low, 0.2*long, high)
				}
				if out-in < 45 || out-in > 65 || wide < 0.45*f.arm {
					t.Errorf("%s: the forearm swings from %.0f to %.0f degrees and the hand on a path %.3f m wide; want some 50 degrees and %.3f m", f.name, in, out, wide, 0.45*f.arm)
				}
			case "cheer":
				if gap < 0.25*long || high < -0.5*f.head {
					t.Errorf("%s: a cheering hand passes %.3f m from the head and rises to %.3f m above its middle", f.name, gap, high)
				}
			case "guard_salute":
				if gap < -0.25*r || gap > 0.5*long {
					t.Errorf("%s: the saluting hand comes to %.3f m from the head, want it on the brow", f.name, gap)
				}
				if elbow < 0.5 {
					t.Errorf("%s: the saluting elbow is %.2f of the upper arm out to the side, want half or more: in front of the body it puts the forearm across the face", f.name, elbow)
				}
			}
		}
	}
}
