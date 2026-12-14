package author

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultLightmapUVResolution is the default target lightmap atlas resolution in pixels per side.
	DefaultLightmapUVResolution = 1024
	// DefaultLightmapUVMarginPx is the default gutter margin in pixels between packed charts and along the [0,1] border.
	DefaultLightmapUVMarginPx = 4
	// DefaultLightmapUVAngleDeg is the default normal angle threshold in degrees for planar chart partitioning (Blender Smart UV / Lightmap Pack default).
	DefaultLightmapUVAngleDeg = 66.0

	lmuvMinResolution  = 8
	lmuvMaxResolution  = 16384
	lmuvPosQuantScale  = 1e5
	lmuvPackEps        = 1e-6
	lmuvPackBinaryIter = 36
)

// LightmapUVOptions configures GenerateLightmapUV2.
type LightmapUVOptions struct {
	// Resolution is the target lightmap atlas resolution in pixels per side (defaults to 1024 when 0).
	Resolution int
	// MarginPx is the gutter margin in pixels between every pair of charts and along the [0,1] border (defaults to 4 when HasMargin is false and MarginPx == 0).
	MarginPx int
	// HasMargin indicates MarginPx was explicitly provided (allowing 0-pixel margins).
	HasMargin bool
	// AngleDeg is the maximum angle in degrees in (0, 90) between adjacent face normals in the same chart (defaults to 66.0 when 0).
	AngleDeg float64
	// Overwrite replaces existing TEXCOORD_1 when true; when false, primitives that already have TEXCOORD_1 are left untouched.
	Overwrite bool
}

// DefaultLightmapUVOptions returns Blender-style Lightmap Pack defaults (1024px, 4px margin, 66 deg, overwrite=true).
func DefaultLightmapUVOptions() LightmapUVOptions {
	return LightmapUVOptions{
		Resolution: DefaultLightmapUVResolution,
		MarginPx:   DefaultLightmapUVMarginPx,
		HasMargin:  true,
		AngleDeg:   DefaultLightmapUVAngleDeg,
		Overwrite:  true,
	}
}

// LightmapUVReport summarizes generated TEXCOORD_1 (UV2) lightmap packing metrics.
type LightmapUVReport struct {
	Charts             int     `json:"charts"`
	Resolution         int     `json:"resolution"`
	MarginPx           int     `json:"marginPx"`
	AngleDeg           float64 `json:"angleDeg"`
	Coverage           float64 `json:"coverage"`
	MinChartTexelGapPx float64 `json:"minChartTexelGapPx"`
	OutOfBoundsVerts   int     `json:"outOfBoundsVerts"`
	VerticesBefore     int     `json:"verticesBefore"`
	VerticesAfter      int     `json:"verticesAfter"`
	Triangles          int     `json:"triangles"`
	SkippedPrimitives  int     `json:"skippedPrimitives,omitempty"`
}

type lmuvPartRef struct {
	drawable *scenemodel.Drawable
	partIdx  int
	hadUV0   bool
	charts   []int // global chart index per output vertex
}

type lmuvChart struct {
	partRefIdx int
	verts      []int        // output vertex indices in the part mesh
	pts        [][2]float64 // OBB-aligned local 2D coordinates in world metres, origin at (0,0)
	width      float64
	height     float64
	worldArea  float64
}

type lmuvPlacement struct {
	x       float64
	y       float64
	rotated bool
}

type lmuvPosKey struct {
	x, y, z int64
}

type lmuvEdgeKey struct {
	a, b lmuvPosKey
}

