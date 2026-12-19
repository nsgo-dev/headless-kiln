package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshOptimizeCacheSize is the default simulated GPU post-transform vertex cache size.
	DefaultMeshOptimizeCacheSize = 32
	// MinMeshOptimizeCacheSize is the minimum supported simulated vertex cache size.
	MinMeshOptimizeCacheSize = 8
	// MaxMeshOptimizeCacheSize is the maximum supported simulated vertex cache size.
	MaxMeshOptimizeCacheSize = 64

	// Tom Forsyth's "Linear-Speed Vertex Cache Optimisation" (2006) scoring constants.
	moptCacheDecayPower   = 1.5
	moptLastTriScore      = 0.75
	moptValenceBoostScale = 2.0
	moptValenceBoostPower = 0.5
	moptValenceTableSize  = 64
)

var moptValenceScores [moptValenceTableSize]float32

func init() {
	moptValenceScores[0] = -1.0
	for n := 1; n < moptValenceTableSize; n++ {
		moptValenceScores[n] = float32(moptValenceBoostScale * math.Pow(float64(n), -moptValenceBoostPower))
	}
}

// MeshOptimizeOptions configures OptimizeMeshBuilt and OptimizeMeshGLB.
type MeshOptimizeOptions struct {
	// OptimizeCache reorders triangle indices using Tom Forsyth's linear-speed vertex-cache optimization (default true).
	OptimizeCache bool
	// CacheSize is the simulated post-transform vertex cache size in [8, 64] (default 32).
	CacheSize int
	// OptimizeFetch reorders vertex buffers by first appearance in the optimized index buffer (default true).
	OptimizeFetch bool
	// DeduplicateVerts merges identical-attribute vertices and drops unreferenced vertices before cache optimization (default true).
	DeduplicateVerts bool
}

// DefaultMeshOptimizeOptions returns the default GPU vertex-cache and vertex-fetch optimization options.
func DefaultMeshOptimizeOptions() MeshOptimizeOptions {
	return MeshOptimizeOptions{
		OptimizeCache:    true,
		CacheSize:        DefaultMeshOptimizeCacheSize,
		OptimizeFetch:    true,
		DeduplicateVerts: true,
	}
}

// MeshOptimizeReport summarizes before/after GPU vertex-cache and vertex-fetch optimization metrics.
type MeshOptimizeReport struct {
	Input             string  `json:"input,omitempty"`
	Output            string  `json:"output,omitempty"`
	Submeshes         int     `json:"submeshes"`
	InputVertices     int     `json:"inputVertices"`
	OutputVertices    int     `json:"outputVertices"`
	Triangles         int     `json:"triangles"`
	CacheSize         int     `json:"cacheSize"`
	ACMRBefore        float64 `json:"acmrBefore"`
	ACMRAfter         float64 `json:"acmrAfter"`
	ATVRBefore        float64 `json:"atvrBefore"`
	ATVRAfter         float64 `json:"atvrAfter"`
	CacheMissesBefore int     `json:"cacheMissesBefore"`
	CacheMissesAfter  int     `json:"cacheMissesAfter"`
}

func moptValidateOptions(opts MeshOptimizeOptions) error {
	if opts.CacheSize < MinMeshOptimizeCacheSize || opts.CacheSize > MaxMeshOptimizeCacheSize {
		return fmt.Errorf("meshoptimize: cache-size must be in [%d, %d], got %d",
			MinMeshOptimizeCacheSize, MaxMeshOptimizeCacheSize, opts.CacheSize)
	}
	return nil
}

