package anim

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// drvTestGLB builds Root > UpperArm > Forearm, a Body mesh with morph targets fix and smile, a Wheel and an Anchor at the origin, and the clip "act": Forearm bends about z by 0, 45, 90, 135 and 180 degrees at 0, 0.5, 1, 1.5 and 2 s, Wheel moves from x 0 to 2, and smile goes from 0 to 1.
func drvTestGLB(t *testing.T) []byte {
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
			lo, hi := vals[0], vals[0]
			for _, v := range vals {
				lo, hi = min(lo, v), max(hi, v)
			}
			if typ == "VEC3" {
				acc["min"], acc["max"] = []float32{-1, -1, -1}, []float32{1, 1, 1}
			} else {
				acc["min"], acc["max"] = []float32{lo}, []float32{hi}
			}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	pos := add([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", true)
	t0 := add([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", false)
	t1 := add([]float32{0.1, 0, 0, 0.1, 0, 0, 0.1, 0, 0}, "VEC3", false)
	keys5 := add([]float32{0, 0.5, 1, 1.5, 2}, "SCALAR", true)
	var rot []float32
	for k := range 5 {
		h := float64(k) * math.Pi / 8
		rot = append(rot, 0, 0, float32(math.Sin(h)), float32(math.Cos(h)))
	}
	rotAcc := add(rot, "VEC4", false)
	keys2 := add([]float32{0, 2}, "SCALAR", true)
	wheel := add([]float32{0, 0, 0, 2, 0, 0}, "VEC3", false)
	weights := add([]float32{0, 0, 0, 1}, "SCALAR", false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 3, 4, 5}},
			{"name": "UpperArm", "translation": []float32{0, 1, 0}, "children": []int{2}},
			{"name": "Forearm", "translation": []float32{0, 1, 0}},
			{"name": "Body", "mesh": 0},
			{"name": "Wheel"},
			{"name": "Anchor"},
		},
		"meshes": []map[string]any{{
			"weights":    []float32{0, 0},
			"extras":     map[string]any{"targetNames": []string{"fix", "smile"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}, "targets": []map[string]int{{"POSITION": t0}, {"POSITION": t1}}}},
		}},
		"animations": []map[string]any{{
			"name": "act",
			"samplers": []map[string]any{
				{"input": keys5, "output": rotAcc, "interpolation": "LINEAR"},
				{"input": keys2, "output": wheel, "interpolation": "LINEAR"},
				{"input": keys2, "output": weights, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 2, "path": "rotation"}},
				{"sampler": 1, "target": map[string]any{"node": 4, "path": "translation"}},
				{"sampler": 2, "target": map[string]any{"node": 3, "path": "weights"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

func drvRules(t *testing.T, rules ...string) []Driver {
	t.Helper()
	var out []Driver
	for _, r := range rules {
		d, err := ParseDriverRule(r)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

// drvChannelOf returns the channel of node and path in the first clip of glb.
func drvChannelOf(t *testing.T, glb []byte, node int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("no %s channel on node %d", path, node)
	return gltf.AnimationChannel{}
}

func drvApply(t *testing.T, o DriverOptions) ([]byte, DriverReport) {
	t.Helper()
	out, rep, err := ApplyDrivers(drvTestGLB(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return out, rep
}

func TestDriverCorrectiveFromJointAngle(t *testing.T) {
	for _, bend := range []string{
		"bend = rotation_diff:UpperArm,Forearm",
		"bend = transform:Forearm/rot_z, space=local",
		"bend = transform:Forearm/rot_z, mode=swing_twist_z",
	} {
		out, rep := drvApply(t, DriverOptions{Clip: "act", Drivers: drvRules(t, "Body/morph:fix = clamp(bend / radians(90), 0, 1); "+bend)})
		ch := drvChannelOf(t, out, 3, gltf.PathWeights)
		want := []float64{0, 0.5, 1, 1, 1}
		if len(ch.Times) != 5 || rep.Frames != 5 {
			t.Fatalf("%s: %d keys, %d frames, want 5", bend, len(ch.Times), rep.Frames)
		}
		for k, w := range want {
			if fix, smile := ch.Values[2*k], ch.Values[2*k+1]; math.Abs(float64(fix)-w) > 1e-5 || math.Abs(float64(smile)-float64(k)/4) > 1e-5 {
				t.Errorf("%s: key %d weights = %v, %v, want %v, %v", bend, k, fix, smile, w, float64(k)/4)
			}
		}
		if o := rep.Outputs[0]; o.Min != 0 || o.Max != 1 {
			t.Errorf("%s: output range %v..%v", bend, o.Min, o.Max)
		}
	}
}

func TestDriverWheelFromDistance(t *testing.T) {
	out, _ := drvApply(t, DriverOptions{Drivers: drvRules(t, "Wheel/rot_z = -d / 0.5; d = distance:Wheel,Anchor"), FPS: 4})
	rot := drvChannelOf(t, out, 4, gltf.PathRotation)
	if len(rot.Times) != 9 {
		t.Fatalf("%d keys at 4 fps over 2 s, want 9", len(rot.Times))
	}
	for k, tm := range rot.Times {
		got := readQuat64(rot.Values, k)
		want := axisQuat(2, -float64(tm)/0.5)
		if math.Abs(math.Abs(got.dot(want))-1) > 1e-6 {
			t.Errorf("t=%v: rotation %+v, want %+v", tm, got, want)
		}
		if k > 0 && readQuat64(rot.Values, k-1).dot(got) < 0 {
			t.Errorf("t=%v: rotation leaves the hemisphere of the key before", tm)
		}
	}
	if tr := drvChannelOf(t, out, 4, gltf.PathTranslation); len(tr.Times) != 2 {
		t.Errorf("the undriven translation has %d keys, want its 2", len(tr.Times))
	}
}

func TestDriverCombiningTypes(t *testing.T) {
	// a is the Wheel's x (t), b the smile weight (t/2).
	vars := "; a = single_prop:Wheel/loc_x; b = single_prop:Body/morph:smile"
	for typ, scale := range map[string]float64{"average": 0.75, "sum": 1.5, "min": 0.5, "max": 1} {
		out, _ := drvApply(t, DriverOptions{Drivers: drvRules(t, "Anchor/loc_y = "+typ+vars)})
		ch := drvChannelOf(t, out, 5, gltf.PathTranslation)
		for k, tm := range ch.Times {
			if got, want := float64(ch.Values[3*k+1]), scale*float64(tm); math.Abs(got-want) > 1e-6 {
				t.Errorf("%s at t=%v: %v, want %v", typ, tm, got, want)
			}
		}
	}
}

func TestDriverYAMLChainsInOrder(t *testing.T) {
	src := `drivers:
  - target: {node: Body, channel: "morph:fix"}
    expression: clamp(bend / radians(90), 0, 1)
    variables:
      - {name: bend, type: rotation_diff, nodes: [UpperArm, Forearm]}
  - target: {node: Anchor, channel: rot_x, rotationMode: zyx}
    expression: fix * deg(20)
    variables:
      - {name: fix, type: single_prop, node: Body, channel: "morph:fix"}
`
	drivers, err := ParseDriverYAML([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := drvApply(t, DriverOptions{Drivers: drivers})
	ch := drvChannelOf(t, out, 5, gltf.PathRotation)
	for k, fix := range []float64{0, 0.5, 1, 1, 1} {
		if want := axisQuat(0, fix*math.Pi/9); math.Abs(math.Abs(readQuat64(ch.Values, k).dot(want))-1) > 1e-6 {
			t.Errorf("key %d: %v, want rot_x %v", k, readQuat64(ch.Values, k), fix*math.Pi/9)
		}
	}
}

func TestDriverErrors(t *testing.T) {
	for _, rule := range []string{
		"Body/morph:fix = bend * 2; angle = rotation_diff:UpperArm,Forearm",
		"Body/morph:fix = clamp(bend,; bend = rotation_diff:UpperArm,Forearm",
		"Body/morph:fix = sum",
		"Body/morph:fix = average + 1; a = single_prop:Wheel/loc_x",
		"Body/rot_w = 1",
		"Body/morph:fix = a; a = bogus:Wheel/loc_x",
		"Body/morph:fix = a; a = rotation_diff:UpperArm",
		"Body/morph:fix = a; a = transform:Wheel/rot_w",
		"Body/morph:fix = a; a = single_prop:Wheel/loc_q",
		"Body/morph:fix = a; a = single_prop:Wheel/loc_x; a = single_prop:Wheel/loc_y",
	} {
		if _, err := ParseDriverRule(rule); err == nil {
			t.Errorf("%s: no error", rule)
		}
	}
	for _, src := range []string{"", "drivers: []", "drivers:\n  - target: {node: A, channel: loc_x}\n    expression: 1\n    bogus: 2\n"} {
		if _, err := ParseDriverYAML([]byte(src)); err == nil {
			t.Errorf("%q: no error", src)
		}
	}
	glb := drvTestGLB(t)
	for rule, want := range map[string]string{
		"Nope/loc_x = 1":                                   `node "Nope" not found`,
		"Wheel/morph:fix = 1":                              "has no morph targets",
		"Body/morph:frown = 1":                             `no morph target "frown"`,
		"Wheel/loc_x = 1 / d; d = distance:Anchor,Anchor":  "division by zero",
		"Wheel/loc_x = a; a = single_prop:Missing/loc_x":   `node "Missing" not found`,
		"Wheel/loc_x = a; a = single_prop:Body/morph:nope": `no morph target "nope"`,
	} {
		_, _, err := ApplyDrivers(glb, DriverOptions{Drivers: drvRules(t, rule)})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", rule, err, want)
		}
	}
	if _, _, err := ApplyDrivers(glb, DriverOptions{Clip: "walk", Drivers: drvRules(t, "Wheel/loc_x = 1")}); err == nil {
		t.Error("a missing clip gives no error")
	}
}

func TestDriverDeterministic(t *testing.T) {
	o := DriverOptions{Drivers: drvRules(t,
		"Body/morph:fix = clamp(bend / radians(90), 0, 1); bend = rotation_diff:UpperArm,Forearm",
		"Wheel/rot_z = -d / 0.5; d = distance:Wheel,Anchor, space=local",
	), FPS: 30}
	a, _ := drvApply(t, o)
	b, _ := drvApply(t, o)
	if !bytes.Equal(a, b) {
		t.Error("two runs differ")
	}
}

func TestDriverEulerAndSwingTwist(t *testing.T) {
	for _, order := range DriverRotationModes[1:7] {
		for _, e := range [][3]float64{{0.3, -1.1, 2.4}, {-2.9, 0.2, 0.7}, {0.4, math.Pi / 2, -0.8}, {1, -math.Pi / 2, 0.5}} {
			q := eulerToQuat(e, order)
			back := eulerToQuat(quatToEuler(q, order), order)
			if math.Abs(math.Abs(q.dot(back))-1) > 1e-9 {
				t.Errorf("%s %v: round trip gives %v, want %v", order, e, back, q)
			}
		}
	}
	q := quatMul64(axisQuat(0, 0.3), axisQuat(1, 0.7))
	if tw := rotationChannel(q, "swing_twist_y", 1); math.Abs(tw-0.7) > 1e-9 {
		t.Errorf("twist = %v, want 0.7", tw)
	}
	if sw := rotationChannel(q, "swing_twist_y", 0); math.Abs(sw-0.3) > 1e-9 {
		t.Errorf("swing x = %v, want 0.3", sw)
	}
}
