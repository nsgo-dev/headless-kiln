package clitests6

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMatSwapCLIVariants(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.WriteVariantTestGLB(t, dir)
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
	again := clitest4.WriteVariantTestGLB(t, t.TempDir())
	if b, _ := os.ReadFile(again); !bytes.Equal(b, data) {
		t.Error("two matswap -variant runs wrote different bytes")
	}

	// kiln inspect lists them.
	code, stdout, stderr := clitest1.RunCapture(t, "inspect", path, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d, stderr %s", code, stderr)
	}
	var ins cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &ins)
	if len(ins.Variants) != 2 || ins.Variants[1].Name != "blue" || !slices.Equal(ins.Variants[1].Materials, []string{"Armor_blue"}) {
		t.Fatalf("inspect variants = %+v", ins.Variants)
	}
	code, stdout, _ = clitest1.RunCapture(t, "inspect", path)
	if code != clicore.ExitOK || !strings.Contains(stdout, "variant 0 red: 1 primitives, materials Armor_red") {
		t.Fatalf("inspect summary:\n%s", stdout)
	}
}

func TestMatSwapCLIVariantErrors(t *testing.T) {
	dir := t.TempDir()
	in := clitest2.WriteMultiSlotTestGLB(t, dir)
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
			code, _, stderr := clitest1.RunCapture(t, args...)
			if code == clicore.ExitOK || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, want %q", code, stderr, tc.want)
			}
		})
	}
}

func TestRenderVariant(t *testing.T) {
	dir := t.TempDir()
	path := clitest4.WriteVariantTestGLB(t, dir)
	render := func(variant string) (*climesh.RenderResult, string) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "r.png")
		args := []string{"render", path, "-size", "64x36", "-device", "cpu", "-o", out, "-json"}
		if variant != "" {
			args = append(args, "-variant", variant)
		}
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("render -variant %q: exit %d, stderr %s", variant, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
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
		got := clitest1.ReadPNG(t, png)
		if *clitest1.Update {
			if err := gametest.WritePNG(golden, got); err != nil {
				t.Fatal(err)
			}
		}
		gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
	}

	// Without -variant, a file with variants draws as the file it was made from.
	src := filepath.Join(dir, "helmet-base.glb")
	code, _, stderr := clitest1.RunCapture(t, "matswap", filepath.Join(dir, "helmet.glb"), "-slot", "Visor", "-color", "#202020", "-o", src)
	if code != clicore.ExitOK {
		t.Fatalf("matswap: %s", stderr)
	}
	out := filepath.Join(t.TempDir(), "r.png")
	code, stdout, stderr := clitest1.RunCapture(t, "render", src, "-size", "64x36", "-device", "cpu", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("render: %s", stderr)
	}
	var plain climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &plain)
	if plain.PixelSHA256 != base.PixelSHA256 {
		t.Error("the variant file without -variant renders differently from its base")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"render", path, "-variant", "green"}, "its variants: red, blue"},
		{[]string{"render", filepath.Join("testdata", "assets-tiny.glb"), "-variant", "red"}, "has no KHR_materials_variants"},
		{[]string{"render", filepath.Join("..", "..", "examples", "sculpt", "hard-surface.sculpt.yaml"), "-variant", "red"}, "-variant needs a model file"},
		{[]string{"turntable", path, "-variant", "green"}, "its variants: red, blue"},
	} {
		out := filepath.Join(t.TempDir(), "x.png")
		if tc.args[0] == "turntable" {
			out = t.TempDir()
		}
		code, _, stderr := clitest1.RunCapture(t, append(tc.args, "-o", out)...)
		if code == clicore.ExitOK || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want %q", tc.args, code, stderr, tc.want)
		}
	}
}

