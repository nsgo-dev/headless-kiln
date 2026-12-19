package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// ClothTear configures cloth tearing (incompatible with Loop and Pressure): springs stretched past Threshold break, and the mesh splits along edges whose spring broke.
type ClothTear struct {
	// Threshold is the stretch ratio (current length over rest length, > 1) at which a spring breaks.
	Threshold float64
	// MaxPerFrame caps how many springs may break in one frame (0 is unlimited); a low cap keeps fast tears stable.
	MaxPerFrame int
}

// ClothTearStats reports what tearing did to the cloth.
type ClothTearStats struct {
	Threshold     float64 `json:"threshold"`
	MaxPerFrame   int     `json:"maxPerFrame,omitempty"`
	BrokenSprings int     `json:"brokenSprings"`
	TornEdges     int     `json:"tornEdges"`
	SplitVertices int     `json:"splitVertices"`
}

type clothTearNorm struct {
	threshold   float64
	maxPerFrame int
}

func normalizeClothTear(t *ClothTear, loop, pressure bool) (*clothTearNorm, error) {
	if t == nil {
		return nil, nil
	}
	if !(t.Threshold > 1) || math.IsInf(t.Threshold, 0) {
		return nil, fmt.Errorf("clothsim: tear threshold must be a finite stretch ratio > 1, got %v", t.Threshold)
	}
	if t.MaxPerFrame < 0 {
		return nil, fmt.Errorf("clothsim: tear max per frame must be >= 0, got %d", t.MaxPerFrame)
	}
	if loop {
		// A loop blends the last frames back into frame 0, which would close the tears again.
		return nil, errors.New("clothsim: tearing cannot be combined with loop")
	}
	if pressure {
		// Pressure needs a closed surface with a fixed particle set; a torn mesh is neither.
		return nil, errors.New("clothsim: tearing cannot be combined with pressure")
	}
	return &clothTearNorm{threshold: t.Threshold, maxPerFrame: t.MaxPerFrame}, nil
}

// clothTearSpring anchors a spring's endpoints to triangle corners so they follow vertex splits, and lists the edge springs it needs.
type clothTearSpring struct {
	ta, la, tb, lb int // anchor triangle and corner per endpoint; ta/tb < 0 keeps the endpoint's original particle
	fa, fb         int
	supports       []int
	edge           bool
	edgeTris       []int // triangles sharing an edge spring's edge
	twin           int   // for a side spring added by a tear, the torn edge spring; -1 otherwise
}

type clothTear struct {
	norm     *clothTearNorm
	m        *scenecore1.ClothMeshData
	base     []clothConstraint
	springs  []clothTearSpring
	broken   []bool   // springs removed by strain
	torn     []bool   // edge springs whose edge was cut; each side keeps its own spring
	triEdge  [][3]int // edge spring of edge (k, k+1) per triangle, -1 for none
	triArea  []float64
	incident [][]int
	parent   []int // parent particle of each particle added by a split, indexed from the original count
	nOrig    int

	active      []clothConstraint
	activeIdx   []int
	frameBroken int

	brokenSprings int
	tornEdges     int
}

