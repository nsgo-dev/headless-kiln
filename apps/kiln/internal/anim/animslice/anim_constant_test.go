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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func astrBuildTestGLB(t *testing.T) []byte {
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
	ibmAcc := addFloatAcc([]float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}, "MAT4", 16, false)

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
		"skins": []map[string]any{
			{"name": "Rig", "inverseBindMatrices": ibmAcc, "joints": []int{0, 1}},
		},
		"meshes": []map[string]any{
			{
				"name": "Body",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
	}

	// 5 keyframes at 0, 0.25, 0.5, 0.75, 1.0
	t5 := addFloatAcc([]float32{0, 0.25, 0.5, 0.75, 1.0}, "SCALAR", 1, true)
	// Constant scale track (5 identical keys [1, 1, 1])
	constScale := addFloatAcc([]float32{
		1, 1, 1,
		1, 1, 1,
		1, 1, 1,
		1, 1, 1,
		1, 1, 1,
	}, "VEC3", 3, false)
	// Constant rotation track on Spine with unnormalized quat (0, 0, 0, 2)
	constRotUnnorm := addFloatAcc([]float32{
		0, 0, 0, 2,
		0, 0, 0, 2,
		0, 0, 0, 2,
		0, 0, 0, 2,
		0, 0, 0, 2,
	}, "VEC4", 4, false)
	// Active translation track on Root
	activeTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 0.2, 0.5,
		0, 0.4, 1.0,
		0, 0.2, 1.5,
		0, 0, 2.0,
	}, "VEC3", 3, false)
	// Active rotation track on Spine with unnormalized first key (0, 0, 0, 2)
	s45 := float32(math.Sin(math.Pi / 8))
	c45 := float32(math.Cos(math.Pi / 8))
	s90 := float32(math.Sin(math.Pi / 4))
	c90 := float32(math.Cos(math.Pi / 4))
	activeRot := addFloatAcc([]float32{
		0, 0, 0, 2,
		0, s45, 0, c45,
		0, s90, 0, c90,
		0, s45, 0, c45,
		0, 0, 0, 1,
	}, "VEC4", 4, false)

	doc["animations"] = []map[string]any{
		{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": t5, "output": constScale, "interpolation": "LINEAR"},
				{"input": t5, "output": constRotUnnorm, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "scale"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		},
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": t5, "output": constScale, "interpolation": "LINEAR"},
				{"input": t5, "output": activeTrans, "interpolation": "LINEAR"},
				{"input": t5, "output": activeRot, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "scale"}},
				{"sampler": 1, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 2, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		},
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

// TestAnimFilterCollapseConstant drops the scale channels and collapses the constant rotation of a clip to its first and last key, leaving every other key and the clips' order as they were.
func TestAnimFilterCollapseConstant(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astrBuildTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := AnimFilterOptions{Paths: []string{"translation", "rotation", "weights"}, CollapseConstant: true}
	rep, err := FilterAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ClipsProcessed != 2 || rep.OriginalChannels != 5 || rep.KeptChannels != 3 || rep.CollapsedChannels != 1 {
		t.Fatalf("clips %d, channels %d -> %d, collapsed %d; want 2, 5 -> 3, 1", rep.ClipsProcessed, rep.OriginalChannels, rep.KeptChannels, rep.CollapsedChannels)
	}
	// 5 channels of 5 keys; the collapsed rotation keeps 2 and walk's translation and rotation 5 each.
	if rep.OriginalKeys != 25 || rep.KeptKeys != 12 {
		t.Fatalf("keys %d -> %d, want 25 -> 12", rep.OriginalKeys, rep.KeptKeys)
	}
	if len(rep.Clips) != 2 || rep.Clips[0].Collapsed != 1 || rep.Clips[1].Collapsed != 0 {
		t.Fatalf("clips = %+v, want one channel of idle collapsed", rep.Clips)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Nodes) != 2 || len(doc.Animations) != 2 {
		t.Fatalf("structure altered: meshes=%d skins=%d nodes=%d clips=%d", len(doc.Meshes), len(doc.Skins), len(doc.Nodes), len(doc.Animations))
	}
	idle := doc.Animations[0]
	if len(idle.Channels) != 1 || idle.Channels[0].Path != gltf.PathRotation {
		t.Fatalf("idle channels = %+v", idle.Channels)
	}
	// The kept keys are as they were, even of a rotation that is not unit length.
	if ch := idle.Channels[0]; !slices.Equal(ch.Times, []float32{0, 1}) || !slices.Equal(ch.Values, []float32{0, 0, 0, 2, 0, 0, 0, 2}) {
		t.Fatalf("idle collapsed to %v %v", ch.Times, ch.Values)
	}
	walk := doc.Animations[1]
	if len(walk.Channels) != 2 {
		t.Fatalf("walk channels = %d, want 2", len(walk.Channels))
	}
	for _, ch := range walk.Channels {
		if ch.Path == gltf.PathScale || len(ch.Times) != 5 || ch.Path == gltf.PathRotation && ch.Values[3] != 2 {
			t.Fatalf("walk %s keys changed: times %v values %v", ch.Path, ch.Times, ch.Values)
		}
	}

	again := filepath.Join(dir, "again.glb")
	if _, err := FilterAnimGLB(inPath, again, opts); err != nil {
		t.Fatal(err)
	}
	if raw2, err := os.ReadFile(again); err != nil || !bytes.Equal(raw, raw2) {
		t.Fatalf("a second run wrote other bytes (%d and %d), %v", len(raw), len(raw2), err)
	}

	for _, tol := range []float64{-1e-4, math.NaN()} {
		if _, err := FilterAnimGLB(inPath, outPath, AnimFilterOptions{CollapseConstant: true, ConstantTol: tol}); err == nil || !strings.Contains(err.Error(), "constant tolerance") {
			t.Errorf("tolerance %v: got %v", tol, err)
		}
	}
}
