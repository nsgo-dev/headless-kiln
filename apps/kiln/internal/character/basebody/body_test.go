package basebody

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
)

func standardBody(t *testing.T) (*Skeleton, *Body) {
	t.Helper()
	sk, err := NewSkeleton(StandardLandmarks)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	return sk, b
}

func TestSkeletonHasEveryVRMBone(t *testing.T) {
	sk, _ := standardBody(t)
	if got := len(sk.Joints); got != 52 {
		t.Fatalf("%d joints, want 52", got)
	}
	fingers := 0
	for _, j := range sk.Joints {
		for _, f := range append([]string{"Thumb"}, Fingers...) {
			if strings.Contains(j.Name, f) {
				fingers++
			}
		}
	}
	if fingers != 30 {
		t.Fatalf("%d finger bones, want 30", fingers)
	}
	for _, n := range []string{"UpperChest", "LeftToes", "RightToes", "LeftThumbMetacarpal", "RightLittleDistal"} {
		if sk.Index(n) < 0 {
			t.Errorf("no %s joint", n)
		}
	}
	for i, j := range sk.Joints {
		if j.Parent >= i {
			t.Errorf("%s's parent comes after it", j.Name)
		}
	}
}

func TestBodyQuadsFaceOut(t *testing.T) {
	_, b := standardBody(t)
	if len(b.Quads) == 0 {
		t.Fatal("no quads")
	}
	for qi, q := range b.Quads {
		n := cross(sub(b.Pos[q[2]], b.Pos[q[0]]), sub(b.Pos[q[3]], b.Pos[q[1]]))
		if length(n) < 1e-12 {
			continue
		}
		tb := b.Tubes[b.QuadTube[qi]]
		var c V3
		for _, v := range q {
			c = add(c, scale(b.Pos[v], 0.25))
		}
		var out V3
		if b.Cap[qi] {
			si := b.Station[q[0]]
			inner := 1
			if si > 0 {
				inner = si - 1
			}
			out = sub(tb.Stations[si].C, tb.Stations[inner].C)
		} else {
			out = sub(c, tb.Stations[b.Station[q[0]]].C)
		}
		if dot(n, out) <= 0 {
			t.Fatalf("quad %d of %s (cap %v) faces in", qi, tb.Name, b.Cap[qi])
		}
	}
}

func TestBodyWeights(t *testing.T) {
	sk, b := standardBody(t)
	w, err := Weights(b, sk)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for v, in := range w {
		sum := 0.0
		for k := range 4 {
			sum += in.Weights[k]
			if in.Weights[k] > 0 {
				used[sk.Joints[in.Joints[k]].Name] = true
			}
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("vertex %d weighs %g in all", v, sum)
		}
	}
	for _, j := range sk.Joints {
		if j.Name == "Hips" {
			continue
		}
		if !used[j.Name] {
			t.Errorf("no vertex is weighted to %s", j.Name)
		}
	}
	// A fingertip is its distal bone's alone; the forearm's middle is the lower arm's.
	ti := b.TubeIndex("indexL")
	tip := b.Vertex(ti, len(b.Tubes[ti].Stations)-1, 0)
	if j := sk.Joints[w[tip].Joints[0]].Name; j != "LeftIndexDistal" || w[tip].Weights[0] != 1 {
		t.Errorf("the index tip is %s at %g", j, w[tip].Weights[0])
	}
	ai := b.TubeIndex("armL")
	fore := b.Vertex(ai, 11, 3)
	if j := sk.Joints[w[fore].Joints[0]].Name; j != "LeftLowerArm" {
		t.Errorf("the forearm's middle is %s's", j)
	}
}

