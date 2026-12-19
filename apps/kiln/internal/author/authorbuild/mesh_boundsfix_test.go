package authorbuild

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// mbfxBuildTestGLB constructs a minimal valid glTF 2.0 GLB containing:
// - accessor 0: POSITION (VEC3 float32) for primitive 0, box corners in [-1, 0, -2] .. [3, 4, 5]
// - accessor 1: POSITION (VEC3 float32) for primitive 1, points in [10, 20, 30] .. [12, 22, 32]
// - accessor 2: indices (SCALAR uint16) 0, 1, 2
// - accessor 3: animation input timestamps (SCALAR float32) [0.0, 0.5, 1.25]
// - accessor 4: animation output translations (VEC3 float32)
// Callers may mutate the raw JSON doc via mutate before packing to inject missing/stale bounds.
func mbfxBuildTestGLB(t *testing.T, mutate func(doc map[string]any)) []byte {
	t.Helper()

	var bin bytes.Buffer
	writeF32 := func(vals ...float32) (int, int) {
		off := bin.Len()
		for _, v := range vals {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
		return off, bin.Len() - off
	}
	writeU16 := func(vals ...uint16) (int, int) {
		off := bin.Len()
		for _, v := range vals {
			_ = binary.Write(&bin, binary.LittleEndian, v)
		}
		// Pad to 4-byte boundary for subsequent float32 views.
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		return off, len(vals) * 2
	}

	pos0Off, pos0Len := writeF32(
		-1, 0, -2,
		3, 0, -2,
		3, 4, 5,
	)
	pos1Off, pos1Len := writeF32(
		10, 20, 30,
		12, 20, 30,
		12, 22, 32,
	)
	idxOff, idxLen := writeU16(0, 1, 2)
	timeOff, timeLen := writeF32(0.0, 0.5, 1.25)
	transOff, transLen := writeF32(
		0, 0, 0,
		1, 2, 3,
		2, 4, 6,
	)
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	binBytes := bin.Bytes()

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"buffers": []any{
			map[string]any{"byteLength": len(binBytes)},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": pos0Off, "byteLength": pos0Len},
			map[string]any{"buffer": 0, "byteOffset": pos1Off, "byteLength": pos1Len},
			map[string]any{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen},
			map[string]any{"buffer": 0, "byteOffset": timeOff, "byteLength": timeLen},
			map[string]any{"buffer": 0, "byteOffset": transOff, "byteLength": transLen},
		},
		"accessors": []any{
			map[string]any{
				"bufferView":    0,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "VEC3",
				"min":           []float64{-1, 0, -2},
				"max":           []float64{3, 4, 5},
			},
			map[string]any{
				"bufferView":    1,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "VEC3",
				"min":           []float64{10, 20, 30},
				"max":           []float64{12, 22, 32},
			},
			map[string]any{
				"bufferView":    2,
				"componentType": mbfxCompUnsignedShort,
				"count":         3,
				"type":          "SCALAR",
			},
			map[string]any{
				"bufferView":    3,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "SCALAR",
				"min":           []float64{0.0},
				"max":           []float64{1.25},
			},
			map[string]any{
				"bufferView":    4,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "VEC3",
			},
		},
		"meshes": []any{
			map[string]any{
				"name": "box",
				"primitives": []any{
					map[string]any{
						"attributes": map[string]any{"POSITION": 0},
						"indices":    2,
					},
					map[string]any{
						"attributes": map[string]any{"POSITION": 1},
						"indices":    2,
					},
				},
			},
		},
		"nodes": []any{
			map[string]any{"name": "root", "mesh": 0},
		},
		"scenes": []any{
			map[string]any{"nodes": []any{0}},
		},
		"scene": 0,
		"animations": []any{
			map[string]any{
				"name": "slide",
				"samplers": []any{
					map[string]any{"input": 3, "output": 4, "interpolation": "LINEAR"},
				},
				"channels": []any{
					map[string]any{
						"sampler": 0,
						"target":  map[string]any{"node": 0, "path": "translation"},
					},
				},
			},
		},
	}

	if mutate != nil {
		mutate(doc)
	}

	rawJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test doc: %v", err)
	}
	var docMap map[string]json.RawMessage
	if err := json.Unmarshal(rawJSON, &docMap); err != nil {
		t.Fatalf("unmarshal test doc: %v", err)
	}
	glb, err := mbfxPackGLB(&mbfxGLBContainer{
		doc: docMap,
		extraChunks: []mbfxChunk{
			{ChunkType: mbfxChunkBIN, Data: binBytes},
		},
		binChunk: binBytes,
	})
	if err != nil {
		t.Fatalf("pack test glb: %v", err)
	}
	return glb
}

