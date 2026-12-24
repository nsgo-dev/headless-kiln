package blendgen

import (
	"cmp"
	"container/heap"
	"errors"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Planar decimation, written from the Blender manual (Modeling > Modifiers > Generate > Decimate) and from the meshes Blender evaluates for the fixtures, without reference to Blender's source code.

// dissolveFace is a face of a mesh being dissolved: its vertices and the source corner of each, its source face and its normal.
type dissolveFace struct {
	verts, corners []int32
	src            int32
	alive          bool
	normal         vec3
}

// angleItem is an edge or vertex queued by the angle at it.
type angleItem struct {
	key   [2]int32
	angle float64
	index int
}

// angleHeap is a binary min-heap of angleItems, in the order they were pushed among equal angles.
type angleHeap []*angleItem

func (h angleHeap) Len() int           { return len(h) }
func (h angleHeap) Less(i, j int) bool { return h[i].angle < h[j].angle }
func (h angleHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}
func (h *angleHeap) Push(x any) {
	it := x.(*angleItem)
	it.index = len(*h)
	*h = append(*h, it)
}
func (h *angleHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	it.index = -1
	return it
}

// angleQueue keeps one heap item per key.
type angleQueue struct {
	h     angleHeap
	items map[[2]int32]*angleItem
}

func newAngleQueue() *angleQueue { return &angleQueue{items: map[[2]int32]*angleItem{}} }

func (q *angleQueue) push(k [2]int32, a float64) {
	it := &angleItem{key: k, angle: a}
	q.items[k] = it
	heap.Push(&q.h, it)
}

// below pops the item with the smallest angle when it is below limit.
func (q *angleQueue) below(limit float64) ([2]int32, bool) {
	if len(q.h) == 0 || q.h[0].angle >= limit {
		return [2]int32{}, false
	}
	it := heap.Pop(&q.h).(*angleItem)
	delete(q.items, it.key)
	return it.key, true
}

// set moves k to angle a, or drops it when ok is false; a key not queued is left out.
func (q *angleQueue) set(k [2]int32, a float64, ok bool) {
	it := q.items[k]
	if it == nil {
		return
	}
	if !ok {
		heap.Remove(&q.h, it.index)
		delete(q.items, k)
		return
	}
	it.angle = a
	heap.Fix(&q.h, it.index)
}

// dissolver holds a mesh's faces and edges while Planar decimation dissolves them.
type dissolver struct {
	m       *blend.Mesh
	limit   float64
	delimit int
	// all is All Boundaries, which dissolves every vertex on two edges whatever its angle.
	all   bool
	faces []dissolveFace
	// edgeFaces are the faces around each edge, loose edges with none.
	edgeFaces map[[2]int32][]int32
	// edgeSrc is each edge's source edge, edgeOrder the order of the edges made by dissolving vertices.
	edgeSrc   map[[2]int32]int32
	edgeOrder [][2]int32
}

// planarDissolve is Planar decimation: edges between two faces whose normals are less than limit radians apart are dissolved, the smallest angle first and each joined face's normal taken again, unless delimit keeps them; then vertices on exactly two edges whose angle, as vertAngle measures it, is below limit, or every such vertex with all, are dissolved the same way, joining their edges.
func planarDissolve(m *blend.Mesh, limit float64, delimit int, all bool) (*blend.Mesh, error) {
	edges := meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges)
	d := &dissolver{m: m, limit: limit, delimit: delimit, all: all, edgeFaces: map[[2]int32][]int32{}, edgeSrc: map[[2]int32]int32{}}
	for i, e := range edges {
		k := blend.EdgeKey(e[0], e[1])
		if _, ok := d.edgeSrc[k]; !ok {
			d.edgeSrc[k] = int32(i)
			d.edgeFaces[k] = nil
		}
	}
	d.faces = make([]dissolveFace, m.Faces())
	for f := range d.faces {
		a, b := m.Face(f)
		df := dissolveFace{src: int32(f), alive: true}
		for c := a; c < b; c++ {
			df.verts = append(df.verts, m.CornerVerts[c])
			df.corners = append(df.corners, int32(c))
		}
		df.normal = faceNormal(m.Positions, df.verts)
		d.faces[f] = df
		for i := range df.verts {
			k := blend.EdgeKey(df.verts[i], df.verts[(i+1)%len(df.verts)])
			d.edgeFaces[k] = append(d.edgeFaces[k], int32(f))
		}
	}
	d.dissolveEdges(edges)
	if !d.dissolveVerts() {
		return nil, errors.New("its planar All Boundaries would dissolve a face away, which is not evaluated")
	}
	return d.mesh(edges), nil
}

