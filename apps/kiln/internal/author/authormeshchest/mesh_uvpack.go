package authormeshchest

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	muvpkQuantEps   = 1e-5
	muvpkAreaEps    = 1e-12
	muvpkFitEps     = 1e-9
	muvpkMaxBSearch = 44
)

// MeshUVPackOptions configures PackMeshUVBuilt and PackMeshUVGLB.
type MeshUVPackOptions struct {
	// UVChannel selects which UV attribute to pack: 0 (TEXCOORD_0) or 1 (TEXCOORD_1).
	UVChannel int
	// Margin is the normalized UV gutter margin in [0, 0.25) applied between islands and around borders.
	Margin float64
	// NormalizeScale scales each island proportionally to sqrt(worldArea / uvArea) before packing
	// so every island achieves uniform texel density (Blender Average Islands Scale).
	NormalizeScale bool
	// AllowRotate permits 90-degree island rotation during MaxRects packing to improve utilization.
	AllowRotate bool
	// CopyFromUV0 copies UV0 into UV1 before packing when UVChannel is 1 and UV1 is missing.
	CopyFromUV0 bool
}

// DefaultMeshUVPackOptions returns the default UV island repacking options.
func DefaultMeshUVPackOptions() MeshUVPackOptions {
	return MeshUVPackOptions{
		UVChannel:      0,
		Margin:         0.01,
		NormalizeScale: true,
		AllowRotate:    true,
		CopyFromUV0:    false,
	}
}

// MeshUVPackReport summarizes a PackMeshUVBuilt or PackMeshUVGLB run.
type MeshUVPackReport struct {
	Input          string     `json:"input,omitempty"`
	Output         string     `json:"output,omitempty"`
	UVChannel      int        `json:"uvChannel"`
	IslandCount    int        `json:"islandCount"`
	Triangles      int        `json:"triangles"`
	Margin         float64    `json:"margin"`
	NormalizeScale bool       `json:"normalizeScale"`
	AllowRotate    bool       `json:"allowRotate"`
	RotatedIslands int        `json:"rotatedIslands"`
	Coverage       float64    `json:"coverage"`
	UVMin          [2]float64 `json:"uvMin"`
	UVMax          [2]float64 `json:"uvMax"`
}

type muvpkPartTarget struct {
	mesh        *render3d.Mesh
	worldMat    math3d.Mat4
	hasWorldMat bool
	hadTangents bool
}

type muvpkIsland struct {
	id          int
	partIdx     int
	tris        [][3]uint32
	verts       []uint32
	minU, minV  float64
	maxU, maxV  float64
	worldArea   float64
	uvArea      float64
	scaleFactor float64
	normW       float64
	normH       float64
}

type muvpkRect struct {
	x, y, w, h float64
}

type muvpkPlacement struct {
	islandIdx int
	x, y      float64
	w, h      float64
	rotated   bool
}

type muvpkPosUVKey struct {
	px, py, pz int64
	u, v       int64
}

type muvpkDSU struct {
	parent []int
	rank   []int
}

func muvpkNewDSU(n int) *muvpkDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &muvpkDSU{
		parent: p,
		rank:   make([]int, n),
	}
}

func (d *muvpkDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *muvpkDSU) Union(a, b int) {
	ra, rb := d.Find(a), d.Find(b)
	if ra == rb {
		return
	}
	if d.rank[ra] < d.rank[rb] {
		ra, rb = rb, ra
	}
	d.parent[rb] = ra
	if d.rank[ra] == d.rank[rb] {
		d.rank[ra]++
	}
}

