package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWoodCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "wood_planks.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "wood",
		"-width", "96",
		"-height", "64",
		"-pattern", "planks",
		"-finish", "walnut",
		"-planks-x", "3",
		"-planks-y", "5",
		"-rings", "14",
		"-distortion", "3.0",
		"-seam", "0.04",
		"-seed", "19",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wood exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twodResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "planks" || doc.Preset != "walnut" ||
		doc.Width != 96 || doc.Height != 64 || doc.HeightMap {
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

	// Text mode with herringbone heightmap.
	heightOut := filepath.Join(dir, "wood_herringbone_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "wood",
		"-width", "64",
		"-height", "64",
		"-pattern", "herringbone",
		"-finish", "oak",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex wood heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) || !strings.Contains(stdout.String(), "pattern=herringbone") {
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

func TestTexWoodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "wood"},
		{"gen", "tex", "wood", "extra-arg", "-o", outPath},
		{"gen", "tex", "wood", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "wood", "-finish", "unknown", "-o", outPath},
		{"gen", "tex", "wood", "-width", "8", "-o", outPath},
		{"gen", "tex", "wood", "-width", "8192", "-o", outPath},
		{"gen", "tex", "wood", "-height", "8", "-o", outPath},
		{"gen", "tex", "wood", "-height", "8192", "-o", outPath},
		{"gen", "tex", "wood", "-planks-x", "0", "-o", outPath},
		{"gen", "tex", "wood", "-planks-x", "64", "-o", outPath},
		{"gen", "tex", "wood", "-planks-y", "0", "-o", outPath},
		{"gen", "tex", "wood", "-planks-y", "128", "-o", outPath},
		{"gen", "tex", "wood", "-rings", "0.5", "-o", outPath},
		{"gen", "tex", "wood", "-rings", "150", "-o", outPath},
		{"gen", "tex", "wood", "-distortion", "-0.1", "-o", outPath},
		{"gen", "tex", "wood", "-distortion", "25", "-o", outPath},
		{"gen", "tex", "wood", "-seam", "-0.1", "-o", outPath},
		{"gen", "tex", "wood", "-seam", "0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
