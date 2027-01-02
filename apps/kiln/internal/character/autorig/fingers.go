package autorig

import (
	"fmt"
	"math"
	"slices"
)

const (
	// handResolution is how many voxels the hand is long in fitFingers' own grid, about 1 mm each on a person, which tells fingers apart down to where they join the palm.
	handResolution = 192
	// fingerLeast is the least length of a finger past the web, as a share of the hand's.
	fingerLeast = 0.12
	// thumbLeast is the least length of a thumb past where it leaves the palm, as a share of the hand's: a short one shows only its end.
	thumbLeast = 0.025
	// mittenKnuckle is where the knuckles of a hand without separate fingers go, as a share of its length.
	mittenKnuckle = 0.45
)

var fingerNames = [4]string{"Index", "Middle", "Ring", "Little"}

// finger is a finger of a fitted hand: its three joints and its tip, and the half width it has where it leaves the palm.
type finger struct {
	name   string
	joints [3][3]float64
	tip    [3]float64
	web    [3]float64
	radius float64
	bone   int
}

// fingerTrack is a run of cross-sections of the hand, from a tip down to where it joins another.
type fingerTrack struct {
	top, root int
	comps     map[int][]int
	cur       []int
}

// fitFingers gives each hand of a humanoid finger bones, three a finger, named for NSGo Game's hand roles so kiln grip closes them, and shares the weight each hand vertex has on the hand bone among them. Cross-sections of the hand, followed from the finger tips down to the palm, tell the fingers apart; a hand modelled as one piece, a mitten or a paw, gets four fingers side by side whose weights blend across it, so it closes as a whole, and one that shows no thumb gets a thumb in the palm. It returns a warning for each hand without a shape to fit fingers to.
func fitFingers(m Mesh, bones []Bone, pinned []int, infl []Influence, cuff func(v, hand int) bool) ([]Bone, []Warning) {
	var warnings []Warning
	for s, side := range []string{"Left", "Right"} {
		hand := slices.IndexFunc(bones, func(b Bone) bool { return b.Name == side+"Hand" })
		if hand < 0 {
			continue
		}
		h := newHand(m, bones[hand], uint16(hand), pinned, infl, cuff)
		if h == nil || !h.find() {
			warnings = append(warnings, Warning{Kind: Estimated, Message: fmt.Sprintf("the %s hand is too coarse to fit fingers to, so it got none; place its handTip landmark, or model the fingers", [2]string{"left", "right"}[s])})
			continue
		}
		for i := range h.fingers {
			f := &h.fingers[i]
			f.bone = len(bones)
			parts := [3]string{"Proximal", "Intermediate", "Distal"}
			if f.name == "Thumb" {
				parts = [3]string{"Metacarpal", "Proximal", "Distal"}
			}
			for q := range 3 {
				b := Bone{Name: side + f.name + parts[q], Parent: hand, Head: h.out(f.joints[q]), Tail: h.out(f.tip)}
				if q > 0 {
					b.Parent = len(bones) - 1
				}
				if q < 2 {
					b.Tail = h.out(f.joints[q+1])
				}
				bones = append(bones, b)
			}
		}
		h.share(infl)
		h.ease(m, infl)
	}
	return bones, warnings
}

// hand is a hand in its own frame: y from the wrist to the finger tips, x across the palm toward the thumb and z through it.
type hand struct {
	bone    uint16
	wrist   [3]float64
	axes    [3][3]float64
	verts   []int
	local   [][3]float64
	f       *fitter
	length  float64
	fingers []finger
	// owner is the finger that has each component of the cross-sections to itself, -1 for the palm and a mitten.
	owner []int
}

