package scenesculpt

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TubeStation is one place along a compiled tube's centre line: its point, the cross-section's radius, half-width and unit side vector there, and the fraction of the tube's length.
type TubeStation struct {
	Pos, Side [3]float64
	R, W, T   float64
}

// Reach is how far the cross-section stands off the centre line along the unit direction n: the radius, and what the width adds that way.
func (s *TubeStation) Reach(n [3]float64) float64 {
	return s.R + s.W*math.Abs(scenecore3.Dot3(s.Side, n))
}

// Stations are places along the tube at most step apart, every end of a sub-segment among them. A closed tube's last station is its first point again.
func (t *compiledTube) Stations(step float64) []TubeStation {
	var out []TubeStation
	for j := range t.Segs {
		s := &t.Segs[j]
		n := 1
		if l := math.Sqrt(s.B2); step > 0 && l > step {
			n = int(math.Ceil(l / step))
		}
		for k := range n + 1 {
			if k == 0 && j > 0 {
				continue
			}
			h := float64(k) / float64(n)
			at := func(a, b float64) float64 { return a + (b-a)*h }
			q := TubeStation{R: at(s.Ra, s.Rb), W: at(s.Wa, s.Wb), T: at(s.ta, s.tb)}
			for c := range 3 {
				q.Pos[c], q.Side[c] = at(s.A[c], s.B[c]), at(s.Sa[c], s.Sb[c])
			}
			q.Side = Unit3(q.Side)
			out = append(out, q)
		}
	}
	return out
}

// Length is the length of the tube's centre line.
func (t *compiledTube) Length() float64 {
	l := 0.0
	for j := range t.Segs {
		l += math.Sqrt(t.Segs[j].B2)
	}
	return l
}

// Through is the tube with its centre line led through the stations instead of its own: its section, colours, bones and gather stay at the fractions of the length they were at.
func (t *compiledTube) Through(sts []TubeStation) *compiledTube {
	nt := *t
	nt.chunks, nt.Rmax = nil, 0
	nt.Segs = make([]tubeSeg, len(sts)-1)
	for k := range nt.Segs {
		a, b := &sts[k], &sts[k+1]
		s := newTubeSeg(a.Pos, b.Pos, a.R, b.R, a.W, b.W, a.Side, b.Side)
		s.ta, s.tb, s.g = a.T, b.T, t.Gather
		if nt.Section != tubeStadium {
			s.sec, s.qa, s.qb = nt.Section, nt.Edge*a.R, nt.Edge*b.R
		}
		nt.Segs[k] = s
	}
	for k := range sts {
		nt.Rmax = math.Max(nt.Rmax, sts[k].R)
	}
	if !nt.Closed {
		nt.Tips = [2]float64{sts[0].R, sts[len(sts)-1].R}
	}
	if nt.Section != tubeStadium {
		for k := range nt.Segs {
			next := k + 1
			if next == len(nt.Segs) {
				if !nt.Closed {
					break
				}
				next = 0
			}
			mitre(&nt.Segs[k], &nt.Segs[next])
		}
	}
	if nt.curl > 0 {
		nt.bend()
	}
	nt.rebuildBounds()
	return &nt
}

// CapsuleTube is the capsule cp as a tube, which can bend.
func CapsuleTube(cp *CompiledPrim) *compiledTube {
	t := &compiledTube{PointT: []float64{0, 1}}
	up := defaultTubeUp(Unit3(scenecore3.Sub3(cp.B, cp.A)))
	return t.Through([]TubeStation{{Pos: cp.A, Side: up, R: cp.R1}, {Pos: cp.B, Side: up, R: cp.R2, T: 1}})
}

// A smoothed tube turns by at most tubeSmoothTurn radians between two of its sub-segments, which no normal map shows, and has at most tubeSmoothPieces of them for each one it had.
const (
	tubeSmoothTurn   = 0.3 * math.Pi / 180
	tubeSmoothPieces = 12
)

