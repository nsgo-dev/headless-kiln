package authorsolidify

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// PivotPainterMaxDepth is the deepest hierarchy level Pivot Painter 2 wind shaders walk (root = 0, four levels in all).
const PivotPainterMaxDepth = 3

// pivotPainterMaxElements keeps every parent index representable by the Int-as-float half encoding (bits 1024..0x7bff).
const pivotPainterMaxElements = 0x7bff - 1024 + 1

// PivotPainterElement is one connected piece of the mesh (trunk, branch, leaf) in the Pivot Painter 2 hierarchy.
type PivotPainterElement struct {
	Index    int        `json:"index"`
	Parent   int        `json:"parent"`
	Depth    int        `json:"depth"`
	Vertices int        `json:"vertices"`
	Pivot    [3]float64 `json:"pivot"`
	XAxis    [3]float64 `json:"xAxis"`
	Extent   float64    `json:"extent"`
}

// PivotPainterReport describes the baked Pivot Painter 2 hierarchy and holds its two textures.
type PivotPainterReport struct {
	Width    int                   `json:"width"`
	Height   int                   `json:"height"`
	MaxDepth int                   `json:"maxDepth"`
	Elements []PivotPainterElement `json:"elements"`
	// PivotPos holds the pivot (RGB) and the parent index packed as Int-as-float (A).
	PivotPos *mediaexr.LinearImage `json:"-"`
	// XVector holds the unit X axis (RGB) and the X extent in scene units (A).
	XVector *mediaexr.LinearImage `json:"-"`
}

// PivotPainterIntAsFloat encodes a non-negative integer the way Pivot Painter 2 does for 16-bit textures: the half-float whose bit pattern is i + 1024, which stays out of the denormal range.
func PivotPainterIntAsFloat(i int) float32 {
	return mediaexr.HalfToFloat32(uint16(i + 1024))
}

// PivotPainterFloatAsInt decodes PivotPainterIntAsFloat.
func PivotPainterFloatAsInt(f float32) int {
	return int(mediaexr.Float32ToHalf(f)) - 1024
}

// PivotPainterUV returns the TEXCOORD_1 value of element index: the centre of its texel in a width x height texture, rows top-down.
func PivotPainterUV(index, width, height int) math3d.Vec2 {
	x, y := index%width, index/width
	return math3d.Vec2{
		X: float32((float64(x) + 0.5) / float64(width)),
		Y: float32((float64(y) + 0.5) / float64(height)),
	}
}

// PivotPainterIndex decodes PivotPainterUV back to the element index.
func PivotPainterIndex(uv math3d.Vec2, width, height int) int {
	x := int(math.Floor(float64(uv.X) * float64(width)))
	y := int(math.Floor(float64(uv.Y) * float64(height)))
	return y*width + x
}

type ppElement struct {
	verts  [][3]float64
	tris   [][3][3]float64
	bmin   [3]float64
	bmax   [3]float64
	size   float64
	parent int
	depth  int
}

