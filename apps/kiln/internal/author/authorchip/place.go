package authorchip

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// placeEnv is what placing chips on every drawable shares.
type placeEnv struct {
	opts             Options
	sizeMin, sizeMax float64
	freq, diag       float64
	b                *scenemodel.Built
	names            map[uint32]string
}

// srcTri is one triangle of a source part in world space.
type srcTri struct {
	part      int
	vi        [3]uint32
	p         [3]cadcore.Vec3
	n         cadcore.Vec3
	protected bool
	island    int
}

// featEdge is a convex edge between two source triangles.
type featEdge struct {
	a, b   cadcore.Vec3
	angle  float64
	n1, n2 cadcore.Vec3
	f1, f2 int
}

// candidate is a point on a feature edge a chip may be centred on.
type candidate struct {
	p, t, o cadcore.Vec3
	f1, f2  int
	along   float64
	key     float64
	seq     int
}

// drawWork is one drawable's triangles, topology and chips.
type drawWork struct {
	idx    int
	name   string
	d      *scenemodel.Drawable
	world  math3d.Mat4
	inv    math3d.Mat4
	flip   bool
	tris   []srcTri
	bounds cadcore.BBox

	poly       *cadcore.PolyMesh
	shells     int
	localPos   map[cadcore.Vec3]math3d.Vec3
	bvh        *cadcore.TriBVH
	islands    []uvBox
	closed     bool
	reason     string
	feats      []featEdge
	grid       map[[3]int64][]int
	cell       float64
	mark       []int
	stamp      int
	edgeLength float64
	cands      []candidate
	chips      []*chip

	cutCount     int
	cutChips     []*chip
	result       *cadcore.PolyMesh
	used         []*chip
	failed       int
	resultTris   int
	resultClosed bool
}

func newDrawWork(idx int, d *scenemodel.Drawable, name string) *drawWork {
	wm := d.Node.WorldMatrix()
	inv, ok := wm.Inverse()
	if !ok {
		return nil
	}
	w := &drawWork{idx: idx, name: name, d: d, world: wm, inv: inv, flip: det3(wm) < 0, bounds: cadcore.EmptyBBox(), cutCount: -1}
	for pi := range d.Parts {
		m := &d.Parts[pi].Mesh
		n := len(m.Positions)
		indexed := len(m.Indices) >= 3
		count := n / 3
		if indexed {
			count = len(m.Indices) / 3
		}
		for t := range count {
			var vi [3]uint32
			okTri := true
			for k := range 3 {
				vi[k] = uint32(3*t + k)
				if indexed {
					vi[k] = m.Indices[3*t+k]
				}
				okTri = okTri && int(vi[k]) < n
			}
			if !okTri {
				continue
			}
			if w.flip {
				vi[1], vi[2] = vi[2], vi[1]
			}
			var p [3]cadcore.Vec3
			for k := range 3 {
				p[k] = vec3(wm.TransformPoint(m.Positions[vi[k]]))
				w.bounds.Expand(p[k])
			}
			w.tris = append(w.tris, srcTri{part: pi, vi: vi, p: p})
		}
	}
	if len(w.tris) == 0 {
		return nil
	}
	return w
}

func det3(m math3d.Mat4) float64 {
	a, b, c := float64(m[0]), float64(m[4]), float64(m[8])
	d, e, f := float64(m[1]), float64(m[5]), float64(m[9])
	g, h, i := float64(m[2]), float64(m[6]), float64(m[10])
	return a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
}

// snapStep is the power of two nearest a millionth of diag, the grid positions are welded on.
func snapStep(diag float64) float64 {
	return math.Ldexp(1, int(math.Round(math.Log2(diag*1e-6))))
}

func snap(p cadcore.Vec3, q float64) cadcore.Vec3 {
	return cadcore.Vec3{X: math.Round(p.X/q) * q, Y: math.Round(p.Y/q) * q, Z: math.Round(p.Z/q) * q}
}

