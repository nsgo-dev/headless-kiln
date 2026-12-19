package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// afltWriteRigTestGLB builds a multi-clip GLB with a humanoid bone hierarchy, a mesh with 2 morph
// targets, and LINEAR + STEP + CUBICSPLINE channels across translation, rotation, scale, and weights.
//
// Hierarchy:
//
//	0: Root (mesh 0)
//	1: Hips (child of 0)
//	2: Spine (child of 1)
//	3: Chest (child of 2)
//	4: LeftArm (child of 3)
//	5: LeftHand (child of 4)
//	6: Head (child of 3)
//	7: Jaw (child of 6)
//	8: LeftLeg (child of 1)
//	9: LeftFoot (child of 8)
func afltWriteRigTestGLB(t *testing.T, path string) {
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
	morphDelta0 := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)
	morphDelta1 := addFloatAcc([]float32{0.1, 0, 0, 0.1, 0, 0, 0.1, 0, 0}, "VEC3", 3, false)

	timesAcc := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	transAcc := addFloatAcc([]float32{
		0, 0, 0,
		0, 0.2, 0,
		0, 0, 0,
	}, "VEC3", 3, false)
	rotAcc := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, 0.258819, 0, 0.965926,
		0, 0, 0, 1,
	}, "VEC4", 4, false)
	scaleAcc := addFloatAcc([]float32{
		1, 1, 1,
		1.1, 1.1, 1.1,
		1, 1, 1,
	}, "VEC3", 3, false)
	// CUBICSPLINE: 3 keys * 3 (in-tangent, value, out-tangent) * 3 floats = 27 floats.
	cubicTransAcc := addFloatAcc([]float32{
		0, 0, 0, 0, 0, 0, 0, 0.5, 0,
		0, 0.2, 0, 0, 0.4, 0, 0, -0.2, 0,
		0, -0.5, 0, 0, 0, 0, 0, 0, 0,
	}, "VEC3", 3, false)
	// Morph weights: 3 keys * 2 targets = 6 scalars.
	weightsAcc := addFloatAcc([]float32{
		0.0, 0.0,
		1.0, 0.5,
		0.0, 0.0,
	}, "SCALAR", 1, false)

	nodes := []map[string]any{
		{"name": "Root", "mesh": 0, "children": []int{1}},
		{"name": "Hips", "children": []int{2, 8}},
		{"name": "Spine", "children": []int{3}},
		{"name": "Chest", "children": []int{4, 6}},
		{"name": "LeftArm", "children": []int{5}},
		{"name": "LeftHand"},
		{"name": "Head", "children": []int{7}},
		{"name": "Jaw"},
		{"name": "LeftLeg", "children": []int{9}},
		{"name": "LeftFoot"},
	}

	// Clip 0 ("run"): 11 channels covering hierarchy, all 4 paths, and LINEAR + STEP + CUBICSPLINE.
	runSamplers := []map[string]any{
		{"input": timesAcc, "output": transAcc, "interpolation": "LINEAR"},           // 0: Hips translation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 1: Hips rotation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 2: Spine rotation
		{"input": timesAcc, "output": scaleAcc, "interpolation": "STEP"},             // 3: Chest scale (STEP)
		{"input": timesAcc, "output": cubicTransAcc, "interpolation": "CUBICSPLINE"}, // 4: LeftArm translation (CUBICSPLINE)
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 5: LeftHand rotation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 6: Head rotation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 7: Jaw rotation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 8: LeftLeg rotation
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},             // 9: LeftFoot rotation
		{"input": timesAcc, "output": weightsAcc, "interpolation": "LINEAR"},         // 10: Root weights
	}
	runChannels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
		{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
		{"sampler": 2, "target": map[string]any{"node": 2, "path": "rotation"}},
		{"sampler": 3, "target": map[string]any{"node": 3, "path": "scale"}},
		{"sampler": 4, "target": map[string]any{"node": 4, "path": "translation"}},
		{"sampler": 5, "target": map[string]any{"node": 5, "path": "rotation"}},
		{"sampler": 6, "target": map[string]any{"node": 6, "path": "rotation"}},
		{"sampler": 7, "target": map[string]any{"node": 7, "path": "rotation"}},
		{"sampler": 8, "target": map[string]any{"node": 8, "path": "rotation"}},
		{"sampler": 9, "target": map[string]any{"node": 9, "path": "rotation"}},
		{"sampler": 10, "target": map[string]any{"node": 0, "path": "weights"}},
	}

	// Clip 1 ("idle"): 2 channels (Hips rotation, Spine rotation).
	idleSamplers := []map[string]any{
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},
		{"input": timesAcc, "output": rotAcc, "interpolation": "LINEAR"},
	}
	idleChannels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
		{"sampler": 1, "target": map[string]any{"node": 2, "path": "rotation"}},
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": nodes,
		"meshes": []map[string]any{
			{
				"name":    "CharacterMesh",
				"weights": []float32{0, 0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": morphDelta0},
							{"POSITION": morphDelta1},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{"name": "run", "samplers": runSamplers, "channels": runChannels},
			{"name": "idle", "samplers": idleSamplers, "channels": idleChannels},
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
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnimFilterIncludeExcludeGlobs(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "upper.glb")
	afltWriteRigTestGLB(t, inPath)

	rep, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{
		Clip:    "run",
		Include: []string{"*spine*,*arm*,*hand*,*head*"},
		Exclude: []string{"*hand*"},
	})
	if err != nil {
		t.Fatalf("FilterAnimGLB failed: %v", err)
	}

	if rep.ClipsProcessed != 1 || rep.TotalAnimations != 2 {
		t.Fatalf("unexpected clip counts: processed=%d total=%d", rep.ClipsProcessed, rep.TotalAnimations)
	}
	cr := rep.Clips[0]
	if cr.OriginalChannels != 11 || cr.KeptChannels != 3 || cr.RemovedChannels != 8 {
		t.Fatalf("unexpected channel counts: %+v", cr)
	}
	wantNodes := []string{"Head", "LeftArm", "Spine"}
	if !slices.Equal(cr.KeptNodes, wantNodes) {
		t.Fatalf("keptNodes = %v, want %v", cr.KeptNodes, wantNodes)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 10 {
		t.Fatalf("expected 1 mesh and 10 nodes preserved, got meshes=%d nodes=%d", len(doc.Meshes), len(doc.Nodes))
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(doc.Animations))
	}
	if len(doc.Animations[0].Channels) != 3 {
		t.Fatalf("expected 3 channels in run, got %d", len(doc.Animations[0].Channels))
	}
	if len(doc.Animations[1].Channels) != 2 {
		t.Fatalf("expected untouched idle clip with 2 channels, got %d", len(doc.Animations[1].Channels))
	}
}

func TestAnimFilterDescendants(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "upper_no_head.glb")
	afltWriteRigTestGLB(t, inPath)

	// Spine + descendants = Spine, Chest, LeftArm, LeftHand, Head, Jaw (6 channels).
	// Excluding Head + descendants removes Head and Jaw -> 4 channels remain.
	rep, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{
		Clip:               "run",
		Include:            []string{"spine"},
		IncludeDescendants: true,
		Exclude:            []string{"hea?"},
		ExcludeDescendants: true,
	})
	if err != nil {
		t.Fatalf("FilterAnimGLB failed: %v", err)
	}

	cr := rep.Clips[0]
	wantNodes := []string{"Chest", "LeftArm", "LeftHand", "Spine"}
	if !slices.Equal(cr.KeptNodes, wantNodes) {
		t.Fatalf("keptNodes = %v, want %v", cr.KeptNodes, wantNodes)
	}
	if cr.KeptChannels != 4 || cr.RemovedChannels != 7 {
		t.Fatalf("unexpected channel counts: %+v", cr)
	}

	// Verify STEP and CUBICSPLINE interpolation modes are preserved.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	var sawStep, sawCubic bool
	for _, ch := range doc.Animations[0].Channels {
		switch doc.Nodes[ch.TargetNode].Name {
		case "Chest":
			if ch.Interpolation != gltf.InterpolationStep {
				t.Fatalf("Chest interpolation = %v, want STEP", ch.Interpolation)
			}
			sawStep = true
		case "LeftArm":
			if ch.Interpolation != gltf.InterpolationCubicSpline {
				t.Fatalf("LeftArm interpolation = %v, want CUBICSPLINE", ch.Interpolation)
			}
			if len(ch.Values) != 27 {
				t.Fatalf("LeftArm CUBICSPLINE values len = %d, want 27", len(ch.Values))
			}
			sawCubic = true
		}
	}
	if !sawStep || !sawCubic {
		t.Fatalf("expected STEP (%v) and CUBICSPLINE (%v) channels preserved", sawStep, sawCubic)
	}
}

