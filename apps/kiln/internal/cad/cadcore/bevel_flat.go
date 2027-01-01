package cadcore

import (
	"fmt"
	"math"
	"slices"
)

// flatOutlines is a mesh whose flat regions are whole again, for bevelEdges: each face of the mesh is one closed outline of a region, a hole's running the other way round, so a corner of the bevel sees the region's own edges and not those of the convex pieces a boolean cuts it into. Pieces are of all sizes, and one that ends partway along an edge clamps the whole bevel to its own width.
type flatOutlines struct {
	mesh *PolyMesh
	sel  []EdgeKey
	// norm is the normal of each outline's region, which an outline of a hole does not give itself, and region the region's number.
	norm   []Vec3
	region []int
	// whole says a region is one face of the input, which needs no cutting into faces again, and outer says an outline runs round its region rather than round a hole in it.
	whole, outer []bool
	// chain numbers the connected selected edges by their vertices, -1 for a vertex of none. Each chain is as wide as its own edges allow and limit, set by bevelFlat, lets it be; width is what bevelEdges applied.
	chain        []int
	limit, width []float64
	// folded holds the chains whose bevels met or crossed in a flat region the last time bevelEdges ran.
	folded map[int]bool
	// wide holds those of folded that are at least half as wide as the widest at the same spot, so a taper narrows what takes up the room there and not a corner far off that fits.
	wide map[int]bool
	// search says bevelFlat is only after folded, so bevelEdges makes no faces.
	search bool
	// run numbers the connected selected edges by their vertices as chain does at first, and crowded holds the vertices at which the bevels of two such runs met or crossed.
	run     []int
	crowded map[int]bool
}

