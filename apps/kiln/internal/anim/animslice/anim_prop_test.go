package animslice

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

func aprpTestBuildStaticCubeGLB(t *testing.T, withRestTRS bool) []byte {
	t.Helper()

	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addVec3 := func(vals []float32) int {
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
		lo := [3]float32{vals[0], vals[1], vals[2]}
		hi := lo
		for i := 3; i+2 < len(vals); i += 3 {
			for c := range 3 {
				lo[c] = min(lo[c], vals[i+c])
				hi[c] = max(hi[c], vals[i+c])
			}
		}
		idx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / 3,
			"type":          "VEC3",
			"min":           lo[:],
			"max":           hi[:],
		})
		return idx
	}

	// Minimal 8-vertex cube positions.
	posAcc := addVec3([]float32{
		-0.5, -0.5, -0.5,
		0.5, -0.5, -0.5,
		0.5, 0.5, -0.5,
		-0.5, 0.5, -0.5,
		-0.5, -0.5, 0.5,
		0.5, -0.5, 0.5,
		0.5, 0.5, 0.5,
		-0.5, 0.5, 0.5,
	})

	node0 := map[string]any{
		"name": "CubeProp",
		"mesh": 0,
	}
	if withRestTRS {
		// Rest translation (1, 2, -3), rest rotation 45 deg around X, rest scale (2, 1.5, 0.5).
		s := float32(math.Sin(math.Pi / 8))
		c := float32(math.Cos(math.Pi / 8))
		node0["translation"] = []float32{1.0, 2.0, -3.0}
		node0["rotation"] = []float32{s, 0, 0, c}
		node0["scale"] = []float32{2.0, 1.5, 0.5}
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{node0},
		"meshes": []map[string]any{
			{
				"name": "CubeMesh",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
					},
				},
			},
		},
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

func aprpTestAssertUnitQuats(t *testing.T, ch gltf.AnimationChannel) {
	t.Helper()
	if ch.Path != gltf.PathRotation || ch.Stride != 4 {
		t.Fatalf("expected rotation channel stride 4, got path=%s stride=%d", ch.Path, ch.Stride)
	}
	n := len(ch.Times)
	for k := range n {
		base := k * 4
		x, y, z, w := float64(ch.Values[base]), float64(ch.Values[base+1]), float64(ch.Values[base+2]), float64(ch.Values[base+3])
		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		if math.Abs(norm-1.0) > 1e-5 {
			t.Fatalf("keyframe %d quaternion not unit length: len=%v (%v,%v,%v,%v)", k, norm, x, y, z, w)
		}
	}
	// Seamless rotation endpoints: q(0) and q(end) represent the same orientation (|dot| == 1).
	last := (n - 1) * 4
	dot := math.Abs(
		float64(ch.Values[0])*float64(ch.Values[last]) +
			float64(ch.Values[1])*float64(ch.Values[last+1]) +
			float64(ch.Values[2])*float64(ch.Values[last+2]) +
			float64(ch.Values[3])*float64(ch.Values[last+3]),
	)
	if math.Abs(dot-1.0) > 1e-5 {
		t.Fatalf("rotation endpoints do not match: |dot(q0, qEnd)| = %v, want 1.0", dot)
	}
}

func aprpTestAssertSeamlessVec3(t *testing.T, ch gltf.AnimationChannel) {
	t.Helper()
	if ch.Stride != 3 {
		t.Fatalf("expected stride 3, got %d", ch.Stride)
	}
	n := len(ch.Times)
	last := (n - 1) * 3
	for c := range 3 {
		if math.Abs(float64(ch.Values[c]-ch.Values[last+c])) > 1e-6 {
			t.Fatalf("%s endpoint mismatch on component %d: start=%v end=%v", ch.Path, c, ch.Values[c], ch.Values[last+c])
		}
	}
}