// OptimizeMeshBuilt optimizes every submesh in b in place for GPU post-transform vertex-cache
// and vertex-fetch locality, returning aggregate before/after ACMR and ATVR metrics.
func OptimizeMeshBuilt(b *scenemodel.Built, opts MeshOptimizeOptions) (MeshOptimizeReport, error) {
	if b == nil {
		return MeshOptimizeReport{}, errors.New("meshoptimize: nil built scene")
	}
	if err := moptValidateOptions(opts); err != nil {
		return MeshOptimizeReport{}, err
	}

	rep := MeshOptimizeReport{
		CacheSize: opts.CacheSize,
	}
	var uniqueBefore, uniqueAfter int

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}

			stats := moptOptimizePart(&p.Mesh, att, opts)
			rep.Submeshes++
			rep.InputVertices += stats.inputVertices
			rep.OutputVertices += stats.outputVertices
			rep.Triangles += stats.triangles
			rep.CacheMissesBefore += stats.missesBefore
			rep.CacheMissesAfter += stats.missesAfter
			uniqueBefore += stats.uniqueBefore
			uniqueAfter += stats.uniqueAfter

			p.VertexColors = att.VertexColors
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			p.Skin = att.Skin
			if len(morphs) > 0 {
				_ = d.SetMorphTargets(pi, att.MorphTargets)
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodAtt := &scenemesh.VertexFetchAttachments{
					VertexColors: lod.VertexColors,
					Skin:         lod.Skin,
				}
				moptOptimizePart(&lod.Mesh, lodAtt, opts)
				lod.VertexColors = lodAtt.VertexColors
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Skin = lodAtt.Skin
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	if rep.Triangles > 0 {
		rep.ACMRBefore = float64(rep.CacheMissesBefore) / float64(rep.Triangles)
		rep.ACMRAfter = float64(rep.CacheMissesAfter) / float64(rep.Triangles)
	}
	if uniqueBefore > 0 {
		rep.ATVRBefore = float64(rep.CacheMissesBefore) / float64(uniqueBefore)
	}
	if uniqueAfter > 0 {
		rep.ATVRAfter = float64(rep.CacheMissesAfter) / float64(uniqueAfter)
	}
	return rep, nil
}

// OptimizeMeshGLB loads inPath, optimizes triangle order and vertex layout per submesh
// according to opts, and writes the resulting deterministic GLB atomically to outPath.
func OptimizeMeshGLB(inPath, outPath string, opts MeshOptimizeOptions) (MeshOptimizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshOptimizeReport{}, errors.New("meshoptimize: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshOptimizeReport{}, errors.New("meshoptimize: output path is required")
	}
	if err := moptValidateOptions(opts); err != nil {
		return MeshOptimizeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: resolve %s: %w", inPath, err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: load %s: %s", inPath, d.Message)
			}
		}
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: load %s: empty scene", inPath)
	}

	rep, err := OptimizeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshOptimizeReport{}, err
	}
	rep.Input = inPath

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: export %s: %w", outPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := moptWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshOptimizeReport{}, fmt.Errorf("meshoptimize: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type moptPartStats struct {
	inputVertices  int
	outputVertices int
	triangles      int
	missesBefore   int
	uniqueBefore   int
	missesAfter    int
	uniqueAfter    int
}

