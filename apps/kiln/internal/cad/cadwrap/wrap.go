// Package cadwrap lays flat solids, such as lettering or a cut-out, on the surface of another part: standing on its front, or whichever side is meant, and bent along it, so that they follow a lantern, a barrel or a hanging cloth as paint or an applied relief would.
package cadwrap

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Surface is one side of a part, measured along itself from the middle of that side.
type Surface struct {
	mesh           *cadcore.SpatialMesh
	out, right, up cadcore.Vec3
	start          spot
	// pace is the step that measures the surface.
	pace float64
}

// spot is a point of the surface and the way the surface faces there.
type spot struct{ p, n cadcore.Vec3 }

// sides are the ways a side looks, its right and its up as someone in front of it sees them.
var sides = map[string][3]cadcore.Vec3{
	"front":  {{Z: 1}, {X: 1}, {Y: 1}},
	"back":   {{Z: -1}, {X: -1}, {Y: 1}},
	"right":  {{X: 1}, {Z: -1}, {Y: 1}},
	"left":   {{X: -1}, {Z: 1}, {Y: 1}},
	"top":    {{Y: 1}, {X: 1}, {Z: -1}},
	"bottom": {{Y: -1}, {X: 1}, {Z: 1}},
}

var axisSides = map[string]string{"+x": "right", "-x": "left", "+y": "top", "-y": "bottom", "+z": "front", "-z": "back", "": "front"}

// NewSurface finds the side of meshes, which count as one part, that face names, with its middle moved by at, right and up, and its up turned by turn radians, counter-clockwise as seen.
func NewSurface(meshes []*cadcore.PolyMesh, face string, at cadcore.Vec2, turn float64) (*Surface, error) {
	if f, ok := axisSides[face]; ok {
		face = f
	}
	side, ok := sides[face]
	if !ok {
		return nil, fmt.Errorf("unknown face %q", face)
	}
	all := cadcore.NewPolyMesh()
	for _, m := range meshes {
		all.Merge(m)
	}
	s := &Surface{mesh: cadcore.NewSpatialMesh(all), out: side[0], right: side[1], up: side[2]}
	if s.mesh.Empty() {
		return nil, fmt.Errorf("it has no surface")
	}
	bb := all.Bounds()
	size := bb.Max.Sub(bb.Min)
	s.pace = max(math.Abs(size.Dot(s.right)), math.Abs(size.Dot(s.up))) / 240
	mid := bb.Min.Add(bb.Max).Scale(.5)
	p, n, ok := s.mesh.Hit(mid.Add(s.out.Scale(size.Len())), s.out.Scale(-1), math.Inf(1))
	if !ok {
		return nil, fmt.Errorf("there is nothing in the middle of its %s", face)
	}
	s.start = spot{p, n}
	for _, leg := range []struct {
		dir  cadcore.Vec3
		dist float64
	}{{s.right, at.X}, {s.up, at.Y}} {
		if leg.dist == 0 {
			continue
		}
		path := s.walk(s.start, leg.dir.Scale(math.Copysign(1, leg.dist)), []float64{math.Abs(leg.dist)}, .17)
		if len(path) == 0 {
			return nil, fmt.Errorf("at [%g, %g] lies beyond the edge of its %s", at.X, at.Y, face)
		}
		s.start = path[0]
	}
	sin, cos := math.Sincos(turn)
	s.right, s.up = s.right.Scale(cos).Add(s.up.Scale(sin)), s.up.Scale(cos).Sub(s.right.Scale(sin))
	return s, nil
}

// Place is where v, a point of what Wrap bends, stands on the plane that touches the surface where it is measured from.
func (s *Surface) Place(v cadcore.Vec3, base float64) cadcore.Vec3 {
	n := s.start.n.Norm()
	right := s.right.Sub(n.Scale(s.right.Dot(n))).Norm()
	return s.start.p.Add(right.Scale(v.X)).Add(n.Scale(v.Y - base)).Add(right.Cross(n).Scale(v.Z))
}

// step goes straight for d along way, a unit, and comes down on the surface from the side that p faces, so that it never ends up on the back of a thin sheet.
func (s *Surface) step(p spot, way cadcore.Vec3, d float64) (spot, bool) {
	high := 2 * s.pace
	q, n, ok := s.mesh.Hit(p.p.Add(way.Scale(d)).Add(p.n.Scale(high)), p.n.Scale(-1), 2*high)
	return spot{q, n}, ok
}

