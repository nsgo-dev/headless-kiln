package sceneuvlscm

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// UVSeamAuto cuts sharp creases above the angle limit and automatically opens any closed or non-disk chart into a topological disk.
	UVSeamAuto scenecore.UVSeamMode = "auto"
	// UVSeamSharp cuts edges whose dihedral angle exceeds the angle limit.
	UVSeamSharp scenecore.UVSeamMode = "sharp"
	// UVSeamSymmetry cuts along the X=0 symmetry plane and front/back silhouette.
	UVSeamSymmetry scenecore.UVSeamMode = "symmetry"
)

// UVRectifyReport summarizes what RectifyBuiltUVs modified.
type UVRectifyReport struct {
	Parts     int `json:"parts"`
	Islands   int `json:"islands"`
	Rectified int `json:"rectified"`
}

// lscmChart holds one connected chart with its vertices split along seam edges.
type LscmChart struct {
	Tris       []int          `json:"-" yaml:"-" xml:"-"` // global triangle indices belonging to this chart
	VertPos    [][3]float64   `json:"-" yaml:"-" xml:"-"` // 3D world position per split chart vertex
	vertWelded []int          // welded mesh vertex ID per split chart vertex
	LocalTri   [][3]int       `json:"-" yaml:"-" xml:"-"` // per-chart triangle vertex indices into vertPos (same order as tris)
	SplitEdges map[[2]int]int `json:"-" yaml:"-" xml:"-"` // undirected split edge -> incident triangle count in this chart
}

// buildWeldedPositions builds the per-welded-vertex 3D position slice from pos and tri.
func BuildWeldedPositions(m render3d.Mesh, pos [][3]float64, tri [][3]int) [][3]float64 {
	indexed := len(m.Indices) >= 3
	maxID := -1
	for _, t := range tri {
		for k := range 3 {
			if t[k] > maxID {
				maxID = t[k]
			}
		}
	}
	if maxID < 0 {
		return nil
	}
	wpos := make([][3]float64, maxID+1)
	seen := make([]bool, maxID+1)
	for ti, t := range tri {
		for k := range 3 {
			wid := t[k]
			if seen[wid] {
				continue
			}
			vi := ti*3 + k
			if indexed {
				vi = int(m.Indices[vi])
			}
			if vi < len(pos) {
				wpos[wid] = pos[vi]
				seen[wid] = true
			}
		}
	}
	return wpos
}

// CutMeshAlongSeams marks seam edges according to seamMode, partitions the mesh into connected charts across non-seam edges, splits vertices along seams, and opens closed or non-disk charts into topological disks. An empty seamMode is auto.
func CutMeshAlongSeams(
	wpos [][3]float64,
	tri [][3]int,
	normals [][3]float64,
	areas []float64,
	edges map[[2]int][]int,
	angleLimitDeg float64,
	seamMode scenecore.UVSeamMode,
) []LscmChart {
	if seamMode == "" {
		seamMode = UVSeamAuto
	}
	return CutMeshAlongSeamSet(wpos, tri, normals, areas, edges, angleLimitDeg, seamMode, nil)
}

