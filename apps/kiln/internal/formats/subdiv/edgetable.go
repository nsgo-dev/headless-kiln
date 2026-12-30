package subdiv

// edgeTable finds edges by their end vertices, in either order: an open-addressing hash table of edge indices, which takes a fraction of a Go map's time and memory on meshes of millions of edges.
type edgeTable struct {
	keys  []uint64
	edges []int32
	n     int
}

// newEdgeTable returns a table with room for n edges.
func newEdgeTable(n int) *edgeTable {
	size := 16
	for size < 2*n {
		size *= 2
	}
	return &edgeTable{keys: make([]uint64, size), edges: make([]int32, size)}
}

func (t *edgeTable) grow() {
	keys, edges := t.keys, t.edges
	t.keys, t.edges = make([]uint64, 2*len(keys)), make([]int32, 2*len(keys))
	for i, k := range keys {
		if k != 0 {
			s := t.slot(k)
			t.keys[s], t.edges[s] = k, edges[i]
		}
	}
}

// slot is where key k is, or would go.
func (t *edgeTable) slot(k uint64) int {
	mask := uint64(len(t.keys) - 1)
	h := k * 0x9E3779B97F4A7C15
	for i := (h ^ h>>32) & mask; ; i = (i + 1) & mask {
		if t.keys[i] == k || t.keys[i] == 0 {
			return int(i)
		}
	}
}

// add returns the edge between vertices a and b, which becomes edge next when the table lacks it; found tells whether it had it.
func (t *edgeTable) add(a, b, next int32) (edge int32, found bool) {
	if a > b {
		a, b = b, a
	}
	// Zero marks a free slot, so the first vertex is stored one up.
	k := (uint64(uint32(a))+1)<<32 | uint64(uint32(b))
	s := t.slot(k)
	if t.keys[s] == k {
		return t.edges[s], true
	}
	if 2*t.n >= len(t.keys) {
		t.grow()
		s = t.slot(k)
	}
	t.keys[s], t.edges[s] = k, next
	t.n++
	return next, false
}
