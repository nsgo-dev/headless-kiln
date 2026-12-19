package animimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// aloopBuildTestGLB constructs a rigged GLB with a "walk" clip that has a deliberate seam pop:
//   - Hips (node 0) translation drifts from (0, 0, 0) to (0.5, 0, 0) across [0, 1.0] (11 keyframes).
//   - Spine (node 1) rotation drifts around Y from 0 deg to 25 deg across [0, 1.0].
//   - Spine (node 1) scale drifts from (1, 1, 1) to (1.1, 1, 1).
//
// When extraClip is true, an untouched "idle" clip is also included.
func aloopBuildTestGLB(t *testing.T, extraClip bool) []byte {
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
	ibm := make([]float32, 2*16)
	for j := range 2 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	const numKeys = 11
	times := make([]float32, numKeys)
	hipsTrans := make([]float32, 0, numKeys*3)
	spineRot := make([]float32, 0, numKeys*4)
	spineScale := make([]float32, 0, numKeys*3)

	for k := range numKeys {
		u := float64(k) / float64(numKeys-1)
		times[k] = float32(u)

		// Translation drifts linearly from (0, 0, 0) to (0.5, 0, 0), with a small bob on Y that returns to 0.
		x := 0.5 * u
		y := 0.05 * math.Sin(2*math.Pi*u)
		hipsTrans = append(hipsTrans, float32(x), float32(y), 0)

		// Rotation drifts linearly around Y from 0 deg to 25 deg.
		rad := (25.0 * u) * math.Pi / 180.0
		spineRot = append(spineRot, 0, float32(math.Sin(rad/2)), 0, float32(math.Cos(rad/2)))

		// Scale drifts from (1,1,1) to (1.1,1,1).
		spineScale = append(spineScale, float32(1.0+0.1*u), 1, 1)
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(hipsTrans, "VEC3", 3, false)
	rotAcc := addFloatAcc(spineRot, "VEC4", 4, false)
	scaleAcc := addFloatAcc(spineScale, "VEC3", 3, false)

	animations := []map[string]any{
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
			},
		},
	}

	if extraClip {
		idleTimesAcc := addFloatAcc([]float32{0, 2.0}, "SCALAR", 1, true)
		idleTransAcc := addFloatAcc([]float32{0, 1, 0, 0, 1, 0}, "VEC3", 3, false)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": idleTimesAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		})
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 2}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "children": []int{1}},
			{"name": "Spine"},
			{"name": "BodyMesh", "mesh": 0, "skin": 0},
		},
		"skins": []map[string]any{
			{
				"name":                "Armature",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1},
			},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations":  animations,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func aloopFindChannel(a gltf.Animation, node int, path gltf.TargetPath) *gltf.AnimationChannel {
	for i := range a.Channels {
		if a.Channels[i].TargetNode == node && a.Channels[i].Path == path {
			return &a.Channels[i]
		}
	}
	return nil
}

func TestAnimLoopCheckReportsSeamPop(t *testing.T) {
	glb := aloopBuildTestGLB(t, true)

	rep, err := CheckAnimLoop(glb, AnimLoopOptions{Clip: "walk"})
	if err != nil {
		t.Fatalf("CheckAnimLoop: %v", err)
	}
	if rep.Clip != "walk" {
		t.Fatalf("clip = %q, want walk", rep.Clip)
	}
	if math.Abs(rep.DurationBefore-1.0) > 1e-4 {
		t.Fatalf("durationBefore = %v, want 1.0", rep.DurationBefore)
	}
	if rep.ChannelsProcessed != 3 {
		t.Fatalf("channelsProcessed = %d, want 3", rep.ChannelsProcessed)
	}
	if math.Abs(rep.MaxPosSeamErrBefore-0.5) > 1e-3 {
		t.Fatalf("maxPosSeamErrBefore = %v, want ~0.5", rep.MaxPosSeamErrBefore)
	}
	if math.Abs(rep.MaxRotSeamDegBefore-25.0) > 1e-2 {
		t.Fatalf("maxRotSeamDegBefore = %v, want ~25.0", rep.MaxRotSeamDegBefore)
	}
	if rep.IsSeamlessBefore {
		t.Fatal("expected IsSeamlessBefore == false for clip with seam pop")
	}
}

