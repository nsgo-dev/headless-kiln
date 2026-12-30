// Package groundpatch makes a piece of ground to stand a small scene on: an uneven sheet with worn paths and clearings, one painted texture that never repeats, level pads under the props and tufts, stones, flowers and leaves strewn around them. It imports only the standard library, so the caller turns its meshes and pictures into a model.
package groundpatch

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
)

// Edges are the ways the ground can end: cut is a block with its soil showing, soft a low mound that runs out into the surroundings.
var Edges = []string{"cut", "soft"}

// Circle is a clearing.
type Circle struct{ X, Z, R float64 }

// Options says what ground to make. A nil Clearings or Paths places one clearing, and one path from it to the edge; an empty one makes none.
type Options struct {
	Width, Depth float64
	Biome        string
	// Relief is the height in metres between the ground's hollows and rises, and below 0 one that suits its size.
	Relief    float64
	Clearings []Circle
	Paths     [][][2]float64
	PathWidth float64
	Edge      string
	// Tufts, Stones and Flowers multiply how many of them the biome has.
	Tufts, Stones, Flowers float64
	// Texture is the side of the colour texture in texels.
	Texture int
	Seed    int64
	// Props are the footprints of what stands on the ground, each the triangles of a prop near its base, seen from above.
	Props [][][3][2]float64
	// Stone returns a stone about one metre in radius standing on y = 0.
	Stone func(seed int64, detail int) (Mesh, error)
}

// Mesh is indexed triangles; UVs and Colors, linear and multiplied into the material's colour, may be empty.
type Mesh struct {
	Positions, Normals []vec3
	UVs                []vec2
	Colors             []vec3
	Indices            []uint32
}

// Ground is a finished piece of ground.
type Ground struct {
	// Surface is the walkable sheet, Sides the cut soil around it, and the rest what is strewn on it, each empty when there is none. Grass, Flowers and Leaves have faces for both their sides.
	Surface, Sides, Grass, Stones, Flowers, Leaves Mesh
	// Color, Normal and ORM are Surface's maps, and SideColor and SideNormal those of Sides.
	Color, Normal, ORM, SideColor, SideNormal *image.RGBA
	// Placed counts the tufts, stones, flowers, leaves, ferns and twigs.
	Placed map[string]int
	// Rest is the height at which each of Options.Props stands on the ground.
	Rest []float64

	o    Options
	b    biome
	seed uint64
	nx   int
	nz   int
	base float64
	// flat is how far around a prop's outline the ground is as level as in it: past every triangle that reaches under the prop.
	flat  float64
	paths [][]vec2
	props []pad
	hulls []pad
	spots []spot
}

// sunk is how deep in metres feet have worn a path into the ground.
const sunk = 0.03

// pad is level ground: a convex outline, the height of the ground in it and how far around it the ground runs back to its own shape.
type pad struct {
	hull   []vec2
	lo, hi vec2
	level  float64
	margin float64
}

