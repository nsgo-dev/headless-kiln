package texpa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexParquetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "versailles_albedo.png")
	outHeight := filepath.Join(dir, "versailles_height.png")
	outRough := filepath.Join(dir, "versailles_roughness.png")
	outMask := filepath.Join(dir, "versailles_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "parquet",
		"-width", "64",
		"-height", "64",
		"-pattern", "versailles",
		"-mode", "albedo",
		"-scale", "2",
		"-gap", "0.02",
		"-gloss", "0.75",
		"-color1", "#C48F55",
		"-color2", "#5A361F",
		"-gap-color", "#1E120A",
		"-seed", "42",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex parquet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpqtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outAlbedo ||
		doc.HeightOutput != outHeight || doc.RoughOutput != outRough || doc.MaskOutput != outMask ||
		doc.Width != 64 || doc.Height != 64 || doc.Pattern != "versailles" || doc.Mode != "albedo" ||
		doc.Scale != 2 || doc.Seed != 42 || doc.Color1 != "#C48F55" || doc.Color2 != "#5A361F" ||
		doc.GapColor != "#1E120A" || doc.SeamCoverage <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 64 {
			t.Fatalf("unexpected image size for %s: %v", p, got.Bounds())
		}
	}

	// Plain text mode with herringbone roughness and custom gloss.
	outTextPNG := filepath.Join(dir, "herringbone_rough.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "parquet",
		"-width", "48",
		"-height", "48",
		"-pattern", "herringbone",
		"-mode", "roughness",
		"-gloss", "0.25",
		"-o", outTextPNG,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex parquet text mode exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outTextPNG) || !strings.Contains(outText, "pattern=herringbone") ||
		!strings.Contains(outText, "mode=roughness") || !strings.Contains(outText, "gloss=0.25") {
		t.Fatalf("unexpected text output: %q", outText)
	}
}

func TestTexParquetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "parquet"},
		{"gen", "tex", "parquet", "extra-arg", "-o", outPath},
		{"gen", "tex", "parquet", "-width", "8", "-o", outPath},
		{"gen", "tex", "parquet", "-width", "5000", "-o", outPath},
		{"gen", "tex", "parquet", "-height", "4", "-o", outPath},
		{"gen", "tex", "parquet", "-height", "4097", "-o", outPath},
		{"gen", "tex", "parquet", "-pattern", "unknown", "-o", outPath},
		{"gen", "tex", "parquet", "-mode", "normal", "-o", outPath},
		{"gen", "tex", "parquet", "-scale", "0", "-o", outPath},
		{"gen", "tex", "parquet", "-scale", "64", "-o", outPath},
		{"gen", "tex", "parquet", "-gap", "0.001", "-o", outPath},
		{"gen", "tex", "parquet", "-gap", "0.2", "-o", outPath},
		{"gen", "tex", "parquet", "-gloss", "-0.1", "-o", outPath},
		{"gen", "tex", "parquet", "-gloss", "1.2", "-o", outPath},
		{"gen", "tex", "parquet", "-color1", "invalid", "-o", outPath},
		{"gen", "tex", "parquet", "-color2", "#1234", "-o", outPath},
		{"gen", "tex", "parquet", "-gap-color", "#GGGGGG", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json returns a failure JSON envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "parquet", "-pattern", "bad", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage with -json, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid JSON error document, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
