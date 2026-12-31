package draw

import (
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// pngScale is how many pixels of a PNG drawing a CSS pixel of the sheet takes, enough to read its 12 px dimensions.
const pngScale = 1.5

// The Go fonts ship inside golang.org/x/image, so parsing them cannot fail.
var sheetFonts = sync.OnceValue(func() (out [2]*opentype.Font) {
	for i, ttf := range [][]byte{goregular.TTF, gobold.TTF} {
		out[i], _ = opentype.Parse(ttf)
	}
	return out
})

// Image paints a drawing that Drawing wrote: the lines, rectangles, arrowheads and texts of its SVG, which are all it holds.
func Image(svg []byte) (*image.RGBA, error) {
	r := &raster{img: image.NewRGBA(image.Rect(0, 0, int(sheetW*pngScale), int(sheetH*pngScale)))}
	d := xml.NewDecoder(strings.NewReader(string(svg)))
	stack := []map[string]string{{"fill": "#000000", "stroke": "none", "stroke-width": "1", "font-size": "16"}}
	var label map[string]string
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return r.img, nil
		}
		if err != nil {
			return nil, err
		}
		switch e := tok.(type) {
		case xml.StartElement:
			at := make(map[string]string, len(e.Attr)+4)
			// Only the presentation attributes pass from a group to what it holds.
			for _, k := range []string{"fill", "stroke", "stroke-width", "stroke-dasharray", "font-size", "font-weight"} {
				if v, ok := stack[len(stack)-1][k]; ok {
					at[k] = v
				}
			}
			for _, a := range e.Attr {
				at[a.Name.Local] = a.Value
			}
			stack = append(stack, at)
			label = nil
			switch e.Name.Local {
			case "rect":
				r.rect(at)
			case "line":
				r.stroke(num(at["x1"]), num(at["y1"]), num(at["x2"]), num(at["y2"]), at)
			case "path":
				r.path(at)
			case "text":
				label = at
			}
		case xml.CharData:
			if label != nil {
				r.text(string(e), label)
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			label = nil
		}
	}
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// paint reads a #rrggbb colour; none is no paint.
func paint(s string) (color.Color, bool) {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	if err != nil {
		return nil, false
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
}

type raster struct{ img *image.RGBA }

// polygon fills a shape given in CSS pixels.
func (r *raster) polygon(c color.Color, pts ...[2]float64) {
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		for k := range 2 {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	box := image.Rect(int(math.Floor(lo[0]*pngScale)), int(math.Floor(lo[1]*pngScale)), int(math.Ceil(hi[0]*pngScale))+1, int(math.Ceil(hi[1]*pngScale))+1)
	z := vector.NewRasterizer(box.Dx(), box.Dy())
	for i, p := range pts {
		x, y := float32(p[0]*pngScale-float64(box.Min.X)), float32(p[1]*pngScale-float64(box.Min.Y))
		if i == 0 {
			z.MoveTo(x, y)
		} else {
			z.LineTo(x, y)
		}
	}
	z.ClosePath()
	z.Draw(r.img, box, image.NewUniform(c), image.Point{})
}

func (r *raster) stroke(x1, y1, x2, y2 float64, at map[string]string) {
	c, ok := paint(at["stroke"])
	l := math.Hypot(x2-x1, y2-y1)
	if !ok || l == 0 {
		return
	}
	ux, uy := (x2-x1)/l, (y2-y1)/l
	w := num(at["stroke-width"]) / 2
	cap := 0.0
	if at["stroke-linecap"] == "round" {
		cap = w
	}
	var dashes []float64
	for _, f := range strings.Fields(at["stroke-dasharray"]) {
		dashes = append(dashes, num(f))
	}
	for s, i := 0.0, 0; s < l; i++ {
		e, on := l, true
		if len(dashes) > 0 {
			e, on = min(l, s+max(dashes[i%len(dashes)], 0.1)), i%2 == 0
		}
		if on {
			a, b := s-cap, e+cap
			r.polygon(c, [2]float64{x1 + ux*a - uy*w, y1 + uy*a + ux*w}, [2]float64{x1 + ux*b - uy*w, y1 + uy*b + ux*w}, [2]float64{x1 + ux*b + uy*w, y1 + uy*b - ux*w}, [2]float64{x1 + ux*a + uy*w, y1 + uy*a - ux*w})
		}
		s = e
	}
}

func (r *raster) rect(at map[string]string) {
	x, y, w, h := num(at["x"]), num(at["y"]), num(at["width"]), num(at["height"])
	if c, ok := paint(at["fill"]); ok {
		draw.Draw(r.img, image.Rect(int(x*pngScale), int(y*pngScale), int(math.Ceil((x+w)*pngScale)), int(math.Ceil((y+h)*pngScale))), image.NewUniform(c), image.Point{}, draw.Src)
	}
	for _, l := range [][4]float64{{x, y, x + w, y}, {x + w, y, x + w, y + h}, {x + w, y + h, x, y + h}, {x, y + h, x, y}} {
		r.stroke(l[0], l[1], l[2], l[3], at)
	}
}

// path fills the closed polygon of an arrowhead: one M, then L's, then Z.
func (r *raster) path(at map[string]string) {
	c, ok := paint(at["fill"])
	if !ok {
		return
	}
	var pts [][2]float64
	for _, p := range strings.FieldsFunc(at["d"], func(c rune) bool { return c == 'M' || c == 'L' || c == 'Z' }) {
		if x, y, ok := strings.Cut(p, " "); ok {
			pts = append(pts, [2]float64{num(x), num(y)})
		}
	}
	if len(pts) > 2 {
		r.polygon(c, pts...)
	}
}

func (r *raster) text(s string, at map[string]string) {
	c, ok := paint(at["fill"])
	if !ok || strings.TrimSpace(s) == "" {
		return
	}
	style := 0
	if at["font-weight"] == "bold" {
		style = 1
	}
	face, err := opentype.NewFace(sheetFonts()[style], &opentype.FaceOptions{Size: num(at["font-size"]) * pngScale, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return
	}
	x, y := num(at["x"])*pngScale, num(at["y"])*pngScale
	wide := font.MeasureString(face, s).Ceil()
	shift := 0
	if at["text-anchor"] == "middle" {
		shift = wide / 2
	}
	up, down := face.Metrics().Ascent.Ceil(), face.Metrics().Descent.Ceil()
	if !strings.HasPrefix(at["transform"], "rotate(-90") {
		d := font.Drawer{Dst: r.img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(int(math.Round(x))-shift, int(math.Round(y)))}
		d.DrawString(s)
		return
	}
	// Set the line level, then turn it to read upwards about its anchor.
	mask := image.NewAlpha(image.Rect(0, 0, wide+2, up+down))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: face, Dot: fixed.P(0, up)}
	d.DrawString(s)
	turned := image.NewAlpha(image.Rect(0, 0, up+down, wide+2))
	for v := range up + down {
		for u := range wide + 2 {
			turned.SetAlpha(v, wide+1-u, mask.AlphaAt(u, v))
		}
	}
	to := image.Pt(int(math.Round(x))-up, int(math.Round(y))+shift-wide-1)
	draw.DrawMask(r.img, turned.Rect.Add(to), image.NewUniform(c), image.Point{}, turned, image.Point{}, draw.Over)
}
