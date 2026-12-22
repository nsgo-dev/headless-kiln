package gnfunc

import (
	bf "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The procedural texture nodes, through blendfunc's ports of Cycles. In geometry nodes an unlinked Vector input reads the position, and the texture mapping of the node's storage, which only shaders apply, is left out.

func textureNodes() gn.Registry {
	pos := map[string]gn.Implicit{"Vector": gn.ImplicitPosition}
	return gn.Registry{
		"ShaderNodeTexBrick":      {Exec: brickTexture, Implicit: pos},
		"ShaderNodeTexChecker":    {Exec: checkerTexture, Implicit: pos},
		"ShaderNodeTexGabor":      {Exec: gaborTexture, Implicit: pos},
		"ShaderNodeTexGradient":   {Exec: gradientTexture, Implicit: pos},
		"ShaderNodeTexMagic":      {Exec: magicTexture, Implicit: pos},
		"ShaderNodeTexNoise":      {Exec: noiseTexture, Implicit: pos},
		"ShaderNodeTexVoronoi":    {Exec: voronoiTexture, Implicit: pos},
		"ShaderNodeTexWave":       {Exec: waveTexture, Implicit: pos},
		"ShaderNodeTexWhiteNoise": {Exec: whiteNoiseTexture, Implicit: pos},
		"ShaderNodeRadialTiling":  {Exec: radialTiling, Implicit: pos},
	}
}

// texInputs reads a texture's Vector and its float inputs keys, which a texture without one of them reads as zero.
func texInputs(x *gn.Exec, keys ...string) ([]*gn.Field, error) {
	v, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return nil, err
	}
	out := []*gn.Field{v}
	for _, k := range keys {
		f, err := opt(x, k, gn.TFloat, gn.FloatValue(0))
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func noiseTexture(x *gn.Exec) error {
	st := x.Storage()
	dims, typ, norm := int(st.Int("dimensions")), bf.NoiseType(st.Int("type")), st.Int("normalize") != 0
	fs, err := texInputs(x, "W", "Scale", "Detail", "Roughness", "Lacunarity", "Offset", "Gain", "Distortion")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TFloat, gn.TColor}, func(c *gn.Call, i int) {
		p := bf.NoiseTextureParams{Dimensions: dims, Scale: c.Float(2, i), Distortion: c.Float(8, i), FractalParams: bf.FractalParams{
			Type: typ, Normalize: norm, Detail: c.Float(3, i), Roughness: c.Float(4, i), Lacunarity: c.Float(5, i), Offset: c.Float(6, i), Gain: c.Float(7, i),
		}}
		f, col := bf.NoiseTexture(p, c.Vec(0, i), c.Float(1, i))
		c.Out(0).SetFloat(i, f)
		c.Out(1).SetColor(i, color{R: col.X, G: col.Y, B: col.Z, A: 1})
	})
	setAll(x, out, "Fac", "Color")
	return nil
}

func voronoiTexture(x *gn.Exec) error {
	st := x.Storage()
	dims, feature, metric, norm := int(st.Int("dimensions")), bf.VoronoiFeature(st.Int("feature")), bf.VoronoiMetric(st.Int("distance")), st.Int("normalize") != 0
	fs, err := texInputs(x, "W", "Scale", "Detail", "Roughness", "Lacunarity", "Smoothness", "Exponent", "Randomness")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TFloat, gn.TColor, gn.TVector, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		r := bf.VoronoiTexture(bf.VoronoiParams{
			Dimensions: dims, Feature: feature, Metric: metric, Normalize: norm, Scale: c.Float(2, i), Detail: c.Float(3, i), Roughness: c.Float(4, i),
			Lacunarity: c.Float(5, i), Smoothness: c.Float(6, i), Exponent: c.Float(7, i), Randomness: c.Float(8, i),
		}, c.Vec(0, i), c.Float(1, i))
		c.Out(0).SetFloat(i, r.Distance)
		c.Out(1).SetColor(i, color{R: r.Color.X, G: r.Color.Y, B: r.Color.Z, A: 1})
		c.Out(2).SetVec(i, r.Position)
		c.Out(3).SetFloat(i, r.W)
		c.Out(4).SetFloat(i, r.Radius)
	})
	setAll(x, out, "Distance", "Color", "Position", "W", "Radius")
	return nil
}

func waveTexture(x *gn.Exec) error {
	st := x.Storage()
	typ, bands, rings, profile := bf.WaveType(st.Int("wave_type")), bf.WaveDirection(st.Int("bands_direction")), bf.WaveDirection(st.Int("rings_direction")), bf.WaveProfile(st.Int("wave_profile"))
	fs, err := texInputs(x, "Scale", "Distortion", "Detail", "Detail Scale", "Detail Roughness", "Phase Offset")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		f := bf.WaveTexture(bf.WaveParams{
			Type: typ, BandsDirection: bands, RingsDirection: rings, Profile: profile, Scale: c.Float(1, i), Distortion: c.Float(2, i),
			Detail: c.Float(3, i), DetailScale: c.Float(4, i), DetailRoughness: c.Float(5, i), PhaseOffset: c.Float(6, i),
		}, c.Vec(0, i))
		c.Out(0).SetColor(i, color{R: f, G: f, B: f, A: 1})
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Color", "Fac")
	return nil
}

