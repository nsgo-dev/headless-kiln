package scenevoxel

import (
	"math"
	"math/bits"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

// solid is which voxels are inside the surface, a bit each, in rows along x.
type solid struct {
	*grid
	bits []uint64
	// cut holds the inside voxels resolveFaces turned outside.
	cut map[[3]int]bool
}

func (s *solid) row(j, k int) []uint64 {
	n := (k*s.n[1] + j) * s.words
	return s.bits[n : n+s.words]
}

func (s *solid) inside(p [3]int) bool {
	return s.row(p[1], p[2])[p[0]>>6]>>(p[0]&63)&1 != 0
}

// setRange sets bits from up to but not to of row.
func setRange(row []uint64, from, to int) {
	for from < to {
		w := from >> 6
		end := min(to, (w+1)<<6)
		row[w] |= (^uint64(0) >> (64 - (end - from))) << (from & 63)
		from = end
	}
}

// fill marks the voxels between the crossings of each line along x where the winding number is not zero.
func (s *solid) fill(x *lines) {
	parallel(s.n[2], func(k int) {
		for j := range s.n[1] {
			row := s.row(j, k)
			winding, from := 0, 0
			for _, c := range x.line(k*s.n[1] + j) {
				// A voxel is past a crossing that lies strictly before it.
				at := int(math.Floor(c.at)) + 1
				if winding != 0 {
					setRange(row, from, at)
				}
				winding += c.step()
				from = at
			}
		}
	})
}

// caps closes an open surface: cones over its open edges, one apex for each set of edges that hang together, whose winding number about a point is what the closed surface has there over the open one.
type caps struct {
	tris    [][3]vec3
	winding *scenemesh.WindingBVH
}

// newCaps finds the edges of tris that are not used as often one way as the other, by position, and cones them. A closed surface has none, even one that crosses itself.
func newCaps(tris [][3]vec3) *caps {
	ids := make([]int32, 3*len(tris))
	points := weld(tris, ids)
	type use struct {
		a, b int32
		net  int32
	}
	uses := make([]use, 0, 3*len(tris))
	for t := range tris {
		for e := range 3 {
			a, b, net := ids[3*t+e], ids[3*t+(e+1)%3], int32(1)
			if a == b {
				continue
			}
			if a > b {
				a, b, net = b, a, -1
			}
			uses = append(uses, use{a, b, net})
		}
	}
	// The edges are grouped by their lower vertex, then by the other within each group.
	start := make([]int32, len(points)+1)
	for _, u := range uses {
		start[u.a+1]++
	}
	for i := range points {
		start[i+1] += start[i]
	}
	sorted := make([]use, len(uses))
	next := slices.Clone(start)
	for _, u := range uses {
		sorted[next[u.a]] = u
		next[u.a]++
	}
	var open []use
	for v := range points {
		group := sorted[start[v]:start[v+1]]
		slices.SortFunc(group, func(x, y use) int { return int(x.b) - int(y.b) })
		for i := 0; i < len(group); {
			u := group[i]
			for i++; i < len(group) && group[i].b == u.b; i++ {
				u.net += group[i].net
			}
			if u.net != 0 {
				open = append(open, u)
			}
		}
	}
	if len(open) == 0 {
		return nil
	}
	root := map[int32]int32{}
	find := func(v int32) int32 {
		for {
			p, ok := root[v]
			if !ok || p == v {
				return v
			}
			if g, ok := root[p]; ok {
				root[v] = g
			}
			v = p
		}
	}
	for _, u := range open {
		if a, b := find(u.a), find(u.b); a != b {
			root[max(a, b)] = min(a, b)
		}
	}
	// The apex of each set is the mean of its edges' ends.
	type sum struct {
		at vec3
		n  float64
	}
	apex := map[int32]sum{}
	for _, u := range open {
		r := find(u.a)
		m := apex[r]
		apex[r] = sum{add3(m.at, add3(points[u.a], points[u.b])), m.n + 2}
	}
	c := &caps{}
	for _, u := range open {
		m := apex[find(u.a)]
		a, b := points[u.a], points[u.b]
		if u.net < 0 {
			a, b = b, a
		}
		t := [3]vec3{b, a, scale3(m.at, 1/m.n)}
		for range max(u.net, -u.net) {
			c.tris = append(c.tris, t)
		}
	}
	c.winding = scenemesh.NewWindingBVH(scenecore8.NewSurfaceBVH(c.tris))
	return c
}

// weld numbers the corners of tris by position in ids and returns the positions.
func weld(tris [][3]vec3, ids []int32) []vec3 {
	size := 1 << bits.Len(uint(3*len(tris)))
	table := make([]int32, 2*size)
	mask := uint64(len(table) - 1)
	var points []vec3
	for t := range tris {
		for k, p := range tris[t] {
			h := uint64(0)
			for _, x := range p {
				// Adding zero makes the two zeros one.
				h = (h ^ math.Float64bits(x+0)) * 0x9e3779b97f4a7c15
				h ^= h >> 29
			}
			slot := h & mask
			for table[slot] != 0 && points[table[slot]-1] != p {
				slot = (slot + 1) & mask
			}
			if table[slot] == 0 {
				points = append(points, p)
				table[slot] = int32(len(points))
			}
			ids[3*t+k] = table[slot] - 1
		}
	}
	return points
}

// uncap marks the voxels where the winding number of the open surface alone is at least a half. That is the closed surface's, a whole number n known along each line of x, less the caps' w, so a voxel is inside unless n is the whole number nearest w. Away from the caps w changes slowly, and a box in which it stays between two halves is settled by its middle; the rest are halved, down to single voxels along the surface where w is a half, which is the one that closes the openings.
func (s *solid) uncap(x *lines, c *caps) {
	const block = 64
	blocks := [3]int{(s.n[0] + block - 1) / block, (s.n[1] + block - 1) / block, (s.n[2] + block - 1) / block}
	parallel(blocks[0]*blocks[1]*blocks[2], func(b int) {
		lo := [3]int{b % blocks[0] * block, b / blocks[0] % blocks[1] * block, b / (blocks[0] * blocks[1]) * block}
		s.uncapBox(x, c, lo, block)
	})
}

func (s *solid) uncapBox(x *lines, c *caps, lo [3]int, size int) {
	if lo[0] >= s.n[0] || lo[1] >= s.n[1] || lo[2] >= s.n[2] {
		return
	}
	half := float64(size-1) / 2
	mid := vec3{float64(lo[0]) + half, float64(lo[1]) + half, float64(lo[2]) + half}
	w, change := c.winding.EvalNear(mid, half*math.Sqrt(3))
	near := math.Round(w)
	if size > 1 && !(math.Abs(w-near)+change < 0.5) {
		h := size / 2
		for n := range 8 {
			s.uncapBox(x, c, [3]int{lo[0] + n&1*h, lo[1] + n>>1&1*h, lo[2] + n>>2&1*h}, h)
		}
		return
	}
	if near == 0 {
		// The voxels where n is not zero are marked already.
		return
	}
	outside := int(near)
	for k := lo[2]; k < min(lo[2]+size, s.n[2]); k++ {
		for j := lo[1]; j < min(lo[1]+size, s.n[1]); j++ {
			row := s.row(j, k)
			line := x.line(k*s.n[1] + j)
			n, winding := 0, 0
			for i := lo[0]; i < min(lo[0]+size, s.n[0]); i++ {
				for n < len(line) && line[n].at < float64(i) {
					winding += line[n].step()
					n++
				}
				if winding != outside {
					row[i>>6] |= 1 << (i & 63)
				} else {
					row[i>>6] &^= 1 << (i & 63)
				}
			}
		}
	}
}

// clip turns outside the voxels beyond the box around the input, which newGrid leaves two of at either end of each axis. The winding number of a surface whose triangles do not all face the same way can be over a half well outside it, up to the edge of the grid and past it.
func (s *solid) clip() {
	end := [3]int{s.n[0] - 2, s.n[1] - 2, s.n[2] - 2}
	parallel(s.n[2], func(k int) {
		for j := range s.n[1] {
			row := s.row(j, k)
			if j < 2 || j >= end[1] || k < 2 || k >= end[2] {
				clear(row)
				continue
			}
			row[0] &^= 3
			for i := end[0]; i < s.n[0]; i++ {
				row[i>>6] &^= 1 << (i & 63)
			}
		}
	})
}

// excess is how far the winding number of the open surface at voxel p, either way, is above a half.
func (s *solid) excess(x *lines, c *caps, p [3]int) float64 {
	n := 0
	for _, e := range x.line(p[2]*s.n[1] + p[1]) {
		if e.at < float64(p[0]) {
			n += e.step()
		}
	}
	return math.Abs(float64(n)-c.winding.Eval(vec3{float64(p[0]), float64(p[1]), float64(p[2])})) - 0.5
}

// resolveFaces turns outside one of the two inside voxels at opposite corners of a face of four where the surface would otherwise pass twice through the same pair of cells and have an edge with four faces: where both cells beside the face join the two within themselves. Only the faces about a voxel turned outside need another look: elsewhere it can part two voxels but not join them. All this changes is a bridge or a hole one voxel wide.
func (s *solid) resolveFaces() {
	// Each entry is a face, by its lowest voxel and the axis across it.
	type face struct {
		at   [3]int
		axis int
	}
	found := make([][]face, s.n[2]-1)
	parallel(len(found), func(k int) {
		for j := range s.n[1] - 1 {
			rows := [4][]uint64{s.row(j, k), s.row(j+1, k), s.row(j, k+1), s.row(j+1, k+1)}
			for w := range s.words {
				var a, b [4]uint64
				for n, r := range rows {
					a[n] = r[w]
					b[n] = shifted(r, w)
				}
				for axis, f := range [3][4]uint64{{a[0], a[1], a[2], a[3]}, {a[0], b[0], a[2], b[2]}, {a[0], b[0], a[1], b[1]}} {
					for m := f[0]&f[3]&^f[1]&^f[2] | f[1]&f[2]&^f[0]&^f[3]; m != 0; m &= m - 1 {
						found[k] = append(found[k], face{[3]int{w<<6 + bits.TrailingZeros64(m), j, k}, axis})
					}
				}
			}
		}
	})
	queue := slices.Concat(found...)
	for len(queue) > 0 {
		f := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		u, w := lineAxes(f.axis)
		var p [4][3]int
		var in [4]bool
		for n := range p {
			p[n] = f.at
			p[n][u] += n & 1
			p[n][w] += n >> 1
			in[n] = s.inside(p[n])
		}
		if in[0] != in[3] || in[1] != in[2] || in[0] == in[1] {
			continue
		}
		first, last := 0, 3
		if in[1] {
			first, last = 1, 2
		}
		joined := func(cell [3]int, side int) bool {
			label := &sheets[s.mask(cell)].label
			corner := func(n int) int { return n&1<<u | n>>1<<w | side<<f.axis }
			return label[corner(first)] == label[corner(last)]
		}
		below := f.at
		below[f.axis]--
		if !joined(f.at, 0) || !joined(below, 1) {
			continue
		}
		// The voxel with fewer neighbours inside goes, the later one when they have as many.
		cut := p[last]
		if s.neighbours(p[first]) < s.neighbours(p[last]) {
			cut = p[first]
		}
		s.row(cut[1], cut[2])[cut[0]>>6] &^= 1 << (cut[0] & 63)
		if s.cut == nil {
			s.cut = map[[3]int]bool{}
		}
		s.cut[cut] = true
		for axis := range 3 {
			u, w := lineAxes(axis)
			for n := range 4 {
				at := cut
				at[u] -= n & 1
				at[w] -= n >> 1
				queue = append(queue, face{at, axis})
			}
		}
	}
}

// neighbours counts the inside voxels among the six beside p.
func (s *solid) neighbours(p [3]int) int {
	n := 0
	for a := range 3 {
		for _, d := range [2]int{-1, 1} {
			q := p
			q[a] += d
			if s.inside(q) {
				n++
			}
		}
	}
	return n
}

// shifted is word w of row with each bit moved down one, so that a bit tells of the next voxel.
func shifted(row []uint64, w int) uint64 {
	v := row[w] >> 1
	if w+1 < len(row) {
		v |= row[w+1] << 63
	}
	return v
}