func TestAnimLoopCloseSeamlessAndPreservesEarlyFrames(t *testing.T) {
	glb := aloopBuildTestGLB(t, true)
	origDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("load orig: %v", err)
	}

	outGLB, rep, err := CloseAnimLoop(glb, AnimLoopOptions{
		Clip:     "walk",
		BlendPct: 0.2,
	})
	if err != nil {
		t.Fatalf("CloseAnimLoop: %v", err)
	}
	if rep.MaxPosSeamErrAfter >= 1e-4 {
		t.Fatalf("maxPosSeamErrAfter = %g, want < 1e-4", rep.MaxPosSeamErrAfter)
	}
	if rep.MaxRotSeamDegAfter >= 1e-3 {
		t.Fatalf("maxRotSeamDegAfter = %g, want < 1e-3", rep.MaxRotSeamDegAfter)
	}
	if !rep.IsSeamlessAfter {
		t.Fatal("expected IsSeamlessAfter == true")
	}
	if math.Abs(rep.DurationAfter-1.0) > 1e-4 {
		t.Fatalf("durationAfter = %v, want 1.0", rep.DurationAfter)
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(outDoc.Meshes) != 1 || len(outDoc.Skins) != 1 || len(outDoc.Nodes) != 3 {
		t.Fatalf("meshes/skins/nodes not preserved: meshes=%d skins=%d nodes=%d",
			len(outDoc.Meshes), len(outDoc.Skins), len(outDoc.Nodes))
	}
	if len(outDoc.Animations) != 2 || outDoc.Animations[1].Name != "idle" {
		t.Fatalf("untouched idle clip not preserved: count=%d", len(outDoc.Animations))
	}

	// Early frames (t < 0.8*T) must be completely untouched.
	origWalk := origDoc.Animations[0]
	outWalk := outDoc.Animations[0]
	for _, sampleT := range []float32{0.0, 0.1, 0.25, 0.5, 0.7, 0.79} {
		for _, path := range []gltf.TargetPath{gltf.PathTranslation, gltf.PathRotation, gltf.PathScale} {
			node := 1
			if path == gltf.PathTranslation {
				node = 0
			}
			origCh := aloopFindChannel(origWalk, node, path)
			outCh := aloopFindChannel(outWalk, node, path)
			if origCh == nil || outCh == nil {
				t.Fatalf("missing channel node=%d path=%s", node, path)
			}
			vOrig := animcore.SampleOrigChannelFlat(*origCh, sampleT)
			vOut := animcore.SampleOrigChannelFlat(*outCh, sampleT)
			if path == gltf.PathRotation {
				deg := aloopQuatAngleDeg(aloopReadQuat(vOrig, 0), aloopReadQuat(vOut, 0))
				if deg > 1e-3 {
					t.Fatalf("t=%v rotation changed before blend window: diff=%v deg", sampleT, deg)
				}
			} else {
				for i := range vOrig {
					if math.Abs(float64(vOrig[i]-vOut[i])) > 1e-5 {
						t.Fatalf("t=%v path=%s comp=%d changed before blend window: got %v, want %v",
							sampleT, path, i, vOut[i], vOrig[i])
					}
				}
			}
		}
	}

	// Re-checking the output GLB must report seamless.
	checkRep, err := CheckAnimLoop(outGLB, AnimLoopOptions{Clip: "walk"})
	if err != nil {
		t.Fatalf("re-check output: %v", err)
	}
	if !checkRep.IsSeamlessBefore || checkRep.MaxPosSeamErrBefore >= 1e-4 || checkRep.MaxRotSeamDegBefore >= 1e-3 {
		t.Fatalf("output GLB not seamless on re-check: %+v", checkRep)
	}
}

