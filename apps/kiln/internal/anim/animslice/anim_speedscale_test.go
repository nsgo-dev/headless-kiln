package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type asscTestClipSpec struct {
	Name          string
	Interpolation string // "LINEAR", "STEP", "CUBICSPLINE"
	Times         []float32
	Values        []float32
	Path          string // "translation", "rotation", "scale"
}

func asscBuildTestGLB(t *testing.T, clips []asscTestClipSpec) []byte {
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

	anims := make([]map[string]any, 0, len(clips))
	for _, c := range clips {
		path := c.Path
		if path == "" {
			path = "translation"
		}
		typ, comps := "VEC3", 3
		if path == "rotation" {
			typ, comps = "VEC4", 4
		}
		interp := c.Interpolation
		if interp == "" {
			interp = "LINEAR"
		}
		tAcc := addFloatAcc(c.Times, "SCALAR", 1, true)
		vAcc := addFloatAcc(c.Values, typ, comps, false)
		anims = append(anims, map[string]any{
			"name": c.Name,
			"samplers": []map[string]any{
				{"input": tAcc, "output": vAcc, "interpolation": interp},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": path}},
			},
		})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Root", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"materials": []map[string]any{
			{"name": "Mat0", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{1, 1, 1, 1}}},
		},
		"animations":  anims,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	return out
}

func asscExtractJSONChunk(t *testing.T, glb []byte) map[string]any {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("glb too short: %d", len(glb))
	}
	jLen := binary.LittleEndian.Uint32(glb[12:16])
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatalf("unmarshal json chunk: %v", err)
	}
	return doc
}

func TestAnimSpeedScaleMultiplier(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "attack",
			Times:  []float32{0.0, 0.5, 1.0, 2.0},
			Values: []float32{0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9},
		},
	})

	opts := DefaultAnimSpeedScaleOptions()
	opts.Speed = 2.0
	out, rep, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes failed: %v", err)
	}

	if rep.ProcessedClips != 1 {
		t.Fatalf("ProcessedClips = %d, want 1", rep.ProcessedClips)
	}
	c := rep.Clips[0]
	if c.Name != "attack" {
		t.Errorf("Name = %q, want attack", c.Name)
	}
	if math.Abs(c.OrigDuration-2.0) > 1e-5 {
		t.Errorf("OrigDuration = %g, want 2.0", c.OrigDuration)
	}
	if math.Abs(c.NewDuration-1.0) > 1e-5 {
		t.Errorf("NewDuration = %g, want 1.0", c.NewDuration)
	}
	if math.Abs(c.EffectiveSpeed-2.0) > 1e-5 {
		t.Errorf("EffectiveSpeed = %g, want 2.0", c.EffectiveSpeed)
	}
	if c.Keyframes != 4 || c.Channels != 1 {
		t.Errorf("Keyframes=%d Channels=%d, want 4, 1", c.Keyframes, c.Channels)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	wantTimes := []float32{0.0, 0.25, 0.5, 1.0}
	gotTimes := doc.Animations[0].Channels[0].Times
	if len(gotTimes) != len(wantTimes) {
		t.Fatalf("times len = %d, want %d", len(gotTimes), len(wantTimes))
	}
	for i := range wantTimes {
		if math.Abs(float64(gotTimes[i]-wantTimes[i])) > 1e-6 {
			t.Errorf("time[%d] = %g, want %g", i, gotTimes[i], wantTimes[i])
		}
	}

	// Verify accessor min/max were updated in GLB JSON.
	raw := asscExtractJSONChunk(t, out)
	anims := raw["animations"].([]any)
	samplers := anims[0].(map[string]any)["samplers"].([]any)
	inputIdx := int(samplers[0].(map[string]any)["input"].(float64))
	accs := raw["accessors"].([]any)
	acc := accs[inputIdx].(map[string]any)
	minArr := acc["min"].([]any)
	maxArr := acc["max"].([]any)
	if math.Abs(minArr[0].(float64)-0.0) > 1e-6 || math.Abs(maxArr[0].(float64)-1.0) > 1e-6 {
		t.Errorf("accessor min/max = %v/%v, want [0]/[1]", minArr, maxArr)
	}
}

func TestAnimSpeedScaleTargetDuration(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "dodge",
			Times:  []float32{0.0, 1.0, 2.0},
			Values: []float32{0, 0, 0, 2, 0, 0, 4, 0, 0},
		},
	})

	opts := DefaultAnimSpeedScaleOptions()
	opts.Speed = 1.5 // should be overridden by TargetDuration
	opts.TargetDuration = 0.5

	out, rep, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes failed: %v", err)
	}
	c := rep.Clips[0]
	if math.Abs(c.NewDuration-0.5) > 1e-5 {
		t.Errorf("NewDuration = %g, want 0.5", c.NewDuration)
	}
	if math.Abs(c.EffectiveSpeed-4.0) > 1e-5 {
		t.Errorf("EffectiveSpeed = %g, want 4.0", c.EffectiveSpeed)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	wantTimes := []float32{0.0, 0.25, 0.5}
	gotTimes := doc.Animations[0].Channels[0].Times
	for i := range wantTimes {
		if math.Abs(float64(gotTimes[i]-wantTimes[i])) > 1e-6 {
			t.Errorf("time[%d] = %g, want %g", i, gotTimes[i], wantTimes[i])
		}
	}
}

