package mediaachieve

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// Looks of a locked icon.
const (
	LockedGray       = "gray"
	LockedSilhouette = "silhouette"
	LockedDim        = "dim"
)

// LockedStyles lists the locked looks.
var LockedStyles = []string{LockedGray, LockedSilhouette, LockedDim}

// ParseLocked validates a locked look.
func ParseLocked(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !slices.Contains(LockedStyles, s) {
		return "", fmt.Errorf("must be %s, got %q", strings.Join(LockedStyles, ", "), s)
	}
	return s, nil
}

// Locked looks' tone: gray keeps no colour, dim keeps DimSaturation of each pixel's saturation, and both scale brightness down.
const (
	GrayDarken     = 0.6
	DimSaturation  = 0.3
	DimDarken      = 0.42
	silhouetteDark = 0.75
)

// Style is an achievement's backdrop: its frame shape and colours, from bg when HasBG, else its rarity's, else a neutral slate.
type Style struct {
	Frame  string
	Rarity string
	BG     color.RGBA
	HasBG  bool
}

// StyleOf is e's backdrop, rarity standing in for an entry without one.
func StyleOf(e Entry, rarity string) Style {
	st := Style{Frame: e.Frame, Rarity: e.Rarity}
	if st.Frame == "" {
		st.Frame = FrameSquare
	}
	if st.Rarity == "" {
		st.Rarity = rarity
	}
	st.BG, st.HasBG = e.BGColor()
	return st
}

type palette struct{ center, edge, glow, border color.RGBA }

var (
	slatePalette  = palette{rgb(0x3c, 0x43, 0x52), rgb(0x16, 0x19, 0x20), rgb(0x8c, 0x96, 0xaa), rgb(0x6c, 0x74, 0x86)}
	hiddenPalette = palette{rgb(0x36, 0x36, 0x36), rgb(0x12, 0x12, 0x12), rgb(0x70, 0x70, 0x70), rgb(0x5c, 0x5c, 0x5c)}
	hiddenInk     = rgb(0x9c, 0x9c, 0x9c)
	silhouetteInk = rgb(0x12, 0x12, 0x12)
	lockInk       = rgb(0xd0, 0xd0, 0xd0)
	badgeFill     = color.RGBA{R: 10, G: 10, B: 10, A: 235}
)

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 255} }

func mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return color.RGBA{R: l(a.R, b.R), G: l(a.G, b.G), B: l(a.B, b.B), A: 255}
}

func (st Style) palette() palette {
	if st.HasBG {
		white, black := rgb(255, 255, 255), rgb(0, 0, 0)
		return palette{center: mix(st.BG, white, 0.12), edge: mix(st.BG, black, 0.55), glow: mix(st.BG, white, 0.45), border: mix(st.BG, white, 0.4)}
	}
	if c, e, g, b, ok := mediatexdelight.RarityColors(st.Rarity); ok {
		return palette{c, e, g, b}
	}
	return slatePalette
}

// ItemEdge is the side of the square item layer an icon of size with frame holds: the icon's short side, less the room a circle's curve takes.
func ItemEdge(size Size, frame string) int {
	switch frame {
	case FrameCircle:
		return max(1, int(math.Round(float64(size.Edge())*0.82)))
	case FrameHex:
		return max(1, int(math.Round(float64(size.Edge())*0.76)))
	}
	return size.Edge()
}

// shape is an icon's frame outline as a signed distance in pixels, negative inside.
type shape struct {
	w, h   float64
	frame  string
	border float64
}

func newShape(size Size, frame string) shape {
	sh := shape{w: float64(size.W), h: float64(size.H), frame: frame}
	if frame != FrameNone {
		sh.border = math.Max(2, math.Round(float64(size.Edge())*0.03))
	}
	return sh
}

func (sh shape) center() (float64, float64) { return sh.w / 2, sh.h / 2 }

