package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWarningCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "hazard_albedo.png")
	outRough := filepath.Join(dir, "hazard_rough.png")
	outMetal := filepath.Join(dir, "hazard_metal.png")
	outMask := filepath.Join(dir, "hazard_mask.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "warning",
		"-width", "64",
		"-height", "64",
		"-style", "stripes",
		"-mode", "albedo",
		"-stripes", "6",
		"-wear", "0.45",
		"-color1", "#f2b705",
		"-color2", "#1c1e21",
		"-seed", "17",
		"-o", outAlbedo,
		"-out-roughness", outRough,
		"-out-metallic", outMetal,
		"-out-mask", outMask,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex warning exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twrnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "stripes" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 64 || doc.Stripes != 6 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.OutRoughness != outRough || doc.OutMetallic != outMetal || doc.OutMask != outMask {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}
	if doc.WearFraction <= 0 || doc.MaskCoverage <= 0 {
		t.Fatalf("expected positive wear and mask coverage: %+v", doc)
	}

	for _, p := range []string{outAlbedo, outRough, outMetal, outMask} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}

	// Text output mode with airlock style.
	outAirlock := filepath.Join(dir, "airlock.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "warning",
		"-width", "48",
		"-height", "48",
		"-style", "airlock",
		"-mode", "albedo",
		"-o", outAirlock,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex warning airlock exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAirlock) || !strings.Contains(stdout.String(), "style=airlock") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexWarningCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "warning"},
		{"gen", "tex", "warning", "extra-arg", "-o", out},
		{"gen", "tex", "warning", "-style", "invalid", "-o", out},
		{"gen", "tex", "warning", "-mode", "invalid", "-o", out},
		{"gen", "tex", "warning", "-width", "0", "-o", out},
		{"gen", "tex", "warning", "-height", "-8", "-o", out},
		{"gen", "tex", "warning", "-stripes", "1", "-o", out},
		{"gen", "tex", "warning", "-stripes", "30", "-o", out},
		{"gen", "tex", "warning", "-wear", "-0.1", "-o", out},
		{"gen", "tex", "warning", "-wear", "1.5", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
