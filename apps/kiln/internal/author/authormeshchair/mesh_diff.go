package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultMeshDiffSamples is the default number of area-weighted surface samples per direction.
	DefaultMeshDiffSamples = 4096
	// MinMeshDiffSamples is the minimum allowed sample count per direction.
	MinMeshDiffSamples = 1
	// MaxMeshDiffSamples is the maximum allowed sample count per direction.
	MaxMeshDiffSamples = 1_000_000
)

// MeshDiffOptions configures CompareMeshes.
type MeshDiffOptions struct {
	// Samples is the number of area-weighted surface samples evaluated in each direction
	// (ref -> cand and cand -> ref). Defaults to DefaultMeshDiffSamples (4096) when 0.
	Samples int
	// MaxError is an optional pass/fail threshold. When > 0, Passed is false if the measured
	// Hausdorff error exceeds MaxError (in world metres, or as a fraction of the reference
	// bounding-box diagonal when NormalizedThreshold is true).
	MaxError float64
	// NormalizedThreshold interprets MaxError as a fraction of the reference bounding-box
	// diagonal instead of world metres.
	NormalizedThreshold bool
	// BakeHeatmap writes per-vertex distance error onto cand's visible parts as COLOR_0
	// using a blue->cyan->green->yellow->red ramp normalized to MaxError (when > 0) or HausdorffMax.
	BakeHeatmap bool
}

// MeshDiffDirectionStats holds surface distance and normal deviation metrics for one direction.
type MeshDiffDirectionStats struct {
	HausdorffMax  float64 `json:"hausdorffMax"`
	RMSError      float64 `json:"rmsError"`
	MeanError     float64 `json:"meanError"`
	P95Error      float64 `json:"p95Error"`
	P99Error      float64 `json:"p99Error"`
	MeanNormalDeg float64 `json:"meanNormalDeg"`
	P95NormalDeg  float64 `json:"p95NormalDeg"`
	MaxNormalDeg  float64 `json:"maxNormalDeg"`
}

// MeshDiffReport summarizes geometric, normal, topology and bounding-box differences between two meshes.
type MeshDiffReport struct {
	Samples int `json:"samples"`

	// Symmetric surface error metrics (world metres unless suffixed with Pct/Normalized).
	HausdorffMax           float64 `json:"hausdorffMax"`
	HausdorffNormalized    float64 `json:"hausdorffNormalized"`
	HausdorffNormalizedPct float64 `json:"hausdorffNormalizedPct"`
	RMSError               float64 `json:"rmsError"`
	MeanError              float64 `json:"meanError"`
	P95Error               float64 `json:"p95Error"`
	P99Error               float64 `json:"p99Error"`

	// Symmetric normal deviation in degrees.
	MeanNormalDeg float64 `json:"meanNormalDeg"`
	P95NormalDeg  float64 `json:"p95NormalDeg"`
	MaxNormalDeg  float64 `json:"maxNormalDeg"`

	// Per-direction breakdown.
	RefToCand MeshDiffDirectionStats `json:"refToCand"`
	CandToRef MeshDiffDirectionStats `json:"candToRef"`

	// Topology & surface area budget delta.
	RefTriangles        int     `json:"refTriangles"`
	CandTriangles       int     `json:"candTriangles"`
	TriangleDelta       int     `json:"triangleDelta"`
	TriangleRatio       float64 `json:"triangleRatio"`
	RefVertices         int     `json:"refVertices"`
	CandVertices        int     `json:"candVertices"`
	VertexDelta         int     `json:"vertexDelta"`
	RefSurfaceArea      float64 `json:"refSurfaceArea"`
	CandSurfaceArea     float64 `json:"candSurfaceArea"`
	SurfaceAreaDeltaPct float64 `json:"surfaceAreaDeltaPct"`

	// Bounding-box drift.
	RefBoundsMin           [3]float64 `json:"refBoundsMin"`
	RefBoundsMax           [3]float64 `json:"refBoundsMax"`
	RefDiagonal            float64    `json:"refDiagonal"`
	CandBoundsMin          [3]float64 `json:"candBoundsMin"`
	CandBoundsMax          [3]float64 `json:"candBoundsMax"`
	CandDiagonal           float64    `json:"candDiagonal"`
	BoundsDiagonalDrift    float64    `json:"boundsDiagonalDrift"`
	BoundsDiagonalDriftPct float64    `json:"boundsDiagonalDriftPct"`
	BoundsCenterDrift      float64    `json:"boundsCenterDrift"`

	// Threshold & heatmap metadata.
	MaxError            float64 `json:"maxError,omitempty"`
	NormalizedThreshold bool    `json:"normalizedThreshold,omitempty"`
	Passed              bool    `json:"passed"`
	HeatmapBaked        bool    `json:"heatmapBaked,omitempty"`
	HeatmapScale        float64 `json:"heatmapScale,omitempty"`
	HeatmapVertices     int     `json:"heatmapVertices,omitempty"`
}

