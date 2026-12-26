package animslice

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

func acncRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

// acncMakeThreeClipGLB builds a valid rigged-style GLB with 2 named nodes ("Root" at node 0,
// "Weapon" at node 1 with rest translation=(0,5,0), rest scale=(1,1,1)) and 3 clips:
//   - "idle"    (1.0s): Root trans=(0,0,0), rotY=0 deg
//   - "attack"  (0.8s): Root trans=(2,0,0), rotY=90 deg; Weapon trans=(0,7,0), scale=(2,2,2)
//   - "recover" (1.0s): Root trans=(4,0,0), rotY=180 deg
//
// "Weapon" is intentionally animated only in "attack" to test rest-pose fallback during crossfades.
func acncMakeThreeClipGLB(t *testing.T) []byte {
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
	t10Acc := addFloatAcc([]float32{0, 1.0}, "SCALAR", 1, true)
	t08Acc := addFloatAcc([]float32{0, 0.8}, "SCALAR", 1, true)

	q0 := acncRotY(0)
	q90 := acncRotY(90)
	q180 := acncRotY(180)

	idleRootT := addFloatAcc([]float32{0, 0, 0, 0, 0, 0}, "VEC3", 3, false)
	idleRootR := addFloatAcc([]float32{q0[0], q0[1], q0[2], q0[3], q0[0], q0[1], q0[2], q0[3]}, "VEC4", 4, false)

	atkRootT := addFloatAcc([]float32{2, 0, 0, 2, 0, 0}, "VEC3", 3, false)
	atkRootR := addFloatAcc([]float32{q90[0], q90[1], q90[2], q90[3], q90[0], q90[1], q90[2], q90[3]}, "VEC4", 4, false)
	atkWeapT := addFloatAcc([]float32{0, 7, 0, 0, 7, 0}, "VEC3", 3, false)
	atkWeapS := addFloatAcc([]float32{2, 2, 2, 2, 2, 2}, "VEC3", 3, false)

	recRootT := addFloatAcc([]float32{4, 0, 0, 4, 0, 0}, "VEC3", 3, false)
	recRootR := addFloatAcc([]float32{q180[0], q180[1], q180[2], q180[3], q180[0], q180[1], q180[2], q180[3]}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Weapon", "translation": []float32{0, 5, 0}, "scale": []float32{1, 1, 1}},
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
					{"input": t10Acc, "output": idleRootT, "interpolation": "LINEAR"},
					{"input": t10Acc, "output": idleRootR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": t08Acc, "output": atkRootT, "interpolation": "LINEAR"},
					{"input": t08Acc, "output": atkRootR, "interpolation": "LINEAR"},
					{"input": t08Acc, "output": atkWeapT, "interpolation": "LINEAR"},
					{"input": t08Acc, "output": atkWeapS, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "scale"}},
				},
			},
			{
				"name": "recover",
				"samplers": []map[string]any{
					{"input": t10Acc, "output": recRootT, "interpolation": "LINEAR"},
					{"input": t10Acc, "output": recRootR, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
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

func acncWriteTempGLB(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write temp glb %s: %v", p, err)
	}
	return p
}

func acncAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func acncAssertQuatDegY(t *testing.T, label string, got []float32, wantDegY, tolDeg float64) {
	t.Helper()
	if len(got) < 4 {
		t.Fatalf("%s: short quat %v", label, got)
	}
	half := wantDegY * math.Pi / 360.0
	want := acncQuatNorm(acncQuat{X: 0, Y: math.Sin(half), Z: 0, W: math.Cos(half)})
	g := acncQuatNorm(acncQuat{X: float64(got[0]), Y: float64(got[1]), Z: float64(got[2]), W: float64(got[3])})
	dot := math.Abs(g.X*want.X + g.Y*want.Y + g.Z*want.Z + g.W*want.W)
	if dot > 1 {
		dot = 1
	}
	errDeg := 2.0 * math.Acos(dot) * (180.0 / math.Pi)
	if errDeg > tolDeg {
		t.Fatalf("%s quat error = %.4f deg (got %v, want rotY %.2f deg)", label, errDeg, got[:4], wantDegY)
	}
}

func acncFindChannel(t *testing.T, a gltf.Animation, node int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("channel node=%d path=%s not found in clip %q", node, path, a.Name)
	return gltf.AnimationChannel{}
}

func TestAnimConcatThreeClipsCrossfade(t *testing.T) {
	dir := t.TempDir()
	inPath := acncWriteTempGLB(t, dir, "char.glb", acncMakeThreeClipGLB(t))
	outPath := filepath.Join(dir, "combo.glb")

	opts := DefaultAnimConcatOptions()
	opts.Clips = []string{"idle", "attack", "recover"}
	opts.OutName = "combo"
	opts.BlendSec = 0.2
	opts.FPS = 20.0

	rep, err := ConcatAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ConcatAnimGLB: %v", err)
	}

	// Timeline:
	//   idle:    [0.0, 1.0], blendIn=0.0
	//   attack:  [0.8, 1.6], blendIn=0.2  (overlap [0.8, 1.0], midpoint 0.9)
	//   recover: [1.4, 2.4], blendIn=0.2  (overlap [1.4, 1.6], midpoint 1.5)
	if rep.OutName != "combo" || rep.Channels != 4 || rep.TotalAnimations != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	acncAssertNear(t, "total duration", rep.Duration, 2.4, 1e-5)
	if rep.Frames != 49 { // round(2.4*20)+1 = 49
		t.Fatalf("rep.Frames = %d, want 49", rep.Frames)
	}
	if len(rep.Segments) != 3 {
		t.Fatalf("len(rep.Segments) = %d, want 3", len(rep.Segments))
	}
	acncAssertNear(t, "seg0.Start", rep.Segments[0].Start, 0.0, 1e-5)
	acncAssertNear(t, "seg0.End", rep.Segments[0].End, 1.0, 1e-5)
	acncAssertNear(t, "seg1.Start", rep.Segments[1].Start, 0.8, 1e-5)
	acncAssertNear(t, "seg1.End", rep.Segments[1].End, 1.6, 1e-5)
	acncAssertNear(t, "seg1.BlendIn", rep.Segments[1].BlendIn, 0.2, 1e-5)
	acncAssertNear(t, "seg2.Start", rep.Segments[2].Start, 1.4, 1e-5)
	acncAssertNear(t, "seg2.End", rep.Segments[2].End, 2.4, 1e-5)
	acncAssertNear(t, "seg2.BlendIn", rep.Segments[2].BlendIn, 0.2, 1e-5)

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 4 || doc.Animations[3].Name != "combo" {
		t.Fatalf("unexpected animations: len=%d", len(doc.Animations))
	}

	combo := doc.Animations[3]
	rootT := acncFindChannel(t, combo, 0, gltf.PathTranslation)
	rootR := acncFindChannel(t, combo, 0, gltf.PathRotation)
	weapT := acncFindChannel(t, combo, 1, gltf.PathTranslation)
	weapS := acncFindChannel(t, combo, 1, gltf.PathScale)

	// Pure idle (t=0.4): Root=(0,0,0) rotY=0; Weapon falls back to rest pose=(0,5,0) scale=(1,1,1).
	acncAssertNear(t, "idle rootT.X", float64(animcore.SampleOrigChannelFlat(rootT, 0.4)[0]), 0.0, 1e-5)
	acncAssertQuatDegY(t, "idle rootR", animcore.SampleOrigChannelFlat(rootR, 0.4), 0.0, 0.05)
	acncAssertNear(t, "idle weapT.Y (rest)", float64(animcore.SampleOrigChannelFlat(weapT, 0.4)[1]), 5.0, 1e-5)
	acncAssertNear(t, "idle weapS.X (rest)", float64(animcore.SampleOrigChannelFlat(weapS, 0.4)[0]), 1.0, 1e-5)

	// Midpoint of idle->attack crossfade (t=0.9, alpha=0.5):
	// Root trans=(1,0,0), rotY=45 deg; Weapon trans=(0,6,0), scale=(1.5,1.5,1.5).
	acncAssertNear(t, "mid1 rootT.X", float64(animcore.SampleOrigChannelFlat(rootT, 0.9)[0]), 1.0, 1e-4)
	acncAssertQuatDegY(t, "mid1 rootR", animcore.SampleOrigChannelFlat(rootR, 0.9), 45.0, 0.1)
	acncAssertNear(t, "mid1 weapT.Y", float64(animcore.SampleOrigChannelFlat(weapT, 0.9)[1]), 6.0, 1e-4)
	acncAssertNear(t, "mid1 weapS.X", float64(animcore.SampleOrigChannelFlat(weapS, 0.9)[0]), 1.5, 1e-4)

	// Pure attack (t=1.2): Root=(2,0,0), rotY=90 deg; Weapon=(0,7,0), scale=(2,2,2).
	acncAssertNear(t, "attack rootT.X", float64(animcore.SampleOrigChannelFlat(rootT, 1.2)[0]), 2.0, 1e-5)
	acncAssertQuatDegY(t, "attack rootR", animcore.SampleOrigChannelFlat(rootR, 1.2), 90.0, 0.05)
	acncAssertNear(t, "attack weapT.Y", float64(animcore.SampleOrigChannelFlat(weapT, 1.2)[1]), 7.0, 1e-5)
	acncAssertNear(t, "attack weapS.X", float64(animcore.SampleOrigChannelFlat(weapS, 1.2)[0]), 2.0, 1e-5)

	// Midpoint of attack->recover crossfade (t=1.5, alpha=0.5):
	// Root trans=(3,0,0), rotY=135 deg; Weapon returns halfway to rest: trans=(0,6,0), scale=(1.5,1.5,1.5).
	acncAssertNear(t, "mid2 rootT.X", float64(animcore.SampleOrigChannelFlat(rootT, 1.5)[0]), 3.0, 1e-4)
	acncAssertQuatDegY(t, "mid2 rootR", animcore.SampleOrigChannelFlat(rootR, 1.5), 135.0, 0.1)
	acncAssertNear(t, "mid2 weapT.Y", float64(animcore.SampleOrigChannelFlat(weapT, 1.5)[1]), 6.0, 1e-4)
	acncAssertNear(t, "mid2 weapS.X", float64(animcore.SampleOrigChannelFlat(weapS, 1.5)[0]), 1.5, 1e-4)

	// Pure recover end (t=2.4): Root=(4,0,0), rotY=180 deg; Weapon rest=(0,5,0), scale=(1,1,1).
	acncAssertNear(t, "recover rootT.X", float64(animcore.SampleOrigChannelFlat(rootT, 2.4)[0]), 4.0, 1e-5)
	acncAssertQuatDegY(t, "recover rootR", animcore.SampleOrigChannelFlat(rootR, 2.4), 180.0, 0.05)
	acncAssertNear(t, "recover weapT.Y", float64(animcore.SampleOrigChannelFlat(weapT, 2.4)[1]), 5.0, 1e-5)
	acncAssertNear(t, "recover weapS.X", float64(animcore.SampleOrigChannelFlat(weapS, 2.4)[0]), 1.0, 1e-5)
}

func TestAnimConcatRepeatClipsHardCutAndOnly(t *testing.T) {
	dir := t.TempDir()
	inPath := acncWriteTempGLB(t, dir, "char.glb", acncMakeThreeClipGLB(t))
	outPath := filepath.Join(dir, "hardcut.glb")

	// Repeat "idle" twice then "attack" with BlendSec=0 (hard cut), keeping only the montage.
	rep, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{
		Clips:    []string{"idle", "idle", "attack"},
		BlendSec: 0,
		FPS:      10.0,
		Only:     true,
	})
	if err != nil {
		t.Fatalf("ConcatAnimGLB hard cut: %v", err)
	}
	if rep.OutName != "montage" || rep.TotalAnimations != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	acncAssertNear(t, "hard cut duration", rep.Duration, 2.8, 1e-5)
	for i, seg := range rep.Segments {
		acncAssertNear(t, "blendIn", seg.BlendIn, 0.0, 1e-6)
		if i == 2 && seg.Clip != "attack" {
			t.Fatalf("seg 2 clip = %q, want attack", seg.Clip)
		}
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "montage" {
		t.Fatalf("expected 1 animation named montage, got %d", len(doc.Animations))
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 2 {
		t.Fatalf("expected meshes and nodes preserved, got meshes=%d nodes=%d", len(doc.Meshes), len(doc.Nodes))
	}

	rootT := acncFindChannel(t, doc.Animations[0], 0, gltf.PathTranslation)
	// Before hard cut at t=1.9 -> pure idle (0); at t=2.0 -> pure attack (2).
	acncAssertNear(t, "before cut", float64(animcore.SampleOrigChannelFlat(rootT, 1.9)[0]), 0.0, 1e-5)
	acncAssertNear(t, "at cut", float64(animcore.SampleOrigChannelFlat(rootT, 2.0)[0]), 2.0, 1e-5)
}

func TestAnimConcatDeterminismAndOverlapClamp(t *testing.T) {
	dir := t.TempDir()
	inPath := acncWriteTempGLB(t, dir, "char.glb", acncMakeThreeClipGLB(t))
	out1 := filepath.Join(dir, "det1.glb")
	out2 := filepath.Join(dir, "det2.glb")

	// BlendSec=0.6 exceeds half of attack (0.8s): first overlap=0.6, second clamped to 0.8-0.6=0.2.
	opts := AnimConcatOptions{
		Clips:    []string{"idle", "attack", "recover"},
		OutName:  "clamped",
		BlendSec: 0.6,
		FPS:      30.0,
	}
	rep1, err := ConcatAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("first ConcatAnimGLB: %v", err)
	}
	if _, err := ConcatAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("second ConcatAnimGLB: %v", err)
	}
	acncAssertNear(t, "seg1.BlendIn", rep1.Segments[1].BlendIn, 0.6, 1e-5)
	acncAssertNear(t, "seg2.BlendIn clamped", rep1.Segments[2].BlendIn, 0.2, 1e-5)
	acncAssertNear(t, "clamped total duration", rep1.Duration, 2.0, 1e-5)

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
}

func TestAnimConcatErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := acncWriteTempGLB(t, dir, "char.glb", acncMakeThreeClipGLB(t))
	outPath := filepath.Join(dir, "err.glb")

	if _, err := ConcatAnimGLB("", outPath, AnimConcatOptions{Clips: []string{"idle", "attack"}}); err == nil {
		t.Error("expected error for empty input path")
	}
	if _, err := ConcatAnimGLB(inPath, "", AnimConcatOptions{Clips: []string{"idle", "attack"}}); err == nil {
		t.Error("expected error for empty output path")
	}
	if _, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{Clips: []string{"idle"}}); err == nil {
		t.Error("expected error for fewer than 2 clips")
	}
	if _, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{Clips: []string{"idle", "missing"}}); err == nil {
		t.Error("expected error for missing clip")
	}
	if _, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{Clips: []string{"idle", "attack"}, BlendSec: -0.1}); err == nil {
		t.Error("expected error for negative blend-sec")
	}
	if _, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{Clips: []string{"idle", "attack"}, BlendSec: math.NaN()}); err == nil {
		t.Error("expected error for NaN blend-sec")
	}
	if _, err := ConcatAnimGLB(inPath, outPath, AnimConcatOptions{Clips: []string{"idle", "attack"}, FPS: -15}); err == nil {
		t.Error("expected error for negative fps")
	}
}
