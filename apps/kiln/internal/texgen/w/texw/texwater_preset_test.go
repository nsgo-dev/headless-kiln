package texw

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexWaterPresetNormalMap(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ocean_normal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "water",
		"-o", outPath,
		"-width", "64",
		"-height", "64",
		"-wave-normal", "ocean",
		"-waves", "10",
		"-strength", "1.2",
		"-wind-angle", "45",
		"-phase", "0.25",
		"-directx",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex water -wave-normal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.TexWaterReport != nil || doc.Gerstner == nil {
		t.Fatalf("unexpected envelope: %s", stdout.String())
	}
	g := doc.Gerstner
	if g.Output != outPath || g.Size != 64 || g.Preset != "ocean" || g.Waves != 10 || !g.FlipY || g.Seed != 7 {
		t.Fatalf("unexpected report: %+v", g)
	}
	if g.AvgZ <= 0.5 || g.AvgZ >= 1.0 || g.MaxSlope <= 0 || g.SeamError >= 0.05 {
		t.Fatalf("unexpected normal metrics: %+v", g)
	}

	img := clikittest.ReadNRGBA(t, outPath)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("unexpected PNG dimensions: %v", img.Bounds())
	}
	if px := img.NRGBAAt(16, 16); px.A != 255 || px.B < 128 {
		t.Fatalf("unexpected normal pixel: %+v", px)
	}

	rainPath := filepath.Join(dir, "rain_normal.jpg")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "tex", "water", "-o", rainPath, "-width", "64", "-height", "64", "-wave-normal", "rain"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex water -wave-normal rain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), rainPath) || !strings.Contains(stdout.String(), "preset=rain") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexWaterPresetErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	usageCases := [][]string{
		{"gen", "tex", "water", "-wave-normal", "ocean"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "extra"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-width", "16", "-height", "16"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-width", "4096", "-height", "4096"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-width", "64", "-height", "128"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "lava"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-waves", "1"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-waves", "64"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-strength", "0"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-strength", "-0.5"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-mode", "deep"},
		{"gen", "tex", "water", "-o", outPath, "-wave-normal", "ocean", "-normal-map"},
		{"gen", "tex", "water", "-o", outPath, "-waves", "8"},
		{"gen", "tex", "water", "-o", outPath, "-directx"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "tex", "water", "-o", filepath.Join(dir, "out.bmp"), "-wave-normal", "pond", "-width", "64", "-height", "64", "-json"}, nil, &stdout, &stderr)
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
