package authorsolidify

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// mstpBuildRichTestGLB constructs a valid glTF 2.0 GLB with positions, normals,
// UV0, UV1, tangents, vertex colors, skinning (JOINTS_0/WEIGHTS_0 + skins),
// an animation, an embedded PNG texture + material scalar factors, a camera,
// and extras metadata.
func mstpBuildRichTestGLB(t *testing.T, addOrphanData bool) []byte {
	t.Helper()

	var bin bytes.Buffer
	type bvSpec struct {
		offset int
		length int
		target int
	}
	var bvs []bvSpec

	appendBV := func(data []byte, target int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(data)
		idx := len(bvs)
		bvs = append(bvs, bvSpec{offset: off, length: len(data), target: target})
		return idx
	}

	packF32 := func(vals ...float32) []byte {
		buf := make([]byte, len(vals)*4)
		for i, v := range vals {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		return buf
	}
	packU16 := func(vals ...uint16) []byte {
		buf := make([]byte, len(vals)*2)
		for i, v := range vals {
			binary.LittleEndian.PutUint16(buf[i*2:], v)
		}
		return buf
	}

	// Build 12 vertices (4 triangles) so attribute buffers are substantial.
	const nVerts = 12
	posVals := make([]float32, 0, nVerts*3)
	normVals := make([]float32, 0, nVerts*3)
	uv0Vals := make([]float32, 0, nVerts*2)
	uv1Vals := make([]float32, 0, nVerts*2)
	tanVals := make([]float32, 0, nVerts*4)
	colVals := make([]float32, 0, nVerts*4)
	jointVals := make([]uint16, 0, nVerts*4)
	weightVals := make([]float32, 0, nVerts*4)
	idxVals := make([]uint16, 0, nVerts)

	for i := 0; i < nVerts; i++ {
		f := float32(i)
		posVals = append(posVals, f*0.1, float32(i%3)*0.5, 0)
		normVals = append(normVals, 0, 0, 1)
		uv0Vals = append(uv0Vals, f/float32(nVerts), float32(i%2))
		uv1Vals = append(uv1Vals, 1-f/float32(nVerts), 0.5)
		tanVals = append(tanVals, 1, 0, 0, 1)
		colVals = append(colVals, 0.2, 0.4, 0.8, 1.0)
		jointVals = append(jointVals, 0, 0, 0, 0)
		weightVals = append(weightVals, 1, 0, 0, 0)
		idxVals = append(idxVals, uint16(i))
	}

	bvPos := appendBV(packF32(posVals...), 34962)
	bvNorm := appendBV(packF32(normVals...), 34962)
	bvUV0 := appendBV(packF32(uv0Vals...), 34962)
	bvUV1 := appendBV(packF32(uv1Vals...), 34962)
	bvTan := appendBV(packF32(tanVals...), 34962)
	bvCol := appendBV(packF32(colVals...), 34962)
	bvJoints := appendBV(packU16(jointVals...), 34962)
	bvWeights := appendBV(packF32(weightVals...), 34962)
	bvIdx := appendBV(packU16(idxVals...), 34963)

	// Skin inverse bind matrix (1 identity mat4).
	ibm := []float32{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
	bvIBM := appendBV(packF32(ibm...), 0)

	// Animation keyframe times + translations (16 keyframes so anim data is noticeable).
	animTimes := make([]float32, 16)
	animTrans := make([]float32, 16*3)
	for i := range animTimes {
		animTimes[i] = float32(i) * 0.1
		animTrans[i*3+1] = float32(i) * 0.05
	}
	bvAnimIn := appendBV(packF32(animTimes...), 0)
	bvAnimOut := appendBV(packF32(animTrans...), 0)

	// Embedded 32x32 PNG texture so texture bytes are substantial.
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 8), G: uint8(y * 8), B: 180, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	bvImg := appendBV(pngBuf.Bytes(), 0)

	var bvOrphan int
	if addOrphanData {
		orphan := bytes.Repeat([]byte{0xAA}, 512)
		bvOrphan = appendBV(orphan, 0)
	}

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	bufferViews := make([]map[string]any, 0, len(bvs))
	for _, bv := range bvs {
		entry := map[string]any{
			"buffer":     0,
			"byteOffset": bv.offset,
			"byteLength": bv.length,
		}
		if bv.target != 0 {
			entry["target"] = bv.target
		}
		bufferViews = append(bufferViews, entry)
	}

	accessors := []map[string]any{
		{"bufferView": bvPos, "componentType": 5126, "count": nVerts, "type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{1.1, 1.0, 0}},
		{"bufferView": bvNorm, "componentType": 5126, "count": nVerts, "type": "VEC3"},
		{"bufferView": bvUV0, "componentType": 5126, "count": nVerts, "type": "VEC2"},
		{"bufferView": bvUV1, "componentType": 5126, "count": nVerts, "type": "VEC2"},
		{"bufferView": bvTan, "componentType": 5126, "count": nVerts, "type": "VEC4"},
		{"bufferView": bvCol, "componentType": 5126, "count": nVerts, "type": "VEC4"},
		{"bufferView": bvJoints, "componentType": 5123, "count": nVerts, "type": "VEC4"},
		{"bufferView": bvWeights, "componentType": 5126, "count": nVerts, "type": "VEC4"},
		{"bufferView": bvIdx, "componentType": 5123, "count": nVerts, "type": "SCALAR"},
		{"bufferView": bvIBM, "componentType": 5126, "count": 1, "type": "MAT4"},
		{"bufferView": bvAnimIn, "componentType": 5126, "count": len(animTimes), "type": "SCALAR", "min": []float64{0}, "max": []float64{1.5}},
		{"bufferView": bvAnimOut, "componentType": 5126, "count": len(animTimes), "type": "VEC3"},
	}
	if addOrphanData {
		accessors = append(accessors, map[string]any{
			"bufferView":    bvOrphan,
			"componentType": 5126,
			"count":         128,
			"type":          "SCALAR",
		})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0", "generator": "kiln-test"},
		"extras": map[string]any{"author": "test", "notes": "strip me"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 1, 2}}},
		"nodes": []map[string]any{
			{"name": "mesh_node", "mesh": 0, "skin": 0, "extras": map[string]any{"tag": "hero"}},
			{"name": "joint_root"},
			{"name": "cam_node", "camera": 0},
		},
		"cameras": []map[string]any{
			{"name": "main_cam", "type": "perspective", "perspective": map[string]any{"yfov": 0.7, "znear": 0.1}},
		},
		"meshes": []map[string]any{
			{
				"name": "hero_mesh",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{
							"POSITION":   0,
							"NORMAL":     1,
							"TEXCOORD_0": 2,
							"TEXCOORD_1": 3,
							"TANGENT":    4,
							"COLOR_0":    5,
							"JOINTS_0":   6,
							"WEIGHTS_0":  7,
						},
						"indices":  8,
						"material": 0,
					},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "rig",
				"joints":              []int{1},
				"inverseBindMatrices": 9,
			},
		},
		"animations": []map[string]any{
			{
				"name": "bob",
				"samplers": []map[string]any{
					{"input": 10, "output": 11, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
				},
			},
		},
		"materials": []map[string]any{
			{
				"name": "painted_metal",
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor":  []float64{0.8, 0.2, 0.1, 1.0},
					"metallicFactor":   0.75,
					"roughnessFactor":  0.35,
					"baseColorTexture": map[string]any{"index": 0},
				},
				"normalTexture": map[string]any{"index": 0},
				"extras":        map[string]any{"shader": "pbr"},
			},
		},
		"textures": []map[string]any{
			{"source": 0, "sampler": 0},
		},
		"images": []map[string]any{
			{"bufferView": bvImg, "mimeType": "image/png"},
		},
		"samplers": []map[string]any{
			{"magFilter": 9729, "minFilter": 9987},
		},
		"accessors":   accessors,
		"bufferViews": bufferViews,
		"buffers": []map[string]any{
			{"byteLength": bin.Len()},
		},
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test glb json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, 0x20)
	}
	binBytes := bin.Bytes()

	total := 12 + 8 + len(jsonBytes) + 8 + len(binBytes)
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], mstpGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], mstpGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(len(jsonBytes)))
	binary.LittleEndian.PutUint32(ch[4:8], mstpChunkJSON)
	out = append(out, ch[:]...)
	out = append(out, jsonBytes...)

	binary.LittleEndian.PutUint32(ch[0:4], uint32(len(binBytes)))
	binary.LittleEndian.PutUint32(ch[4:8], mstpChunkBIN)
	out = append(out, ch[:]...)
	out = append(out, binBytes...)

	// Sanity check input loads cleanly via gltf.Load.
	if _, err := gltf.Load(out, nil); err != nil {
		t.Fatalf("test fixture failed gltf.Load: %v", err)
	}
	return out
}