// flatten returns the outlines of m's flat regions, with the edges sel that bound them.
func (m *PolyMesh) flatten(sel []EdgeKey) *flatOutlines {
	type halfEdge struct{ a, b int }
	heFace := make(map[halfEdge]int, len(m.Faces)*4)
	area := make([]Vec3, len(m.Faces))
	norm := make([]Vec3, len(m.Faces))
	for fi, f := range m.Faces {
		for i, a := range f.Verts {
			heFace[halfEdge{a, f.Verts[(i+1)%len(f.Verts)]}] = fi
		}
		area[fi] = m.FaceNormalArea(f.Verts)
		norm[fi] = area[fi].Norm()
	}
	isSel := make(map[EdgeKey]bool, len(sel))
	for _, e := range sel {
		l, okL := heFace[halfEdge{e.A, e.B}]
		r, okR := heFace[halfEdge{e.B, e.A}]
		isSel[e] = !(okL && okR && norm[l].Dot(norm[r]) > bevelFlatCos)
	}

	region := make([]int, len(m.Faces))
	for i := range region {
		region[i] = -1
	}
	type outline struct {
		verts        []int
		region, face int
	}
	var outlines []outline
	regions := 0
	var norms []Vec3
	o := &flatOutlines{}
	for seed := range m.Faces {
		if region[seed] >= 0 {
			continue
		}
		faces := []int{seed}
		region[seed] = regions
		fs := m.Faces[seed]
		for i := 0; i < len(faces); i++ {
			vs := m.Faces[faces[i]].Verts
			for k, a := range vs {
				g, ok := heFace[halfEdge{vs[(k+1)%len(vs)], a}]
				if !ok || region[g] >= 0 {
					continue
				}
				fg := m.Faces[g]
				if fg.Tag != fs.Tag || fg.Material != fs.Material || fg.Smooth != fs.Smooth || fg.Surface != fs.Surface || norm[g].Dot(norm[seed]) <= bevelFlatCos || norm[g].Dot(norm[faces[i]]) <= bevelFlatCos {
					continue
				}
				region[g] = regions
				faces = append(faces, g)
			}
		}
		// next steps from half-edge a-b of a face of the region to the one the region's outline leaves b by.
		next := func(a, b int) (int, int) {
			fi := heFace[halfEdge{a, b}]
			for {
				vs := m.Faces[fi].Verts
				c := vs[(slices.Index(vs, b)+1)%len(vs)]
				g, ok := heFace[halfEdge{c, b}]
				if !ok || region[g] != region[seed] {
					return b, c
				}
				fi = g
			}
		}
		var found []outline
		simple := true
		seen := make(map[halfEdge]bool)
		var sum Vec3
		for _, fi := range faces {
			sum = sum.Add(area[fi])
			vs := m.Faces[fi].Verts
			for k, a := range vs {
				b := vs[(k+1)%len(vs)]
				if g, ok := heFace[halfEdge{b, a}]; seen[halfEdge{a, b}] || ok && region[g] == region[seed] {
					continue
				}
				var ring []int
				on := make(map[int]bool)
				for x, y := a, b; !seen[halfEdge{x, y}]; x, y = next(x, y) {
					seen[halfEdge{x, y}] = true
					simple = simple && !on[x]
					on[x] = true
					ring = append(ring, x)
				}
				found = append(found, outline{ring, regions, fi})
			}
		}
		if len(faces) == 1 || !simple || len(found) == 0 {
			// A region whose outline passes a vertex twice keeps its pieces, since a corner is known by its face and vertex.
			for i, fi := range faces {
				if i > 0 {
					regions++
				}
				region[fi] = regions
				outlines = append(outlines, outline{slices.Clone(m.Faces[fi].Verts), regions, fi})
				norms = append(norms, norm[fi])
				o.whole = append(o.whole, true)
			}
		} else {
			for _, l := range found {
				outlines = append(outlines, l)
				norms = append(norms, sum.Norm())
			}
			o.whole = append(o.whole, false)
		}
		regions++
	}

	// A vertex between just two outlines that both run straight on through it, their edges either side alike, is no corner.
	sharp := make(map[EdgeKey]float64, len(m.SharpEdges))
	for k, w := range m.SharpEdges {
		sharp[k] = w
	}
	at := make([][]int, len(m.Verts))
	for i, l := range outlines {
		for _, v := range l.verts {
			at[v] = append(at[v], i)
		}
	}
	for v, on := range at {
		if len(on) != 2 || on[0] == on[1] {
			continue
		}
		p, q := &outlines[on[0]], &outlines[on[1]]
		if len(p.verts) < 4 || len(q.verts) < 4 {
			continue
		}
		ip, iq := slices.Index(p.verts, v), slices.Index(q.verts, v)
		u, w := p.verts[(ip+len(p.verts)-1)%len(p.verts)], p.verts[(ip+1)%len(p.verts)]
		uv, vw := MakeEdgeKey(u, v), MakeEdgeKey(v, w)
		if q.verts[(iq+1)%len(q.verts)] != u || q.verts[(iq+len(q.verts)-1)%len(q.verts)] != w || isSel[uv] != isSel[vw] || !isSel[uv] && sharp[uv] != sharp[vw] {
			continue
		}
		along := m.Verts[w].Sub(m.Verts[u])
		t := m.Verts[v].Sub(m.Verts[u]).Dot(along) / along.LenSq()
		if t <= 0 || t >= 1 || m.Verts[u].Add(along.Scale(t)).Sub(m.Verts[v]).LenSq() > coplanarApexEps*coplanarApexEps {
			continue
		}
		p.verts, q.verts = slices.Delete(p.verts, ip, ip+1), slices.Delete(q.verts, iq, iq+1)
		uw := MakeEdgeKey(u, w)
		if isSel[uv] {
			isSel[uw] = true
		}
		if s := sharp[uv]; s > 0 {
			sharp[uw] = s
		}
	}

	d := NewPolyMesh()
	remap := make([]int, len(m.Verts))
	for i := range remap {
		remap[i] = -1
	}
	for i, l := range outlines {
		ring := make([]int, len(l.verts))
		for k, v := range l.verts {
			if remap[v] < 0 {
				remap[v] = d.AddVert(m.Verts[v])
			}
			ring[k] = remap[v]
		}
		src := m.Faces[l.face]
		fi := d.AddFace(ring, src.Tag, src.Smooth)
		d.Faces[fi].Material, d.Faces[fi].Surface, d.Faces[fi].Twisted = src.Material, src.Surface, src.Twisted
		o.region = append(o.region, l.region)
		o.outer = append(o.outer, d.FaceNormalArea(ring).Dot(norms[i]) > 0)
	}
	for _, l := range outlines {
		for k, a := range l.verts {
			b := l.verts[(k+1)%len(l.verts)]
			if a > b {
				continue
			}
			e := MakeEdgeKey(a, b)
			if s := sharp[e]; s > 0 {
				d.SetEdgeSharp(remap[a], remap[b], s)
			}
			if isSel[e] {
				o.sel = append(o.sel, MakeEdgeKey(remap[a], remap[b]))
			}
		}
	}
	slices.SortFunc(o.sel, compareEdgeKey)
	o.mesh, o.norm = d, norms
	o.numberChains(false)
	o.run, o.crowded = o.chain, map[int]bool{}
	return o
}

