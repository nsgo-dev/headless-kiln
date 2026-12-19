package draw

import (
	"bytes"
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
)

// The sheet is 1200 x 900 CSS pixels, 96 to the inch, so a printed scale holds at 100%.
const (
	sheetW, sheetH = 1200.0, 900.0
	mmPerPx        = 25.4 / 96
	border         = 20.0
	titleW, titleH = 380.0, 84.0
	dimFirst       = 26.0 // distance from a view to its first dimension line
	dimStep        = 20.0 // distance between stacked dimension lines
	viewGap        = 56.0 // gap between views besides their dimensions
	maxLocations   = 6    // most location dimensions per view side
)

// Options names the drawing and says what to draw.
type Options struct {
	Name  string
	Units string
	// Iso adds an isometric view with visible edges only.
	Iso bool
}

// View is what one view of the drawing holds.
type View struct {
	Name    string `json:"name"`
	Visible int    `json:"visibleLines"`
	Hidden  int    `json:"hiddenLines"`
}

// Result is the drawing and a summary of what it shows.
type Result struct {
	SVG        []byte   `json:"-"`
	Scale      string   `json:"scale"`
	Views      []View   `json:"views"`
	Dimensions []string `json:"dimensions"`
}

// unitMM is the length of one unit in millimetres.
func unitMM(units string) float64 {
	switch units {
	case "mm":
		return 1
	case "cm":
		return 10
	case "in":
		return 25.4
	}
	return 1000
}

// dim is one linear dimension: the span from a to b along the side's axis, with extension lines from the model points ea and eb.
type dim struct {
	a, b   float64
	ea, eb [2]float64
	text   string
}

// side indexes a view's four sides.
type side int

const (
	sideBottom side = iota
	sideLeft
	sideTop
	sideRight
)

// ortho is one orthographic view being laid out.
type ortho struct {
	name   string
	b      basis
	min    [2]float64 // projected bounds in model units
	max    [2]float64
	dims   [4][]dim
	circle []callout
	axes   []features.Cylinder // cylinders seen side-on, for centre lines
	x, y   float64             // sheet position of the view's top-left corner
}

// callout is a group of equal circles seen end-on in a view.
type callout struct {
	centers [][2]float64
	r       float64
	text    string
}

func (o *ortho) gap(s side) float64 {
	n := len(o.dims[s])
	if n == 0 {
		return 0
	}
	return dimFirst + dimStep*float64(n-1) + 14
}

func (o *ortho) size(scale float64) (w, h float64) {
	return (o.max[0] - o.min[0]) * scale, (o.max[1] - o.min[1]) * scale
}

// sheet maps a projected model point to sheet coordinates.
func (o *ortho) sheet(p [2]float64, scale float64) (float64, float64) {
	return o.x + (p[0]-o.min[0])*scale, o.y + (o.max[1]-p[1])*scale
}

