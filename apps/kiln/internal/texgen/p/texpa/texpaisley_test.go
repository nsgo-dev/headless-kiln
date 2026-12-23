package texpa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPaisleyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "kashmir_albedo.png")
	normalPath := filepath.Join(dir, "kashmir_normal.png")
	roughPath := filepath.Join(dir, "kashmir_roughness.png")
	heightPath := filepath.Join(dir, "kashmir_height.png")
	aoPath := filepath.Join(dir, "kashmir_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "paisley",
		"-width", "96",
		"-height", "96",
		"-preset", "kashmir",
		"-mode", "albedo",
		"-scale", "1.5",
		"-motif-density", "0.75",
		"-weave-depth", "0.6",
		"-metallic-accent", "0.5",
		"-wear", "0.2",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex paisley exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpsyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "kashmir" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Scale != 1.5 ||
		doc.MotifDensity != 0.75 || doc.WeaveDepth != 0.6 ||
		doc.MetallicAccent != 0.5 || doc.Wear != 0.2 || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath ||
		doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.MotifCoverage <= 0 || doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, normalPath, roughPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with brocade + ao.
	aoOnly := filepath.Join(dir, "brocade_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "paisley",
		"-width", "64",
		"-height", "64",
		"-preset", "brocade",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex paisley text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=brocade") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexPaisleyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "paisley"},
		{"gen", "tex", "paisley", "extra-arg", "-o", outPath},
		{"gen", "tex", "paisley", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "paisley", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "paisley", "-width", "0", "-o", outPath},
		{"gen", "tex", "paisley", "-width", "8192", "-o", outPath},
		{"gen", "tex", "paisley", "-height", "-1", "-o", outPath},
		{"gen", "tex", "paisley", "-height", "8192", "-o", outPath},
		{"gen", "tex", "paisley", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "paisley", "-scale", "5.0", "-o", outPath},
		{"gen", "tex", "paisley", "-motif-density", "-0.1", "-o", outPath},
		{"gen", "tex", "paisley", "-motif-density", "1.5", "-o", outPath},
		{"gen", "tex", "paisley", "-weave-depth", "-0.1", "-o", outPath},
		{"gen", "tex", "paisley", "-weave-depth", "1.5", "-o", outPath},
		{"gen", "tex", "paisley", "-metallic-accent", "-0.1", "-o", outPath},
		{"gen", "tex", "paisley", "-metallic-accent", "1.5", "-o", outPath},
		{"gen", "tex", "paisley", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "paisley", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
