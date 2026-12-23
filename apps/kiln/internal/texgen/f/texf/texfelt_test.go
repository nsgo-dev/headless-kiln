package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFeltCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "baize_albedo.png")
	normalPath := filepath.Join(dir, "baize_normal.png")
	roughPath := filepath.Join(dir, "baize_roughness.png")
	heightPath := filepath.Join(dir, "baize_height.png")
	aoPath := filepath.Join(dir, "baize_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "felt",
		"-width", "96",
		"-height", "96",
		"-preset", "baize",
		"-mode", "albedo",
		"-scale", "1.5",
		"-fiber-density", "0.75",
		"-fuzz", "0.6",
		"-pilling", "0.2",
		"-wear", "0.4",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex felt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "baize" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Scale != 1.5 ||
		doc.FiberDensity != 0.75 || doc.Fuzz != 0.6 || doc.Pilling != 0.2 || doc.Wear != 0.4 ||
		doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath || doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, normalPath, roughPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with acoustic + ao.
	aoOnly := filepath.Join(dir, "acoustic_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "felt",
		"-width", "64",
		"-height", "64",
		"-preset", "acoustic",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex felt text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=acoustic") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexFeltCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "felt"},
		{"gen", "tex", "felt", "extra-arg", "-o", outPath},
		{"gen", "tex", "felt", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "felt", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "felt", "-width", "0", "-o", outPath},
		{"gen", "tex", "felt", "-width", "8192", "-o", outPath},
		{"gen", "tex", "felt", "-height", "-1", "-o", outPath},
		{"gen", "tex", "felt", "-height", "8192", "-o", outPath},
		{"gen", "tex", "felt", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "felt", "-scale", "10", "-o", outPath},
		{"gen", "tex", "felt", "-fiber-density", "-0.1", "-o", outPath},
		{"gen", "tex", "felt", "-fiber-density", "1.5", "-o", outPath},
		{"gen", "tex", "felt", "-fuzz", "-0.1", "-o", outPath},
		{"gen", "tex", "felt", "-fuzz", "1.5", "-o", outPath},
		{"gen", "tex", "felt", "-pilling", "-0.1", "-o", outPath},
		{"gen", "tex", "felt", "-pilling", "1.5", "-o", outPath},
		{"gen", "tex", "felt", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "felt", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
