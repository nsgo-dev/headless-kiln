package texma

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMarbleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "nero.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "marble",
		"-width", "96",
		"-height", "64",
		"-pattern", "veined",
		"-preset", "nero-gold",
		"-scale", "5",
		"-turbulence", "4.0",
		"-sharpness", "3.0",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex marble exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Pattern != "veined" || doc.Preset != "nero-gold" ||
		doc.Width != 96 || doc.Height != 64 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive luminance and contrast, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with heightmap and terrazzo pattern.
	hmOut := filepath.Join(dir, "terrazzo_h.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "marble",
		"-width", "64",
		"-height", "64",
		"-pattern", "terrazzo",
		"-preset", "terrazzo-cream",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex marble heightmap exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "pattern=terrazzo") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexMarbleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "marble"},
		{"gen", "tex", "marble", "extra-arg", "-o", outPath},
		{"gen", "tex", "marble", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "marble", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "marble", "-width", "8", "-o", outPath},
		{"gen", "tex", "marble", "-width", "5000", "-o", outPath},
		{"gen", "tex", "marble", "-height", "4", "-o", outPath},
		{"gen", "tex", "marble", "-scale", "0.5", "-o", outPath},
		{"gen", "tex", "marble", "-scale", "64", "-o", outPath},
		{"gen", "tex", "marble", "-turbulence", "-1", "-o", outPath},
		{"gen", "tex", "marble", "-turbulence", "20", "-o", outPath},
		{"gen", "tex", "marble", "-sharpness", "0.1", "-o", outPath},
		{"gen", "tex", "marble", "-sharpness", "15", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "marble", "-base", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
