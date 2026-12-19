package texsp

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSpec2MetalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "gold.png")
	specPath := filepath.Join(dir, "gold_spec.png")
	glossPath := filepath.Join(dir, "gold_gloss.png")
	outDir := filepath.Join(dir, "out_json")

	clikittest.WriteNRGBA(t, diffPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 255}))
	clikittest.WriteNRGBA(t, specPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 255, G: 215, B: 100, A: 255}))
	clikittest.WriteNRGBA(t, glossPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 204, G: 204, B: 204, A: 255}))

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texspec2metal",
		"-diffuse", diffPath,
		"-specular", specPath,
		"-gloss", glossPath,
		"-out-dir", outDir,
		"-pack-orm",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texspec2metal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ts2mResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texspec2metal" || doc.Width != 8 || doc.Height != 8 ||
		!doc.UsedGlossImage || doc.UsedSpecAlpha || !doc.PackORM || len(doc.Files) != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanMetallic < 0.99 || math.Abs(doc.MeanRoughness-0.2) > 0.01 || doc.MetallicFraction != 1.0 {
		t.Fatalf("unexpected stats: metallic=%v roughness=%v frac=%v", doc.MeanMetallic, doc.MeanRoughness, doc.MetallicFraction)
	}

	bc := clikittest.ReadNRGBA(t, filepath.Join(outDir, "gold_basecolor.png")).NRGBAAt(2, 2)
	if math.Abs(float64(bc.R)-255) > 2 || math.Abs(float64(bc.G)-215) > 2 || math.Abs(float64(bc.B)-100) > 2 {
		t.Fatalf("basecolor = %+v, want ~gold", bc)
	}
	orm := clikittest.ReadNRGBA(t, filepath.Join(outDir, "gold_orm.png")).NRGBAAt(2, 2)
	if orm.R != 255 || math.Abs(float64(orm.G)-51) > 1 || orm.B < 253 || orm.A != 255 {
		t.Fatalf("orm = %+v, want (255, ~51, ~255, 255)", orm)
	}

	// Plain text output using specular alpha for gloss and custom prefix.
	plainDir := filepath.Join(dir, "out_plain")
	redDiff := filepath.Join(dir, "paint_diff.png")
	redSpec := filepath.Join(dir, "paint_spec.png")
	clikittest.WriteNRGBA(t, redDiff, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 220, G: 20, B: 20, A: 255}))
	clikittest.WriteNRGBA(t, redSpec, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 59, G: 59, B: 59, A: 204}))

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texspec2metal",
		"-diffuse", redDiff,
		"-specular", redSpec,
		"-out-dir", plainDir,
		"-prefix", "paint",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texspec2metal plain exit %d, stderr=%s", code, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "wrote=3") ||
		!strings.Contains(text, "paint_basecolor.png") ||
		!strings.Contains(text, "paint_metallic.png") ||
		!strings.Contains(text, "paint_roughness.png") {
		t.Fatalf("unexpected plain output: %q", text)
	}
}

func TestTexSpec2MetalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	diffPath := filepath.Join(dir, "d.png")
	specPath := filepath.Join(dir, "s.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, diffPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 100, G: 100, B: 100, A: 255}))
	clikittest.WriteNRGBA(t, specPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 59, G: 59, B: 59, A: 255}))

	cases := [][]string{
		{"texspec2metal"},
		{"texspec2metal", "-diffuse", diffPath, "-out-dir", outDir},
		{"texspec2metal", "-specular", specPath, "-out-dir", outDir},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath, "-out-dir", outDir, "extra.png"},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath, "-out-dir", outDir, "-f0", "0"},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath, "-out-dir", outDir, "-f0", "1.0"},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath, "-out-dir", outDir, "-default-gloss", "1.5"},
		{"texspec2metal", "-diffuse", diffPath, "-specular", specPath, "-out-dir", outDir, "-prefix", "../bad"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
