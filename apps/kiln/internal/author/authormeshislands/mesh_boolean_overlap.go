package authormeshislands

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// booleanTouchDepth is how far, as a fraction of a model's diagonal, two of its parts may reach into each other and still count as only touching: extractBooleanInput rounds positions to about a millionth of the diagonal, so faces that lie on one another in the model can cross by that much.
const booleanTouchDepth = 1e-5

// overlapper finds which parts of a model share volume and joins those that do.
type overlapper struct {
	parts []*cadcore.PolyMesh
	boxes []cadcore.BBox
	bvhs  []*cadcore.TriBVH
	// depth is the thickness of what two parts share up to which they only touch.
	depth float64
}

func newOverlapper(parts []*cadcore.PolyMesh, depth float64) *overlapper {
	o := &overlapper{parts: parts, boxes: make([]cadcore.BBox, len(parts)), bvhs: make([]*cadcore.TriBVH, len(parts)), depth: depth}
	for i, m := range parts {
		o.boxes[i] = m.Bounds()
	}
	return o
}

// partsOverlap returns the pairs of parts that share volume, each with the lower index first, in order.
func partsOverlap(parts []*cadcore.PolyMesh, depth float64) [][2]int {
	if len(parts) < 2 {
		return nil
	}
	o := newOverlapper(parts, depth)
	byX := make([]int, len(parts))
	for i := range byX {
		byX[i] = i
	}
	slices.SortFunc(byX, func(i, j int) int {
		return cmp.Or(cmp.Compare(o.boxes[i].Min.X, o.boxes[j].Min.X), cmp.Compare(i, j))
	})
	var pairs [][2]int
	for n, i := range byX {
		for _, j := range byX[n+1:] {
			if o.boxes[j].Min.X >= o.boxes[i].Max.X-depth {
				break
			}
			if o.overlap(min(i, j), max(i, j)) {
				pairs = append(pairs, [2]int{min(i, j), max(i, j)})
			}
		}
	}
	slices.SortFunc(pairs, func(a, b [2]int) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	return pairs
}

// overlap reports whether parts i and j share more volume than parts that touch do.
func (o *overlapper) overlap(i, j int) bool {
	if !cadcore.BoxesOverlap(o.boxes[i], o.boxes[j], -o.depth) {
		return false
	}
	// A corner or the middle of an edge of one well inside the other settles it without a boolean, which most parts pushed into each other have.
	if o.reaches(i, j) || o.reaches(j, i) {
		return true
	}
	// Faces that coincide or nearly do can leave no closed intersection. What the parts share when one is moved a hair, by less than they may reach into each other and still only touch, says as much.
	for corner := -1; corner < 8; corner++ {
		b := o.parts[j]
		if corner >= 0 {
			b = nudged(b, corner, o.depth)
		}
		if volume, area, ok := sharedVolume(o.parts[i], b); ok {
			return 2*volume > o.depth*area
		}
	}
	return true
}

// sharedVolume returns the volume a and b share and the surface area of that, or of the box it lies in where their intersection cannot be computed but what one leaves of the other can.
func sharedVolume(a, b *cadcore.PolyMesh) (volume, area float64, ok bool) {
	empty := (*cadcore.EmptyBooleanError)(nil)
	shared, err := cadcore.Boolean(a, b, cadcore.BoolIntersect)
	if err == nil {
		t := shared.CheckTopology()
		return t.Volume, t.SurfaceArea, true
	}
	if errors.As(err, &empty) {
		return 0, 0, true
	}
	p, q := a.Bounds(), b.Bounds()
	sz := cadcore.Vec3{X: min(p.Max.X, q.Max.X) - max(p.Min.X, q.Min.X), Y: min(p.Max.Y, q.Max.Y) - max(p.Min.Y, q.Min.Y), Z: min(p.Max.Z, q.Max.Z) - max(p.Min.Z, q.Min.Z)}
	area = 2 * (sz.X*sz.Y + sz.Y*sz.Z + sz.Z*sz.X)
	for _, m := range [2][2]*cadcore.PolyMesh{{a, b}, {b, a}} {
		rest, err := cadcore.Boolean(m[0], m[1], cadcore.BoolSubtract)
		if err == nil {
			return m[0].CheckTopology().Volume - rest.CheckTopology().Volume, area, true
		}
		if errors.As(err, &empty) {
			return m[0].CheckTopology().Volume, area, true
		}
	}
	return 0, 0, false
}

// nudged returns m moved by d towards one of the eight corners of a box around it, along no direction that faces of a model tend to have.
func nudged(m *cadcore.PolyMesh, corner int, d float64) *cadcore.PolyMesh {
	v := cadcore.Vec3{X: 0.31 * d, Y: 0.57 * d, Z: 0.76 * d}
	if corner&1 != 0 {
		v.X = -v.X
	}
	if corner&2 == 0 {
		v.Y = -v.Y
	}
	if corner&4 != 0 {
		v.Z = -v.Z
	}
	m = m.Clone()
	m.Transform(cadcore.Mat4Translate(v))
	return m
}

// reaches reports whether one of some hundred corners and middles of edges of part i, spread over it, lies deeper than o.depth inside part j. A false answer settles nothing.
func (o *overlapper) reaches(i, j int) bool {
	m, box, d := o.parts[i], o.boxes[j], o.depth
	deep := func(p cadcore.Vec3) bool {
		if p.X < box.Min.X+d || p.X > box.Max.X-d || p.Y < box.Min.Y+d || p.Y > box.Max.Y-d || p.Z < box.Min.Z+d || p.Z > box.Max.Z-d {
			return false
		}
		if o.bvhs[j] == nil {
			o.bvhs[j] = cadcore.BuildMeshBVH(o.parts[j])
		}
		for _, s := range [7]cadcore.Vec3{{}, {X: d}, {X: -d}, {Y: d}, {Y: -d}, {Z: d}, {Z: -d}} {
			if !o.bvhs[j].Inside(p.Add(s)) {
				return false
			}
		}
		return true
	}
	for k := 0; k < len(m.Faces); k += 1 + len(m.Faces)/64 {
		vs := m.Faces[k].Verts
		for c := 0; c < len(vs); c += 1 + len(vs)/64 {
			a, b := m.Verts[vs[c]], m.Verts[vs[(c+1)%len(vs)]]
			if deep(a) || deep(a.Add(b).Scale(0.5)) {
				return true
			}
		}
	}
	return false
}

// uniteOverlapping joins the parts that share volume, as pairs from partsOverlap has them, into one solid each and returns the solids, every one where its first part was, with the parts that share none as they are. Two parts whose union would be no clean solid, such as one that meets itself along an edge, come out side by side instead, without what they share in the second. A part neither can be done with as it lies, because its faces and edges fall on those of another, is moved by depth, as far as parts may reach into each other and still only touch. Where solids still overlap after that, the parts are joined anew in another order. left is how many pairs of solids overlap in the best of them.
func uniteOverlapping(parts []*cadcore.PolyMesh, pairs [][2]int, depth float64) (solids []*cadcore.PolyMesh, left int) {
	if len(pairs) == 0 {
		return parts, 0
	}
	beside := make([][]int, len(parts))
	for _, p := range pairs {
		beside[p[0]] = append(beside[p[0]], p[1])
		beside[p[1]] = append(beside[p[1]], p[0])
	}
	centres := make([]cadcore.Vec3, len(parts))
	for i, m := range parts {
		centres[i] = m.Bounds().Center()
	}
	// A solid is made of parts, and apart lists the solids it shares no more volume with although some of their parts did.
	type solid struct {
		mesh  *cadcore.PolyMesh
		of    []int
		apart []*solid
	}
	meet := func(a, b *solid) bool {
		return !slices.Contains(a.apart, b) && !slices.Contains(b.apart, a) && slices.ContainsFunc(a.of, func(i int) bool {
			return slices.ContainsFunc(beside[i], func(j int) bool { return slices.Contains(b.of, j) })
		})
	}
	// Halving the parts by place keeps the booleans small, where adding the parts to one growing solid would run every one of them against all of it.
	var unite func(of []int, turn int) []*solid
	unite = func(of []int, turn int) []*solid {
		if len(of) == 1 {
			return []*solid{{mesh: parts[of[0]], of: of}}
		}
		box := cadcore.EmptyBBox()
		for _, i := range of {
			box.Expand(centres[i])
		}
		sz, axis := box.Size(), 0
		if sz.Y > sz.X && sz.Y >= sz.Z {
			axis = 1
		} else if sz.Z > sz.X {
			axis = 2
		}
		axis = (axis + turn) % 3
		of = slices.Clone(of)
		slices.SortFunc(of, func(i, j int) int {
			return cmp.Or(cmp.Compare(centres[i].Axis(axis), centres[j].Axis(axis)), cmp.Compare(i, j))
		})
		var done, more []*solid
		var wg sync.WaitGroup
		wg.Go(func() { done = unite(of[:len(of)/2], turn) })
		more = unite(of[len(of)/2:], turn)
		wg.Wait()
	adding:
		for _, s := range more {
			for i := 0; i < len(done); i++ {
				if !meet(s, done[i]) {
					continue
				}
				u, err := cadcore.Boolean(done[i].mesh, s.mesh, cadcore.BoolUnion)
				if err != nil {
					u, err = cadcore.Boolean(s.mesh, done[i].mesh, cadcore.BoolUnion)
				}
				if err == nil {
					s = &solid{mesh: u, of: slices.Concat(done[i].of, s.of)}
					done = slices.Delete(done, i, i+1)
					i = -1
					continue
				}
				rest, err := cadcore.Boolean(s.mesh, done[i].mesh, cadcore.BoolSubtract)
				if empty := (*cadcore.EmptyBooleanError)(nil); errors.As(err, &empty) {
					continue adding
				}
				if err == nil {
					s.mesh, s.apart = rest, append(s.apart, done[i])
					continue
				}
				for corner := range 8 {
					if u, err = cadcore.Boolean(done[i].mesh, nudged(s.mesh, corner, depth), cadcore.BoolUnion); err == nil {
						s = &solid{mesh: u, of: slices.Concat(done[i].of, s.of)}
						done = slices.Delete(done, i, i+1)
						i = -1
						break
					}
				}
			}
			done = append(done, s)
		}
		return done
	}
	seen := make([]bool, len(parts))
	for i := range parts {
		if seen[i] {
			continue
		}
		seen[i] = true
		group := []int{i}
		for k := 0; k < len(group); k++ {
			for _, j := range beside[group[k]] {
				if !seen[j] {
					seen[j] = true
					group = append(group, j)
				}
			}
		}
		var best []*solid
		least := math.MaxInt
		for turn := 0; turn < 3 && least > 0; turn++ {
			done := unite(group, turn)
			n := 0
			for a := range done {
				for b := range a {
					if meet(done[a], done[b]) {
						n++
					}
				}
			}
			if n < least {
				best, least = done, n
			}
		}
		for _, s := range best {
			solids = append(solids, s.mesh)
		}
		left += least
	}
	return solids, left
}