func mstpDecodeJSONChunk(t *testing.T, glb []byte) map[string]any {
	t.Helper()
	c, err := mstpUnpackGLB(glb)
	if err != nil {
		t.Fatalf("unpack glb: %v", err)
	}
	raw, err := json.Marshal(c.doc)
	if err != nil {
		t.Fatalf("marshal doc: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal doc: %v", err)
	}
	return out
}

func TestMeshStripAttributesAndCompaction(t *testing.T) {
	inGLB := mstpBuildRichTestGLB(t, false)
	opts := DefaultMeshStripOptions()
	opts.DropUV1 = true
	opts.DropTangents = true
	opts.DropColors = true

	outGLB, rep, err := StripMeshGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("StripMeshGLBBytes: %v", err)
	}

	if rep.OutputBytes >= rep.InputBytes {
		t.Fatalf("expected strict shrink: input=%d output=%d", rep.InputBytes, rep.OutputBytes)
	}
	if rep.BytesSaved != rep.InputBytes-rep.OutputBytes || rep.SavingsPct <= 0 {
		t.Fatalf("unexpected savings report: %+v", rep)
	}
	wantAttrs := []string{"COLOR_0", "TANGENT", "TEXCOORD_1"}
	if !slices.Equal(rep.StrippedAttributes, wantAttrs) {
		t.Fatalf("StrippedAttributes = %v, want %v", rep.StrippedAttributes, wantAttrs)
	}
	if rep.RemovedAccessors != 3 || rep.RemovedBufferViews != 3 {
		t.Fatalf("RemovedAccessors=%d RemovedBufferViews=%d, want 3/3", rep.RemovedAccessors, rep.RemovedBufferViews)
	}

	// Verify output loads cleanly via gltf.Load.
	if _, err := gltf.Load(outGLB, nil); err != nil {
		t.Fatalf("gltf.Load on stripped GLB failed: %v", err)
	}

	// Inspect primitive attributes: COLOR_0, TANGENT, TEXCOORD_1 gone; POSITION, NORMAL, TEXCOORD_0 intact.
	doc := mstpDecodeJSONChunk(t, outGLB)
	meshes := doc["meshes"].([]any)
	prim := meshes[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	attrs := prim["attributes"].(map[string]any)

	for _, removed := range wantAttrs {
		if _, ok := attrs[removed]; ok {
			t.Errorf("attribute %s should have been removed", removed)
		}
	}
	for _, kept := range []string{"POSITION", "NORMAL", "TEXCOORD_0"} {
		if _, ok := attrs[kept]; !ok {
			t.Errorf("attribute %s should have been kept", kept)
		}
	}
}

