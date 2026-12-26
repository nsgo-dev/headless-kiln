package clitests4

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestRenderShadowCatcher(t *testing.T) {
	dir := t.TempDir()

	// Usage validation.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"without-transparent", []string{"render", clitest1.SpinScene, "-shadow-catcher", "-o", filepath.Join(dir, "bad1.png")}},
		{"opacity-without-flag", []string{"render", clitest1.SpinScene, "-transparent", "-shadow-catcher-opacity", "0.5", "-o", filepath.Join(dir, "bad2.png")}},
		{"opacity-zero", []string{"render", clitest1.SpinScene, "-transparent", "-shadow-catcher", "-shadow-catcher-opacity", "0", "-o", filepath.Join(dir, "bad3.png")}},
		{"opacity-gt-one", []string{"render", clitest1.SpinScene, "-transparent", "-shadow-catcher", "-shadow-catcher-opacity", "1.5", "-o", filepath.Join(dir, "bad4.png")}},
	} {
		if code, _, _ := clitest1.RunCapture(t, tc.args...); code != clicore.ExitUsage {
			t.Errorf("%s: want exit %d, got %d", tc.name, clicore.ExitUsage, code)
		}
	}

	// Render -fast -transparent with and without -shadow-catcher.
	plainPath := filepath.Join(dir, "fast-plain.png")
	scPath1 := filepath.Join(dir, "fast-sc1.png")
	scPath2 := filepath.Join(dir, "fast-sc2.png")
	var dPlain, dSC1, dSC2 climesh.RenderResult
	for _, tc := range []struct {
		args []string
		dst  *climesh.RenderResult
	}{
		{[]string{"render", clitest1.SpinScene, "-fast", "-hide", "ground", "-size", "64x48", "-transparent", "-o", plainPath, "-json"}, &dPlain},
		{[]string{"render", clitest1.SpinScene, "-fast", "-hide", "ground", "-size", "64x48", "-transparent", "-shadow-catcher", "-shadow-catcher-opacity", "0.75", "-o", scPath1, "-json"}, &dSC1},
		{[]string{"render", clitest1.SpinScene, "-fast", "-hide", "ground", "-size", "64x48", "-transparent", "-shadow-catcher", "-shadow-catcher-opacity", "0.75", "-o", scPath2, "-json"}, &dSC2},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("args %v: exit %d, stderr=%s", tc.args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if !dSC1.ShadowCatcher {
		t.Error("expected ShadowCatcher=true in JSON output")
	}
	if dSC1.PixelSHA256 != dSC2.PixelSHA256 {
		t.Error("expected deterministic -shadow-catcher output")
	}
	if dSC1.PixelSHA256 == dPlain.PixelSHA256 {
		t.Error("expected -shadow-catcher output to differ from plain transparent render")
	}

	// Verify -bg-color also works with -shadow-catcher.
	var dBG climesh.RenderResult
	code, stdout, stderr := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-fast", "-size", "48x36", "-bg-color", "#f0f0f0", "-shadow-catcher", "-o", filepath.Join(dir, "bg-sc.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-bg-color -shadow-catcher: exit %d, stderr=%s", code, stderr)
	}
	clitest1.DecodeOne(t, stdout, &dBG)
	if !dBG.ShadowCatcher {
		t.Error("expected ShadowCatcher=true with -bg-color")
	}
}

func TestRenderClampRadiance(t *testing.T) {
	dir := t.TempDir()

	if code, _, _ := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-clamp-radiance", "5", "-o", filepath.Join(dir, "bad1.png")); code != clicore.ExitUsage {
		t.Errorf("-clamp-radiance without pathtrace: want exit %d, got %d", clicore.ExitUsage, code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-renderer", "pathtrace", "-clamp-radiance", "-1", "-o", filepath.Join(dir, "bad2.png")); code != clicore.ExitUsage {
		t.Errorf("negative -clamp-radiance: want exit %d, got %d", clicore.ExitUsage, code)
	}

	var d1, d2 climesh.RenderResult
	for _, tc := range []struct {
		out string
		dst *climesh.RenderResult
	}{
		{filepath.Join(dir, "pt1.png"), &d1},
		{filepath.Join(dir, "pt2.png"), &d2},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-renderer", "pathtrace", "-spp", "2", "-bounces", "1", "-size", "32x18", "-clamp-radiance", "2.5", "-o", tc.out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("pathtrace -clamp-radiance: exit %d, stderr=%s", code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if d1.ClampRadiance != 2.5 {
		t.Errorf("ClampRadiance = %v, want 2.5", d1.ClampRadiance)
	}
	if d1.PixelSHA256 != d2.PixelSHA256 {
		t.Error("expected deterministic pathtrace -clamp-radiance output")
	}
}

func TestRenderCustomMatCap(t *testing.T) {
	dir := t.TempDir()
	mcPath := filepath.Join(dir, "CustomSphereMatCap.PNG")
	mc := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			mc.SetNRGBA(x, y, color.NRGBA{R: 30, G: uint8(180 + x*4), B: uint8(120 + y*6), A: 255})
		}
	}
	f, err := os.Create(mcPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, mc); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	if code, _, _ := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-shading", "matcap", "-matcap", filepath.Join(dir, "nope.png"), "-o", filepath.Join(dir, "bad.png")); code != clicore.ExitFailed {
		t.Errorf("missing custom matcap: want exit %d, got %d", clicore.ExitFailed, code)
	}
	if code, _, _ := clitest1.RunCapture(t, "render", clitest1.SpinScene, "-shading", "matcap", "-matcap", "cley", "-o", filepath.Join(dir, "bad.png")); code != clicore.ExitUsage {
		t.Errorf("mistyped matcap preset: want exit %d, got %d", clicore.ExitUsage, code)
	}

	var dClay, dCustom1, dCustom2, dFast climesh.RenderResult
	for _, tc := range []struct {
		args []string
		dst  *climesh.RenderResult
	}{
		{[]string{"render", clitest1.SpinScene, "-size", "32x18", "-shading", "matcap", "-matcap", "clay", "-o", filepath.Join(dir, "clay.png"), "-json"}, &dClay},
		{[]string{"render", clitest1.SpinScene, "-size", "32x18", "-shading", "matcap", "-matcap", mcPath, "-o", filepath.Join(dir, "custom1.png"), "-json"}, &dCustom1},
		{[]string{"render", clitest1.SpinScene, "-size", "32x18", "-shading", "matcap", "-matcap", mcPath, "-o", filepath.Join(dir, "custom2.png"), "-json"}, &dCustom2},
		{[]string{"render", clitest1.SpinScene, "-fast", "-size", "32x18", "-shading", "matcap", "-matcap", mcPath, "-o", filepath.Join(dir, "custom-fast.png"), "-json"}, &dFast},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitOK {
			t.Fatalf("args %v: exit %d, stderr=%s", tc.args, code, stderr)
		}
		clitest1.DecodeOne(t, stdout, tc.dst)
	}
	if dCustom1.PixelSHA256 != dCustom2.PixelSHA256 {
		t.Error("expected deterministic custom matcap output")
	}
	if dCustom1.PixelSHA256 == dClay.PixelSHA256 {
		t.Error("expected custom matcap output to differ from clay preset")
	}
	if dFast.PixelSHA256 == "" {
		t.Error("expected non-empty hash for -fast custom matcap")
	}
}
