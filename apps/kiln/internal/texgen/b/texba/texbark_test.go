package texba

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBarkCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bark_oak_moss.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "bark",
		"-width", "96",
		"-height", "64",
		"-species", "oak",
		"-scale", "6",
		"-depth", "0.8",
		"-moss", "0.45",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bark exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbarkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Species != "oak" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 6 || doc.Moss != 0.45 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff < 0 || doc.SeamlessEdgeDiff > 0.10 {
		t.Fatalf("unexpected luminance/seamless metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with birch heightmap.
	heightOut := filepath.Join(dir, "bark_birch_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "bark",
		"-width", "64",
		"-height", "64",
		"-species", "birch",
		"-scale", "4",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bark heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "species=birch") {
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

func TestTexBarkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "bark"},
		{"gen", "tex", "bark", "extra-arg", "-o", outPath},
		{"gen", "tex", "bark", "-species", "unknown", "-o", outPath},
		{"gen", "tex", "bark", "-width", "8", "-o", outPath},
		{"gen", "tex", "bark", "-width", "8192", "-o", outPath},
		{"gen", "tex", "bark", "-height", "8", "-o", outPath},
		{"gen", "tex", "bark", "-height", "8192", "-o", outPath},
		{"gen", "tex", "bark", "-scale", "1", "-o", outPath},
		{"gen", "tex", "bark", "-scale", "64", "-o", outPath},
		{"gen", "tex", "bark", "-depth", "0", "-o", outPath},
		{"gen", "tex", "bark", "-depth", "0.05", "-o", outPath},
		{"gen", "tex", "bark", "-depth", "1.5", "-o", outPath},
		{"gen", "tex", "bark", "-moss", "-0.1", "-o", outPath},
		{"gen", "tex", "bark", "-moss", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
