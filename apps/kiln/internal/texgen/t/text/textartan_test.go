package text

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexTartanCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "royal_albedo.png")
	normalPath := filepath.Join(dir, "royal_normal.png")
	roughPath := filepath.Join(dir, "royal_roughness.png")
	heightPath := filepath.Join(dir, "royal_height.png")
	aoPath := filepath.Join(dir, "royal_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "tartan",
		"-width", "96",
		"-height", "96",
		"-preset", "royal",
		"-mode", "albedo",
		"-scale", "2",
		"-thread-count", "48",
		"-weave-depth", "0.6",
		"-fuzz", "0.3",
		"-wear", "0.2",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex tartan exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ttrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "royal" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 ||
		doc.Scale != 2 || doc.ThreadCount != 48 || doc.Seed != 7 {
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

	// Text mode with gingham + ao.
	aoOnly := filepath.Join(dir, "gingham_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "tartan",
		"-width", "64",
		"-height", "64",
		"-preset", "gingham",
		"-mode", "ao",
		"-scale", "3",
		"-thread-count", "32",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex tartan text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=gingham") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexTartanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "tartan"},
		{"gen", "tex", "tartan", "extra-arg", "-o", outPath},
		{"gen", "tex", "tartan", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "tartan", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "tartan", "-width", "8", "-o", outPath},
		{"gen", "tex", "tartan", "-width", "8192", "-o", outPath},
		{"gen", "tex", "tartan", "-height", "8", "-o", outPath},
		{"gen", "tex", "tartan", "-height", "8192", "-o", outPath},
		{"gen", "tex", "tartan", "-scale", "0", "-o", outPath},
		{"gen", "tex", "tartan", "-scale", "32", "-o", outPath},
		{"gen", "tex", "tartan", "-thread-count", "8", "-o", outPath},
		{"gen", "tex", "tartan", "-thread-count", "512", "-o", outPath},
		{"gen", "tex", "tartan", "-weave-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "tartan", "-weave-depth", "1.5", "-o", outPath},
		{"gen", "tex", "tartan", "-fuzz", "-0.1", "-o", outPath},
		{"gen", "tex", "tartan", "-fuzz", "1.5", "-o", outPath},
		{"gen", "tex", "tartan", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "tartan", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
