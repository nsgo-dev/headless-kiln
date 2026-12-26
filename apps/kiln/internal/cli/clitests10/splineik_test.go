package clitests10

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

// splineikTestGLB writes Base > Seg1 > Seg2 > Tip, a skinned tentacle of three half-metre segments along +Y, and the hooks H0, H1, H2 beside it, with no clips.
func splineikTestGLB(t *testing.T, dir string) string {
	t.Helper()
	glb := clitest3.InternalTestGLB(t, map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 4, 5, 6}}},
		"nodes": []any{
			map[string]any{"name": "Base", "children": []int{1}},
			map[string]any{"name": "Seg1", "translation": []float64{0, 0.5, 0}, "children": []int{2}},
			map[string]any{"name": "Seg2", "translation": []float64{0, 0.5, 0}, "children": []int{3}},
			map[string]any{"name": "Tip", "translation": []float64{0, 0.5, 0}},
			map[string]any{"name": "H0"},
			map[string]any{"name": "H1", "translation": []float64{0.5, 1, 0}},
			map[string]any{"name": "H2", "translation": []float64{0, 2, 0}},
		},
		"skins": []any{map[string]any{"joints": []int{0, 1, 2, 3}}},
	})
	path := filepath.Join(dir, "tentacle.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSplineIKCLI(t *testing.T) {
	dir := t.TempDir()
	in := splineikTestGLB(t, dir)
	out := filepath.Join(dir, "follow.glb")
	var outs [2][]byte
	for i := range outs {
		code, stdout, stderr := clitest1.RunCapture(t, "splineik", in, "-chain", "Tip", "-count", "3", "-points", "0,0,0;0.6,0.8,0;0,1.6,0.4", "-twist", "0,45,90", "-new-clip", "follow", "-frames", "3", "-fps", "10", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("splineik: %d %s", code, stderr)
		}
		var doc struct {
			OK           bool       `json:"ok"`
			Clip         string     `json:"clip"`
			Created      bool       `json:"created"`
			Frames       int        `json:"frames"`
			Bones        []string   `json:"bones"`
			Fit          string     `json:"fit"`
			ChainLength  float64    `json:"chainLength"`
			ChainScale   [2]float64 `json:"chainScale"`
			FramesSolved int        `json:"framesSolved"`
			Channels     []string   `json:"channels"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil || !doc.OK || doc.Clip != "follow" || !doc.Created || doc.Frames != 3 || doc.FramesSolved != 3 || len(doc.Bones) != 3 || doc.Fit != "curve" || doc.ChainLength != 1.5 || doc.ChainScale[0] <= 1 || len(doc.Channels) != 9 {
			t.Fatalf("json %s (%v)", stdout, err)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs differ")
	}

	curve := filepath.Join(dir, "rope.curve.yaml")
	if err := os.WriteFile(curve, []byte("spline: bezier\npoints:\n  - pos: [0, 0, 0]\n    radius: 0.5\n  - pos: [0.5, 1, 0]\n  - {pos: [0, 2, 0], tilt: 30}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "splineik", out, "-clip", "follow", "-chain", "Tip", "-curve", curve, "-hooks", "H0,H1,H2", "-fit", "chain", "-even", "-y-scale", "none", "-xz-scale", "volume-preserve", "-use-curve-radius", "-influence", "0:0,0.2:1", "-o", again)
	if code != clicore.ExitOK || !strings.Contains(stdout, "wrote "+again) || !strings.Contains(stdout, "fit=chain y-scale=none xz-scale=volume-preserve") {
		t.Fatalf("splineik -curve -hooks: %d %s %s", code, stdout, stderr)
	}
}

func TestSplineIKCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := splineikTestGLB(t, dir)
	out := filepath.Join(dir, "out.glb")
	pts := "0,0,0;0,2,0"
	for _, args := range [][]string{
		{"splineik", in, "-chain", "Tip", "-points", pts},
		{"splineik", in, "-o", out, "-points", pts},
		{"splineik", in, "-o", out, "-chain", "Tip"},
		{"splineik", in, "extra.glb", "-o", out, "-chain", "Tip", "-points", pts},
		{"splineik", "in.gltf", "-o", out, "-chain", "Tip", "-points", pts},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", "0,0,0"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-curve", "c.yaml"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-hooks", "H0,H2"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-twist", "1,2,3"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-radius", "x,1"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-fit", "loose"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-y-scale", "stretch"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-xz-scale", "bulge"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-influence", "2"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-fps", "-1"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-new-clip", "x"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-new-clip", "x", "-frames", "3", "-clip", "y"},
		{"splineik", in, "-o", out, "-chain", "Tip", "-points", pts, "-frames", "3"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v = %d, want ExitUsage; stderr=%s", args, code, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "splineik", in, "-o", out, "-chain", "Tip", "-curve", filepath.Join(dir, "missing.yaml")); code != clicore.ExitFailed || !strings.Contains(stderr, "-curve: ") {
		t.Errorf("missing -curve file = %d, want ExitFailed; stderr=%s", code, stderr)
	}
	code, stdout, _ := clitest1.RunCapture(t, "splineik", in, "-o", out, "-json", "-chain", "Tip", "-points", pts)
	var doc clicore.JSONResult
	if code != clicore.ExitFailed || json.Unmarshal([]byte(stdout), &doc) != nil || doc.OK || !strings.Contains(doc.Error, "no animation clip") {
		t.Errorf("no clip: %d %s", code, stdout)
	}
	code, stdout, _ = clitest1.RunCapture(t, "splineik", in, "-o", out, "-json", "-chain", "Tip", "-hooks", "H0,Seg1", "-new-clip", "x", "-frames", "2")
	if code != clicore.ExitFailed || json.Unmarshal([]byte(stdout), &doc) != nil || !strings.Contains(doc.Error, "below the chain's root") {
		t.Errorf("hook in the chain: %d %s", code, stdout)
	}
}
