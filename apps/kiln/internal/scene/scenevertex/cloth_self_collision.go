package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Blender cloth Self Collisions defaults and limits.
const (
	DefaultClothSelfDistance = 0.015
	MinClothSelfDistance     = 0.001
	MaxClothSelfDistance     = 1.0
	DefaultClothSelfFriction = 5.0
	MaxClothSelfFriction     = 80.0
)

// clothSelfIterations is the number of contact projection passes per substep; the candidate pairs are picked once per substep.
const clothSelfIterations = 2

// ClothSelfCollision turns on Blender-style cloth self collisions: vertex-face and edge-edge contacts kept at least Distance apart.
type ClothSelfCollision struct {
	// Distance is Blender's Self Collision Distance in metres (0 is DefaultClothSelfDistance).
	Distance float64
	// Friction is Blender's Self Collision Friction in [0, 80]; nil is DefaultClothSelfFriction.
	Friction *float64
	// ImpulseClamp caps the separation speed one contact may add in m/s, as Blender's Impulse Clamping (0 is off).
	ImpulseClamp float64
	// VGroup leaves particles with a positive weight in this channel (joint:<name> or color:r|g|b|a) out of self collision, as Blender's Self Collision vertex group.
	VGroup string
}

// ClothSelfCollisionStats reports a self-collision run.
type ClothSelfCollisionStats struct {
	Distance     float64 `json:"distance"`
	Friction     float64 `json:"friction"`
	ImpulseClamp float64 `json:"impulseClamp,omitempty"`
	VGroup       string  `json:"vgroup,omitempty"`
	// MaskedParticles counts particles the vertex group leaves out.
	MaskedParticles int `json:"maskedParticles,omitempty"`
	// VertexFaceContacts and EdgeEdgeContacts count contact corrections over the whole run.
	VertexFaceContacts int `json:"vertexFaceContacts"`
	EdgeEdgeContacts   int `json:"edgeEdgeContacts"`
}

type ClothSelfNorm struct {
	distance, friction, clamp float64
	vgroup                    string
	Channel                   *VwChannel `json:"-" yaml:"-" xml:"-"`
}

// ValidateClothSelfVGroup checks a ClothSelfCollision.VGroup channel: joint:<name> or color:r|g|b|a.
func ValidateClothSelfVGroup(s string) error {
	_, err := parseClothSelfVGroup(s)
	return err
}

func parseClothSelfVGroup(s string) (VwChannel, error) {
	c, err := ParseVWeightChannel(s)
	if err != nil || c.Kind == VwGroup {
		return VwChannel{}, fmt.Errorf("clothsim: self-collision vgroup %q must be joint:<name> or color:r|g|b|a", s)
	}
	return c, nil
}

func NormalizeClothSelf(s *ClothSelfCollision, hasInput bool) (*ClothSelfNorm, error) {
	if s == nil {
		return nil, nil
	}
	n := &ClothSelfNorm{distance: s.Distance, friction: DefaultClothSelfFriction, clamp: s.ImpulseClamp, vgroup: strings.TrimSpace(s.VGroup)}
	if n.distance == 0 {
		n.distance = DefaultClothSelfDistance
	}
	if s.Friction != nil {
		n.friction = *s.Friction
	}
	if !(n.distance >= MinClothSelfDistance && n.distance <= MaxClothSelfDistance) {
		return nil, fmt.Errorf("clothsim: self-collision distance must be in [%g, %g] metres, got %v", MinClothSelfDistance, MaxClothSelfDistance, s.Distance)
	}
	if !(n.friction >= 0 && n.friction <= MaxClothSelfFriction) {
		return nil, fmt.Errorf("clothsim: self-collision friction must be in [0, %g], got %v", MaxClothSelfFriction, n.friction)
	}
	if !(n.clamp >= 0) || math.IsInf(n.clamp, 0) {
		return nil, fmt.Errorf("clothsim: self-collision impulse clamp must be >= 0 (0 is off), got %v", n.clamp)
	}
	if n.vgroup != "" {
		if !hasInput {
			return nil, errors.New("clothsim: a self-collision vertex group needs an input mesh")
		}
		c, err := parseClothSelfVGroup(n.vgroup)
		if err != nil {
			return nil, err
		}
		n.Channel = &c
	}
	return n, nil
}

