package fontatlas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"strings"
)

// BMFont writes the AngelCode BMFont text format (.fnt) in whole pixels at the em size. Distance field atlases add msdf-bmfont-xml's distanceField line after the page, which BMFont readers that do not know it skip; an image font's channels all hold its pixels, unsmoothed for the pixel type.
func (a *Atlas) BMFont(imageFile string) []byte {
	var w bytes.Buffer
	px := func(em float64) int { return int(math.Round(em * a.EmSize)) }
	base := px(a.Metrics.Ascender)
	smooth := 1
	if a.Mode == ModePixel {
		smooth = 0
	}
	fmt.Fprintf(&w, "info face=%q size=%d bold=0 italic=0 charset=\"\" unicode=1 stretchH=100 smooth=%d aa=%d padding=0,0,0,0 spacing=%d,%d outline=0\n",
		bmString(a.Family), int(math.Round(a.EmSize)), smooth, smooth, a.Padding, a.Padding)
	// Channel contents: 0 holds the glyph, 4 is all ones.
	chnl := [4]int{0, 0, 0, 0} // alpha, red, green, blue
	switch a.Mode {
	case ModeAlpha:
		if !a.Sheet {
			chnl = [4]int{0, 4, 4, 4}
		}
	case ModeMSDF:
		chnl = [4]int{4, 0, 0, 0}
	}
	fmt.Fprintf(&w, "common lineHeight=%d base=%d scaleW=%d scaleH=%d pages=1 packed=0 alphaChnl=%d redChnl=%d greenChnl=%d blueChnl=%d\n",
		px(a.Metrics.LineHeight), base, a.Width(), a.Height(), chnl[0], chnl[1], chnl[2], chnl[3])
	fmt.Fprintf(&w, "page id=0 file=%q\n", bmString(imageFile))
	if a.distanceField() {
		fmt.Fprintf(&w, "distanceField fieldType=%s distanceRange=%s\n", a.Mode, trimFloat(a.PxRange))
	}
	fmt.Fprintf(&w, "chars count=%d\n", len(a.Glyphs))
	for _, g := range a.Glyphs {
		x, y, cw, ch, xo, yo := 0, 0, 0, 0, 0, 0
		if g.Plane != nil {
			x, y, cw, ch = g.Rect.X, g.Rect.Y, g.Rect.W, g.Rect.H
			xo, yo = g.cell.left, base-(g.cell.bottom+g.cell.h)
		}
		fmt.Fprintf(&w, "char id=%d x=%d y=%d width=%d height=%d xoffset=%d yoffset=%d xadvance=%d page=0 chnl=15\n",
			g.Unicode, x, y, cw, ch, xo, yo, px(g.Advance))
	}
	var kerns []Kerning
	for _, k := range a.Kerning {
		if px(k.Advance) != 0 {
			kerns = append(kerns, k)
		}
	}
	fmt.Fprintf(&w, "kernings count=%d\n", len(kerns))
	for _, k := range kerns {
		fmt.Fprintf(&w, "kerning first=%d second=%d amount=%d\n", k.First, k.Second, px(k.Advance))
	}
	return w.Bytes()
}

// bmString keeps a value inside BMFont's double quotes, which have no escapes.
func bmString(s string) string { return strings.ReplaceAll(s, `"`, "'") }

func trimFloat(v float64) string { return fmt.Sprintf("%g", v) }

// JSONLayout is msdf-atlas-gen's JSON layout.
type JSONLayout struct {
	Atlas   JSONAtlas     `json:"atlas"`
	Metrics JSONMetrics   `json:"metrics"`
	Glyphs  []JSONGlyph   `json:"glyphs"`
	Kerning []JSONKerning `json:"kerning"`
}