// CutMeshAlongSeamSet is CutMeshAlongSeams that also cuts the welded edges in extra, as MarkUVSeams returns them; an empty seamMode cuts no edges by angle, only extra and the cuts that open charts into disks.
func CutMeshAlongSeamSet(
	wpos [][3]float64,
	tri [][3]int,
	normals [][3]float64,
	areas []float64,
	edges map[[2]int][]int,
	angleLimitDeg float64,
	seamMode scenecore.UVSeamMode,
	extra map[[2]int]bool,
) []LscmChart {
	triCount := len(tri)
	if triCount == 0 {
		return nil
	}

	seamEdges := make(map[[2]int]bool, len(extra))
	for e, cut := range extra {
		if cut {
			seamEdges[e] = true
		}
	}

	// Iterate in deterministic triangle/edge order.
	seenEdge := make(map[[2]int]bool, len(edges))
	switch seamMode {
	case "":
	case UVSeamSymmetry:
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, p := range wpos {
			for a := range 3 {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
		diag := scenesculpt.Norm3(scenecore3.Sub3(hi, lo))
		tol := max(diag*1e-3, 1e-4)
		planeX := (lo[0] + hi[0]) * 0.5
		if lo[0] <= 0 && hi[0] >= 0 {
			planeX = 0.0
		}
		cent := make([][3]float64, triCount)
		for t := range triCount {
			a, b, c := wpos[tri[t][0]], wpos[tri[t][1]], wpos[tri[t][2]]
			cent[t] = [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		}
		for t := range triCount {
			for k := range 3 {
				a, b := tri[t][k], tri[t][(k+1)%3]
				e := [2]int{min(a, b), max(a, b)}
				if seenEdge[e] {
					continue
				}
				seenEdge[e] = true
				inc := edges[e]
				if len(inc) != 2 {
					continue
				}
				t0, t1 := inc[0], inc[1]
				pa, pb := wpos[e[0]], wpos[e[1]]
				onSymPlane := (math.Abs(pa[0]-planeX) <= tol && math.Abs(pb[0]-planeX) <= tol) ||
					(cent[t0][0]-planeX)*(cent[t1][0]-planeX) < 0
				onSilhouette := areas[t0] > 1e-18 && areas[t1] > 1e-18 &&
					normals[t0][2]*normals[t1][2] < 0 &&
					(math.Abs(normals[t0][2]) > 1e-3 || math.Abs(normals[t1][2]) > 1e-3)
				if onSymPlane || onSilhouette {
					seamEdges[e] = true
				}
			}
		}
	default: // UVSeamAuto or UVSeamSharp
		cosLimit := math.Cos(angleLimitDeg * math.Pi / 180.0)
		for t := range triCount {
			for k := range 3 {
				a, b := tri[t][k], tri[t][(k+1)%3]
				e := [2]int{min(a, b), max(a, b)}
				if seenEdge[e] {
					continue
				}
				seenEdge[e] = true
				inc := edges[e]
				if len(inc) != 2 {
					continue
				}
				t0, t1 := inc[0], inc[1]
				if areas[t0] > 1e-18 && areas[t1] > 1e-18 && sceneuvproject.UvDot3(normals[t0], normals[t1]) < cosLimit {
					seamEdges[e] = true
				}
			}
		}
	}

	// Partition triangles into connected components across non-seam manifold edges.
	visited := make([]bool, triCount)
	var rawCharts [][]int
	queue := make([]int, 0, triCount)
	for seed := range triCount {
		if visited[seed] {
			continue
		}
		visited[seed] = true
		tris := []int{seed}
		queue = append(queue[:0], seed)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for k := range 3 {
				a, b := tri[cur][k], tri[cur][(k+1)%3]
				e := [2]int{min(a, b), max(a, b)}
				if seamEdges[e] {
					continue
				}
				inc := edges[e]
				if len(inc) != 2 {
					continue
				}
				for _, nb := range inc {
					if nb != cur && !visited[nb] {
						visited[nb] = true
						tris = append(tris, nb)
						queue = append(queue, nb)
					}
				}
			}
		}
		slices.Sort(tris)
		rawCharts = append(rawCharts, tris)
	}

	charts := make([]LscmChart, 0, len(rawCharts))
	for _, tris := range rawCharts {
		ch := buildChartTopology(wpos, tri, tris, seamEdges)
		ch = ensureChartDisk(wpos, tri, ch, seamEdges)
		charts = append(charts, ch)
	}
	return charts
}

// buildChartTopology splits welded vertices of tris along seamEdges (and chart
// boundaries) by unioning triangle corners across shared non-seam interior edges.
func buildChartTopology(wpos [][3]float64, tri [][3]int, tris []int, seamEdges map[[2]int]bool) LscmChart {
	nt := len(tris)
	// Map welded edge -> local triangle indices within this chart.
	chartEdges := make(map[[2]int][]int, nt*3)
	for lt, gt := range tris {
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			chartEdges[e] = append(chartEdges[e], lt)
		}
	}

	// Union-Find over the 3*nt corners of this chart.
	nCorners := nt * 3
	parent := make([]int, nCorners)
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	// Merge corners across every non-seam interior manifold edge of this chart.
	for lt, gt := range tris {
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if seamEdges[e] {
				continue
			}
			inc := chartEdges[e]
			if len(inc) != 2 || inc[0] != lt {
				continue
			}
			ltOther := inc[1]
			gtOther := tris[ltOther]
			for _, wv := range [2]int{a, b} {
				c0 := -1
				for ck := range 3 {
					if tri[gt][ck] == wv {
						c0 = lt*3 + ck
						break
					}
				}
				c1 := -1
				for ck := range 3 {
					if tri[gtOther][ck] == wv {
						c1 = ltOther*3 + ck
						break
					}
				}
				if c0 >= 0 && c1 >= 0 {
					union(c0, c1)
				}
			}
		}
	}

	rootToVert := make(map[int]int, nCorners)
	var vertPos [][3]float64
	var vertWelded []int
	localTri := make([][3]int, nt)
	for lt, gt := range tris {
		for k := range 3 {
			r := find(lt*3 + k)
			vid, ok := rootToVert[r]
			if !ok {
				vid = len(vertPos)
				rootToVert[r] = vid
				wv := tri[gt][k]
				vertPos = append(vertPos, wpos[wv])
				vertWelded = append(vertWelded, wv)
			}
			localTri[lt][k] = vid
		}
	}

	splitEdges := make(map[[2]int]int, nt*3)
	for lt := range nt {
		for k := range 3 {
			a, b := localTri[lt][k], localTri[lt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			splitEdges[e]++
		}
	}

	return LscmChart{
		Tris:       tris,
		VertPos:    vertPos,
		vertWelded: vertWelded,
		LocalTri:   localTri,
		SplitEdges: splitEdges,
	}
}

// chartBoundaryLoops returns the connected components of boundary vertices in ch.
func chartBoundaryLoops(ch LscmChart) [][]int {
	adj := make(map[int][]int)
	for lt := range len(ch.LocalTri) {
		for k := range 3 {
			a, b := ch.LocalTri[lt][k], ch.LocalTri[lt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if ch.SplitEdges[e] == 1 {
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			}
		}
	}
	if len(adj) == 0 {
		return nil
	}
	bVerts := make([]int, 0, len(adj))
	for v := range adj {
		slices.Sort(adj[v])
		bVerts = append(bVerts, v)
	}
	slices.Sort(bVerts)

	visited := make(map[int]bool, len(bVerts))
	var loops [][]int
	queue := make([]int, 0, len(bVerts))
	for _, start := range bVerts {
		if visited[start] {
			continue
		}
		visited[start] = true
		loop := []int{start}
		queue = append(queue[:0], start)
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, nb := range adj[cur] {
				if !visited[nb] {
					visited[nb] = true
					loop = append(loop, nb)
					queue = append(queue, nb)
				}
			}
		}
		loops = append(loops, loop)
	}
	return loops
}

// ensureChartDisk opens closed (0-boundary), multi-boundary (cylinder/annulus),
// or higher-genus (torus) charts into topological disks by adding seam cuts.
func ensureChartDisk(wpos [][3]float64, tri [][3]int, ch LscmChart, seamEdges map[[2]int]bool) LscmChart {
	for iter := 0; iter < 16; iter++ {
		loops := chartBoundaryLoops(ch)
		vCount := len(ch.VertPos)
		eCount := len(ch.SplitEdges)
		fCount := len(ch.Tris)
		chi := vCount - eCount + fCount

		if len(loops) == 1 && chi == 1 {
			return ch
		}

		// Case 1: Closed surface (0 boundary edges, e.g. sphere or torus).
		// Cut along the geodesic shortest path between the two farthest vertices.
		if len(loops) == 0 {
			path := chartFarthestGeodesicPath(wpos, tri, ch, seamEdges)
			if len(path) < 2 {
				return ch
			}
			for i := 0; i+1 < len(path); i++ {
				a, b := path[i], path[i+1]
				seamEdges[[2]int{min(a, b), max(a, b)}] = true
			}
			ch = buildChartTopology(wpos, tri, ch.Tris, seamEdges)
			continue
		}

		// Case 2: Multiple boundary loops (e.g. cylinder/annulus).
		// Connect boundary loop 0 to the nearest other boundary loop via a shortest interior path.
		if len(loops) > 1 {
			path := chartConnectBoundaryLoops(wpos, tri, ch, loops, seamEdges)
			if len(path) < 2 {
				break
			}
			for i := 0; i+1 < len(path); i++ {
				a, b := path[i], path[i+1]
				seamEdges[[2]int{min(a, b), max(a, b)}] = true
			}
			ch = buildChartTopology(wpos, tri, ch.Tris, seamEdges)
			continue
		}

		// Case 3: Single boundary loop but chi < 1 (higher genus, e.g. torus with slit).
		// Cut along pruned non-dual-spanning-tree edges to open handles into a disk.
		if chi < 1 {
			cut := chartDualTreeCutEdges(tri, ch, loops[0], seamEdges)
			if len(cut) == 0 {
				return ch
			}
			for _, e := range cut {
				seamEdges[e] = true
			}
			ch = buildChartTopology(wpos, tri, ch.Tris, seamEdges)
			continue
		}
		return ch
	}
	return ch
}

type dijkNode struct {
	v    int
	dist float64
}

type dijkHeap []dijkNode

func (h dijkHeap) Len() int { return len(h) }

func (h dijkHeap) Less(i, j int) bool {
	if h[i].dist != h[j].dist {
		return h[i].dist < h[j].dist
	}
	return h[i].v < h[j].v
}

func (h dijkHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *dijkHeap) Push(x any) { *h = append(*h, x.(dijkNode)) }

func (h *dijkHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type AdjEdge struct {
	To   int `json:"-" yaml:"-" xml:"-"`
	Cost float64
}

// chartWeldedAdjacency builds the deterministic 3D edge-length adjacency graph
// over welded vertex IDs for interior non-seam edges of ch.
func chartWeldedAdjacency(wpos [][3]float64, tri [][3]int, ch LscmChart, seamEdges map[[2]int]bool) (map[int][]AdjEdge, []int) {
	adj := make(map[int][]AdjEdge, len(ch.VertPos))
	seen := make(map[[2]int]bool, len(ch.SplitEdges))
	for _, gt := range ch.Tris {
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if seen[e] || seamEdges[e] {
				continue
			}
			seen[e] = true
			cost := scenesculpt.Norm3(scenecore3.Sub3(wpos[a], wpos[b]))
			if cost < 1e-12 {
				cost = 1e-12
			}
			adj[a] = append(adj[a], AdjEdge{To: b, Cost: cost})
			adj[b] = append(adj[b], AdjEdge{To: a, Cost: cost})
		}
	}
	verts := make([]int, 0, len(adj))
	for v := range adj {
		slices.SortFunc(adj[v], func(x, y AdjEdge) int { return cmp.Compare(x.To, y.To) })
		verts = append(verts, v)
	}
	slices.Sort(verts)
	return adj, verts
}

func RunDijkstra(adj map[int][]AdjEdge, sources []int) (dist map[int]float64, prev map[int]int) {
	dist = make(map[int]float64, len(adj))
	prev = make(map[int]int, len(adj))
	var h dijkHeap
	for _, s := range sources {
		dist[s] = 0
		prev[s] = -1
		heap.Push(&h, dijkNode{v: s, dist: 0})
	}
	for len(h) > 0 {
		cur := heap.Pop(&h).(dijkNode)
		if cur.dist > dist[cur.v] {
			continue
		}
		for _, e := range adj[cur.v] {
			nd := cur.dist + e.Cost
			if old, ok := dist[e.To]; !ok || nd < old {
				dist[e.To] = nd
				prev[e.To] = cur.v
				heap.Push(&h, dijkNode{v: e.To, dist: nd})
			}
		}
	}
	return dist, prev
}

// chartFarthestGeodesicPath finds a 2-sweep geodesic diameter path on ch's welded vertices.
func chartFarthestGeodesicPath(wpos [][3]float64, tri [][3]int, ch LscmChart, seamEdges map[[2]int]bool) []int {
	adj, verts := chartWeldedAdjacency(wpos, tri, ch, seamEdges)
	if len(verts) < 2 {
		return nil
	}
	farthest := func(dist map[int]float64) int {
		bestV := verts[0]
		bestD := -1.0
		for _, v := range verts {
			if d, ok := dist[v]; ok && d > bestD {
				bestD = d
				bestV = v
			}
		}
		return bestV
	}
	d1, _ := RunDijkstra(adj, []int{verts[0]})
	vStart := farthest(d1)
	d2, prev := RunDijkstra(adj, []int{vStart})
	vEnd := farthest(d2)
	if vStart == vEnd {
		return nil
	}
	var path []int
	for cur := vEnd; cur >= 0; cur = prev[cur] {
		path = append(path, cur)
		if cur == vStart {
			break
		}
	}
	slices.Reverse(path)
	return path
}

// chartConnectBoundaryLoops finds a shortest welded-vertex path connecting
// boundary loop 0 to any other boundary loop.
func chartConnectBoundaryLoops(wpos [][3]float64, tri [][3]int, ch LscmChart, loops [][]int, seamEdges map[[2]int]bool) []int {
	adj, _ := chartWeldedAdjacency(wpos, tri, ch, seamEdges)
	if len(adj) == 0 || len(loops) < 2 {
		return nil
	}
	srcSet := make(map[int]bool, len(loops[0]))
	sources := make([]int, 0, len(loops[0]))
	for _, sv := range loops[0] {
		wv := ch.vertWelded[sv]
		if !srcSet[wv] {
			srcSet[wv] = true
			sources = append(sources, wv)
		}
	}
	slices.Sort(sources)

	targetSet := make(map[int]bool)
	for li := 1; li < len(loops); li++ {
		for _, sv := range loops[li] {
			wv := ch.vertWelded[sv]
			if !srcSet[wv] {
				targetSet[wv] = true
			}
		}
	}
	if len(targetSet) == 0 {
		return nil
	}

	dist, prev := RunDijkstra(adj, sources)
	bestTarget := -1
	bestDist := math.Inf(1)
	targets := make([]int, 0, len(targetSet))
	for tv := range targetSet {
		targets = append(targets, tv)
	}
	slices.Sort(targets)
	for _, tv := range targets {
		if d, ok := dist[tv]; ok && d < bestDist {
			bestDist = d
			bestTarget = tv
		}
	}
	if bestTarget < 0 {
		return nil
	}
	var path []int
	for cur := bestTarget; cur >= 0; cur = prev[cur] {
		path = append(path, cur)
		if srcSet[cur] {
			break
		}
	}
	slices.Reverse(path)
	return path
}

// chartDualTreeCutEdges builds a BFS spanning tree over ch's triangles and
// prunes degree-1 interior vertices from the complementary cut graph, returning
// the welded edges needed to reduce genus to 0.
func chartDualTreeCutEdges(tri [][3]int, ch LscmChart, boundaryLoop []int, seamEdges map[[2]int]bool) [][2]int {
	nt := len(ch.Tris)
	chartEdges := make(map[[2]int][]int, nt*3)
	for lt, gt := range ch.Tris {
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			chartEdges[e] = append(chartEdges[e], lt)
		}
	}

	inTreeEdge := make(map[[2]int]bool, nt)
	visTri := make([]bool, nt)
	visTri[0] = true
	queue := []int{0}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		gt := ch.Tris[cur]
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if seamEdges[e] {
				continue
			}
			inc := chartEdges[e]
			if len(inc) != 2 {
				continue
			}
			nb := inc[0]
			if nb == cur {
				nb = inc[1]
			}
			if !visTri[nb] {
				visTri[nb] = true
				inTreeEdge[e] = true
				queue = append(queue, nb)
			}
		}
	}

	boundaryWelded := make(map[int]bool, len(boundaryLoop))
	for _, sv := range boundaryLoop {
		boundaryWelded[ch.vertWelded[sv]] = true
	}

	// Collect all non-seam interior edges not in the dual spanning tree.
	cutSet := make(map[[2]int]bool)
	deg := make(map[int]int)
	vAdj := make(map[int][][2]int)
	for _, gt := range ch.Tris {
		for k := range 3 {
			a, b := tri[gt][k], tri[gt][(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if seamEdges[e] || inTreeEdge[e] || cutSet[e] {
				continue
			}
			if len(chartEdges[e]) != 2 {
				continue
			}
			cutSet[e] = true
			deg[e[0]]++
			deg[e[1]]++
			vAdj[e[0]] = append(vAdj[e[0]], e)
			vAdj[e[1]] = append(vAdj[e[1]], e)
		}
	}

	// Prune dead-end interior vertices (degree 1 and not on the boundary).
	var pruneQueue []int
	for v, d := range deg {
		if d == 1 && !boundaryWelded[v] {
			pruneQueue = append(pruneQueue, v)
		}
	}
	slices.Sort(pruneQueue)
	for len(pruneQueue) > 0 {
		v := pruneQueue[0]
		pruneQueue = pruneQueue[1:]
		if deg[v] != 1 || boundaryWelded[v] {
			continue
		}
		for _, e := range vAdj[v] {
			if !cutSet[e] {
				continue
			}
			delete(cutSet, e)
			deg[e[0]]--
			deg[e[1]]--
			other := e[0]
			if other == v {
				other = e[1]
			}
			if deg[other] == 1 && !boundaryWelded[other] {
				pruneQueue = append(pruneQueue, other)
			}
			break
		}
	}

	out := make([][2]int, 0, len(cutSet))
	for e := range cutSet {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b [2]int) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	return out
}

// pickFarthestPair returns the two vertices in candidates with maximum 3D distance.
func PickFarthestPair(pos [][3]float64, candidates []int) (int, int) {
	if len(candidates) < 2 {
		if len(candidates) == 1 {
			return candidates[0], candidates[0]
		}
		return 0, 0
	}
	distSq := func(a, b int) float64 {
		d := scenecore3.Sub3(pos[a], pos[b])
		return d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
	}
	if len(candidates) <= 512 {
		bestA, bestB := candidates[0], candidates[1]
		bestD := -1.0
		for i := 0; i < len(candidates); i++ {
			for j := i + 1; j < len(candidates); j++ {
				d := distSq(candidates[i], candidates[j])
				if d > bestD {
					bestD = d
					bestA, bestB = candidates[i], candidates[j]
				}
			}
		}
		return bestA, bestB
	}
	// Deterministic 2-sweep farthest-point heuristic for large boundaries.
	farthestFrom := func(src int) int {
		best := candidates[0]
		bestD := -1.0
		for _, v := range candidates {
			if d := distSq(src, v); d > bestD {
				bestD = d
				best = v
			}
		}
		return best
	}
	a := farthestFrom(candidates[0])
	b := farthestFrom(a)
	return a, b
}

// FallbackPlanarChartUV projects a degenerate chart onto its area-weighted average normal plane, with V up as the solver's layouts have it.
func FallbackPlanarChartUV(ch LscmChart, normals [][3]float64, areas []float64) [][2]float64 {
	var sumN [3]float64
	for _, gt := range ch.Tris {
		w := max(areas[gt], 1e-12)
		sumN = sceneuvproject.UvAdd3(sumN, sceneuvproject.UvScale3(normals[gt], w))
	}
	avgN := sceneuvproject.UvNorm3(sumN, [3]float64{0, 1, 0})
	uAxis, vAxis := sceneuvproject.ChartBasis(avgN)
	uvs := make([][2]float64, len(ch.VertPos))
	for i, p := range ch.VertPos {
		uvs[i] = [2]float64{sceneuvproject.UvDot3(p, uAxis), sceneuvproject.UvDot3(p, vAxis)}
	}
	return uvs
}

// csrMatrix is a deterministic Compressed Sparse Row matrix with diagonal cache for Jacobi PCG.
type csrMatrix struct {
	n      int
	rowPtr []int
	colIdx []int
	vals   []float64
	invD   []float64
}

func BuildCSR(rows []map[int]float64) csrMatrix {
	n := len(rows)
	nnz := 0
	for _, r := range rows {
		nnz += len(r)
	}
	m := csrMatrix{
		n:      n,
		rowPtr: make([]int, n+1),
		colIdx: make([]int, 0, nnz),
		vals:   make([]float64, 0, nnz),
		invD:   make([]float64, n),
	}
	cols := make([]int, 0, 16)
	for i, r := range rows {
		cols = cols[:0]
		for c := range r {
			cols = append(cols, c)
		}
		slices.Sort(cols)
		diag := r[i]
		if diag <= 1e-18 {
			diag = 1.0
		}
		m.invD[i] = 1.0 / diag
		for _, c := range cols {
			m.colIdx = append(m.colIdx, c)
			m.vals = append(m.vals, r[c])
		}
		m.rowPtr[i+1] = len(m.colIdx)
	}
	return m
}

func (m csrMatrix) MulVec(x, y []float64) {
	for i := range m.n {
		sum := 0.0
		start, end := m.rowPtr[i], m.rowPtr[i+1]
		for k := start; k < end; k++ {
			sum += m.vals[k] * x[m.colIdx[k]]
		}
		y[i] = sum
	}
}

// solvePCG solves M x = b for symmetric positive-definite CSR matrix M using
// Jacobi-preconditioned Conjugate Gradient.
func SolvePCG(m csrMatrix, b []float64, relTol float64, maxIter int) []float64 {
	n := m.n
	x := make([]float64, n)
	if n == 0 {
		return x
	}
	r := make([]float64, n)
	copy(r, b)
	bNorm := vecNorm(b)
	if bNorm <= 1e-15 {
		return x
	}
	tol := max(relTol*bNorm, 1e-12)

	z := make([]float64, n)
	p := make([]float64, n)
	ap := make([]float64, n)

	rzOld := 0.0
	for i := range n {
		z[i] = m.invD[i] * r[i]
		p[i] = z[i]
		rzOld += r[i] * z[i]
	}

	for iter := 0; iter < maxIter; iter++ {
		if vecNorm(r) <= tol {
			break
		}
		m.MulVec(p, ap)
		pAp := 0.0
		for i := range n {
			pAp += p[i] * ap[i]
		}
		if pAp <= 1e-30 {
			break
		}
		alpha := rzOld / pAp
		rzNew := 0.0
		for i := range n {
			x[i] += alpha * p[i]
			r[i] -= alpha * ap[i]
			z[i] = m.invD[i] * r[i]
			rzNew += r[i] * z[i]
		}
		if rzOld <= 1e-30 {
			break
		}
		beta := rzNew / rzOld
		for i := range n {
			p[i] = z[i] + beta*p[i]
		}
		rzOld = rzNew
	}
	return x
}

func vecNorm(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x * x
	}
	return math.Sqrt(sum)
}

