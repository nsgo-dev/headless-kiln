package collision

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
)

// MaxHullVertices is the most corners a convex collider may have: NSGo Game's physics3d.MaxHullVertices, the limit of its convex hulls.
const MaxHullVertices = physics3d.MaxHullVertices

// DefaultPieces and MaxPieces bound -collision decompose:N.
const (
	DefaultPieces = 32
	MaxPieces     = 64
)

// Mode names how Fit builds colliders.
type Mode struct {
	Kind string // "hull", "box", "capsule", "decompose" or "bones"
	// Pieces is the most hulls decompose may return.
	Pieces int
	// Bone is the shape bones fits to each bone's vertices: Capsule or Box.
	Bone Kind
}

// ParseMode parses hull, box, capsule, decompose, decompose:N, bones, bones:capsule or bones:box.
func ParseMode(s string) (Mode, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	name, arg, hasArg := strings.Cut(s, ":")
	switch name {
	case "hull", "box", "capsule":
		if hasArg {
			return Mode{}, fmt.Errorf("%s takes no :N", name)
		}
		return Mode{Kind: name}, nil
	case "decompose":
		m := Mode{Kind: name, Pieces: DefaultPieces}
		if hasArg {
			n, err := strconv.Atoi(arg)
			if err != nil || n < 1 || n > MaxPieces {
				return Mode{}, fmt.Errorf("decompose:N needs N from 1 to %d, got %q", MaxPieces, arg)
			}
			m.Pieces = n
		}
		return m, nil
	case "bones":
		m := Mode{Kind: name, Bone: Capsule}
		if hasArg {
			switch Kind(arg) {
			case Capsule, Box:
				m.Bone = Kind(arg)
			default:
				return Mode{}, fmt.Errorf("bones:shape needs capsule or box, got %q", arg)
			}
		}
		return m, nil
	}
	return Mode{}, fmt.Errorf("want hull, box, capsule, decompose[:N] or bones[:capsule|box], got %q", s)
}

func (m Mode) String() string {
	if m.Kind == "decompose" {
		return fmt.Sprintf("decompose:%d", m.Pieces)
	}
	if m.Kind == "bones" && m.Bone == Box {
		return "bones:box"
	}
	return m.Kind
}

// ErrNoVolume is returned when a mesh's points span no volume, or decompose finds that it encloses none.
var ErrNoVolume = errors.New("the mesh encloses no volume")

// Fit returns the colliders mode fits to the triangles tris, which may come from several overlapping closed parts.
func Fit(tris [][3]cadcore.Vec3, mode Mode) ([]Shape, error) {
	if len(tris) == 0 {
		return nil, ErrNoVolume
	}
	pts := make([]cadcore.Vec3, 0, 3*len(tris))
	for _, t := range tris {
		pts = append(pts, t[0], t[1], t[2])
	}
	h, err := makeHull(pts)
	if err != nil {
		return nil, ErrNoVolume
	}
	switch mode.Kind {
	case "hull":
		c, err := capHull(h, MaxHullVertices)
		if err != nil {
			return nil, err
		}
		return []Shape{convexShape(c)}, nil
	case "box":
		return []Shape{fitBox(h)}, nil
	case "capsule":
		return []Shape{fitCapsule(h, fitBox(h))}, nil
	case "decompose":
		return decompose(tris, mode.Pieces, decomposeResolution)
	}
	return nil, fmt.Errorf("collision: unknown mode %q", mode.Kind)
}

// FitPoints returns the Capsule, Box or Sphere kind fits around pts, as Fit fits it around a mesh.
func FitPoints(pts []cadcore.Vec3, kind Kind) (Shape, error) {
	shapes, err := FitPointsEach(pts, kind)
	if err != nil {
		return Shape{}, err
	}
	return shapes[0], nil
}

// FitPointsEach returns the shape FitPoints fits around pts for each of kinds, finding the hull and box they share once.
func FitPointsEach(pts []cadcore.Vec3, kinds ...Kind) ([]Shape, error) {
	h, err := makeHull(pts)
	if err != nil {
		return nil, ErrNoVolume
	}
	box := fitBox(h)
	shapes := make([]Shape, len(kinds))
	for i, kind := range kinds {
		switch kind {
		case Capsule:
			shapes[i] = fitCapsule(h, box)
		case Box:
			shapes[i] = box
		case Sphere:
			shapes[i] = fitSphere(h, box)
		default:
			return nil, fmt.Errorf("collision: cannot fit %q to points", kind)
		}
	}
	return shapes, nil
}

