package sceneclothedit1

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeAnimatedMorphGLTF writes a glTF triangle with one morph target and the animation "Wave": a STEP translation channel that jumps up 2 m at 1 s, and a LINEAR weights channel.
func writeAnimatedMorphGLTF(t *testing.T, path string) {
	t.Helper()
	var buf []byte
	put := func(vs ...float32) {
		for _, v := range vs {
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
		}
	}
	put(0, 0, 0, 1, 0, 0, 0, 1, 0) // positions, 0..36
	put(0, 0, 1, 0, 0, 1, 0, 0, 1) // morph target, 36..72
	put(0, 1)                      // times, 72..80
	put(0, 0, 0, 0, 2, 0)          // translations, 80..104
	put(0, 1)                      // weights, 104..112
	view := func(off, n int) map[string]any {
		return map[string]any{"buffer": 0, "byteOffset": off, "byteLength": n}
	}
	acc := func(v, count int, typ string, mn, mx []float32) map[string]any {
		a := map[string]any{"bufferView": v, "componentType": 5126, "count": count, "type": typ}
		if mn != nil {
			a["min"], a["max"] = mn, mx
		}
		return a
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "part", "mesh": 0}},
		"meshes": []any{map[string]any{"weights": []float32{0}, "primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0},
			"targets":    []any{map[string]int{"POSITION": 1}},
		}}}},
		"accessors": []any{
			acc(0, 3, "VEC3", []float32{0, 0, 0}, []float32{1, 1, 0}),
			acc(1, 3, "VEC3", []float32{0, 0, 1}, []float32{0, 0, 1}),
			acc(2, 2, "SCALAR", []float32{0}, []float32{1}),
			acc(3, 2, "VEC3", nil, nil),
			acc(4, 2, "SCALAR", nil, nil),
		},
		"bufferViews": []any{view(0, 36), view(36, 36), view(72, 8), view(80, 24), view(104, 8)},
		"buffers":     []any{map[string]any{"byteLength": len(buf), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(buf)}},
		"animations": []any{map[string]any{
			"name": "Wave",
			"samplers": []any{
				map[string]any{"input": 2, "output": 3, "interpolation": "STEP"},
				map[string]any{"input": 2, "output": 4},
			},
			"channels": []any{
				map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				map[string]any{"sampler": 1, "target": map[string]any{"node": 0, "path": "weights"}},
			},
		}},
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestModelClipsResampleTransformsAndMorphs(t *testing.T) {
	dir := t.TempDir()
	writeAnimatedMorphGLTF(t, filepath.Join(dir, "wave.gltf"))
	scenePath := filepath.Join(dir, "wave.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: wave\nlayers:\n  - name: main\n    objects:\n      - id: flag\n        model: wave.gltf\n      - id: hidden\n        visible: false\n        model: wave.gltf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v %+v", err, ds)
	}
	clips, drops := scenefbx.ModelClips(sc.Built, 4)
	if len(clips) != 1 || clips[0].Object != "flag" || clips[0].Animation.Name != "Wave" {
		t.Fatalf("clips = %+v, want flag's Wave only (hidden is not exported)", clips)
	}
	a := clips[0].Animation
	// The STEP key at 1 s holds until just before it, and STEP resamples at 4 fps.
	want := []float32{0, 0.25, 0.5, 0.75, 1 - scenefbx.StepLead, 1}
	if !slices.Equal(a.Times, want) {
		t.Errorf("times = %v, want %v", a.Times, want)
	}
	part := sc.Built.Models["flag"].Nodes[0]
	if len(a.Channels) != 2 || a.Channels[0].Path != scenemodel.GLBPathTranslation || a.Channels[0].Node != part || a.Channels[1].Path != scenemodel.GLBPathWeights || a.Channels[1].Node != part {
		t.Fatalf("channels = %+v, want translation and weights channels on the part node", a.Channels)
	}
	tr := a.Channels[0].Translations
	if tr[4].Y != 0 || tr[5].Y != 2 {
		t.Errorf("translations = %v, want y 0 just before 1 s and 2 at 1 s", tr)
	}
	// The LINEAR weights channel is sampled at the shared times.
	ws := a.Channels[1].Weights
	if len(ws) != len(want) || len(ws[2]) != 1 || ws[0][0] != 0 || ws[2][0] != 0.5 || ws[5][0] != 1 {
		t.Errorf("weights = %v, want one target ramping 0 to 1", ws)
	}
	if len(drops) != 0 {
		t.Errorf("drops = %+v, want none", drops)
	}
}
