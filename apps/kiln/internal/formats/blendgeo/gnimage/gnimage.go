// Package gnimage evaluates the image nodes of Blender's geometry nodes: Image, Image Info and Image Texture, which samples an image packed into the .blend or read through gn.Env.Open with Blender's interpolations and extensions.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_image_fixtures.py, without reference to Blender's source code.
package gnimage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // Images packed into a .blend are PNG or JPEG files.
	_ "image/png"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeInputImage":   {Exec: inputImage},
		"GeometryNodeImageInfo":    {Exec: imageInfo},
		"GeometryNodeImageTexture": {Exec: imageTexture, Implicit: map[string]gn.Implicit{"Vector": gn.ImplicitPosition}},
	}
}

// The interpolations and extensions as the Image Texture node stores them.
const (
	interpLinear  = 0
	interpClosest = 1

	extRepeat = 0
	extExtend = 1
	extClip   = 2
	extMirror = 3

	// imageMovie is an image's source when it is a movie.
	imageMovie = 3
)

func inputImage(x *gn.Exec) error {
	x.Set("Image", gn.Value{Type: gn.TImage, ID: x.Node.V.Get("id")})
	return nil
}

// texture is an image as the Image Texture node samples it: RGBA per texel, row 0 at the bottom.
type texture struct {
	w, h int
	px   []float32
	// alpha is set when the picture has an alpha channel.
	alpha bool
	// associate is set for an image whose sampled colour is multiplied by its sampled alpha: one with straight alpha, which Blender holds associated already and associates again.
	associate bool
}

type cacheKey struct {
	block *blend.Block
	frame int
}

// load returns the texture of the image socket key at frame, nil for no image or one that cannot be loaded, which Blender samples as zero.
func load(x *gn.Exec, key string, frame int) (*texture, error) {
	v, err := x.In(key)
	if err != nil {
		return nil, err
	}
	if !v.ID.Valid() {
		return nil, nil
	}
	img, why := blend.ReadImage(v.ID)
	if img == nil {
		if v.ID.Int("source") == imageMovie {
			return nil, fmt.Errorf("the image %s cannot be sampled: %s", v.ID.IDName(), why)
		}
		// An image with no picture samples as zero, as one that does not load.
		return nil, nil
	}
	switch img.Source {
	case "tiled":
		return nil, fmt.Errorf("the image %s is a tiled (UDIM) image, which kiln does not sample in geometry nodes", img.Name)
	case "sequence":
		img = img.FrameImage(frame)
	}
	l := x.Env.Cached(cacheKey{img.Block(), img.Frame}, func() any {
		t, err := decode(x.Env, img)
		return loaded{t, err}
	}).(loaded)
	return l.t, l.err
}

// loaded is a decoded texture, or why it could not be decoded, as the evaluation caches it.
type loaded struct {
	t   *texture
	err error
}

// decode reads img's picture: a generated one, its packed file or the file it names.
func decode(env *gn.Env, img *blend.Image) (*texture, error) {
	if g := img.Generated; g != nil {
		pix := g.Pixels()
		if pix == nil {
			return nil, fmt.Errorf("the generated image %s is %dx%d, too large to sample", img.Name, g.Width, g.Height)
		}
		return toTexture(img, pix)
	}
	data := img.Packed
	if data == nil {
		if env.Open == nil {
			return nil, fmt.Errorf("the image %s is a file, which cannot be read here", img.Name)
		}
		var err error
		if data, err = env.Open(img.Path); err != nil {
			// Blender samples an image it cannot load as zero.
			return nil, nil
		}
	}
	pix, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the image %s is not a PNG, JPEG, BMP, TIFF or WebP image kiln decodes: %w", img.Name, err)
	}
	return toTexture(img, pix)
}