// GenerateLightmapUV2 partitions all mesh primitives in b into angle-bounded planar charts,
// projects each chart orthographically with minimum-area OBB alignment, and packs all charts
// into strictly non-overlapping [0, 1] x [0, 1] TEXCOORD_1 (UV2) coordinates with uniform
// world-space texel density and exact pixel gutter margins. Existing TEXCOORD_0 (UVs),
// normals, tangents, colors, skinning, and morph targets are preserved intact.
func GenerateLightmapUV2(b *scenemodel.Built, opts LightmapUVOptions) (LightmapUVReport, error) {
	if b == nil {
		return LightmapUVReport{}, errors.New("lightmapuv: nil built scene")
	}
	res, marginPx, angleDeg, err := lmuvNormalizeOptions(opts)
	if err != nil {
		return LightmapUVReport{}, err
	}

	var (
		refs              []lmuvPartRef
		allCharts         []lmuvChart
		totalVertsBefore  int
		totalVertsAfter   int
		totalTriangles    int
		skippedPrimitives int
		foundAnyGeom      bool
	)

	cosLimit := math.Cos(angleDeg * math.Pi / 180.0)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nOrig := len(p.Mesh.Positions)
			triCount := lmuvTriCount(&p.Mesh)
			if nOrig < 3 || triCount == 0 {
				continue
			}
			foundAnyGeom = true
			totalVertsBefore += nOrig
			totalTriangles += triCount

			if !opts.Overwrite && len(p.Mesh.UV2s) == nOrig && nOrig > 0 {
				skippedPrimitives++
				totalVertsAfter += nOrig
				continue
			}

			worldPos := make([]math3d.Vec3, nOrig)
			for i, pos := range p.Mesh.Positions {
				worldPos[i] = wm.TransformPoint(pos)
			}

			tris := lmuvExtractTriangles(&p.Mesh)
			triNormals, triAreas := lmuvComputeTriNormals(worldPos, tris)
			triChart, numCharts := lmuvPartitionCharts(worldPos, tris, triNormals, triAreas, cosLimit)

			chartMeta := lmuvProjectCharts(worldPos, tris, triNormals, triAreas, triChart, numCharts)

			outMesh, srcIdx, vertLocalChart, hadUV0 := lmuvSplitVerticesForCharts(&p.Mesh, tris, triChart)
			p.Mesh = outMesh
			if srcIdx != nil {
				p.VertexColors = lmuvExpandVec4(p.VertexColors, srcIdx, nOrig)
				if p.Skin != nil {
					p.Skin = lmuvExpandSkin(p.Skin, srcIdx)
				}
				if targets := d.MorphTargets(pi); len(targets) > 0 {
					expanded := lmuvExpandMorphTargets(targets, srcIdx, nOrig)
					if err := d.SetMorphTargets(pi, expanded); err != nil {
						return LightmapUVReport{}, fmt.Errorf("lightmapuv: %s part %d morph targets: %w", d.Object, pi, err)
					}
				}
			}

			totalVertsAfter += len(p.Mesh.Positions)

			refIdx := len(refs)
			baseChartIdx := len(allCharts)
			vertGlobalChart := make([]int, len(vertLocalChart))
			for v, lc := range vertLocalChart {
				vertGlobalChart[v] = baseChartIdx + lc
			}
			refs = append(refs, lmuvPartRef{
				drawable: d,
				partIdx:  pi,
				hadUV0:   hadUV0,
				charts:   vertGlobalChart,
			})

			// Collect per-chart vertex lists and local projected 2D coordinates.
			partCharts := make([]lmuvChart, numCharts)
			for lc := range numCharts {
				partCharts[lc] = lmuvChart{
					partRefIdx: refIdx,
					width:      chartMeta[lc].width,
					height:     chartMeta[lc].height,
					worldArea:  chartMeta[lc].worldArea,
				}
			}
			// Map each output vertex to its projected 2D coordinate using the local chart basis.
			for v := range len(p.Mesh.Positions) {
				lc := vertLocalChart[v]
				origV := v
				if srcIdx != nil {
					origV = srcIdx[v]
				}
				pt := lmuvProjectPoint(worldPos[origV], chartMeta[lc])
				partCharts[lc].verts = append(partCharts[lc].verts, v)
				partCharts[lc].pts = append(partCharts[lc].pts, pt)
			}
			allCharts = append(allCharts, partCharts...)
		}
	}

	if !foundAnyGeom {
		return LightmapUVReport{}, errors.New("lightmapuv: no mesh geometry found")
	}

	rep := LightmapUVReport{
		Charts:            len(allCharts),
		Resolution:        res,
		MarginPx:          marginPx,
		AngleDeg:          angleDeg,
		VerticesBefore:    totalVertsBefore,
		VerticesAfter:     totalVertsAfter,
		Triangles:         totalTriangles,
		SkippedPrimitives: skippedPrimitives,
	}

	if len(allCharts) == 0 {
		return rep, nil
	}

	padUV := float64(marginPx) / float64(res)
	packPad := padUV
	if padUV > 0 {
		packPad = padUV + lmuvPackEps
	}
	scale, placements, err := lmuvPackCharts(allCharts, padUV, packPad)
	if err != nil {
		return LightmapUVReport{}, fmt.Errorf("lightmapuv: %w", err)
	}

	// Write packed UV2 coordinates into each mesh's UV2s slice, preserving UVs (TEXCOORD_0).
	for _, ref := range refs {
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		m.UV2s = make([]math3d.Vec2, len(m.Positions))
	}

	chartBoxes := make([][4]float64, len(allCharts))
	for ci, ch := range allCharts {
		pl := placements[ci]
		ref := refs[ch.partRefIdx]
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for i, v := range ch.verts {
			px := ch.pts[i][0] * scale
			py := ch.pts[i][1] * scale
			var u, vv float64
			if pl.rotated {
				u = packPad + pl.x + py
				vv = packPad + pl.y + px
			} else {
				u = packPad + pl.x + px
				vv = packPad + pl.y + py
			}
			// Clamp tiny floating-point overshoot strictly inside [0, 1].
			if u < 0 && u > -1e-6 {
				u = 0
			} else if u > 1 && u < 1+1e-6 {
				u = 1
			}
			if vv < 0 && vv > -1e-6 {
				vv = 0
			} else if vv > 1 && vv < 1+1e-6 {
				vv = 1
			}
			uv2 := math3d.Vec2{X: float32(u), Y: float32(vv)}
			m.UV2s[v] = uv2
			fu, fv := float64(uv2.X), float64(uv2.Y)
			box[0] = min(box[0], fu)
			box[1] = min(box[1], fv)
			box[2] = max(box[2], fu)
			box[3] = max(box[3], fv)
		}
		chartBoxes[ci] = box
	}

	// Ensure glTF 2.0 TEXCOORD_1 export succeeds for primitives that had no TEXCOORD_0 at all:
	// preserve existing TEXCOORD_0 100% untouched, and only synthesize zero TEXCOORD_0 when absent.
	for _, ref := range refs {
		if !ref.hadUV0 {
			m := &ref.drawable.Parts[ref.partIdx].Mesh
			m.UVs = make([]math3d.Vec2, len(m.Positions))
		}
	}

	// Compute exact coverage, out-of-bounds count, and minimum chart/border texel gap.
	var totalUVArea float64
	outOfBounds := 0
	for _, ref := range refs {
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		for _, uv2 := range m.UV2s {
			u, v := float64(uv2.X), float64(uv2.Y)
			if math.IsNaN(u) || math.IsInf(u, 0) || math.IsNaN(v) || math.IsInf(v, 0) || u < 0 || u > 1 || v < 0 || v > 1 {
				outOfBounds++
			}
		}
		tris := lmuvExtractTriangles(m)
		for _, tri := range tris {
			a, bb, c := m.UV2s[tri[0]], m.UV2s[tri[1]], m.UV2s[tri[2]]
			area := 0.5 * math.Abs(float64(bb.X-a.X)*float64(c.Y-a.Y)-float64(bb.Y-a.Y)*float64(c.X-a.X))
			totalUVArea += area
		}
	}

	rep.Coverage = min(totalUVArea, 1.0)
	rep.OutOfBoundsVerts = outOfBounds
	rep.MinChartTexelGapPx = lmuvMinTexelGapPx(chartBoxes, res)
	return rep, nil
}

