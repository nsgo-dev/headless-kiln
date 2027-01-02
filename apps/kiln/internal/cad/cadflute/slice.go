package cadflute

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// mark is a corner of a face and the value there.
type mark struct {
	v int
	f float64
	corner
}

// nick is a vertex put on an edge, t of the way from its lower end.
type nick struct {
	v int
	t float64
}

// slice cuts m along the lines where value is one of levels, rising, in the faces whose middle in takes. value gets a point and one beside it on the same face, and gives no number for one that lies on all the lines. A face beside a cut one gets the corners of the cut on the side they share, so m stays closed. The edges along a level sharp names are marked sharp. corners are those of m's faces, and come back for the faces of what is returned.
func slice(m *cadcore.PolyMesh, corners [][]corner, value func(p, beside cadcore.Vec3) float64, levels []float64, in func(cadcore.Vec3) bool, sharp func(level float64) bool) (*cadcore.PolyMesh, [][]corner) {
	if len(levels) == 0 {
		return m.Clone(), corners
	}
	out := m.Clone()
	out.Faces = nil
	var outCorners [][]corner
	const near = 1e-6
	snap := func(f float64) float64 {
		if math.IsNaN(f) {
			return f
		}
		k, _ := slices.BinarySearch(levels, f)
		for _, i := range [2]int{k - 1, k} {
			if i >= 0 && i < len(levels) && math.Abs(levels[i]-f) < near {
				return levels[i]
			}
		}
		return f
	}
	centre := func(vs []int) cadcore.Vec3 {
		var mid cadcore.Vec3
		for _, v := range vs {
			mid = mid.Add(m.Verts[v])
		}
		return mid.Scale(1 / float64(len(vs)))
	}
	// An edge beside one of these faces is cut for both its faces.
	inside := make([]bool, len(m.Faces))
	beside := map[cadcore.EdgeKey]bool{}
	for i, f := range m.Faces {
		if inside[i] = in(centre(f.Verts)); inside[i] {
			for k, v := range f.Verts {
				beside[cadcore.MakeEdgeKey(v, f.Verts[(k+1)%len(f.Verts)])] = true
			}
		}
	}
	// cuts are the places an edge is cut at, from its lower vertex on.
	cuts := map[cadcore.EdgeKey][]nick{}
	cut := func(e cadcore.EdgeKey) []nick {
		if at, ok := cuts[e]; ok {
			return at
		}
		p, q := m.Verts[e.A], m.Verts[e.B]
		var at []nick
		if mid := p.Lerp(q, .5); beside[e] {
			fp, fq := snap(value(p, mid)), snap(value(q, mid))
			if math.IsNaN(fp) || math.IsNaN(fq) {
				cuts[e] = nil
				return nil
			}
			lo, hi := min(fp, fq), max(fp, fq)
			from, _ := slices.BinarySearchFunc(levels, lo, func(l, f float64) int {
				if l <= f {
					return -1
				}
				return 1
			})
			to, _ := slices.BinarySearch(levels, hi)
			for _, l := range levels[from:max(from, to)] {
				s, t := 0.0, 1.0
				for range 40 {
					u := (s + t) / 2
					if (value(p.Lerp(q, u), mid) < l) == (fp < fq) {
						s = u
					} else {
						t = u
					}
				}
				at = append(at, nick{out.AddVert(p.Lerp(q, (s+t)/2)), (s + t) / 2})
			}
			if fp > fq {
				slices.Reverse(at)
			}
			if w := m.EdgeCrease(e.A, e.B); w > 0 && len(at) > 0 {
				out.SetEdgeSharp(e.A, e.B, 0)
				last := e.A
				for _, c := range append(slices.Clone(at), nick{v: e.B}) {
					out.SetEdgeSharp(last, c.v, w)
					last = c.v
				}
			}
		}
		cuts[e] = at
		return at
	}
	split := func(f cadcore.Face, vs []int, cs []corner, inside bool) bool {
		mid := centre(vs)
		var ring []mark
		for k, v := range vs {
			ring = append(ring, mark{v, snap(value(m.Verts[v], mid)), cs[k]})
			next := (k + 1) % len(vs)
			w := vs[next]
			at := cut(cadcore.MakeEdgeKey(v, w))
			if v > w {
				at = slices.Clone(at)
				slices.Reverse(at)
			}
			for _, c := range at {
				t := c.t
				if v > w {
					t = 1 - t
				}
				ring = append(ring, mark{c.v, snap(value(out.Verts[c.v], mid)), between(cs[k], cs[next], m.Verts[w].Sub(m.Verts[v]), t)})
			}
		}
		add := func(ring []mark) {
			face := f
			face.Verts = make([]int, len(ring))
			cs := make([]corner, len(ring))
			for i, c := range ring {
				face.Verts[i], cs[i] = c.v, c.corner
			}
			out.Faces = append(out.Faces, face)
			outCorners = append(outCorners, cs)
		}
		if !inside {
			add(ring)
			return true
		}
		// Each level has to cross the ring where it comes up and where it goes down again, and nowhere else.
		lo, hi := math.Inf(1), math.Inf(-1)
		turns := 0
		pole := false
		for i, c := range ring {
			if math.IsNaN(c.f) {
				pole = true
				continue
			}
			lo, hi = min(lo, c.f), max(hi, c.f)
			a, b := ring[(i+len(ring)-1)%len(ring)].f, ring[(i+1)%len(ring)].f
			if c.f > a && c.f >= b || c.f < a && c.f <= b {
				turns++
			}
		}
		if (turns > 2 || pole) && len(vs) > 3 {
			return false
		}
		bounds := []float64{math.Inf(-1)}
		for _, l := range levels {
			if l > lo && l < hi {
				bounds = append(bounds, l)
			}
		}
		bounds = append(bounds, math.Inf(1))
		for i := range len(bounds) - 1 {
			var slab []mark
			for _, c := range ring {
				if math.IsNaN(c.f) || c.f >= bounds[i] && c.f <= bounds[i+1] {
					slab = append(slab, c)
				}
			}
			// Places that all lie on one level are a side of the face next to it.
			from, to := math.Inf(1), math.Inf(-1)
			for _, c := range slab {
				if !math.IsNaN(c.f) {
					from, to = min(from, c.f), max(to, c.f)
				}
			}
			if len(slab) >= 3 && (from < to || len(bounds) == 2) {
				add(slab)
			}
		}
		if sharp == nil {
			return true
		}
		for i, c := range ring {
			if k, ok := slices.BinarySearch(levels, c.f); math.IsNaN(c.f) || !ok || !sharp(levels[k]) {
				continue
			}
			for j, d := range ring {
				if j > i && d.f == c.f || math.IsNaN(d.f) {
					out.SetEdgeSharp(c.v, d.v, 1)
				}
			}
		}
		return true
	}
	for i, f := range m.Faces {
		if split(f, f.Verts, corners[i], inside[i]) {
			continue
		}
		for _, t := range m.TriangulateFace(f.Verts) {
			cs := make([]corner, 3)
			for k, v := range t {
				beside[cadcore.MakeEdgeKey(v, t[(k+1)%3])] = true
				cs[k] = corners[i][slices.Index(f.Verts, v)]
			}
			split(f, t[:], cs, true)
		}
	}
	return out, outCorners
}
