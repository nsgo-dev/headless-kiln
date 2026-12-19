package authormeshcolorbake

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
	// DefaultManifoldWeldTol is the default spatial quantization tolerance in metres for topology analysis.
	DefaultManifoldWeldTol = 1e-5
	// DefaultManifoldMinArea is the default minimum triangle area in square metres below which a triangle is degenerate.
	DefaultManifoldMinArea = 1e-10
)

// ManifoldOptions configures AuditManifoldBuilt and AuditManifoldGLB.
type ManifoldOptions struct {
	// WeldTol is the spatial quantization tolerance in metres used to stitch split-normal and UV-seam vertices during topology analysis (default 1e-5).
	WeldTol float64
	// MinArea is the degenerate triangle area threshold in square metres (default 1e-10).
	MinArea float64
	// Repair strips degenerate and duplicate triangles and removes NaN/Inf vertices in place (and writes the repaired GLB when outPath is non-empty).
	Repair bool
}

// DefaultManifoldOptions returns the default manifold audit settings.
func DefaultManifoldOptions() ManifoldOptions {
	return ManifoldOptions{
		WeldTol: DefaultManifoldWeldTol,
		MinArea: DefaultManifoldMinArea,
		Repair:  false,
	}
}

// ManifoldReport summarizes mesh manifoldness, watertightness, topology defects and repair counts.
type ManifoldReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	Vertices            int     `json:"vertices"`
	UniquePositions     int     `json:"uniquePositions"`
	NaNVertices         int     `json:"nanVertices"`
	Triangles           int     `json:"triangles"`
	Edges               int     `json:"edges"`
	BoundaryEdges       int     `json:"boundaryEdges"`
	NonManifoldEdges    int     `json:"nonManifoldEdges"`
	InconsistentEdges   int     `json:"inconsistentEdges"`
	DegenerateTriangles int     `json:"degenerateTriangles"`
	DuplicateTriangles  int     `json:"duplicateTriangles"`
	Shells              int     `json:"shells"`
	EulerChar           int     `json:"eulerChar"`
	Watertight          bool    `json:"watertight"`
	Manifold            bool    `json:"manifold"`
	SignedVolume        float64 `json:"signedVolume"`
	RemovedTriangles    int     `json:"removedTriangles"`
}

type mnfdPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mnfdEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mnfdEdgeCounts struct {
	fwd int
	rev int
}

type mnfdSpatialMap struct {
	invTol float64
	byKey  map[mnfdPosKey]int
	nextID int
}

func mnfdNewSpatialMap(tol float64) *mnfdSpatialMap {
	return &mnfdSpatialMap{
		invTol: 1.0 / tol,
		byKey:  make(map[mnfdPosKey]int),
	}
}

func (sm *mnfdSpatialMap) idOf(p math3d.Vec3) int {
	key := mnfdPosKey{
		X: int64(math.Round(float64(p.X) * sm.invTol)),
		Y: int64(math.Round(float64(p.Y) * sm.invTol)),
		Z: int64(math.Round(float64(p.Z) * sm.invTol)),
	}
	if id, ok := sm.byKey[key]; ok {
		return id
	}
	id := sm.nextID
	sm.nextID++
	sm.byKey[key] = id
	return id
}

func mnfdNormalizeOptions(opts *ManifoldOptions) error {
	if math.IsNaN(opts.WeldTol) || math.IsInf(opts.WeldTol, 0) || opts.WeldTol < 0 {
		return fmt.Errorf("manifold: weld-tol must be >= 0 and finite, got %v", opts.WeldTol)
	}
	if opts.WeldTol == 0 {
		opts.WeldTol = DefaultManifoldWeldTol
	}
	if math.IsNaN(opts.MinArea) || math.IsInf(opts.MinArea, 0) || opts.MinArea < 0 {
		return fmt.Errorf("manifold: min-area must be >= 0 and finite, got %v", opts.MinArea)
	}
	if opts.MinArea == 0 {
		opts.MinArea = DefaultManifoldMinArea
	}
	return nil
}

// AuditManifoldBuilt inspects every drawable mesh in b for manifold and watertight topology defects.
// When opts.Repair is true, degenerate and duplicate triangles and NaN/Inf vertices are stripped in place
// before computing the returned post-repair report.
func AuditManifoldBuilt(b *scenemodel.Built, opts ManifoldOptions) (ManifoldReport, error) {
	if b == nil {
		return ManifoldReport{}, errors.New("manifold: nil built scene")
	}
	if err := mnfdNormalizeOptions(&opts); err != nil {
		return ManifoldReport{}, err
	}

	removed := 0
	if opts.Repair {
		removed = mnfdRepairBuilt(b, opts)
	}

	rep := mnfdAuditBuilt(b, opts)
	rep.RemovedTriangles = removed
	return rep, nil
}

