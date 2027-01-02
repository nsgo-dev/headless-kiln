package scenetemple

import (
	"context"
	"image"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestFineColors checks a colour map baked larger than the other maps against one where every texel was measured: as sharp at the edges, and the same where nothing changes. The other maps are those of a bake at their own size.
func TestFineColors(t *testing.T) {
	const striped = `version: 1
resolution: 40
materials: [{name: shirt, color: '#406080', roughness: 0.8, aoDarken: 0.4}]
primitives:
  - {shape: panel, material: shirt, thickness: .03, wrap: [[.3, 1.2], [.3, .9]], outline: [[-.5,0],[.5,0],[.5,.25],[-.5,.25]], trim: {width: .03, color: '#d9a441'}}
  - {shape: sphere, pos: [0, .9, 0], radius: .2, color: '#c02020'}
`
	for _, c := range []struct{ name, src string }{{"a hem", striped}, {"coats that look round", reachSrc}} {
		bake := func(size, colors int) (base, normal, orm *image.NRGBA) {
			f := compilePBRSculpt(t, c.src)
			sc, xf := prepSculptForBake(t, f, 256)
			if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, ColorSize: colors, BakeAO: true, BakeORM: true, BakeNormals: true, ModulateBaseColor: true}); err != nil {
				t.Fatal(err)
			}
			m := &sc.Built.Drawables[0].Parts[0].Material
			return m.BaseColorTexture.Image.(*image.NRGBA), m.NormalTexture.Image.(*image.NRGBA), m.MetallicRoughnessTexture.Image.(*image.NRGBA)
		}
		exact, _, _ := bake(256, 0)
		coarse, normal, orm := bake(128, 0)
		fine, n, o := bake(128, 256)
		if !reflect.DeepEqual(n, normal) || !reflect.DeepEqual(o, orm) {
			t.Errorf("%s: the larger colour map changes the other maps", c.name)
		}
		if fine.Rect.Dx() != 256 {
			t.Fatalf("%s: a colour map of %d texels", c.name, fine.Rect.Dx())
		}
		// off counts the texels whose colour is more than 6 of 255 from that of a bake of every texel.
		off := func(at func(x, y int) []uint8) int {
			n := 0
			for y := range 256 {
				for x := range 256 {
					a, b := exact.Pix[exact.PixOffset(x, y):], at(x, y)
					for k := range 3 {
						if d := int(a[k]) - int(b[k]); d > 6 || d < -6 {
							n++
							break
						}
					}
				}
			}
			return n
		}
		got := off(func(x, y int) []uint8 { return fine.Pix[fine.PixOffset(x, y):] })
		half := off(func(x, y int) []uint8 { return coarse.Pix[coarse.PixOffset(x/2, y/2):] })
		t.Logf("%s: %d texels off, %d with colours of half the size", c.name, got, half)
		if got > 256*256/200 || 5*got > half {
			t.Errorf("%s: %d of the larger map's texels are off, %d with colours of half the size", c.name, got, half)
		}
	}
}
