package cadcompile

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestCompileMaterialCoatSheenSubsurface compiles clearcoat, sheen and subsurface into the material a part draws with: the sheen colour times its strength in linear light, the defaults of a material file for keys left out, and a solid subsurface's radius in metres.
func TestCompileMaterialCoatSheenSubsurface(t *testing.T) {
	src := `version: 1
units: mm
materials:
  paint:
    color: '#c02020'
    clearcoat: 0.9
    clearcoatRoughness: 0.15
  felt:
    sheen: {color: '#ffffff', strength: 0.3, roughness: 0.7}
    subsurface: {amount: 0.2}
  plain_sheen:
    sheen: {}
  pouch:
    subsurface: {amount: 0.15, color: '#ff8866', radius: 5}
parts:
  - {name: a, primitive: box, size: [10, 10, 10], material: paint}
`
	doc, ds := cadcore.Parse("lobes.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse diags: %+v", ds)
	}
	asm, cds := Compile(doc)
	var warns []diag.Diagnostic
	for _, d := range cds {
		if d.Severity == diag.Error {
			t.Fatalf("compile error: %+v", d)
		}
		warns = append(warns, d)
	}
	if len(warns) != 0 {
		t.Fatalf("unexpected material warnings: %+v", warns)
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-6 }
	paint := asm.MaterialMap["paint"].Material
	if !near(paint.Clearcoat, 0.9) || !near(paint.ClearcoatRoughness, 0.15) {
		t.Errorf("paint clearcoat = %g, %g; want 0.9, 0.15", paint.Clearcoat, paint.ClearcoatRoughness)
	}
	felt := asm.MaterialMap["felt"].Material
	if felt.Sheen.Color != [3]float32{0.3, 0.3, 0.3} || !near(felt.Sheen.Roughness, 0.7) {
		t.Errorf("felt sheen = %+v, want color 0.3 and roughness 0.7", felt.Sheen)
	}
	if !near(felt.Subsurface.Amount, 0.2) || felt.Subsurface.Color != [3]float32{1, 1, 1} || felt.Subsurface.Radius != 0 {
		t.Errorf("felt subsurface = %+v, want amount 0.2, white, thin", felt.Subsurface)
	}
	if s := asm.MaterialMap["plain_sheen"].Material.Sheen; s.Color != [3]float32{1, 1, 1} || s.Roughness != resource.DefaultSheenRoughness {
		t.Errorf("plain sheen = %+v, want white at the default roughness", s)
	}
	pouch := asm.MaterialMap["pouch"].Material.Subsurface
	if !near(pouch.Radius, 0.005) || pouch.Color[0] != 1 || pouch.Color[2] >= pouch.Color[1] {
		t.Errorf("pouch subsurface = %+v, want radius 0.005 m tinted toward red", pouch)
	}
}

// TestParseMaterialCoatSheenSubsurfaceErrors reports out-of-range and unknown keys of the new material blocks on their fields.
func TestParseMaterialCoatSheenSubsurfaceErrors(t *testing.T) {
	for _, tc := range []struct{ material, field, want string }{
		{"clearcoat: 1.5", "materials.m.clearcoat", "clearcoat must be in [0, 1]"},
		{"clearcoatRoughness: -0.1", "materials.m.clearcoatRoughness", "clearcoatRoughness must be in [0, 1]"},
		{"sheen: {strength: 2}", "materials.m.sheen.strength", "sheen strength must be in [0, 1]"},
		{"sheen: {gloss: 1}", "materials.m.sheen.gloss", `unknown sheen key "gloss"`},
		{"sheen: 0.3", "materials.m.sheen", "sheen must be a mapping"},
		{"subsurface: {amount: 1.2}", "materials.m.subsurface.amount", "subsurface amount must be in [0, 1]"},
		{"subsurface: {amount: 0.2, radius: -1}", "materials.m.subsurface.radius", "subsurface radius must be >= 0"},
	} {
		src := "version: 1\nmaterials:\n  m:\n    " + tc.material + "\nparts:\n  - {name: a, primitive: box, size: [1, 1, 1], material: m}\n"
		_, ds := cadcore.Parse("bad.cad.yaml", []byte(src))
		if len(ds) != 1 || ds[0].Field != tc.field || !strings.Contains(ds[0].Message, tc.want) {
			t.Errorf("%s: diags = %+v, want one on %s containing %q", tc.material, ds, tc.field, tc.want)
		}
	}
	src := "version: 1\nmaterials:\n  m:\n    sheen: {color: '#zzzzzz'}\nparts:\n  - {name: a, primitive: box, size: [1, 1, 1], material: m}\n"
	doc, ds := cadcore.Parse("bad.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse diags: %+v", ds)
	}
	if _, cds := Compile(doc); len(cds) != 1 || cds[0].Field != "materials.m.sheen.color" || cds[0].Severity != diag.Error {
		t.Errorf("bad sheen color diags = %+v, want one error on materials.m.sheen.color", cds)
	}
}

