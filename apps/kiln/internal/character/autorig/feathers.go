package autorig

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

const (
	// fewestFlights is the fewest flight feathers that make a wing of feathers, and flightLeast the least one is long, as a share of the longest: the coverts are shorter. Up to covertMost of it, a covert is one of the small ones round the front of the wing. Those of the upper side are on wingPatches joints between them.
	fewestFlights = 6
	flightLeast   = .44
	covertMost    = .16
	wingPatches   = 12
	// primaryOut is the least share of its length a primary reaches out to the side.
	primaryOut = .47
	// wingShare is the least of a feather's weight on the bones of a wing that makes it one of the wing's.
	wingShare = .35
)

// vane is a feather of a wing: its piece, the end of it at the arm and the one away from it, how long it is and half how wide, and the bone of the arm it grows from and how far along the arm.
type vane struct {
	p          *Piece
	root, tip  [3]float64
	long, half float64
	along      float64
	arm        int
}

// vanes are the pieces of m thin enough to be feathers, nil where they are too few to make a plumage.
func (pm *pieceMesh) vanes(m Mesh) []*Piece {
	var out []*Piece
	for i := range pm.pieces {
		p := &pm.pieces[i]
		area, volume := 0.0, 0.0
		for _, t := range p.of {
			a, b, c := m.Positions[m.Triangles[t][0]], m.Positions[m.Triangles[t][1]], m.Positions[m.Triangles[t][2]]
			n := cross(sub(b, a), sub(c, a))
			area += length(n) / 2
			volume += dot(sub(a, p.Center), n) / 6
		}
		if area > 0 && 2*math.Abs(volume)/area < vaneThin*math.Sqrt(area/2) {
			out = append(out, p)
		}
	}
	if len(out) < vanesLeast {
		return nil
	}
	return out
}

// onWing finds the pieces the bones of the wing on side hold, and the small ones of other bones that lie round the largest of them, the flesh of the arm.
func (pm *pieceMesh) onWing(m Mesh, side string, bones []Bone, infl []Influence) []*Piece {
	var out []*Piece
	on := map[*Piece]bool{}
	var flesh *Piece
	for i := range pm.pieces {
		p := &pm.pieces[i]
		held := 0.0
		for _, v := range p.Vertices {
			for k, j := range infl[v].Joints {
				if strings.HasPrefix(bones[j].Name, side+"Wing") {
					held += float64(infl[v].Weights[k])
				}
			}
		}
		if held > wingShare*float64(len(p.Vertices)) {
			out, on[p] = append(out, p), true
			if flesh == nil || len(p.Vertices) > len(flesh.Vertices) {
				flesh = p
			}
		}
	}
	if flesh == nil {
		return nil
	}
	lo, hi := pieceBox(m, flesh)
	size := length(sub(hi, lo))
	for i := range pm.pieces {
		p := &pm.pieces[i]
		if on[p] {
			continue
		}
		a, b := pieceBox(m, p)
		mid, in := lerp(a, b, .5), length(sub(b, a)) < .15*size
		for k := range 3 {
			in = in && mid[k] > lo[k]-.01*size && mid[k] < hi[k]+.01*size
		}
		if in {
			out = append(out, p)
		}
	}
	return out
}

func pieceBox(m Mesh, p *Piece) (lo, hi [3]float64) {
	lo, hi = m.Positions[p.Vertices[0]], m.Positions[p.Vertices[0]]
	for _, v := range p.Vertices {
		for k, x := range m.Positions[v] {
			lo[k], hi[k] = min(lo[k], x), max(hi[k], x)
		}
	}
	return lo, hi
}

