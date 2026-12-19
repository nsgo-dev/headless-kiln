package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// ikchainTestGLB writes Base > Seg1 > Seg2 > Tip, a tentacle of three half-metre segments along +Y, and a Ball, with no clips.
func ikchainTestGLB(t *testing.T, dir string) string {
	t.Helper()
	glb := clitest3.InternalTestGLB(t, map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 4}}},
		"nodes": []any{
			map[string]any{"name": "Base", "children": []int{1}},
			map[string]any{"name": "Seg1", "translation": []float64{0, 0.5, 0}, "children": []int{2}},
			map[string]any{"name": "Seg2", "translation": []float64{0, 0.5, 0}, "children": []int{3}},
			map[string]any{"name": "Tip", "translation": []float64{0, 0.5, 0}},
			map[string]any{"name": "Ball", "translation": []float64{0.6, 1.2, 0.3}},
		},
	})
	path := filepath.Join(dir, "tentacle.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestIKChainCLI(t *testing.T) {
	dir := t.TempDir()
	in := ikchainTestGLB(t, dir)
	out := filepath.Join(dir, "reach.glb")
	var outs [2][]byte
	for i := range outs {
		code, stdout, stderr := clitest1.RunCapture(t, "ikchain", in, "-new-clip", "reach", "-frames", "5", "-fps", "10", "-ik", "tip=Tip; use-tail=false; chain=3; target=0:0.8,0.6,0|0.4:-0.8,0.6,0", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("ikchain: %d %s", code, stderr)
		}
		var doc struct {
			OK          bool   `json:"ok"`
			Clip        string `json:"clip"`
			Created     bool   `json:"created"`
			Frames      int    `json:"frames"`
			Constraints []struct {
				Bones        []string `json:"bones"`
				FramesSolved int      `json:"framesSolved"`
				MaxResidual  float64  `json:"maxResidual"`
			} `json:"constraints"`
			Channels []string `json:"channels"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Clip != "reach" || !doc.Created || doc.Frames != 5 || len(doc.Constraints) != 1 || len(doc.Channels) != 3 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		if c := doc.Constraints[0]; len(c.Bones) != 3 || c.FramesSolved != 5 || c.MaxResidual > 1e-3 {
			t.Fatalf("constraint %+v", c)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs differ")
	}

	iks := filepath.Join(dir, "iks.yaml")
	src := "- tip: Tip\n  chain: 3\n  target: Ball\n  influence: 0.5\n  bones:\n    \"*\": {limit: {z: [-45, 45]}}\n"
	if err := os.WriteFile(iks, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "ikchain", out, "-clip", "reach", "-iks", iks, "-o", again)
	if code != clicore.ExitOK || !strings.Contains(stdout, "wrote "+again) || !strings.Contains(stdout, "dls") {
		t.Fatalf("ikchain -iks: %d %s %s", code, stdout, stderr)
	}
}

func TestIKChainCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := ikchainTestGLB(t, dir)
	out := filepath.Join(dir, "out.glb")
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("- tip: Tip\n  target: Ball\n  spin: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rule := "tip=Tip; target=Ball"
	for _, args := range [][]string{
		{"ikchain", in, "-ik", rule},
		{"ikchain", in, "-o", out},
		{"ikchain", in, "extra.glb", "-o", out, "-ik", rule},
		{"ikchain", "in.gltf", "-o", out, "-ik", rule},
		{"ikchain", in, "-o", out, "-ik", "tip=Tip"},
		{"ikchain", in, "-o", out, "-ik", "tip=Tip; target=Ball; chain=x"},
		{"ikchain", in, "-o", out, "-iks", bad},
		{"ikchain", in, "-o", out, "-fps", "-1", "-ik", rule},
		{"ikchain", in, "-o", out, "-new-clip", "x", "-ik", rule},
		{"ikchain", in, "-o", out, "-new-clip", "x", "-frames", "3", "-clip", "y", "-ik", rule},
		{"ikchain", in, "-o", out, "-frames", "3", "-ik", rule},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "ikchain", in, "-o", out, "-json", "-ik", rule)
	var doc clicore.JSONResult
	if code != clicore.ExitFailed || json.Unmarshal([]byte(stdout), &doc) != nil || doc.OK || !strings.Contains(doc.Error, "no animation clip") {
		t.Errorf("no clip: %d %s", code, stdout)
	}
}