// JSONAtlas describes the atlas image.
type JSONAtlas struct {
	Type          string   `json:"type"`
	DistanceRange *float64 `json:"distanceRange,omitempty"`
	// DistanceRangeMiddle is zero: the outline is at 0.5.
	DistanceRangeMiddle *float64 `json:"distanceRangeMiddle,omitempty"`
	Size                float64  `json:"size"`
	Width               int      `json:"width"`
	Height              int      `json:"height"`
	YOrigin             string   `json:"yOrigin"`
}

// JSONMetrics are in ems.
type JSONMetrics struct {
	EmSize             float64 `json:"emSize"`
	LineHeight         float64 `json:"lineHeight"`
	Ascender           float64 `json:"ascender"`
	Descender          float64 `json:"descender"`
	UnderlineY         float64 `json:"underlineY"`
	UnderlineThickness float64 `json:"underlineThickness"`
}

// JSONGlyph is one glyph; the bounds are absent for glyphs without an outline.
type JSONGlyph struct {
	Unicode     rune    `json:"unicode"`
	Advance     float64 `json:"advance"`
	PlaneBounds *Bounds `json:"planeBounds,omitempty"`
	AtlasBounds *Bounds `json:"atlasBounds,omitempty"`
}

// JSONKerning is a pair adjustment in ems.
type JSONKerning struct {
	Unicode1 rune    `json:"unicode1"`
	Unicode2 rune    `json:"unicode2"`
	Advance  float64 `json:"advance"`
}

// Layout returns the msdf-atlas-gen layout of the atlas.
func (a *Atlas) Layout() JSONLayout {
	typ := a.Mode
	at := JSONAtlas{Type: typ, Size: a.EmSize, Width: a.Width(), Height: a.Height(), YOrigin: "bottom"}
	switch a.Mode {
	case ModeAlpha:
		at.Type = "softmask"
	case ModePixel:
		at.Type = "hardmask"
	default:
		r, mid := a.PxRange, 0.0
		at.DistanceRange, at.DistanceRangeMiddle = &r, &mid
	}
	l := JSONLayout{
		Atlas: at,
		Metrics: JSONMetrics{
			EmSize:             1,
			LineHeight:         a.Metrics.LineHeight,
			Ascender:           a.Metrics.Ascender,
			Descender:          a.Metrics.Descender,
			UnderlineY:         a.Metrics.UnderlineY,
			UnderlineThickness: a.Metrics.UnderlineThickness,
		},
		Glyphs:  make([]JSONGlyph, 0, len(a.Glyphs)),
		Kerning: make([]JSONKerning, 0, len(a.Kerning)),
	}
	for _, g := range a.Glyphs {
		l.Glyphs = append(l.Glyphs, JSONGlyph{Unicode: g.Unicode, Advance: g.Advance, PlaneBounds: g.Plane, AtlasBounds: g.Atlas})
	}
	for _, k := range a.Kerning {
		l.Kerning = append(l.Kerning, JSONKerning{Unicode1: k.First, Unicode2: k.Second, Advance: k.Advance})
	}
	return l
}

