package blend

import (
	"image"
	"image/color"
	"math"
)

// Generated images: the blank, UV grid and colour grid pictures Blender draws for an image it generates rather than reads. The patterns were measured from the pixels Blender 5.2 gives such images through its Python API (Image.pixels) at many sizes, byte and float, without reference to Blender's source code: both draw in sRGB-encoded values, which a byte image keeps, truncated to bytes with constants of their own, and a float image decodes to linear.

// Generated says how Blender draws a generated image.
type Generated struct {
	// Kind is blank, uv_grid or color_grid.
	Kind          string
	Width, Height int
	// Float is set for a 32-bit float image, which holds linear values; a byte image holds sRGB-encoded bytes.
	Float bool
	// Color is a blank image's colour, sRGB-encoded RGBA as Blender's colour picker shows it.
	Color [4]float32
}

// FloatImage is an image of floating-point RGBA, top row first, as a float generated image draws and an HDR or OpenEXR file decodes; Cycles keeps such an image in float. Pix keeps the values as they are, while At clamps them to 16 bits for code that reads it as an ordinary image.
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

// MaxGeneratedSize bounds the width and height Pixels draws, as Blender's own generated images are at most 16384 pixels a side (Image.generated_width).
const MaxGeneratedSize = 16384

// Pixels draws the image as Blender generates it: an *image.NRGBA of sRGB bytes, or a *FloatImage of linear values for a float image; nil for a size out of range. A colour grid is drawn without the letter and number Blender writes in each of its squares.
func (g *Generated) Pixels() image.Image {
	w, h := g.Width, g.Height
	if w <= 0 || h <= 0 || w > MaxGeneratedSize || h > MaxGeneratedSize {
		return nil
	}
	var px func(x, y int) [4]float32
	switch g.Kind {
	case "uv_grid":
		px = func(x, y int) [4]float32 { return uvGrid(x, y, g.Float) }
	case "color_grid":
		block := colorGridBlock(w)
		px = func(x, y int) [4]float32 { return colorGrid(x, y, w, h, block, g.Float) }
	default:
		c := g.Color
		if g.Float {
			c = [4]float32{srgbDecode(c[0]), srgbDecode(c[1]), srgbDecode(c[2]), c[3]}
		} else {
			for i := range c {
				// Blender scales in single precision, so 0.9 makes 230.
				c[i] = float32(math.Round(float64(min(max(c[i], 0), 1)*255))) / 255
			}
		}
		px = func(int, int) [4]float32 { return c }
	}
	r := image.Rect(0, 0, w, h)
	if g.Float {
		out := &FloatImage{W: w, H: h, Pix: make([]float32, w*h*4)}
		for y := range h {
			for x := range w {
				// Blender's rows run bottom up.
				c := px(x, h-1-y)
				copy(out.Pix[(y*w+x)*4:], c[:])
			}
		}
		return out
	}
	out := image.NewNRGBA(r)
	for y := range h {
		for x := range w {
			c := px(x, h-1-y)
			o := out.PixOffset(x, y)
			for i := range 4 {
				out.Pix[o+i] = uint8(math.Round(float64(c[i]) * 255))
			}
		}
	}
	return out
}

// uvGrid is the UV grid at pixel x, y counted from the bottom left: 32-pixel squares of light and dark grey, the bottom left light, each with a cross of seven pixels at its centre whose hue steps an eighth of the way round for each square it lies off the diagonal.
func uvGrid(x, y int, float bool) [4]float32 {
	cx, cy := x/32, y/32
	var v float32
	switch {
	case float && (cx+cy)%2 == 0:
		v = srgbDecode(0.58)
	case float:
		v = srgbDecode(0.25)
	case (cx+cy)%2 == 0:
		v = 150.0 / 255
	default:
		v = 64.0 / 255
	}
	c := [4]float32{v, v, v, 1}
	lx, ly := x%32, y%32
	if (lx == 16 && ly >= 13 && ly <= 19) || (ly == 16 && lx >= 13 && lx <= 19) {
		k := cx - cy
		if k < 0 {
			k = -k
		}
		rgb := hsvToRGB(float64(k%8)/8, 0.9, 0.9)
		for i := range 3 {
			if float {
				c[i] = srgbDecode(float32(rgb[i]))
			} else {
				c[i] = float32(math.Floor(rgb[i]*255)) / 255
			}
		}
	}
	return c
}

// colorGridBlock is the width of a colour grid's columns of one hue: the eighth of the image's width, rounded up to a power of two.
func colorGridBlock(w int) int {
	b := 1
	for float64(b) < float64(w)/8 {
		b *= 2
	}
	return b
}

// colorGrid is the colour grid at pixel x, y counted from the bottom left: a grey checker of 1, 4, 32 and 128 pixels with a lighter line every 32 pixels, plus a fully saturated hue that steps round the colour wheel by columns, block pixels wide, and grows from a tenth to half at the top. A byte image adds them in bytes, clamped; a float image in sRGB-encoded values, clamped to one and decoded.
func colorGrid(x, y, w, h, block int, float bool) [4]float32 {
	odd := func(v int) int { return v % 2 }
	line := x%32 == 0 || y%32 == 0
	hue := hsvToRGB(float64(x/block*block)/float64(w), 1, 1)
	t := 0.1 + 0.4*float64(y)/float64(h)
	c := [4]float32{0, 0, 0, 1}
	if float {
		g := 0.3 - 0.015*float64(odd(x+y)) - 0.025*float64(odd(x/4+y/4)) - 0.035*float64(odd(x/32+y/32)) - 0.075*float64(odd(x/128+y/128))
		if line {
			g += 0.25
		}
		for i := range 3 {
			c[i] = srgbDecode(float32(min(g+t*hue[i], 1)))
		}
		return c
	}
	g := 74 - 4*odd(x+y) - 6*odd(x/4+y/4) - 9*odd(x/32+y/32) - 19*odd(x/128+y/128)
	if line {
		g += 63
	}
	for i := range 3 {
		c[i] = float32(min(g+int(t*hue[i]*255), 255)) / 255
	}
	return c
}

// hsvToRGB returns the RGB of hue h (0 to 1 round the wheel), saturation s and value v.
func hsvToRGB(h, s, v float64) [3]float64 {
	h = (h - math.Floor(h)) * 6
	i := int(h)
	f := h - float64(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	switch i % 6 {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	}
	return [3]float64{v, p, q}
}

// srgbDecode is the sRGB transfer function's inverse, extended above one as a power.
func srgbDecode(v float32) float32 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return float32(math.Pow((float64(v)+0.055)/1.055, 2.4))
}