func (sh shape) sdf(px, py float64) float64 {
	cx, cy := sh.center()
	x, y := px-cx, py-cy
	edge := math.Min(sh.w, sh.h)
	switch sh.frame {
	case FrameCircle:
		return math.Hypot(x, y) - (edge/2 - 0.5)
	case FrameRound:
		r := math.Max(3, edge*0.12)
		qx := math.Abs(x) - (sh.w/2 - 0.5 - r)
		qy := math.Abs(y) - (sh.h/2 - 0.5 - r)
		return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
	case FrameHex:
		// Inigo Quilez's hexagon with its x and y swapped, so a vertex points up; r is the inradius, a side's distance from the centre.
		r := (edge/2 - 0.5) * math.Sqrt(3) / 2
		const kx, ky, kz = -0.866025404, 0.5, 0.577350269
		qx, qy := math.Abs(y), math.Abs(x)
		d := 2 * math.Min(kx*qx+ky*qy, 0)
		qx, qy = qx-d*kx, qy-d*ky
		qx -= math.Max(-kz*r, math.Min(kz*r, qx))
		qy -= r
		return math.Copysign(math.Hypot(qx, qy), qy)
	}
	// Square and none fill the canvas; the distance to its edge places the square frame's border.
	return math.Max(math.Abs(x)-sh.w/2, math.Abs(y)-sh.h/2)
}

// FrameDistance is the signed distance in pixels, negative inside, from the pixel position (px, py) to the outline of an icon of size with frame; square and none are the canvas itself.
func FrameDistance(size Size, frame string, px, py float64) float64 {
	return newShape(size, frame).sdf(px, py)
}

// BorderWidth is the width in pixels of the bevelled border Unlocked draws inside an icon of size with frame, 0 for none.
func BorderWidth(size Size, frame string) float64 { return newShape(size, frame).border }

// backdrop draws the frame's filled shape in pal: a radial gradient with a soft central glow and a bevelled border.
func backdrop(size Size, frame string, pal palette) *image.RGBA {
	sh := newShape(size, frame)
	img := image.NewRGBA(image.Rect(0, 0, size.W, size.H))
	cx, cy := sh.center()
	for y := range size.H {
		py := float64(y) + 0.5
		for x := range size.W {
			px := float64(x) + 0.5
			d := sh.sdf(px, py)
			cov := clamp01(0.5 - d)
			if frame == FrameNone || frame == FrameSquare {
				cov = 1
			}
			if cov <= 0 {
				continue
			}
			rad := clamp01(math.Hypot((px-cx)/cx, (py-cy)/cy) / 1.18)
			rs := rad * rad * (3 - 2*rad)
			r := lerp(float64(pal.center.R), float64(pal.edge.R), rs)
			g := lerp(float64(pal.center.G), float64(pal.edge.G), rs)
			b := lerp(float64(pal.center.B), float64(pal.edge.B), rs)
			glow := math.Pow(1-rad, 2.2) * 0.24
			r = lerp(r, float64(pal.glow.R), glow)
			g = lerp(g, float64(pal.glow.G), glow)
			b = lerp(b, float64(pal.glow.B), glow)
			if sh.border > 0 {
				if m := clamp01(0.5 - (-sh.border - d)); m > 0 {
					bevel := clamp01(0.5 - ((px-cx)+(py-cy))/((sh.w+sh.h)*0.7))
					k := 0.78 + 0.34*bevel
					r = lerp(r, math.Min(255, float64(pal.border.R)*k), m)
					g = lerp(g, math.Min(255, float64(pal.border.G)*k), m)
					b = lerp(b, math.Min(255, float64(pal.border.B)*k), m)
				}
			}
			setPremul(img, x, y, r, g, b, cov)
		}
	}
	return img
}

// Unlocked draws the full-colour icon: item, a square transparent layer of ItemEdge(size, st.Frame) pixels framed by mediatexdelight.ComposeIcon, centred on the backdrop.
func Unlocked(item *image.RGBA, size Size, st Style) *image.RGBA {
	img := backdrop(size, st.Frame, st.palette())
	over(img, item, image.Pt((size.W-item.Bounds().Dx())/2, (size.H-item.Bounds().Dy())/2))
	return img
}

