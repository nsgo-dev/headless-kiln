package scenemesh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// DefaultOverdrawThreshold is the vertex-cache ACMR slack, as in meshoptimizer's meshopt_optimizeOverdraw, that overdraw ordering may spend to split a mesh into more sortable clusters.
	DefaultOverdrawThreshold = 1.05
	// MaxOverdrawThreshold bounds the ACMR slack accepted by OptimizeOverdraw.
	MaxOverdrawThreshold = 3.0

	// overdrawViewport is the side in pixels of the square orthographic views MeasureOverdraw rasterizes.
	overdrawViewport = 256
)

// OverdrawMetrics counts the pixels of six axis-aligned orthographic views of a mesh: Covered pixels show the mesh, Shaded pixels are fragments that passed the depth test, so Overdraw = Shaded / Covered is 1 when every visible pixel is shaded once.
type OverdrawMetrics struct {
	Covered  int     `json:"covered"`
	Shaded   int     `json:"shaded"`
	Overdraw float64 `json:"overdraw"`
}

// OverdrawReport records the overdraw of the input and optimized triangle orders.
type OverdrawReport struct {
	Threshold float64         `json:"threshold"`
	Before    OverdrawMetrics `json:"before"`
	After     OverdrawMetrics `json:"after"`
}

func (m *OverdrawMetrics) Add(o OverdrawMetrics) {
	m.Covered += o.Covered
	m.Shaded += o.Shaded
	m.Overdraw = 0
	if m.Covered > 0 {
		m.Overdraw = round4Opt(float64(m.Shaded) / float64(m.Covered))
	}
}

// MeasureOverdraw rasterizes m in its triangle order from the six axis directions with back-face culling and a less-than depth test, the analysis meshoptimizer's meshopt_analyzeOverdraw runs, so the ratio shows how many fragments an early-z GPU shades per visible pixel when the mesh is drawn front faces first.
func MeasureOverdraw(m render3d.Mesh) OverdrawMetrics {
	tris := overdrawTriangles(m)
	var out OverdrawMetrics
	if len(tris) == 0 {
		return out
	}
	lo := m.Positions[tris[0][0]]
	hi := lo
	for _, t := range tris {
		for _, v := range t {
			p := m.Positions[v]
			lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
			hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		}
	}
	extent := float64(max(hi.X-lo.X, hi.Y-lo.Y, hi.Z-lo.Z))
	if extent <= 0 {
		return out
	}
	scale := overdrawViewport / extent
	norm := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		norm[i] = [3]float64{float64(p.X-lo.X) * scale, float64(p.Y-lo.Y) * scale, float64(p.Z-lo.Z) * scale}
	}
	depth := make([]float64, overdrawViewport*overdrawViewport)
	for axis := range 3 {
		// (u, v) follow axis cyclically so the cross product of their edges is the face normal along axis.
		ua, va := (axis+1)%3, (axis+2)%3
		for _, sign := range [2]float64{1, -1} {
			for i := range depth {
				depth[i] = math.Inf(1)
			}
			for _, t := range tris {
				var pu, pv, pd [3]float64
				for k, v := range t {
					p := norm[v]
					pu[k], pv[k] = p[ua], p[va]
					// The camera sits on the sign side of axis, so a nearer fragment has a smaller depth key.
					pd[k] = -sign * p[axis]
				}
				if sign < 0 {
					// Swapping u and v mirrors the view so faces turned toward -axis wind counter-clockwise.
					pu, pv = pv, pu
				}
				out.Shaded += rasterizeOverdraw(depth, pu, pv, pd)
			}
			for _, d := range depth {
				if !math.IsInf(d, 1) {
					out.Covered++
				}
			}
		}
	}
	if out.Covered > 0 {
		out.Overdraw = round4Opt(float64(out.Shaded) / float64(out.Covered))
	}
	return out
}

// rasterizeOverdraw depth-tests one counter-clockwise triangle into depth at pixel centres, with a top-left fill rule so pixels on a shared edge belong to one triangle, and returns the fragments that passed.
func rasterizeOverdraw(depth []float64, u, v, d [3]float64) int {
	area := (u[1]-u[0])*(v[2]-v[0]) - (v[1]-v[0])*(u[2]-u[0])
	if area <= 0 {
		return 0
	}
	x0 := max(0, int(math.Floor(min(u[0], u[1], u[2]))))
	x1 := min(overdrawViewport-1, int(math.Ceil(max(u[0], u[1], u[2]))))
	y0 := max(0, int(math.Floor(min(v[0], v[1], v[2]))))
	y1 := min(overdrawViewport-1, int(math.Ceil(max(v[0], v[1], v[2]))))
	shaded := 0
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			w0 := overdrawEdge(u[1], v[1], u[2], v[2], px, py)
			w1 := overdrawEdge(u[2], v[2], u[0], v[0], px, py)
			w2 := overdrawEdge(u[0], v[0], u[1], v[1], px, py)
			if !overdrawInside(w0, u[1], v[1], u[2], v[2]) || !overdrawInside(w1, u[2], v[2], u[0], v[0]) || !overdrawInside(w2, u[0], v[0], u[1], v[1]) {
				continue
			}
			z := (w0*d[0] + w1*d[1] + w2*d[2]) / area
			if i := y*overdrawViewport + x; z < depth[i] {
				depth[i] = z
				shaded++
			}
		}
	}
	return shaded
}

func overdrawEdge(ax, ay, bx, by, px, py float64) float64 {
	return (bx-ax)*(py-ay) - (by-ay)*(px-ax)
}

