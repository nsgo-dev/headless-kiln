// Package scenevoxel rebuilds a triangle soup as a closed surface of quads on a grid of voxels. It needs no distances: every line of the grid is intersected with the triangles, which gives both the exact points where the surface crosses the edges of the cells and, by counting the crossings along a line, which voxels are inside, so the work and the memory grow with the surface rather than with the volume. Inside is where the winding number of the surface is at least a half either way, the same on open, self-crossing and nested input as an evaluation of the generalized winding number at every voxel would find: an open surface is closed by cones over its open edges, counted with the rest, and the winding number of the cones, few and seldom near a half, is taken off again.
package scenevoxel

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

type vec3 = [3]float64

const (
	// maxVoxels bounds the voxels of a grid, of which each takes about two and a half bits.
	maxVoxels = 1 << 32
	// maxCrossings bounds the crossings of the triangles with the lines along one axis.
	maxCrossings = 1 << 30
	// nudge is how far, in voxels and scaled per axis, the grid is moved off the middle of the input, so that vertices and edges at round coordinates do not lie on its lines. It is below the precision of the positions written.
	nudge = 1e-6
)

// ErrEmpty is what Remesh returns when no voxel is inside the surface.
var ErrEmpty = errors.New("no voxel lies inside the surface; use smaller voxels")

// grid is the lattice of voxels around the input. Positions in it are in voxels from its first one.
type grid struct {
	voxel  float64
	origin vec3
	n      [3]int
	// words is the length of a row of bits along x.
	words int
}

// newGrid lays voxels over the box lo..hi so that a side that is a whole number of voxels long has its ends halfway between two voxels, with one or two voxels outside beyond them.
func newGrid(lo, hi vec3, voxel float64) (*grid, error) {
	g := &grid{voxel: voxel}
	total := 1.0
	for a := range 3 {
		cells := math.Max(1, math.Ceil((hi[a]-lo[a])/voxel-1e-6))
		total *= cells + 4
		if !(total <= maxVoxels) {
			return nil, fmt.Errorf("a grid of voxels %.4g wide around %.4g x %.4g x %.4g has more than %d voxels; use larger voxels", voxel, hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], maxVoxels)
		}
		g.n[a] = int(cells) + 4
		g.origin[a] = (lo[a]+hi[a])/2 - (float64(g.n[a]-1)/2+nudge*[3]float64{0.61, 0.83, 0.47}[a])*voxel
	}
	g.words = (g.n[0] + 63) / 64
	return g, nil
}

func (g *grid) toGrid(p vec3) vec3 {
	return vec3{(p[0] - g.origin[0]) / g.voxel, (p[1] - g.origin[1]) / g.voxel, (p[2] - g.origin[2]) / g.voxel}
}

func (g *grid) toWorld(p vec3) vec3 {
	return vec3{g.origin[0] + p[0]*g.voxel, g.origin[1] + p[1]*g.voxel, g.origin[2] + p[2]*g.voxel}
}

// crossing is where a triangle meets a grid line: at along the line, and tri the triangle, complemented when the line leaves the solid there.
type crossing struct {
	at   float64
	tri  int32
	line int32
}

// step is what the crossing adds to the winding number along its line.
func (c crossing) step() int {
	if c.tri < 0 {
		return -1
	}
	return 1
}

func (c crossing) triangle() int32 {
	if c.tri < 0 {
		return ^c.tri
	}
	return c.tri
}

// lines are the crossings of the grid's lines along one axis, those of line l at start[l]:start[l+1] in order along it.
type lines struct {
	start []int32
	at    []crossing
}

func (l *lines) line(n int) []crossing { return l.at[l.start[n]:l.start[n+1]] }

// lineAxes are the two axes across a line's: line l along axis a runs at u = l%n[u], w = l/n[u].
func lineAxes(axis int) (u, w int) { return (axis + 1) % 3, (axis + 2) % 3 }

// cast intersects every line along axis with the triangles, given in grid coordinates.
func (g *grid) cast(tris [][3]vec3, axis int) (*lines, error) {
	u, w := lineAxes(axis)
	const chunk = 4096
	parts := make([][]crossing, (len(tris)+chunk-1)/chunk)
	var total atomic.Int64
	parallel(len(parts), func(c int) {
		if total.Load() > maxCrossings {
			return
		}
		var out []crossing
		for t := c * chunk; t < min((c+1)*chunk, len(tris)); t++ {
			out = g.castTriangle(&tris[t], int32(t), axis, u, w, out)
		}
		parts[c] = out
		total.Add(int64(len(out)))
	})
	if total.Load() > maxCrossings {
		return nil, fmt.Errorf("the surface crosses the grid's lines more than %d times; use larger voxels", maxCrossings)
	}
	// Counting the crossings of each line places them in the order of the triangles, whatever the goroutines did.
	l := &lines{start: make([]int32, g.n[u]*g.n[w]+1), at: make([]crossing, total.Load())}
	for _, p := range parts {
		for i := range p {
			l.start[p[i].line+1]++
		}
	}
	for i := 1; i < len(l.start); i++ {
		l.start[i] += l.start[i-1]
	}
	fill := slices.Clone(l.start)
	for i, p := range parts {
		for _, x := range p {
			l.at[fill[x.line]] = x
			fill[x.line]++
		}
		parts[i] = nil
	}
	parallel(g.n[w], func(row int) {
		for n := row * g.n[u]; n < (row+1)*g.n[u]; n++ {
			slices.SortFunc(l.line(n), func(a, b crossing) int {
				switch {
				case a.at < b.at:
					return -1
				case a.at > b.at:
					return 1
				}
				return int(a.triangle()) - int(b.triangle())
			})
		}
	})
	return l, nil
}

