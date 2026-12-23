package texn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexNoiseCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Default FBM + -json.
	fbmOut := filepath.Join(dir, "fbm.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "noise", "-width", "64", "-height", "64", "-scale", "4", "-octaves", "4", "-lacunarity", "2", "-gain", "0.5", "-contrast", "1.1", "-seed", "7", "-json", "-o", fbmOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex noise fbm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tnoiResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "fbm" || doc.Width != 64 || doc.Height != 64 || doc.Scale != 4 || doc.Octaves != 4 || doc.Seed != 7 || doc.Output != fbmOut {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if doc.HorizSeamMAE > 0.08 || doc.VertSeamMAE > 0.08 {
		t.Fatalf("expected low seam MAE, got horiz=%.4f vert=%.4f", doc.HorizSeamMAE, doc.VertSeamMAE)
	}

	got := clikittest.ReadNRGBA(t, fbmOut)
	if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected png bounds: %v", got.Bounds())
	}

	// Tinted + inverted + voronoi-edge human output.
	edgeOut := filepath.Join(dir, "edge.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "noise", "-type", "voronoi-edge", "-width", "32", "-height", "48", "-scale", "3", "-invert", "-color-a", "#112233", "-color-b", "#ddeeff", "-o", edgeOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex noise voronoi-edge exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), edgeOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotEdge := clikittest.ReadNRGBA(t, edgeOut)
	if gotEdge.Bounds().Dx() != 32 || gotEdge.Bounds().Dy() != 48 {
		t.Fatalf("unexpected edge png bounds: %v", gotEdge.Bounds())
	}

	// Voronoi-color + marble + wood-rings smoke check.
	for _, typ := range []string{"perlin", "ridged", "voronoi-f1", "voronoi-color", "marble", "wood-rings"} {
		outPath := filepath.Join(dir, typ+".png")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "tex", "noise", "-type", typ, "-width", "32", "-height", "32", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex noise %s exit %d, stderr=%s", typ, code, stderr.String())
		}
	}
}

func TestTexNoiseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "noise"},
		{"gen", "tex", "noise", "extra-arg", "-o", outPath},
		{"gen", "tex", "noise", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "noise", "-width", "8", "-o", outPath},
		{"gen", "tex", "noise", "-height", "4096", "-o", outPath},
		{"gen", "tex", "noise", "-scale", "0", "-o", outPath},
		{"gen", "tex", "noise", "-scale", "100", "-o", outPath},
		{"gen", "tex", "noise", "-octaves", "0", "-o", outPath},
		{"gen", "tex", "noise", "-octaves", "9", "-o", outPath},
		{"gen", "tex", "noise", "-lacunarity", "1", "-o", outPath},
		{"gen", "tex", "noise", "-lacunarity", "5", "-o", outPath},
		{"gen", "tex", "noise", "-gain", "0.01", "-o", outPath},
		{"gen", "tex", "noise", "-gain", "0.99", "-o", outPath},
		{"gen", "tex", "noise", "-contrast", "0.05", "-o", outPath},
		{"gen", "tex", "noise", "-contrast", "5.0", "-o", outPath},
		{"gen", "tex", "noise", "-color-a", "nothex", "-o", outPath},
		{"gen", "tex", "noise", "-color-b", "#zzzzzz", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
