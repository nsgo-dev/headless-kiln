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

type arsmTestChannelSpec struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
}

type arsmTestClipSpec struct {
	Name     string
	Channels []arsmTestChannelSpec
}

func arsmBuildTestGLB(t *testing.T, clips []arsmTestClipSpec) []byte {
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

	animations := make([]map[string]any, 0, len(clips))
	for _, clip := range clips {
		samplers := make([]map[string]any, 0, len(clip.Channels))
		channels := make([]map[string]any, 0, len(clip.Channels))
		for _, ch := range clip.Channels {
			tAcc := addFloatAcc(ch.Times, "SCALAR", 1, true)
			typ, comps := "VEC3", 3
			switch ch.Path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			vAcc := addFloatAcc(ch.Values, typ, comps, false)
			interp := ch.Interpolation
			if interp == "" {
				interp = "LINEAR"
			}
			samplers = append(samplers, map[string]any{
				"input":         tAcc,
				"output":        vAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": len(samplers) - 1,
				"target": map[string]any{
					"node": ch.Node,
					"path": ch.Path,
				},
			})
		}
		animations = append(animations, map[string]any{
			"name":     clip.Name,
			"samplers": samplers,
			"channels": channels,
		})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Child"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]any{"POSITION": posAcc}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	if len(animations) > 0 {
		doc["animations"] = animations
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test glTF JSON: %v", err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func arsmExtractGLTFJSON(t *testing.T, glb []byte) map[string]any {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("GLB too short: %d", len(glb))
	}
	jsonLen := binary.LittleEndian.Uint32(glb[12:16])
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+jsonLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON chunk: %v", err)
	}
	return doc
}

