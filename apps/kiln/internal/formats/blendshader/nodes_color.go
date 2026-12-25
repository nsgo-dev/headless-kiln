package blendshader

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
)

// Colour nodes, ported from Cycles' svm/mix.h, svm/invert.h, svm/gamma.h, svm/brightness.h, svm/hsv.h, svm/ramp.h, svm/ramp_util.h and svm/sepcomb_color.h, with colour ramps and curves sampled into tables as Blender's Cycles sync does (intern/cycles/blender/util.h).

func init() {
	register(mixNode, "ShaderNodeMix")
	register(mixRGB, "ShaderNodeMixRGB")
	register(invertNode, "ShaderNodeInvert")
	register(gammaNode, "ShaderNodeGamma")
	register(brightContrast, "ShaderNodeBrightContrast")
	register(hueSaturation, "ShaderNodeHueSaturation")
	register(rgbToBW, "ShaderNodeRGBToBW")
	register(colorRamp, "ShaderNodeValToRGB")
	register(rgbCurves, "ShaderNodeRGBCurve")
	register(vectorCurves, "ShaderNodeVectorCurve")
	register(floatCurve, "ShaderNodeFloatCurve")
	register(separateColor, "ShaderNodeSeparateColor", "ShaderNodeSeparateRGB", "ShaderNodeSeparateHSV")
	register(combineColor, "ShaderNodeCombineColor", "ShaderNodeCombineRGB", "ShaderNodeCombineHSV")
}

func rgba(v vec) blendfunc.Color { return blendfunc.Color{R: v.X, G: v.Y, B: v.Z, A: 1} }

// mixNode is the Mix node in its Float, Vector (uniform or per-axis factor) and Color modes.
func mixNode(x *nc) {
	st := x.n.v.Get("storage")
	dataType := sockType(st.Int("data_type"))
	nonUniform := st.Int("factor_mode") == 1
	clampFac, clampRes := x.propBool("clamp_factor", st.Int("clamp_factor") != 0), x.propBool("clamp_result", st.Int("clamp_result") != 0)
	mode := blendfunc.BlendMode(st.Int("blend_type"))
	switch dataType {
	case sockVector:
		fac := x.get("Factor_Float")
		if nonUniform {
			fac = x.get("Factor_Vector")
		}
		a, b := x.get("A_Vector"), x.get("B_Vector")
		r := x.out("Result_Vector")
		x.run(func(e *ectx) {
			t := e.v(fac)
			if !nonUniform {
				t = vec{X: t.X, Y: t.X, Z: t.X}
			}
			e.vals[r] = blendfunc.MixVectorNonUniform(t, e.v(a), e.v(b), clampFac)
		})
	case sockColor:
		fac, a, b := x.get("Factor_Float"), x.get("A_Color"), x.get("B_Color")
		r := x.out("Result_Color")
		x.run(func(e *ectx) {
			c := blendfunc.MixColor(mode, e.f(fac), rgba(e.v(a)), rgba(e.v(b)), clampFac, clampRes)
			e.vals[r] = c.RGB()
		})
	case sockRotation:
		x.approx("rot", "rotation mixing is not evaluated; the result reads as zero")
		x.out("Result_Rotation")
		x.run(func(e *ectx) {})
	default:
		fac, a, b := x.get("Factor_Float"), x.get("A_Float"), x.get("B_Float")
		r := x.out("Result_Float")
		x.run(func(e *ectx) { e.vals[r] = vec{X: blendfunc.MixFloat(e.f(fac), e.f(a), e.f(b), clampFac)} })
	}
}

// mixRGB is the legacy MixRGB node, whose factor Cycles always clamps; its Use Alpha option is not read by Cycles either.
func mixRGB(x *nc) {
	mode := blendfunc.BlendMode(x.n.v.Int("custom1"))
	clampRes := x.propBool("use_clamp", x.n.v.Int("custom2")&2 != 0)
	fac, a, b := x.get("Fac"), x.get("Color1"), x.get("Color2")
	r := x.out("Color")
	x.run(func(e *ectx) {
		e.vals[r] = blendfunc.MixColor(mode, e.f(fac), rgba(e.v(a)), rgba(e.v(b)), true, clampRes).RGB()
	})
}

