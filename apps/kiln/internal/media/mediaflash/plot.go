package mediaflash

import (
	"image"
	"image/color"
	"math"
)

// Plot sizes.
const (
	// DefaultPlotHeight is the strip's height in pixels.
	DefaultPlotHeight = 128
	// plotTargetWidth is the width the frame columns aim for, at 1 to 24 pixels a frame.
	plotTargetWidth = 960
)

// PlotOptions size a plot; zero values pick the defaults.
type PlotOptions struct {
	// FrameWidth is each frame's column width in pixels, Height the strip's height.
	FrameWidth, Height int
}

// Plot colours.
var (
	plotBG       = color.NRGBA{0x1c, 0x1c, 0x1f, 0xff}
	plotGuide    = color.NRGBA{0x4a, 0x4a, 0x52, 0xff}
	plotLimit    = color.NRGBA{0x8a, 0x6a, 0x2a, 0xff}
	plotGeneral  = color.NRGBA{0xff, 0xa7, 0x26, 0xff}
	plotRed      = color.NRGBA{0xef, 0x3b, 0x3b, 0xff}
	plotLum      = color.NRGBA{0xf5, 0xf5, 0xf5, 0xff}
	plotPattern  = color.NRGBA{0x3b, 0x9c, 0xef, 0xff}
	plotPass     = color.NRGBA{0x2e, 0x9d, 0x4f, 0xff}
	plotFailBoth = color.NRGBA{0xc2, 0x18, 0x5b, 0xff}
)

// Plot draws res as a strip, one column per frame: on top each frame's mean colour, in the middle its mean relative luminance as a white line over the flashing area of the second starting there (general flashes orange on the left of the column, red flashes red on the right) with guides at the 0.80 darker-state limit and the area limit and a blue tick at the share of the frame inside a stripe pattern, and at the bottom a band green where the frame passes, orange, red or crimson where a failing general, red or both kinds of window covers it, and else blue where its pattern fails.
func Plot(res *Result, opt PlotOptions) *image.NRGBA {
	n := len(res.PerFrame)
	fw := opt.FrameWidth
	if fw <= 0 {
		fw = min(24, max(1, plotTargetWidth/max(n, 1)))
	}
	h := opt.Height
	if h <= 0 {
		h = DefaultPlotHeight
	}
	h = max(h, 12)
	w := max(1, n*fw)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	fill(img, img.Rect, plotBG)

	swatch := max(2, h*3/16)
	band := max(2, h/16)
	gTop, gBot := swatch+1, h-band-1 // graph rows [gTop, gBot)
	gh := gBot - gTop
	yOf := func(v float64) int { return gBot - 1 - int(math.Round(min(max(v, 0), 1)*float64(gh-1))) }

	for x := range w {
		img.SetNRGBA(x, yOf(DarkerLimit), plotGuide)
		img.SetNRGBA(x, yOf(res.AreaLimit), plotLimit)
	}
	prev := -1
	for i, st := range res.PerFrame {
		x0 := i * fw
		fill(img, image.Rect(x0, 0, x0+fw, swatch), color.NRGBA{st.Color[0], st.Color[1], st.Color[2], 0xff})
		half := x0 + max(1, fw/2)
		if fw == 1 {
			half = x0 + 1
		}
		if st.GeneralArea > 0 {
			fill(img, image.Rect(x0, yOf(st.GeneralArea), half, gBot), plotGeneral)
		}
		if st.RedArea > 0 {
			rx := half
			if fw == 1 {
				rx = x0
			}
			fill(img, image.Rect(rx, yOf(st.RedArea), x0+fw, gBot), plotRed)
		}
		if st.PatternArea > 0 {
			fill(img, image.Rect(x0, yOf(st.PatternArea), x0+fw, yOf(st.PatternArea)+1), plotPattern)
		}
		c := plotPass
		switch {
		case st.GeneralFail && st.RedFail:
			c = plotFailBoth
		case st.GeneralFail:
			c = plotGeneral
		case st.RedFail:
			c = plotRed
		case st.PatternFail:
			c = plotPattern
		}
		fill(img, image.Rect(x0, h-band, x0+fw, h), c)
	}
	// the luminance line through each column's centre
	for i, st := range res.PerFrame {
		x, y := i*fw+fw/2, yOf(st.Luminance)
		if prev < 0 {
			img.SetNRGBA(x, y, plotLum)
		} else {
			line(img, (i-1)*fw+fw/2, prev, x, y, plotLum)
		}
		prev = y
	}
	return img
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(img.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

// line draws a Bresenham line from (x0, y0) to (x1, y1).
func line(img *image.NRGBA, x0, y0, x1, y1 int, c color.NRGBA) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	e := dx + dy
	for {
		img.SetNRGBA(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * e
		if e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
