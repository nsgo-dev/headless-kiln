// Package spriteshape builds `kiln spriteshape`'s 2D spline terrain, as Unity's Sprite Shape, Ferr2D and SmartShape2D do: splines sampled within a tolerance, the fill of closed ones triangulated and textured in world space, edge strips split where the outward normal leaves an angle range, tiled with that range's sprites and mitred within a segment, corner sprites at sharp points, and colliders following the outline; then the CPU preview and the NSGo Game, Godot 4 and Unity files.
package spriteshape

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape/shapespec"
)

// Texture is one PNG the shape draws, by its path in the file.
type Texture struct {
	Path  string
	Image image.Image
	W, H  int
	// Repeat is whether the texture tiles, as the fill does.
	Repeat bool
}

// Result is a built shape: its textures and splines, and the bounds of everything drawn or collided.
type Result struct {
	PixelsPerUnit float64
	Textures      []Texture
	Splines       []*Built
	Min, Max      Vec
}

// Built is one spline's geometry in world units.
type Built struct {
	Name   string
	Closed bool
	// Outline is the sampled spline, clockwise when closed, so that every edge's outward normal is left of its direction.
	Outline []Vec
	// Knots are the indices in Outline of the spline's points.
	Knots    []int
	Fill     *Fill
	Segments []Segment
	Corners  []Quad
	// Collider is the collision outline: a polygon when Closed, else a chain.
	Collider []Vec
}

// Fill is a closed spline's fill: its outline without collinear points, triangulated, with the texture tiled in world space.
type Fill struct {
	Texture   int
	Points    []Vec
	Triangles [][3]int
	// Scale is the texture's size multiplier: one tile spans its pixels times Scale over the pixels per unit.
	Scale float64
}

// Segment is a run of consecutive outline edges whose normals fall in one edge set, from vertex First over Count edges.
type Segment struct {
	// Edge is the edge set's name, empty when no set holds the normals and the run is bare.
	Edge   string
	First  int
	Count  int
	Length float64
	Tiles  []Tile
}

// Tile is one sprite along a segment: a strip of Outer and Inner points, U running from 0 to 1 along it, the sprite's top on the outer side.
type Tile struct {
	Texture      int
	Outer, Inner []Vec
	U            []float64
}

// Quad is a corner sprite: P from the sprite's top left clockwise on screen, so P[0] has UV (0, 0) and P[2] (1, 1).
type Quad struct {
	Texture int
	Inner   bool
	P       [4]Vec
}

// Build builds the shape s with the decoded images of the PNGs it names, by their paths in the file.
func Build(s *shapespec.Shape, images map[string]image.Image) (*Result, error) {
	r := &Result{PixelsPerUnit: s.PixelsPerUnit}
	index := map[string]int{}
	for _, p := range s.Textures() {
		img := images[p]
		if img == nil {
			return nil, fmt.Errorf("spriteshape: no image for %s", p)
		}
		b := img.Bounds()
		if b.Dx() == 0 || b.Dy() == 0 {
			return nil, fmt.Errorf("spriteshape: %s is empty", p)
		}
		index[p] = len(r.Textures)
		r.Textures = append(r.Textures, Texture{Path: p, Image: img, W: b.Dx(), H: b.Dy(), Repeat: s.Fill != nil && p == s.Fill.Texture})
	}
	edges := make([]edgeSet, len(s.Edges))
	for i, e := range s.Edges {
		es := edgeSet{Edge: e, pivot: *e.Pivot}
		for _, p := range e.Sprites {
			es.sprites = append(es.sprites, index[p])
		}
		first := r.Textures[es.sprites[0]]
		es.height = e.Height
		if es.height == 0 {
			es.height = float64(first.H) / s.PixelsPerUnit
		}
		es.width = es.height * float64(first.W) / float64(first.H)
		edges[i] = es
	}
	for si := range s.Splines {
		b, err := buildSpline(s, si, edges, index)
		if err != nil {
			return nil, err
		}
		r.Splines = append(r.Splines, b)
	}
	r.bounds()
	return r, nil
}

// edgeSet is an edge set with its sprites' texture indices and its strip's measures in world units.
type edgeSet struct {
	shapespec.Edge
	sprites       []int
	height, width float64
	pivot         float64
}

// top and bottom are the strip's outer and inner distances from the spline along the normal.
func (e *edgeSet) top() float64    { return e.height*e.pivot + e.Offset }
func (e *edgeSet) bottom() float64 { return e.Offset - e.height*(1-e.pivot) }

