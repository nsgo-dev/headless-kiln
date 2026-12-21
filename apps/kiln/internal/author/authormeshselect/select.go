// Package authormeshselect resolves the edges and vertices a command names on a mesh: edges files, vertex files and vertex groups, matched on the mesh with vertices sharing a position welded into one node.
package authormeshselect

import (
	"bufio"
	"bytes"
	"cmp"
	"container/heap"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// GroupThreshold is the vertex group weight from which a vertex belongs to a group.
const GroupThreshold = sceneuvlscm.UVSeamGroupThreshold

// Edge is one entry of an edges file: two vertex indices of a part, or two positions in the mesh's space in metres.
type Edge = sceneuvlscm.UVSeamEdge

// EdgeList is the edges of one edges file.
type EdgeList = sceneuvlscm.UVSeamEdgeList

// Vertex is one entry of a vertices file: a vertex index of a part, or a position in the mesh's space in metres.
type Vertex struct {
	ByPos bool
	Index int
	Pos   [3]float64
}

// VertexList is the vertices of one vertices file.
type VertexList struct {
	File     string
	Vertices []Vertex
}

// ReadEdges reads and parses an edges file, in the format sceneuvlscm.ParseUVSeamEdges reads.
func ReadEdges(file string, read func(string) ([]byte, error)) (EdgeList, error) {
	data, err := read(file)
	if err != nil {
		return EdgeList{}, err
	}
	edges, err := sceneuvlscm.ParseUVSeamEdges(data)
	if err != nil {
		return EdgeList{}, fmt.Errorf("edges file %s: %w", file, err)
	}
	return EdgeList{File: file, Edges: edges}, nil
}

// ReadVertices reads and parses a vertices file.
func ReadVertices(file string, read func(string) ([]byte, error)) (VertexList, error) {
	data, err := read(file)
	if err != nil {
		return VertexList{}, err
	}
	verts, err := ParseVertices(data)
	if err != nil {
		return VertexList{}, fmt.Errorf("vertices file %s: %w", file, err)
	}
	return VertexList{File: file, Vertices: verts}, nil
}

// ParseVertices reads a vertices file: JSON, an array or an object with a "vertices" array, each vertex an index i or a position [x, y, z]; or text, one vertex per line as "i" or "x y z" separated by spaces or commas, with # starting a comment.
func ParseVertices(data []byte) ([]Vertex, error) {
	trimmed := bytes.TrimSpace(data)
	var out []Vertex
	if len(trimmed) > 0 && (trimmed[0] == '[' || trimmed[0] == '{') {
		var raw []json.RawMessage
		if trimmed[0] == '{' {
			var doc struct {
				Vertices []json.RawMessage `json:"vertices"`
			}
			if err := json.Unmarshal(trimmed, &doc); err != nil {
				return nil, err
			}
			raw = doc.Vertices
		} else if err := json.Unmarshal(trimmed, &raw); err != nil {
			return nil, err
		}
		for i, r := range raw {
			var f float64
			if json.Unmarshal(r, &f) == nil {
				idx, err := vertexIndex(f)
				if err != nil {
					return nil, fmt.Errorf("vertex %d: %w", i+1, err)
				}
				out = append(out, Vertex{Index: idx})
				continue
			}
			var p []float64
			if err := json.Unmarshal(r, &p); err != nil || len(p) != 3 {
				return nil, fmt.Errorf("vertex %d: want an index or an [x, y, z] position", i+1)
			}
			v, err := positionVertex(p)
			if err != nil {
				return nil, fmt.Errorf("vertex %d: %w", i+1, err)
			}
			out = append(out, v)
		}
	} else {
		sc := bufio.NewScanner(bytes.NewReader(trimmed))
		line := 0
		for sc.Scan() {
			line++
			text, _, _ := strings.Cut(sc.Text(), "#")
			fields := strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
			if len(fields) == 0 {
				continue
			}
			vals := make([]float64, len(fields))
			for i, f := range fields {
				v, err := strconv.ParseFloat(f, 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: %q is not a number", line, f)
				}
				vals[i] = v
			}
			switch len(vals) {
			case 1:
				idx, err := vertexIndex(vals[0])
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
				out = append(out, Vertex{Index: idx})
			case 3:
				v, err := positionVertex(vals)
				if err != nil {
					return nil, fmt.Errorf("line %d: %w", line, err)
				}
				out = append(out, v)
			default:
				return nil, fmt.Errorf("line %d: want 1 vertex index or 3 coordinates, got %d numbers", line, len(vals))
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no vertices")
	}
	return out, nil
}

func vertexIndex(f float64) (int, error) {
	if math.IsNaN(f) || f < 0 || f != math.Trunc(f) || f > math.MaxInt32 {
		return 0, fmt.Errorf("vertex index %v must be a whole number >= 0", f)
	}
	return int(f), nil
}

func positionVertex(p []float64) (Vertex, error) {
	for _, c := range p {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return Vertex{}, errors.New("positions must be finite")
		}
	}
	return Vertex{ByPos: true, Pos: [3]float64{p[0], p[1], p[2]}}, nil
}

// Graph is the edge graph of a triangle mesh whose vertices sharing a position are one node, as authormeshchair.BuildPositionIDs welds them.
type Graph struct {
	// Node is each vertex's node.
	Node []uint32
	// Pos is each node's position.
	Pos [][3]float64
	adj [][]uint32
	tol float64
}

// NewGraph builds the graph of the triangles tris over positions, with node the node of each vertex.
func NewGraph(positions []math3d.Vec3, tris [][3]uint32, node []uint32) *Graph {
	n := 0
	for _, id := range node {
		n = max(n, int(id)+1)
	}
	g := &Graph{Node: node, Pos: make([][3]float64, n), adj: make([][]uint32, n)}
	seen := make([]bool, n)
	for v, id := range node {
		if !seen[id] {
			p := positions[v]
			g.Pos[id] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			seen[id] = true
		}
	}
	edges := make(map[[2]uint32]bool)
	for _, t := range tris {
		for k := range 3 {
			a, b := node[t[k]], node[t[(k+1)%3]]
			if a != b {
				edges[[2]uint32{min(a, b), max(a, b)}] = true
			}
		}
	}
	keys := make([][2]uint32, 0, len(edges))
	for e := range edges {
		keys = append(keys, e)
	}
	slices.SortFunc(keys, func(a, b [2]uint32) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	for _, e := range keys {
		g.adj[e[0]] = append(g.adj[e[0]], e[1])
		g.adj[e[1]] = append(g.adj[e[1]], e[0])
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range g.Pos {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	diag := 0.0
	if n > 0 {
		diag = math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	}
	// A listed position may lie 0.1% of the mesh's diagonal, at least 0.1 mm, from the vertex it names.
	g.tol = max(diag*1e-3, 1e-4)
	return g
}

// Key is the undirected edge between nodes a and b, lower node first.
func Key(a, b uint32) [2]uint32 {
	return [2]uint32{min(a, b), max(a, b)}
}

// Neighbors is the nodes sharing an edge with node a, in ascending order.
func (g *Graph) Neighbors(a uint32) []uint32 {
	return g.adj[a]
}

// partNodes is, per part starting at starts (one part at 0 when starts is empty), the node of that part's vertex index, or -1 where the part has fewer vertices.
func (g *Graph) partNodes(index int, starts []int) []int {
	if len(starts) == 0 {
		starts = []int{0}
	}
	out := make([]int, len(starts))
	for pi, s := range starts {
		end := len(g.Node)
		if pi+1 < len(starts) {
			end = starts[pi+1]
		}
		out[pi] = -1
		if i := s + index; i < end {
			out[pi] = int(g.Node[i])
		}
	}
	return out
}

// MatchEdges returns the edges the entries name, each entry's two ends joined by the shortest chain of mesh edges, and per entry whether it found an edge. Index entries apply to every part starting at starts.
func (g *Graph) MatchEdges(entries []Edge, starts []int) (map[[2]uint32]bool, []bool) {
	out := make(map[[2]uint32]bool)
	found := make([]bool, len(entries))
	for ei, e := range entries {
		var pairs [][2]uint32
		if e.ByPos {
			if a, b := g.nearest(e.Pos[0]), g.nearest(e.Pos[1]); a >= 0 && b >= 0 {
				pairs = append(pairs, [2]uint32{uint32(a), uint32(b)})
			}
		} else {
			a, b := g.partNodes(e.Index[0], starts), g.partNodes(e.Index[1], starts)
			for i := range a {
				if a[i] >= 0 && b[i] >= 0 {
					pairs = append(pairs, [2]uint32{uint32(a[i]), uint32(b[i])})
				}
			}
		}
		for _, p := range pairs {
			path := g.ShortestPath(p[0], p[1])
			for k := 0; k+1 < len(path); k++ {
				out[Key(path[k], path[k+1])] = true
			}
			if len(path) > 1 {
				found[ei] = true
			}
		}
	}
	return out, found
}

// MatchVertices returns the nodes the entries name and per entry whether it found one. Index entries apply to every part starting at starts.
func (g *Graph) MatchVertices(entries []Vertex, starts []int) (map[uint32]bool, []bool) {
	out := make(map[uint32]bool)
	found := make([]bool, len(entries))
	for i, v := range entries {
		nodes := []int{g.nearest(v.Pos)}
		if !v.ByPos {
			nodes = g.partNodes(v.Index, starts)
		}
		for _, n := range nodes {
			if n >= 0 {
				out[uint32(n)] = true
				found[i] = true
			}
		}
	}
	return out, found
}

// GroupNodes is the nodes of which some vertex has a weight of at least GroupThreshold; weights holds one weight per vertex.
func (g *Graph) GroupNodes(weights []float64) map[uint32]bool {
	out := make(map[uint32]bool)
	for v, w := range weights {
		if v < len(g.Node) && w >= GroupThreshold {
			out[g.Node[v]] = true
		}
	}
	return out
}

// GroupEdges is the mesh edges with both ends in nodes.
func (g *Graph) GroupEdges(nodes map[uint32]bool) map[[2]uint32]bool {
	out := make(map[[2]uint32]bool)
	for a, nbs := range g.adj {
		if !nodes[uint32(a)] {
			continue
		}
		for _, b := range nbs {
			if uint32(a) < b && nodes[b] {
				out[[2]uint32{uint32(a), b}] = true
			}
		}
	}
	return out
}

// nearest is the lowest-numbered node closest to p within the graph's tolerance, or -1.
func (g *Graph) nearest(p [3]float64) int {
	best, bestD := -1, g.tol*g.tol
	for i, q := range g.Pos {
		dx, dy, dz := q[0]-p[0], q[1]-p[1], q[2]-p[2]
		if d := dx*dx + dy*dy + dz*dz; d <= bestD && (best < 0 || d < bestD) {
			best, bestD = i, d
		}
	}
	return best
}

func (g *Graph) dist(a, b uint32) float64 {
	p, q := g.Pos[a], g.Pos[b]
	return math.Sqrt((p[0]-q[0])*(p[0]-q[0]) + (p[1]-q[1])*(p[1]-q[1]) + (p[2]-q[2])*(p[2]-q[2]))
}

// ShortestPath is the shortest chain of mesh edges from a to b by length, ties going to lower nodes, or nil when b cannot be reached or equals a.
func (g *Graph) ShortestPath(a, b uint32) []uint32 {
	if a == b || int(a) >= len(g.Pos) || int(b) >= len(g.Pos) {
		return nil
	}
	dist := make([]float64, len(g.Pos))
	prev := make([]int, len(g.Pos))
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[a] = 0
	pq := &nodeQueue{{v: a}}
	for pq.Len() > 0 {
		cur := heap.Pop(pq).(nodeItem)
		if cur.d > dist[cur.v] {
			continue
		}
		if cur.v == b {
			break
		}
		for _, nb := range g.adj[cur.v] {
			nd := cur.d + g.dist(cur.v, nb)
			if nd < dist[nb] || (nd == dist[nb] && int(cur.v) < prev[nb]) {
				dist[nb], prev[nb] = nd, int(cur.v)
				heap.Push(pq, nodeItem{v: nb, d: nd})
			}
		}
	}
	if prev[b] < 0 {
		return nil
	}
	var path []uint32
	for v := int(b); v >= 0; v = prev[v] {
		path = append(path, uint32(v))
		if uint32(v) == a {
			break
		}
	}
	slices.Reverse(path)
	return path
}

type nodeItem struct {
	v uint32
	d float64
}

type nodeQueue []nodeItem

func (q nodeQueue) Len() int { return len(q) }
func (q nodeQueue) Less(i, j int) bool {
	if q[i].d != q[j].d {
		return q[i].d < q[j].d
	}
	return q[i].v < q[j].v
}
func (q nodeQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *nodeQueue) Push(x any)   { *q = append(*q, x.(nodeItem)) }
func (q *nodeQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// Tally collects, over every mesh a selection is matched on, which vertex groups some mesh had and which file entries found their edges or vertices, so a mistyped entry is reported rather than silently dropped.
type Tally struct {
	groups      []string
	groupFound  []bool
	edgeLists   []EdgeList
	edgeFound   [][]bool
	vertexLists []VertexList
	vertexFound [][]bool
}

// NewTally starts a tally for the named groups, edges files and vertices files.
func NewTally(groups []string, edges []EdgeList, verts []VertexList) *Tally {
	t := &Tally{groups: groups, groupFound: make([]bool, len(groups)), edgeLists: edges, vertexLists: verts}
	for _, l := range edges {
		t.edgeFound = append(t.edgeFound, make([]bool, len(l.Edges)))
	}
	for _, l := range verts {
		t.vertexFound = append(t.vertexFound, make([]bool, len(l.Vertices)))
	}
	return t
}

// Group records that some mesh has group i.
func (t *Tally) Group(i int) {
	t.groupFound[i] = true
}

// Edges records which entries of edges file i found an edge.
func (t *Tally) Edges(i int, found []bool) {
	for j, ok := range found {
		t.edgeFound[i][j] = t.edgeFound[i][j] || ok
	}
}

// Vertices records which entries of vertices file i found a vertex.
func (t *Tally) Vertices(i int, found []bool) {
	for j, ok := range found {
		t.vertexFound[i][j] = t.vertexFound[i][j] || ok
	}
}

// Err reports the first group no mesh had and the first file entry that matched nothing.
func (t *Tally) Err() error {
	for i, ok := range t.groupFound {
		if !ok {
			return fmt.Errorf("no part has vertex group %q (want a joint name, joint:<name>, color:r|g|b|a or a _CUSTOM vertex attribute)", t.groups[i])
		}
	}
	for i, l := range t.edgeLists {
		for j, ok := range t.edgeFound[i] {
			if !ok {
				return fmt.Errorf("edges file %s: edge %d matches no connected pair of vertices of a part", l.File, j+1)
			}
		}
	}
	for i, l := range t.vertexLists {
		for j, ok := range t.vertexFound[i] {
			if !ok {
				return fmt.Errorf("vertices file %s: vertex %d matches no vertex of a part", l.File, j+1)
			}
		}
	}
	return nil
}
