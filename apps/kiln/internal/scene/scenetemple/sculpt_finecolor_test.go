package scenetemple

import (
	"context"
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestFineColors checks a colour map baked larger than the other maps against one where every texel was measured: as sharp at the edges, and the same where nothing changes. The other maps are those of a bake at their own size, but for the normal map of a cloth whose weave is too fine for that, which is as large and as sharp as the colours.
func TestFineColors(t *testing.T) {
	const striped = `version: 1
resolution: 40
materials: [{name: shirt, color: '#406080', roughness: 0.8, aoDarken: 0.4}]
primitives:
  - {shape: panel, material: shirt, thickness: .03, wrap: [[.3, 1.2], [.3, .9]], outline: [[-.5,0],[.5,0],[.5,.25],[-.5,.25]], trim: {width: .03, color: '#d9a441'}}
  - {shape: sphere, pos: [0, .9, 0], radius: .2, color: '#c02020'}
`
	woven := strings.Replace(striped, "name: shirt,", "name: shirt, surface: cloth, surfaceScale: 4,", 1)
	for _, c := range []struct {
		name, src string
		weave     bool
	}{{"a hem", striped, false}, {"coats that look round", reachSrc, false}, {"a weave", woven, true}} {
		bake := func(size, colors int) (base, normal, orm *image.NRGBA) {
			f := compilePBRSculpt(t, c.src)
			sc, xf := prepSculptForBake(t, f, 256)
			if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: size, ColorSize: colors, BakeAO: true, BakeORM: true, BakeNormals: true, ModulateBaseColor: true}); err != nil {
				t.Fatal(err)
			}
			m := &sc.Built.Drawables[0].Parts[0].Material
			return m.BaseColorTexture.Image.(*image.NRGBA), m.NormalTexture.Image.(*image.NRGBA), m.MetallicRoughnessTexture.Image.(*image.NRGBA)
		}
		exact, slopes, _ := bake(256, 0)
		coarse, normal, orm := bake(128, 0)
		fine, n, o := bake(128, 256)
		if !c.weave && !reflect.DeepEqual(n, normal) || !reflect.DeepEqual(o, orm) {
			t.Errorf("%s: the larger colour map changes the other maps", c.name)
		}
		if fine.Rect.Dx() != 256 {
			t.Fatalf("%s: a colour map of %d texels", c.name, fine.Rect.Dx())
		}
		// off counts the texels of a map that are more than 6 of 255 from those of want, the bake of every texel; one of half the size gives each of its texels to four.
		off := func(want, img *image.NRGBA) int {
			n, by := 0, 256/img.Rect.Dx()
			for y := range 256 {
				for x := range 256 {
					a, b := want.Pix[want.PixOffset(x, y):], img.Pix[img.PixOffset(x/by, y/by):]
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
		got, half := off(exact, fine), off(exact, coarse)
		if c.weave {
			if got, half := off(slopes, n), off(slopes, normal); got > 256*256/50 || 5*got > half {
				t.Errorf("%s: %d texels of the larger normal map are off, %d of one of half the size", c.name, got, half)
			}
		}
		if got > 256*256/50 || 5*got > half {
			t.Errorf("%s: %d of the larger map's texels are off, %d with colours of half the size", c.name, got, half)
		}
	}
}
