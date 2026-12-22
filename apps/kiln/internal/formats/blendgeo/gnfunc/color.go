package gnfunc

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The colour nodes: Combine and Separate Color, Mix in each of its data types, the legacy MixRGB, Gamma, Blackbody, Color Ramp and the Float, Vector and RGB Curves.

func colorNodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeCombineColor":  {Exec: combineColor},
		"FunctionNodeSeparateColor": {Exec: separateColor},
		"ShaderNodeMix":             {Exec: mix},
		"ShaderNodeMixRGB":          {Exec: mixRGB},
		"ShaderNodeGamma":           {Exec: gamma},
		"ShaderNodeBlackbody":       {Exec: blackbody},
		"ShaderNodeValToRGB":        {Exec: colorRamp},
		"ShaderNodeFloatCurve":      {Exec: floatCurve},
		"ShaderNodeVectorCurve":     {Exec: vectorCurve},
		"ShaderNodeRGBCurve":        {Exec: rgbCurve},
	}
}

// Colour models of Combine and Separate Color (NodeCombSepColor.mode).
const (
	modelRGB = iota
	modelHSV
	modelHSL
)

func combineColor(x *gn.Exec) error {
	model := x.Storage().Int("mode")
	fs, err := ins(x, gn.TFloat, "Red", "Green", "Blue", "Alpha")
	if err != nil {
		return err
	}
	set(x, "Color", gn.Map(name(x), fs, gn.TColor, func(c *gn.Call, i int) {
		v := vec3{X: c.Float(0, i), Y: c.Float(1, i), Z: c.Float(2, i)}
		switch model {
		case modelHSV:
			v = hsvToRGB(v)
		case modelHSL:
			v = hslToRGB(v)
		}
		c.Out(0).SetColor(i, color{R: v.X, G: v.Y, B: v.Z, A: c.Float(3, i)})
	}))
	return nil
}

// hue is the pure colour of hue h, each channel a clamped triangle of h, whose integer part repeats nothing: geometry nodes neither wrap the hue nor clamp saturation and value.
func hue(h float32) vec3 {
	abs := func(v float32) float32 { return float32(math.Abs(float64(v))) }
	cl := func(v float32) float32 { return min(max(v, 0), 1) }
	return vec3{X: cl(abs(h*6-3) - 1), Y: cl(2 - abs(h*6-2)), Z: cl(2 - abs(h*6-4))}
}

func hsvToRGB(c vec3) vec3 {
	n := hue(c.X)
	s, v := c.Y, c.Z
	return vec3{X: ((n.X-1)*s + 1) * v, Y: ((n.Y-1)*s + 1) * v, Z: ((n.Z-1)*s + 1) * v}
}

func hslToRGB(c vec3) vec3 {
	n := hue(c.X)
	s, l := c.Y, c.Z
	chroma := (1 - float32(math.Abs(float64(2*l-1)))) * s
	return vec3{X: (n.X-0.5)*chroma + l, Y: (n.Y-0.5)*chroma + l, Z: (n.Z-0.5)*chroma + l}
}

func separateColor(x *gn.Exec) error {
	model := x.Storage().Int("mode")
	f, err := x.Field("Color", gn.TColor)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{f}, []gn.Type{gn.TFloat, gn.TFloat, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		col := c.Color(0, i)
		v := col.RGB()
		switch model {
		case modelHSV:
			v = blendfunc.RGBToHSV(v)
		case modelHSL:
			v = blendfunc.RGBToHSL(v)
		}
		c.Out(0).SetFloat(i, v.X)
		c.Out(1).SetFloat(i, v.Y)
		c.Out(2).SetFloat(i, v.Z)
		c.Out(3).SetFloat(i, col.A)
	})
	setAll(x, out, "Red", "Green", "Blue", "Alpha")
	return nil
}

// mix is the Mix node: floats, vectors by a uniform or a per-axis factor, colours by a blend mode, and rotations along the shortest arc.
func mix(x *gn.Exec) error {
	st := x.Storage()
	dt := gn.Type(st.Int("data_type"))
	clampFac, clampRes := st.Int("clamp_factor") != 0, st.Int("clamp_result") != 0
	mode := blendfunc.BlendMode(st.Int("blend_type"))
	fac, err := x.Field("Factor_Float", gn.TFloat)
	if err != nil {
		return err
	}
	switch dt {
	case gn.TVector:
		vs, err := ins(x, gn.TVector, "Factor_Vector", "A_Vector", "B_Vector")
		if err != nil {
			return err
		}
		if st.Int("factor_mode") == 1 {
			set(x, "Result_Vector", gn.Map(name(x), vs, gn.TVector, func(c *gn.Call, i int) {
				c.Out(0).SetVec(i, blendfunc.MixVectorNonUniform(c.Vec(0, i), c.Vec(1, i), c.Vec(2, i), clampFac))
			}))
			return nil
		}
		set(x, "Result_Vector", gn.Map(name(x), []*gn.Field{fac, vs[1], vs[2]}, gn.TVector, func(c *gn.Call, i int) {
			c.Out(0).SetVec(i, blendfunc.MixVector(c.Float(0, i), c.Vec(1, i), c.Vec(2, i), clampFac))
		}))
	case gn.TColor:
		cs, err := ins(x, gn.TColor, "A_Color", "B_Color")
		if err != nil {
			return err
		}
		set(x, "Result_Color", gn.Map(name(x), []*gn.Field{fac, cs[0], cs[1]}, gn.TColor, func(c *gn.Call, i int) {
			c.Out(0).SetColor(i, blendfunc.MixColor(mode, c.Float(0, i), c.Color(1, i), c.Color(2, i), clampFac, clampRes))
		}))
	case gn.TRotation:
		qs, err := ins(x, gn.TRotation, "A_Rotation", "B_Rotation")
		if err != nil {
			return err
		}
		set(x, "Result_Rotation", gn.Map(name(x), []*gn.Field{fac, qs[0], qs[1]}, gn.TRotation, func(c *gn.Call, i int) {
			t := c.Float(0, i)
			if clampFac {
				t = min(max(t, 0), 1)
			}
			c.Out(0).SetQuat(i, slerp(c.Quat(1, i), c.Quat(2, i), t))
		}))
	default:
		fs, err := ins(x, gn.TFloat, "A_Float", "B_Float")
		if err != nil {
			return err
		}
		set(x, "Result_Float", gn.Map(name(x), []*gn.Field{fac, fs[0], fs[1]}, gn.TFloat, func(c *gn.Call, i int) {
			c.Out(0).SetFloat(i, blendfunc.MixFloat(c.Float(0, i), c.Float(1, i), c.Float(2, i), clampFac))
		}))
	}
	return nil
}

