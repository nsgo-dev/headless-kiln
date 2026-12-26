package clitests10

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
)

func decodeShaderPNG(t *testing.T, path string) image.Image {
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

func TestShaderCLIToonRamp1DAnd2D(t *testing.T) {
	dir := t.TempDir()
	out1D := filepath.Join(dir, "ramp1d.png")
	out2D := filepath.Join(dir, "ramp2d.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "toon-ramp",
		"-o", out1D,
		"-size", "128x16",
		"-bands", "4",
		"-softness", "0.1",
		"-shadow-color", "#221a38",
		"-mid-color", "#776496",
		"-lit-color", "#efe5d8",
		"-specular-color", "#ffffff",
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("toon-ramp 1D exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.ShaderResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || doc.Command != "gen" || doc.Generator != "tex/shader" || doc.Type != "toon-ramp" || doc.Width != 128 || doc.Height != 16 || doc.Bands != 4 || doc.TwoD {
		t.Fatalf("unexpected 1D toon-ramp JSON: %+v", doc)
	}
	img1D := decodeShaderPNG(t, out1D)
	if img1D.Bounds().Dx() != 128 || img1D.Bounds().Dy() != 16 {
		t.Fatalf("1D bounds = %v, want 128x16", img1D.Bounds())
	}

	// 2D skin/SSS mode
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "toon-ramp",
		"-2d",
		"-size", "64",
		"-o", out2D,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("toon-ramp 2D exit %d; stderr:\n%s", code, stderr.String())
	}
	var doc2D clirestored.ShaderResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2D); err != nil {
		t.Fatalf("unmarshal 2D json: %v", err)
	}
	if !doc2D.OK || !doc2D.TwoD || doc2D.Width != 64 || doc2D.Height != 64 {
		t.Fatalf("unexpected 2D toon-ramp JSON: %+v", doc2D)
	}
	img2D := decodeShaderPNG(t, out2D)
	if img2D.Bounds().Dx() != 64 || img2D.Bounds().Dy() != 64 {
		t.Fatalf("2D bounds = %v, want 64x64", img2D.Bounds())
	}
}

func TestShaderCLIMatCapAndRimLUT(t *testing.T) {
	dir := t.TempDir()
	matcapOut := filepath.Join(dir, "matcap.png")
	rimOut := filepath.Join(dir, "rim.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "matcap",
		"-finish", "rim-cyber",
		"-size", "64",
		"-o", matcapOut,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("matcap exit %d; stderr:\n%s", code, stderr.String())
	}
	var mcDoc clirestored.ShaderResult
	if err := json.Unmarshal(stdout.Bytes(), &mcDoc); err != nil {
		t.Fatalf("unmarshal matcap json: %v", err)
	}
	if !mcDoc.OK || mcDoc.Preset != "rim-cyber" || mcDoc.Width != 64 || mcDoc.Height != 64 {
		t.Fatalf("unexpected matcap JSON: %+v", mcDoc)
	}
	mcImg := decodeShaderPNG(t, matcapOut)
	if mcImg.Bounds().Dx() != 64 || mcImg.Bounds().Dy() != 64 {
		t.Fatalf("matcap bounds = %v, want 64x64", mcImg.Bounds())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "rim-lut",
		"-size", "64",
		"-power", "2.5",
		"-threshold", "0.4",
		"-rim-color", "#ff88cc",
		"-o", rimOut,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("rim-lut exit %d; stderr:\n%s", code, stderr.String())
	}
	var rimDoc clirestored.ShaderResult
	if err := json.Unmarshal(stdout.Bytes(), &rimDoc); err != nil {
		t.Fatalf("unmarshal rim json: %v", err)
	}
	if !rimDoc.OK || rimDoc.Power != 2.5 || rimDoc.Threshold != 0.4 || rimDoc.RimColor != "#ff88cc" {
		t.Fatalf("unexpected rim-lut JSON: %+v", rimDoc)
	}
	rimImg := decodeShaderPNG(t, rimOut)
	if rimImg.Bounds().Dx() != 64 || rimImg.Bounds().Dy() != 64 {
		t.Fatalf("rim bounds = %v, want 64x64", rimImg.Bounds())
	}
}

