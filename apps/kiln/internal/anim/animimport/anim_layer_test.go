package animimport

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func ablnRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

// ablnMakeTwoClipGLB builds a valid rigged-style GLB with 2 named bone nodes ("Leg_L" at node 0,
// "Arm_R" at node 1) and 2 animation clips ("idle" of duration 1.0s and "walk" of duration 1.0s),
// each having translation and quaternion rotation channels on both bones.
func ablnMakeTwoClipGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0, 1}, "SCALAR", 1, true)

	// Clip A ("idle"): constant pose for easy exact verification.
	// Leg_L: trans=(0, 0, 0), rotY=0 deg
	// Arm_R: trans=(0, 1, 0), rotY=0 deg
	q0 := ablnRotY(0)
	idleLegT := addFloatAcc([]float32{0, 0, 0, 0, 0, 0}, "VEC3", 3, false)
	idleLegR := addFloatAcc([]float32{q0[0], q0[1], q0[2], q0[3], q0[0], q0[1], q0[2], q0[3]}, "VEC4", 4, false)
	idleArmT := addFloatAcc([]float32{0, 1, 0, 0, 1, 0}, "VEC3", 3, false)
	idleArmR := addFloatAcc([]float32{q0[0], q0[1], q0[2], q0[3], q0[0], q0[1], q0[2], q0[3]}, "VEC4", 4, false)

	// Clip B ("walk"): constant distinct pose.
	// Leg_L: trans=(2, 0, 0), rotY=90 deg
	// Arm_R: trans=(0, 3, 0), rotY=90 deg
	q90 := ablnRotY(90)
	walkLegT := addFloatAcc([]float32{2, 0, 0, 2, 0, 0}, "VEC3", 3, false)
	walkLegR := addFloatAcc([]float32{q90[0], q90[1], q90[2], q90[3], q90[0], q90[1], q90[2], q90[3]}, "VEC4", 4, false)
	walkArmT := addFloatAcc([]float32{0, 3, 0, 0, 3, 0}, "VEC3", 3, false)
	walkArmR := addFloatAcc([]float32{q90[0], q90[1], q90[2], q90[3], q90[0], q90[1], q90[2], q90[3]}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Leg_L", "mesh": 0, "children": []int{1}},
			{"name": "Arm_R"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": idleLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": idleArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": walkLegT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkLegR, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmT, "interpolation": "LINEAR"},
					{"input": tAcc, "output": walkArmR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	return out
}

// TestLayerMixesClips holds kiln clip layer, on a model without a skin, to what kiln animblend mixed: every node halfway between the clips at weight 0.5, and only the nodes a glob of the mask matches when there is one.
func TestLayerMixesClips(t *testing.T) {
	doc, err := gltf.Load(ablnMakeTwoClipGLB(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	// value returns a channel's value at the first and last frame, or the node's rest value of a path the clip does not key.
	value := func(an scenecore4.GLBNodeAnimation, node int, path gltf.TargetPath) [2][]float32 {
		rest := aaddRest(doc.Nodes[node], path)
		for _, ch := range an.Channels {
			if ch.Node == node && ch.Path == string(path) {
				return [2][]float32{ch.Values[:len(rest)], ch.Values[len(ch.Values)-len(rest):]}
			}
		}
		return [2][]float32{rest, rest}
	}
	q0, q45 := ablnRotY(0), ablnRotY(45)
	for _, tc := range []struct {
		mask string
		legT []float32
		legR [4]float32
	}{
		{"", []float32{1, 0, 0}, q45},
		{"arm*", []float32{0, 0, 0}, q0},
	} {
		an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "idle", Overlay: "walk", Weight: 0.5, Mask: tc.mask, Hold: true, BaseEventsOnly: true, FPS: 30})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Duration != 1 || rep.Frames != 31 {
			t.Errorf("mask %q: %g s of %d frames, want 1 s of 31", tc.mask, rep.Duration, rep.Frames)
		}
		for i := range 2 {
			if got := value(an, 0, gltf.PathTranslation)[i]; !aaddVec3Close(got, tc.legT, 1e-4) {
				t.Errorf("mask %q: Leg_L moves to %v, want %v", tc.mask, got, tc.legT)
			}
			if got := value(an, 0, gltf.PathRotation)[i]; !aaddQuatClose(got, tc.legR[:], 1e-4) {
				t.Errorf("mask %q: Leg_L turns to %v, want %v", tc.mask, got, tc.legR)
			}
			if got := value(an, 1, gltf.PathTranslation)[i]; !aaddVec3Close(got, []float32{0, 2, 0}, 1e-4) {
				t.Errorf("mask %q: Arm_R moves to %v, want (0,2,0)", tc.mask, got)
			}
			if got := value(an, 1, gltf.PathRotation)[i]; !aaddQuatClose(got, q45[:], 1e-4) {
				t.Errorf("mask %q: Arm_R turns to %v, want %v", tc.mask, got, q45)
			}
		}
	}
	for _, o := range []animcore.NLAOptions{
		{Base: "idle", Overlay: "walk", Weight: 1.5, FPS: 30},
		{Base: "idle", Overlay: "walk", Weight: 0.5, Mask: "tail*", FPS: 30},
		{Base: "idle", Overlay: "nope", Weight: 0.5, FPS: 30},
	} {
		if _, _, err := animrootmotion.LayerClips(doc, o); err == nil {
			t.Errorf("layer %+v did not fail", o)
		}
	}
}
