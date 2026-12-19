package authornormal

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultNormalTransferBlend is the default blend factor (full transfer).
	DefaultNormalTransferBlend = 1.0
	// DefaultNormalTransferUpBias is the default upward +Y bias for hemisphere foliage mode.
	DefaultNormalTransferUpBias = 0.35

	nxferBVHLeafSize = 8
	nxferBVHMaxDepth = 60
)

// NormalTransferMode selects how custom split normals are generated or transferred.
type NormalTransferMode string

const (
	NormalTransferNearestSurface NormalTransferMode = "nearest-surface"
	NormalTransferNearestVertex  NormalTransferMode = "nearest-vertex"
	NormalTransferRadial         NormalTransferMode = "radial"
	NormalTransferHemisphere     NormalTransferMode = "hemisphere"
)

// ParseNormalTransferMode validates a normal transfer mode name.
// When s is empty, it defaults to nearest-surface if hasSource is true, otherwise radial.
func ParseNormalTransferMode(s string, hasSource bool) (NormalTransferMode, error) {
	switch NormalTransferMode(strings.ToLower(strings.TrimSpace(s))) {
	case "":
		if hasSource {
			return NormalTransferNearestSurface, nil
		}
		return NormalTransferRadial, nil
	case NormalTransferNearestSurface:
		return NormalTransferNearestSurface, nil
	case NormalTransferNearestVertex:
		return NormalTransferNearestVertex, nil
	case NormalTransferRadial:
		return NormalTransferRadial, nil
	case NormalTransferHemisphere:
		return NormalTransferHemisphere, nil
	default:
		return "", fmt.Errorf("unknown normal transfer mode %q (want nearest-surface, nearest-vertex, radial or hemisphere)", s)
	}
}

// NeedsSource reports whether the mode requires a source proxy mesh.
func (m NormalTransferMode) NeedsSource() bool {
	return m == NormalTransferNearestSurface || m == NormalTransferNearestVertex
}

// NormalTransferOptions configures NormalTransferMesh and NormalTransferBuilt.
type NormalTransferOptions struct {
	Mode              NormalTransferMode
	Blend             float64
	BlendSet          bool
	MaxDist           float64
	Center            [3]float64
	CenterSet         bool
	UpBias            float64
	UpBiasSet         bool
	RecalcTangents    bool
	RecalcTangentsSet bool
}

func (o *NormalTransferOptions) nxferNormalize(hasSource bool) error {
	mode, err := ParseNormalTransferMode(string(o.Mode), hasSource)
	if err != nil {
		return fmt.Errorf("normalxfer: %w", err)
	}
	o.Mode = mode

	if o.Mode.NeedsSource() && !hasSource {
		return fmt.Errorf("normalxfer: mode %q requires a source proxy mesh", o.Mode)
	}
	if !o.BlendSet && o.Blend == 0 {
		o.Blend = DefaultNormalTransferBlend
	}
	if math.IsNaN(o.Blend) || math.IsInf(o.Blend, 0) || o.Blend < 0 || o.Blend > 1 {
		return fmt.Errorf("normalxfer: blend must be in [0, 1], got %v", o.Blend)
	}
	if math.IsNaN(o.MaxDist) || math.IsInf(o.MaxDist, 0) || o.MaxDist < 0 {
		return fmt.Errorf("normalxfer: max-dist must be >= 0, got %v", o.MaxDist)
	}
	if !o.UpBiasSet && o.UpBias == 0 {
		o.UpBias = DefaultNormalTransferUpBias
	}
	if math.IsNaN(o.UpBias) || math.IsInf(o.UpBias, 0) {
		return fmt.Errorf("normalxfer: up-bias must be finite, got %v", o.UpBias)
	}
	if o.CenterSet {
		for a := range 3 {
			if math.IsNaN(o.Center[a]) || math.IsInf(o.Center[a], 0) {
				return fmt.Errorf("normalxfer: center must be finite, got %v", o.Center)
			}
		}
	}
	if !o.RecalcTangentsSet {
		o.RecalcTangents = true
	}
	return nil
}

