package cadhand

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// Folds says how a cloth falls.
type Folds struct {
	// Count is how many folds lie side by side, 0 for what suits its size, and Depth how far they stand out to each side, 0 likewise.
	Count, Depth float64
	// Along is the way the folds run, zero for down.
	Along cadcore.Vec3
	Seed  int64
	// Name makes one cloth fall unlike the next.
	Name string
}

// FoldAt is how far a fold of depth 1 stands out at u, counted in folds across the cloth, and t, from 0 where it is held to 1 at its free end. No two folds are alike, each opens towards the free end, and the valleys are narrower than the crests.
func FoldAt(u, t float64, name string, seed int64) float64 {
	draw := func(n uint64) float64 { return expr.Unit("folds/"+name, seed, n) }
	w := u + .12*math.Sin(2*math.Pi*(.31*u+draw(1))) + .03*math.Sin(2*math.Pi*(.73*u+draw(2))) + .08*t*math.Sin(2*math.Pi*(.43*u+draw(3)))
	// The size of a fold goes from that of one to that of the next.
	k := math.Floor(w)
	s := w - k
	s = s * s * (3 - 2*s)
	size := func(k float64) float64 { return .6 + .4*draw(uint64(int64(k)+1000)) }
	a := size(k)*(1-s) + size(k+1)*s
	c := math.Cos(2 * math.Pi * w)
	open := .1 + .9*math.Pow(min(max(t, 0), 1), .7)
	return a * open * (c + .22*(c*c-.5))
}

// Sheet is one piece of cloth: the front of a thin part, as an open surface, and how thick it is.
type Sheet struct {
	front *cadcore.PolyMesh
	// flat are the front's vertices before it was laid in folds, and bend is where the folds take place q of the flat front, whose way out is up, and the way out of it there, nil without any.
	flat  []cadcore.Vec3
	bend  func(q, up cadcore.Vec3) (cadcore.Vec3, cadcore.Vec3)
	thick float64
	wide  float64
	// across is the way from fold to fold, pitch how far apart they are, tall how long they hang and rise how far a hem stands out at least, to clear the flat cells of the cloth.
	across            cadcore.Vec3
	pitch, tall, rise float64
	body              *cadcore.PolyMesh
}

// NewSheet takes m for cloth, or returns nil where m is no thin sheet.
func NewSheet(m *cadcore.PolyMesh) *Sheet {
	rep := m.CheckTopology()
	if rep.SurfaceArea <= 0 || rep.Volume <= 0 {
		return nil
	}
	t := 2 * rep.Volume / rep.SurfaceArea
	f := frameOf(m)
	if t > .2*f.half[1] {
		return nil
	}
	// A ray from a face of the front or the back is soon through, and one from the border goes far behind.
	tree := cadcore.BuildMeshBVH(m)
	side := make([]bool, len(m.Faces))
	beside := make(map[cadcore.EdgeKey][]int, 2*len(m.Faces))
	size := make([]float64, len(m.Faces))
	for i := range m.Faces {
		vs := m.Faces[i].Verts
		tri := m.TriangulateFace(vs)[0]
		c := m.Verts[tri[0]].Add(m.Verts[tri[1]]).Add(m.Verts[tri[2]]).Scale(1. / 3)
		n := m.FaceNormalArea(vs)
		size[i] = n.Len() / 2
		in := n.Norm().Neg()
		h := tree.Raycast(c, in, 1e-6*f.half[0], 2.6*t)
		side[i] = h.Hit && h.Normal.Dot(in) > .7
		for k, a := range vs {
			e := cadcore.MakeEdgeKey(a, vs[(k+1)%len(vs)])
			beside[e] = append(beside[e], i)
		}
	}
	// The front is what hangs together with the largest face without going over the border.
	first := -1
	for i, a := range size {
		if side[i] && (first < 0 || a > size[first]) {
			first = i
		}
	}
	if first < 0 {
		return nil
	}
	in := make([]bool, len(m.Faces))
	in[first] = true
	group := []int{first}
	for k := 0; k < len(group); k++ {
		vs := m.Faces[group[k]].Verts
		for q, a := range vs {
			for _, g := range beside[cadcore.MakeEdgeKey(a, vs[(q+1)%len(vs)])] {
				if side[g] && !in[g] {
					in[g] = true
					group = append(group, g)
				}
			}
		}
	}
	slices.Sort(group)
	out := &Sheet{front: cadcore.NewPolyMesh(), wide: 2 * f.half[1], body: m}
	at := map[int]int{}
	area := 0.0
	for _, g := range group {
		area += size[g]
		vs := make([]int, len(m.Faces[g].Verts))
		for k, v := range m.Faces[g].Verts {
			if _, ok := at[v]; !ok {
				at[v] = out.front.AddVert(m.Verts[v])
			}
			vs[k] = at[v]
		}
		q := out.front.AddFace(vs, "", true)
		out.front.Faces[q].Material = m.Faces[g].Material
	}
	// What is no sheet has a front that is not half of it.
	if area < .3*rep.SurfaceArea || area > .6*rep.SurfaceArea {
		return nil
	}
	out.thick = rep.Volume / area
	out.flat = out.front.Verts
	return out
}

