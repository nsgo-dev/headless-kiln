package sceneinspect

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// envelopeCells is how many cells the longer side of an object's footprint has in its envelope.
	envelopeCells = 64
	// levelCos is the least cosine to the vertical of a level surface, and uprightSin the most of an upright one's normal.
	levelCos, uprightSin = 0.999, 0.05
	// crossingSamples is about how many points of the outline where an object passes through a surface are looked up on it.
	crossingSamples = 256
)

// surfaceTri is a triangle in world space with its unit normal.
type surfaceTri struct {
	p        [3]math3d.Vec3
	n        math3d.Vec3
	min, max math3d.Vec3
	holes    bool // whether its image has holes, as leaves drawn on a card have
	clear    bool // whether it blends with what lies behind it, as glass does
}

// flatFace is the part of an object's surface that lies in one plane, such as a floor, a table top or the inside of a wall.
type flatFace struct {
	n        math3d.Vec3
	d        float32 // of the plane n·p = d
	area     float32
	min, max math3d.Vec3
	tris     []int32
}

// solid is the surface an object draws.
type solid struct {
	tris []surfaceTri
	box  math3d.AABB
	env  *envelope
	bvh  *cadcore.TriBVH
	// level are its level faces that look up and upright its vertical ones, once faces has sorted them.
	level, upright []*flatFace
	sorted         bool
	found          []int // what column found last
	boxes          []run // what runs returns
}

// newSolid gathers the triangles of ds at the current pose.
func newSolid(ds []*scenemodel.Drawable) *solid {
	s := &solid{box: math3d.AABBEmpty()}
	for _, d := range ds {
		var jm []math3d.Mat4
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			world := scenecore6.PartWorldPositions(d, pi, &jm)
			n, at := len(world), func(i int) int { return i }
			if m.Indexed() {
				n, at = len(m.Indices), func(i int) int { return int(m.Indices[i]) }
			}
			for i := 0; i+2 < n; i += 3 {
				a, b, c := at(i), at(i+1), at(i+2)
				if a >= len(world) || b >= len(world) || c >= len(world) {
					continue
				}
				t := surfaceTri{p: [3]math3d.Vec3{world[a], world[b], world[c]}, holes: d.Parts[pi].Material.AlphaMode == render3d.AlphaMask, clear: d.Parts[pi].Material.AlphaMode == render3d.AlphaBlend}
				cross := t.p[1].Sub(t.p[0]).Cross(t.p[2].Sub(t.p[0]))
				l := cross.Len()
				if !(l > 0) || math.IsInf(float64(l), 0) {
					continue
				}
				t.n = cross.Scale(1 / l)
				t.min, t.max = t.p[0].Min(t.p[1]).Min(t.p[2]), t.p[0].Max(t.p[1]).Max(t.p[2])
				s.box = s.box.ExpandPoint(t.min).ExpandPoint(t.max)
				s.tris = append(s.tris, t)
			}
		}
	}
	return s
}

func wide(v math3d.Vec3) cadcore.Vec3 {
	return cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
}

func (s *solid) tree() *cadcore.TriBVH {
	if s.bvh != nil {
		return s.bvh
	}
	tris := make([]cadcore.BVHTri, len(s.tris))
	for i := range s.tris {
		t := &s.tris[i]
		tris[i] = cadcore.BVHTri{V: [3]cadcore.Vec3{wide(t.p[0]), wide(t.p[1]), wide(t.p[2])}, Normal: wide(t.n), Bounds: cadcore.BBox{Min: wide(t.min), Max: wide(t.max)}, Index: i}
	}
	s.bvh = cadcore.NewTriBVH(tris)
	return s.bvh
}

// distance returns how far the surfaces of s and o are apart and the way from s to o.
func (s *solid) distance(o *solid) (float32, math3d.Vec3) {
	d, a, b := s.tree().ClosestPoints(o.tree())
	return float32(d), math3d.Vec3{X: float32(b.X - a.X), Y: float32(b.Y - a.Y), Z: float32(b.Z - a.Z)}
}

// within reports whether the surface of s comes within d of p.
func (s *solid) within(p math3d.Vec3, d float32) bool {
	at := func(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
	return slices.ContainsFunc(s.tree().QueryPoint(wide(p), float64(d), nil), func(i int) bool {
		t := &s.tris[i]
		q, _, _ := scenecore4.ClosestPointOnTri(at(p), at(t.p[0]), at(t.p[1]), at(t.p[2]))
		return math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}.Dist(p) <= d
	})
}

