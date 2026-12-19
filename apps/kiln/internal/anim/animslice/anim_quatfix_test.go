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

type aqfxTestChannel struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
}

type aqfxTestClip struct {
	Name     string
	Channels []aqfxTestChannel
}

func aqfxBuildTestGLB(t *testing.T, clips []aqfxTestClip) []byte {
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

	var anims []map[string]any
	for _, clip := range clips {
		var samplers []map[string]any
		var channels []map[string]any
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
			sIdx := len(samplers)
			samplers = append(samplers, map[string]any{
				"input":         tAcc,
				"output":        vAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": sIdx,
				"target":  map[string]any{"node": ch.Node, "path": ch.Path},
			})
		}
		anims = append(anims, map[string]any{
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
			{"name": "Spine"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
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

func aqfxQuatNorm(vals []float32, off int) float64 {
	x := float64(vals[off+0])
	y := float64(vals[off+1])
	z := float64(vals[off+2])
	w := float64(vals[off+3])
	return math.Sqrt(x*x + y*y + z*z + w*w)
}

func aqfxQuatDot(vals []float32, offA, offB int) float64 {
	return float64(vals[offA+0])*float64(vals[offB+0]) +
		float64(vals[offA+1])*float64(vals[offB+1]) +
		float64(vals[offA+2])*float64(vals[offB+2]) +
		float64(vals[offA+3])*float64(vals[offB+3])
}

func TestAnimQuatFixLinearRepairAndContinuity(t *testing.T) {
	s30 := float32(math.Sin(15.0 * math.Pi / 180.0))
	c30 := float32(math.Cos(15.0 * math.Pi / 180.0))
	nan32 := float32(math.NaN())

	inGLB := aqfxBuildTestGLB(t, []aqfxTestClip{
		{
			Name: "walk",
			Channels: []aqfxTestChannel{
				{
					Node:          0,
					Path:          "translation",
					Interpolation: "LINEAR",
					Times:         []float32{0, 0.5, 1.0},
					Values:        []float32{1, 2, 3, 4, 5, 6, 7, 8, 9},
				},
				{
					Node:          1,
					Path:          "rotation",
					Interpolation: "LINEAR",
					Times:         []float32{0.0, 0.25, 0.5, 0.75, 1.0},
					Values: []float32{
						0, s30, 0, c30, // k0: valid unit quat
						0, -s30, 0, -c30, // k1: antipodal sign flip (-q0)
						0, 0, 0, 2.0, // k2: non-unit quaternion
						0, 0, 0, 0, // k3: zero quaternion
						nan32, 0, 0, 1, // k4: NaN quaternion
					},
				},
			},
		},
	})

	outGLB, rep, err := FixAnimQuatsGLBBytes(inGLB, DefaultAnimQuatFixOptions())
	if err != nil {
		t.Fatalf("FixAnimQuatsGLBBytes failed: %v", err)
	}
	if rep.ProcessedClips != 1 || rep.RotationChannels != 1 || rep.TotalQuaternions != 5 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.FlippedSignCount < 1 {
		t.Errorf("FlippedSignCount = %d, want >= 1", rep.FlippedSignCount)
	}
	if rep.RenormalizedCount < 1 {
		t.Errorf("RenormalizedCount = %d, want >= 1", rep.RenormalizedCount)
	}
	if rep.RepairedInvalidCount != 2 {
		t.Errorf("RepairedInvalidCount = %d, want 2 (zero + NaN)", rep.RepairedInvalidCount)
	}
	if len(rep.Clips) != 1 || rep.Clips[0].Name != "walk" {
		t.Fatalf("unexpected clip reports: %+v", rep.Clips)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("unexpected output animations/channels")
	}

	// Non-rotation translation channel must be preserved losslessly.
	trans := doc.Animations[0].Channels[0]
	wantTrans := []float32{1, 2, 3, 4, 5, 6, 7, 8, 9}
	for i, w := range wantTrans {
		if trans.Values[i] != w {
			t.Fatalf("translation[%d] = %v, want %v", i, trans.Values[i], w)
		}
	}

	// Every rotation quaternion must be unit-length and continuous with its predecessor.
	rot := doc.Animations[0].Channels[1]
	n := len(rot.Times)
	for k := range n {
		norm := aqfxQuatNorm(rot.Values, k*4)
		if math.IsNaN(norm) || math.Abs(norm-1.0) >= 1e-5 {
			t.Errorf("key %d norm = %v, want within 1e-5 of 1", k, norm)
		}
		if k > 0 {
			dot := aqfxQuatDot(rot.Values, (k-1)*4, k*4)
			if dot < 0 {
				t.Errorf("dot(q[%d], q[%d]) = %v, want >= 0", k-1, k, dot)
			}
		}
	}

	// k3 and k4 were repaired to identity (0, 0, 0, 1).
	for _, k := range []int{3, 4} {
		off := k * 4
		if rot.Values[off+0] != 0 || rot.Values[off+1] != 0 || rot.Values[off+2] != 0 || rot.Values[off+3] != 1 {
			t.Errorf("key %d = %v, want identity [0 0 0 1]", k, rot.Values[off:off+4])
		}
	}
}

func TestAnimQuatFixCubicSplineNegatesTangentsWithValue(t *testing.T) {
	s20 := float32(math.Sin(10.0 * math.Pi / 180.0))
	c20 := float32(math.Cos(10.0 * math.Pi / 180.0))

	inGLB := aqfxBuildTestGLB(t, []aqfxTestClip{
		{
			Name: "spline",
			Channels: []aqfxTestChannel{
				{
					Node:          1,
					Path:          "rotation",
					Interpolation: "CUBICSPLINE",
					Times:         []float32{0.0, 1.0},
					Values: []float32{
						// k0: inTangent, value, outTangent
						0.1, 0.2, 0.3, 0.4,
						0, s20, 0, c20,
						0.5, 0.6, 0.7, 0.8,
						// k1: inTangent, value (sign-flipped & scaled 2x), outTangent
						0.25, -0.5, 0.75, -1.0,
						0, -2 * s20, 0, -2 * c20,
						-0.1, 0.2, -0.3, 0.4,
					},
				},
			},
		},
	})

	outGLB, rep, err := FixAnimQuatsGLBBytes(inGLB, DefaultAnimQuatFixOptions())
	if err != nil {
		t.Fatalf("FixAnimQuatsGLBBytes failed: %v", err)
	}
	if rep.FlippedSignCount != 1 || rep.RenormalizedCount != 1 {
		t.Fatalf("FlippedSignCount=%d RenormalizedCount=%d, want 1/1", rep.FlippedSignCount, rep.RenormalizedCount)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("interpolation = %v, want CUBICSPLINE", ch.Interpolation)
	}
	if len(ch.Values) != 24 {
		t.Fatalf("len(values) = %d, want 24", len(ch.Values))
	}

	// k1 inTangent (indices 12..15) must be negated.
	wantIn := []float32{-0.25, 0.5, -0.75, 1.0}
	for i, w := range wantIn {
		if math.Abs(float64(ch.Values[12+i]-w)) > 1e-6 {
			t.Errorf("k1 inTangent[%d] = %v, want %v", i, ch.Values[12+i], w)
		}
	}
	// k1 value (indices 16..19) must be normalized and in the same hemisphere as k0.
	if dot := aqfxQuatDot(ch.Values, 4, 16); dot < 0.999 {
		t.Errorf("dot(k0, k1) = %v, want ~1", dot)
	}
	if norm := aqfxQuatNorm(ch.Values, 16); math.Abs(norm-1.0) >= 1e-5 {
		t.Errorf("k1 norm = %v, want 1", norm)
	}
	// k1 outTangent (indices 20..23) must be negated.
	wantOut := []float32{0.1, -0.2, 0.3, -0.4}
	for i, w := range wantOut {
		if math.Abs(float64(ch.Values[20+i]-w)) > 1e-6 {
			t.Errorf("k1 outTangent[%d] = %v, want %v", i, ch.Values[20+i], w)
		}
	}
}

func TestAnimQuatFixCanonicalStart(t *testing.T) {
	inGLB := aqfxBuildTestGLB(t, []aqfxTestClip{
		{
			Name: "negstart",
			Channels: []aqfxTestChannel{
				{
					Node:  1,
					Path:  "rotation",
					Times: []float32{0.0, 0.5, 1.0},
					Values: []float32{
						0, 0, 0, -1,
						0, 0, 0, -1,
						0, 0, 0, 1,
					},
				},
			},
		},
	})

	// Without CanonicalStart: k0 stays w=-1, k1 stays w=-1, k2 flips to w=-1.
	outNoCanon, repNoCanon, err := FixAnimQuatsGLBBytes(inGLB, DefaultAnimQuatFixOptions())
	if err != nil {
		t.Fatalf("FixAnimQuatsGLBBytes (no canonical): %v", err)
	}
	if repNoCanon.FlippedSignCount != 1 {
		t.Fatalf("no-canonical FlippedSignCount = %d, want 1", repNoCanon.FlippedSignCount)
	}
	docNoCanon, err := gltf.Load(outNoCanon, nil)
	if err != nil {
		t.Fatal(err)
	}
	if w0 := docNoCanon.Animations[0].Channels[0].Values[3]; w0 >= 0 {
		t.Errorf("without CanonicalStart, q[0].w = %v, want < 0", w0)
	}

	// With CanonicalStart: k0 flips to w=+1, k1 flips to w=+1, k2 stays w=+1.
	opts := DefaultAnimQuatFixOptions()
	opts.CanonicalStart = true
	outCanon, repCanon, err := FixAnimQuatsGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("FixAnimQuatsGLBBytes (canonical): %v", err)
	}
	if repCanon.FlippedSignCount != 2 {
		t.Fatalf("canonical FlippedSignCount = %d, want 2", repCanon.FlippedSignCount)
	}
	docCanon, err := gltf.Load(outCanon, nil)
	if err != nil {
		t.Fatal(err)
	}
	vals := docCanon.Animations[0].Channels[0].Values
	for k := range 3 {
		if vals[k*4+3] < 0 {
			t.Errorf("with CanonicalStart, q[%d].w = %v, want >= 0", k, vals[k*4+3])
		}
	}
}

func TestAnimQuatFixClipFilterAndDeterminism(t *testing.T) {
	inGLB := aqfxBuildTestGLB(t, []aqfxTestClip{
		{
			Name: "idle",
			Channels: []aqfxTestChannel{
				{
					Node:   1,
					Path:   "rotation",
					Times:  []float32{0.0, 1.0},
					Values: []float32{0, 0, 0, 1, 0, 0, 0, -1},
				},
			},
		},
		{
			Name: "run",
			Channels: []aqfxTestChannel{
				{
					Node:   1,
					Path:   "rotation",
					Times:  []float32{0.0, 1.0},
					Values: []float32{0, 0, 0, 1, 0, 0, 0, -1},
				},
			},
		},
	})

	// Select second clip by 0-based index "1".
	opts := DefaultAnimQuatFixOptions()
	opts.Clip = "1"
	out1, rep1, err := FixAnimQuatsGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("FixAnimQuatsGLBBytes by index: %v", err)
	}
	if rep1.ProcessedClips != 1 || rep1.FlippedSignCount != 1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	doc1, err := gltf.Load(out1, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Clip 0 ("idle") should still have the negative flip untouched.
	if doc1.Animations[0].Channels[0].Values[7] != -1 {
		t.Errorf("untouched clip 0 was modified: %v", doc1.Animations[0].Channels[0].Values)
	}
	// Clip 1 ("run") should be fixed.
	if doc1.Animations[1].Channels[0].Values[7] != 1 {
		t.Errorf("target clip 1 not fixed: %v", doc1.Animations[1].Channels[0].Values)
	}

	// Determinism: running twice produces byte-for-byte identical GLB.
	out2, _, err := FixAnimQuatsGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("output GLB is not deterministic across runs")
	}

	// File round-trip via FixAnimQuatsGLB.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatal(err)
	}
	fileRep, err := FixAnimQuatsGLB(inPath, outPath, DefaultAnimQuatFixOptions())
	if err != nil {
		t.Fatalf("FixAnimQuatsGLB: %v", err)
	}
	if fileRep.ProcessedClips != 2 || fileRep.FlippedSignCount != 2 {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
	rawOut, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gltf.Load(rawOut, nil); err != nil {
		t.Fatalf("output GLB invalid: %v", err)
	}
}

func TestAnimQuatFixErrors(t *testing.T) {
	inGLB := aqfxBuildTestGLB(t, []aqfxTestClip{
		{
			Name: "walk",
			Channels: []aqfxTestChannel{
				{
					Node:   1,
					Path:   "rotation",
					Times:  []float32{0.0},
					Values: []float32{0, 0, 0, 1},
				},
			},
		},
	})

	opts := DefaultAnimQuatFixOptions()
	opts.Clip = "nonexistent"
	if _, _, err := FixAnimQuatsGLBBytes(inGLB, opts); err == nil {
		t.Errorf("expected error for unknown clip name")
	}

	opts.Clip = "99"
	if _, _, err := FixAnimQuatsGLBBytes(inGLB, opts); err == nil {
		t.Errorf("expected error for out-of-range clip index")
	}

	if _, _, err := FixAnimQuatsGLBBytes(nil, DefaultAnimQuatFixOptions()); err == nil {
		t.Errorf("expected error for empty GLB bytes")
	}

	noAnimGLB := aqfxBuildTestGLB(t, nil)
	if _, _, err := FixAnimQuatsGLBBytes(noAnimGLB, DefaultAnimQuatFixOptions()); err == nil {
		t.Errorf("expected error for GLB with no animations")
	}

	if _, err := FixAnimQuatsGLB("", "out.glb", DefaultAnimQuatFixOptions()); err == nil {
		t.Errorf("expected error for empty input path")
	}
	if _, err := FixAnimQuatsGLB("in.glb", "", DefaultAnimQuatFixOptions()); err == nil {
		t.Errorf("expected error for empty output path")
	}
}