// Smoothed is the tube with every sub-segment divided along a curve through their ends, for a map that shows what the mesh does not: CompileTube's sub-segments turn by up to two degrees from one to the next, which the grid samples away but a normal baked from the field shows as ridges across the tube and as a comb along its rim, where they gape. The curve is the cubic Hermite with the mean of the neighbours' directions at each end, and the radius, width and side follow the same way. A tube that turns nowhere is returned as it is.
func (t *compiledTube) Smoothed(maxPieces int) *compiledTube {
	n := len(t.Segs)
	maxPieces = min(maxPieces, tubeSmoothPieces)
	if n < 2 || maxPieces < 2 {
		return t
	}
	// rate is how a sub-segment's values change per metre: its direction, side, radius and width.
	type rate struct {
		pos, side [3]float64
		r, w      float64
	}
	rates := make([]rate, n)
	for j := range t.Segs {
		s := &t.Segs[j]
		l := math.Sqrt(s.B2)
		if l < 1e-9 {
			return t
		}
		rates[j] = rate{pos: Scale3(s.Ba, 1/l), side: Scale3(s.ds, 1/l), r: (s.Rb - s.Ra) / l, w: (s.Wb - s.Wa) / l}
	}
	mean := func(a, b *rate) rate {
		var m rate
		for c := range 3 {
			m.pos[c], m.side[c] = (a.pos[c]+b.pos[c])/2, (a.side[c]+b.side[c])/2
		}
		m.pos = Unit3(m.pos)
		m.r, m.w = (a.r+b.r)/2, (a.w+b.w)/2
		return m
	}
	// turns is how sharply the surface turns at the end of each sub-segment, and joint what its values change by there.
	joint := make([]rate, n+1)
	turns := make([]float64, n+1)
	for j := range n + 1 {
		a, b := j-1, j
		if t.Closed {
			a, b = (j-1+n)%n, j%n
		} else if j == 0 || j == n {
			joint[j] = rates[min(j, n-1)]
			continue
		}
		joint[j] = mean(&rates[a], &rates[b])
		reach := max(t.Segs[a].Rb, 1e-9) + t.Segs[a].Wb
		turns[j] = math.Acos(ClampF64(scenecore3.Dot3(rates[a].pos, rates[b].pos), -1, 1)) + math.Abs(rates[a].r-rates[b].r) + math.Abs(rates[a].w-rates[b].w) + reach*Dist3(rates[a].side, rates[b].side)
	}
	var out []TubeStation
	divided := false
	for j := range t.Segs {
		s := &t.Segs[j]
		m := min(max(int(math.Ceil(max(turns[j], turns[j+1])/tubeSmoothTurn)), 1), maxPieces)
		divided = divided || m > 1
		l := math.Sqrt(s.B2)
		a, b := &joint[j], &joint[j+1]
		for k := range m + 1 {
			if k == 0 && j > 0 {
				continue
			}
			h := float64(k) / float64(m)
			h2, h3 := h*h, h*h*h
			at := func(y0, y1, m0, m1 float64) float64 {
				return (2*h3-3*h2+1)*y0 + (h3-2*h2+h)*l*m0 + (-2*h3+3*h2)*y1 + (h3-h2)*l*m1
			}
			q := TubeStation{R: max(at(s.Ra, s.Rb, a.r, b.r), 0), W: max(at(s.Wa, s.Wb, a.w, b.w), 0), T: s.ta + (s.tb-s.ta)*h}
			for c := range 3 {
				q.Pos[c], q.Side[c] = at(s.A[c], s.B[c], a.pos[c], b.pos[c]), at(s.Sa[c], s.Sb[c], a.side[c], b.side[c])
			}
			q.Side = Unit3(q.Side)
			out = append(out, q)
		}
	}
	if !divided {
		return t
	}
	nt := t.Through(out)
	nt.fine = true
	return nt
}

// tipShare is how thin the last end of a tube is at most, as a share of its widest place, for it to be a lock that runs out to a point, and tipRun how many times its half-width there the point is long.
const tipShare, tipRun = 0.4, 10

// Thinnest is the least radius of a tube that Sweep can follow, and whether p is one: a tube that thins towards its last end, such as a lock of hair. One with a blunt end, such as a ribbon, is none: it has no tip to draw out.
func (p *CompiledPrim) Thinnest() (float64, bool) {
	t := p.Tube
	if t == nil || t.Closed || t.Gather != nil || t.lobes != nil || len(t.Segs) == 0 {
		return 0, false
	}
	least, widest, last := math.Inf(1), 0.0, 0.0
	for _, st := range t.Stations(0) {
		last = st.R + st.W
		least, widest = min(least, st.R), max(widest, last)
	}
	return least, last <= tipShare*widest
}

