package cadlay

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/coverlay"
)

// notched is the rim of a round patch that an opening breaks into, as a door at the foot of a dome does: the middle o of the ring it would be without that, the normal n of its plane, and the corners of the opening.
type notched struct {
	o, n vec
	// off says of each corner of the loop whether it lies out of the plane.
	off []bool
}

// notch reads loop l as such a rim. ok is false for one that lies in a plane as a whole, and for one that lies in none for the better part of it.
func notch(l []Rim) (r notched, ok bool) {
	n := len(l)
	length := 0.0
	for _, e := range l {
		length += e.B.Sub(e.A).Len()
	}
	tol, most := 1e-4*length, 0.0
	for i := range l {
		a, b := l[i].B.Sub(l[i].A), l[(i+1)%n].B.Sub(l[i].A)
		m := a.Cross(b)
		if m.Len() < 1e-4*a.Len()*b.Len() || m.Len() == 0 {
			continue
		}
		m = m.Norm()
		sum := 0.0
		for _, e := range l {
			if math.Abs(e.A.Sub(l[i].A).Dot(m)) < tol && math.Abs(e.B.Sub(l[i].A).Dot(m)) < tol {
				sum += e.B.Sub(e.A).Len()
			}
		}
		if sum > most*(1+1e-9) {
			most, r.o, r.n = sum, l[i].A, m
		}
	}
	if most > length*(1-1e-6) || most < .4*length {
		return r, false
	}
	r.off = make([]bool, n)
	var on []vec
	for i, e := range l {
		if r.off[i] = math.Abs(e.A.Sub(r.o).Dot(r.n)) >= tol; r.off[i] {
			continue
		}
		on = append(on, e.A)
		if math.Abs(e.B.Sub(r.o).Dot(r.n)) < tol {
			on = append(on, e.A.Lerp(e.B, .5))
		}
	}
	r.o = ringMiddle(on, r.n)
	return r, true
}

// ringMiddle is the middle of the circle that comes nearest to the points ps of a plane with the normal n.
func ringMiddle(ps []vec, n vec) vec {
	var mid vec
	for _, p := range ps {
		mid = mid.Add(p.Scale(1 / float64(len(ps))))
	}
	u := across(vec{Z: 1}, n)
	if math.Abs(n.Z) > .9 {
		u = across(vec{Y: 1}, n)
	}
	v := n.Cross(u)
	var xx, xy, yy, xr, yr float64
	for _, p := range ps {
		x, y := p.Sub(mid).Dot(u), p.Sub(mid).Dot(v)
		q := x*x + y*y
		xx, xy, yy, xr, yr = xx+x*x, xy+x*y, yy+y*y, xr+x*q, yr+y*q
	}
	d := xx*yy - xy*xy
	if d <= 1e-9*xx*yy {
		return mid
	}
	return mid.Add(u.Scale((xr*yy - yr*xy) / d / 2)).Add(v.Scale((yr*xx - xr*xy) / d / 2))
}

// hulls is a convex solid over each opening that breaks into rim l, reaching far to both sides of the patch and past the rim.
func (r *notched) hulls(l []Rim, far float64) []*cadcore.PolyMesh {
	n := len(l)
	first := slices.Index(r.off, false)
	var out []*cadcore.PolyMesh
	for i := 1; i <= n; i++ {
		if !r.off[(first+i)%n] {
			continue
		}
		m := cadcore.NewPolyMesh()
		add := func(k int) {
			e := l[(first+k)%n]
			m.AddVert(e.A.Add(e.N.Scale(far)))
			m.AddVert(e.A.Sub(e.N.Scale(far)))
		}
		up := math.Copysign(1, l[(first+i)%n].A.Sub(r.o).Dot(r.n))
		add(i - 1)
		for ; r.off[(first+i)%n]; i++ {
			add(i)
		}
		add(i)
		for _, v := range slices.Clone(m.Verts) {
			if h := v.Sub(r.o).Dot(r.n); math.Abs(h) < far {
				m.AddVert(v.Sub(r.n.Scale(h + up*far/4)))
			}
		}
		if h, err := cadcore.Hull([]*cadcore.PolyMesh{m}); err == nil {
			out = append(out, h)
		}
	}
	return out
}

// mend gives the meridians ms, at equal turns about the axis d through r.o, that an opening in the rim cuts short the way down to it that the nearest whole one takes.
func (r *notched) mend(ms []coverlay.Meridian, d vec) {
	size := 0.0
	for _, m := range ms {
		for _, p := range m.P {
			size = max(size, point(p).Sub(r.o).Len())
		}
	}
	height := func(p [3]float64) float64 { return math.Abs(point(p).Sub(r.o).Dot(r.n)) }
	// foot is whether the rim lies at the start of a meridian.
	foot := func(m coverlay.Meridian) bool { return height(m.P[0]) < height(m.P[len(m.P)-1]) }
	whole := make([]bool, len(ms))
	for k, m := range ms {
		whole[k] = len(m.P) > 1 && min(height(m.P[0]), height(m.P[len(m.P)-1])) < 1e-3*size
	}
	n := len(ms)
	for k, m := range ms {
		if whole[k] || len(m.P) < 2 {
			continue
		}
		by := 0
		for i := 1; i <= n/2 && by == 0; i++ {
			if whole[(k+i)%n] {
				by = i
			} else if whole[(k+n-i)%n] {
				by = -i
			}
		}
		if by == 0 {
			continue
		}
		from := ms[(k+by+n)%n]
		turn := cadcore.Mat4RotateAxisAngle(d, -2*math.Pi*float64(by)/float64(n))
		ps, mine := from.P, m.P
		start := foot(from)
		if !start {
			ps, mine = slices.Clone(ps), slices.Clone(mine)
			slices.Reverse(ps)
			slices.Reverse(mine)
		}
		low := height(mine[0])
		var out [][3]float64
		for _, p := range ps {
			if height(p) > low-1e-3*size {
				break
			}
			q := r.o.Add(turn.TransformPoint(point(p).Sub(r.o)))
			out = append(out, [3]float64{q.X, q.Y, q.Z})
		}
		out = append(out, mine...)
		if !start {
			slices.Reverse(out)
		}
		cum := make([]float64, len(out))
		for i := 1; i < len(out); i++ {
			cum[i] = cum[i-1] + point(out[i]).Sub(point(out[i-1])).Len()
		}
		ms[k] = coverlay.Meridian{P: out, Cum: cum}
	}
}
