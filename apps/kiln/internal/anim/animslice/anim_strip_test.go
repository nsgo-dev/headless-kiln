package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func astrBuildTestGLB(t *testing.T, withAnims bool) []byte {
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

	if withAnims {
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

func TestAnimStripDropScaleCollapseAndNormalize(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astrBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimStripOptions()
	opts.DropScale = true

	rep, err := StripAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("StripAnimGLB failed: %v", err)
	}

	if rep.ClipsBefore != 2 || rep.ClipsAfter != 2 {
		t.Fatalf("clips: before=%d after=%d, want 2->2", rep.ClipsBefore, rep.ClipsAfter)
	}
	if rep.ChannelsBefore != 5 || rep.ChannelsAfter != 3 {
		t.Fatalf("channels: before=%d after=%d, want 5->3", rep.ChannelsBefore, rep.ChannelsAfter)
	}
	if rep.ScaleChannelsDropped != 2 {
		t.Fatalf("ScaleChannelsDropped = %d, want 2", rep.ScaleChannelsDropped)
	}
	if rep.ConstantChannelsCollapsed != 1 {
		t.Fatalf("ConstantChannelsCollapsed = %d, want 1", rep.ConstantChannelsCollapsed)
	}
	// idle has 5 unnormalized quats (0,0,0,2) + walk has 1 unnormalized quat (0,0,0,2) = 6
	if rep.QuatsNormalized != 6 {
		t.Fatalf("QuatsNormalized = %d, want 6", rep.QuatsNormalized)
	}
	// KeysBefore: 5 channels * 5 keys = 25
	// KeysAfter: idle rot collapsed to 2 + walk trans 5 + walk rot 5 = 12
	if rep.KeysBefore != 25 || rep.KeysAfter != 12 {
		t.Fatalf("keys: before=%d after=%d, want 25->12", rep.KeysBefore, rep.KeysAfter)
	}
	if rep.BytesBefore <= 0 || rep.BytesAfter <= 0 {
		t.Fatalf("unexpected byte counts: before=%d after=%d", rep.BytesBefore, rep.BytesAfter)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("round-trip gltf.Load failed: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Nodes) != 2 {
		t.Fatalf("structure altered: meshes=%d skins=%d nodes=%d", len(doc.Meshes), len(doc.Skins), len(doc.Nodes))
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("animations = %d, want 2", len(doc.Animations))
	}

	// Verify idle rotation collapsed to [0, 1] and normalized to (0, 0, 0, 1).
	idle := doc.Animations[0]
	if len(idle.Channels) != 1 || idle.Channels[0].Path != gltf.PathRotation {
		t.Fatalf("idle channels = %+v", idle.Channels)
	}
	ch := idle.Channels[0]
	if len(ch.Times) != 2 || ch.Times[0] != 0 || ch.Times[1] != 1.0 {
		t.Fatalf("idle collapsed times = %v, want [0 1]", ch.Times)
	}
	for k := range 2 {
		x, y, z, w := float64(ch.Values[k*4]), float64(ch.Values[k*4+1]), float64(ch.Values[k*4+2]), float64(ch.Values[k*4+3])
		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		if math.Abs(norm-1.0) > 1e-6 {
			t.Fatalf("idle quat[%d] norm = %v, want 1.0", k, norm)
		}
		if math.Abs(w-1.0) > 1e-6 {
			t.Fatalf("idle quat[%d] = (%v,%v,%v,%v), want (0,0,0,1)", k, x, y, z, w)
		}
	}

	// Verify walk has no scale channel and all rotation quats have unit length.
	walk := doc.Animations[1]
	if len(walk.Channels) != 2 {
		t.Fatalf("walk channels = %d, want 2", len(walk.Channels))
	}
	for _, wch := range walk.Channels {
		if wch.Path == gltf.PathScale {
			t.Fatalf("walk still contains scale channel")
		}
		if wch.Path == gltf.PathRotation {
			for k := range len(wch.Times) {
				x, y, z, w := float64(wch.Values[k*4]), float64(wch.Values[k*4+1]), float64(wch.Values[k*4+2]), float64(wch.Values[k*4+3])
				norm := math.Sqrt(x*x + y*y + z*z + w*w)
				if math.Abs(norm-1.0) > 1e-5 {
					t.Fatalf("walk quat[%d] norm = %v, want 1.0", k, norm)
				}
			}
		}
	}
}

func TestAnimStripKeepDropClipsAndDropTranslation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(inPath, astrBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	// Test KeepClips + DropTranslation
	outKeep := filepath.Join(dir, "keep.glb")
	opts := DefaultAnimStripOptions()
	opts.KeepClips = []string{"walk"}
	opts.DropTranslation = true
	rep, err := StripAnimGLB(inPath, outKeep, opts)
	if err != nil {
		t.Fatalf("StripAnimGLB keep failed: %v", err)
	}
	if rep.ClipsBefore != 2 || rep.ClipsAfter != 1 {
		t.Fatalf("keep clips: before=%d after=%d, want 2->1", rep.ClipsBefore, rep.ClipsAfter)
	}
	raw, err := os.ReadFile(outKeep)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk" {
		t.Fatalf("kept animations = %+v", doc.Animations)
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path == gltf.PathTranslation {
			t.Fatalf("translation channel was not stripped")
		}
	}

	// Test DropClips
	outDrop := filepath.Join(dir, "drop.glb")
	dropOpts := DefaultAnimStripOptions()
	dropOpts.DropClips = []string{"walk"}
	repDrop, err := StripAnimGLB(inPath, outDrop, dropOpts)
	if err != nil {
		t.Fatalf("StripAnimGLB drop failed: %v", err)
	}
	if repDrop.ClipsBefore != 2 || repDrop.ClipsAfter != 1 {
		t.Fatalf("drop clips: before=%d after=%d, want 2->1", repDrop.ClipsBefore, repDrop.ClipsAfter)
	}
	rawDrop, err := os.ReadFile(outDrop)
	if err != nil {
		t.Fatal(err)
	}
	docDrop, err := gltf.Load(rawDrop, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(docDrop.Animations) != 1 || docDrop.Animations[0].Name != "idle" {
		t.Fatalf("remaining animation after drop = %+v", docDrop.Animations)
	}
}

func TestAnimStripDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, astrBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimStripOptions()
	opts.DropScale = true

	if _, err := StripAnimGLB(inPath, out1, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := StripAnimGLB(inPath, out2, opts); err != nil {
		t.Fatal(err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLBs are not byte-for-byte deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestAnimStripInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	noAnimPath := filepath.Join(dir, "noanim.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, astrBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noAnimPath, astrBuildTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		in   string
		out  string
		opts AnimStripOptions
		want string
	}{
		{
			name: "mutually exclusive keep and drop",
			in:   inPath,
			out:  outPath,
			opts: AnimStripOptions{KeepClips: []string{"idle"}, DropClips: []string{"walk"}},
			want: "mutually exclusive",
		},
		{
			name: "negative tolerance",
			in:   inPath,
			out:  outPath,
			opts: AnimStripOptions{ConstantTol: -1e-4},
			want: "constant tolerance",
		},
		{
			name: "nan tolerance",
			in:   inPath,
			out:  outPath,
			opts: AnimStripOptions{ConstantTol: math.NaN()},
			want: "constant tolerance",
		},
		{
			name: "unknown keep clip",
			in:   inPath,
			out:  outPath,
			opts: AnimStripOptions{KeepClips: []string{"nonexistent"}},
			want: "not found",
		},
		{
			name: "empty input path",
			in:   "",
			out:  outPath,
			opts: DefaultAnimStripOptions(),
			want: "input path",
		},
		{
			name: "empty output path",
			in:   inPath,
			out:  "",
			opts: DefaultAnimStripOptions(),
			want: "output path",
		},
		{
			name: "no animations in glb",
			in:   noAnimPath,
			out:  outPath,
			opts: DefaultAnimStripOptions(),
			want: "no animations",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := StripAnimGLB(tc.in, tc.out, tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}
