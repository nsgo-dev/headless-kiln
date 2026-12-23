package texce

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCeramicPresetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "subway.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "ceramic",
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
		t.Fatalf("gen tex ceramic -preset exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrmPresetResult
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
		"gen", "tex", "ceramic",
		"-width", "64",
		"-height", "64",
		"-pattern", "moroccan",
		"-preset", "emerald-zellige",
		"-color1", "#2b8a6e",
		"-grout-color", "#d8ccb8",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex ceramic -preset heightmap exit %d, stderr=%s", code, stderr.String())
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

func TestTexCeramicPresetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "ceramic", "-preset", "white-subway"},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "extra-arg", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-width", "8", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-width", "8192", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-height", "8", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-height", "8192", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-cols", "1", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-cols", "65", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-rows", "1", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-rows", "65", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-grout", "0.001", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-grout", "0.5", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-bevel", "-0.1", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-bevel", "0.5", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-variation", "1.5", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-style", "mosaic", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-color2", "#ffffff", "-o", outPath},
		{"gen", "tex", "ceramic", "-preset", "white-subway", "-out-mask", filepath.Join(dir, "mask.png"), "-o", outPath},
		{"gen", "tex", "ceramic", "-pattern", "hex", "-o", outPath},
		{"gen", "tex", "ceramic", "-bevel", "0.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Bad hex override fails cleanly.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "ceramic", "-preset", "white-subway", "-color1", "invalid", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color1: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
