package animconstraints

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// rbfTestGLB builds a shoulder: Root > UpperArm (bone along +x to Forearm), a Helper beside the shoulder, a Body mesh with morph targets up and fwd, the clip "raise" lifting UpperArm about z by 0, 22.5, 45, 67.5 and 90 degrees at 0, 0.5, 1, 1.5 and 2 s, and the clip "reach" swinging it forward about y by -90 degrees over 1 s.
func rbfTestGLB(t *testing.T) []byte {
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
			if typ == "VEC3" {
				acc["min"], acc["max"] = []float32{-1, -1, -1}, []float32{1, 1, 1}
			} else {
				acc["min"], acc["max"] = []float32{slices.Min(vals)}, []float32{slices.Max(vals)}
			}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	pos := add([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", true)
	t0 := add([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", false)
	t1 := add([]float32{0, 0, 0.1, 0, 0, 0.1, 0, 0, 0.1}, "VEC3", false)
	keys5 := add([]float32{0, 0.5, 1, 1.5, 2}, "SCALAR", true)
	var raise []float32
	for k := range 5 {
		h := float64(k) * math.Pi / 16
		raise = append(raise, 0, 0, float32(math.Sin(h)), float32(math.Cos(h)))
	}
	raiseAcc := add(raise, "VEC4", false)
	keys2 := add([]float32{0, 1}, "SCALAR", true)
	reachAcc := add([]float32{0, 0, 0, 1, 0, float32(-math.Sin(math.Pi / 4)), 0, float32(math.Cos(math.Pi / 4))}, "VEC4", false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 3, 4}},
			{"name": "UpperArm", "translation": []float32{0.2, 1.4, 0}, "children": []int{2}},
			{"name": "Forearm", "translation": []float32{0.3, 0, 0}},
			{"name": "Body", "mesh": 0},
			{"name": "Helper", "translation": []float32{0.2, 1.4, 0}},
		},
		"meshes": []map[string]any{{
			"weights":    []float32{0, 0},
			"extras":     map[string]any{"targetNames": []string{"up", "fwd"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}, "targets": []map[string]int{{"POSITION": t0}, {"POSITION": t1}}}},
		}},
		"animations": []map[string]any{
			{
				"name":     "raise",
				"samplers": []map[string]any{{"input": keys5, "output": raiseAcc, "interpolation": "LINEAR"}},
				"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}}},
			},
			{
				"name":     "reach",
				"samplers": []map[string]any{{"input": keys2, "output": reachAcc, "interpolation": "LINEAR"}},
				"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}}},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

const rbfTestYAML = `rbf:
  - name: shoulder
    sources: [UpperArm]
    radius: 60
    outputs: [Body/morph:up, Body/morph:fwd, Helper/loc_y]
    poses:
      - {name: up, rotations: {UpperArm: [0, 0, 90]}, values: [1, 0, 0.02]}
      - {name: fwd, clip: reach, time: 1, values: [0, 1, 0]}
`

func rbfTestDrivers(t *testing.T, src string) []RBFDriver {
	t.Helper()
	d, err := ParseRBFYAML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func rbfTestResolve(t *testing.T, glb []byte, d RBFDriver) rbfResolved {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rbfResolve(doc, d)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func rbfRot(axis int, deg float64) []animcore.Quat64 {
	return []animcore.Quat64{animrootmotion.AxisQuat(axis, deg*math.Pi/180)}
}

func TestRBFReproducesTargetsAndFallsToRest(t *testing.T) {
	r := rbfTestResolve(t, rbfTestGLB(t), rbfTestDrivers(t, rbfTestYAML)[0])
	if got := r.names; !slices.Equal(got, []string{"rest", "up", "fwd"}) {
		t.Fatalf("poses %v, want the rest pose added ahead of up and fwd", got)
	}
	if fwd := r.poses[2][0]; rbfAngle(fwd, animrootmotion.AxisQuat(1, -math.Pi/2), RBFDistanceQuaternion, 0) > 1e-6 {
		t.Errorf("fwd captured from reach at 1 s as %v, want -90 degrees about y", fwd)
	}
	for i, p := range r.poses {
		for o, v := range r.outputsAt(p) {
			if math.Abs(v-r.values[i][o]) > 1e-6 {
				t.Errorf("pose %s output %d = %.9g, want %v", r.names[i], o, v, r.values[i][o])
			}
		}
	}
	if e := r.targetError(); e > 1e-6 {
		t.Errorf("target error %g", e)
	}
	// Far from every target (turned half a turn about x, 180 degrees from each) nothing is added.
	for _, v := range r.outputsAt(rbfRot(0, 180)) {
		if math.Abs(v) > 1e-3 {
			t.Errorf("far pose adds %v", v)
		}
	}
	// Raising the arm from rest to up, the up weight climbs smoothly from 0 to 1 without jumps.
	prev := 0.0
	for deg := 1.0; deg <= 90; deg++ {
		v := r.outputsAt(rbfRot(2, deg))[0]
		if math.Abs(v-prev) > 0.05 {
			t.Errorf("up jumps from %.4f to %.4f at %v degrees", prev, v, deg)
		}
		prev = v
	}
	if math.Abs(prev-1) > 1e-6 {
		t.Errorf("up at 90 degrees = %v", prev)
	}
}

// TestRBFMatchesClosedForm holds the two-pose solve to its closed form, a pose golden at 1e-4 and well past it.
func TestRBFMatchesClosedForm(t *testing.T) {
	src := "- name: s\n  sources: [UpperArm]\n  radius: 60\n  outputs: [Body/morph:up]\n  poses: [{name: up, rotations: {UpperArm: [0, 0, 90]}, values: [1]}]\n"
	r := rbfTestResolve(t, rbfTestGLB(t), rbfTestDrivers(t, src)[0])
	lam := rbfDefaultRegularization
	k := func(deg float64) float64 { return math.Exp(-(deg / 60) * (deg / 60)) }
	e := k(90)
	for _, deg := range []float64{0, 15, 30, 45, 60, 75, 90, 120} {
		k0, k1 := k(deg), k(90-deg)
		want := (k1*(1+lam) - e*k0) / ((1+lam)*(1+lam) - e*e)
		if got := r.outputsAt(rbfRot(2, deg))[0]; math.Abs(got-want) > 1e-9 {
			t.Errorf("%v degrees: up = %.12g, want %.12g", deg, got, want)
		}
	}
	golden := map[float64]float64{45: 0.5155, 30: 0.2890}
	for deg, want := range golden {
		if got := r.outputsAt(rbfRot(2, deg))[0]; math.Abs(got-want) > 1e-4 {
			t.Errorf("%v degrees: up = %.6f, golden %.4f", deg, got, want)
		}
	}
}

func TestRBFDistances(t *testing.T) {
	twist, swing := animrootmotion.AxisQuat(0, 1), animrootmotion.AxisQuat(2, 0.5)
	id := animcore.Quat64{W: 1}
	for _, c := range []struct {
		method string
		a, b   animcore.Quat64
		want   float64
	}{
		{RBFDistanceQuaternion, id, twist, 1},
		{RBFDistanceSwing, id, twist, 0},
		{RBFDistanceSwing, id, swing, 0.5},
		{RBFDistanceSwing, twist, animrootmotion.QuatMul64(swing, twist), 0.5},
		{RBFDistanceTwist, id, twist, 1},
		{RBFDistanceTwist, id, swing, 0},
		{RBFDistanceTwist, animrootmotion.AxisQuat(0, 3), animrootmotion.AxisQuat(0, -3), 2*math.Pi - 6},
	} {
		if got := rbfAngle(c.a, c.b, c.method, 0); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s(%v, %v) = %v, want %v", c.method, c.a, c.b, got, c.want)
		}
	}
	// A swing driver ignores twist: twisting the arm in place adds nothing.
	src := strings.Replace(rbfTestYAML, "radius: 60", "radius: 60\n    distance: swing", 1)
	r := rbfTestResolve(t, rbfTestGLB(t), rbfTestDrivers(t, src)[0])
	if r.axes[0] != 0 {
		t.Errorf("auto twist axis %d, want x (towards Forearm)", r.axes[0])
	}
	for _, v := range r.outputsAt(rbfRot(0, 70)) {
		if math.Abs(v) > 1e-6 {
			t.Errorf("pure twist adds %v under swing distance", v)
		}
	}
}

func TestRBFNormalize(t *testing.T) {
	src := "- name: s\n  sources: [UpperArm]\n  radius: 200\n  normalize: true\n  outputs: [Body/morph:up]\n  poses:\n    - {name: a, rotations: {UpperArm: [0, 0, 40]}, values: [1]}\n    - {name: b, rotations: {UpperArm: [0, 0, 80]}, values: [1]}\n"
	r := rbfTestResolve(t, rbfTestGLB(t), rbfTestDrivers(t, src)[0])
	for deg := 0.0; deg <= 180; deg += 5 {
		w := r.Weights(rbfRot(2, deg))
		var sum float64
		for _, x := range w {
			sum += x
		}
		if sum > 1+1e-9 {
			t.Errorf("%v degrees: weights sum to %v above 1", deg, sum)
		}
	}
	if e := r.targetError(); e > 1e-6 {
		t.Errorf("normalised target error %g", e)
	}
}

func TestRBFBakeOntoClip(t *testing.T) {
	glb := rbfTestGLB(t)
	rbfs := rbfTestDrivers(t, rbfTestYAML)
	r := rbfTestResolve(t, glb, rbfs[0])
	var outs [2][]byte
	for i := range outs {
		out, rep, err := ApplyDrivers(glb, DriverOptions{Clip: "raise", RBF: rbfs})
		if err != nil {
			t.Fatal(err)
		}
		outs[i] = out
		if len(rep.RBF) != 1 || rep.RBF[0].Poses != 3 || rep.RBF[0].Radius != 60 || rep.RBF[0].TargetError > 1e-6 || rep.Frames != 5 {
			t.Fatalf("report %+v", rep)
		}
		if o := rep.RBF[0].Outputs[0]; o.Channel != "morph:up" || o.Min != 0 || math.Abs(o.Max-1) > 1e-6 {
			t.Errorf("up range %+v", o)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two bakes differ")
	}
	weights := drvChannelOf(t, outs[0], 3, gltf.PathWeights)
	helper := drvChannelOf(t, outs[0], 4, gltf.PathTranslation)
	if len(weights.Times) != 5 || len(helper.Times) != 5 {
		t.Fatalf("%d weight keys and %d helper keys, want 5", len(weights.Times), len(helper.Times))
	}
	for k := range 5 {
		want := r.outputsAt(rbfRot(2, 22.5*float64(k)))
		if up, fwd := float64(weights.Values[2*k]), float64(weights.Values[2*k+1]); math.Abs(up-want[0]) > 1e-6 || math.Abs(fwd-want[1]) > 1e-6 {
			t.Errorf("key %d: weights %v, %v, want %v, %v", k, up, fwd, want[0], want[1])
		}
		if y := float64(helper.Values[3*k+1]); math.Abs(y-(1.4+want[2])) > 1e-6 || helper.Values[3*k] != 0.2 {
			t.Errorf("key %d: helper %v, want y %v", k, helper.Values[3*k:3*k+3], 1.4+want[2])
		}
	}
	if up := weights.Values[8]; math.Abs(float64(up)-1) > 1e-6 {
		t.Errorf("up at the raised key = %v, want 1", up)
	}
	if up := weights.Values[0]; math.Abs(float64(up)) > 1e-6 {
		t.Errorf("up at rest = %v", up)
	}
}

func TestRBFExportRoundTripAndPoseClips(t *testing.T) {
	glb := rbfTestGLB(t)
	rbfs := rbfTestDrivers(t, rbfTestYAML)
	stored, exp, err := ExportRBF(glb, rbfs)
	if err != nil {
		t.Fatal(err)
	}
	if len(exp.Solvers) != 1 {
		t.Fatalf("%d solvers", len(exp.Solvers))
	}
	s := exp.Solvers[0]
	if s.Sources[0].Node.Name != "UpperArm" || s.Sources[0].TwistAxis != "x" || s.Kernel != "gaussian" || s.Radius != 60 || len(s.Poses) != 3 || len(s.Coefficients) != 3 {
		t.Errorf("solver %+v", s)
	}
	if u := s.Unreal; u.PoseAsset != "PA_shoulder" || u.PosesClip != "rbf_shoulder_poses" || !slices.Equal(u.SourceBones, []string{"UpperArm"}) || u.DistanceMethod != "Quaternion" || u.TwistAxis != "BA_X" || u.SolverType != "Interpolative" || u.NormalizeMethod != "NoNormalization" {
		t.Errorf("unreal %+v", u)
	}
	if e := s.Poses[1].Euler[0]; e != [3]float64{0, 0, 90} {
		t.Errorf("up euler %v", e)
	}
	// An engine evaluates the stored coefficients directly: at each target it gets the target's values back.
	for _, p := range s.Poses {
		q := animcore.Quat64{X: p.Rotations[0][0], Y: p.Rotations[0][1], Z: p.Rotations[0][2], W: p.Rotations[0][3]}
		k := make([]float64, len(s.Poses))
		for j, pj := range s.Poses {
			qj := animcore.Quat64{X: pj.Rotations[0][0], Y: pj.Rotations[0][1], Z: pj.Rotations[0][2], W: pj.Rotations[0][3]}
			d := rbfAngle(q, qj, s.Distance, 0) / (s.Radius * math.Pi / 180)
			k[j] = math.Exp(-d * d)
		}
		for o := range s.Outputs {
			var v float64
			for a, row := range s.Coefficients {
				for b, c := range row {
					v += c * k[b] * s.Poses[a].Values[o]
				}
			}
			if math.Abs(v-p.Values[o]) > 1e-6 {
				t.Errorf("stored pose %s output %d = %v, want %v", p.Name, o, v, p.Values[o])
			}
		}
	}

	// The stored drivers sit on UpperArm, read back and bake the same clip as the YAML.
	doc, _ := gltf.Load(stored, nil)
	var extras map[string]json.RawMessage
	if err := json.Unmarshal(doc.Nodes[1].Extras, &extras); err != nil || extras[RBFExtrasKey] == nil {
		t.Fatalf("UpperArm extras %s (%v)", doc.Nodes[1].Extras, err)
	}
	back, err := ReadRBF(stored)
	if err != nil || len(back) != 1 {
		t.Fatalf("read back %v (%v)", back, err)
	}
	a, _, err := ApplyDrivers(stored, DriverOptions{Clip: "raise", RBF: back})
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := ApplyDrivers(glb, DriverOptions{Clip: "raise", RBF: rbfs})
	wa, wb := drvChannelOf(t, a, 3, gltf.PathWeights), drvChannelOf(t, b, 3, gltf.PathWeights)
	for k := range wb.Values {
		if math.Abs(float64(wa.Values[k]-wb.Values[k])) > 1e-6 {
			t.Fatalf("stored bake %v, YAML bake %v", wa.Values, wb.Values)
		}
	}
	// Exporting again replaces the solver of the same name and storing plain drivers keeps it.
	again, exp2, err := ExportRBF(stored, rbfs)
	if err != nil || len(exp2.Solvers) != 1 {
		t.Fatalf("re-export: %d solvers (%v)", len(exp2.Solvers), err)
	}
	withDrivers, _, err := animrootmotion.ExportDrivers(again, drvRules(t, "Helper/loc_x = 1"))
	if err != nil {
		t.Fatal(err)
	}
	if kept, err := ReadRBF(withDrivers); err != nil || len(kept) != 1 {
		t.Errorf("kiln_rbf after storing drivers: %d (%v)", len(kept), err)
	}

	// The poses clip holds pose i at frame i: the sources at the pose and the outputs at rest plus its values.
	withClips, names, err := AddRBFPoseClips(glb, rbfs)
	if err != nil || !slices.Equal(names, []string{"rbf_shoulder_poses"}) {
		t.Fatalf("pose clips %v (%v)", names, err)
	}
	cdoc, _ := gltf.Load(withClips, nil)
	if len(cdoc.Animations) != 3 || cdoc.Animations[2].Name != "rbf_shoulder_poses" {
		t.Fatalf("clips %v", animcore.AvailableClipNames(cdoc))
	}
	for _, ch := range cdoc.Animations[2].Channels {
		if ch.Interpolation != gltf.InterpolationStep || len(ch.Times) != 3 || math.Abs(float64(ch.Times[2])-2.0/RBFPoseClipFPS) > 1e-6 {
			t.Errorf("channel %d/%s: %s at %v", ch.TargetNode, ch.Path, ch.Interpolation, ch.Times)
		}
		if ch.TargetNode == 3 && !slices.Equal(ch.Values, []float32{0, 0, 1, 0, 0, 1}) {
			t.Errorf("pose weights %v", ch.Values)
		}
		if ch.TargetNode == 1 {
			if q := animcore.ReadQuat64(ch.Values, 1); rbfAngle(q, animrootmotion.AxisQuat(2, math.Pi/2), RBFDistanceQuaternion, 0) > 1e-6 {
				t.Errorf("up pose rotation %v", q)
			}
		}
	}
	if again, names2, err := AddRBFPoseClips(withClips, rbfs); err != nil || len(names2) != 1 {
		t.Errorf("re-adding: %v", err)
	} else if d, _ := gltf.Load(again, nil); len(d.Animations) != 3 {
		t.Errorf("re-adding the poses clip left %d clips", len(d.Animations))
	}

	script := string(RBFUnrealScript(exp))
	if strings.Contains(script, "__SOLVERS__") || !strings.Contains(script, `"poseAsset": "PA_shoulder"`) || !strings.Contains(script, `"rest"`) {
		t.Errorf("unreal script solvers missing:\n%s", script)
	}
}

func TestRBFErrors(t *testing.T) {
	glb := rbfTestGLB(t)
	for _, src := range []string{
		"[]",
		"- {name: s, sources: [], outputs: [Body/morph:up], poses: [{values: [1]}]}",
		"- {name: 'a b', sources: [UpperArm], outputs: [Body/morph:up], poses: [{values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{values: [1, 2]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/rot_w], poses: [{values: [1]}]}",
		"- {name: s, sources: [UpperArm], distance: euclid, outputs: [Body/morph:up], poses: [{values: [1]}]}",
		"- {name: s, sources: [UpperArm], radius: -1, outputs: [Body/morph:up], poses: [{values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{time: 1, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{name: a, values: [1]}, {name: a, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], bogus: 1, poses: [{values: [1]}]}",
	} {
		if _, err := ParseRBFYAML([]byte(src)); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
	for _, src := range []string{
		"- {name: s, sources: [Nope], outputs: [Body/morph:up], poses: [{rotations: {UpperArm: [0, 0, 90]}, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:nope], poses: [{rotations: {UpperArm: [0, 0, 90]}, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{rotations: {Forearm: [0, 0, 90]}, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{rotations: {UpperArm: [0, 0, 90]}, values: [1]}, {clip: raise, time: 2, values: [0]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{clip: walk, values: [1]}]}",
		"- {name: s, sources: [UpperArm], outputs: [Body/morph:up], poses: [{clip: raise, time: 5, values: [1]}]}",
	} {
		if _, _, err := ApplyDrivers(glb, DriverOptions{RBF: rbfTestDrivers(t, src)}); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}