func TestAnimResampleFPSBasicLinearAndSLERP(t *testing.T) {
	// 2-keyframe 0.0s -> 1.0s translation + 90-deg Z rotation with negated second quat
	// to verify shortest-arc SLERP and hemisphere continuity.
	half90 := math.Pi / 4.0
	qEndZ := -float32(math.Sin(half90))
	qEndW := -float32(math.Cos(half90))

	inGLB := arsmBuildTestGLB(t, []arsmTestClipSpec{
		{
			Name: "Walk",
			Channels: []arsmTestChannelSpec{
				{
					Node:          0,
					Path:          "translation",
					Interpolation: "LINEAR",
					Times:         []float32{0.0, 1.0},
					Values:        []float32{0, 0, 0, 10, 20, 30},
				},
				{
					Node:          0,
					Path:          "rotation",
					Interpolation: "LINEAR",
					Times:         []float32{0.0, 1.0},
					Values:        []float32{0, 0, 0, 1, 0, 0, qEndZ, qEndW},
				},
			},
		},
	})

	opts := DefaultAnimResampleFPSOptions()
	opts.FPS = 10.0

	outGLB, rep, err := ResampleAnimFPSGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("ResampleAnimFPSGLBBytes failed: %v", err)
	}

	if rep.FPS != 10.0 {
		t.Fatalf("expected FPS=10, got %v", rep.FPS)
	}
	if rep.ProcessedClips != 1 {
		t.Fatalf("expected ProcessedClips=1, got %d", rep.ProcessedClips)
	}
	if rep.InputKeyframes != 4 || rep.OutputKeyframes != 22 {
		t.Fatalf("expected InputKeyframes=4 OutputKeyframes=22, got %d -> %d", rep.InputKeyframes, rep.OutputKeyframes)
	}
	if len(rep.Clips) != 1 {
		t.Fatalf("expected 1 clip report, got %d", len(rep.Clips))
	}
	cr := rep.Clips[0]
	if cr.Name != "Walk" || cr.Channels != 2 || cr.SamplesPerChannel != 11 {
		t.Fatalf("unexpected clip report: %+v", cr)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("unexpected output animations: %d", len(doc.Animations))
	}

	transCh := doc.Animations[0].Channels[0]
	rotCh := doc.Animations[0].Channels[1]

	if len(transCh.Times) != 11 || len(rotCh.Times) != 11 {
		t.Fatalf("expected 11 uniform keyframes, got trans=%d rot=%d", len(transCh.Times), len(rotCh.Times))
	}
	for i := range 11 {
		wantT := float32(i) * 0.1
		if math.Abs(float64(transCh.Times[i]-wantT)) > 1e-5 {
			t.Fatalf("key %d: want t=%v, got %v", i, wantT, transCh.Times[i])
		}
	}

	// Check exact midpoint (index 5, t=0.5) translation: (5, 10, 15).
	midOff := 5 * 3
	if math.Abs(float64(transCh.Values[midOff]-5)) > 1e-4 ||
		math.Abs(float64(transCh.Values[midOff+1]-10)) > 1e-4 ||
		math.Abs(float64(transCh.Values[midOff+2]-15)) > 1e-4 {
		t.Fatalf("unexpected midpoint translation: %v", transCh.Values[midOff:midOff+3])
	}

	// Check exact midpoint (index 5, t=0.5) SLERP rotation: 45 deg around Z.
	half45 := math.Pi / 8.0
	wantQZ := math.Sin(half45)
	wantQW := math.Cos(half45)
	rotMidOff := 5 * 4
	if math.Abs(float64(rotCh.Values[rotMidOff])) > 1e-5 ||
		math.Abs(float64(rotCh.Values[rotMidOff+1])) > 1e-5 ||
		math.Abs(float64(rotCh.Values[rotMidOff+2])-wantQZ) > 1e-5 ||
		math.Abs(float64(rotCh.Values[rotMidOff+3])-wantQW) > 1e-5 {
		t.Fatalf("unexpected midpoint SLERP rotation: %v (want [0 0 %v %v])", rotCh.Values[rotMidOff:rotMidOff+4], wantQZ, wantQW)
	}

	// Verify all quaternions are unit length and hemisphere-consistent (dot >= 0).
	for i := range 11 {
		o := i * 4
		n := math.Sqrt(float64(rotCh.Values[o]*rotCh.Values[o] + rotCh.Values[o+1]*rotCh.Values[o+1] +
			rotCh.Values[o+2]*rotCh.Values[o+2] + rotCh.Values[o+3]*rotCh.Values[o+3]))
		if math.Abs(n-1.0) > 1e-4 {
			t.Fatalf("key %d: non-unit quaternion norm=%v", i, n)
		}
		if i > 0 {
			p := (i - 1) * 4
			dot := rotCh.Values[p]*rotCh.Values[o] + rotCh.Values[p+1]*rotCh.Values[o+1] +
				rotCh.Values[p+2]*rotCh.Values[o+2] + rotCh.Values[p+3]*rotCh.Values[o+3]
			if dot < 0 {
				t.Fatalf("key %d: hemisphere flip detected (dot=%v)", i, dot)
			}
		}
	}

	// Verify both samplers share the exact same uniform time-grid accessor.
	rawDoc := arsmExtractGLTFJSON(t, outGLB)
	anims := rawDoc["animations"].([]any)
	samplers := anims[0].(map[string]any)["samplers"].([]any)
	in0 := int(samplers[0].(map[string]any)["input"].(float64))
	in1 := int(samplers[1].(map[string]any)["input"].(float64))
	if in0 != in1 {
		t.Fatalf("expected shared time-grid accessor across channels, got %d vs %d", in0, in1)
	}
}