func TestMeshStripAnimationsAndTextures(t *testing.T) {
	inGLB := mstpBuildRichTestGLB(t, false)

	// Drop animations only.
	outAnim, repAnim, err := StripMeshGLBBytes(inGLB, MeshStripOptions{DropAnims: true})
	if err != nil {
		t.Fatalf("StripMeshGLBBytes(DropAnims): %v", err)
	}
	if repAnim.RemovedAnimations != 1 {
		t.Fatalf("RemovedAnimations = %d, want 1", repAnim.RemovedAnimations)
	}
	if repAnim.RemovedAccessors != 2 || repAnim.RemovedBufferViews != 2 {
		t.Fatalf("expected 2 animation accessors/bufferViews removed, got %d/%d", repAnim.RemovedAccessors, repAnim.RemovedBufferViews)
	}
	if repAnim.OutputBytes >= repAnim.InputBytes {
		t.Fatalf("expected size shrink after dropping animations: in=%d out=%d", repAnim.InputBytes, repAnim.OutputBytes)
	}
	if _, err := gltf.Load(outAnim, nil); err != nil {
		t.Fatalf("gltf.Load after DropAnims: %v", err)
	}
	docAnim := mstpDecodeJSONChunk(t, outAnim)
	if _, exists := docAnim["animations"]; exists {
		t.Fatalf("animations key should be removed")
	}

	// Drop textures only: keep PBR scalar factors!
	outTex, repTex, err := StripMeshGLBBytes(inGLB, MeshStripOptions{DropTextures: true})
	if err != nil {
		t.Fatalf("StripMeshGLBBytes(DropTextures): %v", err)
	}
	if repTex.RemovedTextures != 1 || repTex.RemovedBufferViews != 1 {
		t.Fatalf("RemovedTextures=%d RemovedBufferViews=%d, want 1/1", repTex.RemovedTextures, repTex.RemovedBufferViews)
	}
	if repTex.OutputBytes >= repTex.InputBytes {
		t.Fatalf("expected size shrink after dropping textures: in=%d out=%d", repTex.InputBytes, repTex.OutputBytes)
	}
	parsedTex, err := gltf.Load(outTex, nil)
	if err != nil {
		t.Fatalf("gltf.Load after DropTextures: %v", err)
	}
	if len(parsedTex.Materials) != 1 {
		t.Fatalf("expected 1 material preserved, got %d", len(parsedTex.Materials))
	}
	docTex := mstpDecodeJSONChunk(t, outTex)
	for _, k := range []string{"textures", "images", "samplers"} {
		if _, exists := docTex[k]; exists {
			t.Errorf("%s should be removed when DropTextures=true", k)
		}
	}
	mat := docTex["materials"].([]any)[0].(map[string]any)
	if _, exists := mat["normalTexture"]; exists {
		t.Errorf("normalTexture should be removed")
	}
	pbr := mat["pbrMetallicRoughness"].(map[string]any)
	if _, exists := pbr["baseColorTexture"]; exists {
		t.Errorf("baseColorTexture should be removed")
	}
	if pbr["metallicFactor"].(float64) != 0.75 || pbr["roughnessFactor"].(float64) != 0.35 {
		t.Errorf("PBR scalar factors were not preserved: %+v", pbr)
	}
	bcf := pbr["baseColorFactor"].([]any)
	if len(bcf) != 4 || bcf[0].(float64) != 0.8 {
		t.Errorf("baseColorFactor was not preserved: %+v", bcf)
	}
}