func moptOptimizePart(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts MeshOptimizeOptions) moptPartStats {
	vIn := len(m.Positions)
	if vIn == 0 {
		return moptPartStats{}
	}

	// Materialize sequential indices for unindexed triangle soup.
	if len(m.Indices) == 0 && vIn >= 3 {
		triCount := vIn / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	tris := len(m.Indices) / 3
	missesBefore, uniqueBefore := moptMeasureFIFO(m.Indices, len(m.Positions), opts.CacheSize)

	if opts.DeduplicateVerts {
		moptDeduplicateVertices(m, att)
	}
	if opts.OptimizeCache && tris > 1 {
		m.Indices = moptForsythOptimize(m.Indices, len(m.Positions), opts.CacheSize)
	}
	if opts.OptimizeFetch && len(m.Indices) > 0 {
		scenemesh.OptimizeVertexFetch(m, att)
	}

	missesAfter, uniqueAfter := moptMeasureFIFO(m.Indices, len(m.Positions), opts.CacheSize)
	return moptPartStats{
		inputVertices:  vIn,
		outputVertices: len(m.Positions),
		triangles:      len(m.Indices) / 3,
		missesBefore:   missesBefore,
		uniqueBefore:   uniqueBefore,
		missesAfter:    missesAfter,
		uniqueAfter:    uniqueAfter,
	}
}

// moptMeasureFIFO simulates a FIFO post-transform vertex cache of cacheSize entries
// and returns (cacheMisses, uniqueReferencedVertices).
func moptMeasureFIFO(indices []uint32, vertexCount, cacheSize int) (misses int, uniqueVerts int) {
	triCount := len(indices) / 3
	if triCount == 0 || vertexCount == 0 {
		return 0, 0
	}

	var fifo [MaxMeshOptimizeCacheSize]uint32
	filled := 0
	head := 0
	seen := make([]bool, vertexCount)

	nIdx := triCount * 3
	for i := range nIdx {
		v := indices[i]
		if int(v) < vertexCount && !seen[v] {
			seen[v] = true
			uniqueVerts++
		}
		hit := false
		for c := range filled {
			if fifo[c] == v {
				hit = true
				break
			}
		}
		if !hit {
			misses++
			fifo[head] = v
			head++
			if head == cacheSize {
				head = 0
			}
			if filled < cacheSize {
				filled++
			}
		}
	}
	return misses, uniqueVerts
}

func moptBuildCacheScores(cacheSize int) []float32 {
	scores := make([]float32, cacheSize)
	for pos := range cacheSize {
		if pos < 3 {
			scores[pos] = moptLastTriScore
		} else {
			s := 1.0 - float64(pos-3)/float64(cacheSize-3)
			scores[pos] = float32(math.Pow(s, moptCacheDecayPower))
		}
	}
	return scores
}

func moptFindVertexScore(cachePos int, activeTris int32, cacheScores []float32) float32 {
	if activeTris <= 0 {
		return -1.0
	}
	var score float32
	if cachePos >= 0 && cachePos < len(cacheScores) {
		score = cacheScores[cachePos]
	}
	if int(activeTris) < moptValenceTableSize {
		score += moptValenceScores[activeTris]
	} else {
		score += float32(moptValenceBoostScale * math.Pow(float64(activeTris), -moptValenceBoostPower))
	}
	return score
}

// moptForsythOptimize reorders triangle indices using Tom Forsyth's linear-speed
// LRU vertex-cache optimization algorithm for the requested cacheSize.
// Tie-breaking is deterministic by lowest triangle index.
func moptForsythOptimize(indices []uint32, vertexCount, cacheSize int) []uint32 {
	triCount := len(indices) / 3
	if triCount <= 1 || vertexCount == 0 {
		out := make([]uint32, len(indices))
		copy(out, indices)
		return out
	}

	cacheScores := moptBuildCacheScores(cacheSize)

	// Pass 1: Count active incident triangles per vertex (deduplicating repeated vertices within a triangle).
	vActiveTris := make([]int32, vertexCount)
	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		if int(a) < vertexCount {
			vActiveTris[a]++
		}
		if int(b) < vertexCount && b != a {
			vActiveTris[b]++
		}
		if int(c) < vertexCount && c != a && c != b {
			vActiveTris[c]++
		}
	}

	// Build CSR adjacency table from vertex -> incident triangles.
	vAdjStart := make([]int32, vertexCount+1)
	for v := range vertexCount {
		vAdjStart[v+1] = vAdjStart[v] + vActiveTris[v]
	}
	vAdjTris := make([]int32, vAdjStart[vertexCount])
	vAdjFill := make([]int32, vertexCount)
	copy(vAdjFill, vAdjStart[:vertexCount])

	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		if int(a) < vertexCount {
			vAdjTris[vAdjFill[a]] = int32(t)
			vAdjFill[a]++
		}
		if int(b) < vertexCount && b != a {
			vAdjTris[vAdjFill[b]] = int32(t)
			vAdjFill[b]++
		}
		if int(c) < vertexCount && c != a && c != b {
			vAdjTris[vAdjFill[c]] = int32(t)
			vAdjFill[c]++
		}
	}

	// Initialize vertex scores and cache positions.
	vCachePos := make([]int8, vertexCount)
	vScore := make([]float32, vertexCount)
	for v := range vertexCount {
		vCachePos[v] = -1
		vScore[v] = moptFindVertexScore(-1, vActiveTris[v], cacheScores)
	}

	// Compute initial triangle scores and pick initial best triangle.
	triScore := make([]float32, triCount)
	bestTri := -1
	bestScore := float32(-math.MaxFloat32)
	for t := range triCount {
		base := t * 3
		a, b, c := indices[base], indices[base+1], indices[base+2]
		var s float32
		if int(a) < vertexCount {
			s += vScore[a]
		}
		if int(b) < vertexCount {
			s += vScore[b]
		}
		if int(c) < vertexCount {
			s += vScore[c]
		}
		triScore[t] = s
		if s > bestScore {
			bestScore = s
			bestTri = t
		}
	}

	triAdded := make([]bool, triCount)
	out := make([]uint32, 0, len(indices))

	var cache [MaxMeshOptimizeCacheSize + 3]uint32
	cacheLen := 0
	scanCursor := 0

	removeTriFromVertex := func(v uint32, t int32) {
		if int(v) >= vertexCount {
			return
		}
		start := vAdjStart[v]
		active := vActiveTris[v]
		for k := range active {
			if vAdjTris[start+k] == t {
				last := active - 1
				vAdjTris[start+k] = vAdjTris[start+last]
				vActiveTris[v] = last
				return
			}
		}
	}

	for range triCount {
		if bestTri < 0 {
			// Fallback: scan deterministically for the highest-scoring remaining triangle
			// starting from the first unemitted triangle.
			for scanCursor < triCount && triAdded[scanCursor] {
				scanCursor++
			}
			if scanCursor >= triCount {
				break
			}
			bestTri = scanCursor
			bestScore = triScore[scanCursor]
			for t := scanCursor + 1; t < triCount; t++ {
				if triAdded[t] {
					continue
				}
				if triScore[t] > bestScore {
					bestScore = triScore[t]
					bestTri = t
				}
			}
		}

		triAdded[bestTri] = true
		base := bestTri * 3
		i0, i1, i2 := indices[base], indices[base+1], indices[base+2]
		out = append(out, i0, i1, i2)

		// Collect distinct valid vertices of bestTri.
		var triVerts [3]uint32
		triVertCount := 0
		if int(i0) < vertexCount {
			triVerts[triVertCount] = i0
			triVertCount++
		}
		if int(i1) < vertexCount && i1 != i0 {
			triVerts[triVertCount] = i1
			triVertCount++
		}
		if int(i2) < vertexCount && i2 != i0 && i2 != i1 {
			triVerts[triVertCount] = i2
			triVertCount++
		}

		// Update adjacency and build new LRU cache with triVerts at front.
		var newCache [MaxMeshOptimizeCacheSize + 3]uint32
		newLen := 0
		for k := range triVertCount {
			v := triVerts[k]
			removeTriFromVertex(v, int32(bestTri))
			newCache[newLen] = v
			newLen++
		}
		for k := range cacheLen {
			v := cache[k]
			dup := false
			for j := range triVertCount {
				if triVerts[j] == v {
					dup = true
					break
				}
			}
			if !dup {
				newCache[newLen] = v
				newLen++
			}
		}

		// Update cache positions and vertex scores for all entries in newCache[:newLen].
		for pos := range newLen {
			v := newCache[pos]
			if pos < cacheSize {
				vCachePos[v] = int8(pos)
				vScore[v] = moptFindVertexScore(pos, vActiveTris[v], cacheScores)
			} else {
				vCachePos[v] = -1
				vScore[v] = moptFindVertexScore(-1, vActiveTris[v], cacheScores)
			}
		}

		// Update scores of all active triangles adjacent to any vertex in newCache[:newLen]
		// and select the next best triangle deterministically (lowest triangle index breaks ties).
		nextBestTri := -1
		nextBestScore := float32(-math.MaxFloat32)
		for pos := range newLen {
			v := newCache[pos]
			start := vAdjStart[v]
			active := vActiveTris[v]
			for k := range active {
				t := int(vAdjTris[start+k])
				tb := t * 3
				a, b, c := indices[tb], indices[tb+1], indices[tb+2]
				var s float32
				if int(a) < vertexCount {
					s += vScore[a]
				}
				if int(b) < vertexCount {
					s += vScore[b]
				}
				if int(c) < vertexCount {
					s += vScore[c]
				}
				triScore[t] = s
				if s > nextBestScore || (s == nextBestScore && (nextBestTri < 0 || t < nextBestTri)) {
					nextBestScore = s
					nextBestTri = t
				}
			}
		}

		if newLen > cacheSize {
			newLen = cacheSize
		}
		copy(cache[:newLen], newCache[:newLen])
		cacheLen = newLen
		bestTri = nextBestTri
	}

	// Preserve any trailing non-triangle indices if present.
	if rem := len(indices) - triCount*3; rem > 0 {
		out = append(out, indices[triCount*3:]...)
	}
	return out
}

