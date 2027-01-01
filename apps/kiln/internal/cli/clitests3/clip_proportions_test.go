package clitests3

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// clipFigure is a figure's proportions in metres: how long its legs, trunk and arms are, how far apart its hips and shoulders stand, how thick its limbs are, how long its feet and how big its head.
type clipFigure struct {
	name                                               string
	leg, trunk, arm, hips, shoulders, limb, foot, head float64
}

var clipFigures = []clipFigure{
	{"adult", 0.82, 0.52, 0.52, 0.09, 0.19, 0.055, 0.15, 0.12},
	{"chibi", 0.26, 0.3, 0.24, 0.07, 0.13, 0.045, 0.08, 0.2},
	{"ogre", 0.9, 0.95, 0.98, 0.17, 0.42, 0.12, 0.24, 0.17},
	{"lanky", 1.12, 0.5, 0.72, 0.08, 0.17, 0.04, 0.17, 0.11},
}

// clipFigureRig is clitest3.ClipRig with f as the template scene's hero, its arms ending in hands.
func clipFigureRig(t *testing.T, f clipFigure) string {
	t.Helper()
	dir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "skinned", dir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d\n%s", code, stderr)
	}
	ankle := 0.09 * f.leg
	hip := ankle + f.leg
	neck := hip + f.trunk
	shoulder := neck - 0.4*f.limb - 0.03
	elbow, wrist := shoulder-0.52*f.arm, shoulder-f.arm
	knee := ankle + 0.5*f.leg
	var bones, prims strings.Builder
	bone := func(name, parent string, head, tail [3]float64) {
		if parent != "" {
			parent = "parent: " + parent + ", "
		}
		fmt.Fprintf(&bones, "  - {name: %s, %shead: [%.4f, %.4f, %.4f], tail: [%.4f, %.4f, %.4f], orient: bone}\n", name, parent, head[0], head[1], head[2], tail[0], tail[1], tail[2])
	}
	bone("pelvis", "", [3]float64{0, hip, 0}, [3]float64{0, hip + 0.25*f.trunk, 0})
	bone("spine", "pelvis", [3]float64{0, hip + 0.25*f.trunk, 0}, [3]float64{0, neck, 0})
	bone("head", "spine", [3]float64{0, neck, 0}, [3]float64{0, neck + 2*f.head, 0})
	for _, s := range []struct {
		tail string
		x    float64
	}{{"_l", 1}, {"_r", -1}} {
		out := s.x * f.shoulders
		bone("upperarm"+s.tail, "spine", [3]float64{out, shoulder, 0}, [3]float64{out, elbow, -0.01})
		bone("lowerarm"+s.tail, "upperarm"+s.tail, [3]float64{out, elbow, -0.01}, [3]float64{out, wrist, 0})
		bone("hand"+s.tail, "lowerarm"+s.tail, [3]float64{out, wrist, 0}, [3]float64{out, wrist - 0.14*f.arm, 0})
		at := s.x * f.hips
		bone("thigh"+s.tail, "pelvis", [3]float64{at, hip, 0}, [3]float64{at, knee, 0.01})
		bone("shin"+s.tail, "thigh"+s.tail, [3]float64{at, knee, 0.01}, [3]float64{at, ankle, 0})
		bone("foot"+s.tail, "shin"+s.tail, [3]float64{at, ankle, 0}, [3]float64{at, 0.3 * ankle, 0.7 * f.foot})
	}
	fmt.Fprintf(&prims, "  - {shape: capsule, a: [0, %.4f, 0], b: [0, %.4f, 0], radius: %.4f, radiusB: %.4f, bone: pelvis}\n", hip, hip+0.2*f.trunk, f.hips+0.3*f.limb, 0.6*f.shoulders)
	fmt.Fprintf(&prims, "  - {shape: capsule, a: [0, %.4f, 0], b: [0, %.4f, 0], radius: %.4f, radiusB: %.4f, k: 0.03, bone: spine}\n", hip+0.3*f.trunk, neck-0.6*f.shoulders, 0.6*f.shoulders, 0.7*f.shoulders)
	fmt.Fprintf(&prims, "  - {shape: sphere, pos: [0, %.4f, 0], radius: %.4f, bone: head}\n", neck+f.head, f.head)
	limb := func(name string, x, top, foot, r float64) {
		fmt.Fprintf(&prims, "  - {shape: capsule, a: [%.4f, %.4f, 0], b: [%.4f, %.4f, 0], radius: %.4f, bone: %s_l, mirrorBone: %s_r}\n", x, top, x, foot, r, name, name)
	}
	limb("upperarm", f.shoulders, shoulder, elbow, f.limb)
	limb("lowerarm", f.shoulders, elbow, wrist, 0.8*f.limb)
	limb("hand", f.shoulders, wrist, wrist-0.1*f.arm, 0.8*f.limb)
	limb("thigh", f.hips, hip, knee, min(f.hips, 1.3*f.limb))
	limb("shin", f.hips, knee, ankle+min(0.8*f.hips, f.limb)-0.4*ankle, min(0.8*f.hips, f.limb))
	fmt.Fprintf(&prims, "  - {shape: box, pos: [%.4f, %.4f, %.4f], size: [%.4f, %.4f, %.4f], round: %.4f, bone: foot_l, mirrorBone: foot_r}\n", f.hips, 0.5*ankle+0.004, 0.3*f.foot, 1.5*min(f.hips, f.limb), 0.6*ankle, 1.3*f.foot, 0.2*ankle)
	sculpt := clitest1.WriteTestFile(t, filepath.Join(dir, "rig.sculpt.yaml"), "version: 1\nname: rig\nresolution: 72\nsmoothness: 0.01\nmirror: x\ncolor: '#7c9cb8'\nbones:\n"+bones.String()+"primitives:\n"+prims.String())
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", sculpt, "-o", filepath.Join(dir, "rig.glb")); code != clicore.ExitOK {
		t.Fatalf("sculpt %s: exit %d\n%s", f.name, code, stderr)
	}
	return dir
}

