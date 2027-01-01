package authorglb

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultGLBOptPosEps is the default spatial epsilon in metres for attribute-safe vertex deduplication.
	DefaultGLBOptPosEps = 1e-5
	// DefaultGLBOptAreaEps is the default minimum triangle area in square metres kept when stripping degenerates.
	DefaultGLBOptAreaEps = 1e-10
	// DefaultGLBOptMaterialTolerance is the default numeric tolerance when comparing PBR material parameters.
	DefaultGLBOptMaterialTolerance = 1e-6

	glbOptAttrEps = 1e-4
)

// GLBOptOptions configures OptimizeBuiltGLB and budget evaluation.
type GLBOptOptions struct {
	MergeByMaterial   bool
	MaterialTolerance float64
	DedupVerts        bool
	PosEps            float64
	StripDegen        bool
	AreaEps           float64
	StripUV2          bool
	StripColors       bool
	StripTangents     bool
	CacheOpt          bool
	CacheSize         int
	MaxVerts          int
	MaxDrawCalls      int
	MaxKB             float64
	// MaxJoints splits skinned drawables so each skin has at most this many joints; 0 leaves skins as they are.
	MaxJoints int
}

// DefaultGLBOptOptions returns the default production GLB optimization settings.
func DefaultGLBOptOptions() GLBOptOptions {
	return GLBOptOptions{
		MergeByMaterial:   true,
		MaterialTolerance: DefaultGLBOptMaterialTolerance,
		DedupVerts:        true,
		PosEps:            DefaultGLBOptPosEps,
		StripDegen:        true,
		AreaEps:           DefaultGLBOptAreaEps,
		CacheOpt:          true,
		CacheSize:         scenemesh.DefaultOptimizeCacheSize,
		MaxVerts:          DefaultGLBOptMaxVerts,
	}
}

// GLBOptReport summarizes before/after draw-call, geometry, cache and size metrics for a GLB optimization run.
type GLBOptReport struct {
	DrawCallsBefore    int      `json:"drawCallsBefore"`
	DrawCallsAfter     int      `json:"drawCallsAfter"`
	MaterialsBefore    int      `json:"materialsBefore"`
	MaterialsAfter     int      `json:"materialsAfter"`
	VerticesBefore     int      `json:"verticesBefore"`
	VerticesAfter      int      `json:"verticesAfter"`
	TrianglesBefore    int      `json:"trianglesBefore"`
	TrianglesAfter     int      `json:"trianglesAfter"`
	BytesBefore        int      `json:"bytesBefore"`
	BytesAfter         int      `json:"bytesAfter"`
	ByteSavingsPercent float64  `json:"byteSavingsPercent"`
	ACMRBefore         float64  `json:"acmrBefore"`
	ACMRAfter          float64  `json:"acmrAfter"`
	SplitPrimitives    int      `json:"splitPrimitives,omitempty"`
	MaxPrimitiveVerts  int      `json:"maxPrimitiveVertices"`
	Passed             bool     `json:"passed"`
	FailureReasons     []string `json:"failureReasons,omitempty"`
	SkinsSplit         int      `json:"skinsSplit,omitempty"`
	JointPalettes      int      `json:"jointPalettes,omitempty"`
	UnboundJoints      []string `json:"unboundJoints,omitempty"`
}

