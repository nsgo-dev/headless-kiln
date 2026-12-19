// Package rotsprite turns pixel art by any angle without new colours, with Xenowhirl's RotSprite as Aseprite does, for kiln rotsprite: the sprite is enlarged eight times by three passes of Scale2x, turned with nearest-neighbour sampling, and shrunk back by taking one sample from each 8x8 block, at the offset within the block that agrees with most blocks' commonest colour. Turns by whole quarters are exact pixel moves. It depends on the standard library only.
package rotsprite

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
)

// Scale is how many times larger the sprite is turned: three Scale2x passes.
const Scale = 8

// MaxSide bounds the source's width and height, so the enlarged copy (64 times the pixels) stays within 64 MiB.
const MaxSide = 512

// MaxTolerance bounds Options.Tolerance.
const MaxTolerance = 255

// Options tune the turn.
type Options struct {
	// Tolerance is how far apart, per channel, two opaque colours may be and still count as the same when Scale2x compares neighbours; 0 compares exactly. Pixels that are not opaque compare exactly, and every fully transparent pixel is one colour whatever its RGB.
	Tolerance int
}

// Pivot is the centre of a turn in source pixels from the top left corner of the canvas, so the middle of a w x h sprite is (w/2, h/2).
type Pivot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Center is the pivot in the middle of a w x h canvas.
func Center(w, h int) Pivot { return Pivot{X: float64(w) / 2, Y: float64(h) / 2} }

// pix is a non-premultiplied RGBA colour packed as 0xRRGGBBAA, with every fully transparent colour 0.
type pix uint32

func pack(c color.NRGBA) pix {
	if c.A == 0 {
		return 0
	}
	return pix(c.R)<<24 | pix(c.G)<<16 | pix(c.B)<<8 | pix(c.A)
}

func (p pix) nrgba() color.NRGBA {
	return color.NRGBA{R: uint8(p >> 24), G: uint8(p >> 16), B: uint8(p >> 8), A: uint8(p)}
}

// grid is an image of packed colours, row by row.
type grid struct {
	w, h int
	p    []pix
}

func (g grid) at(x, y int) pix { return g.p[y*g.w+x] }

func fromImage(img image.Image) grid {
	b := img.Bounds()
	n, ok := img.(*image.NRGBA)
	if !ok {
		n = image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(n, n.Rect, img, b.Min, draw.Src)
		b = n.Rect
	}
	g := grid{w: b.Dx(), h: b.Dy(), p: make([]pix, b.Dx()*b.Dy())}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			g.p[y*g.w+x] = pack(n.NRGBAAt(b.Min.X+x, b.Min.Y+y))
		}
	}
	return g
}

func (g grid) image() *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, g.w, g.h))
	for i, p := range g.p {
		c := p.nrgba()
		out.Pix[i*4], out.Pix[i*4+1], out.Pix[i*4+2], out.Pix[i*4+3] = c.R, c.G, c.B, c.A
	}
	return out
}

// same reports whether Scale2x treats a and b as one colour.
func (o Options) same(a, b pix) bool {
	if a == b {
		return true
	}
	if o.Tolerance <= 0 || uint8(a) != 255 || uint8(b) != 255 {
		return false
	}
	for shift := 8; shift < 32; shift += 8 {
		d := int(uint8(a>>shift)) - int(uint8(b>>shift))
		if d > o.Tolerance || -d > o.Tolerance {
			return false
		}
	}
	return true
}

// scale2x doubles g with Scale2x (Andrea Mazzoleni's form of Eric Johnston's EPX): each pixel P becomes four, and a corner takes the colour of its two edge neighbours when they match each other and neither matches the opposite neighbour, else stays P. Neighbours beyond the edge repeat the edge.
func scale2x(g grid, o Options) grid {
	out := grid{w: g.w * 2, h: g.h * 2, p: make([]pix, g.w*g.h*4)}
	for y := 0; y < g.h; y++ {
		up, down := max(y-1, 0), min(y+1, g.h-1)
		for x := 0; x < g.w; x++ {
			left, right := max(x-1, 0), min(x+1, g.w-1)
			p := g.at(x, y)
			a, b, c, d := g.at(x, up), g.at(right, y), g.at(left, y), g.at(x, down)
			e0, e1, e2, e3 := p, p, p, p
			if o.same(c, a) && !o.same(c, d) && !o.same(a, b) {
				e0 = a
			}
			if o.same(a, b) && !o.same(a, c) && !o.same(b, d) {
				e1 = b
			}
			if o.same(d, c) && !o.same(d, b) && !o.same(c, a) {
				e2 = c
			}
			if o.same(b, d) && !o.same(b, a) && !o.same(d, c) {
				e3 = d
			}
			i := 2*y*out.w + 2*x
			out.p[i], out.p[i+1], out.p[i+out.w], out.p[i+out.w+1] = e0, e1, e2, e3
		}
	}
	return out
}

