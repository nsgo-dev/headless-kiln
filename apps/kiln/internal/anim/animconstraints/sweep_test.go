package animconstraints

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

var update = flag.Bool("update", false, "rewrite the pose goldens in testdata/golden")

// looping is the Options of the sweeps that check the seam.
var looping = animimport.Options{Loop: true}

// sweep loads the cutscene text with files against the sweep scene and sweeps it.
func sweep(t *testing.T, text string, files map[string]string, o animimport.Options, track ...string) (*sceneclothedit1.Scene, *animimport.Clip, *animimport.Analysis, []diag.Diagnostic) {
	t.Helper()
	sc, c := mustLoad(t, text, files, o)
	a, ds := animimport.Sweep(c, track)
	return sc, c, a, ds
}

// checkPlaced checks a sweep warning's common fields and that it sits on the line of text holding marker; file is the base name of the file it is in.
func checkPlaced(t *testing.T, d diag.Diagnostic, text, file, stage, field, object, marker string) {
	t.Helper()
	if d.Severity != diag.Warning || d.Stage != stage || filepath.Base(d.File) != file || d.Field != field || d.Object != object || d.Message == "" || d.Fix == "" {
		t.Errorf("%s: %+v", d.Code, d)
	}
	if line := lineOf(t, text, marker); d.Line != line || d.Column == 0 {
		t.Errorf("%s at %d:%d, want line %d", d.Code, d.Line, d.Column, line)
	}
}

func TestSweepClean(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, ds, err := animimport.Load(sweepCutscene, sc, looping)
	if err != nil || len(ds) != 0 {
		t.Fatalf("Load: %v %v", err, ds)
	}
	rest := worldTransforms(sc)
	a, ds := animimport.Sweep(c, []string{"pedal_r_foot", "ankle", "pedal_r_foot", "bike"})
	if len(ds) != 0 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("the clean clip has %d diagnostics", len(ds))
	}
	if a.FPS != 12 || a.Frames != 24 || !a.Loop || a.Length != 2 || len(a.IK) != 1 {
		t.Fatalf("analysis = %+v", a)
	}
	ik := a.IK[0]
	if ik.Track != "leg" || ik.Field != "tracks[2].clips[0]" || ik.Frames != 24 || len(ik.ClampedFrames)+len(ik.NearLimitFrames)+len(ik.FlipFrames)+len(ik.ErrorFrames) != 0 || ik.MaxError > 1e-4 {
		t.Errorf("ik = %+v", ik)
	}
	if ik.ClampedFrames == nil || ik.FlipFrames == nil {
		t.Error("empty frame lists must be [] in JSON, not null")
	}
	if ik.Dist.Min >= ik.Dist.Max || ik.Dist.Max >= ik.Reach {
		t.Errorf("dist %+v reach %v", ik.Dist, ik.Reach)
	}
	if a.Seam == nil || a.Seam.MaxPosDelta > 1e-5 || a.Seam.MaxRotDeg > animimport.SeamRotTolDeg {
		t.Errorf("seam = %+v", a.Seam)
	}

	if got := worldTransforms(sc); !slices.Equal(got, rest) {
		t.Error("Sweep does not leave the scene at rest")
	}

	// One world position per frame, in frame order, for each distinct id.
	if len(a.Tracks) != 3 {
		t.Fatalf("tracks for %d ids", len(a.Tracks))
	}
	for n := 1; n <= a.Frames; n++ {
		c.Pose(c.Time(n))
		p := sc.Built.Objects["pedal_r_foot"].WorldMatrix().TransformPoint(math3d.Vec3{})
		if got := a.Tracks["pedal_r_foot"][n-1]; got != [3]float32{p.X, p.Y, p.Z} {
			t.Errorf("frame %d: track %v, posed %v", n, got, p)
		}
		if d := vec3(a.Tracks["ankle"][n-1]).Sub(vec3(a.Tracks["pedal_r_foot"][n-1])).Len(); d > 1e-4 {
			t.Errorf("frame %d: ankle %.3g m off the pedal", n, d)
		}
	}
	if b := a.Tracks["bike"]; b[0] != b[len(b)-1] {
		t.Errorf("the static bike moved: %v", b)
	}

	if b, err := json.Marshal(a); err != nil || bytes.Contains(b, []byte(`"tracks"`)) || !bytes.Contains(b, []byte(`"clampedFrames":[]`)) {
		t.Errorf("JSON %s, %v", b, err)
	}
}

func vec3(p [3]float32) math3d.Vec3 { return math3d.Vec3{X: p[0], Y: p[1], Z: p[2]} }

