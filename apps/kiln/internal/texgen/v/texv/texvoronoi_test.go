package texv

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexVoronoiCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "voronoi_edge.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texvoronoi",
		"-feature", "distance-to-edge",
		"-metric", "minkowski",
		"-exponent", "1.5",
		"-width", "96",
		"-height", "64",
		"-scale", "6",
		"-randomness", "0.85",
		"-smoothness", "0.3",
		"-seed", "13",
		"-invert",
		"-color-a", "#101820",
		"-color-b", "#e8f0f8",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texvoronoi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tvorResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texvoronoi" || doc.Feature != "distance-to-edge" || doc.Metric != "minkowski" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || !doc.Invert {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode using -size shorthand.
	crackleOut := filepath.Join(dir, "crackle.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texvoronoi", "-feature", "crackle", "-size", "64", "-o", crackleOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texvoronoi text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), crackleOut) || !strings.Contains(stdout.String(), "feature=crackle") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotCrackle := clikittest.ReadNRGBA(t, crackleOut)
	if gotCrackle.Bounds().Dx() != 64 || gotCrackle.Bounds().Dy() != 64 {
		t.Fatalf("unexpected crackle size: %v", gotCrackle.Bounds())
	}
}

func TestTexVoronoiCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texvoronoi"},
		{"texvoronoi", "extra-arg", "-o", outPath},
		{"texvoronoi", "-feature", "unknown", "-o", outPath},
		{"texvoronoi", "-metric", "hamming", "-o", outPath},
		{"texvoronoi", "-size", "8", "-o", outPath},
		{"texvoronoi", "-width", "0", "-o", outPath},
		{"texvoronoi", "-height", "4096", "-o", outPath},
		{"texvoronoi", "-scale", "0", "-o", outPath},
		{"texvoronoi", "-scale", "256", "-o", outPath},
		{"texvoronoi", "-randomness", "-0.1", "-o", outPath},
		{"texvoronoi", "-randomness", "1.5", "-o", outPath},
		{"texvoronoi", "-smoothness", "-0.1", "-o", outPath},
		{"texvoronoi", "-smoothness", "1.2", "-o", outPath},
		{"texvoronoi", "-exponent", "0.1", "-o", outPath},
		{"texvoronoi", "-exponent", "32", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