// clothSelfEntry is one element in one cell of a spatial hash.
type clothSelfEntry struct {
	cell uint64
	id   int32
}

// clothSelfHash is a spatial hash filled in one go: bucket b holds entries[first[b]:first[b+1]].
type clothSelfHash struct {
	added, entries []clothSelfEntry
	first          []int32
	shift          int
}

func (h *clothSelfHash) bucket(cell uint64) int {
	return int(cell * 0x9e3779b97f4a7c15 >> h.shift)
}

// build puts the added entries into about as many buckets as there are entries.
func (h *clothSelfHash) build() {
	size := bits.Len(uint(len(h.added)))
	h.shift = 64 - size
	h.first = slices.Grow(h.first[:0], 1<<size+1)[:1<<size+1]
	clear(h.first)
	for _, e := range h.added {
		h.first[h.bucket(e.cell)]++
	}
	total := int32(0)
	for b, n := range h.first {
		total += n
		h.first[b] = total
	}
	h.entries = slices.Grow(h.entries[:0], len(h.added))[:len(h.added)]
	for _, e := range h.added {
		b := h.bucket(e.cell)
		h.first[b]--
		h.entries[h.first[b]] = e
	}
}

type ClothSelfCollider struct {
	Norm *ClothSelfNorm `json:"-" yaml:"-" xml:"-"`
	// masked marks particles the vertex group leaves out; nil without one.
	Masked []bool `json:"-" yaml:"-" xml:"-"`
	// floorMin is the lowest height the floor lets a particle rest at.
	HasFloor bool `json:"-" yaml:"-" xml:"-"`
	FloorMin float64

	// Topology, rebuilt whenever the triangles change (tearing rewrites them).
	tris     [][3]int
	edges    [][2]int
	cellSize float64

	// The last search: the substeps since it, how many it looked ahead, the path it took each particle on and the pairs that may touch on the way.
	step, horizon     int
	start, end        [][3]float64
	triPath, edgePath []clothPathBox
	hash              clothSelfHash
	stamp, near       []int32
	vfWide, eeWide    [][2]int32

	// Per-substep scratch.
	triBox, edgeBox  [][2][3]float64
	vfPairs, eePairs [][2]int32

	vfContacts, eeContacts int
}

func (sc *ClothSelfCollider) Stats() *ClothSelfCollisionStats {
	st := &ClothSelfCollisionStats{
		Distance:           sc.Norm.distance,
		Friction:           sc.Norm.friction,
		ImpulseClamp:       sc.Norm.clamp,
		VGroup:             sc.Norm.vgroup,
		VertexFaceContacts: sc.vfContacts,
		EdgeEdgeContacts:   sc.eeContacts,
	}
	for _, m := range sc.Masked {
		if m {
			st.MaskedParticles++
		}
	}
	return st
}

func (sc *ClothSelfCollider) isMasked(i int) bool {
	return i < len(sc.Masked) && sc.Masked[i]
}

// rebuildTopology derives the unique edges and the hash cell size from the mean edge length.
func (sc *ClothSelfCollider) rebuildTopology(tris [][3]int, pos [][3]float64) {
	sc.tris = slices.Clone(tris)
	sc.edges = sc.edges[:0]
	for _, t := range tris {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			sc.edges = append(sc.edges, [2]int{a, b})
		}
	}
	slices.SortFunc(sc.edges, func(x, y [2]int) int {
		if x[0] != y[0] {
			return x[0] - y[0]
		}
		return x[1] - y[1]
	})
	sc.edges = slices.Compact(sc.edges)

	total := 0.0
	for _, e := range sc.edges {
		d := scenecore3.Sub3(pos[e[1]], pos[e[0]])
		total += math.Sqrt(scenecore3.Dot3(d, d))
	}
	mean := 0.0
	if len(sc.edges) > 0 {
		mean = total / float64(len(sc.edges))
	}
	// About the size of an element's padded box, so that few reach over more than two cells along an axis.
	sc.cellSize = mean + 4*sc.Norm.distance
}

