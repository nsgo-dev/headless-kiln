// Package cadlay lays families of like pieces over the surface of a solid: bricks and stones in courses, shingles that overlap, planks, plates and rivets.
package cadlay

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

type vec = cadcore.Vec3

// sameBend is the cosine of the widest turn between two faces that still belong to one curve rather than to two sides of a corner.
var sameBend = math.Cos(32 * math.Pi / 180)

// Patch is a stretch of a solid's surface without a corner in it: one flat side, or a curved one with all its facets.
type Patch struct {
	faces []side
	// Loops are its outlines, each a ring of edges with the patch on their left.
	Loops [][]Rim
	// Area is how large it is, and mean its faces' normals by area, shorter than 1 the more it bends.
	Area float64
	mean vec
	flat bool
	// hidden is whether it is a wall of an opening or hollow, which looks at the solid again.
	hidden bool
	// piece is whether it is the outer side of a piece a cover laid.
	piece bool
	// verts are its corners' places.
	verts []vec
}

type side struct {
	pts []vec
	n   vec
}

// Rim is one edge of a patch's outline from A to B, the normal of the face it bounds, and the patch on the other side with that one's normal, -1 when the edge has none.
type Rim struct {
	A, B, N vec
	Other   int
	OtherN  vec
}

// Solid is a part to cover. Piece is whether a cover laid it, which only its outer side is covered of.
type Solid struct {
	Mesh  *cadcore.PolyMesh
	Piece bool
}

// Patches cuts the surface of solids into its stretches. Faces a bevel made belong to none.
func Patches(solids []Solid) []Patch {
	var out []Patch
	for _, s := range solids {
		out = append(out, patchesOf(s, len(out))...)
	}
	return out
}

func patchesOf(s Solid, first int) []Patch {
	m := s.Mesh
	bb := m.Bounds()
	canon := make([]int, len(m.Verts))
	seen := map[[3]int64]int{}
	grid := 1e7 / max(bb.Size().Len(), 1e-300)
	for i, v := range m.Verts {
		k := [3]int64{int64(math.Round((v.X - bb.Min.X) * grid)), int64(math.Round((v.Y - bb.Min.Y) * grid)), int64(math.Round((v.Z - bb.Min.Z) * grid))}
		c, ok := seen[k]
		if !ok {
			c = i
			seen[k] = i
		}
		canon[i] = c
	}
	type dir struct{ a, b int }
	normals, owner := make([]vec, len(m.Faces)), map[dir]int{}
	group := make([]int, len(m.Faces))
	for i, f := range m.Faces {
		normals[i], group[i] = m.FaceNormalArea(f.Verts), -1
		if f.Tag == "bevel" || s.Piece && f.Tag != "top" || normals[i].Len() == 0 {
			continue
		}
		group[i] = i
		for k, v := range f.Verts {
			owner[dir{canon[v], canon[f.Verts[(k+1)%len(f.Verts)]]}] = i
		}
	}
	find := func(x int) int {
		for group[x] != x {
			group[x] = group[group[x]]
			x = group[x]
		}
		return x
	}
	for i, f := range m.Faces {
		if group[i] < 0 {
			continue
		}
		for k, v := range f.Verts {
			if g, ok := owner[dir{canon[f.Verts[(k+1)%len(f.Verts)]], canon[v]}]; ok && normals[i].Norm().Dot(normals[g].Norm()) > sameBend {
				a, b := find(i), find(g)
				group[max(a, b)] = min(a, b)
			}
		}
	}
	index := map[int]int{}
	var out []Patch
	var bvh *cadcore.TriBVH
	for i, f := range m.Faces {
		if group[i] < 0 {
			continue
		}
		g, ok := index[find(i)]
		if !ok {
			g = len(out)
			index[find(i)] = g
			out = append(out, Patch{piece: s.Piece, hidden: f.Tag == "inner"})
			if out[g].hidden {
				if bvh == nil {
					bvh = cadcore.BuildMeshBVH(m)
				}
				mid, n := vec{}, normals[i].Norm()
				for _, v := range f.Verts {
					mid = mid.Add(m.Verts[v].Scale(1 / float64(len(f.Verts))))
				}
				far := bb.Size().Len()
				out[g].hidden = bvh.Raycast(mid, n, 1e-6*far, 2*far).Hit
			}
		}
		p := &out[g]
		sd := side{n: normals[i].Norm()}
		for _, v := range f.Verts {
			sd.pts = append(sd.pts, m.Verts[v])
		}
		p.faces, p.verts = append(p.faces, sd), append(p.verts, sd.pts...)
		p.Area += normals[i].Len() / 2
		p.mean = p.mean.Add(normals[i].Scale(.5))
	}
	rims := make([]map[int][]Rim, len(out))
	ends := make([]map[int][]int, len(out))
	for g := range out {
		rims[g], ends[g] = map[int][]Rim{}, map[int][]int{}
	}
	for i, f := range m.Faces {
		if group[i] < 0 {
			continue
		}
		g := index[find(i)]
		for k, v := range f.Verts {
			w := f.Verts[(k+1)%len(f.Verts)]
			r := Rim{A: m.Verts[v], B: m.Verts[w], N: normals[i].Norm(), Other: -1}
			if o, ok := owner[dir{canon[w], canon[v]}]; ok {
				if index[find(o)] == g {
					continue
				}
				r.Other, r.OtherN = first+index[find(o)], normals[o].Norm()
			}
			rims[g][canon[v]], ends[g][canon[v]] = append(rims[g][canon[v]], r), append(ends[g][canon[v]], canon[w])
		}
	}
	for g := range out {
		p := &out[g]
		p.mean = p.mean.Scale(1 / p.Area)
		p.flat = !slices.ContainsFunc(p.faces, func(s side) bool { return s.n.Dot(p.mean.Norm()) < 1-1e-5 })
		p.Loops = loops(rims[g], ends[g])
	}
	return out
}

