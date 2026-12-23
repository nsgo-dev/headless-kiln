package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCoralCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "brain_albedo.png")
	normalPath := filepath.Join(dir, "brain_normal.png")
	roughPath := filepath.Join(dir, "brain_roughness.png")
	heightPath := filepath.Join(dir, "brain_height.png")
	aoPath := filepath.Join(dir, "brain_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "coral",
		"-width", "96",
		"-height", "96",
		"-preset", "brain",
		"-mode", "albedo",
		"-scale", "1.25",
		"-ridge-freq", "1.5",
		"-pore-depth", "0.65",
		"-wetness", "0.5",
		"-color-variation", "0.7",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex coral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "brain" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Seed != 7 {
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

	// Text mode with honeycomb + ao.
	aoOnly := filepath.Join(dir, "honeycomb_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "coral",
		"-width", "64",
		"-height", "64",
		"-preset", "honeycomb",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex coral text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=honeycomb") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexCoralCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "coral"},
		{"gen", "tex", "coral", "extra-arg", "-o", outPath},
		{"gen", "tex", "coral", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "coral", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "coral", "-width", "0", "-o", outPath},
		{"gen", "tex", "coral", "-width", "8192", "-o", outPath},
		{"gen", "tex", "coral", "-height", "-1", "-o", outPath},
		{"gen", "tex", "coral", "-height", "8192", "-o", outPath},
		{"gen", "tex", "coral", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "coral", "-scale", "9.0", "-o", outPath},
		{"gen", "tex", "coral", "-ridge-freq", "0.1", "-o", outPath},
		{"gen", "tex", "coral", "-ridge-freq", "5.0", "-o", outPath},
		{"gen", "tex", "coral", "-pore-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "coral", "-pore-depth", "1.5", "-o", outPath},
		{"gen", "tex", "coral", "-wetness", "-0.1", "-o", outPath},
		{"gen", "tex", "coral", "-wetness", "1.5", "-o", outPath},
		{"gen", "tex", "coral", "-color-variation", "-0.1", "-o", outPath},
		{"gen", "tex", "coral", "-color-variation", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