func TestMeshStripSkinsExtrasAndCompact(t *testing.T) {
	inGLB := mstpBuildRichTestGLB(t, true)

	// Compact-only should remove the 512-byte orphan bufferView + accessor.
	outCompact, repCompact, err := StripMeshGLBBytes(inGLB, MeshStripOptions{Compact: true})
	if err != nil {
		t.Fatalf("StripMeshGLBBytes(Compact): %v", err)
	}
	if repCompact.RemovedAccessors != 1 || repCompact.RemovedBufferViews != 1 || repCompact.BytesSaved < 500 {
		t.Fatalf("expected orphan removal on Compact=true: %+v", repCompact)
	}
	if _, err := gltf.Load(outCompact, nil); err != nil {
		t.Fatalf("gltf.Load after Compact: %v", err)
	}

	// DropSkins + DropExtras + DropUV0 + DropNormals.
	outAll, repAll, err := StripMeshGLBBytes(inGLB, MeshStripOptions{
		DropUV0:     true,
		DropNormals: true,
		DropSkins:   true,
		DropExtras:  true,
	})
	if err != nil {
		t.Fatalf("StripMeshGLBBytes(Skins+Extras): %v", err)
	}
	if repAll.RemovedSkins != 1 {
		t.Fatalf("RemovedSkins = %d, want 1", repAll.RemovedSkins)
	}
	wantAttrs := []string{"JOINTS_0", "NORMAL", "TEXCOORD_0", "WEIGHTS_0"}
	if !slices.Equal(repAll.StrippedAttributes, wantAttrs) {
		t.Fatalf("StrippedAttributes = %v, want %v", repAll.StrippedAttributes, wantAttrs)
	}
	if _, err := gltf.Load(outAll, nil); err != nil {
		t.Fatalf("gltf.Load after DropSkins+DropExtras: %v", err)
	}
	doc := mstpDecodeJSONChunk(t, outAll)
	for _, k := range []string{"skins", "cameras", "extras"} {
		if _, exists := doc[k]; exists {
			t.Errorf("top-level %s should be removed", k)
		}
	}
	for i, rawNode := range doc["nodes"].([]any) {
		node := rawNode.(map[string]any)
		for _, k := range []string{"skin", "camera", "extras"} {
			if _, exists := node[k]; exists {
				t.Errorf("node[%d].%s should be removed", i, k)
			}
		}
	}
	mat := doc["materials"].([]any)[0].(map[string]any)
	if _, exists := mat["extras"]; exists {
		t.Errorf("material.extras should be removed")
	}
}

