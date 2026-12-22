package blend

// Legacy texture data-blocks and the texture influence of the Vertex Weight modifiers. This file was written from the Blender manual (Modeling > Modifiers > Edit > Vertex Weight Edit, and Texture Properties) and from the weights Blender's Python API reports for meshes evaluated with each setting, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc/legacytex"
)

// The bits of a texture's stored flag.
const (
	texColorRamp = 1
	texFlipAxis  = 2
	texNoClamp   = 1024
)

// LegacyTexture reads a Tex data-block into the legacy texture evaluator. Image textures, whose pixels live in an image data-block, are an error.
func LegacyTexture(v Value) (*legacytex.Texture, error) {
	typ := legacytex.Type(v.Int("type"))
	switch typ {
	case legacytex.Clouds, legacytex.Wood, legacytex.Marble, legacytex.Magic, legacytex.Blend, legacytex.Stucci, legacytex.Noise, legacytex.Musgrave, legacytex.VoronoiTex, legacytex.DistortedNoise:
	case legacytex.Image:
		return nil, fmt.Errorf("the image texture %s is not evaluated", v.IDName())
	default:
		return nil, fmt.Errorf("texture type %d is not evaluated", typ)
	}
	t := legacytex.Default(typ)
	f32 := func(name string) float32 { return float32(v.Float(name)) }
	t.SubType = int(v.Int("stype"))
	if typ == legacytex.VoronoiTex {
		t.SubType = int(v.Int("vn_coltype"))
	}
	t.NoiseSize, t.NoiseDepth, t.Turbulence = f32("noisesize"), int(v.Int("noisedepth")), f32("turbul")
	t.NoiseBasis, t.HardNoise = legacytex.Basis(v.Int("noisebasis")), v.Int("noisetype") == 1
	t.Wave = legacytex.Wave(v.Int("noisebasis2"))
	if typ == legacytex.DistortedNoise {
		// Distorted Noise keeps its distortion basis where the others keep their basis, and its noise basis second.
		t.NoiseBasis, t.DistortBasis = legacytex.Basis(v.Int("noisebasis2")), legacytex.Basis(v.Int("noisebasis"))
	}
	t.H, t.Lacunarity, t.Octaves, t.Offset, t.Gain = f32("mg_H"), f32("mg_lacunarity"), f32("mg_octaves"), f32("mg_offset"), f32("mg_gain")
	t.OutScale, t.Distortion = f32("ns_outscale"), f32("dist_amount")
	t.Weights = [4]float32{f32("vn_w1"), f32("vn_w2"), f32("vn_w3"), f32("vn_w4")}
	t.Metric, t.Exponent = legacytex.Metric(v.Int("vn_distm")), f32("vn_mexp")
	t.Intensity, t.Contrast, t.Saturation = f32("bright"), f32("contrast"), f32("saturation")
	t.RGBFactor = [3]float32{f32("rfac"), f32("gfac"), f32("bfac")}
	flag := v.Int("flag")
	t.NoClamp, t.FlipAxis = flag&texNoClamp != 0, flag&texFlipAxis != 0
	if c := v.Get("coba"); flag&texColorRamp != 0 && c.Valid() {
		ramp := colorBand(c)
		t.Ramp = func(x float32) [4]float32 {
			c := ramp.Evaluate(x)
			return [4]float32{c.R, c.G, c.B, c.A}
		}
	}
	return &t, nil
}

// colorBand reads a ColorBand, a texture's colour ramp.
func colorBand(v Value) blendfunc.ColorRamp {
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
		r.Stops = append(r.Stops, blendfunc.RampStop{Pos: float32(d.Float("pos")), Color: blendfunc.Color{R: float32(d.Float("r")), G: float32(d.Float("g")), B: float32(d.Float("b")), A: float32(d.Float("a"))}})
	}
	r.SortStops()
	return r
}

// The coordinates a Vertex Weight modifier samples its texture at.
const (
	texMapLocal  = 0
	texMapGlobal = 1
	texMapObject = 2
	texMapUV     = 3
)

// The texture channels a Vertex Weight modifier can read.
const (
	texChannelIntensity = 1
	texChannelRed       = 2
	texChannelGreen     = 3
	texChannelBlue      = 4
	texChannelHue       = 5
	texChannelSat       = 6
	texChannelValue     = 7
	texChannelAlpha     = 8
)

// textureInfluence returns each vertex's value of a Vertex Weight modifier's mask texture in the chosen channel, the texture sampled as the modifiers read it at the vertex's local or world position, its position in the map object's space (or a bone's of an armature map object, posed; the local position without an object), or its UV from -1 to 1 (the local position without a UV map). A vertex reads its UV from the first of its corners.
func textureInfluence(o *Object, m *Mesh, md Modifier) ([]float64, error) {
	v := md.Value
	tex, err := LegacyTexture(v.Get("mask_texture"))
	if err != nil {
		return nil, err
	}
	pos := make([][3]float64, len(m.Positions))
	for i := range pos {
		pos[i] = m.pos(int32(i))
	}
	switch mapping := v.Int("mask_tex_mapping"); mapping {
	case texMapLocal:
	case texMapGlobal:
		for i, p := range pos {
			pos[i] = o.World.Point(p)
		}
	case texMapObject:
		space, err := warpSpace(md.Objects["mask_tex_map_obj"], v.String("mask_tex_map_bone"))
		if err != nil {
			return nil, err
		}
		if space == nil {
			break
		}
		inv, ok := space.Inverse()
		if !ok {
			return nil, errors.New("the texture's map object has a singular transform")
		}
		to := inv.Mul(o.World)
		for i, p := range pos {
			pos[i] = to.Point(p)
		}
	case texMapUV:
		layer := m.uvLayer(v.String("mask_tex_uvlayer_name"))
		if layer < 0 {
			break
		}
		seen := make([]bool, len(pos))
		for c, vert := range m.CornerVerts {
			if !seen[vert] {
				seen[vert] = true
				uv := m.UVs[layer].Data[c]
				pos[vert] = [3]float64{2*float64(uv[0]) - 1, 2*float64(uv[1]) - 1, 0}
			}
		}
	default:
		return nil, fmt.Errorf("texture coordinates %d are not evaluated", mapping)
	}
	channel := v.Int("mask_tex_use_channel")
	if channel < texChannelIntensity || channel > texChannelAlpha {
		return nil, fmt.Errorf("texture channel %d is not evaluated", channel)
	}
	out := make([]float64, len(pos))
	for i, p := range pos {
		r := tex.Evaluate([3]float32{float32(p[0]), float32(p[1]), float32(p[2])}).ForModifier()
		switch channel {
		case texChannelIntensity:
			out[i] = float64(r.Intensity)
		case texChannelRed, texChannelGreen, texChannelBlue:
			out[i] = float64(r.RGBA[channel-texChannelRed])
		case texChannelAlpha:
			out[i] = float64(r.RGBA[3])
		default:
			h, s, val := hsv(r.RGBA[0], r.RGBA[1], r.RGBA[2])
			out[i] = float64([3]float32{h, s, val}[channel-texChannelHue])
		}
	}
	return out, nil
}

// hsv converts a colour to hue, saturation and value, each in [0, 1].
func hsv(r, g, b float32) (h, s, v float32) {
	v = max(r, g, b)
	d := v - min(r, g, b)
	if v <= 0 || d <= 0 {
		return 0, 0, v
	}
	s = d / v
	switch v {
	case r:
		h = (g - b) / d
	case g:
		h = 2 + (b-r)/d
	default:
		h = 4 + (r-g)/d
	}
	h /= 6
	if h < 0 {
		h++
	}
	return h, s, v
}