func (o *GLBOptOptions) Normalize() error {
	if math.IsNaN(o.PosEps) || math.IsInf(o.PosEps, 0) || o.PosEps < 0 {
		return fmt.Errorf("glbopt: pos-eps must be >= 0, got %v", o.PosEps)
	}
	if math.IsNaN(o.MaterialTolerance) || math.IsInf(o.MaterialTolerance, 0) || o.MaterialTolerance < 0 {
		return fmt.Errorf("glbopt: material tolerance must be >= 0, got %v", o.MaterialTolerance)
	}
	if o.AreaEps <= 0 {
		o.AreaEps = DefaultGLBOptAreaEps
	}
	if o.CacheSize <= 0 {
		o.CacheSize = scenemesh.DefaultOptimizeCacheSize
	}
	if o.CacheSize > scenemesh.MaxOptimizeCacheSize {
		o.CacheSize = scenemesh.MaxOptimizeCacheSize
	}
	if o.MaxVerts < 0 || (o.MaxVerts > 0 && o.MaxVerts < 3) {
		return fmt.Errorf("glbopt: max-verts must be 0 or at least 3, got %d", o.MaxVerts)
	}
	if o.MaxDrawCalls < 0 {
		return fmt.Errorf("glbopt: max-draw-calls must be >= 0, got %d", o.MaxDrawCalls)
	}
	if math.IsNaN(o.MaxKB) || math.IsInf(o.MaxKB, 0) || o.MaxKB < 0 {
		return fmt.Errorf("glbopt: max-kb must be >= 0, got %v", o.MaxKB)
	}
	if o.MaxJoints < 0 {
		return fmt.Errorf("glbopt: max-joints must be >= 0, got %d", o.MaxJoints)
	}
	return nil
}

// OptimizeBuiltGLB runs the configured production GLB optimization passes on b in place.
// Callers that serialize b to GLB should follow up with EvaluateGLBOptBudget to populate byte savings and budget checks.
func OptimizeBuiltGLB(b *scenemodel.Built, opts GLBOptOptions) (GLBOptReport, error) {
	if b == nil {
		return GLBOptReport{}, errors.New("glbopt: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return GLBOptReport{}, err
	}

	var rep GLBOptReport
	rep.Passed = true
	rep.DrawCallsBefore, rep.MaterialsBefore, rep.VerticesBefore, rep.TrianglesBefore, rep.ACMRBefore = measureGLBOptScene(b, opts.CacheSize)

	// 1. Strip requested vertex attributes before merging and deduplication so compatible parts can collapse cleanly.
	if opts.StripUV2 {
		if err := sceneuvsets.FreeSecond(b, nil); err != nil {
			return GLBOptReport{}, fmt.Errorf("glbopt: strip-uv1: %w", err)
		}
	}
	if opts.StripUV2 || opts.StripColors || opts.StripTangents {
		stripGLBAttributes(b, opts.StripUV2, opts.StripColors, opts.StripTangents)
	}

	// 2. Deduplicate identical PBR materials and merge compatible static primitives sharing a material.
	if opts.MergeByMaterial {
		mergeRep, err := scenelod.MergeMaterials(b, scenelod.MaterialMergeOptions{
			Tolerance: opts.MaterialTolerance,
			JoinParts: true,
		})
		if err != nil {
			return GLBOptReport{}, fmt.Errorf("glbopt merge materials: %w", err)
		}
		if mergeRep.MaterialsBefore > rep.MaterialsBefore {
			rep.MaterialsBefore = mergeRep.MaterialsBefore
		}
	}

	// Split oversized skins into joint palettes before welding, so each piece is welded and cache-ordered on its own.
	if opts.MaxJoints > 0 {
		var err error
		if rep.SkinsSplit, rep.JointPalettes, rep.UnboundJoints, err = splitGLBSkinsByJoints(b, opts.MaxJoints); err != nil {
			return GLBOptReport{}, err
		}
	}

	// 3. Attribute-safe vertex deduplication, degenerate triangle stripping, and vertex-cache reordering.
	spaces := authormeshchair.ModelSpaces(b)
	if opts.DedupVerts && opts.PosEps > 0 {
		weldGLBPlaces(b, opts.PosEps, spaces)
	}
	var edges map[[2]scenecore3.QuantVert]int32
	if opts.StripDegen {
		edges = authormeshchair.ModelEdges(b, spaces)
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		space := spaces(d)
		space.Edges = edges
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 || furcoat.Shells(p) > 0 {
				// A coat of fur is known by its shells, which lie in it one after another with their vertices in one order.
				continue
			}
			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			optimizeGLBPart(&p.Mesh, att, opts, space)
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
				optimizeGLBPart(&lod.Mesh, lodAtt, opts, authormeshchair.SliverSpace{World: space.World})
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

	// 4. Split primitives over the vertex limit so every primitive takes 16-bit indices.
	split, err := splitGLBParts(b, opts.MaxVerts)
	if err != nil {
		return GLBOptReport{}, err
	}
	rep.SplitPrimitives = split

	// 5. Prune parts that became empty and detach unused leaf nodes.
	pruneEmptyGLBDrawables(b)

	// Reassign sequential mesh IDs and refresh scene counts.
	finalMats := make(map[uint32]bool)
	var nextMesh uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			finalMats[d.Parts[pi].MaterialID] = true
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = len(finalMats)

	rep.DrawCallsAfter, rep.MaterialsAfter, rep.VerticesAfter, rep.TrianglesAfter, rep.ACMRAfter = measureGLBOptScene(b, opts.CacheSize)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			rep.MaxPrimitiveVerts = max(rep.MaxPrimitiveVerts, len(d.Parts[pi].Mesh.Positions))
		}
	}
	return rep, nil
}

