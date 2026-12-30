package sceneexportstep

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// brep is one object's closed, manifold triangles in the file's Z-up frame and unit, grouped into the faces, edges and vertices EncodeSTEP writes.
type brep struct {
	o      sceneexportsolid.SolidObject
	p      [][3]float64
	tol    float64
	normal [][3]float64
	area   []float64
	// thin marks the triangles no higher than coordinates are rounded, whose normals are noise.
	thin []bool
	// adj[3*t+k] is the triangle across edge k of t, from vertex k to k+1.
	adj   []int
	surfs []stepSurface

	faces []brepFace
	// half maps each directed boundary edge to the face whose loop runs along it.
	half map[[2]int32]int
	// edges holds the curves; seg maps each directed boundary edge to the curve it lies on.
	edges []brepEdge
	seg   map[[2]int32]edgeUse
	// chord holds the vertices of curved faces that lie on a facet's chord rather than on the surface.
	chord map[int32]bool
}

// brepFace is one ADVANCED_FACE: a plane, or a curved surface with sense telling whether the outward side of its triangles is the surface's outward side. Its first loop is the outer one and the rest are holes; a curved face that wraps around its axis is cut open along seam edges, which its loop runs along once each way.
type brepFace struct {
	tris     []int
	surf     stepSurface
	sense    bool
	loops    [][]int32
	area     float64
	material int
	group    int
	// chords are the face's boundary vertices on a facet's chord rather than on its surface.
	chords []int32
}

// brepEdge is one EDGE_CURVE from vertex from to vertex to along the mesh vertices verts.
type brepEdge struct {
	from, to int32
	curve    stepCurve
}

// edgeUse places a directed mesh edge on curve edge: forward when it runs from the edge's start, and first when it is the first piece of the edge in that direction.
type edgeUse struct {
	edge    int
	forward bool
	first   bool
}

// newBrep builds the faces and edges of o scaled to the file unit by scale. Each run of triangles that surfs places on one curved surface becomes one face on it when every vertex lies on the surface, the triangles face one way about it and every edge it shares with another face lies on a line, circle or ellipse of both; otherwise its triangles are written as planar facets, as is everything else.
func newBrep(o sceneexportsolid.SolidObject, scale float64) (*brep, error) {
	b := &brep{o: o, p: make([][3]float64, len(o.Pos))}
	for i, v := range o.Pos {
		b.p[i] = scenecore1.ZUp(v, scale)
	}
	reach := 0.0
	for _, p := range b.p {
		reach = max(reach, math.Abs(p[0]), math.Abs(p[1]), math.Abs(p[2]))
	}
	b.tol = max(objectSize(o)*scale, reach) * 1e-6
	n := len(o.Tris)
	b.normal = make([][3]float64, n)
	b.area = make([]float64, n)
	b.thin = make([]bool, n)
	for i, t := range o.Tris {
		c := scenecore3.Cross3(scenecore3.Sub3(b.p[t[1]], b.p[t[0]]), scenecore3.Sub3(b.p[t[2]], b.p[t[0]]))
		l := scenesculpt.Norm3(c)
		b.area[i] = l / 2
		if l > 0 {
			b.normal[i] = scenesculpt.Scale3(c, 1/l)
		}
		longest := 0.0
		for k := range 3 {
			longest = max(longest, scenesculpt.Norm3(scenecore3.Sub3(b.p[t[(k+1)%3]], b.p[t[k]])))
		}
		b.thin[i] = l <= longest*b.tol/5
	}
	b.adj = make([]int, 3*n)
	half := make(map[[2]int32]int, 3*n)
	for i, t := range o.Tris {
		for k := range 3 {
			half[[2]int32{t[k], t[(k+1)%3]}] = i
		}
	}
	for i, t := range o.Tris {
		for k := range 3 {
			b.adj[3*i+k] = half[[2]int32{t[(k+1)%3], t[k]}]
		}
	}
	for _, s := range o.Surfaces {
		b.surfs = append(b.surfs, fileSurface(s, scale))
	}

	// Group the triangles of each curved surface into connected runs of one material.
	groupOf := make([]int, n)
	for i := range groupOf {
		groupOf[i] = -1
	}
	var groups [][]int
	for t := range n {
		if o.Surf == nil || o.Surf[t] < 0 || groupOf[t] >= 0 {
			continue
		}
		g := len(groups)
		run := []int{t}
		groupOf[t] = g
		for q := 0; q < len(run); q++ {
			for k := range 3 {
				u := b.adj[3*run[q]+k]
				if groupOf[u] < 0 && o.Surf[u] == o.Surf[t] && o.Mat[u] == o.Mat[t] {
					groupOf[u] = g
					run = append(run, u)
				}
			}
		}
		slices.Sort(run)
		groups = append(groups, run)
	}
	curved := make([]*brepFace, len(groups))
	for g, run := range groups {
		if f, ok := b.curvedFace(run, &b.surfs[o.Surf[run[0]]]); ok {
			f.group = g
			curved[g] = &f
		}
	}
	// A curved face falls back to facets when one of its edges is no exact curve; that changes the edges of its neighbours, so repeat until every edge is exact.
	for {
		flat := make([]bool, n)
		for t := range n {
			flat[t] = groupOf[t] < 0 || curved[groupOf[t]] == nil
		}
		faces, err := b.planarFaces(flat)
		if err != nil {
			return nil, err
		}
		b.chord = map[int32]bool{}
		for _, f := range curved {
			if f != nil {
				faces = append(faces, *f)
				for _, v := range f.chords {
					b.chord[v] = true
				}
			}
		}
		b.faces = faces
		failed := b.BuildEdges()
		if len(failed) == 0 {
			return b, nil
		}
		for _, g := range failed {
			curved[g] = nil
		}
	}
}