// walk goes from p along the surface, setting out towards dir, and returns where it is after each of dists, which grow. It ends early at an edge, and where the surface has turned so far that the way on makes less than cos with dir.
func (s *Surface) walk(p spot, dir cadcore.Vec3, dists []float64, cos float64) []spot {
	var out []spot
	gone, ahead := 0.0, dir
	for _, d := range dists {
		for gone < d-1e-12 {
			step := min(s.pace, d-gone)
			// Level with where it stands, so that the way is not taken for a climb where the surface has just turned.
			way := ahead.Sub(p.n.Scale(ahead.Dot(p.n))).Norm()
			q, ok := s.step(p, way, step)
			if ok {
				// It comes down farther off where the surface slopes; the second try goes as far as it should.
				if l := q.p.Sub(p.p).Len(); l > step {
					q, ok = s.step(p, way, step*step/l)
				}
			}
			l := q.p.Sub(p.p).Len()
			if !ok || l < .5*step || l > 1.5*step || q.p.Sub(p.p).Dot(dir) < cos*l {
				return out
			}
			ahead, p = q.p.Sub(p.p).Scale(1/l), q
			gone += step
		}
		out = append(out, p)
	}
	return out
}

// Room is how far the surface goes to the left, right, down and up of where it is measured from before it ends or turns away from who looks at it.
func (s *Surface) Room() [4]float64 {
	var out [4]float64
	for i, dir := range []cadcore.Vec3{s.right.Scale(-1), s.right, s.up.Scale(-1), s.up} {
		dists := make([]float64, 400)
		for k := range dists {
			dists[k] = float64(k+1) * s.pace
		}
		out[i] = float64(len(s.walk(s.start, dir, dists, .64))) * s.pace
	}
	return out
}

// grid is the surface under a rectangle, by points a cell apart.
type grid struct {
	u0, v0, du, dv float64
	nu, nv         int
	p, n           []cadcore.Vec3
	// lift is how far the surface stands out from the cells round a point, where it folds between their corners.
	lift []float64
}

// span divides lo..hi into cells of about step.
func span(lo, hi, step float64) (int, float64) {
	n := min(max(int(math.Ceil((hi-lo)/step)), 2), 500)
	return n + 1, (hi - lo) / float64(n)
}

// reach walks from p to each of n stations a step apart from lo, on both sides of p, and fails when one lies beyond the surface.
func (s *Surface) reach(p spot, dir cadcore.Vec3, lo, step float64, n int) ([]spot, bool) {
	out := make([]spot, n)
	for _, sign := range []float64{1, -1} {
		var at []int
		var dists []float64
		for k := range n {
			i := k
			if sign < 0 {
				i = n - 1 - k
			}
			if d := sign * (lo + float64(i)*step); d > 0 || d == 0 && sign > 0 {
				at, dists = append(at, i), append(dists, d)
			}
		}
		path := s.walk(p, dir.Scale(sign), dists, .17)
		if len(path) < len(at) {
			return nil, false
		}
		for k, i := range at {
			out[i] = path[k]
		}
	}
	return out, true
}

// measure lays a grid of cells of about step over u0..u1 by v0..v1: along the line across the middle first and from there straight up and down, so that lines up the page stay upright.
func (s *Surface) measure(u0, u1, v0, v1, step float64) (*grid, bool) {
	g := &grid{u0: u0, v0: v0}
	g.nu, g.du = span(u0, u1, step)
	g.nv, g.dv = span(v0, v1, step)
	row, ok := s.reach(s.start, s.right, u0, g.du, g.nu)
	if !ok {
		return nil, false
	}
	g.p = make([]cadcore.Vec3, g.nu*g.nv)
	for i := range g.nu {
		col, ok := s.reach(row[i], s.up, v0, g.dv, g.nv)
		if !ok {
			return nil, false
		}
		for j, p := range col {
			g.p[j*g.nu+i] = p.p
		}
	}
	g.n = make([]cadcore.Vec3, len(g.p))
	for j := range g.nv {
		for i := range g.nu {
			across := g.p[j*g.nu+min(i+1, g.nu-1)].Sub(g.p[j*g.nu+max(i-1, 0)])
			along := g.p[min(j+1, g.nv-1)*g.nu+i].Sub(g.p[max(j-1, 0)*g.nu+i])
			g.n[j*g.nu+i] = across.Cross(along).Norm()
		}
	}
	g.lift = make([]float64, len(g.p))
	for j := range g.nv - 1 {
		for i := range g.nu - 1 {
			lift := 0.0
			for _, in := range [3]float64{1. / 3, .5, 2. / 3} {
				p, n, _ := g.at(g.u0+(float64(i)+in)*g.du, g.v0+(float64(j)+in)*g.dv)
				if q, _, ok := s.mesh.Hit(p.Add(n.Scale(2*s.pace)), n.Scale(-1), 4*s.pace); ok {
					lift = max(lift, q.Sub(p).Dot(n))
				}
			}
			for _, k := range [4]int{j*g.nu + i, j*g.nu + i + 1, (j+1)*g.nu + i, (j+1)*g.nu + i + 1} {
				g.lift[k] = max(g.lift[k], lift)
			}
		}
	}
	return g, true
}