// loops joins edges into rings, by the corner each starts and ends at.
func loops(rims map[int][]Rim, ends map[int][]int) [][]Rim {
	starts := make([]int, 0, len(rims))
	for v := range rims {
		starts = append(starts, v)
	}
	slices.Sort(starts)
	var out [][]Rim
	for _, s := range starts {
		for len(rims[s]) > 0 {
			var ring []Rim
			for v := s; len(rims[v]) > 0; {
				r, w := rims[v][0], ends[v][0]
				rims[v], ends[v] = rims[v][1:], ends[v][1:]
				ring = append(ring, r)
				if v = w; v == s {
					break
				}
			}
			if len(ring) > 1 {
				out = append(out, ring)
			}
		}
	}
	return out
}

var faceDirs = map[string]vec{"front": {Z: 1}, "back": {Z: -1}, "left": {X: -1}, "right": {X: 1}}

// Pick chooses the patches a cover lies on. The walls of openings and hollows are left out unless nothing else is there or face is all. Without a face name it takes what the form is made for: shingles the slopes that look up, the others a curved side all the way round, upright walls, or the top of a slab that has more of it.
func Pick(ps []Patch, face, form string) []int {
	area := func(ids []int) (sum float64) {
		for _, i := range ids {
			sum += ps[i].Area
		}
		return sum
	}
	where := func(ok func(p *Patch) bool) []int {
		var ids, hidden []int
		for i := range ps {
			switch {
			case !ok(&ps[i]):
			case ps[i].hidden && face != "all":
				hidden = append(hidden, i)
			default:
				ids = append(ids, i)
			}
		}
		if len(ids) == 0 {
			return hidden
		}
		return ids
	}
	upright := func(p *Patch) bool { return math.Abs(p.mean.Y) <= .2 }
	top := func(p *Patch) bool { return p.mean.Y > .2 }
	every := func(*Patch) bool { return true }
	var ids []int
	switch d, named := faceDirs[face]; {
	case named:
		ids = where(func(p *Patch) bool { return p.mean.Dot(d) > .6 })
	case face == "sides":
		ids = where(upright)
	case face == "top":
		ids = where(top)
	case face == "bottom":
		ids = where(func(p *Patch) bool { return p.mean.Y < -.2 })
	case face == "all" || slices.ContainsFunc(ps, func(p Patch) bool { return p.piece }):
		ids = where(every)
	case form == "shingle" || form == "scale":
		// The level end of a cone or a tower is no slope beside its side.
		if ids = where(func(p *Patch) bool { return top(p) && !(p.flat && p.mean.Y > .98) }); len(ids) == 0 {
			ids = where(top)
			// Nor is the small end of a body that bellies out, whose side is what the scales are for.
			if round := where(func(p *Patch) bool { return !p.flat }); area(round) > area(ids) {
				ids = round
			}
		}
	default:
		curved, flat := where(func(p *Patch) bool { return !p.flat }), where(func(p *Patch) bool { return p.flat })
		switch sides, tops := where(upright), where(top); {
		case area(curved) > .6*area(flat):
			ids = curved
		case area(sides) >= area(tops):
			ids = sides
		default:
			ids = tops
		}
	}
	// The narrow edges of a slab are no side of their own.
	wide := 0.0
	for _, i := range ids {
		wide = max(wide, ps[i].Area)
	}
	return slices.DeleteFunc(ids, func(i int) bool { return ps[i].Area < .03*wide })
}