func lmuvNormalizeOptions(opts LightmapUVOptions) (res int, marginPx int, angleDeg float64, err error) {
	res = opts.Resolution
	if res == 0 {
		res = DefaultLightmapUVResolution
	}
	if res < lmuvMinResolution || res > lmuvMaxResolution {
		return 0, 0, 0, fmt.Errorf("lightmapuv: resolution must be in [%d, %d], got %d", lmuvMinResolution, lmuvMaxResolution, res)
	}

	marginPx = opts.MarginPx
	if !opts.HasMargin && marginPx == 0 {
		marginPx = DefaultLightmapUVMarginPx
	}
	if marginPx < 0 || marginPx*2 >= res {
		return 0, 0, 0, fmt.Errorf("lightmapuv: margin %d must be in [0, %d) for %dpx resolution", marginPx, res/2, res)
	}

	angleDeg = opts.AngleDeg
	if angleDeg == 0 {
		angleDeg = DefaultLightmapUVAngleDeg
	}
	if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg <= 0 || angleDeg >= 90 {
		return 0, 0, 0, fmt.Errorf("lightmapuv: angle must be in (0, 90) degrees, got %v", angleDeg)
	}
	return res, marginPx, angleDeg, nil
}

func lmuvTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func lmuvExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	indexed := len(m.Indices) >= 3
	nt := lmuvTriCount(m)
	tris := make([][3]int, 0, nt)
	for t := range nt {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		tris = append(tris, [3]int{i0, i1, i2})
	}
	return tris
}

func lmuvComputeTriNormals(pos []math3d.Vec3, tris [][3]int) ([]math3d.Vec3, []float64) {
	normals := make([]math3d.Vec3, len(tris))
	areas := make([]float64, len(tris))
	for i, tri := range tris {
		p0, p1, p2 := pos[tri[0]], pos[tri[1]], pos[tri[2]]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		mag := math.Sqrt(cx*cx + cy*cy + cz*cz)
		areas[i] = 0.5 * mag
		if mag > 1e-12 {
			normals[i] = math3d.Vec3{X: float32(cx / mag), Y: float32(cy / mag), Z: float32(cz / mag)}
		} else {
			normals[i] = math3d.Vec3{Y: 1}
		}
	}
	return normals, areas
}