func mbfxExtractBINChunk(t *testing.T, glb []byte) []byte {
	t.Helper()
	c, err := mbfxUnpackGLB(glb)
	if err != nil {
		t.Fatalf("unpack glb: %v", err)
	}
	return c.binChunk
}

func TestMeshBoundsFixRepairAndLosslessBIN(t *testing.T) {
	corrupted := mbfxBuildTestGLB(t, func(doc map[string]any) {
		accs := doc["accessors"].([]any)
		// Accessor 0 (POSITION): stale max [99, 99, 99]
		acc0 := accs[0].(map[string]any)
		acc0["max"] = []float64{99, 99, 99}
		// Accessor 1 (POSITION): missing min
		acc1 := accs[1].(map[string]any)
		delete(acc1, "min")
		// Accessor 3 (ANIMATION_INPUT): stale max [5.0]
		acc3 := accs[3].(map[string]any)
		acc3["max"] = []float64{5.0}
	})
	origBIN := mbfxExtractBINChunk(t, corrupted)

	repaired, rep, err := FixMeshBoundsGLBBytes(corrupted, DefaultMeshBoundsFixOptions())
	if err != nil {
		t.Fatalf("FixMeshBoundsGLBBytes failed: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true after repair, got false")
	}
	if rep.TotalAccessors != 5 {
		t.Fatalf("TotalAccessors = %d, want 5", rep.TotalAccessors)
	}
	if rep.InspectedCount != 3 {
		t.Fatalf("InspectedCount = %d, want 3 (2 POSITION + 1 ANIMATION_INPUT)", rep.InspectedCount)
	}
	if rep.FixedCount != 3 {
		t.Fatalf("FixedCount = %d, want 3", rep.FixedCount)
	}
	if rep.MissingBefore != 1 {
		t.Fatalf("MissingBefore = %d, want 1", rep.MissingBefore)
	}
	if rep.StaleBefore != 2 {
		t.Fatalf("StaleBefore = %d, want 2", rep.StaleBefore)
	}
	if math.Abs(rep.MaxDrift-96) > 1e-5 {
		t.Fatalf("MaxDrift = %v, want 96", rep.MaxDrift)
	}

	// Verify BIN chunk is preserved byte-for-byte identically.
	repairedBIN := mbfxExtractBINChunk(t, repaired)
	if !bytes.Equal(origBIN, repairedBIN) {
		t.Fatalf("BIN chunk was modified! orig=%d bytes, repaired=%d bytes", len(origBIN), len(repairedBIN))
	}

	// Verify gltf.Load parses the repaired GLB cleanly.
	loaded, err := gltf.Load(repaired, nil)
	if err != nil {
		t.Fatalf("gltf.Load on repaired GLB failed: %v", err)
	}
	if len(loaded.Meshes) != 1 {
		t.Fatalf("loaded meshes = %d, want 1", len(loaded.Meshes))
	}

	// Verify exact bounds restored in repaired JSON.
	wantMin0 := []float64{-1, 0, -2}
	wantMax0 := []float64{3, 4, 5}
	wantMin1 := []float64{10, 20, 30}
	wantMax1 := []float64{12, 22, 32}
	wantMin3 := []float64{0}
	wantMax3 := []float64{1.25}
	if !reflect.DeepEqual(rep.Accessors[0].AfterMin, wantMin0) || !reflect.DeepEqual(rep.Accessors[0].AfterMax, wantMax0) {
		t.Fatalf("accessor 0 bounds = %v..%v, want %v..%v", rep.Accessors[0].AfterMin, rep.Accessors[0].AfterMax, wantMin0, wantMax0)
	}
	if !reflect.DeepEqual(rep.Accessors[1].AfterMin, wantMin1) || !reflect.DeepEqual(rep.Accessors[1].AfterMax, wantMax1) {
		t.Fatalf("accessor 1 bounds = %v..%v, want %v..%v", rep.Accessors[1].AfterMin, rep.Accessors[1].AfterMax, wantMin1, wantMax1)
	}
	if !reflect.DeepEqual(rep.Accessors[2].AfterMin, wantMin3) || !reflect.DeepEqual(rep.Accessors[2].AfterMax, wantMax3) {
		t.Fatalf("accessor 3 bounds = %v..%v, want %v..%v", rep.Accessors[2].AfterMin, rep.Accessors[2].AfterMax, wantMin3, wantMax3)
	}
}

