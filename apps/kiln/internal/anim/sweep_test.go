package anim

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

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var update = flag.Bool("update", false, "rewrite the pose goldens in testdata/golden")

const (
	sweepScene = "testdata/sweep.scene.yaml"
	sweepAnim  = "testdata/sweep.anim.yaml"
	// clip is the header of the inline specs: 24 frames at 12 fps, 2 s, looping.
	clip = "version: 1\nfps: 12\nframes: 24\nloop: true\n"
	// pedalling turns the right pedal around the crank once a second, keeping it level.
	pedalling = "spin:\n  - {node: crank, axis: [0, 0, 1], degPerSec: -360}\n  - {node: pedal_r, axis: [0, 0, 1], degPerSec: 360}\n"
)

// loadSpec loads scenePath and compiles spec against it, failing on any error.
func loadSpec(t *testing.T, scenePath, spec string) (*scene.Scene, *Rig) {
	t.Helper()
	s, err := Parse([]byte(spec), "test.anim.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v %v", err, ds)
	}
	r, ds := Compile(s, sc)
	if diag.HasErrors(ds) {
		t.Fatalf("Compile: %v", ds)
	}
	return sc, r
}

// sweep compiles spec against the sweep scene and sweeps it.
func sweep(t *testing.T, spec string, track ...string) (*scene.Scene, *Rig, *Analysis, []diag.Diagnostic) {
	t.Helper()
	sc, r := loadSpec(t, sweepScene, spec)
	a, ds := Sweep(r, sc, track)
	return sc, r, a, ds
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

// only returns the single diagnostic with code, failing when there is not exactly one.
func only(t *testing.T, ds []diag.Diagnostic, code string) diag.Diagnostic {
	t.Helper()
	var found []diag.Diagnostic
	for _, d := range ds {
		if d.Code == code {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d %s diagnostics in %v", len(found), code, codes(ds))
	}
	return found[0]
}

// checkPlaced checks a sweep warning's common fields and that it sits on the line of the spec holding marker.
func checkPlaced(t *testing.T, d diag.Diagnostic, spec, stage, field, object, marker string) {
	t.Helper()
	if d.Severity != diag.Warning || d.Stage != stage || d.File != "test.anim.yaml" || d.Field != field || d.Object != object || d.Message == "" || d.Fix == "" {
		t.Errorf("%s: %+v", d.Code, d)
	}
	if line := lineOf(t, spec, marker); d.Line != line || d.Column == 0 {
		t.Errorf("%s at %d:%d, want line %d", d.Code, d.Line, d.Column, line)
	}
}

func TestSweepClean(t *testing.T) {
	sc, r, a, ds := sweep(t, readFile(t, sweepAnim), "pedal_r_foot", "ankle", "pedal_r_foot", "bike")
	if len(ds) != 0 {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("the clean clip has %d diagnostics", len(ds))
	}
	if a.FPS != 12 || a.Frames != 24 || !a.Loop || len(a.IK) != 1 {
		t.Fatalf("analysis = %+v", a)
	}
	ik := a.IK[0]
	if ik.Name != "leg" || len(ik.ClampedFrames)+len(ik.NearLimitFrames)+len(ik.FlipFrames)+len(ik.ErrorFrames) != 0 || ik.MaxError > 1e-5 {
		t.Errorf("ik = %+v", ik)
	}
	if ik.ClampedFrames == nil || ik.FlipFrames == nil {
		t.Error("empty frame lists must be [] in JSON, not null")
	}
	if ik.Dist.Min >= ik.Dist.Max || ik.Dist.Max >= ik.Reach {
		t.Errorf("dist %+v reach %v", ik.Dist, ik.Reach)
	}
	if a.Seam == nil || *a.Seam != (SeamStats{}) {
		t.Errorf("seam = %+v, want exactly zero", a.Seam)
	}

	// Sweep leaves the scene at rest.
	for _, id := range r.Animated() {
		rest, _ := r.Rest(id)
		if l := sc.Built.Objects[id].Local; l != rest {
			t.Errorf("%s left at %+v, rest %+v", id, l, rest)
		}
	}

	// One world position per frame, in frame order, for each distinct id.
	if len(a.Tracks) != 3 {
		t.Fatalf("tracks for %d ids", len(a.Tracks))
	}
	for id, ps := range a.Tracks {
		if len(ps) != a.Frames {
			t.Fatalf("%s: %d positions for %d frames", id, len(ps), a.Frames)
		}
	}
	for n := 1; n <= a.Frames; n++ {
		r.Pose(r.spec.Time(n))
		p := sc.Built.Objects["pedal_r_foot"].WorldTransform().Pos
		if got := a.Tracks["pedal_r_foot"][n-1]; got != [3]float32{p.X, p.Y, p.Z} {
			t.Errorf("frame %d: track %v, posed %v", n, got, p)
		}
		// The IK keeps the ankle on the pedal.
		if d := math3d.Vec3(vec3(a.Tracks["ankle"][n-1])).Sub(vec3(a.Tracks["pedal_r_foot"][n-1])).Len(); d > 1e-4 {
			t.Errorf("frame %d: ankle %.3g m off the pedal", n, d)
		}
	}
	if b := a.Tracks["bike"]; b[0] != b[len(b)-1] {
		t.Errorf("the static bike moved: %v", b)
	}

	if b, err := json.Marshal(a); err != nil || bytes.Contains(b, []byte("tracks")) || !bytes.Contains(b, []byte(`"clampedFrames":[]`)) {
		t.Errorf("JSON %s, %v", b, err)
	}
}

func vec3(p [3]float32) math3d.Vec3 { return math3d.Vec3{X: p[0], Y: p[1], Z: p[2]} }

func TestSweepNil(t *testing.T) {
	if a, ds := Sweep(nil, nil, []string{"x"}); a != nil || ds != nil {
		t.Errorf("Sweep(nil) = %v, %v", a, ds)
	}
}

func TestSweepUnknownTrack(t *testing.T) {
	_, _, a, ds := sweep(t, readFile(t, sweepAnim), "ankel", "ankle")
	d := only(t, ds, diag.CodeAnimNodeMissing)
	if d.Severity != diag.Error || d.Stage != diag.StageSweep || d.Object != "ankel" || !strings.Contains(d.Fix, `"ankle"`) {
		t.Errorf("diagnostic = %+v", d)
	}
	if len(a.Tracks) != 1 || len(a.Tracks["ankle"]) != 24 {
		t.Errorf("tracks = %v", a.Tracks)
	}
}

// reachFrames computes, independently of the solver, the frames where the hip-to-foot distance of the sweep scene's leg is beyond its reach and within 2% of it.
func reachFrames(t *testing.T, sc *scene.Scene, r *Rig) (clamped, near []int) {
	t.Helper()
	reach := 2 * math.Hypot(0.1, 0.38)
	for n := 1; n <= r.spec.Frames; n++ {
		r.Pose(r.spec.Time(n))
		d := pos(sc.Built.Objects["pedal_r_foot"]).sub(pos(sc.Built.Objects["hip"])).len()
		switch {
		case d > reach:
			clamped = append(clamped, n)
		case reach-d < NearLimitFrac*reach:
			near = append(near, n)
		}
	}
	return clamped, near
}

func TestSweepIKReach(t *testing.T) {
	// Raising the pelican 7 cm puts the pedal out of reach just before the bottom of each turn (frames 3-4 and 15-16) and near the limit just after it (frames 5 and 17).
	spec := clip + pedalling + "keys:\n  - {node: pelican, prop: pos.y, keys: [{time: 0, value: 0.07}]}\nik:\n  - {name: leg, upper: hip, lower: knee, end: ankle, target: pedal_r_foot, pole: [0.6, 0.8, 0.1]}\n"
	sc, r, a, ds := sweep(t, spec)
	if got := codes(ds); !slices.Equal(got, []string{diag.CodeIKNearLimit, diag.CodeIKUnreachable}) {
		t.Fatalf("codes = %v", got)
	}
	clamped, near := reachFrames(t, sc, r)
	un := only(t, ds, diag.CodeIKUnreachable)
	checkPlaced(t, un, spec, diag.StageSweep, "ik[0].target", "ankle", "name: leg")
	if want := [][2]int{{3, 4}, {15, 16}}; !slices.Equal(un.Frames, want) || !slices.Equal(un.Frames, diag.Ranges(clamped)) {
		t.Errorf("unreachable frames %v, want %v (independent %v)", un.Frames, want, diag.Ranges(clamped))
	}
	nl := only(t, ds, diag.CodeIKNearLimit)
	checkPlaced(t, nl, spec, diag.StageSweep, "ik[0].target", "ankle", "name: leg")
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
	// A fixed target 0.99 × reach below the hip: never clamped, always near the limit.
	reach := 2 * math.Hypot(0.1, 0.38)
	spec := fmt.Sprintf("%sik:\n  - {name: reach, upper: hip, lower: knee, end: ankle, target: [-0.05, %.6f, 0.1], pole: [0.6, 0.8, 0.1]}\n", clip, 1-0.99*reach)
	_, _, a, ds := sweep(t, spec)
	d := only(t, ds, diag.CodeIKNearLimit)
	if len(ds) != 1 || !slices.Equal(d.Frames, [][2]int{{1, 24}}) {
		t.Errorf("diagnostics %v, frames %v", codes(ds), d.Frames)
	}
	if len(a.IK[0].ClampedFrames) != 0 {
		t.Errorf("clamped %v", a.IK[0].ClampedFrames)
	}
}

func TestSweepIKFlip(t *testing.T) {
	// The pole sits at the crank axle, inside the circle the foot draws, so the hip-to-foot line sweeps across it twice a turn.
	spec := clip + pedalling + "ik:\n  - {name: leg, upper: hip, lower: knee, end: ankle, target: pedal_r_foot, pole: [0, 0.4, 0.1]}\n"
	sc, r, a, ds := sweep(t, spec)
	d := only(t, ds, diag.CodeIKFlip)
	checkPlaced(t, d, spec, diag.StageSweep, "ik[0].pole", "ankle", "name: leg")
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}

	// Independently: the whole leg lies in the plane z=0.1, so the knee's side is the sign of the 2D cross product of hip→foot and hip→knee.
	var flips []int
	prev := 0
	for n := 1; n <= 24; n++ {
		r.Pose(r.spec.Time(n))
		h, k, f := pos(sc.Built.Objects["hip"]), pos(sc.Built.Objects["knee"]), pos(sc.Built.Objects["pedal_r_foot"])
		hf, hk := f.sub(h), k.sub(h)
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

	// The clean clip's pole keeps the knee on one side.
	_, _, clean, _ := sweep(t, readFile(t, sweepAnim))
	if len(clean.IK[0].FlipFrames) != 0 {
		t.Errorf("clean flips %v", clean.IK[0].FlipFrames)
	}
}

func TestSweepIKFlipAcrossSeam(t *testing.T) {
	c, k := chainSweep{}, testChain(t)
	for n, b := range []float32{0.5, 0.4, 0.0001, 0.3, -0.2, -0.1} {
		c.frame(n+1, IKResult{Reach: 1, Dist: 0.5, Bend: b}, k)
	}
	c.wrap()
	// Frame 3 is straight and has no side; frame 5 flips; frame 1 flips back across the seam.
	if !slices.Equal(c.flips, []int{1, 5}) {
		t.Errorf("flips = %v", c.flips)
	}
}

// testChain returns the sweep scene's leg as a chain, for feeding chainSweep by hand.
func testChain(t *testing.T) ikChain {
	t.Helper()
	sc, _, err := scene.Load(sweepScene, scene.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	o := sc.Built.Objects
	return ikChain{spec: &TwoBone{Name: "t"}, upper: o["hip"], lower: o["knee"], end: o["ankle"], target: o["toe"]}
}

func TestSweepIKError(t *testing.T) {
	// The second chain turns the knee after the first chain solved it, so the first chain's ankle leaves its target.
	spec := clip + "ik:\n  - {name: leg, upper: hip, lower: knee, end: ankle, target: [0, 0.35, 0.1], pole: [0.6, 0.8, 0.1]}\n  - {name: foot, upper: knee, lower: ankle, end: toe, target: [0.1, 0.4, 0.1], pole: [0.6, 0.8, 0.1]}\n"
	_, _, a, ds := sweep(t, spec)
	d := only(t, ds, diag.CodeIKError)
	checkPlaced(t, d, spec, diag.StageSweep, "ik[0]", "ankle", "name: leg")
	if !slices.Equal(d.Frames, [][2]int{{1, 24}}) || a.IK[0].MaxError <= IKErrorTol || a.IK[1].MaxError > 1e-5 {
		t.Errorf("frames %v, ik %+v", d.Frames, a.IK)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}
}

func TestSweepLoopSeam(t *testing.T) {
	spec := clip + "keys:\n  - {node: pelican, prop: pos.y, keys: [{time: 0, value: 0}, {time: 2, value: 0.1}]}\n  - {node: hip, prop: rot.z, cycle: 1, keys: [{time: 0, value: 0}, {time: 0.5, value: 10}, {time: 1, value: 0}]}\n"
	_, _, a, ds := sweep(t, spec)
	d := only(t, ds, diag.CodeLoopSeam)
	checkPlaced(t, d, spec, diag.StageSweep, "keys[0]", "pelican", "node: pelican")
	if !slices.Equal(d.Frames, [][2]int{{1, 1}, {24, 24}}) || !strings.Contains(d.Message, "moved 0.1 m") {
		t.Errorf("frames %v, message %q", d.Frames, d.Message)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v (the cycled hip key loops cleanly)", codes(ds))
	}
	if math.Abs(float64(a.Seam.MaxPosDelta)-0.1) > 1e-5 {
		t.Errorf("seam = %+v", a.Seam)
	}

	// A hip that does not come back makes the IK joints miss the seam too; they are blamed on their chain.
	spec = clip + "keys:\n  - {node: pelican, prop: pos.y, keys: [{time: 0, value: 0}, {time: 2, value: 0.1}]}\nik:\n  - {name: leg, upper: hip, lower: knee, end: ankle, target: [0.05, 0.4, 0.1], pole: [0.6, 0.8, 0.1]}\n"
	_, _, _, ds = sweep(t, spec)
	var blamed []string
	for _, d := range ds {
		if d.Code == diag.CodeLoopSeam {
			blamed = append(blamed, d.Object+"@"+d.Field)
		}
	}
	if want := []string{"pelican@keys[0]", "hip@ik[0]", "knee@ik[0]"}; !slices.Equal(blamed, want) {
		t.Errorf("loop-seam on %v, want %v", blamed, want)
	}

	// Without loop: nothing is checked across the seam.
	_, _, a, ds = sweep(t, strings.Replace(spec, "loop: true", "loop: false", 1))
	if len(ds) != 0 || a.Seam != nil {
		t.Errorf("non-looping clip: %v, seam %+v", codes(ds), a.Seam)
	}
}

// TestSweepCycleSeam checks that a cycled curve that does not end its cycle where it starts is reported at each wrap inside the clip: loop-seam cannot see it, since t mod cycle reads the same point at t=0 and t=frames/fps.
func TestSweepCycleSeam(t *testing.T) {
	spec := clip + "keys:\n  - node: pelican\n    prop: pos.y\n    cycle: 1\n    keys: [{time: 0, value: 0}, {time: 0.5, value: 0.015}, {time: 1, value: 0.01}]\n"
	_, _, _, ds := sweep(t, spec)
	d := only(t, ds, diag.CodeCycleSeam)
	checkPlaced(t, d, spec, diag.StageSweep, "keys[0].cycle", "pelican", "cycle: 1")
	if !slices.Equal(d.Frames, [][2]int{{12, 13}}) || !strings.Contains(d.Message, "jumps by 0.01") || !strings.Contains(d.Fix, "(0)") {
		t.Errorf("frames %v, message %q, fix %q", d.Frames, d.Message, d.Fix)
	}
	if len(ds) != 1 {
		t.Errorf("codes = %v", codes(ds))
	}

	// Without loop the wrap inside the clip still pops; a cycle the clip never wraps is fine.
	noLoop := "version: 1\nfps: 12\nframes: 24\n"
	_, _, _, ds = sweep(t, noLoop+spec[len(clip):])
	only(t, ds, diag.CodeCycleSeam)
	_, _, _, ds = sweep(t, noLoop+"keys:\n  - {node: pelican, prop: pos.y, cycle: 3, keys: [{time: 0, value: 0}, {time: 3, value: 0.01}]}\n")
	if len(ds) != 0 {
		t.Errorf("cycle longer than the clip: codes = %v", codes(ds))
	}
}

func TestSweepSpinFractionalLoop(t *testing.T) {
	tests := []struct {
		name, spin string
		fix        string // "" when the spin loops cleanly
		seamDeg    float32
	}{
		{"two turns", "{node: crank, axis: [0, 0, 1], degPerSec: -360}", "", 0},
		{"fraction of a turn", "{node: crank, axis: [0, 0, 1], degPerSec: -300}", "set degPerSec to -360,", 120},
		{"half turn, no symmetry", "{node: wheel, axis: [0, 0, 1], degPerSec: -90}", "set degPerSec to -180,", 180},
		{"half turn, symmetry 2", "{node: wheel, axis: [0, 0, 1], degPerSec: -90, symmetry: 2}", "", 0},
		{"quarter turn, symmetry 2", "{node: wheel, axis: [0, 0, 1], degPerSec: -45, symmetry: 2}", "set degPerSec to -90,", 90},
		{"phase does not matter", "{node: wheel, axis: [0, 0, 1], degPerSec: 540, phaseDeg: 33}", "", 0},
		{"too slow for one step", "{node: wheel, axis: [0, 0, 1], degPerSec: 10, symmetry: 6}", "set degPerSec to 30,", 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := clip + "spin:\n  - " + tc.spin + "\n"
			_, _, a, ds := sweep(t, spec)
			if tc.fix == "" {
				if len(ds) != 0 {
					t.Errorf("codes = %v", codes(ds))
				}
			} else {
				d := only(t, ds, diag.CodeSpinFractionalLoop)
				obj := strings.TrimSuffix(strings.Fields(tc.spin)[1], ",")
				checkPlaced(t, d, spec, diag.StageSweep, "spin[0].degPerSec", obj, "degPerSec")
				if !strings.Contains(d.Fix, tc.fix) || !slices.Equal(d.Frames, [][2]int{{1, 1}, {24, 24}}) {
					t.Errorf("fix %q frames %v", d.Fix, d.Frames)
				}
				if len(ds) != 1 {
					t.Errorf("codes = %v; a spin's seam must not also be reported as loop-seam", codes(ds))
				}
			}
			if math.Abs(float64(a.Seam.MaxRotDeg-tc.seamDeg)) > 1e-3 {
				t.Errorf("seam rotation %v°, want %v°", a.Seam.MaxRotDeg, tc.seamDeg)
			}
		})
	}
}

func TestPivotOffAxis(t *testing.T) {
	spec := clip + "spin:\n  - {node: offwheel, axis: [0, 0, 1], degPerSec: 360}\n"
	_, _, _, ds := sweep(t, spec)
	d := only(t, ds, diag.CodePivotOffAxis)
	checkPlaced(t, d, spec, diag.StageAnim, "spin[0].node", "offwheel", "offwheel")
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
	text := readFile(t, sweepScene)
	fixed := strings.Replace(text, "            \"y\": 0.3\n            rotZ: 1.5707964", "            \"y\": 0.4\n            rotZ: 1.5707964", 1)
	fixed = strings.Replace(fixed, "              - id: disc\n                x: 0.1\n", "              - id: disc\n", 1)
	if fixed == text || strings.Count(fixed, "id: disc\n                x: 0.1") != 0 {
		t.Fatal("the fixture edit did not apply")
	}
	path := filepath.Join(t.TempDir(), "fixed.scene.yaml")
	if err := os.WriteFile(path, []byte(fixed), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, r := loadSpec(t, path, spec)
	if _, ds := Sweep(r, sc, nil); len(ds) != 0 {
		t.Errorf("after the suggested edit: %v", codes(ds))
	}

	// An offset along the axis does not wobble.
	if _, _, _, ds := sweep(t, clip+"spin:\n  - {node: offwheel, axis: [1, 0, 0], degPerSec: 360}\n"); len(ds) != 0 {
		t.Errorf("offset along the axis: %v", codes(ds))
	}
	// A pivot with no geometry under it is not checked.
	if _, _, _, ds := sweep(t, clip+"spin:\n  - {node: pedal_r_foot, axis: [0, 0, 1], degPerSec: 360}\n"); len(ds) != 0 {
		t.Errorf("empty pivot: %v", codes(ds))
	}
}

// poseGolden is the JSON form of testdata/golden/*.pose.json: the world transform of every object, in document order, at a few times.
type poseGolden struct {
	Scene string   `json:"scene"`
	Anim  string   `json:"anim"`
	Poses []poseAt `json:"poses"`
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

func capturePoses(sc *scene.Scene, r *Rig, scenePath, animPath string) poseGolden {
	g := poseGolden{Scene: filepath.Base(scenePath), Anim: filepath.Base(animPath)}
	for _, tt := range []float64{0, 0.25, 0.5, 1} {
		r.Pose(tt)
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
	if got.Scene != want.Scene || got.Anim != want.Anim || len(got.Poses) != len(want.Poses) {
		return []string{fmt.Sprintf("header %s %s %d poses, want %s %s %d", got.Scene, got.Anim, len(got.Poses), want.Scene, want.Anim, len(want.Poses))}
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
	fmt.Fprintf(&b, "{\n  \"scene\": %s,\n  \"anim\": %s,\n  \"poses\": [\n", enc(g.Scene), enc(g.Anim))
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
	for _, tc := range []struct{ name, scene, anim string }{
		{"sweep", sweepScene, sweepAnim},
		{"leg", rigScene, "testdata/leg.anim.yaml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sc, r := loadSpec(t, tc.scene, readFile(t, tc.anim))
			got := capturePoses(sc, r, tc.scene, tc.anim)
			path := filepath.Join("testdata", "golden", tc.name+".pose.json")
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
		})
	}
}

func TestComparePoses(t *testing.T) {
	sc, r := loadSpec(t, sweepScene, readFile(t, sweepAnim))
	base := capturePoses(sc, r, sweepScene, sweepAnim)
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
