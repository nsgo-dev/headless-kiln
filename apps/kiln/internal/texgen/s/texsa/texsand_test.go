package texsa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSandCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "dunes.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texsand",
		"-width", "128",
		"-height", "96",
		"-mode", "cracked-mud",
		"-preset", "dry-clay",
		"-scale", "6",
		"-grain", "0.35",
		"-warp", "0.8",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsand exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texsand" || doc.Mode != "cracked-mud" || doc.Preset != "dry-clay" ||
		doc.Width != 128 || doc.Height != 96 || doc.Scale != 6 || doc.HeightMap {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.98 {
		t.Fatalf("expected valid meanLuminance, got %+v", doc)
	}
	if doc.SeamlessEdgeDiff > 0.16 {
		t.Fatalf("expected low seamlessEdgeDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with grayscale heightmap output.
	heightOut := filepath.Join(dir, "gravel_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texsand",
		"-width", "64",
		"-height", "64",
		"-mode", "gravel",
		"-preset", "river-pebble",
		"-scale", "6",
		"-heightmap",
		"-o", heightOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texsand text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOut) ||
		!strings.Contains(stdout.String(), "mode=gravel") ||
		!strings.Contains(stdout.String(), "preset=river-pebble") ||
		!strings.Contains(stdout.String(), "heightmap=true") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOut)
	if gotHeight.Bounds().Dx() != 64 || gotHeight.Bounds().Dy() != 64 {
		t.Fatalf("unexpected heightmap size: %v", gotHeight.Bounds())
	}
	for i := 0; i < len(gotHeight.Pix); i += 4 {
		if gotHeight.Pix[i] != gotHeight.Pix[i+1] || gotHeight.Pix[i+1] != gotHeight.Pix[i+2] {
			t.Fatalf("expected grayscale heightmap pixel, got (%d,%d,%d)", gotHeight.Pix[i], gotHeight.Pix[i+1], gotHeight.Pix[i+2])
		}
	}
}

func TestTexSandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texsand"},
		{"texsand", "extra-arg", "-o", outPath},
		{"texsand", "-mode", "unknown", "-o", outPath},
		{"texsand", "-preset", "unknown", "-o", outPath},
		{"texsand", "-width", "8", "-o", outPath},
		{"texsand", "-width", "5000", "-o", outPath},
		{"texsand", "-height", "4", "-o", outPath},
		{"texsand", "-scale", "1", "-o", outPath},
		{"texsand", "-scale", "128", "-o", outPath},
		{"texsand", "-grain", "-0.1", "-o", outPath},
		{"texsand", "-grain", "1.5", "-o", outPath},
		{"texsand", "-warp", "-0.1", "-o", outPath},
		{"texsand", "-warp", "5.0", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits one valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texsand", "-mode", "bogus", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid mode with -json exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texsand" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