// curvedFace makes the triangles run, all on s, one face of s: it checks that their vertices lie on s and that they face one way about it, and cuts the run open along seams where it wraps around the axis, or around a torus's tube.
func (b *brep) curvedFace(run []int, s *stepSurface) (brepFace, bool) {
	f := brepFace{tris: run, surf: *s, material: b.o.Mat[run[0]], group: -1}
	in := map[int]bool{}
	for _, t := range run {
		in[t] = true
	}
	out, back := 0, 0
	for _, t := range run {
		if b.thin[t] {
			continue
		}
		f.area += b.area[t]
		tr := b.o.Tris[t]
		c := scenesculpt.Scale3(scenecore1.Add3(scenecore1.Add3(b.p[tr[0]], b.p[tr[1]]), b.p[tr[2]]), 1.0/3)
		switch d := scenecore3.Dot3(b.normal[t], s.Normal(c)); {
		case d > 0:
			out++
		case d < 0:
			back++
		}
	}
	if out > 0 && back > 0 || out+back == 0 {
		return f, false
	}
	f.sense = out > 0

	cut := map[scenecore3.TopoEdge]bool{}
	seams := []func(p [3]float64, tol float64) (float64, bool){s.theta}
	if s.kind == SurfaceTorus {
		seams = append(seams, s.phi)
	}
	for i, angle := range seams {
		if b.unwraps(run, in, nil, angle) {
			continue
		}
		// Try the reference direction first, then the angle of each vertex in turn.
		var tries []float64
		tries = append(tries, 0)
		for _, t := range run {
			for _, v := range b.o.Tris[t] {
				if a, ok := angle(b.p[v], b.tol); ok && len(tries) < 9 && !slices.Contains(tries, a) {
					tries = append(tries, a)
				}
			}
		}
		found := false
		for _, a0 := range tries {
			c := b.seamEdges(run, in, s, i == 1, a0)
			if len(c) > 0 && b.unwraps(run, in, c, angle) {
				for e := range c {
					cut[e] = true
				}
				if i == 0 && a0 != 0 {
					// The surface's reference direction follows the seam.
					y := scenecore3.Cross3(s.a, s.ref)
					f.surf.ref = scenecore1.Add3(scenesculpt.Scale3(s.ref, math.Cos(a0)), scenesculpt.Scale3(y, math.Sin(a0)))
				}
				found = true
				break
			}
		}
		if !found {
			return f, false
		}
	}
	loops, ok := b.traceLoops(run, in, cut)
	if !ok {
		return f, false
	}
	chords, ok := b.onSurface(run, loops, s)
	if !ok {
		return f, false
	}
	// A seam must end on the face's boundary or on the axis, never inside the face.
	ends := map[int32]int{}
	for e := range cut {
		ends[int32(e.A)]++
		ends[int32(e.B)]++
	}
	rim := map[int32]bool{}
	for _, loop := range loops {
		for k, a := range loop {
			if !cut[scenecore5.MakeTopoEdge(int(a), int(loop[(k+1)%len(loop)]))] {
				rim[a] = true
				rim[loop[(k+1)%len(loop)]] = true
			}
		}
	}
	for v, c := range ends {
		if _, ok := s.theta(b.p[v], b.tol); c == 1 && !rim[v] && ok {
			return f, false
		}
	}
	// The outer loop is the one that runs along the seams, or else the widest.
	best, bestSize := 0, -1.0
	for i, loop := range loops {
		size := 0.0
		lo, hi := b.p[loop[0]], b.p[loop[0]]
		for k, v := range loop {
			for c := range 3 {
				lo[c], hi[c] = min(lo[c], b.p[v][c]), max(hi[c], b.p[v][c])
			}
			if cut[scenecore5.MakeTopoEdge(int(v), int(loop[(k+1)%len(loop)]))] {
				size = math.Inf(1)
			}
		}
		size = max(size, scenesculpt.Norm3(scenecore3.Sub3(hi, lo)))
		if size > bestSize {
			best, bestSize = i, size
		}
	}
	loops[0], loops[best] = loops[best], loops[0]
	f.loops = loops
	f.chords = chords
	return f, true
}