// Build makes the ground o describes.
func Build(o Options) (*Ground, error) {
	b, ok := biomes[o.Biome]
	if !ok {
		return nil, fmt.Errorf("the biome must be one of %s, got %q", strings.Join(Biomes(), ", "), o.Biome)
	}
	if !slices.Contains(Edges, o.Edge) {
		return nil, fmt.Errorf("the edge must be one of %s, got %q", strings.Join(Edges, ", "), o.Edge)
	}
	if !(o.Width > 0 && o.Depth > 0) {
		return nil, fmt.Errorf("the ground must be larger than 0, got %gx%g m", o.Width, o.Depth)
	}
	side := min(o.Width, o.Depth)
	if o.Relief < 0 {
		o.Relief = min(0.032*side, 0.6+0.004*side)
	}
	if o.PathWidth <= 0 {
		o.PathWidth = min(0.09*side, 1.4)
	}
	if o.Clearings == nil {
		o.Clearings = []Circle{{X: 0, Z: 0.08 * o.Depth, R: 0.19 * side}}
	}
	g := &Ground{o: o, b: b, seed: uint64(o.Seed)*0x9e3779b97f4a7c15 + 0x51ed27, Placed: map[string]int{}}
	cell := max(0.12, side/110)
	g.nx, g.nz = min(max(int(math.Ceil(o.Width/cell)), 24), 200), min(max(int(math.Ceil(o.Depth/cell)), 24), 200)
	g.flat = max(0.012*side, 1.5*max(o.Width/float64(g.nx), o.Depth/float64(g.nz)))
	g.layPaths()
	for _, tris := range o.Props {
		var pts []vec2
		for _, t := range tris {
			pts = append(pts, t[0], t[1], t[2])
		}
		p := pad{hull: hull(pts), margin: max(0.05*side, 2*g.flat)}
		p.lo, p.hi = bounds(p.hull)
		g.hulls = append(g.hulls, p)
	}
	// A prop stands at the height the ground has around its middle, and later props on ground the earlier ones left alone.
	for _, p := range g.hulls {
		if len(p.hull) > 0 {
			x, z := (p.lo[0]+p.hi[0])/2, (p.lo[1]+p.hi[1])/2
			p.level = g.shape(x, z) - sunk*g.worn(x, z)
			// Where two props stand so close that their ground runs together, it has one level for both, or one would sink or float.
			for i := range g.props {
				if q := &g.props[i]; p.from(q) < max(p.margin, q.margin) {
					p.level = q.level
					break
				}
			}
		}
		g.props = append(g.props, p)
	}
	if c := o.Clearings; len(c) > 0 {
		g.base = g.shape(c[0].X, c[0].Z) - sunk
	} else {
		g.base = g.shape(0, 0)
	}
	g.sheet()
	for _, p := range g.props {
		g.Rest = append(g.Rest, g.rest(p))
	}
	if err := g.scatter(); err != nil {
		return nil, err
	}
	g.paint()
	if o.Edge == "cut" {
		g.sides()
	}
	return g, nil
}

// layPaths rounds the corners of the paths, or leads one from the first clearing to the front edge.
func (g *Ground) layPaths() {
	o := &g.o
	if o.Paths == nil && len(o.Clearings) > 0 {
		c := o.Clearings[0]
		turn := 1.0
		if hash(1, 2, g.seed)&1 == 0 {
			turn = -1
		}
		if math.Abs(c.X) > 0.1*o.Width {
			turn = -math.Copysign(1, c.X)
		}
		end := o.Depth/2 + 0.02*o.Depth
		o.Paths = [][][2]float64{{{c.X, c.Z}, {c.X + turn*0.1*o.Width, mix(c.Z, end, 0.5)}, {c.X + turn*0.24*o.Width, mix(c.Z, end, 0.78)}, {c.X + turn*0.3*o.Width, end}}}
	}
	for _, p := range o.Paths {
		at := func(i int) vec2 { return p[min(max(i, 0), len(p)-1)] }
		var line []vec2
		for i := 0; i+1 < len(p); i++ {
			a, b, c, d := at(i-1), at(i), at(i+1), at(i+2)
			for k := range 8 {
				t := float64(k) / 8
				var q vec2
				for n := range q {
					q[n] = 0.5 * (2*b[n] + (c[n]-a[n])*t + (2*a[n]-5*b[n]+4*c[n]-d[n])*t*t + (3*b[n]-a[n]-3*c[n]+d[n])*t*t*t)
				}
				line = append(line, q)
			}
		}
		g.paths = append(g.paths, append(line, p[len(p)-1]))
	}
}

// relief is the ground's own height at x, z without anything made on it.
func (g *Ground) relief(x, z float64, octaves int) float64 {
	f := 2.6 / max(4, min(g.o.Width, g.o.Depth))
	return g.o.Relief * 0.95 * fbm(x*f+11.3, z*f-4.1, octaves, g.seed)
}

