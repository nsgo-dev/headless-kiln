package texpa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPaperCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "parchment.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texpaper",
		"-width", "96",
		"-height", "64",
		"-mode", "parchment",
		"-preset", "antique",
		"-scale", "8",
		"-aging", "0.45",
		"-fibers", "0.4",
		"-seed", "17",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpaper exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpprResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texpaper" || doc.Mode != "parchment" || doc.Preset != "antique" ||
		doc.Width != 96 || doc.Height != 64 || doc.Scale != 8 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("unexpected luminance or seam diff: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with -heightmap and crumpled paper folds.
	hmOut := filepath.Join(dir, "crumpled_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpaper",
		"-width", "64",
		"-height", "64",
		"-mode", "crumpled",
		"-preset", "ivory-vellum",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpaper heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=crumpled") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexPaperCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texpaper"},
		{"texpaper", "extra-arg", "-o", outPath},
		{"texpaper", "-mode", "unknown", "-o", outPath},
		{"texpaper", "-preset", "unknown", "-o", outPath},
		{"texpaper", "-width", "16", "-o", outPath},
		{"texpaper", "-height", "8192", "-o", outPath},
		{"texpaper", "-scale", "1", "-o", outPath},
		{"texpaper", "-scale", "64", "-o", outPath},
		{"texpaper", "-aging", "-0.1", "-o", outPath},
		{"texpaper", "-aging", "1.5", "-o", outPath},
		{"texpaper", "-fibers", "-0.1", "-o", outPath},
		{"texpaper", "-fibers", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