func invertNode(x *nc) {
	fac, col := x.get("Fac"), x.get("Color")
	r := x.out("Color")
	x.run(func(e *ectx) {
		f, c := e.f(fac), e.v(col)
		inv := func(v float32) float32 { return f*(1-v) + (1-f)*v }
		e.vals[r] = vec{X: inv(c.X), Y: inv(c.Y), Z: inv(c.Z)}
	})
}

func gammaNode(x *nc) {
	col, g := x.get("Color"), x.get("Gamma")
	r := x.out("Color")
	x.run(func(e *ectx) {
		c, gm := e.v(col), e.f(g)
		if gm == 0 {
			e.vals[r] = vec{X: 1, Y: 1, Z: 1}
			return
		}
		pw := func(v float32) float32 {
			if v > 0 {
				return float32(math.Pow(float64(v), float64(gm)))
			}
			return v
		}
		e.vals[r] = vec{X: pw(c.X), Y: pw(c.Y), Z: pw(c.Z)}
	})
}

func brightContrast(x *nc) {
	col, br, co := x.get("Color"), x.get("Bright"), x.get("Contrast")
	r := x.out("Color")
	x.run(func(e *ectx) {
		c, b, k := e.v(col), e.f(br), e.f(co)
		a, o := 1+k, b-k*0.5
		e.vals[r] = vec{X: max(a*c.X+o, 0), Y: max(a*c.Y+o, 0), Z: max(a*c.Z+o, 0)}
	})
}

func hueSaturation(x *nc) {
	hue, sat, val, fac, col := x.get("Hue"), x.get("Saturation"), x.get("Value"), x.get("Fac"), x.get("Color")
	r := x.out("Color")
	x.run(func(e *ectx) {
		in := e.v(col)
		h := blendfunc.RGBToHSV(in)
		hh := h.X + e.f(hue) + 0.5
		h.X = hh - float32(math.Floor(float64(hh)))
		h.Y = clamp01(h.Y * e.f(sat))
		h.Z *= e.f(val)
		c := blendfunc.HSVToRGB(h)
		f := e.f(fac)
		e.vals[r] = vec{X: max(f*c.X+(1-f)*in.X, 0), Y: max(f*c.Y+(1-f)*in.Y, 0), Z: max(f*c.Z+(1-f)*in.Z, 0)}
	})
}

func rgbToBW(x *nc) {
	col := x.get("Color")
	r := x.out("Val")
	x.run(func(e *ectx) { e.vals[r] = vec{X: gray(e.v(col))} })
}

// tableSize is the number of intervals Cycles samples colour ramps and curves into (RAMP_TABLE_SIZE), its tables holding one more entry.
const tableSize = 256

// ReadRamp reads a ColorBand, the colour ramp of a Color Ramp node's storage.
func ReadRamp(v blend.Value) blendfunc.ColorRamp { return readRamp(v, nil) }

// readRamp is ReadRamp that passes each stop's position and colour through prop, when set, by their RNA paths below the node, before it sorts the stops, as RNA numbers them in the order the file keeps them.
func readRamp(v blend.Value, prop func(rel string, vals ...float32) []float32) blendfunc.ColorRamp {
	r := blendfunc.ColorRamp{
		Interpolation:    blendfunc.RampInterpolation(v.Int("ipotype")),
		ColorMode:        blendfunc.RampColorMode(v.Int("color_mode")),
		HueInterpolation: blendfunc.RampHueInterpolation(v.Int("ipotype_hue")),
	}
	for i := range int(v.Int("tot")) {
		d := v.Index(i, "data")
		if !d.Valid() {
			break
		}
		s := blendfunc.RampStop{Pos: float32(d.Float("pos")), Color: blendfunc.Color{R: float32(d.Float("r")), G: float32(d.Float("g")), B: float32(d.Float("b")), A: float32(d.Float("a"))}}
		if prop != nil {
			s.Pos = prop(fmt.Sprintf("color_ramp.elements[%d].position", i), s.Pos)[0]
			c := prop(fmt.Sprintf("color_ramp.elements[%d].color", i), s.Color.R, s.Color.G, s.Color.B, s.Color.A)
			s.Color = blendfunc.Color{R: c[0], G: c[1], B: c[2], A: c[3]}
		}
		r.Stops = append(r.Stops, s)
	}
	r.SortStops()
	return r
}