// castTriangle appends the crossings of triangle t, number n, with the lines along axis. Seen along the axis the triangle is cut into rows, each running between two of its edges; where an edge crosses a row depends on the edge alone, not on the triangle or its direction, so the triangles around a vertex cover each line exactly once and the count along a line never misses a step.
func (g *grid) castTriangle(t *[3]vec3, n int32, axis, u, w int, out []crossing) []crossing {
	w0 := math.Ceil(min(t[0][w], t[1][w], t[2][w]))
	w1 := max(t[0][w], t[1][w], t[2][w])
	if w0 > w1 {
		return out
	}
	e1, e2 := sub3(t[1], t[0]), sub3(t[2], t[0])
	// The plane's slopes, from its normal. A triangle seen nearly edge on has slopes of no use, and keeps to its own extent.
	na, nu, nw := e1[u]*e2[w]-e1[w]*e2[u], e1[w]*e2[axis]-e1[axis]*e2[w], e1[axis]*e2[u]-e1[u]*e2[axis]
	lo, hi := min(t[0][axis], t[1][axis], t[2][axis]), max(t[0][axis], t[1][axis], t[2][axis])
	for row := w0; row <= w1; row++ {
		var at [2]float64
		var up [2]bool
		k := 0
		for e := range 3 {
			a, b := &t[e], &t[(e+1)%3]
			if (a[w] <= row) == (b[w] <= row) {
				continue
			}
			rising := a[w] <= row
			if !rising {
				a, b = b, a
			}
			at[k], up[k] = a[u]+(b[u]-a[u])*((row-a[w])/(b[w]-a[w])), rising
			k++
		}
		if k != 2 {
			continue
		}
		if at[0] > at[1] {
			at[0], at[1], up[0], up[1] = at[1], at[0], up[1], up[0]
		}
		// The triangle runs counterclockwise about the axis when its far edge rises: its outside is then ahead along the line, which leaves the solid.
		tri := n
		if up[1] {
			tri = ^n
		}
		for col := math.Ceil(at[0]); col < at[1]; col++ {
			p := lo
			if na != 0 {
				p = min(max(t[0][axis]-(nu*(col-t[0][u])+nw*(row-t[0][w]))/na, lo), hi)
			}
			out = append(out, crossing{at: p, tri: tri, line: int32(int(row)*g.n[u] + int(col))})
		}
	}
	return out
}

// keepChanges drops the crossings where the winding number stays zero or stays other than zero, those of the surfaces inside other solids.
func (l *lines) keepChanges() {
	n := int32(0)
	from := int32(0)
	for i := range len(l.start) - 1 {
		winding := 0
		to := l.start[i+1]
		for _, c := range l.at[from:to] {
			was := winding != 0
			winding += c.step()
			if was != (winding != 0) {
				l.at[n] = c
				n++
			}
		}
		from = to
		l.start[i+1] = n
	}
	l.at = l.at[:n]
}

// between is the crossing of line n between voxels i and i+1, the middle one of several, and false when there is none.
func (l *lines) between(n, i int) (crossing, bool) {
	c := l.line(n)
	at := float64(i)
	first := 0
	if len(c) > 16 {
		first, _ = slices.BinarySearchFunc(c, at, func(c crossing, at float64) int {
			if c.at < at {
				return -1
			}
			return 1
		})
	}
	for first < len(c) && c[first].at < at {
		first++
	}
	end := first
	for end < len(c) && c[end].at < at+1 {
		end++
	}
	if first == end {
		return crossing{}, false
	}
	return c[(first+end-1)/2], true
}

// parallel runs f(0) to f(n-1) on every processor.
func parallel(n int, f func(i int)) {
	workers := min(runtime.GOMAXPROCS(0), n)
	if workers <= 1 {
		for i := range n {
			f(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

func sub3(a, b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func add3(a, b vec3) vec3 { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func scale3(a vec3, s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }

func dot3(a, b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross3(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func unit3(a vec3) vec3 {
	if l := math.Sqrt(dot3(a, a)); l > 0 {
		return scale3(a, 1/l)
	}
	return vec3{}
}
