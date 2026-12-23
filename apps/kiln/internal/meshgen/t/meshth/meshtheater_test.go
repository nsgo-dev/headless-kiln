package meshth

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

func TestMeshTheaterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOpera := filepath.Join(dir, "opera.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "theater",
		"-preset", "opera",
		"-length", "24",
		"-width", "18",
		"-height", "16",
		"-tiers", "3",
		"-columns", "6",
		"-curtain-open", "0.6",
		"-segments", "20",
		"-stone-color", "#dfd5c3",
		"-roof-color", "#4d8c78",
		"-curtain-color", "#8e1b26",
		"-gold-color", "#d4a843",
		"-light-color", "#ffd98a",
		"-seed", "7",
		"-json",
		"-o", outOpera,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh theater opera exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mthtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOpera ||
		doc.Preset != "opera" || doc.Tiers != 3 || doc.Columns != 6 ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-16.0) > 0.25 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outOpera)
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

	// Plain text run for concert hall preset.
	outConcert := filepath.Join(dir, "concert.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "theater",
		"-preset", "concert",
		"-tiers", "4",
		"-o", outConcert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh theater concert exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outConcert) || !strings.Contains(stdout.String(), "preset=concert") || !strings.Contains(stdout.String(), "tiers=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTheaterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "theater"},
		{"gen", "mesh", "theater", "extra.glb", "-o", outPath},
		{"gen", "mesh", "theater", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "theater", "-length", "0", "-o", outPath},
		{"gen", "mesh", "theater", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "theater", "-height", "0", "-o", outPath},
		{"gen", "mesh", "theater", "-tiers", "0", "-o", outPath},
		{"gen", "mesh", "theater", "-tiers", "7", "-o", outPath},
		{"gen", "mesh", "theater", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "theater", "-columns", "17", "-o", outPath},
		{"gen", "mesh", "theater", "-curtain-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "theater", "-curtain-open", "1.5", "-o", outPath},
		{"gen", "mesh", "theater", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "theater", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "theater", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