type meshDiffTri struct {
	v0, v1, v2 [3]float64
	n0, n1, n2 [3]float64
	fn         [3]float64
	bMin, bMax [3]float64
	centroid   [3]float64
	area       float64
}

type meshDiffPartRef struct {
	part *scenemodel.Part
	wPos [][3]float64
}

type meshDiffSurface struct {
	tris      []meshDiffTri
	cdf       []float64
	totalArea float64
	triCount  int
	vertCount int
	boundsMin [3]float64
	boundsMax [3]float64
	diagonal  float64
	center    [3]float64
	refVerts  [][3]float64
	parts     []meshDiffPartRef
	bvh       meshDiffBVH
}

type meshDiffBVHNode struct {
	bMin, bMax [3]float64
	left       int // child node index for internal nodes; -1 for leaf
	right      int // child node index for internal nodes
	start      int // start index into bvh.indices for leaf
	count      int // triangle count for leaf
}

type meshDiffBVH struct {
	nodes   []meshDiffBVHNode
	indices []int
	tris    []meshDiffTri
}

// CompareMeshes compares cand against ref using bidirectional area-weighted surface sampling
// and exact closest-point-on-triangle BVH queries, optionally baking a per-vertex error heatmap
// onto cand's COLOR_0 attribute.
func CompareMeshes(ref, cand *scenemodel.Built, opts MeshDiffOptions) (MeshDiffReport, error) {
	if ref == nil {
		return MeshDiffReport{}, errors.New("meshdiff: nil reference scene")
	}
	if cand == nil {
		return MeshDiffReport{}, errors.New("meshdiff: nil candidate scene")
	}

	samples := opts.Samples
	if samples == 0 {
		samples = DefaultMeshDiffSamples
	}
	if samples < MinMeshDiffSamples || samples > MaxMeshDiffSamples {
		return MeshDiffReport{}, fmt.Errorf("meshdiff: samples must be between %d and %d, got %d", MinMeshDiffSamples, MaxMeshDiffSamples, samples)
	}
	if math.IsNaN(opts.MaxError) || math.IsInf(opts.MaxError, 0) || opts.MaxError < 0 {
		return MeshDiffReport{}, fmt.Errorf("meshdiff: max-error must be non-negative, got %v", opts.MaxError)
	}

	refSurf, err := extractMeshDiffSurface(ref, "reference")
	if err != nil {
		return MeshDiffReport{}, err
	}
	candSurf, err := extractMeshDiffSurface(cand, "candidate")
	if err != nil {
		return MeshDiffReport{}, err
	}

	// Deterministic directional surface sampling.
	refDists, refNorms, refMaxSample := evaluateMeshDiffDirection(refSurf, candSurf, samples, 0x243f6a8885a308d3)
	candDists, candNorms, candMaxSample := evaluateMeshDiffDirection(candSurf, refSurf, samples, 0x13198a2e03707344)

	// Also evaluate referenced vertices so sharp corners and silhouettes hit exact Hausdorff bounds.
	refMaxVert := maxVertexDistanceToSurface(refSurf.refVerts, &candSurf.bvh)
	candMaxVert := maxVertexDistanceToSurface(candSurf.refVerts, &refSurf.bvh)

	refDirMax := max(refMaxSample, refMaxVert)
	candDirMax := max(candMaxSample, candMaxVert)

	refStats := summarizeMeshDiffDirection(refDists, refNorms, refDirMax)
	candStats := summarizeMeshDiffDirection(candDists, candNorms, candDirMax)

	allDists := make([]float64, 0, len(refDists)+len(candDists))
	allDists = append(allDists, refDists...)
	allDists = append(allDists, candDists...)

	allNorms := make([]float64, 0, len(refNorms)+len(candNorms))
	allNorms = append(allNorms, refNorms...)
	allNorms = append(allNorms, candNorms...)

	hausdorffMax := max(refDirMax, candDirMax)
	symStats := summarizeMeshDiffDirection(allDists, allNorms, hausdorffMax)

	var hausdorffNorm, hausdorffNormPct float64
	if refSurf.diagonal > 1e-12 {
		hausdorffNorm = hausdorffMax / refSurf.diagonal
		hausdorffNormPct = hausdorffNorm * 100.0
	}

	var triRatio float64
	if refSurf.triCount > 0 {
		triRatio = float64(candSurf.triCount) / float64(refSurf.triCount)
	}
	var areaDeltaPct float64
	if refSurf.totalArea > 1e-12 {
		areaDeltaPct = ((candSurf.totalArea - refSurf.totalArea) / refSurf.totalArea) * 100.0
	}

	diagDrift := math.Abs(candSurf.diagonal - refSurf.diagonal)
	var diagDriftPct float64
	if refSurf.diagonal > 1e-12 {
		diagDriftPct = (diagDrift / refSurf.diagonal) * 100.0
	}
	centerDrift := math.Sqrt(MeshDiffDistSq3(refSurf.center, candSurf.center))

	passed := true
	if opts.MaxError > 0 {
		if opts.NormalizedThreshold {
			passed = hausdorffNorm <= opts.MaxError
		} else {
			passed = hausdorffMax <= opts.MaxError
		}
	}

	rep := MeshDiffReport{
		Samples:                samples,
		HausdorffMax:           hausdorffMax,
		HausdorffNormalized:    hausdorffNorm,
		HausdorffNormalizedPct: hausdorffNormPct,
		RMSError:               symStats.RMSError,
		MeanError:              symStats.MeanError,
		P95Error:               symStats.P95Error,
		P99Error:               symStats.P99Error,
		MeanNormalDeg:          symStats.MeanNormalDeg,
		P95NormalDeg:           symStats.P95NormalDeg,
		MaxNormalDeg:           symStats.MaxNormalDeg,
		RefToCand:              refStats,
		CandToRef:              candStats,
		RefTriangles:           refSurf.triCount,
		CandTriangles:          candSurf.triCount,
		TriangleDelta:          candSurf.triCount - refSurf.triCount,
		TriangleRatio:          triRatio,
		RefVertices:            refSurf.vertCount,
		CandVertices:           candSurf.vertCount,
		VertexDelta:            candSurf.vertCount - refSurf.vertCount,
		RefSurfaceArea:         refSurf.totalArea,
		CandSurfaceArea:        candSurf.totalArea,
		SurfaceAreaDeltaPct:    areaDeltaPct,
		RefBoundsMin:           refSurf.boundsMin,
		RefBoundsMax:           refSurf.boundsMax,
		RefDiagonal:            refSurf.diagonal,
		CandBoundsMin:          candSurf.boundsMin,
		CandBoundsMax:          candSurf.boundsMax,
		CandDiagonal:           candSurf.diagonal,
		BoundsDiagonalDrift:    diagDrift,
		BoundsDiagonalDriftPct: diagDriftPct,
		BoundsCenterDrift:      centerDrift,
		MaxError:               opts.MaxError,
		NormalizedThreshold:    opts.NormalizedThreshold,
		Passed:                 passed,
	}

	if opts.BakeHeatmap {
		scale := hausdorffMax
		if opts.MaxError > 0 {
			if opts.NormalizedThreshold && refSurf.diagonal > 1e-12 {
				scale = opts.MaxError * refSurf.diagonal
			} else {
				scale = opts.MaxError
			}
		}
		bakedVerts := bakeMeshDiffHeatmap(candSurf.parts, &refSurf.bvh, scale)
		rep.HeatmapBaked = true
		rep.HeatmapScale = scale
		rep.HeatmapVertices = bakedVerts
	}

	return rep, nil
}