// Sweep is the surface of p, a tube Thinnest knows, as rings of its cross-section along the centre line with closed ends, of about tris triangles and no more where that is enough for it. Each part of it is there however thin it is, which a grid does not say, and its last end runs out to a rounded point.
func (p *CompiledPrim) Sweep(tris int) render3d.Mesh {
	// A lock of few triangles needs them along it. One of many takes rounder rings too, for flat sides would let the lock beneath show through.
	around := 6
	for _, n := range [][2]int{{200, 8}, {400, 12}, {1200, 16}, {3000, 24}, {8000, 32}} {
		if tris >= n[0] {
			around = n[1]
		}
	}
	m, _ := p.sweep(tris, around, []float64{0.6, 0.95}, nil)
	return m
}

const (
	// skinTriangles and skinAround are how finely Skin lays a tube: as few hundred triangles as a lock ships in are then as close to it as those of a grid, and a few thousand too.
	skinTriangles, skinAround = 12000, 40
	// skinDomes is how many rings round off an end as thick as the tube's widest place.
	skinDomes = 8
	// pointShare is how thin the last end of a tube is at most, as a share of its widest place, for Skin to draw it out to a point as Sweep does: one that has no thickness there. Any other ends round, as the field has it.
	pointShare = 1e-3
)

// Skin is the surface of p, a tube Thinnest knows, without a grid: a fine Sweep with each corner moved onto the surface its distance field has, and how far the middles of its triangles then lie off that at most, leaving out an end drawn out to a point. That is +Inf where a triangle is turned over, as in a bend tighter than the tube is wide.
func (p *CompiledPrim) Skin() (render3d.Mesh, float64) {
	sts := p.Tube.Stations(0)
	widest := 0.0
	for i := range sts {
		widest = max(widest, sts[i].R+sts[i].W)
	}
	last := &sts[len(sts)-1]
	// An end is rounded by more rings the thicker it is.
	domes := func(st *TubeStation) []float64 {
		out := make([]float64, max(int(skinDomes*(st.R+st.W)/widest), 3))
		for i := range out {
			out[i] = math.Sin(0.9 * math.Pi / 2 * float64(i+1) / float64(len(out)))
		}
		return out
	}
	var tip []float64
	if last.R+last.W > pointShare*widest {
		tip = domes(last)
	}
	m, end := p.sweep(skinTriangles, skinAround, domes(&sts[0]), tip)
	at := func(v math3d.Vec3) float64 { return EvalPrim(p, float64(v.X), float64(v.Y), float64(v.Z)) }
	h := float32(1e-3 * widest)
	ways := [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}
	// grad is how the distance grows at v: by less than 1 per metre where the section is bent.
	grad := func(v math3d.Vec3) math3d.Vec3 {
		var g math3d.Vec3
		for _, w := range ways {
			g = g.Add(w.Scale(float32(at(v.Add(w)))))
		}
		return g.Scale(1 / (4 * h * h))
	}
	for i := range m.Positions[:end] {
		v := &m.Positions[i]
		for range 2 {
			d := at(*v)
			if math.Abs(d) < 1e-3*widest {
				break
			}
			g := grad(*v)
			*v = v.Sub(g.Scale(float32(d) / max(g.Dot(g), 0.1)))
		}
	}
	m.Normals = cornerNormals(m.Positions, m.Indices)
	off := 0.0
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(max(a, b, c)) >= end {
			continue
		}
		pa, pb, pc := m.Positions[a], m.Positions[b], m.Positions[c]
		mid, face := pa.Add(pb).Add(pc).Scale(1.0/3), pb.Sub(pa).Cross(pc.Sub(pa)).Norm()
		// A triangle that lies the way its corners do is not turned over, and asking the field costs more.
		if least := min(face.Dot(m.Normals[a]), face.Dot(m.Normals[b]), face.Dot(m.Normals[c])); least < 0.5 && face.Len() > 0 && face.Dot(grad(mid)) <= 0 {
			return m, math.Inf(1)
		}
		off = max(off, math.Abs(at(mid)))
	}
	return m, off
}

