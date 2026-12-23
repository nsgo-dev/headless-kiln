package texsu

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSuedeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "suede_albedo.png")
	normalPath := filepath.Join(dir, "suede_normal.png")
	roughPath := filepath.Join(dir, "suede_roughness.png")
	heightPath := filepath.Join(dir, "suede_height.png")
	aoPath := filepath.Join(dir, "suede_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "suede",
		"-width", "96",
		"-height", "96",
		"-preset", "stitched",
		"-mode", "albedo",
		"-scale", "4",
		"-nap-strength", "0.65",
		"-grain-scale", "1.2",
		"-scuff-amount", "0.4",
		"-stitching", "0.8",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex suede exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsudResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "stitched" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath ||
		doc.AOOutput != aoPath {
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

	// Text mode with alcantara + ao.
	aoOnly := filepath.Join(dir, "alcantara_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "suede",
		"-width", "64",
		"-height", "64",
		"-preset", "alcantara",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex suede text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=alcantara") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexSuedeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "suede"},
		{"gen", "tex", "suede", "extra-arg", "-o", outPath},
		{"gen", "tex", "suede", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "suede", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "suede", "-width", "0", "-o", outPath},
		{"gen", "tex", "suede", "-width", "8192", "-o", outPath},
		{"gen", "tex", "suede", "-height", "-1", "-o", outPath},
		{"gen", "tex", "suede", "-height", "8192", "-o", outPath},
		{"gen", "tex", "suede", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "suede", "-scale", "32", "-o", outPath},
		{"gen", "tex", "suede", "-nap-strength", "-0.1", "-o", outPath},
		{"gen", "tex", "suede", "-nap-strength", "1.5", "-o", outPath},
		{"gen", "tex", "suede", "-grain-scale", "0.1", "-o", outPath},
		{"gen", "tex", "suede", "-grain-scale", "5.0", "-o", outPath},
		{"gen", "tex", "suede", "-scuff-amount", "-0.1", "-o", outPath},
		{"gen", "tex", "suede", "-scuff-amount", "1.5", "-o", outPath},
		{"gen", "tex", "suede", "-stitching", "-0.1", "-o", outPath},
		{"gen", "tex", "suede", "-stitching", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