func newHand(m Mesh, b Bone, bone uint16, pinned []int, infl []Influence, cuff func(v, hand int) bool) *hand {
	along := sub(b.Tail, b.Head)
	l := length(along)
	if l <= 0 {
		return nil
	}
	h := &hand{bone: bone, wrist: b.Head}
	h.axes[1] = scale(along, 1/l)
	index := map[int32]int32{}
	for v, in := range infl {
		if pinned != nil && pinned[v] >= 0 || cuff != nil && cuff(v, int(bone)) {
			continue
		}
		for k := range 4 {
			if in.Joints[k] == bone && in.Weights[k] >= 0.4 {
				index[int32(v)] = int32(len(h.verts))
				h.verts = append(h.verts, v)
			}
		}
	}
	if len(h.verts) < 24 {
		return nil
	}
	// Across the palm: the way its outer half is widest, turned toward +Z, where the thumb of a hand hanging at the side or held out palm down points.
	u := cross(h.axes[1], [3]float64{0, 0, 1})
	if length(u) < 0.2 {
		u = cross(h.axes[1], [3]float64{1, 0, 0})
	}
	u = scale(u, 1/length(u))
	w := cross(u, h.axes[1])
	var mu, mw, n float64
	outer := func(v int) ([2]float64, bool) {
		d := sub(m.Positions[v], h.wrist)
		t := dot(d, h.axes[1])
		return [2]float64{dot(d, u), dot(d, w)}, t > 0.45*l && t < 0.95*l
	}
	for _, v := range h.verts {
		if q, ok := outer(v); ok {
			mu, mw, n = mu+q[0], mw+q[1], n+1
		}
	}
	if n < 8 {
		return nil
	}
	mu, mw = mu/n, mw/n
	var uu, uw, ww float64
	for _, v := range h.verts {
		if q, ok := outer(v); ok {
			a, b := q[0]-mu, q[1]-mw
			uu, uw, ww = uu+float64(a*a), uw+float64(a*b), ww+float64(b*b)
		}
	}
	sin, cos := math.Sincos(0.5 * math.Atan2(2*uw, uu-ww))
	x := add(scale(u, cos), scale(w, sin))
	if x[2] < 0 {
		x = scale(x, -1)
	}
	h.axes[0], h.axes[2] = x, cross(x, h.axes[1])
	var piece Mesh
	for _, v := range h.verts {
		d := sub(m.Positions[v], h.wrist)
		p := [3]float64{dot(d, h.axes[0]), dot(d, h.axes[1]), dot(d, h.axes[2])}
		h.length = math.Max(h.length, p[1])
		piece.Positions = append(piece.Positions, p)
	}
	h.local = piece.Positions
	for _, t := range m.Triangles {
		a, ok1 := index[t[0]]
		b, ok2 := index[t[1]]
		c, ok3 := index[t[2]]
		if ok1 && ok2 && ok3 {
			piece.Triangles = append(piece.Triangles, [3]int32{a, b, c})
		}
	}
	if len(piece.Triangles) == 0 {
		return nil
	}
	g, _ := newGrid(piece, handResolution)
	h.f = &fitter{g: g, body: g.solid, j1: g.ny - 1}
	h.f.layers()
	return h
}

// out turns a point of the hand's frame back into the mesh's.
func (h *hand) out(p [3]float64) [3]float64 {
	q := h.wrist
	for a := range 3 {
		q = add(q, scale(h.axes[a], p[a]))
	}
	return q
}

// centre is the middle of a track's cross-section in layer j, and half its width across the palm.
func (h *hand) centre(comps []int, j int) ([3]float64, float64) {
	f := h.f
	var si, sk, n int
	minI, maxI := f.g.nx, 0
	for _, c := range comps {
		cp := f.comps[c]
		si, sk, n = si+cp.sumI, sk+cp.sumK, n+cp.area
		minI, maxI = min(minI, cp.minI), max(maxI, cp.maxI)
	}
	return [3]float64{f.x(float64(si) / float64(n)), f.y(float64(j)), f.z(float64(sk) / float64(n))}, float64(maxI-minI+1) / 2 * f.g.h
}

