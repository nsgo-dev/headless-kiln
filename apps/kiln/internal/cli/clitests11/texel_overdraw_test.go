package clitests11

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestTexelDensityCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()
	outDefault := filepath.Join(dir, "td_default.png")
	outCustom := filepath.Join(dir, "td_custom.png")

	code, stdout, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-shading", "texel-density", "-o", outDefault, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texel-density default: exit %d, stderr=%s", code, stderr)
	}
	var docDefault climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docDefault)
	if docDefault.Shading != "texel-density" {
		t.Errorf("shading = %q, want texel-density", docDefault.Shading)
	}
	if docDefault.TexelDensity == nil {
		t.Fatalf("expected texelDensity stats in JSON output, got nil")
	}
	if docDefault.Overdraw != nil {
		t.Errorf("unexpected overdraw stats in texel-density JSON: %+v", docDefault.Overdraw)
	}
	td := docDefault.TexelDensity
	pctSum := td.UnderBudgetPct + td.OnTargetPct + td.OverBudgetPct
	if pctSum < 99.9 || pctSum > 100.1 {
		t.Errorf("budget percentages should sum to 100, got %+v (sum=%v)", td, pctSum)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-shading", "texel-density", "-target-td", "1024", "-td-tex-size", "2048", "-o", outCustom, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texel-density custom: exit %d, stderr=%s", code, stderr)
	}
	var docCustom climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &docCustom)
	if docCustom.TexelDensity == nil {
		t.Fatalf("expected texelDensity stats for custom flags")
	}
	if docDefault.PixelSHA256 == "" || docCustom.PixelSHA256 == "" {
		t.Errorf("expected non-empty pixelSha256")
	}

	// Flag validation errors.
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-target-td", "256", "-o", filepath.Join(dir, "bad1.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-target-td needs -shading texel-density") {
		t.Errorf("expected usage error for -target-td without -shading texel-density, got code=%d stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-td-tex-size", "512", "-o", filepath.Join(dir, "bad2.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-td-tex-size needs -shading texel-density") {
		t.Errorf("expected usage error for -td-tex-size without -shading texel-density, got code=%d stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-shading", "texel-density", "-target-td", "-10", "-o", filepath.Join(dir, "bad3.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-target-td must be positive") {
		t.Errorf("expected usage error for negative -target-td, got code=%d stderr=%s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "32x18", "-shading", "texel-density", "-td-tex-size", "0", "-o", filepath.Join(dir, "bad4.png")); code != clicore.ExitUsage || !strings.Contains(stderr, "-td-tex-size must be positive") {
		t.Errorf("expected usage error for zero -td-tex-size, got code=%d stderr=%s", code, stderr)
	}
}

func TestOverdrawCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	out := filepath.Join(t.TempDir(), "overdraw.png")

	code, stdout, stderr := clitest1.RunCapture(t, "render", spinScene, "-size", "48x27", "-shading", "overdraw", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("overdraw: exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Shading != "overdraw" {
		t.Errorf("shading = %q, want overdraw", doc.Shading)
	}
	if doc.Overdraw == nil {
		t.Fatalf("expected overdraw stats in JSON output, got nil")
	}
	if doc.TexelDensity != nil {
		t.Errorf("unexpected texelDensity stats in overdraw JSON: %+v", doc.TexelDensity)
	}
	if doc.Overdraw.MaxOverdraw < 1 || doc.Overdraw.MeanOverdraw < 1.0 {
		t.Errorf("expected overdraw >= 1 on visible geometry, got %+v", doc.Overdraw)
	}
	im := clitest2.DecodePNGFile(t, out)
	nonBlack := 0
	for y := range im.Bounds().Dy() {
		for x := range im.Bounds().Dx() {
			c := im.RGBAAt(x, y)
			if c.R > 0 || c.G > 0 || c.B > 0 {
				nonBlack++
			}
		}
	}
	if nonBlack == 0 {
		t.Errorf("overdraw image is completely black")
	}
}