// Drawing lays out the front, top and right views of m (and an isometric view when asked), dimensions the overall size and the bores and bosses in parts, and writes the SVG.
func Drawing(m *features.Mesh, parts []features.Part, opts Options) Result {
	bvh := m.BVH()
	front := newOrtho("front", frontBasis, m)
	top := newOrtho("top", topBasis, m)
	right := newOrtho("right", rightBasis, m)
	var cyls []features.Cylinder
	for _, p := range parts {
		cyls = append(cyls, p.Cylinders...)
	}
	f := numFormat(opts.Units)
	front.dims[sideBottom] = append(front.dims[sideBottom], overall(front, 0, f))
	front.dims[sideLeft] = append(front.dims[sideLeft], overall(front, 1, f))
	right.dims[sideBottom] = append(right.dims[sideBottom], overall(right, 0, f))
	front.addCylinders(cyls, f, sideBottom, sideLeft)
	top.addCylinders(cyls, f, sideTop, sideLeft)
	right.addCylinders(cyls, f, sideBottom, sideRight)
	views := []*ortho{front, top, right}
	for _, o := range views {
		for s := range o.dims {
			slices.SortStableFunc(o.dims[s], func(x, y dim) int { return cmp.Compare(math.Abs(x.b-x.a), math.Abs(y.b-y.a)) })
		}
	}

	// Lay the views out around the front view and pick the largest standard scale that fits above the title block.
	left := max(front.gap(sideLeft), top.gap(sideLeft))
	mid := viewGap + max(front.gap(sideRight), right.gap(sideLeft))
	rightEdge := right.gap(sideRight) + 10
	topEdge := top.gap(sideTop) + 10
	vmid := viewGap + max(top.gap(sideBottom), front.gap(sideTop))
	bottom := max(front.gap(sideBottom), right.gap(sideBottom))
	availW := sheetW - 2*border - 40
	availH := sheetH - 2*border - titleH - 40
	fw, fh := front.max[0]-front.min[0], front.max[1]-front.min[1]
	tz := top.max[1] - top.min[1]
	rz := right.max[0] - right.min[0]
	ratio, label := pickScale(unitMM(opts.Units), func(s float64) bool {
		return s*(fw+rz)+left+mid+rightEdge <= availW && s*(fh+tz)+topEdge+vmid+bottom <= availH
	})
	scale := ratio * unitMM(opts.Units) / mmPerPx
	blockW := scale*(fw+rz) + left + mid + rightEdge
	blockH := scale*(fh+tz) + topEdge + vmid + bottom
	// An isometric view takes the space right of the top view, up to as wide as the orthographic views; the whole composition is centred.
	isoW := 0.0
	if opts.Iso {
		isoW = math.Max(0, math.Min(availW-blockW, math.Max(blockW*0.6, 240)-scale*rz-mid))
	}
	ox := border + 20 + left + (availW-blockW-isoW)/2
	oy := border + 20 + (availH-blockH)/2 + topEdge
	top.x, top.y = ox, oy
	front.x, front.y = ox, oy+scale*tz+vmid
	right.x, right.y = ox+scale*fw+mid, front.y

	w := &svgWriter{f: f}
	w.header()
	res := Result{Scale: label}
	px := scale
	for _, o := range views {
		vis, hid := viewLines(m, bvh, o.b, px)
		w.view(o, vis, hid, scale)
		res.Views = append(res.Views, View{Name: o.name, Visible: len(vis), Hidden: len(hid)})
	}
	if opts.Iso {
		cellX0, cellY0 := right.x, border+20.0
		cellX1, cellY1 := right.x+scale*rz+rightEdge+isoW, top.y+scale*tz
		if cellX1-cellX0 > 80 && cellY1-cellY0 > 80 {
			iso := newOrtho("iso", isoBasis, m)
			iw, ih := iso.max[0]-iso.min[0], iso.max[1]-iso.min[1]
			isoScale := math.Min((cellX1-cellX0-20)/math.Max(iw, 1e-12), (cellY1-cellY0-20)/math.Max(ih, 1e-12))
			isoScale = math.Min(isoScale, scale)
			iso.x = cellX0 + (cellX1-cellX0-iw*isoScale)/2
			iso.y = cellY0 + (cellY1-cellY0-ih*isoScale)/2
			vis, _ := viewLines(m, bvh, isoBasis, isoScale)
			w.view(iso, vis, nil, isoScale)
			res.Views = append(res.Views, View{Name: "iso", Visible: len(vis)})
		}
	}
	for _, o := range views {
		w.annotations(o, scale)
	}
	w.titleBlock(opts.Name, opts.Units, label)
	w.buf.WriteString("</svg>\n")
	res.SVG = w.buf.Bytes()
	res.Dimensions = w.texts
	return res
}

func newOrtho(name string, b basis, m *features.Mesh) *ortho {
	o := &ortho{name: name, b: b, min: [2]float64{math.Inf(1), math.Inf(1)}, max: [2]float64{math.Inf(-1), math.Inf(-1)}}
	for _, p := range m.Pos {
		q := b.project(p)
		for k := range 2 {
			o.min[k], o.max[k] = math.Min(o.min[k], q[k]), math.Max(o.max[k], q[k])
		}
	}
	return o
}