// find follows the hand's cross-sections from the tips down and places the fingers.
func (h *hand) find() bool {
	f := h.f
	g := f.g
	low := f.layerOf(0.12 * h.length)
	least := max(2, int(fingerLeast*h.length/g.h))
	var live, done, short []*fingerTrack
	var palm []int
	for j := g.ny - 1; j >= low; j-- {
		if j+1 < g.ny {
			palm = f.overlapping(j, j+1, palm)
		}
		claims := map[int][]*fingerTrack{}
		for _, t := range live {
			t.cur = f.overlapping(j, j+1, t.cur)
			for _, c := range t.cur {
				claims[c] = append(claims[c], t)
			}
		}
		ended := map[*fingerTrack]bool{}
		for _, c := range f.layerComps[j] {
			ts := claims[c]
			inPalm := slices.Contains(palm, c)
			if len(ts) == 0 {
				if !inPalm && f.comps[c].area >= 3 {
					t := &fingerTrack{top: j, comps: map[int][]int{}, cur: []int{c}}
					live = append(live, t)
				}
				continue
			}
			if len(ts) == 1 && !inPalm {
				continue
			}
			// Two fingers meet here, unless all but one are no more than nails or knobs on it.
			slices.SortStableFunc(ts, func(a, b *fingerTrack) int { return b.top - a.top })
			long := 0
			for _, t := range ts {
				if t.top-j >= least {
					long++
				}
			}
			keep := 0
			if !inPalm && long < 2 {
				keep = 1
			} else {
				palm = append(palm, c)
			}
			for _, t := range ts[keep:] {
				ended[t] = true
				if t.top-j >= least {
					done = append(done, t)
				} else if float64(t.top-j) >= thumbLeast*h.length/g.h {
					short = append(short, t)
				}
			}
		}
		live = slices.DeleteFunc(live, func(t *fingerTrack) bool { return ended[t] || len(t.cur) == 0 })
		for _, t := range live {
			t.comps[j], t.root = t.cur, j
		}
	}
	slices.SortStableFunc(done, func(a, b *fingerTrack) int { return b.top - a.top })
	done = slices.Compact(done)
	if len(done) == 0 {
		slices.SortStableFunc(live, func(a, b *fingerTrack) int { return b.top - a.top })
		if len(live) == 0 || live[0].top-low < 3*least {
			return false
		}
		done = live[:1]
		done[0].root = f.layerOf(mittenKnuckle * h.length)
	}
	if len(done) > 5 {
		done = done[:5]
	}
	// The thumb leaves the palm at one side of it, lower than the rest.
	slices.SortStableFunc(done, func(a, b *fingerTrack) int { return cmpFloat(h.mid(b)[0], h.mid(a)[0]) })
	var thumb *fingerTrack
	// toward is the side of the palm the index finger is on.
	toward := 1.0
	if n := len(done); n > 1 {
		end := func(t, next *fingerTrack) bool {
			return t.top < next.top && (float64(next.top-t.top) > 0.15*h.length/g.h || float64(next.root-t.root) > 0.08*h.length/g.h)
		}
		first, last := end(done[0], done[1]), end(done[n-1], done[n-2])
		if first && last {
			first = done[0].top <= done[n-1].top
			last = !first
		}
		switch {
		case first:
			thumb, done = done[0], done[1:]
		case last:
			thumb, done = done[n-1], done[:n-1]
			slices.Reverse(done)
			toward = -1
		}
	}
	if thumb == nil {
		// A stub beside or before the palm, its end well below the finger tips, is a short thumb.
		for _, t := range short {
			if t.top < g.ny-int(0.25*h.length/g.h) && (thumb == nil || t.top-t.root > thumb.top-thumb.root) {
				thumb = t
			}
		}
	}
	h.owner = make([]int, len(f.comps))
	for c := range h.owner {
		h.owner[c] = -1
	}
	own := func(t *fingerTrack, i int) {
		for j, cs := range t.comps {
			if j >= t.root {
				for _, c := range cs {
					h.owner[c] = i
				}
			}
		}
	}
	if thumb != nil {
		tip, _ := h.centre(thumb.comps[thumb.top], thumb.top)
		web, r := h.centre(thumb.comps[thumb.root], thumb.root)
		mid := thumb.root + (thumb.top-thumb.root)/3
		bend, _ := h.centre(thumb.comps[mid], mid)
		own(thumb, len(h.fingers))
		root := h.inward(scale(web, 0.35), web)
		knuckle := web
		if free := length(sub(tip, web)); free < 0.3*length(web) {
			// Most of a short thumb lies in the palm.
			knuckle, bend = lerp(root, tip, 0.4), lerp(root, tip, 0.7)
			web = knuckle
		} else {
			// Its knuckle lies in the ball, a third of the free thumb's length behind the web, as a finger's does.
			knuckle = lerp(web, root, math.Min(0.6, 0.33*free/math.Max(length(sub(web, root)), 1e-9)))
		}
		h.fingers = append(h.fingers, finger{name: "Thumb", joints: [3][3]float64{root, knuckle, bend}, tip: tip, web: web, radius: r})
	} else {
		h.fingers = append(h.fingers, h.innerThumb())
	}
	if len(done) == 1 && len(done[0].comps) > 0 {
		t := done[0]
		root := max(t.root, f.layerOf(mittenKnuckle*h.length))
		_, wide := h.centre(t.comps[root], root)
		for i, name := range fingerNames {
			lane := toward * (1.5 - float64(i)) / 2 * wide
			at := func(share float64) [3]float64 {
				j := root + int(math.Round(share*float64(t.top-root)))
				p, _ := h.centre(t.comps[j], j)
				p[0] += lane * math.Min(1, 1.5*(1-share)+0.4)
				return p
			}
			knuckle := at(0)
			h.fingers = append(h.fingers, finger{name: name, joints: [3][3]float64{knuckle, at(0.45), at(0.73)}, tip: at(1), web: at(0.25), radius: wide / 4})
		}
		return true
	}
	for i, t := range done {
		if i == len(fingerNames) {
			break
		}
		tip, _ := h.centre(t.comps[t.top], t.top)
		web, r := h.centre(t.comps[t.root], t.root)
		// The knuckle lies inside the palm, a third of the free finger's length behind the web.
		knuckle := add(web, scale(sub(web, tip), 0.33))
		if least := 0.3 * h.length; knuckle[1] < least {
			knuckle = lerp(web, knuckle, math.Max(0, math.Min(1, (web[1]-least)/math.Max(web[1]-knuckle[1], 1e-9))))
		}
		at := func(share float64) [3]float64 {
			y := knuckle[1] + share*(tip[1]-knuckle[1])
			if y <= web[1] {
				return lerp(knuckle, web, (y-knuckle[1])/math.Max(web[1]-knuckle[1], 1e-9))
			}
			j := min(max(f.layerOf(y), t.root), t.top)
			p, _ := h.centre(t.comps[j], j)
			return p
		}
		own(t, len(h.fingers))
		h.fingers = append(h.fingers, finger{name: fingerNames[i], joints: [3][3]float64{knuckle, at(0.45), at(0.73)}, tip: tip, web: web, radius: r})
	}
	return true
}

