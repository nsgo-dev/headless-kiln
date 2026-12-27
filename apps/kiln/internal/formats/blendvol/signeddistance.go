package blendvol

import (
	"math"
	"slices"
)

// The narrow band of signed distances Mesh to SDF Grid makes. Every rule here was inferred from the grids Blender 5.2 evaluates for test meshes and those its bundled openvdb Python module makes of them, which are the same, both driven as black boxes with one factor varied at a time, without reference to Blender's or OpenVDB's source code. Distances are in voxels unless said otherwise, and their squares are compared as 32-bit floats: which of two triangles a voxel is as good as equally far from, a tie the lowest triangle wins, depends on that rounding.

const (
	// wallSq is the squared distance within which a voxel belongs to the surface's wall: seeding floods on from it, and the outside does not reach through it.
	wallSq = 0.75
	// splitSize is the extent along an axis from which a triangle is seeded in pieces.
	splitSize = 16
	// blockShift is the binary logarithm of the edge of the blocks of voxels the band grows by.
	blockShift = 3
	// faceReach and blockReach are how far along the axes, added up, a voxel may be from one that holds a triangle to be measured to it, in the two steps of a growth pass.
	faceReach, blockReach = 5, 6
	// smoothOffset is the distance, in voxels, taken off the values while they are smoothed, and smoothLoss what is lost adding it back, in the grid's own unit.
	smoothOffset, smoothLoss = 0.8, 1e-7
	// noTriangle marks a voxel the band has not reached.
	noTriangle = -1
)

// bandGrid is the state of a band under construction: the squared distance and triangle each voxel of the box holds, and whether the voxel is outside.
type bandGrid struct {
	*Grid
	tris    [][3]vec3
	sq      []float32
	tri     []int32
	outside []bool
	// near26 and near6 are the index steps to a voxel's neighbours.
	near26 [26]int
	near6  [6]int
}

// SignedDistance returns the band of signed distances around the surface tris, given in index space, that Blender's Mesh to SDF Grid makes: active reports the voxels in the band, and Values their distances in a grid of voxel size vs, negative inside. The others hold band·vs, negated inside. A distance is to the nearest triangle, but for voxels the band's growth reached with only a farther triangle at hand and those the final smoothing lowered. A voxel is inside when the outside cannot be reached without passing the surface, whichever way its faces point, so an open surface has no inside, and surfaces inside other solids are left out.
func SignedDistance(tris [][3]vec3, band, vs float64) (g *Grid, active []bool, err error) {
	tris = slices.DeleteFunc(slices.Clone(tris), func(t [3]vec3) bool {
		s := len3(t[0]) + len3(t[1]) + len3(t[2])
		return math.IsNaN(s) || math.IsInf(s, 0)
	})
	// The margin keeps the neighbours of every voxel the band may reach inside the box.
	if g, err = boxAround(tris, max(math.Ceil(band), 2)+2); err != nil || len(tris) == 0 {
		return g, nil, err
	}
	n := g.Size[0] * g.Size[1] * g.Size[2]
	b := &bandGrid{Grid: g, tris: tris, sq: make([]float32, n), tri: make([]int32, n), outside: make([]bool, n)}
	for i := range b.tri {
		b.tri[i] = noTriangle
	}
	s := 0
	for z := -1; z <= 1; z++ {
		for y := -1; y <= 1; y++ {
			for x := -1; x <= 1; x++ {
				if x != 0 || y != 0 || z != 0 {
					b.near26[s] = (z*g.Size[1]+y)*g.Size[0] + x
					s++
				}
			}
		}
	}
	b.near6 = [6]int{-1, 1, -g.Size[0], g.Size[0], -g.Size[0] * g.Size[1], g.Size[0] * g.Size[1]}
	seeds := b.seed()
	seeds = b.sign(seeds)
	if band > 2 {
		b.grow(seeds, band)
	}
	return g, b.smooth(band, vs), nil
}

// point is the position of voxel n.
func (b *bandGrid) point(n int) vec3 {
	c := b.Coord(n)
	return vec3{float64(c[0]), float64(c[1]), float64(c[2])}
}

// dist is the distance voxel n holds.
func (b *bandGrid) dist(n int) float32 {
	return float32(math.Sqrt(float64(b.sq[n])))
}

// wall reports whether voxel n holds a distance within the surface's wall.
func (b *bandGrid) wall(n int) bool {
	return b.tri[n] != noTriangle && b.sq[n] <= wallSq
}

