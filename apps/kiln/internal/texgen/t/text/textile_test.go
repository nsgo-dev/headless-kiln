package text

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTileCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "subway.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "tile",
		"-width", "96",
		"-height", "64",
		"-pattern", "subway",
		"-preset", "terracotta",
		"-cols", "4",
		"-rows", "8",
		"-grout", "0.07",
		"-bevel", "0.10",
		"-variation", "0.18",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex tile exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ttilResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "subway" || doc.Preset != "terracotta" ||
		doc.Width != 96 || doc.Height != 64 || doc.Cols != 4 || doc.Rows != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.GroutFraction <= 0 || doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.04 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with Moroccan zellige heightmap and hex color overrides.
	heightOut := filepath.Join(dir, "moroccan_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "tile",
		"-width", "64",
		"-height", "64",
		"-pattern", "moroccan",
		"-preset", "emerald-zellige",
		"-tile-color", "#2b8a6e",
		"-grout-color", "#d8ccb8",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex tile heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "pattern=moroccan") {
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

func TestTexTileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "tile"},
		{"gen", "tex", "tile", "extra-arg", "-o", outPath},
		{"gen", "tex", "tile", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "tile", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "tile", "-width", "8", "-o", outPath},
		{"gen", "tex", "tile", "-width", "8192", "-o", outPath},
		{"gen", "tex", "tile", "-height", "8", "-o", outPath},
		{"gen", "tex", "tile", "-height", "8192", "-o", outPath},
		{"gen", "tex", "tile", "-cols", "1", "-o", outPath},
		{"gen", "tex", "tile", "-cols", "65", "-o", outPath},
		{"gen", "tex", "tile", "-rows", "1", "-o", outPath},
		{"gen", "tex", "tile", "-rows", "65", "-o", outPath},
		{"gen", "tex", "tile", "-grout", "0.001", "-o", outPath},
		{"gen", "tex", "tile", "-grout", "0.5", "-o", outPath},
		{"gen", "tex", "tile", "-bevel", "-0.1", "-o", outPath},
		{"gen", "tex", "tile", "-bevel", "0.5", "-o", outPath},
		{"gen", "tex", "tile", "-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "tile", "-variation", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Bad hex override fails cleanly.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "tile", "-tile-color", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad tile-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
