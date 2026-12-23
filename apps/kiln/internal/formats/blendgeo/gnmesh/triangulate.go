package gnmesh

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The items of the Triangulate node's Quad Method and N-gon Method menus.
const (
	quadBeauty = iota
	quadFixed
	quadAlternate
	quadShortest
	quadLongest
)

const (
	ngonBeauty = iota
	ngonClip
)

// triangulate splits the selected faces of more than three corners into triangles.
func triangulate(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	qv, err := x.Single("Quad Method", gn.TMenu)
	if err != nil {
		return err
	}
	nv, err := x.Single("N-gon Method", gn.TMenu)
	if err != nil {
		return err
	}
	quad, ngon := int(qv.Int(0)), int(nv.Int(0))
	if quad < quadBeauty || quad > quadLongest {
		return fmt.Errorf("quad method %d is not evaluated", quad)
	}
	if ngon != ngonBeauty && ngon != ngonClip {
		return fmt.Errorf("n-gon method %d is not evaluated", ngon)
	}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		on, err := selected(m, gn.Face, sel)
		if err != nil {
			return nil, err
		}
		return triangulateMesh(m, on, quad, ngon), nil
	})
}

// triangulateMesh splits faces on of m, as Blender 5.2 orders the result: the triangles of the split n-gons, then those of the split quads, each face's in turn, and then the faces left whole, in their order. Each triangle takes its face's attributes and its corners' attributes; the new edges follow the old ones in the order the triangles first reach them, each triangle's sides taken from its last corner round, as (lower, higher) vertex pairs with zero attributes.
func triangulateMesh(m *gn.Mesh, on []bool, quad, ngon int) *gn.Mesh {
	ps := positions(m)
	var ngons, quads [][3]int32
	var ngonFaces, quadFaces []int32
	var kept []int
	for f := range m.Faces() {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		switch n := e - s; {
		case !on[f] || n < 4:
			kept = append(kept, f)
		case n == 4:
			for _, t := range splitQuad(m, ps, s, quad) {
				quads = append(quads, t)
				quadFaces = append(quadFaces, int32(f))
			}
		default:
			ts := clipEars(m, ps, f)
			if ngon == ngonBeauty {
				ts = beautify(m, ps, f, ts)
			}
			for _, t := range ts {
				ngons = append(ngons, t)
				ngonFaces = append(ngonFaces, int32(f))
			}
		}
	}
	if len(ngons)+len(quads) == 0 {
		return m
	}
	tris := append(ngons, quads...)
	triFaces := append(ngonFaces, quadFaces...)
	faceSrc := make([]int, 0, len(tris)+len(kept))
	cornerSrc := make([]int, 0, 3*len(tris))
	offsets := make([]int32, 0, len(tris)+len(kept)+1)
	for i, t := range tris {
		offsets = append(offsets, int32(len(cornerSrc)))
		faceSrc = append(faceSrc, int(triFaces[i]))
		cornerSrc = append(cornerSrc, int(t[0]), int(t[1]), int(t[2]))
	}
	split := len(cornerSrc)
	for _, f := range kept {
		offsets = append(offsets, int32(len(cornerSrc)))
		faceSrc = append(faceSrc, f)
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			cornerSrc = append(cornerSrc, int(c))
		}
	}
	offsets = append(offsets, int32(len(cornerSrc)))

	ce := gn.MeshCornerEdges(m)
	edges := slices.Clone(m.Edges)
	type key struct{ a, b int32 }
	byVerts := make(map[key]int32, len(edges))
	for i, e := range edges {
		k := key{min(e[0], e[1]), max(e[0], e[1])}
		if _, ok := byVerts[k]; !ok {
			byVerts[k] = int32(i)
		}
	}
	// next is the corner after c in its face.
	next := func(c int32) int32 {
		f := faceOf(m, c)
		if c+1 == m.FaceOffsets[f+1] {
			return m.FaceOffsets[f]
		}
		return c + 1
	}
	cornerVerts := make([]int32, len(cornerSrc))
	cornerEdges := make([]int32, len(cornerSrc))
	for c, src := range cornerSrc {
		cornerVerts[c] = m.CornerVerts[src]
		if c >= split {
			cornerEdges[c] = ce[src]
		}
	}
	for t := range len(tris) {
		// Blender makes a triangle's new edges starting from the side that closes it, from its last corner to its first.
		for _, k := range [3]int{2, 0, 1} {
			c := 3*t + k
			a, b := int32(cornerSrc[c]), int32(cornerSrc[3*t+(k+1)%3])
			switch {
			case next(a) == b:
				cornerEdges[c] = ce[a]
			case next(b) == a:
				cornerEdges[c] = ce[b]
			default:
				va, vb := m.CornerVerts[a], m.CornerVerts[b]
				kk := key{min(va, vb), max(va, vb)}
				e, ok := byVerts[kk]
				if !ok {
					e = int32(len(edges))
					edges = append(edges, [2]int32{kk.a, kk.b})
					byVerts[kk] = e
				}
				cornerEdges[c] = e
			}
		}
	}
	out := remeshed(m, edges, offsets, cornerVerts, cornerEdges)
	for _, a := range m.List {
		switch a.Domain {
		case gn.Edge:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: padded(a.Data.Expand(len(m.Edges)), len(edges))}
		case gn.Face:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(m.Faces()), faceSrc)}
		case gn.Corner:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(len(m.CornerVerts)), cornerSrc)}
		}
		out.Set(a)
	}
	return out
}

// padded returns a followed by zero values up to n elements.
func padded(a *gn.Array, n int) *gn.Array {
	out := gn.NewArray(a.Type, n)
	for i := range a.Len() {
		out.Copy(i, a, i)
	}
	return out
}

