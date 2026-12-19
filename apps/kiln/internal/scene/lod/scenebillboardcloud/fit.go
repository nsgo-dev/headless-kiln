// Package scenebillboardcloud fits a billboard cloud to a model, as Décoret et al. describe in "Billboard Clouds for Extreme Model Simplification" (2003): a few textured planes, each standing for the triangles that lie within a distance of it, for far levels of detail that keep the model's silhouette and parallax better than cards crossed through its centre.
package scenebillboardcloud

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
)

const (
	// DefaultMaxPlanes is the plane budget: 16 quads (32 triangles) is a far level whose cost is still negligible next to the levels it replaces, and tree crowns of a few dozen leaf clusters settle into that many planes within DefaultError.
	DefaultMaxPlanes = 16
	// MaxPlanesLimit bounds the plane budget; a cloud with more planes than this costs as much as a decimated level.
	MaxPlanesLimit = 256
	// DefaultError is the distance a triangle may lie from its plane, as a fraction of the model's bounding diagonal. kiln lodgen hands over to its far level at a -far-screen of 0.02 by default, when the bounding sphere, whose diameter is the diagonal, spans about 22 pixels of a 1080-pixel screen; 3% of the diagonal is then under 0.7 pixels, so the cards' parallax does not show. Thin parts are what bound it from above: at 5% the cards that face a tree trunk from different sides already stand apart by more than its width and draw it twice.
	DefaultError = 0.03
	// MaxError bounds the error fraction; at half the diagonal one plane takes the whole model.
	MaxError = 0.5
	// DefaultMaxAngle, in degrees, is how far a triangle's normal may turn from its plane's: a triangle at 60 degrees keeps half its area on the plane, so its texture keeps at least half its texel density, and steeper triangles wait for a plane that faces them.
	DefaultMaxAngle = 60.0

	// directions is the number of candidate plane normals sampled on the sphere, about 12.7 degrees apart, to which each round adds the normals of its largest triangles.
	directions = 256
	// triangleCandidates is how many of the largest remaining triangles lend their normals to each round.
	triangleCandidates = 32
)

// Triangle is one triangle of a model in world space.
type Triangle struct {
	// Part and Index locate the triangle in its source: the part, and the triangle's position among the part's triangles.
	Part, Index int
	P           [3][3]float64
	// Normal is the unit geometric normal, from the triangle's winding.
	Normal [3]float64
	Area   float64
	// TwoSided triangles, of double-sided materials, are seen from both sides, so a plane facing either way can take them.
	TwoSided bool
}

// NewTriangle returns the triangle a, b, c with its normal and area.
func NewTriangle(part, index int, a, b, c [3]float64, twoSided bool) Triangle {
	t := Triangle{Part: part, Index: index, P: [3][3]float64{a, b, c}, TwoSided: twoSided}
	n := cross(sub(b, a), sub(c, a))
	l := length(n)
	t.Area = l / 2
	if l > 0 {
		t.Normal = scale(n, 1/l)
	}
	return t
}

// Options configures Fit; zero fields take the defaults.
type Options struct {
	// MaxPlanes is the most planes the cloud may have.
	MaxPlanes int
	// Error is the distance a triangle may lie from its plane, as a fraction of the bounding diagonal.
	Error float64
	// MaxAngle is how far, in degrees, a triangle's normal may turn from its plane's.
	MaxAngle float64
}

func (o Options) withDefaults() Options {
	if o.MaxPlanes == 0 {
		o.MaxPlanes = DefaultMaxPlanes
	}
	if o.Error == 0 {
		o.Error = DefaultError
	}
	if o.MaxAngle == 0 {
		o.MaxAngle = DefaultMaxAngle
	}
	return o
}

// Validate reports options Fit cannot use.
func (o Options) Validate() error {
	o = o.withDefaults()
	if o.MaxPlanes < 1 || o.MaxPlanes > MaxPlanesLimit {
		return fmt.Errorf("plane budget must be between 1 and %d, got %d", MaxPlanesLimit, o.MaxPlanes)
	}
	if math.IsNaN(o.Error) || o.Error <= 0 || o.Error > MaxError {
		return fmt.Errorf("error fraction must be above 0 and at most %g, got %v", MaxError, o.Error)
	}
	if math.IsNaN(o.MaxAngle) || o.MaxAngle <= 0 || o.MaxAngle >= 90 {
		return fmt.Errorf("angle limit must be above 0 and below 90 degrees, got %v", o.MaxAngle)
	}
	return nil
}