func muvpkValidateOptions(opts MeshUVPackOptions) error {
	if opts.UVChannel != 0 && opts.UVChannel != 1 {
		return fmt.Errorf("meshuvpack: uv-channel must be 0 or 1, got %d", opts.UVChannel)
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 || opts.Margin >= 0.25 {
		return fmt.Errorf("meshuvpack: margin must be in [0, 0.25), got %v", opts.Margin)
	}
	return nil
}

// PackMeshUVBuilt detects UV islands across all parts of b, optionally normalizes
// their texel density, and repacks them into [0, 1] x [0, 1] with deterministic
// MaxRects (Best Short Side Fit) + binary search on global scale.
func PackMeshUVBuilt(b *scenemodel.Built, opts MeshUVPackOptions) (MeshUVPackReport, error) {
	if b == nil {
		return MeshUVPackReport{}, errors.New("meshuvpack: nil built scene")
	}
	if err := muvpkValidateOptions(opts); err != nil {
		return MeshUVPackReport{}, err
	}

	var targets []muvpkPartTarget
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			hasWM = true
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nPos := len(m.Positions)
			if nPos == 0 {
				continue
			}
			if opts.UVChannel == 0 {
				if len(m.UVs) != nPos {
					continue
				}
			} else {
				if len(m.UV2s) != nPos {
					if opts.CopyFromUV0 && len(m.UVs) == nPos {
						m.UV2s = append([]math3d.Vec2(nil), m.UVs...)
					} else {
						continue
					}
				}
			}
			targets = append(targets, muvpkPartTarget{
				mesh:        m,
				worldMat:    wm,
				hasWorldMat: hasWM,
				hadTangents: len(m.Tangents) == nPos,
			})
		}
	}

	if len(targets) == 0 {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: no mesh primitives with UV channel %d", opts.UVChannel)
	}

	rep, err := muvpkPackTargets(targets, opts)
	if err != nil {
		return MeshUVPackReport{}, err
	}

	// Refresh tangents on channel 0 when the mesh already carried tangents.
	if opts.UVChannel == 0 {
		for _, tgt := range targets {
			if tgt.hadTangents {
				mtanComputeMeshTangents(tgt.mesh, DefaultMeshTangentsOptions(), nil)
			}
		}
	}

	return rep, nil
}

// PackMeshUVGLB loads inPath, repacks UV islands according to opts, and writes
// the resulting deterministic GLB atomically to outPath.
func PackMeshUVGLB(inPath, outPath string, opts MeshUVPackOptions) (MeshUVPackReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVPackReport{}, errors.New("meshuvpack: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshUVPackReport{}, errors.New("meshuvpack: output path is required")
	}
	if err := muvpkValidateOptions(opts); err != nil {
		return MeshUVPackReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshUVPackReport{}, fmt.Errorf("meshuvpack: load %s: %s", inPath, d.Message)
			}
		}
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := PackMeshUVBuilt(sc.Built, opts)
	if err != nil {
		return MeshUVPackReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: mkdir: %w", err)
	}
	if err := muvpkWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func muvpkTargetUVs(m *render3d.Mesh, ch int) []math3d.Vec2 {
	if ch == 1 {
		return m.UV2s
	}
	return m.UVs
}

