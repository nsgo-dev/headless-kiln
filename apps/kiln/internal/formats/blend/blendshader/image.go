package blendshader

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Image Texture node, ported from Cycles' svm/image.h, its CPU image sampling (kernel/device/cpu/image.h) and how Cycles stores an image's pixels (util/image_metadata.cpp, blender/image.cpp): an 8-bit image keeps its bytes, its alpha associated in the byte domain and an sRGB one is decoded to linear after filtering; a 16-bit image is converted to linear, alpha associated, before filtering.

func init() {
	register(imageTexture, "ShaderNodeTexImage")
	register(environmentTexture, "ShaderNodeTexEnvironment")
}

// texture is an image as Cycles samples it: RGBA per texel, row 0 at the bottom.
type texture struct {
	img  *blend.Image
	w, h int
	px   []float32
	// srgb is set for an 8-bit sRGB image, whose filtered value is decoded to linear; data for a Non-Color image, whose alpha is never associated.
	srgb, data bool
	// missing is set for an image that could not be loaded, which Cycles draws magenta.
	missing bool
}

// Image projections, interpolations and extensions as NodeTexImage stores them.
const (
	projFlat   = 0
	projBox    = 1
	projSphere = 2
	projTube   = 3

	interpLinear  = 0
	interpClosest = 1

	extRepeat = 0
	extExtend = 1
	extClip   = 2
	extMirror = 3
)

// colorSpaceKind sorts a colour space name into how Cycles reads it: sRGB, scene linear or data, and whether kiln knows it.
func colorSpaceKind(name string) (srgb, data, known bool) {
	n := strings.ToLower(name)
	switch {
	case n == "srgb" || n == "srgb eotf" || n == "srgb 2.2":
		return true, false, true
	case strings.Contains(n, "non-color") || strings.Contains(n, "raw") || strings.Contains(n, "data"):
		return false, true, true
	case n == "linear" || n == "linear rec.709" || n == "linear rec.709 (srgb)" || n == "scene_linear":
		return false, false, true
	}
	return true, false, false
}

