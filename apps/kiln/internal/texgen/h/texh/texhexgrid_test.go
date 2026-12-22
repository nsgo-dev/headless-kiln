package texh

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexHexGridCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "hex_shield.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "hexgrid",
		"-out", outPath,
		"-width", "128",
		"-height", "96",
		"-style", "shield",
		"-cols", "6",
		"-rows", "4",
		"-line-width", "0.14",
		"-bevel", "0.18",
		"-variation", "0.3",
		"-line-color", "#00FFCC",
		"-cell-color", "#040A12",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhexgrid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc thxgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Width != 128 || doc.Height != 96 || doc.Style != "shield" ||
		doc.Cols != 6 || doc.Rows != 4 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanLuma <= 0 || doc.SeamError >= 0.05 {
		t.Fatalf("unexpected metrics: meanLuma=%v seamError=%v", doc.MeanLuma, doc.SeamError)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output bounds: %v", got.Bounds())
	}

	// Plain text mode with grayscale height style.
	heightOut := filepath.Join(dir, "hex_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "hexgrid",
		"-out", heightOut,
		"-width", "64",
		"-height", "64",
		"-style", "height",
		"-cols", "4",
		"-rows", "4",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhexgrid height exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "style=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	gotH := clikittest.ReadNRGBA(t, heightOut)
	if gotH.Bounds().Dx() != 64 || gotH.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap bounds: %v", gotH.Bounds())
	}
	for i := 0; i < len(gotH.Pix); i += 4 {
		if gotH.Pix[i] != gotH.Pix[i+1] || gotH.Pix[i+1] != gotH.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotH.Pix[i], gotH.Pix[i+1], gotH.Pix[i+2])
		}
	}
}

func TestTexHexGridCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "hexgrid"},
		{"gen", "tex", "hexgrid", "extra-arg", "-out", outPath},
		{"gen", "tex", "hexgrid", "-out", outPath, "-style", "unknown"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-width", "16"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-width", "8192"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-height", "16"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-height", "8192"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-cols", "1"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-cols", "100"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-rows", "1"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-rows", "100"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-line-width", "0"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-line-width", "0.5"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-bevel", "-0.1"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-bevel", "0.6"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-variation", "-0.1"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-variation", "1.5"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-line-color", "nothex"},
		{"gen", "tex", "hexgrid", "-out", outPath, "-cell-color", "#123"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