// buildPivotPainter links the islands of every part into a hierarchy, writes each vertex's element texel into TEXCOORD_1 and renders both textures.
func buildPivotPainter(parts []foliagePartData, vertIslands [][]int, islandBase []int, total int) (*PivotPainterReport, error) {
	if total > pivotPainterMaxElements {
		return nil, fmt.Errorf("foliage: %d elements exceed the %d a Pivot Painter texture can index", total, pivotPainterMaxElements)
	}
	els := make([]ppElement, total)
	for i := range els {
		els[i].bmin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		els[i].bmax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	}
	for pi := range parts {
		pd := &parts[pi]
		for vi, wp := range pd.wPos {
			e := &els[islandBase[pi]+vertIslands[pi][vi]]
			e.verts = append(e.verts, wp)
			for a := range 3 {
				e.bmin[a] = min(e.bmin[a], wp[a])
				e.bmax[a] = max(e.bmax[a], wp[a])
			}
		}
		foliageForEachTri(&pd.part.Mesh, func(i0, i1, i2 int) {
			e := &els[islandBase[pi]+vertIslands[pi][i0]]
			e.tris = append(e.tris, [3][3]float64{pd.wPos[i0], pd.wPos[i1], pd.wPos[i2]})
		})
	}

	sceneMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	sceneMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range els {
		e := &els[i]
		for a := range 3 {
			sceneMin[a] = min(sceneMin[a], e.bmin[a])
			sceneMax[a] = max(sceneMax[a], e.bmax[a])
		}
		e.size = math.Sqrt(ppDistSq(e.bmin, e.bmax))
	}
	eps := 1e-6 * max(math.Sqrt(ppDistSq(sceneMin, sceneMax)), 1e-9)

	// Roots stand on the ground: their lowest point is the scene's lowest point.
	assigned := make([]bool, total)
	best := make([]float64, total)
	bestP := make([]int, total)
	for i := range els {
		best[i] = math.Inf(1)
		bestP[i] = -1
	}
	var frontier []int
	for i := range els {
		if els[i].bmin[1] <= sceneMin[1]+eps {
			assigned[i] = true
			els[i].parent = i
			els[i].depth = 0
			frontier = append(frontier, i)
		}
	}

	// Grow the tree outward Prim-style: the unassigned element nearest any assigned element of depth < 3 attaches to it.
	relax := func(p int) {
		if els[p].depth >= PivotPainterMaxDepth {
			return
		}
		for e := range els {
			if assigned[e] {
				continue
			}
			if ppBoxDistSq(els[e].bmin, els[e].bmax, els[p].bmin, els[p].bmax) > (best[e]+eps)*(best[e]+eps) {
				continue
			}
			d := math.Sqrt(ppElementDistSq(els[e].verts, &els[p], nil))
			switch {
			case d < best[e]-eps:
				best[e], bestP[e] = d, p
			case d <= best[e]+eps && els[p].depth > els[bestP[e]].depth:
				// An element touching a branch and the trunk alike belongs to the more specific branch.
				best[e], bestP[e] = d, p
			}
		}
	}
	for _, r := range frontier {
		relax(r)
	}
	for {
		pick := -1
		for e := range els {
			if assigned[e] || bestP[e] < 0 {
				continue
			}
			if pick < 0 || best[e] < best[pick]-eps || (best[e] <= best[pick]+eps && els[e].size > els[pick].size+eps) {
				// Among equally near elements the larger attaches first, so a branch is in place before its leaves.
				pick = e
			}
		}
		if pick < 0 {
			break
		}
		assigned[pick] = true
		els[pick].parent = bestP[pick]
		els[pick].depth = els[bestP[pick]].depth + 1
		relax(pick)
	}

	rep := &PivotPainterReport{Elements: make([]PivotPainterElement, total)}
	for i := range els {
		e := &els[i]
		var pivot [3]float64
		if e.parent == i {
			pivot = ppRootPivot(e, eps)
		} else {
			pivot = ppAttachPivot(e, &els[e.parent], eps)
		}
		axis := ppLongAxis(e.verts, pivot)
		extent := 0.0
		for _, v := range e.verts {
			extent = max(extent, (v[0]-pivot[0])*axis[0]+(v[1]-pivot[1])*axis[1]+(v[2]-pivot[2])*axis[2])
		}
		rep.MaxDepth = max(rep.MaxDepth, e.depth)
		rep.Elements[i] = PivotPainterElement{
			Index:    i,
			Parent:   e.parent,
			Depth:    e.depth,
			Vertices: len(e.verts),
			Pivot:    pivot,
			XAxis:    axis,
			Extent:   extent,
		}
	}

	w := max(1, int(math.Ceil(math.Sqrt(float64(total)))))
	h := max(1, (total+w-1)/w)
	rep.Width, rep.Height = w, h
	rep.PivotPos = mediaexr.NewLinearImage(w, h)
	rep.XVector = mediaexr.NewLinearImage(w, h)
	for _, el := range rep.Elements {
		x, y := el.Index%w, el.Index/w
		rep.PivotPos.Set(x, y, [4]float32{float32(el.Pivot[0]), float32(el.Pivot[1]), float32(el.Pivot[2]), PivotPainterIntAsFloat(el.Parent)})
		rep.XVector.Set(x, y, [4]float32{float32(el.XAxis[0]), float32(el.XAxis[1]), float32(el.XAxis[2]), float32(el.Extent)})
	}

	for pi := range parts {
		m := &parts[pi].part.Mesh
		n := len(m.Positions)
		uv2s := make([]math3d.Vec2, n)
		for vi := range n {
			uv2s[vi] = PivotPainterUV(islandBase[pi]+vertIslands[pi][vi], w, h)
		}
		m.UV2s = uv2s
		if len(m.UVs) != n {
			m.UVs = make([]math3d.Vec2, n)
		}
	}
	return rep, nil
}