// rampLookup is Cycles' rgb_ramp_lookup over a table of tableSize+1 entries.
func rampLookup[T any](table []T, f float32, interpolate, extrapolate bool, lerpT func(a, b T, t float32) T, sub func(a, b T) T, scale func(a T, s float32) T, add func(a, b T) T) T {
	n := len(table)
	if (f < 0 || f > 1) && extrapolate {
		var t0, dy T
		if f < 0 {
			t0, dy, f = table[0], sub(table[0], table[1]), -f
		} else {
			t0, dy, f = table[n-1], sub(table[n-1], table[n-2]), f-1
		}
		return add(t0, scale(dy, f*float32(n-1)))
	}
	f = clamp01(f) * float32(n-1)
	if math.IsNaN(float64(f)) {
		f = 0
	}
	i := min(max(int(f), 0), n-1)
	t := f - float32(i)
	out := table[i]
	if interpolate && t > 0 && i+1 < n {
		out = lerpT(out, table[i+1], t)
	}
	return out
}

func lookupVec(table []vec, f float32, interpolate, extrapolate bool) vec {
	return rampLookup(table, f, interpolate, extrapolate, lerp3, vec.Sub, vec.Scale, vec.Add)
}

func lookupFloat(table []float32, f float32, interpolate, extrapolate bool) float32 {
	return rampLookup(table, f, interpolate, extrapolate, lerp,
		func(a, b float32) float32 { return a - b }, func(a, s float32) float32 { return a * s }, func(a, b float32) float32 { return a + b })
}

func colorRamp(x *nc) {
	ramp := readRamp(x.n.v.Get("storage"), x.prop)
	cols, alphas := make([]vec, tableSize+1), make([]float32, tableSize+1)
	for i := range cols {
		c := ramp.Evaluate(float32(i) / tableSize)
		cols[i], alphas[i] = vec{X: c.R, Y: c.G, Z: c.B}, c.A
	}
	interp := ramp.Interpolation != blendfunc.RampConstant
	fac := x.get("Fac")
	col, alpha := x.out("Color"), x.out("Alpha")
	x.run(func(e *ectx) {
		f := e.f(fac)
		e.vals[col] = lookupVec(cols, f, interp, false)
		e.vals[alpha] = vec{X: lookupFloat(alphas, f, interp, false)}
	})
}

// ReadCurveMapping reads a CurveMapping's first n curves, the mapping of a curves node's storage: 1 for a Float Curve, 3 for Vector Curves and 4 for RGB Curves.
func ReadCurveMapping(v blend.Value, n int) *blendfunc.CurveMapping {
	m, _, _ := curveMapping(v, n, nil)
	return m
}

// curveMapping reads a CurveMapping, the range its first n curves span and whether it extrapolates (CUMA_EXTEND_EXTRAPOLATE), passing each point's location through prop, when set, by its RNA path below the node.
func curveMapping(v blend.Value, n int, prop func(rel string, vals ...float32) []float32) (m *blendfunc.CurveMapping, minX, maxX float32) {
	m = &blendfunc.CurveMapping{Extrapolate: v.Int("flag")&blendfunc.CurveMappingExtrapolate != 0, Clip: v.Int("flag")&blendfunc.CurveMappingClip != 0}
	clip := v.Sub("clipr")
	m.ClipMin = [2]float32{float32(clip.Float("xmin")), float32(clip.Float("ymin"))}
	m.ClipMax = [2]float32{float32(clip.Float("xmax")), float32(clip.Float("ymax"))}
	minX, maxX = float32(math.MaxFloat32), -float32(math.MaxFloat32)
	// Only the first n curves are evaluated: a Float Curve's mapping leaves the other slots empty.
	for i := range n {
		cm := v.Index(i, "cm")
		var c blendfunc.CurveMap
		if cm.Valid() {
			pts := cm.Elems("curve")
			pts = pts[:min(len(pts), max(0, int(cm.Int("totpoint"))))]
			for p, pv := range pts {
				// The flag's bits 2 and 4 are the point's handle type, bit 1 its selection.
				pt := blendfunc.CurvePoint{X: float32(pv.Float("x")), Y: float32(pv.Float("y")), Handle: blendfunc.CurveHandle(pv.Int("flag") & 6)}
				if prop != nil {
					l := prop(fmt.Sprintf("mapping.curves[%d].points[%d].location", i, p), pt.X, pt.Y)
					pt.X, pt.Y = l[0], l[1]
				}
				c.Points = append(c.Points, pt)
			}
		}
		if len(c.Points) == 0 {
			// An empty curve passes values through.
			c.Points = []blendfunc.CurvePoint{{X: 0, Y: 0}, {X: 1, Y: 1}}
		}
		minX, maxX = min(minX, c.Points[0].X), max(maxX, c.Points[len(c.Points)-1].X)
		m.Curves = append(m.Curves, c)
	}
	if minX > maxX {
		minX, maxX = 0, 1
	}
	m.Init()
	return m, minX, maxX
}