func extractMeshDiffSurface(built *scenemodel.Built, label string) (*meshDiffSurface, error) {
	surf := &meshDiffSurface{
		boundsMin: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		boundsMax: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !MeshDiffNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := MeshDiffMat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			wPos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}
			wNorm := ComputeMeshDiffWorldNormals(&p.Mesh, wPos, normalMat, flip)

			surf.vertCount += n
			surf.parts = append(surf.parts, meshDiffPartRef{part: p, wPos: wPos})

			used := make([]bool, n)
			MeshDiffForEachTri(&p.Mesh, func(i0, i1, i2 int) {
				if flip {
					i1, i2 = i2, i1
				}
				surf.triCount++
				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				e1 := MeshDiffSub3(p1, p0)
				e2 := MeshDiffSub3(p2, p0)
				cr := MeshDiffCross3(e1, e2)
				lenCr := math.Sqrt(cr[0]*cr[0] + cr[1]*cr[1] + cr[2]*cr[2])
				area := 0.5 * lenCr
				if area <= 1e-18 || math.IsNaN(area) || math.IsInf(area, 0) {
					return
				}
				fn := [3]float64{cr[0] / lenCr, cr[1] / lenCr, cr[2] / lenCr}
				bMin := [3]float64{
					min(p0[0], min(p1[0], p2[0])),
					min(p0[1], min(p1[1], p2[1])),
					min(p0[2], min(p1[2], p2[2])),
				}
				bMax := [3]float64{
					max(p0[0], max(p1[0], p2[0])),
					max(p0[1], max(p1[1], p2[1])),
					max(p0[2], max(p1[2], p2[2])),
				}
				for a := range 3 {
					surf.boundsMin[a] = min(surf.boundsMin[a], bMin[a])
					surf.boundsMax[a] = max(surf.boundsMax[a], bMax[a])
				}
				cent := [3]float64{
					(p0[0] + p1[0] + p2[0]) / 3.0,
					(p0[1] + p1[1] + p2[1]) / 3.0,
					(p0[2] + p1[2] + p2[2]) / 3.0,
				}
				surf.tris = append(surf.tris, meshDiffTri{
					v0: p0, v1: p1, v2: p2,
					n0: wNorm[i0], n1: wNorm[i1], n2: wNorm[i2],
					fn:       fn,
					bMin:     bMin,
					bMax:     bMax,
					centroid: cent,
					area:     area,
				})
				surf.totalArea += area
				used[i0] = true
				used[i1] = true
				used[i2] = true
			})

			for i, u := range used {
				if u {
					surf.refVerts = append(surf.refVerts, wPos[i])
				}
			}
		}
	}

	if len(surf.tris) == 0 {
		return nil, fmt.Errorf("meshdiff: %s mesh has no non-degenerate visible triangles", label)
	}

	surf.cdf = make([]float64, len(surf.tris))
	acc := 0.0
	for i, t := range surf.tris {
		acc += t.area
		surf.cdf[i] = acc
	}
	surf.totalArea = acc

	dx := surf.boundsMax[0] - surf.boundsMin[0]
	dy := surf.boundsMax[1] - surf.boundsMin[1]
	dz := surf.boundsMax[2] - surf.boundsMin[2]
	surf.diagonal = math.Sqrt(dx*dx + dy*dy + dz*dz)
	surf.center = [3]float64{
		0.5 * (surf.boundsMin[0] + surf.boundsMax[0]),
		0.5 * (surf.boundsMin[1] + surf.boundsMax[1]),
		0.5 * (surf.boundsMin[2] + surf.boundsMax[2]),
	}

	surf.bvh = buildMeshDiffBVH(surf.tris)
	return surf, nil
}