// NormalTransferReport summarizes the outcome of a normal transfer operation.
type NormalTransferReport struct {
	Mode                string  `json:"mode"`
	Blend               float64 `json:"blend"`
	Parts               int     `json:"parts"`
	VerticesTotal       int     `json:"verticesTotal"`
	VerticesTransferred int     `json:"verticesTransferred"`
	VerticesSkipped     int     `json:"verticesSkipped"`
	MeanAngleDeltaDeg   float64 `json:"meanAngleDeltaDeg"`
	MaxAngleDeltaDeg    float64 `json:"maxAngleDeltaDeg"`
}

type nxferTri struct {
	v0, v1, v2 [3]float64
	n0, n1, n2 [3]float64
	fn         [3]float64
	bMin, bMax [3]float64
	centroid   [3]float64
}

type nxferVert struct {
	pos    [3]float64
	normal [3]float64
}

type nxferBVHNode struct {
	bMin, bMax [3]float64
	left       int
	right      int
	start      int
	count      int
}

type nxferSource struct {
	tris        []nxferTri
	triNodes    []nxferBVHNode
	triIndices  []int
	verts       []nxferVert
	vertNodes   []nxferBVHNode
	vertIndices []int
}

type nxferStats struct {
	total       int
	transferred int
	skipped     int
	sumAngleDeg float64
	maxAngleDeg float64
}

func (s *nxferStats) merge(o nxferStats) {
	s.total += o.total
	s.transferred += o.transferred
	s.skipped += o.skipped
	s.sumAngleDeg += o.sumAngleDeg
	if o.maxAngleDeg > s.maxAngleDeg {
		s.maxAngleDeg = o.maxAngleDeg
	}
}

// NormalTransferMesh transfers or generates custom vertex normals on a single render3d.Mesh in local space.
// source may be nil for radial and hemisphere modes.
func NormalTransferMesh(target render3d.Mesh, source *render3d.Mesh, opts NormalTransferOptions) (render3d.Mesh, NormalTransferReport, error) {
	hasSource := source != nil
	if err := opts.nxferNormalize(hasSource); err != nil {
		return render3d.Mesh{}, NormalTransferReport{}, err
	}
	if len(target.Positions) == 0 {
		return render3d.Mesh{}, NormalTransferReport{}, errors.New("normalxfer: target mesh has no vertices")
	}

	var src *nxferSource
	if opts.Mode.NeedsSource() {
		var err error
		src, err = nxferBuildSourceFromMesh(source, opts.Mode)
		if err != nil {
			return render3d.Mesh{}, NormalTransferReport{}, err
		}
	}

	out := nxferCloneMesh(target)
	center := opts.Center
	if !opts.CenterSet && (opts.Mode == NormalTransferRadial || opts.Mode == NormalTransferHemisphere) {
		bMin, bMax := nxferMeshWorldBounds(&out, math3d.Mat4Identity())
		center = nxferDefaultCenter(bMin, bMax, opts.Mode)
	}

	part := scenemodel.Part{Mesh: out}
	stats := nxferApplyPart(&part, math3d.Mat4Identity(), src, center, opts)

	rep := NormalTransferReport{
		Mode:                string(opts.Mode),
		Blend:               opts.Blend,
		Parts:               1,
		VerticesTotal:       stats.total,
		VerticesTransferred: stats.transferred,
		VerticesSkipped:     stats.skipped,
		MaxAngleDeltaDeg:    stats.maxAngleDeg,
	}
	if stats.transferred > 0 {
		rep.MeanAngleDeltaDeg = stats.sumAngleDeg / float64(stats.transferred)
	}
	return part.Mesh, rep, nil
}

