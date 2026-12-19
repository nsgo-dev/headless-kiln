package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestHDREXRFormatsCLI(t *testing.T) {
	dir := t.TempDir()
	// Bright scene producing radiance > 1.0 in linear HDR.
	clitest2.WriteFile(t, filepath.Join(dir, "glow.material.yaml"), `type: material
version: 1
baseColor: '#ffffff'
emissive: '#ffffff'
roughness: 0.9
`)
	hdrScene := filepath.Join(dir, "bright.scene.yaml")
	clitest2.WriteFile(t, hdrScene, `version: 4
name: Bright
layers:
  - name: main
    objects:
      - id: cam
        "y": 0.5
        posZ: 3
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.3
        light:
          kind: directional
          intensity: 10
      - id: lamp
        "y": 0.5
        mesh: box
        material: glow.material.yaml
`)

	// -transparent with -format hdr is refused.
	if code, _, _ := clitest1.RunCapture(t, "render", hdrScene, "-format", "hdr", "-transparent", "-size", "16x9", "-o", filepath.Join(t.TempDir(), "a.hdr")); code != clicore.ExitUsage {
		t.Errorf("-format hdr -transparent: exit %d, want ExitUsage", code)
	}

	// Render -format hdr and decode with render3d.DecodeHDR, confirming radiance > 1.0 is preserved.
	hdrOut := filepath.Join(t.TempDir(), "bright.hdr")
	code, stHDR, stderr := clitest1.RunCapture(t, "render", hdrScene, "-format", "hdr", "-size", "32x18", "-o", hdrOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -format hdr: exit %d, stderr=%s", code, stderr)
	}
	var docHDR climesh.RenderResult
	clitest1.DecodeOne(t, stHDR, &docHDR)
	if docHDR.Format != "hdr" || docHDR.PixelSHA256 == "" {
		t.Errorf("docHDR = %+v", docHDR)
	}
	hdrBytes, err := os.ReadFile(hdrOut)
	if err != nil {
		t.Fatal(err)
	}
	hdrImg, err := render3d.DecodeHDR(bytes.NewReader(hdrBytes))
	if err != nil {
		t.Fatalf("DecodeHDR: %v", err)
	}
	maxHDR := float32(0)
	for _, px := range hdrImg.RGB {
		if px[0] > maxHDR {
			maxHDR = px[0]
		}
	}
	if maxHDR <= 1.5 {
		t.Errorf("HDR max R = %g, want > 1.5 (unclamped HDR radiance)", maxHDR)
	}

	// Render -format exr -transparent and decode with media.DecodeEXR, confirming both radiance > 1.0 and alpha 0 background.
	exrOut := filepath.Join(t.TempDir(), "bright.exr")
	code, stEXR, stderr := clitest1.RunCapture(t, "render", hdrScene, "-format", "exr", "-transparent", "-size", "32x18", "-o", exrOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render -format exr -transparent: exit %d, stderr=%s", code, stderr)
	}
	var docEXR climesh.RenderResult
	clitest1.DecodeOne(t, stEXR, &docEXR)
	if docEXR.Format != "exr" || !docEXR.Transparent {
		t.Errorf("docEXR = %+v", docEXR)
	}
	exrBytes, err := os.ReadFile(exrOut)
	if err != nil {
		t.Fatal(err)
	}
	exrImg, err := mediaexr.DecodeEXR(bytes.NewReader(exrBytes))
	if err != nil {
		t.Fatalf("DecodeEXR: %v", err)
	}
	if cornerA := exrImg.At(0, 0)[3]; cornerA != 0 {
		t.Errorf("transparent EXR corner alpha = %g, want 0", cornerA)
	}
	maxEXR := float32(0)
	for y := range exrImg.Height {
		for x := range exrImg.Width {
			if r := exrImg.At(x, y)[0]; r > maxEXR {
				maxEXR = r
			}
		}
	}
	if maxEXR <= 1.5 {
		t.Errorf("EXR max R = %g, want > 1.5", maxEXR)
	}

	// Panorama 360 HDR output.
	panoOut := filepath.Join(t.TempDir(), "pano.hdr")
	if code, _, stderr := clitest1.RunCapture(t, "render", hdrScene, "-panorama", "equirect", "-format", "hdr", "-size", "32x16", "-o", panoOut); code != clicore.ExitOK {
		t.Fatalf("panorama hdr: exit %d, stderr=%s", code, stderr)
	}
	if pBytes, err := os.ReadFile(panoOut); err != nil {
		t.Fatal(err)
	} else if _, err := render3d.DecodeHDR(bytes.NewReader(pBytes)); err != nil {
		t.Fatalf("DecodeHDR(pano): %v", err)
	}

	// Pathtrace EXR output.
	ptOut := filepath.Join(t.TempDir(), "pt.exr")
	if code, _, stderr := clitest1.RunCapture(t, "render", hdrScene, "-renderer", "pathtrace", "-spp", "2", "-bounces", "0", "-format", "exr", "-size", "24x16", "-o", ptOut); code != clicore.ExitOK {
		t.Fatalf("pathtrace exr: exit %d, stderr=%s", code, stderr)
	}
	if ptBytes, err := os.ReadFile(ptOut); err != nil {
		t.Fatal(err)
	} else if _, err := mediaexr.DecodeEXR(bytes.NewReader(ptBytes)); err != nil {
		t.Fatalf("DecodeEXR(pt): %v", err)
	}

	// frames -format exr -gif succeeds; -format exr -mp4 is refused.
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	spinCut := filepath.Join("testdata", "spin.cutscene.yaml")
	if code, _, _ := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-format", "exr", "-mp4", "-o", t.TempDir()); code != clicore.ExitUsage {
		t.Errorf("frames -format exr -mp4: exit %d, want ExitUsage", code)
	}
	fdir := t.TempDir()
	if code, _, stderr := clitest1.RunCapture(t, "frames", spinScene, "-anim", spinCut, "-fps", "4", "-format", "exr", "-gif", "-size", "32x18", "-o", fdir); code != clicore.ExitOK {
		t.Fatalf("frames -format exr -gif: exit %d, stderr=%s", code, stderr)
	}
	mdata, err := os.ReadFile(filepath.Join(fdir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var man mediacore.Manifest
	if err := json.Unmarshal(mdata, &man); err != nil {
		t.Fatal(err)
	}
	if man.Format != "exr" || man.GIF == "" || len(man.Rendered) == 0 || filepath.Ext(man.Rendered[0].File) != ".exr" {
		t.Errorf("frames exr manifest = %+v", man)
	}
}

// FFmpeg's ZIP16 encoder wrote the FLOAT RGB fixture with one full chunk and a final single row.
func TestScopesCompressedEXR(t *testing.T) {
	path := filepath.Join("testdata", "scopes-zip.exr")
	code, stdout, stderr := clitest1.RunCapture(t, "scopes", path, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("scopes exit %d: %s", code, stderr)
	}
	var got clitintmask.ScopesResult
	clitest1.DecodeOne(t, stdout, &got)
	const want = 0.2126*2 + 0.7152*0.5 + 0.0722*0.5
	if !got.Linear || got.Width != 16 || got.Height != 17 || got.MeanLuma != want || got.MaxRadiance != 2 || got.ClippedHighPct != 100 {
		t.Fatalf("expected 16x17 linear RGB (2, 0.5, 0.5), got %+v", got.ScopesReport)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	truncated := filepath.Join(t.TempDir(), "truncated.exr")
	if err := os.WriteFile(truncated, data[:len(data)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := clitest1.RunCapture(t, "scopes", truncated, "-json"); code == clicore.ExitOK {
		t.Fatal("scopes accepted a truncated final chunk")
	}
}
