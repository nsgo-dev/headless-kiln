package templatewrap

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func logReport(t *testing.T, r *Result) {
	t.Helper()
	r2 := r.Report
	r2.Joints = nil
	data, _ := json.Marshal(r2)
	t.Logf("%s", data)
}

// percentile is the q-th quantile of the distances between matching points.
func percentile(a, b []v3, q float64) float64 {
	d := make([]float64, len(a))
	for i := range a {
		d[i] = dist(a[i], b[i])
	}
	slices.Sort(d)
	return d[min(len(d)-1, int(q*float64(len(d))))]
}

// meanMax is the mean and largest distance between matching points.
func meanMax(a, b []v3) (float64, float64) {
	s, m := 0.0, 0.0
	for i := range a {
		d := dist(a[i], b[i])
		s += d
		m = max(m, d)
	}
	return s / float64(len(a)), m
}

// TestWrapRecoversScaledPosedNoisyCopy wraps the template onto a copy of itself scaled by 1.2, moved, with an arm and a leg turned and noise on its surface: the wrap lands each vertex near where the clean copy has it, turns no triangle over, and its rest pose draws what it reports.
func TestWrapRecoversScaledPosedNoisyCopy(t *testing.T) {
	tpl := newBody(t, bodyOptions{morph: 0.02})
	tgt := newBody(t, bodyOptions{noise: 0.002})
	clean := newBody(t, bodyOptions{})
	for _, b := range []*body{tgt, clean} {
		b.root.SetScale(math3d.Vec3{X: 1.2, Y: 1.2, Z: 1.2})
		b.root.SetPosition(math3d.Vec3{X: 0.3, Y: 0, Z: -0.2})
		b.turn("LeftUpperArm", math3d.Vec3{Z: 1}, 8)
		b.turn("RightUpperLeg", math3d.Vec3{X: 1}, -6)
	}
	beforeMorph := tpl.d.MorphTargets(0)[0].Positions
	res, err := Wrap(tpl.b, tgt.b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	logReport(t, res)
	got := tpl.worldPositions()
	want := clean.worldPositions()
	mean, _ := meanMax(got, want)
	p95 := percentile(got, want, 0.95)
	t.Logf("vertex error mean %.4f p95 %.4f", mean, p95)
	if mean > 0.01 || p95 > 0.03 {
		t.Errorf("vertex error mean %.4f p95 %.4f m against the clean copy", mean, p95)
	}
	if res.Flipped != 0 || res.Degenerate != 0 {
		t.Errorf("%d flipped and %d degenerate triangles", res.Flipped, res.Degenerate)
	}
	if res.Distance.Mean > 0.002 || res.Distance.TargetToWrap > 0.002 || res.Distance.Max > 0.012 {
		t.Errorf("surface distance %+v", res.Distance)
	}
	if res.Alignment.Method != AlignPCA || math.Abs(res.Alignment.Scale-1.2) > 0.05 {
		t.Errorf("alignment %+v", res.Alignment)
	}
	// The morph target scales with the body.
	after := tpl.d.MorphTargets(0)[0].Positions
	var la, lb float64
	for i := range after {
		la += float64(after[i].Len())
		lb += float64(beforeMorph[i].Len())
	}
	if r := la / lb; math.Abs(r-1.2) > 0.12 {
		t.Errorf("morph deltas scaled by %.3f, want about 1.2", r)
	}
}

// TestWrapDifferentBody wraps the template onto a body with longer legs and arms, wider shoulders and a taller torso: the surface ends close to the target and the joints land where the target's own skeleton has them.
func TestWrapDifferentBody(t *testing.T) {
	std := basebody.StandardLandmarks
	lm := map[string]basebody.V3{}
	stretch := func(name string, sx, sy float64) {
		p := std[name]
		lm[name] = basebody.V3{p[0] * sx, p[1] * sy, p[2]}
	}
	for _, n := range basebody.LandmarkNames {
		stretch(n, 1.12, 1.1)
	}
	for _, n := range []string{"knee.L", "knee.R", "ankle.L", "ankle.R", "toe.L", "toe.R"} {
		p := std[n]
		lm[n] = basebody.V3{p[0] * 1.12, p[1] * 1.04, p[2]}
	}
	tpl := newBody(t, bodyOptions{})
	tgt := newBody(t, bodyOptions{landmarks: lm})
	startJ, wantJ := tpl.jointWorld(), tgt.jointWorld()
	res, err := Wrap(tpl.b, tgt.b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	logReport(t, res)
	if res.Distance.CoveredMean > 0.004 || res.Distance.TargetToWrap > 0.006 {
		t.Errorf("surface distance: %+v", res.Distance)
	}
	if res.Flipped != 0 {
		t.Errorf("%d flipped triangles", res.Flipped)
	}
	gotJ := tpl.jointWorld()
	var before, after float64
	n := 0
	for _, name := range []string{"Hips", "Chest", "Neck", "Head", "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightLowerArm", "LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightLowerLeg"} {
		b, a := dist(startJ[name], wantJ[name]), dist(gotJ[name], wantJ[name])
		t.Logf("%s: %.4f -> %.4f", name, b, a)
		before += b
		after += a
		n++
		if a > 0.03 {
			t.Errorf("%s ends %.3f m from the target's joint (started %.3f)", name, a, b)
		}
	}
	if after > 0.3*before {
		t.Errorf("joints moved from %.3f to %.3f m mean error", before/float64(n), after/float64(n))
	}
}

func vtxOf(tpl *body, near basebody.V3) int {
	best, bd := 0, math.Inf(1)
	for i, p := range tpl.d.Parts[0].Mesh.Positions {
		if d := dist(v64(p), near); d < bd {
			best, bd = i, d
		}
	}
	return best
}

// TestWrapHonoursLandmarks wraps the template onto a copy turned to face away and shrunk: landmark pairs align it the right way round, and each pair ends where it was asked to.
func TestWrapHonoursLandmarks(t *testing.T) {
	lm := map[string]basebody.V3{}
	for _, n := range basebody.LandmarkNames {
		p := basebody.StandardLandmarks[n]
		lm[n] = basebody.V3{p[0] * 1.1, p[1] * 1.05, p[2]}
	}
	tpl := newBody(t, bodyOptions{})
	tgt := newBody(t, bodyOptions{landmarks: lm})
	tgt.root.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi))
	tgt.root.SetScale(math3d.Vec3{X: 0.9, Y: 0.9, Z: 0.9})
	tgtPos := tgt.worldPositions()
	var lms Landmarks
	lms.Version = 1
	for _, at := range []basebody.V3{{0, 1.55, 0}, {0.315, 0.6, 0.012}, {-0.315, 0.6, 0.012}, {0.092, 0.005, 0.135}, {0, 1.0, 0.12}} {
		v := vtxOf(tpl, at)
		vv := v
		p := tgtPos[v]
		lms.Landmarks = append(lms.Landmarks, Landmark{Template: Anchor{Vertex: &vv}, Target: Anchor{Point: &p}})
	}
	if err := lms.Validate(); err != nil {
		t.Fatal(err)
	}
	res, err := Wrap(tpl.b, tgt.b, Options{Landmarks: &lms})
	if err != nil {
		t.Fatal(err)
	}
	logReport(t, res)
	if res.Alignment.Method != AlignLandmarks || math.Abs(res.Alignment.RotationDeg-180) > 2 {
		t.Errorf("alignment %+v", res.Alignment)
	}
	if res.Landmarks.Count != 5 || res.Landmarks.MaxError > 0.003 {
		t.Errorf("landmarks %+v", res.Landmarks)
	}
	got := tpl.worldPositions()
	if mean, p95 := meanMax(got, tgtPos); mean > 0.01 || percentile(got, tgtPos, 0.95) > 0.03 {
		t.Errorf("vertex error mean %.4f max %.4f", mean, p95)
	}
	if res.Flipped != 0 {
		t.Errorf("%d flipped triangles", res.Flipped)
	}
}

