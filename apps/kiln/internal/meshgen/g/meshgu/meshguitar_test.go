package meshgu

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

func TestMeshGuitarCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outElectric := filepath.Join(dir, "electric.glb")

	// JSON run for Stratocaster-style electric guitar with custom colors and stand.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "guitar",
		"-preset", "electric",
		"-length", "1.04",
		"-body-width", "0.34",
		"-body-depth", "0.046",
		"-strings", "6",
		"-frets", "22",
		"-stand=true",
		"-segments", "24",
		"-body-color", "#c82820",
		"-guard-color", "#3b2016",
		"-neck-color", "#d8b47c",
		"-chrome-color", "#d8dde2",
		"-string-color", "#c0c8d0",
		"-seed", "7",
		"-json",
		"-o", outElectric,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh guitar electric exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outElectric ||
		doc.Preset != "electric" || doc.Strings != 6 || doc.Frets != 22 || !doc.Stand ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outElectric)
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

	// Plain text run for medieval lute without stand.
	outLute := filepath.Join(dir, "lute.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "guitar",
		"-preset", "lute",
		"-stand=false",
		"-o", outLute,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh guitar lute exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLute) || !strings.Contains(stdout.String(), "preset=lute") || !strings.Contains(stdout.String(), "stand=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGuitarCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "guitar"},
		{"gen", "mesh", "guitar", "extra.glb", "-o", outPath},
		{"gen", "mesh", "guitar", "-preset", "ukulele", "-o", outPath},
		{"gen", "mesh", "guitar", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "guitar", "-length", "0.1", "-o", outPath},
		{"gen", "mesh", "guitar", "-body-width", "0.05", "-o", outPath},
		{"gen", "mesh", "guitar", "-body-depth", "0.005", "-o", outPath},
		{"gen", "mesh", "guitar", "-strings", "3", "-o", outPath},
		{"gen", "mesh", "guitar", "-strings", "13", "-o", outPath},
		{"gen", "mesh", "guitar", "-frets", "5", "-o", outPath},
		{"gen", "mesh", "guitar", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "guitar", "-segments", "65", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "guitar", "-body-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