func TestShaderCLIHatchSingleAndSplitDir(t *testing.T) {
	dir := t.TempDir()
	tamOut := filepath.Join(dir, "tam_single.png")
	splitDir := filepath.Join(dir, "hatch_split")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "hatch",
		"-pattern", "halftone",
		"-size", "64",
		"-scale", "4",
		"-o", tamOut,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("hatch -o exit %d; stderr:\n%s", code, stderr.String())
	}
	tamImg := decodeShaderPNG(t, tamOut)
	if tamImg.Bounds().Dx() != 64 || tamImg.Bounds().Dy() != 64 {
		t.Fatalf("tam bounds = %v, want 64x64", tamImg.Bounds())
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"gen", "tex", "shader",
		"-type", "hatch",
		"-pattern", "crosshatch",
		"-size", "64",
		"-scale", "4",
		"-seed", "5",
		"-out-dir", splitDir,
		"-json",
	}, bytes.NewReader(nil), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("hatch -out-dir exit %d; stderr:\n%s", code, stderr.String())
	}
	for _, name := range []string{"hatch_0.png", "hatch_1.png", "hatch_2.png", "hatch_3.png", "tam.png"} {
		img := decodeShaderPNG(t, filepath.Join(splitDir, name))
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
		}
	}
}

func TestShaderCLIPackAndDeterminism(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "pack1")
	dir2 := filepath.Join(t.TempDir(), "pack2")

	runPack := func(outDir string) clirestored.ShaderResult {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "tex", "shader",
			"-type", "pack",
			"-out-dir", outDir,
			"-size", "64",
			"-finish", "jade",
			"-pattern", "woodcut",
			"-bands", "3",
			"-2d",
			"-json",
		}, bytes.NewReader(nil), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("pack exit %d; stderr:\n%s\nstdout:\n%s", code, stderr.String(), stdout.String())
		}
		var doc clirestored.ShaderResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal pack json: %v", err)
		}
		return doc
	}

	doc1 := runPack(dir1)
	_ = runPack(dir2)

	if !doc1.OK || doc1.Type != "pack" || doc1.Preset != "jade" || doc1.Pattern != "woodcut" || !doc1.TwoD {
		t.Fatalf("unexpected pack JSON: %+v", doc1)
	}

	expectedFiles := []string{"toon_ramp.png", "matcap.png", "tam.png", "rim_lut.png", "shader_pack.json"}
	for _, name := range expectedFiles {
		b1, err := os.ReadFile(filepath.Join(dir1, name))
		if err != nil {
			t.Fatalf("read %s from pack1: %v", name, err)
		}
		b2, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil {
			t.Fatalf("read %s from pack2: %v", name, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("pack file %s is not deterministic across runs", name)
		}
	}

	// Verify shader_pack.json parses cleanly.
	raw, err := os.ReadFile(filepath.Join(dir1, "shader_pack.json"))
	if err != nil {
		t.Fatalf("read shader_pack.json: %v", err)
	}
	var manifest clirestored.ShaderPackManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("unmarshal shader_pack.json: %v", err)
	}
	if manifest.ToonRamp.File != "toon_ramp.png" || manifest.MatCap.File != "matcap.png" ||
		manifest.TAM.File != "tam.png" || manifest.RimLUT.File != "rim_lut.png" ||
		manifest.MatCap.Preset != "jade" || manifest.TAM.Pattern != "woodcut" || !manifest.ToonRamp.TwoD {
		t.Fatalf("unexpected shader_pack.json content: %+v", manifest)
	}
}

func TestShaderCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"gen", "tex", "shader", "-type", "pack"},                     // missing -out-dir
		{"gen", "tex", "shader", "-type", "toon-ramp"},                // missing -o
		{"gen", "tex", "shader", "-type", "matcap", "-o", "out.jpg"},  // non-png
		{"gen", "tex", "shader", "-type", "unknown", "-o", "out.png"}, // invalid type
		{"gen", "tex", "shader", "-type", "matcap", "-finish", "bogus", "-o", "out.png"},
		{"gen", "tex", "shader", "-type", "hatch", "-pattern", "bogus", "-o", "out.png"},
		{"gen", "tex", "shader", "-type", "matcap", "-size", "64x32", "-o", "out.png"},
		{"gen", "tex", "shader", "extra-positional", "-out-dir", t.TempDir()},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, bytes.NewReader(nil), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
