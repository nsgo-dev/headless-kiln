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

func afppBuildTestGLB(t *testing.T, withAnimations bool) []byte {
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

	// Build a sizable mesh buffer so -strip-meshes shows substantial byte reduction.
	meshPositions := make([]float32, 3*300)
	for i := range 300 {
		meshPositions[i*3] = float32(i) * 0.01
		meshPositions[i*3+1] = float32(i%7) * 0.1
		meshPositions[i*3+2] = 0
	}
	posAcc := addFloatAcc(meshPositions, "VEC3", 3, false)

	// Embedded dummy texture payload (2048 bytes) in bufferView.
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	imgOff := len(bin)
	bin = append(bin, bytes.Repeat([]byte{0x89, 0x50, 0x4E, 0x47}, 512)...)
	imgBV := len(bufferViews)
	bufferViews = append(bufferViews, map[string]any{
		"buffer":     0,
		"byteOffset": imgOff,
		"byteLength": 2048,
	})

	// Inverse bind matrices for 5 joints.
	ibms := make([]float32, 0, 5*16)
	for range 5 {
		ibms = append(ibms,
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		)
	}
	ibmAcc := addFloatAcc(ibms, "MAT4", 16, false)

	// Clip 0 ("loco"): starts at t=0.5..1.5 to exercise -zero-start.
	// Channels on Hips (translation), LeftLeg (rotation), Spine (rotation), RightArm (scale, CUBICSPLINE), Head (rotation, STEP).
	tLoco := addFloatAcc([]float32{0.5, 1.0, 1.5}, "SCALAR", 1, true)
	vTrans := addFloatAcc([]float32{0, 0, 0, 0, 0.2, 0.5, 0, 0, 1.0}, "VEC3", 3, false)
	vRot := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, 0.258819, 0, 0.965926,
		0, 0, 0, 1,
	}, "VEC4", 4, false)
	tArm := addFloatAcc([]float32{0.5, 1.5}, "SCALAR", 1, true)
	vArmScaleCubic := addFloatAcc([]float32{
		0, 0, 0, 1, 1, 1, 0.1, 0.1, 0.1,
		0.1, 0.1, 0.1, 1.2, 1.2, 1.2, 0, 0, 0,
	}, "VEC3", 3, false)

	// Clip 1 ("emote"): starts at t=0.0..0.8, channels on Spine (rotation) and Head (translation).
	tEmote := addFloatAcc([]float32{0.0, 0.8}, "SCALAR", 1, true)
	vEmoteRot := addFloatAcc([]float32{0, 0, 0, 1, 0, 0.5, 0, 0.866025}, "VEC4", 4, false)
	vEmoteTrans := addFloatAcc([]float32{0, 0, 0, 0, 0.05, 0}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "skin": 0, "children": []int{1, 2}},
			{"name": "LeftLeg"},
			{"name": "Spine", "children": []int{3, 4}},
			{"name": "RightArm"},
			{"name": "Head"},
		},
		"materials": []map[string]any{
			{
				"name": "HeroMat",
				"pbrMetallicRoughness": map[string]any{
					"baseColorTexture": map[string]any{"index": 0},
				},
			},
		},
		"textures": []map[string]any{
			{"source": 0, "sampler": 0},
		},
		"images": []map[string]any{
			{"bufferView": imgBV, "mimeType": "image/png"},
		},
		"samplers": []map[string]any{
			{"magFilter": 9729, "minFilter": 9987},
		},
		"meshes": []map[string]any{
			{
				"name": "HeroMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "HeroSkin",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1, 2, 3, 4},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	if withAnimations {
		doc["animations"] = []map[string]any{
			{
				"name": "loco",
				"samplers": []map[string]any{
					{"input": tLoco, "output": vTrans, "interpolation": "LINEAR"},
					{"input": tLoco, "output": vRot, "interpolation": "LINEAR"},
					{"input": tLoco, "output": vRot, "interpolation": "LINEAR"},
					{"input": tArm, "output": vArmScaleCubic, "interpolation": "CUBICSPLINE"},
					{"input": tLoco, "output": vRot, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 2, "path": "rotation"}},
					{"sampler": 3, "target": map[string]any{"node": 3, "path": "scale"}},
					{"sampler": 4, "target": map[string]any{"node": 4, "path": "rotation"}},
				},
			},
			{
				"name": "emote",
				"samplers": []map[string]any{
					{"input": tEmote, "output": vEmoteRot, "interpolation": "LINEAR"},
					{"input": tEmote, "output": vEmoteTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 2, "path": "rotation"}},
					{"sampler": 1, "target": map[string]any{"node": 4, "path": "translation"}},
				},
			},
		}
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func afppWriteTestGLB(t *testing.T, dir, name string, withAnimations bool) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, afppBuildTestGLB(t, withAnimations), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestAnimFilterStripMeshesAndZeroStart holds the options animextract brought to FilterAnimGLB.
func TestAnimFilterStripMeshesAndZeroStart(t *testing.T) {
	dir := t.TempDir()
	inPath := afppWriteTestGLB(t, dir, "rig.glb", true)
	outPath := filepath.Join(dir, "skeleton_anim.glb")

	rep, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{
		Clip:        "loco",
		DropOthers:  true,
		StripMeshes: true,
		ZeroStart:   true,
	})
	if err != nil {
		t.Fatalf("FilterAnimGLB: %v", err)
	}
	if rep.TotalAnimations != 1 {
		t.Fatalf("TotalAnimations=%d, want 1", rep.TotalAnimations)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) >= len(in) {
		t.Fatalf("expected the output (%d bytes) smaller than the input (%d) after stripping meshes/textures", len(raw), len(in))
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load stripped GLB: %v", err)
	}
	if len(doc.Meshes) != 0 {
		t.Fatalf("expected 0 meshes, got %d", len(doc.Meshes))
	}
	if len(doc.Materials) != 0 {
		t.Fatalf("expected 0 materials, got %d", len(doc.Materials))
	}
	if len(doc.Nodes) != 5 {
		t.Fatalf("expected 5 skeleton nodes preserved, got %d", len(doc.Nodes))
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 5 {
		t.Fatalf("expected skin preserved with 5 joints, got %+v", doc.Skins)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 5 {
		t.Fatalf("expected 1 animation with 5 channels, got %d anims", len(doc.Animations))
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Times[0] != 0 {
			t.Fatalf("expected channel start time 0 after ZeroStart, got %v", ch.Times[0])
		}
		last := ch.Times[len(ch.Times)-1]
		if math.Abs(float64(last)-1.0) > 1e-4 {
			// loco ran 0.5..1.5 -> shifted to 0.0..1.0.
			t.Fatalf("expected channel end time 1.0 after ZeroStart, got %v", last)
		}
	}
}
