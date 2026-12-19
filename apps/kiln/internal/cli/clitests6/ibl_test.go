package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestIBLCommandSkyPreset(t *testing.T) {
	dir := t.TempDir()
	irrPath := filepath.Join(dir, "irradiance.hdr")
	prefDir := filepath.Join(dir, "prefilter")
	lutPath := filepath.Join(dir, "brdf_lut.png")

	code, stdout, stderr := clitest1.RunCapture(t,
		"ibl",
		"-sky-preset", "noon",
		"-sky-size", "64x32",
		"-irradiance", irrPath,
		"-irradiance-size", "32x16",
		"-prefilter-dir", prefDir,
		"-mips", "4",
		"-prefilter-size", "32x16",
		"-samples", "32",
		"-brdf-lut", lutPath,
		"-lut-size", "32",
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln ibl -sky-preset failed (%d): %s", code, stderr)
	}

	var doc clirestored.IblResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal ibl json: %v\nstdout: %s", err, stdout)
	}
	if !doc.OK || doc.Command != "ibl" || doc.SkyPreset != "noon" {
		t.Fatalf("unexpected ibl json header: %+v", doc)
	}
	if len(doc.SH9) != 9 || doc.SH9[0][0] <= 0 || doc.SH9[0][1] <= 0 || doc.SH9[0][2] <= 0 {
		t.Fatalf("expected 9 positive DC SH9 coefficients, got %+v", doc.SH9)
	}
	if doc.IrradianceFile != irrPath || doc.IrradianceHash == "" {
		t.Fatalf("unexpected irradiance metadata: %+v", doc)
	}
	if doc.PrefilterDir != prefDir || len(doc.PrefilterMips) != 4 {
		t.Fatalf("expected 4 prefilter mips, got %d", len(doc.PrefilterMips))
	}
	if doc.BRDFLUTFile != lutPath || doc.BRDFLUTSize != 32 || doc.BRDFLUTHash == "" {
		t.Fatalf("unexpected brdf lut metadata: %+v", doc)
	}

	// Verify irradiance .hdr decodes with expected dimensions.
	irrData, err := os.ReadFile(irrPath)
	if err != nil {
		t.Fatalf("read irradiance.hdr: %v", err)
	}
	irrHDR, err := render3d.DecodeHDR(bytes.NewReader(irrData))
	if err != nil {
		t.Fatalf("DecodeHDR(irradiance): %v", err)
	}
	if irrHDR.Width != 32 || irrHDR.Height != 16 {
		t.Fatalf("irradiance HDR size = %dx%d, want 32x16", irrHDR.Width, irrHDR.Height)
	}

	// Verify each prefilter mip file decodes with halved dimensions.
	wantSizes := [][2]int{{32, 16}, {16, 8}, {8, 4}, {4, 2}}
	for i, m := range doc.PrefilterMips {
		if m.Level != i || m.Width != wantSizes[i][0] || m.Height != wantSizes[i][1] || m.PixelHash == "" {
			t.Fatalf("unexpected mip[%d]: %+v", i, m)
		}
		mipData, err := os.ReadFile(m.File)
		if err != nil {
			t.Fatalf("read mip %d: %v", i, err)
		}
		mipHDR, err := render3d.DecodeHDR(bytes.NewReader(mipData))
		if err != nil {
			t.Fatalf("DecodeHDR(mip %d): %v", i, err)
		}
		if mipHDR.Width != wantSizes[i][0] || mipHDR.Height != wantSizes[i][1] {
			t.Fatalf("decoded mip %d size = %dx%d, want %dx%d", i, mipHDR.Width, mipHDR.Height, wantSizes[i][0], wantSizes[i][1])
		}
	}

	// Verify BRDF LUT PNG decodes to 32x32.
	f, err := os.Open(lutPath)
	if err != nil {
		t.Fatalf("open brdf_lut.png: %v", err)
	}
	defer f.Close()
	lutIm, err := png.Decode(f)
	if err != nil {
		t.Fatalf("png.Decode(brdf_lut): %v", err)
	}
	if lutIm.Bounds().Dx() != 32 || lutIm.Bounds().Dy() != 32 {
		t.Fatalf("brdf_lut bounds = %v, want 32x32", lutIm.Bounds())
	}
}

