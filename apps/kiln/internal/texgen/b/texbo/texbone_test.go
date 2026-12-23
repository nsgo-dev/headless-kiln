package texbo

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexBoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bone_albedo.png")
	normalPath := filepath.Join(dir, "bone_normal.png")
	roughPath := filepath.Join(dir, "bone_roughness.png")
	heightPath := filepath.Join(dir, "bone_height.png")
	aoPath := filepath.Join(dir, "bone_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "bone",
		"-width", "96",
		"-height", "96",
		"-preset", "fossil",
		"-mode", "albedo",
		"-scale", "1.5",
		"-crack-density", "0.65",
		"-porosity", "0.4",
		"-aging", "0.55",
		"-gloss", "0.7",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbonResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "fossil" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Scale != 1.5 ||
		doc.CrackDensity != 0.65 || doc.Porosity != 0.4 ||
		doc.Aging != 0.55 || doc.Gloss != 0.7 || doc.Seed != 7 {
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

	// Text mode with ossuary + ao.
	aoOnly := filepath.Join(dir, "ossuary_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "bone",
		"-width", "64",
		"-height", "64",
		"-preset", "ossuary",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bone text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=ossuary") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexBoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "bone"},
		{"gen", "tex", "bone", "extra-arg", "-o", outPath},
		{"gen", "tex", "bone", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "bone", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "bone", "-width", "8", "-o", outPath},
		{"gen", "tex", "bone", "-width", "8192", "-o", outPath},
		{"gen", "tex", "bone", "-height", "8", "-o", outPath},
		{"gen", "tex", "bone", "-height", "8192", "-o", outPath},
		{"gen", "tex", "bone", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "bone", "-scale", "10.0", "-o", outPath},
		{"gen", "tex", "bone", "-crack-density", "-0.1", "-o", outPath},
		{"gen", "tex", "bone", "-crack-density", "1.5", "-o", outPath},
		{"gen", "tex", "bone", "-porosity", "-0.1", "-o", outPath},
		{"gen", "tex", "bone", "-porosity", "1.5", "-o", outPath},
		{"gen", "tex", "bone", "-aging", "-0.1", "-o", outPath},
		{"gen", "tex", "bone", "-aging", "1.5", "-o", outPath},
		{"gen", "tex", "bone", "-gloss", "-0.1", "-o", outPath},
		{"gen", "tex", "bone", "-gloss", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
