// Package meshopt splits triangle meshes into meshlets and computes their culling bounds, following meshoptimizer's clusterizer (MIT License; see the LICENSE file in this directory). The meshopt compression codecs come from NSGo Game's pkg/gltf/meshopt.
package meshopt

import (
	"fmt"
	"math"
	"sort"
)

// Meshlet limits follow meshoptimizer's meshopt_buildMeshlets: local vertex indices are bytes, so a meshlet addresses at most 256 vertices, and mesh-shader APIs cap a group's primitives at 512 with output written four triangles at a time.
const (
	MaxMeshletVertices  = 256
	MaxMeshletTriangles = 512
)

// Meshlet is one cluster of a triangle mesh: VertexCount entries of [Meshlets.Vertices] from VertexOffset, and TriangleCount triangles of three bytes each in [Meshlets.Triangles] from byte TriangleOffset, each byte a meshlet-local vertex index.
type Meshlet struct {
	VertexOffset   uint32
	TriangleOffset uint32
	VertexCount    uint32
	TriangleCount  uint32
}

// Meshlets is a mesh split into clusters: Vertices maps meshlet-local vertices to the mesh's vertex indices, and Triangles holds meshlet-local corner indices, unpadded.
type Meshlets struct {
	Meshlets  []Meshlet
	Vertices  []uint32
	Triangles []uint8
}

// Bounds is a meshlet's culling data, as meshopt_computeMeshletBounds gives it: a sphere enclosing its vertices, and a cone of its triangle normals for backface culling. The meshlet faces away from a camera at c when dot(normalize(ConeApex - c), ConeAxis) >= ConeCutoff, and from an orthographic view direction d when dot(d, ConeAxis) >= ConeCutoff. A meshlet whose normals spread too wide to cull has a zero axis and cutoff 1.
type Bounds struct {
	Center     [3]float32
	Radius     float32
	ConeApex   [3]float32
	ConeAxis   [3]float32
	ConeCutoff float32
}

// ValidateMeshletLimits reports whether maxVertices and maxTriangles are limits BuildMeshlets accepts.
func ValidateMeshletLimits(maxVertices, maxTriangles int) error {
	if maxVertices < 3 || maxVertices > MaxMeshletVertices {
		return fmt.Errorf("meshlet max vertices %d must be in [3, %d]", maxVertices, MaxMeshletVertices)
	}
	if maxTriangles < 4 || maxTriangles > MaxMeshletTriangles || maxTriangles%4 != 0 {
		return fmt.Errorf("meshlet max triangles %d must be a multiple of 4 in [4, %d]", maxTriangles, MaxMeshletTriangles)
	}
	return nil
}