// quills gives each flight feather of a wing of feathers a bone of its own, from its root to its tip and a child of the arm bone it grows from, and the coverts over its root the same bone, so that a wing can fold as a bird's does: the arm folds, and each feather turns at its root. The small coverts along the front of the wing get a few bones between them, and those inside the last flight feather one. It returns bones with the new ones, Quill01 and Covert01 on from the tip of the wing inwards, and Tertials. A flight feather is a long one whose tip lies over no other. The pieces of each wing are those onWing found, and wings without feathers, or folded ones, stay as they are.
func quills(m Mesh, wings [2][]*Piece, bones []Bone, infl []Influence) []Bone {
	for s, side := range []string{"Left", "Right"} {
		var arm []int
		for _, name := range []string{"WingUpper", "WingLower", "WingHand"} {
			if b := slices.IndexFunc(bones, func(b Bone) bool { return b.Name == side+name }); b >= 0 {
				arm = append(arm, b)
			}
		}
		if len(arm) < 3 || len(wings[s]) < fewestFlights {
			continue
		}
		span := 0.0
		for _, b := range arm {
			span += length(sub(bones[b].Tail, bones[b].Head))
		}
		// The flesh is the piece as long as the arm, and the rest of them are feathers.
		var all, flights []*vane
		var flesh *Piece
		for _, p := range wings[s] {
			if flesh == nil || len(p.Vertices) > len(flesh.Vertices) {
				flesh = p
			}
		}
		longest := 0.0
		for _, p := range wings[s] {
			if p != flesh {
				f := newVane(m, p, bones, arm)
				all, longest = append(all, f), max(longest, f.long)
			}
		}
		reach := 0.0
		for _, f := range all {
			if f.long > flightLeast*longest && !slices.ContainsFunc(all, func(g *vane) bool { return g != f && g.under(f) }) {
				flights, reach = append(flights, f), max(reach, math.Abs(f.tip[0]-bones[arm[0]].Head[0]))
			}
		}
		if len(flights) < fewestFlights || reach < .8*span {
			continue
		}
		slices.SortStableFunc(flights, func(a, b *vane) int {
			switch {
			case a.along > b.along:
				return -1
			case a.along < b.along:
				return 1
			}
			return 0
		})
		first := len(bones)
		for k, f := range flights {
			bones = append(bones, Bone{Name: fmt.Sprintf("%sQuill%02d", side, k+1), Parent: arm[f.arm], Head: f.root, Tail: f.tip})
		}
		bind := func(p *Piece, b int) {
			for _, v := range p.Vertices {
				infl[v] = Influence{}
				infl[v].Joints[0], infl[v].Weights[0] = uint16(b), 1
			}
		}
		wrist := length(sub(bones[arm[0]].Tail, bones[arm[0]].Head)) + length(sub(bones[arm[1]].Tail, bones[arm[1]].Head))
		var patches [wingPatches][]*vane
		patch := func(f *vane) {
			k := min(int(max(1-f.along/(.93*wrist), 0)*wingPatches), wingPatches-1)
			patches[k] = append(patches[k], f)
		}
		shoulder := flights[len(flights)-1]
		var inner []*vane
		for _, f := range all {
			if f.long >= covertMost*longest && f != shoulder && f.along < shoulder.along-.02*span {
				inner = append(inner, f)
				continue
			}
			if f.long < covertMost*longest {
				// Where the wing grows out of the plumage of the body the coverts go in with the arm.
				if j := infl[f.p.Vertices[0]].Joints[0]; !strings.HasPrefix(bones[j].Name, side) {
					bind(f.p, arm[0])
					continue
				}
				// The smallest coverts of the hand fold away with it.
				if f.along >= .93*wrist {
					bind(f.p, arm[f.arm])
					continue
				}
				patch(f)
				continue
			}
			best, near := 0, math.Inf(1)
			for k, g := range flights {
				if g == f {
					best = k
					break
				}
				if d := math.Abs(f.along - g.along); d < near {
					best, near = k, d
				}
			}
			if g := flights[best]; g != f {
				if g.ofHand(side) {
					// The coverts of the primaries lie under the secondaries when the wing is closed: they go in with the hand.
					bind(f.p, arm[2])
					continue
				}
				if f.above(m, g) {
					patch(f)
					continue
				}
			}
			bind(f.p, first+best)
		}
		// gather gives the feathers a joint between them.
		gather := func(name string, of []*vane) {
			var root, tip [3]float64
			var held [3]int
			for _, f := range of {
				root, tip = add(root, scale(f.root, 1/float64(len(of)))), add(tip, scale(f.tip, 1/float64(len(of))))
				held[f.arm]++
				bind(f.p, len(bones))
			}
			b := 0
			for k := range held {
				if held[k] > held[b] {
					b = k
				}
			}
			bones = append(bones, Bone{Name: side + name, Parent: arm[b], Head: root, Tail: tip})
		}
		if len(inner) > 0 {
			gather("Tertials", inner)
		}
		n := 0
		for _, patch := range patches {
			// Those on the lower side fold away with the arm.
			low, high := math.Inf(1), math.Inf(-1)
			small := func(f *vane) bool { return f.long < covertMost*longest }
			for _, f := range patch {
				if small(f) {
					low, high = min(low, f.p.Center[1]), max(high, f.p.Center[1])
				}
			}
			patch = slices.DeleteFunc(patch, func(f *vane) bool {
				if !small(f) || f.p.Center[1] >= (low+high)/2 {
					return false
				}
				bind(f.p, arm[f.arm])
				return true
			})
			if len(patch) == 0 {
				continue
			}
			n++
			gather(fmt.Sprintf("Covert%02d", n), patch)
		}
		// The flesh of the arm lets go of the body, to fold away inside its plumage.
		for _, v := range flesh.Vertices {
			for k, j := range infl[v].Joints {
				if infl[v].Weights[k] > 0 && !strings.HasPrefix(bones[j].Name, side+"Wing") {
					infl[v].Joints[k] = uint16(arm[0])
				}
			}
			infl[v] = merged(infl[v])
		}
	}
	return bones
}

