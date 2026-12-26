package clitests4

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// rbfTestArmGLB writes UpperArm > Forearm, a Body with the morph target lift and the clip "raise" turning UpperArm about z from 0 to 90 degrees over 2 s.
func rbfTestArmGLB(t *testing.T, dir string) string {
	t.Helper()
	var bin []byte
	f32 := func(vals ...float32) (int, int) {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		return off, 4 * len(vals)
	}
	s := float32(math.Sin(math.Pi / 8))
	c := float32(math.Cos(math.Pi / 8))
	p0, p1 := f32(0, 0, 0, 1, 0, 0, 0, 1, 0)
	d0, d1 := f32(0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0)
	t0, t1 := f32(0, 1, 2)
	r0, r1 := f32(0, 0, 0, 1, 0, 0, s, c, 0, 0, float32(math.Sqrt2/2), float32(math.Sqrt2/2))
	view := func(off, n int) map[string]any {
		return map[string]any{"buffer": 0, "byteOffset": off, "byteLength": n}
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 2}}},
		"nodes": []map[string]any{
			{"name": "UpperArm", "translation": []float32{0.2, 1.4, 0}, "children": []int{1}},
			{"name": "Forearm", "translation": []float32{0.3, 0, 0}},
			{"name": "Body", "mesh": 0},
		},
		"meshes": []map[string]any{{
			"weights":    []float32{0},
			"extras":     map[string]any{"targetNames": []string{"lift"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "targets": []map[string]int{{"POSITION": 1}}}},
		}},
		"animations": []map[string]any{{
			"name":     "raise",
			"samplers": []map[string]any{{"input": 2, "output": 3, "interpolation": "LINEAR"}},
			"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 0, "path": "rotation"}}},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{view(p0, p1), view(d0, d1), view(t0, t1), view(r0, r1)},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
			{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC3"},
			{"bufferView": 2, "componentType": 5126, "count": 3, "type": "SCALAR", "min": []float32{0}, "max": []float32{2}},
			{"bufferView": 3, "componentType": 5126, "count": 3, "type": "VEC4"},
		},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "arm.glb")
	if err := os.WriteFile(path, clitest2.PackTestGLB(js, bin), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDriverCLIRBF(t *testing.T) {
	dir := t.TempDir()
	in := rbfTestArmGLB(t, dir)
	spec := filepath.Join(dir, "arm.rbf.yaml")
	src := "rbf:\n  - name: shoulder\n    sources: [UpperArm]\n    radius: 60\n    outputs: [Body/morph:lift]\n    poses:\n      - {name: up, clip: raise, time: 2, values: [1]}\n"
	if err := os.WriteFile(spec, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	out, side, py := filepath.Join(dir, "out.glb"), filepath.Join(dir, "rbf.json"), filepath.Join(dir, "arm.rbf.py")
	code, stdout, stderr := clitest1.RunCapture(t, "driver", in, "-rbf", spec, "-store", "-rbf-json", side, "-unreal", py, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("driver: %d %s %s", code, stdout, stderr)
	}
	var doc struct {
		OK  bool `json:"ok"`
		RBF []struct {
			Name        string  `json:"name"`
			Poses       int     `json:"poses"`
			TargetError float64 `json:"targetError"`
		} `json:"rbf"`
		RBFExported *struct {
			Solvers []any `json:"solvers"`
		} `json:"rbfExported"`
		PoseClips []string `json:"poseClips"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || len(doc.RBF) != 1 || doc.RBF[0].Poses != 2 || doc.RBF[0].TargetError > 1e-6 || doc.RBFExported == nil || len(doc.PoseClips) != 1 {
		t.Fatalf("json %s (%v)", stdout, err)
	}
	g, err := gltf.Load(clitest1.MustRead(t, out), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Animations) != 2 || g.Animations[1].Name != "rbf_shoulder_poses" {
		t.Fatalf("clips %d", len(g.Animations))
	}
	for _, ch := range g.Animations[0].Channels {
		if ch.Path != gltf.PathWeights {
			continue
		}
		if n := len(ch.Values); n != 3 || math.Abs(float64(ch.Values[0])) > 1e-6 || math.Abs(float64(ch.Values[2])-1) > 1e-6 || ch.Values[1] <= 0 || ch.Values[1] >= 1 {
			t.Errorf("lift keys %v, want 0, a blend, 1", ch.Values)
		}
	}
	var solvers struct {
		Version int `json:"version"`
		Solvers []struct {
			Unreal struct {
				SourceBones []string `json:"sourceBones"`
			} `json:"unreal"`
			Coefficients [][]float64 `json:"coefficients"`
		} `json:"solvers"`
	}
	if err := json.Unmarshal(clitest1.MustRead(t, side), &solvers); err != nil || solvers.Version != 1 || len(solvers.Solvers) != 1 || len(solvers.Solvers[0].Coefficients) != 2 || solvers.Solvers[0].Unreal.SourceBones[0] != "UpperArm" {
		t.Fatalf("solver data %s (%v)", clitest1.MustRead(t, side), err)
	}
	if script := string(clitest1.MustRead(t, py)); !strings.Contains(script, "PoseAssetFactory") || !strings.Contains(script, `"rbf_shoulder_poses"`) {
		t.Error("unreal script lacks the pose asset setup")
	}

	// The stored driver bakes the same clip with no flags, and writes its solver data again.
	again, side2 := filepath.Join(dir, "again.glb"), filepath.Join(dir, "rbf2.json")
	if code, _, stderr := clitest1.RunCapture(t, "driver", out, "-clip", "raise", "-rbf-json", side2, "-o", again); code != clicore.ExitOK {
		t.Fatalf("stored bake: %d %s", code, stderr)
	}
	if !bytes.Equal(clitest1.MustRead(t, side), clitest1.MustRead(t, side2)) {
		t.Error("the stored solver data differs from the exported")
	}
}

func TestDriverCLIRBFErrors(t *testing.T) {
	dir := t.TempDir()
	in := rbfTestArmGLB(t, dir)
	out := filepath.Join(dir, "out.glb")
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("rbf:\n  - {name: s, sources: [UpperArm], outputs: [Body/morph:lift], poses: [{values: [1, 2]}]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"driver", in, "-o", out, "-rbf", bad},
		{"driver", in, "-o", out, "-unreal", filepath.Join(dir, "x.txt"), "-rbf", bad},
		{"driver", in, "-o", out, "-unreal", filepath.Join(dir, "x.py")},
		{"driver", in, "-o", out, "-rbf-json", filepath.Join(dir, "x.json"), "-driver", "Body/morph:lift = 1"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "driver", in, "-o", out, "-rbf", filepath.Join(dir, "missing.yaml")); code != clicore.ExitFailed || !strings.Contains(stderr, "-rbf: ") {
		t.Errorf("missing -rbf file = %d, want ExitFailed; stderr=%s", code, stderr)
	}
}