// EvaluateGLBOptBudget records byte counts and percentage savings on rep and checks -max-draw-calls and -max-kb budgets.
func EvaluateGLBOptBudget(rep *GLBOptReport, bytesBefore, bytesAfter int, opts GLBOptOptions) {
	if rep == nil {
		return
	}
	rep.BytesBefore = bytesBefore
	rep.BytesAfter = bytesAfter
	if bytesBefore > 0 {
		rep.ByteSavingsPercent = math.Round((float64(bytesBefore-bytesAfter)*100.0/float64(bytesBefore))*100) / 100
	} else {
		rep.ByteSavingsPercent = 0
	}
	rep.FailureReasons = nil
	rep.Passed = true
	if opts.MaxDrawCalls > 0 && rep.DrawCallsAfter > opts.MaxDrawCalls {
		rep.Passed = false
		rep.FailureReasons = append(rep.FailureReasons,
			fmt.Sprintf("draw calls %d exceed -max-draw-calls %d", rep.DrawCallsAfter, opts.MaxDrawCalls))
	}
	if opts.MaxKB > 0 {
		kb := float64(bytesAfter) / 1024.0
		if kb > opts.MaxKB {
			rep.Passed = false
			rep.FailureReasons = append(rep.FailureReasons,
				fmt.Sprintf("output size %.2f KB exceeds -max-kb %.2f", kb, opts.MaxKB))
		}
	}
}

func measureGLBOptScene(b *scenemodel.Built, cacheSize int) (drawCalls, materials, vertices, triangles int, acmr float64) {
	if b == nil {
		return 0, 0, 0, 0, 0
	}
	seenMats := make(map[uint32]bool)
	totalMisses := 0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCalls++
			seenMats[p.MaterialID] = true
			m := scenemesh.MeasureVertexCache(p.Mesh, cacheSize)
			vertices += m.Vertices
			triangles += m.Triangles
			totalMisses += m.Misses
		}
	}
	materials = len(seenMats)
	if triangles > 0 {
		acmr = float64(totalMisses) / float64(triangles)
	}
	return drawCalls, materials, vertices, triangles, acmr
}

func stripGLBAttributes(b *scenemodel.Built, stripUV2, stripColors, stripTangents bool) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			// The alpha of its colours is what shapes the strands of a coat.
			stripMeshAttributes(&p.Mesh, &p.VertexColors, stripUV2, stripColors && furcoat.Shells(p) == 0, stripTangents)
			for li := range p.LODs {
				lod := &p.LODs[li]
				stripMeshAttributes(&lod.Mesh, &lod.VertexColors, stripUV2, stripColors, stripTangents)
			}
		}
	}
}