func TestSweepUnknownTrack(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, _, err := animimport.Load(sweepCutscene, sc, animimport.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, ds := animimport.Sweep(c, []string{"ankel", "ankle"})
	d := only(t, ds, diag.CodeAnimNodeMissing)
	if d.Severity != diag.Error || d.Stage != diag.StageSweep || d.Object != "ankel" || !strings.Contains(d.Fix, `"ankle"`) {
		t.Errorf("diagnostic = %+v", d)
	}
	if len(a.Tracks) != 1 || len(a.Tracks["ankle"]) != 24 {
		t.Errorf("tracks = %v", a.Tracks)
	}
}

// legReach is the reach of the sweep scene's leg: two bones of hypot(0.1, 0.38).
var legReach = 2 * math.Hypot(0.1, 0.38)

// reachFrames computes, independently of the player's solver, the frames where the hip-to-foot distance of the sweep scene's leg is beyond its reach and within NearLimitFrac of it.
func reachFrames(sc *sceneclothedit1.Scene, c *animimport.Clip) (clamped, near []int) {
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		d := animbvh.Pos(sc.Built.Objects["pedal_r_foot"]).Sub(animbvh.Pos(sc.Built.Objects["hip"])).Len()
		switch {
		case d > legReach:
			clamped = append(clamped, n)
		case legReach-d < animimport.NearLimitFrac*legReach:
			near = append(near, n)
		}
	}
	return clamped, near
}

func TestSweepIKReach(t *testing.T) {
	// Raising the pelican 7 cm puts the pedal out of reach just before the bottom of each turn (frames 3-4 and 15-16) and near the limit just after it (frames 5 and 17).
	text := header + pedalTrack + animTrack("lift", "pelican", "lift.animation.yaml") + legTrack
	files := map[string]string{"pedal.animation.yaml": pedalling, "lift.animation.yaml": animation("2", false, `{property: "y", keys: [{time: 0, value: 1.07}]}`)}
	sc, c, a, ds := sweep(t, text, files, looping)
	if got := codes(ds); !slices.Equal(got, []string{diag.CodeIKNearLimit, diag.CodeIKUnreachable}) && !slices.Equal(got, []string{diag.CodeIKUnreachable, diag.CodeIKNearLimit}) {
		t.Fatalf("codes = %v", got)
	}
	clamped, near := reachFrames(sc, c)
	un := only(t, ds, diag.CodeIKUnreachable)
	checkPlaced(t, un, text, "test.cutscene.yaml", diag.StageSweep, "tracks[2].clips[0].target", "ankle", "target: pedal_r_foot")
	if want := [][2]int{{3, 4}, {15, 16}}; !slices.Equal(un.Frames, want) || !slices.Equal(un.Frames, diag.Ranges(clamped)) {
		t.Errorf("unreachable frames %v, want %v (independent %v)", un.Frames, want, diag.Ranges(clamped))
	}
	nl := only(t, ds, diag.CodeIKNearLimit)
	checkPlaced(t, nl, text, "test.cutscene.yaml", diag.StageSweep, "tracks[2].clips[0].target", "ankle", "target: pedal_r_foot")
	if want := [][2]int{{5, 5}, {17, 17}}; !slices.Equal(nl.Frames, want) || !slices.Equal(nl.Frames, diag.Ranges(near)) {
		t.Errorf("near-limit frames %v, independent %v", nl.Frames, diag.Ranges(near))
	}
	ik := a.IK[0]
	if !slices.Equal(ik.ClampedFrames, clamped) || !slices.Equal(ik.NearLimitFrames, near) {
		t.Errorf("stats %+v", ik)
	}
	over := float64(ik.Dist.Max - ik.Reach)
	if !strings.Contains(un.Message, fmt.Sprintf("%.3g m out of reach", over)) {
		t.Errorf("message %q does not give the overshoot %.3g", un.Message, over)
	}
	// A clamped leg still ends at full stretch towards the target.
	if ik.MaxError > 1e-4 || len(ik.ErrorFrames) != 0 {
		t.Errorf("max error %v", ik.MaxError)
	}
}

func TestSweepIKNearLimitOnly(t *testing.T) {
	// A fixed goal 0.99 × reach below the hip: never clamped, always near the limit.
	text := header + ikTrack("reach", "hip", "knee", "ankle", fmt.Sprintf("targetPos: [-0.05, %.6f, 0.1], pole: [0.6, 0.8, 0.1]", 1-0.99*legReach))
	_, _, a, ds := sweep(t, text, nil, looping)
	d := only(t, ds, diag.CodeIKNearLimit)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[0].clips[0].targetPos", "ankle", "targetPos")
	if len(ds) != 1 || !slices.Equal(d.Frames, [][2]int{{1, 24}}) {
		t.Errorf("diagnostics %v, frames %v", codes(ds), d.Frames)
	}
	if len(a.IK[0].ClampedFrames) != 0 {
		t.Errorf("clamped %v", a.IK[0].ClampedFrames)
	}
}

func TestSweepIKEase(t *testing.T) {
	// The same goal, but the clip covers only the second second and eases in: the near-limit frames are those it holds at full weight.
	text := header + fmt.Sprintf("  - id: reach\n    kind: ik\n    upper: hip\n    lower: knee\n    end: ankle\n    clips:\n      - {start: 1s, duration: 1s, easeIn: 250ms, targetPos: [-0.05, %.6f, 0.1], pole: [0.6, 0.8, 0.1]}\n", 1-0.99*legReach)
	_, _, a, ds := sweep(t, text, nil, animimport.Options{})
	d := only(t, ds, diag.CodeIKNearLimit)
	if !slices.Equal(d.Frames, [][2]int{{16, 24}}) || a.IK[0].Frames != 9 {
		t.Errorf("frames %v, stats %+v", d.Frames, a.IK[0])
	}
}

