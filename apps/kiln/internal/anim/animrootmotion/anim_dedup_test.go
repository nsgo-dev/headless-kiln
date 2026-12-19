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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type addpTestChannel struct {
	node   int
	path   string
	interp string
	times  []float32
	vals   []float32
}

type addpTestClip struct {
	name     string
	channels []addpTestChannel
}

func addpBuildTestGLB(t *testing.T, nodes []map[string]any, clips []addpTestClip) []byte {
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
		samplers := make([]map[string]any, 0, len(clip.channels))
		channels := make([]map[string]any, 0, len(clip.channels))
		for _, ch := range clip.channels {
			tAcc := addFloatAcc(ch.times, "SCALAR", 1, true)
			typ, comps := "VEC3", 3
			switch ch.path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			vAcc := addFloatAcc(ch.vals, typ, comps, false)
			interp := ch.interp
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
				"target":  map[string]any{"node": ch.node, "path": ch.path},
			})
		}
		animations = append(animations, map[string]any{
			"name":     clip.name,
			"samplers": samplers,
			"channels": channels,
		})
	}

	rootNodes := make([]int, len(nodes))
	for i := range nodes {
		rootNodes[i] = i
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": rootNodes},
		},
		"nodes": nodes,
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

func addpWriteTemp(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnimDedupLinearTranslationRamp(t *testing.T) {
	dir := t.TempDir()
	const n = 20
	times := make([]float32, n)
	vals := make([]float32, 0, n*3)
	for i := range n {
		u := float32(i) / float32(n-1)
		times[i] = u * 2.0
		vals = append(vals, u*10.0, u*4.0-2.0, u*3.0)
	}

	glb := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0}},
		[]addpTestClip{{
			name: "ramp",
			channels: []addpTestChannel{{
				node:   0,
				path:   "translation",
				interp: "LINEAR",
				times:  times,
				vals:   vals,
			}},
		}},
	)
	inPath := addpWriteTemp(t, dir, "in.glb", glb)
	outPath := filepath.Join(dir, "out.glb")

	rep, err := animslice.DedupAnimGLB(inPath, outPath, animslice.DefaultAnimDedupOptions())
	if err != nil {
		t.Fatalf("DedupAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.ChannelsProcessed != 1 || rep.ChannelsDropped != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.KeyframesBefore != 20 || rep.KeyframesAfter != 2 || rep.KeyframesRemoved != 18 {
		t.Fatalf("expected 20->2 keyframes, got %+v", rep)
	}
	if rep.ReductionPercent != 90 {
		t.Fatalf("expected 90%% reduction, got %v", rep.ReductionPercent)
	}
	if rep.OutputBytes >= rep.InputBytes {
		t.Fatalf("expected OutputBytes < InputBytes, got %d >= %d", rep.OutputBytes, rep.InputBytes)
	}

	outRaw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outRaw, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if len(ch.Times) != 2 {
		t.Fatalf("expected 2 keyframes in output, got %d", len(ch.Times))
	}
	if ch.Times[0] != 0 || math.Abs(float64(ch.Times[1]-2.0)) > 1e-6 {
		t.Fatalf("unexpected endpoints: %v", ch.Times)
	}
	// Verify zero reconstruction error at all original sample times.
	for i := range n {
		u := float64(times[i]) / 2.0
		gotX := float64(ch.Values[0]) + u*(float64(ch.Values[3])-float64(ch.Values[0]))
		gotY := float64(ch.Values[1]) + u*(float64(ch.Values[4])-float64(ch.Values[1]))
		gotZ := float64(ch.Values[2]) + u*(float64(ch.Values[5])-float64(ch.Values[2]))
		if math.Abs(gotX-float64(vals[i*3])) > 1e-5 ||
			math.Abs(gotY-float64(vals[i*3+1])) > 1e-5 ||
			math.Abs(gotZ-float64(vals[i*3+2])) > 1e-5 {
			t.Fatalf("frame %d reconstruction mismatch", i)
		}
	}
}