func TestMeshBoundsFixPaddingOnlyPositions(t *testing.T) {
	src := mbfxBuildTestGLB(t, nil)
	opts := DefaultMeshBoundsFixOptions()
	opts.Pad = 0.5

	paddedGLB, rep, err := FixMeshBoundsGLBBytes(src, opts)
	if err != nil {
		t.Fatalf("FixMeshBoundsGLBBytes with pad failed: %v", err)
	}
	if rep.Pad != 0.5 {
		t.Fatalf("rep.Pad = %v, want 0.5", rep.Pad)
	}
	// Accessors 0 and 1 (POSITION) should be padded; accessor 3 (ANIMATION_INPUT) must remain unpadded.
	if rep.FixedCount != 2 {
		t.Fatalf("FixedCount = %d, want 2 (only POSITION accessors change with pad)", rep.FixedCount)
	}
	if !rep.Accessors[0].Padded || !rep.Accessors[1].Padded {
		t.Fatalf("expected POSITION accessors to be marked Padded=true")
	}
	if rep.Accessors[2].Padded {
		t.Fatalf("animation input accessor must NOT be padded")
	}
	wantMin0 := []float64{-1.5, -0.5, -2.5}
	wantMax0 := []float64{3.5, 4.5, 5.5}
	if !reflect.DeepEqual(rep.Accessors[0].AfterMin, wantMin0) || !reflect.DeepEqual(rep.Accessors[0].AfterMax, wantMax0) {
		t.Fatalf("padded accessor 0 = %v..%v, want %v..%v", rep.Accessors[0].AfterMin, rep.Accessors[0].AfterMax, wantMin0, wantMax0)
	}
	wantMin3 := []float64{0}
	wantMax3 := []float64{1.25}
	if !reflect.DeepEqual(rep.Accessors[2].AfterMin, wantMin3) || !reflect.DeepEqual(rep.Accessors[2].AfterMax, wantMax3) {
		t.Fatalf("animation input bounds = %v..%v, want %v..%v", rep.Accessors[2].AfterMin, rep.Accessors[2].AfterMax, wantMin3, wantMax3)
	}

	if _, err := gltf.Load(paddedGLB, nil); err != nil {
		t.Fatalf("gltf.Load on padded GLB failed: %v", err)
	}

	// Re-checking the padded GLB with the same Pad=0.5 should pass with 0 fixes.
	checkOpts := opts
	checkOpts.CheckOnly = true
	_, checkRep, err := FixMeshBoundsGLBBytes(paddedGLB, checkOpts)
	if err != nil {
		t.Fatalf("check-only on padded GLB failed: %v", err)
	}
	if !checkRep.Pass || checkRep.FixedCount != 0 {
		t.Fatalf("expected Pass=true, FixedCount=0 on padded GLB check; got Pass=%v FixedCount=%d", checkRep.Pass, checkRep.FixedCount)
	}
}