// NormalTransferBuilt transfers or generates custom vertex normals across every visible drawable part of target in place.
// source may be nil for radial and hemisphere modes.
func NormalTransferBuilt(target, source *scenemodel.Built, opts NormalTransferOptions) (NormalTransferReport, error) {
	if target == nil {
		return NormalTransferReport{}, errors.New("normalxfer: nil target scene")
	}
	hasSource := source != nil
	if err := opts.nxferNormalize(hasSource); err != nil {
		return NormalTransferReport{}, err
	}

	var src *nxferSource
	if opts.Mode.NeedsSource() {
		var err error
		src, err = nxferBuildSourceFromBuilt(source, opts.Mode)
		if err != nil {
			return NormalTransferReport{}, err
		}
	}

	center := opts.Center
	if !opts.CenterSet && (opts.Mode == NormalTransferRadial || opts.Mode == NormalTransferHemisphere) {
		bMin, bMax, ok := nxferBuiltWorldBounds(target)
		if !ok {
			return NormalTransferReport{}, errors.New("normalxfer: target mesh has no visible vertices")
		}
		center = nxferDefaultCenter(bMin, bMax, opts.Mode)
	}

	var agg nxferStats
	parts := 0
	for _, d := range target.Drawables {
		if d == nil || d.Node == nil || !nxferNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			ps := nxferApplyPart(p, wm, src, center, opts)
			agg.merge(ps)
			parts++
		}
	}
	if parts == 0 {
		return NormalTransferReport{}, errors.New("normalxfer: target mesh has no visible vertices")
	}

	rep := NormalTransferReport{
		Mode:                string(opts.Mode),
		Blend:               opts.Blend,
		Parts:               parts,
		VerticesTotal:       agg.total,
		VerticesTransferred: agg.transferred,
		VerticesSkipped:     agg.skipped,
		MaxAngleDeltaDeg:    agg.maxAngleDeg,
	}
	if agg.transferred > 0 {
		rep.MeanAngleDeltaDeg = agg.sumAngleDeg / float64(agg.transferred)
	}
	return rep, nil
}

func nxferDefaultCenter(bMin, bMax [3]float64, mode NormalTransferMode) [3]float64 {
	cx := 0.5 * (bMin[0] + bMax[0])
	cy := 0.5 * (bMin[1] + bMax[1])
	cz := 0.5 * (bMin[2] + bMax[2])
	if mode == NormalTransferHemisphere {
		cy = bMin[1]
	}
	return [3]float64{cx, cy, cz}
}

func nxferApplyPart(p *scenemodel.Part, wm math3d.Mat4, src *nxferSource, center [3]float64, opts NormalTransferOptions) nxferStats {
	var stats nxferStats
	m := &p.Mesh
	n := len(m.Positions)
	if n == 0 {
		return stats
	}

	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	invNormalMat := m3.Transpose()
	flip := nxferMat3Det(wm) < 0

	wPos := make([][3]float64, n)
	for i, pos := range m.Positions {
		w := wm.TransformPoint(pos)
		wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	wNorm := nxferComputeWorldNormals(m, wPos, normalMat, flip)

	maxDistSq := math.Inf(1)
	if opts.MaxDist > 0 {
		maxDistSq = opts.MaxDist * opts.MaxDist
	}

	newNormals := make([]math3d.Vec3, n)
	for i := range n {
		stats.total++
		wp := wPos[i]
		origN := wNorm[i]

		var (
			targetN [3]float64
			skipped bool
		)

		switch opts.Mode {
		case NormalTransferNearestSurface:
			distSq, tn, ok := src.nxferClosestSurface(wp)
			if !ok || distSq > maxDistSq {
				skipped = true
			} else {
				targetN = tn
			}

		case NormalTransferNearestVertex:
			distSq, tn, ok := src.nxferClosestVertex(wp)
			if !ok || distSq > maxDistSq {
				skipped = true
			} else {
				targetN = tn
			}

		case NormalTransferRadial:
			dir := nxferSub3(wp, center)
			targetN = nxferNorm3(dir, origN)

		case NormalTransferHemisphere:
			dx := wp[0] - center[0]
			dy := wp[1] - center[1]
			dz := wp[2] - center[2]
			dir := [3]float64{dx, math.Max(dy, 0) + opts.UpBias, dz}
			targetN = nxferNorm3(dir, [3]float64{0, 1, 0})
		}

		if skipped {
			stats.skipped++
			newNormals[i] = nxferWorldToLocalNormal(origN, invNormalMat)
			continue
		}

		finalN := nxferSlerpNormal(origN, targetN, opts.Blend)
		angleDeg := nxferAngleDeg(origN, finalN)
		stats.transferred++
		stats.sumAngleDeg += angleDeg
		if angleDeg > stats.maxAngleDeg {
			stats.maxAngleDeg = angleDeg
		}
		newNormals[i] = nxferWorldToLocalNormal(finalN, invNormalMat)
	}

	m.Normals = newNormals
	if opts.RecalcTangents {
		nxferRefreshTangents(m)
	}
	return stats
}

func nxferRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	// If the mesh has no UVs (or tangent generation fails), drop stale tangents so they don't disagree with the new normals.
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func nxferBuildSourceFromMesh(m *render3d.Mesh, mode NormalTransferMode) (*nxferSource, error) {
	if m == nil || len(m.Positions) == 0 {
		return nil, errors.New("normalxfer: source proxy mesh has no vertices")
	}
	wPos := make([][3]float64, len(m.Positions))
	for i, pos := range m.Positions {
		wPos[i] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
	}
	wNorm := nxferComputeWorldNormals(m, wPos, math3d.Mat4Identity().Mat3(), false)

	src := &nxferSource{}
	if mode == NormalTransferNearestVertex {
		nxferAppendSourceVerts(&src.verts, wPos, wNorm)
		return nxferFinalizeSource(src, mode)
	}
	nxferAppendSourceTris(&src.tris, m, wPos, wNorm, false)
	return nxferFinalizeSource(src, mode)
}

func nxferBuildSourceFromBuilt(built *scenemodel.Built, mode NormalTransferMode) (*nxferSource, error) {
	src := &nxferSource{}
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !nxferNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := nxferMat3Det(wm) < 0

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
			wNorm := nxferComputeWorldNormals(&p.Mesh, wPos, normalMat, flip)
			if mode == NormalTransferNearestVertex {
				nxferAppendSourceVerts(&src.verts, wPos, wNorm)
			} else {
				nxferAppendSourceTris(&src.tris, &p.Mesh, wPos, wNorm, flip)
			}
		}
	}
	return nxferFinalizeSource(src, mode)
}