// Scale2x doubles img with one Scale2x pass, the step RotSprite repeats three times; fully transparent pixels come out as transparent black.
func Scale2x(img image.Image, o Options) *image.NRGBA { return scale2x(fromImage(img), o).image() }

// Rotator turns one source sprite by any number of angles, enlarging it once.
type Rotator struct {
	src grid
	big grid
	opt Options
}

// New prepares src for turning.
func New(src image.Image, o Options) (*Rotator, error) {
	b := src.Bounds()
	switch {
	case b.Empty():
		return nil, errors.New("the image is empty")
	case b.Dx() > MaxSide || b.Dy() > MaxSide:
		return nil, fmt.Errorf("the image is %dx%d; RotSprite takes at most %dx%d", b.Dx(), b.Dy(), MaxSide, MaxSide)
	case o.Tolerance < 0 || o.Tolerance > MaxTolerance:
		return nil, fmt.Errorf("tolerance must lie in 0..%d, got %d", MaxTolerance, o.Tolerance)
	}
	return &Rotator{src: fromImage(src), opt: o}, nil
}

// Size is the source's width and height.
func (r *Rotator) Size() (w, h int) { return r.src.w, r.src.h }

// Normalize brings deg into [0, 360), snapping values within 1e-9 of a whole quarter turn onto it.
func Normalize(deg float64) float64 {
	deg = math.Mod(deg, 360)
	if deg < 0 {
		deg += 360
	}
	if q := math.Round(deg / 90); math.Abs(deg-q*90) < 1e-9 {
		deg = math.Mod(q*90, 360)
	}
	return deg
}

// quarter is the number of quarter turns deg is, or -1 when it is not a whole number of them.
func quarter(deg float64) int {
	deg = Normalize(deg)
	if math.Mod(deg, 90) != 0 {
		return -1
	}
	return int(deg / 90)
}

// sincos is the sine and cosine of deg degrees, exact for quarter turns.
func sincos(deg float64) (s, c float64) {
	switch quarter(deg) {
	case 0:
		return 0, 1
	case 1:
		return 1, 0
	case 2:
		return 0, -1
	case 3:
		return -1, 0
	}
	return math.Sincos(Normalize(deg) * math.Pi / 180)
}

// turn moves (x, y) by deg degrees counter-clockwise on screen (y grows downwards) about p. The products are rounded before they are summed, so no architecture fuses them and every GOARCH gets the same bits.
func turn(p Pivot, s, c, x, y float64) (float64, float64) {
	dx, dy := x-p.X, y-p.Y
	return p.X + float64(dx*c) + float64(dy*s), p.Y - float64(dx*s) + float64(dy*c)
}

// Bounds is the canvas rectangle, in source pixels, that holds the source turned by deg degrees counter-clockwise about p. A quarter turn's rectangle is exactly the turned sprite, at the nearest whole pixel when the pivot puts it between two.
func (r *Rotator) Bounds(p Pivot, deg float64) image.Rectangle {
	s, c := sincos(deg)
	w, h := float64(r.src.w), float64(r.src.h)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, k := range [4][2]float64{{0, 0}, {w, 0}, {0, h}, {w, h}} {
		x, y := turn(p, s, c, k[0], k[1])
		minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
	}
	if q := quarter(deg); q >= 0 {
		x0, y0 := int(math.Floor(minX+0.5)), int(math.Floor(minY+0.5))
		tw, th := r.src.w, r.src.h
		if q%2 == 1 {
			tw, th = th, tw
		}
		return image.Rect(x0, y0, x0+tw, y0+th)
	}
	const eps = 1e-9
	return image.Rect(int(math.Floor(minX+eps)), int(math.Floor(minY+eps)), int(math.Ceil(maxX-eps)), int(math.Ceil(maxY-eps)))
}