func TestTurntableVariant(t *testing.T) {
	// The helmet's two flat triangles are edge-on at some orbit angles, so the turntable spins a solid model.
	path := filepath.Join(t.TempDir(), "tiny-variants.glb")
	if code, _, stderr := clitest1.RunCapture(t, "matswap", filepath.Join("testdata", "assets-tiny.glb"), "-variant", "red", "-color", "#e02020", "-o", path); code != clicore.ExitOK {
		t.Fatalf("matswap: %s", stderr)
	}
	frame := func(variant string) []byte {
		t.Helper()
		out := t.TempDir()
		args := []string{"turntable", path, "-size", "32x18", "-frames", "2", "-sheet=false", "-device", "cpu", "-o", out, "-json"}
		if variant != "" {
			args = append(args, "-variant", variant)
		}
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("turntable: exit %d, stderr %s\n%s", code, stderr, stdout)
		}
		var doc cliassemble3.TurntableResult
		clitest1.DecodeOne(t, stdout, &doc)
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

// TestGLBOptAndMeshKeepVariants checks that kiln glbopt and kiln mesh to .glb write a model's three variants back with every primitive switching to the material it did, in a file the glTF validator accepts.
func TestGLBOptAndMeshKeepVariants(t *testing.T) {
	dir := t.TempDir()
	in := clitest2.WriteMultiSlotTestGLB(t, dir)
	path := filepath.Join(dir, "helmet-variants.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "matswap", in,
		"-variant", "red", "-slot", "Armor", "-color", "#e02020", "-roughness", "0.4",
		"-variant", "blue", "-slot", "Armor", "-color", "#2050e0",
		"-variant", "green", "-slot", "Visor", "-color", "#20c040",
		"-o", path, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("matswap -variant: exit %d, stderr %s\n%s", code, stderr, stdout)
	}
	// want maps each variant to the material each base material switches to under it.
	want := map[string]map[string]string{
		"red":   {"Armor": "Armor_red", "Visor": "Visor"},
		"blue":  {"Armor": "Armor_blue", "Visor": "Visor"},
		"green": {"Armor": "Armor", "Visor": "Visor_green"},
	}
	for _, tc := range []struct {
		name string
		args func(out string) []string
	}{
		{"glbopt", func(out string) []string { return []string{"glbopt", path, "-o", out, "-json"} }},
		{"mesh", func(out string) []string { return []string{"mesh", path, "-o", out, "-json"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "o.glb")
			code, stdout, stderr := clitest1.RunCapture(t, tc.args(out)...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d, stderr %s\n%s", code, stderr, stdout)
			}
			var rep clicore.JSONResult
			clitest1.DecodeOne(t, stdout, &rep)
			if clitest2.HasDiagCode(rep.Diagnostics, diag.CodeModelDroppedContent) || clitest2.HasDiagCode(rep.Diagnostics, diag.CodeExportAttributeDropped) {
				t.Errorf("dropped-content findings: %+v", rep.Diagnostics)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if vr := gltfvalidate.Validate(data, "o.glb", gltfvalidate.Options{}); vr.Issues.NumErrors != 0 {
				var text bytes.Buffer
				gltfvalidate.WriteText(&text, vr)
				t.Errorf("validator errors:\n%s", text.String())
			}
			doc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			var names []string
			for _, v := range doc.Variants {
				names = append(names, v.Name)
			}
			if !slices.Equal(names, []string{"red", "blue", "green"}) {
				t.Fatalf("variants = %v, want red, blue, green", names)
			}
			seen := map[string]bool{}
			for _, m := range doc.Meshes {
				for _, p := range m.Primitives {
					base := doc.Materials[p.Material].Name
					seen[base] = true
					for _, v := range names {
						if got := doc.Materials[doc.MaterialForVariant(p, v)].Name; got != want[v][base] {
							t.Errorf("%s under %s draws %s, want %s", base, v, got, want[v][base])
						}
					}
				}
			}
			if !seen["Armor"] || !seen["Visor"] {
				t.Fatalf("primitives draw %v, want Armor and Visor", seen)
			}
			count := map[string]int{}
			for _, m := range doc.Materials {
				count[m.Name]++
			}
			for _, name := range []string{"Armor", "Visor", "Armor_red", "Armor_blue", "Visor_green"} {
				if count[name] != 1 {
					t.Errorf("%d %s materials, want 1 (materials %v)", count[name], name, count)
				}
			}
			vs, err := authorbuild.ListGLBVariants(data)
			if err != nil || len(vs) != 3 || vs[0].Primitives != 1 || vs[2].Primitives != 1 {
				t.Fatalf("variants = %+v (%v)", vs, err)
			}
		})
	}
}
