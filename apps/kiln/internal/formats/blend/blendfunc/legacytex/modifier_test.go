package legacytex

import "testing"

func TestModifierPathMatchesBlender(t *testing.T) {
	for _, suite := range []string{"modifier_image", "modifier_procedural"} {
		testModifierSuite(t, loadGolden(t, suite), loadGolden(t, "modifier_image").in("image"))
	}
}

func testModifierSuite(t *testing.T, g *golden, pix floats) {
	pts := g.in("p")
	const w, h = 5, 3
	fimg := &ImageBuffer{Width: w, Height: h, Float: pix}
	bimg := &ImageBuffer{Width: w, Height: h, Bytes: make([]uint8, len(pix))}
	for i, v := range pix {
		// Blender's unit_float_to_uchar_clamp, in float32.
		bimg.Bytes[i] = uint8(float32(float32(255*v) + 0.5))
	}
	for _, tc := range g.Cases {
		p := params{}
		var typ Type
		var img *ImageBuffer
		for k, v := range tc.Params {
			switch k {
			case "type":
				typ = map[string]Type{"IMAGE": Image, "CLOUDS": Clouds, "MAGIC": Magic}[v.(string)]
			case "image":
				img = map[string]*ImageBuffer{"float": fimg, "byte": bimg}[v.(string)]
			default:
				p[k] = v
			}
		}
		tex := textureFromParams(typ, p)
		tex.Image = img
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			r := tex.Evaluate(pts.vec3(i)).ForModifier()
			c.near("tin", i, r.Intensity, tc.Out["tin"][i])
			for a := 0; a < 3; a++ {
				c.near("rgb", 3*i+a, r.RGBA[a], tc.Out["rgb"][3*i+a])
			}
		}
		c.done()
	}
}
