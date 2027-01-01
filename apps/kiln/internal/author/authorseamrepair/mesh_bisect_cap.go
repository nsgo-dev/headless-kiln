package authorseamrepair

import (
	"cmp"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type bisectPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func bisectComparePosKeys(a, b bisectPosKey) int {
	return cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z))
}

type bisectDirEdge struct {
	from, to bisectPosKey
}

// bisectCapEdge is an edge of the cut's outline, turned round so a cap along it matches the winding of the faces beside it. flat says that a face lying in the plane has it.
type bisectCapEdge struct {
	from, to bisectPosKey
	part     int
	flat     bool
}

// bisectCapNode is a place on the cutting plane, with the vertex each part has there.
type bisectCapNode struct {
	pos  math3d.Vec3
	at   map[int]uint32
	uv2D [2]float64
}

// bisectCapPoly is a closed loop of the outline in the plane, with how many of its edges each part has.
type bisectCapPoly struct {
	keys []bisectPosKey
	pts  [][2]float64
	area float64
	held map[int]int
}

func bisectQuantizePos(p math3d.Vec3) bisectPosKey {
	return bisectPosKey{
		X: int64(math.Round(float64(p.X) * bisectPosQuantScale)),
		Y: int64(math.Round(float64(p.Y) * bisectPosQuantScale)),
		Z: int64(math.Round(float64(p.Z) * bisectPosQuantScale)),
	}
}

