package meshk

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKitchenCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON counter run with custom dimensions and colors.
	outCounter := filepath.Join(dir, "counter.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "kitchen",
		"-style", "counter",
		"-width", "1.8",
		"-depth", "0.7",
		"-height", "0.92",
		"-body-color", "#e4ded2",
		"-top-color", "#6e5239",
		"-metal-color", "#cfd6dc",
		"-seed", "7",
		"-json",
		"-o", outCounter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kitchen counter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mktnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCounter ||
		doc.Style != "counter" || doc.Width != 1.8 || doc.Depth != 0.7 || doc.Height != 0.92 ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) < 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("counter not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCounter)
	if err != nil {
		t.Fatalf("read counter glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load counter failed: %v", err)
	}
	if len(g.Materials) < 3 {
		t.Fatalf("expected >= 3 glTF materials for counter, got %d", len(g.Materials))
	}

	// Plain text bar run using architectural defaults.
	outBar := filepath.Join(dir, "bar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kitchen",
		"-style", "bar",
		"-o", outBar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kitchen bar exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBar) || !strings.Contains(stdout.String(), "style=bar") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshKitchenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kitchen"},
		{"gen", "mesh", "kitchen", "extra.glb", "-o", outPath},
		{"gen", "mesh", "kitchen", "-style", "microwave", "-o", outPath},
		{"gen", "mesh", "kitchen", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "kitchen", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "kitchen", "-height", "-0.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "kitchen", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