// sweep is Sweep with rings of around corners, whose first end is rounded by rings beyond it at root, as shares of the radius, and whose last end is so at tip or, without any, runs out to a point, and the number of corners before the point.
func (p *CompiledPrim) sweep(tris, around int, root, tip []float64) (render3d.Mesh, int) {
	t := p.Tube
	sts := t.Stations(0)
	at := make([]float64, len(sts))
	for i := 1; i < len(sts); i++ {
		at[i] = at[i-1] + Dist3(sts[i].Pos, sts[i-1].Pos)
	}
	long := at[len(at)-1]
	place := func(x float64) TubeStation {
		i := 0
		for i < len(at)-2 && at[i+1] < x {
			i++
		}
		h := ClampF64((x-at[i])/max(at[i+1]-at[i], 1e-12), 0, 1)
		a, b := &sts[i], &sts[i+1]
		q := TubeStation{R: a.R + (b.R-a.R)*h, W: a.W + (b.W-a.W)*h}
		for c := range 3 {
			q.Pos[c], q.Side[c] = a.Pos[c]+(b.Pos[c]-a.Pos[c])*h, a.Side[c]+(b.Side[c]-a.Side[c])*h
		}
		return q
	}
	// A bend is as round as the lock is wide, or the rings would cross on its inside.
	eased := func(x float64) TubeStation {
		q := place(x)
		for range 2 {
			d := min((q.R+q.W)/2, x, long-x)
			a, b := place(x-d), place(x+d)
			q.R, q.W = q.R/2+(a.R+b.R)/4, q.W/2+(a.W+b.W)/4
			for c := range 3 {
				q.Pos[c], q.Side[c] = q.Pos[c]/2+(a.Pos[c]+b.Pos[c])/4, q.Side[c]/2+(a.Side[c]+b.Side[c])/4
			}
		}
		return q
	}
	last := &sts[len(sts)-1]
	run := ClampF64(tipRun*(last.R+last.W), long/50, long/5)
	points := []float64{0.75, 0.5, 0.3, 0.14, 0.04}
	point := len(tip) == 0
	if !point {
		run, points = 0, nil
	}
	ends := len(root) + len(points)
	// Each ring but the last starts two triangles a side, and the closing fans are one each.
	between := max(tris/(2*around)-ends, 4)
	var rings []TubeStation
	dome := func(end TubeStation, way [3]float64, share float64) TubeStation {
		end.Pos = scenecore3.Sub3(end.Pos, Scale3(way, -share*end.R))
		end.R *= math.Sqrt(1 - share*share)
		return end
	}
	out := Unit3(scenecore3.Sub3(sts[0].Pos, place(long/50).Pos))
	for i := len(root) - 1; i >= 0; i-- {
		rings = append(rings, dome(place(0), out, root[i]))
	}
	for i := range between {
		rings = append(rings, eased((long-run)*float64(i)/float64(between-1)))
	}
	for _, left := range points {
		q := eased(long - left*run)
		keep := math.Sqrt(1 - (1-left)*(1-left))
		q.R, q.W = q.R*keep, q.W*keep
		rings = append(rings, q)
	}
	over := last.Pos
	if !point {
		out := Unit3(scenecore3.Sub3(last.Pos, place(long-long/50).Pos))
		for _, share := range tip {
			rings = append(rings, dome(place(long), out, share))
		}
		over = scenecore3.Sub3(last.Pos, Scale3(out, -last.R))
	}
	m := render3d.Mesh{}
	vertex := func(v [3]float64) uint32 {
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
		return uint32(len(m.Positions) - 1)
	}
	// The middle of a bent section lies outside it, so its flat ends are closed from rim to rim instead of from a corner in the middle.
	bent := t.curl > 0
	if !bent {
		vertex(rings[0].Pos)
	}
	first := uint32(len(m.Positions))
	curl := tubeSeg{curl: t.curl}
	for i := range rings {
		q := &rings[i]
		tan := Unit3(scenecore3.Sub3(rings[min(i+1, len(rings)-1)].Pos, rings[max(i-1, 0)].Pos))
		side := Unit3(scenecore3.Sub3(q.Side, Scale3(tan, scenecore3.Dot3(q.Side, tan))))
		down := scenecore3.Cross3(tan, side)
		for k := range around {
			sin, cos := math.Sincos(2 * math.Pi * float64(k) / float64(around))
			u := (q.R + q.W) * cos
			v := math.Copysign(t.stands(q, math.Abs(u)), sin)
			if k == 0 || 2*k == around {
				v = 0
			}
			if t.curl > 0 && math.Abs(u) > 1e-12 {
				v += curl.sheet(math.Abs(u), q.W, q.R)
			}
			vertex([3]float64{q.Pos[0] + u*side[0] + v*down[0], q.Pos[1] + u*side[1] + v*down[1], q.Pos[2] + u*side[2] + v*down[2]})
		}
	}
	end := uint32(len(m.Positions))
	if point || !bent {
		vertex(over)
	}
	n := uint32(around)
	top := first + uint32(len(rings)-1)*n
	for k := range n {
		next := (k + 1) % n
		if !bent {
			m.Indices = append(m.Indices, 0, first+next, first+k)
		}
		for i := range uint32(len(rings) - 1) {
			a, b := first+i*n, first+(i+1)*n
			m.Indices = append(m.Indices, a+k, a+next, b+k, a+next, b+next, b+k)
		}
		if point || !bent {
			m.Indices = append(m.Indices, end, top+k, top+next)
		}
	}
	if bent {
		for k := range n / 2 {
			a, b, c, d := k, k+1, (n-k)%n, n-k-1
			if a != c {
				m.Indices = append(m.Indices, first+b, first+a, first+c)
			}
			if b != d {
				m.Indices = append(m.Indices, first+b, first+c, first+d)
			}
			if point {
				continue
			}
			if a != c {
				m.Indices = append(m.Indices, top+a, top+b, top+c)
			}
			if b != d {
				m.Indices = append(m.Indices, top+c, top+b, top+d)
			}
		}
	}
	m.Normals = cornerNormals(m.Positions, m.Indices)
	before := len(m.Positions)
	if point {
		before = int(first) + around*(len(rings)-len(points))
	}
	return m, before
}