// toTexture converts pix as Blender holds img's pixels for geometry nodes: in a colour space other than Non-Color taken to linear, alpha associated, the bytes of an 8-bit image stored premultiplied first divided by their alpha; a Non-Color image, and one whose alpha is channel packed or ignored, keeps its colour straight.
func toTexture(img *blend.Image, pix image.Image) (*texture, error) {
	convert, data, known := blendshader.ImageToLinear(img.ColorSpace)
	if !known {
		return nil, fmt.Errorf("the image %s is in the colour space %q, which kiln does not convert in geometry nodes", img.Name, img.ColorSpace)
	}
	b := pix.Bounds()
	t := &texture{w: b.Dx(), h: b.Dy(), alpha: hasAlpha(pix)}
	t.px = make([]float32, t.w*t.h*4)
	deep := false
	switch pix.(type) {
	case *image.NRGBA64, *image.RGBA64, *image.Gray16:
		deep = true
	}
	mode := img.AlphaMode
	associate := !data && (mode == "straight" || mode == "premul")
	t.associate = !data && mode == "straight"
	for y := range t.h {
		row := (t.h - 1 - y) * t.w * 4
		for x := range t.w {
			var v [4]float32
			if deep {
				c := color.NRGBA64Model.Convert(pix.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
				v = [4]float32{float32(c.R) / 65535, float32(c.G) / 65535, float32(c.B) / 65535, float32(c.A) / 65535}
				if !data && mode == "premul" && v[3] > 0 {
					v[0], v[1], v[2] = v[0]/v[3], v[1]/v[3], v[2]/v[3]
				}
			} else {
				c := color.NRGBAModel.Convert(pix.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				r, g, bl, a := uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)
				if !data && mode == "premul" {
					r, g, bl = unpremultiplyByte(r, a), unpremultiplyByte(g, a), unpremultiplyByte(bl, a)
				}
				v = [4]float32{float32(r) / 255, float32(g) / 255, float32(bl) / 255, float32(a) / 255}
			}
			if !data {
				rgb := convert([3]float32{v[0], v[1], v[2]})
				v[0], v[1], v[2] = rgb[0], rgb[1], rgb[2]
			}
			switch {
			case mode == "none":
				v[3] = 1
			case associate:
				v[0], v[1], v[2] = v[0]*v[3], v[1]*v[3], v[2]*v[3]
			}
			copy(t.px[row+x*4:], v[:])
		}
	}
	return t, nil
}

// unpremultiplyByte divides alpha a out of the byte c, rounding to the nearest byte within 255.
func unpremultiplyByte(c, a uint32) uint32 {
	switch {
	case a == 0 && c == 0:
		return 0
	case a == 0:
		return 255
	}
	return min((c*255+a/2)/a, 255)
}

// hasAlpha reports whether pix has an alpha channel: a decoded format with alpha, or an associated one, or a palette, with an alpha below one.
func hasAlpha(pix image.Image) bool {
	switch p := pix.(type) {
	case *image.NRGBA, *image.NRGBA64, *image.NYCbCrA, *image.Alpha, *image.Alpha16:
		return true
	case *image.Paletted:
		for _, c := range p.Palette {
			if _, _, _, a := c.RGBA(); a != 0xffff {
				return true
			}
		}
		return false
	case *image.RGBA, *image.RGBA64:
		b := p.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if _, _, _, a := p.At(x, y).RGBA(); a != 0xffff {
					return true
				}
			}
		}
	}
	return false
}

func imageInfo(x *gn.Exec) error {
	frame, err := x.Single("Frame", gn.TInt)
	if err != nil {
		return err
	}
	t, err := load(x, "Image", int(frame.Int(0)))
	if err != nil {
		return err
	}
	var w, h, frames int32
	alpha := false
	if t != nil {
		// A picture, still or the frame of a sequence, counts as one frame.
		w, h, frames, alpha = int32(t.w), int32(t.h), 1, t.alpha
	}
	x.SetField("Width", gn.Single(gn.IntValue(w)))
	x.SetField("Height", gn.Single(gn.IntValue(h)))
	x.SetField("Has Alpha", gn.Single(gn.BoolValue(alpha)))
	x.SetField("Frame Count", gn.Single(gn.IntValue(frames)))
	// Only a movie has a frame rate, and kiln does not decode movies.
	x.SetField("FPS", gn.Single(gn.FloatValue(0)))
	return nil
}

