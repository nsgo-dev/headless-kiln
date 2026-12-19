package scenevertex

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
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

// clothSelfIterations is the number of contact projection passes per substep; the candidate pairs are found once per substep.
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

// clothSelfEntry is one cell of a spatial hash, sorted by cell then element for deterministic queries.
type clothSelfEntry struct {
	cell uint64
	id   int32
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

	// Per-substep scratch.
	triBox, edgeBox [][2][3]float64
	triHash         []clothSelfEntry
	edgeHash        []clothSelfEntry
	stamp           []int32
	vfPairs         [][2]int32
	eePairs         [][2]int32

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
	sc.cellSize = math.Max(mean, 2*sc.Norm.distance)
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

func (sc *ClothSelfCollider) insert(hash []clothSelfEntry, box [2][3]float64, id int32) []clothSelfEntry {
	lo, hi := sc.cellRange(box)
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				hash = append(hash, clothSelfEntry{cell: clothSelfCell(x, y, z), id: id})
			}
		}
	}
	return hash
}

func sortClothSelfHash(h []clothSelfEntry) {
	sort.Slice(h, func(i, j int) bool {
		if h[i].cell != h[j].cell {
			return h[i].cell < h[j].cell
		}
		return h[i].id < h[j].id
	})
}

// query calls fn once for every element whose cells overlap box; mark is a fresh stamp value for deduplication.
func (sc *ClothSelfCollider) query(hash []clothSelfEntry, box [2][3]float64, mark int32, fn func(id int32)) {
	lo, hi := sc.cellRange(box)
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				c := clothSelfCell(x, y, z)
				i := sort.Search(len(hash), func(k int) bool { return hash[k].cell >= c })
				for ; i < len(hash) && hash[i].cell == c; i++ {
					id := hash[i].id
					if sc.stamp[id] != mark {
						sc.stamp[id] = mark
						fn(id)
					}
				}
			}
		}
	}
}

