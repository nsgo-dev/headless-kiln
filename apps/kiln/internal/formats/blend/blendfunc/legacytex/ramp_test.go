package legacytex

import "testing"

// linearRamp is a linear RGB colour ramp over sorted stops of position and RGBA, constant past the ends, standing in for blendfunc's colour ramp.
func linearRamp(stops [][5]float32) func(float32) [4]float32 {
	return func(t float32) [4]float32 {
		var out [4]float32
		if t <= stops[0][0] {
			copy(out[:], stops[0][1:])
			return out
		}
		last := stops[len(stops)-1]
		if t >= last[0] {
			copy(out[:], last[1:])
			return out
		}
		for i := 1; i < len(stops); i++ {
			if t < stops[i][0] {
				a, b := stops[i-1], stops[i]
				f := (t - a[0]) / (b[0] - a[0])
				for c := 0; c < 4; c++ {
					out[c] = float32((1-f)*a[c+1]) + float32(f*b[c+1])
				}
				break
			}
		}
		return out
	}
}

func TestRampMatchesBlender(t *testing.T) {
	g := loadGolden(t, "ramp")
	pts := g.in("p")
	for _, tc := range g.Cases {
		p := params{}
		var stops [][5]float32
		var typ Type
		for k, v := range tc.Params {
			switch k {
			case "stops":
				for _, s := range v.([]any) {
					var st [5]float32
					for i, f := range s.([]any) {
						st[i] = float32(f.(float64))
					}
					stops = append(stops, st)
				}
			case "type":
				typ = map[string]Type{"CLOUDS": Clouds, "MAGIC": Magic, "BLEND": Blend}[v.(string)]
			default:
				p[k] = v
			}
		}
		tex := textureFromParams(typ, p)
		tex.Ramp = linearRamp(stops)
		c := newChecker(t, tc.Name)
		for i := 0; i < g.N; i++ {
			r := tex.Evaluate(pts.vec3(i))
			c.near("tin", i, r.Intensity, tc.Out["tin"][i])
			for a := 0; a < 3; a++ {
				c.near("rgb", 3*i+a, r.RGBA[a], tc.Out["rgb"][3*i+a])
			}
		}
		c.done()
	}
}
