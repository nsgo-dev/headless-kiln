package animcore

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func adrpBuildThreeClipGLB(t *testing.T, includeEmpty bool) []byte {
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

	// Put clip 0 accessors before mesh accessors to verify index remapping for meshes/skins.
	idleT := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	idleV := addFloatAcc([]float32{0, 0, 0, 0, 0.1, 0, 0, 0, 0}, "VEC3", 3, false)

	// Mesh position accessor in the middle.
	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	// Walk clip accessors (larger payload).
	walkTimes := make([]float32, 32)
	walkVals := make([]float32, 32*3)
	for i := range walkTimes {
		walkTimes[i] = float32(i) * 0.05
		walkVals[i*3] = float32(i) * 0.1
	}
	walkT := addFloatAcc(walkTimes, "SCALAR", 1, true)
	walkV := addFloatAcc(walkVals, "VEC3", 3, false)

	// Debug_TPose clip accessors (large payload so dropping strictly shrinks output).
	dbgTimes := make([]float32, 64)
	dbgVals := make([]float32, 64*4)
	for i := range dbgTimes {
		dbgTimes[i] = float32(i) * 0.05
		dbgVals[i*4+3] = 1
	}
	dbgT := addFloatAcc(dbgTimes, "SCALAR", 1, true)
	dbgV := addFloatAcc(dbgVals, "VEC4", 4, false)

	// Skin inverseBindMatrices after animations to verify skin accessor remapping.
	ibmAcc := addFloatAcc([]float32{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}, "MAT4", 16, false)

	animations := []map[string]any{
		{
			"name": "Idle",
			"samplers": []map[string]any{
				{"input": idleT, "output": idleV, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		},
		{
			"name": "Walk",
			"samplers": []map[string]any{
				{"input": walkT, "output": walkV, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		},
		{
			"name": "Debug_TPose",
			"samplers": []map[string]any{
				{"input": dbgT, "output": dbgV, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		},
	}

	if includeEmpty {
		zeroT := addFloatAcc([]float32{0}, "SCALAR", 1, true)
		zeroV := addFloatAcc([]float32{0, 0, 0}, "VEC3", 3, false)
		animations = append(animations,
			map[string]any{
				"name":     "Empty_NoChannels",
				"samplers": []map[string]any{},
				"channels": []map[string]any{},
			},
			map[string]any{
				"name": "Empty_ZeroDur",
				"samplers": []map[string]any{
					{"input": zeroT, "output": zeroV, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		)
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Spine"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "Rig",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{1},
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
	return PackAnimGLB(jb, bin)
}

func TestAnimDropGlobAndCompaction(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)
	opts := DefaultAnimDropOptions()
	opts.Drop = []string{"Debug_*"}

	out, rep, err := DropAnimClipsGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("DropAnimClipsGLBBytes failed: %v", err)
	}
	if rep.InputClips != 3 || rep.OutputClips != 2 || rep.DroppedCount != 1 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	if !slices.Equal(rep.KeptNames, []string{"Idle", "Walk"}) {
		t.Fatalf("KeptNames = %v, want [Idle Walk]", rep.KeptNames)
	}
	if !slices.Equal(rep.DroppedNames, []string{"Debug_TPose"}) {
		t.Fatalf("DroppedNames = %v, want [Debug_TPose]", rep.DroppedNames)
	}
	if rep.OutputBytes >= rep.InputBytes || rep.BytesSaved <= 0 {
		t.Fatalf("expected output to shrink: input=%d output=%d saved=%d", rep.InputBytes, rep.OutputBytes, rep.BytesSaved)
	}
	if rep.RemovedAccessors != 2 {
		t.Fatalf("RemovedAccessors = %d, want 2", rep.RemovedAccessors)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "Idle" || doc.Animations[1].Name != "Walk" {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 {
		t.Fatalf("meshes/skins lost: meshes=%d skins=%d", len(doc.Meshes), len(doc.Skins))
	}
}

func TestAnimDropKeepOnlyIdle(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)
	out, rep, err := DropAnimClipsGLBBytes(in, AnimDropOptions{
		Keep: []string{"Idle"},
	})
	if err != nil {
		t.Fatalf("DropAnimClipsGLBBytes failed: %v", err)
	}
	if rep.InputClips != 3 || rep.OutputClips != 1 || rep.DroppedCount != 2 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if !slices.Equal(rep.KeptNames, []string{"Idle"}) {
		t.Fatalf("KeptNames = %v, want [Idle]", rep.KeptNames)
	}
	if !slices.Equal(rep.DroppedNames, []string{"Walk", "Debug_TPose"}) {
		t.Fatalf("DroppedNames = %v, want [Walk Debug_TPose]", rep.DroppedNames)
	}
	if rep.RemovedAccessors != 4 {
		t.Fatalf("RemovedAccessors = %d, want 4", rep.RemovedAccessors)
	}
	if rep.OutputBytes >= rep.InputBytes {
		t.Fatalf("expected output to shrink: %d -> %d", rep.InputBytes, rep.OutputBytes)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "Idle" {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}
}

func TestAnimDropAll(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)
	out, rep, err := DropAnimClipsGLBBytes(in, AnimDropOptions{
		DropAll: true,
	})
	if err != nil {
		t.Fatalf("DropAnimClipsGLBBytes failed: %v", err)
	}
	if rep.InputClips != 3 || rep.OutputClips != 0 || rep.DroppedCount != 3 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.RemovedAccessors != 6 {
		t.Fatalf("RemovedAccessors = %d, want 6", rep.RemovedAccessors)
	}
	if rep.OutputBytes >= rep.InputBytes {
		t.Fatalf("expected output to shrink: %d -> %d", rep.InputBytes, rep.OutputBytes)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Animations) != 0 {
		t.Fatalf("expected 0 animations, got %d", len(doc.Animations))
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 {
		t.Fatalf("meshes/skins must remain intact: meshes=%d skins=%d", len(doc.Meshes), len(doc.Skins))
	}
}

func TestAnimDropByIndex(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)
	out, rep, err := DropAnimClipsGLBBytes(in, AnimDropOptions{
		Drop: []string{"1"},
	})
	if err != nil {
		t.Fatalf("DropAnimClipsGLBBytes failed: %v", err)
	}
	if !slices.Equal(rep.DroppedNames, []string{"Walk"}) {
		t.Fatalf("DroppedNames = %v, want [Walk]", rep.DroppedNames)
	}
	if !slices.Equal(rep.KeptNames, []string{"Idle", "Debug_TPose"}) {
		t.Fatalf("KeptNames = %v, want [Idle Debug_TPose]", rep.KeptNames)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "Idle" || doc.Animations[1].Name != "Debug_TPose" {
		t.Fatalf("unexpected animations: %+v", doc.Animations)
	}
}

func TestAnimDropEmpty(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, true)
	out, rep, err := DropAnimClipsGLBBytes(in, AnimDropOptions{
		DropEmpty: true,
	})
	if err != nil {
		t.Fatalf("DropAnimClipsGLBBytes failed: %v", err)
	}
	if rep.InputClips != 5 || rep.OutputClips != 3 || rep.DroppedCount != 2 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if !slices.Equal(rep.DroppedNames, []string{"Empty_NoChannels", "Empty_ZeroDur"}) {
		t.Fatalf("DroppedNames = %v", rep.DroppedNames)
	}
	if _, err := gltf.Load(out, nil); err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
}

func TestAnimDropDeterminismAndFileRoundTrip(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)
	opts := AnimDropOptions{Drop: []string{"Debug_*"}}

	out1, _, err := DropAnimClipsGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	out2, _, err := DropAnimClipsGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("DropAnimClipsGLBBytes is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "char_pruned.glb")
	if err := os.WriteFile(inPath, in, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := DropAnimClipsGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("DropAnimClipsGLB failed: %v", err)
	}
	if rep.OutputClips != 2 || rep.BytesSaved <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	disk, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(disk, out1) {
		t.Fatal("file round-trip bytes differ from in-memory bytes")
	}
}

func TestAnimDropInvalidOptions(t *testing.T) {
	in := adrpBuildThreeClipGLB(t, false)

	cases := []struct {
		name string
		opts AnimDropOptions
	}{
		{"neither set", AnimDropOptions{}},
		{"both drop and keep", AnimDropOptions{Drop: []string{"Idle"}, Keep: []string{"Walk"}}},
		{"drop-all with drop", AnimDropOptions{DropAll: true, Drop: []string{"Idle"}}},
		{"drop-all with keep", AnimDropOptions{DropAll: true, Keep: []string{"Idle"}}},
		{"invalid glob", AnimDropOptions{Drop: []string{"[unclosed"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := DropAnimClipsGLBBytes(in, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := DropAnimClipsGLB("", "out.glb", AnimDropOptions{DropAll: true}); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := DropAnimClipsGLB("in.glb", "", AnimDropOptions{DropAll: true}); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
