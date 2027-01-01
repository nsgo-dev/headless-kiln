package authorbuild

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

const cupCAD = `version: 1
name: cup
materials:
  blue: {color: '#1450b8', texture: {preset: glaze, size: 256, KEYS}}
  oak: {color: '#96653a', roughness: 0.6}
parts:
  - {name: cup, material: blue, primitive: revolve, segments: 32, profile: [[0, 0], [0.04, 0], {smooth: [[0.05, 0.03], [0.045, 0.07], [0.05, 0.1]]}, [0.045, 0.1], [0.03, 0.01], [0, 0.01]]}
  - {name: board, material: oak, primitive: box, size: [0.2, 0.02, 0.2], move: [0, -0.01, 0]}
`

func buildCup(t *testing.T, keys string) (*sceneclothedit1.Scene, string) {
	t.Helper()
	src := strings.Replace(cupCAD, ", KEYS", keys, 1)
	sc, _, ds, err := CompileCADWithEnv(&SourceEnv{Ctx: context.Background()}, "cup.cad.yaml", []byte(src), nil, "", "", nil)
	msg := ""
	for _, d := range ds {
		msg += d.Message + "\n"
	}
	if err != nil {
		return nil, msg + err.Error()
	}
	return sc, msg
}

// TestCADGlaze checks that texture: glaze draws its maps on the built part and leaves no mark in the file, and that wearColor is the clay of its foot.
func TestCADGlaze(t *testing.T) {
	maps := func(keys string) (base, orm *image.NRGBA) {
		t.Helper()
		sc, msg := buildCup(t, keys)
		if sc == nil || msg != "" {
			t.Fatalf("%q: %s", keys, msg)
		}
		if err := UnwrapCAD(sc); err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				p := &d.Parts[i]
				if strings.Contains(p.Material.Extras, "Glaze") {
					t.Errorf("%s: the material keeps the mark %s", d.Object, p.Material.Extras)
				}
				if p.Material.BaseColorTexture == nil {
					continue
				}
				if d.Object == "board" {
					t.Error("the board is glazed too")
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Errorf("%s: %d UVs for %d vertices", d.Object, len(p.Mesh.UVs), len(p.Mesh.Positions))
				}
				base, orm = p.Material.BaseColorTexture.Image.(*image.NRGBA), p.Material.MetallicRoughnessTexture.Image.(*image.NRGBA)
			}
		}
		if base == nil {
			t.Fatalf("%q: no part is glazed", keys)
		}
		return base, orm
	}
	base, orm := maps("")
	if side := base.Bounds().Dx(); side != 256 {
		t.Errorf("the maps are %d texels wide, want the 256 the file asks for", side)
	}
	if again, _ := maps(""); !bytes.Equal(base.Pix, again.Pix) {
		t.Error("the second build glazes the cup differently")
	}
	green, _ := maps(", wearColor: '#20c040'")
	bare, turned := 0, 0
	for i := 0; i < len(orm.Pix); i += 4 {
		if orm.Pix[i+1] < 210 {
			continue
		}
		bare++
		if c := (color.NRGBA{green.Pix[i], green.Pix[i+1], green.Pix[i+2], 255}); c.G > c.R+40 && c.G > c.B+40 {
			turned++
		}
	}
	if bare == 0 || turned < bare*9/10 {
		t.Errorf("%d of %d texels of bare clay take wearColor", turned, bare)
	}
}

func TestCADGlazeRefusesWear(t *testing.T) {
	for _, keys := range []string{", edgeWear: 0.5", ", creviceGrime: 0.5", ", grimeColor: '#202020'", ", wearColor: 'clay'"} {
		if _, msg := buildCup(t, keys); msg == "" {
			t.Errorf("glaze takes %q", keys)
		}
	}
}
