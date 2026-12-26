package animimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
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

func ablnWriteTempGLB(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write temp glb %s: %v", p, err)
	}
	return p
}

func ablnAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func ablnAssertQuatDegY(t *testing.T, label string, got []float32, wantDegY, tolDeg float64) {
	t.Helper()
	if len(got) < 4 {
		t.Fatalf("%s: short quat %v", label, got)
	}
	half := wantDegY * math.Pi / 360.0
	want := ablnQuatNorm(ablnQuat{X: 0, Y: math.Sin(half), Z: 0, W: math.Cos(half)})
	g := ablnQuatNorm(ablnQuat{X: float64(got[0]), Y: float64(got[1]), Z: float64(got[2]), W: float64(got[3])})
	dot := math.Abs(g.X*want.X + g.Y*want.Y + g.Z*want.Z + g.W*want.W)
	if dot > 1 {
		dot = 1
	}
	errDeg := 2.0 * math.Acos(dot) * (180.0 / math.Pi)
	if errDeg > tolDeg {
		t.Fatalf("%s quat error = %.4f deg (got %v, want rotY %.2f deg)", label, errDeg, got[:4], wantDegY)
	}
}

func ablnFindChannel(t *testing.T, a gltf.Animation, node int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("channel node=%d path=%s not found in clip %q", node, path, a.Name)
	return gltf.AnimationChannel{}
}

func TestAnimBlendMixWeightHalf(t *testing.T) {
	dir := t.TempDir()
	inPath := ablnWriteTempGLB(t, dir, "char.glb", ablnMakeTwoClipGLB(t))
	outPath := filepath.Join(dir, "mix.glb")

	opts := DefaultAnimBlendOptions()
	opts.Weight = 0.5
	opts.FPS = 30.0

	rep, err := BlendAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("BlendAnimGLB mix: %v", err)
	}
	if rep.OutName != "idle_mix_walk" || rep.TotalAnimations != 3 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	ablnAssertNear(t, "mix duration", rep.Duration, 1.0, 1e-5)

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}

	blended := doc.Animations[2]
	legT := ablnFindChannel(t, blended, 0, gltf.PathTranslation)
	legR := ablnFindChannel(t, blended, 0, gltf.PathRotation)
	armT := ablnFindChannel(t, blended, 1, gltf.PathTranslation)
	armR := ablnFindChannel(t, blended, 1, gltf.PathRotation)

	for _, ts := range []float32{0.0, 0.5, 1.0} {
		ablnAssertNear(t, "mix legT.X", float64(animcore.SampleOrigChannelFlat(legT, ts)[0]), 1.0, 1e-4)
		ablnAssertNear(t, "mix armT.Y", float64(animcore.SampleOrigChannelFlat(armT, ts)[1]), 2.0, 1e-4)
		ablnAssertQuatDegY(t, "mix legR", animcore.SampleOrigChannelFlat(legR, ts), 45.0, 0.1)
		ablnAssertQuatDegY(t, "mix armR", animcore.SampleOrigChannelFlat(armR, ts), 45.0, 0.1)
	}
}

func TestAnimBlendMixMaskPrefix(t *testing.T) {
	dir := t.TempDir()
	inPath := ablnWriteTempGLB(t, dir, "char.glb", ablnMakeTwoClipGLB(t))
	outPath := filepath.Join(dir, "masked.glb")

	opts := DefaultAnimBlendOptions()
	opts.ClipA = "idle"
	opts.ClipB = "walk"
	opts.OutName = "upper_walk"
	opts.Weight = 0.5
	opts.MaskPrefixes = []string{"Arm*"}
	opts.FPS = 30.0

	rep, err := BlendAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("BlendAnimGLB masked mix: %v", err)
	}
	if rep.OutName != "upper_walk" || rep.TotalAnimations != 3 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}

	blended := doc.Animations[2]
	legT := ablnFindChannel(t, blended, 0, gltf.PathTranslation)
	legR := ablnFindChannel(t, blended, 0, gltf.PathRotation)
	armT := ablnFindChannel(t, blended, 1, gltf.PathTranslation)
	armR := ablnFindChannel(t, blended, 1, gltf.PathRotation)

	// Leg_L does NOT match "Arm" -> stays 100% clip A ("idle": trans=(0,0,0), rotY=0 deg).
	// Arm_R DOES match "Arm" -> blends 50% with clip B ("walk": trans=(0,2,0), rotY=45 deg).
	for _, ts := range []float32{0.0, 0.5, 1.0} {
		ablnAssertNear(t, "masked legT.X (100% A)", float64(animcore.SampleOrigChannelFlat(legT, ts)[0]), 0.0, 1e-5)
		ablnAssertQuatDegY(t, "masked legR (100% A)", animcore.SampleOrigChannelFlat(legR, ts), 0.0, 0.05)
		ablnAssertNear(t, "masked armT.Y (50% B)", float64(animcore.SampleOrigChannelFlat(armT, ts)[1]), 2.0, 1e-4)
		ablnAssertQuatDegY(t, "masked armR (50% B)", animcore.SampleOrigChannelFlat(armR, ts), 45.0, 0.1)
	}
}

func TestAnimBlendReplaceAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := ablnWriteTempGLB(t, dir, "char.glb", ablnMakeTwoClipGLB(t))
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := DefaultAnimBlendOptions()
	opts.FPS = 30.0

	if _, err := BlendAnimGLB(inPath, out1, opts); err != nil {
		t.Fatalf("first BlendAnimGLB: %v", err)
	}
	if _, err := BlendAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("second BlendAnimGLB: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB is not byte-deterministic (len %d vs %d)", len(b1), len(b2))
	}

	// Replace existing "walk" clip in place -> total animations stays 2.
	repOut := filepath.Join(dir, "replaced.glb")
	optsRep := DefaultAnimBlendOptions()
	optsRep.OutName = "walk"
	optsRep.Replace = true
	rep, err := BlendAnimGLB(inPath, repOut, optsRep)
	if err != nil {
		t.Fatalf("BlendAnimGLB replace: %v", err)
	}
	if rep.TotalAnimations != 2 {
		t.Fatalf("replace TotalAnimations = %d, want 2", rep.TotalAnimations)
	}
}

func TestAnimBlendErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := ablnWriteTempGLB(t, dir, "char.glb", ablnMakeTwoClipGLB(t))
	outPath := filepath.Join(dir, "err.glb")

	if _, err := BlendAnimGLB("", outPath, DefaultAnimBlendOptions()); err == nil {
		t.Error("expected error for empty input path")
	}
	if _, err := BlendAnimGLB(inPath, "", DefaultAnimBlendOptions()); err == nil {
		t.Error("expected error for empty output path")
	}
	badWeight := DefaultAnimBlendOptions()
	badWeight.Weight = 1.5
	if _, err := BlendAnimGLB(inPath, outPath, badWeight); err == nil {
		t.Error("expected error for weight > 1")
	}
	badFPS := DefaultAnimBlendOptions()
	badFPS.FPS = -10
	if _, err := BlendAnimGLB(inPath, outPath, badFPS); err == nil {
		t.Error("expected error for negative fps")
	}
	missingClip := DefaultAnimBlendOptions()
	missingClip.ClipA = "nonexistent"
	if _, err := BlendAnimGLB(inPath, outPath, missingClip); err == nil {
		t.Error("expected error for missing clip A")
	}
	missingClipB := DefaultAnimBlendOptions()
	missingClipB.ClipB = "nonexistent"
	if _, err := BlendAnimGLB(inPath, outPath, missingClipB); err == nil {
		t.Error("expected error for missing clip B")
	}
}