// Plane is one plane of a cloud with the triangles it stands for and the rectangle they cover on it.
type Plane struct {
	// Normal, U and V are a right-handed orthonormal frame (U x V = Normal); V points as far up the world's +Y as the rectangle's sides allow.
	Normal, U, V [3]float64
	// Offset places the plane at the points p with Normal·p = Offset.
	Offset float64
	// Center, HalfW and HalfH are the rectangle in (U, V) coordinates: the smallest-area rectangle holding the triangles' projections.
	Center       [2]float64
	HalfW, HalfH float64
	// Triangles are the indices of the plane's triangles in the slice Fit was given, ascending.
	Triangles []int
	Area      float64
	// MaxError is the largest distance of a vertex of Triangles from the plane.
	MaxError float64
}

// Point returns the world point at (x, y) of the plane's frame.
func (p *Plane) Point(x, y float64) [3]float64 {
	return add(scale(p.Normal, p.Offset), add(scale(p.U, x), scale(p.V, y)))
}

// Cloud is the result of Fit.
type Cloud struct {
	Planes []Plane
	// Uncovered are the triangles no plane took within the budget, ascending.
	Uncovered []int
	// Degenerate counts the triangles without area, which no plane needs.
	Degenerate int
	// Diagonal is the bounding diagonal and Epsilon the distance a triangle may lie from its plane.
	Diagonal, Epsilon float64
	TotalArea         float64
	Options           Options
}

// ErrNoGeometry is returned for a model without triangles of any area.
var ErrNoGeometry = errors.New("billboard cloud: no triangles with area")

// Fit chooses the planes of a billboard cloud for tris greedily: each round takes, among candidate normals (those of the largest remaining triangles, then directions spread over the sphere) and every offset along them, the plane whose slab of half-width epsilon holds the most projected area of remaining triangles facing it within the angle limit: projected area is what the plane's texture shows of them, so a plane lying along a surface beats one cutting across several at a slant, until the budget is spent or every triangle is taken; then each triangle settles on the plane that faces it most squarely among those holding it. Offsets are searched exactly, by sweeping the interval of offsets each triangle allows, and ties go to the earlier candidate, so the same input always gives the same cloud.
func Fit(tris []Triangle, opts Options) (*Cloud, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	opts = opts.withDefaults()
	c := &Cloud{Options: opts}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var remaining []int
	for i := range tris {
		t := &tris[i]
		if !(t.Area > 1e-12) || !finite3(t.P[0]) || !finite3(t.P[1]) || !finite3(t.P[2]) {
			c.Degenerate++
			continue
		}
		remaining = append(remaining, i)
		c.TotalArea += t.Area
		for _, p := range t.P {
			for k := range 3 {
				lo[k] = min(lo[k], p[k])
				hi[k] = max(hi[k], p[k])
			}
		}
	}
	if len(remaining) == 0 {
		return nil, ErrNoGeometry
	}
	c.Diagonal = length(sub(hi, lo))
	c.Epsilon = max(opts.Error*c.Diagonal, 1e-9)
	cosLimit := math.Cos(opts.MaxAngle * math.Pi / 180)
	dirs := sphereDirections(directions)

	f := fitter{tris: tris, eps: c.Epsilon, cosLimit: cosLimit}
	var (
		slabs []slab
		sets  [][]int
	)
	for len(slabs) < opts.MaxPlanes && len(remaining) > 0 {
		best, bestOffset, bestArea := [3]float64{}, 0.0, 0.0
		try := func(n [3]float64) {
			if d, a := f.bestOffset(remaining, n); a > bestArea {
				best, bestOffset, bestArea = n, d, a
			}
		}
		// Triangle normals come first, so a sampled direction only wins by covering more: flat surfaces keep their own planes.
		for _, ti := range largest(tris, remaining, triangleCandidates) {
			try(tris[ti].Normal)
		}
		for _, n := range dirs {
			try(n)
		}
		taken, rest := f.take(remaining, best, bestOffset)
		if len(taken) == 0 {
			// The sweep's best slab rounds to no triangle; the largest triangle's own plane always holds it.
			ti := largest(tris, remaining, 1)[0]
			best = tris[ti].Normal
			bestOffset = dot(best, tris[ti].P[0])
			taken, rest = f.take(remaining, best, bestOffset)
		}
		remaining = rest
		slabs = append(slabs, slab{best, bestOffset})
		sets = append(sets, taken)
	}
	c.Uncovered = remaining
	for i, set := range f.settle(slabs, sets) {
		if len(set) > 0 {
			c.Planes = append(c.Planes, newPlane(tris, set, slabs[i].n, c.Epsilon))
		}
	}
	return c, nil
}

