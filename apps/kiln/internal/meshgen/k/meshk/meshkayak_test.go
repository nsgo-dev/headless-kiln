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

func TestMeshKayakCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTouring := filepath.Join(dir, "touring.glb")

	// JSON run for ocean touring kayak with explicit colors and paddle.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "kayak",
		"-preset", "touring",
		"-length", "5.20",
		"-width", "0.60",
		"-hull-depth", "0.35",
		"-rocker", "0.16",
		"-cockpits", "1",
		"-paddle=true",
		"-segments", "24",
		"-hull-color", "#f29f05",
		"-deck-color", "#e86a17",
		"-trim-color", "#1f2428",
		"-seat-color", "#2e353b",
		"-paddle-color", "#262a2e",
		"-seed", "7",
		"-json",
		"-o", outTouring,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayak touring exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mkykResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTouring ||
		doc.Preset != "touring" || doc.Segments != 24 || !doc.Paddle || doc.Cockpits != 1 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("unexpected bounds min Y: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outTouring)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for fishing kayak without paddle.
	outFishing := filepath.Join(dir, "fishing.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "kayak",
		"-preset", "fishing",
		"-paddle=false",
		"-o", outFishing,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh kayak fishing exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFishing) ||
		!strings.Contains(stdout.String(), "preset=fishing") ||
		!strings.Contains(stdout.String(), "paddle=false") ||
		!strings.Contains(stdout.String(), "submeshes=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshKayakCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "kayak"},
		{"gen", "mesh", "kayak", "extra.glb", "-o", outPath},
		{"gen", "mesh", "kayak", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "kayak", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "kayak", "-length", "10.0", "-o", outPath},
		{"gen", "mesh", "kayak", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "kayak", "-hull-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "kayak", "-rocker", "0.8", "-o", outPath},
		{"gen", "mesh", "kayak", "-cockpits", "3", "-o", outPath},
		{"gen", "mesh", "kayak", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "kayak", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "kayak", "-hull-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad hull-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
