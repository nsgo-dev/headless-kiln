package authorbuild

import (
	"bytes"
	"context"
	"image"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

const bracketCAD = `version: 1
name: bracket
units: mm
materials:
  steel: {color: '#8b8e92', metallic: 1, roughness: 0.42, coats: [STEEL]}
  concrete: {color: '#b3afa6', roughness: 0.9, coats: [CONCRETE]}
  oak: {color: '#96653a'}
parts:
  - {name: wall, material: concrete, primitive: box, size: [300, 400, 40], move: [0, 200, -20]}
  - {name: plate, material: steel, primitive: box, size: [140, 200, 10], move: [0, 270, 5]}
  - {name: shelf, material: steel, primitive: box, size: [140, 10, 160], move: [0, 300, 85]}
  - {name: crate, material: oak, primitive: box, size: [60, 60, 60], move: [0, 335, 80]}
`

func buildBracket(t *testing.T, steel, concrete string) (*sceneclothedit1.Scene, string) {
	t.Helper()
	src := strings.NewReplacer("STEEL", steel, "CONCRETE", concrete).Replace(bracketCAD)
	sc, _, ds, err := CompileCADWithEnv(&SourceEnv{Ctx: context.Background()}, "bracket.cad.yaml", []byte(src), nil, "", "", nil)
	msg := ""
	for _, d := range ds {
		msg += d.Message + "\n"
	}
	if err != nil || msg != "" {
		if err != nil {
			msg += err.Error()
		}
		return nil, msg
	}
	if err := UnwrapCAD(sc); err != nil {
		return nil, err.Error()
	}
	return sc, ""
}

// TestCADCoats checks that a cad material's coats grow on the built model and stain what the coated part hangs on, and leave other parts and the files' extras alone.
func TestCADCoats(t *testing.T) {
	build := func() map[string]*image.NRGBA {
		t.Helper()
		sc, msg := buildBracket(t, "{where: rust}", "{where: rust, from: steel}")
		if msg != "" {
			t.Fatal(msg)
		}
		maps := map[string]*image.NRGBA{}
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				p := &d.Parts[i]
				if p.Material.Extras != "" {
					t.Errorf("%s: the material keeps the mark %s", d.Object, p.Material.Extras)
				}
				if p.Material.BaseColorTexture != nil {
					maps[d.Object] = p.Material.BaseColorTexture.Image.(*image.NRGBA)
				}
			}
		}
		return maps
	}
	maps := build()
	if maps["plate"] == nil || maps["plate"] != maps["wall"] || maps["crate"] != nil {
		t.Fatalf("the steel and the concrete share one atlas and the crate has none: %v %v %v", maps["plate"] != nil, maps["wall"] != nil, maps["crate"] != nil)
	}
	rust, grey := 0, 0
	for pix := maps["plate"].Pix; len(pix) > 0; pix = pix[4:] {
		if r, b := int(pix[0]), int(pix[2]); r > 2*b && r > 60 {
			rust++
		} else if r < b+4 {
			grey++
		}
	}
	if all := len(maps["plate"].Pix) / 4; rust < all/50 || grey < all/50 {
		t.Errorf("%d texels of rust and %d of bare steel of %d", rust, grey, all)
	}
	if !bytes.Equal(build()["plate"].Pix, maps["plate"].Pix) {
		t.Error("the second build rusts differently")
	}
}

func TestCADCoatErrors(t *testing.T) {
	for _, c := range []struct{ steel, want string }{
		{"{where: rust, from: brass}", `from names "brass"`},
		{"{where: nowhere}", "unknown place"},
		{"{where: low, color: '#202020'}", "detail of a sculpt"},
		{"{amount: 0.5}", "needs a name or a color"},
		{"{where: rust, depth: 1}", "unknown coat key"},
		{"{where: cavity, color: '#202020', from: concrete}", "grows by water"},
	} {
		if _, msg := buildBracket(t, c.steel, "dust"); !strings.Contains(msg, c.want) {
			t.Errorf("%s: %q, want it to say %q", c.steel, msg, c.want)
		}
	}
}