type slab struct {
	n [3]float64
	d float64
}

// settle moves each covered triangle to the slab, among those holding it within epsilon and the angle limit, that faces it most squarely, the earlier of equal ones first. The greedy order lets an early plane take triangles a later plane lies along, such as leaves at a slant through a trunk's plane; settling hands them to the later plane, whose texture shows them less foreshortened. Every slab keeps its own triangles' validity, so none grows past epsilon.
func (f *fitter) settle(slabs []slab, sets [][]int) [][]int {
	out := make([][]int, len(sets))
	limit := f.eps * (1 + 1e-9)
	var covered []int
	for _, set := range sets {
		covered = append(covered, set...)
	}
	slices.Sort(covered)
	for _, ti := range covered {
		t := &f.tris[ti]
		best, bestCos := -1, math.Inf(-1)
		for si, s := range slabs {
			if !f.faces(t, s.n) {
				continue
			}
			ok := true
			for k := 0; ok && k < 3; k++ {
				ok = math.Abs(dot(s.n, t.P[k])-s.d) <= limit
			}
			if cos := math.Abs(dot(t.Normal, s.n)); ok && cos > bestCos+1e-12 {
				best, bestCos = si, cos
			}
		}
		out[best] = append(out[best], ti)
	}
	return out
}

type fitter struct {
	tris     []Triangle
	eps      float64
	cosLimit float64
	events   []event
}

type event struct {
	at    float64
	delta float64
	tri   int
}

// faces reports whether t may lie on a plane of normal n.
func (f *fitter) faces(t *Triangle, n [3]float64) bool {
	c := dot(t.Normal, n)
	return c >= f.cosLimit || t.TwoSided && -c >= f.cosLimit
}

// bestOffset returns the offset along n whose slab holds the most projected area of the remaining triangles facing n, and that area. Each such triangle lies within epsilon of the offsets [max - eps, min + eps] of its vertices' projections; sweeping those intervals in order finds the most covered point, and the middle of the stretch it covers is returned.
func (f *fitter) bestOffset(remaining []int, n [3]float64) (float64, float64) {
	f.events = f.events[:0]
	for _, ti := range remaining {
		t := &f.tris[ti]
		cos := dot(t.Normal, n)
		if !f.faces(t, n) {
			continue
		}
		a, b, c := dot(n, t.P[0]), dot(n, t.P[1]), dot(n, t.P[2])
		from, to := max(a, b, c)-f.eps, min(a, b, c)+f.eps
		if from > to {
			continue
		}
		w := t.Area * math.Abs(cos)
		f.events = append(f.events, event{from, w, ti}, event{to, -w, ti})
	}
	// Openings sort before closings at one offset, so intervals meeting at a point overlap there.
	slices.SortFunc(f.events, func(x, y event) int {
		if r := cmp.Compare(x.at, y.at); r != 0 {
			return r
		}
		if (x.delta > 0) != (y.delta > 0) {
			if x.delta > 0 {
				return -1
			}
			return 1
		}
		return cmp.Compare(x.tri, y.tri)
	})
	var cur, best, offset float64
	for i, e := range f.events {
		cur += e.delta
		if e.delta > 0 && cur > best {
			best = cur
			offset = (e.at + f.events[i+1].at) / 2
		}
	}
	return offset, best
}