func TestAnimResampleFPSCubicSpline(t *testing.T) {
	// CUBICSPLINE translation from (0,0,0) to (1,0,0) over [0, 1] with non-zero tangents:
	// v0=(0,0,0), b0=(0,4,0), a1=(0,-4,0), v1=(1,0,0)
	// At s=0.5, dt=1:
	// h00=0.5, h10=0.125, h01=0.5, h11=-0.125
	// x(0.5) = 0.5*0 + 0.125*0 + 0.5*1 + (-0.125)*0 = 0.5
	// y(0.5) = 0.5*0 + 0.125*4 + 0.5*0 + (-0.125)*(-4) = 0.5 + 0.5 = 1.0
	cubicTrans := []float32{
		// key 0: inTangent, value, outTangent
		0, 0, 0, 0, 0, 0, 0, 4, 0,
		// key 1: inTangent, value, outTangent
		0, -4, 0, 1, 0, 0, 0, 0, 0,
	}

	inGLB := arsmBuildTestGLB(t, []arsmTestClipSpec{
		{
			Name: "SplineClip",
			Channels: []arsmTestChannelSpec{
				{
					Node:          0,
					Path:          "translation",
					Interpolation: "CUBICSPLINE",
					Times:         []float32{0.0, 1.0},
					Values:        cubicTrans,
				},
			},
		},
	})

	opts := DefaultAnimResampleFPSOptions()
	opts.FPS = 4.0 // 0.0, 0.25, 0.5, 0.75, 1.0 (5 samples)

	outGLB, rep, err := ResampleAnimFPSGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("ResampleAnimFPSGLBBytes failed: %v", err)
	}
	if rep.Clips[0].SamplesPerChannel != 5 {
		t.Fatalf("expected 5 samples per channel, got %d", rep.Clips[0].SamplesPerChannel)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationLinear {
		t.Fatalf("expected baked interpolation LINEAR, got %v", ch.Interpolation)
	}
	if len(ch.Times) != 5 {
		t.Fatalf("expected 5 keys, got %d", len(ch.Times))
	}

	// Verify midpoint s=0.5 (index 2): x=0.5, y=1.0, z=0.0.
	midOff := 2 * 3
	if math.Abs(float64(ch.Values[midOff]-0.5)) > 1e-5 ||
		math.Abs(float64(ch.Values[midOff+1]-1.0)) > 1e-5 ||
		math.Abs(float64(ch.Values[midOff+2])) > 1e-5 {
		t.Fatalf("unexpected cubic Hermite midpoint: %v (want [0.5 1.0 0])", ch.Values[midOff:midOff+3])
	}
}

func TestAnimResampleFPSKeepStepAndIncludeEnd(t *testing.T) {
	inGLB := arsmBuildTestGLB(t, []arsmTestClipSpec{
		{
			Name: "StepClip",
			Channels: []arsmTestChannelSpec{
				{
					Node:          0,
					Path:          "translation",
					Interpolation: "STEP",
					Times:         []float32{0.0, 0.25},
					Values:        []float32{1, 2, 3, 4, 5, 6},
				},
				{
					Node:          1,
					Path:          "scale",
					Interpolation: "LINEAR",
					Times:         []float32{0.0, 0.25},
					Values:        []float32{1, 1, 1, 2, 2, 2},
				},
			},
		},
	})

	// KeepStep=true, IncludeEnd=true at 10 FPS over 0.25s -> grid [0.0, 0.1, 0.2, 0.25] (4 keys) for LINEAR,
	// while STEP channel remains untouched with 2 keys and STEP interpolation.
	opts := AnimResampleFPSOptions{
		FPS:        10.0,
		IncludeEnd: true,
		KeepStep:   true,
	}
	outGLB, _, err := ResampleAnimFPSGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("KeepStep=true failed: %v", err)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	stepCh := doc.Animations[0].Channels[0]
	linCh := doc.Animations[0].Channels[1]
	if stepCh.Interpolation != gltf.InterpolationStep || len(stepCh.Times) != 2 {
		t.Fatalf("expected preserved STEP channel with 2 keys, got interp=%v keys=%d", stepCh.Interpolation, len(stepCh.Times))
	}
	if linCh.Interpolation != gltf.InterpolationLinear || len(linCh.Times) != 4 || math.Abs(float64(linCh.Times[3]-0.25)) > 1e-5 {
		t.Fatalf("expected LINEAR channel with 4 keys ending at 0.25, got interp=%v times=%v", linCh.Interpolation, linCh.Times)
	}

	// KeepStep=false, IncludeEnd=false at 10 FPS over 0.25s -> grid [0.0, 0.1, 0.2] (3 keys) for both channels.
	opts2 := AnimResampleFPSOptions{
		FPS:        10.0,
		IncludeEnd: false,
		KeepStep:   false,
	}
	outGLB2, _, err := ResampleAnimFPSGLBBytes(inGLB, opts2)
	if err != nil {
		t.Fatalf("KeepStep=false failed: %v", err)
	}
	doc2, err := gltf.Load(outGLB2, nil)
	if err != nil {
		t.Fatalf("load output GLB2: %v", err)
	}
	for ci, ch := range doc2.Animations[0].Channels {
		if ch.Interpolation != gltf.InterpolationLinear {
			t.Fatalf("channel %d: expected LINEAR, got %v", ci, ch.Interpolation)
		}
		if len(ch.Times) != 3 {
			t.Fatalf("channel %d: expected 3 keys (IncludeEnd=false), got %v", ci, ch.Times)
		}
	}
}

