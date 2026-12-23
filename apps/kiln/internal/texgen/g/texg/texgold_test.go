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

func TestTexGoldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "filigree.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "gold",
		"-width", "128",
		"-height", "96",
		"-mode", "filigree",
		"-preset", "eldorado-jade",
		"-scale", "6",
		"-tarnish", "0.35",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gold exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Mode != "filigree" || doc.Preset != "eldorado-jade" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.96 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale heightmap output.
	hmOut := filepath.Join(dir, "damascus_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "gold",
		"-width", "64",
		"-height", "64",
		"-mode", "damascus",
		"-preset", "damascus-steel",
		"-scale", "4",
		"-tarnish", "0",
		"-heightmap",
		"-o", hmOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gold text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), hmOut) || !strings.Contains(stdout.String(), "mode=damascus") || !strings.Contains(stdout.String(), "heightmap=true") {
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

func TestTexGoldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "gold"},
		{"gen", "tex", "gold", "extra-arg", "-o", outPath},
		{"gen", "tex", "gold", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "gold", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "gold", "-width", "16", "-o", outPath},
		{"gen", "tex", "gold", "-width", "5000", "-o", outPath},
		{"gen", "tex", "gold", "-height", "16", "-o", outPath},
		{"gen", "tex", "gold", "-scale", "1", "-o", outPath},
		{"gen", "tex", "gold", "-scale", "64", "-o", outPath},
		{"gen", "tex", "gold", "-tarnish", "-0.1", "-o", outPath},
		{"gen", "tex", "gold", "-tarnish", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -o with -json returns ExitUsage and valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "gold", "-mode", "coins", "-json"}, nil, &stdout, &stderr); code != ExitUsage {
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