// holds reports whether the set's angle range holds the direction deg.
func (e *edgeSet) holds(deg float64) bool {
	span := e.Angles[1] - e.Angles[0]
	if span >= 360 {
		return true
	}
	d := math.Mod(deg-e.Angles[0], 360)
	if d < 0 {
		d += 360
	}
	return d < span
}

// NormalAngle is the direction of the unit normal n in degrees counter-clockwise from +x, in [0, 360).
func NormalAngle(n Vec) float64 {
	d := math.Atan2(n[1], n[0]) * 180 / math.Pi
	if d < 0 {
		d += 360
	}
	return d
}

func buildSpline(s *shapespec.Shape, si int, edges []edgeSet, index map[string]int) (*Built, error) {
	sp := &s.Splines[si]
	pts, knots := flatten(sp, s.Tolerance)
	b := &Built{Name: sp.Name, Closed: sp.Closed}
	if sp.Closed && signedArea(pts) > 0 {
		// Reverse to clockwise, keeping vertex 0 first.
		n := len(pts)
		rev := make([]Vec, n)
		for i := range pts {
			rev[i] = pts[(n-i)%n]
		}
		pts = rev
		for i, k := range knots {
			knots[i] = (n - k) % n
		}
		slices.Sort(knots)
	}
	b.Outline, b.Knots = pts, knots
	n := len(pts)
	m := n - 1
	if sp.Closed {
		m = n
	}
	if sp.Closed && n < 3 || m < 1 {
		return nil, fmt.Errorf("spriteshape: spline %s samples to %d points", sp.Name, n)
	}
	dir, nrm, length := make([]Vec, m), make([]Vec, m), make([]float64, m)
	rng := make([]int, m)
	for e := range m {
		d := pts[(e+1)%n].sub(pts[e])
		length[e] = d.len()
		dir[e] = d.unit()
		nrm[e] = dir[e].left()
		rng[e] = -1
		deg := NormalAngle(nrm[e])
		for i := range edges {
			if edges[i].holds(deg) {
				rng[e] = i
				break
			}
		}
	}
	// prevEdge and nextEdge are the edges into and out of vertex v, -1 at an open spline's ends.
	prevEdge := func(v int) int {
		if v == 0 {
			if sp.Closed {
				return m - 1
			}
			return -1
		}
		return v - 1
	}
	nextEdge := func(v int) int {
		if v >= m {
			return -1
		}
		return v
	}
	// Corners at sharp knots.
	corner := map[int]Quad{}
	if c := s.Corners; c != nil {
		for _, v := range knots {
			ein, eout := prevEdge(v), nextEdge(v)
			if ein < 0 || eout < 0 || rng[ein] < 0 && rng[eout] < 0 {
				continue
			}
			turn := math.Acos(min(max(dir[ein].dot(dir[eout]), -1), 1)) * 180 / math.Pi
			if turn < c.Angle {
				continue
			}
			inner := dir[ein].cross(dir[eout]) > 0
			sprite := c.Outer
			if inner {
				sprite = c.Inner
			}
			if sprite == "" {
				continue
			}
			es := &edges[max(rng[ein], rng[eout])]
			if rng[ein] >= 0 {
				es = &edges[rng[ein]]
			}
			h := es.height
			for _, e := range []int{ein, eout} {
				if rng[e] >= 0 {
					h = max(h, edges[rng[e]].height)
				}
			}
			top, bot := h*es.pivot+es.Offset, es.Offset-h*(1-es.pivot)
			n1, n2 := nrm[ein], nrm[eout]
			b0, b1 := bot, top
			if inner {
				b0, b1 = top, bot
			}
			at := func(a, bb float64) Vec { return pts[v].add(n1.scale(a)).add(n2.scale(bb)) }
			corner[v] = Quad{Texture: index[sprite], Inner: inner, P: [4]Vec{at(top, b0), at(top, b1), at(bot, b1), at(bot, b0)}}
		}
	}
	breakAt := func(v int) bool {
		ein, eout := prevEdge(v), nextEdge(v)
		if ein < 0 || eout < 0 {
			return false
		}
		_, c := corner[v]
		return c || rng[ein] != rng[eout]
	}
	start, loop := 0, false
	if sp.Closed {
		start, loop = -1, true
		for v := range n {
			if breakAt(v) {
				start, loop = v, false
				break
			}
		}
		if start < 0 {
			start = 0
		}
	}
	// Runs of edges between breaks.
	var segs []Segment
	for k := 0; k < m; {
		first := (start + k) % n
		cnt := 1
		for k+cnt < m && !breakAt((start+k+cnt)%n) {
			cnt++
		}
		segs = append(segs, Segment{First: first, Count: cnt})
		k += cnt
	}
	// joined reports whether the strip of a segment of set r continues through vertex v into edge e, so the two share a mitre there.
	joined := func(v, e, r int) bool {
		_, c := corner[v]
		return e >= 0 && rng[e] >= 0 && !c && r >= 0
	}
	for i := range segs {
		sg := &segs[i]
		r := rng[sg.First]
		vs := make([]int, sg.Count+1)
		es := make([]int, sg.Count)
		for k := range sg.Count {
			es[k] = (sg.First + k) % n
			vs[k] = es[k]
			sg.Length += length[es[k]]
		}
		vs[sg.Count] = (sg.First + sg.Count) % n
		if r < 0 {
			continue
		}
		set := &edges[r]
		sg.Edge = set.Name
		offs := make([]Vec, len(vs))
		for k, v := range vs {
			switch {
			case k > 0 && k < sg.Count:
				offs[k] = mitre(nrm[es[k-1]], nrm[es[k]])
			case loop:
				offs[k] = mitre(nrm[es[sg.Count-1]], nrm[es[0]])
			case k == 0:
				if pe := prevEdge(v); joined(v, pe, r) {
					offs[k] = mitre(nrm[pe], nrm[es[0]])
				} else {
					offs[k] = nrm[es[0]]
				}
			default:
				if ne := nextEdge(v); joined(v, ne, r) {
					offs[k] = mitre(nrm[es[sg.Count-1]], nrm[ne])
				} else {
					offs[k] = nrm[es[sg.Count-1]]
				}
			}
		}
		sg.Tiles = tileSegment(s.Seed, si, i, set, pts, vs, offs)
	}
	b.Segments = segs
	for _, v := range knots {
		if q, ok := corner[v]; ok {
			b.Corners = append(b.Corners, q)
		}
	}
	if sp.Closed && s.Fill != nil {
		b.Fill = buildFill(pts, index[s.Fill.Texture], s.Fill.Scale)
	}
	b.Collider = buildCollider(pts, knots, sp.Closed, s.Collider)
	return b, nil
}