// numberChains groups the vertices of the selected edges that share a width: those of a chain of edges, or with each every vertex on its own.
func (o *flatOutlines) numberChains(each bool) {
	d := o.mesh
	o.limit = nil

	// Number the chains in the order of their lowest vertices.
	parent := make([]int, len(d.Verts))
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	on := make([]bool, len(d.Verts))
	for _, e := range o.sel {
		if a, b := find(e.A), find(e.B); !each {
			parent[max(a, b)] = min(a, b)
		}
		on[e.A], on[e.B] = true, true
	}
	number := make(map[int]int)
	o.chain = make([]int, len(d.Verts))
	for v := range o.chain {
		o.chain[v] = -1
		if on[v] {
			r := find(v)
			if _, ok := number[r]; !ok {
				number[r] = len(number)
				o.limit = append(o.limit, math.Inf(1))
			}
			o.chain[v] = number[r]
		}
	}
}

// bevelFlat is bevelEdges on the outlines of m's flat regions, each chain of edges as wide as it can be on its own. Where two bevels would meet or cross in a flat region, as those of a bore and of a pocket beside it, the chains they belong to stop at nine tenths of the width at which they touch.
func bevelFlat(m *PolyMesh, opts BevelOptions) (*PolyMesh, BevelResult, error) {
	o := m.flatten(opts.edges(m))
	if !opts.Clamp {
		return bevelEdges(o.mesh, opts, o)
	}
	o.search = true
	stopped := func() error {
		if opts.ctx == nil {
			return nil
		}
		return opts.ctx.Err()
	}
	if opts.taper {
		if !opts.still {
			moved := o.clearCorners(opts.Width, opts.stray)
			if opts.moved != nil {
				*opts.moved = moved
			}
		}
		o.numberChains(true)
		// The room each corner has sets the widths to start from.
		if _, _, err := bevelEdges(o.mesh, opts, o); err != nil {
			return nil, BevelResult{}, err
		}
		copy(o.limit, o.width)
		o.even(opts.Width)
	}

	// Halve the way between a width that fits and one that does not, for every chain that ever folds.
	const steps = 10
	fits, folds := make([]float64, len(o.limit)), make([]float64, len(o.limit))
	for range 3 * steps {
		if err := stopped(); err != nil {
			return nil, BevelResult{}, err
		}
		if _, _, err := bevelEdges(o.mesh, opts, o); err != nil {
			return nil, BevelResult{}, err
		}
		if len(o.folded) == 0 && !slices.ContainsFunc(folds, func(w float64) bool { return w > 0 }) {
			break
		}
		for c := range folds {
			switch {
			case o.folded[c]:
				folds[c] = o.width[c]
			case folds[c] > 0:
				fits[c] = o.width[c]
			default:
				continue
			}
			o.limit[c] = (fits[c] + folds[c]) / 2
		}
		if opts.taper {
			o.even(opts.Width)
		}
	}
	for c := range folds {
		if folds[c] > 0 {
			o.limit[c] = 0.9 * fits[c]
			if opts.room > 0 {
				o.limit[c] = 2 * opts.room * fits[c]
			}
			if opts.taper {
				o.limit[c] = max(o.limit[c], 0.01*opts.Width)
			}
		}
	}
	if opts.taper {
		o.taper(opts.Width)
	}
	o.search = false
	for range 3 * steps {
		if err := stopped(); err != nil {
			return nil, BevelResult{}, err
		}
		out, res, err := bevelEdges(o.mesh, opts, o)
		if err != nil || len(o.folded) == 0 {
			if opts.taper && err == nil {
				for _, e := range o.sel {
					if max(o.width[o.chain[e.A]], o.width[o.chain[e.B]]) < tightShare*opts.Width {
						res.tight = append(res.tight, [2]Vec3{o.mesh.Verts[e.A], o.mesh.Verts[e.B]})
					}
					for _, v := range [2]int{e.A, e.B} {
						if o.width[o.chain[v]] < 0.5*opts.Width {
							res.narrow = append(res.narrow, o.mesh.Verts[v])
						}
					}
				}
				for v := range o.mesh.Verts {
					if o.crowded[v] {
						res.crowded = append(res.crowded, o.mesh.Verts[v])
					}
				}
			}
			return out, res, err
		}
		in := o.folded
		if opts.taper {
			in = o.wide
		}
		for c := range in {
			o.limit[c] = 0.8 * o.width[c]
		}
	}
	return nil, BevelResult{}, fmt.Errorf("bevel: no width keeps the bevels of neighbouring edges apart")
}