// TestParseMaterialTexture validates shorthand and mapping procedural texture declarations on CAD materials and reports invalid keys, presets, sizes, and colours.
func TestParseMaterialTexture(t *testing.T) {
	good := `version: 1
materials:
  oak:
    color: '#be885c'
    roughness: 0.48
    texture: wood
  brass:
    color: '#dfb46f'
    metallic: 0.9
    texture:
      preset: brushed-metal
      wearColor: '#f2d69b'
      grimeColor: '#3a2c16'
      scale: 2.5
      size: 256
      seed: 7
      bump: 0.4
      edgeWear: 0.25
      creviceGrime: 0.2
parts:
  - {name: top, primitive: box, size: [1, 0.1, 0.6], material: oak}
  - {name: trim, primitive: box, size: [1, 0.05, 0.05], move: [0, 0.1, 0], material: brass}
`
	doc, ds := cadcore.Parse("textured.cad.yaml", []byte(good))
	if len(ds) != 0 {
		t.Fatalf("parse diags = %+v", ds)
	}
	var seen []string
	asm, cds := CompileWith(doc, CompileOptions{
		SynthesizeTexture: func(_ context.Context, name string, base scenemodel.Material, spec TextureSpec) (scenemodel.Material, error) {
			seen = append(seen, name+":"+spec.Preset)
			return base, nil
		},
	})
	if len(cds) != 0 {
		t.Fatalf("compile diags = %+v", cds)
	}
	if len(asm.Parts) != 2 || len(seen) != 2 || seen[0] != "oak:wood" || seen[1] != "brass:brushed-metal" {
		t.Errorf("synthesized = %v, want [oak:wood brass:brushed-metal]", seen)
	}

	for _, tc := range []struct{ material, field, want string }{
		{"texture: lava", "materials.m.texture", `unknown texture preset "lava"`},
		{"texture: {preset: lava}", "materials.m.texture.preset", `unknown texture preset "lava"`},
		{"texture: {scale: 2}", "materials.m.texture", "texture requires a preset"},
		{"texture: {preset: wood, scale: 0}", "materials.m.texture.scale", "texture scale must be > 0"},
		{"texture: {preset: wood, size: 300}", "materials.m.texture.size", "power of two"},
		{"texture: {preset: wood, bump: -0.5}", "materials.m.texture.bump", "texture bump must be >= 0"},
		{"texture: {preset: wood, edgeWear: 1.5}", "materials.m.texture.edgeWear", "texture edgeWear must be in [0, 1]"},
		{"texture: {preset: wood, foo: 1}", "materials.m.texture.foo", `unknown texture key "foo"`},
	} {
		src := "version: 1\nmaterials:\n  m:\n    " + tc.material + "\nparts:\n  - {name: a, primitive: box, size: [1, 1, 1], material: m}\n"
		_, bad := cadcore.Parse("bad.cad.yaml", []byte(src))
		if len(bad) != 1 || bad[0].Field != tc.field || !strings.Contains(bad[0].Message, tc.want) {
			t.Errorf("%s: diags = %+v, want one on %s containing %q", tc.material, bad, tc.field, tc.want)
		}
	}
}