func clothSelfCell(x, y, z int64) uint64 {
	const m = 1<<21 - 1
	return uint64(x&m)<<42 | uint64(y&m)<<21 | uint64(z&m)
}

func (sc *ClothSelfCollider) cellRange(box [2][3]float64) (lo, hi [3]int64) {
	inv := 1 / sc.cellSize
	for a := range 3 {
		lo[a] = int64(math.Floor(box[0][a] * inv))
		hi[a] = int64(math.Floor(box[1][a] * inv))
	}
	return lo, hi
}

func (sc *ClothSelfCollider) insert(box [2][3]float64, id int32) {
	lo, hi := sc.cellRange(box)
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				sc.hash.added = append(sc.hash.added, clothSelfEntry{cell: clothSelfCell(x, y, z), id: id})
			}
		}
	}
}

// query appends to pairs element id with every element that shares a cell with box and that keep takes, in ascending order so that contacts are projected in the same order whenever the search runs; mark is a fresh stamp value for deduplication.
func (sc *ClothSelfCollider) query(pairs [][2]int32, box [2][3]float64, id, mark int32, keep func(other int32) bool) [][2]int32 {
	near := sc.near[:0]
	lo, hi := sc.cellRange(box)
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				c := clothSelfCell(x, y, z)
				b := sc.hash.bucket(c)
				for _, e := range sc.hash.entries[sc.hash.first[b]:sc.hash.first[b+1]] {
					if e.cell == c && sc.stamp[e.id] != mark {
						sc.stamp[e.id] = mark
						if keep(e.id) {
							near = append(near, e.id)
						}
					}
				}
			}
		}
	}
	slices.Sort(near)
	for _, other := range near {
		pairs = append(pairs, [2]int32{id, other})
	}
	sc.near = near
	return pairs
}

// clothPathBox is the box round some particles at the start and at the end of the substeps a search holds for, their hull and what moves on a straight line between the two.
type clothPathBox struct{ from, to [2][3]float64 }

func (b *clothPathBox) hull() [2][3]float64 {
	h := b.from
	for a := range 3 {
		h[0][a], h[1][a] = min(h[0][a], b.to[0][a]), max(h[1][a], b.to[1][a])
	}
	return h
}

// meets reports whether the two boxes may touch on the way: they do not when one stays on the same side of the other along an axis.
func (b *clothPathBox) meets(c *clothPathBox) bool {
	for a := range 3 {
		if b.from[0][a] > c.from[1][a] && b.to[0][a] > c.to[1][a] || b.from[1][a] < c.from[0][a] && b.to[1][a] < c.to[0][a] {
			return false
		}
	}
	return true
}

// pathBox returns the box of particles ids along their path, padded by pad.
func (sc *ClothSelfCollider) pathBox(pad float64, ids ...int) clothPathBox {
	first := ids[0]
	b := clothPathBox{from: [2][3]float64{sc.start[first], sc.start[first]}, to: [2][3]float64{sc.end[first], sc.end[first]}}
	for _, i := range ids[1:] {
		for a := range 3 {
			b.from[0][a], b.from[1][a] = min(b.from[0][a], sc.start[i][a]), max(b.from[1][a], sc.start[i][a])
			b.to[0][a], b.to[1][a] = min(b.to[0][a], sc.end[i][a]), max(b.to[1][a], sc.end[i][a])
		}
	}
	for a := range 3 {
		b.from[0][a] -= pad
		b.from[1][a] += pad
		b.to[0][a] -= pad
		b.to[1][a] += pad
	}
	return b
}

const (
	// clothSelfHorizon is how many substeps ahead a search looks for elements that may touch at most.
	clothSelfHorizon = 8
	// clothSelfMargin is how far, as a share of the distance the layers keep, a particle may stray from the straight path the search took it on before the search is repeated.
	clothSelfMargin = 0.5
)