// imageTexture samples the image at the vector's X and Y, its colour and its alpha; no image, or one that does not load, gives zero.
func imageTexture(x *gn.Exec) error {
	st := x.Storage()
	interp, ext := int(st.Int("interpolation")), int(st.Int("extension"))
	frame, err := x.Single("Frame", gn.TInt)
	if err != nil {
		return err
	}
	t, err := load(x, "Image", int(frame.Int(0)))
	if err != nil {
		return err
	}
	vec, err := x.Field("Vector", gn.TVector)
	if err != nil {
		return err
	}
	out := gn.Function(x.Node.Idname, []*gn.Field{vec}, []gn.Type{gn.TColor, gn.TFloat}, func(c *gn.Call, i int) {
		if t == nil {
			c.Out(0).SetColor(i, gn.Col{})
			c.Out(1).SetFloat(i, 0)
			return
		}
		p := c.Vec(0, i)
		s := t.sample(p.X, p.Y, interp, ext)
		if t.associate {
			s[0], s[1], s[2] = s[0]*s[3], s[1]*s[3], s[2]*s[3]
		}
		c.Out(0).SetColor(i, gn.Col{R: s[0], G: s[1], B: s[2], A: s[3]})
		c.Out(1).SetFloat(i, s[3])
	})
	x.SetField("Color", out[0])
	x.SetField("Alpha", out[1])
	return nil
}

func (t *texture) texel(x, y int) [4]float32 {
	o := (y*t.w + x) * 4
	return [4]float32(t.px[o : o+4])
}

// wrap takes texel index i of n to the texel the extension reads, -1 outside a clipped image.
func wrap(i, n, ext int) int {
	switch ext {
	case extRepeat:
		return ((i % n) + n) % n
	case extMirror:
		p := ((i % (2 * n)) + 2*n) % (2 * n)
		if p >= n {
			p = 2*n - 1 - p
		}
		return p
	case extClip:
		if i < 0 || i >= n {
			return -1
		}
		return i
	}
	return min(max(i, 0), n-1)
}

func (t *texture) read(x, y, ext int) [4]float32 {
	x, y = wrap(x, t.w, ext), wrap(y, t.h, ext)
	if x < 0 || y < 0 {
		return [4]float32{}
	}
	return t.texel(x, y)
}

// sample filters the texture at u, v, in texture widths and heights from its bottom left corner.
func (t *texture) sample(u, v float32, interp, ext int) [4]float32 {
	x, y := u*float32(t.w), v*float32(t.h)
	if interp == interpClosest {
		// The texel whose centre is nearest, a centre halfway between two taking the one further from zero. A clipped image reads its edge texels one texel further out than it reaches.
		ix, iy := int(math.Round(float64(x-0.5))), int(math.Round(float64(y-0.5)))
		if ext == extClip {
			if ix < 0 || iy < 0 || ix > t.w || iy > t.h {
				return [4]float32{}
			}
			ext = extExtend
		}
		return t.read(ix, iy, ext)
	}
	fx, fy := x-0.5, y-0.5
	ix, iy := int(math.Floor(float64(fx))), int(math.Floor(float64(fy)))
	tx, ty := fx-float32(ix), fy-float32(iy)
	var out [4]float32
	acc := func(c [4]float32, k float32) {
		for j := range out {
			out[j] += c[j] * k
		}
	}
	if interp == interpLinear {
		acc(t.read(ix, iy, ext), (1-tx)*(1-ty))
		acc(t.read(ix+1, iy, ext), tx*(1-ty))
		acc(t.read(ix, iy+1, ext), (1-tx)*ty)
		acc(t.read(ix+1, iy+1, ext), tx*ty)
		return out
	}
	// Cubic is the uniform cubic B-spline over four texels each way.
	us, vs := cubicWeights(tx), cubicWeights(ty)
	for j := range 4 {
		for i := range 4 {
			acc(t.read(ix-1+i, iy-1+j, ext), us[i]*vs[j])
		}
	}
	return out
}

// cubicWeights are the uniform cubic B-spline's weights of the four texels around t.
func cubicWeights(t float32) [4]float32 {
	return [4]float32{
		(((-1.0/6.0)*t+0.5)*t-0.5)*t + 1.0/6.0,
		((0.5*t-1.0)*t)*t + 2.0/3.0,
		((-0.5*t+0.5)*t+0.5)*t + 1.0/6.0,
		(1.0 / 6.0) * t * t * t,
	}
}