func TestAnimDedupConstantTrackAndDropStatic(t *testing.T) {
	dir := t.TempDir()
	const n = 15
	times := make([]float32, n)
	restVals := make([]float32, 0, n*3)
	offsetVals := make([]float32, 0, n*3)
	for i := range n {
		times[i] = float32(i) * 0.1
		restVals = append(restVals, 1.0, 2.0, 3.0)
		offsetVals = append(offsetVals, 5.0, 2.0, 3.0)
	}

	// Single constant track matching node rest pose.
	glbRest := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0, "translation": []float32{1, 2, 3}}},
		[]addpTestClip{{
			name: "idle",
			channels: []addpTestChannel{{
				node:   0,
				path:   "translation",
				interp: "LINEAR",
				times:  times,
				vals:   restVals,
			}},
		}},
	)
	inRest := addpWriteTemp(t, dir, "rest.glb", glbRest)

	// Without DropStatic: collapses 15 -> 1 keyframe, keeps channel.
	outKeep := filepath.Join(dir, "keep.glb")
	repKeep, err := animslice.DedupAnimGLB(inRest, outKeep, animslice.DefaultAnimDedupOptions())
	if err != nil {
		t.Fatalf("DedupAnimGLB keep: %v", err)
	}
	if repKeep.KeyframesBefore != 15 || repKeep.KeyframesAfter != 1 || repKeep.ChannelsDropped != 0 {
		t.Fatalf("expected 15->1 with 0 dropped, got %+v", repKeep)
	}
	rawKeep, _ := os.ReadFile(outKeep)
	docKeep, err := gltf.Load(rawKeep, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(docKeep.Animations[0].Channels) != 1 || len(docKeep.Animations[0].Channels[0].Times) != 1 {
		t.Fatalf("expected 1 channel with 1 keyframe, got %d channels", len(docKeep.Animations[0].Channels))
	}

	// With DropStatic: drops matching rest-pose channel completely (0 channels).
	outDrop := filepath.Join(dir, "drop.glb")
	optsDrop := animslice.DefaultAnimDedupOptions()
	optsDrop.DropStatic = true
	repDrop, err := animslice.DedupAnimGLB(inRest, outDrop, optsDrop)
	if err != nil {
		t.Fatalf("DedupAnimGLB drop: %v", err)
	}
	if repDrop.ChannelsDropped != 1 || repDrop.KeyframesAfter != 0 || repDrop.KeyframesRemoved != 15 {
		t.Fatalf("expected 1 channel dropped and 0 keyframes, got %+v", repDrop)
	}
	rawDrop, _ := os.ReadFile(outDrop)
	docDrop, err := gltf.Load(rawDrop, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(docDrop.Animations[0].Channels) != 0 {
		t.Fatalf("expected 0 channels after drop-static, got %d", len(docDrop.Animations[0].Channels))
	}

	// With DropStatic on a constant track that differs from node rest pose: collapses to 1 keyframe, NOT dropped.
	glbOffset := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0, "translation": []float32{1, 2, 3}}},
		[]addpTestClip{{
			name: "offset",
			channels: []addpTestChannel{{
				node:   0,
				path:   "translation",
				interp: "LINEAR",
				times:  times,
				vals:   offsetVals,
			}},
		}},
	)
	inOffset := addpWriteTemp(t, dir, "offset.glb", glbOffset)
	outOffset := filepath.Join(dir, "offset_out.glb")
	repOffset, err := animslice.DedupAnimGLB(inOffset, outOffset, optsDrop)
	if err != nil {
		t.Fatalf("DedupAnimGLB offset: %v", err)
	}
	if repOffset.ChannelsDropped != 0 || repOffset.KeyframesAfter != 1 {
		t.Fatalf("expected non-rest constant track kept with 1 keyframe, got %+v", repOffset)
	}
}

