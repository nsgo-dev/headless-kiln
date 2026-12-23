package blend

// Legacy texture data-blocks and the texture influence of the Vertex Weight, Displace, Wave and Warp modifiers. This file was written from the Blender manual (Modeling > Modifiers > Edit > Vertex Weight Edit, Deform > Displace, and Texture Properties), from the settings' stored values observed by saving files from Blender's Python API, and from the weights and positions Blender's Python API reports for meshes evaluated with each setting and image, fitted numerically, without reference to Blender's source code.

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcolor"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc/legacytex"
)

// The bits of a texture's stored flag and image flag (Tex.flag, Tex.imaflag).
const (
	texColorRamp    = 1
	texFlipAxis     = 2
	texNegAlpha     = 4
	texCheckerOdd   = 8
	texCheckerEven  = 16
	texMirrorX      = 128
	texMirrorY      = 256
	texNoClamp      = 1024
	texInterpolate  = 1
	texUseAlpha     = 2
	texImageFlip    = 16
	texCalcAlpha    = 32
	imageAlphaNone  = "none"
	imageAlphaPre   = "premul"
	imageAlphaPlain = "straight"
)

// LegacyTexture reads a Tex data-block into the legacy texture evaluator. An Image texture reads its image's pixels (legacyImage) as modifier md, a Displace, Wave, Warp or Vertex Weight modifier, samples it: packed, generated, or a file read through md.Open (nil reads none), in any format DecodeImage decodes; the frame of a sequence its image user shows at md's scene frame (SequenceFrame); every tile of a tiled image. A file md.Open cannot read samples as zero, as in Blender, and is reported through md.Warn when it is not nil. A texture that uses texture nodes is an error.
func LegacyTexture(v Value, md Modifier) (*legacytex.Texture, error) {
	typ := legacytex.Type(v.Int("type"))
	if v.Int("use_nodes") != 0 && v.Ptr("nodetree") != 0 {
		// Blender evaluates such a texture's node tree in place of its type, as its weights show.
		return nil, fmt.Errorf("the texture %s uses texture nodes, which are not evaluated", v.IDName())
	}
	switch typ {
	case legacytex.Clouds, legacytex.Wood, legacytex.Marble, legacytex.Magic, legacytex.Blend, legacytex.Stucci, legacytex.Noise, legacytex.Musgrave, legacytex.VoronoiTex, legacytex.DistortedNoise, legacytex.Image:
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
	if typ == legacytex.Image {
		imaflag := v.Int("imaflag")
		// An Image texture keeps its axis swap in its image flag.
		t.FlipAxis = imaflag&texImageFlip != 0
		t.ImageSampling = legacytex.ImageSampling{
			Interpolation: imaflag&texInterpolate != 0, FilterSize: f32("filtersize"),
			Extension: legacytex.Extension(v.Int("extend")), Repeat: [2]int{int(v.Int("xrepeat")), int(v.Int("yrepeat"))},
			Mirror:     [2]bool{flag&texMirrorX != 0, flag&texMirrorY != 0},
			CheckerOdd: flag&texCheckerOdd != 0, CheckerEven: flag&texCheckerEven != 0, CheckerDistance: f32("checkerdist"),
			Crop:     [4]float32{f32("cropxmin"), f32("cropymin"), f32("cropxmax"), f32("cropymax")},
			UseAlpha: imaflag&texUseAlpha != 0, CalcAlpha: imaflag&texCalcAlpha != 0, InvertAlpha: flag&texNegAlpha != 0,
		}
		var err error
		if t.Image, err = legacyImage(v.Get("ima"), v.Sub("iuser"), md); err != nil {
			return nil, fmt.Errorf("the image texture %s: %w", v.IDName(), err)
		}
	}
	return &t, nil
}

// legacyImage returns the pixels an Image texture samples from image v, as Blender's image buffer holds them, nil (which samples as zero, as Blender samples no image or one that does not load) for no image or a file that cannot be read.
//
// An 8-bit image keeps its file's bytes whatever its colour space, as straight colour: premultiplied alpha divided out to the nearest byte, and an ignored alpha made opaque outside Non-Color. A generated float image keeps its values. A 16-bit image and a float one (OpenEXR, Radiance HDR) become floats, which the texture treats as premultiplied, without clamping: a Non-Color image keeps its values, one in another colour space is taken to Linear Rec.709 (blendcolor.ImageToLinear: an sRGB one decoded, a Linear Rec.709 one kept as it is, one of other primaries or transfer function converted), with straight alpha then multiplied in, premultiplied alpha divided out for the decoding and back in after where it is not zero, and channel-packed and ignored alpha left apart.
func legacyImage(v, iuser Value, md Modifier) (*legacytex.ImageBuffer, error) {
	if !v.Valid() {
		return nil, nil
	}
	img, why := ReadImage(v)
	if img == nil {
		if why == "the image has no file" {
			return nil, nil
		}
		return nil, errors.New(why)
	}
	switch img.Source {
	case "sequence":
		frame := 1
		if md.Scene != nil {
			frame = int(math.Floor(md.Scene.Frame))
		}
		return pictureBuffer(img.FrameImage(SequenceFrame(iuser, frame)), md)
	case "tiled":
		out := &legacytex.ImageBuffer{Tiles: map[int]*legacytex.ImageBuffer{}}
		for _, n := range img.Tiles {
			var tb *legacytex.ImageBuffer
			if ti := img.TileImage(n); ti != nil {
				var err error
				if tb, err = pictureBuffer(ti, md); err != nil {
					return nil, err
				}
			}
			out.Tiles[n] = tb
		}
		// The buffer is the first tile's, which Blender samples where the image has no tile.
		if first := out.Tiles[slices.Min(img.Tiles)]; first != nil {
			tiles := out.Tiles
			*out = *first
			out.Tiles = tiles
		}
		return out, nil
	}
	return pictureBuffer(img, md)
}

// pictureBuffer returns img's picture (Image.Picture) as legacyImage describes, nil for a file that cannot be read, which samples as zero and is reported through md.Warn.
func pictureBuffer(img *Image, md Modifier) (*legacytex.ImageBuffer, error) {
	pix, err := img.Picture(md.Open)
	if errors.Is(err, ErrImageUnread) {
		if md.Warn != nil {
			md.Warn(fmt.Sprintf("%v; it samples as zero, as in Blender", err))
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return imageBuffer(img, pix)
}

// imageBuffer converts decoded pixels as legacyImage describes, rows bottom to top.
func imageBuffer(img *Image, pix image.Image) (*legacytex.ImageBuffer, error) {
	b := pix.Bounds()
	w, h := b.Dx(), b.Dy()
	convert, data, known := blendcolor.ImageToLinear(img.ColorSpace)
	mode := img.AlphaMode
	out := &legacytex.ImageBuffer{Width: w, Height: h, AlphaIgnore: mode == imageAlphaNone}
	fl, _ := pix.(*FloatImage)
	if fl != nil && img.Generated != nil {
		// A generated float image holds linear values, which the texture reads as they are.
		out.Float = make([]float32, len(fl.Pix))
		for y := range h {
			copy(out.Float[(h-1-y)*w*4:(h-y)*w*4], fl.Pix[y*w*4:(y+1)*w*4])
		}
		return out, nil
	}
	switch pix.(type) {
	case *image.NRGBA64, *image.RGBA64, *image.Gray16, *FloatImage:
	default:
		out.Bytes = make([]uint8, w*h*4)
		for y := range h {
			row := (h - 1 - y) * w * 4
			for x := range w {
				c := StoredColor(pix, b.Min.X+x, b.Min.Y+y)
				px := [4]uint8{uint8(c.R >> 8), uint8(c.G >> 8), uint8(c.B >> 8), uint8(c.A >> 8)}
				switch {
				case data:
				case mode == imageAlphaPre:
					for k := range 3 {
						px[k] = uint8(UnpremultiplyByte(uint32(px[k]), uint32(px[3])))
					}
				case mode == imageAlphaNone:
					px[3] = 255
				}
				copy(out.Bytes[row+x*4:], px[:])
			}
		}
		return out, nil
	}
	if !known {
		return nil, fmt.Errorf("the image %s is 16-bit or float in the colour space %q, which kiln does not convert for a texture", img.Name, img.ColorSpace)
	}
	out.Float = make([]float32, w*h*4)
	for y := range h {
		row := (h - 1 - y) * w * 4
		for x := range w {
			var v [4]float32
			if fl != nil {
				copy(v[:], fl.Pix[(y*w+x)*4:])
			} else {
				c := StoredColor(pix, b.Min.X+x, b.Min.Y+y)
				v = [4]float32{float32(c.R) / 65535, float32(c.G) / 65535, float32(c.B) / 65535, float32(c.A) / 65535}
			}
			if convert != nil {
				a := v[3]
				div := mode == imageAlphaPre && a > 0
				if div {
					v[0], v[1], v[2] = v[0]/a, v[1]/a, v[2]/a
				}
				rgb := convert([3]float32{v[0], v[1], v[2]})
				v[0], v[1], v[2] = rgb[0], rgb[1], rgb[2]
				if div || mode == imageAlphaPlain {
					v[0], v[1], v[2] = v[0]*a, v[1]*a, v[2]*a
				}
			}
			copy(out.Float[row+x*4:], v[:])
		}
	}
	return out, nil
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

// textureInfluence returns each vertex's value of a Vertex Weight modifier's mask texture in the chosen channel, the texture sampled as textureCoords places it.
func textureInfluence(o *Object, m *Mesh, md Modifier) ([]float64, error) {
	v := md.Value
	tex, err := LegacyTexture(v.Get("mask_texture"), md)
	if err != nil {
		return nil, err
	}
	pos, err := textureCoords(o, m, m.Positions, v.Int("mask_tex_mapping"), md.Objects["mask_tex_map_obj"], v.String("mask_tex_map_bone"), v.String("mask_tex_uvlayer_name"))
	if err != nil {
		return nil, err
	}
	channel := v.Int("mask_tex_use_channel")
	if channel < texChannelIntensity || channel > texChannelAlpha {
		return nil, fmt.Errorf("texture channel %d is not evaluated", channel)
	}
	out := make([]float64, len(pos))
	for i, p := range pos {
		r := tex.Evaluate(p).ForModifier()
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

// ModifierTexture samples the texture of a Displace, Wave or Warp modifier (their texture, texmapping, map_object, map_bone and uvlayer_name) at each of the positions ps of m's vertices, as textureCoords places them, each result as those modifiers read it (legacytex.Result.ForModifier); nil when the modifier has no texture.
func ModifierTexture(o *Object, m *Mesh, md Modifier, ps [][3]float32) ([]legacytex.Result, error) {
	v := md.Value
	tv := v.Get("texture")
	if !tv.Valid() {
		return nil, nil
	}
	tex, err := LegacyTexture(tv, md)
	if err != nil {
		return nil, err
	}
	pos, err := textureCoords(o, m, ps, v.Int("texmapping"), md.Objects["map_object"], v.String("map_bone"), v.String("uvlayer_name"))
	if err != nil {
		return nil, err
	}
	out := make([]legacytex.Result, len(pos))
	for i, p := range pos {
		out[i] = tex.Evaluate(p).ForModifier()
	}
	return out, nil
}

// VolumeTexture samples the texture of a Volume Displace modifier on volume object o (its texture, texture_map_mode and texture_map_object) at positions ps in o's space, each result as the modifiers read it (legacytex.Result.ForModifier): at the position itself, in world space, or in the map object's space; nil when the modifier has no texture.
func VolumeTexture(o *Object, md Modifier, ps [][3]float32) ([]legacytex.Result, error) {
	v := md.Value
	tv := v.Get("texture")
	if !tv.Valid() {
		return nil, nil
	}
	tex, err := LegacyTexture(tv, md)
	if err != nil {
		return nil, err
	}
	mapping := v.Int("texture_map_mode")
	if mapping > texMapObject {
		return nil, fmt.Errorf("texture mapping %d is not evaluated", mapping)
	}
	pos, err := textureCoords(o, nil, ps, mapping, md.Objects["texture_map_object"], "", "")
	if err != nil {
		return nil, err
	}
	out := make([]legacytex.Result, len(pos))
	for i, p := range pos {
		out[i] = tex.Evaluate(p).ForModifier()
	}
	return out, nil
}

// textureCoords returns where a modifier samples its texture at each vertex of m, at the positions ps: its local or world position, its position in the map object's space (or a bone's of an armature map object, posed; the local position without an object), or its UV from -1 to 1 in the named UV map or, unnamed, the active one (the local position without a UV map). A vertex reads its UV from the first of its corners.
func textureCoords(o *Object, m *Mesh, ps [][3]float32, mapping int64, mapOb *Object, bone, uvName string) ([][3]float32, error) {
	pos := make([][3]float32, len(ps))
	copy(pos, ps)
	xf := func(to Mat4) {
		for i, p := range pos {
			q := to.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
			pos[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
		}
	}
	switch mapping {
	case texMapLocal:
	case texMapGlobal:
		xf(o.World)
	case texMapObject:
		space, err := warpSpace(mapOb, bone)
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
		xf(inv.Mul(o.World))
	case texMapUV:
		layer := m.activeUV()
		if uvName != "" {
			layer = m.uvLayer(uvName)
		}
		if layer < 0 {
			break
		}
		seen := make([]bool, len(pos))
		for c, vert := range m.CornerVerts {
			if !seen[vert] {
				seen[vert] = true
				uv := m.UVs[layer].Data[c]
				pos[vert] = [3]float32{float32(2*float64(uv[0]) - 1), float32(2*float64(uv[1]) - 1), 0}
			}
		}
	default:
		return nil, fmt.Errorf("texture coordinates %d are not evaluated", mapping)
	}
	return pos, nil
}

// activeUV returns the index of m's active UV map, which the modifiers that sample a texture by UV read when they name none: the one the mesh names active, else its render one (m.UVs[0]); -1 for a mesh without UV maps.
func (m *Mesh) activeUV() int {
	if b := m.Value.Deref("active_uv_map_attribute"); b != nil {
		if i := m.uvLayer(cString(b.Data)); i >= 0 {
			return i
		}
	}
	return m.uvLayer("")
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