// kneeOf is the knee angle in degrees of the leg on side in a pose, 180 for a straight one.
func kneeOf(j map[string]math3d.Vec3, side string) float64 {
	a, b := j["thigh"+side].Sub(j["shin"+side]).Norm(), j["foot"+side].Sub(j["shin"+side]).Norm()
	return math.Acos(min(1, max(-1, float64(a.Dot(b))))) * 180 / math.Pi
}

// TestClipRunProportions runs, walks and stands figures of four builds with no flags: each leg of the run is above 160 degrees at the knee as it pushes off, folds in the swing, and no foot slides or sinks.
func TestClipRunProportions(t *testing.T) {
	for _, f := range clipFigures {
		dir := clipFigureRig(t, f)
		for _, op := range []string{"run", "walk", "idle"} {
			res := clitest3.ClipRun(t, dir, op)
			g := res.Gait
			_, sc, c := clitest3.PlayClip(t, dir, op, time.Duration(g.Duration*float64(time.Second)))
			slip, low := clitest1.GroundContact(t, sc, c)
			t.Logf("%s %s: knee %.0f at push-off, hips %.3f m low, slip %.2g m, lowest %.2g m", f.name, op, g.PushKnee, g.HipDrop, slip, low)
			if g.PlantError > 1e-5 || slip > 0.007 || low < -1e-3 {
				t.Errorf("%s %s: plant error %g, skin slips %.4g m and reaches y = %.4g m", f.name, op, g.PlantError, slip, low)
			}
			if g.HipDrop > 0.1*g.LegLength {
				t.Errorf("%s %s: hips %.3g m low on %.3g m legs, a crouch", f.name, op, g.HipDrop, g.LegLength)
			}
			if op != "run" {
				continue
			}
			if g.PushKnee <= 160 || len(res.Diagnostics) > 0 {
				t.Errorf("%s run: knee %.4g degrees at push-off with %v, want over 160 and no warning", f.name, g.PushKnee, res.Diagnostics)
			}
			for _, side := range []string{"_l", "_r"} {
				straight, folded := 0.0, 180.0
				for n := 0; n < c.Frames; n++ {
					c.Pose(c.Time(n))
					j := clitest3.HeroJoints(sc)
					// Behind the hips the leg pushes off; the most bent moment is in the swing.
					if j["foot"+side].Z < j["pelvis"].Z-0.2*float32(g.LegLength) && j["foot"+side].Y < 0.4*float32(g.LegLength) {
						straight = max(straight, kneeOf(j, side))
					}
					folded = min(folded, kneeOf(j, side))
				}
				if straight <= 160 || folded >= 100 {
					t.Errorf("%s run: leg %s opens to %.4g degrees behind the body and folds to %.4g, want over 160 and under 100", f.name, side, straight, folded)
				}
			}
		}
	}
}