func TestSweepIKFlip(t *testing.T) {
	// The pole sits at the crank axle, inside the circle the foot draws, so the hip-to-foot line sweeps across it twice a turn.
	text := header + pedalTrack + ikTrack("leg", "hip", "knee", "ankle", "target: pedal_r_foot, pole: [0, 0.4, 0.1]")
	sc, c, a, ds := sweep(t, text, map[string]string{"pedal.animation.yaml": pedalling}, looping)
	d := only(t, ds, diag.CodeIKFlip)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[1].clips[0].pole", "ankle", "pole: [0, 0.4")
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}

	// Independently: the whole leg lies in the plane z=0.1, so the knee's side is the sign of the 2D cross product of hip→foot and hip→knee.
	var flips []int
	prev := 0
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		h, k, f := animbvh.Pos(sc.Built.Objects["hip"]), animbvh.Pos(sc.Built.Objects["knee"]), animbvh.Pos(sc.Built.Objects["pedal_r_foot"])
		hf, hk := f.Sub(h), k.Sub(h)
		side := 1
		if hf[0]*hk[1]-hf[1]*hk[0] < 0 {
			side = -1
		}
		if prev != 0 && side != prev {
			flips = append(flips, n)
		}
		prev = side
	}
	if len(flips) < 2 || !slices.Equal(a.IK[0].FlipFrames, flips) || !slices.Equal(d.Frames, diag.Ranges(flips)) {
		t.Errorf("flip frames %v / %v, independent %v", a.IK[0].FlipFrames, d.Frames, flips)
	}
}

func TestSweepIKFlipAcrossSeam(t *testing.T) {
	// The goal sits 0.4 m below the hip line and the pole far below the goal, so the knee's side is the side of the goal the hip is on; sliding the pelican from x=-0.25 to 0.37 carries the hip across the goal once, near t=0.97 s, so frame 1 and the last frame bend opposite ways.
	slide := animation("2", false, `{property: "x", keys: [{time: 0, value: -0.25}, {time: 2, value: 0.37}]}`)
	files := map[string]string{"slide.animation.yaml": slide}
	goal := "targetPos: [0, 0.6, 0.1], pole: [0, -5, 0.1]"
	flips := func(text string, o animimport.Options) []int {
		t.Helper()
		_, _, a, _ := sweep(t, text, files, o)
		return a.IK[0].FlipFrames
	}
	whole := header + animTrack("slide", "pelican", "slide.animation.yaml") + ikTrack("leg", "hip", "knee", "ankle", goal)
	looped := flips(whole, looping)
	if len(looped) != 2 || looped[0] != 1 {
		t.Errorf("looping whole clip: flip frames %v, want frame 1 and the crossing", looped)
	}
	// Without -loop, frame 1 follows nothing.
	if got := flips(whole, animimport.Options{}); !slices.Equal(got, looped[1:]) {
		t.Errorf("non-looping: flip frames %v, want %v", got, looped[1:])
	}
	// A clip that does not cover the whole cutscene does not wrap: its last frame is not followed by its first.
	partial := header + animTrack("slide", "pelican", "slide.animation.yaml") + "  - id: leg\n    kind: ik\n    upper: hip\n    lower: knee\n    end: ankle\n    clips:\n      - {start: 0s, duration: 1900ms, " + goal + "}\n"
	if got := flips(partial, looping); !slices.Equal(got, looped[1:]) {
		t.Errorf("partial clip: flip frames %v, want %v", got, looped[1:])
	}
}

func TestSweepIKFlipWalkPastPole(t *testing.T) {
	// The pelican slides 2 m while the pole sits about 1.4 m from the hip, so the hip passes the world-space pole: moving it farther out along the walk does not help, and the fix says so.
	slide := animation("2", false, `{property: "x", keys: [{time: 0, value: -1}, {time: 2, value: 1}]}`)
	text := header + animTrack("slide", "pelican", "slide.animation.yaml") + ikTrack("leg", "hip", "knee", "ankle", "targetPos: [0, 0.6, 0.1], pole: [0, 0, 0.1]")
	_, _, _, ds := sweep(t, text, map[string]string{"slide.animation.yaml": slide}, animimport.Options{})
	d := only(t, ds, diag.CodeIKFlip)
	if !strings.Contains(d.Fix, "world space") || !strings.Contains(d.Fix, `"hip" joint travels 1.9`) {
		t.Errorf("fix %q does not say the pole is in world space", d.Fix)
	}
}