func buildMeshDiffBVH(tris []meshDiffTri) meshDiffBVH {
	n := len(tris)
	indices := make([]int, n)
	for i := range n {
		indices[i] = i
	}
	bvh := meshDiffBVH{
		nodes:   make([]meshDiffBVHNode, 0, max(1, 2*n/4)),
		indices: indices,
		tris:    tris,
	}
	buildMeshDiffBVHNode(&bvh, 0, n)
	return bvh
}

const meshDiffBVHLeafSize = 8

func buildMeshDiffBVHNode(bvh *meshDiffBVH, start, end int) int {
	nodeIdx := len(bvh.nodes)
	bvh.nodes = append(bvh.nodes, meshDiffBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		t := &bvh.tris[bvh.indices[i]]
		for a := range 3 {
			bMin[a] = min(bMin[a], t.bMin[a])
			bMax[a] = max(bMax[a], t.bMax[a])
			cMin[a] = min(cMin[a], t.centroid[a])
			cMax[a] = max(cMax[a], t.centroid[a])
		}
	}

	count := end - start
	if count <= meshDiffBVHLeafSize {
		bvh.nodes[nodeIdx] = meshDiffBVHNode{
			bMin:  bMin,
			bMax:  bMax,
			left:  -1,
			right: -1,
			start: start,
			count: count,
		}
		return nodeIdx
	}

	axis := 0
	ext0 := cMax[0] - cMin[0]
	ext1 := cMax[1] - cMin[1]
	ext2 := cMax[2] - cMin[2]
	if ext1 > ext0 {
		axis = 1
		ext0 = ext1
	}
	if ext2 > ext0 {
		axis = 2
	}

	sub := bvh.indices[start:end]
	sort.Slice(sub, func(i, j int) bool {
		ci := bvh.tris[sub[i]].centroid[axis]
		cj := bvh.tris[sub[j]].centroid[axis]
		if ci != cj {
			return ci < cj
		}
		return sub[i] < sub[j]
	})

	mid := start + count/2
	leftIdx := buildMeshDiffBVHNode(bvh, start, mid)
	rightIdx := buildMeshDiffBVHNode(bvh, mid, end)

	bvh.nodes[nodeIdx] = meshDiffBVHNode{
		bMin:  bMin,
		bMax:  bMax,
		left:  leftIdx,
		right: rightIdx,
	}
	return nodeIdx
}