// TestClipRunBentWarning runs over a slope too steep for the legs to straighten on and expects the finding that says so, with the knee's angle in the report.
func TestClipRunBentWarning(t *testing.T) {
	dir := clitest3.ClipRig(t)
	prefix, _, _ := strings.Cut(clitest1.AnimContactsScene, "      - id: ground")
	hill := clitest1.WriteTestFile(t, filepath.Join(dir, "hill.scene.yaml"), prefix+"      - id: hill\n        rotX: -0.35\n        csg: {shape: box, size: [6, 0.02, 30]}\n")
	res := clitest3.ClipRun(t, dir, "run", "-cycles", "2", "-ground-scene", hill, "-ground", "hill")
	if k := res.Gait.PushKnee; k <= 90 || k >= 160 || !slices.ContainsFunc(res.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeRunBentLegs }) {
		t.Errorf("knee %.4g degrees at push-off with diagnostics %v, want a bent run and run-bent-legs", k, res.Diagnostics)
	}
}

// TestClipAttackBigFeet strikes with a figure whose feet are as long as its legs: the back foot stays on the ground with its heel up a little, where lifted as far as a person's its boot would stand up beside the body.
func TestClipAttackBigFeet(t *testing.T) {
	f := clipFigure{"gnome", 0.15, 0.3, 0.24, 0.07, 0.13, 0.045, 0.15, 0.2}
	dir := clipFigureRig(t, f)
	g := clitest3.ClipRun(t, dir, "attack").Gait
	_, sc, c := clitest3.PlayClip(t, dir, "attack", time.Duration(g.Duration*float64(time.Second)))
	c.Pose(0)
	rest := clitest3.HeroJoints(sc)
	most := 0.0
	for n := 0; n < c.Frames; n++ {
		c.Pose(c.Time(n))
		most = max(most, float64(clitest3.HeroJoints(sc)["foot_r"].Y-rest["foot_r"].Y))
	}
	if most < 0.05*g.LegLength || most > 0.4*g.LegLength {
		t.Errorf("the back ankle rises %.3g m on %.3g m legs, want a heel lifted by 0.05 to 0.4 of them", most, g.LegLength)
	}
}

