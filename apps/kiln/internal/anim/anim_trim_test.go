package anim

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func atrmRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

// atrmMakeDeadAirGLB builds a valid GLB with 2 nodes ("Root" with mesh, "Weapon") and 3 clips:
//   - "attack" (2.0s):
//       Root translation (LINEAR): static (0,0,0) at t=0.0, 0.25, 0.5; moves to (1,0,0) at 1.0, (2,0,0) at 1.5; static (2,0,0) at 1.75, 2.0
//       Root rotation (LINEAR):    static rotY(0) at t=0.0, -rotY(0) (double-cover) at 0.25, rotY(0) at 0.5; rotY(90) at 1.0; rotY(180) at 1.5; static rotY(180) at 1.75, 2.0
//       Weapon scale (STEP):       static (1,1,1) at t=0.0, 0.5; (2,2,2) at 1.0, 1.5, 2.0
//   - "idle" (1.0s):
//       Root translation (LINEAR): completely static (0,0,0) at t=0.0, 0.5, 1.0
//   - "walk" (1.0s):
//       Root translation (LINEAR): (0,0,0) at t=0.0 -> (10,0,0) at t=1.0 (no dead air)
//       Root rotation (LINEAR):    rotY(0) at t=0.0 -> rotY(90) at t=1.0
func atrmMakeDeadAirGLB(t *testing.T) []byte {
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

	// "attack" clip accessors
	atkTimes := addFloatAcc([]float32{0.0, 0.25, 0.5, 1.0, 1.5, 1.75, 2.0}, "SCALAR", 1, true)
	atkTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 0, 0,
		0, 0, 0,
		1, 0, 0,
		2, 0, 0,
		2, 0, 0,
		2, 0, 0,
	}, "VEC3", 3, false)

	q0 := atrmRotY(0)
	q0Neg := [4]float32{-q0[0], -q0[1], -q0[2], -q0[3]}
	q90 := atrmRotY(90)
	q180 := atrmRotY(180)
	atkRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q0Neg[0], q0Neg[1], q0Neg[2], q0Neg[3],
		q0[0], q0[1], q0[2], q0[3],
		q90[0], q90[1], q90[2], q90[3],
		q180[0], q180[1], q180[2], q180[3],
		q180[0], q180[1], q180[2], q180[3],
		q180[0], q180[1], q180[2], q180[3],
	}, "VEC4", 4, false)

	atkScaleTimes := addFloatAcc([]float32{0.0, 0.5, 1.0, 1.5, 2.0}, "SCALAR", 1, true)
	atkScale := addFloatAcc([]float32{
		1, 1, 1,
		1, 1, 1,
		2, 2, 2,
		2, 2, 2,
		2, 2, 2,
	}, "VEC3", 3, false)

	// "idle" clip accessors (completely static)
	idleTimes := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{0, 0, 0, 0, 0, 0, 0, 0, 0}, "VEC3", 3, false)

	// "walk" clip accessors (active from 0 to 1)
	walkTimes := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{0, 0, 0, 10, 0, 0}, "VEC3", 3, false)
	walkRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q90[0], q90[1], q90[2], q90[3],
	}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Weapon", "translation": []float32{0, 1, 0}},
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
				"name": "attack",
				"samplers": []map[string]any{
					{"input": atkTimes, "output": atkTrans, "interpolation": "LINEAR"},
					{"input": atkTimes, "output": atkRot, "interpolation": "LINEAR"},
					{"input": atkScaleTimes, "output": atkScale, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimes, "output": idleTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
					{"input": walkTimes, "output": walkRot, "interpolation": "LINEAR"},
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

func TestAnimTrimAutoDeadAirAllClips(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Default options: Auto defaults to true, trims all clips.
	rep, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{})
	if err != nil {
		t.Fatalf("TrimAnimGLB: %v", err)
	}
	if !rep.Auto || rep.TotalAnimations != 3 || len(rep.Clips) != 3 || rep.TrimmedCount != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	atk := rep.Clips[0]
	if atk.Clip != "attack" {
		t.Fatalf("expected attack first, got %q", atk.Clip)
	}
	if math.Abs(atk.OriginalDuration-2.0) > 1e-5 ||
		math.Abs(atk.TrimStart-0.5) > 1e-5 ||
		math.Abs(atk.TrimEnd-1.5) > 1e-5 ||
		math.Abs(atk.NewDuration-1.0) > 1e-5 ||
		math.Abs(atk.HeadRemoved-0.5) > 1e-5 ||
		math.Abs(atk.TailRemoved-0.5) > 1e-5 ||
		!atk.Trimmed {
		t.Fatalf("unexpected attack trim metrics: %+v", atk)
	}
	// Before: 7 (trans) + 7 (rot) + 5 (scale) = 19. After: 3 + 3 + 3 = 9.
	if atk.KeyframesBefore != 19 || atk.KeyframesAfter != 9 {
		t.Fatalf("unexpected attack keyframes: before=%d after=%d", atk.KeyframesBefore, atk.KeyframesAfter)
	}

	// Static "idle" and active "walk" should remain untrimmed.
	if rep.Clips[1].Trimmed || rep.Clips[2].Trimmed {
		t.Fatalf("expected idle and walk untrimmed, got %+v, %+v", rep.Clips[1], rep.Clips[2])
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 2 || len(doc.Animations) != 3 {
		t.Fatalf("scene structure damaged: meshes=%d nodes=%d anims=%d", len(doc.Meshes), len(doc.Nodes), len(doc.Animations))
	}

	// Verify attack timestamps are rebased to [0, 0.5, 1.0] and STEP interpolation is preserved.
	atkAnim := doc.Animations[0]
	if len(atkAnim.Channels) != 3 {
		t.Fatalf("expected 3 channels in attack, got %d", len(atkAnim.Channels))
	}
	if atkAnim.Channels[0].Times[0] != 0 || math.Abs(float64(atkAnim.Channels[0].Times[len(atkAnim.Channels[0].Times)-1])-1.0) > 1e-5 {
		t.Fatalf("unexpected attack trans times: %v", atkAnim.Channels[0].Times)
	}
	if atkAnim.Channels[2].Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation preserved on scale channel, got %v", atkAnim.Channels[2].Interpolation)
	}
}

func TestAnimTrimAutoWithPadAndKeepOffset(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{
		Clip:       "attack",
		Auto:       true,
		Pad:        0.1,
		KeepOffset: true,
	})
	if err != nil {
		t.Fatalf("TrimAnimGLB: %v", err)
	}
	if len(rep.Clips) != 1 || rep.TotalAnimations != 3 {
		t.Fatalf("expected 1 reported clip and 3 total animations, got %+v", rep)
	}
	c := rep.Clips[0]
	if math.Abs(c.TrimStart-0.4) > 1e-5 || math.Abs(c.TrimEnd-1.6) > 1e-5 || math.Abs(c.NewDuration-1.2) > 1e-5 {
		t.Fatalf("unexpected padded trim: %+v", c)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	// With KeepOffset, first timestamp should be 0.4 and last should be 1.6.
	times := doc.Animations[0].Channels[0].Times
	if math.Abs(float64(times[0])-0.4) > 1e-5 || math.Abs(float64(times[len(times)-1])-1.6) > 1e-5 {
		t.Fatalf("expected offset timestamps [0.4..1.6], got %v", times)
	}
}

func TestAnimTrimExplicitCropInterpolatesBoundaries(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Crop "walk" (0..1s: trans 0->10, rotY 0->90) to [0.25, 0.75].
	rep, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{
		Clip:     "walk",
		HasStart: true,
		Start:    0.25,
		HasEnd:   true,
		End:      0.75,
	})
	if err != nil {
		t.Fatalf("TrimAnimGLB: %v", err)
	}
	if rep.Auto {
		t.Fatalf("expected Auto=false when explicit start/end given without Auto=true")
	}
	c := rep.Clips[0]
	if math.Abs(c.NewDuration-0.5) > 1e-5 || math.Abs(c.HeadRemoved-0.25) > 1e-5 || math.Abs(c.TailRemoved-0.25) > 1e-5 {
		t.Fatalf("unexpected crop report: %+v", c)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	walk := doc.Animations[2]
	// Translation at t=0 (orig 0.25) should be (2.5, 0, 0), at t=0.5 (orig 0.75) should be (7.5, 0, 0).
	tCh := walk.Channels[0]
	if math.Abs(float64(tCh.Values[0])-2.5) > 1e-4 || math.Abs(float64(tCh.Values[3])-7.5) > 1e-4 {
		t.Fatalf("unexpected interpolated translation boundary values: %v", tCh.Values)
	}
	// Rotation at t=0 (orig 0.25) should be rotY(22.5 deg), at t=0.5 (orig 0.75) should be rotY(67.5 deg).
	rCh := walk.Channels[1]
	wantStart := atrmRotY(22.5)
	wantEnd := atrmRotY(67.5)
	dotStart := math.Abs(float64(rCh.Values[0]*wantStart[0] + rCh.Values[1]*wantStart[1] + rCh.Values[2]*wantStart[2] + rCh.Values[3]*wantStart[3]))
	dotEnd := math.Abs(float64(rCh.Values[4]*wantEnd[0] + rCh.Values[5]*wantEnd[1] + rCh.Values[6]*wantEnd[2] + rCh.Values[7]*wantEnd[3]))
	if dotStart < 0.9999 || dotEnd < 0.9999 {
		t.Fatalf("unexpected SLERP rotation boundaries: dotStart=%f dotEnd=%f vals=%v", dotStart, dotEnd, rCh.Values)
	}
}

func TestAnimTrimCombinedExplicitAndAuto(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Explicit window [0.2, 1.8] combined with Auto=true on "attack" should trim dead air down to [0.5, 1.5].
	rep, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{
		Clip:         "attack",
		Auto:         true,
		AutoExplicit: true,
		HasStart:     true,
		Start:        0.2,
		HasEnd:       true,
		End:          1.8,
	})
	if err != nil {
		t.Fatalf("TrimAnimGLB: %v", err)
	}
	c := rep.Clips[0]
	if math.Abs(c.TrimStart-0.5) > 1e-5 || math.Abs(c.TrimEnd-1.5) > 1e-5 || math.Abs(c.NewDuration-1.0) > 1e-5 {
		t.Fatalf("unexpected combined trim: %+v", c)
	}
}