// BuildMeshlets splits the triangle list indices over positions into meshlets of at most maxVertices vertices and maxTriangles triangles, following meshoptimizer's clusterizer: each meshlet grows greedily through triangles adjacent to its vertices, preferring those that add no new vertex or finish one off, then those nearest its centroid; coneWeight in [0, 1] trades that distance for agreement with the meshlet's average normal, which tightens the culling cones, and keeps triangles turned more than acos(coneWeight-1) from that normal out of the meshlet. When no adjacent triangle fits, a k-d tree over triangle centroids finds the nearest unused one. Every triangle, degenerate ones included, lands in exactly one meshlet, and the result depends only on the input.
func BuildMeshlets(indices []uint32, positions [][3]float32, maxVertices, maxTriangles int, coneWeight float32) (Meshlets, error) {
	if err := ValidateMeshletLimits(maxVertices, maxTriangles); err != nil {
		return Meshlets{}, err
	}
	if len(indices)%3 != 0 {
		return Meshlets{}, fmt.Errorf("meshlet index count %d is not a multiple of 3", len(indices))
	}
	if math.IsNaN(float64(coneWeight)) || coneWeight < 0 || coneWeight > 1 {
		return Meshlets{}, fmt.Errorf("meshlet cone weight %v must be in [0, 1]", coneWeight)
	}
	for _, v := range indices {
		if int(v) >= len(positions) {
			return Meshlets{}, fmt.Errorf("meshlet index %d out of range for %d vertices", v, len(positions))
		}
	}
	nt := len(indices) / 3
	if nt == 0 {
		return Meshlets{}, nil
	}
	nv := len(positions)

	// Vertex to triangle adjacency (CSR) and the live corner count per vertex.
	live := make([]int32, nv)
	for _, v := range indices {
		live[v]++
	}
	adjOff := make([]int32, nv+1)
	for v := range nv {
		adjOff[v+1] = adjOff[v] + live[v]
	}
	adj := make([]int32, len(indices))
	fill := append([]int32(nil), adjOff[:nv]...)
	for i, v := range indices {
		adj[fill[v]] = int32(i / 3)
		fill[v]++
	}

	centroids := make([][3]float64, nt)
	normals := make([][3]float64, nt)
	var areaSum float64
	for t := range nt {
		p0, p1, p2 := vec64(positions[indices[3*t]]), vec64(positions[indices[3*t+1]]), vec64(positions[indices[3*t+2]])
		centroids[t] = [3]float64{(p0[0] + p1[0] + p2[0]) / 3, (p0[1] + p1[1] + p2[1]) / 3, (p0[2] + p1[2] + p2[2]) / 3}
		n := cross(sub(p1, p0), sub(p2, p0))
		l := length(n)
		areaSum += l * 0.5
		if l > 0 {
			normals[t] = scale(n, 1/l)
		}
	}
	// The radius a compact meshlet of maxTriangles average triangles would have, which scales centroid distances.
	expectedRadius := math.Sqrt(areaSum/float64(nt)*float64(maxTriangles)/math.Pi) + 1e-30
	cw := float64(coneWeight)

	tree := newKDTree(centroids)
	emitted := make([]bool, nt)
	used := make([]int16, nv)
	for i := range used {
		used[i] = -1
	}

	var out Meshlets
	var verts []uint32
	var tris []uint8
	var centroidSum, normalSum [3]float64

	center := func() [3]float64 {
		n := float64(len(tris) / 3)
		return scale(centroidSum, 1/n)
	}
	flush := func() {
		if len(tris) == 0 {
			return
		}
		out.Meshlets = append(out.Meshlets, Meshlet{
			VertexOffset:   uint32(len(out.Vertices)),
			TriangleOffset: uint32(len(out.Triangles)),
			VertexCount:    uint32(len(verts)),
			TriangleCount:  uint32(len(tris) / 3),
		})
		out.Vertices = append(out.Vertices, verts...)
		out.Triangles = append(out.Triangles, tris...)
		for _, v := range verts {
			used[v] = -1
		}
		verts, tris = verts[:0], tris[:0]
		centroidSum, normalSum = [3]float64{}, [3]float64{}
	}
	newVerts := func(t int) int {
		a, b, c := indices[3*t], indices[3*t+1], indices[3*t+2]
		n := 0
		if used[a] < 0 {
			n++
		}
		if used[b] < 0 && b != a {
			n++
		}
		if used[c] < 0 && c != a && c != b {
			n++
		}
		return n
	}
	emit := func(t int) {
		for k := range 3 {
			v := indices[3*t+k]
			if used[v] < 0 {
				used[v] = int16(len(verts))
				verts = append(verts, v)
			}
			tris = append(tris, uint8(used[v]))
			live[v]--
		}
		emitted[t] = true
		tree.remove(t)
		centroidSum = add(centroidSum, centroids[t])
		normalSum = add(normalSum, normals[t])
	}
	axis := func() [3]float64 {
		if l := length(normalSum); l > 0 {
			return scale(normalSum, 1/l)
		}
		return normalSum
	}
	// With a cone weight, a triangle facing too far from the meshlet's normal starts another meshlet instead, so the two sides of a sheet, which share every vertex, never share a cone.
	opposed := func(t int, axis [3]float64) bool {
		return cw > 0 && dot(normals[t], axis) < cw-1
	}
	bestNeighbor := func() int {
		if len(tris)/3 >= maxTriangles {
			return -1
		}
		c := center()
		axis := axis()
		best, bestClass, bestScore := -1, 0, 0.0
		for _, v := range verts {
			for _, t32 := range adj[adjOff[v]:adjOff[v+1]] {
				t := int(t32)
				if emitted[t] {
					continue
				}
				extra := newVerts(t)
				if len(verts)+extra > maxVertices || opposed(t, axis) {
					continue
				}
				a, b, cc := indices[3*t], indices[3*t+1], indices[3*t+2]
				if live[a] == 1 || live[b] == 1 || live[cc] == 1 {
					extra = 0
				}
				class := extra + 1
				score := meshletScore(length(sub(centroids[t], c)), dot(normals[t], axis), cw, expectedRadius)
				if best < 0 || class < bestClass || (class == bestClass && (score < bestScore || (score == bestScore && t < best))) {
					best, bestClass, bestScore = t, class, score
				}
			}
		}
		return best
	}

	// Start in a corner so meshlets sweep the mesh rather than spiral out from its middle.
	seed := centroids[0]
	for _, c := range centroids {
		for k := range 3 {
			seed[k] = math.Min(seed[k], c[k])
		}
	}
	for done := 0; done < nt; done++ {
		t := -1
		if len(tris) > 0 {
			t = bestNeighbor()
		}
		if t < 0 {
			from := seed
			if len(tris) > 0 {
				from = center()
			}
			t = tree.nearest(from)
			if len(tris) > 0 && (len(tris)/3 >= maxTriangles || len(verts)+newVerts(t) > maxVertices ||
				length(sub(centroids[t], from)) > 2*expectedRadius || opposed(t, axis())) {
				seed = center()
				flush()
			}
		}
		emit(t)
	}
	flush()
	return out, nil
}