func magicTexture(x *gn.Exec) error {
	depth := int(x.Storage().Int("depth"))
	fs, err := texInputs(x, "Scale", "Distortion")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		f, col := bf.MagicTexture(c.Vec(0, i), c.Float(1, i), depth, c.Float(2, i))
		c.Out(0).SetColor(i, color{R: col.X, G: col.Y, B: col.Z, A: 1})
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Color", "Fac")
	return nil
}

func gradientTexture(x *gn.Exec) error {
	typ := bf.GradientType(x.Storage().Int("gradient_type"))
	fs, err := texInputs(x)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		f := bf.GradientTexture(typ, c.Vec(0, i))
		c.Out(0).SetColor(i, color{R: f, G: f, B: f, A: 1})
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Color", "Fac")
	return nil
}

func checkerTexture(x *gn.Exec) error {
	fs, err := texInputs(x, "Scale")
	if err != nil {
		return err
	}
	cs, err := ins(x, gn.TColor, "Color1", "Color2")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), append(fs, cs...), []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		f, col := bf.CheckerTexture(c.Vec(0, i), c.Float(1, i), c.Color(2, i), c.Color(3, i))
		c.Out(0).SetColor(i, col)
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Color", "Fac")
	return nil
}

func brickTexture(x *gn.Exec) error {
	st := x.Storage()
	offset, squash := float32(st.Float("offset")), float32(st.Float("squash"))
	offFreq, sqFreq := int(st.Int("offset_freq")), int(st.Int("squash_freq"))
	fs, err := texInputs(x, "Scale", "Mortar Size", "Mortar Smooth", "Bias", "Brick Width", "Row Height")
	if err != nil {
		return err
	}
	cs, err := ins(x, gn.TColor, "Color1", "Color2", "Mortar")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), append(fs, cs...), []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		f, col := bf.BrickTexture(bf.BrickParams{
			Scale: c.Float(1, i), MortarSize: c.Float(2, i), MortarSmooth: c.Float(3, i), Bias: c.Float(4, i), BrickWidth: c.Float(5, i), RowHeight: c.Float(6, i),
			Offset: offset, OffsetFrequency: offFreq, Squash: squash, SquashFrequency: sqFreq,
			Color1: c.Color(7, i), Color2: c.Color(8, i), Mortar: c.Color(9, i),
		}, c.Vec(0, i))
		c.Out(0).SetColor(i, col)
		c.Out(1).SetFloat(i, f)
	})
	setAll(x, out, "Color", "Fac")
	return nil
}

func gaborTexture(x *gn.Exec) error {
	typ := bf.GaborType(x.Storage().Int("type"))
	fs, err := texInputs(x, "Scale", "Frequency", "Anisotropy", "Orientation 2D")
	if err != nil {
		return err
	}
	o3, err := x.Field("Orientation 3D", gn.TVector)
	if err != nil {
		return err
	}
	out := gn.Function(name(x), append(fs, o3), []gn.Type{gn.TFloat, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		r := bf.GaborTexture(bf.GaborParams{Type: typ, Scale: c.Float(1, i), Frequency: c.Float(2, i), Anisotropy: c.Float(3, i), Orientation2D: c.Float(4, i), Orientation3D: c.Vec(5, i)}, c.Vec(0, i))
		c.Out(0).SetFloat(i, r.Value)
		c.Out(1).SetFloat(i, r.Phase)
		c.Out(2).SetFloat(i, r.Intensity)
	})
	setAll(x, out, "Value", "Phase", "Intensity")
	return nil
}

func whiteNoiseTexture(x *gn.Exec) error {
	dims := int(x.Prop("custom1"))
	fs, err := texInputs(x, "W")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TFloat, gn.TColor}, func(c *gn.Call, i int) {
		f, col := bf.WhiteNoiseTexture(dims, c.Vec(0, i), c.Float(1, i))
		c.Out(0).SetFloat(i, f)
		c.Out(1).SetColor(i, color{R: col.X, G: col.Y, B: col.Z, A: 1})
	})
	setAll(x, out, "Value", "Color")
	return nil
}

func radialTiling(x *gn.Exec) error {
	norm := x.Storage().Int("normalize") != 0
	fs, err := texInputs(x, "Sides", "Roundness")
	if err != nil {
		return err
	}
	out := gn.Function(name(x), fs, []gn.Type{gn.TVector, gn.TFloat, gn.TFloat, gn.TFloat}, func(c *gn.Call, i int) {
		r := bf.RadialTiling(c.Vec(0, i), c.Float(1, i), c.Float(2, i), norm)
		c.Out(0).SetVec(i, r.SegmentCoordinates)
		c.Out(1).SetFloat(i, r.SegmentID)
		c.Out(2).SetFloat(i, r.SegmentWidth)
		c.Out(3).SetFloat(i, r.SegmentRotation)
	})
	setAll(x, out, "Segment Coordinates", "Segment ID", "Segment Width", "Segment Rotation")
	return nil
}