// loadTexture converts img's decoded pixels as Cycles stores them; pix nil makes a missing image.
func loadTexture(img *blend.Image, pix image.Image) *texture {
	t := &texture{img: img}
	if pix == nil || pix.Bounds().Empty() {
		t.missing = true
		return t
	}
	srgb, data, _ := colorSpaceKind(img.ColorSpace)
	t.data = data
	b := pix.Bounds()
	t.w, t.h = b.Dx(), b.Dy()
	t.px = make([]float32, t.w*t.h*4)
	ignore := img.AlphaMode == "none"
	// Cycles associates the alpha of an image stored straight, unless it reads the image as data or its alpha is channel packed or ignored.
	associate := !data && img.AlphaMode == "straight"
	deep := false
	fl, _ := pix.(*FloatImage)
	switch pix.(type) {
	case *image.NRGBA64, *image.RGBA64, *image.Gray16, *FloatImage:
		deep = true
	}
	for y := range t.h {
		row := (t.h - 1 - y) * t.w * 4
		for x := range t.w {
			o := row + x*4
			if !deep {
				c := color.NRGBAModel.Convert(pix.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				r, g, bl, a := uint32(c.R), uint32(c.G), uint32(c.B), uint32(c.A)
				if associate {
					r, g, bl = r*a/255, g*a/255, bl*a/255
				}
				if ignore {
					a = 255
				}
				t.px[o], t.px[o+1], t.px[o+2], t.px[o+3] = float32(r)/255, float32(g)/255, float32(bl)/255, float32(a)/255
				continue
			}
			var v [4]float32
			if fl != nil {
				copy(v[:], fl.Pix[(y*fl.W+x)*4:])
			} else {
				c := color.NRGBA64Model.Convert(pix.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
				v = [4]float32{float32(c.R) / 65535, float32(c.G) / 65535, float32(c.B) / 65535, float32(c.A) / 65535}
			}
			if srgb && !data {
				v[0], v[1], v[2] = srgbToLinear(v[0]), srgbToLinear(v[1]), srgbToLinear(v[2])
			}
			if ignore {
				v[3] = 1
			}
			if !data && img.AlphaMode != "channel_packed" && img.AlphaMode != "premul" {
				v[0], v[1], v[2] = v[0]*v[3], v[1]*v[3], v[2]*v[3]
			}
			copy(t.px[o:o+4], v[:])
		}
	}
	t.srgb = srgb && !data && !deep
	return t
}

// FloatImage is an image of floating-point RGBA, top row first, as an HDR or OpenEXR file decodes; Options.Image returns one for such a file, which Cycles keeps in float. At clamps it to 16 bits for code that reads it as an ordinary image.
type FloatImage struct {
	W, H int
	Pix  []float32
}

func (f *FloatImage) ColorModel() color.Model { return color.NRGBA64Model }
func (f *FloatImage) Bounds() image.Rectangle { return image.Rect(0, 0, f.W, f.H) }
func (f *FloatImage) At(x, y int) color.Color {
	if !(image.Point{X: x, Y: y}.In(f.Bounds())) {
		return color.NRGBA64{}
	}
	q := func(v float32) uint16 { return uint16(min(max(v, 0), 1)*65535 + 0.5) }
	p := f.Pix[(y*f.W+x)*4:]
	return color.NRGBA64{R: q(p[0]), G: q(p[1]), B: q(p[2]), A: q(p[3])}
}

func (t *texture) texel(x, y int) [4]float32 {
	o := (y*t.w + x) * 4
	return [4]float32{t.px[o], t.px[o+1], t.px[o+2], t.px[o+3]}
}

func (t *texture) texelClip(x, y int) [4]float32 {
	if x < 0 || x >= t.w || y < 0 || y >= t.h {
		return [4]float32{}
	}
	return t.texel(x, y)
}

// frac is Cycles' frac: x's integer part rounded down and what is left, except that a negative whole number steps down one further, as Cycles' does.
func frac(x float32) (float32, int) {
	i := int(x)
	if x < 0 {
		i--
	}
	return x - float32(i), i
}

func wrapPeriodic(x, w int) int {
	x %= w
	if x < 0 {
		x += w
	}
	return x
}

func wrapClamp(x, w int) int { return min(max(x, 0), w-1) }

func wrapMirror(x, w int) int {
	xx := x
	if x < 0 {
		xx = x + 1
	}
	if xx < 0 {
		xx = -xx
	}
	m := xx % (2 * w)
	if m >= w {
		return 2*w - m - 1
	}
	return m
}

func (t *texture) wrap(i, n, ext int) int {
	switch ext {
	case extRepeat:
		return wrapPeriodic(i, n)
	case extMirror:
		return wrapMirror(i, n)
	case extClip:
		return i
	}
	return wrapClamp(i, n)
}

func (t *texture) read(x, y, ext int) [4]float32 {
	if ext == extClip {
		return t.texelClip(x, y)
	}
	return t.texel(x, y)
}

// sample filters the texture at uv, before Cycles' alpha unassociation and sRGB decoding.
func (t *texture) sample(u, v float32, interp, ext int) [4]float32 {
	if t.missing {
		return [4]float32{1, 0, 1, 1}
	}
	x, y := u*float32(t.w), v*float32(t.h)
	var out [4]float32
	acc := func(c [4]float32, k float32) {
		out[0] += c[0] * k
		out[1] += c[1] * k
		out[2] += c[2] * k
		out[3] += c[3] * k
	}
	switch interp {
	case interpClosest:
		_, ix := frac(x)
		_, iy := frac(y)
		if ext == extClip && (ix < 0 || ix >= t.w || iy < 0 || iy >= t.h) {
			return out
		}
		return t.texel(t.wrap(ix, t.w, ext), t.wrap(iy, t.h, ext))
	case interpLinear:
		tx, ix := frac(x - 0.5)
		ty, iy := frac(y - 0.5)
		if ext == extClip && (ix < -1 || ix >= t.w || iy < -1 || iy >= t.h) {
			return out
		}
		nix, niy := t.wrap(ix+1, t.w, ext), t.wrap(iy+1, t.h, ext)
		ix, iy = t.wrap(ix, t.w, ext), t.wrap(iy, t.h, ext)
		acc(t.read(ix, iy, ext), (1-ty)*(1-tx))
		acc(t.read(nix, iy, ext), (1-ty)*tx)
		acc(t.read(ix, niy, ext), ty*(1-tx))
		acc(t.read(nix, niy, ext), ty*tx)
		return out
	}
	tx, ix := frac(x - 0.5)
	ty, iy := frac(y - 0.5)
	if ext == extClip && (ix < -2 || ix > t.w || iy < -2 || iy > t.h) {
		return out
	}
	var xc, yc [4]int
	for k := range 4 {
		xc[k], yc[k] = t.wrap(ix-1+k, t.w, ext), t.wrap(iy-1+k, t.h, ext)
	}
	us, vs := cubicWeights(tx), cubicWeights(ty)
	for j := range 4 {
		for i := range 4 {
			acc(t.read(xc[i], yc[j], ext), us[i]*vs[j])
		}
	}
	return out
}

// cubicWeights are Cycles' cubic B-spline weights (SET_CUBIC_SPLINE_WEIGHTS).
func cubicWeights(t float32) [4]float32 {
	return [4]float32{
		(((-1.0/6.0)*t+0.5)*t-0.5)*t + 1.0/6.0,
		((0.5*t-1.0)*t)*t + 2.0/3.0,
		((-0.5*t+0.5)*t+0.5)*t + 1.0/6.0,
		(1.0 / 6.0) * t * t * t,
	}
}

// lookup is Cycles' svm_image_texture: the filtered value, its alpha unassociated when the node's Alpha is used, then decoded from sRGB.
func (t *texture) lookup(u, v float32, interp, ext int, unassociate bool) [4]float32 {
	r := t.sample(u, v, interp, ext)
	if unassociate && r[3] != 1 && r[3] != 0 {
		r[0], r[1], r[2] = r[0]/r[3], r[1]/r[3], r[2]/r[3]
	}
	if t.srgb {
		r[0], r[1], r[2] = srgbToLinear(r[0]), srgbToLinear(r[1]), srgbToLinear(r[2])
	}
	return r
}

// mapToSphere and mapToTube are Cycles' map_to_sphere and map_to_tube.
func mapToSphere(co vec) (float32, float32) {
	l := co.Dot(co)
	if l <= 0 {
		return 0, 0
	}
	var u float32
	if co.X != 0 || co.Y != 0 {
		u = float32(0.5 - math.Atan2(float64(co.X), float64(co.Y))/(2*math.Pi))
	}
	c := float64(co.Z / float32(math.Sqrt(float64(l))))
	c = math.Max(-1, math.Min(1, c))
	return u, float32(1 - math.Acos(c)/math.Pi)
}

func mapToTube(co vec) (float32, float32) {
	l := float32(math.Sqrt(float64(co.X*co.X + co.Y*co.Y)))
	if l <= 0 {
		return 0, 0
	}
	return float32((1 - math.Atan2(float64(co.X/l), float64(co.Y/l))/math.Pi) * 0.5), (co.Z + 1) * 0.5
}

func remapSquare(co vec) vec {
	return vec{X: (co.X - 0.5) * 2, Y: (co.Y - 0.5) * 2, Z: (co.Z - 0.5) * 2}
}

// boxWeights are the weights svm_node_tex_image_box gives the three projections by the object-space normal.
func boxWeights(n vec, blend float32) vec {
	n = n.Abs()
	s := n.X + n.Y + n.Z
	if s > 0 {
		n = n.Scale(1 / s)
	}
	var w vec
	limit := 0.5 * (1 + blend)
	switch {
	case n.X > limit*(n.X+n.Y) && n.X > limit*(n.X+n.Z):
		w.X = 1
	case n.Y > limit*(n.X+n.Y) && n.Y > limit*(n.Y+n.Z):
		w.Y = 1
	case n.Z > limit*(n.X+n.Z) && n.Z > limit*(n.Y+n.Z):
		w.Z = 1
	case blend > 0:
		switch {
		case n.Z < (1-limit)*(n.Y+n.X):
			w.X = clamp01((n.X/(n.X+n.Y) - 0.5*(1-blend)) / blend)
			w.Y = 1 - w.X
		case n.X < (1-limit)*(n.Y+n.Z):
			w.Y = clamp01((n.Y/(n.Y+n.Z) - 0.5*(1-blend)) / blend)
			w.Z = 1 - w.Y
		case n.Y < (1-limit)*(n.X+n.Z):
			w.X = clamp01((n.X/(n.X+n.Z) - 0.5*(1-blend)) / blend)
			w.Z = 1 - w.X
		default:
			w.X = ((2-limit)*n.X + (limit - 1)) / (2*limit - 1)
			w.Y = ((2-limit)*n.Y + (limit - 1)) / (2*limit - 1)
			w.Z = ((2-limit)*n.Z + (limit - 1)) / (2*limit - 1)
		}
	default:
		w.X = 1
	}
	return w
}

// texture returns the node's image as Cycles samples it, loading each image once per compile; nil when the node has no image.
func (c *compiler) texture(x *nc) *texture {
	iv := x.n.v.Get("id")
	if !iv.Valid() {
		return nil
	}
	if t := c.textures[iv.Block()]; t != nil {
		return t
	}
	img, why := blend.ReadImage(iv)
	var pix image.Image
	switch {
	case img == nil:
		c.once("texture", "img:"+iv.IDName(), "the image %s cannot be read: %s; Cycles draws it magenta", iv.IDName(), why)
		img = &blend.Image{Name: iv.IDName(), ColorSpace: "sRGB", AlphaMode: "straight"}
	case c.opts.Image == nil:
	default:
		var err error
		pix, err = c.opts.Image(img)
		if err != nil {
			c.once("texture", "img:"+img.Name, "the image %s cannot be loaded: %v; Cycles draws it magenta", img.Name, err)
		}
	}
	if _, _, known := colorSpaceKind(img.ColorSpace); !known && pix != nil {
		c.once("texture", "cs:"+img.Name, "the image %s is in the colour space %q, which is read as sRGB", img.Name, img.ColorSpace)
	}
	t := loadTexture(img, pix)
	c.textures[iv.Block()] = t
	c.p.images = append(c.p.images, t)
	return t
}

func imageTexture(x *nc) {
	st := x.n.v.Get("storage")
	proj, blendW := int(st.Int("projection")), float32(st.Float("projection_blend"))
	interp, ext := int(st.Int("interpolation")), int(st.Int("extension"))
	t := x.c.texture(x)
	co := x.point(srcUV, "Vector")
	col, alpha := x.out("Color"), x.out("Alpha")
	if t == nil {
		x.run(func(e *ectx) { e.vals[col], e.vals[alpha] = vec{}, vec{} })
		return
	}
	x.c.p.needs.images = true
	unassociate := x.c.used(x.n)["Alpha"] && !t.data && t.img.AlphaMode != "channel_packed" && t.img.AlphaMode != "none"
	if proj == projBox {
		x.varies()
		x.c.p.needs.mesh = true
	}
	x.run(func(e *ectx) {
		c := e.v(co)
		var f [4]float32
		switch proj {
		case projBox:
			n := e.p.s.toObject(xformNormal, e.p.N)
			w := boxWeights(n, blendW)
			add := func(k, u, v float32) {
				if k <= 0 {
					return
				}
				s := t.lookup(u, v, interp, ext, unassociate)
				for i := range f {
					f[i] += s[i] * k
				}
			}
			if n.X < 0 {
				add(w.X, 1-c.Y, c.Z)
			} else {
				add(w.X, c.Y, c.Z)
			}
			if n.Y > 0 {
				add(w.Y, 1-c.X, c.Z)
			} else {
				add(w.Y, c.X, c.Z)
			}
			if n.Z > 0 {
				add(w.Z, 1-c.Y, c.X)
			} else {
				add(w.Z, c.Y, c.X)
			}
		case projSphere:
			u, v := mapToSphere(remapSquare(c))
			f = t.lookup(u, v, interp, ext, unassociate)
		case projTube:
			u, v := mapToTube(remapSquare(c))
			f = t.lookup(u, v, interp, ext, unassociate)
		default:
			f = t.lookup(c.X, c.Y, interp, ext, unassociate)
		}
		e.vals[col], e.vals[alpha] = vec{X: f[0], Y: f[1], Z: f[2]}, vec{X: f[3]}
	})
}

// environmentTexture is Cycles' svm_node_tex_environment: the image looked up along a direction, by default the point's position, which in a world is the ray's direction, in the equirectangular or mirror ball projection, repeating.
func environmentTexture(x *nc) {
	st := x.n.v.Get("storage")
	proj, interp := int(st.Int("projection")), int(st.Int("interpolation"))
	t := x.c.texture(x)
	co := x.point(srcPosition, "Vector")
	tm := texMapping(st.Sub("base").Sub("tex_mapping"))
	col := x.out("Color")
	if t == nil {
		x.run(func(e *ectx) { e.vals[col] = vec{} })
		return
	}
	x.c.p.needs.images = true
	x.run(func(e *ectx) {
		u, v := environmentUV(mapped(e, co, tm), proj)
		// Cycles never unassociates the environment's alpha, so an image with alpha gives its colour times its alpha.
		f := t.lookup(u, v, interp, extRepeat, false)
		e.vals[col] = vec{X: f[0], Y: f[1], Z: f[2]}
	})
}

// environmentUV is Cycles' svm_node_tex_environment_projection with direction_to_equirectangular and direction_to_mirrorball (kernel/camera/projection.h).
func environmentUV(co vec, proj int) (float32, float32) {
	co = co.SafeNormalize()
	if proj == 0 {
		if co == (vec{}) {
			return 0, 0
		}
		u := (float32(math.Atan2(float64(co.Y), float64(co.X))) - math.Pi) / (-2 * math.Pi)
		v := (float32(math.Acos(float64(co.Z/co.Len()))) - math.Pi) / -math.Pi
		return u, v
	}
	co.Y--
	if div := 2 * float32(math.Sqrt(float64(max(-0.5*co.Y, 0)))); div > 0 {
		co = co.Scale(1 / div)
	}
	return 0.5 * (co.X + 1), 0.5 * (co.Z + 1)
}