// seed gives the voxels around the surface their distance to the nearest triangle that reaches them and returns them. A triangle floods from the voxel its first corner is in, floored, over the 26 neighbours of each voxel within the wall's distance of it, and reaches all of those; a triangle of splitSize or more along an axis floods from each of its pieces.
func (b *bandGrid) seed() []int {
	var seeds, queue []int
	seen := make([]int32, len(b.tri))
	flood := int32(0)
	for t := range b.tris {
		for _, piece := range splitTriangle(b.tris[t], nil) {
			flood++
			start := 0
			for a := 2; a >= 0; a-- {
				start = start*b.Size[a] + int(math.Floor(piece[0][a])) - b.Min[a]
			}
			queue = append(queue[:0], start)
			seen[start] = flood
			for len(queue) > 0 {
				n := queue[len(queue)-1]
				queue = queue[:len(queue)-1]
				d := distanceSq(b.point(n), piece)
				if b.tri[n] == noTriangle {
					seeds = append(seeds, n)
				}
				if b.tri[n] == noTriangle || d < b.sq[n] {
					b.sq[n], b.tri[n] = d, int32(t)
				}
				if n != start && d > wallSq {
					continue
				}
				for _, s := range b.near26 {
					if seen[n+s] != flood {
						seen[n+s] = flood
						queue = append(queue, n+s)
					}
				}
			}
		}
	}
	return seeds
}

// splitTriangle appends to out the pieces triangle t is seeded in: t itself, or, when it is splitSize or more along an axis, the pieces of the four triangles its edges' midpoints cut it into.
func splitTriangle(t [3]vec3, out [][3]vec3) [][3]vec3 {
	size := 0.0
	for a := range 3 {
		size = max(size, max(t[0][a], t[1][a], t[2][a])-min(t[0][a], t[1][a], t[2][a]))
	}
	if size < splitSize {
		return append(out, t)
	}
	ab, bc, ca := scale3(add3(t[0], t[1]), 0.5), scale3(add3(t[1], t[2]), 0.5), scale3(add3(t[2], t[0]), 0.5)
	out = splitTriangle([3]vec3{t[0], ab, ca}, out)
	out = splitTriangle([3]vec3{ab, t[1], bc}, out)
	out = splitTriangle([3]vec3{ca, bc, t[2]}, out)
	return splitTriangle([3]vec3{ab, bc, ca}, out)
}

// sign finds which voxels are outside and returns the seeds the surface keeps. The outside spreads from the box's corner through the faces of voxels off the wall. A voxel of the wall joins it when a neighbour off the wall and outside sees the point of the surface nearest that neighbour in a direction less than a right angle from the voxel's own. A voxel of the wall with no outside neighbour lies on a surface inside another solid, and moves to the wall's edge; seeds inside that are then next to no wall are dropped.
func (b *bandGrid) sign(seeds []int) []int {
	b.outside[0] = true
	queue := []int{0}
	for len(queue) > 0 {
		n := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		c := b.Coord(n)
		for i, s := range b.near6 {
			a := i / 2
			if at := c[a] - b.Min[a]; i%2 == 0 && at == 0 || i%2 == 1 && at == b.Size[a]-1 {
				continue
			}
			if !b.outside[n+s] && !b.wall(n+s) {
				b.outside[n+s] = true
				queue = append(queue, n+s)
			}
		}
	}
	var joins []int
	for _, n := range seeds {
		if b.wall(n) && b.seenOutside(n) {
			joins = append(joins, n)
		}
	}
	for _, n := range joins {
		b.outside[n] = true
	}
	var buried []int
	for _, n := range seeds {
		if b.wall(n) && !b.outside[n] && !b.any26(n, func(m int) bool { return b.outside[m] }) {
			buried = append(buried, n)
		}
	}
	for _, n := range buried {
		// The least number past the wall's edge, so that these no longer count as wall.
		b.sq[n] = math.Nextafter32(wallSq, 1)
	}
	var drop []int
	for _, n := range seeds {
		if !b.outside[n] && !b.wall(n) && !b.any26(n, b.wall) {
			drop = append(drop, n)
		}
	}
	for _, n := range drop {
		b.tri[n] = noTriangle
	}
	return slices.DeleteFunc(seeds, func(n int) bool { return b.tri[n] == noTriangle })
}

// any26 reports whether f holds for any of voxel n's 26 neighbours.
func (b *bandGrid) any26(n int, f func(int) bool) bool {
	for _, s := range b.near26 {
		if f(n + s) {
			return true
		}
	}
	return false
}

