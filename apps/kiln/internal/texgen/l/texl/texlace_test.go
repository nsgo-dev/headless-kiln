package texl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexLaceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "chantilly_albedo.png")
	normalPath := filepath.Join(dir, "chantilly_normal.png")
	roughPath := filepath.Join(dir, "chantilly_roughness.png")
	heightPath := filepath.Join(dir, "chantilly_height.png")
	aoPath := filepath.Join(dir, "chantilly_ao.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "lace",
		"-width", "96",
		"-height", "96",
		"-preset", "chantilly",
		"-mode", "albedo",
		"-scale", "1.5",
		"-thread-thickness", "0.55",
		"-motif-density", "0.65",
		"-net-density", "0.6",
		"-wear", "0.2",
		"-seed", "7",
		"-o", outPath,
		"-out-normal", normalPath,
		"-out-roughness", roughPath,
		"-out-height", heightPath,
		"-out-ao", aoPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex lace exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tlceResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Preset != "chantilly" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.NormalOutput != normalPath ||
		doc.RoughnessOutput != roughPath || doc.HeightOutput != heightPath || doc.AOOutput != aoPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.ThreadCoverage <= 0 || doc.MeanAlpha <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, normalPath, roughPath, heightPath, aoPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with filigree + ao.
	aoOnly := filepath.Join(dir, "filigree_ao.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "lace",
		"-width", "64",
		"-height", "64",
		"-preset", "filigree",
		"-mode", "ao",
		"-o", aoOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex lace text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), aoOnly) || !strings.Contains(stdout.String(), "preset=filigree") || !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotAO := clikittest.ReadNRGBA(t, aoOnly)
	for i := 0; i < len(gotAO.Pix); i += 4 {
		if gotAO.Pix[i] != gotAO.Pix[i+1] || gotAO.Pix[i+1] != gotAO.Pix[i+2] {
			t.Fatalf("expected grayscale AO pixel, got (%d,%d,%d)", gotAO.Pix[i], gotAO.Pix[i+1], gotAO.Pix[i+2])
		}
	}
}

func TestTexLaceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "lace"},
		{"gen", "tex", "lace", "extra-arg", "-o", outPath},
		{"gen", "tex", "lace", "-preset", "unknown", "-o", outPath},
		{"gen", "tex", "lace", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "lace", "-width", "0", "-o", outPath},
		{"gen", "tex", "lace", "-width", "8192", "-o", outPath},
		{"gen", "tex", "lace", "-height", "-1", "-o", outPath},
		{"gen", "tex", "lace", "-height", "8192", "-o", outPath},
		{"gen", "tex", "lace", "-scale", "0.1", "-o", outPath},
		{"gen", "tex", "lace", "-scale", "16", "-o", outPath},
		{"gen", "tex", "lace", "-thread-thickness", "0.05", "-o", outPath},
		{"gen", "tex", "lace", "-thread-thickness", "1.5", "-o", outPath},
		{"gen", "tex", "lace", "-motif-density", "-0.1", "-o", outPath},
		{"gen", "tex", "lace", "-motif-density", "1.2", "-o", outPath},
		{"gen", "tex", "lace", "-net-density", "-0.1", "-o", outPath},
		{"gen", "tex", "lace", "-net-density", "1.2", "-o", outPath},
		{"gen", "tex", "lace", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "lace", "-wear", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