// Locked draws the locked icon in look: gray (no colour, darkened), dim (a little colour, darker) or silhouette (the item's shape in near black over a gray backdrop); glyph adds a padlock badge.
func Locked(item *image.RGBA, size Size, st Style, look string, glyph bool) *image.RGBA {
	var img *image.RGBA
	switch look {
	case LockedSilhouette:
		img = backdrop(size, st.Frame, st.palette())
		grayscale(img, silhouetteDark)
		ink := image.NewRGBA(item.Bounds())
		for i := 3; i < len(item.Pix); i += 4 {
			a := float64(item.Pix[i]) / 255
			ink.Pix[i-3] = uint8(math.Round(float64(silhouetteInk.R) * a))
			ink.Pix[i-2] = uint8(math.Round(float64(silhouetteInk.G) * a))
			ink.Pix[i-1] = uint8(math.Round(float64(silhouetteInk.B) * a))
			ink.Pix[i] = item.Pix[i]
		}
		over(img, ink, image.Pt((size.W-ink.Bounds().Dx())/2, (size.H-ink.Bounds().Dy())/2))
	case LockedDim:
		img = Unlocked(item, size, st)
		dim(img, DimSaturation, DimDarken)
	default:
		img = Unlocked(item, size, st)
		grayscale(img, GrayDarken)
	}
	if glyph {
		drawLock(img, size, st.Frame)
	}
	return img
}

// Hidden draws the placeholder of a hidden achievement: a neutral gray backdrop in st's frame with a question mark, the same for every achievement.
func Hidden(size Size, st Style) *image.RGBA {
	img := backdrop(size, st.Frame, hiddenPalette)
	cx, cy := float64(size.W)/2, float64(size.H)/2
	k := float64(size.Edge()) * 0.5
	if st.Frame == FrameCircle {
		k *= 0.85
	}
	t := 0.16 * k
	hc := [2]float64{cx, cy - 0.28*k}
	hr := 0.26 * k
	// The hook runs from the left of its circle over the top to 60 degrees below the right, y pointing down.
	a0, a1 := math.Pi*170/180, math.Pi*(360+60)/180
	end := [2]float64{hc[0] + hr*math.Cos(a1), hc[1] + hr*math.Sin(a1)}
	mid := [2]float64{cx, cy + 0.06*k}
	foot := [2]float64{cx, cy + 0.2*k}
	dot := [2]float64{cx, cy + 0.42*k}
	paint(img, hiddenInk, func(px, py float64) float64 {
		d := arcSDF(px, py, hc, hr, a0, a1) - t/2
		d = math.Min(d, segSDF(px, py, end, mid)-t/2)
		d = math.Min(d, segSDF(px, py, mid, foot)-t/2)
		return math.Min(d, math.Hypot(px-dot[0], py-dot[1])-0.1*k)
	})
	return img
}

// drawLock paints a padlock in a dark round badge at the icon's lower right.
func drawLock(img *image.RGBA, size Size, frame string) {
	edge := float64(size.Edge())
	r := edge * 0.17
	margin := edge * 0.06
	cx, cy := float64(size.W)-margin-r, float64(size.H)-margin-r
	if frame == FrameCircle {
		c := edge / 2 * 0.62
		cx, cy = float64(size.W)/2+c, float64(size.H)/2+c
	}
	paint(img, badgeFill, func(px, py float64) float64 { return math.Hypot(px-cx, py-cy) - r })
	bodyW, bodyH := 0.9*r, 0.68*r
	bodyY := cy + 0.2*r
	sr := 0.28 * r
	sy := bodyY - bodyH/2
	st := 0.13 * r
	paint(img, lockInk, func(px, py float64) float64 {
		qx := math.Abs(px-cx) - (bodyW/2 - 0.1*r)
		qy := math.Abs(py-bodyY) - (bodyH/2 - 0.1*r)
		body := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - 0.1*r
		var shackle float64
		if py <= sy-0.1*r {
			shackle = math.Abs(math.Hypot(px-cx, py-(sy-0.1*r))-sr) - st/2
		} else {
			shackle = math.Max(math.Min(math.Abs(px-(cx-sr)), math.Abs(px-(cx+sr)))-st/2, py-sy-0.05*r)
		}
		return math.Min(body, shackle)
	})
	paint(img, badgeFill, func(px, py float64) float64 {
		hole := math.Hypot(px-cx, py-(bodyY-0.06*r)) - 0.1*r
		slot := math.Max(math.Abs(px-cx)-0.04*r, math.Abs(py-(bodyY+0.08*r))-0.12*r)
		return math.Min(hole, slot)
	})
}