func TestAnimeChibiProportionsAndGeometry(t *testing.T) {
	if !ValidTemplate(TemplateAnimeFemale) || !ValidTemplate(TemplateAnimeChibi) || ValidTemplate("unknown") {
		t.Fatalf("ValidTemplate check failed for %v", Templates)
	}
	if _, err := TemplateLandmarks("unknown"); err == nil {
		t.Fatal("TemplateLandmarks(unknown) succeeded")
	}
	lm, err := TemplateLandmarks(TemplateAnimeChibi)
	if err != nil {
		t.Fatal(err)
	}
	sk, err := NewSkeletonFor(TemplateAnimeChibi, lm)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(sk.Joints); got != 52 {
		t.Fatalf("chibi skeleton has %d joints, want 52", got)
	}
	for i, j := range sk.Joints {
		if j.Parent >= i {
			t.Errorf("%s's parent comes after it", j.Name)
		}
	}

	tubes := Layout(sk)
	b, err := Build(tubes)
	if err != nil {
		t.Fatal(err)
	}
	full, err := Build(append(tubes, HeadTube(sk)))
	if err != nil {
		t.Fatal(err)
	}

	// Verify 2.2–2.5 head-to-height proportions and 0.35–0.45 cranium share.
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range full.Pos {
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	totalH := maxY - minY
	headSpan := maxY - sk.Pos("Neck")[1]
	craniumSpan := maxY - sk.Pos("Head")[1]
	headsTall := totalH / headSpan
	craniumShare := craniumSpan / totalH
	if headsTall < 2.2 || headsTall > 2.5 {
		t.Errorf("chibi heads-to-height = %.3f (totalH=%.3f, headSpan=%.3f), want [2.2, 2.5]", headsTall, totalH, headSpan)
	}
	if craniumShare < 0.35 || craniumShare > 0.45 {
		t.Errorf("chibi cranium share = %.3f, want [0.35, 0.45]", craniumShare)
	}

	// Verify clean neutral A-pose arms clear of the torso.
	torsoMaxX := 0.0
	torsoIdx := b.TubeIndex("torso")
	for vi, ti := range b.Tube {
		if ti == torsoIdx && math.Abs(b.Pos[vi][0]) > torsoMaxX {
			torsoMaxX = math.Abs(b.Pos[vi][0])
		}
	}
	elbowX := math.Abs(sk.Pos("LeftLowerArm")[0])
	wristX := math.Abs(sk.Pos("LeftHand")[0])
	if elbowX <= torsoMaxX+0.02 || wristX <= elbowX+0.03 {
		t.Errorf("chibi A-pose arm clearance too tight: torsoMaxX=%.3f, elbowX=%.3f, wristX=%.3f", torsoMaxX, elbowX, wristX)
	}

	// Verify every quad of body + head faces outward.
	for qi, q := range full.Quads {
		n := cross(sub(full.Pos[q[2]], full.Pos[q[0]]), sub(full.Pos[q[3]], full.Pos[q[1]]))
		if length(n) < 1e-12 {
			continue
		}
		tb := full.Tubes[full.QuadTube[qi]]
		var c V3
		for _, v := range q {
			c = add(c, scale(full.Pos[v], 0.25))
		}
		var out V3
		if full.Cap[qi] {
			si := full.Station[q[0]]
			inner := 1
			if si > 0 {
				inner = si - 1
			}
			out = sub(tb.Stations[si].C, tb.Stations[inner].C)
		} else {
			out = sub(c, tb.Stations[full.Station[q[0]]].C)
		}
		if dot(n, out) <= 0 {
			t.Fatalf("chibi quad %d of %s (cap %v) faces in", qi, tb.Name, full.Cap[qi])
		}
	}

	// Verify skin weights sum to 1.0 and cover all non-Hips joints.
	w, err := Weights(b, sk)
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for v, in := range w {
		sum := 0.0
		for k := range 4 {
			sum += in.Weights[k]
			if in.Weights[k] > 0 {
				used[sk.Joints[in.Joints[k]].Name] = true
			}
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("chibi vertex %d weighs %g in all", v, sum)
		}
	}
	for _, j := range sk.Joints {
		if j.Name == "Hips" {
			continue
		}
		if !used[j.Name] {
			t.Errorf("chibi: no vertex is weighted to %s", j.Name)
		}
	}
	ti := b.TubeIndex("indexL")
	tip := b.Vertex(ti, len(b.Tubes[ti].Stations)-1, 0)
	if j := sk.Joints[w[tip].Joints[0]].Name; j != "LeftIndexDistal" || w[tip].Weights[0] != 1 {
		t.Errorf("chibi index tip is %s at %g", j, w[tip].Weights[0])
	}
}

func TestAnimeChibiAutorigFit(t *testing.T) {
	lm, err := TemplateLandmarks(TemplateAnimeChibi)
	if err != nil {
		t.Fatal(err)
	}
	sk, err := NewSkeletonFor(TemplateAnimeChibi, lm)
	if err != nil {
		t.Fatal(err)
	}
	body, err := Build(Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	head, err := Build([]Tube{HeadTube(sk)})
	if err != nil {
		t.Fatal(err)
	}
	var m autorig.Mesh
	for _, p := range body.Pos {
		m.Positions = append(m.Positions, p)
	}
	for _, tri := range body.Triangles() {
		m.Triangles = append(m.Triangles, [3]int32{int32(tri[0]), int32(tri[1]), int32(tri[2])})
	}
	off := int32(len(m.Positions))
	m.Positions = append(m.Positions, head.Pos...)
	for _, tri := range head.Triangles() {
		m.Triangles = append(m.Triangles, [3]int32{off + int32(tri[0]), off + int32(tri[1]), off + int32(tri[2])})
	}
	// Connect overlapping tubes with sliver triangles as bindStandardFor does so autorig treats the figure as one connected body rather than detached props.
	join := func(a int32, other func(v int) bool) {
		best, bd := -1, math.Inf(1)
		for v, p := range m.Positions {
			if !other(v) {
				continue
			}
			if d := length(sub(p, m.Positions[a])); d < bd {
				best, bd = v, d
			}
		}
		if best >= 0 {
			m.Triangles = append(m.Triangles, [3]int32{a, a + 1, int32(best)})
		}
	}
	for ti := range body.Tubes {
		if ti == 0 {
			continue
		}
		join(int32(body.Vertex(ti, 0, 0)), func(v int) bool { return v < len(body.Pos) && body.Tube[v] != ti })
	}
	join(off, func(v int) bool { return v < len(body.Pos) && body.Tubes[body.Tube[v]].Name == TubeNeck })
	res, err := autorig.Fit(autorig.TemplateHumanoid, m, autorig.Options{})
	if err != nil {
		t.Fatalf("autorig.Fit on anime-chibi: %v", err)
	}
	if len(res.Bones) != len(autorig.HumanoidBones) {
		t.Fatalf("got %d bones, want %d", len(res.Bones), len(autorig.HumanoidBones))
	}
	if res.FallbackVertices != 0 {
		t.Errorf("FallbackVertices = %d, want 0 (warnings=%+v)", res.FallbackVertices, res.Warnings)
	}
	lmByName := map[string]autorig.Landmark{}
	for _, l := range res.Landmarks {
		lmByName[l.Name] = l
	}
	for _, name := range []string{"crotch", "armpit.L", "armpit.R", "hips", "chest", "neck", "head", "headTop", "shoulder.L", "elbow.L", "wrist.L", "knee.L", "ankle.L"} {
		l, ok := lmByName[name]
		if !ok {
			t.Errorf("missing landmark %s", name)
			continue
		}
		if l.Source != autorig.Detected {
			t.Errorf("landmark %s source = %s, want detected (pos=%v; armpit.L=%v, crotch=%v, neck=%v, head=%v)", name, l.Source, l.Pos, lmByName["armpit.L"], lmByName["crotch"], lmByName["neck"], lmByName["head"])
		}
	}
	// Check that autorig places head/neck in the chibi proportion range rather than stretching them to adult ratios.
	if headY := lmByName["head"].Pos[1]; headY < 0.50 || headY > 0.72 {
		t.Errorf("detected chibi head.Y = %.3f, want in [0.50, 0.72]", headY)
	}
	if topY := lmByName["headTop"].Pos[1]; topY < 0.95 || topY > 1.06 {
		t.Errorf("detected chibi headTop.Y = %.3f, want near 1.00", topY)
	}
}