const (
	// fitBoxMaxFaces is the most triangles of a hull whose every face fitBox may line a box up with; the work grows with their square.
	fitBoxMaxFaces = 2048
	// outermostPairs is how many pairs of opposite directions outermost looks in.
	outermostPairs = 256
)

// outermost returns the points of pts, at least one, farthest out in outermostPairs pairs of directions, some of them more than once.
func outermost(pts []cadcore.Vec3) []cadcore.Vec3 {
	out := make([]cadcore.Vec3, 0, 2*outermostPairs)
	for _, u := range spreadDirections(outermostPairs) {
		along, against := farthestAlong(pts, u)
		out = append(out, pts[along.i], pts[against.i])
	}
	return out
}

// fitBox returns a small oriented box around h: the smallest of the world axes, h's principal axes and, for each face of h, the face normal with the tightest rectangle around h's outline seen along it. A hull of more than fitBoxMaxFaces triangles gets the frames of the hull of its outermost points instead, whose faces lie nearly as its own; the box still holds all of h.
func fitBox(h hull) Shape {
	frames := h
	if len(h.tris) > fitBoxMaxFaces {
		if o, err := makeHull(outermost(h.verts)); err == nil {
			frames = o
		}
	}
	// crosses are twice the area vectors of the faces of frames: a box along n is no smaller than the outline of frames seen along n, half the sum of the faces' areas seen that way, times its extent along n.
	crosses := make([]cadcore.Vec3, len(frames.tris))
	for i, t := range frames.tris {
		a := frames.verts[t[0]]
		crosses[i] = frames.verts[t[1]].Sub(a).Cross(frames.verts[t[2]].Sub(a))
	}
	least := func(n cadcore.Vec3) float64 {
		outline, lo, hi := 0.0, math.Inf(1), math.Inf(-1)
		for _, c := range crosses {
			outline += math.Abs(c.Dot(n)) / 4
		}
		for _, p := range frames.verts {
			d := p.Dot(n)
			lo, hi = min(lo, d), max(hi, d)
		}
		return outline * (hi - lo)
	}
	best := Shape{Kind: Box}
	bestVol := math.Inf(1)
	try := func(axes [3]cadcore.Vec3) {
		lo, hi := [3]float64{}, [3]float64{}
		for a := range 3 {
			lo[a], hi[a] = math.Inf(1), math.Inf(-1)
			for _, p := range h.verts {
				d := p.Dot(axes[a])
				lo[a], hi[a] = min(lo[a], d), max(hi[a], d)
			}
		}
		vol := (hi[0] - lo[0]) * (hi[1] - lo[1]) * (hi[2] - lo[2])
		// A candidate must be clearly smaller to win, so near-ties keep the earlier, simpler frame.
		if vol >= bestVol*(1-1e-9) {
			return
		}
		bestVol = vol
		axes = canonicalAxes(axes)
		var c cadcore.Vec3
		var half [3]float64
		for a := range 3 {
			lo[a], hi[a] = math.Inf(1), math.Inf(-1)
			for _, p := range h.verts {
				d := p.Dot(axes[a])
				lo[a], hi[a] = min(lo[a], d), max(hi[a], d)
			}
			c = c.Add(axes[a].Scale((lo[a] + hi[a]) / 2))
			half[a] = (hi[a] - lo[a]) / 2
		}
		best.Axes, best.Center, best.Half = axes, c, cadcore.Vec3{X: half[0], Y: half[1], Z: half[2]}
	}
	try([3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}})
	try(principalAxes(h))
	for _, n := range faceNormals(frames) {
		// The margin is far above rounding, so only frames that try would turn down are left out.
		if least(n)*(1-1e-6) >= bestVol {
			continue
		}
		u, v := perpBasis(n)
		pts2 := make([]cadcore.Vec2, len(frames.verts))
		for i, p := range frames.verts {
			pts2[i] = cadcore.Vec2{X: p.Dot(u), Y: p.Dot(v)}
		}
		e := minAreaRectDir(pts2)
		a0 := u.Scale(e.X).Add(v.Scale(e.Y)).Norm()
		try([3]cadcore.Vec3{a0, n.Cross(a0).Norm(), n})
	}
	return best
}