func muvpkPackTargets(targets []muvpkPartTarget, opts MeshUVPackOptions) (MeshUVPackReport, error) {
	var islands []muvpkIsland
	totalTris := 0

	for partIdx, tgt := range targets {
		partIslands, triCount := muvpkExtractPartIslands(partIdx, tgt, opts.UVChannel, len(islands))
		islands = append(islands, partIslands...)
		totalTris += triCount
	}

	if len(islands) == 0 || totalTris == 0 {
		return MeshUVPackReport{}, errors.New("meshuvpack: no triangles found to pack")
	}

	// Compute per-island scale factors and normalized AABB dimensions.
	var (
		sumNormArea float64
		maxNormDim  float64
	)
	for i := range islands {
		isl := &islands[i]
		sf := 1.0
		if opts.NormalizeScale && isl.uvArea > muvpkAreaEps && isl.worldArea > muvpkAreaEps {
			sf = math.Sqrt(isl.worldArea / isl.uvArea)
		}
		isl.scaleFactor = sf
		isl.normW = (isl.maxU - isl.minU) * sf
		isl.normH = (isl.maxV - isl.minV) * sf
		if isl.normW < 0 {
			isl.normW = 0
		}
		if isl.normH < 0 {
			isl.normH = 0
		}
		sumNormArea += isl.normW * isl.normH
		if isl.normW > maxNormDim {
			maxNormDim = isl.normW
		}
		if isl.normH > maxNormDim {
			maxNormDim = isl.normH
		}
	}

	// Sort island indices deterministically for MaxRects packing:
	// descending max(normW, normH), then descending area, then ascending id.
	order := make([]int, len(islands))
	for i := range islands {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool {
		ia, ib := &islands[order[a]], &islands[order[b]]
		da := math.Max(ia.normW, ia.normH)
		db := math.Max(ib.normW, ib.normH)
		if math.Abs(da-db) > 1e-12 {
			return da > db
		}
		aa := ia.normW * ia.normH
		ab := ib.normW * ib.normH
		if math.Abs(aa-ab) > 1e-12 {
			return aa > ab
		}
		return ia.id < ib.id
	})

	usable := 1.0 - 2.0*opts.Margin
	if usable <= 0 {
		return MeshUVPackReport{}, fmt.Errorf("meshuvpack: margin %g leaves no usable UV space", opts.Margin)
	}

	// Compute upper bound for global scale s.
	hi := 1.0
	hasBound := false
	if maxNormDim > muvpkAreaEps {
		hi = usable / maxNormDim
		hasBound = true
	}
	if sumNormArea > muvpkAreaEps {
		areaBound := usable / math.Sqrt(sumNormArea)
		if !hasBound || areaBound < hi {
			hi = areaBound
			hasBound = true
		}
	}
	if !hasBound {
		hi = 1.0
	}

	bestScale := 0.0
	bestPlacements, ok := muvpkPackAtScale(islands, order, hi, opts.Margin, opts.AllowRotate)
	if ok {
		bestScale = hi
	} else {
		// Verify that packing is feasible at minimal scale.
		lo := 0.0
		basePlacements, baseOK := muvpkPackAtScale(islands, order, lo, opts.Margin, opts.AllowRotate)
		if !baseOK {
			return MeshUVPackReport{}, fmt.Errorf("meshuvpack: margin %g is too large to fit %d islands in [0,1]^2", opts.Margin, len(islands))
		}
		bestScale = lo
		bestPlacements = basePlacements

		for range muvpkMaxBSearch {
			mid := 0.5 * (lo + hi)
			if pl, fit := muvpkPackAtScale(islands, order, mid, opts.Margin, opts.AllowRotate); fit {
				lo = mid
				bestScale = mid
				bestPlacements = pl
			} else {
				hi = mid
			}
		}
	}

	// Apply packed transforms back to vertex UVs.
	rotatedCount := 0
	uvMin := [2]float64{math.Inf(1), math.Inf(1)}
	uvMax := [2]float64{math.Inf(-1), math.Inf(-1)}

	for _, pl := range bestPlacements {
		isl := &islands[pl.islandIdx]
		uvs := muvpkTargetUVs(targets[isl.partIdx].mesh, opts.UVChannel)
		totalScale := isl.scaleFactor * bestScale
		scaledH := isl.normH * bestScale
		baseX := pl.x + opts.Margin
		baseY := pl.y + opts.Margin

		if pl.rotated {
			rotatedCount++
		}

		for _, vi := range isl.verts {
			lu := (float64(uvs[vi].X) - isl.minU) * totalScale
			lv := (float64(uvs[vi].Y) - isl.minV) * totalScale
			var nu, nv float64
			if pl.rotated {
				// 90-degree CCW rotation preserves orientation (det = +1).
				nu = baseX + (scaledH - lv)
				nv = baseY + lu
			} else {
				nu = baseX + lu
				nv = baseY + lv
			}
			// Clamp tiny floating-point drift strictly to [0, 1].
			nu = muvpkClamp01(nu)
			nv = muvpkClamp01(nv)
			uvs[vi] = math3d.Vec2{X: float32(nu), Y: float32(nv)}

			u32 := float64(uvs[vi].X)
			v32 := float64(uvs[vi].Y)
			if u32 < uvMin[0] {
				uvMin[0] = u32
			}
			if v32 < uvMin[1] {
				uvMin[1] = v32
			}
			if u32 > uvMax[0] {
				uvMax[0] = u32
			}
			if v32 > uvMax[1] {
				uvMax[1] = v32
			}
		}
	}

	// Compute actual packed UV coverage from transformed triangles.
	coverage := 0.0
	for i := range islands {
		isl := &islands[i]
		uvs := muvpkTargetUVs(targets[isl.partIdx].mesh, opts.UVChannel)
		for _, tri := range isl.tris {
			coverage += muvpkTriUVArea(uvs[tri[0]], uvs[tri[1]], uvs[tri[2]])
		}
	}

	if math.IsInf(uvMin[0], 1) {
		uvMin = [2]float64{0, 0}
		uvMax = [2]float64{0, 0}
	}

	return MeshUVPackReport{
		UVChannel:      opts.UVChannel,
		IslandCount:    len(islands),
		Triangles:      totalTris,
		Margin:         opts.Margin,
		NormalizeScale: opts.NormalizeScale,
		AllowRotate:    opts.AllowRotate,
		RotatedIslands: rotatedCount,
		Coverage:       muvpkCleanZero64(coverage),
		UVMin:          [2]float64{muvpkCleanZero64(uvMin[0]), muvpkCleanZero64(uvMin[1])},
		UVMax:          [2]float64{muvpkCleanZero64(uvMax[0]), muvpkCleanZero64(uvMax[1])},
	}, nil
}

