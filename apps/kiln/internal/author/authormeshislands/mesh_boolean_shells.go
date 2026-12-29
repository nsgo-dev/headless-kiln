package authormeshislands

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
)

// booleanSoup is an input's triangles in world space, as extractBooleanInput reads them.
type booleanSoup struct {
	verts [][3]float64
	tris  [][3]int32
	mats  []string
	// origins number the texture mapping of each triangle as its face's Origin, nil where none is kept.
	origins []int
	diag    float64
}

// split takes a mesh apart into its closed shells, for one that is not a single closed solid because its parts touch or overlap, as the planks of a crate do. Parts that only share an edge come apart there, a shell inside out is turned round, one inside another shell stays a cavity of it, and an open one is closed as meshrepair does. sheets are the surfaces that enclose no volume even then, such as a flat card.
func (s booleanSoup) split(tag string) (shells, sheets []*cadcore.PolyMesh) {
	var inverted []*cadcore.PolyMesh
	for _, piece := range s.pieces() {
		poly := buildTaggedPolyMesh(piece.verts, piece.tris, piece.mats, piece.origins, tag)
		if !closedSolid(poly) {
			res := meshrepair.Repair(piece.verts, piece.tris, meshrepair.Tolerance(s.diag))
			fixed := buildTaggedPolyMesh(res.Verts, repairedTris(res), repairedMats(res, piece.mats), repairedOrigins(res, piece.origins), tag)
			if !closedSolid(fixed) {
				sheets = append(sheets, poly)
				continue
			}
			poly = fixed
		}
		if poly.CheckTopology().Volume < 0 {
			inverted = append(inverted, poly)
			continue
		}
		shells = append(shells, poly)
	}
	for _, p := range inverted {
		if i := slices.IndexFunc(shells, func(o *cadcore.PolyMesh) bool { return encloses(o, p.Verts[p.Faces[0].Verts[0]]) }); i >= 0 {
			shells[i].Merge(p)
			continue
		}
		p.FlipWinding()
		shells = append(shells, p)
	}
	return shells, sheets
}

// pieces groups the triangles that are joined across edges. Two triangles meeting alone at an edge are joined; where more meet, each is joined to the one across the solid it bounds, so boxes that share an edge or a face stay apart.
func (s booleanSoup) pieces() []booleanSoup {
	index := make(map[[3]float64]int32, len(s.verts))
	var verts [][3]float64
	weld := make([]int32, len(s.verts))
	for i, v := range s.verts {
		w, ok := index[v]
		if !ok {
			w = int32(len(verts))
			index[v] = w
			verts = append(verts, v)
		}
		weld[i] = w
	}
	var tris [][3]int32
	var mats []string
	var origins []int
	for i, t := range s.tris {
		w := [3]int32{weld[t[0]], weld[t[1]], weld[t[2]]}
		if w[0] != w[1] && w[1] != w[2] && w[2] != w[0] {
			tris, mats = append(tris, w), append(mats, s.mats[i])
			if s.origins != nil {
				origins = append(origins, s.origins[i])
			}
		}
	}

	type side struct {
		tri, opposite int32
		forward       bool
	}
	edges := map[[2]int32][]side{}
	var order [][2]int32
	for i, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			e := [2]int32{min(a, b), max(a, b)}
			if edges[e] == nil {
				order = append(order, e)
			}
			edges[e] = append(edges[e], side{tri: int32(i), opposite: t[(k+2)%3], forward: a < b})
		}
	}

	parent := make([]int32, len(tris))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	join := func(a, b int32) {
		if a, b = find(a), find(b); a != b {
			parent[max(a, b)] = min(a, b)
		}
	}
	for _, e := range order {
		if at := edges[e]; len(at) == 2 {
			join(at[0].tri, at[1].tri)
		}
	}
	vec := func(i int32) cadcore.Vec3 { return cadcore.Vec3{X: verts[i][0], Y: verts[i][1], Z: verts[i][2]} }
	for _, e := range order {
		at := edges[e]
		if len(at) <= 2 {
			continue
		}
		used := make([]bool, len(at))
		// A piece that already meets itself here is closed at this edge without the others.
		for i, f := range at {
			for j, b := range at {
				if !used[i] && !used[j] && f.forward && !b.forward && find(f.tri) == find(b.tri) {
					used[i], used[j] = true, true
				}
			}
		}
		axis := vec(e[1]).Sub(vec(e[0])).Norm()
		across := func(s side) cadcore.Vec3 {
			d := vec(s.opposite).Sub(vec(e[0]))
			return d.Sub(axis.Scale(d.Dot(axis))).Norm()
		}
		for i, f := range at {
			if used[i] || !f.forward {
				continue
			}
			// The solid lies behind the triangle's face, so the partner is the first one met on turning about the edge that way.
			d := across(f)
			in := d.Cross(axis)
			best, bestAngle := -1, math.Inf(1)
			for j, b := range at {
				if used[j] || b.forward {
					continue
				}
				o := across(b)
				angle := math.Atan2(o.Dot(in), o.Dot(d))
				if angle < 1e-6 {
					angle += 2 * math.Pi
				}
				if angle < bestAngle {
					best, bestAngle = j, angle
				}
			}
			if best >= 0 {
				used[i], used[best] = true, true
				join(f.tri, at[best].tri)
			}
		}
	}

	at := map[int32]int{}
	var out []booleanSoup
	var local []map[int32]int32
	for i, t := range tris {
		root := find(int32(i))
		k, ok := at[root]
		if !ok {
			k = len(out)
			at[root] = k
			out = append(out, booleanSoup{diag: s.diag})
			local = append(local, map[int32]int32{})
		}
		p := &out[k]
		var lt [3]int32
		for c, v := range t {
			l, ok := local[k][v]
			if !ok {
				l = int32(len(p.verts))
				local[k][v] = l
				p.verts = append(p.verts, verts[v])
			}
			lt[c] = l
		}
		p.tris, p.mats = append(p.tris, lt), append(p.mats, mats[i])
		if origins != nil {
			p.origins = append(p.origins, origins[i])
		}
	}
	return out
}

// closedSolid reports whether m is a closed, consistently wound surface around some volume, whichever way round it is wound.
func closedSolid(m *cadcore.PolyMesh) bool {
	t := m.CheckTopology()
	size := m.Bounds().Size().Len()
	return t.Watertight && math.Abs(t.Volume) > 1e-9*size*size*size
}

// encloses reports whether p lies inside the closed mesh m, by the solid angle its triangles cover seen from p.
func encloses(m *cadcore.PolyMesh, p cadcore.Vec3) bool {
	var total float64
	for _, t := range m.Triangles() {
		a, b, c := t[0].Sub(p), t[1].Sub(p), t[2].Sub(p)
		la, lb, lc := a.Len(), b.Len(), c.Len()
		total += 2 * math.Atan2(a.Dot(b.Cross(c)), la*lb*lc+a.Dot(b)*lc+b.Dot(c)*la+c.Dot(a)*lb)
	}
	return total > 2*math.Pi
}

func repairedTris(res meshrepair.Result) [][3]int32 {
	tris := make([][3]int32, len(res.Tris))
	for i, t := range res.Tris {
		tris[i] = t.V
	}
	return tris
}

func repairedMats(res meshrepair.Result, mats []string) []string {
	out := make([]string, len(res.Tris))
	for i, t := range res.Tris {
		out[i] = cadcompile.DefaultMaterialName
		if int(t.Src) >= 0 && int(t.Src) < len(mats) {
			out[i] = mats[t.Src]
		}
	}
	return out
}

// repairedOrigins gives each triangle of res the origin of the one it comes from, 0 for one that closes a hole.
func repairedOrigins(res meshrepair.Result, origins []int) []int {
	out := make([]int, len(res.Tris))
	for i, t := range res.Tris {
		if !t.Fill && int(t.Src) >= 0 && int(t.Src) < len(origins) {
			out[i] = origins[t.Src]
		}
	}
	return out
}

// booleanShells runs op between two meshes taken apart into shells: a difference cuts each base shell on its own and an intersection keeps what each pair shares, so parts that touch stay apart as they were, and a union joins the shells it can and leaves the ones that only touch beside each other. A surface without volume is kept when op leaves it whole and otherwise left out and counted in dropped.
func booleanShells(base, cutter, sheets []*cadcore.PolyMesh, op MeshBooleanOp) (out *cadcore.PolyMesh, parts, dropped int, err error) {
	var done []*cadcore.PolyMesh
	switch op {
	case MeshBooleanUnion:
		done = uniteShells(slices.Clone(cutter), base)
	case MeshBooleanDifference:
		for _, m := range base {
			for _, c := range cutter {
				if !boundsMeet(m, c) {
					continue
				}
				if m, err = cadcore.Boolean(m, c, cadcore.BoolSubtract); err != nil {
					break
				}
			}
			if empty := (*cadcore.EmptyBooleanError)(nil); errors.As(err, &empty) {
				err = nil
				continue
			}
			if err != nil {
				return nil, 0, 0, err
			}
			done = append(done, m)
		}
	case MeshBooleanIntersect:
		for _, m := range base {
			for _, c := range cutter {
				if !boundsMeet(m, c) {
					continue
				}
				r, rerr := cadcore.Boolean(m, c, cadcore.BoolIntersect)
				if empty := (*cadcore.EmptyBooleanError)(nil); errors.As(rerr, &empty) {
					continue
				}
				if rerr != nil {
					return nil, 0, 0, rerr
				}
				done = append(done, r)
			}
		}
	}
	if len(done) == 0 {
		return nil, 0, 0, fmt.Errorf("boolean: the %s leaves nothing of the base", op)
	}
	out = cadcore.NewPolyMesh()
	for _, m := range done {
		out.Merge(m)
	}
	for _, m := range sheets {
		if op == MeshBooleanUnion || op == MeshBooleanDifference && !slices.ContainsFunc(cutter, func(c *cadcore.PolyMesh) bool { return boundsMeet(m, c) }) {
			out.Merge(m)
		} else {
			dropped++
		}
	}
	return out, len(done), dropped, nil
}

// uniteShells adds shells to done one by one, each joined to the solids of done it unites with, and leaves the ones that only touch beside each other.
func uniteShells(done, shells []*cadcore.PolyMesh) []*cadcore.PolyMesh {
	for _, m := range shells {
		for i := 0; i < len(done); i++ {
			if !boundsMeet(m, done[i]) {
				continue
			}
			if u, err := cadcore.Boolean(m, done[i], cadcore.BoolUnion); err == nil {
				m = u
				done = slices.Delete(done, i, i+1)
				i = -1
			}
		}
		done = append(done, m)
	}
	return done
}

// boundsMeet reports whether the bounds of a and b touch or overlap.
func boundsMeet(a, b *cadcore.PolyMesh) bool {
	p, q := a.Bounds(), b.Bounds()
	return p.Min.X <= q.Max.X && q.Min.X <= p.Max.X && p.Min.Y <= q.Max.Y && q.Min.Y <= p.Max.Y && p.Min.Z <= q.Max.Z && q.Min.Z <= p.Max.Z
}