func nxferAppendSourceVerts(dst *[]nxferVert, wPos, wNorm [][3]float64) {
	for i := range wPos {
		*dst = append(*dst, nxferVert{
			pos:    wPos[i],
			normal: wNorm[i],
		})
	}
}

func nxferAppendSourceTris(dst *[]nxferTri, m *render3d.Mesh, wPos, wNorm [][3]float64, flip bool) {
	nxferForEachTri(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
		e1 := nxferSub3(p1, p0)
		e2 := nxferSub3(p2, p0)
		cr := nxferCross3(e1, e2)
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
		cent := [3]float64{
			(p0[0] + p1[0] + p2[0]) / 3.0,
			(p0[1] + p1[1] + p2[1]) / 3.0,
			(p0[2] + p1[2] + p2[2]) / 3.0,
		}
		*dst = append(*dst, nxferTri{
			v0: p0, v1: p1, v2: p2,
			n0: wNorm[i0], n1: wNorm[i1], n2: wNorm[i2],
			fn:       fn,
			bMin:     bMin,
			bMax:     bMax,
			centroid: cent,
		})
	})
}

func nxferFinalizeSource(src *nxferSource, mode NormalTransferMode) (*nxferSource, error) {
	if mode == NormalTransferNearestVertex {
		if len(src.verts) == 0 {
			return nil, errors.New("normalxfer: source proxy mesh has no visible vertices")
		}
		src.vertIndices = make([]int, len(src.verts))
		for i := range src.verts {
			src.vertIndices[i] = i
		}
		src.vertNodes = make([]nxferBVHNode, 0, max(1, 2*len(src.verts)/nxferBVHLeafSize+1))
		src.nxferBuildVertBVHNode(0, len(src.verts), 0)
		return src, nil
	}

	if len(src.tris) == 0 {
		return nil, errors.New("normalxfer: source proxy mesh has no non-degenerate visible triangles")
	}
	src.triIndices = make([]int, len(src.tris))
	for i := range src.tris {
		src.triIndices[i] = i
	}
	src.triNodes = make([]nxferBVHNode, 0, max(1, 2*len(src.tris)/nxferBVHLeafSize+1))
	src.nxferBuildTriBVHNode(0, len(src.tris), 0)
	return src, nil
}

