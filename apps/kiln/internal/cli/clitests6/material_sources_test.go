package clitests6

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

func writeSrc(t *testing.T, dir, name, src string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestTextureFromImage makes tiling maps from a photo whose edges do not meet, and previews them tiled.
func TestTextureFromImage(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 200, 150))
	for y := range 150 {
		for x := range 200 {
			v := 40 + 150*float64(x)/200 + 30*math.Sin(float64(x*7+y*13))
			img.SetNRGBA(x, y, color.NRGBA{uint8(v), uint8(v * 0.9), uint8(v * 0.8), 255})
		}
	}
	photo := filepath.Join(dir, "photo.png")
	f, err := os.Create(photo)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	maps, tiled := filepath.Join(dir, "maps"), filepath.Join(dir, "tiled.png")
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", "-from", photo, "-o", maps, "-tile-preview", tiled, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture -from: exit %d\n%s\n%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatal(err)
	}
	// 200x150 rounds down to 128x128.
	if tr.Size != 128 || tr.Height != 128 || tr.SeamBefore == nil || tr.SeamAfter == nil || *tr.SeamAfter >= *tr.SeamBefore {
		t.Errorf("result %+v, want 128x128 maps with a smaller seam", tr)
	}
	for _, name := range []string{"photo_basecolor.png", "photo_normal.png", "photo_orm.png", "photo.material.yaml"} {
		if _, err := os.Stat(filepath.Join(maps, name)); err != nil {
			t.Error(err)
		}
	}
	tf, err := os.Open(tiled)
	if err != nil {
		t.Fatal(err)
	}
	defer tf.Close()
	cfg, err := png.DecodeConfig(tf)
	if err != nil || cfg.Width != 384 || cfg.Height != 384 {
		t.Errorf("tile preview %dx%d (%v), want 384x384", cfg.Width, cfg.Height, err)
	}

	for _, args := range [][]string{
		{"texture", "-from", photo, "-preset", "stone"},
		{"texture", "-from", photo, "-color", "#ff0000"},
		{"texture", "-seam-blend", "0.3"},
		{"texture", "-from", photo, "-seam-blend", "2"},
	} {
		if code, _, _ := clitest3.RunCLIForTest(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// TestTrimSheetStrip maps a beam onto one strip of a trim sheet from kiln texture and from an assembly material.
func TestTrimSheetStrip(t *testing.T) {
	dir := t.TempDir()
	writeSrc(t, dir, "beam.cad.yaml", "version: 1\nparts:\n  - {name: beam, primitive: box, size: [3, 0.25, 0.25]}\n")
	writeSrc(t, dir, "tex/rail.texture.yaml", "version: 1\ncolor: '#3a5a7a'\nlayers:\n  - {pattern: stripes, period: [0, 2], height: 1}\n")
	writeSrc(t, dir, "tex/kit.texture.yaml", "version: 1\nsize: 128\nstrips:\n  - {name: bricks, height: 64, preset: brick}\n  - {name: rail, height: 64, texture: rail.texture.yaml}\n")
	sheet := filepath.Join(dir, "tex", "kit.texture.yaml")
	model := filepath.Join(dir, "beam.cad.yaml")

	out := filepath.Join(dir, "beam.glb")
	code, stdout, stderr := clitest3.RunCLIForTest(t, "texture", sheet, model, "-strip", "rail", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture -strip: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(stdout), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Strip != "rail" || len(tr.Strips) != 2 || tr.Height != 128 {
		t.Errorf("result %+v", tr)
	}
	// The rail strip is 128x64 (aspect 2), so a 0.25 m face shows it once per 0.5 m: 6 repeats along the 3 m beam, and V stays in the lower half.
	du, dv := clitest3.GlbUVSpan(t, out)
	if math.Abs(float64(du)-6) > 0.05 || dv > 0.5 {
		t.Errorf("beam spans %v x %v, want 6 repeats within the strip's band", du, dv)
	}

	asm := writeSrc(t, dir, "kit.assembly.yaml", "version: 1\nmaterials:\n  rail: {texture: tex/kit.texture.yaml, strip: rail}\n  bricks: {texture: tex/kit.texture.yaml, strip: bricks}\nparts:\n  - {id: a, cad: beam.cad.yaml, material: rail}\n  - {id: b, cad: beam.cad.yaml, material: bricks, pos: [0, 1, 0]}\n")
	if code, stdout, stderr := clitest3.RunCLIForTest(t, "assemble", "-o", filepath.Join(dir, "kit.glb"), asm); code != clicore.ExitOK {
		t.Fatalf("kiln assemble with strips: exit %d\n%s\n%s", code, stdout, stderr)
	}

	for _, args := range [][]string{
		{"texture", sheet, model, "-strip", "nope", "-o", filepath.Join(dir, "x.glb")},
		{"texture", sheet, model, "-strip", "rail", "-tile-size", "2"},
		{"texture", sheet, "-strip", "rail"},
		{"texture", "-preset", "brick", model, "-strip", "rail"},
		{"texture", sheet, "-size", "128x64"},
	} {
		if code, _, _ := clitest3.RunCLIForTest(t, args...); code == clicore.ExitOK {
			t.Errorf("kiln %v succeeded", args)
		}
	}
	bad := writeSrc(t, dir, "bad.assembly.yaml", "version: 1\nmaterials:\n  a: {preset: brick, strip: rail}\n  b: {texture: tex/kit.texture.yaml, strip: rail, tileSize: 1}\nparts:\n  - {id: a, cad: beam.cad.yaml, material: a}\n")
	if code, _, _ := clitest3.RunCLIForTest(t, "assemble", "-o", filepath.Join(dir, "bad.glb"), bad); code == clicore.ExitOK {
		t.Error("strips without a texture or with tileSize were accepted")
	}
}

// TestPaletteLock holds the colours of CAD, assembly and texture files to a palette, named by the file or by -palette.
func TestPaletteLock(t *testing.T) {
	dir := t.TempDir()
	writeSrc(t, dir, "style.hex", "1a1c2c\n5d275d\nb13e53\n")
	writeSrc(t, dir, "other.hex", "ffffff\n")
	box := writeSrc(t, dir, "box.cad.yaml", "version: 1\nmaterials:\n  - {name: paint, color: '#5d275d'}\nparts:\n  - {name: box, primitive: box, size: [1, 1, 1], material: paint}\nedges: false\n")
	asm := writeSrc(t, dir, "kit.assembly.yaml", "version: 1\npalette: style.hex\nmaterials:\n  m: {preset: stone, color: '#1a1c2c'}\nparts:\n  - {id: box, cad: box.cad.yaml, material: m}\n")
	off := writeSrc(t, dir, "off.assembly.yaml", "version: 1\npalette: style.hex\nmaterials:\n  m: {preset: stone, color: '#b04050'}\nparts:\n  - {id: box, cad: box.cad.yaml, material: m}\n")

	checkCodes := func(args ...string) (int, []diag.Diagnostic) {
		t.Helper()
		code, stdout, _ := clitest3.RunCLIForTest(t, append([]string{"check", "-json"}, args...)...)
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("kiln check %v: %v\n%s", args, err, stdout)
		}
		return code, doc.Diagnostics
	}
	if code, ds := checkCodes(asm); code != clicore.ExitOK || len(ds) != 0 {
		t.Errorf("the assembly within its palette: exit %d, %v", code, ds)
	}
	code, ds := checkCodes(off)
	if code == clicore.ExitOK || len(ds) != 1 || ds[0].Code != diag.CodePaletteColor || ds[0].Line != 4 || !strings.Contains(ds[0].Fix, "#b13e53") {
		t.Errorf("a colour off the file's palette: exit %d, %+v", code, ds)
	}
	// -palette holds a CAD file without a palette key, or replaces an assembly's own key, also on the -print path.
	if code, ds := checkCodes("-palette", filepath.Join(dir, "other.hex"), box); code == clicore.ExitOK || len(ds) != 1 {
		t.Errorf("-palette other.hex: exit %d, %v", code, ds)
	}
	if code, ds := checkCodes("-palette", filepath.Join(dir, "style.hex"), "-print", "fdm", box); clitest2.HasCode(ds, diag.CodePaletteColor) {
		t.Errorf("-palette style.hex with -print: exit %d, %v", code, ds)
	}
	if code, ds := checkCodes("-palette", filepath.Join(dir, "other.hex"), "-print", "fdm", box); code == clicore.ExitOK || !clitest2.HasCode(ds, diag.CodePaletteColor) {
		t.Errorf("-palette with -print: exit %d, %v", code, ds)
	}
	res, err := kiln.Check(context.Background(), box, kiln.CheckOptions{Palette: filepath.Join(dir, "other.hex")})
	if err != nil || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != diag.CodePaletteColor {
		t.Errorf("kiln.Check with Palette: %v, %+v", err, res)
	}
	badKey := writeSrc(t, dir, "badkey.assembly.yaml", "version: 1\npalette: missing.hex\nparts:\n  - {id: box, cad: box.cad.yaml}\n")
	if code, ds := checkCodes(badKey); code == clicore.ExitOK || len(ds) != 1 || ds[0].Field != "palette" {
		t.Errorf("a missing palette file: exit %d, %v", code, ds)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "check", "-palette", filepath.Join(dir, "style.hex"), filepath.Join(dir, "style.hex")); code != clicore.ExitUsage {
		t.Errorf("-palette on a file without colours: exit %d", code)
	}

	tex := writeSrc(t, dir, "wall.texture.yaml", "version: 1\npalette: style.hex\nsize: 64\ncolor: '#5d275d'\nlayers:\n  - {pattern: fbm, height: 1, color: ['#1a1c2c', '#123456']}\n")
	code, stdout, _ := clitest3.RunCLIForTest(t, "texture", tex, "-o", filepath.Join(dir, "maps"), "-json")
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(stdout), &tr); err != nil {
		t.Fatal(err)
	}
	if code == clicore.ExitOK || len(tr.Diagnostics) != 1 || tr.Diagnostics[0].Line != 6 {
		t.Errorf("a texture colour off its palette: exit %d, %+v", code, tr.Diagnostics)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-preset", "stone", "-size", "64", "-color", "#1a1c2c", "-palette", filepath.Join(dir, "style.hex"), "-o", filepath.Join(dir, "ok")); code != clicore.ExitOK {
		t.Errorf("a -color in the palette: exit %d", code)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-preset", "stone", "-size", "64", "-wear-color", "#ffffff", "-palette", filepath.Join(dir, "style.hex"), "-o", filepath.Join(dir, "no")); code == clicore.ExitOK {
		t.Error("a -wear-color off the palette was accepted")
	}
}

// TestPaletteLockAtBuild checks that kiln cad, kiln sculpt, kiln assemble and pkg/kiln.Build refuse a file whose colours leave the palette its palette key names, as kiln check fails it, and build one that keeps to it.
func TestPaletteLockAtBuild(t *testing.T) {
	dir := t.TempDir()
	writeSrc(t, dir, "style.hex", "1a1c2c\n5d275d\nb13e53\n")
	cadSrc := "version: 1\npalette: style.hex\nmaterials:\n  - {name: paint, color: '%s'}\nparts:\n  - {name: box, primitive: box, size: [1, 1, 1], material: paint}\n"
	sculptSrc := "version: 1\npalette: style.hex\nresolution: 16\nprimitives:\n  - {name: body, shape: sphere, pos: [0, 0.2, 0], radius: 0.2, color: '%s'}\n"
	asmSrc := "version: 1\npalette: style.hex\nmaterials:\n  m: {preset: stone, color: '%s'}\nparts:\n  - {id: box, cad: in.cad.yaml, material: m}\n"
	for _, tc := range []struct{ cmd, file, src string }{
		{"cad", "%s.cad.yaml", cadSrc},
		{"sculpt", "%s.sculpt.yaml", sculptSrc},
		{"assemble", "%s.assembly.yaml", asmSrc},
	} {
		in := writeSrc(t, dir, fmt.Sprintf(tc.file, "in"), fmt.Sprintf(tc.src, "#5d275d"))
		off := writeSrc(t, dir, fmt.Sprintf(tc.file, "off"), fmt.Sprintf(tc.src, "#b04050"))
		if code, out, errOut := clitest3.RunCLIForTest(t, tc.cmd, in, "-o", filepath.Join(dir, tc.cmd+"-in.glb")); code != clicore.ExitOK {
			t.Errorf("kiln %s within its palette: exit %d\n%s\n%s", tc.cmd, code, out, errOut)
		}
		glb := filepath.Join(dir, tc.cmd+"-off.glb")
		code, stdout, _ := clitest3.RunCLIForTest(t, tc.cmd, off, "-o", glb, "-json")
		var r clicore.JSONResult
		if err := json.Unmarshal([]byte(stdout), &r); err != nil {
			t.Fatalf("kiln %s: %v\n%s", tc.cmd, err, stdout)
		}
		if code == clicore.ExitOK || !clitest2.HasCode(r.Diagnostics, diag.CodePaletteColor) {
			t.Errorf("kiln %s with a colour off its palette: exit %d, %+v", tc.cmd, code, r.Diagnostics)
		}
		if _, err := os.Stat(glb); err == nil {
			t.Errorf("kiln %s wrote %s past a palette error", tc.cmd, glb)
		}
		if code, ds := checkJSON(t, off); code == clicore.ExitOK || !clitest2.HasCode(ds, diag.CodePaletteColor) {
			t.Errorf("kiln check %s: exit %d, %+v", off, code, ds)
		}
		res, err := kiln.Build(context.Background(), off, kiln.BuildOptions{})
		if err == nil || res == nil || !hasPublicCode(res.Diagnostics, string(diag.CodePaletteColor)) {
			t.Errorf("kiln.Build %s: %v, %+v", off, err, res)
		}
	}
}

// checkJSON runs kiln check -json on path and returns its exit code and findings.
func checkJSON(t *testing.T, path string) (int, []diag.Diagnostic) {
	t.Helper()
	code, stdout, _ := clitest3.RunCLIForTest(t, "check", "-json", path)
	var r clicore.JSONResult
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatalf("kiln check %s: %v\n%s", path, err, stdout)
	}
	return code, r.Diagnostics
}

// hasPublicCode reports whether ds holds a finding with code.
func hasPublicCode(ds []kiln.Diagnostic, code string) bool {
	for _, d := range ds {
		if d.Code == code {
			return true
		}
	}
	return false
}