func TestAnimLoopCyclesAndDeterminism(t *testing.T) {
	glb := aloopBuildTestGLB(t, true)
	opts := AnimLoopOptions{
		Clip:     "walk",
		BlendPct: 0.2,
		Cycles:   3,
	}

	out1, rep, err := CloseAnimLoop(glb, opts)
	if err != nil {
		t.Fatalf("CloseAnimLoop cycles=3: %v", err)
	}
	if rep.Cycles != 3 {
		t.Fatalf("cycles = %d, want 3", rep.Cycles)
	}
	if math.Abs(rep.DurationAfter-3.0) > 1e-4 {
		t.Fatalf("durationAfter = %v, want 3.0", rep.DurationAfter)
	}
	if rep.MaxPosSeamErrAfter >= 1e-4 || rep.MaxRotSeamDegAfter >= 1e-3 {
		t.Fatalf("repeated loop not seamless: pos=%g rot=%g", rep.MaxPosSeamErrAfter, rep.MaxRotSeamDegAfter)
	}

	// Verify strictly increasing timestamps (no duplicate seam timestamps) and identical poses at t=0, 1, 2, 3.
	doc, err := gltf.Load(out1, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	walk := doc.Animations[0]
	for _, ch := range walk.Channels {
		for i := 1; i < len(ch.Times); i++ {
			if ch.Times[i] <= ch.Times[i-1] {
				t.Fatalf("channel node=%d path=%s has non-increasing timestamps at %d: %v <= %v",
					ch.TargetNode, ch.Path, i, ch.Times[i], ch.Times[i-1])
			}
		}
		v0 := animcore.SampleOrigChannelFlat(ch, 0)
		for _, seamT := range []float32{1.0, 2.0, 3.0} {
			vs := animcore.SampleOrigChannelFlat(ch, seamT)
			if ch.Path == gltf.PathRotation {
				if deg := aloopQuatAngleDeg(aloopReadQuat(v0, 0), aloopReadQuat(vs, 0)); deg > 1e-3 {
					t.Fatalf("rotation mismatch at seam t=%v: %v deg", seamT, deg)
				}
			} else {
				for c := range v0 {
					if math.Abs(float64(v0[c]-vs[c])) > 1e-5 {
						t.Fatalf("path=%s comp=%d mismatch at seam t=%v: got %v, want %v", ch.Path, c, seamT, vs[c], v0[c])
					}
				}
			}
		}
	}

	// Byte determinism check.
	out2, _, err := CloseAnimLoop(glb, opts)
	if err != nil {
		t.Fatalf("CloseAnimLoop run 2: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("CloseAnimLoop is not byte-deterministic")
	}
}

func TestAnimLoopResampleFPS(t *testing.T) {
	glb := aloopBuildTestGLB(t, false)
	outGLB, rep, err := CloseAnimLoop(glb, AnimLoopOptions{
		BlendPct: 0.25,
		FPS:      30,
	})
	if err != nil {
		t.Fatalf("CloseAnimLoop fps=30: %v", err)
	}
	if !rep.IsSeamlessAfter || rep.MaxPosSeamErrAfter >= 1e-4 || rep.MaxRotSeamDegAfter >= 1e-3 {
		t.Fatalf("resampled loop not seamless: %+v", rep)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load resampled glb: %v", err)
	}
	if got := len(doc.Animations[0].Channels[0].Times); got != 31 {
		t.Fatalf("resampled keyframe count = %d, want 31 (0..30 at 30fps over 1s)", got)
	}
}

func TestAnimLoopErrors(t *testing.T) {
	glb := aloopBuildTestGLB(t, false)

	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{BlendPct: 0.01}); err == nil {
		t.Fatal("expected error for blend-pct < 0.05")
	}
	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{BlendPct: 0.8}); err == nil {
		t.Fatal("expected error for blend-pct > 0.5")
	}
	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{Cycles: -1}); err == nil {
		t.Fatal("expected error for cycles < 1")
	}
	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{FPS: -10}); err == nil {
		t.Fatal("expected error for fps < 0")
	}
	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
}