// overall is the dimension of the view's full extent along axis 0 (horizontal) or 1 (vertical), from its bottom or left edge.
func overall(o *ortho, axis int, f func(float64) string) dim {
	d := dim{a: o.min[axis], b: o.max[axis], text: f(o.max[axis] - o.min[axis])}
	if axis == 0 {
		d.ea, d.eb = [2]float64{o.min[0], o.min[1]}, [2]float64{o.max[0], o.min[1]}
	} else {
		d.ea, d.eb = [2]float64{o.min[0], o.min[1]}, [2]float64{o.min[0], o.max[1]}
	}
	return d
}

// addCylinders adds diameter callouts for the cylinders seen end-on, with location dimensions from the view's bottom-left corner on sides hs and vs, and centre lines for those seen side-on.
func (o *ortho) addCylinders(cyls []features.Cylinder, f func(float64) string, hs, vs side) {
	type group struct {
		key string
		c   callout
	}
	var groups []group
	var xs, ys []float64
	for _, c := range cyls {
		a := cadcore.Vec3{X: c.Axis[0], Y: c.Axis[1], Z: c.Axis[2]}
		center := o.b.project(cadcore.Vec3{X: c.Center[0], Y: c.Center[1], Z: c.Center[2]})
		if math.Abs(a.Dot(o.b.toward)) < 0.9999 {
			if math.Abs(a.Dot(o.b.toward)) < 1e-4 {
				o.axes = append(o.axes, c)
			}
			continue
		}
		text := "Ø" + f(c.Diameter)
		if c.Through != nil {
			if *c.Through {
				text += " THRU"
			} else {
				text += " DEEP " + f(c.Depth)
			}
		}
		i := slices.IndexFunc(groups, func(g group) bool { return g.key == text })
		if i < 0 {
			groups = append(groups, group{key: text, c: callout{r: c.Radius, text: text}})
			i = len(groups) - 1
		}
		if !slices.ContainsFunc(groups[i].c.centers, func(p [2]float64) bool { return near2(p, center) }) {
			groups[i].c.centers = append(groups[i].c.centers, center)
		}
		xs = appendDistinct(xs, center[0])
		ys = appendDistinct(ys, center[1])
	}
	for _, g := range groups {
		if n := len(g.c.centers); n > 1 {
			g.c.text = fmt.Sprintf("%dX %s", n, g.c.text)
		}
		o.circle = append(o.circle, g.c)
	}
	slices.Sort(xs)
	slices.Sort(ys)
	midX, midY := (o.min[0]+o.max[0])/2, (o.min[1]+o.max[1])/2
	if !(len(xs) == 1 && math.Abs(xs[0]-midX) <= 1e-3*(o.max[0]-o.min[0])) {
		for _, x := range xs[:min(len(xs), maxLocations)] {
			if x-o.min[0] > 1e-9 {
				ref := o.min[1]
				if hs == sideTop {
					ref = o.max[1]
				}
				o.dims[hs] = append(o.dims[hs], dim{a: o.min[0], b: x, ea: [2]float64{o.min[0], ref}, eb: [2]float64{x, ref}, text: f(x - o.min[0])})
			}
		}
	}
	if !(len(ys) == 1 && math.Abs(ys[0]-midY) <= 1e-3*(o.max[1]-o.min[1])) {
		for _, y := range ys[:min(len(ys), maxLocations)] {
			if y-o.min[1] > 1e-9 {
				ref := o.min[0]
				if vs == sideRight {
					ref = o.max[0]
				}
				o.dims[vs] = append(o.dims[vs], dim{a: o.min[1], b: y, ea: [2]float64{ref, o.min[1]}, eb: [2]float64{ref, y}, text: f(y - o.min[1])})
			}
		}
	}
}