const (
	// taperSlope is the most a tapered bevel's width changes along its edge, as a share of the length it changes over, and tightShare the share of the width asked for below which an edge is as good as sharp.
	taperSlope = 0.3
	tightShare = 0.1
)

// clearCorners moves the lines between the facets of a curved wall away from the selected edges beside them that a bevel w wide would reach past, as where a notch is cut just beside such a line. A line moves in the plane of the facet it moves over and stays parallel to itself, so only one whose ends both lie partway along selected edges can, and it takes along the lines that share an end with it. No line moves so far that the wall is cut more than stray deep where the line was. It reports whether any moved.
func (o *flatOutlines) clearCorners(w, stray float64) bool {
	d := o.mesh
	straight := d.straightOn(o.sel)
	isSel := make(map[EdgeKey]bool, len(o.sel))
	next := make([][]int, len(d.Verts)) // by selected edges
	for _, e := range o.sel {
		isSel[e] = true
		next[e.A], next[e.B] = append(next[e.A], e.B), append(next[e.B], e.A)
	}
	beside := map[EdgeKey][]int{} // the outlines either side of a line
	lines := make([][]EdgeKey, len(d.Verts))
	var all []EdgeKey
	for fi, f := range d.Faces {
		for i, a := range f.Verts {
			e := MakeEdgeKey(a, f.Verts[(i+1)%len(f.Verts)])
			if isSel[e] {
				continue
			}
			if beside[e] == nil {
				all = append(all, e)
				lines[e.A], lines[e.B] = append(lines[e.A], e), append(lines[e.B], e)
			}
			beside[e] = append(beside[e], fi)
		}
	}
	// into returns the unit vector from line e into outline fi, square to e, and how much farther than it need be the nearest selected edge of fi is from e.
	into := func(e EdgeKey, fi int) (Vec3, float64) {
		vs := d.Faces[fi].Verts
		along := d.Verts[e.B].Sub(d.Verts[e.A]).Norm()
		side := o.norm[fi].Cross(along)
		if vs[(slices.Index(vs, e.A)+1)%len(vs)] != e.B {
			side = side.Neg()
		}
		spare := math.Inf(1)
		for _, x := range vs {
			if len(next[x]) == 0 || x == e.A || x == e.B {
				continue
			}
			need := 1.05 * w / straightRoom
			if straight[x] {
				need = 0.5 * w
			}
			if gap := d.Verts[x].Sub(d.Verts[e.A]).Dot(side); gap > 0 {
				spare = min(spare, gap-need)
			}
		}
		return side, spare
	}
	moved, shifted := make([]bool, len(d.Verts)), false
	for _, first := range all {
		if len(beside[first]) != 2 {
			continue
		}
		side, ahead := into(first, beside[first][0])
		_, behind := into(first, beside[first][1])
		if ahead < behind {
			side, ahead = into(first, beside[first][1])
			_, behind = into(first, beside[first][0])
		}
		if behind >= 0 {
			continue
		}
		// Where neither side has all the room it needs, the line goes halfway.
		by := -behind
		if ahead < by {
			by = (ahead - behind) / 2
		}
		along := d.Verts[first.B].Sub(d.Verts[first.A]).Norm()
		half := math.Sqrt(max(0, 1-o.norm[beside[first][0]].Dot(o.norm[beside[first][1]])) / 2) // the sine of half the angle the wall turns by at the line
		type mover struct {
			v, to int
			step  float64 // how far to is from v that way
		}
		var with []mover
		in := map[int]bool{}
		queue := []EdgeKey{first}
		seen := map[EdgeKey]bool{first: true}
		ok := true
		for i := 0; i < len(queue) && ok; i++ {
			for _, v := range [2]int{queue[i].A, queue[i].B} {
				if in[v] {
					continue
				}
				in[v] = true
				if !straight[v] || moved[v] {
					ok = false
					break
				}
				a, b := next[v][0], next[v][1]
				step := d.Verts[a].Sub(d.Verts[v]).Dot(side)
				if s := d.Verts[b].Sub(d.Verts[v]).Dot(side); s > step {
					a, b, step = b, a, s
				}
				by = min(by, 0.85*step)
				// Moved by t, the line leaves a facet from the line behind it, back away, that cuts no more than 2*half*t*back/(t+back) off the wall where it was.
				back := d.Verts[b].Sub(d.Verts[v])
				if q := back.Sub(along.Scale(back.Dot(along))).Len(); 2*half*q > stray {
					by = min(by, stray*q/(2*half*q-stray))
				}
				with = append(with, mover{v, a, step})
				for _, e := range lines[v] {
					if !seen[e] {
						seen[e] = true
						queue = append(queue, e)
					}
				}
			}
		}
		if !ok || by <= 0 {
			continue
		}
		at := make([]Vec3, len(with))
		for i, g := range with {
			at[i] = d.Verts[g.v].Lerp(d.Verts[g.to], by/g.step)
		}
		for i, g := range with {
			d.Verts[g.v], moved[g.v] = at[i], true
			shifted = true
		}
	}
	return shifted
}