// fitCapsule returns a capsule around h along the longest axis of box, fitBox's box around h, its radius the smallest circle around h's outline seen along that axis.
func fitCapsule(h hull, box Shape) Shape {
	half := [3]float64{box.Half.X, box.Half.Y, box.Half.Z}
	long := 0
	for a := 1; a < 3; a++ {
		if half[a] > half[long]*(1+1e-9) {
			long = a
		}
	}
	d := box.Axes[long]
	u := box.Axes[(long+1)%3]
	v := box.Axes[(long+2)%3]
	pts2 := make([]cadcore.Vec2, len(h.verts))
	for i, p := range h.verts {
		q := p.Sub(box.Center)
		pts2[i] = cadcore.Vec2{X: q.Dot(u), Y: q.Dot(v)}
	}
	cc, r := minEnclosingCircle(pts2)
	top, bot := math.Inf(-1), math.Inf(1)
	for i, p := range h.verts {
		t := p.Sub(box.Center).Dot(d)
		rho2 := pts2[i].Sub(cc).LenSq()
		s := math.Sqrt(max(0, r*r-rho2))
		top, bot = max(top, t-s), min(bot, t+s)
	}
	mid := (top + bot) / 2
	hh := max(0, (top-bot)/2)
	c := box.Center.Add(u.Scale(cc.X)).Add(v.Scale(cc.Y)).Add(d.Scale(mid))
	return Shape{Kind: Capsule, Center: c, Axes: [3]cadcore.Vec3{u, d, u.Cross(d).Norm()}, Radius: r, HalfHeight: hh}
}

// fitSphere returns a tight enclosing sphere around h: the smaller of Ritter's sphere from h's extreme vertices and the sphere centred at the centre of box, fitBox's box around h, expanded so every hull vertex lies inside.
func fitSphere(h hull, box Shape) Shape {
	boxR := 0.0
	for _, p := range h.verts {
		boxR = max(boxR, p.Sub(box.Center).Len())
	}
	var lo, hi [3]int
	for a := range 3 {
		lo[a], hi[a] = 0, 0
		for i, p := range h.verts {
			if p.Axis(a) < h.verts[lo[a]].Axis(a) {
				lo[a] = i
			}
			if p.Axis(a) > h.verts[hi[a]].Axis(a) {
				hi[a] = i
			}
		}
	}
	bestD2 := -1.0
	bestA, bestB := 0, 0
	for a := range 3 {
		d2 := h.verts[hi[a]].Sub(h.verts[lo[a]]).LenSq()
		if d2 > bestD2 {
			bestD2, bestA, bestB = d2, lo[a], hi[a]
		}
	}
	c := h.verts[bestA].Add(h.verts[bestB]).Scale(0.5)
	r := math.Sqrt(bestD2) * 0.5
	for range 2 {
		for _, p := range h.verts {
			d := p.Sub(c).Len()
			if d > r {
				newR := (r + d) * 0.5
				c = c.Add(p.Sub(c).Scale((newR - r) / d))
				r = newR
			}
		}
	}
	r = 0
	for _, p := range h.verts {
		r = max(r, p.Sub(c).Len())
	}
	if boxR < r {
		c, r = box.Center, boxR
	}
	return Shape{Kind: Sphere, Center: c, Axes: [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}, Radius: r}
}

// canonicalAxes signs each axis so its largest component is positive, then flips the third if needed to keep the frame right-handed.
func canonicalAxes(axes [3]cadcore.Vec3) [3]cadcore.Vec3 {
	for a := range 3 {
		v := axes[a]
		big := v.X
		if math.Abs(v.Y) > math.Abs(big) {
			big = v.Y
		}
		if math.Abs(v.Z) > math.Abs(big) {
			big = v.Z
		}
		if big < 0 {
			axes[a] = v.Neg()
		}
	}
	if axes[0].Cross(axes[1]).Dot(axes[2]) < 0 {
		axes[2] = axes[2].Neg()
	}
	return axes
}

