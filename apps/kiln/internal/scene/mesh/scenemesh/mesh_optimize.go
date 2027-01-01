package scenemesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultOptimizeCacheSize is the default FIFO post-transform vertex cache size for ACMR/ATVR reporting.
	DefaultOptimizeCacheSize = 16
	// MaxOptimizeCacheSize is the upper bound for the vertex cache simulation size.
	MaxOptimizeCacheSize = 128

	// Tom Forsyth's "Linear-Speed Vertex Cache Optimisation" (2006) constants.
	forsythMaxCacheSize      = 32
	forsythCacheDecayPower   = 1.5
	forsythLastTriScore      = 0.75
	forsythValenceBoostScale = 2.0
	forsythValenceBoostPower = 0.5
	forsythValenceTableSize  = 64
)

var (
	forsythCacheScores   [forsythMaxCacheSize]float32
	forsythValenceScores [forsythValenceTableSize]float32
)

func init() {
	for pos := range forsythMaxCacheSize {
		if pos < 3 {
			forsythCacheScores[pos] = forsythLastTriScore
		} else {
			s := 1.0 - float64(pos-3)/float64(forsythMaxCacheSize-3)
			forsythCacheScores[pos] = float32(math.Pow(s, forsythCacheDecayPower))
		}
	}
	forsythValenceScores[0] = -1.0
	for n := 1; n < forsythValenceTableSize; n++ {
		forsythValenceScores[n] = float32(forsythValenceBoostScale * math.Pow(float64(n), -forsythValenceBoostPower))
	}
}

func forsythVertexScore(cachePos int8, activeTris int32) float32 {
	if activeTris <= 0 {
		return -1.0
	}
	var score float32
	if cachePos >= 0 && int(cachePos) < forsythMaxCacheSize {
		score = forsythCacheScores[cachePos]
	}
	if int(activeTris) < forsythValenceTableSize {
		score += forsythValenceScores[activeTris]
	} else {
		score += float32(forsythValenceBoostScale * math.Pow(float64(activeTris), -forsythValenceBoostPower))
	}
	return score
}

// VertexFetchAttachments holds optional per-vertex slices associated with a
// render3d.Mesh that must be reordered in lockstep with Mesh.Positions.
type VertexFetchAttachments struct {
	VertexColors []math3d.Vec4
	Skin         *scenemodel.PartSkin
	MorphTargets []scenemodel.MorphTarget
}

// OptimizeOptions controls GPU mesh optimization and metric reporting.
type OptimizeOptions struct {
	// CacheSize is the FIFO post-transform vertex cache size used for ACMR/ATVR reporting (default 16).
	CacheSize int
	// Dedup merges vertices whose position, normal, tangent, UV, UV2, color, skin and morph deltas match exactly.
	Dedup bool
	// OverdrawThreshold, when > 0, reorders cache-optimized triangles into clusters drawn outside-in to cut overdraw, letting ACMR grow by up to this factor (see OptimizeOverdraw).
	OverdrawThreshold float64
	// SkipCacheOrder keeps the triangle order rather than reordering it for the post-transform vertex cache.
	SkipCacheOrder bool
	// SkipFetchOrder keeps the vertex order rather than reordering vertices by first use for vertex-fetch locality.
	SkipFetchOrder bool
	// TuneCache orders triangles for a cache of CacheSize entries (OptimizeVertexCacheTuned) rather than Forsyth's standard 32.
	TuneCache bool
	// Keep, when set, picks the parts OptimizeBuilt leaves as they are.
	Keep func(p *scenemodel.Part) bool
}

// OptimizeMetrics holds post-transform vertex cache metrics for a mesh or scene.
type OptimizeMetrics struct {
	Vertices  int     `json:"vertices"`
	Triangles int     `json:"triangles"`
	Misses    int     `json:"misses"`
	ACMR      float64 `json:"acmr"`
	ATVR      float64 `json:"atvr"`
}