// boxGap is how far a and b are apart, zero when they overlap.
func boxGap(a, b math3d.AABB) float32 {
	axis := func(amin, amax, bmin, bmax float32) float32 { return max(bmin-amax, amin-bmax, 0) }
	return math3d.Vec3{X: axis(a.Min.X, a.Max.X, b.Min.X, b.Max.X), Y: axis(a.Min.Y, a.Max.Y, b.Min.Y, b.Max.Y), Z: axis(a.Min.Z, a.Max.Z, b.Min.Z, b.Max.Z)}.Len()
}

// envelope is the underside of an object: over a grid of its footprint, the lowest point of its surface at the middle of each cell and its lowest vertex in it.
type envelope struct {
	x0, z0, cell float32
	nx, nz       int
	mid          []float32 // height at the middle of a cell, +Inf where the object is not over it
	low          []math3d.Vec3
}

func (e *envelope) cellAt(x, z float32) (int, int) {
	return min(max(int((x-e.x0)/e.cell), 0), e.nx-1), min(max(int((z-e.z0)/e.cell), 0), e.nz-1)
}

// heightAt returns the height of t over (x, z), when it lies over it.
func (t *surfaceTri) heightAt(x, z float32) (float32, bool) {
	a, b, c := t.p[0], t.p[1], t.p[2]
	area := (b.X-a.X)*(c.Z-a.Z) - (c.X-a.X)*(b.Z-a.Z)
	if area == 0 {
		return 0, false
	}
	u := ((b.X-x)*(c.Z-z) - (c.X-x)*(b.Z-z)) / area
	v := ((c.X-x)*(a.Z-z) - (a.X-x)*(c.Z-z)) / area
	w := 1 - u - v
	if u < -1e-5 || v < -1e-5 || w < -1e-5 {
		return 0, false
	}
	return u*a.Y + v*b.Y + w*c.Y, true
}

func (s *solid) underside() *envelope {
	if s.env != nil {
		return s.env
	}
	size := s.box.Size()
	e := &envelope{x0: s.box.Min.X, z0: s.box.Min.Z, cell: max(size.X, size.Z, 1e-4) / envelopeCells}
	e.nx, e.nz = min(int(size.X/e.cell)+1, envelopeCells), min(int(size.Z/e.cell)+1, envelopeCells)
	inf := float32(math.Inf(1))
	e.mid, e.low = make([]float32, e.nx*e.nz), make([]math3d.Vec3, e.nx*e.nz)
	for i := range e.mid {
		e.mid[i], e.low[i].Y = inf, inf
	}
	for i := range s.tris {
		t := &s.tris[i]
		for _, p := range t.p {
			x, z := e.cellAt(p.X, p.Z)
			if l := &e.low[z*e.nx+x]; p.Y < l.Y {
				*l = p
			}
		}
		x0, z0 := e.cellAt(t.min.X, t.min.Z)
		x1, z1 := e.cellAt(t.max.X, t.max.Z)
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				if y, ok := t.heightAt(e.x0+(float32(x)+.5)*e.cell, e.z0+(float32(z)+.5)*e.cell); ok && y < e.mid[z*e.nx+x] {
					e.mid[z*e.nx+x] = y
				}
			}
		}
	}
	s.env = e
	return e
}

// columnTris is from how many triangles on column looks them up in the tree, such as those of a terrain.
const columnTris = 2048

// column returns the indices of the triangles of s that may lie in or under the box from lo to hi.
func (s *solid) column(lo, hi math3d.Vec3) []int {
	if len(s.tris) >= columnTris {
		lo.Y = s.box.Min.Y
		s.found = s.tree().QueryBox(cadcore.BBox{Min: wide(lo), Max: wide(hi)}, 1e-6, s.found[:0])
		return s.found
	}
	if len(s.found) != len(s.tris) {
		s.found = make([]int, len(s.tris))
		for i := range s.found {
			s.found[i] = i
		}
	}
	return s.found
}