// principalAxes returns the eigenvectors of the covariance of h's surface, weighted by area, by cyclic Jacobi rotations.
func principalAxes(h hull) [3]cadcore.Vec3 {
	var area float64
	var mean cadcore.Vec3
	for _, t := range h.tris {
		a, b, c := h.verts[t[0]], h.verts[t[1]], h.verts[t[2]]
		w := b.Sub(a).Cross(c.Sub(a)).Len() / 2
		area += w
		mean = mean.Add(a.Add(b).Add(c).Scale(w / 3))
	}
	if !(area > 0) {
		return [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}
	}
	mean = mean.Scale(1 / area)
	var m [3][3]float64
	for _, t := range h.tris {
		a, b, c := h.verts[t[0]].Sub(mean), h.verts[t[1]].Sub(mean), h.verts[t[2]].Sub(mean)
		w := b.Sub(a).Cross(c.Sub(a)).Len() / 2
		pa, pb, pc := [3]float64{a.X, a.Y, a.Z}, [3]float64{b.X, b.Y, b.Z}, [3]float64{c.X, c.Y, c.Z}
		for i := range 3 {
			for j := range 3 {
				// The exact second moment of a triangle with uniform density.
				s := pa[i]*pa[j] + pb[i]*pb[j] + pc[i]*pc[j]
				q := (pa[i] + pb[i] + pc[i]) * (pa[j] + pb[j] + pc[j])
				m[i][j] += w * (s + q) / 12
			}
		}
	}
	vecs := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 32 {
		off := m[0][1]*m[0][1] + m[0][2]*m[0][2] + m[1][2]*m[1][2]
		if off < 1e-30*(m[0][0]*m[0][0]+m[1][1]*m[1][1]+m[2][2]*m[2][2]+1e-300) {
			break
		}
		for _, pq := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if m[p][q] == 0 {
				continue
			}
			theta := (m[q][q] - m[p][p]) / (2 * m[p][q])
			t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
			if theta < 0 {
				t = -t
			}
			c := 1 / math.Sqrt(t*t+1)
			s := t * c
			for k := range 3 {
				mkp, mkq := m[k][p], m[k][q]
				m[k][p], m[k][q] = c*mkp-s*mkq, s*mkp+c*mkq
			}
			for k := range 3 {
				mpk, mqk := m[p][k], m[q][k]
				m[p][k], m[q][k] = c*mpk-s*mqk, s*mpk+c*mqk
			}
			for k := range 3 {
				vkp, vkq := vecs[k][p], vecs[k][q]
				vecs[k][p], vecs[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
			}
		}
	}
	var out [3]cadcore.Vec3
	for a := range 3 {
		out[a] = cadcore.Vec3{X: vecs[0][a], Y: vecs[1][a], Z: vecs[2][a]}.Norm()
	}
	if out[0].Cross(out[1]).Dot(out[2]) < 0 {
		out[2] = out[2].Neg()
	}
	return out
}

// faceNormals returns the distinct outward normals of h's faces, coplanar triangles counted once, in the order of h's triangles.
func faceNormals(h hull) []cadcore.Vec3 {
	ns, _ := h.planes()
	var out []cadcore.Vec3
	for _, n := range ns {
		dup := false
		for _, o := range out {
			if o.Dot(n) > 1-1e-9 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, n)
		}
	}
	return out
}

// perpBasis returns two unit vectors perpendicular to n and to each other.
func perpBasis(n cadcore.Vec3) (cadcore.Vec3, cadcore.Vec3) {
	ref := cadcore.Vec3{X: 1}
	if math.Abs(n.X) > 0.9 {
		ref = cadcore.Vec3{Y: 1}
	}
	u := ref.Sub(n.Scale(ref.Dot(n))).Norm()
	return u, n.Cross(u).Norm()
}