// mixRGB is the legacy MixRGB node: its factor clamped and its result clamped with Clamp; geometry nodes leave its Use Alpha option out, as Cycles does.
func mixRGB(x *gn.Exec) error {
	mode := blendfunc.BlendMode(x.Prop("custom1"))
	clampRes := x.Prop("custom2")&2 != 0
	fac, err := x.Field("Fac", gn.TFloat)
	if err != nil {
		return err
	}
	cs, err := ins(x, gn.TColor, "Color1", "Color2")
	if err != nil {
		return err
	}
	set(x, "Color", gn.Map(name(x), []*gn.Field{fac, cs[0], cs[1]}, gn.TColor, func(c *gn.Call, i int) {
		c.Out(0).SetColor(i, blendfunc.MixColor(mode, c.Float(0, i), c.Color(1, i), c.Color(2, i), true, clampRes))
	}))
	return nil
}

// gamma raises each positive colour channel to the power Gamma, leaving alpha.
func gamma(x *gn.Exec) error {
	col, err := x.Field("Color", gn.TColor)
	if err != nil {
		return err
	}
	g, err := x.Field("Gamma", gn.TFloat)
	if err != nil {
		return err
	}
	set(x, "Color", gn.Map(name(x), []*gn.Field{col, g}, gn.TColor, func(c *gn.Call, i int) {
		v, gm := c.Color(0, i), c.Float(1, i)
		pw := func(f float32) float32 {
			if f > 0 {
				return float32(math.Pow(float64(f), float64(gm)))
			}
			return f
		}
		c.Out(0).SetColor(i, color{R: pw(v.R), G: pw(v.G), B: pw(v.B), A: v.A})
	}))
	return nil
}

func blackbody(x *gn.Exec) error {
	t, err := x.Field("Temperature", gn.TFloat)
	if err != nil {
		return err
	}
	set(x, "Color", gn.Map(name(x), []*gn.Field{t}, gn.TColor, func(c *gn.Call, i int) {
		v := blendfunc.Blackbody(c.Float(0, i))
		c.Out(0).SetColor(i, color{R: v.X, G: v.Y, B: v.Z, A: 1})
	}))
	return nil
}

func colorRamp(x *gn.Exec) error {
	ramp := blendshader.ReadRamp(x.Storage())
	f, err := x.Field("Fac", gn.TFloat)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), []*gn.Field{f}, []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		col := ramp.Evaluate(c.Float(0, i))
		c.Out(0).SetColor(i, col)
		c.Out(1).SetFloat(i, col.A)
	})
	setAll(x, out, "Color", "Alpha")
	return nil
}

func floatCurve(x *gn.Exec) error {
	m := blendshader.ReadCurveMapping(x.Storage(), 1)
	fs, err := ins(x, gn.TFloat, "Factor", "Value")
	if err != nil {
		return err
	}
	set(x, "Value", gn.Map(name(x), fs, gn.TFloat, func(c *gn.Call, i int) {
		c.Out(0).SetFloat(i, blendfunc.FloatCurve(m, c.Float(0, i), c.Float(1, i)))
	}))
	return nil
}

// vectorCurve leaves the mapping's clipping out, as Blender does for vectors though not for a Float Curve.
func vectorCurve(x *gn.Exec) error {
	m := blendshader.ReadCurveMapping(x.Storage(), 3)
	m.Clip = false
	f, err := x.Field("Fac", gn.TFloat)
	if err != nil {
		return err
	}
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	set(x, "Vector", gn.Map(name(x), []*gn.Field{f, v}, gn.TVector, func(c *gn.Call, i int) {
		c.Out(0).SetVec(i, blendfunc.VectorCurves(m, c.Float(0, i), c.Vec(1, i)))
	}))
	return nil
}

func rgbCurve(x *gn.Exec) error {
	m := blendshader.ReadCurveMapping(x.Storage(), 4)
	f, err := x.Field("Fac", gn.TFloat)
	if err != nil {
		return err
	}
	col, err := x.Field("Color", gn.TColor)
	if err != nil {
		return err
	}
	set(x, "Color", gn.Map(name(x), []*gn.Field{f, col}, gn.TColor, func(c *gn.Call, i int) {
		c.Out(0).SetColor(i, blendfunc.RGBCurves(m, c.Float(0, i), c.Color(1, i)))
	}))
	return nil
}