// RectifyBuiltUVs straightens UV islands across visible drawables in b (or
// objectID and its descendants when non-empty) by orienting each island to its
// minimum-area bounding box, snapping nearly horizontal/vertical boundary loops
// to axis-aligned grid lines, relaxing interior UVs via harmonic (Tutte)
// smoothing, and regenerating glTF tangents.
func RectifyBuiltUVs(b *scenemodel.Built, objectID string) (UVRectifyReport, error) {
	if b == nil {
		return UVRectifyReport{}, errors.New("uv rectify: nil built scene")
	}
	var root *scene3d.Node
	if objectID != "" {
		root = b.Objects[objectID]
		if root == nil {
			return UVRectifyReport{}, fmt.Errorf("unknown object id %q", objectID)
		}
	}
	type partRef struct {
		D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
		Pi int                  `json:"-" yaml:"-" xml:"-"`
	}
	var refs []partRef
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) < 3 || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				continue
			}
			refs = append(refs, partRef{D: d, Pi: pi})
		}
	}
	if len(refs) == 0 {
		return UVRectifyReport{}, errors.New("uv rectify: no visible mesh parts with UVs to rectify")
	}

	var rep UVRectifyReport
	rep.Parts = len(refs)
	for _, ref := range refs {
		m := &ref.D.Parts[ref.Pi].Mesh
		totalIslands, rectifiedIslands := rectifyMeshUVs(m)
		rep.Islands += totalIslands
		rep.Rectified += rectifiedIslands
		if err := sceneuvpack.RegeneratePartTangents(m); err != nil {
			return UVRectifyReport{}, fmt.Errorf("%s part %d tangents: %w", ref.D.Object, ref.Pi, err)
		}
	}
	return rep, nil
}