type moptVertexKey struct {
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

func moptCanonF32(v float32) uint32 {
	if v == 0 {
		return 0
	}
	return math.Float32bits(v)
}

// moptDeduplicateVertices merges referenced vertices whose attributes match bit-for-bit
// (treating -0.0 and +0.0 as equal) and drops unreferenced vertices.
func moptDeduplicateVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) {
	oldV := len(m.Positions)
	if oldV == 0 || len(m.Indices) == 0 {
		return
	}

	referenced := make([]bool, oldV)
	for _, idx := range m.Indices {
		if int(idx) < oldV {
			referenced[idx] = true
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
				if moptCanonF32(pa.X) != moptCanonF32(pb.X) || moptCanonF32(pa.Y) != moptCanonF32(pb.Y) || moptCanonF32(pa.Z) != moptCanonF32(pb.Z) {
					return false
				}
			}
			if len(mt.Normals) == oldV {
				na, nb := mt.Normals[a], mt.Normals[b]
				if moptCanonF32(na.X) != moptCanonF32(nb.X) || moptCanonF32(na.Y) != moptCanonF32(nb.Y) || moptCanonF32(na.Z) != moptCanonF32(nb.Z) {
					return false
				}
			}
		}
		return true
	}

	buckets := make(map[moptVertexKey][]uint32, oldV)
	oldToNew := make([]uint32, oldV)
	order := make([]uint32, 0, oldV)

	for i := range oldV {
		if !referenced[i] {
			continue
		}
		p := m.Positions[i]
		k := moptVertexKey{
			pos:            [3]uint32{moptCanonF32(p.X), moptCanonF32(p.Y), moptCanonF32(p.Z)},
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
			k.normal = [3]uint32{moptCanonF32(n.X), moptCanonF32(n.Y), moptCanonF32(n.Z)}
		}
		if hasTangent {
			t := m.Tangents[i]
			k.tangent = [4]uint32{moptCanonF32(t.X), moptCanonF32(t.Y), moptCanonF32(t.Z), moptCanonF32(t.W)}
		}
		if hasUV {
			u := m.UVs[i]
			k.uv = [2]uint32{moptCanonF32(u.X), moptCanonF32(u.Y)}
		}
		if hasUV2 {
			u2 := m.UV2s[i]
			k.uv2 = [2]uint32{moptCanonF32(u2.X), moptCanonF32(u2.Y)}
		}
		if hasColor {
			k.color = m.Colors[i]
		}
		if hasLinearColor {
			lc := linearColors[i]
			k.linearColor = [4]uint32{moptCanonF32(lc.X), moptCanonF32(lc.Y), moptCanonF32(lc.Z), moptCanonF32(lc.W)}
		}
		if hasSkin {
			k.skinJoints = skin.Joints[i]
			w := skin.Weights[i]
			k.skinWeights = [4]uint32{moptCanonF32(w.X), moptCanonF32(w.Y), moptCanonF32(w.Z), moptCanonF32(w.W)}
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

	if len(order) == oldV {
		return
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
	moptRemapVertexBuffers(m, att, oldV, order)
}

func moptRemapVertexBuffers(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, oldV int, order []uint32) {
	newV := len(order)
	pos := make([]math3d.Vec3, newV)
	for dst, src := range order {
		pos[dst] = m.Positions[src]
	}
	m.Positions = pos

	if len(m.Normals) == oldV {
		normals := make([]math3d.Vec3, newV)
		for dst, src := range order {
			normals[dst] = m.Normals[src]
		}
		m.Normals = normals
	}
	if len(m.Tangents) == oldV {
		tangents := make([]math3d.Vec4, newV)
		for dst, src := range order {
			tangents[dst] = m.Tangents[src]
		}
		m.Tangents = tangents
	}
	if len(m.UVs) == oldV {
		uvs := make([]math3d.Vec2, newV)
		for dst, src := range order {
			uvs[dst] = m.UVs[src]
		}
		m.UVs = uvs
	}
	if len(m.UV2s) == oldV {
		uv2s := make([]math3d.Vec2, newV)
		for dst, src := range order {
			uv2s[dst] = m.UV2s[src]
		}
		m.UV2s = uv2s
	}
	if len(m.Colors) == oldV {
		colors := make([]core.Color, newV)
		for dst, src := range order {
			colors[dst] = m.Colors[src]
		}
		m.Colors = colors
	}
	if len(m.LinearColors) == oldV {
		lc := make([]math3d.Vec4, newV)
		for dst, src := range order {
			lc[dst] = m.LinearColors[src]
		}
		m.LinearColors = lc
	}
	if att == nil {
		return
	}
	if len(att.VertexColors) == oldV {
		vc := make([]math3d.Vec4, newV)
		for dst, src := range order {
			vc[dst] = att.VertexColors[src]
		}
		att.VertexColors = vc
	}
	if att.Skin != nil && len(att.Skin.Joints) == oldV && len(att.Skin.Weights) == oldV {
		joints := make([][4]uint16, newV)
		weights := make([]math3d.Vec4, newV)
		for dst, src := range order {
			joints[dst] = att.Skin.Joints[src]
			weights[dst] = att.Skin.Weights[src]
		}
		skinCopy := *att.Skin
		skinCopy.Joints = joints
		skinCopy.Weights = weights
		att.Skin = &skinCopy
	}
	if len(att.MorphTargets) > 0 {
		remapped := make([]scenemodel.MorphTarget, len(att.MorphTargets))
		for ti, mt := range att.MorphTargets {
			mtCopy := mt
			if len(mt.Positions) == oldV {
				mp := make([]math3d.Vec3, newV)
				for dst, src := range order {
					mp[dst] = mt.Positions[src]
				}
				mtCopy.Positions = mp
			}
			if len(mt.Normals) == oldV {
				mn := make([]math3d.Vec3, newV)
				for dst, src := range order {
					mn[dst] = mt.Normals[src]
				}
				mtCopy.Normals = mn
			}
			remapped[ti] = mtCopy
		}
		att.MorphTargets = remapped
	}
}

func moptWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshoptimize-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