// SplitNormals is m, a closed surface, with a corner whose normal is nearly flat to a triangle there, or faces away from it, in two or more, one for each side of what it is the end of: decimated, the thin end of a lock is down to a corner or two that the sides share, and with one normal for both they would be lit from behind.
func SplitNormals(m render3d.Mesh) render3d.Mesh {
	if len(m.Normals) != len(m.Positions) {
		return m
	}
	type side struct {
		at   int
		face math3d.Vec3
		area float32
	}
	split := map[uint32][]side{}
	faces := make([]side, len(m.Indices)/3)
	for t := range faces {
		v := m.Indices[3*t : 3*t+3]
		a := m.Positions[v[0]]
		n := m.Positions[v[1]].Sub(a).Cross(m.Positions[v[2]].Sub(a))
		if faces[t] = (side{3 * t, n.Norm(), n.Len()}); faces[t].area == 0 {
			continue
		}
		for _, i := range v {
			if faces[t].face.Dot(m.Normals[i]) < flatTo {
				split[i] = nil
			}
		}
	}
	if len(split) == 0 {
		return m
	}
	for c, i := range m.Indices {
		if at, ok := split[i]; ok && faces[c/3].area > 0 {
			s := faces[c/3]
			s.at = c
			split[i] = append(at, s)
		}
	}
	for _, i := range slices.Sorted(maps.Keys(split)) {
		left, own := split[i], m.Normals[i]
		slices.SortStableFunc(left, func(a, b side) int { return cmp.Compare(b.area, a.area) })
		for first := true; len(left) > 0; first = false {
			// The largest triangle left is seen the most, and those that face about as it does are on its side.
			lead := left[0].face
			var sum math3d.Vec3
			var rest []side
			v := i
			if !first {
				v = uint32(len(m.Positions))
			}
			for _, s := range left {
				if s.face.Dot(lead) < oneSide {
					rest = append(rest, s)
					continue
				}
				sum = sum.Add(s.face.Scale(s.area))
				m.Indices[s.at] = v
			}
			n := sum.Norm()
			if !slices.ContainsFunc(left, func(s side) bool { return s.face.Dot(lead) >= oneSide && s.face.Dot(own) < flatTo }) {
				n = own
			}
			if first {
				m.Normals[v] = n
			} else {
				m.Positions, m.Normals = append(m.Positions, m.Positions[i]), append(m.Normals, n)
			}
			left = rest
		}
	}
	return m
}

const (
	// flatTo is the cosine between a triangle and the normal of its corner from which the light falls so flat on it there that it shows as a dark patch.
	flatTo = 0.25
	// oneSide is the least cosine between two triangles of one side of an end.
	oneSide = 0.5
)