// nearest is how far x, z lies from the paths, and the point of them it is nearest to.
func (g *Ground) nearest(x, z float64) (float64, vec2) {
	best, at := math.Inf(1), vec2{}
	for _, p := range g.paths {
		for i := 0; i+1 < len(p) || i == 0; i++ {
			a, b := p[i], p[min(i+1, len(p)-1)]
			d := vec2{b[0] - a[0], b[1] - a[1]}
			t := 0.0
			if l := d[0]*d[0] + d[1]*d[1]; l > 0 {
				t = clamp01(((x-a[0])*d[0] + (z-a[1])*d[1]) / l)
			}
			q := vec2{a[0] + d[0]*t, a[1] + d[1]*t}
			if e := math.Hypot(x-q[0], z-q[1]); e < best {
				best, at = e, q
			}
		}
	}
	return best, at
}

// shape is the height at x, z with the paths, the clearings and the pads of the props placed so far levelled into it.
func (g *Ground) shape(x, z float64) float64 {
	h := g.relief(x, z, 4)
	if d, q := g.nearest(x, z); !math.IsInf(d, 1) {
		w := g.o.PathWidth
		h = mix(h, g.relief(q[0], q[1], 1), 0.85*smooth(1.6*w, 0.4*w, d))
	}
	for _, c := range g.o.Clearings {
		h = mix(h, g.relief(c.X, c.Z, 1), smooth(1.7*c.R, 0.8*c.R, math.Hypot(x-c.X, z-c.Z)))
	}
	for _, p := range g.props {
		h = mix(h, p.level, smooth(p.margin, g.flat, p.outside(x, z)))
	}
	return h
}

// worn is how far feet have worn the grass off at x, z, from 0 to 1, with an edge that wanders.
func (g *Ground) worn(x, z float64) float64 {
	d := g.fromWorn(x, z)
	if d > 1.2 {
		return 0
	}
	side := min(g.o.Width, g.o.Depth)
	d += 0.034*side*fbm(x*5/side, z*5/side, 3, g.seed+101) + 0.07*fbm(x*3.5, z*3.5, 2, g.seed+102)
	return smooth(0.18, -0.26, d)
}

// fromWorn is how far x, z lies outside the nearest path or clearing, negative inside.
func (g *Ground) fromWorn(x, z float64) float64 {
	d, _ := g.nearest(x, z)
	d -= g.o.PathWidth / 2
	for _, c := range g.o.Clearings {
		d = min(d, math.Hypot(x-c.X, z-c.Z)-c.R)
	}
	return d
}

// height is the height of the finished ground at x, z, before it is cut into triangles.
func (g *Ground) height(x, z float64) float64 {
	w, level := g.worn(x, z), g.level(x, z)
	lumps := 0.022*fbm(x*1.9, z*1.9, 2, g.seed+55)*(1-0.7*w) - sunk*w
	return g.shape(x, z) - g.base + lumps*(1-level)
}

// level is how far x, z is levelled for a prop, 1 being under it.
func (g *Ground) level(x, z float64) float64 {
	level := 0.0
	for _, p := range g.props {
		level = max(level, smooth(p.margin, g.flat, p.outside(x, z)))
	}
	return level
}

// rim bends the unit square into the ground's outline: the square's corners go round, and a soft edge also wanders. It returns the place in metres and how near it is to the edge, 1 being on it.
func (g *Ground) rim(s, t float64) (x, z, edge float64) {
	edge = max(math.Abs(s), math.Abs(t))
	if edge == 0 {
		return 0, 0, 0
	}
	u, v := s/edge, t/edge
	// Bending grows towards the edge, more slowly where it bends more, or the outer cells would fold over the rim.
	k, bend := 9.0, edge*edge*edge
	if g.o.Edge == "soft" {
		k, bend = 3, edge
	}
	r := math.Pow(math.Pow(math.Abs(u), k)+math.Pow(math.Abs(v), k), -1/k)
	if g.o.Edge == "soft" {
		a := math.Atan2(v, u)
		r *= 0.93 + 0.07*fbm(2*math.Cos(a), 2*math.Sin(a), 3, g.seed+77)
	}
	r = mix(1, r, bend)
	return s * r * g.o.Width / 2, t * r * g.o.Depth / 2, edge
}