func (src *nxferSource) nxferBuildTriBVHNode(start, end, depth int) int {
	nodeIdx := len(src.triNodes)
	src.triNodes = append(src.triNodes, nxferBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		t := &src.tris[src.triIndices[i]]
		for a := range 3 {
			bMin[a] = min(bMin[a], t.bMin[a])
			bMax[a] = max(bMax[a], t.bMax[a])
			cMin[a] = min(cMin[a], t.centroid[a])
			cMax[a] = max(cMax[a], t.centroid[a])
		}
	}

	count := end - start
	if count <= nxferBVHLeafSize || depth >= nxferBVHMaxDepth {
		src.triNodes[nodeIdx] = nxferBVHNode{
			bMin:  bMin,
			bMax:  bMax,
			left:  -1,
			right: -1,
			start: start,
			count: count,
		}
		return nodeIdx
	}

	axis := nxferLongestAxis(cMin, cMax)
	sub := src.triIndices[start:end]
	sort.Slice(sub, func(i, j int) bool {
		ci := src.tris[sub[i]].centroid[axis]
		cj := src.tris[sub[j]].centroid[axis]
		if ci != cj {
			return ci < cj
		}
		return sub[i] < sub[j]
	})

	mid := start + count/2
	leftIdx := src.nxferBuildTriBVHNode(start, mid, depth+1)
	rightIdx := src.nxferBuildTriBVHNode(mid, end, depth+1)

	src.triNodes[nodeIdx] = nxferBVHNode{
		bMin:  bMin,
		bMax:  bMax,
		left:  leftIdx,
		right: rightIdx,
	}
	return nodeIdx
}

func (src *nxferSource) nxferBuildVertBVHNode(start, end, depth int) int {
	nodeIdx := len(src.vertNodes)
	src.vertNodes = append(src.vertNodes, nxferBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		p := src.verts[src.vertIndices[i]].pos
		for a := range 3 {
			bMin[a] = min(bMin[a], p[a])
			bMax[a] = max(bMax[a], p[a])
		}
	}

	count := end - start
	if count <= nxferBVHLeafSize || depth >= nxferBVHMaxDepth {
		src.vertNodes[nodeIdx] = nxferBVHNode{
			bMin:  bMin,
			bMax:  bMax,
			left:  -1,
			right: -1,
			start: start,
			count: count,
		}
		return nodeIdx
	}

	axis := nxferLongestAxis(bMin, bMax)
	sub := src.vertIndices[start:end]
	sort.Slice(sub, func(i, j int) bool {
		ci := src.verts[sub[i]].pos[axis]
		cj := src.verts[sub[j]].pos[axis]
		if ci != cj {
			return ci < cj
		}
		return sub[i] < sub[j]
	})

	mid := start + count/2
	leftIdx := src.nxferBuildVertBVHNode(start, mid, depth+1)
	rightIdx := src.nxferBuildVertBVHNode(mid, end, depth+1)

	src.vertNodes[nodeIdx] = nxferBVHNode{
		bMin:  bMin,
		bMax:  bMax,
		left:  leftIdx,
		right: rightIdx,
	}
	return nodeIdx
}

func (src *nxferSource) nxferClosestSurface(p [3]float64) (distSq float64, normal [3]float64, ok bool) {
	if len(src.triNodes) == 0 {
		return math.Inf(1), [3]float64{}, false
	}

	bestDistSq := math.Inf(1)
	bestTri := -1
	var bestU, bestV, bestW float64

	var stack [128]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &src.triNodes[stack[sp]]
		if nxferAABBDistSq(node.bMin, node.bMax, p) > bestDistSq+1e-24 {
			continue
		}
		if node.left < 0 {
			end := node.start + node.count
			for i := node.start; i < end; i++ {
				ti := src.triIndices[i]
				t := &src.tris[ti]
				d2, u, v, w := nxferClosestPointOnTri(p, t.v0, t.v1, t.v2)
				if d2 < 1e-24 {
					d2 = 0
				}
				if d2 < bestDistSq-1e-24 || (math.Abs(d2-bestDistSq) <= 1e-24 && (bestTri < 0 || ti < bestTri)) {
					bestDistSq = d2
					bestTri = ti
					bestU, bestV, bestW = u, v, w
				}
			}
			continue
		}

		leftNode := &src.triNodes[node.left]
		rightNode := &src.triNodes[node.right]
		dLeft := nxferAABBDistSq(leftNode.bMin, leftNode.bMax, p)
		dRight := nxferAABBDistSq(rightNode.bMin, rightNode.bMax, p)

		if dLeft < dRight {
			if dRight <= bestDistSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
			if dLeft <= bestDistSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
		} else {
			if dLeft <= bestDistSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
			if dRight <= bestDistSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
		}
	}

	if bestTri < 0 {
		return math.Inf(1), [3]float64{}, false
	}
	t := &src.tris[bestTri]
	interp := [3]float64{
		bestU*t.n0[0] + bestV*t.n1[0] + bestW*t.n2[0],
		bestU*t.n0[1] + bestV*t.n1[1] + bestW*t.n2[1],
		bestU*t.n0[2] + bestV*t.n1[2] + bestW*t.n2[2],
	}
	return bestDistSq, nxferNorm3(interp, t.fn), true
}

