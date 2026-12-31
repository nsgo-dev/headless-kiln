// Package paper models the open books of kiln gen mesh openbook: two stacks of pages that arch away from the gutter, printed, painted or written on, a leaf or two that will not lie flat, the boards below and a ribbon.
package paper

import (
	"math"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// Styles are the styles of OpenBook.
var Styles = []string{"novel", "picture", "journal"}

type look struct {
	w, d, t             float64 // a page's width and depth and the thickness of each half, in metres
	paper, cover, cloth string
	rough               float64
	leaves              int
	print               func(left, right *page, o *Options)
}

var looks = map[string]look{
	"novel":   {0.129, 0.198, 0.012, "#eee3cc", "#243b4a", "#1b2c38", 0.8, 2, novel},
	"picture": {0.235, 0.28, 0.006, "#f4efe3", "#b5482f", "#8e3522", 0.45, 1, picture},
	"journal": {0.14, 0.2, 0.01, "#ebdfc4", "#5a3620", "#4a2b19", 0.6, 1, journal},
}

// join puts shells together as one.
func join(shells ...*Shell) *Shell {
	out := &Shell{}
	for _, s := range shells {
		n := len(out.P)
		out.P, out.UV = append(out.P, s.P...), append(out.UV, s.UV...)
		for _, t := range s.T {
			out.T = append(out.T, [3]int{t[0] + n, t[1] + n, t[2] + n})
		}
	}
	return out
}

// OpenBook builds a book lying open on y = 0, its reader on the side of +Z.
func OpenBook(o *Options) (*Model, error) {
	b := looks[o.Style]
	if d := o.Num("depth"); d != 0 {
		b.w, b.t, b.d = b.w*d/b.d, b.t*d/b.d, d
	}
	m := &Model{}
	r := o.Rand
	seed := uint64(o.Seed)
	paper := o.Color("paper-color", b.paper)
	left, right := newPage(b.w, b.d, paper, 1, seed+11), newPage(b.w, b.d, paper, -1, seed+12)
	b.print(left, right, o)

	const board, over = 0.0026, 0.004
	base := board + 0.0002
	// The book lies open nearer its front or its back.
	share := r.Off(0.35)
	stack := map[int]float64{-1: b.t * (1 + share), 1: b.t * (1 - share)}
	// top is how high the upper page of a side lies at x from the gutter.
	top := func(side int, x float64) float64 {
		x = math.Abs(x)
		return base + stack[side]*(1-math.Exp(-x/(b.t*0.9)))*(1+0.32*math.Exp(-x/(b.w*0.3)))
	}

	edges := NewCanvas(64, 128, Scale(RGB(paper), 0.93), 0.95)
	edges.Each(func(i int, x, y float64) {
		line := hashLine(int(y)/2, seed)
		edges.Color[i] = Scale(edges.Color[i], 0.6+0.4*line-0.08*Noise(x/4, y/2, 16, 64, seed+2))
	})
	block := m.Mat("page_edges_paper", "#ffffff", 0.95, 0).Paint(edges.Base(), nil, nil, true)
	block.Roughness = 0.95
	const nx, ns, nz = 40, 4, 12
	for _, side := range []int{-1, 1} {
		e := float64(side)
		// at is a point of the stack: k from the left to the right of this side, s from its lowest page to its upper one.
		at := func(k, s, z float64) Vec {
			u := k
			if side < 0 {
				u = 1 - k
			}
			u = math.Pow(u, 1.7)
			// The upper pages reach round more of the spine and end short of the lower ones.
			x := u * (b.w - 0.45*stack[side]*s)
			return Vec{e * x, Mix(base, top(side, x), s), z}
		}
		lines := stack[side] / 0.012
		// uv runs the lines of the pages' edges along an axis; fan is false for a face that shows one page.
		uv := func(s *Shell, axis int, fan bool) *Shell {
			for i, p := range s.P {
				t := 0.0
				if fan {
					t = s.UV[i][1] * lines
				}
				s.UV[i] = [2]float64{p[axis] / 0.02, t}
			}
			return s
		}
		h := b.d / 2
		out := float64(side+1) / 2
		block.Add(join(
			uv(Grid(nx, ns, func(u, v float64) Vec { return at(u, 1-v, h) }), 0, true),
			uv(Grid(nx, ns, func(u, v float64) Vec { return at(1-u, 1-v, -h) }), 0, true),
			uv(Grid(nz, ns, func(u, v float64) Vec { return at(out, 1-v, e*(h-u*b.d)) }), 2, true),
			uv(Grid(nx, nz, func(u, v float64) Vec { return at(u, 1, -h+v*b.d) }), 0, false),
			uv(Grid(nx, nz, func(u, v float64) Vec { return at(u, 0, h-v*b.d) }), 0, false),
		))
	}

	sheets := map[int]*Mat{}
	sheets[-1] = m.Mat("left_page_paper", "#ffffff", 0.9, 0).Paint(left.Base(), nil, nil, false)
	sheets[1] = m.Mat("right_page_paper", "#ffffff", 0.9, 0).Paint(right.Base(), nil, nil, false)
	// leaf lays a sheet on a side, raised by lift at its outer edge.
	leaf := func(side int, above, lift float64) *Shell {
		e := float64(side)
		w := b.w - 0.45*stack[side] - 0.6*lift*lift/b.w
		f := func(raise float64) func(u, v float64) Vec {
			return func(u, v float64) Vec {
				k := u
				if side < 0 {
					k = 1 - u
				}
				k = math.Pow(k, 1.7)
				x := k * w
				corner := 0.55 + 0.45*math.Cos((v-0.75)*2.4)
				return Vec{e * x, top(side, x) + above + raise + lift*corner*math.Pow(k, 1.35)*(1-0.3*k*k*k), (v - 0.5) * b.d}
			}
		}
		s := Slab(nx, nz, f(0.00012), f(0))
		// The columns crowd towards the gutter, the print does not.
		for i := range (nx + 1) * (nz + 1) {
			u := float64(i%(nx+1)) / nx
			if side < 0 {
				u = 1 - math.Pow(1-u, 1.7)
			} else {
				u = math.Pow(u, 1.7)
			}
			s.UV[i][0] = Mix(0.004, 0.996, u)
		}
		return s
	}
	loose := 1 - 2*r.N(2)
	for _, side := range []int{-1, 1} {
		sheets[side].Add(leaf(side, 0.0001, 0))
	}
	for k := range b.leaves {
		lift := b.w * r.In(0.07, 0.13) * float64(k+1)
		if o.On("flat") {
			break
		}
		sheets[loose].Add(leaf(loose, 0.0004*float64(k+1), lift))
	}

	cover := m.Mat("cover_cloth", o.Color("cover-color", b.cover), b.rough, 0)
	if o.Style == "journal" {
		cover.Name = "cover_leather"
	}
	hinge := b.t + 0.003
	for _, e := range []float64{-1, 1} {
		w := b.w + over - hinge
		cover.Add(Box(w, board, b.d+2*over, 0.0009, 2).Move(e*(hinge+w/2), board/2, 0))
	}
	spine := m.Mat("spine_cloth", o.Color("cover-color", b.cloth), min(b.rough+0.1, 1), 0)
	spine.Add(Box(2*hinge+0.004, 0.0014, b.d+2*over-0.001, 0.0005, 1).Move(0, 0.0011, 0))

	if o.Style != "picture" && !o.On("no-ribbon") {
		ribbon(m, o, b, top, board, over, loose)
	}
	return m, nil
}

// hashLine is the shade of one page's edge among the others.
func hashLine(k int, seed uint64) float64 { return Noise(float64(k)*3.7, 0, 0, 0, seed) }

// ribbon runs down the page without loose leaves and hangs out over the edge of the cover.
func ribbon(m *Model, o *Options, b look, top func(int, float64) float64, board, over float64, loose int) {
	r := o.Rand
	side := -loose
	e := float64(side)
	h := b.d / 2
	x0, x1 := b.w*0.12, b.w*r.In(0.2, 0.42)
	var path []Vec
	for k := range 13 {
		t := float64(k) / 12
		x := Mix(x0, x1, t*t) + 0.004*math.Sin(t*7)
		path = append(path, Vec{e * x, top(side, x) + 0.0011, Mix(-h+0.001, h-0.001, t)})
	}
	y := top(side, x1)
	sway := r.Off(0.012)
	tail := Spline([]Vec{path[len(path)-1], {e * x1, y - 0.0006, h + 0.0028}, {e * x1, Mix(y, board, 0.55), h + 0.0042}, {e*x1 + sway*0.1, board + 0.0014, h + over + 0.0012}, {e*x1 + sway*0.3, 0.0014, h + over + 0.0065}, {e*x1 + sway, 0.0012, h + 0.05}}, 30)
	for _, p := range tail[1:] {
		// The curve swings below its last points where it lands.
		p[1] = max(p[1], 0.0012)
		path = append(path, p)
	}
	m.Mat("ribbon_silk", o.Color("ribbon-color", "#8f1d2c"), 0.42, 0).Add(Tube(path, upward, 8, func(float64) (float64, float64) { return 0.003, 0.0003 }).Map(func(p Vec) Vec {
		// Where the ribbon turns on its side it lies down on the table.
		p[1] = max(p[1], 0.0002)
		return p
	}))
}

var upward = Vec{0, 1, 0}
