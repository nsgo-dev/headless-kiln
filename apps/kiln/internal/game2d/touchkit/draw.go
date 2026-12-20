package touchkit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	ip "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
)

// Styles.
const (
	StyleGlass   = "glass"
	StyleSolid   = "solid"
	StyleOutline = "outline"
)

// Styles lists the styles: glass is a translucent dark body under a light rim, as most mobile games overlay their controls; solid is opaque and lit from above; outline draws only rims and glyphs.
var Styles = []string{StyleGlass, StyleSolid, StyleOutline}

// Default colours.
var (
	DefaultFG     = color.NRGBA{0xF5, 0xF6, 0xF8, 0xFF}
	DefaultBG     = color.NRGBA{0x1B, 0x1F, 0x27, 0xFF}
	DefaultAccent = color.NRGBA{0x3F, 0xA9, 0xF5, 0xFF}
)

// ParseColor reads #rrggbb or #rrggbbaa, the # optional.
func ParseColor(s string) (color.NRGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil || (len(h) != 6 && len(h) != 8) {
		return color.NRGBA{}, fmt.Errorf("want #rrggbb or #rrggbbaa, got %q", s)
	}
	if len(h) == 6 {
		v = v<<8 | 0xFF
	}
	return color.NRGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

// rgba is a straight-alpha sRGB colour, each channel from 0 to 1.
type rgba struct{ r, g, b, a float64 }

func fromNRGBA(c color.NRGBA) rgba {
	return rgba{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, float64(c.A) / 255}
}

func (c rgba) mix(o rgba, t float64) rgba {
	return rgba{c.r + (o.r-c.r)*t, c.g + (o.g-c.g)*t, c.b + (o.b-c.b)*t, c.a + (o.a-c.a)*t}
}

func (c rgba) lighten(t float64) rgba   { return c.mix(rgba{1, 1, 1, c.a}, t) }
func (c rgba) darken(t float64) rgba    { return c.mix(rgba{0, 0, 0, c.a}, t) }
func (c rgba) alpha(f float64) rgba     { c.a *= f; return c }
func (c rgba) withAlpha(a float64) rgba { c.a = a; return c }

// premul accumulates layers composited over each other, premultiplied.
type premul struct{ r, g, b, a float64 }

// over composites c with coverage cov over the accumulated layers.
func (p *premul) over(c rgba, cov float64) {
	a := c.a * clamp01(cov)
	if a <= 0 {
		return
	}
	p.r = c.r*a + p.r*(1-a)
	p.g = c.g*a + p.g*(1-a)
	p.b = c.b*a + p.b*(1-a)
	p.a = a + p.a*(1-a)
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

// cov is the coverage of a pixel px points wide whose centre is d points outside a shape (inside when negative).
func cov(d, px float64) float64 { return clamp01(0.5 - d/px) }

// band is the coverage of the region from a to b points inside a shape (a < b), d being the signed distance.
func band(d, a, b, px float64) float64 { return max(0, cov(d+a, px)-cov(d+b, px)) }

func to8(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }

// lightDir is the outward direction that faces the light, up and a little left, as kiln uikit lights its widgets.
var lightDir = [2]float64{-0.447, -0.894}

// look is a style resolved to colours.
type look struct {
	style                 string
	fg, bg, accent        rgba
	body, bodyPressed     rgba
	rim, rimPressed       rgba
	ink, inkPressed, dim  rgba
	shadow, lit, gloss    bool
	rimWidth, pressedSink float64 // fractions of a part's radius
}

func newLook(style string, fg, bg, accent color.NRGBA) look {
	l := look{style: style, fg: fromNRGBA(fg), bg: fromNRGBA(bg), accent: fromNRGBA(accent), rimWidth: 0.045, pressedSink: 0.04}
	switch style {
	case StyleSolid:
		l.body, l.bodyPressed = l.bg, l.accent.darken(0.1)
		l.rim, l.rimPressed = l.bg.darken(0.45), l.accent.darken(0.45)
		l.ink, l.inkPressed = l.fg, l.fg
		l.shadow, l.lit = true, true
	case StyleOutline:
		l.body, l.bodyPressed = l.bg.alpha(0.12), l.accent.alpha(0.45)
		l.rim, l.rimPressed = l.fg.alpha(0.85), l.fg
		l.ink, l.inkPressed = l.fg.alpha(0.9), l.fg
		l.rimWidth = 0.06
	default:
		l.body, l.bodyPressed = l.bg.alpha(0.45), l.accent.alpha(0.6)
		l.rim, l.rimPressed = l.fg.alpha(0.55), l.fg.alpha(0.9)
		l.ink, l.inkPressed = l.fg.alpha(0.92), l.fg
		l.shadow, l.gloss = true, true
	}
	l.dim = l.ink.alpha(0.45)
	return l
}

// Part shapes.
const (
	shapeDisc = iota
	shapeRect
	shapeStickBase
	shapeKnob
	shapeDPad
)

// part is one sprite's drawing: its shape, whether it is pressed, a button's glyph (icon and letters) and the d-pad directions drawn pressed (up, down, left and right).
type part struct {
	shape         int
	pressed       bool
	icon, letters string
	dirs          [4]bool
}

// paint draws p into a w x h point sprite at ppu pixels a point.
func (l look) paint(p part, w, h, ppu float64) *image.NRGBA {
	pw, ph := max(1, int(math.Ceil(w*ppu-1e-9))), max(1, int(math.Ceil(h*ppu-1e-9)))
	img := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	px := 1 / ppu
	cx, cy := w/2, h/2
	side := min(w, h)
	// margin leaves room for the shadow and the antialiased edge inside the sprite.
	margin := max(1.0, side*0.035)
	r := side/2 - margin
	sink := 0.0
	if p.pressed {
		sink = r * l.pressedSink
	}
	rr := r - sink
	cy += sink * 0.5

	var body func(x, y float64) float64
	switch p.shape {
	case shapeRect:
		hw, hh := w/2-margin-sink, h/2-margin-sink
		body = ip.Box(cx, cy, hw, hh, side*0.2)
	case shapeDPad:
		arm := side * 0.17
		reach := rr
		body = ip.Union(ip.Box(cx, cy, reach, arm, arm*0.45), ip.Box(cx, cy, arm, reach, arm*0.45))
	default:
		body = ip.Circle(cx, cy, rr)
	}

	fill, rim, ink := l.body, l.rim, l.ink
	if p.pressed {
		fill, rim, ink = l.bodyPressed, l.rimPressed, l.inkPressed
	}
	if p.shape == shapeKnob {
		fill = l.fg.alpha(0.5)
		if l.style == StyleSolid {
			fill = l.bg.lighten(0.25)
		}
		if p.pressed {
			fill = l.bodyPressed.withAlpha(max(l.bodyPressed.a, 0.8))
		}
	}
	if p.shape == shapeStickBase && l.style != StyleSolid {
		fill = fill.alpha(0.7)
	}
	rimW := max(px, rr*l.rimWidth)

	// Marks in sprite points, each with its colour.
	type mark struct {
		sd  func(x, y float64) float64
		col rgba
	}
	var marks []mark
	unit := func(f ip.SDF, x0, y0, g float64) func(x, y float64) float64 {
		return func(x, y float64) float64 { return f((x-x0)/g, (y-y0)/g) * g }
	}
	switch p.shape {
	case shapeDisc, shapeRect:
		if f := iconShape(p.icon); f != nil {
			g := side * 0.56
			marks = append(marks, mark{unit(f, cx-g/2, cy-g/2, g), ink})
		}
	case shapeStickBase:
		col := l.dim
		if p.pressed {
			col = ink
		}
		marks = append(marks, mark{ip.Ring(cx, cy, rr*0.6, max(px*0.5, rr*0.012)), l.dim.alpha(0.6)})
		dirs := [4][2]float64{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
		for _, d := range dirs {
			marks = append(marks, mark{unit(dpadArrow(0.5+d[0]*0.41, 0.5+d[1]*0.41, d[0], d[1], 0.045), cx-rr, cy-rr, 2*rr), col})
		}
	case shapeDPad:
		dirs := [4][2]float64{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
		for i, d := range dirs {
			col := l.dim
			if p.dirs[i] {
				col = l.inkPressed
				arm := side * 0.17
				// The pressed arm lights from the hub to its end.
				ax, ay := cx+d[0]*(rr+arm*0.4)/2, cy+d[1]*(rr+arm*0.4)/2
				hw, hh := arm*0.82, arm*0.82
				if d[0] != 0 {
					hw = (rr - arm*0.4) / 2
				} else {
					hh = (rr - arm*0.4) / 2
				}
				marks = append([]mark{{ip.Box(ax, ay, hw, hh, arm*0.35), l.bodyPressed.withAlpha(max(l.bodyPressed.a, 0.7))}}, marks...)
			}
			marks = append(marks, mark{unit(dpadArrow(0.5+d[0]*0.33, 0.5+d[1]*0.33, d[0], d[1], 0.075), cx-rr, cy-rr, 2*rr), col})
		}
	}

	var text *image.Alpha
	if p.letters != "" && (p.shape == shapeDisc || p.shape == shapeRect) {
		em := map[int]float64{1: 0.5, 2: 0.4, 3: 0.32}[len(p.letters)]
		if em == 0 {
			em = 0.26
		}
		emPx := em * side * ppu
		// Narrow the label until it fits in three quarters of the body.
		if wd := ip.LabelWidth(emPx, p.letters); wd > side*0.72*ppu {
			emPx *= side * 0.72 * ppu / wd
		}
		text = ip.Label(pw, ph, emPx, p.letters, cx*ppu, cy*ppu)
	}

	for j := range ph {
		for i := range pw {
			x, y := (float64(i)+0.5)*px, (float64(j)+0.5)*px
			var acc premul
			if l.shadow && !p.pressed {
				d := body(x, y-max(px, r*0.05))
				acc.over(rgba{0, 0, 0, 0.32}, 1-smoothstep(-r*0.06, r*0.06, d))
			}
			d := body(x, y)
			acc.over(fill, cov(d, px))
			if (l.lit || l.gloss) && d < 0 {
				// Light along the outline facing up and left, gone a set distance in.
				nx, ny := grad(body, x, y)
				facing := -(nx*lightDir[0] + ny*lightDir[1])
				edge := cov(d, px) * (1 - smoothstep(0, r*0.22, -d))
				if l.lit {
					if facing > 0 {
						acc.over(rgba{1, 1, 1, 1}, edge*0.3*facing)
					} else {
						acc.over(rgba{0, 0, 0, 1}, edge*0.25*-facing)
					}
				} else if !p.pressed && facing < 0 {
					acc.over(rgba{1, 1, 1, 1}, edge*0.16*-facing)
				}
			}
			acc.over(rim, band(d, 0, rimW, px))
			for _, m := range marks {
				acc.over(m.col, cov(m.sd(x, y), px))
			}
			if text != nil {
				if v := text.Pix[text.PixOffset(i, j)]; v > 0 {
					acc.over(ink, float64(v)/255)
				}
			}
			if acc.a <= 0 {
				continue
			}
			o := img.PixOffset(i, j)
			a := clamp01(acc.a)
			img.Pix[o] = to8(acc.r / a)
			img.Pix[o+1] = to8(acc.g / a)
			img.Pix[o+2] = to8(acc.b / a)
			img.Pix[o+3] = to8(a)
		}
	}
	return img
}

// grad is the outward unit normal of f at (x, y), by central differences.
func grad(f func(x, y float64) float64, x, y float64) (float64, float64) {
	const e = 1.0 / 64
	nx := f(x+e, y) - f(x-e, y)
	ny := f(x, y+e) - f(x, y-e)
	n := math.Hypot(nx, ny)
	if n == 0 {
		return 0, -1
	}
	return nx / n, ny / n
}