func muvpkExtractPartIslands(partIdx int, tgt muvpkPartTarget, uvChannel int, baseID int) ([]muvpkIsland, int) {
	m := tgt.mesh
	nPos := len(m.Positions)
	uvs := muvpkTargetUVs(m, uvChannel)
	tc := muvpkTriCount(m)
	if tc == 0 {
		return nil, 0
	}

	tris := make([][3]uint32, 0, tc)
	for t := range tc {
		i0, i1, i2 := muvpkTriIndices(m, t)
		if int(i0) >= nPos || int(i1) >= nPos || int(i2) >= nPos {
			continue
		}
		tris = append(tris, [3]uint32{i0, i1, i2})
	}
	if len(tris) == 0 {
		return nil, 0
	}

	// Build connected components of triangles that share either a vertex index
	// or a quantized (3D position, UV) pair (continuous across split vertices,
	// while separating UV seams and spatially distinct overlapping UV islands).
	dsu := muvpkNewDSU(len(tris))
	vertFirstTri := make(map[uint32]int, nPos)
	keyFirstTri := make(map[muvpkPosUVKey]int, nPos)

	for ti, tri := range tris {
		for _, vi := range tri {
			if first, ok := vertFirstTri[vi]; ok {
				dsu.Union(first, ti)
			} else {
				vertFirstTri[vi] = ti
			}
			key := muvpkMakePosUVKey(m.Positions[vi], uvs[vi])
			if first, ok := keyFirstTri[key]; ok {
				dsu.Union(first, ti)
			} else {
				keyFirstTri[key] = ti
			}
		}
	}

	// Group triangles by component root in deterministic encounter order.
	rootToIdx := make(map[int]int)
	var groups [][][3]uint32
	for ti, tri := range tris {
		r := dsu.Find(ti)
		gi, ok := rootToIdx[r]
		if !ok {
			gi = len(groups)
			rootToIdx[r] = gi
			groups = append(groups, nil)
		}
		groups[gi] = append(groups[gi], tri)
	}

	out := make([]muvpkIsland, 0, len(groups))
	for gi, gtris := range groups {
		vertSet := make(map[uint32]struct{}, len(gtris)*3)
		minU, minV := math.Inf(1), math.Inf(1)
		maxU, maxV := math.Inf(-1), math.Inf(-1)
		worldArea := 0.0
		uvArea := 0.0

		for _, tri := range gtris {
			p0 := muvpkTransformPoint(m.Positions[tri[0]], tgt.worldMat, tgt.hasWorldMat)
			p1 := muvpkTransformPoint(m.Positions[tri[1]], tgt.worldMat, tgt.hasWorldMat)
			p2 := muvpkTransformPoint(m.Positions[tri[2]], tgt.worldMat, tgt.hasWorldMat)
			worldArea += muvpkTriWorldArea(p0, p1, p2)
			uvArea += muvpkTriUVArea(uvs[tri[0]], uvs[tri[1]], uvs[tri[2]])

			for _, vi := range tri {
				if _, seen := vertSet[vi]; !seen {
					vertSet[vi] = struct{}{}
					u, v := float64(uvs[vi].X), float64(uvs[vi].Y)
					if u < minU {
						minU = u
					}
					if v < minV {
						minV = v
					}
					if u > maxU {
						maxU = u
					}
					if v > maxV {
						maxV = v
					}
				}
			}
		}

		verts := make([]uint32, 0, len(vertSet))
		for vi := range vertSet {
			verts = append(verts, vi)
		}
		sort.Slice(verts, func(i, j int) bool { return verts[i] < verts[j] })

		out = append(out, muvpkIsland{
			id:        baseID + gi,
			partIdx:   partIdx,
			tris:      gtris,
			verts:     verts,
			minU:      minU,
			minV:      minV,
			maxU:      maxU,
			maxV:      maxV,
			worldArea: worldArea,
			uvArea:    uvArea,
		})
	}

	return out, len(tris)
}

