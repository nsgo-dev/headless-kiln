package meshj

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

func TestMeshJukeboxCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWurlitzer := filepath.Join(dir, "wurlitzer.glb")

	// JSON run for classic 1946 Wurlitzer jukebox.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshjukebox",
		"-preset", "wurlitzer",
		"-width", "0.86",
		"-depth", "0.70",
		"-height", "1.60",
		"-buttons", "24",
		"-records", "12",
		"-segments", "24",
		"-wood-color", "#5e2612",
		"-chrome-color", "#dce2e8",
		"-grille-color", "#8c6d38",
		"-neon-a-color", "#ffaa22",
		"-neon-b-color", "#e82438",
		"-seed", "7",
		"-json",
		"-o", outWurlitzer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjukebox wurlitzer exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjbkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshjukebox" || doc.Output != outWurlitzer ||
		doc.Preset != "wurlitzer" || doc.Buttons != 24 || doc.Records != 12 || doc.Segments != 24 ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-1.60) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outWurlitzer)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for steampunk preset with default dimensions.
	outSteampunk := filepath.Join(dir, "steampunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshjukebox",
		"-preset", "steampunk",
		"-o", outSteampunk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjukebox steampunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSteampunk) || !strings.Contains(stdout.String(), "preset=steampunk") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJukeboxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshjukebox"},
		{"meshjukebox", "extra.glb", "-o", outPath},
		{"meshjukebox", "-preset", "unknown", "-o", outPath},
		{"meshjukebox", "-width", "-1", "-o", outPath},
		{"meshjukebox", "-depth", "-0.5", "-o", outPath},
		{"meshjukebox", "-height", "-2", "-o", outPath},
		{"meshjukebox", "-buttons", "2", "-o", outPath},
		{"meshjukebox", "-buttons", "41", "-o", outPath},
		{"meshjukebox", "-records", "-1", "-o", outPath},
		{"meshjukebox", "-records", "25", "-o", outPath},
		{"meshjukebox", "-segments", "7", "-o", outPath},
		{"meshjukebox", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshjukebox", "-neon-a-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad neon-a-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
