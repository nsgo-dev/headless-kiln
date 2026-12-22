package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWaterNormalCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ocean_normal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "waternormal",
		"-out", outPath,
		"-size", "64",
		"-preset", "ocean",
		"-waves", "10",
		"-strength", "1.2",
		"-wind-angle", "45",
		"-phase", "0.25",
		"-flip-y",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwaternormal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twnmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.Output != outPath || doc.Size != 64 || doc.Preset != "ocean" || doc.Waves != 10 || !doc.FlipY || doc.Seed != 7 {
		t.Fatalf("unexpected report: %+v", doc.TexWaterNormalReport)
	}
	if doc.AvgZ <= 0.5 || doc.AvgZ >= 1.0 || doc.MaxSlope <= 0 || doc.SeamError >= 0.05 {
		t.Fatalf("unexpected normal metrics: %+v", doc.TexWaterNormalReport)
	}

	img := clikittest.ReadNRGBA(t, outPath)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("unexpected PNG dimensions: %v", img.Bounds())
	}
	if px := img.NRGBAAt(16, 16); px.A != 255 || px.B < 128 {
		t.Fatalf("unexpected normal pixel: %+v", px)
	}

	// Plain text mode with rain preset.
	rainPath := filepath.Join(dir, "rain_normal.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "waternormal",
		"-out", rainPath,
		"-size", "64",
		"-preset", "rain",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwaternormal plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), rainPath) || !strings.Contains(stdout.String(), "preset=rain") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexWaterNormalCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "waternormal"},
		{"gen", "tex", "waternormal", "-out", outPath, "extra"},
		{"gen", "tex", "waternormal", "-out", outPath, "-size", "16"},
		{"gen", "tex", "waternormal", "-out", outPath, "-size", "4096"},
		{"gen", "tex", "waternormal", "-out", outPath, "-preset", "lava"},
		{"gen", "tex", "waternormal", "-out", outPath, "-waves", "1"},
		{"gen", "tex", "waternormal", "-out", outPath, "-waves", "64"},
		{"gen", "tex", "waternormal", "-out", outPath, "-strength", "0"},
		{"gen", "tex", "waternormal", "-out", outPath, "-strength", "-0.5"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Unsupported output extension should fail with ExitFailed and valid JSON when -json is set.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "waternormal",
		"-out", filepath.Join(dir, "out.bmp"),
		"-size", "64",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed for unsupported extension, got %d (stderr=%s)", code, stderr.String())
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("expected valid JSON on failure: %v\n%s", err, stdout.String())
	}
	if doc.OK {
		t.Fatalf("expected OK=false on failure, got %+v", doc)
	}
}