// Body is the cloth as a solid, thinner than the part was where its folds are too tight for that.
func (s *Sheet) Body() *cadcore.PolyMesh {
	if s.bend == nil {
		return s.body
	}
	up := s.normals()
	m := s.solid(up)
	for range 5 {
		if n, _ := m.SelfIntersections(); n == 0 {
			break
		}
		s.thick *= .6
		m = s.solid(up)
	}
	return m
}

func (s *Sheet) solid(up []cadcore.Vec3) *cadcore.PolyMesh {
	n := len(s.front.Verts)
	m := cadcore.NewPolyMesh()
	m.Finished = true
	for _, p := range s.front.Verts {
		m.AddVert(p)
	}
	for i, p := range s.front.Verts {
		m.AddVert(p.Sub(up[i].Scale(s.thick)))
	}
	beside := map[[2]int]bool{}
	for _, f := range s.front.Faces {
		back := make([]int, len(f.Verts))
		for k, v := range f.Verts {
			back[len(back)-1-k] = v + n
			beside[[2]int{v, f.Verts[(k+1)%len(f.Verts)]}] = true
		}
		m.Faces[m.AddFace(f.Verts, "", true)].Material = f.Material
		m.Faces[m.AddFace(back, "", true)].Material = f.Material
	}
	for _, f := range s.front.Faces {
		for k, a := range f.Verts {
			if b := f.Verts[(k+1)%len(f.Verts)]; !beside[[2]int{b, a}] {
				m.Faces[m.AddFace([]int{b, a, a + n, b + n}, "", true)].Material = f.Material
			}
		}
	}
	return m
}

// normals are those of the front at its vertices.
func (s *Sheet) normals() []cadcore.Vec3 {
	up := make([]cadcore.Vec3, len(s.front.Verts))
	for _, f := range s.front.Faces {
		n := s.front.FaceNormalArea(f.Verts)
		for _, v := range f.Verts {
			up[v] = up[v].Add(n)
		}
	}
	for i := range up {
		up[i] = up[i].Norm()
	}
	return up
}

// foldCuts is how many cells of a cloth go over one fold, and pieces of its hem. With fewer the crests have edges.
const foldCuts = 12

