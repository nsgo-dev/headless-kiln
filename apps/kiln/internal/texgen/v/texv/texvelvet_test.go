package texv

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexVelvetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "velvet_albedo.png")
	normalPath := filepath.Join(dir, "velvet_normal.png")
	roughPath := filepath.Join(dir, "velvet_roughness.png")
	heightPath := filepath.Join(dir, "velvet_height.png")
	aoPath := filepath.Join(dir, "velvet_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "velvet",
		"-width", "96",
		"-height", "96",
		"-preset", "tufted",
		"-mode", "albedo",
		"-scale", "1.25",
		"-pile-strength", "0.8",
		"-sheen", "0.75",
		"-crush-amount", "0.6",
		"-tuft-count", "4",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex velvet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tvlvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "tufted" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.TuftCount != 4 || doc.Seed != 7 {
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

	// Text mode with curtain + ao.
	aoOnly := filepath.Join(dir, "curtain_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "velvet",
		"-width", "64",
		"-height", "64",
		"-preset", "curtain",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex velvet text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=curtain") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexVelvetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "velvet"},
		{"gen", "tex", "velvet", "extra-arg", "-o", outPath},
		{"gen", "tex", "velvet", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "velvet", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "velvet", "-width", "8", "-o", outPath},
		{"gen", "tex", "velvet", "-width", "8192", "-o", outPath},
		{"gen", "tex", "velvet", "-height", "-1", "-o", outPath},
		{"gen", "tex", "velvet", "-height", "8192", "-o", outPath},
		{"gen", "tex", "velvet", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "velvet", "-scale", "32", "-o", outPath},
		{"gen", "tex", "velvet", "-pile-strength", "-0.1", "-o", outPath},
		{"gen", "tex", "velvet", "-pile-strength", "1.5", "-o", outPath},
		{"gen", "tex", "velvet", "-sheen", "-0.1", "-o", outPath},
		{"gen", "tex", "velvet", "-sheen", "1.5", "-o", outPath},
		{"gen", "tex", "velvet", "-crush-amount", "-0.1", "-o", outPath},
		{"gen", "tex", "velvet", "-crush-amount", "1.5", "-o", outPath},
		{"gen", "tex", "velvet", "-tuft-count", "0", "-o", outPath},
		{"gen", "tex", "velvet", "-tuft-count", "20", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