// rectifyMeshUVs rectifies every UV island in m in place and returns
// (totalIslands, rectifiedIslands).
func rectifyMeshUVs(m *render3d.Mesh) (int, int) {
	n := len(m.Positions)
	if n < 3 || len(m.UVs) != n {
		return 0, 0
	}
	indexed := len(m.Indices) >= 3
	nt := n / 3
	if indexed {
		nt = len(m.Indices) / 3
	}
	if nt == 0 {
		return 0, 0
	}
	triVert := func(t, k int) int {
		if indexed {
			return int(m.Indices[3*t+k])
		}
		return 3*t + k
	}

	// Partition vertices into UV islands (connected by shared triangles or identical UVs).
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int32) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	byUV := make(map[math3d.Vec2]int32, n)
	for t := range nt {
		a, b, c := triVert(t, 0), triVert(t, 1), triVert(t, 2)
		union(int32(a), int32(b))
		union(int32(a), int32(c))
		for _, v := range [3]int{a, b, c} {
			if o, ok := byUV[m.UVs[v]]; ok {
				union(o, int32(v))
			} else {
				byUV[m.UVs[v]] = int32(v)
			}
		}
	}

	rootToIsland := make(map[int32]int)
	var islandTris [][]int
	for t := range nt {
		a := triVert(t, 0)
		r := find(int32(a))
		ii, ok := rootToIsland[r]
		if !ok {
			ii = len(islandTris)
			rootToIsland[r] = ii
			islandTris = append(islandTris, nil)
		}
		islandTris[ii] = append(islandTris[ii], t)
	}

	syncUV2 := len(m.UV2s) == len(m.UVs)
	rectifiedCount := 0
	for _, tris := range islandTris {
		if rectifyIsland(m, tris, triVert, syncUV2) {
			rectifiedCount++
		}
	}
	return len(islandTris), rectifiedCount
}

