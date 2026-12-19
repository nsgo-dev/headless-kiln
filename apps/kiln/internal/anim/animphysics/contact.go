package animphysics

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// Contact detection and support.
const (
	// soleBand is how far, in leg lengths, above a planted limb's lowest point its skin still bears on the ground and spans the support polygon.
	soleBand = 0.025
	// handReach is how far, in leg lengths, above the ground a hand's lowest point may be for it to count as planted.
	handReach = 0.06
	// minFlight is the fewest frames without contact a flight takes when no takeoff and land events mark it, so a foot's roll between steps is not taken for a jump.
	minFlight = 2
)

// contacts is which limbs bear weight at which frames, the ground velocity each one's planted stretches move with, and the frames' phases.
type contacts struct {
	on      [][]bool // on[limb][frame]
	ground  [][2]float64
	flight  []bool
	anchors []bool
	flights [][2]int // first and last frame of each flight, 0-based
}

// pivotTrack returns limb l's lowest point at each frame, with its horizontal motion taken from the point lowest at that frame, so a foot rolling from heel to toe moves as the point it rolls over does rather than jumping from one to the other.
func pivotTrack(pts [][]vec) [][3]float64 {
	out := make([][3]float64, len(pts))
	for k := range pts {
		lo := lowest(pts[k])
		if k == 0 {
			out[k] = pts[k][lo]
			continue
		}
		d := pts[k][lo].sub(pts[k-1][lo])
		out[k] = [3]float64{out[k-1][0] + d[0], pts[k][lo][1], out[k-1][2] + d[2]}
	}
	return out
}

// detectContacts finds the frames each limb bears weight with clip events' contact detection (kiln clip events -auto-footsteps): stretches where its lowest point is near its lowest and nearly still against the ground. A hand counts only near the ground. A clip's takeoff and land events, as kiln clip jump keys them, mark its flight outright; otherwise a stretch of minFlight frames or more with no limb down is a flight.
func (m *model) detectContacts(pts [][][]vec, times []float64, events []clipEvent, ground float64) contacts {
	n := len(times)
	c := contacts{on: make([][]bool, len(m.limbs)), ground: make([][2]float64, len(m.limbs)), flight: make([]bool, n), anchors: make([]bool, n)}
	for li, l := range m.limbs {
		track := pivotTrack(pts[li])
		spans, gv := animcore.CevxContactSpansGround(track, times, 0, 0)
		c.on[li], c.ground[li] = make([]bool, n), gv
		for _, sp := range spans {
			for k := sp[0]; k <= sp[1]; k++ {
				if !l.hand || track[k][1] <= ground+handReach*m.legLen {
					c.on[li][k] = true
				}
			}
		}
		// A limb that never lifts, as a foot standing through an idle, bears weight throughout.
		if len(spans) == 0 && !l.hand {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, p := range track {
				lo, hi = min(lo, p[1]), max(hi, p[1])
			}
			if hi-lo < 1e-3 {
				for k := range n {
					c.on[li][k] = true
				}
			}
		}
	}
	var marked [][2]int
	if take, land := eventTime(events, "takeoff"), eventTime(events, "land"); take >= 0 && land > take {
		s, e := frameAt(times, take), frameAt(times, land)
		if e-s >= 2 {
			marked = append(marked, [2]int{s, e})
			for k := s + 1; k < e; k++ {
				for li := range m.limbs {
					c.on[li][k] = false
				}
			}
			// Takeoff and landing bear weight on the feet whatever their height says.
			for li, l := range m.limbs {
				if !l.hand {
					c.on[li][s], c.on[li][e] = true, true
				}
			}
		}
	}
	down := func(k int) bool {
		for li := range m.limbs {
			if c.on[li][k] {
				return true
			}
		}
		return false
	}
	for k := 0; k < n; {
		if down(k) {
			k++
			continue
		}
		s := k
		for k < n && !down(k) {
			k++
		}
		// A flight is bounded by contact on both sides; one at the clip's start or end has no takeoff or landing to keep.
		isMarked := slices.ContainsFunc(marked, func(r [2]int) bool { return r[0] == s-1 && r[1] == k })
		if s == 0 || k == n || (k-s < minFlight && !isMarked) {
			continue
		}
		for f := s; f < k; f++ {
			c.flight[f] = true
		}
		c.flights = append(c.flights, [2]int{s, k - 1})
		c.anchors[s-1], c.anchors[k] = true, true
	}
	return c
}

