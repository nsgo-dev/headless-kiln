package mesho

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

func TestMeshOrganCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCathedral := filepath.Join(dir, "cathedral.glb")

	// JSON run for Gothic cathedral pipe organ with explicit parameters.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "organ",
		"-preset", "cathedral",
		"-width", "3.8",
		"-depth", "1.9",
		"-height", "5.5",
		"-pipe-count", "33",
		"-manuals", "3",
		"-bench=true",
		"-segments", "16",
		"-wood-color", "#4a2e1b",
		"-pipe-color", "#c8cfd6",
		"-gold-color", "#d4a83c",
		"-key-color", "#f4efe2",
		"-glow-color", "#ffcf78",
		"-seed", "7",
		"-json",
		"-o", outCathedral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh organ cathedral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc morgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCathedral ||
		doc.Preset != "cathedral" || doc.PipeCount != 33 || doc.Manuals != 3 || !doc.Bench ||
		doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-5.5) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCathedral)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text runs across remaining presets.
	for _, tc := range []struct {
		preset string
		bench  string
	}{
		{"hammond", "true"},
		{"baroque", "false"},
		{"haunted", "true"},
		{"theater", "true"},
	} {
		outFile := filepath.Join(dir, tc.preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "organ",
			"-preset", tc.preset,
			"-bench=" + tc.bench,
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh organ %s exit %d, stderr=%s", tc.preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outFile) || !strings.Contains(stdout.String(), "preset="+tc.preset) {
			t.Fatalf("unexpected plain stdout for %s: %q", tc.preset, stdout.String())
		}
	}
}

func TestMeshOrganCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "organ"},
		{"gen", "mesh", "organ", "extra.glb", "-o", outPath},
		{"gen", "mesh", "organ", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "organ", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "organ", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "organ", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "organ", "-pipe-count", "3", "-o", outPath},
		{"gen", "mesh", "organ", "-pipe-count", "100", "-o", outPath},
		{"gen", "mesh", "organ", "-manuals", "6", "-o", outPath},
		{"gen", "mesh", "organ", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "organ", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "organ", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
