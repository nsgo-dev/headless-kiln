package meshte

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

func TestMeshTelevisionCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVintage := filepath.Join(dir, "vintage.glb")

	// JSON run for 1950s walnut console CRT TV.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "television",
		"-preset", "vintage",
		"-width", "0.84",
		"-height", "0.96",
		"-depth", "0.50",
		"-screen-on=true",
		"-antenna=true",
		"-legs=true",
		"-segments", "20",
		"-cabinet-color", "#6b3e26",
		"-bezel-color", "#d8ccb4",
		"-chrome-color", "#d4be74",
		"-screen-color", "#1a2422",
		"-glow-color", "#8cd8ff",
		"-seed", "7",
		"-json",
		"-o", outVintage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh television vintage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtlvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVintage ||
		doc.Preset != "vintage" || !doc.ScreenOn || !doc.Antenna || !doc.Legs ||
		doc.Segments != 20 || !doc.HasEmissive || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outVintage)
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

	// Plain text run for OLED smart TV with screen off and no antenna.
	outOLED := filepath.Join(dir, "oled.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "television",
		"-preset", "oled",
		"-screen-on=false",
		"-antenna=false",
		"-o", outOLED,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh television oled exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOLED) || !strings.Contains(stdout.String(), "preset=oled") || !strings.Contains(stdout.String(), "screenOn=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTelevisionCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "television"},
		{"gen", "mesh", "television", "extra.glb", "-o", outPath},
		{"gen", "mesh", "television", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "television", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "television", "-width", "0.01", "-o", outPath},
		{"gen", "mesh", "television", "-height", "25", "-o", outPath},
		{"gen", "mesh", "television", "-depth", "0.01", "-o", outPath},
		{"gen", "mesh", "television", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "television", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "television", "-cabinet-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad cabinet-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