func TestMeshBoundsFixCheckOnlyAndAllAccessors(t *testing.T) {
	corrupted := mbfxBuildTestGLB(t, func(doc map[string]any) {
		accs := doc["accessors"].([]any)
		accs[0].(map[string]any)["min"] = []float64{-99, -99, -99}
	})

	checkOpts := DefaultMeshBoundsFixOptions()
	checkOpts.CheckOnly = true
	out, rep, err := FixMeshBoundsGLBBytes(corrupted, checkOpts)
	if err != nil {
		t.Fatalf("check-only failed: %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil output bytes in CheckOnly mode")
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false on stale GLB")
	}
	if rep.FixedCount != 1 || rep.StaleBefore != 1 {
		t.Fatalf("expected FixedCount=1 StaleBefore=1, got %d/%d", rep.FixedCount, rep.StaleBefore)
	}

	// Repair and re-check.
	repaired, _, err := FixMeshBoundsGLBBytes(corrupted, DefaultMeshBoundsFixOptions())
	if err != nil {
		t.Fatalf("repair failed: %v", err)
	}
	_, repAfter, err := FixMeshBoundsGLBBytes(repaired, checkOpts)
	if err != nil {
		t.Fatalf("re-check failed: %v", err)
	}
	if !repAfter.Pass || repAfter.FixedCount != 0 {
		t.Fatalf("expected Pass=true FixedCount=0 after repair, got Pass=%v FixedCount=%d", repAfter.Pass, repAfter.FixedCount)
	}

	// With AllAccessors=true, all 5 accessors (including indices and animation output) are inspected.
	allOpts := DefaultMeshBoundsFixOptions()
	allOpts.AllAccessors = true
	repairedAll, allRep, err := FixMeshBoundsGLBBytes(repaired, allOpts)
	if err != nil {
		t.Fatalf("AllAccessors repair failed: %v", err)
	}
	if allRep.InspectedCount != 5 {
		t.Fatalf("AllAccessors InspectedCount = %d, want 5", allRep.InspectedCount)
	}
	if allRep.MissingBefore != 2 || allRep.FixedCount != 2 {
		t.Fatalf("AllAccessors MissingBefore=%d FixedCount=%d, want 2/2", allRep.MissingBefore, allRep.FixedCount)
	}
	if _, err := gltf.Load(repairedAll, nil); err != nil {
		t.Fatalf("gltf.Load on AllAccessors output failed: %v", err)
	}
}

