package strokes

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// SVG writes the frame as an SVG document in document pixels, scale setting its displayed size. A line becomes the union of its tapered segments and joints inside a group carrying its alpha, so per-point strength is approximated by the stroke's mean; fills are nonzero paths; layers are groups with their opacity and blend as CSS mix-blend-mode.
func (f *Frame) SVG(scale float64) []byte {
	var b strings.Builder
	w, h := f.doc.Width, f.doc.Height
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %d %d">`+"\n", num(float64(w)*scale), num(float64(h)*scale), w, h)
	if f.doc.Background != "" {
		bg := mustColor(f.doc.Background, "")
		fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="%s" fill-opacity="%s"/>`+"\n", w, h, hex(bg), num(bg.A))
	}
	for _, l := range f.layers {
		fmt.Fprintf(&b, `<g data-layer="%s" opacity="%s"`, xmlEscape(l.name), num(l.opacity))
		if css := svgBlend[l.blend]; css != "" {
			fmt.Fprintf(&b, ` style="mix-blend-mode:%s"`, css)
		}
		b.WriteString(">\n")
		for i := range l.strokes {
			svgStroke(&b, &l.strokes[i])
		}
		b.WriteString("</g>\n")
	}
	b.WriteString("</svg>\n")
	return []byte(b.String())
}

var svgBlend = map[string]string{
	BlendAdd:       "plus-lighter",
	BlendSubtract:  "difference",
	BlendMultiply:  "multiply",
	BlendDivide:    "color-dodge",
	BlendHardLight: "hard-light",
}

func svgStroke(b *strings.Builder, e *estroke) {
	if len(e.pts) == 0 {
		return
	}
	if e.filled && len(e.pts) >= 3 && e.fill.A > 0 {
		b.WriteString(`<path d="`)
		for i, p := range e.pts {
			if i == 0 {
				b.WriteString("M")
			} else {
				b.WriteString(" L")
			}
			b.WriteString(num(p.x) + " " + num(p.y))
		}
		fmt.Fprintf(b, ` Z" fill="%s" fill-opacity="%s"/>`+"\n", hex(e.fill), num(e.fill.A))
	}
	if !e.line {
		return
	}
	mean := 0.0
	for _, p := range e.pts {
		mean += p.strength
	}
	mean /= float64(len(e.pts))
	fmt.Fprintf(b, `<g class="stroke" opacity="%s">`+"\n", num(mean*e.color.A))
	n := len(e.pts)
	r := func(i int) float64 { return math.Max(0, e.thickness*e.pts[i].pressure/2) }
	col := func(i int) RGBA {
		c, vc := e.color, e.pts[i].vc
		return RGBA{lerp(c.R, vc.R, vc.A), lerp(c.G, vc.G, vc.A), lerp(c.B, vc.B, vc.A), 1}
	}
	for i := range n {
		round := e.cyclic || !e.flatCap || (i > 0 && i < n-1) || n == 1
		if round && r(i) > 0 {
			fmt.Fprintf(b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`+"\n", num(e.pts[i].x), num(e.pts[i].y), num(r(i)), hex(col(i)))
		}
	}
	segs := n - 1
	if e.cyclic && n > 2 {
		segs = n
	}
	for i := range segs {
		j := (i + 1) % n
		a, c := e.pts[i], e.pts[j]
		ra, rc := r(i), r(j)
		dx, dy := c.x-a.x, c.y-a.y
		L := math.Hypot(dx, dy)
		if L <= math.Abs(ra-rc) || L == 0 {
			continue
		}
		ux, uy := dx/L, dy/L
		nx, ny := -uy, ux
		s := (ra - rc) / L
		k := math.Sqrt(1 - s*s)
		// Outer tangent directions from each centre; a flat end uses the perpendicular instead.
		p1x, p1y := s*ux+k*nx, s*uy+k*ny
		p2x, p2y := s*ux-k*nx, s*uy-k*ny
		a1x, a1y, a2x, a2y := p1x, p1y, p2x, p2y
		c1x, c1y, c2x, c2y := p1x, p1y, p2x, p2y
		if e.flatCap && !e.cyclic && i == 0 {
			a1x, a1y, a2x, a2y = nx, ny, -nx, -ny
		}
		if e.flatCap && !e.cyclic && i == segs-1 {
			c1x, c1y, c2x, c2y = nx, ny, -nx, -ny
		}
		fmt.Fprintf(b, `<path d="M%s %s L%s %s L%s %s L%s %s Z" fill="%s"/>`+"\n",
			num(a.x+ra*a1x), num(a.y+ra*a1y), num(c.x+rc*c1x), num(c.y+rc*c1y),
			num(c.x+rc*c2x), num(c.y+rc*c2y), num(a.x+ra*a2x), num(a.y+ra*a2y), hex(col(i)))
	}
	b.WriteString("</g>\n")
}

func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

func hex(c RGBA) string {
	q := func(v float64) int { return int(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", q(c.R), q(c.G), q(c.B))
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}
