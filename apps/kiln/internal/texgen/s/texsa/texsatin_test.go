package texsa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSatinCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "champagne_albedo.png")
	normalPath := filepath.Join(dir, "champagne_normal.png")
	roughPath := filepath.Join(dir, "champagne_roughness.png")
	heightPath := filepath.Join(dir, "champagne_height.png")
	aoPath := filepath.Join(dir, "champagne_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "satin",
		"-width", "96",
		"-height", "96",
		"-preset", "champagne",
		"-mode", "albedo",
		"-scale", "1.5",
		"-thread-density", "128",
		"-sheen", "0.85",
		"-fold-depth", "0.65",
		"-quilt-size", "8",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex satin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "champagne" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 ||
		doc.ThreadDensity != 128 || doc.QuiltSize != 8 || doc.Seed != 7 {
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

	// Text mode with quilted + ao.
	aoOnly := filepath.Join(dir, "quilted_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "satin",
		"-width", "64",
		"-height", "64",
		"-preset", "quilted",
		"-mode", "ao",
		"-quilt-size", "6",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex satin text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=quilted") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexSatinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "satin"},
		{"gen", "tex", "satin", "extra-arg", "-o", outPath},
		{"gen", "tex", "satin", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "satin", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "satin", "-width", "0", "-o", outPath},
		{"gen", "tex", "satin", "-width", "8192", "-o", outPath},
		{"gen", "tex", "satin", "-height", "-1", "-o", outPath},
		{"gen", "tex", "satin", "-height", "8192", "-o", outPath},
		{"gen", "tex", "satin", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "satin", "-scale", "9.5", "-o", outPath},
		{"gen", "tex", "satin", "-thread-density", "8", "-o", outPath},
		{"gen", "tex", "satin", "-thread-density", "1024", "-o", outPath},
		{"gen", "tex", "satin", "-sheen", "-0.1", "-o", outPath},
		{"gen", "tex", "satin", "-sheen", "1.5", "-o", outPath},
		{"gen", "tex", "satin", "-fold-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "satin", "-fold-depth", "1.5", "-o", outPath},
		{"gen", "tex", "satin", "-quilt-size", "1", "-o", outPath},
		{"gen", "tex", "satin", "-quilt-size", "30", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
