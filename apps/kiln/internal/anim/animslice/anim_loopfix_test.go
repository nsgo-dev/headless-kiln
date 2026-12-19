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

func alfxBuildTestGLB(t *testing.T, withChild bool) []byte {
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

	// 11 keyframes over [0, 1.0]s at 0.1s intervals.
	const n = 11
	times := make([]float32, n)
	rootTrans := make([]float32, n*3)
	rootRot := make([]float32, n*4)
	childTrans := make([]float32, n*3)

	for k := range n {
		u := float64(k) / float64(n-1)
		times[k] = float32(u)

		// Root moves forward along Z from 0 to 2.0 (non-looping translation).
		rootTrans[k*3+0] = float32(0.1 * math.Sin(u*math.Pi))
		rootTrans[k*3+1] = float32(0.0)
		rootTrans[k*3+2] = float32(2.0 * u)

		// Root yaw rotates from 0 deg to 60 deg (non-looping rotation).
		ang := (60.0 * u) * (math.Pi / 180.0)
		rootRot[k*4+0] = 0
		rootRot[k*4+1] = float32(math.Sin(ang * 0.5))
		rootRot[k*4+2] = 0
		rootRot[k*4+3] = float32(math.Cos(ang * 0.5))

		// Child moves along X from 1.0 to 3.0 (non-looping).
		childTrans[k*3+0] = float32(1.0 + 2.0*u)
		childTrans[k*3+1] = 0
		childTrans[k*3+2] = 0
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	rtAcc := addFloatAcc(rootTrans, "VEC3", 3, false)
	rrAcc := addFloatAcc(rootRot, "VEC4", 4, false)

	nodes := []map[string]any{
		{"name": "Root", "mesh": 0},
	}
	samplers := []map[string]any{
		{"input": tAcc, "output": rtAcc, "interpolation": "LINEAR"},
		{"input": tAcc, "output": rrAcc, "interpolation": "LINEAR"},
	}
	channels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
		{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
	}

	if withChild {
		ctAcc := addFloatAcc(childTrans, "VEC3", 3, false)
		nodes[0]["children"] = []int{1}
		nodes = append(nodes, map[string]any{"name": "Arm"})
		samplers = append(samplers, map[string]any{"input": tAcc, "output": ctAcc, "interpolation": "LINEAR"})
		channels = append(channels, map[string]any{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  nodes,
		"meshes": []map[string]any{{
			"name":       "Mesh",
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": posAcc}}},
		}},
		"animations": []map[string]any{
			{
				"name":     "walk",
				"samplers": samplers,
				"channels": channels,
			},
			{
				"name":     "idle",
				"samplers": samplers,
				"channels": channels,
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

func TestAnimLoopFixTailMode(t *testing.T) {
	glb := alfxBuildTestGLB(t, false)
	opts := DefaultAnimLoopFixOptions()
	opts.Mode = "tail"
	opts.BlendFraction = 0.25
	opts.Clip = "walk"

	outGLB, rep, err := FixAnimLoopGLBBytes(glb, opts)
	if err != nil {
		t.Fatalf("FixAnimLoopGLBBytes tail: %v", err)
	}
	if rep.Mode != "tail" || rep.FixedClips != 1 || len(rep.Clips) != 1 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	cr := rep.Clips[0]
	if cr.Name != "walk" || cr.Channels != 2 || cr.ModifiedKeyframes < 4 {
		t.Fatalf("unexpected clip report: %+v", cr)
	}
	if cr.MaxSeamDeltaBefore < 1.9 {
		t.Fatalf("expected large seam before (~2.0), got %v", cr.MaxSeamDeltaBefore)
	}
	if cr.MaxSeamDeltaAfter >= 1e-5 {
		t.Fatalf("expected seam after < 1e-5, got %v", cr.MaxSeamDeltaAfter)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	walk := doc.Animations[0]
	for _, ch := range walk.Channels {
		n := len(ch.Times)
		s := ch.Stride
		// t=0 must remain untouched.
		if ch.Path == gltf.PathTranslation {
			if math.Abs(float64(ch.Values[0])) > 1e-6 || math.Abs(float64(ch.Values[1])) > 1e-6 || math.Abs(float64(ch.Values[2])) > 1e-6 {
				t.Fatalf("tail mode altered start translation: %v", ch.Values[:3])
			}
			// End matches start.
			for c := range 3 {
				if math.Abs(float64(ch.Values[(n-1)*s+c]-ch.Values[c])) > 1e-5 {
					t.Fatalf("tail mode end translation mismatch on comp %d: start=%v end=%v", c, ch.Values[c], ch.Values[(n-1)*s+c])
				}
			}
			// Mid-clip frame (t=0.5, k=5) outside blend window [0.75, 1.0] must be untouched (z=1.0).
			if math.Abs(float64(ch.Values[5*s+2])-1.0) > 1e-5 {
				t.Fatalf("tail mode altered frame outside blend window: z=%v want 1.0", ch.Values[5*s+2])
			}
		}
		if ch.Path == gltf.PathRotation {
			// Start quaternion is identity (0, 0, 0, 1).
			q0 := alfxReadQuat(ch.Values[:4])
			qEnd := alfxReadQuat(ch.Values[(n-1)*4 : n*4])
			if ang := alfxQuatAngle(q0, alfxQuat{W: 1}); ang > 1e-5 {
				t.Fatalf("tail mode altered start rotation: angle=%v", ang)
			}
			if ang := alfxQuatAngle(q0, qEnd); ang > 1e-5 {
				t.Fatalf("tail mode end rotation mismatch: angle=%v", ang)
			}
		}
	}
}

func TestAnimLoopFixSymmetricMode(t *testing.T) {
	glb := alfxBuildTestGLB(t, false)
	opts := DefaultAnimLoopFixOptions()
	opts.Mode = "symmetric"
	opts.BlendFraction = 0.4
	opts.Clip = "0" // 0-based index selection

	outGLB, rep, err := FixAnimLoopGLBBytes(glb, opts)
	if err != nil {
		t.Fatalf("FixAnimLoopGLBBytes symmetric: %v", err)
	}
	if rep.FixedClips != 1 || len(rep.Clips) != 1 || rep.Clips[0].Name != "walk" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.Clips[0].MaxSeamDeltaAfter >= 1e-5 {
		t.Fatalf("expected seam after < 1e-5, got %v", rep.Clips[0].MaxSeamDeltaAfter)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	walk := doc.Animations[0]
	for _, ch := range walk.Channels {
		n := len(ch.Times)
		s := ch.Stride
		if ch.Path == gltf.PathTranslation {
			// Start z was 0.0, end z was 2.0 -> midpoint z is 1.0.
			if math.Abs(float64(ch.Values[2])-1.0) > 1e-5 {
				t.Fatalf("symmetric start z = %v, want 1.0", ch.Values[2])
			}
			if math.Abs(float64(ch.Values[(n-1)*s+2])-1.0) > 1e-5 {
				t.Fatalf("symmetric end z = %v, want 1.0", ch.Values[(n-1)*s+2])
			}
		}
		if ch.Path == gltf.PathRotation {
			// Start yaw was 0 deg, end yaw was 60 deg -> SLERP(0.5) is 30 deg.
			wantHalf := 30.0 * (math.Pi / 180.0) * 0.5
			wantQ := alfxQuat{Y: math.Sin(wantHalf), W: math.Cos(wantHalf)}
			q0 := alfxReadQuat(ch.Values[:4])
			qEnd := alfxReadQuat(ch.Values[(n-1)*4 : n*4])
			if ang := alfxQuatAngle(q0, wantQ); ang > 1e-4 {
				t.Fatalf("symmetric start rotation angle diff from 30deg = %v", ang)
			}
			if ang := alfxQuatAngle(qEnd, wantQ); ang > 1e-4 {
				t.Fatalf("symmetric end rotation angle diff from 30deg = %v", ang)
			}
		}
	}
}

func TestAnimLoopFixSnapAndKeepRootTranslation(t *testing.T) {
	glb := alfxBuildTestGLB(t, true)
	opts := DefaultAnimLoopFixOptions()
	opts.Mode = "snap"
	opts.KeepRootTranslation = true
	opts.Clip = "walk"

	outGLB, rep, err := FixAnimLoopGLBBytes(glb, opts)
	if err != nil {
		t.Fatalf("FixAnimLoopGLBBytes snap+keepRoot: %v", err)
	}
	if rep.FixedClips != 1 {
		t.Fatalf("expected 1 fixed clip, got %d", rep.FixedClips)
	}
	cr := rep.Clips[0]
	// Root rotation + Arm translation = 2 fixed channels (Root translation skipped).
	if cr.Channels != 2 {
		t.Fatalf("expected 2 fixed channels (root translation skipped), got %d", cr.Channels)
	}
	if cr.ModifiedKeyframes != 2 {
		t.Fatalf("expected 2 modified keyframes in snap mode, got %d", cr.ModifiedKeyframes)
	}
	if cr.MaxSeamDeltaAfter >= 1e-5 {
		t.Fatalf("expected seam after < 1e-5, got %v", cr.MaxSeamDeltaAfter)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	walk := doc.Animations[0]
	for _, ch := range walk.Channels {
		n := len(ch.Times)
		s := ch.Stride
		switch {
		case ch.TargetNode == 0 && ch.Path == gltf.PathTranslation:
			// Root translation preserved: end z must still be 2.0.
			if math.Abs(float64(ch.Values[(n-1)*s+2])-2.0) > 1e-5 {
				t.Fatalf("KeepRootTranslation failed: root end z = %v, want 2.0", ch.Values[(n-1)*s+2])
			}
		case ch.TargetNode == 0 && ch.Path == gltf.PathRotation:
			// Root rotation still snapped to start (0 deg).
			q0 := alfxReadQuat(ch.Values[:4])
			qEnd := alfxReadQuat(ch.Values[(n-1)*4 : n*4])
			if ang := alfxQuatAngle(q0, qEnd); ang > 1e-5 {
				t.Fatalf("root rotation not closed: angle=%v", ang)
			}
		case ch.TargetNode == 1 && ch.Path == gltf.PathTranslation:
			// Child translation snapped to start (x=1.0), second-to-last frame untouched (x=2.8).
			if math.Abs(float64(ch.Values[(n-1)*s+0])-1.0) > 1e-5 {
				t.Fatalf("child end x = %v, want 1.0", ch.Values[(n-1)*s+0])
			}
			if math.Abs(float64(ch.Values[(n-2)*s+0])-2.8) > 1e-5 {
				t.Fatalf("snap altered penultimate keyframe: x = %v, want 2.8", ch.Values[(n-2)*s+0])
			}
		}
	}
}

func TestAnimLoopFixDeterminismAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	if err := os.WriteFile(inPath, alfxBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimLoopFixOptions()
	rep1, err := FixAnimLoopGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("first FixAnimLoopGLB: %v", err)
	}
	rep2, err := FixAnimLoopGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("second FixAnimLoopGLB: %v", err)
	}
	if rep1.FixedClips != 2 || rep2.FixedClips != 2 {
		t.Fatalf("expected all 2 clips fixed, got %d and %d", rep1.FixedClips, rep2.FixedClips)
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
		t.Fatalf("non-deterministic output bytes: len1=%d len2=%d", len(b1), len(b2))
	}
}

func TestAnimLoopFixInvalidOptions(t *testing.T) {
	glb := alfxBuildTestGLB(t, false)

	cases := []struct {
		name string
		opts AnimLoopFixOptions
	}{
		{"blend zero", AnimLoopFixOptions{Mode: "tail", BlendFraction: 0}},
		{"blend negative", AnimLoopFixOptions{Mode: "tail", BlendFraction: -0.1}},
		{"blend above 0.5", AnimLoopFixOptions{Mode: "tail", BlendFraction: 0.51}},
		{"blend NaN", AnimLoopFixOptions{Mode: "tail", BlendFraction: math.NaN()}},
		{"blend Inf", AnimLoopFixOptions{Mode: "tail", BlendFraction: math.Inf(1)}},
		{"unknown mode", AnimLoopFixOptions{Mode: "linear", BlendFraction: 0.15}},
		{"unknown clip name", AnimLoopFixOptions{Mode: "tail", BlendFraction: 0.15, Clip: "nonexistent"}},
		{"out of range clip index", AnimLoopFixOptions{Mode: "tail", BlendFraction: 0.15, Clip: "99"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := FixAnimLoopGLBBytes(glb, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