// run brings the height y at x, z of a soft edge down to one level all around, so that the rim lies flat on whatever is there. It leaves the level ground of a prop near the edge alone up to the rim itself.
func (g *Ground) run(x, y, z, edge float64) float64 {
	if g.o.Edge != "soft" {
		return y
	}
	e := smooth(0.7, 1, edge)
	e = max(e*(1-g.level(x, z)), smooth(0.9, 1, edge))
	return mix(y, -0.75*g.o.Relief-0.015*min(g.o.Width, g.o.Depth), e*e)
}

func (g *Ground) sheet() {
	m := &g.Surface
	n := (g.nx + 1) * (g.nz + 1)
	m.Positions, m.Normals, m.UVs = make([]vec3, n), make([]vec3, n), make([]vec2, n)
	rows(g.nz+1, func(j int) {
		for i := range g.nx + 1 {
			x, z, edge := g.rim(2*float64(i)/float64(g.nx)-1, 2*float64(j)/float64(g.nz)-1)
			k := j*(g.nx+1) + i
			m.Positions[k] = vec3{x, g.run(x, g.height(x, z), z, edge), z}
			m.UVs[k] = vec2{x/g.o.Width + 0.5, z/g.o.Depth + 0.5}
		}
	})
	for j := range g.nz {
		for i := range g.nx {
			a := uint32(j*(g.nx+1) + i)
			b, c, d := a+1, a+uint32(g.nx)+1, a+uint32(g.nx)+2
			// The shorter diagonal bends with the ground.
			if math.Abs(m.Positions[a][1]-m.Positions[d][1]) < math.Abs(m.Positions[b][1]-m.Positions[c][1]) {
				m.Indices = append(m.Indices, a, c, d, a, d, b)
			} else {
				m.Indices = append(m.Indices, a, c, b, b, c, d)
			}
		}
	}
	m.smoothNormals()
}

func (m *Mesh) smoothNormals() {
	for i := range m.Normals {
		m.Normals[i] = vec3{}
	}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		n := cross(sub(m.Positions[b], m.Positions[a]), sub(m.Positions[c], m.Positions[a]))
		for _, v := range []uint32{a, b, c} {
			for k := range n {
				m.Normals[v][k] += n[k]
			}
		}
	}
	for i := range m.Normals {
		m.Normals[i] = normalize(m.Normals[i])
	}
}

// Height is the height of the triangle of Surface at x, z, and whether the ground reaches there.
func (g *Ground) Height(x, z float64) (float64, bool) {
	// The rim bends the grid only a little, so the cell is near where it would be in an even one.
	ci, cj := int((x/g.o.Width+0.5)*float64(g.nx)), int((z/g.o.Depth+0.5)*float64(g.nz))
	for r := 0; r <= max(3, max(g.nx, g.nz)/6); r++ {
		for j := cj - r; j <= cj+r; j++ {
			for i := ci - r; i <= ci+r; i++ {
				if max(i-ci, ci-i, j-cj, cj-j) != r || i < 0 || j < 0 || i >= g.nx || j >= g.nz {
					continue
				}
				t := 6 * (j*g.nx + i)
				for k := t; k < t+6; k += 3 {
					if y, ok := g.under(k, x, z); ok {
						return y, true
					}
				}
			}
		}
	}
	return 0, false
}

func (g *Ground) under(t int, x, z float64) (float64, bool) {
	m := &g.Surface
	a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
	d := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
	if d == 0 {
		return 0, false
	}
	u := ((b[2]-c[2])*(x-c[0]) + (c[0]-b[0])*(z-c[2])) / d
	v := ((c[2]-a[2])*(x-c[0]) + (a[0]-c[0])*(z-c[2])) / d
	const e = -1e-9
	if u < e || v < e || u+v > 1-e {
		return 0, false
	}
	return u*a[1] + v*b[1] + (1-u-v)*c[1], true
}