type meshDiffHit struct {
	distSq  float64
	triIdx  int
	u, v, w float64
}

func (bvh *meshDiffBVH) ClosestPoint(p [3]float64, queryNormal *[3]float64) meshDiffHit {
	best := meshDiffHit{distSq: math.Inf(1), triIdx: -1}
	bestNormDot := -2.0

	var stack [64]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &bvh.nodes[stack[sp]]
		if MeshDiffAABBDistSq(node.bMin, node.bMax, p) > best.distSq+1e-24 {
			continue
		}
		if node.left < 0 {
			end := node.start + node.count
			for i := node.start; i < end; i++ {
				ti := bvh.indices[i]
				t := &bvh.tris[ti]
				d2, u, v, w := ClosestPointOnTriangle(p, t.v0, t.v1, t.v2)
				if d2 < 1e-24 {
					d2 = 0
				}
				if d2 < best.distSq-1e-24 {
					best = meshDiffHit{distSq: d2, triIdx: ti, u: u, v: v, w: w}
					if queryNormal != nil {
						tn := interpolateTriNormal(t, u, v, w)
						bestNormDot = MeshDiffDot3(*queryNormal, tn)
					}
				} else if queryNormal != nil && math.Abs(d2-best.distSq) <= 1e-24 {
					tn := interpolateTriNormal(t, u, v, w)
					nd := MeshDiffDot3(*queryNormal, tn)
					if nd > bestNormDot {
						best = meshDiffHit{distSq: d2, triIdx: ti, u: u, v: v, w: w}
						bestNormDot = nd
					}
				}
			}
			continue
		}

		leftNode := &bvh.nodes[node.left]
		rightNode := &bvh.nodes[node.right]
		dLeft := MeshDiffAABBDistSq(leftNode.bMin, leftNode.bMax, p)
		dRight := MeshDiffAABBDistSq(rightNode.bMin, rightNode.bMax, p)

		// Push farther child first so closer child is popped first.
		if dLeft < dRight {
			if dRight <= best.distSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
			if dLeft <= best.distSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
		} else {
			if dLeft <= best.distSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
			if dRight <= best.distSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
		}
	}
	return best
}

