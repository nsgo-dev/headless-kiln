package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGrassCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "meadow.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "grass",
		"-width", "128",
		"-height", "96",
		"-mode", "autumn",
		"-preset", "autumn-gold",
		"-density", "0.80",
		"-scale", "6",
		"-flowers", "0.25",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex grass exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "autumn" || doc.Preset != "autumn-gold" ||
		doc.Width != 128 || doc.Height != 96 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.18 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale heightmap output.
	hmOut := filepath.Join(dir, "moss_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "grass",
		"-width", "64",
		"-height", "64",
		"-mode", "moss",
		"-preset", "forest-deep",
		"-scale", "4",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex grass text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=moss") ||
		!strings.Contains(stdout.String(), "preset=forest-deep") || !strings.Contains(stdout.String(), "heightmap=true") {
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

func TestTexGrassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "grass"},
		{"gen", "tex", "grass", "extra-arg", "-o", outPath},
		{"gen", "tex", "grass", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "grass", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "grass", "-width", "8", "-o", outPath},
		{"gen", "tex", "grass", "-width", "5000", "-o", outPath},
		{"gen", "tex", "grass", "-height", "4", "-o", outPath},
		{"gen", "tex", "grass", "-density", "0.05", "-o", outPath},
		{"gen", "tex", "grass", "-density", "1.5", "-o", outPath},
		{"gen", "tex", "grass", "-scale", "1", "-o", outPath},
		{"gen", "tex", "grass", "-scale", "64", "-o", outPath},
		{"gen", "tex", "grass", "-flowers", "-0.1", "-o", outPath},
		{"gen", "tex", "grass", "-flowers", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "grass", "-mode", "bad", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
