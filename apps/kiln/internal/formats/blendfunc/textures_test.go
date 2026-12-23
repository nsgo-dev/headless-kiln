package blendfunc

import (
	"strings"
	"testing"
)

func colorParam(p params, k string) Color {
	v := p[k].([]any)
	return Color{float32(v[0].(float64)), float32(v[1].(float64)), float32(v[2].(float64)), float32(v[3].(float64))}
}

func TestTexturesMatchBlender(t *testing.T) {
	g := loadGolden(t, "textures")
	pos, w := g.in("position"), g.in("w")
	for _, tc := range g.Cases {
		p := tc.Params
		c := newChecker(t, tc.Name)
		fac, color := tc.Out["fac"], tc.Out["color"]
		kind, _, _ := strings.Cut(tc.Name, "/")
		if kind == "magic" {
			// Magic feeds sinf and cosf through up to ten levels scaled by the distortion, so the last-bit differences between Blender's libm and Go's grow to about 2e-5.
			c = newCheckerTol(t, tc.Name, 3*goldenTol)
		}
		for i := 0; i < g.N; i++ {
			v := pos.vec3(i)
			switch kind {
			case "white_noise":
				val, col := WhiteNoiseTexture(p.i("dimensions"), v, w[i])
				c.near("value", i, val, tc.Out["value"][i])
				c.near3("color", i, col, color.vec3(i))
			case "wave":
				wp := WaveParams{Type: WaveType(p.i("type")), Profile: WaveProfile(p.i("profile")), Scale: p.f("scale"),
					Distortion: p.f("distortion"), Detail: p.f("detail"), DetailScale: p.f("detail_scale"),
					DetailRoughness: p.f("detail_roughness"), PhaseOffset: p.f("phase")}
				wp.BandsDirection, wp.RingsDirection = WaveDirection(p.i("direction")), WaveDirection(p.i("direction"))
				f := WaveTexture(wp, v)
				c.near("fac", i, f, fac[i])
				if color != nil {
					c.nearColor("color", i, Color{f, f, f, 1}, color.color(i))
				}
			case "magic":
				f, col := MagicTexture(v, p.f("scale"), p.i("depth"), p.f("distortion"))
				c.near("fac", i, f, fac[i])
				c.nearColor("color", i, Color{col.X, col.Y, col.Z, 1}, color.color(i))
			case "gradient":
				f := GradientTexture(goldenGradient[p.i("type")], v)
				c.near("fac", i, f, fac[i])
				if color != nil {
					c.nearColor("color", i, Color{f, f, f, 1}, color.color(i))
				}
			case "checker":
				f, col := CheckerTexture(v, p.f("scale"), colorParam(p, "color1"), colorParam(p, "color2"))
				c.near("fac", i, f, fac[i])
				c.nearColor("color", i, col, color.color(i))
			case "brick":
				b := BrickParams{Scale: p.f("scale"), MortarSize: p.f("mortar_size"), MortarSmooth: p.f("mortar_smooth"),
					Bias: p.f("bias"), BrickWidth: p.f("brick_width"), RowHeight: p.f("row_height"), Offset: p.f("offset"),
					OffsetFrequency: p.i("offset_frequency"), Squash: p.f("squash"), SquashFrequency: p.i("squash_frequency"),
					Color1: colorParam(p, "color1"), Color2: colorParam(p, "color2"), Mortar: colorParam(p, "mortar")}
				f, col := BrickTexture(b, v)
				c.near("fac", i, f, fac[i])
				c.nearColor("color", i, col, color.color(i))
			default:
				t.Fatalf("unknown case %s", tc.Name)
			}
		}
		c.done()
	}
}

// goldenGradient is the type of each gradient case, numbered in the order testdata/gen/textures.py lists the types.
var goldenGradient = []GradientType{GradientLinear, GradientQuadratic, GradientEasing, GradientDiagonal, GradientSpherical, GradientQuadraticSphere, GradientRadial}
