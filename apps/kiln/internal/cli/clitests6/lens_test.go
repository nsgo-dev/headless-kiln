package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestLensCLIList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"lens", "-list", "-json"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lens -list -json exit %d; stderr:\n%s", code, stderr.String())
	}
	var doc climatops.LensListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal -list json: %v", err)
	}
	if !doc.OK || doc.Command != "lens" || len(doc.Presets) != 10 {
		t.Fatalf("unexpected -list JSON: ok=%v cmd=%q presets=%d", doc.OK, doc.Command, len(doc.Presets))
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"lens", "-list"}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("lens -list exit %d; stderr:\n%s", code, stderr.String())
	}
	for _, name := range mediatrimsheet.ColorLUTPresetNames() {
		if !strings.Contains(stdout.String(), name) {
			t.Errorf("lens -list output missing preset %q", name)
		}
	}
}

func TestLensCLIStripCubeHaldAndAll(t *testing.T) {
	dir := t.TempDir()

	// 1. Strip PNG (N=16 -> 256x16)
	stripPath := filepath.Join(dir, "filmic_strip.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lens",
		"-preset", "filmic",
		"-format", "strip",
		"-lut-size", "16",
		"-o", stripPath,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("strip exit %d; stderr:\n%s", code, stderr.String())
	}
	var stripDoc climatops.LensResult
	if err := json.Unmarshal(stdout.Bytes(), &stripDoc); err != nil {
		t.Fatalf("unmarshal strip json: %v", err)
	}
	if !stripDoc.OK || stripDoc.Width != 256 || stripDoc.Height != 16 || stripDoc.LUTSize != 16 || stripDoc.Entries != 4096 {
		t.Fatalf("unexpected strip JSON: %+v", stripDoc)
	}
	stripImg := decodeLensPNG(t, stripPath)
	if stripImg.Bounds().Dx() != 256 || stripImg.Bounds().Dy() != 16 {
		t.Fatalf("strip PNG bounds = %v, want 256x16", stripImg.Bounds())
	}

	// 2. .cube file (N=16 -> 4096 entries)
	cubePath := filepath.Join(dir, "cyberpunk.cube")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"lens",
		"-preset", "cyberpunk",
		"-format", "cube",
		"-lut-size", "16",
		"-title", "Night City",
		"-o", cubePath,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("cube exit %d; stderr:\n%s", code, stderr.String())
	}
	cubeBytes, err := os.ReadFile(cubePath)
	if err != nil {
		t.Fatalf("read cube: %v", err)
	}
	cubeLines := strings.Split(strings.TrimSpace(string(cubeBytes)), "\n")
	if len(cubeLines) != 4+4096 {
		t.Fatalf("cube line count = %d, want %d", len(cubeLines), 4+4096)
	}
	if !strings.Contains(cubeLines[0], "Night City") || cubeLines[3] != "LUT_3D_SIZE 16" {
		t.Fatalf("unexpected cube header: %v", cubeLines[:4])
	}

	// 3. Hald-CLUT PNG (level 4 -> 64x64)
	haldPath := filepath.Join(dir, "sunset_hald.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"lens",
		"-preset", "warm-sunset",
		"-format", "hald",
		"-hald-level", "4",
		"-o", haldPath,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("hald exit %d; stderr:\n%s", code, stderr.String())
	}
	haldImg := decodeLensPNG(t, haldPath)
	if haldImg.Bounds().Dx() != 64 || haldImg.Bounds().Dy() != 64 {
		t.Fatalf("hald PNG bounds = %v, want 64x64", haldImg.Bounds())
	}

	// 4. All formats into -out-dir
	allDir := filepath.Join(dir, "pack")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"lens",
		"-preset", "horror",
		"-format", "all",
		"-lut-size", "16",
		"-hald-level", "4",
		"-out-dir", allDir,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("all exit %d; stderr:\n%s", code, stderr.String())
	}
	var allDoc climatops.LensResult
	if err := json.Unmarshal(stdout.Bytes(), &allDoc); err != nil {
		t.Fatalf("unmarshal all json: %v", err)
	}
	if !allDoc.OK || len(allDoc.Files) != 3 {
		t.Fatalf("unexpected all JSON: %+v", allDoc)
	}
	for _, wantName := range []string{"horror.cube", "horror_strip.png", "horror_hald.png"} {
		if _, err := os.Stat(filepath.Join(allDir, wantName)); err != nil {
			t.Fatalf("missing output %s: %v", wantName, err)
		}
	}
}

func TestLensCLIApplyImageAndControls(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	neutralOut := filepath.Join(dir, "neutral_out.png")
	gradedOutA := filepath.Join(dir, "graded_a.png")
	gradedOutB := filepath.Join(dir, "graded_b.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 17),
				G: uint8(y * 17),
				B: uint8(((x + y) * 255) / 30),
				A: 220,
			})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input PNG: %v", err)
	}

	// Neutral identity round-trip through CLI -apply.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lens",
		"-preset", "neutral",
		"-lut-size", "16",
		"-apply", inPath,
		"-o", neutralOut,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("apply neutral exit %d; stderr:\n%s", code, stderr.String())
	}
	gotNeutral := decodeLensPNG(t, neutralOut)
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			sc := src.NRGBAAt(x, y)
			dc := color.NRGBAModel.Convert(gotNeutral.At(x, y)).(color.NRGBA)
			if lensAbsDiff(sc.R, dc.R) > 1 || lensAbsDiff(sc.G, dc.G) > 1 || lensAbsDiff(sc.B, dc.B) > 1 || sc.A != dc.A {
				t.Fatalf("neutral -apply mismatch at (%d,%d): src=%v dst=%v", x, y, sc, dc)
			}
		}
	}

	// Composable controls on top of preset, verifying determinism.
	gradeArgs := func(out string) []string {
		return []string{
			"lens",
			"-preset", "noir",
			"-lut-size", "16",
			"-exposure", "0.25",
			"-contrast", "1.15",
			"-saturation", "0.8",
			"-temperature", "0.15",
			"-tint", "-0.05",
			"-lift", "0.02,0.01,0.03",
			"-gamma", "1.05,1.0,0.98",
			"-gain", "1.0,1.0,0.95",
			"-apply", inPath,
			"-o", out,
		}
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run(gradeArgs(gradedOutA), bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("apply graded A exit %d; stderr:\n%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run(gradeArgs(gradedOutB), bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("apply graded B exit %d; stderr:\n%s", code, stderr.String())
	}
	bytesA, err := os.ReadFile(gradedOutA)
	if err != nil {
		t.Fatalf("read graded A: %v", err)
	}
	bytesB, err := os.ReadFile(gradedOutB)
	if err != nil {
		t.Fatalf("read graded B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatal("non-deterministic -apply graded PNG output")
	}
	rawIn, _ := os.ReadFile(inPath)
	if bytes.Equal(bytesA, rawIn) {
		t.Fatal("graded PNG unexpectedly identical to input PNG")
	}
}

func TestLensCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"lens", "extra-arg"},
		{"lens", "-preset", "bogus", "-o", "out.png"},
		{"lens", "-format", "bogus", "-o", "out.png"},
		{"lens", "-format", "strip"},
		{"lens", "-format", "strip", "-o", "out.cube"},
		{"lens", "-format", "cube", "-o", "out.png"},
		{"lens", "-format", "all"},
		{"lens", "-lift", "1,2", "-o", "out.png"},
		{"lens", "-apply", "in.png"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}

func decodeLensPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	return img
}

func lensAbsDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
