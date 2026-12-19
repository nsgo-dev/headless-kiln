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

func manmTestBuildMorphGLB(t *testing.T, targetNames []string) []byte {
	t.Helper()

	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addVec3 := func(vals []float32, minmax bool) int {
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
			"count":         len(vals) / 3,
			"type":          "VEC3",
		}
		if minmax && len(vals) >= 3 {
			lo := [3]float32{vals[0], vals[1], vals[2]}
			hi := lo
			for i := 3; i+2 < len(vals); i += 3 {
				for c := range 3 {
					lo[c] = min(lo[c], vals[i+c])
					hi[c] = max(hi[c], vals[i+c])
				}
			}
			acc["min"] = lo[:]
			acc["max"] = hi[:]
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addVec3([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}, true)

	targets := make([]map[string]int, len(targetNames))
	weights := make([]float32, len(targetNames))
	for i := range targetNames {
		delta := float32(i+1) * 0.1
		dAcc := addVec3([]float32{
			0, delta, 0,
			0, delta, 0,
			0, delta, 0,
		}, true)
		targets[i] = map[string]int{"POSITION": dAcc}
	}

	mesh := map[string]any{
		"name": "FaceMesh",
		"primitives": []map[string]any{
			{
				"attributes": map[string]int{"POSITION": posAcc},
				"targets":    targets,
			},
		},
	}
	if len(targetNames) > 0 {
		mesh["weights"] = weights
		mesh["extras"] = map[string]any{"targetNames": targetNames}
	}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0}}},
		"nodes":       []map[string]any{{"name": "Head", "mesh": 0}},
		"meshes":      []map[string]any{mesh},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal test glb json: %v", err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func manmTestReadGLBJSON(t *testing.T, glb []byte) map[string]any {
	t.Helper()
	if len(glb) < 20 {
		t.Fatalf("glb too short: %d", len(glb))
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var raw map[string]any
	if err := json.Unmarshal(glb[20:20+jLen], &raw); err != nil {
		t.Fatalf("unmarshal glb json: %v", err)
	}
	return raw
}

func TestMorphAnimCurvesAndParsing(t *testing.T) {
	all := ListMorphCurveTypes()
	if len(all) != 6 {
		t.Fatalf("expected 6 curve types, got %d (%v)", len(all), all)
	}
	for _, c := range all {
		got, err := ParseMorphCurveType(string(c))
		if err != nil || got != c {
			t.Fatalf("ParseMorphCurveType(%q) = %q, %v", c, got, err)
		}
	}
	if _, err := ParseMorphCurveType("unknown"); err == nil {
		t.Fatal("expected error for unknown curve type")
	}

	keys, err := ParseMorphKeyframes("0:0, 0.5:1, 1.0:0.25")
	if err != nil {
		t.Fatalf("ParseMorphKeyframes: %v", err)
	}
	if len(keys) != 3 || keys[0].Time != 0 || keys[1].Weight != 1 || keys[2].Weight != 0.25 {
		t.Fatalf("unexpected keys: %+v", keys)
	}
	if _, err := ParseMorphKeyframes("bad"); err == nil {
		t.Fatal("expected error for malformed keyframe string")
	}
}

