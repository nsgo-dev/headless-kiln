package abilityart

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Frame shapes of an icon.
const (
	FrameRound  = "round"
	FrameSquare = "square"
	FrameHex    = "hex"
)

// Frames are the frame shapes -frame takes.
var Frames = []string{FrameRound, FrameSquare, FrameHex}

// Sizes are the icon sizes -size takes, in pixels.
var Sizes = []int{32, 48, 64, 128}

// achieveFrame is the kiln icon -achievement frame that draws frame: a circle, a square with rounded corners, or a hexagon.
func achieveFrame(frame string) string {
	switch frame {
	case FrameRound:
		return mediaachieve.FrameCircle
	case FrameHex:
		return mediaachieve.FrameHex
	}
	return mediaachieve.FrameRound
}

// Overlay strengths of the states.
const (
	// CooldownDarken is how much the cooldown sweep darkens the part of the icon still cooling down.
	CooldownDarken = 0.65
	// statusDim is the brightness of the part of a status's ring whose time has run out.
	statusDim = 0.3
)

// State colours.
var (
	// BuffColor and DebuffColor are a status icon's border.
	BuffColor   = rgb(84, 214, 112)
	DebuffColor = rgb(230, 62, 52)
	// noResourceTint colours the luma of an icon whose caster lacks the resource: the blue of a spell without the mana for it.
	noResourceTint = [3]float64{0.4, 0.55, 1.15}
	badgeFill      = color.RGBA{R: 14, G: 14, B: 18, A: 240}
	badgeInk       = rgb(255, 255, 255)
)

// painter draws the icons of one size and frame.
type painter struct {
	size  mediaachieve.Size
	frame string
}

func newPainter(size int, frame string) painter {
	return painter{size: mediaachieve.Size{W: size, H: size}, frame: achieveFrame(frame)}
}

func (p painter) style(el Element) mediaachieve.Style {
	return mediaachieve.Style{Frame: p.frame, BG: el.BG, HasBG: true}
}

// item is the glyph drawn at twice its size and framed by kiln icon's composer, trimmed, outlined and shadowed, at the size the frame holds.
func (p painter) item(glyph string, el Element) *image.RGBA {
	edge := mediaachieve.ItemEdge(p.size, p.frame)
	ink := drawGlyph(glyph, el, 2*edge)
	dark := color.RGBA{R: el.BG.R / 5, G: el.BG.G / 5, B: el.BG.B / 5, A: 255}
	img, _ := mediatexdelight.ComposeIcon(ink, mediatexdelight.IconOptions{
		Size: edge, Trim: true, Pad: 0.1, Outline: max(1, edge/36), OutlineColor: dark, DropShadow: true,
	})
	return img
}

// ready is the icon in full colour.
func (p painter) ready(item *image.RGBA, el Element) *image.RGBA {
	return mediaachieve.Unlocked(item, p.size, p.style(el))
}

// disabled is the icon in gray, as kiln icon -achievement draws a locked achievement.
func (p painter) disabled(item *image.RGBA, el Element) *image.RGBA {
	return mediaachieve.Locked(item, p.size, p.style(el), mediaachieve.LockedGray, false)
}

// cooldown darkens the ready icon by CooldownDarken over the fraction left of its cooldown: the sector from (1-left) of a turn clockwise from twelve o'clock back to twelve, so the bright part grows clockwise as the cooldown runs out.
func (p painter) cooldown(ready *image.RGBA, left float64) *image.RGBA {
	img := clone(ready)
	start := (1 - left) * 2 * math.Pi
	for y := range p.size.H {
		for x := range p.size.W {
			o := img.PixOffset(x, y)
			if img.Pix[o+3] == 0 {
				continue
			}
			cov := p.angleCover(x, y, func(a float64) bool { return a >= start })
			if cov == 0 {
				continue
			}
			k := 1 - CooldownDarken*cov
			for c := range 3 {
				img.Pix[o+c] = u8(float64(img.Pix[o+c]) * k)
			}
		}
	}
	return img
}

// noResource tints the ready icon blue: each pixel's Rec. 709 luma times noResourceTint.
func (p painter) noResource(ready *image.RGBA) *image.RGBA {
	img := clone(ready)
	for i := 0; i < len(img.Pix); i += 4 {
		px := img.Pix[i : i+4 : i+4]
		l := 0.2126*float64(px[0]) + 0.7152*float64(px[1]) + 0.0722*float64(px[2])
		for c := range 3 {
			px[c] = min(px[3], u8(l*noResourceTint[c]))
		}
	}
	return img
}

// status draws a status icon: the ready icon with a border in the buff or debuff colour, bright over the fraction of a turn left clockwise from twelve o'clock and dim after, and a badge with the stack count when it is more than 1.
func (p painter) status(ready *image.RGBA, kind string, left float64, stacks int) *image.RGBA {
	img := clone(ready)
	col := BuffColor
	if kind == KindDebuff {
		col = DebuffColor
	}
	bw := p.ringWidth()
	end := left * 2 * math.Pi
	for y := range p.size.H {
		for x := range p.size.W {
			d := mediaachieve.FrameDistance(p.size, p.frame, float64(x)+0.5, float64(y)+0.5)
			cov := clamp01(0.5-d) * clamp01(0.5+d+bw)
			if cov <= 0 {
				continue
			}
			lit := p.angleCover(x, y, func(a float64) bool { return a < end })
			k := statusDim + (1-statusDim)*lit
			blend(img, x, y, [3]float64{float64(col.R) * k, float64(col.G) * k, float64(col.B) * k}, cov)
		}
	}
	if stacks > 1 {
		p.badge(img, strconv.Itoa(stacks), col)
	}
	return img
}

