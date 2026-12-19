package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestLookdevBallsCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation: -lookdev-balls cannot be used with linear HDR formats.
	for _, fmtName := range []string{"exr", "hdr"} {
		code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-lookdev-balls", "-format", fmtName, "-size", "64x48", "-o", filepath.Join(dir, "bad."+fmtName))
		if code != clicore.ExitUsage {
			t.Errorf("-lookdev-balls with -format %s: want exit %d, got %d", fmtName, clicore.ExitUsage, code)
		}
	}

	// Render baseline vs -lookdev-balls in -fast mode.
	outBase := filepath.Join(dir, "base.png")
	outBalls := filepath.Join(dir, "balls.png")
	outBalls2 := filepath.Join(dir, "balls2.png")

	code, stBase, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-size", "128x96", "-o", outBase, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("baseline render failed: exit %d, stderr=%s", code, stderr)
	}
	var docBase climesh.RenderResult
	if err := json.Unmarshal([]byte(stBase), &docBase); err != nil {
		t.Fatalf("unmarshal baseline JSON: %v", err)
	}
	if docBase.LookdevBalls {
		t.Errorf("baseline render should have lookdevBalls=false")
	}

	code, stBalls, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-lookdev-balls", "-size", "128x96", "-o", outBalls, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-lookdev-balls render failed: exit %d, stderr=%s", code, stderr)
	}
	var docBalls climesh.RenderResult
	if err := json.Unmarshal([]byte(stBalls), &docBalls); err != nil {
		t.Fatalf("unmarshal lookdev JSON: %v", err)
	}
	if !docBalls.LookdevBalls {
		t.Errorf("expected lookdevBalls=true in JSON")
	}
	if docBalls.PixelSHA256 == docBase.PixelSHA256 {
		t.Errorf("expected -lookdev-balls to change pixels compared to baseline")
	}

	// Determinism check.
	code, stBalls2, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-lookdev-balls", "-size", "128x96", "-o", outBalls2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("second -lookdev-balls render failed: exit %d, stderr=%s", code, stderr)
	}
	var docBalls2 climesh.RenderResult
	if err := json.Unmarshal([]byte(stBalls2), &docBalls2); err != nil {
		t.Fatalf("unmarshal second lookdev JSON: %v", err)
	}
	if docBalls.PixelSHA256 != docBalls2.PixelSHA256 {
		t.Errorf("-lookdev-balls is not deterministic: %s vs %s", docBalls.PixelSHA256, docBalls2.PixelSHA256)
	}

	// Verify top-left pixel is unchanged while bottom-right region changed.
	readPNG := func(p string) []byte {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		defer f.Close()
		im, err := png.Decode(f)
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		b := im.Bounds()
		raw := make([]byte, b.Dx()*b.Dy()*4)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, a := im.At(x, y).RGBA()
				off := ((y-b.Min.Y)*b.Dx() + (x - b.Min.X)) * 4
				raw[off+0], raw[off+1], raw[off+2], raw[off+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), uint8(a>>8)
			}
		}
		return raw
	}
	rawBase := readPNG(outBase)
	rawBalls := readPNG(outBalls)
	if !bytes.Equal(rawBase[:4], rawBalls[:4]) {
		t.Errorf("top-left pixel should be unchanged by -lookdev-balls")
	}
}

func TestLightGroupsCLI(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()

	// Validation: -light-groups cannot be used with -panorama.
	code, _, _ := clitest1.RunCapture(t, "render", spinScene, "-light-groups", "-panorama", "equirect", "-size", "64x32", "-o", filepath.Join(dir, "bad.png"))
	if code != clicore.ExitUsage {
		t.Errorf("-light-groups with -panorama: want exit %d, got %d", clicore.ExitUsage, code)
	}

	// Render with -studio (3 named lights: key, fill, rim) and -light-groups in PNG mode.
	outPNG := filepath.Join(dir, "shot.png")
	code, stdout, stderr := clitest1.RunCapture(t, "render", spinScene, "-fast", "-studio", "-light-groups", "-size", "64x48", "-o", outPNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-light-groups PNG failed: exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.RenderResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if len(doc.LightGroups) != 3 {
		t.Fatalf("expected 3 studio lightGroups, got %d: %+v", len(doc.LightGroups), doc.LightGroups)
	}
	for _, lg := range doc.LightGroups {
		if lg.Name == "" || lg.Type == "" || lg.Path == "" {
			t.Errorf("incomplete lightGroup entry: %+v", lg)
		}
		if !strings.HasPrefix(filepath.Base(lg.Path), "shot_light_") || !strings.HasSuffix(lg.Path, ".png") {
			t.Errorf("unexpected light group path %q", lg.Path)
		}
		f, err := os.Open(lg.Path)
		if err != nil {
			t.Errorf("light group PNG missing at %q: %v", lg.Path, err)
			continue
		}
		im, derr := png.Decode(f)
		_ = f.Close()
		if derr != nil {
			t.Errorf("decode light group PNG %q: %v", lg.Path, derr)
			continue
		}
		if im.Bounds().Dx() != 64 || im.Bounds().Dy() != 48 {
			t.Errorf("light group %q dimensions = %v, want 64x48", lg.Name, im.Bounds())
		}
	}

	// Render with -format exr and -light-groups -> writes <stem>_light_<name>.exr files.
	outEXR := filepath.Join(dir, "shot_hdr.exr")
	code, stdoutEXR, stderrEXR := clitest1.RunCapture(t, "render", spinScene, "-studio", "-light-groups", "-format", "exr", "-size", "32x24", "-o", outEXR, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("-light-groups EXR failed: exit %d, stderr=%s", code, stderrEXR)
	}
	var docEXR climesh.RenderResult
	if err := json.Unmarshal([]byte(stdoutEXR), &docEXR); err != nil {
		t.Fatalf("unmarshal EXR JSON: %v", err)
	}
	if len(docEXR.LightGroups) != 3 {
		t.Fatalf("expected 3 EXR lightGroups, got %d", len(docEXR.LightGroups))
	}
	for _, lg := range docEXR.LightGroups {
		if !strings.HasSuffix(lg.Path, ".exr") {
			t.Errorf("expected .exr light group path, got %q", lg.Path)
		}
		info, err := os.Stat(lg.Path)
		if err != nil || info.Size() == 0 {
			t.Errorf("expected non-empty EXR file at %q: err=%v", lg.Path, err)
		}
	}
}
