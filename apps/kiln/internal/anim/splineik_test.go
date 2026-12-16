package anim

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// siTestGLB builds Root > B0 > B1 > B2 > End, a skinned tail of bones 0.5, 1 and 1.5 m long along +Y, and the hooks H0, H1, H2 beside it, with the clip "wave": B1 bends about z by 10 then 30 degrees and H1 moves from (0, 1.5, 0) to (1, 1.5, 0) over 1 s.
func siTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accessors []map[string]any
	add := func(vals []float32, typ string, minmax bool) int {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		comps := map[string]int{"SCALAR": 1, "VEC3": 3, "VEC4": 4}[typ]
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
		if minmax {
			acc["min"], acc["max"] = []float32{slices.Min(vals)}, []float32{slices.Max(vals)}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	keys := add([]float32{0, 1}, "SCALAR", true)
	zq := func(deg float64) []float32 {
		h := deg * math.Pi / 360
		return []float32{0, 0, float32(math.Sin(h)), float32(math.Cos(h))}
	}
	bend := add(append(zq(10), zq(30)...), "VEC4", false)
	hook := add([]float32{0, 1.5, 0, 1, 1.5, 0}, "VEC3", false)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 5, 6, 7}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1}},
			{"name": "B0", "children": []int{2}},
			{"name": "B1", "translation": []float32{0, 0.5, 0}, "children": []int{3}},
			{"name": "B2", "translation": []float32{0, 1, 0}, "children": []int{4}},
			{"name": "End", "translation": []float32{0, 1.5, 0}},
			{"name": "H0"},
			{"name": "H1", "translation": []float32{0, 1.5, 0}},
			{"name": "H2", "translation": []float32{0, 3, 0}},
		},
		"skins": []map[string]any{{"joints": []int{1, 2, 3, 4}}},
		"animations": []map[string]any{{
			"name": "wave",
			"samplers": []map[string]any{
				{"input": keys, "output": bend, "interpolation": "LINEAR"},
				{"input": keys, "output": hook, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 2, "path": "rotation"}},
				{"sampler": 1, "target": map[string]any{"node": 6, "path": "translation"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

var siJoints = []int{1, 2, 3, 4}

func siTestCurve(spline string, pts ...v3) scene.CurveMeshSpec {
	c := scene.CurveMeshSpec{Spline: spline}
	for _, p := range pts {
		c.Points = append(c.Points, scene.CurveControlPoint{Pos: p})
	}
	return c
}

func siRun(t *testing.T, o SplineIKOptions) ([]byte, SplineIKReport) {
	t.Helper()
	if o.Tip == "" {
		o.Tip, o.Count = "B2", 3
	}
	if o.FPS == 0 {
		o.FPS = 4
	}
	out, rep, err := ApplySplineIK(siTestGLB(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return out, rep
}

// siPolylineDist is the distance from p to the polyline through pts.
func siPolylineDist(p v3, pts []v3) float64 {
	best := math.Inf(1)
	for i := 1; i < len(pts); i++ {
		a, d := pts[i-1], v3sub(pts[i], pts[i-1])
		u := 0.0
		if l := v3dot(d, d); l > 0 {
			u = min(max(v3dot(v3sub(p, a), d)/l, 0), 1)
		}
		best = min(best, v3len(v3sub(p, v3add(a, v3scale(d, u)))))
	}
	return best
}

func siSampled(t *testing.T, c scene.CurveMeshSpec) []v3 {
	t.Helper()
	if c.Segments == 0 {
		c.Segments = splineIKSegments
	}
	samples, err := scene.SampleCurve(c)
	if err != nil {
		t.Fatal(err)
	}
	var pts []v3
	for _, s := range samples {
		pts = append(pts, s.Pos)
	}
	return pts
}

func siNear(a, b v3, tol float64) bool { return v3len(v3sub(a, b)) <= tol }

func TestSplineIKStraightCurveIsRest(t *testing.T) {
	// The clip bends B1, but a straight curve along the chain puts every bone back at rest.
	for _, spline := range []string{scene.CurveSplinePolyline, scene.CurveSplineCatmullRom} {
		out, rep := siRun(t, SplineIKOptions{Curve: siTestCurve(spline, v3{0, 0, 0}, v3{0, 3, 0})})
		if !slices.Equal(rep.Bones, []string{"B0", "B1", "B2"}) || rep.FramesSolved != rep.Frames || rep.PastEnd != 0 || math.Abs(rep.ChainScale[0]-1) > 1e-6 || math.Abs(rep.ChainLength-3) > 1e-6 {
			t.Fatalf("%s: report %+v", spline, rep)
		}
		for _, at := range ikcTimes {
			p := ikcPoseAt(t, out, "wave", at)
			for _, b := range siJoints[:3] {
				if quatAngleDeg64(p.r[b], quat64{w: 1}) > 1e-3 || !siNear(p.t[b], p.restT[b], 1e-5) || !siNear(p.s[b], v3{1, 1, 1}, 1e-5) {
					t.Fatalf("%s at %g: bone %d at t=%v r=%v s=%v, want rest", spline, at, b, p.t[b], p.r[b], p.s[b])
				}
			}
		}
	}
}

func TestSplineIKHeadsOnCurveKeepLength(t *testing.T) {
	curve := siTestCurve("", v3{0, 0, 0}, v3{1, 1, 0}, v3{0, 2, 1}, v3{1, 3.5, 0})
	pts := siSampled(t, curve)
	out, _ := siRun(t, SplineIKOptions{Curve: curve, Fit: SplineIKFitChain, YScale: SplineIKYScaleNone})
	want := []float64{0.5, 1, 1.5}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		if h := ikcWorld(p, 1); !siNear(h, pts[0], 1e-5) {
			t.Fatalf("at %g: root head %v, want the curve's start %v", at, h, pts[0])
		}
		for i, b := range siJoints {
			if d := siPolylineDist(ikcWorld(p, b), pts); d > 1e-4 {
				t.Errorf("at %g: joint %d is %g from the curve", at, b, d)
			}
			if i > 0 {
				if l := v3len(v3sub(ikcWorld(p, b), ikcWorld(p, siJoints[i-1]))); math.Abs(l-want[i-1]) > 1e-4 {
					t.Errorf("at %g: bone %d is %g long, want %g", at, i-1, l, want[i-1])
				}
			}
		}
	}
}

func TestSplineIKFitCurveAndEvenDivisions(t *testing.T) {
	curve := siTestCurve(scene.CurveSplinePolyline, v3{0, 0, 0}, v3{0, 3, 0}, v3{3, 3, 0})
	for _, even := range []bool{false, true} {
		out, rep := siRun(t, SplineIKOptions{Curve: curve, Even: even})
		p := ikcPoseAt(t, out, "wave", 0.5)
		if e := ikcWorld(p, 4); !siNear(e, v3{3, 3, 0}, 1e-4) {
			t.Fatalf("even=%v: tail %v, want the curve's end", even, e)
		}
		var lens []float64
		for i := 1; i < len(siJoints); i++ {
			lens = append(lens, v3len(v3sub(ikcWorld(p, siJoints[i]), ikcWorld(p, siJoints[i-1]))))
		}
		ratio := []float64{1, 2, 3}
		if even {
			ratio = []float64{1, 1, 1}
		}
		for i := range lens {
			if math.Abs(lens[i]/lens[0]-ratio[i]) > 1e-4 {
				t.Errorf("even=%v: joint distances %v, want ratios %v", even, lens, ratio)
				break
			}
		}
		if rep.ChainScale[0] <= 1.5 || rep.ChainScale[0] > 2+1e-6 {
			t.Errorf("even=%v: chain scale %v", even, rep.ChainScale)
		}
	}
}

func TestSplineIKPastEndRunsStraight(t *testing.T) {
	out, rep := siRun(t, SplineIKOptions{Curve: siTestCurve(scene.CurveSplinePolyline, v3{0, 0, 0}, v3{1, 0, 0}), Fit: SplineIKFitChain, YScale: SplineIKYScaleNone})
	p := ikcPoseAt(t, out, "wave", 0)
	if rep.PastEnd != rep.Frames || !siNear(ikcWorld(p, 4), v3{3, 0, 0}, 1e-4) || !siNear(ikcWorld(p, 3), v3{1.5, 0, 0}, 1e-4) {
		t.Fatalf("past end %d of %d, joints %v %v", rep.PastEnd, rep.Frames, ikcWorld(p, 3), ikcWorld(p, 4))
	}
}

func TestSplineIKTiltTwists(t *testing.T) {
	curve := siTestCurve(scene.CurveSplinePolyline, v3{0, 0, 0}, v3{0, 3, 0})
	for i := range curve.Points {
		curve.Points[i].TiltDeg = 90
	}
	out, _ := siRun(t, SplineIKOptions{Curve: curve})
	p := ikcPoseAt(t, out, "wave", 1)
	for _, b := range siJoints[:3] {
		m := p.worldMatrix(b)
		if x := (v3{m[0], m[1], m[2]}); !siNear(x, v3{0, 0, -1}, 1e-4) {
			t.Errorf("bone %d x axis %v, want (0, 0, -1) after a 90 degree roll about +y", b, x)
		}
	}
	curve.Points[0].TiltDeg = 0
	out, _ = siRun(t, SplineIKOptions{Curve: curve})
	p = ikcPoseAt(t, out, "wave", 1)
	a0, a2 := quatAngleDeg64(p.r[1], quat64{w: 1}), quatAngleDeg64(matRot(p.worldMatrix(3)), quat64{w: 1})
	if !(a0 > 1 && a0 < a2 && a2 < 90) {
		t.Errorf("a tilt rising from 0 to 90 rolls the root %g and the tip %g degrees", a0, a2)
	}
}

func matRot(m [16]float64) quat64 {
	_, q, _ := matDecompose(m)
	return q
}

func TestSplineIKScaleModes(t *testing.T) {
	// The chain is 3 m and the curve 6 m, so fitting it stretches every bone's Y by 2.
	curve := siTestCurve(scene.CurveSplinePolyline, v3{0, 0, 0}, v3{0, 6, 0})
	for _, tc := range []struct {
		y, xz  string
		radius bool
		want   v3
	}{
		{SplineIKYScaleFit, SplineIKXZScaleNone, false, v3{1, 2, 1}},
		{SplineIKYScaleFit, SplineIKXZScaleInverse, false, v3{0.5, 2, 0.5}},
		{SplineIKYScaleFit, SplineIKXZScaleVolume, false, v3{1 / math.Sqrt2, 2, 1 / math.Sqrt2}},
		{SplineIKYScaleFit, SplineIKXZScaleVolume, true, v3{0.5 / math.Sqrt2, 2, 0.5 / math.Sqrt2}},
		{SplineIKYScaleNone, SplineIKXZScaleInverse, false, v3{1, 1, 1}},
		{SplineIKYScaleOriginal, SplineIKXZScaleOriginal, false, v3{1, 1, 1}},
	} {
		c := curve
		c.Points = slices.Clone(c.Points)
		for i := range c.Points {
			r := 0.5
			c.Points[i].Radius = &r
		}
		out, _ := siRun(t, SplineIKOptions{Curve: c, YScale: tc.y, XZScale: tc.xz, UseCurveRadius: tc.radius})
		p := ikcPoseAt(t, out, "wave", 0.5)
		_, _, s := matDecompose(p.worldMatrix(1))
		if !siNear(s, tc.want, 1e-4) {
			t.Errorf("%s/%s radius=%v: root scale %v, want %v", tc.y, tc.xz, tc.radius, s, tc.want)
		}
		if tc.y == SplineIKYScaleFit && !siNear(ikcWorld(p, 4), v3{0, 6, 0}, 1e-4) {
			t.Errorf("%s/%s: tail %v, want the curve's end", tc.y, tc.xz, ikcWorld(p, 4))
		}
	}
}

func TestSplineIKHooksMoveTheCurve(t *testing.T) {
	o := SplineIKOptions{Curve: scene.CurveMeshSpec{Spline: scene.CurveSplinePolyline}, Hooks: []string{"H0", "H1", "H2"}, Fit: SplineIKFitChain, YScale: SplineIKYScaleNone}
	out, rep := siRun(t, o)
	if rep.CurveLength[0] >= rep.CurveLength[1] {
		t.Fatalf("curve length %v should grow as H1 moves", rep.CurveLength)
	}
	for _, at := range ikcTimes {
		p := ikcPoseAt(t, out, "wave", at)
		pts := []v3{{0, 0, 0}, {at, 1.5, 0}, {0, 3, 0}}
		for _, b := range siJoints {
			if d := siPolylineDist(ikcWorld(p, b), pts); d > 1e-4 {
				t.Errorf("at %g: joint %d is %g from the hooked curve", at, b, d)
			}
		}
	}
}

func TestSplineIKInfluence(t *testing.T) {
	curve := siTestCurve(scene.CurveSplinePolyline, v3{0, 0, 0}, v3{2, 2, 0})
	none, _ := siRun(t, SplineIKOptions{Curve: curve, Influence: IKInfluence{Value: new(float64)}})
	p := ikcPoseAt(t, none, "wave", 1)
	if quatAngleDeg64(p.r[2], quat64{0, 0, math.Sin(math.Pi / 12), math.Cos(math.Pi / 12)}) > 1e-3 || quatAngleDeg64(p.r[1], quat64{w: 1}) > 1e-3 {
		t.Errorf("influence 0 changed the clip: %v %v", p.r[1], p.r[2])
	}
	f, err := ParseSplineIKInfluence("0:0,1:1")
	if err != nil {
		t.Fatal(err)
	}
	full, _ := siRun(t, SplineIKOptions{Curve: curve})
	keyed, _ := siRun(t, SplineIKOptions{Curve: curve, Influence: f})
	pf, pk := ikcPoseAt(t, full, "wave", 1), ikcPoseAt(t, keyed, "wave", 1)
	if quatAngleDeg64(pf.r[1], pk.r[1]) > 1e-3 {
		t.Errorf("keyed influence 1 at the end differs from full: %v %v", pf.r[1], pk.r[1])
	}
	if p0 := ikcPoseAt(t, keyed, "wave", 0); quatAngleDeg64(p0.r[1], quat64{w: 1}) > 1e-3 {
		t.Errorf("keyed influence 0 at the start moved B0: %v", p0.r[1])
	}
}

func TestSplineIKDeterministicAndNewClip(t *testing.T) {
	o := SplineIKOptions{Curve: siTestCurve("", v3{0, 0, 0}, v3{1, 1, 0}, v3{0, 2, 1}), NewClip: "follow", Frames: 3, FPS: 10}
	a, rep := siRun(t, o)
	b, _ := siRun(t, o)
	if !bytes.Equal(a, b) {
		t.Error("two runs differ")
	}
	if !rep.Created || rep.Frames != 3 || len(rep.Channels) != 9 {
		t.Errorf("report %+v", rep)
	}
	ikcPoseAt(t, a, "follow", 0)
	ikcPoseAt(t, a, "wave", 0)
}

func TestSplineIKErrors(t *testing.T) {
	glb := siTestGLB(t)
	line := siTestCurve("", v3{0, 0, 0}, v3{0, 3, 0})
	for _, o := range []SplineIKOptions{
		{Curve: line},
		{Tip: "Nope", Curve: line},
		{Tip: "B2", Count: -1, Curve: line},
		{Tip: "B2", Curve: siTestCurve("", v3{0, 0, 0})},
		{Tip: "B2", Curve: line, Fit: "loose"},
		{Tip: "B2", Curve: line, YScale: "stretch"},
		{Tip: "B2", Curve: line, XZScale: "bulge"},
		{Tip: "B2", Curve: siTestCurve("wiggly", v3{0, 0, 0}, v3{0, 3, 0})},
		{Tip: "B2", Curve: line, Hooks: []string{"H0"}},
		{Tip: "B2", Curve: line, Hooks: []string{"H0", "Nope"}},
		{Tip: "B2", Curve: line, Hooks: []string{"H0", "B1"}},
		{Tip: "B2", Curve: line, Clip: "nope"},
		{Tip: "B2", Curve: line, NewClip: "wave", Frames: 2, FPS: 10},
		{Tip: "B2", Curve: line, NewClip: "x", FPS: 10},
		{Tip: "B2", Curve: line, FPS: 1000},
	} {
		if _, _, err := ApplySplineIK(glb, o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
	if _, err := ParseSplineIKInfluence("2"); err == nil {
		t.Error("influence 2: no error")
	}
}