func TestSweepIKScaledAncestor(t *testing.T) {
	// Stretching the pelican along y shears the rotated hip's children: WorldTransform no longer gives where they are drawn, while the player solves in the hip's parent space and the drawn ankle reaches the goal.
	stretch := animation("2", false, `{property: scaleY, keys: [{time: 0, value: 2}]}`)
	text := header + animTrack("stretch", "pelican", "stretch.animation.yaml") + ikTrack("leg", "hip", "knee", "ankle", "targetPos: [0.1, 0.4, 0.1], pole: [0.6, 0.8, 0.1]")
	sc, c, a, ds := sweep(t, text, map[string]string{"stretch.animation.yaml": stretch}, animimport.Options{}, "ankle")
	if len(ds) != 0 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Errorf("codes = %v", codes(ds))
	}
	if ik := a.IK[0]; ik.Frames != 24 || ik.MaxError > 1e-4 || len(ik.ErrorFrames)+len(ik.ClampedFrames)+len(ik.NearLimitFrames)+len(ik.FlipFrames) != 0 {
		t.Errorf("ik = %+v", ik)
	}
	goal := math3d.Vec3{X: 0.1, Y: 0.4, Z: 0.1}
	c.Pose(0)
	ankle := sc.Built.Objects["ankle"]
	if drawn := ankle.WorldMatrix().TransformPoint(math3d.Vec3{}); drawn.Sub(goal).Len() > 1e-4 {
		t.Fatalf("the player left the drawn ankle at %+v, not on the goal", drawn)
	}
	if ankle.WorldTransform().Pos.Sub(goal).Len() < 1e-2 {
		t.Fatal("the fixture does not shear: WorldTransform agrees with the drawn ankle")
	}
	for n, p := range a.Tracks["ankle"] {
		if d := vec3(p).Sub(goal).Len(); d > 1e-4 {
			t.Errorf("frame %d: -track ankle %v is %.3g m off the goal it is drawn on", n+1, p, d)
		}
	}
}

