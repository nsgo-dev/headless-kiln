package meshtr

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

func TestMeshTrumpetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJazz := filepath.Join(dir, "jazz.glb")

	// JSON run for classic B-flat jazz trumpet.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "trumpet",
		"-preset", "jazz",
		"-scale", "1.1",
		"-length", "0.50",
		"-bell-radius", "0.065",
		"-valves", "3",
		"-segments", "24",
		"-brass-color", "#d8a638",
		"-silver-color", "#d8dce2",
		"-pearl-color", "#f2efe8",
		"-seed", "7",
		"-json",
		"-o", outJazz,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trumpet jazz exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJazz ||
		doc.Preset != "jazz" || doc.Valves != 3 || doc.Segments != 24 ||
		doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded trumpet at Y=0, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outJazz)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for herald trumpet with banner.
	outHerald := filepath.Join(dir, "herald.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "trumpet",
		"-preset", "herald",
		"-banner=true",
		"-banner-color", "#9e1b24",
		"-o", outHerald,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh trumpet herald exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHerald) || !strings.Contains(stdout.String(), "preset=herald") || !strings.Contains(stdout.String(), "banner=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrumpetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "trumpet"},
		{"gen", "mesh", "trumpet", "extra.glb", "-o", outPath},
		{"gen", "mesh", "trumpet", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "trumpet", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "trumpet", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "trumpet", "-bell-radius", "0", "-o", outPath},
		{"gen", "mesh", "trumpet", "-valves", "-1", "-o", outPath},
		{"gen", "mesh", "trumpet", "-valves", "5", "-o", outPath},
		{"gen", "mesh", "trumpet", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "trumpet", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "trumpet", "-brass-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad brass-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