// muvpkPackAtScale attempts to pack all islands into [0, 1-margin]^2 using MaxRects
// (Best Short Side Fit). Each island occupies a padded box (s*normW + margin, s*normH + margin)
// and is rendered offset by (+margin, +margin) so every border and inter-island gap is >= margin.
func muvpkPackAtScale(islands []muvpkIsland, order []int, scale, margin float64, allowRotate bool) ([]muvpkPlacement, bool) {
	binSize := 1.0 - margin
	if binSize <= 0 {
		return nil, false
	}

	freeRects := []muvpkRect{{x: 0, y: 0, w: binSize, h: binSize}}
	placements := make([]muvpkPlacement, 0, len(order))

	for _, idx := range order {
		isl := &islands[idx]
		rw := isl.normW*scale + margin
		rh := isl.normH*scale + margin

		bestFound := false
		bestShort := math.Inf(1)
		bestLong := math.Inf(1)
		bestY := math.Inf(1)
		bestX := math.Inf(1)
		bestRot := false
		var bestRect muvpkRect

		tryCandidate := func(fr muvpkRect, w, h float64, rot bool) {
			if w > fr.w+muvpkFitEps || h > fr.h+muvpkFitEps {
				return
			}
			remX := math.Max(0, fr.w-w)
			remY := math.Max(0, fr.h-h)
			shortSide := math.Min(remX, remY)
			longSide := math.Max(remX, remY)

			better := false
			if !bestFound {
				better = true
			} else if shortSide < bestShort-1e-12 {
				better = true
			} else if math.Abs(shortSide-bestShort) <= 1e-12 {
				if longSide < bestLong-1e-12 {
					better = true
				} else if math.Abs(longSide-bestLong) <= 1e-12 {
					if fr.y < bestY-1e-12 {
						better = true
					} else if math.Abs(fr.y-bestY) <= 1e-12 {
						if fr.x < bestX-1e-12 {
							better = true
						} else if math.Abs(fr.x-bestX) <= 1e-12 && !rot && bestRot {
							better = true
						}
					}
				}
			}

			if better {
				bestFound = true
				bestShort = shortSide
				bestLong = longSide
				bestY = fr.y
				bestX = fr.x
				bestRot = rot
				bestRect = muvpkRect{x: fr.x, y: fr.y, w: w, h: h}
			}
		}

		for _, fr := range freeRects {
			tryCandidate(fr, rw, rh, false)
			if allowRotate && math.Abs(rw-rh) > 1e-12 {
				tryCandidate(fr, rh, rw, true)
			}
		}

		if !bestFound {
			return nil, false
		}

		placements = append(placements, muvpkPlacement{
			islandIdx: idx,
			x:         bestRect.x,
			y:         bestRect.y,
			w:         bestRect.w,
			h:         bestRect.h,
			rotated:   bestRot,
		})

		freeRects = muvpkSplitFreeRects(freeRects, bestRect)
	}

	return placements, true
}