func lmuvQuantizePos(p math3d.Vec3) lmuvPosKey {
	return lmuvPosKey{
		x: int64(math.Round(float64(p.X) * lmuvPosQuantScale)),
		y: int64(math.Round(float64(p.Y) * lmuvPosQuantScale)),
		z: int64(math.Round(float64(p.Z) * lmuvPosQuantScale)),
	}
}

func lmuvPosKeyLess(a, b lmuvPosKey) bool {
	if a.x != b.x {
		return a.x < b.x
	}
	if a.y != b.y {
		return a.y < b.y
	}
	return a.z < b.z
}

func lmuvMakeEdgeKey(a, b lmuvPosKey) lmuvEdgeKey {
	if lmuvPosKeyLess(b, a) {
		return lmuvEdgeKey{a: b, b: a}
	}
	return lmuvEdgeKey{a: a, b: b}
}

func lmuvDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

// lmuvPartitionCharts groups edge-adjacent triangles whose normals differ by <= angle
// (both pairwise and against the chart's area-weighted average normal to prevent curved shells from folding).
func lmuvPartitionCharts(pos []math3d.Vec3, tris [][3]int, normals []math3d.Vec3, areas []float64, cosLimit float64) ([]int, int) {
	nt := len(tris)
	if nt == 0 {
		return nil, 0
	}

	posKeys := make([]lmuvPosKey, len(pos))
	for i, p := range pos {
		posKeys[i] = lmuvQuantizePos(p)
	}

	edgeTris := make(map[lmuvEdgeKey][]int, nt*3/2)
	for ti, tri := range tris {
		k0, k1, k2 := posKeys[tri[0]], posKeys[tri[1]], posKeys[tri[2]]
		for _, ek := range [3]lmuvEdgeKey{
			lmuvMakeEdgeKey(k0, k1),
			lmuvMakeEdgeKey(k1, k2),
			lmuvMakeEdgeKey(k2, k0),
		} {
			edgeTris[ek] = append(edgeTris[ek], ti)
		}
	}

	adj := make([][]int, nt)
	for ti, tri := range tris {
		k0, k1, k2 := posKeys[tri[0]], posKeys[tri[1]], posKeys[tri[2]]
		for _, ek := range [3]lmuvEdgeKey{
			lmuvMakeEdgeKey(k0, k1),
			lmuvMakeEdgeKey(k1, k2),
			lmuvMakeEdgeKey(k2, k0),
		} {
			for _, nb := range edgeTris[ek] {
				if nb != ti {
					adj[ti] = append(adj[ti], nb)
				}
			}
		}
		if len(adj[ti]) > 1 {
			slices.Sort(adj[ti])
			adj[ti] = slices.Compact(adj[ti])
		}
	}

	// Seed largest triangles first for stable, deterministic chart growth.
	order := make([]int, nt)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if areas[a] != areas[b] {
			if areas[a] > areas[b] {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})

	triChart := make([]int, nt)
	for i := range triChart {
		triChart[i] = -1
	}

	numCharts := 0
	queue := make([]int, 0, 64)
	for _, seed := range order {
		if triChart[seed] >= 0 {
			continue
		}
		cid := numCharts
		numCharts++
		triChart[seed] = cid
		w := max(areas[seed], 1e-12)
		sumNX := float64(normals[seed].X) * w
		sumNY := float64(normals[seed].Y) * w
		sumNZ := float64(normals[seed].Z) * w

		queue = append(queue[:0], seed)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			curN := normals[cur]
			avgMag := math.Sqrt(sumNX*sumNX + sumNY*sumNY + sumNZ*sumNZ)
			var avgN math3d.Vec3
			if avgMag > 1e-12 {
				avgN = math3d.Vec3{X: float32(sumNX / avgMag), Y: float32(sumNY / avgMag), Z: float32(sumNZ / avgMag)}
			} else {
				avgN = curN
			}
			for _, nb := range adj[cur] {
				if triChart[nb] >= 0 {
					continue
				}
				nbN := normals[nb]
				if lmuvDot3(curN, nbN) < cosLimit || lmuvDot3(avgN, nbN) < cosLimit {
					continue
				}
				triChart[nb] = cid
				nw := max(areas[nb], 1e-12)
				sumNX += float64(nbN.X) * nw
				sumNY += float64(nbN.Y) * nw
				sumNZ += float64(nbN.Z) * nw
				queue = append(queue, nb)
			}
		}
	}
	return triChart, numCharts
}