// ringWidth is the width of a status icon's border, wider than the frame's own bevel so it covers it.
func (p painter) ringWidth() float64 {
	return math.Max(2, math.Round(float64(p.size.Edge())*0.08))
}

// badgeCenter is where a status icon's stack badge sits and its radius: the lower right corner, pulled in along the diagonal for a round or hex frame.
func (p painter) badgeCenter() (cx, cy, r float64) {
	edge := float64(p.size.Edge())
	r = edge * 0.2
	cx, cy = float64(p.size.W)-edge*0.02-r, float64(p.size.H)-edge*0.02-r
	if p.frame != mediaachieve.FrameRound {
		c := edge / 2 * 0.58
		cx, cy = float64(p.size.W)/2+c, float64(p.size.H)/2+c
	}
	return cx, cy, r
}

// badge draws text in a dark round badge rimmed in rim.
func (p painter) badge(img *image.RGBA, text string, rim color.RGBA) {
	cx, cy, r := p.badgeCenter()
	rw := math.Max(1, r*0.14)
	for y := range p.size.H {
		for x := range p.size.W {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) - r
			if cov := clamp01(0.5 - d); cov > 0 {
				blend(img, x, y, [3]float64{float64(badgeFill.R), float64(badgeFill.G), float64(badgeFill.B)}, cov*float64(badgeFill.A)/255)
			}
			if cov := clamp01(0.5-d) * clamp01(0.5+d+rw); cov > 0 {
				blend(img, x, y, [3]float64{float64(rim.R), float64(rim.G), float64(rim.B)}, cov)
			}
		}
	}
	px := r * 1.3
	if len(text) > 1 {
		px = r * 1.05
	}
	mask, ox, oy := textMask(text, px, cx, cy)
	b := mask.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if a := mask.AlphaAt(x, y).A; a > 0 {
				tx, ty := x+ox, y+oy
				if (image.Point{tx, ty}).In(img.Rect) {
					blend(img, tx, ty, [3]float64{float64(badgeInk.R), float64(badgeInk.G), float64(badgeInk.B)}, float64(a)/255)
				}
			}
		}
	}
}

// angleCover is the fraction of a 4x4 grid of samples in pixel (x, y) whose angle about the icon's centre, clockwise from twelve o'clock in 0 to 2 pi, is in.
func (p painter) angleCover(x, y int, in func(a float64) bool) float64 {
	cx, cy := float64(p.size.W)/2, float64(p.size.H)/2
	n := 0
	for sy := range 4 {
		for sx := range 4 {
			dx := float64(x) + (float64(sx)+0.5)/4 - cx
			dy := float64(y) + (float64(sy)+0.5)/4 - cy
			if in(SweepAngle(dx, dy)) {
				n++
			}
		}
	}
	return float64(n) / 16
}

// SweepAngle is the angle of the offset (dx, dy) from an icon's centre, y down, clockwise from twelve o'clock, from 0 to 2 pi.
func SweepAngle(dx, dy float64) float64 {
	a := math.Atan2(dx, -dy)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

var boldFont = sync.OnceValue(func() *opentype.Font {
	// Parsing the Go font embedded in golang.org/x/image cannot fail.
	f, _ := opentype.Parse(gobold.TTF)
	return f
})

// textMask renders text in Go Bold at px pixels and returns its coverage and the offset that centres its ink box on (cx, cy).
func textMask(text string, px, cx, cy float64) (*image.Alpha, int, int) {
	// NewFace never fails for a parsed font in golang.org/x/image v0.49.0.
	face, _ := opentype.NewFace(boldFont(), &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingNone})
	defer face.Close()
	bounds, _ := font.BoundString(face, text)
	w, h := (bounds.Max.X-bounds.Min.X).Ceil()+2, (bounds.Max.Y-bounds.Min.Y).Ceil()+2
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	dr := &font.Drawer{Dst: mask, Src: image.Opaque, Face: face, Dot: fixed.Point26_6{X: -bounds.Min.X + fixed.I(1), Y: -bounds.Min.Y + fixed.I(1)}}
	dr.DrawString(text)
	return mask, int(math.Round(cx - float64(w)/2)), int(math.Round(cy - float64(h)/2))
}

// blend composites the opaque colour c, in 0 to 255, over premultiplied pixel (x, y) with coverage a.
func blend(img *image.RGBA, x, y int, c [3]float64, a float64) {
	o := img.PixOffset(x, y)
	inv := 1 - a
	for i := range 3 {
		img.Pix[o+i] = u8(c[i]*a + float64(img.Pix[o+i])*inv)
	}
	img.Pix[o+3] = u8(255*a + float64(img.Pix[o+3])*inv)
}

func clone(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	copy(out.Pix, img.Pix)
	return out
}