// analyse welds the drawable into a PolyMesh, checks it is a closed solid and finds the candidate chip points along its feature edges.
func (w *drawWork) analyse(env *placeEnv) error {
	q := snapStep(env.diag)
	w.localPos = make(map[cadcore.Vec3]math3d.Vec3)
	vid := make(map[cadcore.Vec3]int)
	w.poly = cadcore.NewPolyMesh()
	triVert := make([][3]int, len(w.tris))
	for ti := range w.tris {
		t := &w.tris[ti]
		for k := range 3 {
			p := snap(t.p[k], q)
			t.p[k] = p
			id, ok := vid[p]
			if !ok {
				id = w.poly.AddVert(p)
				vid[p] = id
				w.localPos[p] = w.d.Parts[t.part].Mesh.Positions[t.vi[k]]
			}
			triVert[ti][k] = id
		}
		t.n = t.p[1].Sub(t.p[0]).Cross(t.p[2].Sub(t.p[0])).Norm()
		t.protected = env.protected(w, ti)
	}
	var faceTri []int
	for ti, tv := range triVert {
		if tv[0] == tv[1] || tv[1] == tv[2] || tv[2] == tv[0] || w.tris[ti].n.LenSq() == 0 {
			continue
		}
		w.poly.AddFace(tv[:], "s"+strconv.Itoa(ti), false)
		faceTri = append(faceTri, ti)
	}
	topo := w.poly.CheckTopology()
	switch {
	case topo.BoundaryEdges > 0:
		w.reason = "not a closed solid: " + strconv.Itoa(topo.BoundaryEdges) + " open edges"
	case topo.NonManifoldEdges > 0:
		w.reason = "not a closed solid: " + strconv.Itoa(topo.NonManifoldEdges) + " non-manifold edges"
	case topo.OrientationErrors > 0:
		w.reason = "faces are wound inconsistently"
	case topo.Volume <= 0:
		w.reason = "faces are wound inward"
	}
	if w.reason != "" {
		return nil
	}
	w.closed = true
	w.shells = topo.Shells

	bt := make([]cadcore.BVHTri, 0, len(faceTri))
	for _, ti := range faceTri {
		t := w.tris[ti]
		bb := cadcore.EmptyBBox()
		for _, p := range t.p {
			bb.Expand(p)
		}
		bt = append(bt, cadcore.BVHTri{V: t.p, Normal: t.n, Bounds: bb, Index: ti})
	}
	w.bvh = cadcore.NewTriBVH(bt)
	w.islands = computeIslands(w)
	w.findEdges(faceTri, triVert, env)
	w.findCandidates(env)
	return nil
}

func (w *drawWork) findEdges(faceTri []int, triVert [][3]int, env *placeEnv) {
	type rec struct {
		a, b int
		f    [2]int
		n    int
	}
	var recs []rec
	idx := make(map[cadcore.EdgeKey]int, len(faceTri)*3/2)
	for _, ti := range faceTri {
		tv := triVert[ti]
		for k := range 3 {
			a, b := tv[k], tv[(k+1)%3]
			ek := cadcore.MakeEdgeKey(a, b)
			if i, ok := idx[ek]; ok {
				if recs[i].n == 1 {
					recs[i].f[1] = ti
				}
				recs[i].n++
				continue
			}
			idx[ek] = len(recs)
			recs = append(recs, rec{a: a, b: b, f: [2]int{ti, -1}, n: 1})
		}
	}
	minAngle := 2 * math.Pi / 180
	eps := 1e-9 * env.diag
	for _, r := range recs {
		if r.n != 2 {
			continue
		}
		t1, t2 := w.tris[r.f[0]], w.tris[r.f[1]]
		angle := math.Acos(max(-1, min(1, t1.n.Dot(t2.n))))
		if angle < minAngle {
			continue
		}
		opp := -1
		for _, v := range triVert[r.f[1]] {
			if v != r.a && v != r.b {
				opp = v
			}
		}
		pa := w.poly.Verts[r.a]
		if opp < 0 || w.poly.Verts[opp].Sub(pa).Dot(t1.n) > -eps {
			continue // concave or flat
		}
		w.feats = append(w.feats, featEdge{a: pa, b: w.poly.Verts[r.b], angle: angle, n1: t1.n, n2: t2.n, f1: r.f[0], f2: r.f[1]})
	}
	w.cell = 0.25 * (env.sizeMin + env.sizeMax)
	w.grid = make(map[[3]int64][]int)
	for ei, e := range w.feats {
		lo, hi := w.cellOf(cmin(e.a, e.b)), w.cellOf(cmax(e.a, e.b))
		if (hi[0]-lo[0]+1)*(hi[1]-lo[1]+1)*(hi[2]-lo[2]+1) > 1<<16 {
			continue
		}
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					k := [3]int64{x, y, z}
					w.grid[k] = append(w.grid[k], ei)
				}
			}
		}
	}
	w.mark = make([]int, len(w.feats))
}