// mitreLimit caps how far a mitred corner reaches, in strip thicknesses, before it is cut short.
const mitreLimit = 2

// mitre is the offset direction at a vertex between edges of unit normals a and b, scaled so the strip keeps its thickness on both edges.
func mitre(a, b Vec) Vec {
	m := a.add(b).unit()
	if m == (Vec{}) {
		return a
	}
	return m.scale(1 / max(m.dot(a), 1.0/mitreLimit))
}

// tileSegment lays the sprites of set along the segment through vertices vs of pts, offset along offs.
func tileSegment(seed int64, spline, seg int, set *edgeSet, pts []Vec, vs []int, offs []Vec) []Tile {
	s := make([]float64, len(vs))
	for k := 1; k < len(vs); k++ {
		s[k] = s[k-1] + pts[vs[k]].sub(pts[vs[k-1]]).len()
	}
	total := s[len(s)-1]
	if total <= 0 {
		return nil
	}
	top, bot := set.top(), set.bottom()
	outer := func(k int) Vec { return pts[vs[k]].add(offs[k].scale(top)) }
	inner := func(k int) Vec { return pts[vs[k]].add(offs[k].scale(bot)) }
	var bounds []float64
	switch set.Fit {
	case shapespec.Stretch:
		cnt := int(math.Floor(total / set.width))
		bounds = append(bounds, 0)
		for k := 1; k < cnt; k++ {
			bounds = append(bounds, float64(k)*set.width)
		}
		bounds = append(bounds, total)
	default:
		cnt := max(1, int(math.Round(total/set.width)))
		for k := range cnt + 1 {
			bounds = append(bounds, total*float64(k)/float64(cnt))
		}
		bounds[cnt] = total
	}
	// at interpolates the strip at arc length t on the edge from vertex k to k+1.
	at := func(k int, t float64) (Vec, Vec) {
		f := 0.0
		if d := s[k+1] - s[k]; d > 0 {
			f = (t - s[k]) / d
		}
		return lerp(outer(k), outer(k+1), f), lerp(inner(k), inner(k+1), f)
	}
	var tiles []Tile
	k := 0
	for ti := 0; ti+1 < len(bounds); ti++ {
		a, b := bounds[ti], bounds[ti+1]
		for k+1 < len(s)-1 && s[k+1] <= a {
			k++
		}
		tl := Tile{Texture: set.sprites[pick(seed, spline, seg, ti, len(set.sprites))]}
		o, in := at(k, a)
		tl.Outer, tl.Inner, tl.U = append(tl.Outer, o), append(tl.Inner, in), append(tl.U, 0)
		j := k
		for j+1 < len(s)-1 && s[j+1] < b {
			j++
			tl.Outer, tl.Inner = append(tl.Outer, outer(j)), append(tl.Inner, inner(j))
			tl.U = append(tl.U, (s[j]-a)/(b-a))
		}
		o, in = at(j, b)
		tl.Outer, tl.Inner, tl.U = append(tl.Outer, o), append(tl.Inner, in), append(tl.U, 1)
		tiles = append(tiles, tl)
	}
	return tiles
}