func TestAnimSpeedScaleCubicSplineTangents(t *testing.T) {
	// 2 keyframes, VEC3 CUBICSPLINE: [in0, val0, out0, in1, val1, out1]
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:          "spline",
			Interpolation: "CUBICSPLINE",
			Times:         []float32{0.0, 2.0},
			Values: []float32{
				// key 0: in=(0.1, 0.2, 0.3), val=(1, 2, 3), out=(0.4, 0.5, 0.6)
				0.1, 0.2, 0.3, 1, 2, 3, 0.4, 0.5, 0.6,
				// key 1: in=(0.7, 0.8, 0.9), val=(4, 5, 6), out=(1.0, 1.1, 1.2)
				0.7, 0.8, 0.9, 4, 5, 6, 1.0, 1.1, 1.2,
			},
		},
	})

	opts := DefaultAnimSpeedScaleOptions()
	opts.Speed = 2.0
	out, _, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes failed: %v", err)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("interpolation = %v, want CUBICSPLINE", ch.Interpolation)
	}
	// Tangents scale by effectiveSpeed (2.0); values stay unchanged.
	wantVals := []float32{
		0.2, 0.4, 0.6, 1, 2, 3, 0.8, 1.0, 1.2,
		1.4, 1.6, 1.8, 4, 5, 6, 2.0, 2.2, 2.4,
	}
	if len(ch.Values) != len(wantVals) {
		t.Fatalf("values len = %d, want %d", len(ch.Values), len(wantVals))
	}
	for i := range wantVals {
		if math.Abs(float64(ch.Values[i]-wantVals[i])) > 1e-5 {
			t.Errorf("val[%d] = %g, want %g", i, ch.Values[i], wantVals[i])
		}
	}

	// Now test CUBICSPLINE + Reverse + Speed=2.0:
	// Reverse swaps in/out and negates both, then scales tangents by 2.0.
	opts.Reverse = true
	outRev, _, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes reverse failed: %v", err)
	}
	docRev, err := gltf.Load(outRev, nil)
	if err != nil {
		t.Fatalf("load reversed output: %v", err)
	}
	chRev := docRev.Animations[0].Channels[0]
	// New key 0 comes from old key 1: in' = -out1*2, val' = val1, out' = -in1*2
	// New key 1 comes from old key 0: in' = -out0*2, val' = val0, out' = -in0*2
	wantRevVals := []float32{
		-2.0, -2.2, -2.4, 4, 5, 6, -1.4, -1.6, -1.8,
		-0.8, -1.0, -1.2, 1, 2, 3, -0.2, -0.4, -0.6,
	}
	for i := range wantRevVals {
		if math.Abs(float64(chRev.Values[i]-wantRevVals[i])) > 1e-5 {
			t.Errorf("rev val[%d] = %g, want %g", i, chRev.Values[i], wantRevVals[i])
		}
	}
}

func TestAnimSpeedScaleReverseAndRebase(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "walk",
			Times:  []float32{0.5, 1.0, 2.5},
			Values: []float32{1, 0, 0, 2, 0, 0, 3, 0, 0},
		},
	})

	opts := DefaultAnimSpeedScaleOptions()
	opts.RebaseZero = true
	opts.Reverse = true
	opts.Speed = 2.0

	out, rep, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes failed: %v", err)
	}
	if math.Abs(rep.Clips[0].OrigDuration-2.0) > 1e-5 || math.Abs(rep.Clips[0].NewDuration-1.0) > 1e-5 {
		t.Fatalf("durations = %g -> %g, want 2.0 -> 1.0", rep.Clips[0].OrigDuration, rep.Clips[0].NewDuration)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	// Rebased: [0.0, 0.5, 2.0] -> Reversed: [0.0, 1.5, 2.0] -> Scaled /2: [0.0, 0.75, 1.0]
	wantTimes := []float32{0.0, 0.75, 1.0}
	for i := range wantTimes {
		if math.Abs(float64(ch.Times[i]-wantTimes[i])) > 1e-6 {
			t.Errorf("time[%d] = %g, want %g", i, ch.Times[i], wantTimes[i])
		}
	}
	// Values reversed: t=0 has old end pose (3,0,0), t=1.0 has old start pose (1,0,0)
	if ch.Values[0] != 3 || ch.Values[3] != 2 || ch.Values[6] != 1 {
		t.Errorf("reversed X values = [%g, %g, %g], want [3, 2, 1]", ch.Values[0], ch.Values[3], ch.Values[6])
	}
}

