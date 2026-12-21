package loottable

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
)

// ChartOptions size the simulation chart; Labels writes the title, the legend, the tier names and the bar values in basicfont's 7x13 face.
type ChartOptions struct {
	W, H   int
	Labels bool
}

// DefaultChart is the chart kiln loottable -chart draws.
var DefaultChart = ChartOptions{W: 560, H: 300, Labels: true}

// Chart colours: the background, the axis, the interval whiskers and the text.
var (
	chartBG    = color.NRGBA{0x15, 0x17, 0x1d, 0xff}
	chartAxis  = color.NRGBA{0x3a, 0x3f, 0x4b, 0xff}
	chartWhisk = color.NRGBA{0xe6, 0xe8, 0xec, 0xff}
	chartText  = color.NRGBA{0xe6, 0xe8, 0xec, 0xff}
	chartDim   = color.NRGBA{0x8e, 0x97, 0xa8, 0xff}
)

// Chart draws rep's drops per roll by rarity tier: for each tier an outlined bar of the expected rate with its 95% interval as a whisker, then a solid bar of the observed rate, each tier on its own scale so the rarest stays readable. The same report and options draw the same pixels.
func Chart(rep *Report, opts ChartOptions) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, opts.W, opts.H))
	draw.Draw(img, img.Rect, image.NewUniform(chartBG), image.Point{}, draw.Src)
	pad := max(2, opts.W/40)
	face := basicfont.Face7x13
	lineH := face.Height
	top, bottom := pad, opts.H-pad
	if opts.Labels {
		title := fmt.Sprintf("%s: drops per roll by rarity, %d rolls", rep.Table, rep.Rolls)
		text(img, title, pad, pad, chartText)
		lx := opts.W - pad - 2*(lineH+4+8*7)
		legend(img, lx, pad, lineH, false, "expected")
		legend(img, lx+lineH+4+8*7+4, pad, lineH, true, "observed")
		top += lineH + pad + lineH
		bottom -= lineH + 2
	}
	plotH := bottom - top
	n := len(rep.Rarities)
	if n == 0 || plotH < 2 {
		return img
	}
	fillRect(img, image.Rect(pad, bottom, opts.W-pad, bottom+1), chartAxis)
	gw := (opts.W - 2*pad) / n
	bw := max(1, gw*3/10)
	gap := max(1, gw/8)
	for i, r := range rep.Rarities {
		c, err := inputprompts.ParseColor(r.Color)
		if err != nil {
			c = chartDim
		}
		x0 := pad + i*gw + (gw-2*bw-gap)/2
		scale := r.Drops.Observed
		if r.Drops.Expected != nil {
			scale = max(scale, *r.Drops.Expected, *r.Drops.High)
		}
		if scale <= 0 {
			scale = 1
		}
		scale *= 1.1
		height := func(v float64) int { return int(math.Round(v / scale * float64(plotH))) }
		if e := r.Drops.Expected; e != nil {
			h := height(*e)
			fillRect(img, image.Rect(x0, bottom-h, x0+bw, bottom), mix(c, chartBG, 0.3))
			outline(img, image.Rect(x0, bottom-h, x0+bw, bottom), c)
			cx := x0 + bw/2
			lo, hi := bottom-height(*r.Drops.Low), bottom-height(*r.Drops.High)
			fillRect(img, image.Rect(cx, hi, cx+1, lo+1), chartWhisk)
			capW := max(1, bw/4)
			fillRect(img, image.Rect(cx-capW, hi, cx+capW+1, hi+1), chartWhisk)
			fillRect(img, image.Rect(cx-capW, lo, cx+capW+1, lo+1), chartWhisk)
			if opts.Labels {
				centred(img, value(*e), cx, hi-lineH-1, chartDim)
			}
		}
		ox := x0 + bw + gap
		h := height(r.Drops.Observed)
		fillRect(img, image.Rect(ox, bottom-h, ox+bw, bottom), c)
		if opts.Labels {
			centred(img, value(r.Drops.Observed), ox+bw/2, bottom-h-lineH-1, chartText)
			centred(img, r.Rarity, pad+i*gw+gw/2, bottom+2, c)
		}
	}
	return img
}

// value formats a rate in three significant digits.
func value(v float64) string { return fmt.Sprintf("%.3g", v) }

func legend(img *image.NRGBA, x, y, size int, solid bool, label string) {
	box := image.Rect(x, y+2, x+size-4, y+size-2)
	if solid {
		fillRect(img, box, chartDim)
	} else {
		outline(img, box, chartDim)
	}
	text(img, label, x+size, y, chartDim)
}

func fillRect(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	draw.Draw(img, r.Intersect(img.Rect), image.NewUniform(c), image.Point{}, draw.Src)
}

func outline(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fillRect(img, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fillRect(img, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fillRect(img, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// mix blends a over b, t being a's share.
func mix(a, b color.NRGBA, t float64) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*t + float64(y)*(1-t))) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
}

// text draws s with its top-left corner at x, y.
func text(img *image.NRGBA, s string, x, y int, c color.NRGBA) {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y+basicfont.Face7x13.Ascent)}
	d.DrawString(s)
}

// centred draws s centred on x with its top at y.
func centred(img *image.NRGBA, s string, x, y int, c color.NRGBA) {
	text(img, s, x-len(s)*basicfont.Face7x13.Advance/2, y, c)
}