// Fold lays the pieces of one cloth in folds.
func Fold(ss []*Sheet, o Folds) {
	all := cadcore.NewPolyMesh()
	for _, s := range ss {
		all.Merge(s.front)
	}
	f := frameOf(all)
	n := f.axes[2]
	along := o.Along
	if along.LenSq() == 0 {
		along = cadcore.Vec3{Y: -1}
	}
	down := along.Sub(n.Scale(along.Dot(n)))
	if down.Len() < .3 {
		// One that lies flat falls along its shorter side.
		down = f.axes[1]
	}
	if down = down.Norm(); down.Y > 1e-9 {
		// It hangs from its upper end.
		down = down.Neg()
	}
	side := n.Cross(down)
	lo, hi := cadcore.Vec2{X: math.Inf(1), Y: math.Inf(1)}, cadcore.Vec2{X: math.Inf(-1), Y: math.Inf(-1)}
	for _, p := range all.Verts {
		x, y := p.Dot(side), p.Dot(down)
		lo.X, lo.Y, hi.X, hi.Y = min(lo.X, x), min(lo.Y, y), max(hi.X, x), max(hi.Y, y)
	}
	wide, tall := hi.X-lo.X, hi.Y-lo.Y
	count := o.Count
	if count == 0 {
		count = min(max(math.Round(wide/(.13*tall)), 3), 12)
	}
	pitch := wide / count
	depth := o.Depth
	if depth == 0 {
		depth = min(.23*pitch, .12*tall)
	}
	z := func(q cadcore.Vec3) float64 {
		// What hangs is gathered where it is held, unlike a skirt, which lies flat on a waist.
		return depth * FoldAt((q.Dot(side)-lo.X)/pitch, .25+.75*(q.Dot(down)-lo.Y)/tall, o.Name, o.Seed)
	}
	for _, s := range ss {
		s.front = cut(cut(s.front, down, tall/5), side, pitch/foldCuts)
		s.flat = slices.Clone(s.front.Verts)
		level := s.normals()
		// The fronts of two pieces may look opposite ways, and their folds go the same.
		way := 0.0
		for _, u := range level {
			way += u.Dot(n)
		}
		way = math.Copysign(1, way)
		lay := func(q, u cadcore.Vec3) cadcore.Vec3 {
			// Each place stands out its own way, so that a valance falls in the folds of the awning it hangs on. What stands out is missing from the length.
			h := z(q)
			return q.Add(u.Scale(way * h)).Sub(down.Scale(.18 * (q.Dot(down) - lo.Y) / tall * math.Abs(h)))
		}
		for k, p := range s.flat {
			s.front.Verts[k] = lay(p, level[k])
		}
		split(s.front)
		s.across, s.pitch, s.tall, s.rise = side, pitch, tall, .13*depth
		s.bend = func(q, u cadcore.Vec3) (cadcore.Vec3, cadcore.Vec3) {
			const near = 1e-3
			a := side.Sub(u.Scale(side.Dot(u))).Norm().Scale(near * pitch)
			b := u.Cross(a)
			return lay(q, u), lay(q.Add(a), u).Sub(lay(q.Sub(a), u)).Cross(lay(q.Add(b), u).Sub(lay(q.Sub(b), u))).Norm()
		}
	}
}

// split parts the faces of m into triangles. In folds a cell is twisted, and the front and the back of a thin cloth would cross where each were parted along another diagonal.
func split(m *cadcore.PolyMesh) {
	faces := m.Faces
	m.Faces = make([]cadcore.Face, 0, 2*len(faces))
	for _, f := range faces {
		var tris [][3]int
		if v := f.Verts; len(v) == 4 && convex(m, v) {
			tris = halves(m, v)
		} else {
			tris = m.TriangulateFace(v)
		}
		for _, t := range tris {
			m.Faces[m.AddFace(t[:], "", true)].Material = f.Material
		}
	}
}

// halves parts the four-cornered face v along its shorter diagonal.
func halves(m *cadcore.PolyMesh, v []int) [][3]int {
	if m.Verts[v[0]].Sub(m.Verts[v[2]]).LenSq() <= m.Verts[v[1]].Sub(m.Verts[v[3]]).LenSq() {
		return [][3]int{{v[0], v[1], v[2]}, {v[0], v[2], v[3]}}
	}
	return [][3]int{{v[1], v[2], v[3]}, {v[1], v[3], v[0]}}
}