// onSurface checks that every vertex of run lies on s, except runs of boundary vertices that lie on the straight segment between their on-surface neighbours along a loop: a boolean leaves these where a faceted cutter's diagonal crossed the cut, and the exact edge passes by them. It returns those chord vertices.
func (b *brep) onSurface(run []int, loops [][]int32, s *stepSurface) ([]int32, bool) {
	off := map[int32]bool{}
	for _, t := range run {
		for _, v := range b.o.Tris[t] {
			if s.Dist(b.p[v]) > b.tol {
				off[v] = true
			}
		}
	}
	var chords []int32
	for _, loop := range loops {
		n := len(loop)
		for k, v := range loop {
			if !off[v] || off[loop[(k+n-1)%n]] {
				continue
			}
			// v starts a run of off-surface vertices; it must end at an on-surface vertex in line with the one before it.
			a := b.p[loop[(k+n-1)%n]]
			j := k
			for off[loop[j%n]] {
				j++
				if j-k >= n {
					return nil, false
				}
			}
			pts := [][3]float64{a}
			for i := k; i <= j; i++ {
				pts = append(pts, b.p[loop[i%n]])
			}
			if !fitLine(pts, nil, b.tol) {
				return nil, false
			}
			for i := k; i < j; i++ {
				chords = append(chords, loop[i%n])
				delete(off, loop[i%n])
			}
		}
	}
	return chords, len(off) == 0
}