// OptimizeReport summarizes before/after GPU vertex cache optimization results.
type OptimizeReport struct {
	CacheSize          int             `json:"cacheSize"`
	Dedup              bool            `json:"dedup"`
	Parts              int             `json:"parts"`
	Before             OptimizeMetrics `json:"before"`
	After              OptimizeMetrics `json:"after"`
	Vertices           int             `json:"vertices"`
	Triangles          int             `json:"triangles"`
	ACMR               float64         `json:"acmr"`
	ATVR               float64         `json:"atvr"`
	RemovedDegenerates int             `json:"removedDegenerates"`
	RemovedDuplicates  int             `json:"removedDuplicates"`
	RemovedVertices    int             `json:"removedVertices"`
	Overdraw           *OverdrawReport `json:"overdraw,omitempty"`
}

// MeasureVertexCache simulates a FIFO post-transform vertex cache of cacheSize
// entries over m and returns vertex/triangle counts, cache misses, ACMR
// (misses / triangles) and ATVR (misses / unique referenced vertices).
func MeasureVertexCache(m render3d.Mesh, cacheSize int) OptimizeMetrics {
	if cacheSize <= 0 {
		cacheSize = DefaultOptimizeCacheSize
	}
	if cacheSize > MaxOptimizeCacheSize {
		cacheSize = MaxOptimizeCacheSize
	}
	metrics, _ := measureVertexCacheWithUnique(m, cacheSize)
	return metrics
}