// rectifyIsland straightens one UV island in place. Returns true when at least
// one boundary loop was snapped and relaxed.
func rectifyIsland(m *render3d.Mesh, tris []int, triVert func(t, k int) int, syncUV2 bool) bool {
	// Weld vertices in this island that share the exact same UV coordinate so
	// boundary snapping and relaxation never tear seams within an island.
	uvToNode := make(map[math3d.Vec2]int)
	var nodeUV [][2]float64
	var nodeVerts [][]int
	localTri := make([][3]int, len(tris))
	for lt, gt := range tris {
		for k := range 3 {
			v := triVert(gt, k)
			uv := m.UVs[v]
			nid, ok := uvToNode[uv]
			if !ok {
				nid = len(nodeUV)
				uvToNode[uv] = nid
				nodeUV = append(nodeUV, [2]float64{float64(uv.X), float64(uv.Y)})
				nodeVerts = append(nodeVerts, nil)
			}
			nodeVerts[nid] = append(nodeVerts[nid], v)
			localTri[lt][k] = nid
		}
	}
	nv := len(nodeUV)
	if nv < 4 {
		return false
	}

	// Record original bounding box so the rectified island stays within its
	// original footprint and never collides with neighboring islands.
	origMinU, origMaxU := math.Inf(1), math.Inf(-1)
	origMinV, origMaxV := math.Inf(1), math.Inf(-1)
	for _, p := range nodeUV {
		origMinU, origMaxU = min(origMinU, p[0]), max(origMaxU, p[0])
		origMinV, origMaxV = min(origMinV, p[1]), max(origMaxV, p[1])
	}
	origW, origH := origMaxU-origMinU, origMaxV-origMinV
	if origW < 1e-9 || origH < 1e-9 {
		return false
	}

	// Rotate island by the smallest angle in [-pi/4, pi/4] that aligns its
	// minimum-area bounding rectangle with the UV axes.
	cu, cv := (origMinU+origMaxU)*0.5, (origMinV+origMaxV)*0.5
	angle := minRectTiltAngle(nodeUV)
	cosA, sinA := math.Cos(-angle), math.Sin(-angle)
	workUV := make([][2]float64, nv)
	for i, p := range nodeUV {
		du, dv := p[0]-cu, p[1]-cv
		workUV[i] = [2]float64{cu + du*cosA - dv*sinA, cv + du*sinA + dv*cosA}
	}

	// Build undirected edge counts and directed boundary half-edges.
	edgeCount := make(map[[2]int]int, len(localTri)*3)
	type dirEdge struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeTri := make(map[[2]int]dirEdge, len(localTri)*3)
	for _, t := range localTri {
		u0, u1, u2 := workUV[t[0]], workUV[t[1]], workUV[t[2]]
		sa := (u1[0]-u0[0])*(u2[1]-u0[1]) - (u1[1]-u0[1])*(u2[0]-u0[0])
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if sa < 0 {
				a, b = b, a
			}
			e := [2]int{min(a, b), max(a, b)}
			edgeCount[e]++
			edgeTri[e] = dirEdge{A: a, B: b}
		}
	}

	// Extract directed boundary adjacency for loop tracing.
	bNext := make(map[int][]int)
	isBoundary := make([]bool, nv)
	for _, t := range localTri {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			e := [2]int{min(a, b), max(a, b)}
			if edgeCount[e] == 1 {
				de := edgeTri[e]
				bNext[de.A] = append(bNext[de.A], de.B)
				isBoundary[de.A] = true
				isBoundary[de.B] = true
			}
		}
	}
	if len(bNext) < 4 {
		return false
	}
	bStarts := make([]int, 0, len(bNext))
	for v := range bNext {
		slices.Sort(bNext[v])
		bStarts = append(bStarts, v)
	}
	slices.Sort(bStarts)

	// Trace closed boundary loops.
	usedEdge := make(map[[2]int]bool)
	var loops [][]int
	for _, start := range bStarts {
		for _, nxt := range bNext[start] {
			if usedEdge[[2]int{start, nxt}] {
				continue
			}
			loop := []int{start}
			prevV, curV := start, nxt
			usedEdge[[2]int{prevV, curV}] = true
			for curV != start {
				loop = append(loop, curV)
				nextV := -1
				for _, cand := range bNext[curV] {
					if !usedEdge[[2]int{curV, cand}] {
						nextV = cand
						break
					}
				}
				if nextV < 0 {
					break
				}
				usedEdge[[2]int{curV, nextV}] = true
				prevV, curV = curV, nextV
			}
			if curV == start && len(loop) >= 4 {
				loops = append(loops, loop)
			}
		}
	}
	if len(loops) == 0 {
		return false
	}

	// Snap each boundary loop's horizontal/vertical chains to axis-aligned lines.
	snappedAny := false
	for _, loop := range loops {
		if snapBoundaryLoop(workUV, loop) {
			snappedAny = true
		}
	}
	if !snappedAny {
		return false
	}

	// Build interior vertex adjacency and relax interior UVs with Tutte/harmonic smoothing.
	adjSet := make([]map[int]bool, nv)
	for _, t := range localTri {
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if !isBoundary[a] {
				if adjSet[a] == nil {
					adjSet[a] = make(map[int]bool, 6)
				}
				adjSet[a][b] = true
			}
			if !isBoundary[b] {
				if adjSet[b] == nil {
					adjSet[b] = make(map[int]bool, 6)
				}
				adjSet[b][a] = true
			}
		}
	}
	adj := make([][]int, nv)
	hasInterior := false
	for v := range nv {
		if isBoundary[v] || len(adjSet[v]) == 0 {
			continue
		}
		hasInterior = true
		nbs := make([]int, 0, len(adjSet[v]))
		for nb := range adjSet[v] {
			nbs = append(nbs, nb)
		}
		slices.Sort(nbs)
		adj[v] = nbs
	}
	if hasInterior {
		for iter := 0; iter < 500; iter++ {
			maxDelta := 0.0
			for v := range nv {
				nbs := adj[v]
				if len(nbs) == 0 {
					continue
				}
				var su, sv float64
				for _, nb := range nbs {
					su += workUV[nb][0]
					sv += workUV[nb][1]
				}
				nu := su / float64(len(nbs))
				nvCoord := sv / float64(len(nbs))
				d := math.Hypot(nu-workUV[v][0], nvCoord-workUV[v][1])
				if d > maxDelta {
					maxDelta = d
				}
				workUV[v] = [2]float64{nu, nvCoord}
			}
			if maxDelta < 1e-7 {
				break
			}
		}
	}

	// Fit rectified island inside its original bounding box (preserving aspect ratio)
	// so it never overflows [0,1]^2 or overlaps neighboring islands.
	rMinU, rMaxU := math.Inf(1), math.Inf(-1)
	rMinV, rMaxV := math.Inf(1), math.Inf(-1)
	for _, p := range workUV {
		rMinU, rMaxU = min(rMinU, p[0]), max(rMaxU, p[0])
		rMinV, rMaxV = min(rMinV, p[1]), max(rMaxV, p[1])
	}
	rW, rH := rMaxU-rMinU, rMaxV-rMinV
	if rW > 1e-12 && rH > 1e-12 {
		scale := min(origW/rW, origH/rH)
		if scale > 1.0 {
			// Do not enlarge beyond natural rectified size if it already fits inside the original box.
			scale = 1.0
		}
		newW, newH := rW*scale, rH*scale
		offU := origMinU + (origW-newW)*0.5
		offV := origMinV + (origH-newH)*0.5
		for i := range workUV {
			workUV[i][0] = offU + (workUV[i][0]-rMinU)*scale
			workUV[i][1] = offV + (workUV[i][1]-rMinV)*scale
		}
	}

	// Write rectified UVs back to all mesh vertices in this island.
	for nid, verts := range nodeVerts {
		uv := math3d.Vec2{X: float32(workUV[nid][0]), Y: float32(workUV[nid][1])}
		for _, v := range verts {
			m.UVs[v] = uv
			if syncUV2 {
				m.UV2s[v] = uv
			}
		}
	}
	return true
}

