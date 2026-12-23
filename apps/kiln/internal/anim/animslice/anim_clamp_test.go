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

func aclpBuildTestGLB(t *testing.T, extraClip bool) []byte {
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
	morphDeltaAcc := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)
	morphDeltaAcc2 := addFloatAcc([]float32{0.1, 0, 0, 0.1, 0, 0, 0.1, 0, 0}, "VEC3", 3, false)

	times := []float32{0.0, 0.5, 1.0}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)

	// Node 0 ("Hips"): translation with negative Y (-0.25), positive Y (0.8), negative Y (-0.5)
	hipsTransAcc := addFloatAcc([]float32{
		-1.5, -0.25, 0.5,
		0.2, 0.80, -0.3,
		2.0, -0.50, 1.2,
	}, "VEC3", 3, false)

	// Node 1 ("LeftFoot"): translation with sinking Y (-0.15) and positive Y (0.4, 0.1)
	footTransAcc := addFloatAcc([]float32{
		0.1, -0.15, 0.0,
		0.1, 0.40, 0.0,
		0.1, 0.10, 0.0,
	}, "VEC3", 3, false)

	// Node 1 ("LeftFoot"): rotations along diagonal axis (1, 1, 0)/sqrt(2):
	// k=0: 30 deg (within 45 deg), k=1: 120 deg (exceeds 45 deg), k=2: 120 deg in negative hemisphere (-q)
	ax := 1.0 / math.Sqrt(2)
	ay := 1.0 / math.Sqrt(2)
	az := 0.0
	quat := func(deg float64, sign float64) (float32, float32, float32, float32) {
		half := deg * 0.5 * math.Pi / 180.0
		s := math.Sin(half) * sign
		c := math.Cos(half) * sign
		return float32(ax * s), float32(ay * s), float32(az * s), float32(c)
	}
	q0x, q0y, q0z, q0w := quat(30, 1)
	q1x, q1y, q1z, q1w := quat(120, 1)
	q2x, q2y, q2z, q2w := quat(120, -1)
	footRotAcc := addFloatAcc([]float32{
		q0x, q0y, q0z, q0w,
		q1x, q1y, q1z, q1w,
		q2x, q2y, q2z, q2w,
	}, "VEC4", 4, false)

	// Node 1 ("LeftFoot"): scales with negative/zero collapse and overshoot
	footScaleAcc := addFloatAcc([]float32{
		-0.5, 0.0, 1.0,
		1.0, 1.5, 0.8,
		3.5, 0.1, 2.5,
	}, "VEC3", 3, false)

	// Node 2 ("FaceMesh"): 2 morph weights per keyframe with out-of-range values
	weightsAcc := addFloatAcc([]float32{
		-0.3, 0.5,
		0.2, 1.4,
		0.0, 1.0,
	}, "SCALAR", 1, false)

	animations := []map[string]any{
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": hipsTransAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": footTransAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": footRotAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": footScaleAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": weightsAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
				{"sampler": 2, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 3, "target": map[string]any{"node": 1, "path": "scale"}},
				{"sampler": 4, "target": map[string]any{"node": 2, "path": "weights"}},
			},
		},
	}

	if extraClip {
		idleTransAcc := addFloatAcc([]float32{
			0, -0.9, 0,
			0, -0.4, 0,
			0, 0.2, 0,
		}, "VEC3", 3, false)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": tAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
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
			{"name": "LeftFoot"},
			{"name": "FaceMesh", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Face",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": morphDeltaAcc},
							{"POSITION": morphDeltaAcc2},
						},
					},
				},
				"weights": []float32{0, 0},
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

func aclpWriteTempGLB(t *testing.T, extraClip bool) (string, string) {
	t.Helper()
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aclpBuildTestGLB(t, extraClip), 0o644); err != nil {
		t.Fatal(err)
	}
	return inPath, outPath
}

func aclpFindChannel(t *testing.T, doc *gltf.Document, clipName string, nodeIdx int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	for _, a := range doc.Animations {
		if a.Name != clipName {
			continue
		}
		for _, ch := range a.Channels {
			if ch.TargetNode == nodeIdx && ch.Path == path {
				return ch
			}
		}
	}
	t.Fatalf("channel not found: clip=%q node=%d path=%q", clipName, nodeIdx, path)
	return gltf.AnimationChannel{}
}