// seamEdges lists the edges between two triangles of run that lie where angle is a0: on the half-plane from the axis toward a0 for the angle about the axis, or on the circle where a torus's tube angle is a0.
func (b *brep) seamEdges(run []int, in map[int]bool, s *stepSurface, tube bool, a0 float64) map[scenecore3.TopoEdge]bool {
	y := scenecore3.Cross3(s.a, s.ref)
	dir := scenecore1.Add3(scenesculpt.Scale3(s.ref, math.Cos(a0)), scenesculpt.Scale3(y, math.Sin(a0)))
	onAxis := func(p [3]float64) bool {
		_, rho, _ := s.Radial(p)
		return rho <= b.tol
	}
	on := func(p [3]float64) bool {
		h, rho, d := s.Radial(p)
		if tube {
			u, w := rho-s.r, h
			return math.Abs(u*math.Sin(a0)-w*math.Cos(a0)) <= b.tol && u*math.Cos(a0)+w*math.Sin(a0) >= 0
		}
		if rho <= b.tol {
			return true
		}
		return math.Abs(rho*scenecore3.Dot3(d, scenecore3.Cross3(s.a, dir))) <= b.tol && scenecore3.Dot3(d, dir) > 0
	}
	out := map[scenecore3.TopoEdge]bool{}
	for _, t := range run {
		tr := b.o.Tris[t]
		for k := range 3 {
			u := b.adj[3*t+k]
			if !in[u] {
				continue
			}
			pa, pb := b.p[tr[k]], b.p[tr[(k+1)%3]]
			if on(pa) && on(pb) && (tube || !onAxis(pa) || !onAxis(pb)) {
				out[scenecore5.MakeTopoEdge(int(tr[k]), int(tr[(k+1)%3]))] = true
			}
		}
	}
	return out
}

// unwraps reports whether the triangles of run, joined across the edges cut leaves whole, can be given one continuous value of angle at every corner, which fails when they wrap around.
func (b *brep) unwraps(run []int, in map[int]bool, cut map[scenecore3.TopoEdge]bool, angle func(p [3]float64, tol float64) (float64, bool)) bool {
	corner := map[int][3]float64{}
	raw := func(v int32) float64 {
		a, ok := angle(b.p[v], b.tol)
		if !ok {
			return math.NaN()
		}
		return a
	}
	for _, start := range run {
		if _, seen := corner[start]; seen {
			continue
		}
		tr := b.o.Tris[start]
		var cv [3]float64
		base := -1
		for k := range 3 {
			cv[k] = raw(tr[k])
			if base < 0 && !math.IsNaN(cv[k]) {
				base = k
			}
		}
		for k := range 3 {
			if base >= 0 && !math.IsNaN(cv[k]) {
				cv[k] = cv[base] + wrapAngle(cv[k]-cv[base])
			}
		}
		corner[start] = cv
		queue := []int{start}
		for len(queue) > 0 {
			t := queue[0]
			queue = queue[1:]
			tt := b.o.Tris[t]
			for k := range 3 {
				u := b.adj[3*t+k]
				a, c := tt[k], tt[(k+1)%3]
				if !in[u] || cut[scenecore5.MakeTopoEdge(int(a), int(c))] {
					continue
				}
				va, vc := corner[t][k], corner[t][(k+1)%3]
				tu := b.o.Tris[u]
				if cu, seen := corner[u]; seen {
					for j := range 3 {
						want := math.NaN()
						switch tu[j] {
						case a:
							want = va
						case c:
							want = vc
						}
						if !math.IsNaN(want) && !math.IsNaN(cu[j]) && math.Abs(cu[j]-want) > 1e-3 {
							return false
						}
					}
					continue
				}
				var cu [3]float64
				for j := range 3 {
					switch tu[j] {
					case a:
						cu[j] = va
					case c:
						cu[j] = vc
					default:
						r := raw(tu[j])
						switch {
						case math.IsNaN(r):
							cu[j] = r
						case !math.IsNaN(va):
							cu[j] = va + wrapAngle(r-raw(a))
						case !math.IsNaN(vc):
							cu[j] = vc + wrapAngle(r-raw(c))
						default:
							cu[j] = r
						}
					}
				}
				corner[u] = cu
				queue = append(queue, u)
			}
		}
	}
	return true
}

