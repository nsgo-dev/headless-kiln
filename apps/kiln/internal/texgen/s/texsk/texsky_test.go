package texsk

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSkyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "sunset.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "sky",
		"-width", "128",
		"-height", "64",
		"-preset", "sunset",
		"-sun-elevation", "8",
		"-sun-azimuth", "200",
		"-clouds", "0.45",
		"-stars", "0.1",
		"-turbidity", "3.5",
		"-ground", "#241818",
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sky exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tskyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Preset != "sunset" ||
		doc.Width != 128 || doc.Height != 64 || doc.SunElevation != 8 || doc.SunAzimuth != 200 || doc.Clouds != 0.45 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}
	if doc.HorizontalSeamDiff > 0.06 {
		t.Fatalf("expected low horizontalSeamDiff, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 128 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode with aurora preset.
	auroraOut := filepath.Join(dir, "aurora.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "sky",
		"-width", "64",
		"-height", "32",
		"-preset", "aurora",
		"-o", auroraOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sky text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), auroraOut) || !strings.Contains(stdout.String(), "preset=aurora") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAurora := clikittest.ReadNRGBA(t, auroraOut)
	if gotAurora.Bounds().Dx() != 64 || gotAurora.Bounds().Dy() != 32 {
		t.Fatalf("unexpected aurora size: %v", gotAurora.Bounds())
	}
}

func TestTexSkyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "sky"},
		{"gen", "tex", "sky", "extra-arg", "-o", outPath},
		{"gen", "tex", "sky", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "sky", "-width", "16", "-o", outPath},
		{"gen", "tex", "sky", "-width", "5000", "-o", outPath},
		{"gen", "tex", "sky", "-height", "16", "-o", outPath},
		{"gen", "tex", "sky", "-sun-elevation", "-45", "-o", outPath},
		{"gen", "tex", "sky", "-sun-elevation", "95", "-o", outPath},
		{"gen", "tex", "sky", "-sun-azimuth", "-1", "-o", outPath},
		{"gen", "tex", "sky", "-sun-azimuth", "400", "-o", outPath},
		{"gen", "tex", "sky", "-clouds", "-0.1", "-o", outPath},
		{"gen", "tex", "sky", "-clouds", "1.5", "-o", outPath},
		{"gen", "tex", "sky", "-stars", "-0.5", "-o", outPath},
		{"gen", "tex", "sky", "-stars", "1.5", "-o", outPath},
		{"gen", "tex", "sky", "-turbidity", "0.5", "-o", outPath},
		{"gen", "tex", "sky", "-turbidity", "12", "-o", outPath},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex ground color fails with ExitFailed and valid JSON failure envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "sky", "-ground", "#ZZZZZZ", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("invalid ground color exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