// TestCompileGlass keeps the color of glass in the glass: the surface is clear and light takes the color over the way it goes through the parts, half as far again as a line goes through on average for window glass, or over colorDepth.
func TestCompileGlass(t *testing.T) {
	src := `version: 1
units: mm
materials:
  bottle: {color: '#2f8040', transmission: 1}
  ruby: {color: '#c01838', transmission: 1, ior: 1.77, colorDepth: 5, roughness: 0.1}
  spare: {color: '#c01838', transmission: 1}
  milk: {color: '#808080', transmission: 0.5}
  window_glass: {color: '#88aacc'}
  glass_lamp: {color: '#88aacc'}
  glass: {color: '#88aacc', emissive: '#ffffff'}
parts:
  - {name: a, primitive: box, size: [30, 30, 30], material: bottle, edges: false}
  - {name: b, primitive: box, size: [30, 30, 30], material: ruby, edges: false, move: [50, 0, 0]}
  - {name: c, primitive: box, size: [30, 30, 30], material: milk, edges: false, move: [100, 0, 0]}
`
	doc, ds := cadcore.Parse("glass.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse: %+v", ds)
	}
	asm, cds := Compile(doc)
	if len(cds) != 0 {
		t.Fatalf("compile: %+v", cds)
	}
	near := func(a float32, b float64) bool { return math.Abs(float64(a)-b) < 1e-6 }
	of := func(name string) scenemodel.Material { return asm.MaterialMap[name].Material }
	green, err := parseHexColorLinear("#2f8040")
	if err != nil {
		t.Fatal(err)
	}
	red, err := parseHexColorLinear("#c01838")
	if err != nil {
		t.Fatal(err)
	}
	if m := of("bottle"); m.BaseColor.X != 1 || m.BaseColor.Y != 1 || m.Roughness > 0.05 || !near(m.Volume.ThicknessFactor, 0.03) || math.Abs(float64(glassvolume.After(&m, 0.03).Y-green.Y)) > 1e-4 {
		t.Errorf("bottle: %+v", m)
	}
	if m := of("ruby"); !near(m.IOR, 1.77) || !near(m.Roughness, 0.1) || math.Abs(float64(m.Volume.ThicknessFactor)-0.02*1.77*1.77/1.5) > 1e-6 || math.Abs(float64(glassvolume.After(&m, 0.005).X-red.X)) > 1e-4 {
		t.Errorf("ruby: %+v", m)
	}
	if m := of("milk"); m.BaseColor.X < 0.5 || m.BaseColor.X > 0.7 {
		t.Errorf("half of the light goes through milk: its surface has the color %v", m.BaseColor)
	}
	if m := of("window_glass"); m.Transmission != 1 || m.Roughness > 0.05 {
		t.Errorf("a material named window_glass: %+v", m)
	}
	for _, name := range []string{"glass_lamp", "glass"} {
		if m := of(name); m.Transmission != 0 {
			t.Errorf("%s, a lamp, is glass: %+v", name, m)
		}
	}
	for src, want := range map[string]string{
		"{ior: 1.5}":                          "add transmission",
		"{transmission: 1, ior: 0.5}":         "window glass",
		"{transmission: 1, colorDepth: 0}":    "",
		"{transmission: 0, colorDepth: 0.01}": "add transmission",
	} {
		_, ds := cadcore.Parse("bad.cad.yaml", []byte("version: 1\nmaterials:\n  m: "+src+"\nparts:\n  - {name: a, primitive: box, size: [1, 1, 1]}\n"))
		if len(ds) != 1 || !strings.Contains(ds[0].Fix, want) {
			t.Errorf("%s: %+v, want one error whose fix says %q", src, ds, want)
		}
	}
}

// TestCompileGlassOnWall checks that glass by name is glass only where there is something to see through it: a pane on a wall and a lamp let into one stay what they were, a pane in front of a dial or an opening does not, and a file that says transmission always gets it.
func TestCompileGlassOnWall(t *testing.T) {
	src := `version: 1
materials:
  wall: {color: '#e6ddcc'}
  window_glass: {color: '#1a2530'}
  glass: {color: '#dfeeee'}
  shop_glass: {color: '#dfeeee'}
  clear_glass: {color: '#dfeeee', transmission: 1}
  plain_glass: {color: '#dfeeee', ior: 1.5}
parts:
  - {name: house, primitive: box, size: [6, 3, 5], material: wall, move: [0, 1.5, 0]}
  - {name: frame, primitive: box, size: [1.3, 1.2, 0.08], material: wall, move: [-1.8, 1.7, 2.52]}
  - {name: pane, primitive: box, size: [1.1, 1, 0.06], material: window_glass, move: [-1.8, 1.7, 2.56]}
  - {name: gap, primitive: box, size: [1.1, 1, 0.02], material: window_glass, move: [1.8, 1.7, 2.58]}
  - {name: said, primitive: box, size: [1.1, 1, 0.06], material: clear_glass, move: [-1.8, 0.6, 2.52]}
  - {name: bent, primitive: box, size: [1.1, 1, 0.06], material: plain_glass, move: [1.8, 0.6, 2.52]}
  - {name: dial, primitive: cylinder, radius: 0.5, height: 0.04, material: wall, move: [10, 0, 0]}
  - {name: cover, primitive: cylinder, radius: 0.45, height: 0.02, material: glass, move: [10, 0.06, 0]}
  - {name: back, primitive: box, size: [3, 2, 0.2], material: wall, move: [20, 1, 0]}
  - {name: front, primitive: box, size: [3, 2, 0.02], material: shop_glass, move: [20, 1, 1]}
`
	doc, ds := cadcore.Parse("glass.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse: %+v", ds)
	}
	asm, cds := Compile(doc)
	if len(cds) != 0 {
		t.Fatalf("compile: %+v", cds)
	}
	for name, want := range map[string]float32{"window_glass": 0, "glass": 1, "shop_glass": 1, "clear_glass": 1, "plain_glass": 1} {
		if got := asm.MaterialMap[name].Material; got.Transmission != want {
			t.Errorf("%s: %+v, want transmission %g", name, got, want)
		}
	}
	dark, err := parseHexColorLinear("#1a2530")
	if err != nil {
		t.Fatal(err)
	}
	if got := asm.MaterialMap["window_glass"].Material; got.BaseColor != dark || got.Roughness != 0.45 || got.Volume != (scenemodel.MaterialVolume{}) {
		t.Errorf("the window on the wall: %+v, want its own color", got)
	}
}