func TestAnimClampFloorMinY(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, false)
	rep, err := ClampAnimGLB(inPath, outPath, AnimClampOptions{
		MinY:    0.0,
		UseMinY: true,
	})
	if err != nil {
		t.Fatalf("ClampAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 {
		t.Fatalf("ClipsProcessed = %d, want 1", rep.ClipsProcessed)
	}
	if rep.TranslationsClamped != 3 || rep.KeyframesClamped != 3 {
		t.Fatalf("TranslationsClamped=%d KeyframesClamped=%d, want 3", rep.TranslationsClamped, rep.KeyframesClamped)
	}
	if math.Abs(rep.MaxCorrection-0.5) > 1e-4 {
		t.Fatalf("MaxCorrection = %v, want 0.5", rep.MaxCorrection)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}

	hips := aclpFindChannel(t, doc, "walk", 0, gltf.PathTranslation)
	wantHipsY := []float32{0.0, 0.80, 0.0}
	for k, want := range wantHipsY {
		got := hips.Values[k*3+1]
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("Hips key %d Y = %v, want %v", k, got, want)
		}
	}
	// X and Z must remain untouched.
	if math.Abs(float64(hips.Values[0]-(-1.5))) > 1e-5 || math.Abs(float64(hips.Values[2]-0.5)) > 1e-5 {
		t.Errorf("Hips key 0 XZ mutated: (%v, %v)", hips.Values[0], hips.Values[2])
	}

	foot := aclpFindChannel(t, doc, "walk", 1, gltf.PathTranslation)
	wantFootY := []float32{0.0, 0.40, 0.10}
	for k, want := range wantFootY {
		got := foot.Values[k*3+1]
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("LeftFoot key %d Y = %v, want %v", k, got, want)
		}
	}
}

func TestAnimClampMaxRot(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, false)
	rep, err := ClampAnimGLB(inPath, outPath, AnimClampOptions{
		MaxRotDeg: 45.0,
		UseMaxRot: true,
	})
	if err != nil {
		t.Fatalf("ClampAnimGLB: %v", err)
	}
	if rep.RotationsClamped != 2 || rep.KeyframesClamped != 2 {
		t.Fatalf("RotationsClamped=%d KeyframesClamped=%d, want 2", rep.RotationsClamped, rep.KeyframesClamped)
	}
	if math.Abs(rep.MaxCorrection-75.0) > 1e-3 {
		t.Fatalf("MaxCorrection = %v, want ~75 deg", rep.MaxCorrection)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}

	rot := aclpFindChannel(t, doc, "walk", 1, gltf.PathRotation)
	wantDeg := []float64{30.0, 45.0, 45.0}
	wantAxis := [3]float64{1.0 / math.Sqrt(2), 1.0 / math.Sqrt(2), 0.0}

	for k, wDeg := range wantDeg {
		x := float64(rot.Values[k*4+0])
		y := float64(rot.Values[k*4+1])
		z := float64(rot.Values[k*4+2])
		w := float64(rot.Values[k*4+3])

		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		if math.Abs(norm-1.0) > 1e-5 {
			t.Errorf("key %d quat norm = %v, want 1", k, norm)
		}
		if w < 0 {
			x, y, z, w = -x, -y, -z, -w
		}
		deg := 2.0 * math.Acos(math.Min(1.0, w)) * (180.0 / math.Pi)
		if math.Abs(deg-wDeg) > 1e-3 {
			t.Errorf("key %d angle = %v deg, want %v deg", k, deg, wDeg)
		}
		vLen := math.Sqrt(x*x + y*y + z*z)
		ax, ay, az := x/vLen, y/vLen, z/vLen
		if math.Abs(ax-wantAxis[0]) > 1e-4 || math.Abs(ay-wantAxis[1]) > 1e-4 || math.Abs(az-wantAxis[2]) > 1e-4 {
			t.Errorf("key %d axis = (%v,%v,%v), want (%v,%v,%v)", k, ax, ay, az, wantAxis[0], wantAxis[1], wantAxis[2])
		}
	}
}

func TestAnimClampScale(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, false)
	rep, err := ClampAnimGLB(inPath, outPath, AnimClampOptions{
		MinScale:    0.25,
		UseMinScale: true,
		MaxScale:    2.0,
		UseMaxScale: true,
	})
	if err != nil {
		t.Fatalf("ClampAnimGLB: %v", err)
	}
	if rep.ScalesClamped != 2 || rep.KeyframesClamped != 2 {
		t.Fatalf("ScalesClamped=%d KeyframesClamped=%d, want 2", rep.ScalesClamped, rep.KeyframesClamped)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	sc := aclpFindChannel(t, doc, "walk", 1, gltf.PathScale)
	want := []float32{
		0.25, 0.25, 1.0,
		1.0, 1.5, 0.8,
		2.0, 0.25, 2.0,
	}
	for i, w := range want {
		if math.Abs(float64(sc.Values[i]-w)) > 1e-5 {
			t.Errorf("scale[%d] = %v, want %v", i, sc.Values[i], w)
		}
	}
}

