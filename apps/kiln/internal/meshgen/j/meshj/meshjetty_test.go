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

func TestMeshJettyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBreakwater := filepath.Join(dir, "breakwater.glb")

	// JSON run for rocky coastal breakwater jetty.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "jetty",
		"-preset", "breakwater",
		"-length", "20",
		"-width", "4.0",
		"-height", "2.4",
		"-armor-count", "28",
		"-lanterns", "4",
		"-segments", "12",
		"-stone-color", "#727570",
		"-concrete-color", "#a29f97",
		"-metal-color", "#454c52",
		"-light-color", "#ffbe55",
		"-seed", "7",
		"-json",
		"-o", outBreakwater,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh jetty breakwater exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjtyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBreakwater ||
		doc.Preset != "breakwater" || doc.ArmorCount != 28 || doc.Lanterns != 4 ||
		doc.Submeshes < 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || doc.BoundsMax[1] < 2.4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outBreakwater)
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

	// Plain text run for tropical overwater resort jetty.
	outTropical := filepath.Join(dir, "tropical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "jetty",
		"-preset", "tropical",
		"-length", "16",
		"-width", "3.2",
		"-height", "1.8",
		"-lanterns", "6",
		"-o", outTropical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh jetty tropical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTropical) || !strings.Contains(stdout.String(), "preset=tropical") || !strings.Contains(stdout.String(), "lanterns=6") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJettyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "jetty"},
		{"gen", "mesh", "jetty", "extra.glb", "-o", outPath},
		{"gen", "mesh", "jetty", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "jetty", "-length", "2", "-o", outPath},
		{"gen", "mesh", "jetty", "-width", "0.5", "-o", outPath},
		{"gen", "mesh", "jetty", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "jetty", "-armor-count", "-1", "-o", outPath},
		{"gen", "mesh", "jetty", "-lanterns", "45", "-o", outPath},
		{"gen", "mesh", "jetty", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "jetty", "-segments", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "jetty", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