// rest is the lowest ground under p's outline, so that no corner of a prop put there hangs in the air.
func (g *Ground) rest(p pad) float64 {
	low := math.Inf(1)
	try := func(x, z float64) {
		if y, ok := g.Height(x, z); ok {
			low = min(low, y)
		}
	}
	n := len(p.hull)
	for i, a := range p.hull {
		b := p.hull[(i+1)%n]
		for k := range 8 {
			t := float64(k) / 8
			try(mix(a[0], b[0], t), mix(a[1], b[1], t))
		}
	}
	try((p.lo[0]+p.hi[0])/2, (p.lo[1]+p.hi[1])/2)
	if math.IsInf(low, 1) {
		return 0
	}
	return low
}

// from is about how far the outlines of p and q are apart, 0 where they overlap.
func (p *pad) from(q *pad) float64 {
	d := math.Inf(1)
	for _, s := range [2][2]*pad{{p, q}, {q, p}} {
		n := len(s[0].hull)
		for i, a := range s[0].hull {
			b := s[0].hull[(i+1)%n]
			for k := range 8 {
				t := float64(k) / 8
				d = min(d, s[1].outside(mix(a[0], b[0], t), mix(a[1], b[1], t)))
			}
		}
	}
	return d
}

// outside is how far x, z lies outside the pad's outline, 0 on it and inside.
func (p *pad) outside(x, z float64) float64 {
	n := len(p.hull)
	if n == 0 {
		return math.Inf(1)
	}
	// The box says far enough what lies far away.
	if d := max(p.lo[0]-x, x-p.hi[0], p.lo[1]-z, z-p.hi[1]); d > 2*p.margin+1 {
		return d
	}
	best, in := math.Inf(1), n > 2
	for i, a := range p.hull {
		b := p.hull[(i+1)%n]
		d := vec2{b[0] - a[0], b[1] - a[1]}
		if d[0]*(z-a[1])-d[1]*(x-a[0]) < 0 {
			in = false
		}
		t := 0.0
		if l := d[0]*d[0] + d[1]*d[1]; l > 0 {
			t = clamp01(((x-a[0])*d[0] + (z-a[1])*d[1]) / l)
		}
		best = min(best, math.Hypot(x-a[0]-d[0]*t, z-a[1]-d[1]*t))
	}
	if in {
		return 0
	}
	return best
}

func bounds(pts []vec2) (lo, hi vec2) {
	lo, hi = vec2{math.Inf(1), math.Inf(1)}, vec2{math.Inf(-1), math.Inf(-1)}
	for _, p := range pts {
		for k := range p {
			lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
		}
	}
	return lo, hi
}

// hull is the convex outline of pts, anticlockwise in x and z.
func hull(pts []vec2) []vec2 {
	pts = slices.Clone(pts)
	slices.SortFunc(pts, func(a, b vec2) int {
		if a[0] != b[0] {
			if a[0] < b[0] {
				return -1
			}
			return 1
		}
		if a[1] < b[1] {
			return -1
		}
		if a[1] > b[1] {
			return 1
		}
		return 0
	})
	pts = slices.Compact(pts)
	if len(pts) < 3 {
		return pts
	}
	half := func(pts []vec2) []vec2 {
		var out []vec2
		for _, p := range pts {
			for len(out) > 1 {
				a, b := out[len(out)-2], out[len(out)-1]
				if (b[0]-a[0])*(p[1]-a[1])-(b[1]-a[1])*(p[0]-a[0]) > 0 {
					break
				}
				out = out[:len(out)-1]
			}
			out = append(out, p)
		}
		return out[:len(out)-1]
	}
	low := half(pts)
	slices.Reverse(pts)
	return append(low, half(pts)...)
}

