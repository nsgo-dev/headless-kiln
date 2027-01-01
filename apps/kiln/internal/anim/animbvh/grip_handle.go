package animbvh

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Slices along a prop's length its handle is looked for in, and what makes one a slice of a handle: at most handleRound times as wide as thick and handleWide of the prop's length wide.
const (
	handleSlices = 96
	handleRound  = 2.3
	handleWide   = 0.12
)

// propSlice is the extent of a prop across its length at one place along it.
type propSlice struct {
	lo, hi [2]float64
	any    bool
}

func (s propSlice) mid(k int) float64 { return (s.lo[k] + s.hi[k]) / 2 }

func (s propSlice) size() (wide, thin float64) {
	a, b := s.hi[0]-s.lo[0], s.hi[1]-s.lo[1]
	return max(a, b), min(a, b)
}

// handleFrame finds the handle of a sword, axe, hammer, pole or other long prop by its shape: the long, slim and roughly round stretch nearest one of its ends, with a blade, a head or more shaft beyond it. It returns the place a hand holds it, with +Y along the handle toward that far end, the identity where the prop's origin already lies in it with +Y that way, and ok false for a prop without a handle, such as a shield or a gun.
func handleFrame(tris [][3][3]float64) (math3d.Mat4, bool) {
	none := math3d.Mat4Identity()
	lo, hi := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, tri := range tris {
		for _, p := range tri {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	long := 1
	for _, k := range []int{0, 2} {
		if hi[k]-lo[k] > 1.05*(hi[long]-lo[long]) {
			long = k
		}
	}
	length := hi[long] - lo[long]
	u, v := (long+1)%3, (long+2)%3
	if !(length > 0) || length < 1.4*max(hi[u]-lo[u], hi[v]-lo[v]) {
		return none, false
	}
	step := length / handleSlices
	slices := make([]propSlice, handleSlices)
	for i := range slices {
		slices[i] = propSlice{lo: [2]float64{math.Inf(1), math.Inf(1)}, hi: [2]float64{math.Inf(-1), math.Inf(-1)}}
	}
	for _, tri := range tris {
		a, b := math.Inf(1), math.Inf(-1)
		for _, p := range tri {
			a, b = min(a, p[long]), max(b, p[long])
		}
		first, last := int((a-lo[long])/step), int((b-lo[long])/step)
		for i := max(0, first); i <= min(handleSlices-1, last); i++ {
			// The middle of the slice cuts the triangle in a segment; a triangle inside the slice counts as a whole.
			at := lo[long] + (float64(i)+0.5)*step
			s := &slices[i]
			add := func(x, y float64) {
				s.lo[0], s.hi[0], s.lo[1], s.hi[1] = min(s.lo[0], x), max(s.hi[0], x), min(s.lo[1], y), max(s.hi[1], y)
				s.any = true
			}
			if first == last {
				for _, p := range tri {
					add(p[u], p[v])
				}
				continue
			}
			for k := range 3 {
				p, q := tri[k], tri[(k+1)%3]
				if (p[long] < at) == (q[long] < at) {
					continue
				}
				w := (at - p[long]) / (q[long] - p[long])
				add(p[u]+w*(q[u]-p[u]), p[v]+w*(q[v]-p[v]))
			}
		}
	}
	slim := func(i int) bool {
		if !slices[i].any {
			return false
		}
		wide, thin := slices[i].size()
		return wide <= handleWide*length && wide <= handleRound*thin
	}
	// The stretches of like width that are slim, by the slices they run from and to.
	type stretch struct{ from, to int }
	var runs []stretch
	for i := 0; i < handleSlices; i++ {
		if !slim(i) {
			continue
		}
		small, _ := slices[i].size()
		big := small
		j := i
		for j+1 < handleSlices && slim(j+1) {
			w, _ := slices[j+1].size()
			if max(big, w) > 1.9*min(small, w) {
				break
			}
			small, big = min(small, w), max(big, w)
			j++
		}
		// A handle takes a hand: at least two and a half times its own width.
		if n := float64(j-i+1) * step; n >= 0.08*length && n >= 2.5*small {
			runs = append(runs, stretch{i, j})
		}
		i = j
	}
	best, bestScore := stretch{}, 0.0
	for _, r := range runs {
		// Nearer an end and longer is better, and a stretch as long as the prop is a pole.
		end := float64(min(r.from, handleSlices-1-r.to)) / handleSlices
		score := float64(r.to-r.from+1)/handleSlices + 0.6*(1-2*end)
		if end > 0.3 {
			continue
		}
		if score > bestScore {
			best, bestScore = r, score
		}
	}
	if bestScore == 0 {
		return none, false
	}
	n := float64(best.to-best.from+1) * step
	axis := [2]float64{}
	var width float64
	for i := best.from; i <= best.to; i++ {
		w, _ := slices[i].size()
		width += w / float64(best.to-best.from+1)
		axis[0] += slices[i].mid(0) / float64(best.to-best.from+1)
		axis[1] += slices[i].mid(1) / float64(best.to-best.from+1)
	}
	// What the hand swings lies at the far end; the shorter rest is the pommel or the butt.
	up := best.from <= handleSlices-1-best.to
	beyond, off, count := 0.0, 0.0, 0.0
	for i, s := range slices {
		if !s.any || up && i <= best.to || !up && i >= best.from {
			continue
		}
		beyond += step
		off += math.Hypot(s.mid(0)-axis[0], s.mid(1)-axis[1])
		count++
	}
	pole := beyond < 0.45*length && length > 1.35
	if count > 0 && beyond > 0.45*length && off/count > 1.3*width {
		// A long body off the line of its slim part is a gun on its barrel, not a blade on its handle.
		return none, false
	}
	// A pole is held a little below its middle, a shaft a hand's width above its end, a sword's grip under the guard.
	from := float64(best.from) * step
	at := from + n/2
	switch hand := 0.09; {
	case pole:
		at = from + 0.42*n
		if !up {
			at = from + 0.58*n
		}
	case beyond < 0.45*length:
		if up {
			at = from + min(n/2, max(0.2*n, hand))
		} else {
			at = from + n - min(n/2, max(0.2*n, hand))
		}
	case n > 2*hand:
		if up {
			at = from + n - 0.7*hand
		} else {
			at = from + 0.7*hand
		}
	}
	at += lo[long]
	if long == 1 && up {
		// A model that stands on its butt or pommel has its origin at the end of the handle, where no hand holds it.
		i, inside := int((0-lo[1])/step), min(0.045, 0.25*n)
		if -lo[1] >= float64(best.from)*step+inside && i <= best.to && math.Hypot(axis[0], axis[1]) < 0.6*width {
			return none, true
		}
	}
	var o, y Vec
	o[long], o[u], o[v] = at, axis[0], axis[1]
	y[long] = 1
	if !up {
		y[long] = -1
	}
	// The other axes turn as little as they can from the prop's own.
	turn := math3d.QuatIdentity()
	switch {
	case long == 1 && !up:
		turn = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi)
	case long == 0:
		turn = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(-y[0]*math.Pi/2))
	case long == 2:
		turn = math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(y[2]*math.Pi/2))
	}
	return math3d.TRS(math3d.Vec3{X: float32(o[0]), Y: float32(o[1]), Z: float32(o[2])}, turn, math3d.Vec3One()), true
}

