package meshse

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

func TestMeshSewerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVictorian := filepath.Join(dir, "victorian.glb")

	// JSON run for Victorian brick-vaulted sewer corridor.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sewer",
		"-preset", "victorian",
		"-length", "9.0",
		"-width", "5.0",
		"-height", "4.0",
		"-channel-width", "1.9",
		"-water-level", "0.6",
		"-grates=true",
		"-lamps=true",
		"-segments", "24",
		"-wall-color", "#7c4636",
		"-walkway-color", "#6a6d6e",
		"-water-color", "#2b4534",
		"-metal-color", "#5a4235",
		"-light-color", "#ffbe68",
		"-seed", "7",
		"-json",
		"-o", outVictorian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sewer victorian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mswrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVictorian ||
		doc.Preset != "victorian" || doc.Segments != 24 || !doc.Grates || !doc.Lamps ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVictorian)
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

	// Plain text run for dry industrial tunnel without lamps.
	outIndustrial := filepath.Join(dir, "industrial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sewer",
		"-preset", "industrial",
		"-water-level", "0",
		"-lamps=false",
		"-o", outIndustrial,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sewer industrial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outIndustrial) || !strings.Contains(stdout.String(), "preset=industrial") || !strings.Contains(stdout.String(), "lamps=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSewerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sewer"},
		{"gen", "mesh", "sewer", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sewer", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "sewer", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "sewer", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "sewer", "-height", "1.0", "-o", outPath},
		{"gen", "mesh", "sewer", "-channel-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "sewer", "-channel-width", "4.5", "-o", outPath},
		{"gen", "mesh", "sewer", "-water-level", "-0.1", "-o", outPath},
		{"gen", "mesh", "sewer", "-water-level", "1.5", "-o", outPath},
		{"gen", "mesh", "sewer", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "sewer", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sewer", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