// ppRootPivot is the centre of a root element's lowest vertices, where it meets the ground.
func ppRootPivot(e *ppElement, eps float64) [3]float64 {
	tol := max(eps, 0.02*e.size)
	var sum [3]float64
	n := 0
	for _, v := range e.verts {
		if v[1] <= e.bmin[1]+tol {
			sum[0], sum[1], sum[2] = sum[0]+v[0], sum[1]+v[1], sum[2]+v[2]
			n++
		}
	}
	return [3]float64{sum[0] / float64(n), sum[1] / float64(n), sum[2] / float64(n)}
}

// ppAttachPivot is the centre of the element's vertices nearest its parent's surface: the base of a branch, the stem edge of a leaf.
func ppAttachPivot(e, parent *ppElement, eps float64) [3]float64 {
	dists := make([]float64, len(e.verts))
	dmin := math.Sqrt(ppElementDistSq(e.verts, parent, dists))
	tol := max(eps, 0.02*e.size)
	var sum [3]float64
	n := 0
	for i, v := range e.verts {
		if math.Sqrt(dists[i]) <= dmin+tol {
			sum[0], sum[1], sum[2] = sum[0]+v[0], sum[1]+v[1], sum[2]+v[2]
			n++
		}
	}
	return [3]float64{sum[0] / float64(n), sum[1] / float64(n), sum[2] / float64(n)}
}

// ppElementDistSq is the smallest squared distance from any of verts to p's surface (its vertices when it has no triangles); dists, when given, receives each vertex's.
func ppElementDistSq(verts [][3]float64, p *ppElement, dists []float64) float64 {
	best := math.Inf(1)
	for i, v := range verts {
		d := math.Inf(1)
		if len(p.tris) > 0 {
			for _, t := range p.tris {
				ds, _, _, _ := authormeshchair.ClosestPointOnTriangle(v, t[0], t[1], t[2])
				d = min(d, ds)
			}
		} else {
			for _, q := range p.verts {
				d = min(d, ppDistSq(v, q))
			}
		}
		if dists != nil {
			dists[i] = d
		}
		best = min(best, d)
	}
	return best
}

// ppLongAxis is the principal axis of the vertices, pointing from the pivot toward the element's bulk.
func ppLongAxis(verts [][3]float64, pivot [3]float64) [3]float64 {
	var c [3]float64
	for _, v := range verts {
		c[0], c[1], c[2] = c[0]+v[0], c[1]+v[1], c[2]+v[2]
	}
	inv := 1 / float64(len(verts))
	c = [3]float64{c[0] * inv, c[1] * inv, c[2] * inv}
	var cov [3][3]float64
	for _, v := range verts {
		d := [3]float64{v[0] - c[0], v[1] - c[1], v[2] - c[2]}
		for r := range 3 {
			for k := range 3 {
				cov[r][k] += d[r] * d[k]
			}
		}
	}
	vals, vecs := mbndJacobiSymmetric3x3(cov)
	col := 0
	for k := 1; k < 3; k++ {
		if vals[k] > vals[col]*(1+1e-9)+1e-18 {
			col = k
		}
	}
	axis := foliageNorm3([3]float64{vecs[0][col], vecs[1][col], vecs[2][col]}, [3]float64{0, 1, 0})
	// Orient toward the centroid, or toward the farthest vertex when the pivot sits at the centroid.
	dir := [3]float64{c[0] - pivot[0], c[1] - pivot[1], c[2] - pivot[2]}
	if ppDistSq(c, pivot) <= 1e-18 {
		far := 0.0
		for _, v := range verts {
			if d := ppDistSq(v, pivot); d > far {
				far, dir = d, [3]float64{v[0] - pivot[0], v[1] - pivot[1], v[2] - pivot[2]}
			}
		}
	}
	if axis[0]*dir[0]+axis[1]*dir[1]+axis[2]*dir[2] < 0 {
		axis = [3]float64{-axis[0], -axis[1], -axis[2]}
	}
	// Clear the sign of exact zeros so the texture bytes do not depend on rounding noise.
	for k := range 3 {
		if math.Abs(axis[k]) < 1e-12 {
			axis[k] = 0
		}
	}
	return axis
}

func ppDistSq(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func ppBoxDistSq(amin, amax, bmin, bmax [3]float64) float64 {
	var s float64
	for k := range 3 {
		if gap := max(bmin[k]-amax[k], amin[k]-bmax[k], 0); gap > 0 {
			s += gap * gap
		}
	}
	return s
}