func cmin(a, b cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: min(a.X, b.X), Y: min(a.Y, b.Y), Z: min(a.Z, b.Z)}
}

func cmax(a, b cadcore.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: max(a.X, b.X), Y: max(a.Y, b.Y), Z: max(a.Z, b.Z)}
}

func (w *drawWork) cellOf(p cadcore.Vec3) [3]int64 {
	return [3]int64{int64(math.Floor(p.X / w.cell)), int64(math.Floor(p.Y / w.cell)), int64(math.Floor(p.Z / w.cell))}
}

// turning is the ridge curvature at p: the dihedral angle of the convex edges within the radius, weighted by the length of each inside it over the diameter, so a sharp edge and a rounded fillet of the same turn score alike. It also returns the ridge's outward direction.
func (w *drawWork) turning(p cadcore.Vec3) (float64, cadcore.Vec3) {
	r := w.cell
	c := w.cellOf(p)
	w.stamp++
	var sum float64
	var o cadcore.Vec3
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, ei := range w.grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					if w.mark[ei] == w.stamp {
						continue
					}
					w.mark[ei] = w.stamp
					e := &w.feats[ei]
					l := clipLen(e.a, e.b, p, r)
					if l <= 0 {
						continue
					}
					sum += e.angle * l
					o = o.Add(e.n1.Add(e.n2).Scale(l))
				}
			}
		}
	}
	return sum / (2 * r), o.Norm()
}

// clipLen is the length of segment ab inside the sphere of radius r around p.
func clipLen(a, b, p cadcore.Vec3, r float64) float64 {
	d := b.Sub(a)
	l := d.Len()
	if l == 0 {
		return 0
	}
	u := d.Scale(1 / l)
	ap := p.Sub(a)
	proj := ap.Dot(u)
	perp2 := ap.LenSq() - proj*proj
	if perp2 >= r*r {
		return 0
	}
	h := math.Sqrt(r*r - perp2)
	return max(0, min(l, proj+h)-max(0, proj-h))
}

func (w *drawWork) findCandidates(env *placeEnv) {
	step := env.sizeMin * 0.5
	threshold := env.opts.Angle * math.Pi / 180
	r := rand.New(rand.NewPCG(uint64(env.opts.Seed), 0x9e3779b97f4a7c15^uint64(w.idx)))
	// Samples closer than rad to one taken from another edge off its line stand on the same ridge, such as the two edges of a narrow chamfer, which count once.
	rad := 0.6 * w.cell
	type sample struct {
		p, dir cadcore.Vec3
		edge   int
	}
	taken := make(map[[3]int64][]sample)
	cellOf := func(p cadcore.Vec3) [3]int64 {
		return [3]int64{int64(math.Floor(p.X / rad)), int64(math.Floor(p.Y / rad)), int64(math.Floor(p.Z / rad))}
	}
	near := func(p, dir cadcore.Vec3, edge int) bool {
		c := cellOf(p)
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, s := range taken[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						d := s.p.Sub(p)
						if s.edge == edge || d.LenSq() >= rad*rad {
							continue
						}
						if s.dir.Cross(dir).Len() < 0.02 && d.Cross(dir).Len() < 0.1*rad {
							continue // the next piece of the same straight edge
						}
						return true
					}
				}
			}
		}
		return false
	}
	for ei, e := range w.feats {
		if w.tris[e.f1].protected || w.tris[e.f2].protected {
			continue
		}
		d := e.b.Sub(e.a)
		l := d.Len()
		ns := max(1, int(math.Round(l/step)))
		dir := d.Scale(1 / l)
		for k := range ns {
			u, jit := r.Float64(), r.Float64()
			p := e.a.Add(d.Scale((float64(k) + 0.5) / float64(ns)))
			turn, o := w.turning(p)
			if turn < threshold || o.LenSq() == 0 {
				continue
			}
			m := 0.5 * (env.maskAt(w, e.f1, p) + env.maskAt(w, e.f2, p))
			if m <= 0 || near(p, dir, ei) {
				continue
			}
			taken[cellOf(p)] = append(taken[cellOf(p)], sample{p, dir, ei})
			along := l / float64(ns)
			w.edgeLength += along
			p = p.Add(dir.Scale((jit - 0.5) * 0.8 * along))
			t := dir.Sub(o.Scale(dir.Dot(o))).Norm()
			if t.LenSq() == 0 {
				continue
			}
			weight := m * env.cluster(p) * max(0.25, min(1.5, turn/(math.Pi/2)))
			w.cands = append(w.cands, candidate{p: p, t: t, o: o, f1: e.f1, f2: e.f2, along: along, key: math.Log(max(u, 1e-300)) / weight, seq: len(w.cands)})
		}
	}
}

