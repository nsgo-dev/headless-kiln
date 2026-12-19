package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// writeVariantTestGLB writes the two-slot helmet with a red and a blue variant of its Armor slot, the base Visor darkened before the first -variant.
func writeVariantTestGLB(t *testing.T, dir string) string {
	t.Helper()
	in := writeMultiSlotTestGLB(t, dir)
	out := filepath.Join(dir, "helmet-variants.glb")
	code, stdout, stderr := runCapture(t, "matswap", in, "-slot", "Visor", "-color", "#202020",
		"-variant", "red", "-slot", "Armor", "-color", "#e02020", "-roughness", "0.4",
		"-variant", "blue", "-slot", "Armor", "-color", "#2050e0",
		"-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("matswap -variant: exit %d, stderr %s", code, stderr)
	}
	var doc matswapResult
	decodeOne(t, stdout, &doc)
	if doc.MaterialsModified != 1 || len(doc.Variants) != 2 || doc.Variants[0].Name != "red" || doc.Variants[1].Primitives != 1 {
		t.Fatalf("matswap report = %+v", doc.MatSwapReport)
	}
	return out
}

func TestMatSwapCLIVariants(t *testing.T) {
	dir := t.TempDir()
	path := writeVariantTestGLB(t, dir)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Variants) != 2 {
		t.Fatalf("loader variants = %+v", doc.Variants)
	}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			base := doc.Materials[p.Material].Name
			for _, v := range []string{"red", "blue"} {
				got := doc.Materials[doc.MaterialForVariant(p, v)].Name
				want := base
				if base == "Armor" {
					want = "Armor_" + v
				}
				if got != want {
					t.Errorf("%s under %s draws %s, want %s", base, v, got, want)
				}
			}
		}
	}

	// The same flags write the same bytes.
	again := writeVariantTestGLB(t, t.TempDir())
	if b, _ := os.ReadFile(again); !bytes.Equal(b, data) {
		t.Error("two matswap -variant runs wrote different bytes")
	}

	// kiln inspect lists them.
	code, stdout, stderr := runCapture(t, "inspect", path, "-json")
	if code != ExitOK {
		t.Fatalf("inspect: exit %d, stderr %s", code, stderr)
	}
	var ins inspectResult
	decodeOne(t, stdout, &ins)
	if len(ins.Variants) != 2 || ins.Variants[1].Name != "blue" || !slices.Equal(ins.Variants[1].Materials, []string{"Armor_blue"}) {
		t.Fatalf("inspect variants = %+v", ins.Variants)
	}
	code, stdout, _ = runCapture(t, "inspect", path)
	if code != ExitOK || !strings.Contains(stdout, "variant 0 red: 1 primitives, materials Armor_red") {
		t.Fatalf("inspect summary:\n%s", stdout)
	}
}

func TestMatSwapCLIVariantErrors(t *testing.T) {
	dir := t.TempDir()
	in := writeMultiSlotTestGLB(t, dir)
	out := filepath.Join(dir, "o.glb")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no override", []string{"-variant", "red", "-slot", "Armor"}, "needs -preset"},
		{"slot only before", []string{"-slot", "Armor", "-variant", "red", "-color", "#ff0000"}, "base materials"},
		{"repeated", []string{"-variant", "a", "-color", "#ff0000", "-variant", "a", "-color", "#00ff00"}, "given twice"},
		{"unmatched slot", []string{"-variant", "a", "-slot", "Nope", "-color", "#ff0000"}, "no material slot matched"},
		{"bad value", []string{"-variant", "a", "-alpha", "2"}, "-alpha must be in [0, 1]"},
		{"list", []string{"-list", "-variant", "a"}, "-variant is not used with -list"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"matswap", in}, tc.args...)
			if !slices.Contains(tc.args, "-list") {
				args = append(args, "-o", out)
			}
			code, _, stderr := runCapture(t, args...)
			if code == ExitOK || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, want %q", code, stderr, tc.want)
			}
		})
	}
}