// JSON writes the msdf-atlas-gen layout, indented.
func (a *Atlas) JSON() ([]byte, error) {
	b, err := json.MarshalIndent(a.Layout(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// RenderText lays out one line of text with the atlas's advances and kerning and draws it at pxPerEm pixels per em, dark on light, reconstructing each texel the way an engine's shader would: the median of the three channels for MSDF and MTSDF, the single channel for SDF, smoothed over the screen-space pixel range, and the plain alpha for alpha atlases.
func (a *Atlas) RenderText(text string, pxPerEm float64) *image.NRGBA {
	cover, w, h := a.TextCoverage(text, pxPerEm, 8)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, c := range cover {
		bg, fg := 246.0, 24.0
		v := uint8(math.Round(bg + (fg-bg)*c))
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = v, v, v, 255
	}
	return img
}

// TextCoverage lays out one line of text as RenderText does, with margin empty pixels on every side, and returns each pixel's ink coverage in [0, 1], row by row, with the canvas's width and height.
func (a *Atlas) TextCoverage(text string, pxPerEm float64, margin int) (cover []float64, w, h int) {
	type placed struct {
		g   *Glyph
		pen float64
	}
	var glyphs []placed
	pen := 0.0
	prev := rune(-1)
	for _, r := range text {
		g := a.glyph(r)
		if g == nil {
			continue
		}
		if prev >= 0 {
			pen += a.kerning(prev, r)
		}
		glyphs = append(glyphs, placed{g, pen})
		pen += g.Advance
		prev = r
	}
	w = int(math.Ceil(pen*pxPerEm)) + 2*margin
	h = int(math.Ceil((a.Metrics.Ascender-a.Metrics.Descender)*pxPerEm)) + 2*margin
	cover = make([]float64, w*h)
	baseline := float64(margin) + a.Metrics.Ascender*pxPerEm
	screenRange := a.PxRange * pxPerEm / a.EmSize
	for _, p := range glyphs {
		pb, ab := p.g.Plane, p.g.Atlas
		if pb == nil {
			continue
		}
		x0 := int(math.Floor(float64(margin) + (p.pen+pb.Left)*pxPerEm))
		x1 := int(math.Ceil(float64(margin) + (p.pen+pb.Right)*pxPerEm))
		y0 := int(math.Floor(baseline - pb.Top*pxPerEm))
		y1 := int(math.Ceil(baseline - pb.Bottom*pxPerEm))
		for oy := max(y0, 0); oy < min(y1, h); oy++ {
			for ox := max(x0, 0); ox < min(x1, w); ox++ {
				ex := (float64(ox)+0.5-float64(margin))/pxPerEm - p.pen
				ey := (baseline - float64(oy) - 0.5) / pxPerEm
				if ex < pb.Left || ex > pb.Right || ey < pb.Bottom || ey > pb.Top {
					continue
				}
				u := ab.Left + (ex-pb.Left)/(pb.Right-pb.Left)*(ab.Right-ab.Left)
				v := ab.Bottom + (ey-pb.Bottom)/(pb.Top-pb.Bottom)*(ab.Top-ab.Bottom)
				op := a.opacityAt(u, float64(a.Height())-v, screenRange)
				cover[oy*w+ox] = max(cover[oy*w+ox], op)
			}
		}
	}
	return cover, w, h
}

// opacityAt reconstructs coverage at texel coordinates (x, y), measured from the top-left corner, with bilinear filtering.
func (a *Atlas) opacityAt(x, y, screenRange float64) float64 {
	s := a.Sample(x, y)
	switch a.Mode {
	case ModeAlpha, ModePixel:
		return s[3]
	case ModeSDF:
		return clamp01(screenRange*(s[0]-0.5) + 0.5)
	}
	return clamp01(screenRange*(median(s[0], s[1], s[2])-0.5) + 0.5)
}

// Sample filters the atlas bilinearly at texel coordinates (x, y) from the top-left corner, clamping at its edges, and returns the channels in [0, 1].
func (a *Atlas) Sample(x, y float64) [4]float64 {
	img := a.Image
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	fx, fy := x-0.5, y-0.5
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(ix), fy-float64(iy)
	var out [4]float64
	for _, n := range [4]struct {
		dx, dy int
		wt     float64
	}{{0, 0, (1 - tx) * (1 - ty)}, {1, 0, tx * (1 - ty)}, {0, 1, (1 - tx) * ty}, {1, 1, tx * ty}} {
		px := min(max(ix+n.dx, 0), w-1)
		py := min(max(iy+n.dy, 0), h-1)
		o := img.PixOffset(px, py)
		for k := range 4 {
			out[k] += n.wt * float64(img.Pix[o+k]) / 255
		}
	}
	return out
}

// distanceField reports whether the atlas holds distances rather than coverage.
func (a *Atlas) distanceField() bool { return a.Mode != ModeAlpha && a.Mode != ModePixel }

func clamp01(v float64) float64 { return max(0, min(1, v)) }
