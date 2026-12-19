package animrootmotion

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

func asnpBuildTestGLB(t *testing.T, extraClip bool) []byte {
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

	// Drifted fractional-frame timestamps around 30fps (1/30 = 0.033333s).
	times := []float32{0.002, 0.031, 0.041, 0.068, 0.104, 0.139}
	trans := make([]float32, 0, len(times)*3)
	rot := make([]float32, 0, len(times)*4)
	for i, ts := range times {
		trans = append(trans, ts*2.0, float32(i)*0.1, 0)
		rad := float64(i) * 15.0 * math.Pi / 180.0
		rot = append(rot, 0, float32(math.Sin(rad/2)), 0, float32(math.Cos(rad/2)))
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := addFloatAcc(rot, "VEC4", 4, false)

	animations := []map[string]any{
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		},
	}

	if extraClip {
		idleTimesAcc := addFloatAcc([]float32{0.011, 0.517}, "SCALAR", 1, true)
		idleTransAcc := addFloatAcc([]float32{0, 1, 0, 0, 1.2, 0}, "VEC3", 3, false)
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

func asnpWriteFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnimSnapNearestAndDedup(t *testing.T) {
	dir := t.TempDir()
	inPath := asnpWriteFile(t, dir, "walk.glb", asnpBuildTestGLB(t, true))
	outPath := filepath.Join(dir, "walk_snapped.glb")

	rep, err := SnapAnimGLB(inPath, outPath, AnimSnapOptions{
		Clip: "walk",
		FPS:  30,
		Step: 1,
		Mode: "nearest",
	})
	if err != nil {
		t.Fatalf("SnapAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.ChannelsSnapped != 2 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.KeyframesBefore != 12 {
		t.Fatalf("keyframesBefore = %d, want 12", rep.KeyframesBefore)
	}
	// 0.031 and 0.041 both snap to frame 1 (0.033333s) -> 1 duplicate per channel = 2 removed.
	if rep.DuplicatesRemoved != 2 || rep.KeyframesAfter != 10 {
		t.Fatalf("dedup mismatch: removed=%d after=%d", rep.DuplicatesRemoved, rep.KeyframesAfter)
	}
	if rep.MaxTimeShiftMs <= 0 || rep.MaxTimeShiftMs > 17.0 {
		t.Fatalf("maxTimeShiftMs = %v, want in (0, 17]", rep.MaxTimeShiftMs)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[1].Name != "idle" {
		t.Fatalf("untouched idle clip not preserved: %d", len(doc.Animations))
	}
	// Verify idle clip was NOT snapped.
	if math.Abs(float64(doc.Animations[1].Channels[0].Times[0])-0.011) > 1e-5 {
		t.Fatalf("idle clip timestamp changed: got %v, want 0.011", doc.Animations[1].Channels[0].Times[0])
	}

	// Verify walk clip timestamps are strictly increasing multiples of 1/30s and quaternions are unit length.
	walk := doc.Animations[0]
	gridStep := 1.0 / 30.0
	for _, ch := range walk.Channels {
		if ch.Interpolation != gltf.InterpolationLinear {
			t.Fatalf("expected LINEAR interpolation, got %v", ch.Interpolation)
		}
		for i, ts := range ch.Times {
			if i > 0 && ts <= ch.Times[i-1] {
				t.Fatalf("non-increasing timestamps at %d: %v <= %v", i, ts, ch.Times[i-1])
			}
			units := float64(ts) / gridStep
			if math.Abs(units-math.Round(units)) > 1e-4 {
				t.Fatalf("timestamp %v not on 30fps grid", ts)
			}
		}
		if ch.Path == gltf.PathRotation {
			for i := 0; i+3 < len(ch.Values); i += 4 {
				x, y, z, w := float64(ch.Values[i]), float64(ch.Values[i+1]), float64(ch.Values[i+2]), float64(ch.Values[i+3])
				norm := math.Sqrt(x*x + y*y + z*z + w*w)
				if math.Abs(norm-1.0) > 1e-5 {
					t.Fatalf("non-unit quaternion norm=%v at key %d", norm, i/4)
				}
			}
		}
	}
}

func TestAnimSnapSteppedOn2sAndModes(t *testing.T) {
	dir := t.TempDir()
	inPath := asnpWriteFile(t, dir, "walk.glb", asnpBuildTestGLB(t, false))

	// Stepped on 2s at 24fps (gridStep = 2/24 = 1/12s).
	out2s := filepath.Join(dir, "walk_2s.glb")
	rep, err := SnapAnimGLB(inPath, out2s, AnimSnapOptions{
		FPS:     24,
		Step:    2,
		Mode:    "floor",
		Stepped: true,
	})
	if err != nil {
		t.Fatalf("SnapAnimGLB 2s: %v", err)
	}
	if !rep.Stepped || rep.Step != 2 || rep.FPS != 24 || rep.Mode != "floor" {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if rep.DuplicatesRemoved == 0 {
		t.Fatalf("expected duplicates removed when snapping to 2s grid: %+v", rep)
	}

	raw, err := os.ReadFile(out2s)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	gridStep := 2.0 / 24.0
	for _, ch := range doc.Animations[0].Channels {
		if ch.Interpolation != gltf.InterpolationStep {
			t.Fatalf("expected STEP interpolation, got %v", ch.Interpolation)
		}
		for i, ts := range ch.Times {
			if i > 0 && ts <= ch.Times[i-1] {
				t.Fatalf("non-increasing timestamps: %v <= %v", ts, ch.Times[i-1])
			}
			units := float64(ts) / gridStep
			if math.Abs(units-math.Round(units)) > 1e-4 {
				t.Fatalf("timestamp %v not on 24fps/step=2 grid", ts)
			}
		}
	}

	// Ceil mode with dedup disabled.
	outCeil := filepath.Join(dir, "walk_ceil.glb")
	repCeil, err := SnapAnimGLB(inPath, outCeil, AnimSnapOptions{
		FPS:           30,
		Step:          1,
		Mode:          "ceil",
		Dedup:         false,
		DedupExplicit: true,
	})
	if err != nil {
		t.Fatalf("SnapAnimGLB ceil: %v", err)
	}
	if repCeil.DuplicatesRemoved != 0 || repCeil.KeyframesAfter != repCeil.KeyframesBefore {
		t.Fatalf("dedup=false should preserve keyframe count: %+v", repCeil)
	}
	rawCeil, err := os.ReadFile(outCeil)
	if err != nil {
		t.Fatal(err)
	}
	docCeil, err := gltf.Load(rawCeil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// First keyframe was 0.002s -> ceil on 30fps grid snaps to 1/30s.
	gotFirst := float64(docCeil.Animations[0].Channels[0].Times[0])
	if math.Abs(gotFirst-(1.0/30.0)) > 1e-4 {
		t.Fatalf("ceil first keyframe = %v, want %v", gotFirst, 1.0/30.0)
	}
}

func TestAnimSnapChannelsFilterAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := asnpWriteFile(t, dir, "walk.glb", asnpBuildTestGLB(t, false))
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := AnimSnapOptions{
		FPS:      30,
		Step:     2,
		Stepped:  true,
		Channels: "translation",
	}
	rep, err := SnapAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("SnapAnimGLB: %v", err)
	}
	if rep.ChannelsSnapped != 1 {
		t.Fatalf("channelsSnapped = %d, want 1", rep.ChannelsSnapped)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path == gltf.PathTranslation {
			if ch.Interpolation != gltf.InterpolationStep {
				t.Fatalf("translation channel should be STEP, got %v", ch.Interpolation)
			}
		} else if ch.Path == gltf.PathRotation {
			if ch.Interpolation != gltf.InterpolationLinear {
				t.Fatalf("rotation channel should remain LINEAR, got %v", ch.Interpolation)
			}
			if math.Abs(float64(ch.Times[0])-0.002) > 1e-5 {
				t.Fatalf("rotation channel should remain unsnapped, got t[0]=%v", ch.Times[0])
			}
		}
	}

	if _, err := SnapAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("SnapAnimGLB run 2: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("SnapAnimGLB is not byte-deterministic")
	}
}

func TestAnimSnapErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := asnpWriteFile(t, dir, "walk.glb", asnpBuildTestGLB(t, false))
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		in   string
		out  string
		opts AnimSnapOptions
	}{
		{"empty input", "", outPath, AnimSnapOptions{}},
		{"empty output", inPath, "", AnimSnapOptions{}},
		{"fps too low", inPath, outPath, AnimSnapOptions{FPS: 0.5}},
		{"fps too high", inPath, outPath, AnimSnapOptions{FPS: 300}},
		{"step too low", inPath, outPath, AnimSnapOptions{Step: -1}},
		{"step too high", inPath, outPath, AnimSnapOptions{Step: 13}},
		{"bad mode", inPath, outPath, AnimSnapOptions{Mode: "roundup"}},
		{"bad channels", inPath, outPath, AnimSnapOptions{Channels: "translation,bogus"}},
		{"missing clip", inPath, outPath, AnimSnapOptions{Clip: "nonexistent"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SnapAnimGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
