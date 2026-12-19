package texn

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexNeonCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "synthwave.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texneon",
		"-width", "128",
		"-height", "96",
		"-mode", "synthwave",
		"-palette", "outrun",
		"-tube-width", "3.5",
		"-glow", "16",
		"-primary", "#FF5500",
		"-secondary", "#AA00FF",
		"-scanlines", "0.35",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texneon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tnonResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texneon" || doc.Mode != "synthwave" || doc.Palette != "outrun" ||
		doc.Width != 128 || doc.Height != 96 || doc.Seed != 7 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.TubeCoverage <= 0 || doc.MeanLuminance <= 0 || doc.PeakLuminance <= 0.9 {
		t.Fatalf("unexpected luminance/coverage metrics: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 96 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with transparent arrow sign.
	arrowOut := filepath.Join(dir, "arrow.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texneon",
		"-width", "96",
		"-height", "96",
		"-mode", "arrow",
		"-palette", "cyber-pink",
		"-transparent",
		"-o", arrowOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texneon text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), arrowOut) || !strings.Contains(stdout.String(), "mode=arrow") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotArrow := clikittest.ReadNRGBA(t, arrowOut)
	if gotArrow.Bounds().Dx() != 96 || gotArrow.Bounds().Dy() != 96 {
		t.Fatalf("unexpected arrow size: %v", gotArrow.Bounds())
	}
}

func TestTexNeonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"texneon"},
		{"texneon", "extra-arg", "-o", outPath},
		{"texneon", "-mode", "unknown", "-o", outPath},
		{"texneon", "-palette", "unknown", "-o", outPath},
		{"texneon", "-width", "32", "-o", outPath},
		{"texneon", "-width", "5000", "-o", outPath},
		{"texneon", "-height", "32", "-o", outPath},
		{"texneon", "-tube-width", "0.5", "-o", outPath},
		{"texneon", "-tube-width", "40", "-o", outPath},
		{"texneon", "-glow", "1", "-o", outPath},
		{"texneon", "-glow", "80", "-o", outPath},
		{"texneon", "-scanlines", "-0.2", "-o", outPath},
		{"texneon", "-scanlines", "1.5", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texneon", "-primary", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texneon" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
