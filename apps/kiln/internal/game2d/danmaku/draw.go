package danmaku

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

// Background is the preview's clear colour.
var Background = color.RGBA{R: 8, G: 10, B: 24, A: 255}

// frameColors are the outer colours of Kiln's bullet frames; a frame Kiln does not draw previews as an orb in the last colour.
var frameColors = map[string]string{FrameOrb: "#ff3d8b", FrameNeedle: "#3dc8ff", FrameStar: "#ffd23d", "": "#b05cff"}

// SpriteSize is the side in pixels of the sprite drawn for bullets of hit radius r: four radii, so the glow reaches a radius past the hit circle, a multiple of 4 from 16 to 256.
func SpriteSize(r float64) int {
	return min(max(int(math.Ceil(r))*4, 16), 256)
}

// DrawSprite draws frame's bullet sprite at size pixels square with straight alpha that reaches 0 at its border, bright enough to draw additively (source colour times alpha added to the screen) or alpha blended: an orb is a white core in a coloured rim and glow, a needle a streak pointing along +X with its hot head forward (for faceHeading), a star five glowing spikes. Any other frame draws as an orb.
func DrawSprite(frame string, size int) (*image.NRGBA, error) {
	if size < mediatexspecaa.MinTexSparkDim || size > 256 {
		return nil, fmt.Errorf("sprite size must be %d..256, got %d", mediatexspecaa.MinTexSparkDim, size)
	}
	o := mediatexspecaa.DefaultTexSparkOptions()
	o.Width, o.Height, o.Noise, o.CoreColor = size, size, 0, "#ffffff"
	switch frame {
	case FrameNeedle:
		o.Shape, o.Color, o.Thickness, o.Softness = mediatexspecaa.TexSparkSpark, frameColors[FrameNeedle], 0.35, 0.2
	case FrameStar:
		o.Shape, o.Color, o.Arms, o.Softness = mediatexspecaa.TexSparkStar, frameColors[FrameStar], 5, 0.25
	default:
		return drawOrb(size, frameColor(frame)), nil
	}
	img, _, err := mediatexspecaa.GenerateTexSpark(o)
	return img, err
}

func frameColor(frame string) [3]float64 {
	hex, ok := frameColors[frame]
	if !ok {
		hex = frameColors[""]
	}
	var c [3]float64
	for i := range c {
		var v int
		fmt.Sscanf(hex[1+2*i:3+2*i], "%02x", &v)
		c[i] = float64(v) / 255
	}
	return c
}

// drawOrb draws the classic danmaku orb: a white core filling the inner half of the hit circle, a rim of col out to the hit circle (half the sprite's radius) and a glow fading to nothing at the border.
func drawOrb(size int, col [3]float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	half := float64(size) / 2
	for y := range size {
		for x := range size {
			dx, dy := (float64(x)+0.5-half)/half, (float64(y)+0.5-half)/half
			r := math.Hypot(dx, dy)
			body := smooth(0.5, 0.44, r)
			glow := 0.55 * math.Exp(-math.Max(0, r-0.45)/0.16) * smooth(0.92, 0.65, r)
			a := math.Min(1, body+glow)
			heat := smooth(0.3, 0.18, r)
			if a <= 0 {
				continue
			}
			i := img.PixOffset(x, y)
			for k := range 3 {
				img.Pix[i+k] = u8(col[k] + (1-col[k])*heat)
			}
			img.Pix[i+3] = u8(a)
		}
	}
	return img
}

// smooth is a smoothstep from edge0 to edge1, which may run either way.
func smooth(edge0, edge1, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-edge0)/(edge1-edge0)))
	return t * t * (3 - 2*t)
}

func u8(v float64) uint8 { return uint8(math.Round(math.Min(1, math.Max(0, v)) * 255)) }

// Canvas draws a run's steps: bullets additively over the background, with trails that fade a share each step.
type Canvas struct {
	run   *Run
	scale float64
	w, h  int
	// trail is linear RGB light left by bullets in earlier steps.
	trail   []float32
	sprites []*image.NRGBA
	colors  [][3]float64
	// Decay is the share of a trail kept each step.
	Decay float32
}

