package palettecheck

import (
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

// SwatchOptions size a swatch sheet.
type SwatchOptions struct {
	// W and H are a swatch's size in pixels, Gap the space between swatches and Pad the sheet's margin.
	W, H, Gap, Pad int
	// Labels writes set, vision and colour names, in basicfont's 7x13 face.
	Labels bool
}

// DefaultSwatch is the sheet kiln palettecheck -swatch draws.
var DefaultSwatch = SwatchOptions{W: 48, H: 26, Gap: 4, Pad: 10, Labels: true}

// Sheet colours: the background, the label text, a too-close or too-low swatch's outline and a suggested colour's.
var (
	sheetBG    = color.NRGBA{0x1b, 0x1d, 0x22, 0xff}
	sheetText  = color.NRGBA{0xd8, 0xdc, 0xe3, 0xff}
	sheetDim   = color.NRGBA{0x8a, 0x91, 0x9c, 0xff}
	markFail   = color.NRGBA{0xff, 0x2d, 0x55, 0xff}
	markChange = color.NRGBA{0x3d, 0xdc, 0x84, 0xff}
)

const (
	glyphW     = 7
	lineH      = 15
	labelChars = 13
)

// Swatch draws each set of r as a row of swatches per vision, each colour (or each pair's foreground on its background) as that vision sees it at r's severity. A swatch in a too-close pair or a pair below its ratio under that vision is outlined in red; when the set has fixes, the set as fixed follows an arrow, its changed swatches outlined in green.
func Swatch(r *Report, o SwatchOptions) *image.NRGBA {
	vs := make([]colora11y.Vision, len(r.Visions))
	for i, v := range r.Visions {
		vs[i], _ = colora11y.ParseVision(v)
	}
	cols, fixCols := 0, false
	for _, s := range r.Sets {
		cols = max(cols, swatches(&s))
		fixCols = fixCols || len(s.Fixes) > 0
	}
	labelW, titleH, headH, arrowW := 0, 0, 0, 3*o.Gap
	if o.Labels {
		labelW, titleH, headH, arrowW = labelChars*glyphW+o.Gap, lineH+2, lineH, 4*glyphW
	}
	block := cols*(o.W+o.Gap) - o.Gap
	w := 2*o.Pad + labelW + block
	if fixCols {
		w += arrowW + block
	}
	h := 2 * o.Pad
	for i := range r.Sets {
		if i > 0 {
			h += 2 * o.Gap
		}
		h += titleH + headH + len(vs)*(o.H+o.Gap) - o.Gap
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(sheetBG), image.Point{}, draw.Src)

	y := o.Pad
	for si := range r.Sets {
		s := &r.Sets[si]
		if si > 0 {
			y += 2 * o.Gap
		}
		if o.Labels {
			title := s.Name + " (" + s.Kind + ")"
			if !s.Failed() {
				title += " passes"
			} else if len(s.Fixes) > 0 && !s.Fixed {
				title += " no full fix"
			}
			text(img, o.Pad, y, title, sheetText)
			y += titleH
			x := o.Pad + labelW
			for i := range swatches(s) {
				text(img, x, y, clip(swatchName(s, i), o.W/glyphW), sheetDim)
				if len(s.Fixes) > 0 {
					text(img, x+block+arrowW, y, clip(swatchName(s, i), o.W/glyphW), sheetDim)
				}
				x += o.W + o.Gap
			}
			y += headH
		}
		for vi, v := range vs {
			if o.Labels {
				text(img, o.Pad, y+(o.H-13)/2, string(v), sheetText)
			}
			x := o.Pad + labelW
			drawRow(img, s, v, r.Severity, x, y, o, false)
			if len(s.Fixes) > 0 {
				if o.Labels && vi == 0 {
					text(img, x+block+glyphW, y+(o.H-13)/2, "->", sheetText)
				}
				drawRow(img, s, v, r.Severity, x+block+arrowW, y, o, true)
			}
			y += o.H + o.Gap
		}
		y -= o.Gap
	}
	return img
}

// swatches is how many swatches a set draws: a colour each, or a pair each.
func swatches(s *SetReport) int {
	if s.Kind == KindContrast {
		return len(s.Pairs)
	}
	return len(s.Colors)
}

func swatchName(s *SetReport, i int) string {
	if s.Kind == KindContrast {
		return s.Pairs[i].Name
	}
	return s.Colors[i].Name
}

// drawRow draws the set's swatches under v at x, y: the set as given, or as fixed.
func drawRow(img *image.NRGBA, s *SetReport, v colora11y.Vision, severity float64, x, y int, o SwatchOptions, fixed bool) {
	cs := s.colors
	if fixed {
		cs = s.fixed
	}
	line := 1
	if o.Labels {
		line = 2
	}
	changed := func(i int) bool {
		return fixed && slices.ContainsFunc(s.Fixes, func(f Fix) bool { return f.Index == i })
	}
	if s.Kind == KindContrast {
		for i, p := range s.Pairs {
			fg, bg := cs[2*i], cs[2*i+1]
			rect := image.Rect(x, y, x+o.W, y+o.H)
			fill(img, rect, colora11y.Simulate(bg, v, severity))
			f := colora11y.Simulate(fg.Over(bg), v, severity)
			if o.Labels {
				textCore(img, x+(o.W-2*glyphW)/2, y+(o.H-13)/2, "Aa", f)
			} else {
				fill(img, image.Rect(x+o.W/4, y+o.H/3, x+o.W-o.W/4, y+o.H-o.H/3), f)
			}
			low := slices.Contains(p.Low, string(v))
			if fixed {
				low = colora11y.Contrast(fg, bg, v, severity) < p.Target
			}
			switch {
			case low:
				outline(img, rect, line, markFail)
			case changed(i):
				outline(img, rect, line, markChange)
			}
			x += o.W + o.Gap
		}
		return
	}
	bad := map[int]bool{}
	if fixed {
		names := make([]string, len(cs))
		for _, c := range confusions(cs, names, s.MinDeltaE, Options{Visions: []colora11y.Vision{v}, Severity: severity}) {
			bad[c.AIndex], bad[c.BIndex] = true, true
		}
	} else {
		for _, c := range s.Confusable {
			if slices.ContainsFunc(c.Visions, func(d Delta) bool { return d.Vision == string(v) }) {
				bad[c.AIndex], bad[c.BIndex] = true, true
			}
		}
	}
	for i, c := range cs {
		rect := image.Rect(x, y, x+o.W, y+o.H)
		fill(img, rect, colora11y.Simulate(c, v, severity))
		switch {
		case bad[i]:
			outline(img, rect, line, markFail)
		case changed(i):
			outline(img, rect, line, markChange)
		}
		x += o.W + o.Gap
	}
}

func fill(img *image.NRGBA, r image.Rectangle, c core.Color) {
	draw.Draw(img, r, image.NewUniform(colora11y.ToNRGBA(c|0xff)), image.Point{}, draw.Src)
}

func outline(img *image.NRGBA, r image.Rectangle, w int, c color.NRGBA) {
	u := image.NewUniform(c)
	for _, e := range []image.Rectangle{
		{r.Min, image.Pt(r.Max.X, r.Min.Y+w)}, {image.Pt(r.Min.X, r.Max.Y-w), r.Max},
		{r.Min, image.Pt(r.Min.X+w, r.Max.Y)}, {image.Pt(r.Max.X-w, r.Min.Y), r.Max},
	} {
		draw.Draw(img, e, u, image.Point{}, draw.Src)
	}
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:max(n, 0)]
}

// text draws s with its top at y.
func text(img *image.NRGBA, x, y int, s string, c color.NRGBA) {
	d := &font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y+basicfont.Face7x13.Ascent)}
	d.DrawString(s)
}

func textCore(img *image.NRGBA, x, y int, s string, c core.Color) {
	text(img, x, y, s, colora11y.ToNRGBA(c|0xff))
}