func TestAnimFilterPaths(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outWeights := filepath.Join(dir, "facial.glb")
	outRot := filepath.Join(dir, "rot_only.glb")
	afltWriteRigTestGLB(t, inPath)

	// 1. Facial weights only.
	rep, err := FilterAnimGLB(inPath, outWeights, AnimFilterOptions{
		Clip:  "run",
		Paths: []string{"weights"},
	})
	if err != nil {
		t.Fatalf("weights filter failed: %v", err)
	}
	if rep.Clips[0].KeptChannels != 1 || !slices.Equal(rep.Clips[0].KeptNodes, []string{"Root"}) {
		t.Fatalf("unexpected weights report: %+v", rep.Clips[0])
	}

	// 2. Rotation only across all clips.
	repRot, err := FilterAnimGLB(inPath, outRot, AnimFilterOptions{
		Paths: []string{"rotation"},
	})
	if err != nil {
		t.Fatalf("rotation filter failed: %v", err)
	}
	if repRot.ClipsProcessed != 2 {
		t.Fatalf("expected 2 clips processed, got %d", repRot.ClipsProcessed)
	}
	// run has 7 rotation channels (Hips, Spine, LeftHand, Head, Jaw, LeftLeg, LeftFoot), idle has 2.
	if repRot.Clips[0].KeptChannels != 7 || repRot.Clips[1].KeptChannels != 2 {
		t.Fatalf("unexpected rotation kept channels: %+v", repRot.Clips)
	}

	// 3. Invalid path fails.
	_, err = FilterAnimGLB(inPath, outRot, AnimFilterOptions{
		Paths: []string{"position"},
	})
	if err == nil || !strings.Contains(err.Error(), "unknown animation path") {
		t.Fatalf("expected unknown animation path error, got %v", err)
	}
}