func TestMeshBoundsFixInterleavedStride(t *testing.T) {
	// Interleaved bufferView: 3 vertices, each [pos.x, pos.y, pos.z, norm.x, norm.y, norm.z] -> byteStride=24.
	var bin bytes.Buffer
	verts := [][6]float32{
		{-2, 1, 0, 0, 0, 1},
		{4, 1, 0, 0, 0, 1},
		{1, 5, -3, 0, 0, 1},
	}
	for _, v := range verts {
		for _, f := range v {
			_ = binary.Write(&bin, binary.LittleEndian, f)
		}
	}
	binBytes := bin.Bytes()

	doc := map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"buffers": []any{map[string]any{"byteLength": len(binBytes)}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(binBytes), "byteStride": 24},
		},
		"accessors": []any{
			map[string]any{
				"bufferView":    0,
				"byteOffset":    0,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "VEC3",
			},
			map[string]any{
				"bufferView":    0,
				"byteOffset":    12,
				"componentType": mbfxCompFloat,
				"count":         3,
				"type":          "VEC3",
			},
		},
		"meshes": []any{
			map[string]any{
				"primitives": []any{
					map[string]any{"attributes": map[string]any{"POSITION": 0, "NORMAL": 1}},
				},
			},
		},
	}
	rawJSON, _ := json.Marshal(doc)
	var docMap map[string]json.RawMessage
	_ = json.Unmarshal(rawJSON, &docMap)
	glb, err := mbfxPackGLB(&mbfxGLBContainer{
		doc:         docMap,
		extraChunks: []mbfxChunk{{ChunkType: mbfxChunkBIN, Data: binBytes}},
		binChunk:    binBytes,
	})
	if err != nil {
		t.Fatalf("pack interleaved glb: %v", err)
	}

	opts := DefaultMeshBoundsFixOptions()
	opts.AllAccessors = true
	_, rep, err := FixMeshBoundsGLBBytes(glb, opts)
	if err != nil {
		t.Fatalf("FixMeshBoundsGLBBytes interleaved failed: %v", err)
	}
	wantPosMin := []float64{-2, 1, -3}
	wantPosMax := []float64{4, 5, 0}
	wantNormMin := []float64{0, 0, 1}
	wantNormMax := []float64{0, 0, 1}
	if !reflect.DeepEqual(rep.Accessors[0].AfterMin, wantPosMin) || !reflect.DeepEqual(rep.Accessors[0].AfterMax, wantPosMax) {
		t.Fatalf("interleaved POS bounds = %v..%v, want %v..%v", rep.Accessors[0].AfterMin, rep.Accessors[0].AfterMax, wantPosMin, wantPosMax)
	}
	if !reflect.DeepEqual(rep.Accessors[1].AfterMin, wantNormMin) || !reflect.DeepEqual(rep.Accessors[1].AfterMax, wantNormMax) {
		t.Fatalf("interleaved NORMAL bounds = %v..%v, want %v..%v", rep.Accessors[1].AfterMin, rep.Accessors[1].AfterMax, wantNormMin, wantNormMax)
	}
}

func TestMeshBoundsFixDeterminismAndFileIO(t *testing.T) {
	corrupted := mbfxBuildTestGLB(t, func(doc map[string]any) {
		accs := doc["accessors"].([]any)
		delete(accs[0].(map[string]any), "min")
	})

	opts := DefaultMeshBoundsFixOptions()
	opts.Pad = 0.25
	outA, repA, err := FixMeshBoundsGLBBytes(corrupted, opts)
	if err != nil {
		t.Fatalf("run A failed: %v", err)
	}
	outB, repB, err := FixMeshBoundsGLBBytes(corrupted, opts)
	if err != nil {
		t.Fatalf("run B failed: %v", err)
	}
	if !bytes.Equal(outA, outB) {
		t.Fatalf("non-deterministic output bytes")
	}
	if !reflect.DeepEqual(repA, repB) {
		t.Fatalf("non-deterministic reports: %+v vs %+v", repA, repB)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, corrupted, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	fileRep, err := FixMeshBoundsGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("FixMeshBoundsGLB failed: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", fileRep)
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !bytes.Equal(written, outA) {
		t.Fatalf("file output differs from in-memory output")
	}
}

func TestMeshBoundsFixInvalidOptions(t *testing.T) {
	src := mbfxBuildTestGLB(t, nil)

	for _, badPad := range []float64{-0.1, math.NaN(), math.Inf(1)} {
		opts := DefaultMeshBoundsFixOptions()
		opts.Pad = badPad
		if _, _, err := FixMeshBoundsGLBBytes(src, opts); err == nil {
			t.Fatalf("expected error for pad=%v", badPad)
		}
	}
	if _, _, err := FixMeshBoundsGLBBytes([]byte("not a glb"), DefaultMeshBoundsFixOptions()); err == nil {
		t.Fatalf("expected error for invalid GLB")
	}
	if _, err := FixMeshBoundsGLB("", "out.glb", DefaultMeshBoundsFixOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := FixMeshBoundsGLB("in.glb", "", DefaultMeshBoundsFixOptions()); err == nil {
		t.Fatalf("expected error for empty output path when CheckOnly=false")
	}
}
