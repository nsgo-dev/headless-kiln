package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFurCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "tiger.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "fur",
		"-width", "128",
		"-height", "96",
		"-mode", "tiger",
		"-preset", "bengal-orange",
		"-scale", "6",
		"-density", "0.80",
		"-wave", "0.45",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fur exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfurResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "tiger" || doc.Preset != "bengal-orange" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.96 {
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
	hmOut := filepath.Join(dir, "wool_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "fur",
		"-width", "64",
		"-height", "64",
		"-mode", "wool",
		"-preset", "cream-wool",
		"-scale", "4",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex fur text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=wool") ||
		!strings.Contains(stdout.String(), "preset=cream-wool") || !strings.Contains(stdout.String(), "heightmap=true") {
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

func TestTexFurCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "fur"},
		{"gen", "tex", "fur", "extra-arg", "-o", outPath},
		{"gen", "tex", "fur", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "fur", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "fur", "-width", "16", "-o", outPath},
		{"gen", "tex", "fur", "-width", "5000", "-o", outPath},
		{"gen", "tex", "fur", "-height", "16", "-o", outPath},
		{"gen", "tex", "fur", "-scale", "1", "-o", outPath},
		{"gen", "tex", "fur", "-scale", "64", "-o", outPath},
		{"gen", "tex", "fur", "-density", "0.05", "-o", outPath},
		{"gen", "tex", "fur", "-density", "1.5", "-o", outPath},
		{"gen", "tex", "fur", "-wave", "-0.1", "-o", outPath},
		{"gen", "tex", "fur", "-wave", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "fur", "-mode", "bad", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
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
