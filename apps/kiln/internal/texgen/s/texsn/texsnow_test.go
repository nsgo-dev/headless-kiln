package texsn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSnowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "drifts.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "snow",
		"-width", "128",
		"-height", "96",
		"-mode", "drifts",
		"-preset", "sunset-pink",
		"-scale", "6",
		"-sparkle", "0.6",
		"-depth", "0.7",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex snow exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsnwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "drifts" || doc.Preset != "sunset-pink" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.SparklePixels <= 0 {
		t.Fatalf("expected positive sparklePixels, got %+v", doc)
	}
	if doc.MeanLuminance <= 0.2 || doc.MeanLuminance >= 0.99 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale heightmap output and sparkle=0.
	hmOut := filepath.Join(dir, "packed_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "snow",
		"-width", "64",
		"-height", "64",
		"-mode", "packed",
		"-preset", "arctic-teal",
		"-scale", "4",
		"-sparkle", "0",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex snow text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=packed") || !strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHM := clikittest.ReadNRGBA(t, hmOut)
	if gotHM.Bounds().Dx() != 64 || gotHM.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHM.Bounds())
	}
	for i := 0; i < len(gotHM.Pix); i += 4 {
		if gotHM.Pix[i] != gotHM.Pix[i+1] || gotHM.Pix[i+1] != gotHM.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHM.Pix[i], gotHM.Pix[i+1], gotHM.Pix[i+2])
		}
	}
}

func TestTexSnowCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "snow"},
		{"gen", "tex", "snow", "extra-arg", "-o", outPath},
		{"gen", "tex", "snow", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "snow", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "snow", "-width", "8", "-o", outPath},
		{"gen", "tex", "snow", "-width", "5000", "-o", outPath},
		{"gen", "tex", "snow", "-height", "4", "-o", outPath},
		{"gen", "tex", "snow", "-scale", "1", "-o", outPath},
		{"gen", "tex", "snow", "-scale", "64", "-o", outPath},
		{"gen", "tex", "snow", "-sparkle", "-0.1", "-o", outPath},
		{"gen", "tex", "snow", "-sparkle", "1.5", "-o", outPath},
		{"gen", "tex", "snow", "-depth", "0.01", "-o", outPath},
		{"gen", "tex", "snow", "-depth", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -o with -json returns ExitUsage and valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "snow", "-mode", "slush", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing -o exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