// NewCanvas returns a canvas of run's play area at scale pixels a point, its sprites drawn at the sizes the patterns' radii give.
func NewCanvas(run *Run, scale float64) (*Canvas, error) {
	if !(scale > 0) || scale > 8 {
		return nil, fmt.Errorf("scale must be above 0 and at most 8, got %g", scale)
	}
	w, h := max(1, int(math.Round(run.Setup.W*scale))), max(1, int(math.Round(run.Setup.H*scale)))
	if w*h > MaxCells {
		return nil, fmt.Errorf("a %dx%d preview is over the %d pixels one may take; lower scale", w, h, MaxCells)
	}
	c := &Canvas{run: run, scale: scale, w: w, h: h, trail: make([]float32, w*h*3), Decay: float32(math.Pow(0.06, run.Dt/0.5))}
	for _, p := range run.Patterns {
		img, err := DrawSprite(p.Frame, SpriteSize(float64(p.Radius)))
		if err != nil {
			return nil, err
		}
		c.sprites = append(c.sprites, img)
		c.colors = append(c.colors, frameColor(p.Frame))
	}
	return c, nil
}

// Size returns the canvas's size in pixels.
func (c *Canvas) Size() (w, h int) { return c.w, c.h }

// Advance fades the trails and adds step i's bullets to them; call it for every step in order.
func (c *Canvas) Advance(i int) {
	for k := range c.trail {
		c.trail[k] *= c.Decay
	}
	for _, b := range c.run.Steps[i] {
		col := c.colors[b.Pattern]
		x, y := float64(b.X)*c.scale, float64(b.Y)*c.scale
		r := math.Max(0.8, float64(b.Radius)*c.scale*0.6)
		x0, x1 := max(0, int(math.Floor(x-r-1))), min(c.w-1, int(math.Ceil(x+r+1)))
		y0, y1 := max(0, int(math.Floor(y-r-1))), min(c.h-1, int(math.Ceil(y+r+1)))
		for py := y0; py <= y1; py++ {
			for px := x0; px <= x1; px++ {
				d := math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)
				a := float32(0.18 * smooth(r+0.5, r-0.5, d))
				if a <= 0 {
					continue
				}
				k := (py*c.w + px) * 3
				for ch := range 3 {
					c.trail[k+ch] = min(4, c.trail[k+ch]+a*float32(col[ch]))
				}
			}
		}
	}
}

// Frame draws step i: the background, the trails, every bullet's sprite added on top (turned to its heading when its pattern faces it), and the emitter and the player's hitbox, radius hitbox points, as markers.
func (c *Canvas) Frame(i int, hitbox float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, c.w, c.h))
	bg := [3]float32{float32(Background.R) / 255, float32(Background.G) / 255, float32(Background.B) / 255}
	light := make([]float32, len(c.trail))
	for k := range light {
		light[k] = bg[k%3] + c.trail[k]
	}
	for _, b := range c.run.Steps[i] {
		p := c.run.Patterns[b.Pattern]
		heading := 0.0
		if p.FaceHeading {
			heading = float64(b.Heading)
		}
		c.addSprite(light, c.sprites[b.Pattern], float64(b.X)*c.scale, float64(b.Y)*c.scale, heading)
	}
	for k := 0; k < len(light); k += 3 {
		o := k / 3 * 4
		img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = u8(float64(light[k])), u8(float64(light[k+1])), u8(float64(light[k+2])), 255
	}
	s := c.run.Setup
	ring(img, s.EmitterX*c.scale, s.EmitterY*c.scale, 3*c.scale, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	ring(img, s.PlayerX*c.scale, s.PlayerY*c.scale, math.Max(1.5, hitbox*c.scale), color.RGBA{R: 80, G: 255, B: 120, A: 255})
	return img
}

// addSprite adds spr, scaled to c's scale and turned by heading radians clockwise, centred at x, y, to light.
func (c *Canvas) addSprite(light []float32, spr *image.NRGBA, x, y, heading float64) {
	sw := float64(spr.Rect.Dx())
	half := sw / 2 * c.scale
	reach := half * math.Sqrt2
	x0, x1 := max(0, int(math.Floor(x-reach))), min(c.w-1, int(math.Ceil(x+reach)))
	y0, y1 := max(0, int(math.Floor(y-reach))), min(c.h-1, int(math.Ceil(y+reach)))
	sin, cos := math.Sincos(heading)
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			dx, dy := float64(px)+0.5-x, float64(py)+0.5-y
			// Undo the turn, then the scale, into the sprite's pixels.
			u := (dx*cos+dy*sin)/c.scale + sw/2
			v := (-dx*sin+dy*cos)/c.scale + sw/2
			r, g, b, a := bilinear(spr, u, v)
			if a <= 0 {
				continue
			}
			k := (py*c.w + px) * 3
			light[k] += float32(r * a)
			light[k+1] += float32(g * a)
			light[k+2] += float32(b * a)
		}
	}
}