// found reports whether the pairs of the last search still hold every one that may touch in the substep from prev to pos, and counts the substep.
func (sc *ClothSelfCollider) found(pos, prev [][3]float64) bool {
	if sc.step == 0 || sc.step >= sc.horizon || len(sc.start) != len(pos) {
		return false
	}
	u0, u1 := float64(sc.step)/float64(sc.horizon), float64(sc.step+1)/float64(sc.horizon)
	stray := clothSelfMargin * sc.Norm.distance
	for i := range pos {
		s, e := &sc.start[i], &sc.end[i]
		for a := range 3 {
			d := e[a] - s[a]
			if math.Abs(prev[i][a]-s[a]-d*u0) > stray || math.Abs(pos[i][a]-s[a]-d*u1) > stray {
				return false
			}
		}
	}
	sc.step++
	return true
}

// search fills vfWide and eeWide with the vertices and faces and the pairs of edges that may come within the distance of each other in the next substeps, if each particle goes on as from prev to pos. It looks twice as far ahead as the last search held, so that cloth on the move is not searched along paths it soon leaves.
func (sc *ClothSelfCollider) search(pos, prev [][3]float64, invMass []float64, tris [][3]int) {
	sc.horizon = min(clothSelfHorizon, 2*sc.step+1)
	sc.step = 1
	sc.start = append(sc.start[:0], prev...)
	sc.end = slices.Grow(sc.end[:0], len(pos))[:len(pos)]
	for i := range pos {
		for a := range 3 {
			sc.end[i][a] = prev[i][a] + float64(sc.horizon)*(pos[i][a]-prev[i][a])
		}
	}
	// Each box is padded by what the element may stray and by what narrow pads it.
	stray := clothSelfMargin * sc.Norm.distance
	triPad, edgePad := stray+sc.Norm.distance, stray+sc.Norm.distance/2

	sc.stamp = slices.Grow(sc.stamp[:0], max(len(tris), len(sc.edges)))[:max(len(tris), len(sc.edges))]
	clear(sc.stamp)
	sc.hash.added = sc.hash.added[:0]
	sc.triPath = slices.Grow(sc.triPath[:0], len(tris))
	for ti, t := range tris {
		sc.triPath = append(sc.triPath, sc.pathBox(triPad, t[0], t[1], t[2]))
		if !(sc.isMasked(t[0]) && sc.isMasked(t[1]) && sc.isMasked(t[2])) {
			sc.insert(sc.triPath[ti].hull(), int32(ti))
		}
	}
	sc.hash.build()
	sc.vfWide = sc.vfWide[:0]
	for v := range pos {
		if sc.isMasked(v) {
			continue
		}
		box := sc.pathBox(stray, v)
		sc.vfWide = sc.query(sc.vfWide, box.hull(), int32(v), int32(v+1), func(ti int32) bool {
			t := tris[ti]
			return v != t[0] && v != t[1] && v != t[2] && invMass[v]+invMass[t[0]]+invMass[t[1]]+invMass[t[2]] != 0 && box.meets(&sc.triPath[ti])
		})
	}

	edgeMasked := func(e [2]int) bool { return sc.isMasked(e[0]) && sc.isMasked(e[1]) }
	clear(sc.stamp)
	sc.hash.added = sc.hash.added[:0]
	sc.edgePath = slices.Grow(sc.edgePath[:0], len(sc.edges))
	for ei, e := range sc.edges {
		sc.edgePath = append(sc.edgePath, sc.pathBox(edgePad, e[0], e[1]))
		if !edgeMasked(e) {
			sc.insert(sc.edgePath[ei].hull(), int32(ei))
		}
	}
	sc.hash.build()
	sc.eeWide = sc.eeWide[:0]
	for ei, e := range sc.edges {
		if edgeMasked(e) {
			continue
		}
		box := &sc.edgePath[ei]
		sc.eeWide = sc.query(sc.eeWide, box.hull(), int32(ei), int32(ei+1), func(ej int32) bool {
			f := sc.edges[ej]
			return int(ej) > ei && e[0] != f[0] && e[0] != f[1] && e[1] != f[0] && e[1] != f[1] && invMass[e[0]]+invMass[e[1]]+invMass[f[0]]+invMass[f[1]] != 0 && box.meets(&sc.edgePath[ej])
		})
	}
}