func TestAnimTrimNegativeEndMeansDuration(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{
		Clip:     "walk",
		HasStart: true,
		Start:    0.4,
		HasEnd:   true,
		End:      -1,
	})
	if err != nil {
		t.Fatalf("TrimAnimGLB: %v", err)
	}
	c := rep.Clips[0]
	if math.Abs(c.TrimStart-0.4) > 1e-5 || math.Abs(c.TrimEnd-1.0) > 1e-5 || math.Abs(c.NewDuration-0.6) > 1e-5 {
		t.Fatalf("unexpected negative-end trim: %+v", c)
	}
}

func TestAnimTrimDeterministic(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := TrimAnimGLB(inPath, outA, AnimTrimOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := TrimAnimGLB(inPath, outB, AnimTrimOptions{}); err != nil {
		t.Fatal(err)
	}
	bA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bA, bB) {
		t.Fatalf("output GLB is not deterministic (%d vs %d bytes)", len(bA), len(bB))
	}
}

func TestAnimTrimValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, atrmMakeDeadAirGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := TrimAnimGLB("", outPath, AnimTrimOptions{}); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := TrimAnimGLB(inPath, "", AnimTrimOptions{}); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{Pad: -0.1}); err == nil {
		t.Fatal("expected error for negative pad")
	}
	if _, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{PosEps: -1}); err == nil {
		t.Fatal("expected error for negative pos-eps")
	}
	if _, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{HasStart: true, Start: 0.8, HasEnd: true, End: 0.2}); err == nil {
		t.Fatal("expected error for end < start")
	}
	if _, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, err := TrimAnimGLB(inPath, outPath, AnimTrimOptions{Clip: "walk", HasStart: true, Start: 5.0}); err == nil {
		t.Fatal("expected error for start exceeding duration")
	}
}