// cornerNormals are the normals of a smooth closed surface at its corners.
func cornerNormals(at []math3d.Vec3, tris []uint32) []math3d.Vec3 {
	normals := make([]math3d.Vec3, len(at))
	for i := 0; i < len(tris); i += 3 {
		a, b, c := tris[i], tris[i+1], tris[i+2]
		f := at[b].Sub(at[a]).Cross(at[c].Sub(at[a]))
		for _, v := range [3]uint32{a, b, c} {
			normals[v] = normals[v].Add(f)
		}
	}
	for i := range normals {
		normals[i] = normals[i].Norm()
	}
	return normals
}

// stands is how far the surface of a cross-section like q stands off its middle sheet, u from the centre line along the side.
func (t *compiledTube) stands(q *TubeStation, u float64) float64 {
	if t.Section == tubeStadium {
		e := max(u-q.W, 0)
		return math.Sqrt(max(q.R*q.R-e*e, 0))
	}
	x := max(1-Sq(u/max(q.R+q.W, 1e-12)), 0)
	if t.Section == tubeEllipse {
		return q.R * math.Sqrt(x)
	}
	// A lens bulges between rims as thick as its edge.
	return q.R * ((1-t.Edge)*x + t.Edge*math.Sqrt(x))
}

const (
	// rimWeight is how much more a rim counts than the same length of any other line along a lock: it is the outline, where a cut corner shows first.
	rimWeight = 4
	// shadeWeight is how far off the surface, as a share of the lock's width, a corner looks as wrong as one whose normal is off by a whole unit: the light follows the normals, so a long triangle from the side of a lock to its rounded end would show the end's shade far up the side.
	shadeWeight = 0.05
)