func TestAnimDedupSlerpRotationArcAndCorner(t *testing.T) {
	dir := t.TempDir()

	// Leg 1 (t=0..1, 10 steps): smooth SLERP from identity to 90 deg around Y.
	// Leg 2 (t=1..2, 10 steps): sharp corner, smooth SLERP from 90 deg Y to 90 deg X.
	qStart := animslice.AddpQuat{X: 0, Y: 0, Z: 0, W: 1}
	qCorner := animslice.AddpQuat{X: 0, Y: math.Sin(math.Pi / 4), Z: 0, W: math.Cos(math.Pi / 4)}
	qEnd := animslice.AddpQuat{X: math.Sin(math.Pi / 4), Y: 0, Z: 0, W: math.Cos(math.Pi / 4)}

	var times []float32
	var vals []float32
	for i := range 10 {
		u := float64(i) / 10.0
		q := animslice.AddpQuatSlerp(qStart, qCorner, u)
		times = append(times, float32(u))
		vals = append(vals, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
	}
	for i := 0; i <= 10; i++ {
		u := float64(i) / 10.0
		q := animslice.AddpQuatSlerp(qCorner, qEnd, u)
		times = append(times, float32(1.0+u))
		vals = append(vals, float32(q.X), float32(q.Y), float32(q.Z), float32(q.W))
	}

	glb := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Bone", "mesh": 0}},
		[]addpTestClip{{
			name: "turn",
			channels: []addpTestChannel{{
				node:   0,
				path:   "rotation",
				interp: "LINEAR",
				times:  times,
				vals:   vals,
			}},
		}},
	)
	inPath := addpWriteTemp(t, dir, "rot.glb", glb)
	outPath := filepath.Join(dir, "rot_out.glb")

	rep, err := animslice.DedupAnimGLB(inPath, outPath, animslice.DefaultAnimDedupOptions())
	if err != nil {
		t.Fatalf("DedupAnimGLB: %v", err)
	}
	if rep.KeyframesBefore != 21 || rep.KeyframesAfter != 3 {
		t.Fatalf("expected 21->3 keyframes (start, corner, end), got %+v", rep)
	}

	raw, _ := os.ReadFile(outPath)
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch := doc.Animations[0].Channels[0]
	if math.Abs(float64(ch.Times[0]-0.0)) > 1e-5 ||
		math.Abs(float64(ch.Times[1]-1.0)) > 1e-5 ||
		math.Abs(float64(ch.Times[2]-2.0)) > 1e-5 {
		t.Fatalf("corner timestamp not preserved: %v", ch.Times)
	}
	gotCorner := animslice.AddpQuatFromSlice(ch.Values[4:8])
	if deg := animslice.AddpQuatAngleDeg(gotCorner, qCorner); deg > 1e-3 {
		t.Fatalf("corner quaternion drifted by %.4f deg", deg)
	}
}

func TestAnimDedupStepCollapse(t *testing.T) {
	dir := t.TempDir()
	times := []float32{0.0, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6}
	vals := []float32{
		1, 1, 1,
		1, 1, 1,
		1, 1, 1,
		2, 2, 2,
		2, 2, 2,
		0.5, 0.5, 0.5,
		0.5, 0.5, 0.5,
	}

	glb := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0}},
		[]addpTestClip{{
			name: "step",
			channels: []addpTestChannel{{
				node:   0,
				path:   "scale",
				interp: "STEP",
				times:  times,
				vals:   vals,
			}},
		}},
	)
	inPath := addpWriteTemp(t, dir, "step.glb", glb)
	outPath := filepath.Join(dir, "step_out.glb")

	rep, err := animslice.DedupAnimGLB(inPath, outPath, animslice.DefaultAnimDedupOptions())
	if err != nil {
		t.Fatalf("DedupAnimGLB: %v", err)
	}
	if rep.KeyframesBefore != 7 || rep.KeyframesAfter != 3 {
		t.Fatalf("expected 7->3 STEP keyframes, got %+v", rep)
	}

	raw, _ := os.ReadFile(outPath)
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation preserved, got %v", ch.Interpolation)
	}
	wantTimes := []float32{0.0, 0.3, 0.5}
	for i, wt := range wantTimes {
		if math.Abs(float64(ch.Times[i]-wt)) > 1e-6 {
			t.Fatalf("times[%d] = %v, want %v", i, ch.Times[i], wt)
		}
	}
}

