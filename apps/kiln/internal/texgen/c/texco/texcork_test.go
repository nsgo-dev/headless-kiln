package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCorkCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cork_albedo.png")
	normalPath := filepath.Join(dir, "cork_normal.png")
	roughPath := filepath.Join(dir, "cork_roughness.png")
	heightPath := filepath.Join(dir, "cork_height.png")
	aoPath := filepath.Join(dir, "cork_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "cork",
		"-width", "96",
		"-height", "96",
		"-preset", "tiled",
		"-mode", "albedo",
		"-scale", "1.5",
		"-grain-size", "0.8",
		"-pore-depth", "0.65",
		"-color-variation", "0.7",
		"-wear", "0.35",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cork exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "tiled" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath || doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.PoreFraction <= 0 || doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 ||
		doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, normalPath, roughPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with raw preset + ao output.
	aoOnly := filepath.Join(dir, "raw_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "cork",
		"-width", "64",
		"-height", "64",
		"-preset", "raw",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cork text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=raw") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexCorkCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "cork"},
		{"gen", "tex", "cork", "extra-arg", "-o", outPath},
		{"gen", "tex", "cork", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "cork", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "cork", "-width", "0", "-o", outPath},
		{"gen", "tex", "cork", "-width", "8192", "-o", outPath},
		{"gen", "tex", "cork", "-height", "-1", "-o", outPath},
		{"gen", "tex", "cork", "-height", "8192", "-o", outPath},
		{"gen", "tex", "cork", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "cork", "-scale", "10", "-o", outPath},
		{"gen", "tex", "cork", "-grain-size", "0.1", "-o", outPath},
		{"gen", "tex", "cork", "-grain-size", "5", "-o", outPath},
		{"gen", "tex", "cork", "-pore-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "cork", "-pore-depth", "1.5", "-o", outPath},
		{"gen", "tex", "cork", "-color-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "cork", "-color-variation", "1.5", "-o", outPath},
		{"gen", "tex", "cork", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "cork", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