func newClothTear(norm *clothTearNorm, m *scenecore1.ClothMeshData, constraints []clothConstraint) *clothTear {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	key := func(a, b int) edgeKey {
		if a > b {
			a, b = b, a
		}
		return edgeKey{a, b}
	}
	n := len(m.Particles)
	ct := &clothTear{
		norm:     norm,
		m:        m,
		base:     slices.Clone(constraints),
		springs:  make([]clothTearSpring, len(constraints)),
		broken:   make([]bool, len(constraints)),
		torn:     make([]bool, len(constraints)),
		triEdge:  make([][3]int, len(m.ParticleTris)),
		triArea:  make([]float64, len(m.ParticleTris)),
		incident: make([][]int, n),
		nOrig:    n,
	}
	edgeTris := make(map[edgeKey][]int)
	for ti, t := range m.ParticleTris {
		for k := range 3 {
			ct.incident[t[k]] = append(ct.incident[t[k]], ti)
			ek := key(t[k], t[(k+1)%3])
			edgeTris[ek] = append(edgeTris[ek], ti)
		}
		cr := scenecore3.Cross3(scenecore3.Sub3(m.Particles[t[1]], m.Particles[t[0]]), scenecore3.Sub3(m.Particles[t[2]], m.Particles[t[0]]))
		ct.triArea[ti] = 0.5 * math.Sqrt(scenecore3.Dot3(cr, cr))
	}
	edgeSpring := make(map[edgeKey]int)
	for i, c := range constraints {
		if _, ok := edgeTris[key(c.a, c.b)]; ok {
			if _, dup := edgeSpring[key(c.a, c.b)]; !dup {
				edgeSpring[key(c.a, c.b)] = i
			}
		}
	}
	for ti, t := range m.ParticleTris {
		for k := range 3 {
			ct.triEdge[ti][k] = -1
			if s, ok := edgeSpring[key(t[k], t[(k+1)%3])]; ok {
				ct.triEdge[ti][k] = s
			}
		}
	}
	corner := func(ti, p int) int { return slices.Index(m.ParticleTris[ti][:], p) }
	supportOf := func(a, b int) (int, bool) {
		s, ok := edgeSpring[key(a, b)]
		return s, ok
	}

	for i, c := range constraints {
		sp := clothTearSpring{ta: -1, tb: -1, fa: c.a, fb: c.b, twin: -1}
		if tris := edgeTris[key(c.a, c.b)]; len(tris) > 0 {
			// A mesh edge: anchored to one of its triangles and held only by itself.
			sp.ta, sp.tb = tris[0], tris[0]
			sp.la, sp.lb = corner(tris[0], c.a), corner(tris[0], c.b)
			sp.supports = []int{i}
			sp.edge = edgeSpring[key(c.a, c.b)] == i
			if sp.edge {
				sp.edgeTris = tris
			}
			ct.springs[i] = sp
			continue
		}
		found := false
		// A spring across an edge (quad diagonal, bending between opposite vertices) dies with that edge.
		for _, t1 := range ct.incident[c.a] {
			tri := m.ParticleTris[t1]
			k := corner(t1, c.a)
			e0, e1 := tri[(k+1)%3], tri[(k+2)%3]
			for _, t2 := range edgeTris[key(e0, e1)] {
				if t2 == t1 || corner(t2, c.b) < 0 {
					continue
				}
				sp.ta, sp.la, sp.tb, sp.lb = t1, k, t2, corner(t2, c.b)
				if s, ok := supportOf(e0, e1); ok {
					sp.supports = []int{s}
				}
				found = true
				break
			}
			if found {
				break
			}
		}
		// A spring along two edges (grid bending over a middle vertex) dies with either of them.
		for _, t1 := range ct.incident[c.a] {
			if found {
				break
			}
			tri := m.ParticleTris[t1]
			for _, mid := range tri {
				if mid == c.a {
					continue
				}
				tris := edgeTris[key(mid, c.b)]
				if len(tris) == 0 {
					continue
				}
				sp.ta, sp.la, sp.tb, sp.lb = t1, corner(t1, c.a), tris[0], corner(tris[0], c.b)
				if s, ok := supportOf(c.a, mid); ok {
					sp.supports = append(sp.supports, s)
				}
				if s, ok := supportOf(mid, c.b); ok {
					sp.supports = append(sp.supports, s)
				}
				found = true
				break
			}
		}
		if !found {
			// Any other spring only breaks by its own strain and follows the first triangle of each endpoint.
			if len(ct.incident[c.a]) > 0 {
				sp.ta = ct.incident[c.a][0]
				sp.la = corner(sp.ta, c.a)
			}
			if len(ct.incident[c.b]) > 0 {
				sp.tb = ct.incident[c.b][0]
				sp.lb = corner(sp.tb, c.b)
			}
		}
		ct.springs[i] = sp
	}
	ct.rebuild()
	return ct
}

func (ct *clothTear) alive(i int) bool {
	if ct.broken[i] {
		return false
	}
	for _, s := range ct.springs[i].supports {
		if s != i && ct.torn[s] {
			return false
		}
	}
	return true
}

// breakable reports whether strain may break spring i: an edge only while it still joins two triangles, side springs never.
func (ct *clothTear) breakable(i int) bool {
	sp := ct.springs[i]
	if sp.twin >= 0 {
		return false
	}
	if sp.edge {
		return !ct.torn[i] && len(sp.edgeTris) >= 2
	}
	return true
}