// place walks the candidates in priority order and keeps the chips that fit until they cover the asked share of the edges.
func (w *drawWork) place(env *placeEnv) {
	order := make([]int, len(w.cands))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(w.cands[b].key, w.cands[a].key)
	})
	target := env.opts.Amount * w.edgeLength
	covered := 0.0
	for _, ci := range order {
		if covered >= target {
			break
		}
		c := &w.cands[ci]
		r := rand.New(rand.NewPCG(uint64(env.opts.Seed)^0x5bd1e9955bd1e995, uint64(w.idx)<<32|uint64(c.seq)))
		ch := env.makeChip(w, c, r)
		if ch == nil || !w.fit(ch, c, env) || w.overlaps(ch) {
			continue
		}
		ch.key, ch.drawable, ch.seq = c.key, w.idx, c.seq
		w.chips = append(w.chips, ch)
		covered += ch.coverage()
	}
}

func cmpChip(a, b *chip) int {
	if c := cmp.Compare(b.key, a.key); c != 0 {
		return c
	}
	if c := cmp.Compare(a.drawable, b.drawable); c != 0 {
		return c
	}
	return cmp.Compare(a.seq, b.seq)
}

// fit shrinks ch so it bites at most part way through thin walls, clears every protected face and leaves other surfaces alone, and reports whether it is still worth cutting.
func (w *drawWork) fit(ch *chip, c *candidate, env *placeEnv) bool {
	start := c.p.Sub(c.o.Scale(0.01 * env.sizeMin))
	for _, dir := range []cadcore.Vec3{c.o.Neg(), w.tris[c.f1].n.Neg(), w.tris[c.f2].n.Neg()} {
		ext := ch.extent(dir)
		if ext <= 0 {
			continue
		}
		if hit := w.bvh.Raycast(start, dir, 1e-12, ext*4); hit.Hit {
			ch.scale = min(ch.scale, 0.45*hit.Dist/ext)
		}
	}
	for ch.scale >= 0.4 && w.blocked(ch, 0.05*env.sizeMin) {
		ch.scale *= 0.8
	}
	return ch.scale >= 0.4
}

// blocked reports whether ch would cut a face it should not: a protected face, which it must not reach past, or a face across open air from the edge, such as the floor beside a raised panel or the bottom of a groove, whose plane the chip's origin stands more than margin in front of.
func (w *drawWork) blocked(ch *chip, margin float64) bool {
	pts := ch.worldPoints()
	bb := cadcore.EmptyBBox()
	for _, p := range pts {
		bb.Expand(p)
	}
	for _, ti := range w.bvh.QueryBox(bb, 0, nil) {
		t := w.tris[ti]
		if t.protected {
			for _, p := range pts {
				if p.Sub(t.p[0]).Dot(t.n) > 0 {
					return true
				}
			}
			continue
		}
		if ch.origin.Sub(t.p[0]).Dot(t.n) <= margin {
			continue
		}
		for _, p := range pts {
			if d := p.Sub(t.p[0]).Dot(t.n); d < 0 {
				q := p.Sub(t.n.Scale(d))
				bc := closestBary(q, t.p)
				if t.p[0].Scale(bc[0]).Add(t.p[1].Scale(bc[1])).Add(t.p[2].Scale(bc[2])).Sub(q).LenSq() <= margin*margin {
					return true
				}
			}
		}
	}
	return false
}

