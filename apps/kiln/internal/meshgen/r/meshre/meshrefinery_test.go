package meshre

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

func TestMeshRefineryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPetro := filepath.Join(dir, "petrochem.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "refinery",
		"-preset", "petrochem",
		"-length", "30",
		"-width", "20",
		"-tower-height", "26",
		"-towers", "3",
		"-tanks", "3",
		"-pipe-count", "5",
		"-segments", "16",
		"-steel-color", "#8f99a3",
		"-tank-color", "#dce1e6",
		"-pipe-color", "#4a657d",
		"-accent-color", "#eab308",
		"-flame-color", "#ff6a14",
		"-seed", "7",
		"-json",
		"-o", outPetro,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh refinery petrochem exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrfnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPetro ||
		doc.Preset != "petrochem" || doc.Towers != 3 || doc.Tanks != 3 || doc.PipeCount != 5 ||
		doc.Segments != 16 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 || math.Abs(doc.BoundsMax[1]-26.0) > 0.25 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outPetro)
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

	// Plain text run for scifi preset.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "refinery",
		"-preset", "scifi",
		"-towers", "2",
		"-tanks", "2",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh refinery scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRefineryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "refinery"},
		{"gen", "mesh", "refinery", "extra.glb", "-o", outPath},
		{"gen", "mesh", "refinery", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "refinery", "-length", "0", "-o", outPath},
		{"gen", "mesh", "refinery", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "refinery", "-tower-height", "0", "-o", outPath},
		{"gen", "mesh", "refinery", "-towers", "0", "-o", outPath},
		{"gen", "mesh", "refinery", "-towers", "9", "-o", outPath},
		{"gen", "mesh", "refinery", "-tanks", "0", "-o", outPath},
		{"gen", "mesh", "refinery", "-tanks", "9", "-o", outPath},
		{"gen", "mesh", "refinery", "-pipe-count", "0", "-o", outPath},
		{"gen", "mesh", "refinery", "-pipe-count", "13", "-o", outPath},
		{"gen", "mesh", "refinery", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "refinery", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "refinery", "-steel-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad steel-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