// sides walls the sheet's edge down to a flat bottom.
func (g *Ground) sides() {
	s, m := &g.Surface, &g.Sides
	var loop []uint32
	for i := range g.nx {
		loop = append(loop, uint32(i))
	}
	for j := range g.nz {
		loop = append(loop, uint32(j*(g.nx+1)+g.nx))
	}
	for i := range g.nx {
		loop = append(loop, uint32(g.nz*(g.nx+1)+g.nx-i))
	}
	for j := range g.nz {
		loop = append(loop, uint32((g.nz-j)*(g.nx+1)))
	}
	low := math.Inf(1)
	for _, v := range loop {
		low = min(low, s.Positions[v][1])
	}
	side := min(g.o.Width, g.o.Depth)
	bottom := low - max(0.035*side, 0.06)
	const steps = 5
	run, length := 0.0, 0.0
	for i, v := range loop {
		a, b := s.Positions[v], s.Positions[loop[(i+1)%len(loop)]]
		length += math.Hypot(b[0]-a[0], b[2]-a[2])
	}
	for i := range len(loop) + 1 {
		p := s.Positions[loop[i%len(loop)]]
		if i > 0 {
			q := s.Positions[loop[i-1]]
			run += math.Hypot(p[0]-q[0], p[2]-q[2])
		}
		in := normalize(vec3{-p[0], 0, -p[2]})
		for k := range steps + 1 {
			t := float64(k) / steps
			// The turf stands out a little over the soil beneath it, and the soil is not cut quite straight.
			back := side * (0.0035*smooth(0, 0.3, t) + 0.0025*fbm(run*(1.7)+3, t*2, 2, g.seed+301)*smooth(0, 0.3, t))
			if i%len(loop) == 0 {
				back = side * 0.0035 * smooth(0, 0.3, t)
			}
			m.Positions = append(m.Positions, vec3{p[0] + in[0]*back, mix(p[1], bottom, t), p[2] + in[2]*back})
			// One turn of the picture covers half the way around, so that no side shows it twice.
			m.UVs = append(m.UVs, vec2{2 - 2*run/length, (p[1] - mix(p[1], bottom, t)) / g.sideDepth(bottom)})
		}
	}
	m.Normals = make([]vec3, len(m.Positions))
	for i := range len(loop) {
		for k := range steps {
			a := uint32(i*(steps+1) + k)
			b := a + steps + 1
			m.Indices = append(m.Indices, a, b, a+1, a+1, b, b+1)
		}
	}
	m.smoothNormals()
	// The first and last columns are one edge.
	last := len(loop) * (steps + 1)
	for k := range steps + 1 {
		n := normalize(vec3{m.Normals[k][0] + m.Normals[last+k][0], m.Normals[k][1] + m.Normals[last+k][1], m.Normals[k][2] + m.Normals[last+k][2]})
		m.Normals[k], m.Normals[last+k] = n, n
	}
	first := uint32(len(m.Positions))
	for _, v := range loop {
		p := s.Positions[v]
		m.Positions = append(m.Positions, vec3{p[0] * 0.995, bottom, p[2] * 0.995})
		m.Normals = append(m.Normals, vec3{0, -1, 0})
		m.UVs = append(m.UVs, vec2{0.5 + p[0]/g.o.Width/2, 0.97})
	}
	centre := uint32(len(m.Positions))
	m.Positions, m.Normals, m.UVs = append(m.Positions, vec3{0, bottom, 0}), append(m.Normals, vec3{0, -1, 0}), append(m.UVs, vec2{0.5, 0.97})
	for i := range uint32(len(loop)) {
		m.Indices = append(m.Indices, centre, first+i, first+(i+1)%uint32(len(loop)))
	}
	g.paintSides(length/2, g.sideDepth(bottom))
}

// sideDepth is the height in metres the picture of the sides covers: from the highest edge to the bottom.
func (g *Ground) sideDepth(bottom float64) float64 {
	top := math.Inf(-1)
	for i, p := range g.Surface.Positions {
		if x, z := i%(g.nx+1), i/(g.nx+1); x == 0 || z == 0 || x == g.nx || z == g.nz {
			top = max(top, p[1])
		}
	}
	return top - bottom
}

// Clearings returns the clearings the ground has.
func (g *Ground) Clearings() []Circle { return g.o.Clearings }