// curveTable samples the curves into Cycles' table over [minX, maxX]; rgb puts every channel through the combined curve first.
func curveTable(m *blendfunc.CurveMapping, minX, maxX float32, rgb bool) []vec {
	t := make([]vec, tableSize+1)
	for i := range t {
		p := minX + float32(i)/tableSize*(maxX-minX)
		in := vec{X: p, Y: p, Z: p}
		if rgb {
			c := m.Evaluate(3, p)
			in = vec{X: c, Y: c, Z: c}
		}
		t[i] = vec{X: m.Evaluate(0, in.X), Y: m.Evaluate(1, in.Y), Z: m.Evaluate(2, in.Z)}
	}
	return t
}

func curvesNode(x *nc, rgb bool, inName, outName string) {
	n := 3
	if rgb {
		n = 4
	}
	m, minX, maxX := curveMapping(x.n.v.Get("storage"), n, x.prop)
	table := curveTable(m, minX, maxX, rgb)
	fac, in := x.get("Fac"), x.get(inName)
	r := x.out(outName)
	rng := maxX - minX
	x.run(func(e *ectx) {
		c := e.v(in)
		rel := vec{X: (c.X - minX) / rng, Y: (c.Y - minX) / rng, Z: (c.Z - minX) / rng}
		out := vec{X: lookupVec(table, rel.X, true, m.Extrapolate).X, Y: lookupVec(table, rel.Y, true, m.Extrapolate).Y, Z: lookupVec(table, rel.Z, true, m.Extrapolate).Z}
		f := e.f(fac)
		e.vals[r] = lerp3(c, out, f)
	})
}

func rgbCurves(x *nc)    { curvesNode(x, true, "Color", "Color") }
func vectorCurves(x *nc) { curvesNode(x, false, "Vector", "Vector") }

func floatCurve(x *nc) {
	m, minX, maxX := curveMapping(x.n.v.Get("storage"), 1, x.prop)
	table := make([]float32, tableSize+1)
	for i := range table {
		table[i] = m.Evaluate(0, minX+float32(i)/tableSize*(maxX-minX))
	}
	fac, in := x.get("Factor"), x.get("Value")
	r := x.out("Value")
	x.run(func(e *ectx) {
		v, f := e.f(in), e.f(fac)
		out := lookupFloat(table, (v-minX)/(maxX-minX), true, m.Extrapolate)
		e.vals[r] = vec{X: (1-f)*v + f*out}
	})
}

// colorMode returns a combine or separate node's colour model (NODE_COMBSEP_COLOR_*): RGB 0, HSV 1, HSL 2, by its storage or its legacy idname.
func colorMode(x *nc) int64 {
	switch x.n.idname {
	case "ShaderNodeSeparateRGB", "ShaderNodeCombineRGB":
		return 0
	case "ShaderNodeSeparateHSV", "ShaderNodeCombineHSV":
		return 1
	}
	return x.n.v.Get("storage").Int("mode")
}

func separateColor(x *nc) {
	mode := colorMode(x)
	col := x.get("Color", "Image")
	r0, r1, r2 := x.outReg(0), x.outReg(1), x.outReg(2)
	x.run(func(e *ectx) {
		c := e.v(col)
		switch mode {
		case 1:
			c = blendfunc.RGBToHSV(c)
		case 2:
			c = blendfunc.RGBToHSL(c)
		}
		e.vals[r0], e.vals[r1], e.vals[r2] = vec{X: c.X}, vec{X: c.Y}, vec{X: c.Z}
	})
}

func combineColor(x *nc) {
	mode := colorMode(x)
	a, b, c := x.in(x.input(0)), x.in(x.input(1)), x.in(x.input(2))
	r := x.outReg(0)
	x.run(func(e *ectx) {
		v := vec{X: e.f(a), Y: e.f(b), Z: e.f(c)}
		switch mode {
		case 1:
			v = blendfunc.HSVToRGB(v)
		case 2:
			v = blendfunc.HSLToRGB(v)
		}
		e.vals[r] = v
	})
}