func (w *drawWork) overlaps(ch *chip) bool {
	a1, b1, r1 := ch.capsule()
	for _, o := range w.chips {
		a2, b2, r2 := o.capsule()
		if segSegDist(a1, b1, a2, b2) < 0.75*(r1+r2) {
			return true
		}
	}
	return false
}

// segSegDist is the shortest distance between segments p1q1 and p2q2.
func segSegDist(p1, q1, p2, q2 cadcore.Vec3) float64 {
	d1, d2, r := q1.Sub(p1), q2.Sub(p2), p1.Sub(p2)
	a, e, f := d1.Dot(d1), d2.Dot(d2), d2.Dot(r)
	var s, t float64
	switch {
	case a <= 1e-30 && e <= 1e-30:
	case a <= 1e-30:
		t = max(0, min(1, f/e))
	default:
		c := d1.Dot(r)
		if e <= 1e-30 {
			s = max(0, min(1, -c/a))
		} else {
			b := d1.Dot(d2)
			den := a*e - b*b
			if den > 1e-30 {
				s = max(0, min(1, (b*f-c*e)/den))
			}
			t = (b*s + f) / e
			if t < 0 {
				t, s = 0, max(0, min(1, -c/a))
			} else if t > 1 {
				t, s = 1, max(0, min(1, (b-c)/a))
			}
		}
	}
	return p1.Add(d1.Scale(s)).Sub(p2.Add(d2.Scale(t))).Len()
}

// protected reports whether a protect rule covers triangle ti.
func (env *placeEnv) protected(w *drawWork, ti int) bool {
	t := w.tris[ti]
	for _, p := range env.opts.Protect {
		if p.Material != "" {
			if env.materialMatches(&w.d.Parts[t.part], []string{p.Material}) {
				return true
			}
			continue
		}
		if t.n.Dot(p.Axis) >= math.Cos(30*math.Pi/180) {
			return true
		}
	}
	return false
}

func (env *placeEnv) materialMatches(p *scenemodel.Part, names []string) bool {
	own := []string{p.MaterialExportName()}
	if n := env.names[p.MaterialID]; n != "" {
		own = append(own, n)
	}
	for _, n := range names {
		for _, o := range own {
			if strings.EqualFold(n, o) {
				return true
			}
		}
	}
	return false
}

// maskAt is the -mask value in [0, 1] at point p of triangle ti.
func (env *placeEnv) maskAt(w *drawWork, ti int, p cadcore.Vec3) float64 {
	mk := env.opts.Mask
	if mk.Kind == MaskNone {
		return 1
	}
	t := w.tris[ti]
	part := &w.d.Parts[t.part]
	m := &part.Mesh
	bc := closestBary(p, t.p)
	switch mk.Kind {
	case MaskMaterial:
		if env.materialMatches(part, mk.Names) {
			return 1
		}
		return 0
	case MaskAttr:
		a, ok := m.Custom[mk.Attr]
		if !ok || a.Components < 1 {
			return 0
		}
		var v float64
		for k := range 3 {
			v += bc[k] * float64(a.Data[int(t.vi[k])*a.Components])
		}
		return clamp01(v)
	case MaskColor:
		cols := part.VertexColors
		if len(cols) != len(m.Positions) {
			cols = m.LinearColors
		}
		if len(cols) != len(m.Positions) {
			return 1
		}
		var v float64
		for k := range 3 {
			c := cols[t.vi[k]]
			v += bc[k] * (0.2126*float64(c.X) + 0.7152*float64(c.Y) + 0.0722*float64(c.Z))
		}
		return clamp01(v)
	case MaskTexture:
		if len(m.UVs) != len(m.Positions) {
			return 0
		}
		var u, v float64
		for k := range 3 {
			uv := m.UVs[t.vi[k]]
			u += bc[k] * float64(uv.X)
			v += bc[k] * float64(uv.Y)
		}
		return sampleLuma(mk, u, v)
	}
	return 1
}