func evaluateMeshDiffDirection(src, dst *meshDiffSurface, samples int, seed uint64) (dists, normDegs []float64, maxDist float64) {
	dists = make([]float64, samples)
	normDegs = make([]float64, samples)
	rng := seed

	invN := 1.0 / float64(samples)
	for i := range samples {
		// Stratified selection along cumulative triangle area CDF.
		uTri := (float64(i) + meshDiffRand01(&rng)) * invN
		targetArea := uTri * src.totalArea
		ti := sort.SearchFloat64s(src.cdf, targetArea)
		if ti >= len(src.tris) {
			ti = len(src.tris) - 1
		}
		t := &src.tris[ti]

		// Uniform barycentric sampling strictly inside the triangle.
		r1 := 1e-6 + (1.0-2e-6)*meshDiffRand01(&rng)
		r2 := 1e-6 + (1.0-2e-6)*meshDiffRand01(&rng)
		s := math.Sqrt(r1)
		b0 := 1.0 - s
		b1 := r2 * s
		b2 := 1.0 - b0 - b1

		p := [3]float64{
			b0*t.v0[0] + b1*t.v1[0] + b2*t.v2[0],
			b0*t.v0[1] + b1*t.v1[1] + b2*t.v2[1],
			b0*t.v0[2] + b1*t.v1[2] + b2*t.v2[2],
		}
		srcN := interpolateTriNormal(t, b0, b1, b2)

		hit := dst.bvh.ClosestPoint(p, &srcN)
		d := math.Sqrt(max(0.0, hit.distSq))
		dists[i] = d
		if d > maxDist {
			maxDist = d
		}

		dstTri := &dst.tris[hit.triIdx]
		dstN := interpolateTriNormal(dstTri, hit.u, hit.v, hit.w)
		normDegs[i] = normalAngleDeg(srcN, dstN)
	}
	return dists, normDegs, maxDist
}

func maxVertexDistanceToSurface(verts [][3]float64, bvh *meshDiffBVH) float64 {
	maxD := 0.0
	for _, v := range verts {
		hit := bvh.ClosestPoint(v, nil)
		d := math.Sqrt(max(0.0, hit.distSq))
		if d > maxD {
			maxD = d
		}
	}
	return maxD
}