func bisectPlaneBasis(capNormal [3]float64) (uAxis, vAxis [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(capNormal[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis = bisectNormalize(bisectCross(ref, capNormal))
	vAxis = bisectNormalize(bisectCross(capNormal, uAxis))
	return uAxis, vAxis
}

// bisectOutline returns the edges on the plane that a cap has to meet, sorted, and the places they run between: those that the faces of a part have one way more often than the other, less those that a face in the plane closes for another part.
func bisectOutline(parts []*hfillPart, planePoint, planeNormal [3]float64) ([]bisectCapEdge, map[bisectPosKey]*bisectCapNode) {
	keys := make([]map[uint32]bisectPosKey, len(parts))
	nodes := make(map[bisectPosKey]*bisectCapNode)
	type corner struct {
		part int
		v    uint32
	}
	var corners []corner
	var positions []math3d.Vec3
	for pi, p := range parts {
		keys[pi] = map[uint32]bisectPosKey{}
		for v := range p.sm.Positions {
			if pos := p.worldPos(uint32(v)); math.Abs(bisectSignedDist(pos, planePoint, planeNormal)) <= bisectCapPlaneEps {
				corners, positions = append(corners, corner{pi, uint32(v)}), append(positions, pos)
			}
		}
	}
	keyOf := map[uint32]bisectPosKey{}
	for i, g := range hfillGroupPositions(positions) {
		k, ok := keyOf[g]
		if !ok {
			k = bisectQuantizePos(positions[i])
			keyOf[g] = k
		}
		c := corners[i]
		keys[c.part][c.v] = k
		node := nodes[k]
		if node == nil {
			node = &bisectCapNode{pos: positions[i], at: map[int]uint32{}}
			nodes[k] = node
		}
		if _, ok := node.at[c.part]; !ok {
			node.at[c.part] = c.v
		}
	}

	var edges []bisectCapEdge
	for pi, p := range parts {
		type use struct{ all, wall int }
		uses := map[bisectDirEdge]use{}
		for _, t := range p.sm.Tris {
			if p.mirrored {
				t[1], t[2] = t[2], t[1]
			}
			var at [3]bisectPosKey
			var on [3]bool
			for k, v := range t {
				at[k], on[k] = keys[pi][v]
			}
			flat := on[0] && on[1] && on[2]
			for k := range 3 {
				l := (k + 1) % 3
				if !on[k] || !on[l] || at[k] == at[l] {
					continue
				}
				e := bisectDirEdge{from: at[k], to: at[l]}
				u := uses[e]
				u.all++
				if !flat {
					u.wall++
				}
				uses[e] = u
			}
		}
		for e, u := range uses {
			back := uses[bisectDirEdge{from: e.to, to: e.from}]
			for i := range u.all - back.all {
				edges = append(edges, bisectCapEdge{from: e.to, to: e.from, part: pi, flat: i >= u.wall-back.wall})
			}
		}
	}
	bisectSortCapEdges(edges)
	return bisectCancelCapEdges(edges, func(a, b bisectCapEdge) bool { return a.flat || b.flat }), nodes
}

func bisectSortCapEdges(edges []bisectCapEdge) {
	slices.SortStableFunc(edges, func(a, b bisectCapEdge) int {
		flat := 0
		if a.flat != b.flat {
			flat = 1
			if b.flat {
				flat = -1
			}
		}
		return cmp.Or(bisectComparePosKeys(a.from, b.from), bisectComparePosKeys(a.to, b.to), cmp.Compare(a.part, b.part), flat)
	})
}

// bisectCancelCapEdges leaves out the pairs of edges of two parts that run opposite ways between the same places, where meet allows it: the two surfaces meet there and leave nothing to cap.
func bisectCancelCapEdges(edges []bisectCapEdge, meet func(a, b bisectCapEdge) bool) []bisectCapEdge {
	gone := make([]bool, len(edges))
	waiting := map[bisectDirEdge][]int{}
	for i, e := range edges {
		opp := waiting[bisectDirEdge{from: e.to, to: e.from}]
		if k := slices.IndexFunc(opp, func(j int) bool { return !gone[j] && edges[j].part != e.part && meet(e, edges[j]) }); k >= 0 {
			gone[i], gone[opp[k]] = true, true
			continue
		}
		d := bisectDirEdge{from: e.from, to: e.to}
		waiting[d] = append(waiting[d], i)
	}
	var out []bisectCapEdge
	for i, e := range edges {
		if !gone[i] {
			out = append(out, e)
		}
	}
	return out
}

// bisectSplitOutline parts the outline into the pieces that close within one part, such as a hoop round the staves of a barrel, each part's by itself, and what is left, which runs on from part to part as the border between two materials does.
func bisectSplitOutline(edges []bisectCapEdge, parts int) (own [][]bisectCapEdge, shared []bisectCapEdge) {
	own = make([][]bisectCapEdge, parts)
	for _, e := range edges {
		own[e.part] = append(own[e.part], e)
	}
	for pi, es := range own {
		parent := map[bisectPosKey]bisectPosKey{}
		find := func(k bisectPosKey) bisectPosKey {
			for {
				p, ok := parent[k]
				if !ok || p == k {
					return k
				}
				if up, ok := parent[p]; ok {
					parent[k] = up
				}
				k = p
			}
		}
		balance := map[bisectPosKey]int{}
		for _, e := range es {
			if a, b := find(e.from), find(e.to); a != b {
				parent[a] = b
			}
			balance[e.from]++
			balance[e.to]--
		}
		open := map[bisectPosKey]bool{}
		for k, n := range balance {
			if n != 0 {
				open[find(k)] = true
			}
		}
		own[pi] = nil
		for _, e := range es {
			if open[find(e.from)] {
				shared = append(shared, e)
			} else {
				own[pi] = append(own[pi], e)
			}
		}
	}
	bisectSortCapEdges(shared)
	return own, bisectCancelCapEdges(shared, func(a, b bisectCapEdge) bool { return true })
}

// bisectTraceLoops follows sorted edges into closed loops, staying in one part where the outline forks.
func bisectTraceLoops(edges []bisectCapEdge) [][]bisectCapEdge {
	next := map[bisectPosKey][]bisectCapEdge{}
	for _, e := range edges {
		next[e.from] = append(next[e.from], e)
	}
	take := func(k bisectPosKey, part int) (bisectCapEdge, bool) {
		es := next[k]
		if len(es) == 0 {
			return bisectCapEdge{}, false
		}
		i := max(0, slices.IndexFunc(es, func(e bisectCapEdge) bool { return e.part == part }))
		e := es[i]
		next[k] = slices.Delete(es, i, i+1)
		return e, true
	}
	var loops [][]bisectCapEdge
	for _, start := range edges {
		for {
			e, ok := take(start.from, start.part)
			if !ok {
				break
			}
			loop := []bisectCapEdge{e}
			for ok && e.to != start.from {
				if e, ok = take(e.to, e.part); ok {
					loop = append(loop, e)
				}
			}
			if ok && len(loop) >= 3 {
				loops = append(loops, loop)
			}
		}
	}
	return loops
}

// bisectCapOutlines caps the cross-section of parts, the half of a model the plane through planePoint leaves, all in world space, and returns how many triangles each part got. An outline that closes within a part is capped in it, and one that runs along several in the part that has most of its edges. A hole in the cross-section may be another part's surface, as the inside of a cup is.
func bisectCapOutlines(parts []*hfillPart, planePoint, planeNormal, capNormal [3]float64) []int {
	added := make([]int, len(parts))
	edges, nodes := bisectOutline(parts, planePoint, planeNormal)
	if len(edges) == 0 {
		return added
	}
	own, shared := bisectSplitOutline(edges, len(parts))

	// Project the loops into the right-handed 2D plane basis (uAxis x vAxis = capNormal) and sort them into CCW outer boundaries (area > 0) and CW holes (area < 0).
	uAxis, vAxis := bisectPlaneBasis(capNormal)
	for _, node := range nodes {
		rel := [3]float64{float64(node.pos.X) - planePoint[0], float64(node.pos.Y) - planePoint[1], float64(node.pos.Z) - planePoint[2]}
		node.uv2D = [2]float64{bisectDot(rel, uAxis), bisectDot(rel, vAxis)}
	}
	var outers, holes []bisectCapPoly
	for _, group := range append(own, shared) {
		for _, loop := range bisectTraceLoops(group) {
			// Faces in the plane alone have such an outline, a flat sheet that a cap would only double.
			if !slices.ContainsFunc(loop, func(e bisectCapEdge) bool { return !e.flat }) {
				continue
			}
			poly := bisectCapPoly{held: map[int]int{}}
			for _, e := range loop {
				poly.keys = append(poly.keys, e.from)
				poly.pts = append(poly.pts, nodes[e.from].uv2D)
				poly.held[e.part]++
			}
			switch poly.area = bisectSignedArea2D(poly.pts); {
			case math.Abs(poly.area) < bisectMinTriArea:
			case poly.area > 0:
				outers = append(outers, poly)
			default:
				holes = append(holes, poly)
			}
		}
	}

	// Assign each hole to the smallest-area outer polygon that encloses it, one of its own part before those of others: a rod filling a pipe has an outline where the pipe's hole is.
	outerHoles := make([][]bisectCapPoly, len(outers))
	for _, h := range holes {
		best := -1
		for _, sharing := range []bool{true, false} {
			for oi, o := range outers {
				shares := false
				for pi := range h.held {
					shares = shares || o.held[pi] > 0
				}
				if shares == sharing && (best < 0 || o.area < outers[best].area) && bisectPointInPoly2D(h.pts[0], o.pts) {
					best = oi
				}
			}
			if best >= 0 {
				break
			}
		}
		if best >= 0 {
			outerHoles[best] = append(outerHoles[best], h)
		}
	}

	// The caps of a part share its vertices and one planar UV layout.
	byOwner := make([][]int, len(parts))
	for oi, o := range outers {
		owner := -1
		for pi := range parts {
			if n := o.held[pi]; n > 0 && (owner < 0 || n > o.held[owner]) {
				owner = pi
			}
		}
		byOwner[owner] = append(byOwner[owner], oi)
	}
	for pi, ois := range byOwner {
		if len(ois) == 0 {
			continue
		}
		c := newBisectCapper(parts, pi, nodes, capNormal, uAxis)
		for _, oi := range ois {
			c.measure(outers[oi])
			for _, h := range outerHoles[oi] {
				c.measure(h)
			}
		}
		for _, oi := range ois {
			added[pi] += c.cap(outers[oi], outerHoles[oi])
		}
	}
	return added
}

// bisectCapper appends caps to the part owner.
type bisectCapper struct {
	parts  []*hfillPart
	owner  int
	nodes  map[bisectPosKey]*bisectCapNode
	normal [3]float64
	uAxis  [3]float64
	// own are the outline's places where the owner has a vertex.
	own                    []bisectPosKey
	uMin, uMax, vMin, vMax float64
	verts                  map[bisectPosKey]uint32
}

func newBisectCapper(parts []*hfillPart, owner int, nodes map[bisectPosKey]*bisectCapNode, capNormal, uAxis [3]float64) *bisectCapper {
	c := &bisectCapper{
		parts: parts, owner: owner, nodes: nodes, normal: capNormal, uAxis: uAxis, verts: map[bisectPosKey]uint32{},
		uMin: math.Inf(1), uMax: math.Inf(-1), vMin: math.Inf(1), vMax: math.Inf(-1),
	}
	if p := parts[owner]; p.world != nil {
		c.normal = bisectNormalize(hfillVec64(p.world.Mat3().Transpose().MulVec3(bisectVec32(capNormal))))
		c.uAxis = bisectNormalize(hfillVec64(p.toLocal.Mat3().MulVec3(bisectVec32(uAxis))))
	}
	return c
}

func bisectVec32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func (c *bisectCapper) measure(p bisectCapPoly) {
	for i, k := range p.keys {
		c.uMin, c.uMax = min(c.uMin, p.pts[i][0]), max(c.uMax, p.pts[i][0])
		c.vMin, c.vMax = min(c.vMin, p.pts[i][1]), max(c.vMax, p.pts[i][1])
		if _, ok := c.nodes[k].at[c.owner]; ok {
			c.own = append(c.own, k)
		}
	}
}

// vert returns the cap's vertex at k, with a flat normal, a planar UV and the other attributes of the owner's vertex there, or nearest to there where only another part has one.
func (c *bisectCapper) vert(k bisectPosKey) uint32 {
	if v, ok := c.verts[k]; ok {
		return v
	}
	node, part := c.nodes[k], c.parts[c.owner]
	sm := part.sm
	src, own := node.at[c.owner]
	pos := node.pos
	if own {
		pos = sm.Positions[src]
	} else {
		if part.toLocal != nil {
			pos = part.toLocal.TransformPoint(pos)
		}
		best := math.Inf(1)
		for _, o := range c.own {
			if d := bisectDistSq2D(c.nodes[o].uv2D, node.uv2D); d < best {
				best, src = d, c.nodes[o].at[c.owner]
			}
		}
	}
	span := max(c.uMax-c.uMin, c.vMax-c.vMin)
	if span < 1e-9 {
		span = 1
	}
	uv := math3d.Vec2{
		X: float32((node.uv2D[0] - c.uMin) / span),
		Y: float32((c.vMax - node.uv2D[1]) / span), // V points down in the image
	}
	v := bisectAppendCapVertex(sm, src, pos, c.normal, c.uAxis, uv)
	if !own && sm.Skin != nil {
		// A vertex of another part of the same skinned object has joints and weights of its own to follow.
		for pi, from := range c.parts {
			if at, ok := node.at[pi]; ok && from.d == part.d && from.sm.Skin != nil {
				sm.Skin.Joints[v], sm.Skin.Weights[v] = from.sm.Skin.Joints[at], from.sm.Skin.Weights[at]
				break
			}
		}
	}
	c.verts[k] = v
	return v
}

// cap closes outer around its holes and returns how many triangles that took.
func (c *bisectCapper) cap(outer bisectCapPoly, holes []bisectCapPoly) int {
	sm := c.parts[c.owner].sm
	keys, pts := slices.Clone(outer.keys), slices.Clone(outer.pts)
	// Bridge holes into the outer polygon from rightmost to leftmost.
	sort.Slice(holes, func(i, j int) bool { return bisectMaxU2D(holes[i].pts) > bisectMaxU2D(holes[j].pts) })
	for _, h := range holes {
		keys, pts = bisectBridgeHole(keys, pts, h.keys, h.pts)
	}
	added, before := 0, len(sm.Tris)
	for _, t := range bisectEarClip2D(pts) {
		va, vb, vc := c.vert(keys[t[0]]), c.vert(keys[t[1]]), c.vert(keys[t[2]])
		if va == vb || vb == vc || vc == va {
			continue
		}
		pa, pb, pc := sm.Positions[va], sm.Positions[vb], sm.Positions[vc]
		if bisectTriArea3D(pa, pb, pc) < bisectMinTriArea {
			continue
		}
		// Guarantee outward cap normal orientation.
		if bisectDot(bisectTriCross(pa, pb, pc), c.normal) < 0 {
			vb, vc = vc, vb
		}
		sm.Tris = append(sm.Tris, [3]uint32{va, vb, vc})
		added++
	}
	// Bridges to holes run twice along one edge, so only a cap without them is one polygon.
	if len(holes) == 0 && added > 0 {
		sm.Faces = meshfaces.Extend(sm.Faces, before, uint32(added+2))
	} else {
		sm.Faces = meshfaces.Extend(sm.Faces, before, slices.Repeat([]uint32{3}, added)...)
	}
	return added
}

func bisectAppendCapVertex(sm *authormeshchair.SeamMesh, repIdx uint32, pos math3d.Vec3, capNormal, uAxis [3]float64, uv math3d.Vec2) uint32 {
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, pos)
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, math3d.Vec3{
			X: float32(capNormal[0]),
			Y: float32(capNormal[1]),
			Z: float32(capNormal[2]),
		})
	}
	if len(sm.Uvs) > 0 {
		sm.Uvs = append(sm.Uvs, uv)
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, uv)
	}
	if len(sm.Colors) > 0 {
		sm.Colors = append(sm.Colors, sm.Colors[repIdx])
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = append(sm.LinearColors, sm.LinearColors[repIdx])
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = append(sm.Tangents, math3d.Vec4{
			X: float32(uAxis[0]),
			Y: float32(uAxis[1]),
			Z: float32(uAxis[2]),
			W: 1,
		})
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = append(sm.VertexColors, sm.VertexColors[repIdx])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[repIdx])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[repIdx])
	}
	return out
}