// phases groups frames into stance and flight phases, naming the limbs that bear weight in each stance.
func (m *model) phases(c contacts, times []float64) []Phase {
	var out []Phase
	n := len(times)
	for k := 0; k < n; {
		s := k
		for k < n && c.flight[k] == c.flight[s] {
			k++
		}
		p := Phase{Kind: PhaseStance, Frames: [2]int{s + 1, k}, Start: r6(times[s]), End: r6(times[k-1])}
		if c.flight[s] {
			p.Kind = PhaseFlight
		} else {
			for li, l := range m.limbs {
				if slices.Contains(c.on[li][s:k], true) {
					p.Contacts = append(p.Contacts, l.name)
				}
			}
		}
		out = append(out, p)
	}
	return out
}

// support returns the ground-plane convex hull of the skin points pts[limb] of the limbs bearing weight at frame k: those within soleBand of each limb's lowest point.
func (m *model) support(c contacts, k int, pts [][]vec) [][2]float64 {
	var flat [][2]float64
	band := soleBand * m.legLen
	for li := range m.limbs {
		if !c.on[li][k] {
			continue
		}
		p := pts[li]
		lo := p[lowest(p)][1]
		for _, v := range p {
			if v[1] <= lo+band {
				flat = append(flat, [2]float64{v[0], v[2]})
			}
		}
	}
	return hull(flat)
}

// hull is the convex hull of pts, counterclockwise from the lowest x then z, by Andrew's monotone chain; fewer than three distinct points come back as they are.
func hull(pts [][2]float64) [][2]float64 {
	pts = slices.Clone(pts)
	slices.SortFunc(pts, func(a, b [2]float64) int {
		switch {
		case a[0] != b[0]:
			if a[0] < b[0] {
				return -1
			}
			return 1
		case a[1] < b[1]:
			return -1
		case a[1] > b[1]:
			return 1
		}
		return 0
	})
	pts = slices.Compact(pts)
	if len(pts) < 3 {
		return pts
	}
	cross := func(o, a, b [2]float64) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }
	var h [][2]float64
	for _, p := range pts {
		for len(h) >= 2 && cross(h[len(h)-2], h[len(h)-1], p) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, p)
	}
	lower := len(h) + 1
	for i := len(pts) - 2; i >= 0; i-- {
		p := pts[i]
		for len(h) >= lower && cross(h[len(h)-2], h[len(h)-1], p) <= 0 {
			h = h[:len(h)-1]
		}
		h = append(h, p)
	}
	return h[:len(h)-1]
}

// outside returns how far p lies outside the convex polygon poly, 0 inside, and the polygon's nearest point to it; an empty polygon gives -1.
func outside(poly [][2]float64, p [2]float64) (float64, [2]float64) {
	switch len(poly) {
	case 0:
		return -1, p
	case 1:
		return math.Hypot(p[0]-poly[0][0], p[1]-poly[0][1]), poly[0]
	}
	in := len(poly) >= 3
	best, near := math.Inf(1), p
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		ex, ez := b[0]-a[0], b[1]-a[1]
		if (ex*(p[1]-a[1]) - ez*(p[0]-a[0])) < 0 {
			in = false
		}
		u := 0.0
		if l := ex*ex + ez*ez; l > 0 {
			u = min(1, max(0, ((p[0]-a[0])*ex+(p[1]-a[1])*ez)/l))
		}
		q := [2]float64{a[0] + u*ex, a[1] + u*ez}
		if d := math.Hypot(p[0]-q[0], p[1]-q[1]); d < best {
			best, near = d, q
		}
	}
	if in {
		return 0, p
	}
	return best, near
}