func summarizeMeshDiffDirection(dists, normDegs []float64, hausdorffMax float64) MeshDiffDirectionStats {
	n := len(dists)
	if n == 0 {
		return MeshDiffDirectionStats{HausdorffMax: hausdorffMax}
	}
	var sumD, sumSqD, sumN, maxN float64
	for i := range n {
		d := dists[i]
		sumD += d
		sumSqD += d * d
		ang := normDegs[i]
		sumN += ang
		if ang > maxN {
			maxN = ang
		}
	}

	sortedD := slices.Clone(dists)
	slices.Sort(sortedD)
	sortedN := slices.Clone(normDegs)
	slices.Sort(sortedN)

	invN := 1.0 / float64(n)
	return MeshDiffDirectionStats{
		HausdorffMax:  hausdorffMax,
		RMSError:      math.Sqrt(sumSqD * invN),
		MeanError:     sumD * invN,
		P95Error:      meshDiffPercentile(sortedD, 0.95),
		P99Error:      meshDiffPercentile(sortedD, 0.99),
		MeanNormalDeg: sumN * invN,
		P95NormalDeg:  meshDiffPercentile(sortedN, 0.95),
		MaxNormalDeg:  maxN,
	}
}

func meshDiffPercentile(sorted []float64, q float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := q * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo < 0 {
		lo = 0
	}
	if hi >= n {
		hi = n - 1
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1.0-frac) + sorted[hi]*frac
}

func bakeMeshDiffHeatmap(parts []meshDiffPartRef, refBVH *meshDiffBVH, scale float64) int {
	totalVerts := 0
	for _, pr := range parts {
		p := pr.part
		m := &p.Mesh
		n := len(pr.wPos)
		dstColors := make([]math3d.Vec4, n)
		for i, wp := range pr.wPos {
			hit := refBVH.ClosestPoint(wp, nil)
			d := math.Sqrt(max(0.0, hit.distSq))
			t := 0.0
			if scale > 1e-12 {
				t = MeshDiffClamp01(d / scale)
			}
			dstColors[i] = heatmapColorRamp(t)
		}
		hadLinear := len(m.LinearColors) == n
		hadPacked := len(m.Colors) == n
		p.VertexColors = dstColors
		if hadLinear || hadPacked {
			m.LinearColors = append(m.LinearColors[:0], dstColors...)
		}
		if hadPacked {
			m.Colors = nil
		}
		totalVerts += n
	}
	return totalVerts
}

// heatmapColorRamp maps t in [0, 1] through a 5-stop blue -> cyan -> green -> yellow -> red gradient.
func heatmapColorRamp(t float64) math3d.Vec4 {
	t = MeshDiffClamp01(t)
	var r, g, b float64
	switch {
	case t < 0.25:
		f := t / 0.25
		r, g, b = 0, f, 1
	case t < 0.50:
		f := (t - 0.25) / 0.25
		r, g, b = 0, 1, 1-f
	case t < 0.75:
		f := (t - 0.50) / 0.25
		r, g, b = f, 1, 0
	default:
		f := (t - 0.75) / 0.25
		r, g, b = 1, 1-f, 0
	}
	return math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: 1}
}

// closestPointOnTriangle computes the exact squared distance and barycentric coordinates (u, v, w)
// of the closest point on triangle (a, b, c) to query point p (Ericson, Real-Time Collision Detection).
func ClosestPointOnTriangle(p, a, b, c [3]float64) (distSq, u, v, w float64) {
	ab := MeshDiffSub3(b, a)
	ac := MeshDiffSub3(c, a)
	ap := MeshDiffSub3(p, a)
	d1 := MeshDiffDot3(ab, ap)
	d2 := MeshDiffDot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return MeshDiffDistSq3(p, a), 1, 0, 0
	}

	bp := MeshDiffSub3(p, b)
	d3 := MeshDiffDot3(ab, bp)
	d4 := MeshDiffDot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return MeshDiffDistSq3(p, b), 0, 1, 0
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v = d1 / (d1 - d3)
		q := [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
		return MeshDiffDistSq3(p, q), 1 - v, v, 0
	}

	cp := MeshDiffSub3(p, c)
	d5 := MeshDiffDot3(ab, cp)
	d6 := MeshDiffDot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return MeshDiffDistSq3(p, c), 0, 0, 1
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w = d2 / (d2 - d6)
		q := [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
		return MeshDiffDistSq3(p, q), 1 - w, 0, w
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w = (d4 - d3) / ((d4 - d3) + (d5 - d6))
		q := [3]float64{
			b[0] + w*(c[0]-b[0]),
			b[1] + w*(c[1]-b[1]),
			b[2] + w*(c[2]-b[2]),
		}
		return MeshDiffDistSq3(p, q), 0, 1 - w, w
	}

	denom := 1.0 / (va + vb + vc)
	v = vb * denom
	w = vc * denom
	u = 1.0 - v - w
	q := [3]float64{
		a[0] + ab[0]*v + ac[0]*w,
		a[1] + ab[1]*v + ac[1]*w,
		a[2] + ab[2]*v + ac[2]*w,
	}
	return MeshDiffDistSq3(p, q), u, v, w
}