// TestWrapHoleDoesNotPullIn wraps the template onto a copy of itself with a hand-sized hole in the belly: the vertices over the hole stay on the surface the hole cut away instead of sinking toward its rim.
func TestWrapHoleDoesNotPullIn(t *testing.T) {
	inHole := func(c basebody.V3) bool { return c[2] > 0.02 && c[1] > 0.9 && c[1] < 1.1 && math.Abs(c[0]) < 0.08 }
	tpl := newBody(t, bodyOptions{})
	tgt := newBody(t, bodyOptions{hole: inHole})
	clean := newBody(t, bodyOptions{})
	for _, b := range []*body{tgt, clean} {
		b.root.SetScale(math3d.Vec3{X: 1.1, Y: 1.1, Z: 1.1})
		b.root.SetPosition(math3d.Vec3{X: -0.1, Z: 0.2})
	}
	rest := tpl.worldPositions()
	want := clean.worldPositions()
	res, err := Wrap(tpl.b, tgt.b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	logReport(t, res)
	got := tpl.worldPositions()
	worst, n := 0.0, 0
	for i, p := range rest {
		if inHole(p) {
			n++
			worst = max(worst, dist(got[i], want[i]))
		}
	}
	if n == 0 {
		t.Fatal("no vertex over the hole")
	}
	if worst > 0.01 {
		t.Errorf("a vertex over the hole ended %.4f m from the surface the hole cut away", worst)
	}
	if res.Distance.Covered > 0.999 {
		t.Errorf("covered %.4f: the hole's border was not rejected", res.Distance.Covered)
	}
}

// TestWrapSkinStillPoses wraps the template onto a longer body, then bends the left elbow: the rest pose draws the wrapped mesh unchanged, the hand swings with the forearm and the torso stays.
func TestWrapSkinStillPoses(t *testing.T) {
	lm := map[string]basebody.V3{}
	for _, n := range basebody.LandmarkNames {
		p := basebody.StandardLandmarks[n]
		lm[n] = basebody.V3{p[0] * 1.15, p[1] * 1.08, p[2]}
	}
	tpl := newBody(t, bodyOptions{})
	tgt := newBody(t, bodyOptions{landmarks: lm})
	if _, err := Wrap(tpl.b, tgt.b, Options{}); err != nil {
		t.Fatal(err)
	}
	rest := tpl.worldPositions()
	for i, p := range tpl.d.Parts[0].Mesh.Positions {
		if d := dist(rest[i], v64(p)); d > 1e-4 {
			t.Fatalf("vertex %d draws %.6f m from its bind position at rest", i, d)
		}
	}
	elbow := translation(tpl.joint("LeftLowerArm").WorldMatrix())
	tpl.turn("LeftLowerArm", math3d.Vec3{Z: 1}, 60)
	posed := tpl.worldPositions()
	if d := dist(translation(tpl.joint("LeftLowerArm").WorldMatrix()), elbow); d > 1e-6 {
		t.Fatalf("bending moved the elbow %.6f", d)
	}
	var hand, torso float64
	for i, p := range rest {
		if p[0] > elbow[0]+0.1 && p[1] < elbow[1]-0.1 {
			hand = max(hand, dist(posed[i], p))
		}
		if math.Abs(p[0]) < 0.1 && p[1] > 0.8 && p[1] < 1.2 {
			torso = max(torso, dist(posed[i], p))
		}
	}
	if hand < 0.1 || torso > 1e-4 {
		t.Errorf("the hand moved %.4f m and the torso %.6f m", hand, torso)
	}
}

// TestWrapDeterministic wraps the same pair twice into identical vertices and joints.
func TestWrapDeterministic(t *testing.T) {
	run := func() ([]v3, map[string]v3) {
		tpl := newBody(t, bodyOptions{})
		tgt := newBody(t, bodyOptions{noise: 0.003})
		tgt.root.SetScale(math3d.Vec3{X: 1.1, Y: 1.1, Z: 1.1})
		if _, err := Wrap(tpl.b, tgt.b, Options{Steps: 4}); err != nil {
			t.Fatal(err)
		}
		return tpl.worldPositions(), tpl.jointWorld()
	}
	a, ja := run()
	b, jb := run()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("vertex %d: %v then %v", i, a[i], b[i])
		}
	}
	for k := range ja {
		if ja[k] != jb[k] {
			t.Fatalf("joint %s: %v then %v", k, ja[k], jb[k])
		}
	}
}

func TestParseLandmarks(t *testing.T) {
	if _, err := ParseLandmarks([]byte(landmarksExample)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"version: 2\n",
		"version: 1\nlandmarks:\n  - template: {vertex: 1, point: [0, 0, 0]}\n    target: {vertex: 2}\n",
		"version: 1\nlandmarks:\n  - template: {vertex: 1}\n",
		"version: 1\nauto: quadruped\n",
		"version: 1\nlandmark: []\n",
		"version: 1\nlandmarks:\n  - {name: a, template: {vertex: 1}, target: {vertex: 2}}\n  - {name: a, template: {vertex: 1}, target: {vertex: 2}}\n",
	} {
		if _, err := ParseLandmarks([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