type lmuvChartProj struct {
	uAxis     [3]float64
	vAxis     [3]float64
	cosRot    float64
	sinRot    float64
	minU      float64
	minV      float64
	width     float64
	height    float64
	worldArea float64
}

func lmuvProjectPoint(p math3d.Vec3, proj lmuvChartProj) [2]float64 {
	px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
	u0 := px*proj.uAxis[0] + py*proj.uAxis[1] + pz*proj.uAxis[2]
	v0 := px*proj.vAxis[0] + py*proj.vAxis[1] + pz*proj.vAxis[2]
	ru := u0*proj.cosRot - v0*proj.sinRot - proj.minU
	rv := u0*proj.sinRot + v0*proj.cosRot - proj.minV
	if ru < 0 && ru > -1e-9 {
		ru = 0
	}
	if rv < 0 && rv > -1e-9 {
		rv = 0
	}
	return [2]float64{ru, rv}
}

func lmuvProjectCharts(pos []math3d.Vec3, tris [][3]int, normals []math3d.Vec3, areas []float64, triChart []int, numCharts int) []lmuvChartProj {
	sumN := make([][3]float64, numCharts)
	chartArea := make([]float64, numCharts)
	chartVertSets := make([]map[int]struct{}, numCharts)
	for i := range numCharts {
		chartVertSets[i] = make(map[int]struct{})
	}
	for ti, tri := range tris {
		cid := triChart[ti]
		w := max(areas[ti], 1e-12)
		sumN[cid][0] += float64(normals[ti].X) * w
		sumN[cid][1] += float64(normals[ti].Y) * w
		sumN[cid][2] += float64(normals[ti].Z) * w
		chartArea[cid] += areas[ti]
		chartVertSets[cid][tri[0]] = struct{}{}
		chartVertSets[cid][tri[1]] = struct{}{}
		chartVertSets[cid][tri[2]] = struct{}{}
	}

	projs := make([]lmuvChartProj, numCharts)
	for cid := range numCharts {
		nx, ny, nz := sumN[cid][0], sumN[cid][1], sumN[cid][2]
		mag := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if mag > 1e-12 {
			nx, ny, nz = nx/mag, ny/mag, nz/mag
		} else {
			nx, ny, nz = 0, 1, 0
		}
		// Orthonormal basis (uAxis, vAxis) on the plane perpendicular to avgN.
		var ref [3]float64
		if math.Abs(ny) < 0.9 {
			ref = [3]float64{0, 1, 0}
		} else {
			ref = [3]float64{1, 0, 0}
		}
		ux := ref[1]*nz - ref[2]*ny
		uy := ref[2]*nx - ref[0]*nz
		uz := ref[0]*ny - ref[1]*nx
		umag := math.Sqrt(ux*ux + uy*uy + uz*uz)
		if umag > 1e-12 {
			ux, uy, uz = ux/umag, uy/umag, uz/umag
		} else {
			ux, uy, uz = 1, 0, 0
		}
		vx := ny*uz - nz*uy
		vy := nz*ux - nx*uz
		vz := nx*uy - ny*ux

		verts := make([]int, 0, len(chartVertSets[cid]))
		for v := range chartVertSets[cid] {
			verts = append(verts, v)
		}
		slices.Sort(verts)

		rawPts := make([][2]float64, len(verts))
		for i, v := range verts {
			p := pos[v]
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			rawPts[i] = [2]float64{
				px*ux + py*uy + pz*uz,
				px*vx + py*vy + pz*vz,
			}
		}

		angle := lmuvMinAreaOBBAngle(rawPts)
		cosR, sinR := math.Cos(angle), math.Sin(angle)
		minU, minV := math.Inf(1), math.Inf(1)
		maxU, maxV := math.Inf(-1), math.Inf(-1)
		for _, pt := range rawPts {
			ru := pt[0]*cosR - pt[1]*sinR
			rv := pt[0]*sinR + pt[1]*cosR
			minU = min(minU, ru)
			minV = min(minV, rv)
			maxU = max(maxU, ru)
			maxV = max(maxV, rv)
		}
		if math.IsInf(minU, 1) {
			minU, minV, maxU, maxV = 0, 0, 0, 0
		}
		w := max(maxU-minU, 1e-6)
		h := max(maxV-minV, 1e-6)
		projs[cid] = lmuvChartProj{
			uAxis:     [3]float64{ux, uy, uz},
			vAxis:     [3]float64{vx, vy, vz},
			cosRot:    cosR,
			sinRot:    sinR,
			minU:      minU,
			minV:      minV,
			width:     w,
			height:    h,
			worldArea: chartArea[cid],
		}
	}
	return projs
}