// traceLoops walks the boundary of run, where the next triangle is outside it or across a cut edge, into loops that keep the run on their left; at a vertex the boundary passes more than once, it turns through the run's own triangles to find the way on.
func (b *brep) traceLoops(run []int, in map[int]bool, cut map[scenecore3.TopoEdge]bool) ([][]int32, bool) {
	type he struct{ t, k int }
	tris := b.o.Tris
	boundary := func(h he) bool {
		tr := tris[h.t]
		return !in[b.adj[3*h.t+h.k]] || cut[scenecore5.MakeTopoEdge(int(tr[h.k]), int(tr[(h.k+1)%3]))]
	}
	used := map[he]bool{}
	var loops [][]int32
	for _, t := range run {
		for k := range 3 {
			start := he{t, k}
			if used[start] || !boundary(start) {
				continue
			}
			var loop []int32
			cur := start
			for steps := 0; ; steps++ {
				if steps > 3*len(run) || used[cur] {
					return nil, false
				}
				used[cur] = true
				loop = append(loop, tris[cur.t][cur.k])
				v := tris[cur.t][(cur.k+1)%3]
				nx := he{cur.t, (cur.k + 1) % 3}
				for turns := 0; !boundary(nx); turns++ {
					if turns > len(run) {
						return nil, false
					}
					// Cross the edge from v to w into the triangle beyond, and take its edge leaving v.
					w := tris[nx.t][(nx.k+1)%3]
					u := b.adj[3*nx.t+nx.k]
					j := slices.Index(tris[u][:], v)
					if j < 0 || tris[u][(j+2)%3] != w {
						return nil, false
					}
					nx = he{u, j}
				}
				cur = nx
				if cur == start {
					break
				}
			}
			loops = append(loops, loop)
		}
	}
	return loops, len(loops) > 0
}

