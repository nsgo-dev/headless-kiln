package meshgo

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

func TestMeshGondolaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlpine := filepath.Join(dir, "alpine.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gondola",
		"-preset", "alpine",
		"-length", "2.6",
		"-width", "1.9",
		"-height", "2.3",
		"-hanger-height", "1.6",
		"-cable-length", "6.0",
		"-seats", "8",
		"-segments", "24",
		"-body-color", "#c82420",
		"-trim-color", "#d6dce2",
		"-glass-color", "#1d3548",
		"-metal-color", "#9aa3ad",
		"-accent-color", "#ffe4a8",
		"-seed", "7",
		"-json",
		"-o", outAlpine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gondola alpine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgondResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAlpine ||
		doc.Preset != "alpine" || doc.Seats != 8 || doc.Segments != 24 ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected boundsMin: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outAlpine)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for Venetian canal gondola.
	outVenetian := filepath.Join(dir, "venetian.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gondola",
		"-preset", "venetian",
		"-seats", "4",
		"-o", outVenetian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gondola venetian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVenetian) || !strings.Contains(stdout.String(), "preset=venetian") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGondolaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gondola"},
		{"gen", "mesh", "gondola", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gondola", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "gondola", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "gondola", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "gondola", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "gondola", "-hanger-height", "-1", "-o", outPath},
		{"gen", "mesh", "gondola", "-cable-length", "-1", "-o", outPath},
		{"gen", "mesh", "gondola", "-seats", "1", "-o", outPath},
		{"gen", "mesh", "gondola", "-seats", "33", "-o", outPath},
		{"gen", "mesh", "gondola", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "gondola", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "gondola", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