// cut parts the faces of the sheet m by planes across d, about most apart, where they are longer than that. Each piece is one face, so that a second cut across the first leaves cells of four corners and no slivers.
func cut(m *cadcore.PolyMesh, d cadcore.Vec3, most float64) *cadcore.PolyMesh {
	low, high, widest := math.Inf(1), math.Inf(-1), 0.0
	for _, f := range m.Faces {
		a, b := math.Inf(1), math.Inf(-1)
		for _, v := range f.Verts {
			h := m.Verts[v].Dot(d)
			a, b = min(a, h), max(b, h)
		}
		low, high, widest = min(low, a), max(high, b), max(widest, b-a)
	}
	if widest <= 1.3*most {
		return m.Clone()
	}
	n := min(max(int(math.Ceil((high-low)/most-.01)), 2), 256)
	out := cadcore.NewPolyMesh()
	for _, p := range m.Verts {
		out.AddVert(p)
	}
	step, near := (high-low)/float64(n), 1e-6*(high-low)
	// The vertex where an edge meets a plane, by the edge and the plane.
	type place struct {
		e cadcore.EdgeKey
		k int
	}
	at := map[place]int{}
	for _, f := range m.Faces {
		rings := [][]int{f.Verts}
		if !convex(m, f.Verts) {
			rings = nil
			for _, t := range m.TriangulateFace(f.Verts) {
				rings = append(rings, t[:])
			}
		}
		for _, ring := range rings {
			slabs := make([][]int, n)
			put := func(k, v int) {
				if k >= 0 && k < n && !slices.Contains(slabs[k], v) {
					slabs[k] = append(slabs[k], v)
				}
			}
			for i, a := range ring {
				b := ring[(i+1)%len(ring)]
				ha, hb := m.Verts[a].Dot(d)-low, m.Verts[b].Dot(d)-low
				if k := math.Round(ha / step); math.Abs(ha-k*step) < near {
					// On a plane, and so in the slabs on both of its sides.
					back, on := int(k)-1, int(k)
					if hb < ha {
						back, on = on, back
					}
					put(back, a)
					put(on, a)
				} else {
					put(int(ha/step), a)
				}
				e := cadcore.MakeEdgeKey(a, b)
				from, to := int(math.Ceil((min(ha, hb)+near)/step)), int(math.Floor((max(ha, hb)-near)/step))
				for c := range to - from + 1 {
					k := from + c
					if hb < ha {
						k = to - c
					}
					v, ok := at[place{e, k}]
					if !ok {
						// From the same end for both of the faces beside the edge.
						p, q := m.Verts[min(a, b)], m.Verts[max(a, b)]
						hp, hq := p.Dot(d)-low, q.Dot(d)-low
						v = out.AddVert(p.Lerp(q, (float64(k)*step-hp)/(hq-hp)))
						at[place{e, k}] = v
					}
					if hb < ha {
						put(k, v)
						put(k-1, v)
					} else {
						put(k-1, v)
						put(k, v)
					}
				}
			}
			for _, slab := range slabs {
				if len(slab) >= 3 && m.FaceNormalArea(ring).Dot(out.FaceNormalArea(slab)) > 0 {
					out.Faces[out.AddFace(slab, "", true)].Material = f.Material
				}
			}
		}
	}
	return out
}

// convex reports whether the face vs of m has no corner that turns inwards.
func convex(m *cadcore.PolyMesh, vs []int) bool {
	n := m.FaceNormalArea(vs)
	for i, b := range vs {
		a, c := m.Verts[vs[(i+len(vs)-1)%len(vs)]], m.Verts[vs[(i+1)%len(vs)]]
		if p := m.Verts[b]; p.Sub(a).Cross(c.Sub(p)).Dot(n) < -1e-9*n.LenSq() {
			return false
		}
	}
	return true
}

// loops are the borders of the front, each a ring of vertices with the sheet on its left.
func (s *Sheet) loops() [][]int {
	next := map[int]int{}
	beside := map[[2]int]bool{}
	for _, f := range s.front.Faces {
		for k, v := range f.Verts {
			beside[[2]int{v, f.Verts[(k+1)%len(f.Verts)]}] = true
		}
	}
	var starts []int
	for _, f := range s.front.Faces {
		for k, a := range f.Verts {
			if b := f.Verts[(k+1)%len(f.Verts)]; !beside[[2]int{b, a}] {
				next[a] = b
				starts = append(starts, a)
			}
		}
	}
	var out [][]int
	done := map[int]bool{}
	for _, a := range starts {
		var l []int
		v := a
		for ; !done[v]; v = next[v] {
			done[v] = true
			l = append(l, v)
		}
		if v == a && len(l) >= 3 {
			out = append(out, l)
		}
	}
	return out
}