// clothSweptBox is the box round particles ids at both ends of a substep, padded by pad.
func clothSweptBox(pos, prev [][3]float64, pad float64, ids ...int) [2][3]float64 {
	b := [2][3]float64{pos[ids[0]], pos[ids[0]]}
	for _, i := range ids {
		p, q := &pos[i], &prev[i]
		for a := range 3 {
			b[0][a], b[1][a] = min(b[0][a], p[a], q[a]), max(b[1][a], p[a], q[a])
		}
	}
	for a := range 3 {
		b[0][a] -= pad
		b[1][a] += pad
	}
	return b
}

func clothBoxesOverlap(a, b *[2][3]float64) bool {
	return a[0][0] <= b[1][0] && b[0][0] <= a[1][0] &&
		a[0][1] <= b[1][1] && b[0][1] <= a[1][1] &&
		a[0][2] <= b[1][2] && b[0][2] <= a[1][2]
}

// narrow fills vfPairs and eePairs with the pairs of the last search whose boxes swept over this substep come within the distance.
func (sc *ClothSelfCollider) narrow(pos, prev [][3]float64) {
	d := sc.Norm.distance
	sc.vfPairs = sc.vfPairs[:0]
	if len(sc.vfWide) > 0 {
		sc.triBox = slices.Grow(sc.triBox[:0], len(sc.tris))
		for _, t := range sc.tris {
			sc.triBox = append(sc.triBox, clothSweptBox(pos, prev, d, t[0], t[1], t[2]))
		}
		last := int32(-1)
		var box [2][3]float64
		for _, p := range sc.vfWide {
			if p[0] != last {
				last, box = p[0], clothSweptBox(pos, prev, 0, int(p[0]))
			}
			if clothBoxesOverlap(&box, &sc.triBox[p[1]]) {
				sc.vfPairs = append(sc.vfPairs, p)
			}
		}
	}
	sc.eePairs = sc.eePairs[:0]
	if len(sc.eeWide) > 0 {
		sc.edgeBox = slices.Grow(sc.edgeBox[:0], len(sc.edges))
		for _, e := range sc.edges {
			sc.edgeBox = append(sc.edgeBox, clothSweptBox(pos, prev, d/2, e[0], e[1]))
		}
		for _, p := range sc.eeWide {
			if clothBoxesOverlap(&sc.edgeBox[p[0]], &sc.edgeBox[p[1]]) {
				sc.eePairs = append(sc.eePairs, p)
			}
		}
	}
}

// Resolve finds the vertices and faces and the pairs of edges that come near each other in this substep, then projects the contacts apart. The pairs come from a search that holds for up to clothSelfHorizon substeps.
// prev holds the positions at the start of the substep and decides which side of a face or edge each element belongs on, so fast layers do not tunnel through each other.
func (sc *ClothSelfCollider) Resolve(pos, prev [][3]float64, invMass []float64, tris [][3]int, dt float64) {
	if sc.edges == nil || !slices.Equal(tris, sc.tris) {
		sc.rebuildTopology(tris, pos)
		sc.step = 0
	}
	if !sc.found(pos, prev) {
		sc.search(pos, prev, invMass, tris)
	}
	sc.narrow(pos, prev)
	d := sc.Norm.distance
	sweep := 0.0
	for i := range pos {
		if invMass[i] == 0 {
			continue
		}
		m := scenecore3.Sub3(pos[i], prev[i])
		sweep = math.Max(sweep, math.Sqrt(scenecore3.Dot3(m, m)))
	}
	// band is how far apart two elements could have been at the start of the substep and still have crossed during it.
	band := d + 2*sweep
	mu := sc.Norm.friction * 0.01
	maxCorr := math.Inf(1)
	if sc.Norm.clamp > 0 {
		maxCorr = sc.Norm.clamp * dt
	}
	// The first round drops the pairs that are not over each other, most of them neighbours in the same layer, from the later ones.
	for it := range clothSelfIterations {
		vf, ee := sc.vfPairs, sc.eePairs
		sc.vfPairs, sc.eePairs = vf[:0], ee[:0]
		for _, p := range vf {
			over, hit := sc.vertexFace(pos, prev, invMass, int(p[0]), tris[p[1]], d, band, mu, maxCorr)
			if over {
				sc.vfPairs = append(sc.vfPairs, p)
			}
			if hit && it == 0 {
				sc.vfContacts++
			}
		}
		for _, p := range ee {
			over, hit := sc.edgeEdge(pos, prev, invMass, sc.edges[p[0]], sc.edges[p[1]], d, band, mu, maxCorr)
			if over {
				sc.eePairs = append(sc.eePairs, p)
			}
			if hit && it == 0 {
				sc.eeContacts++
			}
		}
	}
}

