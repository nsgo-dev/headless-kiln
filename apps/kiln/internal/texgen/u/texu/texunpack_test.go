package texu

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexUnpackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall_orm.png")
	outDir := filepath.Join(dir, "out_orm")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 40, G: 120, B: 200, A: 255}))

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texunpack",
		"-in", inPath,
		"-out-dir", outDir,
		"-preset", "orm",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texunpack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tunpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texunpack" || doc.Width != 8 || doc.Height != 8 ||
		doc.Preset != "orm" || doc.WrittenCount != 3 || len(doc.Channels) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	aoImg := clikittest.ReadNRGBA(t, filepath.Join(outDir, "wall_orm_ao.png"))
	if got := aoImg.NRGBAAt(2, 2); got != (color.NRGBA{R: 40, G: 40, B: 40, A: 255}) {
		t.Fatalf("ao pixel = %+v, want 40", got)
	}
	roughImg := clikittest.ReadNRGBA(t, filepath.Join(outDir, "wall_orm_roughness.png"))
	if got := roughImg.NRGBAAt(2, 2); got != (color.NRGBA{R: 120, G: 120, B: 120, A: 255}) {
		t.Fatalf("roughness pixel = %+v, want 120", got)
	}
	metalImg := clikittest.ReadNRGBA(t, filepath.Join(outDir, "wall_orm_metallic.png"))
	if got := metalImg.NRGBAAt(2, 2); got != (color.NRGBA{R: 200, G: 200, B: 200, A: 255}) {
		t.Fatalf("metallic pixel = %+v, want 200", got)
	}

	// Plain text output with unity-mask preset, custom prefix, and alpha inversion.
	maskDir := filepath.Join(dir, "out_mask")
	maskIn := filepath.Join(dir, "metal_mask.png")
	clikittest.WriteNRGBA(t, maskIn, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, G: 180, B: 60, A: 200}))
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texunpack",
		"-in", maskIn,
		"-out-dir", maskDir,
		"-preset", "unity-mask",
		"-prefix", "armor",
		"-invert-channels", "a",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texunpack text exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, "preset=unity-mask") ||
		!strings.Contains(outText, "wrote=4") ||
		!strings.Contains(outText, "armor_roughness.png") {
		t.Fatalf("unexpected text output: %q", outText)
	}
	invRough := clikittest.ReadNRGBA(t, filepath.Join(maskDir, "armor_roughness.png"))
	if got := invRough.NRGBAAt(0, 0).R; got != 55 {
		t.Fatalf("inverted smoothness->roughness = %d, want 55", got)
	}
}

func TestTexUnpackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 10, G: 20, B: 30, A: 255}))

	cases := [][]string{
		{"texunpack"},
		{"texunpack", "-in", inPath},
		{"texunpack", "-out-dir", outDir},
		{"texunpack", "-in", inPath, "-out-dir", outDir, "extra.png"},
		{"texunpack", "-in", inPath, "-out-dir", outDir, "-preset", "bogus"},
		{"texunpack", "-in", inPath, "-out-dir", outDir, "-channels", "xyz"},
		{"texunpack", "-in", inPath, "-out-dir", outDir, "-invert-channels", "q"},
		{"texunpack", "-in", inPath, "-out-dir", outDir, "-prefix", "../bad"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
