package texsa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSandstoneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "canyon_albedo.png")
	heightPath := filepath.Join(dir, "canyon_height.png")
	roughPath := filepath.Join(dir, "canyon_roughness.png")
	maskPath := filepath.Join(dir, "canyon_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "sandstone",
		"-width", "96",
		"-height", "96",
		"-style", "canyon",
		"-mode", "albedo",
		"-strata", "12",
		"-erosion", "0.6",
		"-color1", "#b8552a",
		"-color2", "#e8be8c",
		"-seed", "7",
		"-o", outPath,
		"-out-height", heightPath,
		"-out-roughness", roughPath,
		"-out-mask", maskPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sandstone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tsndsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "canyon" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 96 || doc.Strata != 12 ||
		doc.Color1 != "#b8552a" || doc.Color2 != "#e8be8c" || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath || doc.HeightOutput != heightPath ||
		doc.RoughnessOutput != roughPath || doc.MaskOutput != maskPath {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.RockFraction <= 0 || doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	for _, p := range []string{outPath, heightPath, roughPath, maskPath} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with blocks + height.
	heightOnly := filepath.Join(dir, "blocks_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "sandstone",
		"-width", "64",
		"-height", "64",
		"-style", "blocks",
		"-mode", "height",
		"-strata", "8",
		"-erosion", "0.35",
		"-o", heightOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex sandstone text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), heightOnly) || !strings.Contains(stdout.String(), "style=blocks") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotHeight := clikittest.ReadNRGBA(t, heightOnly)
	for i := 0; i < len(gotHeight.Pix); i += 4 {
		if gotHeight.Pix[i] != gotHeight.Pix[i+1] || gotHeight.Pix[i+1] != gotHeight.Pix[i+2] {
			t.Fatalf("expected grayscale height pixel, got (%d,%d,%d)", gotHeight.Pix[i], gotHeight.Pix[i+1], gotHeight.Pix[i+2])
		}
	}
}

func TestTexSandstoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "sandstone"},
		{"gen", "tex", "sandstone", "extra-arg", "-o", outPath},
		{"gen", "tex", "sandstone", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "sandstone", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "sandstone", "-width", "0", "-o", outPath},
		{"gen", "tex", "sandstone", "-width", "8192", "-o", outPath},
		{"gen", "tex", "sandstone", "-height", "-1", "-o", outPath},
		{"gen", "tex", "sandstone", "-height", "8192", "-o", outPath},
		{"gen", "tex", "sandstone", "-strata", "2", "-o", outPath},
		{"gen", "tex", "sandstone", "-strata", "25", "-o", outPath},
		{"gen", "tex", "sandstone", "-erosion", "-0.1", "-o", outPath},
		{"gen", "tex", "sandstone", "-erosion", "1.5", "-o", outPath},
		{"gen", "tex", "sandstone", "-color1", "zzz", "-o", outPath},
		{"gen", "tex", "sandstone", "-color1", "", "-o", outPath},
		{"gen", "tex", "sandstone", "-color2", "zzz", "-o", outPath},
		{"gen", "tex", "sandstone", "-color2", "", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