func TestSweepIKError(t *testing.T) {
	// The second chain turns the knee after the first chain solved it, so the first chain's ankle leaves its goal.
	text := header + ikTrack("leg", "hip", "knee", "ankle", "targetPos: [0, 0.35, 0.1], pole: [0.6, 0.8, 0.1]") + ikTrack("foot", "knee", "ankle", "toe", "targetPos: [0.1, 0.4, 0.1], pole: [0.6, 0.8, 0.1]")
	_, _, a, ds := sweep(t, text, nil, looping)
	d := only(t, ds, diag.CodeIKError)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[0].clips[0]", "ankle", "targetPos: [0, 0.35")
	if !slices.Equal(d.Frames, [][2]int{{1, 24}}) || a.IK[0].MaxError <= animimport.IKErrorTol || a.IK[1].MaxError > 1e-4 {
		t.Errorf("frames %v, ik %+v", d.Frames, a.IK)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}
}

func TestSweepLoopSeam(t *testing.T) {
	rise := animation("2", false, `{property: "y", keys: [{time: 0, value: 1}, {time: 2, value: 1.1}]}`)
	sway := animation("1", true, `{target: hip, property: rotZ, keys: [{time: 0, value: 0}, {time: 0.5, value: 0.17}, {time: 1, value: 0}]}`)
	text := header + animTrack("rise", "pelican", "rise.animation.yaml") + animTrack("sway", "pelican", "sway.animation.yaml")
	files := map[string]string{"rise.animation.yaml": rise, "sway.animation.yaml": sway}
	_, _, a, ds := sweep(t, text, files, looping)
	d := only(t, ds, diag.CodeLoopSeam)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[0].clips[0].animation", "pelican", "rise.animation.yaml")
	if !slices.Equal(d.Frames, [][2]int{{1, 1}, {24, 24}}) || !strings.Contains(d.Message, "moved 0.1 m") {
		t.Errorf("frames %v, message %q", d.Frames, d.Message)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v (the looping hip sway ends where it starts)", codes(ds))
	}
	if math.Abs(float64(a.Seam.MaxPosDelta)-0.1) > 1e-5 {
		t.Errorf("seam = %+v", a.Seam)
	}

	// A hip that does not come back makes the IK joints miss the seam too; they are blamed on their track.
	text = header + animTrack("rise", "pelican", "rise.animation.yaml") + ikTrack("leg", "hip", "knee", "ankle", "targetPos: [0.05, 0.4, 0.1], pole: [0.6, 0.8, 0.1]")
	_, _, _, ds = sweep(t, text, files, looping)
	var blamed []string
	for _, d := range ds {
		if d.Code == diag.CodeLoopSeam {
			blamed = append(blamed, d.Object+"@"+d.Field)
		}
	}
	if want := []string{"pelican@tracks[0].clips[0].animation", "hip@tracks[1]", "knee@tracks[1]"}; !slices.Equal(blamed, want) {
		t.Errorf("loop-seam on %v, want %v", blamed, want)
	}

	// Without -loop nothing is checked across the seam.
	_, _, a, ds = sweep(t, text, files, animimport.Options{})
	if len(ds) != 0 || a.Seam != nil {
		t.Errorf("non-looping clip: %v, seam %+v", codes(ds), a.Seam)
	}

	// A cutscene camera that ends on another shot than it starts with jumps at the seam too.
	cams := "  - id: shots\n    kind: camera\n    clips:\n      - {start: 0s, duration: 1s, action: shot, pos: [0, 1, 5], lookAt: [0, 1, 0]}\n      - {start: 1s, duration: 1s, action: shot, pos: [0, 1, 6], lookAt: [0, 1, 0]}\n"
	text = header + cams
	_, _, _, ds = sweep(t, text, nil, looping)
	d = only(t, ds, diag.CodeLoopSeam)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[0]", "", "id: shots")
	if !strings.Contains(d.Message, "cutscene camera") || !strings.Contains(d.Message, "moved 1 m") {
		t.Errorf("message %q", d.Message)
	}

	// A camera clip that starts after frame 1 leaves frame 1 to the scene's camera, and the player holds the shot to the end, so the loop cuts from the shot back to the scene's camera.
	text = header + "  - id: late\n    kind: camera\n    clips:\n      - {start: 1s, duration: 500ms, action: shot, pos: [0, 1, 6], lookAt: [0, 1, 0]}\n"
	_, _, _, ds = sweep(t, text, nil, looping)
	d = only(t, ds, diag.CodeLoopSeam)
	checkPlaced(t, d, text, "test.cutscene.yaml", diag.StageSweep, "tracks[0]", "", "id: late")
	if !strings.Contains(d.Message, "the scene's camera") || !strings.Contains(d.Message, `camera track "late"`) || !slices.Equal(d.Frames, [][2]int{{1, 1}, {24, 24}}) || len(ds) != 1 {
		t.Errorf("codes %v, message %q, frames %v", codes(ds), d.Message, d.Frames)
	}
	// blendOut brings the view back to the scene's camera by the end, so that loop is seamless.
	text = strings.Replace(text, "length: 2s\n", "length: 2s\nblendOut: 500ms\n", 1)
	if _, _, _, ds = sweep(t, text, nil, looping); len(ds) != 0 {
		t.Errorf("blendOut back to the scene's camera: codes %v", codes(ds))
	}
	// A shot that covers only the start is held to the end, so both ends are framed by it.
	text = header + "  - id: early\n    kind: camera\n    clips:\n      - {start: 0s, duration: 1s, action: shot, pos: [0, 1, 6], lookAt: [0, 1, 0]}\n"
	if _, _, _, ds = sweep(t, text, nil, looping); len(ds) != 0 {
		t.Errorf("held shot: codes %v", codes(ds))
	}
}

// TestSweepCycleSeam checks that a looping animation that does not end its loop where it starts is reported at each repeat inside its clip.
func TestSweepCycleSeam(t *testing.T) {
	bob := animation("1", true, `{property: "y", keys: [{time: 0, value: 1}, {time: 0.5, value: 1.015}, {time: 1, value: 1.01}]}`)
	text := header + animTrack("bob", "pelican", "bob.animation.yaml")
	files := map[string]string{"bob.animation.yaml": bob}
	_, _, _, ds := sweep(t, text, files, animimport.Options{})
	d := only(t, ds, diag.CodeCycleSeam)
	checkPlaced(t, d, bob, "bob.animation.yaml", diag.StageSweep, "tracks[0].keys", "pelican", "keys:")
	if !slices.Equal(d.Frames, [][2]int{{12, 13}}) || !strings.Contains(d.Message, "jumps by 0.01") || !strings.Contains(d.Fix, "(1)") {
		t.Errorf("frames %v, message %q, fix %q", d.Frames, d.Message, d.Fix)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}

	// A rotation that ends a whole turn from its start closes its seam; half a turn still jumps.
	files["bob.animation.yaml"] = animation("1", true, `{property: rotZ, keys: [{time: 0, value: 0}, {time: 1, value: -6.2832}]}`)
	if _, _, _, ds = sweep(t, text, files, animimport.Options{}); len(ds) != 0 {
		t.Errorf("whole turn: codes = %v", codes(ds))
	}
	files["bob.animation.yaml"] = animation("1", true, `{property: rotZ, keys: [{time: 0, value: 0}, {time: 1, value: 3.1416}]}`)
	_, _, _, ds = sweep(t, text, files, animimport.Options{})
	if d = only(t, ds, diag.CodeCycleSeam); !strings.Contains(d.Message, "jumps by 3.14") || !strings.Contains(d.Fix, "whole number of turns") {
		t.Errorf("half turn: message %q, fix %q", d.Message, d.Fix)
	}

	// An animation the clip never repeats is fine.
	files["bob.animation.yaml"] = animation("3", true, `{property: "y", keys: [{time: 0, value: 1}, {time: 3, value: 1.01}]}`)
	if _, _, _, ds = sweep(t, text, files, animimport.Options{}); len(ds) != 0 {
		t.Errorf("loop longer than the clip: codes = %v", codes(ds))
	}

	// A clip that loops repeats an animation that does not loop itself, which NSGo Game wraps the same way.
	files["bob.animation.yaml"] = animation("1", false, `{property: "y", keys: [{time: 0, value: 1}, {time: 1, value: 1.01}]}`)
	if _, _, _, ds = sweep(t, text, files, animimport.Options{}); slices.Contains(codes(ds), diag.CodeCycleSeam) {
		t.Errorf("clip without loop: codes = %v", codes(ds))
	}
	looped := strings.Replace(text, "animation: bob.animation.yaml}", "animation: bob.animation.yaml, loop: true}", 1)
	_, _, _, ds = sweep(t, looped, files, animimport.Options{})
	if d = only(t, ds, diag.CodeCycleSeam); !slices.Equal(d.Frames, [][2]int{{12, 13}}) {
		t.Errorf("looping clip: frames %v", d.Frames)
	}

	// speed and clipOffset move the repeats to where the animation time wraps: twice as often at speed 2, and a quarter of the length earlier with a 250 ms offset.
	files["bob.animation.yaml"] = bob
	fast := strings.Replace(text, "animation: bob.animation.yaml}", "animation: bob.animation.yaml, speed: 2}", 1)
	_, _, _, ds = sweep(t, fast, files, animimport.Options{})
	if d = only(t, ds, diag.CodeCycleSeam); !slices.Equal(d.Frames, [][2]int{{6, 7}, {12, 13}, {18, 19}}) {
		t.Errorf("speed 2: frames %v", d.Frames)
	}
	offset := strings.Replace(text, "animation: bob.animation.yaml}", "animation: bob.animation.yaml, clipOffset: 250ms}", 1)
	_, _, _, ds = sweep(t, offset, files, animimport.Options{})
	if d = only(t, ds, diag.CodeCycleSeam); !slices.Equal(d.Frames, [][2]int{{9, 10}, {21, 22}}) {
		t.Errorf("clipOffset: frames %v", d.Frames)
	}
}

// TestSweepExtrapolateHeld checks that a track whose extrapolate mode is not constant is reported when a clip plays its animation past the animation's length without looping, since the timeline holds the value from length on.
func TestSweepExtrapolateHeld(t *testing.T) {
	spin := func(length string, loop bool) string {
		return animation(length, loop, `{property: rotZ, extrapolate: cycleOffset, keys: [{time: 0, value: 0}, {time: 0.5, value: -1}]}`)
	}
	text := header + animTrack("spin", "pelican", "spin.animation.yaml")
	files := map[string]string{"spin.animation.yaml": spin("0.5", false)}
	_, _, _, ds := sweep(t, text, files, animimport.Options{})
	d := only(t, ds, diag.CodeExtrapolateHeld)
	checkPlaced(t, d, files["spin.animation.yaml"], "spin.animation.yaml", diag.StageSweep, "tracks[0].extrapolate", "pelican", "extrapolate:")
	if len(d.Frames) == 0 || d.Frames[len(d.Frames)-1][1] != 24 || !strings.Contains(d.Message, "up to 2 s") || !strings.Contains(d.Fix, "at least 2") {
		t.Errorf("frames %v, message %q, fix %q", d.Frames, d.Message, d.Fix)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}

	// A length that covers the clip, a clip slow enough to stay within the length, or a looping animation do not hold.
	files["spin.animation.yaml"] = spin("2", false)
	if _, _, _, ds = sweep(t, text, files, animimport.Options{}); len(ds) != 0 {
		t.Errorf("length covers the clip: codes = %v", codes(ds))
	}
	files["spin.animation.yaml"] = spin("0.5", false)
	slow := strings.Replace(text, "animation: spin.animation.yaml}", "animation: spin.animation.yaml, speed: 0.25}", 1)
	if _, _, _, ds = sweep(t, slow, files, animimport.Options{}); len(ds) != 0 {
		t.Errorf("slow clip: codes = %v", codes(ds))
	}
	files["spin.animation.yaml"] = spin("0.5", true)
	_, _, _, ds = sweep(t, text, files, animimport.Options{})
	for _, d := range ds {
		if d.Code == diag.CodeExtrapolateHeld {
			t.Errorf("looping animation: %v", d.Message)
		}
	}
}

func TestPivotOffAxis(t *testing.T) {
	spin := animation("2", false, `{target: offwheel, property: rotZ, keys: [{time: 0, value: 1.5707964}, {time: 2, value: 7.853982}]}`)
	text := header + animTrack("spin", "bike", "spin.animation.yaml")
	files := map[string]string{"spin.animation.yaml": spin}
	_, _, _, ds := sweep(t, text, files, looping)
	d := only(t, ds, diag.CodePivotOffAxis)
	if d.Stage != diag.StageAnim || filepath.Base(d.File) != "spin.animation.yaml" || d.Field != "tracks[0].property" || d.Object != "offwheel" || d.Line != 5 {
		t.Errorf("diagnostic %+v", d)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}
	// The disc sits 0.1 m along the pivot's local x; the pivot is turned 90° about z, so in its parent's space that is +y.
	if d.Suggest == nil || d.Suggest.Object != "offwheel" || !vec3(d.Suggest.PosDelta).ApproxEqual(math3d.Vec3{Y: 0.1}, 1e-5) {
		t.Fatalf("suggest = %+v", d.Suggest)
	}
	if !strings.Contains(d.Fix, "[0, 0.1, 0]") || !strings.Contains(d.Fix, "[-0.1, 0, 0]") {
		t.Errorf("fix %q", d.Fix)
	}

	// Applying the suggestion centres the geometry on the axis.
	sceneText := readFile(t, sweepScene)
	fixed := strings.Replace(sceneText, "            \"y\": 0.3\n            rotZ: 1.5707964", "            \"y\": 0.4\n            rotZ: 1.5707964", 1)
	fixed = strings.Replace(fixed, "              - id: disc\n                x: 0.1\n", "              - id: disc\n", 1)
	if fixed == sceneText || strings.Contains(fixed, "id: disc\n                x: 0.1") {
		t.Fatal("the fixture edit did not apply")
	}
	files["test.cutscene.yaml"] = text
	dir := project(t, files)
	if err := os.WriteFile(filepath.Join(dir, "sweep.scene.yaml"), []byte(fixed), 0o644); err != nil {
		t.Fatal(err)
	}
	c, ds, err := animimport.Load(filepath.Join(dir, "test.cutscene.yaml"), loadScene(t, filepath.Join(dir, "sweep.scene.yaml")), looping)
	if err != nil || len(ds) != 0 {
		t.Fatalf("Load: %v %v", err, ds)
	}
	if _, ds := animimport.Sweep(c, nil); len(ds) != 0 {
		t.Errorf("after the suggested edit: %v", codes(ds))
	}

	for name, tr := range map[string]string{
		// An offset along the axis does not wobble.
		"along the axis": `{target: offwheel, property: rotX, keys: [{time: 0, value: 0}, {time: 2, value: 6.2831855}]}`,
		// Less than a full turn is not a spin.
		"part of a turn": `{target: offwheel, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: 3}]}`,
		// A pivot with no geometry under it is not checked.
		"empty pivot": `{target: pedal_r_foot, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: 6.2831855}]}`,
	} {
		if _, _, _, ds := sweep(t, text, map[string]string{"spin.animation.yaml": animation("2", false, tr)}, animimport.Options{}); len(ds) != 0 {
			t.Errorf("%s: %v", name, codes(ds))
		}
	}
}

// Pedals that counter-rotate against their crank stay level, so a foot off a pedal's axis is carried round without wobbling, and the crank, which carries each pedal's pivot, stays centred; the same pedal spun on its own still wobbles.
func TestPivotOffAxisLevel(t *testing.T) {
	sceneText := readFile(t, sweepScene)
	shoe := func(side string) string {
		return "                  - id: pedal_" + side + "_shoe\n                    x: 0.12\n                    \"y\": 0.05\n                    scaleX: 0.25\n                    scaleY: 0.08\n                    scaleZ: 0.1\n                    mesh: box\n"
	}
	shod := strings.Replace(sceneText, "                  - id: pedal_r_foot\n", shoe("r")+"                  - id: pedal_r_foot\n", 1)
	shod = strings.Replace(shod, "                    mesh: box\n              - id: pedal_r\n", "                    mesh: box\n"+shoe("l")+"              - id: pedal_r\n", 1)
	if strings.Count(shod, "_shoe") != 2 {
		t.Fatal("the fixture edit did not apply")
	}
	run := func(text string, files map[string]string) []diag.Diagnostic {
		t.Helper()
		files["test.cutscene.yaml"] = text
		dir := project(t, files)
		if err := os.WriteFile(filepath.Join(dir, "sweep.scene.yaml"), []byte(shod), 0o644); err != nil {
			t.Fatal(err)
		}
		c, ds, err := animimport.Load(filepath.Join(dir, "test.cutscene.yaml"), loadScene(t, filepath.Join(dir, "sweep.scene.yaml")), animimport.Options{})
		if err != nil || len(ds) != 0 {
			t.Fatalf("Load: %v %v", err, ds)
		}
		_, ds = animimport.Sweep(c, nil)
		return ds
	}

	level := pedalling + "  - {target: pedal_l, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: 12.566371}]}\n"
	if ds := run(header+pedalTrack, map[string]string{"pedal.animation.yaml": level}); len(ds) != 0 {
		t.Errorf("level pedals: %v", codes(ds))
	}

	alone := animation("2", false, `{target: pedal_r, property: rotZ, keys: [{time: 0, value: 0}, {time: 2, value: 6.2831855}]}`)
	ds := run(header+animTrack("spin", "bike", "spin.animation.yaml"), map[string]string{"spin.animation.yaml": alone})
	d := only(t, ds, diag.CodePivotOffAxis)
	if d.Object != "pedal_r" || d.Suggest == nil || d.Suggest.PosDelta[0] <= 0 {
		t.Errorf("pedal spun alone: %+v", d)
	}
}

// poseGolden is the JSON form of testdata/golden/*.pose.json: the world transform of every object, in document order, at a few times.
type poseGolden struct {
	Scene    string   `json:"scene"`
	Cutscene string   `json:"cutscene"`
	Poses    []poseAt `json:"poses"`
}

type poseAt struct {
	T     float64    `json:"t"`
	Nodes []nodePose `json:"nodes"`
}

type nodePose struct {
	ID    string     `json:"id"`
	Pos   [3]float32 `json:"pos"`
	Rot   [4]float32 `json:"rot"` // x, y, z, w with w >= 0
	Scale [3]float32 `json:"scale"`
}

// goldenTol is the per-component tolerance of the pose goldens. It carries the cross-architecture guarantee: arm64 fuses multiply-adds that amd64 rounds separately, so poses differ in the last float32 bits, far below it.
const goldenTol = 1e-4

func capturePoses(sc *sceneclothedit1.Scene, c *animimport.Clip, scenePath, cutscenePath string) poseGolden {
	g := poseGolden{Scene: filepath.Base(scenePath), Cutscene: filepath.Base(cutscenePath)}
	for _, tt := range []float64{0, 0.25, 0.5, 1} {
		c.Pose(secs(tt))
		p := poseAt{T: tt}
		for _, id := range sc.Order {
			n := sc.Built.Objects[id]
			if n == nil {
				continue
			}
			w := n.WorldTransform()
			q := w.Rot
			if q.W < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			p.Nodes = append(p.Nodes, nodePose{
				ID:    id,
				Pos:   [3]float32{w.Pos.X, w.Pos.Y, w.Pos.Z},
				Rot:   [4]float32{q.X + 0, q.Y + 0, q.Z + 0, q.W + 0}, // +0 turns -0 into 0
				Scale: [3]float32{w.Scale.X, w.Scale.Y, w.Scale.Z},
			})
		}
		g.Poses = append(g.Poses, p)
	}
	return g
}

// comparePoses returns every difference between got and want larger than tol. A rotation matches its negation, the same rotation.
func comparePoses(got, want poseGolden, tol float64) []string {
	var bad []string
	if got.Scene != want.Scene || got.Cutscene != want.Cutscene || len(got.Poses) != len(want.Poses) {
		return []string{fmt.Sprintf("header %s %s %d poses, want %s %s %d", got.Scene, got.Cutscene, len(got.Poses), want.Scene, want.Cutscene, len(want.Poses))}
	}
	near := func(a, b []float32) bool {
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > tol {
				return false
			}
		}
		return true
	}
	for i, gp := range got.Poses {
		wp := want.Poses[i]
		if gp.T != wp.T || len(gp.Nodes) != len(wp.Nodes) {
			bad = append(bad, fmt.Sprintf("pose %d: t=%v with %d nodes, want t=%v with %d", i, gp.T, len(gp.Nodes), wp.T, len(wp.Nodes)))
			continue
		}
		for j, g := range gp.Nodes {
			w := wp.Nodes[j]
			neg := [4]float32{-w.Rot[0], -w.Rot[1], -w.Rot[2], -w.Rot[3]}
			if g.ID != w.ID || !near(g.Pos[:], w.Pos[:]) || !near(g.Scale[:], w.Scale[:]) || !near(g.Rot[:], w.Rot[:]) && !near(g.Rot[:], neg[:]) {
				bad = append(bad, fmt.Sprintf("t=%v %s: got %+v, want %+v", gp.T, g.ID, g, w))
			}
		}
	}
	return bad
}