// TestClipAttackHeldWeapon attacks with a sword attached to the hand of figures of four builds, no flags and each style: the front foot steps, the arm is out at the hit, the blade stays clear of the body and off the ground with its edge leading, the hit event is on the reported moment, and the clip ends in the guard it began in.
func TestClipAttackHeldWeapon(t *testing.T) {
	for i, f := range clipFigures {
		dir := clipFigureRig(t, f)
		sword := filepath.Join(dir, "sword.glb")
		length := fmt.Sprintf("%.3g", 0.95*f.leg)
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "sword", "-length", length, "-o", sword); code != clicore.ExitOK {
			t.Fatalf("sword: exit %d\n%s", code, stderr)
		}
		rig := filepath.Join(dir, "rig.glb")
		if code, st, stderr := clitest1.RunCapture(t, "socket", rig, "-attach", sword+":hand_r", "-o", rig); code != clicore.ExitOK {
			t.Fatalf("%s: attach a %s m sword: exit %d\n%s%s", f.name, length, code, st, stderr)
		}
		runs := [][]string{nil}
		if i == 0 {
			for _, style := range []string{"horizontal", "backhand", "overhead", "thrust", "combo"} {
				runs = append(runs, []string{"-style", style})
			}
		}
		for _, args := range runs {
			what := strings.TrimSpace(f.name + " attack " + strings.Join(args, " "))
			g := clitest3.ClipRun(t, dir, append([]string{"attack"}, args...)...).Gait
			s := g.Strike
			if s == nil || s.Weapon != "one-hand" || s.Held == "" {
				t.Fatalf("%s: strike report %+v, want the sword in the hand found", what, s)
			}
			t.Logf("%s: %+v", what, *s)
			if s.Lunge < 0.2*g.LegLength || s.Elbow < 150 || s.BodyGap <= 0 || s.GroundGap <= 0 || g.PlantError > 1e-5 {
				t.Errorf("%s: steps %.3g m, elbow %.4g degrees at the hit, blade %.3g m off the body and %.3g m off the ground, plant error %g", what, s.Lunge, s.Elbow, s.BodyGap, s.GroundGap, g.PlantError)
			}
			if style := s.Style; style != "thrust" && style != "combo" && s.EdgeOff > 10 {
				t.Errorf("%s: the edge is %.3g degrees off the cut", what, s.EdgeOff)
			}
			var hits []float64
			for _, e := range g.Events {
				if e.Name == "hit" {
					hits = append(hits, e.Time)
				}
			}
			want := 1
			if s.Style == "combo" {
				want = 3
			}
			if len(hits) != want {
				t.Fatalf("%s: hits at %v, want %d", what, hits, want)
			}
			if !slices.ContainsFunc(s.Moments, func(m animcore.StrikeMoment) bool { return m.Name == "Hit" && math.Abs(m.Time-hits[0]) < 1e-3 }) {
				t.Errorf("%s: moments %+v, want a hit at %g s", what, s.Moments, hits[0])
			}
			_, sc, c := clitest3.PlayClip(t, dir, "attack", time.Duration(g.Duration*float64(time.Second)))
			slip, low := clitest1.GroundContact(t, sc, c)
			if slip > 0.01 || low < -1e-3 {
				t.Errorf("%s: planted skin slips %.4g m and reaches y = %.4g m", what, slip, low)
			}
			c.Pose(0)
			first := clitest3.HeroJoints(sc)
			c.Pose(time.Duration(g.Duration * float64(time.Second)))
			for name, p := range clitest3.HeroJoints(sc) {
				if !p.ApproxEqual(first[name], 1e-3) {
					t.Errorf("%s: %s ends at %v, not back in the guard at %v", what, name, p, first[name])
				}
			}
		}
	}
}

// TestClipAttackSheetAndFlags writes an attack's labelled sheet, holds a weapon by -weapon alone, loops the guard, and refuses flags that make no sense.
func TestClipAttackSheetAndFlags(t *testing.T) {
	dir := clipFigureRig(t, clipFigures[0])
	rig := filepath.Join(dir, "rig.glb")
	sheet := filepath.Join(dir, "attack.png")
	res := clitest3.ClipRun(t, dir, "attack", "-weapon", "two-hand", "-sheet", sheet)
	if s := res.Gait.Strike; res.Sheet != sheet || s.Weapon != "two-hand" || s.Style != "slash" || len(s.Moments) < 5 {
		t.Fatalf("sheet %q, strike %+v", res.Sheet, s)
	}
	file, err := os.Open(sheet)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() < 5*b.Dy()/3 {
		t.Errorf("the sheet is %v, want a row of moments for each of three views", b)
	}
	guard := clitest3.ClipRun(t, dir, "guard").Gait
	_, sc, c := clitest3.PlayClip(t, dir, "guard", time.Duration(guard.Duration*float64(time.Second)))
	c.Pose(0)
	first := clitest3.HeroJoints(sc)
	c.Pose(time.Duration(guard.Duration * float64(time.Second)))
	for name, p := range clitest3.HeroJoints(sc) {
		if !p.ApproxEqual(first[name], 1e-4) {
			t.Errorf("guard: %s ends at %v, want its start %v", name, p, first[name])
		}
	}
	// The template's arms end at the elbow and have no hand to hold a sword.
	if code, st, stderr := clitest1.RunCapture(t, "clip", "attack", "-weapon", "one-hand", filepath.Join(clitest3.ClipRig(t), "rig.glb")); code != clicore.ExitFailed || !strings.Contains(st+stderr, "with a LowerArm and a Hand") {
		t.Errorf("a sword for a rig without hands: exit %d\n%s%s", code, st, stderr)
	}
	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"attack", "-style", "twirl", rig}, "-style"},
		{[]string{"attack", "-weapon", "spoon", rig}, "-weapon"},
		{[]string{"walk", "-style", "slash", rig}, "does not take -style"},
		{[]string{"guard", "-style", "slash", rig}, "does not take -style"},
		{[]string{"events", "-sheet", "x.png", rig}, "does not take -sheet"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, c.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(st+stderr, c.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant a usage error mentioning %q", c.args, code, st, stderr, c.msg)
		}
	}
}