func TestMeshStripDeterminismAndFileRoundtrip(t *testing.T) {
	inGLB := mstpBuildRichTestGLB(t, true)
	opts := MeshStripOptions{
		DropUV1:      true,
		DropTangents: true,
		DropColors:   true,
		DropAnims:    true,
		DropTextures: true,
		DropExtras:   true,
	}

	b1, r1, err := StripMeshGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b2, r2, err := StripMeshGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("StripMeshGLBBytes is not deterministic")
	}
	if r1.OutputBytes != r2.OutputBytes || !slices.Equal(r1.StrippedAttributes, r2.StrippedAttributes) {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	rep, err := StripMeshGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("StripMeshGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.OutputBytes != len(b1) {
		t.Fatalf("unexpected file report: %+v", rep)
	}
	diskBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !bytes.Equal(diskBytes, b1) {
		t.Fatalf("file output differs from bytes output")
	}
}

func TestMeshStripErrors(t *testing.T) {
	inGLB := mstpBuildRichTestGLB(t, false)

	// No options enabled.
	if _, _, err := StripMeshGLBBytes(inGLB, DefaultMeshStripOptions()); err == nil {
		t.Fatalf("expected error when no options enabled")
	}
	// Empty / short bytes.
	if _, _, err := StripMeshGLBBytes([]byte("short"), MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on short input")
	}
	// Bad magic.
	badMagic := append([]byte(nil), inGLB...)
	badMagic[0] = 'X'
	if _, _, err := StripMeshGLBBytes(badMagic, MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on bad magic")
	}
	// Truncated GLB.
	if _, _, err := StripMeshGLBBytes(inGLB[:len(inGLB)/2], MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on truncated GLB")
	}
	// Corrupt JSON chunk.
	corrupt := make([]byte, 32)
	binary.LittleEndian.PutUint32(corrupt[0:4], mstpGLBMagic)
	binary.LittleEndian.PutUint32(corrupt[4:8], mstpGLBVersion)
	binary.LittleEndian.PutUint32(corrupt[8:12], 32)
	binary.LittleEndian.PutUint32(corrupt[12:16], 12)
	binary.LittleEndian.PutUint32(corrupt[16:20], mstpChunkJSON)
	copy(corrupt[20:32], "{not valid!!")
	if _, _, err := StripMeshGLBBytes(corrupt, MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on corrupt JSON chunk")
	}
	// Missing paths.
	if _, err := StripMeshGLB("", "/tmp/out.glb", MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on empty input path")
	}
	if _, err := StripMeshGLB("/tmp/in.glb", "", MeshStripOptions{DropUV1: true}); err == nil {
		t.Fatalf("expected error on empty output path")
	}
}
