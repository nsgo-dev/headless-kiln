package animclipedit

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

func arevRotY(deg float64) (float32, float32, float32, float32) {
	h := deg * math.Pi / 360.0
	return 0, float32(math.Sin(h)), 0, float32(math.Cos(h))
}

func arevBuildTestGLB(t *testing.T, cubic bool, withShortChannel bool) []byte {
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

	// Clip 0: "door_open" with asymmetric timestamps [0.0, 0.3, 1.0] (dur = 1.0).
	tDoor := addFloatAcc([]float32{0.0, 0.3, 1.0}, "SCALAR", 1, true)
	var transAcc int
	transInterp := "LINEAR"
	if cubic {
		transInterp = "CUBICSPLINE"
		// Asymmetric in/out tangents for each of 3 keyframes:
		// key 0 (t=0.0): in=(0,0,0),       val=(0,0,0),   out=(2.5, 1.0, 0)
		// key 1 (t=0.3): in=(1.5, -0.5,0), val=(1,2,0),   out=(0.5, 3.0, 0)
		// key 2 (t=1.0): in=(-1.0, 2.0,0), val=(4,1,0),   out=(0,0,0)
		transAcc = addFloatAcc([]float32{
			0, 0, 0, 0, 0, 0, 2.5, 1.0, 0,
			1.5, -0.5, 0, 1, 2, 0, 0.5, 3.0, 0,
			-1.0, 2.0, 0, 4, 1, 0, 0, 0, 0,
		}, "VEC3", 3, false)
	} else {
		transAcc = addFloatAcc([]float32{
			0, 0, 0,
			1, 2, 0,
			4, 1, 0,
		}, "VEC3", 3, false)
	}

	r0x, r0y, r0z, r0w := arevRotY(0)
	r1x, r1y, r1z, r1w := arevRotY(45)
	r2x, r2y, r2z, r2w := arevRotY(90)
	rotAcc := addFloatAcc([]float32{
		r0x, r0y, r0z, r0w,
		r1x, r1y, r1z, r1w,
		r2x, r2y, r2z, r2w,
	}, "VEC4", 4, false)

	// STEP scale channel on Node 1.
	scaleAcc := addFloatAcc([]float32{
		1, 1, 1,
		1.5, 1, 1,
		2, 1, 1,
	}, "VEC3", 3, false)

	doorSamplers := []map[string]any{
		{"input": tDoor, "output": transAcc, "interpolation": transInterp},
		{"input": tDoor, "output": rotAcc, "interpolation": "LINEAR"},
		{"input": tDoor, "output": scaleAcc, "interpolation": "STEP"},
	}
	doorChannels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
		{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
		{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
	}

	if withShortChannel {
		// Shorter channel on Node 1 translation: ends at 0.5 < dur (1.0).
		tShort := addFloatAcc([]float32{0.0, 0.5}, "SCALAR", 1, true)
		var shortAcc int
		shortInterp := "LINEAR"
		if cubic {
			shortInterp = "CUBICSPLINE"
			shortAcc = addFloatAcc([]float32{
				0, 0, 0, 0, 0, 0, 1, 0, 0,
				2, 0, 0, 3, 0, 0, 0, 0, 0,
			}, "VEC3", 3, false)
		} else {
			shortAcc = addFloatAcc([]float32{0, 0, 0, 3, 0, 0}, "VEC3", 3, false)
		}
		doorSamplers = append(doorSamplers, map[string]any{
			"input": tShort, "output": shortAcc, "interpolation": shortInterp,
		})
		doorChannels = append(doorChannels, map[string]any{
			"sampler": len(doorSamplers) - 1,
			"target":  map[string]any{"node": 1, "path": "translation"},
		})
	}

	// Clip 1: "idle" (dur = 2.0) to verify untouched clips and multi-clip mode.
	tIdle := addFloatAcc([]float32{0.0, 2.0}, "SCALAR", 1, true)
	idleTransAcc := addFloatAcc([]float32{
		0, 0, 0,
		0, 5, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Door", "mesh": 0, "children": []int{1}},
			{"name": "Handle"},
		},
		"meshes": []map[string]any{
			{
				"name": "DoorMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name":     "door_open",
				"samplers": doorSamplers,
				"channels": doorChannels,
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tIdle, "output": idleTransAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		},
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

func arevEvalCubic(ch gltf.AnimationChannel, t float64) []float64 {
	n := len(ch.Times)
	s := ch.Stride
	if n == 0 {
		return nil
	}
	if t <= float64(ch.Times[0]) {
		out := make([]float64, s)
		for d := range s {
			out[d] = float64(ch.Values[s+d])
		}
		return out
	}
	if t >= float64(ch.Times[n-1]) {
		out := make([]float64, s)
		off := (3*(n-1) + 1) * s
		for d := range s {
			out[d] = float64(ch.Values[off+d])
		}
		return out
	}
	k := 0
	for k+1 < n-1 && float64(ch.Times[k+1]) < t {
		k++
	}
	t0 := float64(ch.Times[k])
	t1 := float64(ch.Times[k+1])
	dt := t1 - t0
	u := 0.0
	if dt > 0 {
		u = (t - t0) / dt
	}
	u2 := u * u
	u3 := u2 * u
	h00 := 2*u3 - 3*u2 + 1
	h10 := u3 - 2*u2 + u
	h01 := -2*u3 + 3*u2
	h11 := u3 - u2

	v0Off := (3*k + 1) * s
	b0Off := (3*k + 2) * s
	a1Off := (3 * (k + 1)) * s
	v1Off := (3*(k+1) + 1) * s

	out := make([]float64, s)
	for d := range s {
		v0 := float64(ch.Values[v0Off+d])
		b0 := float64(ch.Values[b0Off+d])
		a1 := float64(ch.Values[a1Off+d])
		v1 := float64(ch.Values[v1Off+d])
		out[d] = h00*v0 + dt*h10*b0 + h01*v1 + dt*h11*a1
	}
	return out
}

func TestAnimReverseLinearAndStep(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "door.glb")
	outPath := filepath.Join(dir, "door_rev.glb")
	if err := os.WriteFile(inPath, arevBuildTestGLB(t, false, false), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ReverseAnimGLB(inPath, outPath, AnimReverseOptions{Clip: "door_open"})
	if err != nil {
		t.Fatalf("ReverseAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.TotalAnimations != 2 || len(rep.Clips) != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	cr := rep.Clips[0]
	if cr.SourceClip != "door_open" || cr.OutputClip != "door_open" || cr.OriginalDuration != 1.0 || cr.OutputDuration != 1.0 || cr.KeyframesBefore != 9 || cr.KeyframesAfter != 9 || cr.PingPong || cr.Appended {
		t.Fatalf("unexpected clip report: %+v", cr)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 2 || len(doc.Animations) != 2 {
		t.Fatalf("asset structure not preserved: meshes=%d nodes=%d anims=%d", len(doc.Meshes), len(doc.Nodes), len(doc.Animations))
	}

	// Original times [0.0, 0.3, 1.0] -> reversed times [0.0, 0.7, 1.0].
	transCh := doc.Animations[0].Channels[0]
	wantTimes := []float32{0.0, 0.7, 1.0}
	for i, wt := range wantTimes {
		if math.Abs(float64(transCh.Times[i]-wt)) > 1e-5 {
			t.Fatalf("transCh.Times[%d] = %v, want %v", i, transCh.Times[i], wt)
		}
	}
	// Reversed translation values: (4,1,0), (1,2,0), (0,0,0).
	wantVals := []float32{4, 1, 0, 1, 2, 0, 0, 0, 0}
	for i, wv := range wantVals {
		if math.Abs(float64(transCh.Values[i]-wv)) > 1e-5 {
			t.Fatalf("transCh.Values[%d] = %v, want %v", i, transCh.Values[i], wv)
		}
	}

	// STEP interpolation preserved on scale channel.
	scaleCh := doc.Animations[0].Channels[2]
	if scaleCh.Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation, got %v", scaleCh.Interpolation)
	}
	if math.Abs(float64(scaleCh.Values[0]-2.0)) > 1e-5 || math.Abs(float64(scaleCh.Values[6]-1.0)) > 1e-5 {
		t.Fatalf("unexpected reversed STEP scale values: %v", scaleCh.Values)
	}

	// Untouched idle clip must remain (0,0,0) -> (0,5,0).
	idleCh := doc.Animations[1].Channels[0]
	if math.Abs(float64(idleCh.Values[1]-0.0)) > 1e-5 || math.Abs(float64(idleCh.Values[4]-5.0)) > 1e-5 {
		t.Fatalf("untouched idle clip was modified: %v", idleCh.Values)
	}
}

func TestAnimReverseCubicSplineMath(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cubic.glb")
	outPath := filepath.Join(dir, "cubic_rev.glb")
	rawIn := arevBuildTestGLB(t, true, false)
	if err := os.WriteFile(inPath, rawIn, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ReverseAnimGLB(inPath, outPath, AnimReverseOptions{Clip: "door_open"}); err != nil {
		t.Fatalf("ReverseAnimGLB cubic: %v", err)
	}

	origDoc, err := gltf.Load(rawIn, nil)
	if err != nil {
		t.Fatal(err)
	}
	rawOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	revDoc, err := gltf.Load(rawOut, nil)
	if err != nil {
		t.Fatal(err)
	}

	origCh := origDoc.Animations[0].Channels[0]
	revCh := revDoc.Animations[0].Channels[0]
	if revCh.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("expected CUBICSPLINE preserved, got %v", revCh.Interpolation)
	}

	// Verify exact tangent swap and negation at key 0 (from orig key 2):
	// orig key 2: in=(-1,2,0), val=(4,1,0), out=(0,0,0)
	// rev  key 0: in=(0,0,0),  val=(4,1,0), out=(1,-2,0)
	if math.Abs(float64(revCh.Values[6]-1.0)) > 1e-5 || math.Abs(float64(revCh.Values[7]+2.0)) > 1e-5 {
		t.Fatalf("unexpected rev key 0 out-tangent: %v", revCh.Values[6:9])
	}

	// Verify p_rev(u) == p_orig(dur - u) across dense sample times.
	const dur = 1.0
	for _, u := range []float64{0.0, 0.05, 0.15, 0.3, 0.5, 0.7, 0.85, 0.95, 1.0} {
		got := arevEvalCubic(revCh, u)
		want := arevEvalCubic(origCh, dur-u)
		for d := range 3 {
			if math.Abs(got[d]-want[d]) > 1e-4 {
				t.Fatalf("cubic mismatch at u=%g dim=%d: got=%g want=%g", u, d, got[d], want[d])
			}
		}
	}
}

func TestAnimReversePingPongAndShortChannel(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cubic_short.glb")
	outPath := filepath.Join(dir, "cubic_pp.glb")
	rawIn := arevBuildTestGLB(t, true, true)
	if err := os.WriteFile(inPath, rawIn, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ReverseAnimGLB(inPath, outPath, AnimReverseOptions{
		Clip:     "door_open",
		PingPong: true,
	})
	if err != nil {
		t.Fatalf("ReverseAnimGLB pingpong: %v", err)
	}
	cr := rep.Clips[0]
	if !cr.PingPong || cr.OriginalDuration != 1.0 || cr.OutputDuration != 2.0 {
		t.Fatalf("unexpected pingpong report: %+v", cr)
	}
	// Channels: 3 channels of 3 keys (2*3-1=5 each -> 15) + 1 short channel of 2 keys ending at 0.5 < 1.0 (2*2=4) = 19 keys.
	if cr.KeyframesBefore != 11 || cr.KeyframesAfter != 19 {
		t.Fatalf("unexpected keyframe counts: before=%d after=%d", cr.KeyframesBefore, cr.KeyframesAfter)
	}

	origDoc, _ := gltf.Load(rawIn, nil)
	rawOut, _ := os.ReadFile(outPath)
	ppDoc, err := gltf.Load(rawOut, nil)
	if err != nil {
		t.Fatal(err)
	}

	origCubic := origDoc.Animations[0].Channels[0]
	ppCubic := ppDoc.Animations[0].Channels[0]
	if len(ppCubic.Times) != 5 {
		t.Fatalf("expected 5 pingpong keyframes (no duplicate turnaround), got %d: %v", len(ppCubic.Times), ppCubic.Times)
	}
	wantTimes := []float32{0.0, 0.3, 1.0, 1.7, 2.0}
	for i, wt := range wantTimes {
		if math.Abs(float64(ppCubic.Times[i]-wt)) > 1e-5 {
			t.Fatalf("ppCubic.Times[%d] = %v, want %v", i, ppCubic.Times[i], wt)
		}
	}

	// Verify forward half matches orig(t) and backward half matches orig(2*dur - t), and pose(0) == pose(2*dur).
	const dur = 1.0
	for _, tSample := range []float64{0.0, 0.12, 0.3, 0.65, 1.0} {
		fwd := arevEvalCubic(ppCubic, tSample)
		bwd := arevEvalCubic(ppCubic, 2*dur-tSample)
		want := arevEvalCubic(origCubic, tSample)
		for d := range 3 {
			if math.Abs(fwd[d]-want[d]) > 1e-4 {
				t.Fatalf("pingpong forward mismatch at t=%g dim=%d: got=%g want=%g", tSample, d, fwd[d], want[d])
			}
			if math.Abs(bwd[d]-want[d]) > 1e-4 {
				t.Fatalf("pingpong backward mismatch at t=%g dim=%d: got=%g want=%g", 2*dur-tSample, d, bwd[d], want[d])
			}
		}
	}

	// Verify shorter channel (ends at 0.5) holds flat on [0.5, 1.5] and mirrors on [1.5, 2.0].
	origShort := origDoc.Animations[0].Channels[3]
	ppShort := ppDoc.Animations[0].Channels[3]
	if len(ppShort.Times) != 4 {
		t.Fatalf("expected 4 keys for shorter pingpong channel, got %d: %v", len(ppShort.Times), ppShort.Times)
	}
	midHold := arevEvalCubic(ppShort, 1.0)
	if math.Abs(midHold[0]-3.0) > 1e-4 {
		t.Fatalf("expected flat hold at 3.0 on [0.5, 1.5], got %v", midHold)
	}
	bwdShort := arevEvalCubic(ppShort, 1.75)
	wantShort := arevEvalCubic(origShort, 0.25)
	if math.Abs(bwdShort[0]-wantShort[0]) > 1e-4 {
		t.Fatalf("short channel backward mismatch at t=1.75: got=%g want=%g", bwdShort[0], wantShort[0])
	}
}

func TestAnimReverseAppendNamingAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "door.glb")
	if err := os.WriteFile(inPath, arevBuildTestGLB(t, false, false), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Append with default suffix across all clips (pingpong).
	outAll1 := filepath.Join(dir, "append_all_1.glb")
	outAll2 := filepath.Join(dir, "append_all_2.glb")
	opts := AnimReverseOptions{PingPong: true, Append: true}
	rep1, err := ReverseAnimGLB(inPath, outAll1, opts)
	if err != nil {
		t.Fatalf("ReverseAnimGLB append all: %v", err)
	}
	if _, err := ReverseAnimGLB(inPath, outAll2, opts); err != nil {
		t.Fatalf("ReverseAnimGLB append all 2: %v", err)
	}
	if rep1.TotalAnimations != 4 || rep1.ClipsProcessed != 2 {
		t.Fatalf("expected 4 total anims and 2 processed, got %+v", rep1)
	}
	if rep1.Clips[0].OutputClip != "door_open_pingpong" || rep1.Clips[1].OutputClip != "idle_pingpong" {
		t.Fatalf("unexpected default appended names: %+v", rep1.Clips)
	}
	b1, _ := os.ReadFile(outAll1)
	b2, _ := os.ReadFile(outAll2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("output GLB is not deterministic")
	}

	// 2. Append single clip with custom -name.
	outCustom := filepath.Join(dir, "append_custom.glb")
	repCustom, err := ReverseAnimGLB(inPath, outCustom, AnimReverseOptions{
		Clip:   "door_open",
		Name:   "door_close",
		Append: true,
	})
	if err != nil {
		t.Fatalf("ReverseAnimGLB append custom: %v", err)
	}
	if repCustom.TotalAnimations != 3 || repCustom.Clips[0].OutputClip != "door_close" || !repCustom.Clips[0].Appended {
		t.Fatalf("unexpected custom append report: %+v", repCustom)
	}
	rawCustom, _ := os.ReadFile(outCustom)
	docCustom, err := gltf.Load(rawCustom, nil)
	if err != nil {
		t.Fatal(err)
	}
	if docCustom.Animations[0].Name != "door_open" || docCustom.Animations[1].Name != "idle" || docCustom.Animations[2].Name != "door_close" {
		t.Fatalf("unexpected animation order/names: %q, %q, %q", docCustom.Animations[0].Name, docCustom.Animations[1].Name, docCustom.Animations[2].Name)
	}
}

func TestAnimReverseErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "door.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, arevBuildTestGLB(t, false, false), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ReverseAnimGLB("", outPath, AnimReverseOptions{}); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ReverseAnimGLB(inPath, "", AnimReverseOptions{}); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ReverseAnimGLB(inPath, outPath, AnimReverseOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, err := ReverseAnimGLB(inPath, outPath, AnimReverseOptions{Name: "renamed"}); err == nil {
		t.Fatal("expected error when -name targets multiple clips")
	}
}