func TestIBLCommandFromHDRAndEXR(t *testing.T) {
	dir := t.TempDir()
	hdrSky := filepath.Join(dir, "sunset.hdr")
	exrSky := filepath.Join(dir, "sunset.exr")

	if code, _, stderr := clitest1.RunCapture(t, "sky", "-preset", "sunset", "-size", "64x32", "-o", hdrSky); code != clicore.ExitOK {
		t.Fatalf("kiln sky hdr failed (%d): %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "sky", "-preset", "sunset", "-size", "64x32", "-o", exrSky); code != clicore.ExitOK {
		t.Fatalf("kiln sky exr failed (%d): %s", code, stderr)
	}

	// Bake from .hdr input with PNG irradiance output.
	irrPNG := filepath.Join(dir, "irr.png")
	code, stdout, stderr := clitest1.RunCapture(t, "ibl", hdrSky, "-irradiance", irrPNG, "-irradiance-size", "32x16", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln ibl hdr failed (%d): %s", code, stderr)
	}
	var hdrDoc clirestored.IblResult
	if err := json.Unmarshal([]byte(stdout), &hdrDoc); err != nil {
		t.Fatalf("unmarshal hdr ibl json: %v", err)
	}
	if !hdrDoc.OK || hdrDoc.Source != hdrSky || len(hdrDoc.SH9) != 9 {
		t.Fatalf("unexpected hdr ibl result: %+v", hdrDoc)
	}

	// Bake from .exr input with EXR prefilter mips and EXR BRDF LUT.
	exrPrefDir := filepath.Join(dir, "exr_mips")
	exrLUT := filepath.Join(dir, "brdf.exr")
	code, stdout, stderr = clitest1.RunCapture(t,
		"ibl", exrSky,
		"-prefilter-dir", exrPrefDir,
		"-prefilter-format", "exr",
		"-mips", "3",
		"-prefilter-size", "32x16",
		"-samples", "16",
		"-brdf-lut", exrLUT,
		"-lut-size", "32",
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln ibl exr failed (%d): %s", code, stderr)
	}
	var exrDoc clirestored.IblResult
	if err := json.Unmarshal([]byte(stdout), &exrDoc); err != nil {
		t.Fatalf("unmarshal exr ibl json: %v", err)
	}
	if !exrDoc.OK || exrDoc.Source != exrSky || len(exrDoc.SH9) != 9 || len(exrDoc.PrefilterMips) != 3 {
		t.Fatalf("unexpected exr ibl result: %+v", exrDoc)
	}

	// SH9 DC from .hdr and .exr of the same Nishita sky should closely match.
	for c := range 3 {
		if math.Abs(float64(hdrDoc.SH9[0][c]-exrDoc.SH9[0][c])) > 0.15 {
			t.Errorf("SH9[0][%d] mismatch between HDR (%v) and EXR (%v)", c, hdrDoc.SH9[0][c], exrDoc.SH9[0][c])
		}
	}

	// Verify EXR BRDF LUT decodes cleanly.
	lutBytes, err := os.ReadFile(exrLUT)
	if err != nil {
		t.Fatalf("read brdf.exr: %v", err)
	}
	decodedLUT, err := mediaexr.DecodeEXR(bytes.NewReader(lutBytes))
	if err != nil {
		t.Fatalf("DecodeEXR(brdf.exr): %v", err)
	}
	if decodedLUT.Width != 32 || decodedLUT.Height != 32 {
		t.Fatalf("decoded brdf.exr size = %dx%d, want 32x32", decodedLUT.Width, decodedLUT.Height)
	}
}

func TestIBLCommandStandaloneLUTAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	lutPath := filepath.Join(dir, "lut.png")
	code, stdout, stderr := clitest1.RunCapture(t, "ibl", "-brdf-lut", lutPath, "-lut-size", "16", "-samples", "16")
	if code != clicore.ExitOK {
		t.Fatalf("standalone brdf-lut failed (%d): %s", code, stderr)
	}
	if stdout == "" {
		t.Fatalf("expected plain text summary on stdout")
	}
}

func TestIBLCommandUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"ibl"}, // missing input, -sky-preset, or -brdf-lut
		{"ibl", filepath.Join(dir, "a.hdr"), "-sky-preset", "noon"}, // mutually exclusive
		{"ibl", "-sky-preset", "invalid"},
		{"ibl", "-sky-preset", "noon", "-irradiance", filepath.Join(dir, "irr.jpg")},
		{"ibl", "-brdf-lut", filepath.Join(dir, "lut.hdr")},
		{"ibl", "-sky-preset", "noon", "-mips", "0"},
		{"ibl", "-sky-preset", "noon", "-samples", "0"},
		{"ibl", "-brdf-lut", filepath.Join(dir, "lut.png"), "-lut-size", "8"},
		{"ibl", "-irradiance", filepath.Join(dir, "irr.hdr")}, // needs env
		{"ibl", "a.hdr", "b.hdr"},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Errorf("kiln %v exited %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
