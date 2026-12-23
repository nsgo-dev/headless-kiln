package meshcol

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

func TestMeshColumnsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outColonnade := filepath.Join(dir, "colonnade.glb")

	// JSON run for classical colonnade preset.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "columns",
		"-preset", "colonnade",
		"-count", "5",
		"-spacing", "2.6",
		"-column-height", "4.5",
		"-column-radius", "0.36",
		"-flutes", "20",
		"-segments", "24",
		"-stone-color", "#e4ded2",
		"-trim-color", "#d0c8b9",
		"-accent-color", "#caa34a",
		"-floor-color", "#b8b0a2",
		"-seed", "7",
		"-json",
		"-o", outColonnade,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh columns colonnade exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outColonnade ||
		doc.Preset != "colonnade" || doc.Count != 5 || doc.Flutes != 20 || doc.Segments != 24 ||
		doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected min Y: %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outColonnade)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for sci-fi concourse pillar array.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "columns",
		"-preset", "scifi",
		"-count", "4",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh columns scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "count=4") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshColumnsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "columns"},
		{"gen", "mesh", "columns", "extra.glb", "-o", outPath},
		{"gen", "mesh", "columns", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "columns", "-count", "1", "-o", outPath},
		{"gen", "mesh", "columns", "-count", "17", "-o", outPath},
		{"gen", "mesh", "columns", "-spacing", "0", "-o", outPath},
		{"gen", "mesh", "columns", "-column-height", "-1", "-o", outPath},
		{"gen", "mesh", "columns", "-column-radius", "0", "-o", outPath},
		{"gen", "mesh", "columns", "-flutes", "4", "-o", outPath},
		{"gen", "mesh", "columns", "-damage", "1.5", "-o", outPath},
		{"gen", "mesh", "columns", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "columns", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "columns", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