func interpolateTriNormal(t *meshDiffTri, u, v, w float64) [3]float64 {
	nx := u*t.n0[0] + v*t.n1[0] + w*t.n2[0]
	ny := u*t.n0[1] + v*t.n1[1] + w*t.n2[1]
	nz := u*t.n0[2] + v*t.n1[2] + w*t.n2[2]
	return MeshDiffNorm3([3]float64{nx, ny, nz}, t.fn)
}

func normalAngleDeg(a, b [3]float64) float64 {
	d := MeshDiffDot3(a, b)
	if d >= 1.0-1e-12 {
		return 0
	}
	if d <= -1.0+1e-12 {
		return 180
	}
	return math.Acos(d) * (180.0 / math.Pi)
}

func ComputeMeshDiffWorldNormals(m *render3d.Mesh, wPos [][3]float64, normalMat math3d.Mat3, flip bool) [][3]float64 {
	n := len(wPos)
	out := make([][3]float64, n)
	if len(m.Normals) == n {
		for i, nm := range m.Normals {
			wn := normalMat.MulVec3(nm)
			out[i] = MeshDiffNorm3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}, [3]float64{0, 1, 0})
		}
		return out
	}

	MeshDiffForEachTri(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		e1 := MeshDiffSub3(wPos[i1], wPos[i0])
		e2 := MeshDiffSub3(wPos[i2], wPos[i0])
		fn := MeshDiffCross3(e1, e2)
		for _, vi := range [3]int{i0, i1, i2} {
			out[vi][0] += fn[0]
			out[vi][1] += fn[1]
			out[vi][2] += fn[2]
		}
	})
	for i := range n {
		out[i] = MeshDiffNorm3(out[i], [3]float64{0, 1, 0})
	}
	return out
}

func MeshDiffForEachTri(m *render3d.Mesh, fn func(i0, i1, i2 int)) {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				fn(i0, i1, i2)
			}
		}
		return
	}
	for i := 0; i+2 < n; i += 3 {
		fn(i, i+1, i+2)
	}
}

func MeshDiffNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func MeshDiffMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func meshDiffRand01(state *uint64) float64 {
	*state += 0x9e3779b97f4a7c15
	z := *state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return float64(z>>11) * (1.0 / (1 << 53))
}

func MeshDiffAABBDistSq(bMin, bMax, p [3]float64) float64 {
	var d2 float64
	for i := range 3 {
		if p[i] < bMin[i] {
			diff := bMin[i] - p[i]
			d2 += diff * diff
		} else if p[i] > bMax[i] {
			diff := p[i] - bMax[i]
			d2 += diff * diff
		}
	}
	return d2
}

func MeshDiffSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func MeshDiffDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func MeshDiffCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func MeshDiffDistSq3(a, b [3]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	dz := a[2] - b[2]
	return dx*dx + dy*dy + dz*dz
}

func MeshDiffNorm3(v, fallback [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func MeshDiffClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
