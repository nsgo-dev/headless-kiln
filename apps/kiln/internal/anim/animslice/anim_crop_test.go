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

func acrpBuildTestGLB(t *testing.T) []byte {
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

	quatY := func(deg float64) [4]float32 {
		half := deg * math.Pi / 360.0
		return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	// Clip 0 ("locomotion"): t = [0, 1, 2, 3]
	// translation: (0,0,0) -> (2,0,0) -> (4,2,0) -> (6,2,0)
	// rotation (Y-axis): 0° -> 90° -> 180° -> 90°
	// scale (STEP): (1,1,1) -> (2,2,2) -> (3,3,3) -> (4,4,4)
	locoTimes := addFloatAcc([]float32{0, 1, 2, 3}, "SCALAR", 1, true)
	locoTrans := addFloatAcc([]float32{
		0, 0, 0,
		2, 0, 0,
		4, 2, 0,
		6, 2, 0,
	}, "VEC3", 3, false)
	q0 := quatY(0)
	q90 := quatY(90)
	q180 := quatY(180)
	locoRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q90[0], q90[1], q90[2], q90[3],
		q180[0], q180[1], q180[2], q180[3],
		q90[0], q90[1], q90[2], q90[3],
	}, "VEC4", 4, false)
	locoScale := addFloatAcc([]float32{
		1, 1, 1,
		2, 2, 2,
		3, 3, 3,
		4, 4, 4,
	}, "VEC3", 3, false)

	// Clip 1 ("idle"): t = [0, 2]
	idleTimes := addFloatAcc([]float32{0, 2}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 1, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "locomotion",
				"samplers": []map[string]any{
					{"input": locoTimes, "output": locoTrans, "interpolation": "LINEAR"},
					{"input": locoTimes, "output": locoRot, "interpolation": "LINEAR"},
					{"input": locoTimes, "output": locoScale, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimes, "output": idleTrans, "interpolation": "LINEAR"},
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

func acrpQuatAngleDeg(a, b []float32) float64 {
	na := math.Sqrt(float64(a[0])*float64(a[0]) + float64(a[1])*float64(a[1]) + float64(a[2])*float64(a[2]) + float64(a[3])*float64(a[3]))
	nb := math.Sqrt(float64(b[0])*float64(b[0]) + float64(b[1])*float64(b[1]) + float64(b[2])*float64(b[2]) + float64(b[3])*float64(b[3]))
	dot := math.Abs((float64(a[0])*float64(b[0]) + float64(a[1])*float64(b[1]) + float64(a[2])*float64(b[2]) + float64(a[3])*float64(b[3])) / (na * nb))
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * 180.0 / math.Pi
}

func TestAnimCropLinearAndSLERPBoundaries(t *testing.T) {
	glb := acrpBuildTestGLB(t)
	opts := DefaultAnimCropOptions()
	opts.Start = 0.5
	opts.End = 2.5
	opts.Clip = "locomotion"

	outGLB, rep, err := CropAnimGLBBytes(glb, opts)
	if err != nil {
		t.Fatalf("CropAnimGLBBytes failed: %v", err)
	}
	if rep.InputClips != 2 || rep.OutputClips != 2 || rep.CroppedClips != 1 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	if !rep.RebaseZero {
		t.Fatalf("expected RebaseZero=true")
	}
	if len(rep.Clips) != 1 {
		t.Fatalf("expected 1 clip report, got %d", len(rep.Clips))
	}
	cr := rep.Clips[0]
	if cr.Name != "locomotion" || math.Abs(cr.OrigDuration-3.0) > 1e-5 || math.Abs(cr.NewDuration-2.0) > 1e-5 {
		t.Fatalf("unexpected clip report: %+v", cr)
	}
	if cr.Channels != 3 {
		t.Fatalf("expected 3 channels, got %d", cr.Channels)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Meshes) != 1 || doc.Meshes[0].Name != "Tri" {
		t.Fatalf("mesh not preserved: %+v", doc.Meshes)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(doc.Animations))
	}

	// Verify untouched clip "idle" is intact.
	idle := doc.Animations[1]
	if idle.Name != "idle" || len(idle.Channels) != 1 || len(idle.Channels[0].Times) != 2 || idle.Channels[0].Times[1] != 2.0 {
		t.Fatalf("untouched clip 'idle' altered: %+v", idle)
	}

	// Verify cropped "locomotion" channels.
	loco := doc.Animations[0]
	wantTimes := []float32{0.0, 0.5, 1.5, 2.0}
	for _, ch := range loco.Channels {
		if len(ch.Times) != len(wantTimes) {
			t.Fatalf("channel %s: got %d times (%v), want %d", ch.Path, len(ch.Times), ch.Times, len(wantTimes))
		}
		for i, wt := range wantTimes {
			if math.Abs(float64(ch.Times[i]-wt)) > 1e-5 {
				t.Fatalf("channel %s time[%d]=%g, want %g", ch.Path, i, ch.Times[i], wt)
			}
		}

		switch ch.Path {
		case gltf.PathTranslation:
			// At t=0.5 (rebased 0.0): midpoint of (0,0,0) and (2,0,0) -> (1,0,0).
			if math.Abs(float64(ch.Values[0]-1.0)) > 1e-5 || math.Abs(float64(ch.Values[1])) > 1e-5 {
				t.Fatalf("start translation = %v, want [1 0 0]", ch.Values[:3])
			}
			// Interior t=1.0 (rebased 0.5): (2,0,0).
			if math.Abs(float64(ch.Values[3]-2.0)) > 1e-5 {
				t.Fatalf("interior translation[1] = %v, want [2 0 0]", ch.Values[3:6])
			}
			// At t=2.5 (rebased 2.0): midpoint of (4,2,0) and (6,2,0) -> (5,2,0).
			if math.Abs(float64(ch.Values[9]-5.0)) > 1e-5 || math.Abs(float64(ch.Values[10]-2.0)) > 1e-5 {
				t.Fatalf("end translation = %v, want [5 2 0]", ch.Values[9:12])
			}

		case gltf.PathRotation:
			// At t=0.5 (rebased 0.0): SLERP midpoint between 0° and 90° around Y -> 45°.
			half45 := 45.0 * math.Pi / 360.0
			wantStart := []float32{0, float32(math.Sin(half45)), 0, float32(math.Cos(half45))}
			if ang := acrpQuatAngleDeg(ch.Values[0:4], wantStart); ang > 1e-3 {
				t.Fatalf("start rotation off by %.4f deg (got %v, want %v)", ang, ch.Values[0:4], wantStart)
			}
			// At t=2.5 (rebased 2.0): SLERP midpoint between 180° and 90° around Y -> 135°.
			half135 := 135.0 * math.Pi / 360.0
			wantEnd := []float32{0, float32(math.Sin(half135)), 0, float32(math.Cos(half135))}
			if ang := acrpQuatAngleDeg(ch.Values[12:16], wantEnd); ang > 1e-3 {
				t.Fatalf("end rotation off by %.4f deg (got %v, want %v)", ang, ch.Values[12:16], wantEnd)
			}

		case gltf.PathScale:
			if ch.Interpolation != gltf.InterpolationStep {
				t.Fatalf("expected STEP interpolation preserved, got %v", ch.Interpolation)
			}
			// STEP at t=0.5 holds value from t=0 -> (1,1,1); STEP at t=2.5 holds value from t=2 -> (3,3,3).
			if math.Abs(float64(ch.Values[0]-1.0)) > 1e-5 {
				t.Fatalf("start STEP scale = %v, want [1 1 1]", ch.Values[:3])
			}
			if math.Abs(float64(ch.Values[9]-3.0)) > 1e-5 {
				t.Fatalf("end STEP scale = %v, want [3 3 3]", ch.Values[9:12])
			}
		}
	}
}

func TestAnimCropNoRebaseZero(t *testing.T) {
	glb := acrpBuildTestGLB(t)
	outGLB, rep, err := CropAnimGLBBytes(glb, AnimCropOptions{
		Start:      0.5,
		End:        2.5,
		Clip:       "locomotion",
		RebaseZero: false,
	})
	if err != nil {
		t.Fatalf("CropAnimGLBBytes failed: %v", err)
	}
	if rep.RebaseZero {
		t.Fatalf("expected RebaseZero=false")
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	wantTimes := []float32{0.5, 1.0, 2.0, 2.5}
	if len(ch.Times) != len(wantTimes) {
		t.Fatalf("got times %v, want %v", ch.Times, wantTimes)
	}
	for i, wt := range wantTimes {
		if math.Abs(float64(ch.Times[i]-wt)) > 1e-5 {
			t.Fatalf("time[%d]=%g, want %g", i, ch.Times[i], wt)
		}
	}
}

func TestAnimCropDropOthersRenameAndIndex(t *testing.T) {
	glb := acrpBuildTestGLB(t)
	// Select clip 0 by 0-based index, drop others, rename to "walk_cycle", end=-1 (clip end).
	outGLB, rep, err := CropAnimGLBBytes(glb, AnimCropOptions{
		Start:      1.0,
		End:        -1,
		Clip:       "0",
		RebaseZero: true,
		Rename:     "walk_cycle",
		DropOthers: true,
	})
	if err != nil {
		t.Fatalf("CropAnimGLBBytes failed: %v", err)
	}
	if rep.InputClips != 2 || rep.OutputClips != 1 || rep.CroppedClips != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if len(rep.Clips) != 1 || rep.Clips[0].Name != "walk_cycle" || math.Abs(rep.Clips[0].NewDuration-2.0) > 1e-5 {
		t.Fatalf("unexpected clip report: %+v", rep.Clips)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "walk_cycle" {
		t.Fatalf("expected single renamed clip 'walk_cycle', got %+v", doc.Animations)
	}
}

func TestAnimCropDeterminismAndFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, acrpBuildTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := AnimCropOptions{
		Start:      0.5,
		End:        1.5,
		RebaseZero: true,
	}
	rep1, err := CropAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("first CropAnimGLB failed: %v", err)
	}
	rep2, err := CropAnimGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("second CropAnimGLB failed: %v", err)
	}
	if rep1.CroppedClips != 2 || rep2.CroppedClips != 2 {
		t.Fatalf("expected all 2 clips cropped, got %d / %d", rep1.CroppedClips, rep2.CroppedClips)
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
		t.Fatalf("output GLBs are not byte-for-byte deterministic")
	}
}

func TestAnimCropErrors(t *testing.T) {
	glb := acrpBuildTestGLB(t)
	cases := []struct {
		name string
		opts AnimCropOptions
	}{
		{"negative start", AnimCropOptions{Start: -0.1, End: 1.0, RebaseZero: true}},
		{"end <= start", AnimCropOptions{Start: 1.5, End: 1.5, RebaseZero: true}},
		{"end < start", AnimCropOptions{Start: 2.0, End: 1.0, RebaseZero: true}},
		{"invalid negative end", AnimCropOptions{Start: 0.0, End: -2.0, RebaseZero: true}},
		{"unknown clip", AnimCropOptions{Start: 0.0, End: 1.0, Clip: "nonexistent", RebaseZero: true}},
		{"out of range index", AnimCropOptions{Start: 0.0, End: 1.0, Clip: "99", RebaseZero: true}},
		{"rename multiple clips", AnimCropOptions{Start: 0.0, End: 1.0, Rename: "foo", RebaseZero: true}},
		{"start >= duration", AnimCropOptions{Start: 3.0, End: -1, Clip: "locomotion", RebaseZero: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := CropAnimGLBBytes(glb, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