func (ct *clothTear) endpoints(i int) (int, int) {
	sp := ct.springs[i]
	a, b := sp.fa, sp.fb
	if sp.ta >= 0 {
		a = ct.m.ParticleTris[sp.ta][sp.la]
	}
	if sp.tb >= 0 {
		b = ct.m.ParticleTris[sp.tb][sp.lb]
	}
	return a, b
}

// rebuild recomputes the live constraint list, in the original canonical order, with endpoints remapped to split particles.
func (ct *clothTear) rebuild() {
	ct.active = ct.active[:0]
	ct.activeIdx = ct.activeIdx[:0]
	for i, c := range ct.base {
		if !ct.alive(i) {
			continue
		}
		c.a, c.b = ct.endpoints(i)
		if c.a == c.b {
			continue
		}
		if t := ct.springs[i].twin; t >= 0 {
			// A side spring only takes over once a split has moved its side away from the torn edge's own spring.
			ta, tb := ct.endpoints(t)
			if (ta == c.a && tb == c.b) || (ta == c.b && tb == c.a) {
				continue
			}
		}
		ct.active = append(ct.active, c)
		ct.activeIdx = append(ct.activeIdx, i)
	}
}

func (ct *clothTear) beginFrame() { ct.frameBroken = 0 }

// step breaks overstretched springs and splits the mesh where an edge tore; it reports whether the constraints changed.
func (ct *clothTear) Step(pos, prev, vel *[][3]float64, invMass *[]float64) bool {
	type cand struct {
		idx    int
		strain float64
	}
	var cands []cand
	for j, c := range ct.active {
		if !ct.breakable(ct.activeIdx[j]) {
			continue
		}
		d := scenecore3.Sub3((*pos)[c.b], (*pos)[c.a])
		if s := math.Sqrt(scenecore3.Dot3(d, d)) / c.restLength; s > ct.norm.threshold {
			cands = append(cands, cand{ct.activeIdx[j], s})
		}
	}
	if len(cands) == 0 {
		return false
	}
	if ct.norm.maxPerFrame > 0 {
		room := ct.norm.maxPerFrame - ct.frameBroken
		if room <= 0 {
			return false
		}
		slices.SortStableFunc(cands, func(x, y cand) int {
			switch {
			case x.strain > y.strain:
				return -1
			case x.strain < y.strain:
				return 1
			}
			return x.idx - y.idx
		})
		cands = cands[:min(room, len(cands))]
	}
	var split []int
	for _, c := range cands {
		ct.brokenSprings++
		sp := ct.springs[c.idx]
		if !sp.edge {
			ct.broken[c.idx] = true
			continue
		}
		// Cutting an edge separates its triangles, not their material: every other triangle on it gets its own copy of the spring.
		ct.torn[c.idx] = true
		ct.tornEdges++
		a, b := ct.endpoints(c.idx)
		split = append(split, a, b)
		for _, ti := range sp.edgeTris[1:] {
			tri := ct.m.ParticleTris[ti]
			ct.base = append(ct.base, ct.base[c.idx])
			ct.springs = append(ct.springs, clothTearSpring{
				ta: ti, la: slices.Index(tri[:], a), tb: ti, lb: slices.Index(tri[:], b),
				fa: sp.fa, fb: sp.fb, twin: c.idx,
			})
			ct.broken = append(ct.broken, false)
			ct.torn = append(ct.torn, false)
		}
	}
	ct.frameBroken += len(cands)
	slices.Sort(split)
	for _, p := range slices.Compact(split) {
		ct.splitParticle(p, pos, prev, vel, invMass)
	}
	ct.rebuild()
	return true
}