// AuditManifoldGLB loads inPath, audits its mesh topology, and optionally repairs and writes outPath.
// When outPath is non-empty and opts.Repair is true, degenerate and duplicate triangles and NaN/Inf
// vertices are stripped before exporting outPath atomically.
func AuditManifoldGLB(inPath, outPath string, opts ManifoldOptions) (ManifoldReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return ManifoldReport{}, errors.New("manifold: input path is required")
	}
	if err := mnfdNormalizeOptions(&opts); err != nil {
		return ManifoldReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return ManifoldReport{}, fmt.Errorf("manifold: resolve %s: %w", inPath, err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return ManifoldReport{}, fmt.Errorf("manifold: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return ManifoldReport{}, fmt.Errorf("manifold: load %s: %s", inPath, d.Message)
			}
		}
		return ManifoldReport{}, fmt.Errorf("manifold: load %s: empty scene", inPath)
	}

	writeOut := strings.TrimSpace(outPath) != ""
	auditOpts := opts
	if !writeOut {
		auditOpts.Repair = false
	}

	rep, err := AuditManifoldBuilt(sc.Built, auditOpts)
	if err != nil {
		return ManifoldReport{}, err
	}
	rep.Input = inPath

	if writeOut {
		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		outBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
		if err != nil {
			return ManifoldReport{}, fmt.Errorf("manifold: export %s: %w", outPath, err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return ManifoldReport{}, fmt.Errorf("manifold: mkdir %s: %w", filepath.Dir(outPath), err)
		}
		if err := mnfdWriteFileAtomic(outPath, outBytes); err != nil {
			return ManifoldReport{}, fmt.Errorf("manifold: write %s: %w", outPath, err)
		}
		rep.Output = outPath
	}

	return rep, nil
}