func TestAnimDedupDeterminismAndFilters(t *testing.T) {
	dir := t.TempDir()
	times := make([]float32, 12)
	trans := make([]float32, 0, 36)
	scale := make([]float32, 0, 36)
	for i := range 12 {
		u := float32(i) / 11.0
		times[i] = u
		trans = append(trans, u*3.0, 0, 0)
		scale = append(scale, 1+u, 1+u, 1+u)
	}

	glb := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0}},
		[]addpTestClip{
			{
				name: "walk",
				channels: []addpTestChannel{
					{node: 0, path: "translation", interp: "LINEAR", times: times, vals: trans},
					{node: 0, path: "scale", interp: "LINEAR", times: times, vals: scale},
				},
			},
			{
				name: "idle",
				channels: []addpTestChannel{
					{node: 0, path: "translation", interp: "LINEAR", times: times, vals: trans},
				},
			},
		},
	)
	inPath := addpWriteTemp(t, dir, "multi.glb", glb)
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := animslice.DefaultAnimDedupOptions()
	opts.Clip = "walk"
	opts.Channels = "translation"

	rep1, err := animslice.DedupAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := animslice.DedupAnimGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.ClipsProcessed != 1 || rep1.ChannelsProcessed != 1 {
		t.Fatalf("expected 1 clip / 1 channel processed, got %+v", rep1)
	}
	if rep1.KeyframesBefore != 24 || rep1.KeyframesAfter != 14 {
		t.Fatalf("expected translation 12->2 and scale 12->12 (total 24->14), got %+v", rep1)
	}
	if rep1.OutputBytes != rep2.OutputBytes {
		t.Fatalf("non-deterministic output size: %d vs %d", rep1.OutputBytes, rep2.OutputBytes)
	}
	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("output GLB bytes are not deterministic across repeated runs")
	}

	// Verify untouched clip "idle" still has all 12 keyframes.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations[1].Channels[0].Times) != 12 {
		t.Fatalf("untouched clip idle was modified: got %d keyframes", len(doc.Animations[1].Channels[0].Times))
	}
}

func TestAnimDedupInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	glb := addpBuildTestGLB(t,
		[]map[string]any{{"name": "Root", "mesh": 0}},
		[]addpTestClip{{
			name: "walk",
			channels: []addpTestChannel{{
				node:  0,
				path:  "translation",
				times: []float32{0, 1},
				vals:  []float32{0, 0, 0, 1, 0, 0},
			}},
		}},
	)
	inPath := addpWriteTemp(t, dir, "in.glb", glb)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		in   string
		out  string
		opts animslice.AnimDedupOptions
	}{
		{"empty input", "", outPath, animslice.DefaultAnimDedupOptions()},
		{"empty output", inPath, "", animslice.DefaultAnimDedupOptions()},
		{"negative posTol", inPath, outPath, animslice.AnimDedupOptions{PosTol: -0.1, PosTolSet: true}},
		{"nan rotTol", inPath, outPath, animslice.AnimDedupOptions{RotTolDeg: math.NaN(), RotTolSet: true}},
		{"inf scaleTol", inPath, outPath, animslice.AnimDedupOptions{ScaleTol: math.Inf(1), ScaleTolSet: true}},
		{"negative weightTol", inPath, outPath, animslice.AnimDedupOptions{WeightTol: -1, WeightTolSet: true}},
		{"bad channel", inPath, outPath, animslice.AnimDedupOptions{Channels: "bogus"}},
		{"missing clip", inPath, outPath, animslice.AnimDedupOptions{Clip: "nonexistent"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := animslice.DedupAnimGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