// splitParticle gives each fan of triangles around p that is no longer joined by an intact edge its own particle and render vertices.
func (ct *clothTear) splitParticle(p int, pos, prev, vel *[][3]float64, invMass *[]float64) {
	fan := ct.incident[p]
	if len(fan) < 2 {
		return
	}
	tris := ct.m.ParticleTris
	root := make([]int, len(fan))
	for i := range root {
		root[i] = i
	}
	find := func(i int) int {
		for root[i] != i {
			root[i] = root[root[i]]
			i = root[i]
		}
		return i
	}
	byNeighbor := make(map[int][]int)
	for fi, ti := range fan {
		k := slices.Index(tris[ti][:], p)
		// The two edges at corner k: edge k runs to corner k+1, edge k+2 runs from corner k+2.
		for _, e := range [2][2]int{{k, (k + 1) % 3}, {(k + 2) % 3, (k + 2) % 3}} {
			if s := ct.triEdge[ti][e[0]]; s >= 0 && ct.torn[s] {
				continue
			}
			q := tris[ti][e[1]]
			byNeighbor[q] = append(byNeighbor[q], fi)
		}
	}
	for _, fis := range byNeighbor {
		for _, fi := range fis[1:] {
			if ra, rb := find(fis[0]), find(fi); ra != rb {
				root[max(ra, rb)] = min(ra, rb)
			}
		}
	}
	// Components in order of their first triangle: the first keeps p.
	var comps [][]int
	compOf := make(map[int]int)
	totalArea := 0.0
	for fi, ti := range fan {
		totalArea += ct.triArea[ti]
		r := find(fi)
		c, ok := compOf[r]
		if !ok {
			c = len(comps)
			compOf[r] = c
			comps = append(comps, nil)
		}
		comps[c] = append(comps[c], ti)
	}
	if len(comps) < 2 {
		return
	}
	baseInv := (*invMass)[p]
	massShare := func(c []int) float64 {
		if baseInv == 0 || totalArea <= 0 {
			return baseInv
		}
		a := 0.0
		for _, ti := range c {
			a += ct.triArea[ti]
		}
		if a <= 1e-12*totalArea {
			return baseInv
		}
		return baseInv * totalArea / a
	}
	m := ct.m
	// Each render vertex stays with the first component using it; the others get a duplicate.
	owner := make(map[uint32]int)
	for c, comp := range comps {
		for _, ti := range comp {
			v := m.Indices[3*ti+slices.Index(tris[ti][:], p)]
			if _, ok := owner[v]; !ok {
				owner[v] = c
			}
		}
	}
	(*invMass)[p] = massShare(comps[0])
	ct.incident[p] = comps[0]
	for c, comp := range comps[1:] {
		c++
		np := len(*pos)
		*pos = append(*pos, (*pos)[p])
		*prev = append(*prev, (*prev)[p])
		*vel = append(*vel, (*vel)[p])
		*invMass = append(*invMass, massShare(comp))
		ct.incident = append(ct.incident, comp)
		ct.parent = append(ct.parent, p)
		dup := make(map[uint32]uint32)
		for _, ti := range comp {
			k := slices.Index(tris[ti][:], p)
			tris[ti][k] = np
			v := m.Indices[3*ti+k]
			if owner[v] == c {
				m.VertToParticle[v] = np
				continue
			}
			nv, ok := dup[v]
			if !ok {
				nv = uint32(len(m.VertToParticle))
				dup[v] = nv
				m.Positions = append(m.Positions, m.Positions[v])
				m.Uvs = append(m.Uvs, m.Uvs[v])
				m.VertToParticle = append(m.VertToParticle, np)
			}
			m.Indices[3*ti+k] = nv
		}
	}
}

// ancestor maps a particle to the particle it was split from that existed when a snapshot of n particles was taken.
func (ct *clothTear) ancestor(p, n int) int {
	for p >= n {
		p = ct.parent[p-ct.nOrig]
	}
	return p
}

// pad extends an earlier snapshot to the final particle count, placing each later split copy on its ancestor.
func (ct *clothTear) pad(snap [][3]float64, total int) [][3]float64 {
	n := len(snap)
	for p := n; p < total; p++ {
		snap = append(snap, snap[ct.ancestor(p, n)])
	}
	return snap
}

func (ct *clothTear) Stats() *ClothTearStats {
	return &ClothTearStats{
		Threshold:     scenescatter.Round6(ct.norm.threshold),
		MaxPerFrame:   ct.norm.maxPerFrame,
		BrokenSprings: ct.brokenSprings,
		TornEdges:     ct.tornEdges,
		SplitVertices: len(ct.parent),
	}
}
