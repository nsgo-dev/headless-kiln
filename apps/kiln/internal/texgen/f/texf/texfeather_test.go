package texf

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexFeatherCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "peacock_albedo.png")
	normalPath := filepath.Join(dir, "peacock_normal.png")
	roughPath := filepath.Join(dir, "peacock_roughness.png")
	heightPath := filepath.Join(dir, "peacock_height.png")
	aoPath := filepath.Join(dir, "peacock_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "feather",
		"-width", "96",
		"-height", "96",
		"-preset", "peacock",
		"-mode", "albedo",
		"-rows", "6",
		"-cols", "4",
		"-barb-density", "0.75",
		"-overlap", "0.60",
		"-iridescence", "0.85",
		"-seed", "9",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex feather exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tfthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "peacock" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Rows != 6 || doc.Cols != 4 ||
		doc.Seed != 9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath || doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.FeatherCoverage <= 0 || doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 ||
		doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, normalPath, roughPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with raven + ao grayscale output.
	aoOnly := filepath.Join(dir, "raven_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "feather",
		"-width", "64",
		"-height", "64",
		"-preset", "raven",
		"-mode", "ao",
		"-rows", "5",
		"-cols", "4",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex feather text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=raven") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale ao pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexFeatherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "feather"},
		{"gen", "tex", "feather", "extra-arg", "-o", outPath},
		{"gen", "tex", "feather", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "feather", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "feather", "-width", "8", "-o", outPath},
		{"gen", "tex", "feather", "-width", "8192", "-o", outPath},
		{"gen", "tex", "feather", "-height", "0", "-o", outPath},
		{"gen", "tex", "feather", "-height", "8192", "-o", outPath},
		{"gen", "tex", "feather", "-rows", "1", "-o", outPath},
		{"gen", "tex", "feather", "-rows", "64", "-o", outPath},
		{"gen", "tex", "feather", "-cols", "1", "-o", outPath},
		{"gen", "tex", "feather", "-cols", "64", "-o", outPath},
		{"gen", "tex", "feather", "-barb-density", "-0.1", "-o", outPath},
		{"gen", "tex", "feather", "-barb-density", "1.5", "-o", outPath},
		{"gen", "tex", "feather", "-overlap", "-0.1", "-o", outPath},
		{"gen", "tex", "feather", "-overlap", "1.5", "-o", outPath},
		{"gen", "tex", "feather", "-iridescence", "-0.1", "-o", outPath},
		{"gen", "tex", "feather", "-iridescence", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