func TestAnimPropTypesAndParsing(t *testing.T) {
	all := ListAnimPropTypes()
	if len(all) != 6 {
		t.Fatalf("expected 6 prop types, got %d (%v)", len(all), all)
	}
	for _, pt := range all {
		got, err := ParseAnimPropType(string(pt))
		if err != nil || got != pt {
			t.Fatalf("ParseAnimPropType(%q) = %q, %v", pt, got, err)
		}
	}
	if _, err := ParseAnimPropType("bogus"); err == nil {
		t.Fatal("expected error for unknown preset")
	}
}

func TestAnimPropAllSixPresets(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	if err := os.WriteFile(inPath, aprpTestBuildStaticCubeGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name         string
		opts         AnimPropOptions
		wantChannels int
		check        func(t *testing.T, doc *gltf.Document, anim gltf.Animation)
	}{
		{
			name: "spin",
			opts: AnimPropOptions{
				Type:     AnimPropSpin,
				Duration: 2.0,
				FPS:      20.0,
				Axis:     "y",
				Turns:    1,
			},
			wantChannels: 1,
			check: func(t *testing.T, doc *gltf.Document, a gltf.Animation) {
				ch := a.Channels[0]
				if ch.Path != gltf.PathRotation {
					t.Fatalf("spin channel path = %s, want rotation", ch.Path)
				}
				aprpTestAssertUnitQuats(t, ch)
				// At t=0, rotation matches rest rotation of node 0.
				rest := doc.Nodes[0].Rotation
				dot := math.Abs(float64(ch.Values[0]*rest.X + ch.Values[1]*rest.Y + ch.Values[2]*rest.Z + ch.Values[3]*rest.W))
				if math.Abs(dot-1.0) > 1e-5 {
					t.Fatalf("spin t=0 does not preserve rest rotation: |dot|=%v", dot)
				}
			},
		},
		{
			name: "bob",
			opts: AnimPropOptions{
				Type:      AnimPropBob,
				Duration:  2.0,
				FPS:       20.0,
				Amplitude: 0.25,
			},
			wantChannels: 1,
			check: func(t *testing.T, doc *gltf.Document, a gltf.Animation) {
				ch := a.Channels[0]
				if ch.Path != gltf.PathTranslation {
					t.Fatalf("bob channel path = %s, want translation", ch.Path)
				}
				aprpTestAssertSeamlessVec3(t, ch)
				rest := doc.Nodes[0].Translation
				// Start at rest translation.
				if math.Abs(float64(ch.Values[0]-rest.X)) > 1e-5 ||
					math.Abs(float64(ch.Values[1]-rest.Y)) > 1e-5 ||
					math.Abs(float64(ch.Values[2]-rest.Z)) > 1e-5 {
					t.Fatalf("bob start = (%v,%v,%v), want rest (%v,%v,%v)",
						ch.Values[0], ch.Values[1], ch.Values[2], rest.X, rest.Y, rest.Z)
				}
				// Quarter period (sin = 1) peaks at rest.Y + 0.25.
				qtr := (len(ch.Times) - 1) / 4
				if math.Abs(float64(ch.Values[qtr*3+1])-(float64(rest.Y)+0.25)) > 1e-4 {
					t.Fatalf("bob quarter Y = %v, want %v", ch.Values[qtr*3+1], float64(rest.Y)+0.25)
				}
			},
		},
		{
			name: "spin-bob",
			opts: AnimPropOptions{
				Type:      AnimPropSpinBob,
				Duration:  2.0,
				FPS:       20.0,
				Axis:      "y",
				Amplitude: 0.15,
				Turns:     1,
			},
			wantChannels: 2,
			check: func(t *testing.T, _ *gltf.Document, a gltf.Animation) {
				var hasT, hasR bool
				for _, ch := range a.Channels {
					switch ch.Path {
					case gltf.PathTranslation:
						hasT = true
						aprpTestAssertSeamlessVec3(t, ch)
					case gltf.PathRotation:
						hasR = true
						aprpTestAssertUnitQuats(t, ch)
					}
				}
				if !hasT || !hasR {
					t.Fatalf("spin-bob expected translation + rotation channels, got hasT=%v hasR=%v", hasT, hasR)
				}
			},
		},
		{
			name: "pulse",
			opts: AnimPropOptions{
				Type:      AnimPropPulse,
				Duration:  2.0,
				FPS:       20.0,
				Amplitude: 0.2,
			},
			wantChannels: 1,
			check: func(t *testing.T, doc *gltf.Document, a gltf.Animation) {
				ch := a.Channels[0]
				if ch.Path != gltf.PathScale {
					t.Fatalf("pulse channel path = %s, want scale", ch.Path)
				}
				aprpTestAssertSeamlessVec3(t, ch)
				rest := doc.Nodes[0].Scale
				qtr := (len(ch.Times) - 1) / 4
				wantX := float64(rest.X) * 1.2
				wantY := float64(rest.Y) * 1.2
				wantZ := float64(rest.Z) * 1.2
				if math.Abs(float64(ch.Values[qtr*3+0])-wantX) > 1e-4 ||
					math.Abs(float64(ch.Values[qtr*3+1])-wantY) > 1e-4 ||
					math.Abs(float64(ch.Values[qtr*3+2])-wantZ) > 1e-4 {
					t.Fatalf("pulse quarter scale = (%v,%v,%v), want (%v,%v,%v)",
						ch.Values[qtr*3+0], ch.Values[qtr*3+1], ch.Values[qtr*3+2], wantX, wantY, wantZ)
				}
			},
		},
		{
			name: "pendulum",
			opts: AnimPropOptions{
				Type:      AnimPropPendulum,
				Duration:  2.0,
				FPS:       20.0,
				Axis:      "z",
				Amplitude: 30.0,
			},
			wantChannels: 1,
			check: func(t *testing.T, _ *gltf.Document, a gltf.Animation) {
				ch := a.Channels[0]
				if ch.Path != gltf.PathRotation {
					t.Fatalf("pendulum channel path = %s, want rotation", ch.Path)
				}
				aprpTestAssertUnitQuats(t, ch)
			},
		},
		{
			name: "orbit",
			opts: AnimPropOptions{
				Type:      AnimPropOrbit,
				Duration:  2.0,
				FPS:       20.0,
				Amplitude: 1.5,
				Turns:     1,
			},
			wantChannels: 1,
			check: func(t *testing.T, doc *gltf.Document, a gltf.Animation) {
				ch := a.Channels[0]
				if ch.Path != gltf.PathTranslation {
					t.Fatalf("orbit channel path = %s, want translation", ch.Path)
				}
				aprpTestAssertSeamlessVec3(t, ch)
				rest := doc.Nodes[0].Translation
				for k := range len(ch.Times) {
					dx := float64(ch.Values[k*3+0] - rest.X)
					dy := float64(ch.Values[k*3+1] - rest.Y)
					dz := float64(ch.Values[k*3+2] - rest.Z)
					if math.Abs(dy) > 1e-5 {
						t.Fatalf("orbit key %d altered Y: dy=%v", k, dy)
					}
					r := math.Hypot(dx, dz)
					if math.Abs(r-1.5) > 1e-4 {
						t.Fatalf("orbit key %d radius = %v, want 1.5", k, r)
					}
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			rep, err := GeneratePropAnimGLB(inPath, outPath, tc.opts)
			if err != nil {
				t.Fatalf("GeneratePropAnimGLB: %v", err)
			}
			if rep.Type != tc.opts.Type || rep.Clip != string(tc.opts.Type) {
				t.Fatalf("unexpected type/clip in report: %+v", rep)
			}
			if rep.Channels != tc.wantChannels {
				t.Fatalf("report.Channels = %d, want %d", rep.Channels, tc.wantChannels)
			}
			if rep.NodeIndex != 0 || rep.NodeName != "CubeProp" || rep.TotalAnimations != 1 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.Keyframes != 41 {
				t.Fatalf("report.Keyframes = %d, want 41", rep.Keyframes)
			}

			outBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gltf.Load(outBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(doc.Animations) != 1 {
				t.Fatalf("len(doc.Animations) = %d, want 1", len(doc.Animations))
			}
			a := doc.Animations[0]
			if len(a.Channels) != tc.wantChannels {
				t.Fatalf("len(a.Channels) = %d, want %d", len(a.Channels), tc.wantChannels)
			}
			for _, ch := range a.Channels {
				if ch.Times[0] != 0 || math.Abs(float64(ch.Times[len(ch.Times)-1])-tc.opts.Duration) > 1e-5 {
					t.Fatalf("unexpected time range [%v, %v]", ch.Times[0], ch.Times[len(ch.Times)-1])
				}
			}
			tc.check(t, doc, a)
		})
	}
}

func TestAnimPropAppendReplaceAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	if err := os.WriteFile(inPath, aprpTestBuildStaticCubeGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	step1 := filepath.Join(dir, "step1.glb")
	rep1, err := GeneratePropAnimGLB(inPath, step1, AnimPropOptions{
		Type:     AnimPropSpin,
		Clip:     "idle",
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
	rep2, err := GeneratePropAnimGLB(step1, step2, AnimPropOptions{
		Type:     AnimPropPulse,
		Clip:     "highlight",
		Duration: 1.0,
		FPS:      10.0,
	})
	if err != nil {
		t.Fatalf("step2: %v", err)
	}
	if rep2.TotalAnimations != 2 {
		t.Fatalf("step2 TotalAnimations = %d, want 2", rep2.TotalAnimations)
	}

	// Replace the first clip by name.
	step3 := filepath.Join(dir, "step3.glb")
	rep3, err := GeneratePropAnimGLB(step2, step3, AnimPropOptions{
		Type:     AnimPropSpinBob,
		Clip:     "idle",
		Duration: 1.5,
		FPS:      10.0,
		Replace:  true,
	})
	if err != nil {
		t.Fatalf("step3 replace: %v", err)
	}
	if rep3.TotalAnimations != 2 || rep3.Channels != 2 {
		t.Fatalf("step3 unexpected report: %+v", rep3)
	}

	outBytes, err := os.ReadFile(step3)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 || doc.Animations[0].Name != "idle" || doc.Animations[1].Name != "highlight" {
		t.Fatalf("unexpected animation order after replace: %+v", doc.Animations)
	}
	if len(doc.Animations[0].Channels) != 2 {
		t.Fatalf("replaced clip channels = %d, want 2", len(doc.Animations[0].Channels))
	}

	// Byte determinism check.
	detA := filepath.Join(dir, "detA.glb")
	detB := filepath.Join(dir, "detB.glb")
	opts := AnimPropOptions{
		Type:      AnimPropSpinBob,
		Clip:      "pickup",
		Duration:  2.0,
		FPS:       30.0,
		Axis:      "y",
		Amplitude: 0.2,
		Turns:     2,
	}
	if _, err := GeneratePropAnimGLB(inPath, detA, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := GeneratePropAnimGLB(inPath, detB, opts); err != nil {
		t.Fatal(err)
	}
	bA, _ := os.ReadFile(detA)
	bB, _ := os.ReadFile(detB)
	if !bytes.Equal(bA, bB) {
		t.Fatal("GeneratePropAnimGLB is not byte-deterministic")
	}
}

func TestAnimPropErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aprpTestBuildStaticCubeGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	bad := []AnimPropOptions{
		{Type: "bogus"},
		{Axis: "w"},
		{FPS: 1.0},
		{FPS: 240.0},
		{Duration: -1.0},
		{Turns: -1},
		{Node: "DoesNotExist"},
		{Node: "99"},
	}
	for i, opts := range bad {
		if _, err := GeneratePropAnimGLB(inPath, outPath, opts); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
}