func (src *nxferSource) nxferClosestVertex(p [3]float64) (distSq float64, normal [3]float64, ok bool) {
	if len(src.vertNodes) == 0 {
		return math.Inf(1), [3]float64{}, false
	}

	bestDistSq := math.Inf(1)
	bestVert := -1

	var stack [128]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &src.vertNodes[stack[sp]]
		if nxferAABBDistSq(node.bMin, node.bMax, p) > bestDistSq+1e-24 {
			continue
		}
		if node.left < 0 {
			end := node.start + node.count
			for i := node.start; i < end; i++ {
				vi := src.vertIndices[i]
				d2 := nxferDistSq3(p, src.verts[vi].pos)
				if d2 < 1e-24 {
					d2 = 0
				}
				if d2 < bestDistSq-1e-24 || (math.Abs(d2-bestDistSq) <= 1e-24 && (bestVert < 0 || vi < bestVert)) {
					bestDistSq = d2
					bestVert = vi
				}
			}
			continue
		}

		leftNode := &src.vertNodes[node.left]
		rightNode := &src.vertNodes[node.right]
		dLeft := nxferAABBDistSq(leftNode.bMin, leftNode.bMax, p)
		dRight := nxferAABBDistSq(rightNode.bMin, rightNode.bMax, p)

		if dLeft < dRight {
			if dRight <= bestDistSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
			if dLeft <= bestDistSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
		} else {
			if dLeft <= bestDistSq+1e-24 {
				stack[sp] = node.left
				sp++
			}
			if dRight <= bestDistSq+1e-24 {
				stack[sp] = node.right
				sp++
			}
		}
	}

	if bestVert < 0 {
		return math.Inf(1), [3]float64{}, false
	}
	return bestDistSq, src.verts[bestVert].normal, true
}

func nxferBuiltWorldBounds(built *scenemodel.Built) (bMin, bMax [3]float64, ok bool) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !nxferNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			pMin, pMax := nxferMeshWorldBounds(&p.Mesh, wm)
			for a := range 3 {
				bMin[a] = min(bMin[a], pMin[a])
				bMax[a] = max(bMax[a], pMax[a])
			}
			ok = true
		}
	}
	return bMin, bMax, ok
}

func nxferMeshWorldBounds(m *render3d.Mesh, wm math3d.Mat4) (bMin, bMax [3]float64) {
	bMin = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, pos := range m.Positions {
		w := wm.TransformPoint(pos)
		bMin[0] = min(bMin[0], float64(w.X))
		bMin[1] = min(bMin[1], float64(w.Y))
		bMin[2] = min(bMin[2], float64(w.Z))
		bMax[0] = max(bMax[0], float64(w.X))
		bMax[1] = max(bMax[1], float64(w.Y))
		bMax[2] = max(bMax[2], float64(w.Z))
	}
	return bMin, bMax
}

func nxferComputeWorldNormals(m *render3d.Mesh, wPos [][3]float64, normalMat math3d.Mat3, flip bool) [][3]float64 {
	n := len(wPos)
	out := make([][3]float64, n)
	if len(m.Normals) == n {
		for i, nm := range m.Normals {
			wn := normalMat.MulVec3(nm)
			out[i] = nxferNorm3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}, [3]float64{0, 1, 0})
		}
		return out
	}

	nxferForEachTri(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		e1 := nxferSub3(wPos[i1], wPos[i0])
		e2 := nxferSub3(wPos[i2], wPos[i0])
		fn := nxferCross3(e1, e2)
		for _, vi := range [3]int{i0, i1, i2} {
			out[vi][0] += fn[0]
			out[vi][1] += fn[1]
			out[vi][2] += fn[2]
		}
	})
	for i := range n {
		out[i] = nxferNorm3(out[i], [3]float64{0, 1, 0})
	}
	return out
}

func nxferWorldToLocalNormal(wn [3]float64, invNormalMat math3d.Mat3) math3d.Vec3 {
	v := invNormalMat.MulVec3(math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])})
	n := nxferNorm3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)}, [3]float64{0, 1, 0})
	return math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
}

