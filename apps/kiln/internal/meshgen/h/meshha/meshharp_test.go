package meshha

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

func TestMeshHarpCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outConcert := filepath.Join(dir, "concert.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshharp",
		"-preset", "concert",
		"-height", "1.90",
		"-width", "0.96",
		"-depth", "0.48",
		"-strings", "34",
		"-pedals", "7",
		"-segments", "20",
		"-wood-color", "#4a2818",
		"-gold-color", "#d8ad46",
		"-string-color", "#e6e2d6",
		"-soundboard-color", "#d9b47c",
		"-seed", "7",
		"-json",
		"-o", outConcert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshharp concert exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshharp" || doc.Output != outConcert ||
		doc.Preset != "concert" || doc.Strings != 34 || doc.Pedals != 7 ||
		doc.Segments != 20 || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-1.90) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outConcert)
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

	// Plain text run for laser harp preset.
	outLaser := filepath.Join(dir, "laser.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshharp",
		"-preset", "laser",
		"-strings", "14",
		"-glow-color", "#00ffaa",
		"-o", outLaser,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshharp laser exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLaser) || !strings.Contains(stdout.String(), "preset=laser") || !strings.Contains(stdout.String(), "strings=14") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHarpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshharp"},
		{"meshharp", "extra.glb", "-o", outPath},
		{"meshharp", "-preset", "guitar", "-o", outPath},
		{"meshharp", "-height", "0", "-o", outPath},
		{"meshharp", "-height", "-1", "-o", outPath},
		{"meshharp", "-width", "0", "-o", outPath},
		{"meshharp", "-depth", "-0.2", "-o", outPath},
		{"meshharp", "-strings", "2", "-o", outPath},
		{"meshharp", "-strings", "65", "-o", outPath},
		{"meshharp", "-pedals", "-2", "-o", outPath},
		{"meshharp", "-pedals", "10", "-o", outPath},
		{"meshharp", "-segments", "5", "-o", outPath},
		{"meshharp", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshharp", "-gold-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad gold-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