// drop returns how far s, moved by shift, can sink before it stands on o: zero when it does, within tol, and +Inf when nothing of o lies under it. Of the points of s, foot reports that one within tol of its lowest stands on a side of o that looks up.
func (s *solid) drop(o *solid, shift math3d.Vec3, tol float32) (gap float32, foot bool) {
	gap = float32(math.Inf(1))
	lo, hi := s.box.Min.Add(shift), s.box.Max.Add(shift)
	if lo.X > o.box.Max.X || hi.X < o.box.Min.X || lo.Z > o.box.Max.Z || hi.Z < o.box.Min.Z || hi.Y < o.box.Min.Y-tol {
		return gap, false
	}
	e := s.underside()
	up := false
	see := func(own, under float32) {
		if g := own - under; g >= -tol {
			gap = min(gap, max(g, 0))
			foot = foot || up && g <= tol && own <= lo.Y+tol
		}
	}
	for _, i := range o.column(lo, hi.Add(math3d.Vec3{Y: tol})) {
		t := &o.tris[i]
		if t.min.Y > hi.Y+tol || t.min.X > hi.X || t.max.X < lo.X || t.min.Z > hi.Z || t.max.Z < lo.Z {
			continue
		}
		up = t.n.Y > .1
		x0, z0 := e.cellAt(t.min.X-shift.X, t.min.Z-shift.Z)
		x1, z1 := e.cellAt(t.max.X-shift.X, t.max.Z-shift.Z)
		for z := z0; z <= z1; z++ {
			for x := x0; x <= x1; x++ {
				c := z*e.nx + x
				if y := e.mid[c]; !math.IsInf(float64(y), 1) {
					if h, ok := t.heightAt(e.x0+(float32(x)+.5)*e.cell+shift.X, e.z0+(float32(z)+.5)*e.cell+shift.Z); ok {
						see(y+shift.Y, h)
					}
				}
				if p := e.low[c]; !math.IsInf(float64(p.Y), 1) {
					if h, ok := t.heightAt(p.X+shift.X, p.Z+shift.Z); ok {
						see(p.Y+shift.Y, h)
					}
				}
			}
		}
		// What is smaller than a cell of s, such as the legs a wide board lies on, is met by its own corners.
		for _, p := range t.p {
			if p.X < lo.X || p.X > hi.X || p.Z < lo.Z || p.Z > hi.Z {
				continue
			}
			x, z := e.cellAt(p.X-shift.X, p.Z-shift.Z)
			if y := e.mid[z*e.nx+x]; !math.IsInf(float64(y), 1) {
				see(y+shift.Y, p.Y)
			}
		}
	}
	return gap, foot
}

// faces sorts the level and upright triangles of s by the plane they lie in. Cards of leaves are no walls, though they stand upright.
func (s *solid) faces() (level, upright []*flatFace) {
	if s.sorted {
		return s.level, s.upright
	}
	s.sorted = true
	type key struct{ x, y, z, d int32 }
	const grain = 2e-3
	at := map[key]*flatFace{}
	for i := range s.tris {
		t := &s.tris[i]
		up := t.n.Y >= levelCos
		if !up && (t.holes || max(t.n.Y, -t.n.Y) > uprightSin) {
			continue
		}
		d := t.n.Dot(t.p[0])
		k := key{int32(math.Round(float64(t.n.X * 50))), int32(math.Round(float64(t.n.Y * 50))), int32(math.Round(float64(t.n.Z * 50))), int32(math.Round(float64(d / grain)))}
		var f *flatFace
		for _, o := range []int32{0, -1, 1} {
			k := k
			k.d += o
			if g := at[k]; g != nil && max(g.d-d, d-g.d) <= grain {
				f = g
				break
			}
		}
		if f == nil {
			f = &flatFace{n: t.n, d: d, min: t.min, max: t.max}
			at[k] = f
			if up {
				s.level = append(s.level, f)
			} else {
				s.upright = append(s.upright, f)
			}
		}
		f.area += t.p[1].Sub(t.p[0]).Cross(t.p[2].Sub(t.p[0])).Len() / 2
		f.min, f.max = f.min.Min(t.min), f.max.Max(t.max)
		f.tris = append(f.tris, int32(i))
	}
	return s.level, s.upright
}

// runLen is how many triangles in a row share one box.
const runLen = 32

// run is the box of some triangles.
type run math3d.AABB

// along bounds how far the box reaches along n past d, with room for rounding.
func (r *run) along(n math3d.Vec3, d float32) (least, most float32) {
	axis := func(n, lo, hi float32) (float32, float32, float32) {
		a, b := n*lo, n*hi
		return min(a, b), max(a, b), max(a, -a, b, -b)
	}
	x0, x1, x := axis(n.X, r.Min.X, r.Max.X)
	y0, y1, y := axis(n.Y, r.Min.Y, r.Max.Y)
	z0, z1, z := axis(n.Z, r.Min.Z, r.Max.Z)
	slack := 2e-6 * (x + y + z + max(d, -d))
	return x0 + y0 + z0 - d - slack, x1 + y1 + z1 - d + slack
}