func mnfdAuditBuilt(b *scenemodel.Built, opts ManifoldOptions) ManifoldReport {
	sm := mnfdNewSpatialMap(opts.WeldTol)

	type mnfdTri struct {
		s0, s1, s2 int
		p0, p1, p2 math3d.Vec3
		edges      [3]mnfdEdgeKey
	}

	var (
		totalVerts int
		nanVerts   int
		totalTris  int
		degenTris  int
		dupTris    int
	)

	seenTris := make(map[[3]int]struct{})
	edgeCounts := make(map[mnfdEdgeKey]*mnfdEdgeCounts)
	edgeTris := make(map[mnfdEdgeKey][]int)
	usedSpatial := make(map[int]struct{})
	validTris := make([]mnfdTri, 0)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		hasWM := false
		flipWinding := false
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			if wm != math3d.Mat4Identity() {
				hasWM = true
				flipWinding = mnfdMat3Det(wm) < 0
			}
		}

		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			n := len(m.Positions)
			totalVerts += n

			worldPos := make([]math3d.Vec3, n)
			spatialIDs := make([]int, n)
			for i, p := range m.Positions {
				if !mnfdIsFiniteVec3(p) {
					nanVerts++
					spatialIDs[i] = -1
					worldPos[i] = p
					continue
				}
				wp := p
				if hasWM {
					wp = wm.TransformPoint(p)
				}
				if !mnfdIsFiniteVec3(wp) {
					nanVerts++
					spatialIDs[i] = -1
					worldPos[i] = wp
					continue
				}
				worldPos[i] = wp
				spatialIDs[i] = sm.idOf(wp)
			}

			triCount := mnfdTriCount(m)
			totalTris += triCount
			for t := range triCount {
				i0, i1, i2 := mnfdTriIndices(m, t)
				if flipWinding {
					i1, i2 = i2, i1
				}
				if int(i0) >= n || int(i1) >= n || int(i2) >= n || i0 == i1 || i1 == i2 || i2 == i0 {
					degenTris++
					continue
				}
				s0, s1, s2 := spatialIDs[i0], spatialIDs[i1], spatialIDs[i2]
				if s0 < 0 || s1 < 0 || s2 < 0 || s0 == s1 || s1 == s2 || s2 == s0 {
					degenTris++
					continue
				}
				p0, p1, p2 := worldPos[i0], worldPos[i1], worldPos[i2]
				area := mnfdTriArea(p0, p1, p2)
				if math.IsNaN(area) || math.IsInf(area, 0) || area < opts.MinArea {
					degenTris++
					continue
				}

				triple := mnfdSortTripleInt(s0, s1, s2)
				if _, exists := seenTris[triple]; exists {
					dupTris++
				} else {
					seenTris[triple] = struct{}{}
				}

				usedSpatial[s0] = struct{}{}
				usedSpatial[s1] = struct{}{}
				usedSpatial[s2] = struct{}{}

				e0 := mnfdAddHalfEdge(edgeCounts, s0, s1)
				e1 := mnfdAddHalfEdge(edgeCounts, s1, s2)
				e2 := mnfdAddHalfEdge(edgeCounts, s2, s0)

				triIdx := len(validTris)
				validTris = append(validTris, mnfdTri{
					s0: s0, s1: s1, s2: s2,
					p0: p0, p1: p1, p2: p2,
					edges: [3]mnfdEdgeKey{e0, e1, e2},
				})
				edgeTris[e0] = append(edgeTris[e0], triIdx)
				edgeTris[e1] = append(edgeTris[e1], triIdx)
				edgeTris[e2] = append(edgeTris[e2], triIdx)
			}
		}
	}

	boundaryEdges := 0
	nonManifoldEdges := 0
	inconsistentEdges := 0
	for _, ec := range edgeCounts {
		total := ec.fwd + ec.rev
		if total == 1 {
			boundaryEdges++
		} else if total > 2 {
			nonManifoldEdges++
		}
		if ec.fwd > 1 || ec.rev > 1 {
			inconsistentEdges++
		}
	}

	// Connected shells via BFS over shared undirected spatial edges.
	shells := 0
	visited := make([]bool, len(validTris))
	queue := make([]int, 0, len(validTris))
	for start := range validTris {
		if visited[start] {
			continue
		}
		shells++
		visited[start] = true
		queue = queue[:0]
		queue = append(queue, start)
		for head := 0; head < len(queue); head++ {
			ti := queue[head]
			for _, e := range validTris[ti].edges {
				for _, nb := range edgeTris[e] {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				}
			}
		}
	}

	// Centroid-shifted double-precision signed volume across all valid triangles.
	var signedVol float64
	if len(validTris) > 0 {
		var cx, cy, cz float64
		for _, tri := range validTris {
			cx += float64(tri.p0.X) + float64(tri.p1.X) + float64(tri.p2.X)
			cy += float64(tri.p0.Y) + float64(tri.p1.Y) + float64(tri.p2.Y)
			cz += float64(tri.p0.Z) + float64(tri.p1.Z) + float64(tri.p2.Z)
		}
		invN := 1.0 / float64(len(validTris)*3)
		cx *= invN
		cy *= invN
		cz *= invN

		var vol6 float64
		for _, tri := range validTris {
			ax, ay, az := float64(tri.p0.X)-cx, float64(tri.p0.Y)-cy, float64(tri.p0.Z)-cz
			bx, by, bz := float64(tri.p1.X)-cx, float64(tri.p1.Y)-cy, float64(tri.p1.Z)-cz
			dx, dy, dz := float64(tri.p2.X)-cx, float64(tri.p2.Y)-cy, float64(tri.p2.Z)-cz
			crx := by*dz - bz*dy
			cry := bz*dx - bx*dz
			crz := bx*dy - by*dx
			vol6 += ax*crx + ay*cry + az*crz
		}
		signedVol = vol6 / 6.0
		if math.Abs(signedVol) < 1e-15 {
			signedVol = 0
		}
	}

	vCount := len(usedSpatial)
	eCount := len(edgeCounts)
	fCount := len(validTris)
	euler := vCount - eCount + fCount

	watertight := totalTris > 0 && boundaryEdges == 0 && nonManifoldEdges == 0 && degenTris == 0 && nanVerts == 0
	manifold := totalTris > 0 && nonManifoldEdges == 0 && inconsistentEdges == 0

	return ManifoldReport{
		Vertices:            totalVerts,
		UniquePositions:     sm.nextID,
		NaNVertices:         nanVerts,
		Triangles:           totalTris,
		Edges:               eCount,
		BoundaryEdges:       boundaryEdges,
		NonManifoldEdges:    nonManifoldEdges,
		InconsistentEdges:   inconsistentEdges,
		DegenerateTriangles: degenTris,
		DuplicateTriangles:  dupTris,
		Shells:              shells,
		EulerChar:           euler,
		Watertight:          watertight,
		Manifold:            manifold,
		SignedVolume:        signedVol,
	}
}