func clamp01(v float64) float64 { return max(0, min(1, v)) }

func sampleLuma(mk Mask, u, v float64) float64 {
	b := mk.Texture.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	x := (u-math.Floor(u))*float64(w) - 0.5
	y := (v-math.Floor(v))*float64(h) - 0.5
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	at := func(ix, iy int) float64 {
		ix, iy = ((ix%w)+w)%w, ((iy%h)+h)%h
		r, g, bl, _ := mk.Texture.At(b.Min.X+ix, b.Min.Y+iy).RGBA()
		return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535
	}
	ix, iy := int(x0), int(y0)
	return (at(ix, iy)*(1-fx)+at(ix+1, iy)*fx)*(1-fy) + (at(ix, iy+1)*(1-fx)+at(ix+1, iy+1)*fx)*fy
}

// cluster is seeded value noise that gathers chips into the exposed stretches of an edge, as wear does, leaving others clean.
func (env *placeEnv) cluster(p cadcore.Vec3) float64 {
	n := valueNoise(p.Scale(env.freq), uint64(env.opts.Seed))
	s := clamp01((n - 0.3) / 0.4)
	return 0.1 + 0.9*s*s*(3-2*s)
}

func valueNoise(p cadcore.Vec3, seed uint64) float64 {
	x0, y0, z0 := math.Floor(p.X), math.Floor(p.Y), math.Floor(p.Z)
	fx, fy, fz := p.X-x0, p.Y-y0, p.Z-z0
	sx, sy, sz := fx*fx*(3-2*fx), fy*fy*(3-2*fy), fz*fz*(3-2*fz)
	h := func(dx, dy, dz int64) float64 {
		v := uint64(int64(x0)+dx)*0x9e3779b97f4a7c15 ^ uint64(int64(y0)+dy)*0xc2b2ae3d27d4eb4f ^ uint64(int64(z0)+dz)*0x165667b19e3779f9 ^ seed*0xd6e8feb86659fd93
		v ^= v >> 33
		v *= 0xff51afd7ed558ccd
		v ^= v >> 33
		return float64(v>>11) / float64(1<<53)
	}
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	return lerp(
		lerp(lerp(h(0, 0, 0), h(1, 0, 0), sx), lerp(h(0, 1, 0), h(1, 1, 0), sx), sy),
		lerp(lerp(h(0, 0, 1), h(1, 0, 1), sx), lerp(h(0, 1, 1), h(1, 1, 1), sx), sy), sz)
}

// closestBary is the barycentric coordinates of the point of triangle t nearest p.
func closestBary(p cadcore.Vec3, t [3]cadcore.Vec3) [3]float64 {
	a, b, c := t[0], t[1], t[2]
	ab, ac, ap := b.Sub(a), c.Sub(a), p.Sub(a)
	d1, d2 := ab.Dot(ap), ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return [3]float64{1, 0, 0}
	}
	bp := p.Sub(b)
	d3, d4 := ab.Dot(bp), ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return [3]float64{0, 1, 0}
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return [3]float64{1 - v, v, 0}
	}
	cp := p.Sub(c)
	d5, d6 := ab.Dot(cp), ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{1 - w, 0, w}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return [3]float64{0, 1 - w, w}
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return [3]float64{1 - v - w, v, w}
}

// planeBary is the barycentric coordinates of p projected onto the plane of triangle t, unclamped.
func planeBary(p cadcore.Vec3, t [3]cadcore.Vec3) [3]float64 {
	v0, v1, v2 := t[1].Sub(t[0]), t[2].Sub(t[0]), p.Sub(t[0])
	d00, d01, d11 := v0.Dot(v0), v0.Dot(v1), v1.Dot(v1)
	d20, d21 := v2.Dot(v0), v2.Dot(v1)
	den := d00*d11 - d01*d01
	if math.Abs(den) < 1e-30 {
		return [3]float64{1, 0, 0}
	}
	v := (d11*d20 - d01*d21) / den
	w := (d00*d21 - d01*d20) / den
	return [3]float64{1 - v - w, v, w}
}