// edgeAngle is the angle between the normals of the two faces around edge k, and whether k may be dissolved at all.
func (d *dissolver) edgeAngle(k [2]int32) (float64, bool) {
	fs := d.edgeFaces[k]
	if len(fs) != 2 || fs[0] == fs[1] {
		return 0, false
	}
	a, b := &d.faces[fs[0]], &d.faces[fs[1]]
	// The faces must run along the edge in opposite directions to join.
	if loopDir(a.verts, k) == loopDir(b.verts, k) {
		return 0, false
	}
	m := d.m
	if d.delimit&decimateDelimitNormal != 0 && dot3(a.normal, b.normal) < 0 {
		return 0, false
	}
	if d.delimit&decimateDelimitMat != 0 && m.MaterialIndex != nil && m.MaterialIndex[a.src] != m.MaterialIndex[b.src] {
		return 0, false
	}
	if src, ok := d.edgeSrc[k]; ok {
		if d.delimit&decimateDelimitSeam != 0 && int(src) < len(m.Seams) && m.Seams[src] {
			return 0, false
		}
		if d.delimit&decimateDelimitSharp != 0 && int(src) < len(m.SharpEdges) && m.SharpEdges[src] {
			return 0, false
		}
	}
	if d.delimit&decimateDelimitUV != 0 {
		for _, uv := range m.UVs {
			for _, v := range k {
				if uv.Data[cornerOf(a, v)] != uv.Data[cornerOf(b, v)] {
					return 0, false
				}
			}
		}
	}
	return angleBetween(a.normal, b.normal), true
}

// loopDir says whether loop runs along edge k from k[0] to k[1].
func loopDir(loop []int32, k [2]int32) bool {
	for i, v := range loop {
		if v == k[0] {
			return loop[(i+1)%len(loop)] == k[1]
		}
	}
	return false
}

// cornerOf is the source corner of face f at vertex v.
func cornerOf(f *dissolveFace, v int32) int32 {
	for i, u := range f.verts {
		if u == v {
			return f.corners[i]
		}
	}
	return -1
}

// angleBetween is the angle between unit vectors a and b.
func angleBetween(a, b vec3) float64 { return math.Acos(min(max(dot3(a, b), -1), 1)) }

// dissolveEdges joins the faces around the edges whose angle is below the limit, in order of angle, queued in the mesh's edge order.
func (d *dissolver) dissolveEdges(edges [][2]int32) {
	q := newAngleQueue()
	for _, e := range edges {
		k := blend.EdgeKey(e[0], e[1])
		if _, queued := q.items[k]; queued {
			continue
		}
		if a, ok := d.edgeAngle(k); ok {
			q.push(k, a)
		}
	}
	for {
		k, ok := q.below(d.limit)
		if !ok {
			return
		}
		if _, ok := d.edgeAngle(k); !ok {
			continue
		}
		fs := d.edgeFaces[k]
		shared, ok := d.join(fs[0], fs[1])
		if !ok {
			continue
		}
		for _, s := range shared {
			q.set(s, 0, false)
		}
		f := &d.faces[fs[0]]
		for i := range f.verts {
			e := blend.EdgeKey(f.verts[i], f.verts[(i+1)%len(f.verts)])
			a, ok := d.edgeAngle(e)
			q.set(e, a, ok)
		}
	}
}

// join merges face g into face f across the edges they share, which must run in one chain, and returns those edges.
func (d *dissolver) join(fi, gi int32) ([][2]int32, bool) {
	f, g := &d.faces[fi], &d.faces[gi]
	inG := map[[2]int32]bool{}
	for i := range g.verts {
		inG[blend.EdgeKey(g.verts[i], g.verts[(i+1)%len(g.verts)])] = true
	}
	n := len(f.verts)
	shared := make([]bool, n)
	var keys [][2]int32
	for i := range n {
		k := blend.EdgeKey(f.verts[i], f.verts[(i+1)%n])
		if inG[k] {
			shared[i] = true
			keys = append(keys, k)
		}
	}
	start := -1
	for i := range n {
		if !shared[i] && shared[(i+n-1)%n] {
			if start >= 0 {
				return nil, false
			}
			start = i
		}
	}
	if start < 0 {
		return nil, false
	}
	// f's corners from the end of the shared chain round to its start, then g's corners after the chain.
	var verts, corners []int32
	i := start
	for !shared[i] {
		verts, corners = append(verts, f.verts[i]), append(corners, f.corners[i])
		i = (i + 1) % n
	}
	verts, corners = append(verts, f.verts[i]), append(corners, f.corners[i])
	m := len(g.verts)
	j := 0
	for g.verts[j] != verts[len(verts)-1] {
		j++
	}
	for j = (j + 1) % m; g.verts[j] != verts[0]; j = (j + 1) % m {
		verts, corners = append(verts, g.verts[j]), append(corners, g.corners[j])
	}
	seen := map[int32]bool{}
	for _, v := range verts {
		if seen[v] {
			return nil, false
		}
		seen[v] = true
	}
	for _, k := range keys {
		delete(d.edgeFaces, k)
	}
	for j := range g.verts {
		k := blend.EdgeKey(g.verts[j], g.verts[(j+1)%m])
		if fs, ok := d.edgeFaces[k]; ok {
			for x := range fs {
				if fs[x] == gi {
					fs[x] = fi
				}
			}
		}
	}
	f.verts, f.corners = verts, corners
	f.normal = faceNormal(d.m.Positions, verts)
	g.alive = false
	return keys, true
}

