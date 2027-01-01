// Package scenehollow tells how far the other pieces of a model shelter a point of one of them. A piece's own field knows nothing of its neighbours, so it cannot see the gap between two feathers, a plate and the one it overlaps, or a strap and what it lies on, where dirt, patina and moss settle first.
package scenehollow

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Tri is one triangle of the model and the piece it belongs to, its corners anticlockwise seen from outside.
type Tri struct {
	V     [3][3]float64
	Piece int32
}

// Model is a whole model, ready to answer how sheltered its points lie.
type Model struct {
	tris []Tri
	tree *raytree.Tree
}

// New is the model of tris.
func New(tris []Tri) *Model {
	ids := make([]int, len(tris))
	for i := range ids {
		ids[i] = i
	}
	return &Model{tris: tris, tree: raytree.Build(ids, func(id int) (a, b, c [3]float64) { v := &tris[id].V; return v[0], v[1], v[2] })}
}

// Near is a model as seen from points that other pieces shelter within a reach.
type Near struct {
	m     *Model
	reach float64
	// Cells as wide as reach or wider hold the one piece that lies within reach of them, or none or several.
	lo   [3]float64
	cell float64
	n    [3]int
	who  []int32
}

const (
	nobody  = -1
	several = -2
	// mostCells bounds a side of the grid of cells.
	mostCells = 96
)

// Within is the model for a reach in metres, which must be positive.
func (m *Model) Within(reach float64) *Near {
	n := &Near{m: m, reach: reach}
	if m.tree.Empty() {
		return n
	}
	lo, hi := m.tree.Bounds()
	n.lo = lo
	n.cell = max(reach, hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	n.cell = max(reach, n.cell/mostCells)
	for k := range 3 {
		n.n[k] = int((hi[k]-lo[k])/n.cell) + 1
	}
	n.who = make([]int32, n.n[0]*n.n[1]*n.n[2])
	for i := range n.who {
		n.who[i] = nobody
	}
	for i := range m.tris {
		t := &m.tris[i]
		var from, to [3]int
		for k := range 3 {
			a, b := min(t.V[0][k], t.V[1][k], t.V[2][k])-reach, max(t.V[0][k], t.V[1][k], t.V[2][k])+reach
			from[k], to[k] = n.slab(k, a), n.slab(k, b)
		}
		for z := from[2]; z <= to[2]; z++ {
			for y := from[1]; y <= to[1]; y++ {
				row := n.who[(z*n.n[1]+y)*n.n[0]:]
				for x := from[0]; x <= to[0]; x++ {
					switch row[x] {
					case nobody:
						row[x] = t.Piece
					case t.Piece:
					default:
						row[x] = several
					}
				}
			}
		}
	}
	return n
}

// slab is the cell along axis k that v lies in, the outermost one for what lies outside.
func (n *Near) slab(k int, v float64) int {
	return min(n.n[k]-1, max(0, int((v-n.lo[k])/n.cell)))
}

// Alone reports whether no other piece than the given one lies within reach of p, for a small part of the work of Open.
func (n *Near) Alone(p [3]float64, piece int32) bool {
	if n.who == nil {
		return true
	}
	w := n.who[(n.slab(2, p[2])*n.n[1]+n.slab(1, p[1]))*n.n[0]+n.slab(0, p[0])]
	return w == nobody || w == piece
}

// glance are the directions a look starts with: most points lie in the open or covered, and those show it. The ones along the surface come first, since they are the first to meet the foot of a neighbour; the upright ones find what lies over the point.
var glance = [...]int{23, 22, 21, 20, 19, 18, 1, 5, 9}

// sky are directions spread evenly over the cosine-weighted half space above +Z, those of glance first. Every point looks along the same ones: a pattern of its own for each would leave grain in the coat's outline.
var sky = func() (d [24][3]float64) {
	order := glance[:]
	for i := range d {
		if !slices.Contains(glance[:], i) {
			order = append(order, i)
		}
	}
	for k, i := range order {
		r := math.Sqrt((float64(i) + 0.5) / float64(len(d)))
		sin, cos := math.Sincos(float64(i) * math.Pi * (3 - math.Sqrt(5)))
		d[k] = [3]float64{r * cos, r * sin, math.Sqrt(1 - r*r)}
	}
	return d
}()

// Open is how open to the sky the other pieces leave p on the given piece, whose unit normal there is normal: 1 in the open and 0 where another piece lies right on it. What is farther away shelters less, and nothing beyond the reach does. At the foot of a wall, which hides half the sky, it is near 0 as well, as the occlusion of a sculpt's own field is there, so a coat settles alike where a wall is grown from the floor and where it stands on it.
func (n *Near) Open(p, normal [3]float64, piece int32) float64 {
	if n.Alone(p, piece) {
		return 1
	}
	u, v := scenesculpt.OrthoBasis(normal)
	other := func(id int) bool { return n.m.tris[id].Piece != piece }
	shut := 0.0
	for i := range sky {
		if i == len(glance) && (shut == 0 || shut > 0.85*float64(len(glance))) {
			shut *= float64(len(sky)) / float64(len(glance))
			break
		}
		s := &sky[i]
		d := [3]float64{s[0]*u[0] + s[1]*v[0] + s[2]*normal[0], s[0]*u[1] + s[1]*v[1] + s[2]*normal[1], s[0]*u[2] + s[1]*v[2] + s[2]*normal[2]}
		hit, ok := n.m.tree.ClosestOf(p, d, 0, n.reach, other)
		if !ok {
			continue
		}
		if n.m.tris[hit.ID].faces(d) {
			hit.T = 0
		}
		shut += 1 - hit.T/n.reach
	}
	open := 1 - shut/float64(len(sky))
	return open * open * open
}

// faces reports whether the triangle looks the way d goes, as it does to a ray that leaves the piece it belongs to.
func (t *Tri) faces(d [3]float64) bool {
	var a, b [3]float64
	for k := range 3 {
		a[k], b[k] = t.V[1][k]-t.V[0][k], t.V[2][k]-t.V[0][k]
	}
	return d[0]*(a[1]*b[2]-a[2]*b[1])+d[1]*(a[2]*b[0]-a[0]*b[2])+d[2]*(a[0]*b[1]-a[1]*b[0]) > 0
}