// InHand reports whether tris, a prop in the model space of doc's rig at rest, reaches the palm of its hand side: within a finger's first segment of the knuckles' middle.
func InHand(doc *gltf.Document, side int, tris [][3][3]float64) bool {
	h, err := NewHandPose(doc)
	if err != nil {
		return false
	}
	var knuckles Vec
	var reach, count float64
	for _, fr := range h.Det.Hands[side].Fingers {
		if fr.Name == "Thumb" || len(fr.Joints) < 2 {
			continue
		}
		at := VecOf(h.Rp.RestG[fr.Joints[0]].Pos)
		knuckles = knuckles.Add(at)
		reach += VecOf(h.Rp.RestG[fr.Joints[1]].Pos).Sub(at).Len()
		count++
	}
	if count == 0 {
		return false
	}
	knuckles, reach = knuckles.Scale(1/count), 1.5*reach/count
	for _, t := range tris {
		if closestOnTriangle(knuckles, t[0], t[1], t[2]).Sub(knuckles).Len() < reach {
			return true
		}
	}
	return false
}

// LargestPiece returns the triangles of the longest group of parts of tris whose boxes touch: a sword without the scabbard beside it, a shotgun without its loose shells.
func LargestPiece(tris [][3][3]float64) [][3][3]float64 {
	parent := make([]int, len(tris))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	// Triangles that share a corner are one part.
	corners := map[[3]int64]int{}
	for i, tri := range tris {
		for _, p := range tri {
			key := [3]int64{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
			if j, ok := corners[key]; ok {
				parent[root(i)] = root(j)
			} else {
				corners[key] = i
			}
		}
	}
	type box struct{ lo, hi [3]float64 }
	boxes := map[int]*box{}
	var parts []int
	for i, tri := range tris {
		r := root(i)
		b := boxes[r]
		if b == nil {
			b = &box{lo: tri[0], hi: tri[0]}
			boxes[r] = b
			parts = append(parts, r)
		}
		for _, p := range tri {
			for k := range 3 {
				b.lo[k], b.hi[k] = min(b.lo[k], p[k]), max(b.hi[k], p[k])
			}
		}
	}
	const gap = 1e-3
	for i, p := range parts {
		for _, q := range parts[:i] {
			a, b := boxes[p], boxes[q]
			touch := true
			for k := range 3 {
				touch = touch && a.lo[k] <= b.hi[k]+gap && b.lo[k] <= a.hi[k]+gap
			}
			if touch {
				parent[root(p)] = root(q)
			}
		}
	}
	groups := map[int]*box{}
	best, longest := -1, 0.0
	for _, p := range parts {
		r, b := root(p), boxes[p]
		g := groups[r]
		if g == nil {
			g = &box{lo: b.lo, hi: b.hi}
			groups[r] = g
		}
		for k := range 3 {
			g.lo[k], g.hi[k] = min(g.lo[k], b.lo[k]), max(g.hi[k], b.hi[k])
		}
	}
	for _, p := range parts {
		r := root(p)
		g := groups[r]
		if d := math.Hypot(math.Hypot(g.hi[0]-g.lo[0], g.hi[1]-g.lo[1]), g.hi[2]-g.lo[2]); d > longest {
			best, longest = r, d
		}
	}
	var out [][3][3]float64
	for i, tri := range tris {
		if root(i) == best {
			out = append(out, tri)
		}
	}
	return out
}
