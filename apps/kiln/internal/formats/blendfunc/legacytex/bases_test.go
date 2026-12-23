package legacytex

import "testing"

func TestBasesMatchBlender(t *testing.T) {
	g := loadGolden(t, "bases")
	pts := g.in("p")
	for _, tc := range g.Cases {
		p := tc.Params
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			x, y, z := pts[3*i], pts[3*i+1], pts[3*i+2]
			switch kind := tc.Name[:3]; kind {
			case "noi":
				c.near("v", i, float32(2*genericNoise(1, x, y, z, false, Basis(p.i("basis"))))-1, tc.Out["v"][i])
			case "fbm", "mul", "het", "hyb", "rid":
				b := Basis(p.i("basis"))
				h, lac, oct, ofs, gain := p.f("h"), p.f("lacunarity"), p.f("octaves"), p.f("offset"), p.f("gain")
				var v float32
				switch kind {
				case "fbm":
					v = fBM(x, y, z, h, lac, oct, b)
				case "mul":
					v = multiFractal(x, y, z, h, lac, oct, b)
				case "het":
					v = heteroTerrain(x, y, z, h, lac, oct, ofs, b)
				case "hyb":
					v = hybridMultiFractal(x, y, z, h, lac, oct, ofs, gain, b)
				default:
					v = ridgedMultiFractal(x, y, z, h, lac, oct, ofs, gain, b)
				}
				c.near("v", i, v, tc.Out["v"][i])
			case "var":
				c.near("v", i, variableLacunarity(x, y, z, p.f("distortion"), Basis(p.i("b1")), Basis(p.i("b2"))), tc.Out["v"][i])
			case "vor":
				da, pa := Voronoi(x, y, z, Metric(p.i("metric")), p.f("exponent"))
				for k := 0; k < 4; k++ {
					c.near("da", 4*i+k, da[k], tc.Out["da"][4*i+k])
					if pw := tc.Out["pa"]; pw != nil {
						for a := 0; a < 3; a++ {
							c.near("pa", 12*i+3*k+a, pa[k][a], pw[12*i+3*k+a])
						}
					}
				}
			case "cel":
				c.near("v", i, float32(2*cellNoise(x, y, z))-1, tc.Out["v"][i])
				cv := CellVector(x, y, z)
				for a := 0; a < 3; a++ {
					c.near("vec", 3*i+a, cv[a], tc.Out["vec"][3*i+a])
				}
			}
		}
		c.done()
	}
}
