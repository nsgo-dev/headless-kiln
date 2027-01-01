package paper

import (
	"math"
	"strings"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// ShelfStyles are the styles of Bookshelf.
var ShelfStyles = []string{"study"}

// spines is how many designs of book the spine image holds, side by side in rows.
const spineCols, spineRows, spineW, spineH = 8, 4, 128, 512

// titles are printed on the spines; none is a real book's.
var titles = []string{"THE EVENING BOAT", "SALT & TIMBER", "On Quiet Rooms", "MAPS OF NOWHERE", "The Lamplighter", "FIELD NOTES", "A Year of Rain", "WINTER BEES", "The Glass Orchard", "ATLAS OF WINDS", "Small Machines", "THE NORTH ROAD", "Letters Home", "HARBOUR", "Of Stones", "THE LAST TRAM", "Bread and Clay", "NIGHT GARDENS", "The Tin Fox", "CLOUD CHARTS", "Seven Bridges", "THE OLD ORCHARD", "Low Water", "PAPER BIRDS"}

// bindings are the colours books are bound in when none are asked for.
var bindings = []string{"#7a2320", "#1f3a52", "#27452f", "#8a6a34", "#3a2a3f", "#5a3521", "#c9bda2", "#2b2b2e", "#94482c", "#44606b", "#6d6b3a", "#a88f6b", "#5e1f2f", "#d8d0bd", "#31506e", "#7c5a3c"}

// spineSheet paints the designs in the colours cloths: cloth or leather in its colour, a title along the back, bands, a label or a small mark, all worn a little at head and foot.
func spineSheet(seed int64, cloths []string) *Canvas {
	r := NewRand(seed + 5)
	c := NewCanvas(spineCols*spineW, spineRows*spineH, RGB("#777777"), 0.7)
	p := &page{Canvas: c, mm: 1, seed: uint64(seed)}
	for k := range spineCols * spineRows {
		x0, y0 := float64(k%spineCols*spineW), float64(k/spineCols*spineH)
		base := Scale(RGB(cloths[(k+k/len(cloths)*5)%len(cloths)]), r.In(0.8, 1.2))
		light := base[0]+base[1]+base[2] > 0.75
		foil := RGB([]string{"#d9b45f", "#e9dcc0", "#d9b45f", "#cfd3d6"}[r.N(4)])
		if light {
			foil = RGB([]string{"#2a2422", "#6d1f1c", "#1e3550"}[r.N(3)])
		}
		leather := !light && r.N(3) == 0
		cell := func(f func(i int, x, y float64)) {
			c.Within(x0, y0, x0+spineW-1, y0+spineH-1, func(i int, x, y float64) {
				if x-x0 < spineW && y-y0 < spineH {
					f(i, x-x0, y-y0)
				}
			})
		}
		cell(func(i int, x, y float64) {
			weave := 0.5 + 0.25*math.Sin(x*2.1) + 0.25*math.Sin(y*2.1)
			grain := Fractal(x/14, y/14, 0, 0, 3, uint64(k)+uint64(seed))
			if leather {
				weave = grain
				c.Rough[i] = 0.45 + 0.2*grain
			}
			// Light and hands take the colour from the head, the foot and the folds.
			end := math.Exp(-min(y, spineH-y)/14) + 0.4*math.Exp(-min(x, spineW-x)/6)
			c.Color[i] = Lerp(Scale(base, 0.82+0.14*weave+0.2*grain), RGB("#b5a184"), 0.35*Clamp(end, 0, 1)*Smooth(0.3, 0.7, grain))
			c.Height[i] = 0.8 * weave
		})
		// line crosses the spine but leaves its sides plain, for the boards take their colour from there.
		line := func(y, half float64, col Vec, raised bool) {
			cell(func(i int, x, yy float64) {
				a := Clamp(half-math.Abs(yy-y)+0.5, 0, 1) * Smooth(8, 11, min(x, spineW-x))
				if raised {
					c.Color[i] = Scale(c.Color[i], 1+0.35*a*(0.5-(yy-y)/half))
					c.Height[i] += 6 * a
					return
				}
				c.Over(i, col, a*(0.75+0.25*Noise(x/3, yy/3, 0, 0, uint64(k))))
				c.Rough[i] = Mix(c.Rough[i], 0.35, a)
			})
		}
		title := titles[(k*7+r.N(3))%len(titles)]
		if leather {
			for _, y := range []float64{70, 150, 350, 440} {
				line(y, 7, base, true)
				line(y-12, 1.2, foil, false)
				line(y+12, 1.2, foil, false)
			}
		} else {
			line(26, 2, foil, false)
			line(spineH-30, 2, foil, false)
			if r.N(2) == 0 {
				line(36, 0.9, foil, false)
				line(spineH-40, 0.9, foil, false)
			}
		}
		ink := foil
		if !light && r.N(3) == 0 {
			label := RGB([]string{"#1d1b1a", "#efe4c8", "#6b1d1a"}[r.N(3)])
			cell(func(i int, x, y float64) {
				if x > 12 && x < spineW-12 && y > 172 && y < 330 {
					c.Over(i, label, 0.95)
				}
			})
			if label[0] > 0.5 {
				ink = RGB("#2a2422")
			}
		}
		// The title is written level on a strip of its own and turned to run down the spine.
		f := p.face([]int{regular, italic, smallCaps}[r.N(3)], 40)
		room := 300.0
		if leather {
			room = 180
		}
		size := 40 * math.Min(1, room/width(f, title))
		if leather && strings.Count(title, " ") > 0 {
			size = math.Max(size, 22)
		}
		f = p.face(regular, size)
		w := int(math.Ceil(width(f, title))) + 6
		strip := &page{Canvas: NewCanvas(max(w, 8), 64, Vec{}, 1), mm: 1, seed: uint64(k)}
		strip.write(f, title, 3, 32+size*0.35, Vec{1, 1, 1}, 1)
		cy := spineH/2 - 4.0
		cell(func(i int, x, y float64) {
			u, v := int(y-cy+float64(strip.W)/2), int(32-(x-spineW/2))
			if u >= 0 && u < strip.W && v >= 0 && v < 64 && x > 14 && x < spineW-14 {
				c.Over(i, ink, strip.Color[v*strip.W+u][0])
			}
		})
		// The publisher's mark at the foot.
		if !leather {
			mark := x0 + spineW/2
			switch r.N(3) {
			case 0:
				c.Dot(mark, y0+spineH-66, 9, ink, 0.9)
			case 1:
				for a := range 6 {
					c.Petal(mark, y0+spineH-66, float64(a)*math.Pi/3, 13, 8, ink, 0.9)
				}
			}
		}
	}
	return c
}

// grain is a board of planed wood that repeats, its fibres running up the image; one repeat is half a metre.
func grain(tint Vec, seed uint64) *Canvas {
	c := NewCanvas(512, 512, tint, 0.5)
	c.Each(func(i int, x, y float64) {
		u, v := x/512, y/512
		bend := 0.09 * (Fractal(u*3, v*2, 3, 2, 3, seed) - 0.5)
		rings := 0.5 + 0.5*math.Sin(2*math.Pi*(9*(u+bend)+1.6*Noise(u*6, v*2, 6, 2, seed+1)))
		fibre := Fractal(u*120, v*5, 120, 5, 2, seed+2)
		pore := Smooth(0.74, 0.86, Noise(u*190, v*14, 190, 14, seed+3))
		c.Color[i] = Scale(tint, (0.72+0.3*math.Pow(rings, 1.6))*(0.82+0.34*fibre)*(1-0.35*pore))
		c.Height[i] = 0.9*fibre - 1.4*pore
		c.Rough[i] = 0.42 + 0.16*fibre + 0.15*pore
	})
	return c
}

// board lays a wood image out on a shell with its grain along an axis. The other two coordinates run on round a corner, so the grain does too.
func board(s *Shell, axis int, r *Rand) *Shell {
	du, dv := r.F(), r.F()
	for i, p := range s.P {
		s.UV[i] = [2]float64{(p[(axis+1)%3]+p[(axis+2)%3])/0.5 + du, p[axis]/0.5 + dv}
	}
	return s
}

// volume is one book's size and design.
type volume struct {
	t, h, d float64
	design  int
}

// Bookshelf builds a bookcase that stands on y = 0 with its back at -Z, filled with books and, on as many shelves as props asks for, something else that people keep among them.
func Bookshelf(o *Options) (*Model, error) {
	m := &Model{}
	r := o.Rand
	w, h, d := o.Or("width", 1.1), o.Or("height", 2.05), o.Or("depth", 0.32)
	tiers := int(math.Round(o.Or("shelves", math.Max(2, math.Min(8, math.Round((h-0.15)/0.36))))))
	fill := o.Num("fill")

	wood := m.Mat("case_wood", "#ffffff", 0.5, 0)
	g := grain(RGB(o.Color("wood-color", "#6d4326")), uint64(o.Seed))
	wood.Paint(g.Base(), g.Normal(0.5), g.ORM(0), true)
	const side, shelf, plinth, edge = 0.026, 0.024, 0.085, 0.0022
	put := func(x, y, z, sx, sy, sz float64, axis int) {
		wood.Add(board(Box(sx, sy, sz, edge, 2), axis, r).Move(x, y, z))
	}
	inner := w - 2*side
	for _, e := range []float64{-1, 1} {
		put(e*(w-side)/2, h/2-0.01, 0, side, h-0.02, d, 1)
	}
	// The back is boarded, a shadow between the boards.
	n := max(2, int(math.Round(inner/0.13)))
	for k := range n {
		bw := inner / float64(n)
		put(-inner/2+bw*(float64(k)+0.5), h/2, -d/2+0.008, bw-0.0015, h-0.06, 0.01, 1)
	}
	put(0, plinth/2, d/2-0.02, inner+0.001, plinth, 0.018, 0)
	// The cornice: a cove of three steps under the top.
	put(0, h-0.012, 0.012, w+0.06, 0.024, d+0.05, 0)
	put(0, h-0.034, 0.007, w+0.036, 0.022, d+0.03, 0)
	put(0, h-0.056, 0.003, w+0.014, 0.024, d+0.012, 0)
	top, low := h-0.068, plinth
	gap := (top - low) / float64(tiers)
	for k := range tiers {
		put(0, low+gap*float64(k)-shelf/2, 0.004, inner+0.001, shelf, d-0.03, 0)
	}

	sheet := spineSheet(o.Seed, o.Palette("book-colors", bindings...))
	cloth := m.Mat("book_cloth", "#ffffff", 0.7, 0).Paint(sheet.Base(), sheet.Normal(0.35), sheet.ORM(0), false)
	edges := NewCanvas(64, 64, RGB("#e6d9bd"), 0.95)
	edges.Each(func(i int, x, y float64) {
		edges.Color[i] = Scale(edges.Color[i], 0.62+0.42*hashLine(int(x), uint64(o.Seed)))
	})
	pages := m.Mat("book_pages_paper", "#ffffff", 0.95, 0).Paint(edges.Base(), nil, nil, true)
	pages.Roughness = 0.95

	// book stands at the origin, its spine towards +Z, its left side at x = 0.
	book := func(v volume) (cover, block *Shell) {
		const boards, over = 0.0028, 0.003
		round := math.Min(v.t*0.22, 0.007)
		back, front := -v.d, -round
		var poly [][2]float64
		arc := func(half, bulge float64, forward bool) {
			const steps = 6
			for i := range steps + 1 {
				t := float64(i)/steps*2 - 1
				if !forward {
					t = -t
				}
				poly = append(poly, [2]float64{v.t/2 + half*t, front + bulge*(1-t*t)})
			}
		}
		// Seen from above: the outside of the boards and spine one way, the inside back again.
		poly = append(poly, [2]float64{0, back})
		poly = append(poly, [2]float64{boards, back})
		arc(v.t/2-boards, round-boards*0.8, true)
		poly = append(poly, [2]float64{v.t - boards, back}, [2]float64{v.t, back})
		arc(v.t/2, round, false)
		cover = Extrude(poly, v.h, 0.0005, 1)
		cu, cv := float64(v.design%spineCols), float64(v.design/spineCols)
		for i, p := range cover.P {
			u := Clamp(p[0]/v.t, 0.03, 0.97)
			if p[1] < front-0.001 {
				// The boards have the plain colour beside the title.
				u = 0.03
				if p[0] > v.t/2 {
					u = 0.97
				}
			}
			cover.UV[i] = [2]float64{(cu + u) / spineCols, (cv + Clamp(0.5+p[2]/v.h, 0.004, 0.996)) / spineRows}
		}
		// The inside of the boards would show the title mirrored: it is plain instead.
		for i, t := range cover.T {
			a, b, c := cover.UV[t[0]], cover.UV[t[1]], cover.UV[t[2]]
			// Standing the cover up below turns no face over, so the sign holds.
			if (b[0]-a[0])*(c[1]-a[1])-(c[0]-a[0])*(b[1]-a[1]) <= 0 {
				continue
			}
			u := 0.03
			if cover.P[t[0]][0] > v.t/2 {
				u = 0.97
			}
			for k, j := range t {
				cover.T[i][k] = len(cover.P)
				cover.P = append(cover.P, cover.P[j])
				cover.UV = append(cover.UV, [2]float64{(cu + u) / spineCols, cover.UV[j][1]})
			}
		}
		// The extrusion runs along Z; stand it up with its foot at y = 0, the lower end of the image at the foot.
		cover.Map(func(p Vec) Vec { return Vec{p[0], v.h/2 - p[2], p[1]} })
		block = Box(v.t-2*boards-0.0004, v.h-2*over, v.d-over-boards, 0.0006, 1)
		for i, p := range block.P {
			block.UV[i] = [2]float64{p[0] / 0.02, p[1] / 0.02}
		}
		block.Move(v.t/2, v.h/2, -(v.d+over+boards)/2+0.001)
		return cover, block
	}
	place := func(v volume, move func(Vec) Vec) {
		c, b := book(v)
		cloth.Add(c.Map(move).Tint(Scale(Vec{1, 1, 1}, r.In(0.78, 1))))
		pages.Add(b.Map(move))
	}
	random := func(room float64) volume {
		h := math.Min(room, r.In(0.17, 0.25)*(1+0.25*math.Pow(r.F(), 4)))
		return volume{t: r.In(0.014, 0.034) + 0.022*math.Pow(r.F(), 3), h: h, d: math.Min(d-0.075, h*r.In(0.62, 0.74)), design: r.N(spineCols * spineRows)}
	}

	// stack lays n books of up to long on their side, their spines at z and their feet at x, none above top, and returns where the uppermost ends and how much of the shelf they take.
	stack := func(at Vec, n int, long, top float64) (high, wide float64) {
		high = at[1]
		for range n {
			v := random(long)
			if high+v.t > top {
				break
			}
			sin, cos := math.Sincos(r.Off(0.05))
			to := Vec{at[0] + 0.003, high, at[2] - 0.004}
			place(v, func(p Vec) Vec {
				// The left side becomes the underside, the foot points to the left.
				q := Vec{v.h - p[1], p[0], p[2]}
				cx, cz := q[0]-v.h/2, q[2]+v.d/2
				return Add(Vec{v.h/2 + cx*cos + cz*sin, q[1], -v.d/2 - cx*sin + cz*cos}, to)
			})
			wide = math.Max(wide, v.h+0.012)
			high += v.t + 0.0004
		}
		return high, wide
	}
	// row fills a shelf with books from x to end, standing on y; held says that something upright stands left of x.
	row := func(x, end, y, room, line float64, held bool) {
		for start := x; x < end-0.014 && r.F() < 1.4*fill; {
			switch c := r.F(); {
			case c < 0.24:
				// A set in one binding.
				v := random(room)
				v.t = r.In(0.02, 0.034)
				for range 3 + r.N(5) {
					if x+v.t > end {
						break
					}
					at := Vec{x, y, line - r.In(0, 0.002)}
					place(v, func(p Vec) Vec { return Add(p, at) })
					x += v.t + 0.0006
				}
			case c < 0.24+0.08+0.25*(1-fill) && end-x > 0.24:
				// A few lie on their side.
				_, wide := stack(Vec{x, y, line}, 2+r.N(3), math.Min(room, 0.24), y+room)
				x += wide
			case c > 0.9 && end-x > 0.12 && (held || x > start+0.02):
				// One leans against its neighbour across a gap.
				v := random(room * 0.95)
				lean := r.In(0.12, 0.24)
				sin, cos := math.Sincos(lean)
				if x+v.t*cos+v.h*sin > end {
					break
				}
				at := Vec{x, y, line - r.In(0, 0.01)}
				place(v, func(p Vec) Vec {
					// Its top rests on the book to the left, its foot stands out to the right.
					return Add(Vec{v.h*sin + p[0]*cos - p[1]*sin, p[0]*sin + p[1]*cos, p[2]}, at)
				})
				x += v.h*sin + v.t*cos + 0.001
			default:
				for range 2 + r.N(5) {
					v := random(room)
					if x+v.t > end {
						break
					}
					at := Vec{x, y, line - r.In(0, 0.012)}
					place(v, func(p Vec) Vec { return Add(p, at) })
					x += v.t + r.In(0.0004, 0.0012)
				}
			}
			if r.F() > fill {
				x += r.In(0.03, 0.16) * (1 - fill) * 2
			}
		}
	}

	extra := &shelfware{m: m, r: r, seed: o.Seed, mats: map[string]*Mat{}, glaze: o.Palette("prop-colors", "#e4dccb", "#2f6167", "#b2593c"), stack: func(at Vec, n int) float64 {
		high, _ := stack(Vec{at[0] - 0.105, at[1], at[2] + 0.085}, n, 0.21, math.Inf(1))
		return high
	}}
	things := deal(tiers, o.Num("props"), r)
	for k := range tiers {
		y := low + gap*float64(k) + 0.0002
		room := gap - shelf - 0.015
		x, end := -inner/2+0.002, inner/2-0.002
		// line is where the spines stand, a little in from the edge of the shelf.
		line := d/2 - 0.03
		spans := [][2]float64{{x, end}}
		if kind := things[k]; kind != nothing {
			// What is no book stands at one side of the shelf, in turn left and right, or between two rows.
			if w := wareWidth[kind]; w < (end-x)*0.7 {
				at := end - w/2 - r.In(0, 0.02)
				switch {
				case k%2 == 1:
					at = x + w/2 + r.In(0, 0.02)
				case r.N(3) == 0:
					at = Mix(x+w/2, end-w/2, r.In(0.55, 0.7))
				}
				extra.stand(kind, Vec{at, y, line - 0.1}, room)
				spans = [][2]float64{{x, at - w/2}, {at + w/2, end}}
			}
		}
		for i, span := range spans {
			row(span[0], span[1], y, room, line, i == 0)
		}
	}
	return m, nil
}