// apply moves four particles by their weighted share of a separation along g plus a friction correction to their relative tangential motion.
// A particle resting on the floor is not pushed down into it: the floor would push it straight back through the layer above.
func (sc *ClothSelfCollider) Apply(pos, prev [][3]float64, invMass []float64, ids [4]int, coef [4]float64, g [3]float64, depth, mu float64) {
	var w [4]float64
	denom := 0.0
	for k, id := range ids {
		w[k] = invMass[id]
		if sc.HasFloor && coef[k]*g[1] < 0 && pos[id][1] <= sc.FloorMin+1e-9 {
			w[k] = 0
		}
		denom += w[k] * coef[k] * coef[k]
	}
	if denom <= 0 {
		return
	}
	corr := depth / denom
	// Relative motion over the substep before the correction, for Coulomb friction bounded by the normal correction.
	var rel [3]float64
	for k, id := range ids {
		rel = scenecore1.Add3(rel, scenesculpt.Scale3(scenecore3.Sub3(pos[id], prev[id]), coef[k]))
	}
	for k, id := range ids {
		pos[id] = scenecore1.Add3(pos[id], scenesculpt.Scale3(g, w[k]*coef[k]*corr))
	}
	if mu <= 0 {
		return
	}
	tan := scenecore3.Sub3(rel, scenesculpt.Scale3(g, scenecore3.Dot3(rel, g)))
	tl := math.Sqrt(scenecore3.Dot3(tan, tan))
	if tl < 1e-15 {
		return
	}
	cut := math.Min(tl, mu*depth) / tl
	for k, id := range ids {
		pos[id] = scenecore3.Sub3(pos[id], scenesculpt.Scale3(tan, w[k]*coef[k]/denom*cut))
	}
}

// vertexFace keeps particle v at least d from the face t on the side it started the substep on. over reports whether the particle is over the face, near enough to have crossed it, and hit whether it was moved.
func (sc *ClothSelfCollider) vertexFace(pos, prev [][3]float64, invMass []float64, v int, t [3]int, d, band, mu, maxCorr float64) (over, hit bool) {
	a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
	n := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
	nl := math.Sqrt(scenecore3.Dot3(n, n))
	if nl < 1e-14 {
		return false, false
	}
	n = scenesculpt.Scale3(n, 1/nl)
	ap := scenecore3.Sub3(pos[v], a)
	s := scenecore3.Dot3(ap, n)
	if math.Abs(s) >= band {
		return false, false
	}
	// Barycentrics of the projection onto the face plane; only contacts over the face are handled here, edges by edgeEdge.
	ab, ac := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)
	d00, d01, d11 := scenecore3.Dot3(ab, ab), scenecore3.Dot3(ab, ac), scenecore3.Dot3(ac, ac)
	d20, d21 := scenecore3.Dot3(ap, ab), scenecore3.Dot3(ap, ac)
	den := d00*d11 - d01*d01
	if den <= 1e-24 {
		return false, false
	}
	bu := (d11*d20 - d01*d21) / den
	bv := (d00*d21 - d01*d20) / den
	bw := 1 - bu - bv
	if bu < 0 || bv < 0 || bw < 0 {
		return false, false
	}

	pa, pb, pc := prev[t[0]], prev[t[1]], prev[t[2]]
	np := scenecore3.Cross3(scenecore3.Sub3(pb, pa), scenecore3.Sub3(pc, pa))
	sp := 0.0
	if npl := math.Sqrt(scenecore3.Dot3(np, np)); npl > 1e-14 {
		sp = scenecore3.Dot3(scenecore3.Sub3(prev[v], pa), np) / npl
	}
	sigma := 1.0
	switch {
	case math.Abs(sp) > 1e-12:
		if sp < 0 {
			sigma = -1
		}
	case s < 0:
		sigma = -1
	}
	if sigma*s >= d || math.Abs(sp) > band {
		return true, false
	}
	depth := math.Min(d-sigma*s, maxCorr)
	g := scenesculpt.Scale3(n, sigma)
	sc.Apply(pos, prev, invMass, [4]int{v, t[0], t[1], t[2]}, [4]float64{1, -bw, -bu, -bv}, g, depth, mu)
	return true, true
}

