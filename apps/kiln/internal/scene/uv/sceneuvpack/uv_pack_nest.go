package sceneuvpack

import (
	"cmp"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// nestCells bounds the cells along a side of the grid charts are nested on.
	nestCells = 512
	// nestMaxCharts bounds the charts nested: thousands of small ones fill their rectangles about as well.
	nestMaxCharts = 2048
	// nestRounds is how often the density is halved in on.
	nestRounds = 7
	// nestShuffles is how many changed orders are tried of up to 20 charts, fewer of more, at each of nestSteps.
	nestShuffles = 32
)

// nestSteps are how many times as densely as before changed orders have to pack.
var nestSteps = [...]float64{1.03, 1.01}

// nestShape is a chart's outline on the grid, one way round: the runs of cells its triangles touch in each row.
type nestShape struct {
	w, h int
	runs []nestRun
	// short is how far from the lower left of its cells the chart starts, in cells: nothing unless it is turned, when what it leaves of the upper right ones comes to lie there.
	short [2]float64
}

type nestRun struct{ row, from, to int }

// nestGrid is the occupied cells of the atlas. near[k] marks, for each row, the cells with an occupied one among them and the 2^k-1 after them.
type nestGrid struct {
	n, words int
	near     [][]uint64
}

func (g *nestGrid) row(k, y int) []uint64 { return g.near[k][y*g.words : (y+1)*g.words] }

// nestCharts packs the charts of meshes by their outlines rather than their rectangles, so that they fill one another's corners and holes, as densely as it can above the density atLeast. It reports false when it finds nothing denser.
func nestCharts(meshes []*render3d.Mesh, charts []UvPackChart, atLeast, total float64, size, margin int, allowRotate bool) (float64, []uvPlacement, bool) {
	if len(charts) > nestMaxCharts {
		return 0, nil, false
	}
	cell := (size + nestCells - 1) / nestCells
	n := (size - 2*margin) / cell
	if n < 8 {
		return 0, nil, false
	}
	tris := nestTriangles(meshes, charts)
	var orders [2][]int
	at := func(d float64) [][]nestShape { return outlines(charts, tris, d/float64(cell), allowRotate) }
	lo, hi := atLeast, float64(n*cell)/math.Sqrt(total)
	var best []uvPlacement
	for range nestRounds {
		mid := (lo + hi) / 2
		shapes := at(mid)
		if orders[0] == nil {
			orders = [2][]int{nestOrder(shapes, false), nestOrder(shapes, true)}
		}
		fits := false
		for way := 0; way < 4 && !fits; way++ {
			if pl, ok := nestInOrder(shapes, orders[way>>1], cell, n, margin, way&1 != 0); ok {
				lo, best, fits = mid, pl, true
			}
		}
		if !fits {
			hi = mid
		}
	}
	// A few large charts leave gaps that a chance change of their order often closes; many small ones fill them anyway.
	r := rand.New(rand.NewPCG(uint64(len(charts)), 1))
	order := make([]int, len(charts))
	for _, step := range nestSteps {
		shapes := at(lo * step)
		for try := range min(nestShuffles, 20*nestShuffles/len(charts)) {
			copy(order, orders[try>>1&1])
			for range 1 + r.IntN(4) {
				a := r.IntN(len(order))
				b := min(a+1+r.IntN(4), len(order)-1)
				order[a], order[b] = order[b], order[a]
			}
			if pl, ok := nestInOrder(shapes, order, cell, n, margin, try&1 != 0); ok {
				lo, best = lo*step, pl
				shapes = at(lo * step)
			}
		}
	}
	return lo, best, best != nil
}

// nestTriangles lists each chart's triangles as numbers of its points.
func nestTriangles(meshes []*render3d.Mesh, charts []UvPackChart) [][][3]int32 {
	type place struct{ chart, point int32 }
	of := make([][]place, len(meshes))
	for m := range meshes {
		of[m] = make([]place, len(meshes[m].Positions))
		for v := range of[m] {
			of[m][v].chart = -1
		}
	}
	for c := range charts {
		for k, v := range charts[c].Verts {
			of[charts[c].partOf(k)][v] = place{int32(c), int32(k)}
		}
	}
	out := make([][][3]int32, len(charts))
	for m, mesh := range meshes {
		for t := 0; t+2 < len(mesh.Indices); t += 3 {
			a, b, c := of[m][mesh.Indices[t]], of[m][mesh.Indices[t+1]], of[m][mesh.Indices[t+2]]
			if a.chart >= 0 && a.chart == b.chart && a.chart == c.chart {
				out[a.chart] = append(out[a.chart], [3]int32{a.point, b.point, c.point})
			}
		}
	}
	return out
}