// even lowers the limits of the vertices of the selected edges, each a chain of its own, to at most w and to widths that rise from a tight spot no faster than taperSlope along the edges, and returns them by vertex.
func (o *flatOutlines) even(w float64) []float64 {
	d := o.mesh
	at := make([]float64, len(d.Verts))
	near := make([][]EdgeKey, len(d.Verts))
	var queue []int
	for _, e := range o.sel {
		for _, v := range [2]int{e.A, e.B} {
			if near[v] == nil {
				at[v] = min(w, o.limit[o.chain[v]])
				queue = append(queue, v)
			}
			near[v] = append(near[v], e)
		}
	}
	for i := 0; i < len(queue); i++ {
		v := queue[i]
		for _, e := range near[v] {
			u := e.A + e.B - v
			if most := at[v] + taperSlope*d.length(e); at[u] > most*(1+1e-9) {
				at[u] = most
				queue = append(queue, u)
			}
		}
	}
	for v, c := range o.chain {
		if c >= 0 {
			o.limit[c] = at[v]
		}
	}
	return at
}

// length returns the length of edge e.
func (m *PolyMesh) length(e EdgeKey) float64 { return m.Verts[e.A].Sub(m.Verts[e.B]).Len() }

// taper evens out the widths that the vertices of the selected edges have room for and adds a vertex to every edge along which the full width, w, is reached well before its other end, so the rest of the edge has it.
func (o *flatOutlines) taper(w float64) {
	d := o.mesh
	at := o.even(w)
	split := map[EdgeKey][]int{} // from A to B
	var sel []EdgeKey
	for _, e := range o.sel {
		l := d.length(e)
		a, b := (w-at[e.A])/taperSlope, (w-at[e.B])/taperSlope
		if a+b > 0.8*l || max(a, b) < 0.3*w/taperSlope {
			sel = append(sel, e)
			continue
		}
		prev := e.A
		for i, t := range [2]float64{a, l - b} {
			if [2]float64{a, b}[i] < 0.3*w/taperSlope {
				continue
			}
			v := d.AddVert(d.Verts[e.A].Lerp(d.Verts[e.B], t/l))
			at = append(at, w)
			split[e] = append(split[e], v)
			sel = append(sel, MakeEdgeKey(prev, v))
			prev = v
		}
		sel = append(sel, MakeEdgeKey(prev, e.B))
	}
	if len(split) > 0 {
		for fi := range d.Faces {
			vs := d.Faces[fi].Verts
			var ring []int
			for i, a := range vs {
				b := vs[(i+1)%len(vs)]
				ring = append(ring, a)
				in := slices.Clone(split[MakeEdgeKey(a, b)])
				if a > b {
					slices.Reverse(in)
				}
				ring = append(ring, in...)
			}
			d.Faces[fi].Verts = ring
		}
		slices.SortFunc(sel, compareEdgeKey)
		o.sel = sel
	}
	o.numberChains(true)
	for v, c := range o.chain {
		if c >= 0 {
			o.limit[c] = at[v]
		}
	}
}