// at returns the surface at (u, v) and the way it faces. Each cell is two triangles that meet on the line from its lower right to its upper left.
func (g *grid) at(u, v float64) (p, n cadcore.Vec3, lift float64) {
	x, y := (u-g.u0)/g.du, (v-g.v0)/g.dv
	i, j := min(max(int(x), 0), g.nu-2), min(max(int(y), 0), g.nv-2)
	x, y = x-float64(i), y-float64(j)
	k := j*g.nu + i
	at, share := [3]int{k, k + 1, k + g.nu}, [3]float64{1 - x - y, x, y}
	if x+y > 1 {
		at, share = [3]int{k + g.nu + 1, k + g.nu, k + 1}, [3]float64{x + y - 1, 1 - x, 1 - y}
	}
	for c, k := range at {
		p, n = p.Add(g.p[k].Scale(share[c])), n.Add(g.n[k].Scale(share[c]))
		lift += g.lift[k] * share[c]
	}
	return p, n.Norm(), lift
}

// bends reports whether a line across the surface, and one up it, leaves the straight line between its ends by more than tol, and whether the surface twists by as much between two lines up it or two across.
func (g *grid) bends(tol float64) (across, up, twist bool) {
	off := func(a, b, p cadcore.Vec3, i, n int) bool {
		return a.Lerp(b, float64(i)/float64(n-1)).Sub(p).Len() > tol
	}
	last := (g.nv - 1) * g.nu
	for j := range g.nv {
		row := g.p[j*g.nu : (j+1)*g.nu]
		for i := range g.nu {
			across = across || off(row[0], row[g.nu-1], row[i], i, g.nu)
			up = up || off(g.p[i], g.p[last+i], row[i], j, g.nv)
		}
	}
	turned := func(a, b, c, d cadcore.Vec3) bool { return a.Add(d).Sub(b).Sub(c).Len() > 4*tol }
	for i := range g.nu - 1 {
		twist = twist || turned(g.p[i], g.p[i+1], g.p[last+i], g.p[last+i+1])
	}
	for j := range g.nv - 1 {
		a, b := g.p[j*g.nu:], g.p[(j+1)*g.nu:]
		twist = twist || turned(a[0], a[g.nu-1], b[0], b[g.nu-1])
	}
	return across, up, twist
}

// Wrap lays flat, which lies in the XZ plane like a text, read from above with -Z up the page, with what stands at the height foot on s, and returns it there. Details of about size follow the surface.
func (s *Surface) Wrap(flat *cadcore.PolyMesh, foot, size float64) (*cadcore.PolyMesh, error) {
	bb := flat.Bounds()
	u0, u1, v0, v1 := bb.Min.X, bb.Max.X, -bb.Max.Z, -bb.Min.Z
	g, ok := s.measure(u0, u1, v0, v1, size/14)
	if !ok {
		r := s.Room()
		fit := min(-r[0]/min(u0, -1e-9), r[1]/max(u1, 1e-9), -r[2]/min(v0, -1e-9), r[3]/max(v1, 1e-9))
		return nil, &TooWide{W: u1 - u0, H: v1 - v0, Room: r, Fit: min(fit, .98)}
	}
	tol := 2e-4 * size
	across, up, twist := g.bends(tol)
	out := flat.Clone()
	if across || up || twist {
		// A surface that only rolls needs cuts one way; any other is cut into triangles as flat as the grid's, so that front and back stay apart however each is triangulated.
		cells := twist || across && up
		out = cut(flat, g, across || cells, up || cells, cells)
		for i := range out.Faces {
			out.Faces[i].Smooth = true
		}
	}
	for i, v := range out.Verts {
		p, n, lift := g.at(v.X, -v.Z)
		// It is lifted clear of the surface, and its back goes as deep.
		h := v.Y - foot
		if h > 1e-9*size {
			h += lift
		} else {
			h = -lift
		}
		out.Verts[i] = p.Add(n.Scale(h))
	}
	return out, nil
}