// lmuvMinAreaOBBAngle finds the rotation angle (in radians) that minimizes the
// axis-aligned bounding box area of pts using its 2D convex hull edges.
func lmuvMinAreaOBBAngle(pts [][2]float64) float64 {
	if len(pts) < 2 {
		return 0
	}
	hull := lmuvConvexHull2D(pts)
	if len(hull) < 2 {
		return 0
	}
	bestAngle := 0.0
	bestArea := math.Inf(1)
	evalAngle := func(angle float64) {
		c, s := math.Cos(angle), math.Sin(angle)
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, p := range hull {
			rx := p[0]*c - p[1]*s
			ry := p[0]*s + p[1]*c
			minX = min(minX, rx)
			minY = min(minY, ry)
			maxX = max(maxX, rx)
			maxY = max(maxY, ry)
		}
		area := (maxX - minX) * (maxY - minY)
		if area+1e-12 < bestArea {
			bestArea = area
			bestAngle = angle
		}
	}
	evalAngle(0)
	for i := range hull {
		a := hull[i]
		b := hull[(i+1)%len(hull)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		if dx*dx+dy*dy < 1e-18 {
			continue
		}
		evalAngle(-math.Atan2(dy, dx))
	}
	return bestAngle
}

func lmuvConvexHull2D(pts [][2]float64) [][2]float64 {
	sorted := slices.Clone(pts)
	slices.SortFunc(sorted, func(a, b [2]float64) int {
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		return cmp.Compare(a[1], b[1])
	})
	// Deduplicate identical points.
	uniq := sorted[:0]
	for _, p := range sorted {
		if len(uniq) > 0 && math.Abs(uniq[len(uniq)-1][0]-p[0]) < 1e-12 && math.Abs(uniq[len(uniq)-1][1]-p[1]) < 1e-12 {
			continue
		}
		uniq = append(uniq, p)
	}
	if len(uniq) <= 2 {
		return uniq
	}
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	lower := make([][2]float64, 0, len(uniq))
	for _, p := range uniq {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	upper := make([][2]float64, 0, len(uniq))
	for i := len(uniq) - 1; i >= 0; i-- {
		p := uniq[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

// lmuvSplitVerticesForCharts duplicates vertices only where a vertex is shared
// across two or more distinct lightmap charts, preserving all vertex attributes.
func lmuvSplitVerticesForCharts(m *render3d.Mesh, tris [][3]int, triChart []int) (out render3d.Mesh, srcIdx []int, vertChart []int, hadUV0 bool) {
	nOrig := len(m.Positions)
	hasNorm := len(m.Normals) == nOrig && nOrig > 0
	hasTan := len(m.Tangents) == nOrig && nOrig > 0
	hadUV0 = len(m.UVs) == nOrig && nOrig > 0
	hasColor := len(m.Colors) == nOrig && nOrig > 0
	hasLinearColor := len(m.LinearColors) == nOrig && nOrig > 0

	// Fast path: check if every referenced vertex belongs to at most one chart.
	firstChart := make([]int, nOrig)
	for i := range firstChart {
		firstChart[i] = -1
	}
	needsSplit := false
	for ti, tri := range tris {
		cid := triChart[ti]
		for _, v := range tri {
			if firstChart[v] == -1 {
				firstChart[v] = cid
			} else if firstChart[v] != cid {
				needsSplit = true
			}
		}
	}

	if !needsSplit && len(m.Indices) == len(tris)*3 {
		out = *m
		vertChart = make([]int, nOrig)
		for i, cid := range firstChart {
			if cid < 0 {
				vertChart[i] = 0
			} else {
				vertChart[i] = cid
			}
		}
		return out, nil, vertChart, hadUV0
	}

	type splitKey struct {
		src   int
		chart int
	}
	welded := make(map[splitKey]uint32, nOrig)
	out.Positions = make([]math3d.Vec3, 0, nOrig)
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nOrig)
	}
	if hasTan {
		out.Tangents = make([]math3d.Vec4, 0, nOrig)
	}
	if hadUV0 {
		out.UVs = make([]math3d.Vec2, 0, nOrig)
	}
	if hasColor {
		out.Colors = make([]core.Color, 0, nOrig)
	}
	if hasLinearColor {
		out.LinearColors = make([]math3d.Vec4, 0, nOrig)
	}
	out.Indices = make([]uint32, 0, len(tris)*3)
	srcIdx = make([]int, 0, nOrig)
	vertChart = make([]int, 0, nOrig)

	for ti, tri := range tris {
		cid := triChart[ti]
		for _, src := range tri {
			key := splitKey{src: src, chart: cid}
			if idx, ok := welded[key]; ok {
				out.Indices = append(out.Indices, idx)
				continue
			}
			newIdx := uint32(len(out.Positions))
			welded[key] = newIdx
			srcIdx = append(srcIdx, src)
			vertChart = append(vertChart, cid)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasTan {
				out.Tangents = append(out.Tangents, m.Tangents[src])
			}
			if hadUV0 {
				out.UVs = append(out.UVs, m.UVs[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			if hasLinearColor {
				out.LinearColors = append(out.LinearColors, m.LinearColors[src])
			}
			out.Indices = append(out.Indices, newIdx)
		}
	}
	return out, srcIdx, vertChart, hadUV0
}

func lmuvExpandVec4(in []math3d.Vec4, srcIdx []int, origN int) []math3d.Vec4 {
	if len(in) != origN || origN == 0 {
		return in
	}
	out := make([]math3d.Vec4, len(srcIdx))
	for i, src := range srcIdx {
		out[i] = in[src]
	}
	return out
}

func lmuvExpandSkin(s *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
	if s == nil {
		return nil
	}
	out := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(srcIdx)),
		Weights: make([]math3d.Vec4, len(srcIdx)),
	}
	for i, src := range srcIdx {
		if src < len(s.Joints) {
			out.Joints[i] = s.Joints[src]
		}
		if src < len(s.Weights) {
			out.Weights[i] = s.Weights[src]
		}
	}
	return out
}

func lmuvExpandMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, origN int) []scenemodel.MorphTarget {
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, mt := range targets {
		cp := scenemodel.MorphTarget{Name: mt.Name}
		if len(mt.Positions) == origN {
			cp.Positions = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Positions[i] = mt.Positions[src]
			}
		}
		if len(mt.Normals) == origN {
			cp.Normals = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Normals[i] = mt.Normals[src]
			}
		}
		out[ti] = cp
	}
	return out
}

type lmuvSkylineSeg struct {
	x float64
	y float64
	w float64
}

// lmuvPackCharts finds the maximum uniform world-to-UV scale factor s such that all charts
// fit inside [packPad, 1-packPad]^2 with at least packPad gutter between every pair of charts.
func lmuvPackCharts(charts []lmuvChart, padUV, packPad float64) (float64, []lmuvPlacement, error) {
	n := len(charts)
	if n == 0 {
		return 1, nil, nil
	}
	binSize := 1.0 - packPad
	usable := 1.0 - 2.0*packPad
	if usable <= 0 {
		return 0, nil, fmt.Errorf("margin leaves no usable atlas area")
	}

	// Deterministic chart ordering: largest dimension descending, then bounding area descending, then index.
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		ma := max(charts[a].width, charts[a].height)
		mb := max(charts[b].width, charts[b].height)
		if ma != mb {
			if ma > mb {
				return -1
			}
			return 1
		}
		aa := charts[a].width * charts[a].height
		ab := charts[b].width * charts[b].height
		if aa != ab {
			if aa > ab {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})

	var sumRectArea, maxDim float64
	for _, ch := range charts {
		sumRectArea += ch.width * ch.height
		maxDim = max(maxDim, max(ch.width, ch.height))
	}
	hi := usable / max(maxDim, 1e-9)
	if sumRectArea > 1e-18 {
		areaBound := usable / math.Sqrt(sumRectArea)
		hi = min(hi, areaBound)
	}

	// Quick feasibility check at tiny scale.
	if _, ok := lmuvTrySkylinePack(charts, order, 1e-9, packPad, binSize); !ok {
		return 0, nil, fmt.Errorf("%d charts cannot fit with margin %.4f UV", n, padUV)
	}

	lo := 0.0
	if bestPl, ok := lmuvTrySkylinePack(charts, order, hi, packPad, binSize); ok {
		return hi, bestPl, nil
	}
	for range lmuvPackBinaryIter {
		mid := 0.5 * (lo + hi)
		if _, ok := lmuvTrySkylinePack(charts, order, mid, packPad, binSize); ok {
			lo = mid
		} else {
			hi = mid
		}
	}
	placements, ok := lmuvTrySkylinePack(charts, order, lo, packPad, binSize)
	if !ok {
		return 0, nil, fmt.Errorf("failed to pack %d charts", n)
	}
	return lo, placements, nil
}

func lmuvTrySkylinePack(charts []lmuvChart, order []int, scale, pad, binSize float64) ([]lmuvPlacement, bool) {
	skyline := make([]lmuvSkylineSeg, 1, 32)
	skyline[0] = lmuvSkylineSeg{x: 0, y: 0, w: binSize}
	placements := make([]lmuvPlacement, len(charts))

	for _, ci := range order {
		ch := charts[ci]
		rw0 := ch.width*scale + pad
		rh0 := ch.height*scale + pad
		rw1 := ch.height*scale + pad
		rh1 := ch.width*scale + pad

		bestIdx := -1
		bestX := 0.0
		bestY := math.Inf(1)
		bestTop := math.Inf(1)
		bestW := 0.0
		bestH := 0.0
		bestRot := false

		for rot := range 2 {
			rw, rh := rw0, rh0
			if rot == 1 {
				if math.Abs(rw0-rw1) < 1e-12 && math.Abs(rh0-rh1) < 1e-12 {
					continue
				}
				rw, rh = rw1, rh1
			}
			for i := range skyline {
				x := skyline[i].x
				if x+rw > binSize+1e-12 {
					continue
				}
				y, fits := lmuvSkylineFitY(skyline, i, rw, binSize)
				if !fits || y+rh > binSize+1e-12 {
					continue
				}
				top := y + rh
				if top+1e-12 < bestTop ||
					(math.Abs(top-bestTop) <= 1e-12 && (y+1e-12 < bestY || (math.Abs(y-bestY) <= 1e-12 && x < bestX))) {
					bestIdx = i
					bestX = x
					bestY = y
					bestTop = top
					bestW = rw
					bestH = rh
					bestRot = rot == 1
				}
			}
		}
		if bestIdx < 0 {
			return nil, false
		}
		placements[ci] = lmuvPlacement{x: bestX, y: bestY, rotated: bestRot}
		skyline = lmuvSkylineInsert(skyline, bestIdx, bestX, bestY+bestH, bestW)
	}
	return placements, true
}

func lmuvSkylineFitY(skyline []lmuvSkylineSeg, startIdx int, width, binSize float64) (float64, bool) {
	x := skyline[startIdx].x
	if x+width > binSize+1e-12 {
		return 0, false
	}
	rem := width
	maxY := skyline[startIdx].y
	for i := startIdx; i < len(skyline) && rem > 1e-12; i++ {
		if skyline[i].y > maxY {
			maxY = skyline[i].y
		}
		rem -= skyline[i].w
	}
	if rem > 1e-11 {
		return 0, false
	}
	return maxY, true
}

func lmuvSkylineInsert(skyline []lmuvSkylineSeg, idx int, x, newY, width float64) []lmuvSkylineSeg {
	newSeg := lmuvSkylineSeg{x: x, y: newY, w: width}
	// Insert newSeg at idx.
	skyline = append(skyline, lmuvSkylineSeg{})
	copy(skyline[idx+1:], skyline[idx:])
	skyline[idx] = newSeg

	// Clip or remove subsequent segments covered by [x, x+width].
	right := x + width
	for i := idx + 1; i < len(skyline); {
		seg := skyline[i]
		if seg.x < right-1e-12 {
			overlap := right - seg.x
			if overlap >= seg.w-1e-12 {
				skyline = append(skyline[:i], skyline[i+1:]...)
				continue
			}
			skyline[i].x += overlap
			skyline[i].w -= overlap
			break
		}
		break
	}

	// Merge adjacent segments with identical height.
	for i := 0; i+1 < len(skyline); {
		if math.Abs(skyline[i].y-skyline[i+1].y) <= 1e-12 {
			skyline[i].w += skyline[i+1].w
			skyline = append(skyline[:i+1], skyline[i+2:]...)
			continue
		}
		i++
	}
	return skyline
}

func lmuvMinTexelGapPx(boxes [][4]float64, res int) float64 {
	if len(boxes) == 0 {
		return 0
	}
	minGapUV := math.Inf(1)
	// Border gaps.
	for _, b := range boxes {
		minGapUV = min(minGapUV, b[0])
		minGapUV = min(minGapUV, b[1])
		minGapUV = min(minGapUV, 1.0-b[2])
		minGapUV = min(minGapUV, 1.0-b[3])
	}
	// Pairwise inter-chart AABB gaps.
	for i := range boxes {
		a := boxes[i]
		for j := i + 1; j < len(boxes); j++ {
			b := boxes[j]
			dx := max(0.0, max(a[0]-b[2], b[0]-a[2]))
			dy := max(0.0, max(a[1]-b[3], b[1]-a[3]))
			gap := math.Hypot(dx, dy)
			minGapUV = min(minGapUV, gap)
		}
	}
	if math.IsInf(minGapUV, 1) || minGapUV < 0 {
		return 0
	}
	return minGapUV * float64(res)
}