func TestAnimSpeedScaleClipIsolationAndIndex(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "idle",
			Times:  []float32{0.0, 2.0},
			Values: []float32{0, 0, 0, 1, 0, 0},
		},
		{
			Name:   "attack",
			Times:  []float32{0.0, 2.0},
			Values: []float32{0, 0, 0, 5, 0, 0},
		},
	})

	// Isolate by name.
	opts := DefaultAnimSpeedScaleOptions()
	opts.Speed = 2.0
	opts.Clip = "attack"
	out, rep, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes by name failed: %v", err)
	}
	if rep.ProcessedClips != 1 || rep.Clips[0].Name != "attack" {
		t.Fatalf("report = %+v, want 1 clip 'attack'", rep)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	if doc.Animations[0].Channels[0].Times[1] != 2.0 {
		t.Errorf("untouched clip 'idle' end time = %g, want 2.0", doc.Animations[0].Channels[0].Times[1])
	}
	if doc.Animations[1].Channels[0].Times[1] != 1.0 {
		t.Errorf("scaled clip 'attack' end time = %g, want 1.0", doc.Animations[1].Channels[0].Times[1])
	}

	// Isolate by 0-based index.
	opts.Clip = "0"
	outIdx, repIdx, err := ScaleAnimSpeedGLBBytes(in, opts)
	if err != nil {
		t.Fatalf("ScaleAnimSpeedGLBBytes by index failed: %v", err)
	}
	if repIdx.ProcessedClips != 1 || repIdx.Clips[0].Name != "idle" {
		t.Fatalf("report by index = %+v, want 1 clip 'idle'", repIdx)
	}
	docIdx, err := gltf.Load(outIdx, nil)
	if err != nil {
		t.Fatalf("load index output: %v", err)
	}
	if docIdx.Animations[0].Channels[0].Times[1] != 1.0 {
		t.Errorf("scaled clip 'idle' end time = %g, want 1.0", docIdx.Animations[0].Channels[0].Times[1])
	}
	if docIdx.Animations[1].Channels[0].Times[1] != 2.0 {
		t.Errorf("untouched clip 'attack' end time = %g, want 2.0", docIdx.Animations[1].Channels[0].Times[1])
	}
}

func TestAnimSpeedScaleDeterminismAndRoundTrip(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "run",
			Times:  []float32{0.0, 0.5, 1.0},
			Values: []float32{0, 0, 0, 1, 1, 1, 2, 2, 2},
		},
	})
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath1 := filepath.Join(dir, "out1.glb")
	outPath2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, in, 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimSpeedScaleOptions()
	opts.Speed = 1.5
	rep1, err := ScaleAnimSpeedGLB(inPath, outPath1, opts)
	if err != nil {
		t.Fatalf("first ScaleAnimSpeedGLB failed: %v", err)
	}
	rep2, err := ScaleAnimSpeedGLB(inPath, outPath2, opts)
	if err != nil {
		t.Fatalf("second ScaleAnimSpeedGLB failed: %v", err)
	}

	b1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("ScaleAnimSpeedGLB is not deterministic across runs")
	}
	if rep1.ProcessedClips != 1 || rep2.ProcessedClips != 1 {
		t.Fatalf("unexpected ProcessedClips: %d, %d", rep1.ProcessedClips, rep2.ProcessedClips)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("round-trip load failed: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Materials) != 1 || len(doc.Nodes) != 1 {
		t.Errorf("meshes/materials/nodes not preserved: meshes=%d materials=%d nodes=%d",
			len(doc.Meshes), len(doc.Materials), len(doc.Nodes))
	}
}

func TestAnimSpeedScaleErrors(t *testing.T) {
	in := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "idle",
			Times:  []float32{0.0, 1.0},
			Values: []float32{0, 0, 0, 1, 0, 0},
		},
	})

	cases := []struct {
		name string
		in   []byte
		opts AnimSpeedScaleOptions
	}{
		{"empty input", nil, DefaultAnimSpeedScaleOptions()},
		{"zero speed", in, AnimSpeedScaleOptions{Speed: 0}},
		{"negative speed", in, AnimSpeedScaleOptions{Speed: -1.5}},
		{"nan speed", in, AnimSpeedScaleOptions{Speed: math.NaN()}},
		{"negative target duration", in, AnimSpeedScaleOptions{Speed: 1.0, TargetDuration: -0.5}},
		{"unknown clip", in, AnimSpeedScaleOptions{Speed: 1.0, Clip: "missing"}},
		{"out of range index", in, AnimSpeedScaleOptions{Speed: 1.0, Clip: "5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := ScaleAnimSpeedGLBBytes(tc.in, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	// Zero-duration clip with TargetDuration > 0 must error.
	zeroDur := asscBuildTestGLB(t, []asscTestClipSpec{
		{
			Name:   "pose",
			Times:  []float32{0.0},
			Values: []float32{0, 0, 0},
		},
	})
	if _, _, err := ScaleAnimSpeedGLBBytes(zeroDur, AnimSpeedScaleOptions{Speed: 1.0, TargetDuration: 1.0}); err == nil {
		t.Fatal("expected error for zero-duration clip with TargetDuration > 0")
	}
}