func stripMeshAttributes(m *render3d.Mesh, vertexColors *[]math3d.Vec4, stripUV2, stripColors, stripTangents bool) {
	if stripUV2 {
		m.UV2s = nil
	}
	if stripColors {
		m.Colors = nil
		m.LinearColors = nil
		if vertexColors != nil {
			*vertexColors = nil
		}
	}
	if stripTangents {
		m.Tangents = nil
	}
}

// weldGLBPlaces brings the vertices dedupGLBVertices is to merge to one position first, each with every other vertex at its place, so a hard edge or UV seam the merge keeps does not open.
func weldGLBPlaces(b *scenemodel.Built, posEps float64, spaces func(d *scenemodel.Drawable) authormeshchair.SliverSpace) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		space := spaces(d)
		parts := make([]authormeshchair.WeldMesh, len(d.Parts))
		for pi := range d.Parts {
			p := &d.Parts[pi]
			parts[pi] = authormeshchair.WeldMesh{Mesh: &p.Mesh, Match: glbAttrsMatch(&p.Mesh, &scenemesh.VertexFetchAttachments{VertexColors: p.VertexColors, Skin: p.Skin, MorphTargets: d.MorphTargets(pi)})}
		}
		authormeshchair.WeldPlaces(parts, posEps, space)
		for pi := range d.Parts {
			for li := range d.Parts[pi].LODs {
				lod := &d.Parts[pi].LODs[li]
				authormeshchair.WeldPlaces([]authormeshchair.WeldMesh{{Mesh: &lod.Mesh, Match: glbAttrsMatch(&lod.Mesh, &scenemesh.VertexFetchAttachments{VertexColors: lod.VertexColors, Skin: lod.Skin})}}, posEps, space)
			}
		}
	}
}

