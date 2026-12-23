package texme

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMetalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "metal_diamond.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "metal",
		"-width", "96",
		"-height", "64",
		"-pattern", "diamond-plate",
		"-preset", "copper",
		"-scale", "6",
		"-wear", "0.35",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex metal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmtlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "diamond-plate" || doc.Preset != "copper" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive luminance and contrast metrics, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with riveted heightmap.
	heightOut := filepath.Join(dir, "metal_riveted_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "metal",
		"-width", "64",
		"-height", "64",
		"-pattern", "riveted",
		"-preset", "gunmetal",
		"-scale", "4",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex metal heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "pattern=riveted") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	gotH := clikittest.ReadNRGBA(t, heightOut)
	if gotH.Bounds().Dx() != 64 || gotH.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotH.Bounds())
	}
	for i := 0; i < len(gotH.Pix); i += 4 {
		if gotH.Pix[i] != gotH.Pix[i+1] || gotH.Pix[i+1] != gotH.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotH.Pix[i], gotH.Pix[i+1], gotH.Pix[i+2])
		}
	}
}

func TestTexMetalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "metal"},
		{"gen", "tex", "metal", "extra-arg", "-o", outPath},
		{"gen", "tex", "metal", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "metal", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "metal", "-width", "8", "-o", outPath},
		{"gen", "tex", "metal", "-width", "8192", "-o", outPath},
		{"gen", "tex", "metal", "-height", "8", "-o", outPath},
		{"gen", "tex", "metal", "-height", "8192", "-o", outPath},
		{"gen", "tex", "metal", "-scale", "1", "-o", outPath},
		{"gen", "tex", "metal", "-scale", "128", "-o", outPath},
		{"gen", "tex", "metal", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "metal", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