// faceOf returns the face of corner c.
func faceOf(m *gn.Mesh, c int32) int {
	f, found := slices.BinarySearch(m.FaceOffsets, c)
	if !found {
		f--
	}
	// Faces without corners share their offset with the next face.
	for m.FaceOffsets[f+1] == c {
		f++
	}
	return f
}

// splitQuad splits the quad of corners s to s+3 along one diagonal by the quad method: Fixed along corners 0 and 2, Fixed Alternate along 1 and 3, Shortest and Longest Diagonal along the strictly shorter or longer one, else 1 and 3, and Beauty along the one whose two opposite angles add up to less, else 1 and 3, unless the quad folds over a diagonal.
func splitQuad(m *gn.Mesh, ps [][3]float64, s int32, method int) [][3]int32 {
	var p [4][3]float64
	for k := range 4 {
		p[k] = ps[m.CornerVerts[s+int32(k)]]
	}
	var d02 bool
	switch method {
	case quadFixed:
		d02 = true
	case quadShortest:
		d02 = length(sub(p[2], p[0])) < length(sub(p[3], p[1]))
	case quadLongest:
		d02 = length(sub(p[2], p[0])) > length(sub(p[3], p[1]))
	case quadBeauty:
		// Beauty leaves out a diagonal whose two triangles face more than a right angle apart, folding the quad over it, and splits along corners 0 and 2 when both do.
		folds := func(a, b, c, d [3]float64) bool {
			return dot(crossv(sub(b, a), sub(c, a)), crossv(sub(c, a), sub(d, a))) < 0
		}
		if f02, f13 := folds(p[0], p[1], p[2], p[3]), folds(p[1], p[2], p[3], p[0]); f02 || f13 {
			d02 = !f02 || f13
		} else {
			d02 = angleAt(p[0], p[1], p[2])+angleAt(p[2], p[3], p[0]) < angleAt(p[1], p[2], p[3])+angleAt(p[3], p[0], p[1])
		}
	}
	if d02 {
		return [][3]int32{{s + 2, s, s + 1}, {s, s + 2, s + 3}}
	}
	return [][3]int32{{s + 1, s + 3, s}, {s + 3, s + 1, s + 2}}
}

// angleAt returns the angle at b of triangle abc.
func angleAt(a, b, c [3]float64) float64 {
	u, v := sub(a, b), sub(c, b)
	l := length(u) * length(v)
	if l == 0 {
		return 0
	}
	return math.Acos(max(-1, min(1, dot(u, v)/l)))
}

// beautify flips the inner diagonals of face f's triangles ts, from clipEars, while a flip lowers the sum of the two angles facing the diagonal and the two triangles make a convex quad across the face's normal, going over the diagonals in the order clipEars made them until none flips. A flip of the diagonal p-q, which the earlier triangle crosses from p to q, between the triangles whose third corners are o1 and o2, puts q, o1, o2 in the earlier triangle's place and o1, p, o2 right after it. This gives Blender 5.2's triangles; their order matches Blender's where no more than one diagonal flips, and can differ in other faces.
func beautify(m *gn.Mesh, ps [][3]float64, f int, ts [][3]int32) [][3]int32 {
	n := newell(m, ps, f)
	pos := func(c int32) [3]float64 { return ps[m.CornerVerts[c]] }
	ts = slices.Clone(ts)
	diags := make([][2]int32, 0, len(ts)-1)
	for _, t := range ts[:len(ts)-1] {
		diags = append(diags, [2]int32{t[0], t[2]})
	}
	has := func(t [3]int32, a, b int32) bool {
		for k := range 3 {
			if t[k] == a && t[(k+1)%3] == b {
				return true
			}
		}
		return false
	}
	other := func(t [3]int32, a, b int32) int32 {
		for _, c := range t {
			if c != a && c != b {
				return c
			}
		}
		return -1
	}
	convex := func(q [4]int32) bool {
		for k := range 4 {
			a, b, c := pos(q[(k+3)%4]), pos(q[k]), pos(q[(k+1)%4])
			if dot(crossv(sub(b, a), sub(c, b)), n) <= 0 {
				return false
			}
		}
		return true
	}
	// Each pass flips at least one diagonal; the cap only guards against flips cycling on a strongly bent face.
	for pass, changed := 0, true; changed && pass < len(ts)*len(ts); pass++ {
		changed = false
		for k, d := range diags {
			i1, i2 := -1, -1
			for i, t := range ts {
				if slices.Contains(t[:], d[0]) && slices.Contains(t[:], d[1]) {
					if i1 < 0 {
						i1 = i
					} else {
						i2 = i
					}
				}
			}
			if i2 < 0 {
				continue
			}
			p, q := d[0], d[1]
			if !has(ts[i1], p, q) {
				p, q = q, p
			}
			o1, o2 := other(ts[i1], p, q), other(ts[i2], p, q)
			now := angleAt(pos(p), pos(o1), pos(q)) + angleAt(pos(q), pos(o2), pos(p))
			flipped := angleAt(pos(o1), pos(p), pos(o2)) + angleAt(pos(o2), pos(q), pos(o1))
			if now <= flipped || !convex([4]int32{q, o1, p, o2}) {
				continue
			}
			ts[i1] = [3]int32{q, o1, o2}
			ts = slices.Delete(ts, i2, i2+1)
			ts = slices.Insert(ts, i1+1, [3]int32{o1, p, o2})
			diags[k] = [2]int32{o1, o2}
			changed = true
		}
	}
	return ts
}