func muvpkSplitFreeRects(freeRects []muvpkRect, used muvpkRect) []muvpkRect {
	next := make([]muvpkRect, 0, len(freeRects)+4)
	for _, fr := range freeRects {
		if !muvpkRectsOverlap(fr, used) {
			next = append(next, fr)
			continue
		}
		// Left slice
		if used.x > fr.x+muvpkFitEps {
			next = append(next, muvpkRect{
				x: fr.x,
				y: fr.y,
				w: used.x - fr.x,
				h: fr.h,
			})
		}
		// Right slice
		if used.x+used.w < fr.x+fr.w-muvpkFitEps {
			next = append(next, muvpkRect{
				x: used.x + used.w,
				y: fr.y,
				w: (fr.x + fr.w) - (used.x + used.w),
				h: fr.h,
			})
		}
		// Bottom slice
		if used.y > fr.y+muvpkFitEps {
			next = append(next, muvpkRect{
				x: fr.x,
				y: fr.y,
				w: fr.w,
				h: used.y - fr.y,
			})
		}
		// Top slice
		if used.y+used.h < fr.y+fr.h-muvpkFitEps {
			next = append(next, muvpkRect{
				x: fr.x,
				y: used.y + used.h,
				w: fr.w,
				h: (fr.y + fr.h) - (used.y + used.h),
			})
		}
	}
	return muvpkPruneFreeRects(next)
}

func muvpkRectsOverlap(a, b muvpkRect) bool {
	return a.x < b.x+b.w-muvpkFitEps &&
		a.x+a.w > b.x+muvpkFitEps &&
		a.y < b.y+b.h-muvpkFitEps &&
		a.y+a.h > b.y+muvpkFitEps
}

func muvpkRectContainedIn(a, b muvpkRect) bool {
	return a.x >= b.x-muvpkFitEps &&
		a.y >= b.y-muvpkFitEps &&
		a.x+a.w <= b.x+b.w+muvpkFitEps &&
		a.y+a.h <= b.y+b.h+muvpkFitEps
}

func muvpkPruneFreeRects(rects []muvpkRect) []muvpkRect {
	n := len(rects)
	if n <= 1 {
		return rects
	}
	keep := make([]bool, n)
	for i := range n {
		keep[i] = true
	}
	for i := range n {
		if !keep[i] {
			continue
		}
		for j := i + 1; j < n; j++ {
			if !keep[j] {
				continue
			}
			if muvpkRectContainedIn(rects[i], rects[j]) {
				keep[i] = false
				break
			}
			if muvpkRectContainedIn(rects[j], rects[i]) {
				keep[j] = false
			}
		}
	}
	out := rects[:0]
	for i := range n {
		if keep[i] {
			out = append(out, rects[i])
		}
	}
	return out
}

func muvpkTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func muvpkTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	base := t * 3
	if len(m.Indices) > 0 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func muvpkMakePosUVKey(p math3d.Vec3, uv math3d.Vec2) muvpkPosUVKey {
	inv := 1.0 / muvpkQuantEps
	return muvpkPosUVKey{
		px: int64(math.Round(float64(p.X) * inv)),
		py: int64(math.Round(float64(p.Y) * inv)),
		pz: int64(math.Round(float64(p.Z) * inv)),
		u:  int64(math.Round(float64(uv.X) * inv)),
		v:  int64(math.Round(float64(uv.Y) * inv)),
	}
}

func muvpkTransformPoint(p math3d.Vec3, m math3d.Mat4, hasMat bool) [3]float64 {
	if !hasMat {
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	tp := m.TransformPoint(p)
	return [3]float64{float64(tp.X), float64(tp.Y), float64(tp.Z)}
}

func muvpkTriWorldArea(p0, p1, p2 [3]float64) float64 {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func muvpkTriUVArea(u0, u1, u2 math3d.Vec2) float64 {
	du1 := float64(u1.X) - float64(u0.X)
	dv1 := float64(u1.Y) - float64(u0.Y)
	du2 := float64(u2.X) - float64(u0.X)
	dv2 := float64(u2.Y) - float64(u0.Y)
	return 0.5 * math.Abs(du1*dv2-dv1*du2)
}

func muvpkClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func muvpkCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func muvpkWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshuvpack-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