// merged joins the weights of a joint named twice.
func merged(in Influence) Influence {
	var out Influence
	n := 0
	for k, w := range in.Weights {
		if w <= 0 {
			continue
		}
		at := slices.Index(out.Joints[:n], in.Joints[k])
		if at < 0 {
			at, n = n, n+1
			out.Joints[at] = in.Joints[k]
		}
		out.Weights[at] += w
	}
	return out
}

// newVane measures the feather p on the arm, three bones from the shoulder out.
func newVane(m Mesh, p *Piece, bones []Bone, arm []int) *vane {
	farthest := func(from [3]float64) [3]float64 {
		best, far := from, -1.0
		for _, v := range p.Vertices {
			if d := length(sub(m.Positions[v], from)); d > far {
				best, far = m.Positions[v], d
			}
		}
		return best
	}
	f := &vane{p: p}
	f.tip = farthest(p.Center)
	f.root = farthest(f.tip)
	gap := func(q [3]float64) float64 {
		d := math.Inf(1)
		for _, b := range arm {
			d = min(d, segmentDist(q, bones[b].Head, bones[b].Tail))
		}
		return d
	}
	if gap(f.tip) < gap(f.root) {
		f.root, f.tip = f.tip, f.root
	}
	f.long = max(length(sub(f.tip, f.root)), 1e-9)
	d := scale(sub(f.tip, f.root), 1/f.long)
	for _, v := range p.Vertices {
		q := sub(m.Positions[v], f.root)
		f.half = max(f.half, length(sub(q, scale(d, dot(q, d)))))
	}
	best, run := math.Inf(1), 0.0
	for k, b := range arm {
		at := nearestOnSegment(f.root, bones[b].Head, bones[b].Tail)
		if gap := length(sub(f.root, at)); gap < best-1e-9 {
			best, f.arm, f.along = gap, k, run+length(sub(at, bones[b].Head))
		}
		run += length(sub(bones[b].Tail, bones[b].Head))
	}
	return f
}

// ofHand reports whether f is a primary of the wing on side, which points out more than back.
func (f *vane) ofHand(side string) bool {
	out := f.tip[0] - f.root[0]
	if side == "Right" {
		out = -out
	}
	return out > primaryOut*f.long
}

// above reports whether the covert f lies on the upper side of the flight feather g.
func (f *vane) above(m Mesh, g *vane) bool {
	d := scale(sub(g.tip, g.root), 1/g.long)
	at := dot(sub(f.p.Center, g.root), d)
	h, n := 0.0, 0.0
	for _, v := range g.p.Vertices {
		if math.Abs(dot(sub(m.Positions[v], g.root), d)-at) < .2*g.long {
			h, n = h+m.Positions[v][1], n+1
		}
	}
	return n == 0 || f.p.Center[1] > h/n
}

// under reports whether f ends over g, well before the end of it.
func (g *vane) under(f *vane) bool {
	d := scale(sub(g.tip, g.root), 1/g.long)
	q := sub(lerp(f.root, f.tip, .97), g.root)
	s := dot(q, d)
	return s > 0 && s < .88*g.long && length(sub(q, scale(d, s))) < .8*g.half
}
