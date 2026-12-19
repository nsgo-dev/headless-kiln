package texr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRoofCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tuscan_roof.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texroof",
		"-width", "128",
		"-height", "96",
		"-mode", "terracotta",
		"-preset", "japanese-kawara",
		"-cols", "6",
		"-rows", "8",
		"-moss", "0.25",
		"-wear", "0.35",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroof exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trofResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texroof" || doc.Mode != "terracotta" || doc.Preset != "japanese-kawara" ||
		doc.Width != 128 || doc.Height != 96 || doc.Cols != 6 || doc.Rows != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.15 {
		t.Fatalf("unexpected metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with standing-seam heightmap output.
	heightOut := filepath.Join(dir, "metal_roof_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texroof",
		"-width", "64",
		"-height", "64",
		"-mode", "standing-seam",
		"-preset", "charcoal-zinc",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroof heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "mode=standing-seam") {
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

func TestTexRoofCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texroof"},
		{"texroof", "extra-arg", "-o", outPath},
		{"texroof", "-mode", "unknown", "-o", outPath},
		{"texroof", "-preset", "unknown", "-o", outPath},
		{"texroof", "-width", "8", "-o", outPath},
		{"texroof", "-width", "8192", "-o", outPath},
		{"texroof", "-height", "8", "-o", outPath},
		{"texroof", "-height", "8192", "-o", outPath},
		{"texroof", "-cols", "1", "-o", outPath},
		{"texroof", "-cols", "128", "-o", outPath},
		{"texroof", "-rows", "1", "-o", outPath},
		{"texroof", "-rows", "128", "-o", outPath},
		{"texroof", "-moss", "-0.1", "-o", outPath},
		{"texroof", "-moss", "1.5", "-o", outPath},
		{"texroof", "-wear", "-0.1", "-o", outPath},
		{"texroof", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