// outlines is every chart's outline at scale cells to the metre, each way round it may lie.
func outlines(charts []UvPackChart, tris [][][3]int32, scale float64, allowRotate bool) [][]nestShape {
	turns := 1
	if allowRotate {
		turns = 4
	}
	shapes := make([][]nestShape, len(charts))
	var wg sync.WaitGroup
	const chunk = 16
	for c := 0; c < len(charts); c += chunk {
		wg.Go(func() {
			for i := c; i < min(c+chunk, len(charts)); i++ {
				s := outline(&charts[i], tris[i], scale)
				shapes[i] = append(shapes[i], s)
				left := [2]float64{float64(s.w) - charts[i].W*scale, float64(s.h) - charts[i].H*scale}
				for t := 1; t < turns; t++ {
					shapes[i] = append(shapes[i], s.turned(t, left))
				}
			}
		})
	}
	wg.Wait()
	return shapes
}

// nestOrder is the charts by their longer side, or by their area when largest is set.
func nestOrder(shapes [][]nestShape, largest bool) []int {
	order := make([]int, len(shapes))
	area := make([]int, len(shapes))
	for i := range order {
		order[i] = i
		for _, r := range shapes[i][0].runs {
			area[i] += r.to - r.from
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		x, y := &shapes[a][0], &shapes[b][0]
		byArea := cmp.Compare(area[b], area[a])
		if largest && byArea != 0 {
			return byArea
		}
		return cmp.Or(cmp.Compare(max(y.w, y.h), max(x.w, x.h)), cmp.Compare(min(y.w, y.h), min(x.w, x.h)))
	})
	return order
}

// nestInOrder places the charts on a grid of n by n cells in the order given, each as low as it goes and then as far left, the way round that ends lowest, or that starts lowest when lowStart is set. A placement's distance from the next chart is at least margin pixels.
func nestInOrder(shapes [][]nestShape, order []int, cell, n, margin int, lowStart bool) ([]uvPlacement, bool) {
	g := &nestGrid{n: n, words: (n + 63) / 64}
	for k := 0; 1<<k <= n; k++ {
		g.near = append(g.near, make([]uint64, g.words*n))
	}
	out := make([]uvPlacement, len(shapes))
	grow := (margin + cell - 1) / cell
	type spot struct{ x, y int }
	var wg sync.WaitGroup
	for _, i := range order {
		found := make([]spot, len(shapes[i]))
		seek := func(t int) { found[t].x, found[t].y = g.lowest(&shapes[i][t]) }
		for t := range found {
			if len(shapes[i][0].runs) > 32 {
				wg.Go(func() { seek(t) })
			} else {
				seek(t)
			}
		}
		wg.Wait()
		best, bestAt := -1, [2]int{}
		for t, f := range found {
			if f.x < 0 {
				continue
			}
			at := [2]int{f.y + shapes[i][t].h, f.y}
			if lowStart {
				at[0], at[1] = at[1], at[0]
			}
			if best < 0 || at[0] < bestAt[0] || at[0] == bestAt[0] && at[1] < bestAt[1] {
				best, bestAt = t, at
			}
		}
		if best < 0 {
			return nil, false
		}
		f := found[best]
		g.fill(&shapes[i][best], f.x, f.y, grow)
		short := shapes[i][best].short
		out[i] = uvPlacement{x: float64(margin) + (float64(f.x)+short[0])*float64(cell), y: float64(margin) + (float64(f.y)+short[1])*float64(cell), turned: best&1 != 0, half: best&2 != 0}
	}
	return out, true
}

// turnedPoint is where point p of a w by h chart comes to lie when the chart is turned a quarter round, a half, or both.
func turnedPoint(p [2]float64, w, h float64, quarter, half bool) (x, y float64) {
	x, y = p[0], p[1]
	if quarter {
		x, y, w, h = h-y, x, h, w
	}
	if half {
		x, y = w-x, h-y
	}
	return x, y
}

// outline is the cells chart c touches at scale cells to the metre.
func outline(c *UvPackChart, tris [][3]int32, scale float64) nestShape {
	pts := make([][2]float64, len(c.Pts))
	s := nestShape{w: 1, h: 1}
	for i, p := range c.Pts {
		pts[i] = [2]float64{max(p[0]*scale, 0), max(p[1]*scale, 0)}
		s.w, s.h = max(s.w, int(pts[i][0])+1), max(s.h, int(pts[i][1])+1)
	}
	words := (s.w + 63) / 64
	rows := make([]uint64, words*s.h)
	for _, t := range tris {
		a, b, c := pts[t[0]], pts[t[1]], pts[t[2]]
		for y := int(min(a[1], b[1], c[1])); y <= int(max(a[1], b[1], c[1])); y++ {
			// The part of each side within the row bounds the triangle's cells there.
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, e := range [3][2][2]float64{{a, b}, {b, c}, {c, a}} {
				p, q := e[0], e[1]
				if p[1] > q[1] {
					p, q = q, p
				}
				if q[1] < float64(y) || p[1] > float64(y+1) {
					continue
				}
				x0, x1 := p[0], q[0]
				if d := q[1] - p[1]; d > 0 {
					if p[1] < float64(y) {
						x0 = p[0] + (q[0]-p[0])*(float64(y)-p[1])/d
					}
					if q[1] > float64(y+1) {
						x1 = p[0] + (q[0]-p[0])*(float64(y+1)-p[1])/d
					}
				}
				lo, hi = min(lo, x0, x1), max(hi, x0, x1)
			}
			if lo <= hi {
				setBits(rows[y*words:(y+1)*words], max(int(lo), 0), min(int(hi)+1, s.w))
			}
		}
	}
	s.trace(rows, words)
	return s
}