// encodeGolden writes g as JSON with one node per line, so a golden diff shows which nodes moved.
func encodeGolden(t *testing.T, g poseGolden) []byte {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "{\n  \"scene\": %s,\n  \"cutscene\": %s,\n  \"poses\": [\n", enc(g.Scene), enc(g.Cutscene))
	for i, p := range g.Poses {
		fmt.Fprintf(&b, "    {\"t\": %s, \"nodes\": [\n", enc(p.T))
		for j, n := range p.Nodes {
			b.WriteString("      " + enc(n))
			if j < len(p.Nodes)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString("    ]}")
		if i < len(g.Poses)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  ]\n}\n")
	return []byte(b.String())
}

func TestPoseGoldens(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, ds, err := animimport.Load(sweepCutscene, sc, animimport.Options{})
	if err != nil || c == nil {
		t.Fatalf("Load: %v %v", err, ds)
	}
	got := capturePoses(sc, c, sweepScene, sweepCutscene)
	path := filepath.Join("testdata", "golden", "sweep.pose.json")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, encodeGolden(t, got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var want poseGolden
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/anim -run TestPoseGoldens -update)", err)
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	if bad := comparePoses(got, want, goldenTol); len(bad) > 0 {
		t.Errorf("%d differences from %s beyond %g (rerun with -update if the change is intended):\n%s", len(bad), path, goldenTol, strings.Join(bad, "\n"))
	}
}