// overdrawInside applies the fill rule: a pixel exactly on edge a->b counts only for the edge direction the rule picks, and the neighbouring triangle walks that edge the other way.
func overdrawInside(w, ax, ay, bx, by float64) bool {
	if w != 0 {
		return w > 0
	}
	dx, dy := bx-ax, by-ay
	return dy < 0 || (dy == 0 && dx > 0)
}

// overdrawTriangles lists the valid, non-repeating triangles of m in draw order.
func overdrawTriangles(m render3d.Mesh) [][3]uint32 {
	n := uint32(len(m.Positions))
	var tris [][3]uint32
	if len(m.Indices) == 0 {
		for i := uint32(0); i+2 < n; i += 3 {
			tris = append(tris, [3]uint32{i, i + 1, i + 2})
		}
		return tris
	}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if a < n && b < n && c < n && a != b && b != c && a != c {
			tris = append(tris, [3]uint32{a, b, c})
		}
	}
	return tris
}

// OptimizeOverdraw reorders the triangles of a vertex-cache-optimized index list to reduce pixel overdraw, following meshoptimizer's meshopt_optimizeOverdraw (Sander, Nehab and Barczak, "Fast Triangle Reordering for Vertex Locality and Reduced Overdraw", 2007). The list is cut where the cache restarts and again wherever the running ACMR drops to threshold times the cluster's ACMR, and clusters are drawn in descending order of how far their area-weighted centroid lies out along their average normal, so outward-facing surface occludes what lies behind it. Each cluster keeps its cache order, so ACMR grows by at most about threshold. Ties keep the input order, so the result is deterministic.
func OptimizeOverdraw(indices []uint32, positions []math3d.Vec3, cacheSize int, threshold float64) []uint32 {
	faces := len(indices) / 3
	if faces < 2 || len(positions) == 0 {
		return slices.Clone(indices)
	}
	if cacheSize <= 0 {
		cacheSize = DefaultOptimizeCacheSize
	}
	cache := newOverdrawCache(len(positions), cacheSize)

	var hard []int
	for i := range faces {
		if cache.update(indices[i*3:i*3+3]) == 3 || i == 0 {
			hard = append(hard, i)
		}
	}

	var clusters []int
	for ci, start := range hard {
		end := faces
		if ci+1 < len(hard) {
			end = hard[ci+1]
		}
		cache.Reset()
		misses := 0
		for i := start; i < end; i++ {
			misses += cache.update(indices[i*3 : i*3+3])
		}
		limit := threshold * float64(misses) / float64(end-start)

		first := len(clusters)
		clusters = append(clusters, start)
		cache.Reset()
		runMisses, runFaces := 0, 0
		for i := start; i < end; i++ {
			runMisses += cache.update(indices[i*3 : i*3+3])
			runFaces++
			if float64(runMisses) <= limit*float64(runFaces) && i+1 < end {
				clusters = append(clusters, i+1)
				cache.Reset()
				runMisses, runFaces = 0, 0
			}
		}
		// The tail after the last cut never reached the target ACMR, so it joins the cluster before it.
		if runFaces > 0 && len(clusters)-first > 1 {
			clusters = clusters[:len(clusters)-1]
		}
	}

	var centre [3]float64
	for _, v := range indices[:faces*3] {
		p := positions[v]
		centre[0] += float64(p.X)
		centre[1] += float64(p.Y)
		centre[2] += float64(p.Z)
	}
	for k := range centre {
		centre[k] /= float64(faces * 3)
	}

	keys := make([]float64, len(clusters))
	for ci, start := range clusters {
		end := faces
		if ci+1 < len(clusters) {
			end = clusters[ci+1]
		}
		var centroid, normal [3]float64
		area := 0.0
		for i := start; i < end; i++ {
			p0, p1, p2 := positions[indices[i*3]], positions[indices[i*3+1]], positions[indices[i*3+2]]
			e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
			e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
			n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
			a := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			centroid[0] += float64(p0.X+p1.X+p2.X) / 3 * a
			centroid[1] += float64(p0.Y+p1.Y+p2.Y) / 3 * a
			centroid[2] += float64(p0.Z+p1.Z+p2.Z) / 3 * a
			for k := range normal {
				normal[k] += n[k]
			}
			area += a
		}
		nl := math.Sqrt(normal[0]*normal[0] + normal[1]*normal[1] + normal[2]*normal[2])
		if area == 0 || nl == 0 {
			continue
		}
		for k := range 3 {
			keys[ci] += (centroid[k]/area - centre[k]) * normal[k] / nl
		}
	}

	order := make([]int, len(clusters))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case keys[a] > keys[b]:
			return -1
		case keys[a] < keys[b]:
			return 1
		}
		return 0
	})

	out := make([]uint32, 0, faces*3)
	for _, ci := range order {
		end := faces
		if ci+1 < len(clusters) {
			end = clusters[ci+1]
		}
		out = append(out, indices[clusters[ci]*3:end*3]...)
	}
	return out
}

// overdrawCache is a FIFO post-transform cache kept as per-vertex insertion stamps, so reset is O(1).
type overdrawCache struct {
	stamps []int
	now    int
	size   int
}

func newOverdrawCache(vertices, size int) *overdrawCache {
	return &overdrawCache{stamps: make([]int, vertices), now: size + 1, size: size}
}

func (c *overdrawCache) Reset() { c.now += c.size + 1 }

func (c *overdrawCache) update(tri []uint32) int {
	misses := 0
	for _, v := range tri {
		if c.now-c.stamps[v] > c.size {
			c.stamps[v] = c.now
			c.now++
			misses++
		}
	}
	return misses
}