// inward is p, or where the way from it to q, which is in the hand, gets into the hand: the wrist of a glove lies in the hollow its sleeve goes into.
func (h *hand) inward(p, q [3]float64) [3]float64 {
	g := h.f.g
	const steps = 12
	for k := range steps {
		if at := lerp(p, q, float64(k)/steps); h.f.body[g.idx(g.cell(at))] {
			return at
		}
	}
	return p
}

// innerThumb is a thumb for a hand that shows none, such as a mitten or a fist, along the palm's edge beside the index finger and a little to the side the palm faces, by which kiln grip tells the palm: toward the body and down, as the hands of a figure standing with its arms out or hanging face.
func (h *hand) innerThumb() finger {
	f := h.f
	j := f.layerOf(mittenKnuckle * h.length)
	mid, wide := [3]float64{0, f.y(float64(j)), 0}, 0.2*h.length
	if cs := f.layerComps[j]; len(cs) > 0 {
		mid, wide = h.centre(cs, j)
	}
	in := [3]float64{-h.wrist[0], -math.Abs(h.wrist[0]), 0}
	side := 0.3 * wide
	if dot(in, h.axes[2]) < 0 {
		side = -side
	}
	at := func(y float64) [3]float64 {
		// The root of a thumb that stands out from a narrow palm is beside it.
		return h.inward([3]float64{mid[0] + 0.8*wide, y * h.length, mid[2] + side}, [3]float64{mid[0], y * h.length, mid[2]})
	}
	return finger{name: "Thumb", joints: [3][3]float64{at(0.2), at(0.32), at(0.42)}, tip: at(0.52), web: at(0.32), radius: 0.3 * wide}
}