// Coarse is m, a Skin of p, in at most tris triangles: of its rings and of the lines along it, those that lose the least of its shape are kept whole, with the corners and normals they have. A rim stays one line from end to end then, where a general decimation leaves notches in it.
func (p *CompiledPrim) Coarse(m render3d.Mesh, tris int) render3d.Mesh {
	if len(m.Indices)/3 <= tris {
		return m
	}
	const around, half = skinAround, skinAround / 2
	bent := p.Tube.curl > 0
	first := 1
	if bent {
		first = 0
	}
	rings := (len(m.Positions) - first) / around
	apex := (len(m.Positions)-first)%around == 1
	at := func(i, k int) math3d.Vec3 { return m.Positions[first+i*around+k%around] }
	faces := func(i, k int) math3d.Vec3 { return m.Normals[first+i*around+k%around] }
	widest := 0.0
	for _, st := range p.Tube.Stations(0) {
		widest = max(widest, st.R+st.W)
	}
	shade := Sq(shadeWeight * 2 * widest)

	// cell is how much of the surface each corner stands for.
	cell := make([]float64, rings*around)
	for i := range rings {
		for k := range around {
			v := at(i, k)
			long := v.Sub(at(max(i-1, 0), k)).Len() + v.Sub(at(min(i+1, rings-1), k)).Len()
			wide := v.Sub(at(i, k+around-1)).Len() + v.Sub(at(i, k+1)).Len()
			cell[i*around+k] = float64(long) * float64(wide) / 4
		}
	}
	// loss is what the surface loses at corner k of ring i when a line from corner ka of ring ia to kb of ib takes its place.
	loss := func(i, k, ia, ka, ib, kb int) float64 {
		a, b := at(ia, ka), at(ib, kb)
		v, ab := at(i, k), b.Sub(a)
		h := float32(0)
		if l := ab.Dot(ab); l > 0 {
			h = min(max(v.Sub(a).Dot(ab)/l, 0), 1)
		}
		d := v.Sub(a.Add(ab.Scale(h)))
		na, nb := faces(ia, ka), faces(ib, kb)
		n := faces(i, k).Sub(na.Add(nb.Sub(na).Scale(h)))
		return (float64(d.Dot(d)) + shade*float64(n.Dot(n))) * cell[i*around+k%around]
	}

	// The lines are chosen on one side from rim to rim, and the other side has the same.
	wide := least(half+1, half, func(a, b int) float64 {
		sum := 0.0
		for i := 0; i < rings; i += 3 {
			for k := a + 1; k < b; k++ {
				sum += loss(i, k, i, a, i, b) + loss(i, around-k, i, around-a, i, around-b)
			}
		}
		return 3 * sum
	})
	// along is what each line loses between two rings, of which a few in between tell enough.
	along := make([]float64, around*rings*rings)
	for k := range around {
		for a := range rings {
			for b := a + 2; b < rings; b++ {
				n := min(b-a-1, 6)
				sum := 0.0
				for j := range n {
					sum += loss(a+1+(2*j+1)*(b-a-1)/(2*n), k, a, k, b, k)
				}
				along[(k*rings+a)*rings+b] = sum * float64(b-a-1) / float64(n)
			}
		}
	}

	best, keptRings, keptLines := math.Inf(1), []int(nil), []int(nil)
	for n := 2; n <= half; n++ {
		sides := 2 * n
		caps := 2 * sides
		if bent {
			caps = 2 * (sides - 2)
			if apex {
				caps = sides - 2 + sides
			}
		}
		most := min((tris-caps)/(2*sides), rings-1)
		if most < 2 {
			break
		}
		across := wide.pick(n)
		lines := slices.Clone(across)
		for i := n - 1; i > 0; i-- {
			lines = append(lines, around-across[i])
		}
		long := least(rings, most, func(a, b int) float64 {
			sum := 0.0
			for i, k := range lines {
				gap := float64((lines[(i+1)%sides]-lines[(i+sides-1)%sides]+around)%around) / 2
				if k == 0 || k == half {
					gap *= rimWeight
				}
				sum += gap * along[(k*rings+a)*rings+b]
			}
			return sum
		})
		if sum := wide.loss(n) + long.loss(most); sum < best {
			best, keptRings, keptLines = sum, long.pick(most), lines
		}
	}
	if keptRings == nil {
		return m
	}

	out := render3d.Mesh{}
	keep := func(v int) uint32 {
		out.Positions, out.Normals = append(out.Positions, m.Positions[v]), append(out.Normals, m.Normals[v])
		return uint32(len(out.Positions) - 1)
	}
	if !bent {
		keep(0)
	}
	n := len(keptLines)
	for _, i := range keptRings {
		for _, k := range keptLines {
			keep(first + i*around + k)
		}
	}
	fitRings(out.Positions[first:], m.Positions[first:first+rings*around], cell, keptRings, keptLines)
	corner := func(i, k int) uint32 { return uint32(first + i*n + k%n) }
	for r := range len(keptRings) - 1 {
		i, j := keptRings[r], keptRings[r+1]
		for c := range n {
			k, l := keptLines[c], keptLines[(c+1)%n]
			if l == 0 {
				l = around
			}
			a, b, d, e := corner(r, c), corner(r, c+1), corner(r+1, c), corner(r+1, c+1)
			// Of the two diagonals, the one that lies closer to what was between them.
			mid := at((i+j)/2, (k+l)/2)
			if one, other := at(i, l).Add(at(j, k)).Scale(0.5).Sub(mid), at(i, k).Add(at(j, l)).Scale(0.5).Sub(mid); one.Dot(one) <= other.Dot(other) {
				out.Indices = append(out.Indices, a, b, d, b, e, d)
			} else {
				out.Indices = append(out.Indices, a, b, e, a, e, d)
			}
		}
	}
	last := len(keptRings) - 1
	end := uint32(0)
	if apex {
		end = keep(len(m.Positions) - 1)
	}
	for c := range n {
		if !bent {
			out.Indices = append(out.Indices, 0, corner(0, c+1), corner(0, c))
		}
		if apex {
			out.Indices = append(out.Indices, end, corner(last, c), corner(last, c+1))
		}
	}
	if bent {
		// The flat ends of a bent section are closed from side to side, as sweep closes them.
		for c := range n / 2 {
			a, b, d, e := c, c+1, (n-c)%n, n-c-1
			if a != d {
				out.Indices = append(out.Indices, corner(0, b), corner(0, a), corner(0, d))
				if !apex {
					out.Indices = append(out.Indices, corner(last, a), corner(last, b), corner(last, d))
				}
			}
			if b != e {
				out.Indices = append(out.Indices, corner(0, b), corner(0, d), corner(0, e))
				if !apex {
					out.Indices = append(out.Indices, corner(last, d), corner(last, b), corner(last, e))
				}
			}
		}
	}
	return out
}