// pick chooses one of n sprites for a tile from the seed, the same choice on every run.
func pick(seed int64, spline, seg, tile, n int) int {
	if n == 1 {
		return 0
	}
	x := uint64(seed) ^ uint64(spline)<<42 ^ uint64(seg)<<21 ^ uint64(tile)
	// splitmix64
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	x ^= x >> 31
	return int(x % uint64(n))
}

// buildFill triangulates the closed outline pts after dropping the points that lie on the line through their neighbours.
func buildFill(pts []Vec, tex int, scale float64) *Fill {
	f := &Fill{Texture: tex, Scale: scale}
	n := len(pts)
	for i, p := range pts {
		a, c := pts[(i+n-1)%n], pts[(i+1)%n]
		ab, bc := p.sub(a), c.sub(p)
		if math.Abs(ab.cross(bc)) <= 1e-12*ab.len()*bc.len() && ab.dot(bc) > 0 {
			continue
		}
		f.Points = append(f.Points, p)
	}
	if len(f.Points) < 3 {
		f.Points = slices.Clone(pts)
	}
	p3 := make([][3]float64, len(f.Points))
	for i, p := range f.Points {
		p3[i] = [3]float64{p[0], p[1], 0}
	}
	f.Triangles = polymesh.Triangulate(p3)
	return f
}

// buildCollider simplifies the outline between consecutive knots within the collider's tolerance, keeping every knot, then offsets it along the normal.
func buildCollider(pts []Vec, knots []int, closed bool, c *shapespec.Collider) []Vec {
	n := len(pts)
	var out []Vec
	if closed {
		ext := append(slices.Clone(pts), pts...)
		out = append(out, pts[knots[0]])
		for i, k := range knots {
			next := knots[0] + n
			if i+1 < len(knots) {
				next = knots[i+1]
			}
			out = simplify(out, ext, k, next, c.Tolerance)
		}
		out = out[:len(out)-1]
	} else {
		out = append(out, pts[0])
		for i := 0; i+1 < len(knots); i++ {
			out = simplify(out, pts, knots[i], knots[i+1], c.Tolerance)
		}
	}
	if c.Offset == 0 {
		return out
	}
	cn := len(out)
	shifted := make([]Vec, cn)
	edgeN := func(i int) Vec { return out[(i+1)%cn].sub(out[i]).unit().left() }
	for i, p := range out {
		var d Vec
		switch {
		case closed:
			d = mitre(edgeN((i+cn-1)%cn), edgeN(i))
		case i == 0:
			d = edgeN(0)
		case i == cn-1:
			d = edgeN(cn - 2)
		default:
			d = mitre(edgeN(i-1), edgeN(i))
		}
		shifted[i] = p.add(d.scale(c.Offset))
	}
	return shifted
}

// bounds sets Min and Max around every outline, strip, corner and collider point.
func (r *Result) bounds() {
	r.Min, r.Max = Vec{math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1)}
	grow := func(ps ...Vec) {
		for _, p := range ps {
			r.Min = Vec{min(r.Min[0], p[0]), min(r.Min[1], p[1])}
			r.Max = Vec{max(r.Max[0], p[0]), max(r.Max[1], p[1])}
		}
	}
	for _, b := range r.Splines {
		grow(b.Outline...)
		grow(b.Collider...)
		for _, sg := range b.Segments {
			for _, t := range sg.Tiles {
				grow(t.Outer...)
				grow(t.Inner...)
			}
		}
		for _, q := range b.Corners {
			grow(q.P[:]...)
		}
	}
}