func nxferSlerpNormal(a, b [3]float64, t float64) [3]float64 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	dot := nxferClamp(nxferDot3(a, b), -1.0, 1.0)
	if dot > 0.9995 {
		return nxferNorm3([3]float64{
			a[0]*(1-t) + b[0]*t,
			a[1]*(1-t) + b[1]*t,
			a[2]*(1-t) + b[2]*t,
		}, b)
	}
	if dot < -0.9995 {
		ref := [3]float64{1, 0, 0}
		if math.Abs(a[0]) > 0.9 {
			ref = [3]float64{0, 1, 0}
		}
		perp := nxferNorm3(nxferCross3(a, ref), [3]float64{0, 1, 0})
		angle := math.Pi * t
		ca, sa := math.Cos(angle), math.Sin(angle)
		return nxferNorm3([3]float64{
			a[0]*ca + perp[0]*sa,
			a[1]*ca + perp[1]*sa,
			a[2]*ca + perp[2]*sa,
		}, b)
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return nxferNorm3([3]float64{
		a[0]*wa + b[0]*wb,
		a[1]*wa + b[1]*wb,
		a[2]*wa + b[2]*wb,
	}, b)
}

func nxferAngleDeg(a, b [3]float64) float64 {
	d := nxferClamp(nxferDot3(a, b), -1.0, 1.0)
	return math.Acos(d) * (180.0 / math.Pi)
}

func nxferCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if m.Positions != nil {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if m.Normals != nil {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if m.Tangents != nil {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if m.UVs != nil {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if m.Indices != nil {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	return out
}

func nxferForEachTri(m *render3d.Mesh, fn func(i0, i1, i2 int)) {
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

func nxferNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func nxferMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func nxferLongestAxis(bMin, bMax [3]float64) int {
	axis := 0
	ext0 := bMax[0] - bMin[0]
	ext1 := bMax[1] - bMin[1]
	ext2 := bMax[2] - bMin[2]
	if ext1 > ext0 {
		axis = 1
		ext0 = ext1
	}
	if ext2 > ext0 {
		axis = 2
	}
	return axis
}

func nxferSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func nxferDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func nxferCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func nxferDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func nxferNorm3(v, fallback [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-18 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func nxferClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func nxferAABBDistSq(bMin, bMax, p [3]float64) float64 {
	var d2 float64
	for a := range 3 {
		if p[a] < bMin[a] {
			d := bMin[a] - p[a]
			d2 += d * d
		} else if p[a] > bMax[a] {
			d := p[a] - bMax[a]
			d2 += d * d
		}
	}
	return d2
}

// nxferClosestPointOnTri returns squared distance and barycentric coordinates (u, v, w)
// of the closest point on triangle (a, b, c) to query point p (Ericson, Real-Time Collision Detection).
func nxferClosestPointOnTri(p, a, b, c [3]float64) (distSq, u, v, w float64) {
	ab := nxferSub3(b, a)
	ac := nxferSub3(c, a)
	ap := nxferSub3(p, a)
	d1 := nxferDot3(ab, ap)
	d2 := nxferDot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return nxferDistSq3(p, a), 1, 0, 0
	}

	bp := nxferSub3(p, b)
	d3 := nxferDot3(ab, bp)
	d4 := nxferDot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return nxferDistSq3(p, b), 0, 1, 0
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v = d1 / (d1 - d3)
		pt := [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
		return nxferDistSq3(p, pt), 1 - v, v, 0
	}

	cp := nxferSub3(p, c)
	d5 := nxferDot3(ab, cp)
	d6 := nxferDot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return nxferDistSq3(p, c), 0, 0, 1
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w = d2 / (d2 - d6)
		pt := [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
		return nxferDistSq3(p, pt), 1 - w, 0, w
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w = (d4 - d3) / ((d4 - d3) + (d5 - d6))
		pt := [3]float64{b[0] + w*(c[0]-b[0]), b[1] + w*(c[1]-b[1]), b[2] + w*(c[2]-b[2])}
		return nxferDistSq3(p, pt), 0, 1 - w, w
	}

	denom := 1.0 / (va + vb + vc)
	v = vb * denom
	w = vc * denom
	u = 1.0 - v - w
	pt := [3]float64{
		u*a[0] + v*b[0] + w*c[0],
		u*a[1] + v*b[1] + w*c[1],
		u*a[2] + v*b[2] + w*c[2],
	}
	return nxferDistSq3(p, pt), u, v, w
}