func mnfdRepairBuilt(b *scenemodel.Built, opts ManifoldOptions) int {
	sm := mnfdNewSpatialMap(opts.WeldTol)
	seenTris := make(map[[3]int]struct{})
	removed := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		hasWM := false
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			if wm != math3d.Mat4Identity() {
				hasWM = true
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			morphs := d.MorphTargets(pi)
			att := &scenemesh.VertexFetchAttachments{
				VertexColors: p.VertexColors,
				Skin:         p.Skin,
				MorphTargets: morphs,
			}
			removed += mnfdRepairPart(&p.Mesh, att, wm, hasWM, sm, seenTris, opts.MinArea)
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
				lodSM := mnfdNewSpatialMap(opts.WeldTol)
				lodSeen := make(map[[3]int]struct{})
				mnfdRepairPart(&lod.Mesh, lodAtt, wm, hasWM, lodSM, lodSeen, opts.MinArea)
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

	return removed
}

func mnfdRepairPart(
	m *render3d.Mesh,
	att *scenemesh.VertexFetchAttachments,
	wm math3d.Mat4,
	hasWM bool,
	sm *mnfdSpatialMap,
	seenTris map[[3]int]struct{},
	minArea float64,
) int {
	n := len(m.Positions)
	if n == 0 {
		m.Indices = nil
		return 0
	}

	// Materialize sequential indices for unindexed triangle soup so repair works uniformly.
	if len(m.Indices) == 0 && n >= 3 {
		triCount := n / 3
		m.Indices = make([]uint32, triCount*3)
		for i := range triCount * 3 {
			m.Indices[i] = uint32(i)
		}
	}

	worldPos := make([]math3d.Vec3, n)
	spatialIDs := make([]int, n)
	finite := make([]bool, n)
	hasNaN := false
	for i, p := range m.Positions {
		if !mnfdIsFiniteVec3(p) {
			spatialIDs[i] = -1
			hasNaN = true
			continue
		}
		wp := p
		if hasWM {
			wp = wm.TransformPoint(p)
		}
		if !mnfdIsFiniteVec3(wp) {
			spatialIDs[i] = -1
			hasNaN = true
			continue
		}
		finite[i] = true
		worldPos[i] = wp
		spatialIDs[i] = sm.idOf(wp)
	}

	triCount := len(m.Indices) / 3
	kept := make([]uint32, 0, len(m.Indices))
	removed := 0

	for t := range triCount {
		i0, i1, i2 := m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n || i0 == i1 || i1 == i2 || i2 == i0 {
			removed++
			continue
		}
		s0, s1, s2 := spatialIDs[i0], spatialIDs[i1], spatialIDs[i2]
		if s0 < 0 || s1 < 0 || s2 < 0 || s0 == s1 || s1 == s2 || s2 == s0 {
			removed++
			continue
		}
		area := mnfdTriArea(worldPos[i0], worldPos[i1], worldPos[i2])
		if math.IsNaN(area) || math.IsInf(area, 0) || area < minArea {
			removed++
			continue
		}
		triple := mnfdSortTripleInt(s0, s1, s2)
		if _, exists := seenTris[triple]; exists {
			removed++
			continue
		}
		seenTris[triple] = struct{}{}
		kept = append(kept, i0, i1, i2)
	}
	m.Indices = kept

	// Strip NaN/Inf vertices and compact all per-vertex attribute buffers while remapping indices.
	if hasNaN {
		remap := make([]uint32, n)
		keepOrder := make([]uint32, 0, n)
		for i := range n {
			if finite[i] {
				remap[i] = uint32(len(keepOrder))
				keepOrder = append(keepOrder, uint32(i))
			}
		}
		mnfdRemapVertices(m, att, keepOrder)
		for i, idx := range m.Indices {
			m.Indices[i] = remap[idx]
		}
	}

	return removed
}

func mnfdRemapVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, keepOrder []uint32) {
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
		cp := *att.Skin
		cp.Joints = joints
		cp.Weights = weights
		att.Skin = &cp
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

func mnfdAddHalfEdge(edgeCounts map[mnfdEdgeKey]*mnfdEdgeCounts, u, v int) mnfdEdgeKey {
	var key mnfdEdgeKey
	forward := u < v
	if forward {
		key = mnfdEdgeKey{A: u, B: v}
	} else {
		key = mnfdEdgeKey{A: v, B: u}
	}
	ec := edgeCounts[key]
	if ec == nil {
		ec = &mnfdEdgeCounts{}
		edgeCounts[key] = ec
	}
	if forward {
		ec.fwd++
	} else {
		ec.rev++
	}
	return key
}

func mnfdTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func mnfdTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	if len(m.Indices) > 0 {
		return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
	}
	base := uint32(3 * t)
	return base, base + 1, base + 2
}

func mnfdIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mnfdTriArea(a, b, c math3d.Vec3) float64 {
	e1x, e1y, e1z := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y), float64(b.Z)-float64(a.Z)
	e2x, e2y, e2z := float64(c.X)-float64(a.X), float64(c.Y)-float64(a.Y), float64(c.Z)-float64(a.Z)
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func mnfdSortTripleInt(a, b, c int) [3]int {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return [3]int{a, b, c}
}

func mnfdMat3Det(m math3d.Mat4) float64 {
	m00, m01, m02 := float64(m[0]), float64(m[4]), float64(m[8])
	m10, m11, m12 := float64(m[1]), float64(m[5]), float64(m[9])
	m20, m21, m22 := float64(m[2]), float64(m[6]), float64(m[10])
	return m00*(m11*m22-m12*m21) - m01*(m10*m22-m12*m20) + m02*(m10*m21-m11*m20)
}

func mnfdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".manifold-*.tmp")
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