func TestAnimClampWeights(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, false)
	rep, err := ClampAnimGLB(inPath, outPath, AnimClampOptions{
		ClampWeights: true,
	})
	if err != nil {
		t.Fatalf("ClampAnimGLB: %v", err)
	}
	if rep.WeightsClamped != 2 || rep.KeyframesClamped != 2 {
		t.Fatalf("WeightsClamped=%d KeyframesClamped=%d, want 2", rep.WeightsClamped, rep.KeyframesClamped)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	wt := aclpFindChannel(t, doc, "walk", 2, gltf.PathWeights)
	want := []float32{0.0, 0.5, 0.2, 1.0, 0.0, 1.0}
	for i, w := range want {
		if math.Abs(float64(wt.Values[i]-w)) > 1e-5 {
			t.Errorf("weights[%d] = %v, want %v", i, wt.Values[i], w)
		}
	}
}

func TestAnimClampMaskAndClip(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, true)
	rep, err := ClampAnimGLB(inPath, outPath, AnimClampOptions{
		Clip:    "walk",
		Mask:    "*foot*,*toe*",
		MinY:    0.0,
		UseMinY: true,
	})
	if err != nil {
		t.Fatalf("ClampAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.TotalAnimations != 2 {
		t.Fatalf("ClipsProcessed=%d TotalAnimations=%d, want 1/2", rep.ClipsProcessed, rep.TotalAnimations)
	}
	if rep.TranslationsClamped != 1 {
		t.Fatalf("TranslationsClamped = %d, want 1 (only LeftFoot)", rep.TranslationsClamped)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}

	// LeftFoot in walk should be clamped.
	foot := aclpFindChannel(t, doc, "walk", 1, gltf.PathTranslation)
	if foot.Values[1] != 0.0 {
		t.Errorf("LeftFoot key 0 Y = %v, want 0", foot.Values[1])
	}
	// Hips in walk must NOT be clamped because of mask.
	hips := aclpFindChannel(t, doc, "walk", 0, gltf.PathTranslation)
	if math.Abs(float64(hips.Values[1]-(-0.25))) > 1e-5 {
		t.Errorf("Hips key 0 Y = %v, want -0.25 (unmasked)", hips.Values[1])
	}
	// Hips in idle must NOT be clamped because of clip filter.
	idle := aclpFindChannel(t, doc, "idle", 0, gltf.PathTranslation)
	if math.Abs(float64(idle.Values[1]-(-0.9))) > 1e-5 {
		t.Errorf("idle Hips key 0 Y = %v, want -0.9 (untouched clip)", idle.Values[1])
	}
}

func TestAnimClampDeterminism(t *testing.T) {
	inPath, out1 := aclpWriteTempGLB(t, true)
	out2 := filepath.Join(filepath.Dir(out1), "out2.glb")
	opts := AnimClampOptions{
		MinY:         0.0,
		UseMinY:      true,
		MaxRotDeg:    45.0,
		UseMaxRot:    true,
		MinScale:     0.2,
		UseMinScale:  true,
		MaxScale:     2.0,
		UseMaxScale:  true,
		ClampWeights: true,
	}
	if _, err := ClampAnimGLB(inPath, out1, opts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := ClampAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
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
		t.Fatalf("output GLB is not deterministic across identical runs")
	}
}

func TestAnimClampInvalidOptions(t *testing.T) {
	inPath, outPath := aclpWriteTempGLB(t, false)
	cases := []struct {
		name string
		in   string
		out  string
		opts AnimClampOptions
	}{
		{
			name: "no bounds set",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{},
		},
		{
			name: "minX > maxX",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinX: 2, UseMinX: true, MaxX: 1, UseMaxX: true},
		},
		{
			name: "minY > maxY",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinY: 5, UseMinY: true, MaxY: -1, UseMaxY: true},
		},
		{
			name: "minZ > maxZ",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinZ: 1, UseMinZ: true, MaxZ: 0, UseMaxZ: true},
		},
		{
			name: "maxRot zero",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MaxRotDeg: 0, UseMaxRot: true},
		},
		{
			name: "maxRot negative",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MaxRotDeg: -10},
		},
		{
			name: "minScale <= 0",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinScale: 0, UseMinScale: true},
		},
		{
			name: "minScale > maxScale",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinScale: 2, UseMinScale: true, MaxScale: 1, UseMaxScale: true},
		},
		{
			name: "NaN bound",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{MinY: math.NaN(), UseMinY: true},
		},
		{
			name: "missing clip",
			in:   inPath,
			out:  outPath,
			opts: AnimClampOptions{Clip: "nonexistent", MinY: 0, UseMinY: true},
		},
		{
			name: "empty input",
			in:   "",
			out:  outPath,
			opts: AnimClampOptions{MinY: 0, UseMinY: true},
		},
		{
			name: "empty output",
			in:   inPath,
			out:  "",
			opts: AnimClampOptions{MinY: 0, UseMinY: true},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ClampAnimGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