// TooWide says that what is laid on a surface goes beyond it: how wide and high it is, how far the surface goes (Surface.Room) and the share of its size that would fit.
type TooWide struct {
	W, H float64
	Room [4]float64
	Fit  float64
}

func (e *TooWide) Error() string {
	return fmt.Sprintf("it is %.3g wide and %.3g high, and the surface goes %.3g to the left, %.3g to the right, %.3g down and %.3g up of there before it ends or turns away", e.W, e.H, e.Room[0], e.Room[1], e.Room[2], e.Room[3])
}

// cut returns m with its faces parted along the lines of g up and across the page, and along the slanting ones of its cells. Faces that shared an edge share the points where it is cut, so a closed mesh stays closed.
func cut(m *cadcore.PolyMesh, g *grid, across, up, slant bool) *cadcore.PolyMesh {
	out := cadcore.NewPolyMesh()
	out.Verts = append(out.Verts, m.Verts...)
	for k, w := range m.SharpEdges {
		out.SharpEdges[k] = w
	}
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			i := out.AddFace(t[:], f.Tag, f.Smooth)
			out.Faces[i].Material = f.Material
		}
	}
	type crossing struct {
		e    cadcore.EdgeKey
		line int
	}
	pass := func(n int, line func(int) float64, of func(cadcore.Vec3) float64, step float64) {
		made := map[crossing]int{}
		eps := 1e-7 * step
		var faces []cadcore.Face
		for _, f := range out.Faces {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, v := range f.Verts {
				x := of(out.Verts[v])
				lo, hi = min(lo, x), max(hi, x)
			}
			rest := f.Verts
			for k := max(1, int((lo-line(0))/step)); k < n-1 && line(k) < hi-eps; k++ {
				x := line(k)
				if x <= lo+eps {
					continue
				}
				var low, high []int
				for i, a := range rest {
					b := rest[(i+1)%len(rest)]
					da, db := of(out.Verts[a])-x, of(out.Verts[b])-x
					if da <= eps {
						low = append(low, a)
					}
					if da >= -eps {
						high = append(high, a)
					}
					if da < -eps && db > eps || da > eps && db < -eps {
						key := crossing{cadcore.MakeEdgeKey(a, b), k}
						c, ok := made[key]
						if !ok {
							p, q := min(a, b), max(a, b)
							vp, vq := out.Verts[p], out.Verts[q]
							t := (x - of(vp)) / (of(vq) - of(vp))
							c = out.AddVert(vp.Lerp(vq, t))
							made[key] = c
							if w := out.EdgeCrease(a, b); w > 0 {
								out.SetEdgeSharp(a, c, w)
								out.SetEdgeSharp(c, b, w)
							}
						}
						low, high = append(low, c), append(high, c)
					}
				}
				if len(low) >= 3 && len(high) >= 3 {
					part := f
					part.Verts = low
					faces = append(faces, part)
					rest = high
				}
			}
			f.Verts = rest
			faces = append(faces, f)
		}
		out.Faces = faces
	}
	if across {
		pass(g.nu, func(i int) float64 { return g.u0 + float64(i)*g.du }, func(v cadcore.Vec3) float64 { return v.X }, g.du)
	}
	if up {
		pass(g.nv, func(j int) float64 { return g.v0 + float64(j)*g.dv }, func(v cadcore.Vec3) float64 { return -v.Z }, g.dv)
	}
	if slant {
		pass(g.nu+g.nv-1, func(k int) float64 { return float64(k) }, func(v cadcore.Vec3) float64 { return (v.X-g.u0)/g.du + (-v.Z-g.v0)/g.dv }, 1)
	}
	return out
}