// fitRings moves the corners in kept, of the rings and lines of fine that were kept, so that the faces between them lie as close to fine as they can: with every corner on a round surface each face cuts a slice off it. The first and the last ring stay, for they close the ends.
func fitRings(kept, fine []math3d.Vec3, cell []float64, rings, lines []int) {
	around, n := len(cell)/(rings[len(rings)-1]+1), len(lines)
	at := func(i, k int) math3d.Vec3 { return fine[i*around+k%around] }
	// along and across are the places of the fine rings and lines between the kept ones: the one before, and how far on to the next.
	type place struct {
		before int
		share  float32
	}
	across := make([]place, around)
	for c, k := range lines {
		next := lines[(c+1)%n]
		if next == 0 {
			next = around
		}
		wide := make([]float32, next-k+1)
		for j := k; j < next; j++ {
			sum := float32(0)
			for i := 0; i <= rings[len(rings)-1]; i++ {
				sum += at(i, j+1).Sub(at(i, j)).Len()
			}
			wide[j-k+1] = wide[j-k] + sum
		}
		for j := k; j < next; j++ {
			across[j] = place{c, wide[j-k] / max(wide[next-k], 1e-12)}
		}
	}
	along := make([]place, rings[len(rings)-1]+1)
	for r := range len(rings) - 1 {
		a, b := rings[r], rings[r+1]
		long := make([]float32, b-a+1)
		for i := a; i < b; i++ {
			sum := float32(0)
			for k := range around {
				sum += at(i+1, k).Sub(at(i, k)).Len()
			}
			long[i-a+1] = long[i-a] + sum
		}
		for i := a; i < b; i++ {
			along[i] = place{r, long[i-a] / max(long[b-a], 1e-12)}
		}
	}
	along[len(along)-1] = place{len(rings) - 2, 1}
	move, mass := make([]math3d.Vec3, len(kept)), make([]float32, len(kept))
	for range 6 {
		clear(move)
		clear(mass)
		for i, l := range along {
			for k, w := range across {
				var on [4]int
				var by [4]float32
				var v math3d.Vec3
				for j := range 4 {
					up, side := j>>1, j&1
					on[j] = (l.before+up)*n + (w.before+side)%n
					by[j] = (1 - l.share) + float32(up)*(2*l.share-1)
					by[j] *= (1 - w.share) + float32(side)*(2*w.share-1)
					v = v.Add(kept[on[j]].Scale(by[j]))
				}
				off := at(i, k).Sub(v)
				for j, c := range on {
					part := by[j] * float32(cell[i*around+k])
					move[c], mass[c] = move[c].Add(off.Scale(part)), mass[c]+part
				}
			}
		}
		for c := n; c < len(rings)*n-n; c++ {
			if mass[c] > 0 {
				kept[c] = kept[c].Add(move[c].Scale(1 / mass[c]))
			}
		}
	}
}

// steps are the best ways from place 0 to place n-1 in so many steps: sum[s*n+i] is the least loss to place i in s+1 of them, and from[s*n+i] the place before it.
type steps struct {
	n    int
	sum  []float64
	from []int32
}

// least finds them for up to most steps, where one from a to b loses cost(a, b).
func least(n, most int, cost func(a, b int) float64) steps {
	s := steps{n: n, sum: make([]float64, most*n), from: make([]int32, most*n)}
	costs := make([]float64, n*n)
	for a := range n {
		for b := a + 1; b < n; b++ {
			costs[a*n+b] = cost(a, b)
		}
	}
	for i := range n {
		s.sum[i] = costs[i]
		if i == 0 {
			s.sum[i] = math.Inf(1)
		}
	}
	for k := 1; k < most; k++ {
		for b := range n {
			low, by := math.Inf(1), 0
			for a := k; a < b; a++ {
				if sum := s.sum[(k-1)*n+a] + costs[a*n+b]; sum < low {
					low, by = sum, a
				}
			}
			s.sum[k*n+b], s.from[k*n+b] = low, int32(by)
		}
	}
	return s
}

// loss is the least that the whole way loses in k steps.
func (s *steps) loss(k int) float64 { return s.sum[k*s.n-1] }

// pick is the places of that way, both ends among them.
func (s *steps) pick(k int) []int {
	out := make([]int, k+1)
	out[k] = s.n - 1
	for i := k - 1; i > 0; i-- {
		out[i] = int(s.from[i*s.n+out[i+1]])
	}
	return out
}