// flatRing is one outline of a flat region of the bevelled mesh, with the vertex of the outlines' mesh each of its corners comes from.
type flatRing struct {
	verts, from []int
	outline     int
}

// dedup removes corners that repeat the one before.
func (r *flatRing) dedup() {
	var vs, from []int
	for i, v := range r.verts {
		if v != r.verts[(i+len(r.verts)-1)%len(r.verts)] {
			vs, from = append(vs, v), append(from, r.from[i])
		}
	}
	r.verts, r.from = vs, from
}

// fillFlat adds the faces of the regions whose bevelled outlines are rings to out, cutting a region of several faces, or of an outline round a hole, into convex ones, and notes in folded the chains whose bevels meet or cross in a region. It adds nothing when one does, or while bevelFlat searches.
func (o *flatOutlines) fillFlat(out *PolyMesh, rings []flatRing) error {
	o.folded, o.wide = map[int]bool{}, map[int]bool{}
	fold := func(vs ...int) {
		most := 0.0
		for _, v := range vs {
			if c := o.chain[v]; c >= 0 {
				o.folded[c] = true
				most = max(most, o.width[c])
			}
		}
		for _, v := range vs {
			if c := o.chain[v]; c >= 0 && o.width[c] >= 0.5*most {
				o.wide[c] = true
			}
		}
	}
	s := normScale(o.mesh.Bounds())
	type part struct {
		rings  []flatRing
		pts    [][]Vec2
		region int
	}
	var parts []part
	for i := 0; i < len(rings); {
		j := i + 1
		for j < len(rings) && o.region[rings[j].outline] == o.region[rings[i].outline] {
			j++
		}
		p := part{rings: rings[i:j], region: o.region[rings[i].outline]}
		i = j
		u, v := o.norm[p.rings[0].outline].basis()
		sides := 0
		var ids [][]int
		for ri := range p.rings {
			r := &p.rings[ri]
			r.dedup()
			pts := make([]Vec2, len(r.verts))
			for k, vi := range r.verts {
				q := out.Verts[vi]
				pts[k] = Vec2{q.Dot(u) * s, q.Dot(v) * s}
			}
			p.pts, ids = append(p.pts, pts), append(ids, r.verts)
			sides += len(pts)
			if len(pts) < 3 || (signedArea2D(pts) > 0) != o.outer[r.outline] {
				fold(o.mesh.Faces[r.outline].Verts...)
			}
		}
		if !o.whole[p.region] || sides > 4 {
			CrossingSides(p.pts, ids, func(r, i, s, j int) {
				a, b := o.reaching(out, &p.rings[r], i, &p.rings[s], j), o.reaching(out, &p.rings[s], j, &p.rings[r], i)
				if a == nil && b == nil {
					f, g := p.rings[r].from, p.rings[s].from
					a = []int{f[i], f[(i+1)%len(f)], g[j], g[(j+1)%len(g)]}
				}
				fold(slices.Concat(a, b)...)
				for _, v := range a {
					for _, w := range b {
						if v < len(o.run) && w < len(o.run) && o.run[v] >= 0 && o.run[w] >= 0 && o.run[v] != o.run[w] {
							o.crowded[v], o.crowded[w] = true, true
						}
					}
				}
			})
		}
		parts = append(parts, p)
	}
	if len(o.folded) > 0 || o.search {
		return nil
	}
	for _, p := range parts {
		src := o.mesh.Faces[p.rings[0].outline]
		add := func(vs ...int) {
			fi := out.AddFace(vs, src.Tag, src.Smooth)
			out.Faces[fi].Material, out.Faces[fi].Surface, out.Faces[fi].Twisted = src.Material, src.Surface, src.Twisted
		}
		if o.whole[p.region] {
			add(p.rings[0].verts...)
			continue
		}
		var outer []Vec2
		var holes [][]Vec2
		var verts, inner []int
		for i, r := range p.rings {
			if o.outer[r.outline] {
				outer, verts = p.pts[i], r.verts
			} else {
				holes, inner = append(holes, p.pts[i]), append(inner, r.verts...)
			}
		}
		if outer == nil {
			return fmt.Errorf("bevel: a flat face at %v has no outline", out.Verts[p.rings[0].verts[0]])
		}
		tris, err := FillOutlines(outer, holes)
		if err != nil {
			return fmt.Errorf("bevel: %w", err)
		}
		verts = slices.Concat(verts, inner)
		for _, t := range tris {
			add(verts[t[0]], verts[t[1]], verts[t[2]])
		}
	}
	return nil
}