// Rotate draws the source turned by deg degrees counter-clockwise about p into an image of cell, a rectangle in source pixels, so pixel (0, 0) of the result is canvas pixel cell.Min. Everything outside the turned sprite is transparent, and every pixel is a colour of the source or transparent. The same inputs give the same pixels on every run.
func (r *Rotator) Rotate(p Pivot, deg float64, cell image.Rectangle) *image.NRGBA {
	out := grid{w: cell.Dx(), h: cell.Dy(), p: make([]pix, cell.Dx()*cell.Dy())}
	if q := quarter(deg); q >= 0 {
		r.quarter(out, q, r.Bounds(p, deg).Min.Sub(cell.Min))
		return out.image()
	}
	if r.big.p == nil {
		r.big = scale2x(scale2x(scale2x(r.src, r.opt), r.opt), r.opt)
	}
	s, c := sincos(deg)
	// The offset is chosen over the whole turned sprite, so a cropped or padded cell shows the same pixels.
	k := r.offset(p, s, c, r.Bounds(p, deg))
	sx, sy := k%Scale, k/Scale
	for j := 0; j < out.h; j++ {
		for i := 0; i < out.w; i++ {
			out.p[j*out.w+i] = r.sample(p, s, c, cell.Min.X+i, cell.Min.Y+j, sx, sy)
		}
	}
	return out.image()
}

// quarter draws q quarter turns of the source into out with its top left at at.
func (r *Rotator) quarter(out grid, q int, at image.Point) {
	w, h := r.src.w, r.src.h
	for j := 0; j < out.h; j++ {
		for i := 0; i < out.w; i++ {
			u, v := i-at.X, j-at.Y
			var x, y int
			switch q {
			case 0:
				x, y = u, v
			case 1:
				x, y = w-1-v, u
			case 2:
				x, y = w-1-u, h-1-v
			case 3:
				x, y = v, h-1-u
			}
			if x >= 0 && y >= 0 && x < w && y < h {
				out.p[j*out.w+i] = r.src.at(x, y)
			}
		}
	}
}

// sample is the enlarged source's colour under sub-pixel (sx, sy) of the 8x8 block of canvas pixel (x, y), turned back by the turn; transparent beyond the source.
func (r *Rotator) sample(p Pivot, s, c float64, x, y, sx, sy int) pix {
	qx := float64(x) + (float64(sx)+0.5)/Scale
	qy := float64(y) + (float64(sy)+0.5)/Scale
	// Turning back by deg is turning by -deg: the sine changes sign.
	ux, uy := turn(p, -s, c, qx, qy)
	bx, by := math.Floor(ux*Scale), math.Floor(uy*Scale)
	if bx < 0 || by < 0 || bx >= float64(r.big.w) || by >= float64(r.big.h) {
		return 0
	}
	return r.big.at(int(bx), int(by))
}

// offset picks the sub-pixel each canvas pixel is sampled at, the same for the whole turn as in Xenowhirl's method: the one of the 64 whose colour is its block's commonest colour in the most blocks, so thin lines and single pixels keep their width instead of being lost or doubled between blocks. Ties go to the offset nearest the block's centre, then to the first in row order.
func (r *Rotator) offset(p Pivot, s, c float64, area image.Rectangle) int {
	var score [Scale * Scale]int
	var block, sorted [Scale * Scale]pix
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			uniform := true
			for k := range block {
				block[k] = r.sample(p, s, c, x, y, k%Scale, k/Scale)
				uniform = uniform && block[k] == block[0]
			}
			if uniform {
				continue // every offset agrees, so the block cannot decide
			}
			sorted = block
			slices.Sort(sorted[:])
			common, best, run := sorted[0], 0, 0
			for k := range sorted {
				if k > 0 && sorted[k] == sorted[k-1] {
					run++
				} else {
					run = 1
				}
				if run > best {
					common, best = sorted[k], run
				}
			}
			for k, v := range block {
				if v == common {
					score[k]++
				}
			}
		}
	}
	bestK, bestDist := 0, math.Inf(1)
	for k := range score {
		dx, dy := float64(k%Scale)-3.5, float64(k/Scale)-3.5
		d := dx*dx + dy*dy
		if score[k] > score[bestK] || (score[k] == score[bestK] && d < bestDist) {
			bestK, bestDist = k, d
		}
	}
	return bestK
}
