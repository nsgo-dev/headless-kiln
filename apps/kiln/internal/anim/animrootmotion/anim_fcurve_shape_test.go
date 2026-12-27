package animrootmotion

import (
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// afcvBodyGLB is a clip on jittering hips, ribs turned 20 degrees about Y, a leg swinging to 40 degrees about X, and events at its start, at both its ends and at 0.25 s.
func afcvBodyGLB(t *testing.T) []byte {
	t.Helper()
	var times, pos []float32
	for k := range 31 {
		jitter := float32(0.2)
		if k%2 == 1 {
			jitter = -0.2
		}
		if k == 0 || k == 30 {
			jitter = 0
		}
		times = append(times, float32(k)/30)
		pos = append(pos, jitter, 1, float32(k)/30)
	}
	turn := func(q math3d.Quat) []float32 { return []float32{q.X, q.Y, q.Z, q.W} }
	ribs, leg := animcore.RotY(20*math.Pi/180), animcore.RotX(40*math.Pi/180)
	return addpBuildTestGLB(t,
		[]map[string]any{{"name": "Hips", "mesh": 0, "translation": []float64{0, 1, 0}}, {"name": "Ribs"}, {"name": "LeftUpperLeg"}},
		[]addpTestClip{{name: "walk", extras: map[string]any{"events": []map[string]any{{"time": 0, "name": "start"}, {"time": 0, "name": "lap"}, {"time": 0.25, "name": "step_l"}, {"time": 1, "name": "lap"}}}, channels: []addpTestChannel{
			{node: 0, path: "translation", times: times, vals: pos},
			{node: 1, path: "rotation", times: []float32{0, 1}, vals: append(turn(ribs), turn(ribs)...)},
			{node: 2, path: "rotation", times: []float32{0, 1}, vals: append(turn(math3d.QuatIdentity()), turn(leg)...)},
		}}},
	)
}

func afcvAngle(q, want math3d.Quat) float64 {
	return 2 * math.Acos(min(1, math.Abs(float64(q.Norm().Dot(want.Norm()))))) * 180 / math.Pi
}

func TestFCurveSmoothRunsGaussianPasses(t *testing.T) {
	glb := afcvBodyGLB(t)
	doc, _, _ := afcvRun(t, glb, FCurveStackOptions{Node: "Hips", FPS: 30, Modifiers: afcvMods(t, "smooth:iterations=3,window=4")})
	ch := doc.Animations[0].Channels[0]
	src, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A window of 4 rounds up to 5, and the passes are those kiln clip face smooths a capture with.
	in := src.Animations[0].Channels[0]
	want := animcore.SampledClip{}
	for k := range in.Times {
		want.Frames = append(want.Frames, []math3d.Transform{{Pos: animbvh.ReadVec3(in.Values, k), Rot: math3d.QuatIdentity()}})
	}
	animbvh.SmoothSampledClip(&want, []bool{true}, 3, 5)
	if len(ch.Times) != len(in.Times) {
		t.Fatalf("%d keys, want %d", len(ch.Times), len(in.Times))
	}
	jump := float32(0)
	for k := range ch.Times {
		got := animbvh.ReadVec3(ch.Values, k)
		if got.Sub(want.Frames[k][0].Pos).Len() > 1e-5 {
			t.Fatalf("key %d is %v, want %v", k, got, want.Frames[k][0].Pos)
		}
		if k > 0 {
			jump = max(jump, float32(math.Abs(float64(got.X-animbvh.ReadVec3(ch.Values, k-1).X))))
		}
	}
	if jump >= 0.1 {
		t.Errorf("the jitter of 0.4 still jumps %g", jump)
	}
	if first := animbvh.ReadVec3(ch.Values, 0); first.X != 0 {
		t.Errorf("the first key moved to %v", first)
	}
}

func TestFCurveLimitsClampUnderAMask(t *testing.T) {
	doc, rep, _ := afcvRun(t, afcvBodyGLB(t), FCurveStackOptions{Mask: "Ribs", MaskChildren: true, Paths: "rotation", FPS: 20, Modifiers: afcvMods(t, "limits:min=-10,max=10,miny=-15,maxy=15")})
	if len(rep.MaskedBones) != 1 || rep.MaskedBones[0] != "Ribs" || rep.ChannelsModified != 1 {
		t.Fatalf("report %+v", rep)
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path != gltf.PathRotation {
			continue
		}
		last := animbvh.ReadQuat(ch.Values, len(ch.Times)-1)
		want := animcore.RotY(15 * math.Pi / 180)
		if ch.TargetNode == 2 {
			want = animcore.RotX(40 * math.Pi / 180)
		}
		if e := afcvAngle(last, want); e > 0.1 {
			t.Errorf("node %d ends %g degrees off", ch.TargetNode, e)
		}
	}
	doc, _, _ = afcvRun(t, afcvBodyGLB(t), FCurveStackOptions{Node: "Hips", FPS: 30, Modifiers: afcvMods(t, "limits:maxz=0.5")})
	ch := doc.Animations[0].Channels[0]
	if v := animbvh.ReadVec3(ch.Values, len(ch.Times)-1); v.Z != 0.5 || v.Y != 1 {
		t.Errorf("the hips end at %v, want z held at 0.5", v)
	}
}

func TestFCurveEnvelopeFadesFromRest(t *testing.T) {
	doc, _, _ := afcvRun(t, afcvBodyGLB(t), FCurveStackOptions{FPS: 20, Modifiers: afcvMods(t, "envelope:keys=0:0/10:1/20:0")})
	for _, ch := range doc.Animations[0].Channels {
		if ch.TargetNode == 0 {
			if v := animbvh.ReadVec3(ch.Values, len(ch.Times)-1); v != (math3d.Vec3{Y: 1}) {
				t.Errorf("the hips end at %v, want their rest position", v)
			}
			continue
		}
		if ch.TargetNode != 1 {
			continue
		}
		for frame, deg := range map[int]float64{0: 0, 5: 10, 10: 20, 20: 0} {
			if e := afcvAngle(animbvh.ReadQuat(ch.Values, frame), animcore.RotY(deg*math.Pi/180)); e > 0.1 {
				t.Errorf("frame %d of the ribs is %g degrees off %g", frame, e, deg)
			}
		}
	}
}

func TestFCurveCyclesRepeatEvents(t *testing.T) {
	for _, c := range []struct {
		mod  string
		end  float64
		want map[string][]float64
	}{
		{"cycles:after=repeat", 3, map[string][]float64{"step_l": {0.25, 1.25, 2.25}, "start": {0, 1, 2}, "lap": {0, 1, 2, 3}}},
		{"cycles:after=offset", 2.2, map[string][]float64{"step_l": {0.25, 1.25}, "start": {0, 1, 2}, "lap": {0, 1, 2}}},
		{"cycles:after=mirror", 2, map[string][]float64{"step_l": {0.25, 1.75}, "start": {0, 2}, "lap": {0, 1, 2}}},
		{"cycles:after=repeat,count=1", 3, map[string][]float64{"step_l": {0.25, 1.25}, "start": {0, 1}, "lap": {0, 1, 2}}},
		{"cycles:after=none", 3, map[string][]float64{"step_l": {0.25}, "start": {0}, "lap": {0, 1}}},
		{"cycles:after=repeat", 0, map[string][]float64{"step_l": {0.25}, "start": {0}, "lap": {0, 1}}},
	} {
		doc, _, _ := afcvRun(t, afcvBodyGLB(t), FCurveStackOptions{FPS: 20, End: c.end, Modifiers: afcvMods(t, c.mod)})
		_, events, err := animcore.CevxParseExtras(doc.Animations[0].Extras)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][]float64{}
		for _, e := range events {
			got[e.Name] = append(got[e.Name], math.Round(e.Time*1e4)/1e4)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s to %g s: events %v, want %v", c.mod, c.end, got, c.want)
		}
	}
}

