package meshcan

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

func TestMeshCanalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVenetian := filepath.Join(dir, "venetian.glb")

	// JSON run for Venetian stone embankment canal.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "canal",
		"-preset", "venetian",
		"-length", "14",
		"-channel-width", "5.0",
		"-wall-height", "2.4",
		"-quay-width", "2.6",
		"-water-level", "0.55",
		"-bridge=true",
		"-bollards=true",
		"-segments", "18",
		"-wall-color", "#c8bea8",
		"-quay-color", "#968e80",
		"-water-color", "#1c6b6a",
		"-trim-color", "#2b3036",
		"-seed", "7",
		"-json",
		"-o", outVenetian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh canal venetian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcnlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVenetian ||
		doc.Preset != "venetian" || doc.Segments != 18 || !doc.Bridge || !doc.Bollards ||
		doc.Submeshes < 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected Y ground bound: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVenetian)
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

	// Plain text run for shipping lock without gantry bridge.
	outLock := filepath.Join(dir, "lock.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "canal",
		"-preset", "lock",
		"-bridge=false",
		"-o", outLock,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh canal lock exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLock) || !strings.Contains(stdout.String(), "preset=lock") || !strings.Contains(stdout.String(), "bridge=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCanalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "canal"},
		{"gen", "mesh", "canal", "extra.glb", "-o", outPath},
		{"gen", "mesh", "canal", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "canal", "-length", "0", "-o", outPath},
		{"gen", "mesh", "canal", "-channel-width", "-1", "-o", outPath},
		{"gen", "mesh", "canal", "-wall-height", "0", "-o", outPath},
		{"gen", "mesh", "canal", "-quay-width", "-2", "-o", outPath},
		{"gen", "mesh", "canal", "-water-level", "0.01", "-o", outPath},
		{"gen", "mesh", "canal", "-water-level", "1.0", "-o", outPath},
		{"gen", "mesh", "canal", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "canal", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "canal", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