// vertEdges are the edges at each vertex, in the order of their source edges, so which edge a dissolved vertex's joined edge takes its source from never depends on Go's map iteration.
func (d *dissolver) vertEdges() map[int32][][2]int32 {
	keys := slices.Collect(maps.Keys(d.edgeFaces))
	slices.SortFunc(keys, func(x, y [2]int32) int {
		sx, okx := d.edgeSrc[x]
		sy, oky := d.edgeSrc[y]
		if okx != oky {
			if okx {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(sx, sy); c != 0 {
			return c
		}
		return cmpKey(x, y)
	})
	out := map[int32][][2]int32{}
	for _, k := range keys {
		out[k[0]] = append(out[k[0]], k)
		out[k[1]] = append(out[k[1]], k)
	}
	return out
}

// vertAngle is how far the two edges at v bend from a straight line, scaled by the angle between the two faces around them over a right angle when the edge step could have joined those faces but for their angle, and whether v is on exactly two edges; with All Boundaries every such vertex measures zero. Blender 5.2's meshes measure vertices this way.
func (d *dissolver) vertAngle(v int32, ve map[int32][][2]int32) (float64, bool) {
	es := ve[v]
	if len(es) != 2 {
		return 0, false
	}
	if d.all {
		return 0, true
	}
	p := f64(d.m.Positions[v])
	a, b := f64(d.m.Positions[other(es[0], v)]), f64(d.m.Positions[other(es[1], v)])
	u, w := sub3(p, a), sub3(b, p)
	if len3(u) == 0 || len3(w) == 0 {
		return 0, true
	}
	bend := angleBetween(norm3(u), norm3(w))
	f0, f1 := d.edgeFaces[es[0]], d.edgeFaces[es[1]]
	if len(f0) == 2 && len(f1) == 2 && (f0[0] == f1[0] && f0[1] == f1[1] || f0[0] == f1[1] && f0[1] == f1[0]) {
		a0, ok0 := d.edgeAngle(es[0])
		_, ok1 := d.edgeAngle(es[1])
		if ok0 && ok1 {
			bend *= a0 / (math.Pi / 2)
		}
	}
	return bend, true
}

// flipsCorner says whether removing v from face f turns the corner of f at u, a vertex on more than two edges, from convex to reflex or back, as Blender 5.2 never dissolves such a vertex.
func (d *dissolver) flipsCorner(f *dissolveFace, v, u int32) bool {
	after := make([]int32, 0, len(f.verts)-1)
	for _, x := range f.verts {
		if x != v {
			after = append(after, x)
		}
	}
	t0 := d.cornerTurn(f.verts, u, f.normal)
	t1 := d.cornerTurn(after, u, faceNormal(d.m.Positions, after))
	return t0 > planarFlipEps && t1 < -planarFlipEps || t0 < -planarFlipEps && t1 > planarFlipEps
}

// planarFlipEps is the sine of a corner's turn below which flipsCorner takes it as straight.
const planarFlipEps = 1e-4

// cornerTurn is the sine of the turn loop takes at u, positive when it turns about n as a convex corner does.
func (d *dissolver) cornerTurn(loop []int32, u int32, n vec3) float64 {
	k := len(loop)
	for i, x := range loop {
		if x == u {
			p := f64(d.m.Positions[u])
			a, b := f64(d.m.Positions[loop[(i+k-1)%k]]), f64(d.m.Positions[loop[(i+1)%k]])
			return dot3(cross3(norm3(sub3(p, a)), norm3(sub3(b, p))), n)
		}
	}
	return 0
}

func other(k [2]int32, v int32) int32 {
	if k[0] == v {
		return k[1]
	}
	return k[0]
}

// dissolveVerts removes the vertices on two edges whose angle is below the limit, in order of angle, queued in vertex order, joining each one's edges into one, unless a face around one is a triangle or the corner of a neighbour on more than two edges would turn from convex to reflex or back.
func (d *dissolver) dissolveVerts() bool {
	ve := d.vertEdges()
	q := newAngleQueue()
	for v := range int32(len(d.m.Positions)) {
		if a, ok := d.vertAngle(v, ve); ok {
			q.push([2]int32{v, v}, a)
		}
	}
	for {
		k, ok := q.below(d.limit)
		if !ok {
			return true
		}
		v := k[0]
		es := ve[v]
		a, b := other(es[0], v), other(es[1], v)
		nk := blend.EdgeKey(a, b)
		var fs []int32
		for _, e := range es {
			for _, f := range d.edgeFaces[e] {
				if !containsInt32(fs, f) {
					fs = append(fs, f)
				}
			}
		}
		small := false
		for _, f := range fs {
			small = small || len(d.faces[f].verts) <= 3
		}
		if small {
			// Blender goes on dissolving the corners of a triangle with All Boundaries, leaving faces of fewer corners.
			if d.all {
				return false
			}
			continue
		}
		if _, exists := d.edgeFaces[nk]; exists {
			continue
		}
		flip := false
		for _, f := range fs {
			for _, u := range [2]int32{a, b} {
				flip = flip || !d.all && len(ve[u]) > 2 && slices.Contains(d.faces[f].verts, u) && d.flipsCorner(&d.faces[f], v, u)
			}
		}
		if flip {
			continue
		}
		for _, f := range fs {
			df := &d.faces[f]
			for i, u := range df.verts {
				if u == v {
					df.verts = append(df.verts[:i:i], df.verts[i+1:]...)
					df.corners = append(df.corners[:i:i], df.corners[i+1:]...)
					break
				}
			}
		}
		src := d.edgeSrc[es[0]]
		for _, e := range es {
			delete(d.edgeFaces, e)
		}
		d.edgeFaces[nk] = fs
		d.edgeSrc[nk] = src
		d.edgeOrder = append(d.edgeOrder, nk)
		delete(ve, v)
		for _, u := range [2]int32{a, b} {
			kept := ve[u][:0:0]
			for _, e := range ve[u] {
				if e != es[0] && e != es[1] {
					kept = append(kept, e)
				}
			}
			ve[u] = append(kept, nk)
		}
		// The faces' normals are taken again, and with them the angles of the vertices on them.
		for _, f := range fs {
			d.faces[f].normal = faceNormal(d.m.Positions, d.faces[f].verts)
		}
		for _, f := range fs {
			for _, u := range d.faces[f].verts {
				ang, ok := d.vertAngle(u, ve)
				q.set([2]int32{u, u}, ang, ok)
			}
		}
		for _, u := range [2]int32{a, b} {
			ang, ok := d.vertAngle(u, ve)
			q.set([2]int32{u, u}, ang, ok)
		}
	}
}

func containsInt32(s []int32, x int32) bool {
	for _, y := range s {
		if y == x {
			return true
		}
	}
	return false
}

// mesh is the dissolved mesh: the vertices still on a face or edge and the loose ones, in their order, the faces left in theirs, and the edges left in the mesh's order before those joined from two.
func (d *dissolver) mesh(edges [][2]int32) *blend.Mesh {
	m := d.m
	used := make([]bool, len(m.Positions))
	wasUsed := make([]bool, len(m.Positions))
	for _, e := range edges {
		wasUsed[e[0]], wasUsed[e[1]] = true, true
	}
	for _, v := range m.CornerVerts {
		wasUsed[v] = true
	}
	for k := range d.edgeFaces {
		used[k[0]], used[k[1]] = true, true
	}
	remap := make([]int32, len(m.Positions))
	var verts []int32
	for v := range m.Positions {
		remap[v] = -1
		if used[v] || !wasUsed[v] {
			remap[v] = int32(len(verts))
			verts = append(verts, int32(v))
		}
	}
	out := blend.Derived{Verts: verts, FaceOffsets: []int32{0}}
	for _, f := range d.faces {
		if !f.alive {
			continue
		}
		for i, v := range f.verts {
			out.CornerVerts = append(out.CornerVerts, remap[v])
			out.CornerSource = append(out.CornerSource, f.corners[i])
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.FaceSource = append(out.FaceSource, f.src)
	}
	seen := map[[2]int32]bool{}
	addEdge := func(e [2]int32) {
		k := blend.EdgeKey(e[0], e[1])
		if _, alive := d.edgeFaces[k]; !alive || seen[k] {
			return
		}
		seen[k] = true
		out.Edges = append(out.Edges, [2]int32{remap[e[0]], remap[e[1]]})
		out.EdgeSource = append(out.EdgeSource, d.edgeSrc[k])
	}
	for _, e := range edges {
		addEdge(e)
	}
	for _, k := range d.edgeOrder {
		addEdge(k)
	}
	return m.Derive(out)
}