// optimizeGLBPart runs opts' passes on one part's mesh, whose vertices stand in space.
func optimizeGLBPart(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, opts GLBOptOptions, space authormeshchair.SliverSpace) {
	if len(m.Positions) == 0 {
		m.Indices, m.Faces = nil, nil
		return
	}
	// Materialize sequential indices for unindexed triangle soup so all passes operate uniformly.
	if len(m.Indices) == 0 && len(m.Positions) >= 3 {
		triCount := len(m.Positions) / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	if opts.DedupVerts {
		dedupGLBVertices(m, att)
	}

	if opts.StripDegen {
		weld := 0.0
		if opts.DedupVerts {
			weld = opts.PosEps
		}
		authormeshchair.DissolveSlivers(m, att, opts.AreaEps, weld, space)
	}

	if opts.CacheOpt {
		if len(m.Indices) >= 3 {
			m.Indices, m.Faces = scenemesh.OptimizeVertexCache(m.Indices, len(m.Positions)), nil
			scenemesh.OptimizeVertexFetch(m, att)
		} else {
			compactGLBLooseVertices(m, att)
		}
	} else if opts.StripDegen || opts.DedupVerts {
		compactGLBLooseVertices(m, att)
	}
}

// glbAttrsMatch reports whether two vertices of m agree within tolerance in everything but position: normal, UV0, UV1, colour, tangent, skin and morph deltas.
func glbAttrsMatch(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) func(a, b int) bool {
	n := len(m.Positions)
	hasNorm := len(m.Normals) == n
	hasUV := len(m.UVs) == n
	hasUV2 := len(m.UV2s) == n
	hasCol := len(m.Colors) == n
	hasLinCol := len(m.LinearColors) == n
	hasTan := len(m.Tangents) == n
	hasVCol := att != nil && len(att.VertexColors) == n
	hasSkin := att != nil && att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n
	var morphs []scenemodel.MorphTarget
	if att != nil && len(att.MorphTargets) > 0 {
		morphs = att.MorphTargets
	}

	attrEpsSq := glbOptAttrEps * glbOptAttrEps

	return func(a, b int) bool {
		if hasNorm && authormeshchair.Vec3DistSq64(m.Normals[a], m.Normals[b]) > attrEpsSq {
			return false
		}
		if hasUV && authormeshchair.Vec2DistSq64(m.UVs[a], m.UVs[b]) > attrEpsSq {
			return false
		}
		if hasUV2 && authormeshchair.Vec2DistSq64(m.UV2s[a], m.UV2s[b]) > attrEpsSq {
			return false
		}
		if hasCol && m.Colors[a] != m.Colors[b] {
			return false
		}
		if hasLinCol && vec4DistSq64(m.LinearColors[a], m.LinearColors[b]) > attrEpsSq {
			return false
		}
		if hasVCol && vec4DistSq64(att.VertexColors[a], att.VertexColors[b]) > attrEpsSq {
			return false
		}
		if hasTan && vec4DistSq64(m.Tangents[a], m.Tangents[b]) > attrEpsSq {
			return false
		}
		if hasSkin {
			if att.Skin.Joints[a] != att.Skin.Joints[b] {
				return false
			}
			if vec4DistSq64(att.Skin.Weights[a], att.Skin.Weights[b]) > attrEpsSq {
				return false
			}
		}
		for mi := range morphs {
			mt := &morphs[mi]
			if len(mt.Positions) == n && authormeshchair.Vec3DistSq64(mt.Positions[a], mt.Positions[b]) > attrEpsSq {
				return false
			}
			if len(mt.Normals) == n && authormeshchair.Vec3DistSq64(mt.Normals[a], mt.Normals[b]) > attrEpsSq {
				return false
			}
		}
		return true
	}
}

// dedupGLBVertices merges the vertices at one position, where weldGLBPlaces has brought those within the weld distance, whose normal, UV0, UV1, color, tangent, skin and morph deltas all match within tolerance, preserving hard edges and UV seams.
func dedupGLBVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	attrsMatch := glbAttrsMatch(m, att)

	cellOf := func(p math3d.Vec3) [3]int64 {
		return [3]int64{authormeshchair.CanonFloat32Bits(p.X), authormeshchair.CanonFloat32Bits(p.Y), authormeshchair.CanonFloat32Bits(p.Z)}
	}

	grid := make(map[[3]int64][]uint32, n)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	deduped := 0

	for i := range n {
		p := m.Positions[i]
		c := cellOf(p)
		best := -1
		for _, outIdx := range grid[c] {
			if best >= 0 && int(outIdx) >= best {
				continue
			}
			srcIdx := int(keepOrder[outIdx])
			if attrsMatch(srcIdx, i) {
				best = int(outIdx)
			}
		}
		if best >= 0 {
			remap[i] = uint32(best)
			deduped++
			continue
		}
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if deduped == 0 {
		return
	}

	remapGLBVertices(m, att, keepOrder)
	keptIdx := make([]uint32, 0, len(m.Indices))
	kept := make([]int, 0, len(m.Indices)/3)
	triCount := len(m.Indices) / 3
	for t := range triCount {
		i0, i1, i2 := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		a, b, c := remap[i0], remap[i1], remap[i2]
		if a == b || b == c || c == a {
			continue
		}
		keptIdx = append(keptIdx, a, b, c)
		kept = append(kept, t)
	}
	m.Indices, m.Faces = keptIdx, meshfaces.Pick(m.Faces, triCount, kept)
}

func compactGLBLooseVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	used := make([]bool, n)
	for _, idx := range m.Indices {
		if int(idx) < n {
			used[idx] = true
		}
	}
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keepOrder))
			keepOrder = append(keepOrder, uint32(i))
		}
	}
	if len(keepOrder) == n {
		return
	}
	remapGLBVertices(m, att, keepOrder)
	for i, idx := range m.Indices {
		m.Indices[i] = remap[idx]
	}
}

func remapGLBVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, keepOrder []uint32) {
	origN := len(m.Positions)
	newN := len(keepOrder)

	pos := make([]math3d.Vec3, newN)
	for i, old := range keepOrder {
		pos[i] = m.Positions[old]
	}
	m.Positions = pos

	if len(m.Normals) == origN {
		dst := make([]math3d.Vec3, newN)
		for i, old := range keepOrder {
			dst[i] = m.Normals[old]
		}
		m.Normals = dst
	}
	if len(m.UVs) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = m.UVs[old]
		}
		m.UVs = dst
	}
	if len(m.UV2s) == origN {
		dst := make([]math3d.Vec2, newN)
		for i, old := range keepOrder {
			dst[i] = m.UV2s[old]
		}
		m.UV2s = dst
	}
	if len(m.Colors) == origN {
		dst := make([]core.Color, newN)
		for i, old := range keepOrder {
			dst[i] = m.Colors[old]
		}
		m.Colors = dst
	}
	if len(m.LinearColors) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = m.LinearColors[old]
		}
		m.LinearColors = dst
	}
	if len(m.Tangents) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = m.Tangents[old]
		}
		m.Tangents = dst
	}

	if att == nil {
		return
	}
	if len(att.VertexColors) == origN {
		dst := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			dst[i] = att.VertexColors[old]
		}
		att.VertexColors = dst
	}
	if att.Skin != nil && len(att.Skin.Joints) == origN && len(att.Skin.Weights) == origN {
		joints := make([][4]uint16, newN)
		weights := make([]math3d.Vec4, newN)
		for i, old := range keepOrder {
			joints[i] = att.Skin.Joints[old]
			weights[i] = att.Skin.Weights[old]
		}
		att.Skin.Joints = joints
		att.Skin.Weights = weights
	}
	for mi := range att.MorphTargets {
		mt := &att.MorphTargets[mi]
		if len(mt.Positions) == origN {
			dst := make([]math3d.Vec3, newN)
			for i, old := range keepOrder {
				dst[i] = mt.Positions[old]
			}
			mt.Positions = dst
		}
		if len(mt.Normals) == origN {
			dst := make([]math3d.Vec3, newN)
			for i, old := range keepOrder {
				dst[i] = mt.Normals[old]
			}
			mt.Normals = dst
		}
	}
}

func pruneEmptyGLBDrawables(b *scenemodel.Built) {
	if b == nil {
		return
	}
	protected := make(map[*scene3d.Node]bool)
	for _, s := range b.Skins {
		if s == nil {
			continue
		}
		for _, j := range s.Joints {
			if j != nil {
				protected[j] = true
			}
		}
	}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for _, anim := range m.Doc.Animations {
			for _, ch := range anim.Channels {
				if ch.TargetNode >= 0 && ch.TargetNode < len(m.Nodes) && m.Nodes[ch.TargetNode] != nil {
					protected[m.Nodes[ch.TargetNode]] = true
				}
			}
		}
	}

	out := b.Drawables[:0]
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		kept := d.Parts[:0]
		for pi := range d.Parts {
			p := d.Parts[pi]
			if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) < 3 {
				continue
			}
			kept = append(kept, p)
		}
		if len(kept) == 0 {
			if d.Node != nil && len(d.Node.Children()) == 0 && !protected[d.Node] {
				for name, n := range b.Objects {
					if n == d.Node {
						delete(b.Objects, name)
					}
				}
				d.Node.Detach(false)
			}
			continue
		}
		d.Parts = kept
		out = append(out, d)
	}
	b.Drawables = out
}

func vec4DistSq64(a, b math3d.Vec4) float64 {
	dx := float64(a.X) - float64(b.X)
	dy := float64(a.Y) - float64(b.Y)
	dz := float64(a.Z) - float64(b.Z)
	dw := float64(a.W) - float64(b.W)
	return dx*dx + dy*dy + dz*dz + dw*dw
}