// bilinear samples img at u, v pixels from its top left, returning straight colour and alpha in 0..1, transparent outside it.
func bilinear(img *image.NRGBA, u, v float64) (r, g, b, a float64) {
	u, v = u-0.5, v-0.5
	x0, y0 := int(math.Floor(u)), int(math.Floor(v))
	fx, fy := u-float64(x0), v-float64(y0)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var acc [4]float64
	for _, t := range [4]struct {
		x, y int
		w    float64
	}{{x0, y0, (1 - fx) * (1 - fy)}, {x0 + 1, y0, fx * (1 - fy)}, {x0, y0 + 1, (1 - fx) * fy}, {x0 + 1, y0 + 1, fx * fy}} {
		if t.x < 0 || t.y < 0 || t.x >= w || t.y >= h || t.w == 0 {
			continue
		}
		i := img.PixOffset(t.x, t.y)
		al := float64(img.Pix[i+3]) / 255
		// Premultiply before filtering so transparent texels' colours do not bleed in.
		for ch := range 3 {
			acc[ch] += t.w * float64(img.Pix[i+ch]) / 255 * al
		}
		acc[3] += t.w * al
	}
	if acc[3] <= 0 {
		return 0, 0, 0, 0
	}
	return acc[0] / acc[3], acc[1] / acc[3], acc[2] / acc[3], acc[3]
}

// ring draws an antialiased one-pixel circle of radius r at x, y over img.
func ring(img *image.RGBA, x, y, r float64, col color.RGBA) {
	b := img.Rect
	x0, x1 := max(b.Min.X, int(math.Floor(x-r-2))), min(b.Max.X-1, int(math.Ceil(x+r+2)))
	y0, y1 := max(b.Min.Y, int(math.Floor(y-r-2))), min(b.Max.Y-1, int(math.Ceil(y+r+2)))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			d := math.Abs(math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y) - r)
			a := math.Max(0, 1-d)
			if a <= 0 {
				continue
			}
			i := img.PixOffset(px, py)
			for ch, v := range [3]uint8{col.R, col.G, col.B} {
				img.Pix[i+ch] = uint8(math.Round(float64(img.Pix[i+ch])*(1-a) + float64(v)*a))
			}
		}
	}
}

// dot draws an antialiased white disc of radius r at x, y over img.
func dot(img *image.RGBA, x, y, r float64) {
	b := img.Rect
	x0, x1 := max(b.Min.X, int(math.Floor(x-r-1))), min(b.Max.X-1, int(math.Ceil(x+r+1)))
	y0, y1 := max(b.Min.Y, int(math.Floor(y-r-1))), min(b.Max.Y-1, int(math.Ceil(y+r+1)))
	for py := y0; py <= y1; py++ {
		for px := x0; px <= x1; px++ {
			a := math.Min(1, math.Max(0, r+0.5-math.Hypot(float64(px)+0.5-x, float64(py)+0.5-y)))
			if a <= 0 {
				continue
			}
			i := img.PixOffset(px, py)
			for ch := range 3 {
				img.Pix[i+ch] = uint8(math.Round(float64(img.Pix[i+ch])*(1-a) + 255*a))
			}
		}
	}
}

// Strip lays tiles side by side, gap pixels of the background apart.
func Strip(tiles []*image.RGBA, gap int) *image.RGBA {
	w, h := 0, 0
	for _, t := range tiles {
		w += t.Rect.Dx()
		h = max(h, t.Rect.Dy())
	}
	w += gap * max(0, len(tiles)-1)
	out := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = 40, 44, 64, 255
	}
	x := 0
	for _, t := range tiles {
		for y := range t.Rect.Dy() {
			copy(out.Pix[out.PixOffset(x, y):], t.Pix[t.PixOffset(0, y):t.PixOffset(t.Rect.Dx(), y)])
		}
		x += t.Rect.Dx() + gap
	}
	return out
}