func TestAnimResampleFPSClipIsolationDeterminismAndRoundTrip(t *testing.T) {
	inGLB := arsmBuildTestGLB(t, []arsmTestClipSpec{
		{
			Name: "Idle",
			Channels: []arsmTestChannelSpec{
				{
					Node:   0,
					Path:   "translation",
					Times:  []float32{0, 1},
					Values: []float32{0, 0, 0, 1, 0, 0},
				},
			},
		},
		{
			Name: "Run",
			Channels: []arsmTestChannelSpec{
				{
					Node:   0,
					Path:   "translation",
					Times:  []float32{0, 1},
					Values: []float32{0, 0, 0, 5, 0, 0},
				},
			},
		},
	})

	// Select second clip by 0-based index "1".
	opts := DefaultAnimResampleFPSOptions()
	opts.FPS = 5.0
	opts.Clip = "1"

	out1, rep1, err := ResampleAnimFPSGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("first resample failed: %v", err)
	}
	out2, _, err := ResampleAnimFPSGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("second resample failed: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("non-deterministic output bytes between identical runs")
	}
	if rep1.ProcessedClips != 1 || rep1.Clips[0].Name != "Run" || rep1.Clips[0].SamplesPerChannel != 6 {
		t.Fatalf("unexpected report: %+v", rep1)
	}

	doc, err := gltf.Load(out1, nil)
	if err != nil {
		t.Fatalf("load output GLB: %v", err)
	}
	if len(doc.Animations[0].Channels[0].Times) != 2 {
		t.Fatalf("untouched clip Idle should retain 2 keys, got %d", len(doc.Animations[0].Channels[0].Times))
	}
	if len(doc.Animations[1].Channels[0].Times) != 6 {
		t.Fatalf("resampled clip Run should have 6 keys, got %d", len(doc.Animations[1].Channels[0].Times))
	}

	// File round-trip with clip selected by exact name.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input file: %v", err)
	}
	opts.Clip = "Idle"
	repFile, err := ResampleAnimFPSGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ResampleAnimFPSGLB failed: %v", err)
	}
	if repFile.ProcessedClips != 1 || repFile.Clips[0].Name != "Idle" {
		t.Fatalf("unexpected file report: %+v", repFile)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output GLB on disk: %v", err)
	}
}

func TestAnimResampleFPSErrors(t *testing.T) {
	inGLB := arsmBuildTestGLB(t, []arsmTestClipSpec{
		{
			Name: "Idle",
			Channels: []arsmTestChannelSpec{
				{Node: 0, Path: "translation", Times: []float32{0, 1}, Values: []float32{0, 0, 0, 1, 0, 0}},
			},
		},
	})

	for _, badFPS := range []float64{0, -10, 0.5, 241, math.NaN(), math.Inf(1)} {
		opts := DefaultAnimResampleFPSOptions()
		opts.FPS = badFPS
		if _, _, err := ResampleAnimFPSGLBBytes(inGLB, opts); err == nil {
			t.Fatalf("expected error for FPS=%v, got nil", badFPS)
		}
	}

	opts := DefaultAnimResampleFPSOptions()
	opts.Clip = "NonExistent"
	if _, _, err := ResampleAnimFPSGLBBytes(inGLB, opts); err == nil {
		t.Fatalf("expected error for unknown clip name, got nil")
	}

	opts.Clip = "99"
	if _, _, err := ResampleAnimFPSGLBBytes(inGLB, opts); err == nil {
		t.Fatalf("expected error for out-of-range clip index, got nil")
	}

	noAnimGLB := arsmBuildTestGLB(t, nil)
	if _, _, err := ResampleAnimFPSGLBBytes(noAnimGLB, DefaultAnimResampleFPSOptions()); err == nil {
		t.Fatalf("expected error for GLB with no animations, got nil")
	}
}
