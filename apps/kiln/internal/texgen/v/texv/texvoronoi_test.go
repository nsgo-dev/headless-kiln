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
		"gen", "tex", "voronoi",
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
		t.Fatalf("gen tex voronoi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tvorResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Feature != "distance-to-edge" || doc.Metric != "minkowski" ||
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
	if code := Run([]string{"gen", "tex", "voronoi", "-feature", "crackle", "-size", "64", "-o", crackleOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex voronoi text mode exit %d, stderr=%s", code, stderr.String())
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
		{"gen", "tex", "voronoi"},
		{"gen", "tex", "voronoi", "extra-arg", "-o", outPath},
		{"gen", "tex", "voronoi", "-feature", "unknown", "-o", outPath},
		{"gen", "tex", "voronoi", "-metric", "hamming", "-o", outPath},
		{"gen", "tex", "voronoi", "-size", "8", "-o", outPath},
		{"gen", "tex", "voronoi", "-width", "0", "-o", outPath},
		{"gen", "tex", "voronoi", "-height", "4097", "-o", outPath},
		{"gen", "tex", "voronoi", "-scale", "0", "-o", outPath},
		{"gen", "tex", "voronoi", "-scale", "256", "-o", outPath},
		{"gen", "tex", "voronoi", "-randomness", "-0.1", "-o", outPath},
		{"gen", "tex", "voronoi", "-randomness", "1.5", "-o", outPath},
		{"gen", "tex", "voronoi", "-smoothness", "-0.1", "-o", outPath},
		{"gen", "tex", "voronoi", "-smoothness", "1.2", "-o", outPath},
		{"gen", "tex", "voronoi", "-exponent", "0.1", "-o", outPath},
		{"gen", "tex", "voronoi", "-exponent", "32", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexVoronoiCLIOctavesAndNormalize(t *testing.T) {
	dir := t.TempDir()
	run := func(name string, args ...string) (tvorResult, []byte) {
		t.Helper()
		out := filepath.Join(dir, name)
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "voronoi", "-size", "32", "-scale", "4", "-o", out, "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex voronoi %v: exit %d, stderr=%s", args, code, stderr.String())
		}
		var doc tvorResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc, clikittest.ReadNRGBA(t, out).Pix
	}

	base, basePix := run("f1.png")
	if base.Octaves != 0 || base.Normalize {
		t.Fatalf("default doc reports fBm or normalize: %+v", base)
	}
	if doc, pix := run("one.png", "-octaves", "1"); doc.Octaves != 0 || !bytes.Equal(pix, basePix) {
		t.Fatal("-octaves 1 differs from the default")
	}
	fbm, fbmPix := run("fbm.png", "-octaves", "4")
	if fbm.Octaves != 4 || bytes.Equal(fbmPix, basePix) {
		t.Fatalf("-octaves 4 did not add detail: %+v", fbm)
	}

	// -normalize stretches the crackle (F2 - F1) feature to the full range.
	norm, normPix := run("norm.png", "-feature", "crackle", "-normalize")
	if !norm.Normalize {
		t.Fatalf("unexpected -normalize doc: %+v", norm)
	}
	lo, hi := uint8(255), uint8(0)
	for i := 0; i < len(normPix); i += 4 {
		lo, hi = min(lo, normPix[i]), max(hi, normPix[i])
	}
	if lo != 0 || hi != 255 {
		t.Fatalf("-normalize spans %d..%d, want 0..255", lo, hi)
	}

	for _, args := range [][]string{{"-octaves", "0"}, {"-octaves", "7"}, {"-size", "4097"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "voronoi", "-o", filepath.Join(dir, "x.png")}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("gen tex voronoi %v: exit %d, want ExitUsage", args, code)
		}
	}
}