// TestClipAttackSpear attacks with a spear held at the middle of its shaft: the whole weapon, the shaft behind the hands included, stays out of the body in every style, and the warning that it did not is for a weapon that no swing can keep out.
func TestClipAttackSpear(t *testing.T) {
	for _, i := range []int{0, 3} {
		f := clipFigures[i]
		dir := clipFigureRig(t, f)
		rig, spear := filepath.Join(dir, "rig.glb"), filepath.Join(dir, "spear.glb")
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "spear", "-length", fmt.Sprintf("%.3g", 2.2*f.leg), "-o", spear); code != clicore.ExitOK {
			t.Fatalf("spear: exit %d\n%s", code, stderr)
		}
		if code, st, stderr := clitest1.RunCapture(t, "socket", rig, "-attach", spear+":hand_r", "-o", rig); code != clicore.ExitOK {
			t.Fatalf("%s: attach: exit %d\n%s%s", f.name, code, st, stderr)
		}
		for _, args := range [][]string{{"guard"}, {"attack"}, {"attack", "-style", "slash"}, {"attack", "-style", "overhead"}} {
			res := clitest3.ClipRun(t, dir, args...)
			s := res.Gait.Strike
			t.Logf("%s %v: %+v", f.name, args, *s)
			if s.Weapon != "spear" || s.BodyGap <= 0 || s.GroundGap <= 0 || len(res.Diagnostics) > 0 {
				t.Errorf("%s %v: %s %.3g m off the body and %.3g m off the ground with %v, want a spear clear of both", f.name, args, s.Weapon, s.BodyGap, s.GroundGap, res.Diagnostics)
			}
		}
	}
}

// TestClipAttackGreatsword attacks with a sword in both hands: raised over the shoulder, its handle passes beside the head, not through it.
func TestClipAttackGreatsword(t *testing.T) {
	f := clipFigures[0]
	dir := clipFigureRig(t, f)
	rig, sword := filepath.Join(dir, "rig.glb"), filepath.Join(dir, "greatsword.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "sword", "-style", "greatsword", "-o", sword); code != clicore.ExitOK {
		t.Fatalf("greatsword: exit %d\n%s", code, stderr)
	}
	if code, st, stderr := clitest1.RunCapture(t, "socket", rig, "-attach", sword+":hand_r", "-o", rig); code != clicore.ExitOK {
		t.Fatalf("attach: exit %d\n%s%s", code, st, stderr)
	}
	for _, args := range [][]string{{"attack"}, {"attack", "-style", "horizontal"}, {"attack", "-style", "overhead"}} {
		res := clitest3.ClipRun(t, dir, args...)
		s := res.Gait.Strike
		t.Logf("%v: %+v", args, *s)
		if s.Weapon != "two-hand" || s.BodyGap <= 0 || s.GroundGap <= 0 || len(res.Diagnostics) > 0 {
			t.Errorf("%v: %s %.3g m off the body and %.3g m off the ground with %v, want a sword in both hands clear of both", args, s.Weapon, s.BodyGap, s.GroundGap, res.Diagnostics)
		}
		_, sc, c := clitest3.PlayClip(t, dir, "attack", time.Duration(res.Gait.Duration*float64(time.Second)))
		for n := 0; n < c.Frames; n++ {
			c.Pose(c.Time(n))
			j := clitest3.HeroJoints(sc)
			skull, r, l := j["head"].Add(math3d.Vec3{Y: float32(f.head)}), j["hand_r"], j["hand_l"]
			d := l.Sub(r)
			near := r.Add(d.Scale(min(1, max(0, skull.Sub(r).Dot(d)/d.LenSq())))).Sub(skull).Len()
			if float64(near) < 0.8*f.head {
				t.Errorf("%v: the hands pass %.3g m from the middle of the %.3g m head at %v", args, near, f.head, c.Time(n))
			}
		}
	}
}