// mid is the middle of the track's cross-section halfway along it.
func (h *hand) mid(t *fingerTrack) [3]float64 {
	j := (t.top + t.root) / 2
	for t.comps[j] == nil && j < t.top {
		j++
	}
	p, _ := h.centre(t.comps[j], j)
	return p
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// share moves the weight each vertex of the hand has on the hand's bone onto the fingers': past its web a finger's own skin follows that finger, and in the palm the skin between the knuckles and the webs is shared by the fingers beside it and the hand, as is the ball of the thumb.
func (h *hand) share(infl []Influence) {
	for i, v := range h.verts {
		p := h.local[i]
		w := weights{}
		held := 0.0
		for k := range 4 {
			if x := float64(infl[v].Weights[k]); x > 0 {
				if infl[v].Joints[k] == h.bone {
					held += x
				} else {
					w[infl[v].Joints[k]] += x
				}
			}
		}
		owner := h.ownerAt(p)
		if owner >= 0 {
			h.along(w, &h.fingers[owner], p, held, true)
			infl[v] = w.influence()
			continue
		}
		rest := held
		fingers := h.fingers
		if t := &h.fingers[0]; t.name == "Thumb" {
			fingers = fingers[1:]
			if near := 1 - smoothstep(0.8*t.radius, 2.2*t.radius, segmentDist(p, t.joints[0], t.web)); near > 0 {
				h.along(w, t, p, near*held, false)
				rest -= near * held
			}
		}
		var total float64
		near := make([]float64, len(fingers))
		for i := range fingers {
			f := &fingers[i]
			d := math.Abs(p[0]-f.lane(p[1])) / f.radius
			r := 1 / (0.3 + d)
			near[i] = float64(r*r) * float64(r*r)
			total += near[i]
		}
		for i := range fingers {
			h.along(w, &fingers[i], p, rest*near[i]/total, false)
		}
		infl[v] = w.influence()
	}
}

// ease evens out the weights round the root of the thumb from one vertex to the next. Past its web the thumb's skin is all its own and the ball behind it shares the hand's, and the thumb swings so far to close that a step between the two would tear the ball into creases.
func (h *hand) ease(m Mesh, infl []Influence) {
	t := &h.fingers[0]
	if t.name != "Thumb" {
		return
	}
	weld, n := weldVertices(m, h.f.g.h*1e-3)
	pull := make([]float64, n)
	for i, v := range h.verts {
		pull[weld[v]] = .5 * (1 - smoothstep(1.2*t.radius, 2.8*t.radius, segmentDist(h.local[i], t.joints[1], t.web)))
	}
	beside := make([][]int32, n)
	at := make([]weights, n)
	for _, tri := range m.Triangles {
		for e := range 3 {
			a, b := weld[tri[e]], weld[tri[(e+1)%3]]
			if a == b || pull[a] == 0 && pull[b] == 0 {
				continue
			}
			for _, k := range [2][2]int32{{a, b}, {b, a}} {
				if pull[k[0]] > 0 && !slices.Contains(beside[k[0]], k[1]) {
					beside[k[0]] = append(beside[k[0]], k[1])
				}
			}
			for _, v := range [2]int32{tri[e], tri[(e+1)%3]} {
				if at[weld[v]] == nil {
					at[weld[v]] = weights{}
					at[weld[v]].addInfluence(infl[v], 1)
				}
			}
		}
	}
	for range 8 {
		next := slices.Clone(at)
		for v, to := range beside {
			if len(to) == 0 {
				continue
			}
			w, share := weights{}, pull[v]/float64(len(to))
			for j, x := range at[v] {
				w[j] += (1 - pull[v]) * x
			}
			for _, u := range to {
				for j, x := range at[u] {
					w[j] += share * x
				}
			}
			next[v] = w
		}
		at = next
	}
	for _, v := range h.verts {
		if len(beside[weld[v]]) > 0 {
			infl[v] = at[weld[v]].influence()
		}
	}
}

// ownerAt is the finger p belongs to past its web, or -1. The cell a point of the skin lies in may be outside by a hair, or in a speck at a fingertip too small to be followed down as a finger, and then the nearest cell of a finger or of the palm answers for it.
func (h *hand) ownerAt(p [3]float64) int {
	f := h.f
	g := f.g
	const speck = 30
	told := func(i, j, k int) (owner int, ok bool) {
		c := f.lab[g.idx(i, j, k)]
		if c < 0 {
			return -1, false
		}
		return h.owner[c], h.owner[c] >= 0 || f.comps[c].area >= speck
	}
	i, j, k := g.cell(p)
	if owner, ok := told(i, j, k); ok {
		return owner
	}
	owner, near := -1, math.Inf(1)
	for dj := -3; dj <= 3; dj++ {
		for dk := -3; dk <= 3; dk++ {
			for di := -3; di <= 3; di++ {
				if !g.holds(i, j, k, [3]int{di, dj, dk}) {
					continue
				}
				if o, ok := told(i+di, j+dj, k+dk); ok {
					if d := length(sub(p, g.center(g.idx(i+di, j+dj, k+dk)))); d < near {
						owner, near = o, d
					}
				}
			}
		}
	}
	return owner
}

// lane is how far across the palm the finger runs at height y.
func (f *finger) lane(y float64) float64 {
	pts := [4][3]float64{f.joints[0], f.joints[1], f.joints[2], f.tip}
	for i := 1; i < 4; i++ {
		if y <= pts[i][1] {
			a, b := pts[i-1], pts[i]
			t := (y - a[1]) / math.Max(b[1]-a[1], 1e-9)
			return a[0] + math.Max(t, 0)*(b[0]-a[0])
		}
	}
	return f.tip[0]
}

// along shares x of p's weight among the hand and the three bones of f by how far along f it lies, each joint blending over about the finger's thickness; own says p is past the finger's web, where the hand has none of it.
func (h *hand) along(w weights, f *finger, p [3]float64, x float64, own bool) {
	pts := [4][3]float64{f.joints[0], f.joints[1], f.joints[2], f.tip}
	past := func(q int) float64 {
		d := sub(pts[q+1], pts[q])
		l := length(d)
		if q > 0 {
			// Across the joint, halfway between the two bones it joins.
			e := sub(pts[q], pts[q-1])
			d = add(scale(d, 1/math.Max(l, 1e-9)), scale(e, 1/math.Max(length(e), 1e-9)))
		}
		band := math.Min(1.1*f.radius, 0.45*l)
		return smoothstep(-band, band, dot(sub(p, pts[q]), scale(d, 1/math.Max(length(d), 1e-9))))
	}
	first := past(0)
	if own {
		first = 1
	}
	b1 := first * past(1)
	b2 := b1 * past(2)
	w[h.bone] += x * (1 - first)
	w[uint16(f.bone)] += x * (first - b1)
	w[uint16(f.bone+1)] += x * (b1 - b2)
	w[uint16(f.bone+2)] += x * b2
}
