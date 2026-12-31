package cadcore

// edgeListLen is how many edges of one lower vertex an edgeIndex keeps in a list before the rest go into a map, so the hub of a fan of thousands of triangles costs no more than any other vertex.
const edgeListLen = 32

// edgeIndex numbers the undirected edges of a mesh from 0 in the order they are added. It finds an edge in the short list of those that share its lower vertex, which takes a fraction of the time and memory of a map of EdgeKeys on meshes of millions of triangles.
type edgeIndex struct {
	// first[a] is 1 + the edge last added with lower vertex a, and next the one before it in that list.
	first, next, high []int32
	degree            []uint8
	far               map[EdgeKey]int32
}

// newEdgeIndex returns an index for edges between vertices below verts, with room for about edges of them.
func newEdgeIndex(verts, edges int) *edgeIndex {
	return &edgeIndex{first: make([]int32, verts), degree: make([]uint8, verts), next: make([]int32, 0, edges), high: make([]int32, 0, edges)}
}

// find returns the number of edge (a, b), or -1.
func (x *edgeIndex) find(a, b int) int {
	if a > b {
		a, b = b, a
	}
	for e := x.first[a]; e != 0; e = x.next[e-1] {
		if x.high[e-1] == int32(b) {
			return int(e - 1)
		}
	}
	if x.degree[a] == edgeListLen {
		if e, ok := x.far[EdgeKey{a, b}]; ok {
			return int(e)
		}
	}
	return -1
}

// add returns the number of edge (a, b), which it gives one when it is new.
func (x *edgeIndex) add(a, b int) int {
	if e := x.find(a, b); e >= 0 {
		return e
	}
	if a > b {
		a, b = b, a
	}
	e := int32(len(x.high))
	x.high = append(x.high, int32(b))
	if x.degree[a] == edgeListLen {
		if x.far == nil {
			x.far = make(map[EdgeKey]int32)
		}
		x.far[EdgeKey{a, b}] = e
		x.next = append(x.next, 0)
		return int(e)
	}
	x.degree[a]++
	x.next = append(x.next, x.first[a])
	x.first[a] = e + 1
	return int(e)
}

// len returns how many edges there are.
func (x *edgeIndex) len() int { return len(x.high) }

// triEdges returns the edges of tris, whose vertices are below verts, and the numbers of each triangle's three.
func triEdges(tris []csgTri, verts int) (*edgeIndex, [][3]int32) {
	x := newEdgeIndex(verts, len(tris)*3/2+16)
	ids := make([][3]int32, len(tris))
	for i := range tris {
		v := &tris[i].V
		ids[i] = [3]int32{int32(x.add(v[0], v[1])), int32(x.add(v[1], v[2])), int32(x.add(v[2], v[0]))}
	}
	return x, ids
}