// minRectTiltAngle returns the angle in [-pi/4, pi/4] of the island's
// minimum-area bounding rectangle relative to the UV axes.
func minRectTiltAngle(pts [][2]float64) float64 {
	hull := sceneuvpack.ConvexHull2(pts)
	bestA := math.Inf(1)
	bestAngle := 0.0
	for i := range hull {
		j := (i + 1) % len(hull)
		dx, dy := hull[j][0]-hull[i][0], hull[j][1]-hull[i][1]
		l := math.Hypot(dx, dy)
		if l < 1e-15 {
			continue
		}
		c, s := dx/l, dy/l
		x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		for _, p := range hull {
			x, y := c*p[0]+s*p[1], -s*p[0]+c*p[1]
			x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
		}
		if a := (x1 - x0) * (y1 - y0); a < bestA-1e-15 {
			bestA = a
			bestAngle = math.Atan2(dy, dx)
		}
	}
	// Normalize into [-pi/4, pi/4] so nearly axis-aligned islands keep their U/V orientation.
	for bestAngle > math.Pi/4 {
		bestAngle -= math.Pi / 2
	}
	for bestAngle < -math.Pi/4 {
		bestAngle += math.Pi / 2
	}
	return bestAngle
}

// snapBoundaryLoop partitions a closed boundary loop into alternating
// horizontal and vertical chains, snaps each chain to its length-weighted mean
// coordinate, sets 90-degree corners, and distributes interior chain vertices
// by cumulative 2D arc length.
func snapBoundaryLoop(uv [][2]float64, loop []int) bool {
	L := len(loop)
	if L < 4 {
		return false
	}
	isHoriz := make([]bool, L)
	edgeLen := make([]float64, L)
	for i := range L {
		a, b := loop[i], loop[(i+1)%L]
		du := uv[b][0] - uv[a][0]
		dv := uv[b][1] - uv[a][1]
		isHoriz[i] = math.Abs(du) >= math.Abs(dv)
		edgeLen[i] = math.Hypot(du, dv)
	}

	// Find first transition between horizontal and vertical edges.
	startIdx := -1
	for i := range L {
		if isHoriz[i] != isHoriz[(i+L-1)%L] {
			startIdx = i
			break
		}
	}
	if startIdx < 0 {
		return false
	}

	type chain struct {
		horiz bool
		verts []int // length k+1: starts and ends at corners
		lens  []float64
		mean  float64 // snapped V for horiz, snapped U for vert
	}
	var chains []chain
	i := 0
	for i < L {
		curH := isHoriz[(startIdx+i)%L]
		c := chain{horiz: curH}
		c.verts = append(c.verts, loop[(startIdx+i)%L])
		for i < L && isHoriz[(startIdx+i)%L] == curH {
			idx := (startIdx + i) % L
			c.lens = append(c.lens, edgeLen[idx])
			c.verts = append(c.verts, loop[(idx+1)%L])
			i++
		}
		chains = append(chains, c)
	}
	if len(chains) < 4 {
		return false
	}

	// Compute length-weighted mean coordinate for each chain.
	for ci := range chains {
		c := &chains[ci]
		var wSum, coordSum float64
		for k, el := range c.lens {
			w := max(el, 1e-9)
			a, b := uv[c.verts[k]], uv[c.verts[k+1]]
			if c.horiz {
				coordSum += w * 0.5 * (a[1] + b[1])
			} else {
				coordSum += w * 0.5 * (a[0] + b[0])
			}
			wSum += w
		}
		if wSum > 0 {
			c.mean = coordSum / wSum
		}
	}

	// Snap corner vertices where adjacent H and V chains meet.
	nc := len(chains)
	for ci := range nc {
		prevC := &chains[(ci+nc-1)%nc]
		curC := &chains[ci]
		cornerV := curC.verts[0]
		if curC.horiz && !prevC.horiz {
			uv[cornerV] = [2]float64{prevC.mean, curC.mean}
		} else if !curC.horiz && prevC.horiz {
			uv[cornerV] = [2]float64{curC.mean, prevC.mean}
		}
	}

	// Snap and arc-length distribute interior vertices along each chain.
	for ci := range nc {
		c := &chains[ci]
		if len(c.verts) <= 2 {
			continue
		}
		totalLen := 0.0
		for _, el := range c.lens {
			totalLen += max(el, 1e-9)
		}
		startPt := uv[c.verts[0]]
		endPt := uv[c.verts[len(c.verts)-1]]
		accum := 0.0
		for k := 1; k < len(c.verts)-1; k++ {
			accum += max(c.lens[k-1], 1e-9)
			t := accum / totalLen
			if c.horiz {
				uv[c.verts[k]] = [2]float64{startPt[0] + t*(endPt[0]-startPt[0]), c.mean}
			} else {
				uv[c.verts[k]] = [2]float64{c.mean, startPt[1] + t*(endPt[1]-startPt[1])}
			}
		}
	}
	return true
}