// meshletScore ranks a candidate triangle at distance from the meshlet centroid whose normal makes spread (a cosine) with the meshlet's average normal; lower is better.
func meshletScore(distance, spread, coneWeight, expectedRadius float64) float64 {
	cone := 1 - spread*coneWeight
	if cone < 1e-3 {
		cone = 1e-3
	}
	return (1 + distance/expectedRadius*(1-coneWeight)) * cone
}

// ComputeMeshletBounds returns the culling bounds of meshlet m of ms over positions.
func ComputeMeshletBounds(ms Meshlets, m Meshlet, positions [][3]float32) Bounds {
	verts := ms.Vertices[m.VertexOffset : m.VertexOffset+m.VertexCount]
	tris := ms.Triangles[m.TriangleOffset : m.TriangleOffset+3*m.TriangleCount]
	indices := make([]uint32, len(tris))
	for i, l := range tris {
		indices[i] = verts[l]
	}
	return ComputeClusterBounds(indices, positions)
}

// ComputeClusterBounds returns the bounding sphere of the vertices the triangle list indices uses and the cone of its triangle normals, as meshopt_computeClusterBounds does: the cone axis is the centre of the normals' bounding sphere, the cutoff the sine of the widest normal's angle to it, and the apex lies behind every triangle's plane so the perspective test stays conservative. Degenerate triangles add vertices to the sphere but nothing to the cone.
func ComputeClusterBounds(indices []uint32, positions [][3]float32) Bounds {
	var b Bounds
	if len(indices) < 3 {
		return b
	}
	pts := make([][3]float64, len(indices))
	for i, v := range indices {
		pts[i] = vec64(positions[v])
	}
	center, radius := boundingSphere(pts)
	b.Center = vec32(center)
	// Round the radius up past every vertex in float32 so the sphere holds them after conversion.
	r := float32(radius)
	for _, p := range pts {
		for d := length(sub(p, vec64(b.Center))); float64(r) < d; {
			r = math.Nextafter32(r, float32(math.Inf(1)))
		}
	}
	b.Radius = r

	var normals [][3]float64
	var corners [][3]float64
	for t := 0; t+2 < len(pts); t += 3 {
		n := cross(sub(pts[t+1], pts[t]), sub(pts[t+2], pts[t]))
		if l := length(n); l > 0 {
			normals = append(normals, scale(n, 1/l))
			corners = append(corners, pts[t])
		}
	}
	b.ConeCutoff = 1
	if len(normals) == 0 {
		return b
	}
	axis, _ := boundingSphere(normals)
	if l := length(axis); l > 1e-12 {
		axis = scale(axis, 1/l)
	} else {
		return b
	}
	minDot := 1.0
	for _, n := range normals {
		minDot = math.Min(minDot, dot(n, axis))
	}
	// Past ~84 degrees of spread the cone culls almost nothing and its apex runs off to infinity.
	if minDot <= 0.1 {
		return b
	}
	maxT := 0.0
	for i, n := range normals {
		t := dot(sub(center, corners[i]), n) / dot(axis, n)
		maxT = math.Max(maxT, t)
	}
	b.ConeAxis = vec32(axis)
	// Round the cutoff up and pull the apex slightly further back so float32 storage keeps the tests conservative.
	cutoff := math.Sqrt(math.Max(0, 1-minDot*minDot))
	b.ConeCutoff = float32(math.Min(1, cutoff+1e-6))
	apexBack := maxT*1e-6 + float64(r)*1e-6
	b.ConeApex = vec32(sub(center, scale(axis, maxT+apexBack)))
	return b
}

