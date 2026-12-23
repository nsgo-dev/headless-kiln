package texst

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexStainedGlassCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "rose_albedo.png")
	emissivePath := filepath.Join(dir, "rose_emissive.png")
	roughPath := filepath.Join(dir, "rose_roughness.png")
	maskPath := filepath.Join(dir, "rose_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "stainedglass",
		"-width", "96",
		"-height", "96",
		"-pattern", "rose",
		"-mode", "albedo",
		"-palette", "royal",
		"-petals", "12",
		"-lead", "0.04",
		"-lead-color", "#14161a",
		"-seed", "7",
		"-o", outPath,
		"-out-emissive", emissivePath,
		"-out-roughness", roughPath,
		"-out-mask", maskPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex stainedglass exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsglResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Pattern != "rose" || doc.Mode != "albedo" || doc.Palette != "royal" ||
		doc.Width != 96 || doc.Height != 96 || doc.Petals != 12 || doc.LeadColor != "#14161a" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.EmissiveOutput != emissivePath ||
		doc.RoughnessOutput != roughPath || doc.MaskOutput != maskPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.GlassFraction <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, emissivePath, roughPath, maskPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with mosaic + mask.
	maskOnly := filepath.Join(dir, "mosaic_mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "stainedglass",
		"-width", "64",
		"-height", "64",
		"-pattern", "mosaic",
		"-mode", "mask",
		"-palette", "arcane",
		"-scale", "6",
		"-o", maskOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex stainedglass text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), maskOnly) || !strings.Contains(stdout.String(), "pattern=mosaic") || !strings.Contains(stdout.String(), "mode=mask") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotMask := clikittest.ReadNRGBA(t, maskOnly)
	for i := 0; i < len(gotMask.Pix); i += 4 {
		if gotMask.Pix[i] != gotMask.Pix[i+1] || gotMask.Pix[i+1] != gotMask.Pix[i+2] {
			t.Fatalf("expected grayscale mask pixel, got (%d,%d,%d)", gotMask.Pix[i], gotMask.Pix[i+1], gotMask.Pix[i+2])
		}
	}
}

func TestTexStainedGlassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "stainedglass"},
		{"gen", "tex", "stainedglass", "extra-arg", "-o", outPath},
		{"gen", "tex", "stainedglass", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "stainedglass", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "stainedglass", "-palette", "unknown", "-o", outPath},
		{"gen", "tex", "stainedglass", "-width", "0", "-o", outPath},
		{"gen", "tex", "stainedglass", "-width", "8192", "-o", outPath},
		{"gen", "tex", "stainedglass", "-height", "-1", "-o", outPath},
		{"gen", "tex", "stainedglass", "-height", "8192", "-o", outPath},
		{"gen", "tex", "stainedglass", "-petals", "3", "-o", outPath},
		{"gen", "tex", "stainedglass", "-petals", "25", "-o", outPath},
		{"gen", "tex", "stainedglass", "-scale", "1", "-o", outPath},
		{"gen", "tex", "stainedglass", "-scale", "100", "-o", outPath},
		{"gen", "tex", "stainedglass", "-lead", "0.005", "-o", outPath},
		{"gen", "tex", "stainedglass", "-lead", "0.25", "-o", outPath},
		{"gen", "tex", "stainedglass", "-lead-color", "zzz", "-o", outPath},
		{"gen", "tex", "stainedglass", "-lead-color", "", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