func TestRenderVariant(t *testing.T) {
	dir := t.TempDir()
	path := writeVariantTestGLB(t, dir)
	render := func(variant string) (*renderResult, string) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "r.png")
		args := []string{"render", path, "-size", "64x36", "-device", "cpu", "-o", out, "-json"}
		if variant != "" {
			args = append(args, "-variant", variant)
		}
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("render -variant %q: exit %d, stderr %s", variant, code, stderr)
		}
		var doc renderResult
		decodeOne(t, stdout, &doc)
		if doc.Variant != variant {
			t.Fatalf("report variant = %q, want %q", doc.Variant, variant)
		}
		return &doc, out
	}
	base, _ := render("")
	red, redPNG := render("red")
	blue, bluePNG := render("blue")
	if base.PixelSHA256 == red.PixelSHA256 || red.PixelSHA256 == blue.PixelSHA256 || base.PixelSHA256 == blue.PixelSHA256 {
		t.Fatalf("variants render the same pixels: base %s red %s blue %s", base.PixelSHA256, red.PixelSHA256, blue.PixelSHA256)
	}
	if again, _ := render("red"); again.PixelSHA256 != red.PixelSHA256 {
		t.Fatal("two -variant red renders differ")
	}
	for name, png := range map[string]string{"model-variant-red.png": redPNG, "model-variant-blue.png": bluePNG} {
		golden := filepath.Join("testdata", "golden", name)
		got := readPNG(t, png)
		if *update {
			if err := gametest.WritePNG(golden, got); err != nil {
				t.Fatal(err)
			}
		}
		gametest.AssertGoldenTolerant(t, golden, got, pixelTolerance)
	}

	// Without -variant, a file with variants draws as the file it was made from.
	src := filepath.Join(dir, "helmet-base.glb")
	code, _, stderr := runCapture(t, "matswap", filepath.Join(dir, "helmet.glb"), "-slot", "Visor", "-color", "#202020", "-o", src)
	if code != ExitOK {
		t.Fatalf("matswap: %s", stderr)
	}
	out := filepath.Join(t.TempDir(), "r.png")
	code, stdout, stderr := runCapture(t, "render", src, "-size", "64x36", "-device", "cpu", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("render: %s", stderr)
	}
	var plain renderResult
	decodeOne(t, stdout, &plain)
	if plain.PixelSHA256 != base.PixelSHA256 {
		t.Error("the variant file without -variant renders differently from its base")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"render", path, "-variant", "green"}, "its variants: red, blue"},
		{[]string{"render", filepath.Join("testdata", "assets-tiny.glb"), "-variant", "red"}, "has no KHR_materials_variants"},
		{[]string{"render", filepath.Join("..", "..", "examples", "sculpt", "hard-surface.sculpt.yaml"), "-variant", "red"}, "-variant needs a .glb or .gltf"},
		{[]string{"turntable", path, "-variant", "green"}, "its variants: red, blue"},
	} {
		code, _, stderr := runCapture(t, append(tc.args, "-o", filepath.Join(t.TempDir(), "x.png"))...)
		if code == ExitOK || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want %q", tc.args, code, stderr, tc.want)
		}
	}
}

func TestTurntableVariant(t *testing.T) {
	// The helmet's two flat triangles are edge-on at some orbit angles, so the turntable spins a solid model.
	path := filepath.Join(t.TempDir(), "tiny-variants.glb")
	if code, _, stderr := runCapture(t, "matswap", filepath.Join("testdata", "assets-tiny.glb"), "-variant", "red", "-color", "#e02020", "-o", path); code != ExitOK {
		t.Fatalf("matswap: %s", stderr)
	}
	frame := func(variant string) []byte {
		t.Helper()
		out := t.TempDir()
		args := []string{"turntable", path, "-size", "32x18", "-frames", "2", "-sheet=false", "-device", "cpu", "-o", out, "-json"}
		if variant != "" {
			args = append(args, "-variant", variant)
		}
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("turntable: exit %d, stderr %s\n%s", code, stderr, stdout)
		}
		var doc turntableResult
		decodeOne(t, stdout, &doc)
		if doc.Variant != variant || doc.Manifest == nil || len(doc.Manifest.Rendered) == 0 {
			t.Fatalf("turntable report = %+v", doc)
		}
		b, err := os.ReadFile(filepath.Join(out, doc.Manifest.Rendered[0].File))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if bytes.Equal(frame(""), frame("red")) {
		t.Fatal("turntable -variant red drew the base materials")
	}
}

func TestGLBOptAndMeshKeepVariants(t *testing.T) {
	dir := t.TempDir()
	path := writeVariantTestGLB(t, dir)
	for _, tc := range []struct {
		name string
		args func(out string) []string
	}{
		{"glbopt", func(out string) []string { return []string{"glbopt", path, "-o", out, "-json"} }},
		{"mesh", func(out string) []string { return []string{"mesh", path, "-o", out, "-json"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "o.glb")
			code, stdout, stderr := runCapture(t, tc.args(out)...)
			if code != ExitOK {
				t.Fatalf("exit %d, stderr %s\n%s", code, stderr, stdout)
			}
			var rep result
			decodeOne(t, stdout, &rep)
			if hasDiagCode(rep.Diagnostics, diag.CodeModelDroppedContent) {
				t.Errorf("dropped-content findings: %+v", rep.Diagnostics)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(doc.Variants) != 2 || doc.Variants[0].Name != "red" || doc.Variants[1].Name != "blue" {
				t.Fatalf("variants = %+v", doc.Variants)
			}
			seen := 0
			for _, m := range doc.Meshes {
				for _, p := range m.Primitives {
					base := doc.Materials[p.Material].Name
					got := doc.Materials[doc.MaterialForVariant(p, "blue")]
					if base == "Armor" {
						seen++
						if got.Name != "Armor_blue" {
							t.Errorf("Armor under blue draws %s", got.Name)
						}
					} else if got.Name != base {
						t.Errorf("%s under blue draws %s", base, got.Name)
					}
				}
			}
			if seen == 0 {
				t.Fatal("no Armor primitive")
			}
			vs, err := authorbuild.ListGLBVariants(data)
			if err != nil || len(vs) != 2 || vs[0].Primitives == 0 {
				t.Fatalf("variants = %+v (%v)", vs, err)
			}
		})
	}
}