// arcSDF is the distance to the arc of circle c, radius r, from angle a0 to a1 (radians, a0 < a1, y down).
func arcSDF(px, py float64, c [2]float64, r, a0, a1 float64) float64 {
	a := math.Atan2(py-c[1], px-c[0])
	for a < a0 {
		a += 2 * math.Pi
	}
	if a <= a1 {
		return math.Abs(math.Hypot(px-c[0], py-c[1]) - r)
	}
	e0 := math.Hypot(px-(c[0]+r*math.Cos(a0)), py-(c[1]+r*math.Sin(a0)))
	e1 := math.Hypot(px-(c[0]+r*math.Cos(a1)), py-(c[1]+r*math.Sin(a1)))
	return math.Min(e0, e1)
}

func segSDF(px, py float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	t := clamp01(((px-a[0])*dx + (py-a[1])*dy) / (dx*dx + dy*dy))
	return math.Hypot(px-(a[0]+t*dx), py-(a[1]+t*dy))
}

// paint draws c over img wherever the signed distance sdf of a pixel centre is negative, anti-aliased over one pixel.
func paint(img *image.RGBA, c color.RGBA, sdf func(px, py float64) float64) {
	b := img.Bounds()
	layer := image.NewRGBA(b)
	ca := float64(c.A) / 255
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cov := clamp01(0.5-sdf(float64(x)+0.5, float64(y)+0.5)) * ca
			if cov > 0 {
				setPremul(layer, x, y, float64(c.R), float64(c.G), float64(c.B), cov)
			}
		}
	}
	over(img, layer, image.Point{})
}

// grayscale replaces every pixel by its Rec. 709 luma scaled by darken.
func grayscale(img *image.RGBA, darken float64) {
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3 : i+3]
		l := u8((0.2126*float64(p[0]) + 0.7152*float64(p[1]) + 0.0722*float64(p[2])) * darken)
		p[0], p[1], p[2] = l, l, l
	}
}

// dim scales every pixel's HSV saturation by sat and its value by darken, keeping its hue.
func dim(img *image.RGBA, sat, darken float64) {
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3 : i+3]
		v := float64(max(p[0], p[1], p[2]))
		for c := range p {
			p[c] = u8((v - (v-float64(p[c]))*sat) * darken)
		}
	}
}

// Flatten composites img over opaque c, for formats without alpha.
func Flatten(img *image.RGBA, c color.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c.R, c.G, c.B, 255
	}
	over(out, img, img.Bounds().Min)
	return out
}

// over composites premultiplied src over dst with src's origin at at.
func over(dst, src *image.RGBA, at image.Point) {
	sb := src.Bounds()
	for y := sb.Min.Y; y < sb.Max.Y; y++ {
		for x := sb.Min.X; x < sb.Max.X; x++ {
			dx, dy := x-sb.Min.X+at.X, y-sb.Min.Y+at.Y
			if !(image.Point{dx, dy}.In(dst.Rect)) {
				continue
			}
			s := src.Pix[src.PixOffset(x, y):]
			sa := uint32(s[3])
			if sa == 0 {
				continue
			}
			d := dst.Pix[dst.PixOffset(dx, dy):]
			inv := 255 - sa
			for c := range 4 {
				d[c] = uint8(min(255, uint32(s[c])+(uint32(d[c])*inv+127)/255))
			}
		}
	}
}

func setPremul(img *image.RGBA, x, y int, r, g, b, a float64) {
	o := img.PixOffset(x, y)
	img.Pix[o+3] = u8(a * 255)
	img.Pix[o] = min(img.Pix[o+3], u8(r*a))
	img.Pix[o+1] = min(img.Pix[o+3], u8(g*a))
	img.Pix[o+2] = min(img.Pix[o+3], u8(b*a))
}

func u8(v float64) uint8 {
	v = math.Round(v)
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }
