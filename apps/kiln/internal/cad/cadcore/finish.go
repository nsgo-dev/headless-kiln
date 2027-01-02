package cadcore

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
)

const (
	// realEdgeDeg is the angle in degrees between two faces from which the edge between them is an edge of the shape rather than of the facets a curve is made of, and facetDeg the angle up to which two smooth faces no crease parts are facets of one curve all the same, as those of a cylinder of few sides are.
	realEdgeDeg = 25
	facetDeg    = 40
	// ownBevelDeg is that angle where one of the faces is of a bevel the part already has, whose faces meet the ones they join at half the angle of the edge they took away.
	ownBevelDeg = 70
	// finishRoom is the share of an edge that finishing gives the bevel at each of its ends, and of the width at which two bevels meet.
	finishRoom = 0.25
	// bevelTag marks faces a bevel made, ownBevelTag those the part already had before Finish and finishTag those Finish made.
	bevelTag, ownBevelTag, finishTag = "bevel", "own-bevel", "edge"
	// FinishTag is finishTag for what builds its edges as Finish would.
	FinishTag = finishTag
	// FluteTag marks the faces of flutes, whose ridges stay as sharp as they are.
	FluteTag = "flute"
	// chamferTag marks the chamfers a primitive was built with, which a later bevel leaves as they are.
	chamferTag = "chamfer"
)

// SkippedEdges is one run of connected edges that Finish left sharp.
type SkippedEdges struct {
	Count int
	At    Vec3 // the middle of one of the edges
}

// FinishResult says how many real edges of a part Finish found and which of them it left sharp.
type FinishResult struct {
	Edges   int
	Skipped []SkippedEdges
}

// SizeForEdges returns the size of a part whose share sets the width of its finished edges, and the widest such edge the part's thickness allows. Both follow from its volume and surface area, so they are the same however it is turned: the size is a cube's side, and lies between the thickness and the breadth of a plate or a rod.
func (m *PolyMesh) SizeForEdges() (size, widest float64) {
	rep := m.CheckTopology()
	if rep.SurfaceArea <= 0 || rep.Volume <= 0 {
		return 0, 0
	}
	thick := 6 * rep.Volume / rep.SurfaceArea
	return math.Sqrt(thick * math.Sqrt(rep.SurfaceArea/6)), 0.08 * thick
}

// FinishOptions says how Finish bevels the real edges of a part.
type FinishOptions struct {
	Width    float64
	Segments int
	Metres   float64 // how many metres the part's unit measures
	Stray    float64 // how far moving a line between the facets of a curved wall, to make room for a bevel, may cut the wall
}

// Finish returns m with its real edges bevelled and with normals that shade every face as flat or as evenly curved as it is and every bevel as round (PolyMesh.Finished). Edges are those where faces meet at realEdgeDeg or more, but not those of the facets of a curve or of a bevel m already has. It never fails: edges that hang together narrow as far as they need, and those that no width closes stay as they are and are reported. Once ctx is done it returns soon, with edges left sharp that it says nothing of.
func Finish(ctx context.Context, m *PolyMesh, opts FinishOptions) (*PolyMesh, FinishResult) {
	out := m.Clone()
	for i := range out.Faces {
		if out.Faces[i].Tag == bevelTag {
			out.Faces[i].Tag = ownBevelTag
		}
	}
	var res FinishResult
	if sel := out.realEdges(); len(sel) > 0 && opts.Width > 0 {
		res.Edges = len(sel)
		out = finishEdges(out, edgeChains(sel), BevelOptions{Width: opts.Width, Segments: opts.Segments, Clamp: true, room: finishRoom, taper: true, stray: opts.Stray, ctx: ctx}, opts.Metres, &res)
	}
	for i := range out.Faces {
		if out.Faces[i].Tag == ownBevelTag {
			out.Faces[i].Tag = bevelTag
		}
	}
	out.Finished = true
	return out, res
}

// finishEdges bevels the chains of edges of m together when the result is sound, and otherwise each half of them in turn, down to single chains, which it narrows before it gives them up.
func finishEdges(m *PolyMesh, chains [][]EdgeKey, opts BevelOptions, metres float64, res *FinishResult) *PolyMesh {
	// A bevel renumbers the vertices of what it leaves alone, so chains are carried from one to the next by the places of their vertices.
	edgesOf := func(m *PolyMesh, hs []edgeChain) []EdgeKey {
		at := map[Vec3]bool{}
		for _, h := range hs {
			maps.Copy(at, h.at)
		}
		var out []EdgeKey
		for _, e := range m.realEdges() {
			if at[m.Verts[e.A]] && at[m.Verts[e.B]] {
				out = append(out, e)
			}
		}
		return out
	}
	rings := true
	var bevel func(m *PolyMesh, hs []edgeChain) *PolyMesh
	var round func(m *PolyMesh, flat, curved []edgeChain) *PolyMesh
	bevel = func(m *PolyMesh, hs []edgeChain) *PolyMesh {
		if opts.only = edgesOf(m, hs); len(opts.only) == 0 {
			return m
		}
		tries := 2
		if len(hs) == 1 {
			tries = 5
		}
		o := opts
		moved := false
		o.moved = &moved
		for try := range tries {
			if opts.ctx.Err() != nil {
				return m
			}
			// Where the first try moved no line, the second would be the same again.
			if try == 1 && !moved {
				continue
			}
			// The first try moves the lines of curved walls out of the way; the later ones, which narrow a single chain, leave them.
			if o.still = try > 0; try > 1 {
				o.Width /= 2
			}
			flat, fres, ferr := bevelFlat(m, o)
			out, br, ok := flat, fres, false
			if ferr == nil {
				out, ok = soundBevel(m, flat, o.Width, metres)
			}
			if !ok && opts.ctx.Err() == nil {
				var err error
				out, br, err = bevelOr(m, o, func() (*PolyMesh, BevelResult, error) { return flat, fres, ferr })
				if err == nil && (ferr != nil || out != flat) && br.Width >= tightShare*o.Width {
					out, ok = soundBevel(m, out, o.Width, metres)
				}
			}
			if ok {
				if rings {
					if flat, curved := splitRings(hs, br); len(curved) > 0 {
						return round(m, flat, curved)
					}
				}
				if n := len(br.tight); n > 0 {
					res.Skipped = append(res.Skipped, SkippedEdges{Count: n, At: br.tight[0][0].Lerp(br.tight[0][1], 0.5)})
				}
				for i := range out.Faces {
					if out.Faces[i].Tag == bevelTag {
						out.Faces[i].Tag = finishTag
					}
				}
				return out
			}
		}
		if len(hs) == 1 {
			res.Skipped = append(res.Skipped, SkippedEdges{Count: hs[0].n, At: hs[0].mid})
			return m
		}
		return bevel(bevel(m, hs[:len(hs)/2]), hs[len(hs)/2:])
	}
	// round bevels the chains flat and rounds each of the seams curved with a rolling ball, or bevels it too where that fails.
	round = func(m *PolyMesh, flat, curved []edgeChain) *PolyMesh {
		rings = false
		m = bevel(m, flat)
		for _, h := range curved {
			o := opts
			o.only = edgesOf(m, []edgeChain{h})
			if out, err := roundRing(m, o, metres); err == nil {
				m = out
			} else {
				m = bevel(m, []edgeChain{h})
			}
		}
		rings = true
		return m
	}
	hs := make([]edgeChain, len(chains))
	for i, c := range chains {
		h := edgeChain{at: map[Vec3]bool{}, n: len(c), mid: m.Verts[c[0].A].Lerp(m.Verts[c[0].B], 0.5), ring: m.isRing(c)}
		for _, e := range c {
			h.at[m.Verts[e.A]], h.at[m.Verts[e.B]] = true, true
		}
		hs[i] = h
	}
	return bevel(m, hs)
}

// edgeChain is a run of connected edges by the places of their vertices.
type edgeChain struct {
	at   map[Vec3]bool
	mid  Vec3 // the middle of one of the edges
	n    int
	ring bool // the edges close a loop with no corner
}

// isRing reports whether the chain c of edges is one loop with no corner in it.
func (m *PolyMesh) isRing(c []EdgeKey) bool {
	straight := m.straightOn(c)
	for _, e := range c {
		if !straight[e.A] || !straight[e.B] {
			return false
		}
	}
	return true
}

// splitRings returns the chains that the bevel br had room for apart from the rings it narrowed, unless another bevel in the way did, which leaves a rolling ball no more room.
func splitRings(hs []edgeChain, br BevelResult) (fine, tight []edgeChain) {
	for _, h := range hs {
		on := func(p Vec3) bool { return h.at[p] }
		if h.ring && slices.ContainsFunc(br.narrow, on) && !slices.ContainsFunc(br.crowded, on) {
			tight = append(tight, h)
		} else {
			fine = append(fine, h)
		}
	}
	return fine, tight
}

// roundRing rounds the ring of edges opts.only of m, such as a hole's in a curved wall, with filletSweep, which needs no room between the lines of the wall's facets.
func roundRing(m *PolyMesh, opts BevelOptions, metres float64) (*PolyMesh, error) {
	out, _, err := filletSweep(m, opts.only, opts.Width, max(opts.Segments, 2))
	if err != nil {
		return nil, err
	}
	long := 0.0
	for _, e := range opts.only {
		long += m.length(e)
	}
	out, ok := soundBevel(m, out, opts.Width, metres)
	if !ok || math.Abs(out.CheckTopology().Volume-m.CheckTopology().Volume) > 2*opts.Width*opts.Width*long {
		return nil, fmt.Errorf("finish: rounding the ring at %v leaves no sound solid", m.Verts[opts.only[0].A])
	}
	for i := range out.Faces {
		if out.Faces[i].Tag == bevelTag {
			out.Faces[i].Tag = finishTag
		}
	}
	return out, nil
}

// soundBevel returns out, m with bevels w wide, and whether it is still a solid that does not cross itself, is m but for its edges and stays closed once exported in units of that many metres; needles thinner than an export keeps are taken out for that.
func soundBevel(m, out *PolyMesh, w, metres float64) (*PolyMesh, bool) {
	if !sameSolid(m, out) {
		return out, false
	}
	if out.exportsClosed(metres) {
		return out, true
	}
	clean := out.withoutSlivers(min(2.2*exportGrid/metres, w/10))
	if clean.exportsClosed(metres) && sameSolid(m, clean) {
		return clean, true
	}
	return out, !m.exportsClosed(metres)
}

// sameSolid reports whether out, a bevelled m, is still a solid that does not cross itself and is m but for its edges.
func sameSolid(m, out *PolyMesh) bool {
	a, b := m.CheckTopology(), out.CheckTopology()
	if !b.Watertight || b.NonManifoldEdges > 0 || b.OrientationErrors > 0 || b.Genus != a.Genus || b.Shells != a.Shells || b.Volume <= 0.5*a.Volume || b.Volume > 1.5*a.Volume {
		return false
	}
	n, _ := out.SelfIntersections()
	return n == 0
}

// realEdges returns the edges of m that are edges of the shape, in order.
func (m *PolyMesh) realEdges() []EdgeKey {
	adj := buildAdjacency(m)
	var out []EdgeKey
	for _, e := range adj.edges {
		fs := adj.edgeFaces[e]
		if len(fs) != 2 {
			continue
		}
		f, g := m.Faces[fs[0]], m.Faces[fs[1]]
		if f.Tag == finishTag || g.Tag == finishTag || f.Tag == FluteTag && g.Tag == FluteTag {
			continue
		}
		if m.cornerBetween(f, g, e, adj.faceNorms[fs[0]].Dot(adj.faceNorms[fs[1]])) {
			out = append(out, e)
		}
	}
	return out
}

// cornerBetween reports whether faces f and g, whose normals' cosine is cos, meet at e in a corner rather than in a curve.
func (m *PolyMesh) cornerBetween(f, g Face, e EdgeKey, cos float64) bool {
	limit := float64(realEdgeDeg)
	if f.Tag == ownBevelTag || g.Tag == ownBevelTag || f.Tag == chamferTag || g.Tag == chamferTag {
		limit = ownBevelDeg
	} else if f.Smooth && g.Smooth && !m.IsEdgeSharp(e.A, e.B) {
		limit = facetDeg
	}
	return cos < math.Cos((limit-1e-6)*math.Pi/180)
}

// edgeChains groups edges that share vertices, in the order of each group's first edge.
func edgeChains(edges []EdgeKey) [][]EdgeKey {
	parent := map[int]int{}
	var find func(int) int
	find = func(x int) int {
		p, ok := parent[x]
		if !ok || p == x {
			parent[x] = x
			return x
		}
		r := find(p)
		parent[x] = r
		return r
	}
	for _, e := range edges {
		a, b := find(e.A), find(e.B)
		parent[max(a, b)] = min(a, b)
	}
	number := map[int]int{}
	var out [][]EdgeKey
	for _, e := range edges {
		r := find(e.A)
		i, ok := number[r]
		if !ok {
			i = len(out)
			number[r] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], e)
	}
	return out
}

// at returns the outward or inward unit normal of s at p, whichever lies nearer to like, or like itself where s has none.
func (s *Surface) normalAt(p, like Vec3) Vec3 {
	if s.Kind == SurfaceWorked {
		return s.known(p)
	}
	d := p.Sub(s.Origin)
	along := d.Dot(s.Axis)
	radial := d.Sub(s.Axis.Scale(along))
	var n Vec3
	switch s.Kind {
	case SurfaceCylinder:
		n = radial
	case SurfaceCone:
		n = radial.Norm().Sub(s.Axis.Scale(s.Slope))
	case SurfaceSphere:
		n = d
	case SurfaceTorus:
		n = d.Sub(radial.Norm().Scale(s.Radius))
	}
	if radial.LenSq() < 1e-18*(1+d.LenSq()) && s.Kind != SurfaceSphere || n.LenSq() == 0 {
		return like
	}
	if n = n.Norm(); n.Dot(like) < 0 {
		n = n.Neg()
	}
	// An op that moved the vertices of a face it kept leaves a surface the face no longer lies on.
	if n.Dot(like) < math.Cos(facetDeg*math.Pi/180) {
		return like
	}
	return n
}

// folds returns the edges at which two faces that are flat by design, not Smooth, meet at less than realEdgeDeg and yet in no curve: a low ridge, a step or the slopes of a raised panel. The strips a twist cut a flat face into make one curve. Else only the walls of an extruded outline are flat facets of a curve, so such an edge is part of one when one of its faces turns the same way at another edge parallel to it, both to walls like itself. flat gives the face that stands for the flat a face is a piece of.
func (m *PolyMesh) folds(unit []Vec3, edgeFaces map[EdgeKey][]int, flat func(int) int) map[EdgeKey]bool {
	// turn returns the direction of e and whether the faces turn away from each other there, when f and g may be facets of one curve.
	turn := func(f, g int, e EdgeKey) (dir Vec3, convex, ok bool) {
		a, b := m.Faces[f], m.Faces[g]
		cos := unit[f].Dot(unit[g])
		if a.Smooth || b.Smooth || a.Tag != b.Tag || cos > bevelFlatCos || m.cornerBetween(a, b, e, cos) {
			return Vec3{}, false, false
		}
		dir = m.Verts[e.B].Sub(m.Verts[e.A]).Norm()
		k := slices.Index(b.Verts, e.A)
		return dir, unit[f].Cross(unit[g]).Dot(dir) > 0 == (b.Verts[(k+1)%len(b.Verts)] != e.B), true
	}
	other := func(fs []int, f int) int { return fs[0] + fs[1] - f }
	curved := make(map[EdgeKey]bool)
	type side struct {
		e      EdgeKey
		dir    Vec3
		convex bool
	}
	sides := map[int][]side{} // by flat
	for f, face := range m.Faces {
		if face.Smooth {
			continue
		}
		at := flat(f)
		for i, v := range face.Verts {
			e := MakeEdgeKey(v, face.Verts[(i+1)%len(face.Verts)])
			fs := edgeFaces[e]
			if len(fs) != 2 {
				continue
			}
			dir, convex, ok := turn(f, other(fs, f), e)
			if !ok {
				continue
			}
			for _, s := range sides[at] {
				// The pieces of a flat share an edge's line, so the same fold cut in two is not a second one.
				if s.e != e && !m.inLine(s.e, e) && s.convex == convex && math.Abs(s.dir.Dot(dir)) > 1-1e-6 {
					curved[s.e], curved[e] = true, true
				}
			}
			sides[at] = append(sides[at], side{e, dir, convex})
		}
	}
	out := make(map[EdgeKey]bool)
	for e, fs := range edgeFaces {
		if len(fs) == 2 && !m.Faces[fs[0]].Smooth && !m.Faces[fs[1]].Smooth && !(m.Faces[fs[0]].Twisted && m.Faces[fs[1]].Twisted) && !curved[e] && unit[fs[0]].Dot(unit[fs[1]]) <= bevelFlatCos {
			out[e] = true
		}
	}
	return out
}

// inLine reports whether edges e and f, which are parallel, lie on one line.
func (m *PolyMesh) inLine(e, f EdgeKey) bool {
	d := m.Verts[e.B].Sub(m.Verts[e.A])
	return m.Verts[f.A].Sub(m.Verts[e.A]).Cross(d).LenSq() < 1e-12*d.LenSq()*d.LenSq()
}

// flats returns the unit normals of the faces and the face that stands for the flat each of them is a piece of.
func (m *PolyMesh) flats(faceNorms []Vec3, edgeFaces map[EdgeKey][]int) ([]Vec3, func(int) int) {
	unit := make([]Vec3, len(m.Faces))
	parent := make([]int, len(m.Faces))
	for i, n := range faceNorms {
		unit[i], parent[i] = n.Norm(), i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for _, fs := range edgeFaces {
		if len(fs) == 2 && m.Faces[fs[0]].Tag != finishTag && m.Faces[fs[1]].Tag != finishTag && unit[fs[0]].Dot(unit[fs[1]]) > bevelFlatCos {
			a, b := find(fs[0]), find(fs[1])
			parent[max(a, b)] = min(a, b)
		}
	}
	return unit, find
}

// Pliant returns m with its flat faces marked as what bends, as a twist marks those it cuts (Face.Twisted), so that Triangulate shades the strips of one as a curve and not each as a flat of its own. Those at a low ridge stay flat, or the ridge would be gone.
func (m *PolyMesh) Pliant() *PolyMesh {
	out := m.Clone()
	norms := make([]Vec3, len(m.Faces))
	edgeFaces := make(map[EdgeKey][]int, 2*len(m.Faces))
	for i, f := range m.Faces {
		norms[i] = m.FaceNormalArea(f.Verts)
		for k, v := range f.Verts {
			e := MakeEdgeKey(v, f.Verts[(k+1)%len(f.Verts)])
			edgeFaces[e] = append(edgeFaces[e], i)
		}
	}
	unit, find := m.flats(norms, edgeFaces)
	ridged := map[int]bool{}
	for e := range m.folds(unit, edgeFaces, find) {
		a, b := m.Faces[edgeFaces[e][0]], m.Faces[edgeFaces[e][1]]
		if !m.cornerBetween(a, b, e, unit[edgeFaces[e][0]].Dot(unit[edgeFaces[e][1]])) {
			ridged[find(edgeFaces[e][0])], ridged[find(edgeFaces[e][1])] = true, true
		}
	}
	for i := range out.Faces {
		if f := &out.Faces[i]; !f.Smooth && f.Tag != finishTag && !ridged[find(i)] {
			f.Twisted = true
		}
	}
	return out
}

// finishedNormals returns the normal of every face at each of its corners, by vertex. A corner takes the mean of the faces that run on into one another there, each by the area of the flat it belongs to, so a wide face stays flat right up to a narrow curve beside it, and on a cylinder or the like by its true normal. A bevel Finish made takes the normals of the faces it joins at the edges it shares with them, so it shades from one to the other as if it were round.
func (m *PolyMesh) finishedNormals(faceNorms []Vec3, vertFaces [][]int, edgeFaces map[EdgeKey][]int) []map[int]Vec3 {
	unit, find := m.flats(faceNorms, edgeFaces)
	folds := m.folds(unit, edgeFaces, find)
	area := make([]float64, len(m.Faces))
	for i := range m.Faces {
		area[find(i)] += faceNorms[i].Len()
	}

	out := make([]map[int]Vec3, len(m.Faces))
	for i, f := range m.Faces {
		out[i] = make(map[int]Vec3, len(f.Verts))
	}
	for v, inc := range vertFaces {
		// around lists the faces that run on into f at v: a bevel's into anything beside it, others where they meet in a curve.
		around := func(start int, bevels bool) []int {
			group := []int{start}
			for i := 0; i < len(group); i++ {
				f := m.Faces[group[i]]
				if bevels && f.Tag != finishTag {
					continue
				}
				k, n := slices.Index(f.Verts, v), len(f.Verts)
				for _, w := range [2]int{f.Verts[(k+n-1)%n], f.Verts[(k+1)%n]} {
					e := MakeEdgeKey(v, w)
					for _, g := range edgeFaces[e] {
						if slices.Contains(group, g) || !bevels && (m.Faces[g].Tag == finishTag || folds[e] || m.cornerBetween(f, m.Faces[g], e, unit[group[i]].Dot(unit[g]))) {
							continue
						}
						group = append(group, g)
					}
				}
			}
			return group
		}
		mean := func(group []int, tag bool) Vec3 {
			var sum Vec3
			slices.Sort(group)
			for _, g := range group {
				if (m.Faces[g].Tag == finishTag) != tag || unit[g].LenSq() == 0 {
					continue
				}
				n := unit[g]
				if s := m.Faces[g].Surface; s != nil && !tag {
					n = s.normalAt(m.Verts[v], n)
				}
				sum = sum.Add(n.Scale(area[find(g)]))
			}
			return sum.Norm()
		}
		for _, f := range inc {
			if m.Faces[f].Tag != finishTag {
				out[f][v] = mean(around(f, false), false)
			}
		}
		for _, f := range inc {
			if m.Faces[f].Tag != finishTag {
				continue
			}
			group := around(f, true)
			var best Vec3
			nearest := math.Inf(-1)
			for _, g := range group {
				if m.Faces[g].Tag == finishTag {
					continue
				}
				if n := out[g][v]; unit[f].Dot(n) > nearest+1e-9 {
					best, nearest = n, unit[f].Dot(n)
				}
			}
			if nearest <= 0 {
				best = mean(group, true)
			}
			out[f][v] = best
		}
	}
	return out
}