// reaching returns the vertices whose widths have a part in side i of ring r crossing side j of ring q: both ends of a bevelled edge, but only an end nearby of a line that no bevel runs along.
func (o *flatOutlines) reaching(out *PolyMesh, r *flatRing, i int, q *flatRing, j int) []int {
	a, b := r.from[i], r.from[(i+1)%len(r.from)]
	if _, sel := slices.BinarySearchFunc(o.sel, MakeEdgeKey(a, b), compareEdgeKey); a == b || sel {
		return []int{a, b}
	}
	from, to := out.Verts[q.verts[j]], out.Verts[q.verts[(j+1)%len(q.verts)]]
	along := to.Sub(from)
	var near []int
	for _, v := range [2]int{a, b} {
		c := o.chain[v]
		if c < 0 {
			continue
		}
		t := max(0, min(1, o.mesh.Verts[v].Sub(from).Dot(along)/along.LenSq()))
		if o.mesh.Verts[v].Sub(from.Lerp(to, t)).Len() < 3*o.width[c] {
			near = append(near, v)
		}
	}
	return near
}

// basis returns two unit vectors that make a right-handed frame with unit vector n.
func (n Vec3) basis() (Vec3, Vec3) {
	a := Vec3{X: 1}
	if math.Abs(n.X) > 0.9 {
		a = Vec3{Y: 1}
	}
	u := n.Cross(a).Norm()
	return u, n.Cross(u)
}
