package texch

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexChevronCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "parquet_albedo.png")
	normalPath := filepath.Join(dir, "parquet_normal.png")
	roughPath := filepath.Join(dir, "parquet_roughness.png")
	heightPath := filepath.Join(dir, "parquet_height.png")
	aoPath := filepath.Join(dir, "parquet_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "chevron",
		"-width", "96",
		"-height", "96",
		"-preset", "parquet",
		"-mode", "albedo",
		"-cols", "4",
		"-rows", "8",
		"-angle", "45",
		"-bevel-width", "0.05",
		"-wear", "0.3",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex chevron exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tchvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "parquet" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Cols != 4 || doc.Rows != 8 ||
		doc.Angle != 45 || doc.Seed != 7 {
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

	// Text mode with scifi + ao.
	aoOnly := filepath.Join(dir, "scifi_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "chevron",
		"-width", "64",
		"-height", "64",
		"-preset", "scifi",
		"-mode", "ao",
		"-cols", "3",
		"-rows", "6",
		"-angle", "50",
		"-bevel-width", "0.06",
		"-wear", "0.4",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex chevron text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=scifi") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexChevronCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "chevron"},
		{"gen", "tex", "chevron", "extra-arg", "-o", outPath},
		{"gen", "tex", "chevron", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "chevron", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "chevron", "-width", "8", "-o", outPath},
		{"gen", "tex", "chevron", "-width", "8192", "-o", outPath},
		{"gen", "tex", "chevron", "-height", "8", "-o", outPath},
		{"gen", "tex", "chevron", "-height", "8192", "-o", outPath},
		{"gen", "tex", "chevron", "-cols", "0", "-o", outPath},
		{"gen", "tex", "chevron", "-cols", "64", "-o", outPath},
		{"gen", "tex", "chevron", "-rows", "0", "-o", outPath},
		{"gen", "tex", "chevron", "-rows", "128", "-o", outPath},
		{"gen", "tex", "chevron", "-angle", "5", "-o", outPath},
		{"gen", "tex", "chevron", "-angle", "85", "-o", outPath},
		{"gen", "tex", "chevron", "-bevel-width", "-0.1", "-o", outPath},
		{"gen", "tex", "chevron", "-bevel-width", "0.5", "-o", outPath},
		{"gen", "tex", "chevron", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "chevron", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