// take splits remaining into the triangles within epsilon of the plane (n, d) that face it and the rest.
func (f *fitter) take(remaining []int, n [3]float64, d float64) (taken, rest []int) {
	limit := f.eps * (1 + 1e-9)
	for _, ti := range remaining {
		t := &f.tris[ti]
		ok := f.faces(t, n)
		for k := 0; ok && k < 3; k++ {
			ok = math.Abs(dot(n, t.P[k])-d) <= limit
		}
		if ok {
			taken = append(taken, ti)
		} else {
			rest = append(rest, ti)
		}
	}
	return taken, rest
}

// newPlane builds the plane of normal n for the taken triangles, with their rectangle. The plane passes through their area-weighted mean along n, moved as little as keeps every vertex within eps: the surface that dominates the card, such as a trunk beside a few stray leaves, stays where it is instead of being pulled toward the middle of the slab.
func newPlane(tris []Triangle, taken []int, n [3]float64, eps float64) Plane {
	lo, hi := math.Inf(1), math.Inf(-1)
	var mean float64
	p := Plane{Normal: n, Triangles: taken}
	for _, ti := range taken {
		t := &tris[ti]
		p.Area += t.Area
		for _, v := range t.P {
			d := dot(n, v)
			lo, hi = min(lo, d), max(hi, d)
			mean += t.Area * d / 3
		}
	}
	p.Offset = min(max(mean/p.Area, hi-eps), lo+eps)
	p.MaxError = max(hi-p.Offset, p.Offset-lo)
	u, v := planeBasis(n)
	pts := make([][2]float64, 0, 3*len(taken))
	for _, ti := range taken {
		for _, q := range tris[ti].P {
			pts = append(pts, [2]float64{dot(u, q), dot(v, q)})
		}
	}
	r := minAreaRect(pts)
	// Turn the rectangle's frame a quarter at a time so V rises as far up the world as it can.
	ax, ay := r.axis, [2]float64{-r.axis[1], r.axis[0]}
	hw, hh := r.halfW, r.halfH
	bx, by, bw, bh := ax, ay, hw, hh
	for range 3 {
		ax, ay, hw, hh = [2]float64{-ay[0], -ay[1]}, ax, hh, hw
		if ay[1] > by[1]+1e-12 {
			bx, by, bw, bh = ax, ay, hw, hh
		}
	}
	ax, ay, hw, hh = bx, by, bw, bh
	p.U = add(scale(u, ax[0]), scale(v, ax[1]))
	p.V = add(scale(u, ay[0]), scale(v, ay[1]))
	p.Center = [2]float64{r.center[0]*ax[0] + r.center[1]*ax[1], r.center[0]*ay[0] + r.center[1]*ay[1]}
	p.HalfW, p.HalfH = hw, hh
	return p
}

// planeBasis returns unit U and V with U x V = n, V the world's +Y projected on the plane, or -Z for a plane facing up or down.
func planeBasis(n [3]float64) (u, v [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.999 {
		up = [3]float64{0, 0, -1}
		if n[1] < 0 {
			up = [3]float64{0, 0, 1}
		}
	}
	v = sub(up, scale(n, dot(up, n)))
	v = scale(v, 1/length(v))
	u = cross(v, n)
	return u, v
}

// largest returns up to k of remaining, the triangles of most area first, the earlier of equal ones first.
func largest(tris []Triangle, remaining []int, k int) []int {
	s := slices.Clone(remaining)
	slices.SortFunc(s, func(a, b int) int {
		if r := cmp.Compare(tris[b].Area, tris[a].Area); r != 0 {
			return r
		}
		return cmp.Compare(a, b)
	})
	return s[:min(k, len(s))]
}

// sphereDirections returns n unit vectors spread evenly over the sphere on a Fibonacci spiral.
func sphereDirections(n int) [][3]float64 {
	out := make([][3]float64, n)
	golden := math.Pi * (3 - math.Sqrt(5))
	for i := range n {
		y := 1 - 2*(float64(i)+0.5)/float64(n)
		r := math.Sqrt(1 - y*y)
		phi := golden * float64(i)
		out[i] = [3]float64{r * math.Cos(phi), y, r * math.Sin(phi)}
	}
	return out
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }
func finite3(a [3]float64) bool {
	for _, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