// Hem is a turned edge of the given width all round the border of the sheet, and round its holes, or nil where it has no room. Width 0 is what suits the sheet.
func (s *Sheet) Hem(width float64) *cadcore.PolyMesh {
	if width == 0 {
		width = max(.05*s.wide, 2*s.thick)
	}
	width = min(width, .4*s.wide)
	flat := &Sheet{front: &cadcore.PolyMesh{Verts: s.flat, Faces: s.front.Faces}}
	level := flat.normals()
	out := cadcore.NewPolyMesh()
	for _, l := range s.loops() {
		// On the inside of a tight fold what stands out too far crosses itself: one that lies closer is tried before a narrower one.
		for try := range 24 {
			w, close, halfway := width/math.Pow(1.5, float64(try/6)), math.Pow(.4, float64(try/2%3)), try%2 == 0
			var h *cadcore.PolyMesh
			if s.bend != nil {
				h = s.laid(l, level, w, close, halfway)
			} else if halfway {
				h = s.band(l, level, w, close)
			}
			if h == nil {
				continue
			}
			if n, _ := h.SelfIntersections(); n > 0 {
				continue
			}
			if top := h.CheckTopology(); top.Watertight && top.Volume > 0 {
				out.Merge(h)
				break
			}
		}
	}
	if len(out.Faces) == 0 {
		return nil
	}
	out.Finished = true
	return out
}

// straight leaves out the points of border l that lie within off of the line past them.
func (s *Sheet) straight(l []int, off float64) []int {
	out := []int{l[0]}
	for i := 1; i < len(l); {
		k := i
		for k+1 < len(l) {
			a, b := s.flat[out[len(out)-1]], s.flat[l[k+1]]
			d := b.Sub(a)
			if d.LenSq() == 0 || slices.ContainsFunc(l[i:k+1], func(v int) bool { return s.flat[v].Sub(a).Cross(d).Len() > off*d.Len() }) {
				break
			}
			k++
		}
		out = append(out, l[k])
		i = k + 1
	}
	return out
}

// border is the edge of a flat cloth: its points, the way out of the cloth there and, in its plane, the way in. At a corner a rail lies mitre times as far in, and reach times as far along, which is less than nothing where the border turns outwards.
type border struct {
	p, up, in    []cadcore.Vec3
	mitre, reach []float64
	corner       []bool
	corners      int
	// along is how far round each point lies, and one more the whole way.
	along []float64
}

func (s *Sheet) border(l []int, level []cadcore.Vec3) *border {
	n := len(l)
	b := &border{p: make([]cadcore.Vec3, n), up: make([]cadcore.Vec3, n), in: make([]cadcore.Vec3, n), mitre: make([]float64, n), reach: make([]float64, n), corner: make([]bool, n), along: make([]float64, n+1)}
	for i, v := range l {
		b.p[i], b.up[i] = s.flat[v], level[v]
	}
	for i, up := range b.up {
		from, to := b.p[i].Sub(b.p[(i+n-1)%n]), b.p[(i+1)%n].Sub(b.p[i])
		b.along[i+1] = b.along[i] + to.Len()
		from, to = from.Sub(up.Scale(from.Dot(up))).Norm(), to.Sub(up.Scale(to.Dot(up))).Norm()
		b.in[i] = up.Cross(from.Add(to)).Norm()
		b.mitre[i] = 1 / max(math.Sqrt(max(1+from.Dot(to), 0)/2), .4)
		b.reach[i] = math.Copysign(math.Sqrt(b.mitre[i]*b.mitre[i]-1), from.Cross(to).Dot(up))
		if b.corner[i] = from.Dot(to) < .8; b.corner[i] {
			b.corners++
		}
	}
	return b
}