func TestAnimFilterAppendAndName(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outAppend := filepath.Join(dir, "append.glb")
	outDefaultName := filepath.Join(dir, "append_default.glb")
	afltWriteRigTestGLB(t, inPath)

	rep, err := FilterAnimGLB(inPath, outAppend, AnimFilterOptions{
		Clip:               "run",
		Name:               "run_upper",
		Include:            []string{"Spine"},
		IncludeDescendants: true,
		Append:             true,
	})
	if err != nil {
		t.Fatalf("append filter failed: %v", err)
	}
	if rep.TotalAnimations != 3 {
		t.Fatalf("expected 3 total animations (2 orig + 1 appended), got %d", rep.TotalAnimations)
	}
	if rep.Clips[0].OutputClip != "run_upper" {
		t.Fatalf("outputClip = %q, want run_upper", rep.Clips[0].OutputClip)
	}

	outBytes, err := os.ReadFile(outAppend)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Animations[0].Name != "run" || len(doc.Animations[0].Channels) != 11 {
		t.Fatalf("original run clip mutated: name=%q channels=%d", doc.Animations[0].Name, len(doc.Animations[0].Channels))
	}
	if doc.Animations[2].Name != "run_upper" || len(doc.Animations[2].Channels) != 6 {
		t.Fatalf("appended clip unexpected: name=%q channels=%d", doc.Animations[2].Name, len(doc.Animations[2].Channels))
	}

	// Default <orig>_filtered suffix when Append is true and Name is omitted.
	repDef, err := FilterAnimGLB(inPath, outDefaultName, AnimFilterOptions{
		Clip:    "run",
		Include: []string{"Spine"},
		Append:  true,
	})
	if err != nil {
		t.Fatalf("append default name failed: %v", err)
	}
	if repDef.Clips[0].OutputClip != "run_filtered" {
		t.Fatalf("outputClip = %q, want run_filtered", repDef.Clips[0].OutputClip)
	}

	// -name with multiple clips and no -clip should error.
	_, err = FilterAnimGLB(inPath, outAppend, AnimFilterOptions{
		Name: "custom",
	})
	if err == nil || !strings.Contains(err.Error(), "-name requires -clip") {
		t.Fatalf("expected -name requires -clip error, got %v", err)
	}
}

func TestAnimFilterEmptyGuard(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "empty.glb")
	afltWriteRigTestGLB(t, inPath)

	_, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{
		Clip:    "run",
		Include: []string{"NonExistentBone*"},
	})
	if err == nil || !strings.Contains(err.Error(), "0 channels") {
		t.Fatalf("expected 0-channel error, got %v", err)
	}

	rep, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{
		Clip:       "run",
		Include:    []string{"NonExistentBone*"},
		AllowEmpty: true,
	})
	if err != nil {
		t.Fatalf("AllowEmpty should succeed, got %v", err)
	}
	if rep.Clips[0].KeptChannels != 0 || len(rep.Clips[0].KeptNodes) != 0 {
		t.Fatalf("expected 0 kept channels and nodes, got %+v", rep.Clips[0])
	}
}

func TestAnimFilterDeterministic(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	afltWriteRigTestGLB(t, inPath)

	opts := AnimFilterOptions{
		Clip:               "run",
		Include:            []string{"Spine"},
		IncludeDescendants: true,
		Exclude:            []string{"Jaw"},
		Paths:              []string{"translation", "rotation", "scale"},
		Append:             true,
		Name:               "upper_body",
	}
	if _, err := FilterAnimGLB(inPath, outA, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := FilterAnimGLB(inPath, outB, opts); err != nil {
		t.Fatal(err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}