// boundingSphere is Ritter's sphere: start from the widest pair of axis extremes, then grow to take in every point.
func boundingSphere(pts [][3]float64) ([3]float64, float64) {
	var minI, maxI [3]int
	for i, p := range pts {
		for k := range 3 {
			if p[k] < pts[minI[k]][k] {
				minI[k] = i
			}
			if p[k] > pts[maxI[k]][k] {
				maxI[k] = i
			}
		}
	}
	best, bestD := 0, -1.0
	for k := range 3 {
		if d := length(sub(pts[maxI[k]], pts[minI[k]])); d > bestD {
			best, bestD = k, d
		}
	}
	p0, p1 := pts[minI[best]], pts[maxI[best]]
	center := scale(add(p0, p1), 0.5)
	radius := bestD / 2
	for _, p := range pts {
		d := length(sub(p, center))
		if d > radius {
			shift := (d - radius) / 2
			center = add(center, scale(sub(p, center), shift/d))
			radius += shift
		}
	}
	for _, p := range pts {
		radius = math.Max(radius, length(sub(p, center)))
	}
	return center, radius
}

// kdTree finds the unused triangle whose centroid is nearest a point; removed triangles are skipped and empty subtrees pruned.
type kdTree struct {
	pts    [][3]float64
	nodes  []kdNode
	leafOf []int32
	items  []int32
	gone   []bool
}

type kdNode struct {
	axis        int8 // -1 for a leaf
	split       float64
	left, right int32 // children, or the leaf's range in items
	parent      int32
	alive       int32
}

const kdLeafSize = 8

func newKDTree(pts [][3]float64) *kdTree {
	t := &kdTree{pts: pts, leafOf: make([]int32, len(pts)), items: make([]int32, len(pts)), gone: make([]bool, len(pts))}
	for i := range t.items {
		t.items[i] = int32(i)
	}
	t.build(0, len(pts), -1)
	return t
}

func (t *kdTree) build(lo, hi int, parent int32) int32 {
	id := int32(len(t.nodes))
	t.nodes = append(t.nodes, kdNode{parent: parent, alive: int32(hi - lo)})
	if hi-lo <= kdLeafSize {
		t.nodes[id].axis, t.nodes[id].left, t.nodes[id].right = -1, int32(lo), int32(hi)
		for _, it := range t.items[lo:hi] {
			t.leafOf[it] = id
		}
		return id
	}
	var mn, mx [3]float64
	mn, mx = t.pts[t.items[lo]], t.pts[t.items[lo]]
	for _, it := range t.items[lo:hi] {
		for k := range 3 {
			mn[k], mx[k] = math.Min(mn[k], t.pts[it][k]), math.Max(mx[k], t.pts[it][k])
		}
	}
	axis := 0
	for k := 1; k < 3; k++ {
		if mx[k]-mn[k] > mx[axis]-mn[axis] {
			axis = k
		}
	}
	seg := t.items[lo:hi]
	sort.Slice(seg, func(i, j int) bool {
		a, b := t.pts[seg[i]][axis], t.pts[seg[j]][axis]
		if a != b {
			return a < b
		}
		return seg[i] < seg[j]
	})
	mid := (lo + hi) / 2
	t.nodes[id].axis = int8(axis)
	t.nodes[id].split = t.pts[t.items[mid]][axis]
	l := t.build(lo, mid, id)
	r := t.build(mid, hi, id)
	t.nodes[id].left, t.nodes[id].right = l, r
	return id
}

func (t *kdTree) remove(i int) {
	t.gone[i] = true
	for n := t.leafOf[i]; n >= 0; n = t.nodes[n].parent {
		t.nodes[n].alive--
	}
}

func (t *kdTree) nearest(p [3]float64) int {
	best, bestD := -1, math.Inf(1)
	var walk func(n int32)
	walk = func(n int32) {
		nd := &t.nodes[n]
		if nd.alive == 0 {
			return
		}
		if nd.axis < 0 {
			for _, it := range t.items[nd.left:nd.right] {
				if t.gone[it] {
					continue
				}
				d := sqDist(t.pts[it], p)
				if d < bestD || (d == bestD && int(it) < best) {
					best, bestD = int(it), d
				}
			}
			return
		}
		delta := p[nd.axis] - nd.split
		near, far := nd.left, nd.right
		if delta >= 0 {
			near, far = far, near
		}
		walk(near)
		if delta*delta <= bestD {
			walk(far)
		}
	}
	walk(0)
	return best
}

func vec64(v [3]float32) [3]float64 { return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])} }
func vec32(v [3]float64) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }
func add(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}
func sub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}
func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b [3]float64) float64              { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func length(a [3]float64) float64              { return math.Sqrt(dot(a, a)) }
func sqDist(a, b [3]float64) float64           { d := sub(a, b); return dot(d, d) }
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