// Heatmap draws step i's clearance at scale pixels a point: red where the hitbox does not fit, brighter the deeper the overlap, and from amber to dark teal where it fits, darker the more room it has; cells outside the checked area are dimmed and a -near disc is outlined in cyan. The bullets are white dots at their centres, the largest empty disc a green ring (magenta when the hitbox does not fit it) and the player's position a cross.
func Heatmap(run *Run, g *Grid, i int, o QAOptions, scale float64) (*image.RGBA, error) {
	if !(scale > 0) || scale > 8 {
		return nil, fmt.Errorf("scale must be above 0 and at most 8, got %g", scale)
	}
	s := run.Setup
	w, h := max(1, int(math.Round(s.W*scale))), max(1, int(math.Round(s.H*scale)))
	if w*h > MaxCells {
		return nil, fmt.Errorf("a %dx%d heatmap is over the %d pixels one may take; lower scale", w, h, MaxCells)
	}
	c := g.Clearance(run.Steps[i])
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	hb := math.Max(o.Hitbox, 1e-6)
	for py := range h {
		for px := range w {
			cx := min(g.W-1, int((float64(px)+0.5)/scale/g.Cell))
			cy := min(g.H-1, int((float64(py)+0.5)/scale/g.Cell))
			j := cy*g.W + cx
			v := c[j]
			var col [3]float64
			if v < o.Hitbox {
				t := 1 - v/hb
				col = [3]float64{0.55 + 0.45*t, 0.08, 0.10}
			} else {
				t := math.Min(1, (v-o.Hitbox)/(4*hb))
				col = [3]float64{0.95*(1-t) + 0.04*t, 0.70*(1-t) + 0.22*t, 0.20*(1-t) + 0.26*t}
			}
			if !g.scope[j] {
				for k := range col {
					col[k] *= 0.35
				}
			}
			k := img.PixOffset(px, py)
			img.Pix[k], img.Pix[k+1], img.Pix[k+2], img.Pix[k+3] = u8(col[0]), u8(col[1]), u8(col[2]), 255
		}
	}
	for _, b := range run.Steps[i] {
		dot(img, float64(b.X)*scale, float64(b.Y)*scale, math.Max(0.6, 0.35*float64(b.Radius)*scale))
	}
	if o.Near > 0 {
		ring(img, s.PlayerX*scale, s.PlayerY*scale, o.Near*scale, color.RGBA{R: 80, G: 220, B: 255, A: 255})
	}
	best, bx, by := -1.0, 0.0, 0.0
	for j, v := range c {
		if g.scope[j] && v > best {
			best = v
			bx, by = g.Center(j)
		}
	}
	gapCol := color.RGBA{R: 60, G: 255, B: 110, A: 255}
	if best < o.Hitbox {
		gapCol = color.RGBA{R: 255, G: 60, B: 255, A: 255}
	}
	ring(img, bx*scale, by*scale, math.Max(1, best*scale), gapCol)
	arm := math.Max(3, o.Hitbox*scale)
	px, py := s.PlayerX*scale, s.PlayerY*scale
	for d := -arm; d <= arm; d += 0.5 {
		for _, p := range [][2]float64{{px + d, py}, {px, py + d}} {
			x, y := int(math.Floor(p[0])), int(math.Floor(p[1]))
			if image.Pt(x, y).In(img.Rect) {
				k := img.PixOffset(x, y)
				img.Pix[k], img.Pix[k+1], img.Pix[k+2] = 255, 255, 255
			}
		}
	}
	return img, nil
}

// FramesUsed returns the frames the run's patterns name with the largest hit radius each is drawn for, sorted by name; an empty frame is left out.
func FramesUsed(run *Run) (names []string, radius map[string]float64) {
	radius = map[string]float64{}
	for _, p := range run.Patterns {
		if p.Frame == "" {
			continue
		}
		if _, ok := radius[p.Frame]; !ok {
			names = append(names, p.Frame)
		}
		radius[p.Frame] = math.Max(radius[p.Frame], float64(p.Radius))
	}
	slices.Sort(names)
	return names, radius
}