func near2(a, b [2]float64) bool {
	return math.Abs(a[0]-b[0]) < 1e-6 && math.Abs(a[1]-b[1]) < 1e-6
}

func appendDistinct(s []float64, v float64) []float64 {
	if slices.ContainsFunc(s, func(x float64) bool { return math.Abs(x-v) < 1e-6 }) {
		return s
	}
	return append(s, v)
}

// pickScale returns the largest standard drawing scale (paper length per model length) at which fits holds, and its label.
func pickScale(unitMM float64, fits func(pxPerUnit float64) bool) (float64, string) {
	for e := 3; e >= -6; e-- {
		for _, m := range []float64{5, 2, 1} {
			r := m * math.Pow(10, float64(e))
			if fits(r * unitMM / mmPerPx) {
				if r >= 1 {
					return r, strconv.FormatFloat(r, 'f', -1, 64) + ":1"
				}
				return r, "1:" + strconv.FormatFloat(math.Round(1/r), 'f', -1, 64)
			}
		}
	}
	return 1e-6, "1:1000000"
}

// numFormat formats lengths in units to the precision drawings use for them, without trailing zeros.
func numFormat(units string) func(float64) string {
	dec := 2
	switch units {
	case "in", "m":
		dec = 3
	}
	return func(v float64) string {
		s := strconv.FormatFloat(v, 'f', dec, 64)
		if strings.Contains(s, ".") {
			s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		}
		if s == "-0" {
			s = "0"
		}
		return s
	}
}

// svgWriter accumulates the SVG document and the dimension texts it wrote.
type svgWriter struct {
	buf   bytes.Buffer
	f     func(float64) string
	texts []string
}

// n formats a sheet coordinate to two decimals.
func n(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" {
		return "0"
	}
	return s
}