// centroid is the mean of poly's corners.
func centroid(poly [][2]float64) [2]float64 {
	var c [2]float64
	for _, p := range poly {
		c[0] += p[0] / float64(len(poly))
		c[1] += p[1] / float64(len(poly))
	}
	return c
}

// zmp is the zero moment point at one frame: the point p on the ground where the ground pushes back on the centre of mass, treated as a point mass, and the factor c by which its horizontal acceleration moves p back, p = com - c * acc, so a body that does not accelerate has p below its centre of mass.
type zmp struct {
	p [2]float64
	c float64
}

// stanceRuns are the first and last frames of each stretch of frames on the ground, takeoffs and landings included.
func stanceRuns(flight []bool) [][2]int {
	var out [][2]int
	for k := 0; k < len(flight); {
		if flight[k] {
			k++
			continue
		}
		s := k
		for k < len(flight) && !flight[k] {
			k++
		}
		out = append(out, [2]int{s, k - 1})
	}
	return out
}

// runAccel returns the acceleration of x over the frames a to b of one stance, smoothed over a few frames as for motion capture so a single frame's jitter does not throw the zero moment point across the floor. The path is mirrored through the stance's ends, so its first and last frames, a takeoff's push or a landing's impact that the frame rate cannot resolve, measure none.
func runAccel(x []float64, times []float64, a, b int) []float64 {
	n := b - a + 1
	out := make([]float64, n)
	if n < 3 {
		return out
	}
	path := slices.Clone(x[a : b+1])
	at := func(p []float64, j int) float64 {
		switch {
		case j < 0:
			return 2*p[0] - p[min(n-1, -j)]
		case j >= n:
			return 2*p[n-1] - p[max(0, 2*(n-1)-j)]
		}
		return p[j]
	}
	for range 2 {
		next := make([]float64, n)
		for k := range n {
			for d, w := range []float64{1, 4, 6, 4, 1} {
				next[k] += at(path, k+d-2) * w / 16
			}
		}
		path = next
	}
	for k := 1; k < n-1; k++ {
		h1, h2 := times[a+k]-times[a+k-1], times[a+k+1]-times[a+k]
		out[k] = ((path[k+1]-path[k])/h2 - (path[k]-path[k-1])/h1) * 2 / (h1 + h2)
	}
	return out
}

// zmpPoints is the zero moment point at each frame on the ground; a frame in the air has its point below its centre of mass and c zero.
func zmpPoints(poses []pose, times []float64, flight []bool, gravity, ground float64) []zmp {
	n := len(poses)
	out := make([]zmp, n)
	for k := range n {
		out[k].p = [2]float64{poses[k].com[0], poses[k].com[2]}
	}
	for _, run := range stanceRuns(flight) {
		var acc [3][]float64
		for axis := range 3 {
			x := make([]float64, n)
			for k := run[0]; k <= run[1]; k++ {
				x[k] = poses[k].com[axis]
			}
			acc[axis] = runAccel(x, times, run[0], run[1])
		}
		for k := run[0]; k <= run[1]; k++ {
			i := k - run[0]
			// A body falling faster than a tenth of gravity barely presses on the ground, so its point is not measured.
			if gravity+acc[1][i] < 0.1*gravity {
				continue
			}
			c := poses[k].com
			out[k].c = (c[1] - ground) / (gravity + acc[1][i])
			out[k].p = [2]float64{c[0] - out[k].c*acc[0][i], c[2] - out[k].c*acc[2][i]}
		}
	}
	return out
}

// column is every limb's points at frame k.
func column(pts [][][]vec, k int) [][]vec {
	out := make([][]vec, len(pts))
	for li := range pts {
		out[li] = pts[li][k]
	}
	return out
}