// OptimizeVertexCache reorders triangle indices using Tom Forsyth's linear-speed
// LRU-32 vertex-cache optimization algorithm to minimize post-transform GPU
// vertex shader invocations. Tie-breaking is deterministic (lowest triangle
// index). Degenerate or out-of-range triangles are skipped.
func OptimizeVertexCache(indices []uint32, vertexCount int) []uint32 {
	triCount := len(indices) / 3
	if triCount == 0 || vertexCount <= 0 {
		return nil
	}

	// Pass 1: count valid incident triangles per vertex.
	adjCount := make([]int32, vertexCount)
	triAdded := make([]bool, triCount)
	validTris := 0
	for t := range triCount {
		v0, v1, v2 := indices[t*3], indices[t*3+1], indices[t*3+2]
		if int(v0) >= vertexCount || int(v1) >= vertexCount || int(v2) >= vertexCount ||
			v0 == v1 || v1 == v2 || v2 == v0 {
			triAdded[t] = true
			continue
		}
		adjCount[v0]++
		adjCount[v1]++
		adjCount[v2]++
		validTris++
	}
	if validTris == 0 {
		return nil
	}

	// Build flat CSR vertex-to-triangle adjacency list.
	adjStart := make([]int32, vertexCount)
	var totalAdj int32
	for v := range vertexCount {
		adjStart[v] = totalAdj
		totalAdj += adjCount[v]
	}
	adjTris := make([]int32, totalAdj)
	adjCursor := make([]int32, vertexCount)
	copy(adjCursor, adjStart)
	for t := range triCount {
		if triAdded[t] {
			continue
		}
		v0, v1, v2 := indices[t*3], indices[t*3+1], indices[t*3+2]
		adjTris[adjCursor[v0]] = int32(t)
		adjCursor[v0]++
		adjTris[adjCursor[v1]] = int32(t)
		adjCursor[v1]++
		adjTris[adjCursor[v2]] = int32(t)
		adjCursor[v2]++
	}

	cachePos := make([]int8, vertexCount)
	score := make([]float32, vertexCount)
	for v := range vertexCount {
		cachePos[v] = -1
		score[v] = forsythVertexScore(-1, adjCount[v])
	}

	triScore := make([]float32, triCount)
	for t := range triCount {
		if triAdded[t] {
			continue
		}
		v0, v1, v2 := indices[t*3], indices[t*3+1], indices[t*3+2]
		triScore[t] = score[v0] + score[v1] + score[v2]
	}

	// Maximum possible score of a triangle with no vertices in cache (all 3 have valence 1).
	maxNonCachedTriScore := 3 * forsythValenceScores[1]

	out := make([]uint32, 0, validTris*3)
	var cache [forsythMaxCacheSize + 3]uint32
	var newCache [forsythMaxCacheSize + 3]uint32
	cacheLen := 0
	bestTri := -1
	scanCursor := 0

	removeFromAdj := func(v uint32, t int32) {
		start := adjStart[v]
		n := adjCount[v]
		for k := range n {
			if adjTris[start+k] == t {
				adjTris[start+k] = adjTris[start+n-1]
				adjCount[v] = n - 1
				return
			}
		}
	}

	for range validTris {
		if bestTri < 0 {
			for scanCursor < triCount && triAdded[scanCursor] {
				scanCursor++
			}
			bestScore := float32(-1e30)
			for t := scanCursor; t < triCount; t++ {
				if triAdded[t] {
					continue
				}
				s := triScore[t]
				if s > bestScore {
					bestScore = s
					bestTri = t
					if s >= maxNonCachedTriScore {
						break
					}
				}
			}
			if bestTri < 0 {
				break
			}
		}

		t := bestTri
		v0, v1, v2 := indices[t*3], indices[t*3+1], indices[t*3+2]
		out = append(out, v0, v1, v2)
		triAdded[t] = true

		removeFromAdj(v0, int32(t))
		removeFromAdj(v1, int32(t))
		removeFromAdj(v2, int32(t))

		// Insert emitted triangle's vertices at the head of the LRU cache.
		newCache[0] = v0
		newCache[1] = v1
		newCache[2] = v2
		newLen := 3
		for k := range cacheLen {
			cv := cache[k]
			if cv != v0 && cv != v1 && cv != v2 {
				newCache[newLen] = cv
				newLen++
			}
		}

		// Update cache positions and vertex scores for all cached and evicted vertices.
		for pos := range newLen {
			cv := newCache[pos]
			if pos < forsythMaxCacheSize {
				cachePos[cv] = int8(pos)
			} else {
				cachePos[cv] = -1
			}
			score[cv] = forsythVertexScore(cachePos[cv], adjCount[cv])
		}

		// Recompute scores of triangles touching affected vertices and select next best triangle.
		nextBestTri := -1
		nextBestScore := float32(-1e30)
		for pos := range newLen {
			cv := newCache[pos]
			inCache := pos < forsythMaxCacheSize
			start := adjStart[cv]
			n := adjCount[cv]
			for k := range n {
				nt := int(adjTris[start+k])
				a, b, c := indices[nt*3], indices[nt*3+1], indices[nt*3+2]
				s := score[a] + score[b] + score[c]
				triScore[nt] = s
				if inCache && (s > nextBestScore || (s == nextBestScore && (nextBestTri < 0 || nt < nextBestTri))) {
					nextBestScore = s
					nextBestTri = nt
				}
			}
		}

		if newLen > forsythMaxCacheSize {
			newLen = forsythMaxCacheSize
		}
		copy(cache[:newLen], newCache[:newLen])
		cacheLen = newLen
		bestTri = nextBestTri
	}

	return out
}

