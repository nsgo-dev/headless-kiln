package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFoamCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "acoustic_albedo.png")
	normalPath := filepath.Join(dir, "acoustic_normal.png")
	roughPath := filepath.Join(dir, "acoustic_roughness.png")
	heightPath := filepath.Join(dir, "acoustic_height.png")
	aoPath := filepath.Join(dir, "acoustic_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "foam",
		"-width", "96",
		"-height", "96",
		"-preset", "acoustic",
		"-mode", "albedo",
		"-scale", "1.5",
		"-cell-density", "1.2",
		"-ridge-count", "5",
		"-pore-depth", "0.6",
		"-wear", "0.25",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foam exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfomResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "acoustic" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 ||
		doc.RidgeCount != 5 || doc.Seed != 7 {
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

	// Text mode with sponge + ao.
	aoOnly := filepath.Join(dir, "sponge_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "foam",
		"-width", "64",
		"-height", "64",
		"-preset", "sponge",
		"-mode", "ao",
		"-cell-density", "1.5",
		"-pore-depth", "0.7",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex foam text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=sponge") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexFoamCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "foam"},
		{"gen", "tex", "foam", "extra-arg", "-o", outPath},
		{"gen", "tex", "foam", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "foam", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "foam", "-width", "0", "-o", outPath},
		{"gen", "tex", "foam", "-width", "8192", "-o", outPath},
		{"gen", "tex", "foam", "-height", "-1", "-o", outPath},
		{"gen", "tex", "foam", "-height", "8192", "-o", outPath},
		{"gen", "tex", "foam", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "foam", "-scale", "10", "-o", outPath},
		{"gen", "tex", "foam", "-cell-density", "0.1", "-o", outPath},
		{"gen", "tex", "foam", "-cell-density", "5", "-o", outPath},
		{"gen", "tex", "foam", "-ridge-count", "0", "-o", outPath},
		{"gen", "tex", "foam", "-ridge-count", "20", "-o", outPath},
		{"gen", "tex", "foam", "-pore-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "foam", "-pore-depth", "1.5", "-o", outPath},
		{"gen", "tex", "foam", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "foam", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