// laid is the hem along one border of a cloth in folds. Between two corners each rail is parted in the same way, so that the hem is as wide all along and bends with the folds and not over them where the border runs slantwise across them.
func (s *Sheet) laid(l []int, level []cadcore.Vec3, w, close float64, halfway bool) *cadcore.PolyMesh {
	l = s.straight(l, 1e-4*w)
	n := len(l)
	if n < 3 {
		return nil
	}
	b := s.border(l, level)
	t := s.thick
	h := t/2 + close*max(.25*t, .06*w, min(s.rise, .2*w))
	out := h - t/2
	// Round the edge and down again, seen along the border: how far into the sheet and how far over its middle.
	ring := [][2]float64{{-out, .6 * h}, {.12 * w, h}, {.92 * w, h}, {w, .3 * t}, {w, -.3 * t}, {.92 * w, -h}, {.12 * w, -h}, {-out, -.6 * h}}
	if halfway {
		// One more rail lets it bend with a fold that runs along it.
		ring = slices.Insert(slices.Insert(ring, 6, [2]float64{.52 * w, -h}), 2, [2]float64{.52 * w, h})
	}
	m := cadcore.NewPolyMesh()
	var rows [][]int
	// put lays the ring where at takes each of its points on the flat cloth.
	put := func(up cadcore.Vec3, at func(in float64) cadcore.Vec3) {
		row := make([]int, len(ring))
		for k, q := range ring {
			p, u := s.bend(at(q[0]), up)
			// Inside a fold it stays this side of the middle the fold bends round, or it would cross itself, and close on the cloth at least.
			off, bow := q[1]-t/2, s.bow(at(q[0]), up)
			if most := .8 / max(math.Abs(bow), 1e-9); off*bow < 0 && math.Abs(off) > most {
				off = math.Copysign(min(math.Abs(off), max(most, t/2+math.Copysign(1.1*t/2, -off))), off)
			}
			row[k] = m.AddVert(p.Add(u.Scale(off)))
		}
		rows = append(rows, row)
	}
	first := max(slices.Index(b.corner, true), 0)
	for start := first; start < first+n; {
		// A run goes from one corner to the next, or all the way round without any.
		end := start + 1
		for end < first+n && !b.corner[end%n] {
			end++
		}
		far := make([]float64, end-start+1)
		for i := start; i < end; i++ {
			far[i-start+1] = far[i-start] + b.along[i%n+1] - b.along[i%n]
		}
		long := far[len(far)-1]
		var before, after float64
		if b.corners > 0 {
			before, after = b.reach[start%n], b.reach[end%n]
			if long < 1.02*w*(before+after) {
				return nil
			}
		}
		put(b.up[start%n], func(in float64) cadcore.Vec3 {
			return b.p[start%n].Add(b.in[start%n].Scale(in * b.mitre[start%n]))
		})
		for i := start; i < end; i++ {
			d := b.p[(i+1)%n].Sub(b.p[i%n])
			parts := max(1, math.Ceil(foldCuts*math.Abs(d.Dot(s.across))/s.pitch-1e-6), math.Ceil(d.Len()/(.12*s.tall)-1e-6))
			for k := range int(parts) {
				if k == 0 && i == start {
					continue
				}
				x := far[i-start] + d.Len()*float64(k)/parts
				put(b.up[i%n].Lerp(b.up[(i+1)%n], float64(k)/parts).Norm(), func(in float64) cadcore.Vec3 {
					x := x
					if b.corners > 0 {
						x = in*before + x*(1-in*(before+after)/long)
					}
					j := 0
					for j+2 < len(far) && far[j+1] <= x {
						j++
					}
					p, q := (start+j)%n, (start+j+1)%n
					f := (x - far[j]) / (far[j+1] - far[j])
					// By a corner the way in is that of the side alone.
					side := b.up[p].Cross(b.p[q].Sub(b.p[p])).Norm()
					from, to := b.in[p], b.in[q]
					if b.corner[p] {
						from = side
					}
					if b.corner[q] {
						to = side
					}
					return b.p[p].Lerp(b.p[q], f).Add(from.Lerp(to, min(max(f, 0), 1)).Norm().Scale(in))
				})
			}
		}
		start = end
	}
	for i, a := range rows {
		b := rows[(i+1)%len(rows)]
		for k := range ring {
			q := (k + 1) % len(ring)
			for _, t := range halves(m, []int{a[k], a[q], b[q], b[k]}) {
				m.AddFace(t[:], "", true)
			}
		}
	}
	return outwards(m)
}