// OptimizeVertexFetch reorders the vertex buffers of m (and any attached
// per-vertex buffers in att) into sequential first-use order along m.Indices,
// dropping unreferenced vertices and remapping m.Indices to a fresh slice.
// It returns the old-to-new vertex index map (^uint32(0) for dropped vertices).
func OptimizeVertexFetch(m *render3d.Mesh, att *VertexFetchAttachments) []uint32 {
	if m == nil {
		return nil
	}
	oldV := len(m.Positions)
	if oldV == 0 {
		return nil
	}
	if len(m.Indices) == 0 {
		remap := make([]uint32, oldV)
		for i := range oldV {
			remap[i] = uint32(i)
		}
		return remap
	}

	remap := make([]uint32, oldV)
	for i := range remap {
		remap[i] = ^uint32(0)
	}
	order := make([]uint32, 0, oldV)
	newIndices := make([]uint32, len(m.Indices))
	for i, idx := range m.Indices {
		if int(idx) >= oldV {
			newIndices[i] = idx
			continue
		}
		nv := remap[idx]
		if nv == ^uint32(0) {
			nv = uint32(len(order))
			remap[idx] = nv
			order = append(order, idx)
		}
		newIndices[i] = nv
	}
	m.Indices = newIndices
	remapVertexBuffers(m, att, oldV, order)
	return remap
}

// StripDegenerateTriangles removes triangles with out-of-range or repeated
// vertex indices (i0==i1 || i1==i2 || i2==i0) and exact duplicate triangles
// sharing the same cyclic vertex order (preserving opposite-winding backfaces).
func StripDegenerateTriangles(indices []uint32, vertexCount int) (clean []uint32, removedDegenerates int, removedDuplicates int) {
	triCount := len(indices) / 3
	if triCount == 0 {
		return nil, 0, 0
	}
	seen := make(map[[3]uint32]struct{}, triCount)
	clean = make([]uint32, 0, len(indices))
	for t := range triCount {
		i0, i1, i2 := indices[t*3], indices[t*3+1], indices[t*3+2]
		if int(i0) >= vertexCount || int(i1) >= vertexCount || int(i2) >= vertexCount ||
			i0 == i1 || i1 == i2 || i2 == i0 {
			removedDegenerates++
			continue
		}
		key := canonicalCyclicTri(i0, i1, i2)
		if _, dup := seen[key]; dup {
			removedDuplicates++
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, i0, i1, i2)
	}
	return clean, removedDegenerates, removedDuplicates
}

func canonicalCyclicTri(a, b, c uint32) [3]uint32 {
	if b < a && b < c {
		return [3]uint32{b, c, a}
	}
	if c < a && c < b {
		return [3]uint32{c, a, b}
	}
	return [3]uint32{a, b, c}
}

type exactVertexKey struct {
	pos            [3]uint32
	normal         [3]uint32
	tangent        [4]uint32
	uv             [2]uint32
	uv2            [2]uint32
	color          core.Color
	linearColor    [4]uint32
	skinJoints     [4]uint16
	skinWeights    [4]uint32
	hasNormal      bool
	hasTangent     bool
	hasUV          bool
	hasUV2         bool
	hasColor       bool
	hasLinearColor bool
	hasSkin        bool
}

func canonF32(v float32) uint32 {
	if v == 0 {
		return 0
	}
	return math.Float32bits(v)
}

// DeduplicateVertices merges vertices whose position, normal, tangent, UV,
// UV2, color, skinning and morph target deltas match bit-for-bit (treating
// -0.0 and +0.0 as equal) and remaps m.Indices. Returns the number of merged
// duplicate vertices.
func DeduplicateVertices(m *render3d.Mesh, att *VertexFetchAttachments) int {
	if m == nil {
		return 0
	}
	oldV := len(m.Positions)
	if oldV == 0 {
		return 0
	}
	if len(m.Indices) == 0 && oldV >= 3 {
		triCount := oldV / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	hasNormal := len(m.Normals) == oldV
	hasTangent := len(m.Tangents) == oldV
	hasUV := len(m.UVs) == oldV
	hasUV2 := len(m.UV2s) == oldV
	hasColor := len(m.Colors) == oldV

	var linearColors []math3d.Vec4
	if att != nil && len(att.VertexColors) == oldV {
		linearColors = att.VertexColors
	} else if len(m.LinearColors) == oldV {
		linearColors = m.LinearColors
	}
	hasLinearColor := len(linearColors) == oldV

	var skin *scenemodel.PartSkin
	if att != nil && att.Skin != nil && len(att.Skin.Joints) == oldV && len(att.Skin.Weights) == oldV {
		skin = att.Skin
	}
	hasSkin := skin != nil

	var morphs []scenemodel.MorphTarget
	if att != nil && len(att.MorphTargets) > 0 {
		morphs = att.MorphTargets
	}

	morphMatch := func(a, b uint32) bool {
		for ti := range morphs {
			mt := &morphs[ti]
			if len(mt.Positions) == oldV {
				pa, pb := mt.Positions[a], mt.Positions[b]
				if canonF32(pa.X) != canonF32(pb.X) || canonF32(pa.Y) != canonF32(pb.Y) || canonF32(pa.Z) != canonF32(pb.Z) {
					return false
				}
			}
			if len(mt.Normals) == oldV {
				na, nb := mt.Normals[a], mt.Normals[b]
				if canonF32(na.X) != canonF32(nb.X) || canonF32(na.Y) != canonF32(nb.Y) || canonF32(na.Z) != canonF32(nb.Z) {
					return false
				}
			}
		}
		return true
	}

	buckets := make(map[exactVertexKey][]uint32, oldV)
	oldToNew := make([]uint32, oldV)
	order := make([]uint32, 0, oldV)

	for i := range oldV {
		p := m.Positions[i]
		k := exactVertexKey{
			pos:            [3]uint32{canonF32(p.X), canonF32(p.Y), canonF32(p.Z)},
			hasNormal:      hasNormal,
			hasTangent:     hasTangent,
			hasUV:          hasUV,
			hasUV2:         hasUV2,
			hasColor:       hasColor,
			hasLinearColor: hasLinearColor,
			hasSkin:        hasSkin,
		}
		if hasNormal {
			n := m.Normals[i]
			k.normal = [3]uint32{canonF32(n.X), canonF32(n.Y), canonF32(n.Z)}
		}
		if hasTangent {
			t := m.Tangents[i]
			k.tangent = [4]uint32{canonF32(t.X), canonF32(t.Y), canonF32(t.Z), canonF32(t.W)}
		}
		if hasUV {
			u := m.UVs[i]
			k.uv = [2]uint32{canonF32(u.X), canonF32(u.Y)}
		}
		if hasUV2 {
			u2 := m.UV2s[i]
			k.uv2 = [2]uint32{canonF32(u2.X), canonF32(u2.Y)}
		}
		if hasColor {
			k.color = m.Colors[i]
		}
		if hasLinearColor {
			lc := linearColors[i]
			k.linearColor = [4]uint32{canonF32(lc.X), canonF32(lc.Y), canonF32(lc.Z), canonF32(lc.W)}
		}
		if hasSkin {
			k.skinJoints = skin.Joints[i]
			w := skin.Weights[i]
			k.skinWeights = [4]uint32{canonF32(w.X), canonF32(w.Y), canonF32(w.Z), canonF32(w.W)}
		}

		matched := false
		if cands, ok := buckets[k]; ok {
			if len(morphs) == 0 {
				oldToNew[i] = cands[0]
				matched = true
			} else {
				for _, newIdx := range cands {
					if morphMatch(order[newIdx], uint32(i)) {
						oldToNew[i] = newIdx
						matched = true
						break
					}
				}
			}
		}
		if !matched {
			newIdx := uint32(len(order))
			order = append(order, uint32(i))
			oldToNew[i] = newIdx
			buckets[k] = append(buckets[k], newIdx)
		}
	}

	removed := oldV - len(order)
	if removed == 0 {
		return 0
	}

	newIndices := make([]uint32, len(m.Indices))
	for i, idx := range m.Indices {
		if int(idx) < oldV {
			newIndices[i] = oldToNew[idx]
		} else {
			newIndices[i] = idx
		}
	}
	m.Indices = newIndices
	remapVertexBuffers(m, att, oldV, order)
	return removed
}

func remapVertexBuffers(m *render3d.Mesh, att *VertexFetchAttachments, oldV int, order []uint32) {
	newV := len(order)
	pos := make([]math3d.Vec3, newV)
	for dst, src := range order {
		pos[dst] = m.Positions[src]
	}
	m.Positions = pos

	if len(m.Normals) == oldV {
		buf := make([]math3d.Vec3, newV)
		for dst, src := range order {
			buf[dst] = m.Normals[src]
		}
		m.Normals = buf
	}
	if len(m.Tangents) == oldV {
		buf := make([]math3d.Vec4, newV)
		for dst, src := range order {
			buf[dst] = m.Tangents[src]
		}
		m.Tangents = buf
	}
	if len(m.UVs) == oldV {
		buf := make([]math3d.Vec2, newV)
		for dst, src := range order {
			buf[dst] = m.UVs[src]
		}
		m.UVs = buf
	}
	if len(m.UV2s) == oldV {
		buf := make([]math3d.Vec2, newV)
		for dst, src := range order {
			buf[dst] = m.UV2s[src]
		}
		m.UV2s = buf
	}
	if len(m.Colors) == oldV {
		buf := make([]core.Color, newV)
		for dst, src := range order {
			buf[dst] = m.Colors[src]
		}
		m.Colors = buf
	}
	if len(m.LinearColors) == oldV {
		buf := make([]math3d.Vec4, newV)
		for dst, src := range order {
			buf[dst] = m.LinearColors[src]
		}
		m.LinearColors = buf
	}

	if att == nil {
		return
	}
	if len(att.VertexColors) == oldV {
		buf := make([]math3d.Vec4, newV)
		for dst, src := range order {
			buf[dst] = att.VertexColors[src]
		}
		att.VertexColors = buf
	}
	if att.Skin != nil {
		newSkin := &scenemodel.PartSkin{}
		if len(att.Skin.Joints) == oldV {
			joints := make([][4]uint16, newV)
			for dst, src := range order {
				joints[dst] = att.Skin.Joints[src]
			}
			newSkin.Joints = joints
		} else {
			newSkin.Joints = att.Skin.Joints
		}
		if len(att.Skin.Weights) == oldV {
			weights := make([]math3d.Vec4, newV)
			for dst, src := range order {
				weights[dst] = att.Skin.Weights[src]
			}
			newSkin.Weights = weights
		} else {
			newSkin.Weights = att.Skin.Weights
		}
		att.Skin = newSkin
	}
	if len(att.MorphTargets) > 0 {
		newTargets := make([]scenemodel.MorphTarget, len(att.MorphTargets))
		for ti, mt := range att.MorphTargets {
			nt := scenemodel.MorphTarget{Name: mt.Name}
			if len(mt.Positions) == oldV {
				mp := make([]math3d.Vec3, newV)
				for dst, src := range order {
					mp[dst] = mt.Positions[src]
				}
				nt.Positions = mp
			} else {
				nt.Positions = mt.Positions
			}
			if len(mt.Normals) == oldV {
				mn := make([]math3d.Vec3, newV)
				for dst, src := range order {
					mn[dst] = mt.Normals[src]
				}
				nt.Normals = mn
			} else {
				nt.Normals = mt.Normals
			}
			newTargets[ti] = nt
		}
		att.MorphTargets = newTargets
	}
}

// OptimizeMesh runs degenerate/duplicate stripping, optional exact vertex
// deduplication, Forsyth vertex-cache reordering and first-use vertex-fetch
// locality reordering on a single mesh and its optional attachments.
func OptimizeMesh(m *render3d.Mesh, att *VertexFetchAttachments, opts OptimizeOptions) OptimizeReport {
	cacheSize := opts.CacheSize
	if cacheSize <= 0 {
		cacheSize = DefaultOptimizeCacheSize
	}
	if cacheSize > MaxOptimizeCacheSize {
		cacheSize = MaxOptimizeCacheSize
	}
	before := MeasureVertexCache(*m, cacheSize)
	var overdraw *OverdrawReport
	if opts.OverdrawThreshold > 0 {
		overdraw = &OverdrawReport{Threshold: opts.OverdrawThreshold, Before: MeasureOverdraw(*m)}
	}

	if len(m.Positions) >= 3 && len(m.Indices) == 0 {
		triCount := len(m.Positions) / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	if opts.Dedup {
		DeduplicateVertices(m, att)
	}

	clean, removedDegen, removedDup := StripDegenerateTriangles(m.Indices, len(m.Positions))
	whole := *m
	m.Faces = nil // the cache order takes the triangles of a polygon apart
	switch {
	case opts.SkipCacheOrder:
		m.Indices = clean
		meshfaces.Carry(m, &whole)
	case opts.TuneCache:
		m.Indices = OptimizeVertexCacheTuned(clean, len(m.Positions), cacheSize)
	default:
		m.Indices = OptimizeVertexCache(clean, len(m.Positions))
	}
	if overdraw != nil {
		m.Indices = OptimizeOverdraw(m.Indices, m.Positions, cacheSize, opts.OverdrawThreshold)
	}
	if !opts.SkipFetchOrder {
		OptimizeVertexFetch(m, att)
	}
	if overdraw != nil {
		overdraw.After = MeasureOverdraw(*m)
	}

	after := MeasureVertexCache(*m, cacheSize)
	removedVerts := before.Vertices - after.Vertices
	if removedVerts < 0 {
		removedVerts = 0
	}

	return OptimizeReport{
		CacheSize:          cacheSize,
		Dedup:              opts.Dedup,
		Parts:              1,
		Before:             before,
		After:              after,
		Vertices:           after.Vertices,
		Triangles:          after.Triangles,
		ACMR:               after.ACMR,
		ATVR:               after.ATVR,
		RemovedDegenerates: removedDegen,
		RemovedDuplicates:  removedDup,
		RemovedVertices:    removedVerts,
		Overdraw:           overdraw,
	}
}

// OptimizeBuilt optimizes every drawable part (including morph targets, skins,
// vertex colors and LODs) in b for GPU post-transform vertex cache and
// pre-transform vertex fetch locality.
func OptimizeBuilt(b *scenemodel.Built, opts OptimizeOptions) OptimizeReport {
	cacheSize := opts.CacheSize
	if cacheSize <= 0 {
		cacheSize = DefaultOptimizeCacheSize
	}
	if cacheSize > MaxOptimizeCacheSize {
		cacheSize = MaxOptimizeCacheSize
	}
	opts.CacheSize = cacheSize

	rep := OptimizeReport{
		CacheSize: cacheSize,
		Dedup:     opts.Dedup,
	}
	if opts.OverdrawThreshold > 0 {
		rep.Overdraw = &OverdrawReport{Threshold: opts.OverdrawThreshold}
	}
	if b == nil {
		return rep
	}

	var beforeMisses, beforeTris, beforeVerts, beforeUnique int
	var afterMisses, afterTris, afterVerts, afterUnique int

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.Parts++

			bm, bUniq := measureVertexCacheWithUnique(p.Mesh, cacheSize)
			beforeMisses += bm.Misses
			beforeTris += bm.Triangles
			beforeVerts += bm.Vertices
			beforeUnique += bUniq

			morphs := d.MorphTargets(pi)
			att := &VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}

			if opts.Keep != nil && opts.Keep(p) {
				afterMisses, afterTris, afterVerts, afterUnique = afterMisses+bm.Misses, afterTris+bm.Triangles, afterVerts+bm.Vertices, afterUnique+bUniq
				continue
			}
			partRep := OptimizeMesh(&p.Mesh, att, opts)
			p.VertexColors = att.VertexColors
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			p.Skin = att.Skin
			if len(morphs) > 0 {
				_ = d.SetMorphTargets(pi, att.MorphTargets)
			}

			// Optimize any prebuilt LOD meshes on this part as well.
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodAtt := &VertexFetchAttachments{
					VertexColors: lod.VertexColors,
					Skin:         lod.Skin,
				}
				OptimizeMesh(&lod.Mesh, lodAtt, opts)
				lod.VertexColors = lodAtt.VertexColors
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Skin = lodAtt.Skin
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}

			rep.RemovedDegenerates += partRep.RemovedDegenerates
			if partRep.Overdraw != nil {
				rep.Overdraw.Before.Add(partRep.Overdraw.Before)
				rep.Overdraw.After.Add(partRep.Overdraw.After)
			}
			rep.RemovedDuplicates += partRep.RemovedDuplicates

			am, aUniq := measureVertexCacheWithUnique(p.Mesh, cacheSize)
			afterMisses += am.Misses
			afterTris += am.Triangles
			afterVerts += am.Vertices
			afterUnique += aUniq
		}
	}

	rep.Before = aggregateOptimizeMetrics(beforeVerts, beforeTris, beforeMisses, beforeUnique)
	rep.After = aggregateOptimizeMetrics(afterVerts, afterTris, afterMisses, afterUnique)
	rep.Vertices = rep.After.Vertices
	rep.Triangles = rep.After.Triangles
	rep.ACMR = rep.After.ACMR
	rep.ATVR = rep.After.ATVR
	if beforeVerts > afterVerts {
		rep.RemovedVertices = beforeVerts - afterVerts
	}
	return rep
}