func TestComparePoses(t *testing.T) {
	sc := loadScene(t, sweepScene)
	c, _, err := animimport.Load(sweepCutscene, sc, animimport.Options{})
	if err != nil {
		t.Fatal(err)
	}
	base := capturePoses(sc, c, sweepScene, sweepCutscene)
	clone := func() poseGolden {
		var g poseGolden
		b, _ := json.Marshal(base)
		_ = json.Unmarshal(b, &g)
		return g
	}
	if bad := comparePoses(clone(), base, goldenTol); len(bad) != 0 {
		t.Fatalf("a pose differs from itself: %v", bad)
	}
	small := clone()
	small.Poses[2].Nodes[3].Pos[1] += 5e-5
	if bad := comparePoses(small, base, goldenTol); len(bad) != 0 {
		t.Errorf("5e-5 is within the tolerance: %v", bad)
	}
	big := clone()
	big.Poses[2].Nodes[3].Pos[1] += 2e-4
	if bad := comparePoses(big, base, goldenTol); len(bad) != 1 {
		t.Errorf("2e-4 must fail once: %v", bad)
	}
	neg := clone()
	q := &neg.Poses[1].Nodes[1].Rot
	*q = [4]float32{-q[0], -q[1], -q[2], -q[3]}
	if bad := comparePoses(neg, base, goldenTol); len(bad) != 0 {
		t.Errorf("q and -q are the same rotation: %v", bad)
	}
}

// secs converts seconds to a time.Duration, rounded to the nanosecond.
func secs(s float64) time.Duration { return time.Duration(math.Round(s * float64(time.Second))) }