// bow is one over the radius of the fold at q, above 0 where the cloth bends away from its front.
func (s *Sheet) bow(q, up cadcore.Vec3) float64 {
	step := s.across.Sub(up.Scale(s.across.Dot(up))).Norm().Scale(.01 * s.pitch)
	p, a := s.bend(q.Sub(step), up)
	r, b := s.bend(q.Add(step), up)
	d := r.Sub(p)
	return b.Sub(a).Dot(d) / d.LenSq()
}

// outwards turns the faces of the closed mesh m to look out of it.
func outwards(m *cadcore.PolyMesh) *cadcore.PolyMesh {
	if m.CheckTopology().Volume < 0 {
		for i := range m.Faces {
			slices.Reverse(m.Faces[i].Verts)
		}
	}
	return m
}

// band is the hem along one border of a cloth without folds. Each rail round it has points of its own: those too near to a corner for how far in it lies are left out. It stands out by close times what looks best.
func (s *Sheet) band(l []int, level []cadcore.Vec3, w, close float64) *cadcore.PolyMesh {
	l = s.straight(l, .04*w)
	n := len(l)
	if n < 3 {
		return nil
	}
	b := s.border(l, level)
	round := b.along[n]
	keep := func(i int, q float64) bool {
		if b.corner[i] || b.corners == 0 {
			return true
		}
		for k := range n {
			if !b.corner[k] {
				continue
			}
			d := math.Abs(b.along[i] - b.along[k])
			if min(d, round-d) < 1.1*q*b.reach[k] {
				return false
			}
		}
		return true
	}
	t := s.thick
	rise := close * max(.4*t, .07*w)
	h := t/2 + rise
	// Round the edge and down again, seen along the border: how far into the sheet and how far over its middle.
	ring := [][2]float64{{-rise, .55 * h}, {.5 * w, h}, {w, .35 * t}, {w, -.35 * t}, {.5 * w, -h}, {-rise, -.55 * h}}
	if w > .1*s.wide {
		// A broad one is flat.
		ring = [][2]float64{{-rise, .55 * h}, {.2 * w, h}, {.72 * w, h}, {w, .35 * t}, {w, -.35 * t}, {.72 * w, -h}, {.2 * w, -h}, {-rise, -.55 * h}}
	}
	m := cadcore.NewPolyMesh()
	// The rails are sewn together from a corner on, which all of them have.
	first := max(slices.Index(b.corner, true), 0)
	type rail struct {
		at   []float64
		vert []int
	}
	rails := make([]rail, len(ring))
	for k, q := range ring {
		r := &rails[k]
		for j := range n + 1 {
			i := (first + j) % n
			if !keep(i, q[0]) {
				continue
			}
			at := b.along[i] - b.along[first]
			if i < first || j == n {
				at += round
			}
			if j == n {
				r.at, r.vert = append(r.at, at), append(r.vert, r.vert[0])
				break
			}
			r.at = append(r.at, at)
			r.vert = append(r.vert, m.AddVert(b.p[i].Add(b.in[i].Scale(q[0]*b.mitre[i])).Add(b.up[i].Scale(q[1]-t/2))))
		}
		if len(r.at) < 4 {
			return nil
		}
	}
	for k, a := range rails {
		b := rails[(k+1)%len(rails)]
		// Two points of the same place on the border are joined across.
		same := 1e-9 * round
		for i, j := 0, 0; i+1 < len(a.at) || j+1 < len(b.at); {
			switch next := a.at[min(i+1, len(a.at)-1)] - b.at[min(j+1, len(b.at)-1)]; {
			case i+1 < len(a.at) && j+1 < len(b.at) && math.Abs(next) < same:
				for _, t := range halves(m, []int{a.vert[i], b.vert[j], b.vert[j+1], a.vert[i+1]}) {
					m.AddFace(t[:], "", true)
				}
				i, j = i+1, j+1
			case j+1 == len(b.at) || i+1 < len(a.at) && next < 0:
				m.AddFace([]int{a.vert[i], b.vert[j], a.vert[i+1]}, "", true)
				i++
			default:
				m.AddFace([]int{a.vert[i], b.vert[j], b.vert[j+1]}, "", true)
				j++
			}
		}
	}
	return outwards(m)
}