// trace sets the runs of s from its cells, a bit each in rows of words.
func (s *nestShape) trace(rows []uint64, words int) {
	for y := range s.h {
		row := rows[y*words : (y+1)*words]
		for x := 0; x < s.w; {
			x = nextBit(row, x, s.w, true)
			if x >= s.w {
				break
			}
			end := nextBit(row, x, s.w, false)
			s.runs = append(s.runs, nestRun{y, x, end})
			x = end
		}
	}
	if len(s.runs) == 0 {
		s.runs = []nestRun{{0, 0, s.w}}
	}
	// The longest runs are the likeliest to be in the way, so they are tried first.
	slices.SortStableFunc(s.runs, func(a, b nestRun) int { return (b.to - b.from) - (a.to - a.from) })
}

// turned is s turned as turnedPoint turns points: a quarter for bit 0 of turn, then a half for bit 1. Left is what the chart leaves of its cells at the right and the top.
func (s *nestShape) turned(turn int, left [2]float64) nestShape {
	out := nestShape{w: s.w, h: s.h, short: left}
	switch turn {
	case 1:
		out.w, out.h, out.short = s.h, s.w, [2]float64{left[1], 0}
	case 3:
		out.w, out.h, out.short = s.h, s.w, [2]float64{0, left[0]}
	}
	words := (out.w + 63) / 64
	rows := make([]uint64, words*out.h)
	for _, r := range s.runs {
		if turn&1 == 0 {
			setBits(rows[(s.h-1-r.row)*words:(s.h-r.row)*words], s.w-r.to, s.w-r.from)
			continue
		}
		x := s.h - 1 - r.row
		if turn&2 != 0 {
			x = r.row
		}
		for i := r.from; i < r.to; i++ {
			y := i
			if turn&2 != 0 {
				y = s.w - 1 - i
			}
			rows[y*words+x>>6] |= 1 << (x & 63)
		}
	}
	out.trace(rows, words)
	return out
}

func setBits(row []uint64, from, to int) {
	for from < to {
		w := from >> 6
		end := min(to, (w+1)<<6)
		row[w] |= ^uint64(0) >> (64 - (end - from)) << (from & 63)
		from = end
	}
}

// nextBit is the first cell of row from x on that is set, or clear, and n when there is none.
func nextBit(row []uint64, x, n int, set bool) int {
	for x < n {
		v := row[x>>6]
		if !set {
			v = ^v
		}
		if v >>= x & 63; v != 0 {
			return min(x+bits.TrailingZeros64(v), n)
		}
		x = (x>>6 + 1) << 6
	}
	return n
}

// lowest is the lowest place s fits, the leftmost there, and -1 when there is none.
func (g *nestGrid) lowest(s *nestShape) (int, int) {
	if s.w > g.n {
		return -1, -1
	}
	taken := make([]uint64, g.words)
	for y := 0; y+s.h <= g.n; y++ {
		clear(taken)
		// Starts too far right for the shape's width are taken from the first.
		setBits(taken, g.n-s.w+1, g.words<<6)
		full := false
		for i := 0; i < len(s.runs) && !full; i++ {
			r := &s.runs[i]
			k := bits.Len(uint(r.to-r.from)) - 1
			near := g.row(k, y+r.row)
			full = orShifted(taken, near, r.from)
			if last := r.to - 1<<k; last > r.from && !full {
				full = orShifted(taken, near, last)
			}
		}
		if !full {
			if x := nextBit(taken, 0, g.n, false); x < g.n {
				return x, y
			}
		}
	}
	return -1, -1
}

// orShifted adds row moved down by n cells to taken and reports whether every cell is taken.
func orShifted(taken, row []uint64, n int) bool {
	skip, bit := n>>6, n&63
	all := ^uint64(0)
	for w := range taken {
		if w+skip < len(row) {
			v := row[w+skip] >> bit
			if bit > 0 && w+skip+1 < len(row) {
				v |= row[w+skip+1] << (64 - bit)
			}
			taken[w] |= v
		}
		all &= taken[w]
	}
	return all == ^uint64(0)
}

// fill marks the cells of s at (x, y) and those up to grow cells around them taken.
func (g *nestGrid) fill(s *nestShape, x, y, grow int) {
	lo, hi := g.n, 0
	for _, r := range s.runs {
		for at := max(y+r.row-grow, 0); at <= min(y+r.row+grow, g.n-1); at++ {
			setBits(g.row(0, at), max(x+r.from-grow, 0), min(x+r.to+grow, g.n))
			lo, hi = min(lo, at), max(hi, at+1)
		}
	}
	for at := lo; at < hi; at++ {
		for k := 1; k < len(g.near); k++ {
			near := g.row(k, at)
			copy(near, g.row(k-1, at))
			orShifted(near, g.row(k-1, at), 1<<(k-1))
		}
	}
}