func clothSweptBox(pos, prev [][3]float64, pad float64, ids ...int) [2][3]float64 {
	b := [2][3]float64{{math.Inf(1), math.Inf(1), math.Inf(1)}, {math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	for _, i := range ids {
		for _, p := range [2][3]float64{pos[i], prev[i]} {
			for a := range 3 {
				b[0][a] = math.Min(b[0][a], p[a])
				b[1][a] = math.Max(b[1][a], p[a])
			}
		}
	}
	for a := range 3 {
		b[0][a] -= pad
		b[1][a] += pad
	}
	return b
}

func clothBoxesOverlap(a, b [2][3]float64) bool {
	return a[0][0] <= b[1][0] && b[0][0] <= a[1][0] &&
		a[0][1] <= b[1][1] && b[0][1] <= a[1][1] &&
		a[0][2] <= b[1][2] && b[0][2] <= a[1][2]
}

// resolve finds vertex-face and edge-edge candidates in a spatial hash rebuilt from this substep's swept positions, then projects the contacts apart.
// prev holds the positions at the start of the substep and decides which side of a face or edge each element belongs on, so fast layers do not tunnel through each other.
func (sc *ClothSelfCollider) Resolve(pos, prev [][3]float64, invMass []float64, tris [][3]int, dt float64) {
	if sc.edges == nil || !slices.Equal(tris, sc.tris) {
		sc.rebuildTopology(tris, pos)
	}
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

	triMasked := func(t [3]int) bool { return sc.isMasked(t[0]) && sc.isMasked(t[1]) && sc.isMasked(t[2]) }
	edgeMasked := func(e [2]int) bool { return sc.isMasked(e[0]) && sc.isMasked(e[1]) }

	sc.triBox = slices.Grow(sc.triBox[:0], len(tris))
	sc.triHash = sc.triHash[:0]
	for ti, t := range tris {
		sc.triBox = append(sc.triBox, clothSweptBox(pos, prev, d, t[0], t[1], t[2]))
		if !triMasked(t) {
			sc.triHash = sc.insert(sc.triHash, sc.triBox[ti], int32(ti))
		}
	}
	sortClothSelfHash(sc.triHash)
	sc.edgeBox = slices.Grow(sc.edgeBox[:0], len(sc.edges))
	sc.edgeHash = sc.edgeHash[:0]
	for ei, e := range sc.edges {
		sc.edgeBox = append(sc.edgeBox, clothSweptBox(pos, prev, d, e[0], e[1]))
		if !edgeMasked(e) {
			sc.edgeHash = sc.insert(sc.edgeHash, sc.edgeBox[ei], int32(ei))
		}
	}
	sortClothSelfHash(sc.edgeHash)

	sc.stamp = slices.Grow(sc.stamp[:0], max(len(tris), len(sc.edges)))[:max(len(tris), len(sc.edges))]
	clear(sc.stamp)
	mark := int32(0)

	sc.vfPairs = sc.vfPairs[:0]
	for v := range pos {
		if sc.isMasked(v) {
			continue
		}
		box := clothSweptBox(pos, prev, 0, v)
		mark++
		sc.query(sc.triHash, box, mark, func(ti int32) {
			t := tris[ti]
			if v == t[0] || v == t[1] || v == t[2] {
				return
			}
			if invMass[v]+invMass[t[0]]+invMass[t[1]]+invMass[t[2]] == 0 {
				return
			}
			if clothBoxesOverlap(box, sc.triBox[ti]) {
				sc.vfPairs = append(sc.vfPairs, [2]int32{int32(v), ti})
			}
		})
	}

	clear(sc.stamp)
	mark = 0
	sc.eePairs = sc.eePairs[:0]
	for ei, e := range sc.edges {
		if edgeMasked(e) {
			continue
		}
		mark++
		sc.query(sc.edgeHash, sc.edgeBox[ei], mark, func(ej int32) {
			if int(ej) <= ei {
				return
			}
			f := sc.edges[ej]
			if e[0] == f[0] || e[0] == f[1] || e[1] == f[0] || e[1] == f[1] {
				return
			}
			if invMass[e[0]]+invMass[e[1]]+invMass[f[0]]+invMass[f[1]] == 0 {
				return
			}
			if clothBoxesOverlap(sc.edgeBox[ei], sc.edgeBox[ej]) {
				sc.eePairs = append(sc.eePairs, [2]int32{int32(ei), ej})
			}
		})
	}

	mu := sc.Norm.friction * 0.01
	maxCorr := math.Inf(1)
	if sc.Norm.clamp > 0 {
		maxCorr = sc.Norm.clamp * dt
	}
	for it := range clothSelfIterations {
		for _, p := range sc.vfPairs {
			t := tris[p[1]]
			if sc.vertexFace(pos, prev, invMass, int(p[0]), t, d, band, mu, maxCorr) && it == 0 {
				sc.vfContacts++
			}
		}
		for _, p := range sc.eePairs {
			if sc.edgeEdge(pos, prev, invMass, sc.edges[p[0]], sc.edges[p[1]], d, band, mu, maxCorr) && it == 0 {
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

// vertexFace keeps particle v at least d from the face t on the side it started the substep on.
func (sc *ClothSelfCollider) vertexFace(pos, prev [][3]float64, invMass []float64, v int, t [3]int, d, band, mu, maxCorr float64) bool {
	a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
	n := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
	nl := math.Sqrt(scenecore3.Dot3(n, n))
	if nl < 1e-14 {
		return false
	}
	n = scenesculpt.Scale3(n, 1/nl)
	ap := scenecore3.Sub3(pos[v], a)
	s := scenecore3.Dot3(ap, n)
	if math.Abs(s) >= band {
		return false
	}
	// Barycentrics of the projection onto the face plane; only contacts over the face are handled here, edges by edgeEdge.
	ab, ac := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)
	d00, d01, d11 := scenecore3.Dot3(ab, ab), scenecore3.Dot3(ab, ac), scenecore3.Dot3(ac, ac)
	d20, d21 := scenecore3.Dot3(ap, ab), scenecore3.Dot3(ap, ac)
	den := d00*d11 - d01*d01
	if den <= 1e-24 {
		return false
	}
	bu := (d11*d20 - d01*d21) / den
	bv := (d00*d21 - d01*d20) / den
	bw := 1 - bu - bv
	if bu < 0 || bv < 0 || bw < 0 {
		return false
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
		return false
	}
	depth := math.Min(d-sigma*s, maxCorr)
	g := scenesculpt.Scale3(n, sigma)
	sc.Apply(pos, prev, invMass, [4]int{v, t[0], t[1], t[2]}, [4]float64{1, -bw, -bu, -bv}, g, depth, mu)
	return true
}

// clothSegmentParams returns the parameters of the closest points between segments p0p1 and q0q1.
func clothSegmentParams(p0, p1, q0, q1 [3]float64) (s, t float64, ok bool) {
	d1, d2, r := scenecore3.Sub3(p1, p0), scenecore3.Sub3(q1, q0), scenecore3.Sub3(p0, q0)
	a, e, f := scenecore3.Dot3(d1, d1), scenecore3.Dot3(d2, d2), scenecore3.Dot3(d2, r)
	if a < 1e-20 || e < 1e-20 {
		return 0, 0, false
	}
	c, b := scenecore3.Dot3(d1, r), scenecore3.Dot3(d1, d2)
	den := a*e - b*b
	if den < 1e-12*a*e {
		// Near-parallel edges are left to the vertex-face test.
		return 0, 0, false
	}
	s = scenesculpt.ClampF64((b*f-c*e)/den, 0, 1)
	t = (b*s + f) / e
	if t < 0 {
		t = 0
		s = scenesculpt.ClampF64(-c/a, 0, 1)
	} else if t > 1 {
		t = 1
		s = scenesculpt.ClampF64((b-c)/a, 0, 1)
	}
	return s, t, true
}

// edgeEdge keeps the interior closest points of edges e and f at least d apart on the side they started the substep on.
func (sc *ClothSelfCollider) edgeEdge(pos, prev [][3]float64, invMass []float64, e, f [2]int, d, band, mu, maxCorr float64) bool {
	s, t, ok := clothSegmentParams(pos[e[0]], pos[e[1]], pos[f[0]], pos[f[1]])
	const eps = 1e-6
	if !ok || s <= eps || s >= 1-eps || t <= eps || t >= 1-eps {
		return false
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
		return false
	case dcl > 1e-12:
		g = scenesculpt.Scale3(dc, 1/dcl)
		sep = dcl
	case dpl > 1e-12:
		g = scenesculpt.Scale3(dp, 1/dpl)
		sep = scenecore3.Dot3(dc, g)
	default:
		return false
	}
	if sep >= d {
		return false
	}
	depth := math.Min(d-sep, maxCorr)
	sc.Apply(pos, prev, invMass, [4]int{e[0], e[1], f[0], f[1]}, [4]float64{1 - s, s, -(1 - t), -t}, g, depth, mu)
	return true
}