func TestFCurveShapeModifiersOnKeyedCurves(t *testing.T) {
	curve, rep := nsgoCurveRun(t, "fade = 0:2; 1:2", NSGoCurveOptions{FPS: 10, Modifiers: afcvMods(t, "envelope:keys=0:0/10:1", "limits:max=1.5")})
	if rep.Exact {
		t.Error("the shaped curve claims to be exact")
	}
	for at, want := range map[float32]float64{0: 0, 0.5: 1, 1: 1.5} {
		if got := float64(curve.Eval(at)); math.Abs(got-want) > 1e-3 {
			t.Errorf("the curve is %g at %g s, want %g", got, at, want)
		}
	}
}

func TestFCurveShapeErrors(t *testing.T) {
	for spec, want := range map[string]string{
		"limits":                    "needs a bound",
		"limits:minx=2,maxx=1":      "above max",
		"limits:min=2,maxx=1":       "above max 1 on x",
		"envelope":                  "needs keys",
		"envelope:keys=1":           "frame:weight",
		"envelope:keys=5:1/2:0":     "must not go back",
		"smooth:iterations=0":       "iterations must be in",
		"smooth:window=2.5":         "must be an integer",
		"smooth:strength=1":         "unknown smooth parameter",
		"envelope:keys=0:nan/1:0":   "must be finite",
		"limits:max=1,influence=-1": "influence",
	} {
		if _, err := ParseFCurveModifier(spec); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", spec, err, want)
		}
	}
	dir := t.TempDir()
	in := addpWriteTemp(t, dir, "in.glb", afcvBodyGLB(t))
	for want, o := range map[string]FCurveStackOptions{
		"both pick the nodes": {Mask: "Ribs", Node: "Ribs"},
		"unknown bone":        {Mask: "Tail"},
	} {
		o.Modifiers = afcvMods(t, "smooth")
		if _, err := ApplyFCurveStackGLB(in, filepath.Join(dir, "out.glb"), o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", o, err, want)
		}
	}
}