func measureVertexCacheWithUnique(m render3d.Mesh, cacheSize int) (OptimizeMetrics, int) {
	vCount := len(m.Positions)
	if vCount < 3 {
		return OptimizeMetrics{Vertices: vCount}, 0
	}
	indexed := len(m.Indices) >= 3
	triCount := vCount / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	var fifo [MaxOptimizeCacheSize]uint32
	fifoCount := 0
	fifoHead := 0
	misses := 0
	validTris := 0
	used := make([]bool, vCount)
	uniqueVerts := 0

	for ti := range triCount {
		var r0, r1, r2 int
		if indexed {
			r0, r1, r2 = int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])
		} else {
			r0, r1, r2 = ti*3, ti*3+1, ti*3+2
		}
		if r0 >= vCount || r1 >= vCount || r2 >= vCount {
			continue
		}
		for _, idx := range [3]uint32{uint32(r0), uint32(r1), uint32(r2)} {
			if !used[idx] {
				used[idx] = true
				uniqueVerts++
			}
			hit := false
			for k := range fifoCount {
				if fifo[k] == idx {
					hit = true
					break
				}
			}
			if !hit {
				misses++
				if fifoCount < cacheSize {
					fifo[fifoCount] = idx
					fifoCount++
				} else {
					fifo[fifoHead] = idx
					fifoHead++
					if fifoHead == cacheSize {
						fifoHead = 0
					}
				}
			}
		}
		validTris++
	}
	return aggregateOptimizeMetrics(vCount, validTris, misses, uniqueVerts), uniqueVerts
}

func aggregateOptimizeMetrics(verts, tris, misses, uniqueVerts int) OptimizeMetrics {
	var acmr, atvr float64
	if tris > 0 {
		acmr = float64(misses) / float64(tris)
	}
	if uniqueVerts > 0 {
		atvr = float64(misses) / float64(uniqueVerts)
	}
	return OptimizeMetrics{
		Vertices:  verts,
		Triangles: tris,
		Misses:    misses,
		ACMR:      round4Opt(acmr),
		ATVR:      round4Opt(atvr),
	}
}

func round4Opt(v float64) float64 {
	return math.Round(v*10000) / 10000
}