// planarFaces groups the triangles flat marks into planar faces. A face grows from its largest triangle over neighbours of the same material whose vertices all lie within tol of the seed's plane and whose normals agree; a thin triangle joins the first face whose plane holds it, whatever its material, and is a face of its own only when none does. A group whose boundary touches itself at a vertex, or does not have exactly one outer loop, is split back into its triangles.
func (b *brep) planarFaces(flat []bool) ([]brepFace, error) {
	o := b.o
	n := len(o.Tris)
	order := make([]int, 0, n)
	for i := range n {
		if flat[i] {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(x, y int) int {
		switch {
		case b.thin[x] != b.thin[y]:
			if b.thin[y] {
				return -1
			}
			return 1
		case b.area[x] > b.area[y]:
			return -1
		case b.area[x] < b.area[y]:
			return 1
		}
		return 0
	})
	region := make([]int, n)
	for i := range region {
		region[i] = -1
		if !flat[i] {
			region[i] = -2
		}
	}
	var faces []brepFace
	for _, seed := range order {
		if region[seed] >= 0 {
			continue
		}
		if b.area[seed] == 0 {
			t := o.Tris[seed]
			p := o.Pos[t[0]]
			return nil, fmt.Errorf("scene: step: object %q has a zero-area triangle at (%g, %g, %g) that no planar face holds", o.Name, p.X, p.Y, p.Z)
		}
		rid := len(faces)
		nrm := b.normal[seed]
		d := scenecore3.Dot3(nrm, b.p[o.Tris[seed][0]])
		onPlane := func(t int) bool {
			if !b.thin[t] && (o.Mat[t] != o.Mat[seed] || scenecore3.Dot3(b.normal[t], nrm) < 1-1e-6) {
				return false
			}
			for _, v := range o.Tris[t] {
				if math.Abs(scenecore3.Dot3(nrm, b.p[v])-d) > b.tol {
					return false
				}
			}
			return true
		}
		group := []int{seed}
		region[seed] = rid
		for q := 0; q < len(group); q++ {
			t := group[q]
			for k := range 3 {
				if u := b.adj[3*t+k]; region[u] == -1 && onPlane(u) {
					region[u] = rid
					group = append(group, u)
				}
			}
		}
		slices.Sort(group)
		if f, ok := b.faceLoops(region, group); ok {
			faces = append(faces, f)
			continue
		}
		// Split the group back into its triangles, each its own face; a thin one is left for another face to take.
		kept := group[:0]
		for _, t := range group {
			if b.thin[t] && t != seed {
				region[t] = -1
				continue
			}
			kept = append(kept, t)
		}
		for i, t := range kept {
			region[t] = len(faces) + i
		}
		for _, t := range kept {
			f, _ := b.faceLoops(region, []int{t})
			faces = append(faces, f)
		}
	}
	return faces, nil
}

// faceLoops traces the boundary of the triangles group, which region marks as one face, into an outer loop followed by hole loops; it reports false when the boundary touches itself at a vertex or does not make exactly one outer loop.
func (b *brep) faceLoops(region []int, group []int) (brepFace, bool) {
	o := b.o
	f := brepFace{tris: group, material: o.Mat[group[0]], group: -1}
	rid := region[group[0]]
	var nsum [3]float64
	next := map[int32]int32{}
	var starts []int32
	for _, t := range group {
		tr := o.Tris[t]
		nsum = scenecore1.Add3(nsum, scenecore3.Cross3(scenecore3.Sub3(b.p[tr[1]], b.p[tr[0]]), scenecore3.Sub3(b.p[tr[2]], b.p[tr[0]])))
		for k := range 3 {
			if region[b.adj[3*t+k]] == rid {
				continue
			}
			a := tr[k]
			if _, dup := next[a]; dup {
				return f, false
			}
			next[a] = tr[(k+1)%3]
			starts = append(starts, a)
		}
	}
	l := scenesculpt.Norm3(nsum)
	f.area = l / 2
	nrm := scenesculpt.Scale3(nsum, 1/l)
	f.surf = stepSurface{planar: true, o: b.p[o.Tris[group[0]][0]], a: nrm}
	used := map[int32]bool{}
	var outer []int32
	var holes [][]int32
	for _, s := range starts {
		if used[s] {
			continue
		}
		var loop []int32
		v := s
		for !used[v] {
			used[v] = true
			loop = append(loop, v)
			nv, ok := next[v]
			if !ok {
				return f, false
			}
			v = nv
		}
		if v != s || len(loop) < 3 {
			return f, false
		}
		// Newell's area about the face normal, measured from the loop's first vertex so that small loops far from the origin keep their sign: positive for the outer loop, negative for a hole.
		var a [3]float64
		for k, v := range loop {
			a = scenecore1.Add3(a, scenecore3.Cross3(scenecore3.Sub3(b.p[v], b.p[s]), scenecore3.Sub3(b.p[loop[(k+1)%len(loop)]], b.p[s])))
		}
		if scenecore3.Dot3(a, nrm) > 0 {
			if outer != nil {
				return f, false
			}
			outer = loop
		} else {
			holes = append(holes, loop)
		}
	}
	if outer == nil {
		return f, false
	}
	f.loops = append([][]int32{outer}, holes...)
	f.sense = true
	return f, true
}

// buildEdges splits the faces' boundaries into chains of mesh edges between the same two faces, ending where three or more boundary edges meet or the neighbouring face changes, and fits each chain with exact curves; it returns the curved face groups along chains no exact curve fits.
func (b *brep) BuildEdges() []int {
	b.half = map[[2]int32]int{}
	for fi, f := range b.faces {
		for _, loop := range f.loops {
			for k, a := range loop {
				b.half[[2]int32{a, loop[(k+1)%len(loop)]}] = fi
			}
		}
	}
	nbr := map[int32][]int32{}
	for e := range b.half {
		nbr[e[0]] = append(nbr[e[0]], e[1])
	}
	key := func(a, c int32) [2]int {
		f, g := b.half[[2]int32{a, c}], b.half[[2]int32{c, a}]
		return [2]int{min(f, g), max(f, g)}
	}
	verts := make([]int32, 0, len(nbr))
	for v := range nbr {
		slices.Sort(nbr[v])
		verts = append(verts, v)
	}
	slices.Sort(verts)
	corner := map[int32]bool{}
	for _, v := range verts {
		ns := nbr[v]
		corner[v] = len(ns) != 2 || key(v, ns[0]) != key(v, ns[1])
	}
	done := map[scenecore3.TopoEdge]bool{}
	var chains [][]int32
	walk := func(v, w int32) {
		chain := []int32{v, w}
		done[scenecore5.MakeTopoEdge(int(v), int(w))] = true
		for prev, cur := v, w; !corner[cur]; {
			nx := nbr[cur][0]
			if nx == prev {
				nx = nbr[cur][1]
			}
			done[scenecore5.MakeTopoEdge(int(cur), int(nx))] = true
			chain = append(chain, nx)
			prev, cur = cur, nx
		}
		chains = append(chains, chain)
	}
	for _, v := range verts {
		if !corner[v] {
			continue
		}
		for _, w := range nbr[v] {
			if !done[scenecore5.MakeTopoEdge(int(v), int(w))] {
				walk(v, w)
			}
		}
	}
	// What is left are closed chains with no corner; each starts at its lowest vertex that is on the surfaces.
	for _, v := range verts {
		if corner[v] || b.chord[v] {
			continue
		}
		if w := nbr[v][0]; !done[scenecore5.MakeTopoEdge(int(v), int(w))] {
			corner[v] = true
			walk(v, w)
		}
	}

	b.edges = b.edges[:0]
	b.seg = map[[2]int32]edgeUse{}
	failed := map[int]bool{}
	for _, chain := range chains {
		f, g := b.half[[2]int32{chain[0], chain[1]}], b.half[[2]int32{chain[1], chain[0]}]
		pieces, ok := b.fitChain(chain, &b.faces[f].surf, &b.faces[g].surf)
		if !ok {
			for _, fi := range [2]int{f, g} {
				if gi := b.faces[fi].group; gi >= 0 {
					failed[gi] = true
				}
			}
			continue
		}
		for _, pc := range pieces {
			id := len(b.edges)
			b.edges = append(b.edges, brepEdge{from: chain[pc.i], to: chain[pc.j], curve: pc.curve})
			for k := pc.i; k < pc.j; k++ {
				b.seg[[2]int32{chain[k], chain[k+1]}] = edgeUse{edge: id, forward: true, first: k == pc.i}
				b.seg[[2]int32{chain[k+1], chain[k]}] = edgeUse{edge: id, first: k == pc.j-1}
			}
		}
	}
	out := make([]int, 0, len(failed))
	for g := range failed {
		out = append(out, g)
	}
	slices.Sort(out)
	return out
}

// chainPiece is the curve of chain points i to j.
type chainPiece struct {
	i, j  int
	curve stepCurve
}

// fitChain finds exact curves for the chain between faces on s1 and s2: one line or conic for the whole chain when one fits, or else the straight runs of a chain whose segments lie on both surfaces, as between two planes.
func (b *brep) fitChain(chain []int32, s1, s2 *stepSurface) ([]chainPiece, bool) {
	pts := make([][3]float64, len(chain))
	for i, v := range chain {
		pts[i] = b.p[v]
	}
	closed := chain[0] == chain[len(chain)-1]
	var on []*stepSurface
	for _, s := range [2]*stepSurface{s1, s2} {
		if !s.planar {
			on = append(on, s)
		}
	}
	last := len(chain) - 1
	if len(on) > 0 {
		// Chord vertices are passed by: the curve need only run through the others, which include both ends.
		var kept [][3]float64
		for i, v := range chain {
			if b.chord[v] && i > 0 && i < last {
				continue
			}
			kept = append(kept, pts[i])
		}
		if !closed && fitLine(kept, on, b.tol) {
			return []chainPiece{{0, last, stepCurve{line: true}}}, true
		}
		both := []*stepSurface{s1, s2}
		for _, c := range conicCandidates(kept, closed, s1, s2, b.tol) {
			if cc, ok := fitConic(c, kept, closed, both, b.tol); ok {
				return []chainPiece{{0, last, cc}}, true
			}
		}
	}
	// Straight runs, each as long as the points stay on one line within a tenth of the tolerance.
	var pieces []chainPiece
	for i := 0; i < last; {
		j := i + 1
		for j < last && fitLine(pts[i:j+2], on, b.tol*0.1) {
			j++
		}
		if !fitLine(pts[i:j+1], on, b.tol) {
			return nil, false
		}
		pieces = append(pieces, chainPiece{i, j, stepCurve{line: true}})
		i = j
	}
	return pieces, len(pieces) > 0
}