// seenOutside reports whether a neighbour of the wall's voxel n that is off the wall and outside places n outside too.
func (b *bandGrid) seenOutside(n int) bool {
	p := b.point(n)
	return b.any26(n, func(m int) bool {
		if b.tri[m] == noTriangle || b.wall(m) || !b.outside[m] {
			return false
		}
		q := b.point(m)
		near := closestOnTriangle(q, b.tris[b.tri[m]])
		return dot3(sub3(near, q), sub3(near, p)) > 0
	})
}

// distanceSq is the squared distance from p to triangle t.
func distanceSq(p vec3, t [3]vec3) float32 {
	d := sub3(p, closestOnTriangle(p, t))
	return float32(dot3(d, d))
}

// closestOnTriangle is the point of triangle t nearest p.
func closestOnTriangle(p vec3, t [3]vec3) vec3 {
	a, b, c := t[0], t[1], t[2]
	ab, ac, ap := sub3(b, a), sub3(c, a), sub3(p, a)
	d1, d2 := dot3(ab, ap), dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := sub3(p, b)
	d3, d4 := dot3(ab, bp), dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	// The products are rounded one by one, or a processor that fuses a product into the subtraction finds the area of a triangle collapsed to a segment to be other than zero.
	vc := float64(d1*d4) - float64(d3*d2)
	if vc <= 0 && d1 >= 0 && d3 <= 0 && d1 > d3 {
		return add3(a, scale3(ab, d1/(d1-d3)))
	}
	cp := sub3(p, c)
	d5, d6 := dot3(ab, cp), dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := float64(d5*d2) - float64(d1*d6)
	if vb <= 0 && d2 >= 0 && d6 <= 0 && d2 > d6 {
		return add3(a, scale3(ac, d2/(d2-d6)))
	}
	va := float64(d3*d6) - float64(d5*d4)
	if va <= 0 && d4 >= d3 && d5 >= d6 && (d4 > d3 || d5 > d6) {
		return add3(b, scale3(sub3(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	n := va + vb + vc
	if n == 0 {
		return a
	}
	return add3(a, add3(scale3(ab, vb/n), scale3(ac, vc/n)))
}

// bandVoxel is a voxel the band grew by, with the squared distance and triangle it holds.
type bandVoxel struct {
	n   int
	sq  float32
	tri int32
}

// grow spreads the band from the seeds, in passes, until one adds nothing. The front of a pass is what the one before added, less the voxels within a voxel of the band's edge; the first pass starts from every seed. A pass works block by block on the band as the pass found it. Its first step tries the voxels across the faces of the front's, and its second the other neighbours, in the same block, of the voxels the first added, again less those within a voxel of the edge. A voxel tried is measured to the triangles that the band's voxels hold in the box around the first step's tries in its block, one voxel wider, as far as the step's reach, and joins the band when the least distance is less than its width. Voxels in the band keep the distance they joined with.
func (b *bandGrid) grow(front []int, band float64) {
	w := &bandGrower{bandGrid: b, near: float32((band - 1) * (band - 1)), width: float32(band * band), marks: make([]int, len(b.tris)), tried: make([]bool, len(b.tri))}
	for len(front) > 0 {
		tries := map[[3]int][]int{}
		var blocks [][3]int
		for _, n := range front {
			for _, s := range b.near6 {
				m := n + s
				if b.tri[m] != noTriangle || w.tried[m] {
					continue
				}
				w.tried[m] = true
				k := b.block(m)
				if tries[k] == nil {
					blocks = append(blocks, k)
				}
				tries[k] = append(tries[k], m)
			}
		}
		w.added = w.added[:0]
		for _, k := range blocks {
			w.growBlock(k, tries[k])
		}
		front = front[:0]
		for _, v := range w.added {
			b.sq[v.n], b.tri[v.n] = v.sq, v.tri
			if v.sq < w.near {
				front = append(front, v.n)
			}
		}
	}
}

// block is the block voxel n is in.
func (b *bandGrid) block(n int) [3]int {
	c := b.Coord(n)
	return [3]int{c[0] >> blockShift, c[1] >> blockShift, c[2] >> blockShift}
}

// bandGrower is the state of a growth pass.
type bandGrower struct {
	*bandGrid
	// near and width are the squares of the distances a voxel must be under to spread the band on and to join it.
	near, width float32
	// held are the voxels that hold triangles around the block's tries, by position and triangle.
	held []heldTriangle
	// marks holds the last measurement each triangle was part of, and measured counts them.
	marks    []int
	measured int
	tried    []bool
	added    []bandVoxel
}

type heldTriangle struct {
	at  [3]int
	tri int32
}

// growBlock tries the voxels tries of block k and then their neighbours there, and adds those that join the band.
func (w *bandGrower) growBlock(k [3]int, tries []int) {
	lo := w.Coord(tries[0])
	hi := lo
	for _, n := range tries {
		for a, c := range w.Coord(n) {
			lo[a], hi[a] = min(lo[a], c), max(hi[a], c)
		}
	}
	w.held = w.held[:0]
	for z := lo[2] - 1; z <= hi[2]+1; z++ {
		for y := lo[1] - 1; y <= hi[1]+1; y++ {
			for x := lo[0] - 1; x <= hi[0]+1; x++ {
				if t := w.tri[((z-w.Min[2])*w.Size[1]+y-w.Min[1])*w.Size[0]+x-w.Min[0]]; t != noTriangle {
					w.held = append(w.held, heldTriangle{[3]int{x, y, z}, t})
				}
			}
		}
	}
	first := len(w.added)
	for _, n := range tries {
		w.try(n, faceReach)
		w.tried[n] = false
	}
	// The voxels that joined are not tried again; those refused are, as the second step reaches farther.
	joined := w.added[first:]
	for _, v := range joined {
		w.tried[v.n] = true
	}
	var rest []int
	for _, v := range joined {
		if v.sq >= w.near {
			continue
		}
		for _, s := range w.near26 {
			if m := v.n + s; w.tri[m] == noTriangle && !w.tried[m] && w.block(m) == k {
				w.tried[m] = true
				rest = append(rest, m)
			}
		}
	}
	for _, v := range joined {
		w.tried[v.n] = false
	}
	for _, n := range rest {
		w.try(n, blockReach)
		w.tried[n] = false
	}
}

// try measures voxel n to the triangles held within reach of it and adds it to the band when the nearest is close enough.
func (w *bandGrower) try(n, reach int) {
	w.measured++
	c, p := w.Coord(n), w.point(n)
	best := bandVoxel{n, float32(math.Inf(1)), noTriangle}
	for _, h := range w.held {
		if w.marks[h.tri] == w.measured || abs(h.at[0]-c[0])+abs(h.at[1]-c[1])+abs(h.at[2]-c[2]) > reach {
			continue
		}
		w.marks[h.tri] = w.measured
		if d := distanceSq(p, w.tris[h.tri]); d < best.sq || d == best.sq && h.tri < best.tri {
			best.sq, best.tri = d, h.tri
		}
	}
	if best.sq < w.width {
		w.added = append(w.added, best)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// smooth writes the band's distances to Values, in a grid of voxel size vs, and reports which voxels stay in the band. Each distance, less smoothOffset, takes one step of a voxel towards a slope of 1 along its steepest descent to its face neighbours, and keeps the lesser of the two; that lowers the values where the band met a crease with a farther triangle. A neighbour the band did not reach counts as the band's width away.
func (b *bandGrid) smooth(band, vs float64) []bool {
	b.Values = make([]float32, len(b.tri))
	active := make([]bool, len(b.tri))
	size := float32(math.Abs(vs))
	width := float32(band * float64(size))
	off := float32(smoothOffset * float64(size))
	back := float32(smoothOffset*float64(size) - smoothLoss)
	phi := func(n int) float32 {
		d := width
		reached := b.tri[n] != noTriangle
		if reached {
			d = b.dist(n) * size
		}
		if !b.outside[n] {
			d = -d
		}
		if reached {
			d -= off
		}
		return d
	}
	for n := range b.tri {
		b.Values[n] = width
		if !b.outside[n] {
			b.Values[n] = -width
		}
		if b.tri[n] == noTriangle {
			continue
		}
		p := phi(n)
		var slope float32
		for a := range 3 {
			down, up := (p-phi(n+b.near6[2*a]))/size, (phi(n+b.near6[2*a+1])-p)/size
			if p > 0 {
				down, up = max(down, 0), min(up, 0)
			} else {
				down, up = min(down, 0), max(up, 0)
			}
			slope += max(down*down, up*up)
		}
		g := float32(math.Sqrt(float64(slope)))
		q := p / size
		step := q / float32(math.Sqrt(float64(q*q+slope)))
		v := min(p, p-size*step*(g-1)) + back
		if v < width && v > -width {
			b.Values[n], active[n] = v, true
		}
	}
	return active
}
