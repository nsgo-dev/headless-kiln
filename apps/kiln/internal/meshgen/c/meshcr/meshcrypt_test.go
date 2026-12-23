package meshcr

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

func TestMeshCryptCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCatacomb := filepath.Join(dir, "catacomb.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "crypt",
		"-preset", "catacomb",
		"-length", "10.0",
		"-width", "6.5",
		"-height", "4.8",
		"-niches", "4",
		"-sarcophagus=true",
		"-candles=true",
		"-segments", "18",
		"-stone-color", "#625e57",
		"-trim-color", "#9c9486",
		"-iron-color", "#2e3034",
		"-gold-color", "#c29b45",
		"-glow-color", "#ffaa3b",
		"-seed", "7",
		"-json",
		"-o", outCatacomb,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crypt catacomb exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCatacomb ||
		doc.Preset != "catacomb" || doc.Niches != 4 || !doc.Sarcophagus || !doc.Candles ||
		doc.Segments != 18 || doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-4.8) > 0.05 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCatacomb)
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

	// Plain text run for barrow preset without candles.
	outBarrow := filepath.Join(dir, "barrow.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "crypt",
		"-preset", "barrow",
		"-candles=false",
		"-o", outBarrow,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crypt barrow exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBarrow) || !strings.Contains(stdout.String(), "preset=barrow") || !strings.Contains(stdout.String(), "candles=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCryptCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crypt"},
		{"gen", "mesh", "crypt", "extra.glb", "-o", outPath},
		{"gen", "mesh", "crypt", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "crypt", "-length", "0.5", "-o", outPath},
		{"gen", "mesh", "crypt", "-width", "50", "-o", outPath},
		{"gen", "mesh", "crypt", "-height", "0", "-o", outPath},
		{"gen", "mesh", "crypt", "-niches", "-1", "-o", outPath},
		{"gen", "mesh", "crypt", "-niches", "9", "-o", outPath},
		{"gen", "mesh", "crypt", "-segments", "5", "-o", outPath},
		{"gen", "mesh", "crypt", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "crypt", "-stone-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad stone-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