// runs are the boxes of every runLen triangles of s, whose neighbours in a file are mostly neighbours in space.
func (s *solid) runs() []run {
	if s.boxes == nil {
		s.boxes = make([]run, (len(s.tris)+runLen-1)/runLen)
		for i := range s.boxes {
			b := math3d.AABBEmpty()
			for k := i * runLen; k < min((i+1)*runLen, len(s.tris)); k++ {
				b = b.ExpandPoint(s.tris[k].min).ExpandPoint(s.tris[k].max)
			}
			s.boxes[i] = run(b)
		}
	}
	return s.boxes
}

// crossing measures how s, moved by shift, passes through the face f of o: the share of the outline it has in the plane that lies on the face, and how far it reaches behind it and in front of it.
func (s *solid) crossing(o *solid, f *flatFace, shift math3d.Vec3) (share, behind, front float32) {
	d := f.d - f.n.Dot(shift)
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	type cut struct {
		mid math3d.Vec3
		len float32
	}
	var cuts []cut
	var total float32
	runs := s.runs()
	for r := range runs {
		// Triangles all clear of the plane, and no farther from it than others, have nothing to add.
		if least, most := runs[r].along(f.n, d); (least > 0 || most < 0) && least >= lo && most <= hi {
			continue
		}
		for i := r * runLen; i < min((r+1)*runLen, len(s.tris)); i++ {
			t := &s.tris[i]
			h := [3]float32{f.n.Dot(t.p[0]) - d, f.n.Dot(t.p[1]) - d, f.n.Dot(t.p[2]) - d}
			lo, hi = min(lo, h[0], h[1], h[2]), max(hi, h[0], h[1], h[2])
			var ends [2]math3d.Vec3
			n := 0
			for k := range 3 {
				a, b := h[k], h[(k+1)%3]
				if (a < 0) != (b < 0) && n < 2 {
					ends[n] = t.p[k].Lerp(t.p[(k+1)%3], a/(a-b))
					n++
				}
			}
			if n == 2 {
				l := ends[0].Dist(ends[1])
				cuts, total = append(cuts, cut{ends[0].Add(ends[1]).Scale(.5).Add(shift), l}), total+l
			}
		}
	}
	behind, front = -lo, hi
	if total <= 0 {
		return 0, behind, front
	}
	// The face's triangles near the outline, with the axis they are flattest along left out.
	near := math3d.AABBEmpty()
	for _, c := range cuts {
		near = near.ExpandPoint(c.mid)
	}
	var tris []*surfaceTri
	for _, ti := range f.tris {
		if t := &o.tris[ti]; (math3d.AABB{Min: t.min, Max: t.max}).Intersects(math3d.AABB{Min: near.Min.Sub(math3d.Vec3{X: .01, Y: .01, Z: .01}), Max: near.Max.Add(math3d.Vec3{X: .01, Y: .01, Z: .01})}) {
			tris = append(tris, t)
		}
	}
	var on, pending float32
	for _, c := range cuts {
		// Outlines of many short pieces are looked up every so often.
		if pending += c.len; pending < total/crossingSamples {
			continue
		}
		for _, t := range tris {
			if t.covers(c.mid) {
				on += pending
				break
			}
		}
		pending = 0
	}
	return min(on/total, 1), behind, front
}

// reaches reports whether a triangle of the face f of s comes near box. Nothing in box passes through f where none does: a face of a terrain is a few triangles far apart that happen to lie in one plane.
func (s *solid) reaches(f *flatFace, box math3d.AABB) bool {
	const near = .02
	box.Min, box.Max = box.Min.Sub(math3d.Vec3{X: near, Y: near, Z: near}), box.Max.Add(math3d.Vec3{X: near, Y: near, Z: near})
	return slices.ContainsFunc(f.tris, func(i int32) bool {
		t := &s.tris[i]
		return (math3d.AABB{Min: t.min, Max: t.max}).Intersects(box)
	})
}

// covers reports whether p, a point in the plane of t, lies in t.
func (t *surfaceTri) covers(p math3d.Vec3) bool {
	const slack = -1e-6
	for k := range 3 {
		a, b := t.p[k], t.p[(k+1)%3]
		if b.Sub(a).Cross(p.Sub(a)).Dot(t.n) < slack {
			return false
		}
	}
	return true
}