// hull2D returns the convex hull of pts counterclockwise by Andrew's monotone chain.
func hull2D(pts []cadcore.Vec2) []cadcore.Vec2 {
	p := slices.Clone(pts)
	slices.SortFunc(p, func(a, b cadcore.Vec2) int {
		if a.X != b.X {
			if a.X < b.X {
				return -1
			}
			return 1
		}
		switch {
		case a.Y < b.Y:
			return -1
		case a.Y > b.Y:
			return 1
		}
		return 0
	})
	p = slices.Compact(p)
	if len(p) < 3 {
		return p
	}
	cross := func(o, a, b cadcore.Vec2) float64 { return a.Sub(o).Cross(b.Sub(o)) }
	var h []cadcore.Vec2
	for _, q := range p {
		for len(h) >= 2 && cross(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	lower := len(h) + 1
	for i := len(p) - 2; i >= 0; i-- {
		q := p[i]
		for len(h) >= lower && cross(h[len(h)-2], h[len(h)-1], q) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, q)
	}
	return h[:len(h)-1]
}

// minAreaRectDir returns the unit direction of one side of the smallest-area rectangle around pts, which runs along an edge of their convex hull.
func minAreaRectDir(pts []cadcore.Vec2) cadcore.Vec2 {
	h := hull2D(pts)
	best, bestArea := cadcore.Vec2{X: 1}, math.Inf(1)
	for i := range h {
		e := h[(i+1)%len(h)].Sub(h[i])
		l := e.Len()
		if l == 0 {
			continue
		}
		e = cadcore.Vec2{X: e.X / l, Y: e.Y / l}
		perp := cadcore.Vec2{X: -e.Y, Y: e.X}
		lo0, hi0, lo1, hi1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, q := range h {
			a, b := q.Dot(e), q.Dot(perp)
			lo0, hi0, lo1, hi1 = min(lo0, a), max(hi0, a), min(lo1, b), max(hi1, b)
		}
		if area := (hi0 - lo0) * (hi1 - lo1); area < bestArea*(1-1e-9) {
			best, bestArea = e, area
		}
	}
	return best
}

// minEnclosingCircle returns the centre and radius of the smallest circle around pts, by Welzl's incremental algorithm over a fixed pseudo-random order.
func minEnclosingCircle(pts []cadcore.Vec2) (cadcore.Vec2, float64) {
	p := hull2D(pts)
	if len(p) == 0 {
		return cadcore.Vec2{}, 0
	}
	// A fixed shuffle keeps the expected linear running time without making the result depend on anything but the points.
	seed := uint64(0x9E3779B97F4A7C15)
	for i := len(p) - 1; i > 0; i-- {
		seed = seed*6364136223846793005 + 1442695040888963407
		j := int((seed >> 33) % uint64(i+1))
		p[i], p[j] = p[j], p[i]
	}
	var scale float64
	for _, q := range p {
		scale = max(scale, math.Abs(q.X), math.Abs(q.Y))
	}
	eps := 1e-12 * (scale + 1e-300)
	inside := func(c cadcore.Vec2, r float64, q cadcore.Vec2) bool { return q.Sub(c).Len() <= r+eps }
	two := func(a, b cadcore.Vec2) (cadcore.Vec2, float64) {
		c := cadcore.Vec2{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
		return c, a.Sub(c).Len()
	}
	three := func(a, b, q cadcore.Vec2) (cadcore.Vec2, float64) {
		bx, by := b.X-a.X, b.Y-a.Y
		cx, cy := q.X-a.X, q.Y-a.Y
		d := 2 * (bx*cy - by*cx)
		if math.Abs(d) < 1e-300 {
			// Collinear: the circle on the farthest pair.
			c1, r1 := two(a, b)
			c2, r2 := two(a, q)
			c3, r3 := two(b, q)
			if r1 >= r2 && r1 >= r3 {
				return c1, r1
			}
			if r2 >= r3 {
				return c2, r2
			}
			return c3, r3
		}
		b2, c2 := bx*bx+by*by, cx*cx+cy*cy
		ux := (cy*b2 - by*c2) / d
		uy := (bx*c2 - cx*b2) / d
		return cadcore.Vec2{X: a.X + ux, Y: a.Y + uy}, math.Hypot(ux, uy)
	}
	c, r := p[0], 0.0
	for i := 1; i < len(p); i++ {
		if inside(c, r, p[i]) {
			continue
		}
		c, r = p[i], 0
		for j := range i {
			if inside(c, r, p[j]) {
				continue
			}
			c, r = two(p[i], p[j])
			for k := range j {
				if !inside(c, r, p[k]) {
					c, r = three(p[i], p[j], p[k])
				}
			}
		}
	}
	// Grow by the tolerance the tests allowed, so every point is inside in exact arithmetic too.
	for _, q := range pts {
		r = max(r, q.Sub(c).Len())
	}
	return c, r
}