// clothSegmentCross returns the parameters of the closest points between the lines through p0p1 and q0q1, and false when either lies at an end of its segment or outside it, or when the two are near parallel, which is left to the vertex-face test.
func clothSegmentCross(p0, p1, q0, q1 *[3]float64) (s, t float64, ok bool) {
	d1x, d1y, d1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	d2x, d2y, d2z := q1[0]-q0[0], q1[1]-q0[1], q1[2]-q0[2]
	rx, ry, rz := p0[0]-q0[0], p0[1]-q0[1], p0[2]-q0[2]
	a, e, b := d1x*d1x+d1y*d1y+d1z*d1z, d2x*d2x+d2y*d2y+d2z*d2z, d1x*d2x+d1y*d2y+d1z*d2z
	c, f := d1x*rx+d1y*ry+d1z*rz, d2x*rx+d2y*ry+d2z*rz
	const eps = 1e-6
	den := a*e - b*b
	sn, tn := b*f-c*e, a*f-b*c
	if a < 1e-20 || e < 1e-20 || den < 1e-12*a*e || sn <= eps*den || sn >= (1-eps)*den || tn <= eps*den || tn >= (1-eps)*den {
		return 0, 0, false
	}
	return sn / den, tn / den, true
}

// edgeEdge keeps the interior closest points of edges e and f at least d apart on the side they started the substep on. over reports whether each has a closest point inside it and hit whether they were moved.
func (sc *ClothSelfCollider) edgeEdge(pos, prev [][3]float64, invMass []float64, e, f [2]int, d, band, mu, maxCorr float64) (over, hit bool) {
	s, t, ok := clothSegmentCross(&pos[e[0]], &pos[e[1]], &pos[f[0]], &pos[f[1]])
	if !ok {
		return false, false
	}
	lerp := func(x, y [3]float64, u float64) [3]float64 {
		return scenecore1.Add3(x, scenesculpt.Scale3(scenecore3.Sub3(y, x), u))
	}
	dc := scenecore3.Sub3(lerp(pos[e[0]], pos[e[1]], s), lerp(pos[f[0]], pos[f[1]], t))
	dp := scenecore3.Sub3(lerp(prev[e[0]], prev[e[1]], s), lerp(prev[f[0]], prev[f[1]], t))
	dcl, dpl := math.Sqrt(scenecore3.Dot3(dc, dc)), math.Sqrt(scenecore3.Dot3(dp, dp))
	var g [3]float64
	var sep float64
	switch {
	case dpl > 1e-12 && dpl <= band && scenecore3.Dot3(dc, dp) < 0:
		g = scenesculpt.Scale3(dp, 1/dpl)
		sep = scenecore3.Dot3(dc, g)
	case dcl >= d:
		return true, false
	case dcl > 1e-12:
		g = scenesculpt.Scale3(dc, 1/dcl)
		sep = dcl
	case dpl > 1e-12:
		g = scenesculpt.Scale3(dp, 1/dpl)
		sep = scenecore3.Dot3(dc, g)
	default:
		return true, false
	}
	if sep >= d {
		return true, false
	}
	depth := math.Min(d-sep, maxCorr)
	sc.Apply(pos, prev, invMass, [4]int{e[0], e[1], f[0], f[1]}, [4]float64{1 - s, s, -(1 - t), -t}, g, depth, mu)
	return true, true
}