func TestMorphAnimAllSixCurvesAndGLTFSpec(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	if err := os.WriteFile(inPath, manmTestBuildMorphGLB(t, []string{"blink", "smile"}), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name      string
		opts      MorphAnimOptions
		wantTIdx  int
		wantTName string
		check     func(t *testing.T, ch gltf.AnimationChannel)
	}{
		{
			name: "breathe",
			opts: MorphAnimOptions{
				Clip:      "breathe_clip",
				Target:    "smile",
				Curve:     MorphCurveBreathe,
				Duration:  2.0,
				FPS:       10.0,
				Amplitude: 0.8,
				Cycles:    1,
			},
			wantTIdx:  1,
			wantTName: "smile",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				// t=0 -> 0, t=1.0 (mid) -> 0.8, t=2.0 -> 0
				n := len(ch.Times)
				mid := n / 2
				if math.Abs(float64(ch.Values[0*2+1])) > 1e-5 {
					t.Errorf("breathe start = %v, want 0", ch.Values[1])
				}
				if math.Abs(float64(ch.Values[mid*2+1])-0.8) > 1e-4 {
					t.Errorf("breathe mid = %v, want 0.8", ch.Values[mid*2+1])
				}
				if math.Abs(float64(ch.Values[(n-1)*2+1])) > 1e-5 {
					t.Errorf("breathe end = %v, want 0", ch.Values[(n-1)*2+1])
				}
				// Untargeted morph target 0 stays 0.
				for k := range n {
					if ch.Values[k*2+0] != 0 {
						t.Fatalf("untargeted weight[%d] = %v, want 0", k, ch.Values[k*2+0])
					}
				}
			},
		},
		{
			name: "pulse",
			opts: MorphAnimOptions{
				Clip:      "pulse_clip",
				Target:    "0",
				Curve:     MorphCurvePulse,
				Duration:  1.0,
				FPS:       20.0,
				Amplitude: 1.0,
				Cycles:    1,
			},
			wantTIdx:  0,
			wantTName: "blink",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				n := len(ch.Times)
				mid := n / 2
				qtr := n / 4
				if math.Abs(float64(ch.Values[0])) > 1e-5 {
					t.Errorf("pulse start = %v, want 0", ch.Values[0])
				}
				if math.Abs(float64(ch.Values[mid*2])-1.0) > 1e-4 {
					t.Errorf("pulse mid = %v, want 1.0", ch.Values[mid*2])
				}
				// Sharper than breathe (0.5 at quarter): sin^4(pi/4) = 0.25.
				if math.Abs(float64(ch.Values[qtr*2])-0.25) > 1e-4 {
					t.Errorf("pulse quarter = %v, want 0.25", ch.Values[qtr*2])
				}
			},
		},
		{
			name: "blink",
			opts: MorphAnimOptions{
				Clip:      "blink_clip",
				Target:    "blink",
				Curve:     MorphCurveBlink,
				Duration:  2.0,
				FPS:       20.0,
				Amplitude: 1.0,
				Cycles:    1,
			},
			wantTIdx:  0,
			wantTName: "blink",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				n := len(ch.Times)
				mid := n / 2
				zeros := 0
				for k := range n {
					if ch.Values[k*2] == 0 {
						zeros++
					}
				}
				if zeros < n/2 {
					t.Errorf("blink should be mostly 0, got %d/%d zeros", zeros, n)
				}
				if math.Abs(float64(ch.Values[mid*2])-1.0) > 1e-4 {
					t.Errorf("blink peak at mid = %v, want 1.0", ch.Values[mid*2])
				}
			},
		},
		{
			name: "talk",
			opts: MorphAnimOptions{
				Clip:      "talk_clip",
				Target:    "1",
				Curve:     MorphCurveTalk,
				Duration:  2.0,
				FPS:       30.0,
				Amplitude: 0.9,
				Cycles:    2,
			},
			wantTIdx:  1,
			wantTName: "smile",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				var hi float32
				for k := range len(ch.Times) {
					v := ch.Values[k*2+1]
					if v < 0 || v > 0.9001 {
						t.Fatalf("talk value out of [0, 0.9]: %v", v)
					}
					if v > hi {
						hi = v
					}
				}
				if hi < 0.4 {
					t.Errorf("talk peak too low: %v", hi)
				}
			},
		},
		{
			name: "ramp",
			opts: MorphAnimOptions{
				Clip:      "ramp_clip",
				Target:    "",
				Curve:     MorphCurveRamp,
				Duration:  1.0,
				FPS:       10.0,
				Amplitude: 0.75,
				Cycles:    1,
			},
			wantTIdx:  0,
			wantTName: "blink",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				n := len(ch.Times)
				if math.Abs(float64(ch.Values[0])) > 1e-5 {
					t.Errorf("ramp start = %v, want 0", ch.Values[0])
				}
				if math.Abs(float64(ch.Values[(n-1)*2])-0.75) > 1e-4 {
					t.Errorf("ramp end = %v, want 0.75", ch.Values[(n-1)*2])
				}
				for k := 1; k < n; k++ {
					if ch.Values[k*2] < ch.Values[(k-1)*2]-1e-6 {
						t.Fatalf("ramp not monotonic at %d: %v < %v", k, ch.Values[k*2], ch.Values[(k-1)*2])
					}
				}
			},
		},
		{
			name: "keys",
			opts: MorphAnimOptions{
				Clip:     "keys_clip",
				Target:   "smile",
				Curve:    MorphCurveKeys,
				Duration: 1.0,
				FPS:      10.0,
				Keys: []MorphKeyframe{
					{Time: 0.0, Weight: 0.0},
					{Time: 0.5, Weight: 1.0},
					{Time: 1.0, Weight: 0.2},
				},
			},
			wantTIdx:  1,
			wantTName: "smile",
			check: func(t *testing.T, ch gltf.AnimationChannel) {
				n := len(ch.Times)
				mid := n / 2
				if math.Abs(float64(ch.Values[0*2+1])) > 1e-5 {
					t.Errorf("keys start = %v, want 0", ch.Values[1])
				}
				if math.Abs(float64(ch.Values[mid*2+1])-1.0) > 1e-4 {
					t.Errorf("keys mid = %v, want 1.0", ch.Values[mid*2+1])
				}
				if math.Abs(float64(ch.Values[(n-1)*2+1])-0.2) > 1e-4 {
					t.Errorf("keys end = %v, want 0.2", ch.Values[(n-1)*2+1])
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			rep, err := GenerateMorphAnimGLB(inPath, outPath, tc.opts)
			if err != nil {
				t.Fatalf("GenerateMorphAnimGLB: %v", err)
			}
			if rep.TargetIndex != tc.wantTIdx || rep.TargetName != tc.wantTName {
				t.Fatalf("target = (%d, %q), want (%d, %q)", rep.TargetIndex, rep.TargetName, tc.wantTIdx, tc.wantTName)
			}
			if rep.TargetCount != 2 || rep.NodeIndex != 0 || rep.TotalAnimations != 1 {
				t.Fatalf("unexpected report: %+v", rep)
			}

			outBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatal(err)
			}

			// Verify raw glTF 2.0 JSON accessor length == N * numTargets and type == SCALAR.
			rawDoc := manmTestReadGLBJSON(t, outBytes)
			anims := rawDoc["animations"].([]any)
			anim0 := anims[0].(map[string]any)
			sampler0 := anim0["samplers"].([]any)[0].(map[string]any)
			outAccIdx := int(sampler0["output"].(float64))
			accs := rawDoc["accessors"].([]any)
			outAcc := accs[outAccIdx].(map[string]any)
			if outAcc["type"] != "SCALAR" {
				t.Fatalf("weights accessor type = %v, want SCALAR", outAcc["type"])
			}
			if int(outAcc["count"].(float64)) != rep.Keyframes*2 {
				t.Fatalf("weights accessor count = %v, want %d", outAcc["count"], rep.Keyframes*2)
			}

			// Reload with gltf.Load and inspect channel.
			doc, err := gltf.Load(outBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(doc.Animations) != 1 || doc.Animations[0].Name != tc.opts.Clip {
				t.Fatalf("unexpected animations: %+v", doc.Animations)
			}
			ch := doc.Animations[0].Channels[0]
			if ch.Path != gltf.PathWeights || ch.Stride != 2 || len(ch.Values) != len(ch.Times)*2 {
				t.Fatalf("unexpected weights channel: path=%s stride=%d times=%d values=%d",
					ch.Path, ch.Stride, len(ch.Times), len(ch.Values))
			}
			tc.check(t, ch)
		})
	}
}

func TestMorphAnimAppendReplaceAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "face.glb")
	if err := os.WriteFile(inPath, manmTestBuildMorphGLB(t, []string{"blink", "smile"}), 0o644); err != nil {
		t.Fatal(err)
	}

	step1 := filepath.Join(dir, "step1.glb")
	rep1, err := GenerateMorphAnimGLB(inPath, step1, MorphAnimOptions{
		Clip:     "idle_blink",
		Target:   "blink",
		Curve:    MorphCurveBlink,
		Duration: 2.0,
		FPS:      15.0,
	})
	if err != nil {
		t.Fatalf("step1: %v", err)
	}
	if rep1.TotalAnimations != 1 {
		t.Fatalf("step1 TotalAnimations = %d, want 1", rep1.TotalAnimations)
	}

	// Append a second clip.
	step2 := filepath.Join(dir, "step2.glb")
	rep2, err := GenerateMorphAnimGLB(step1, step2, MorphAnimOptions{
		Clip:     "happy_smile",
		Target:   "smile",
		Curve:    MorphCurveBreathe,
		Duration: 1.5,
		FPS:      15.0,
	})
	if err != nil {
		t.Fatalf("step2: %v", err)
	}
	if rep2.TotalAnimations != 2 {
		t.Fatalf("step2 TotalAnimations = %d, want 2", rep2.TotalAnimations)
	}

	// Replace the first clip by name.
	step3 := filepath.Join(dir, "step3.glb")
	rep3, err := GenerateMorphAnimGLB(step2, step3, MorphAnimOptions{
		Clip:     "idle_blink",
		Target:   "blink",
		Curve:    MorphCurveRamp,
		Duration: 1.0,
		FPS:      10.0,
		Replace:  true,
	})
	if err != nil {
		t.Fatalf("step3 replace: %v", err)
	}
	if rep3.TotalAnimations != 2 {
		t.Fatalf("step3 TotalAnimations = %d, want 2", rep3.TotalAnimations)
	}

	docBytes, err := os.ReadFile(step3)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(docBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "idle_blink" || doc.Animations[1].Name != "happy_smile" {
		t.Fatalf("unexpected animation order after replace: %+v", doc.Animations)
	}
	if len(doc.Animations[0].Channels[0].Times) != 11 {
		t.Fatalf("replaced clip keyframes = %d, want 11", len(doc.Animations[0].Channels[0].Times))
	}

	// Byte determinism check.
	detA := filepath.Join(dir, "detA.glb")
	detB := filepath.Join(dir, "detB.glb")
	opts := MorphAnimOptions{
		Clip:      "det_clip",
		Target:    "smile",
		Curve:     MorphCurveTalk,
		Duration:  2.0,
		FPS:       30.0,
		Amplitude: 0.85,
		Cycles:    2,
	}
	if _, err := GenerateMorphAnimGLB(inPath, detA, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateMorphAnimGLB(inPath, detB, opts); err != nil {
		t.Fatal(err)
	}
	bA, _ := os.ReadFile(detA)
	bB, _ := os.ReadFile(detB)
	if !bytes.Equal(bA, bB) {
		t.Fatal("GenerateMorphAnimGLB is not byte-deterministic")
	}
}

func TestMorphAnimErrors(t *testing.T) {
	dir := t.TempDir()
	noMorph := filepath.Join(dir, "nomorph.glb")
	if err := os.WriteFile(noMorph, manmTestBuildMorphGLB(t, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "out.glb")
	if _, err := GenerateMorphAnimGLB(noMorph, outPath, MorphAnimOptions{}); err == nil {
		t.Fatal("expected error for GLB without morph targets")
	}

	withMorph := filepath.Join(dir, "morph.glb")
	if err := os.WriteFile(withMorph, manmTestBuildMorphGLB(t, []string{"blink"}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateMorphAnimGLB(withMorph, outPath, MorphAnimOptions{Target: "nonexistent"}); err == nil {
		t.Fatal("expected error for unknown target name")
	}
	if _, err := GenerateMorphAnimGLB(withMorph, outPath, MorphAnimOptions{Target: "5"}); err == nil {
		t.Fatal("expected error for out-of-range target index")
	}
	if _, err := GenerateMorphAnimGLB(withMorph, outPath, MorphAnimOptions{Curve: MorphCurveKeys}); err == nil {
		t.Fatal("expected error for keys curve with empty keys")
	}
}