func (w *svgWriter) header() {
	fmt.Fprintf(&w.buf, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s" font-family="Helvetica, Arial, sans-serif">`+"\n", n(sheetW), n(sheetH), n(sheetW), n(sheetH))
	fmt.Fprintf(&w.buf, `<rect width="%s" height="%s" fill="#ffffff"/>`+"\n", n(sheetW), n(sheetH))
	fmt.Fprintf(&w.buf, `<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="#111111" stroke-width="1.6"/>`+"\n", n(border), n(border), n(sheetW-2*border), n(sheetH-2*border))
}

func (w *svgWriter) line(x1, y1, x2, y2 float64) {
	fmt.Fprintf(&w.buf, `<line x1="%s" y1="%s" x2="%s" y2="%s"/>`+"\n", n(x1), n(y1), n(x2), n(y2))
}

func (w *svgWriter) view(o *ortho, vis, hid []seg2, scale float64) {
	fmt.Fprintf(&w.buf, `<g id="view-%s">`+"\n", o.name)
	if len(hid) > 0 {
		w.buf.WriteString(`<g class="hidden" stroke="#555555" stroke-width="0.8" stroke-dasharray="5 3" fill="none">` + "\n")
		for _, s := range hid {
			x1, y1 := o.sheet(s.a, scale)
			x2, y2 := o.sheet(s.b, scale)
			w.line(x1, y1, x2, y2)
		}
		w.buf.WriteString("</g>\n")
	}
	w.buf.WriteString(`<g class="visible" stroke="#111111" stroke-width="1.4" stroke-linecap="round" fill="none">` + "\n")
	for _, s := range vis {
		x1, y1 := o.sheet(s.a, scale)
		x2, y2 := o.sheet(s.b, scale)
		w.line(x1, y1, x2, y2)
	}
	w.buf.WriteString("</g>\n</g>\n")
}

// annotations writes a view's centre marks, centre lines, callouts and dimensions.
func (w *svgWriter) annotations(o *ortho, scale float64) {
	var centers strings.Builder
	for _, c := range o.circle {
		for _, p := range c.centers {
			x, y := o.sheet(p, scale)
			e := c.r*scale + 4
			fmt.Fprintf(&centers, `<line x1="%s" y1="%s" x2="%s" y2="%s"/>`+"\n", n(x-e), n(y), n(x+e), n(y))
			fmt.Fprintf(&centers, `<line x1="%s" y1="%s" x2="%s" y2="%s"/>`+"\n", n(x), n(y-e), n(x), n(y+e))
		}
	}
	for _, c := range o.axes {
		a := cadcore.Vec3{X: c.Axis[0], Y: c.Axis[1], Z: c.Axis[2]}
		ctr := cadcore.Vec3{X: c.Center[0], Y: c.Center[1], Z: c.Center[2]}
		half := a.Scale(c.Depth / 2)
		x1, y1 := o.sheet(o.b.project(ctr.Sub(half)), scale)
		x2, y2 := o.sheet(o.b.project(ctr.Add(half)), scale)
		dx, dy := x2-x1, y2-y1
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		dx, dy = dx/l*6, dy/l*6
		fmt.Fprintf(&centers, `<line x1="%s" y1="%s" x2="%s" y2="%s"/>`+"\n", n(x1-dx), n(y1-dy), n(x2+dx), n(y2+dy))
	}
	if centers.Len() > 0 {
		fmt.Fprintf(&w.buf, `<g class="center" stroke="#777777" stroke-width="0.6" stroke-dasharray="12 3 2 3" fill="none">`+"\n%s</g>\n", centers.String())
	}
	fmt.Fprintf(&w.buf, `<g class="dimensions" stroke="#1d3f8a" fill="#1d3f8a" stroke-width="0.7" font-size="12">`+"\n")
	// Lead up and right from the top-right-most circle of each group, largest circles first and each at its own angle so concentric callouts part, with every shoulder outside the view and a line above the last.
	circles := slices.Clone(o.circle)
	slices.SortStableFunc(circles, func(a, b callout) int { return cmp.Compare(b.r, a.r) })
	angles := []float64{45, 65, 25, 80, 10}
	prevKy := math.Inf(1)
	for i, c := range circles {
		p := slices.MaxFunc(c.centers, func(a, b [2]float64) int { return cmp.Compare(a[0]+a[1], b[0]+b[1]) })
		x, y := o.sheet(p, scale)
		th := angles[i%len(angles)] * math.Pi / 180
		ux, uy := math.Cos(th), -math.Sin(th)
		sx, sy := x+c.r*scale*ux, y+c.r*scale*uy
		vw, vh := o.size(scale)
		blocked := func(d float64) bool {
			kx, ky := sx+ux*d, sy+uy*d
			inView := kx > o.x-8 && kx < o.x+vw+8 && ky > o.y-8 && ky < o.y+vh+8
			return inView || ky > prevKy-18
		}
		d := 26.0
		for d < 600 && blocked(d) {
			d += 4
		}
		kx, ky := sx+ux*d, sy+uy*d
		prevKy = ky
		w.arrow(kx, ky, sx, sy)
		w.line(kx, ky, kx+textWidth(c.text)+6, ky)
		w.text(kx+3, ky-4, "start", c.text)
	}
	for s := range o.dims {
		for k, d := range o.dims[s] {
			w.dimension(o, side(s), float64(k), d, scale)
		}
	}
	w.buf.WriteString("</g>\n")
}

// dimension writes a linear dimension on side s of o, the k-th from the view.
func (w *svgWriter) dimension(o *ortho, s side, k float64, d dim, scale float64) {
	off := dimFirst + dimStep*k
	ax, ay := o.sheet(d.ea, scale)
	bx, by := o.sheet(d.eb, scale)
	vw, vh := o.size(scale)
	switch s {
	case sideBottom, sideTop:
		ly := o.y + vh + off
		if s == sideTop {
			ly = o.y - off
		}
		w.extension(ax, ay, ax, ly)
		w.extension(bx, by, bx, ly)
		w.arrow(bx, ly, ax, ly)
		w.arrow(ax, ly, bx, ly)
		w.text((ax+bx)/2, ly-4, "middle", d.text)
	default:
		lx := o.x - off
		if s == sideRight {
			lx = o.x + vw + off
		}
		w.extension(ax, ay, lx, ay)
		w.extension(bx, by, lx, by)
		w.arrow(lx, by, lx, ay)
		w.arrow(lx, ay, lx, by)
		my := (ay + by) / 2
		fmt.Fprintf(&w.buf, `<text x="%s" y="%s" text-anchor="middle" stroke="none" transform="rotate(-90 %s %s)">%s</text>`+"\n", n(lx-4), n(my), n(lx-4), n(my), esc(d.text))
		w.texts = append(w.texts, d.text)
	}
}

// extension draws an extension line from a model point to just past the dimension line, leaving a small gap at the model.
func (w *svgWriter) extension(x1, y1, x2, y2 float64) {
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l < 4 {
		return
	}
	ux, uy := dx/l, dy/l
	w.line(x1+ux*3, y1+uy*3, x2+ux*4, y2+uy*4)
}

// arrow draws a line from (x1,y1) to (x2,y2) with a filled arrowhead at (x2,y2).
func (w *svgWriter) arrow(x1, y1, x2, y2 float64) {
	w.line(x1, y1, x2, y2)
	dx, dy := x2-x1, y2-y1
	l := math.Hypot(dx, dy)
	if l == 0 {
		return
	}
	ux, uy := dx/l, dy/l
	const al, aw = 8.0, 2.5
	bx, by := x2-ux*al, y2-uy*al
	fmt.Fprintf(&w.buf, `<path d="M%s %sL%s %sL%s %sZ" stroke="none"/>`+"\n", n(x2), n(y2), n(bx-uy*aw), n(by+ux*aw), n(bx+uy*aw), n(by-ux*aw))
}

func (w *svgWriter) text(x, y float64, anchor, s string) {
	fmt.Fprintf(&w.buf, `<text x="%s" y="%s" text-anchor="%s" stroke="none">%s</text>`+"\n", n(x), n(y), anchor, esc(s))
	w.texts = append(w.texts, s)
}

func (w *svgWriter) titleBlock(name, units, scale string) {
	x, y := sheetW-border-titleW, sheetH-border-titleH
	fmt.Fprintf(&w.buf, `<g id="title-block" stroke="#111111" stroke-width="1" fill="none">`+"\n")
	fmt.Fprintf(&w.buf, `<rect x="%s" y="%s" width="%s" height="%s"/>`+"\n", n(x), n(y), n(titleW), n(titleH))
	w.line(x, y+48, x+titleW, y+48)
	w.line(x+120, y+48, x+120, y+titleH)
	w.line(x+240, y+48, x+240, y+titleH)
	w.buf.WriteString(`<g stroke="none" fill="#111111">` + "\n")
	label := func(lx, ly float64, s string) {
		fmt.Fprintf(&w.buf, `<text x="%s" y="%s" font-size="9" fill="#666666">%s</text>`+"\n", n(lx), n(ly), s)
	}
	value := func(lx, ly, size float64, s string) {
		fmt.Fprintf(&w.buf, `<text x="%s" y="%s" font-size="%s" font-weight="bold">%s</text>`+"\n", n(lx), n(ly), n(size), esc(s))
	}
	label(x+8, y+13, "NAME")
	value(x+8, y+38, 20, name)
	label(x+8, y+61, "UNITS")
	value(x+8, y+78, 13, units)
	label(x+128, y+61, "SCALE")
	value(x+128, y+78, 13, scale)
	label(x+248, y+61, "PROJECTION")
	value(x+248, y+78, 13, "THIRD ANGLE")
	w.buf.WriteString("</g>\n</g>\n")
}

// textWidth estimates the width of s at 12 px Helvetica.
func textWidth(s string) float64 {
	return 6.7 * float64(len([]rune(s)))
}

func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
