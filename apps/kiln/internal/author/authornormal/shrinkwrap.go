package authornormal

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshshrinkwrap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultShrinkwrapOffset is the default surface standoff distance in metres (2mm) to prevent Z-fighting.
	DefaultShrinkwrapOffset = 0.002
	// DefaultShrinkwrapBlend is the default wrap blend factor (full conform).
	DefaultShrinkwrapBlend = 1.0
	// DefaultShrinkwrapHardAngleDeg is the default crease angle in degrees used by RecalcNormals.
	DefaultShrinkwrapHardAngleDeg = 45.0

	swBVHLeafSize       = 8
	swBVHMaxDepth       = 60
	swPosGroupTolerance = 1e-6
)

// ShrinkwrapMode selects how source vertices are mapped onto the target surface.
type ShrinkwrapMode string

const (
	ShrinkwrapNearest ShrinkwrapMode = "nearest"
	ShrinkwrapProject ShrinkwrapMode = "project"
	ShrinkwrapOutside ShrinkwrapMode = "outside"
	ShrinkwrapInside  ShrinkwrapMode = "inside"
)

// ParseShrinkwrapMode validates a shrinkwrap mode name.
func ParseShrinkwrapMode(s string) (ShrinkwrapMode, error) {
	switch ShrinkwrapMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", ShrinkwrapNearest:
		return ShrinkwrapNearest, nil
	case ShrinkwrapProject:
		return ShrinkwrapProject, nil
	case ShrinkwrapOutside:
		return ShrinkwrapOutside, nil
	case ShrinkwrapInside:
		return ShrinkwrapInside, nil
	default:
		return "", fmt.Errorf("unknown shrinkwrap mode %q (want nearest, project, outside or inside)", s)
	}
}

// ShrinkwrapAxis selects the projection ray direction for ShrinkwrapProject.
type ShrinkwrapAxis string

const (
	ShrinkwrapAxisPosX   ShrinkwrapAxis = "+x"
	ShrinkwrapAxisNegX   ShrinkwrapAxis = "-x"
	ShrinkwrapAxisPosY   ShrinkwrapAxis = "+y"
	ShrinkwrapAxisNegY   ShrinkwrapAxis = "-y"
	ShrinkwrapAxisPosZ   ShrinkwrapAxis = "+z"
	ShrinkwrapAxisNegZ   ShrinkwrapAxis = "-z"
	ShrinkwrapAxisNormal ShrinkwrapAxis = "normal"
)

// ParseShrinkwrapAxis validates a projection axis string.
func ParseShrinkwrapAxis(s string) (ShrinkwrapAxis, error) {
	switch ShrinkwrapAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", ShrinkwrapAxisNormal:
		return ShrinkwrapAxisNormal, nil
	case ShrinkwrapAxisPosX:
		return ShrinkwrapAxisPosX, nil
	case ShrinkwrapAxisNegX:
		return ShrinkwrapAxisNegX, nil
	case ShrinkwrapAxisPosY:
		return ShrinkwrapAxisPosY, nil
	case ShrinkwrapAxisNegY:
		return ShrinkwrapAxisNegY, nil
	case ShrinkwrapAxisPosZ:
		return ShrinkwrapAxisPosZ, nil
	case ShrinkwrapAxisNegZ:
		return ShrinkwrapAxisNegZ, nil
	default:
		return "", fmt.Errorf("unknown shrinkwrap axis %q (want +x, -x, +y, -y, +z, -z or normal)", s)
	}
}

func (a ShrinkwrapAxis) fixedDirection() ([3]float64, bool) {
	switch a {
	case ShrinkwrapAxisPosX:
		return [3]float64{1, 0, 0}, true
	case ShrinkwrapAxisNegX:
		return [3]float64{-1, 0, 0}, true
	case ShrinkwrapAxisPosY:
		return [3]float64{0, 1, 0}, true
	case ShrinkwrapAxisNegY:
		return [3]float64{0, -1, 0}, true
	case ShrinkwrapAxisPosZ:
		return [3]float64{0, 0, 1}, true
	case ShrinkwrapAxisNegZ:
		return [3]float64{0, 0, -1}, true
	default:
		return [3]float64{}, false
	}
}

// ShrinkwrapOptions configures ShrinkwrapMesh and ShrinkwrapBuilt.
type ShrinkwrapOptions struct {
	Mode            ShrinkwrapMode
	Axis            ShrinkwrapAxis
	BothSides       bool
	MaxDist         float64
	Offset          float64
	Blend           float64
	BlendSet        bool
	TransferNormals bool
	RecalcNormals   bool
	HardAngleDeg    float64
	HardAngleSet    bool
	// PreserveHeight keeps each vertex's height above the source's lowest point against the projection direction, so a 3D object drapes over the target instead of flattening onto it; it needs ShrinkwrapProject along a fixed axis, or a heightmap target.
	PreserveHeight bool
}

func (o *ShrinkwrapOptions) Normalize() error {
	mode, err := ParseShrinkwrapMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("shrinkwrap: %w", err)
	}
	o.Mode = mode

	axis, err := ParseShrinkwrapAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("shrinkwrap: %w", err)
	}
	o.Axis = axis

	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return fmt.Errorf("shrinkwrap: invalid offset %v", o.Offset)
	}
	if math.IsNaN(o.MaxDist) || math.IsInf(o.MaxDist, 0) || o.MaxDist < 0 {
		return fmt.Errorf("shrinkwrap: max-dist must be >= 0, got %v", o.MaxDist)
	}
	if !o.BlendSet && o.Blend == 0 {
		o.Blend = DefaultShrinkwrapBlend
	}
	if math.IsNaN(o.Blend) || math.IsInf(o.Blend, 0) || o.Blend < 0 || o.Blend > 1 {
		return fmt.Errorf("shrinkwrap: blend must be in [0, 1], got %v", o.Blend)
	}
	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultShrinkwrapHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return fmt.Errorf("shrinkwrap: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}
	if _, fixed := o.Axis.fixedDirection(); o.PreserveHeight && (o.Mode != ShrinkwrapProject || !fixed) {
		return errors.New("shrinkwrap: preserve-height needs mode project along a fixed axis")
	}
	return nil
}

// shrinkwrapUp returns the direction heights are measured along for PreserveHeight: against the projection direction.
func shrinkwrapUp(opts ShrinkwrapOptions) [3]float64 {
	d, _ := opts.Axis.fixedDirection()
	return [3]float64{-d[0], -d[1], -d[2]}
}

// shrinkwrapBase returns the lowest height along up of the given world-space points, which PreserveHeight measures heights from.
func shrinkwrapBase(base float64, up [3]float64, wm math3d.Mat4, positions []math3d.Vec3) float64 {
	for _, pos := range positions {
		w := wm.TransformPoint(pos)
		base = min(base, float64(w.X)*up[0]+float64(w.Y)*up[1]+float64(w.Z)*up[2])
	}
	return base
}

// ShrinkwrapBounds records an axis-aligned bounding box in world metres.
type ShrinkwrapBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// ShrinkwrapReport summarizes the outcome of a shrinkwrap operation.
type ShrinkwrapReport struct {
	Mode            string  `json:"mode"`
	Axis            string  `json:"axis,omitempty"`
	Offset          float64 `json:"offset"`
	Blend           float64 `json:"blend"`
	MaxDist         float64 `json:"maxDist,omitempty"`
	BothSides       bool    `json:"bothSides,omitempty"`
	TransferNormals bool    `json:"transferNormals,omitempty"`
	RecalcNormals   bool    `json:"recalcNormals,omitempty"`
	PreserveHeight  bool    `json:"preserveHeight,omitempty"`
	// TerrainSize, TerrainSizeZ and TerrainHeight describe a heightmap target: its world x and z extent in metres (0 fits the source) and the elevation of its full value.
	TerrainSize     float64          `json:"terrainSize,omitempty"`
	TerrainSizeZ    float64          `json:"terrainSizeZ,omitempty"`
	TerrainHeight   float64          `json:"terrainHeight,omitempty"`
	Parts           int              `json:"parts"`
	VerticesTotal   int              `json:"verticesTotal"`
	VerticesWrapped int              `json:"verticesWrapped"`
	VerticesMissed  int              `json:"verticesMissed"`
	MeanMoveDist    float64          `json:"meanMoveDist"`
	MaxMoveDist     float64          `json:"maxMoveDist"`
	Bounds          ShrinkwrapBounds `json:"bounds"`
}

type swTri struct {
	v0, v1, v2 [3]float64
	n0, n1, n2 [3]float64
	fn         [3]float64
	bMin, bMax [3]float64
	centroid   [3]float64
	p0, p1, p2 uint32
}

type swBVHNode struct {
	bMin, bMax [3]float64
	left       int
	right      int
	start      int
	count      int
}

type swTarget struct {
	tris       []swTri
	nodes      []swBVHNode
	indices    []int
	vertPseudo [][3]float64
	edgePseudo map[[2]uint32][3]float64
}

// ShrinkwrapMesh wraps a single source render3d.Mesh onto a target render3d.Mesh in local space.
func ShrinkwrapMesh(source, target render3d.Mesh, opts ShrinkwrapOptions) (render3d.Mesh, ShrinkwrapReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, ShrinkwrapReport{}, err
	}
	tgt, err := buildShrinkwrapTargetFromMesh(&target)
	if err != nil {
		return render3d.Mesh{}, ShrinkwrapReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(source, nil, nil)
	part := scenemodel.Part{}
	part.Mesh, part.VertexColors, part.Skin = sm.ToMesh()

	id := math3d.Mat4Identity()
	base := 0.0
	if opts.PreserveHeight {
		base = shrinkwrapBase(math.Inf(1), shrinkwrapUp(opts), id, part.Mesh.Positions)
	}
	stats := shrinkwrapPart(&part, id, tgt, opts, base)

	rep := ShrinkwrapReport{
		Mode:            string(opts.Mode),
		Offset:          opts.Offset,
		Blend:           opts.Blend,
		MaxDist:         opts.MaxDist,
		BothSides:       opts.BothSides,
		TransferNormals: opts.TransferNormals,
		RecalcNormals:   opts.RecalcNormals,
		Parts:           1,
		VerticesTotal:   stats.total,
		VerticesWrapped: stats.wrapped,
		VerticesMissed:  stats.missed,
		MaxMoveDist:     stats.maxMove,
		Bounds:          stats.Bounds(),
	}
	if opts.Mode == ShrinkwrapProject {
		rep.Axis = string(opts.Axis)
	}
	if stats.wrapped > 0 {
		rep.MeanMoveDist = stats.sumMove / float64(stats.wrapped)
	}
	return part.Mesh, rep, nil
}

// ShrinkwrapBuilt wraps every visible drawable part of source onto the visible surface of target in place.
func ShrinkwrapBuilt(source, target *scenemodel.Built, opts ShrinkwrapOptions) (ShrinkwrapReport, error) {
	if source == nil {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: nil source scene")
	}
	if target == nil {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: nil target scene")
	}
	if err := opts.Normalize(); err != nil {
		return ShrinkwrapReport{}, err
	}

	tgt, err := buildShrinkwrapTarget(target)
	if err != nil {
		return ShrinkwrapReport{}, err
	}

	base := math.Inf(1)
	if opts.PreserveHeight {
		up := shrinkwrapUp(opts)
		for _, d := range source.Drawables {
			if d == nil || d.Node == nil || !authormeshchair.MeshDiffNodeVisible(d.Node) {
				continue
			}
			for _, p := range d.Parts {
				base = shrinkwrapBase(base, up, d.Node.WorldMatrix(), p.Mesh.Positions)
			}
		}
	}

	agg := newSWStats()
	parts := 0
	for _, d := range source.Drawables {
		if d == nil || d.Node == nil || !authormeshchair.MeshDiffNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			ps := shrinkwrapPart(p, wm, tgt, opts, base)
			agg.merge(ps)
			parts++
			// LOD meshes wrap like the part they stand in for and stay out of the report.
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lp := scenemodel.Part{Mesh: lod.Mesh, VertexColors: lod.VertexColors}
				shrinkwrapPart(&lp, wm, tgt, opts, base)
				lod.Mesh, lod.VertexColors = lp.Mesh, lp.VertexColors
			}
		}
	}
	if parts == 0 {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: source mesh has no visible vertices")
	}

	rep := ShrinkwrapReport{
		Mode:            string(opts.Mode),
		Offset:          opts.Offset,
		Blend:           opts.Blend,
		MaxDist:         opts.MaxDist,
		BothSides:       opts.BothSides,
		TransferNormals: opts.TransferNormals,
		RecalcNormals:   opts.RecalcNormals,
		PreserveHeight:  opts.PreserveHeight,
		Parts:           parts,
		VerticesTotal:   agg.total,
		VerticesWrapped: agg.wrapped,
		VerticesMissed:  agg.missed,
		MaxMoveDist:     agg.maxMove,
		Bounds:          agg.Bounds(),
	}
	if opts.Mode == ShrinkwrapProject {
		rep.Axis = string(opts.Axis)
	}
	if agg.wrapped > 0 {
		rep.MeanMoveDist = agg.sumMove / float64(agg.wrapped)
	}
	return rep, nil
}

type swStats struct {
	total   int
	wrapped int
	missed  int
	sumMove float64
	maxMove float64
	bMin    [3]float64
	bMax    [3]float64
	hasB    bool
}

func newSWStats() swStats {
	return swStats{
		bMin: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		bMax: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
}

func (s *swStats) addPoint(p [3]float64) {
	s.hasB = true
	for a := range 3 {
		s.bMin[a] = min(s.bMin[a], p[a])
		s.bMax[a] = max(s.bMax[a], p[a])
	}
}

func (s *swStats) merge(o swStats) {
	s.total += o.total
	s.wrapped += o.wrapped
	s.missed += o.missed
	s.sumMove += o.sumMove
	if o.maxMove > s.maxMove {
		s.maxMove = o.maxMove
	}
	if o.hasB {
		s.addPoint(o.bMin)
		s.addPoint(o.bMax)
	}
}

func (s *swStats) Bounds() ShrinkwrapBounds {
	if !s.hasB {
		return ShrinkwrapBounds{}
	}
	return ShrinkwrapBounds{
		Min: s.bMin,
		Max: s.bMax,
		Size: [3]float64{
			s.bMax[0] - s.bMin[0],
			s.bMax[1] - s.bMin[1],
			s.bMax[2] - s.bMin[2],
		},
	}
}

// shrinkwrapPart wraps one part in place; base is the lowest source height along shrinkwrapUp when opts.PreserveHeight is set.
func shrinkwrapPart(p *scenemodel.Part, wm math3d.Mat4, tgt *swTarget, opts ShrinkwrapOptions, base float64) swStats {
	stats := newSWStats()
	m := &p.Mesh
	n := len(m.Positions)
	if n == 0 {
		return stats
	}

	invWM, hasInv := wm.Inverse()
	m3 := wm.Mat3()
	normalMat := m3
	if inv3, ok := m3.Inverse(); ok {
		normalMat = inv3.Transpose()
	}
	invNormalMat := m3.Transpose()
	flip := authormeshchair.MeshDiffMat3Det(wm) < 0

	wPos := make([][3]float64, n)
	for i, pos := range m.Positions {
		w := wm.TransformPoint(pos)
		wPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
	wNorm := authormeshchair.ComputeMeshDiffWorldNormals(m, wPos, normalMat, flip)

	fixedDir, useFixedDir := opts.Axis.fixedDirection()
	maxDistSq := math.Inf(1)
	if opts.MaxDist > 0 {
		maxDistSq = opts.MaxDist * opts.MaxDist
	}

	wrappedFlags := make([]bool, n)
	transferredWorldNorms := make([][3]float64, n)

	for i := range n {
		stats.total++
		wp := wPos[i]
		var (
			hitPoint  [3]float64
			hitNormal [3]float64
			doWrap    bool
			missed    bool
		)

		switch opts.Mode {
		case ShrinkwrapNearest:
			hit := tgt.ClosestPoint(wp)
			if hit.triIdx < 0 || hit.distSq > maxDistSq {
				missed = true
			} else {
				hitPoint = hit.point
				hitNormal = hit.normal
				doWrap = true
			}

		case ShrinkwrapProject:
			dir := fixedDir
			if !useFixedDir {
				dir = wNorm[i]
			}
			// PreserveHeight casts from the vertex lowered to the source base and lifts the hit by the same height.
			origin, lift := wp, 0.0
			if opts.PreserveHeight {
				lift = -(wp[0]*dir[0] + wp[1]*dir[1] + wp[2]*dir[2]) - base
				origin = [3]float64{wp[0] + dir[0]*lift, wp[1] + dir[1]*lift, wp[2] + dir[2]*lift}
			}
			hit, ok := tgt.Raycast(origin, dir, opts.MaxDist)
			if opts.BothSides {
				negDir := [3]float64{-dir[0], -dir[1], -dir[2]}
				hitNeg, okNeg := tgt.Raycast(origin, negDir, opts.MaxDist)
				if okNeg && (!ok || hitNeg.dist < hit.dist) {
					hit = hitNeg
					ok = true
				}
			}
			if !ok {
				missed = true
			} else {
				hitPoint = [3]float64{hit.point[0] - dir[0]*lift, hit.point[1] - dir[1]*lift, hit.point[2] - dir[2]*lift}
				hitNormal = hit.normal
				doWrap = true
			}

		case ShrinkwrapOutside:
			hit := tgt.ClosestPoint(wp)
			if hit.triIdx < 0 {
				missed = true
			} else {
				diff := authormeshchair.MeshDiffSub3(wp, hit.point)
				signedDot := authormeshchair.MeshDiffDot3(diff, hit.pseudoNormal)
				if signedDot < 0 {
					if hit.distSq > maxDistSq {
						missed = true
					} else {
						hitPoint = hit.point
						hitNormal = hit.normal
						doWrap = true
					}
				}
			}

		case ShrinkwrapInside:
			hit := tgt.ClosestPoint(wp)
			if hit.triIdx < 0 {
				missed = true
			} else {
				diff := authormeshchair.MeshDiffSub3(wp, hit.point)
				signedDot := authormeshchair.MeshDiffDot3(diff, hit.pseudoNormal)
				if signedDot > 0 {
					if hit.distSq > maxDistSq {
						missed = true
					} else {
						hitPoint = hit.point
						hitNormal = hit.normal
						doWrap = true
					}
				}
			}
		}

		if missed {
			stats.missed++
			stats.addPoint(wp)
			continue
		}
		if !doWrap {
			stats.addPoint(wp)
			continue
		}

		targetPos := [3]float64{
			hitPoint[0] + hitNormal[0]*opts.Offset,
			hitPoint[1] + hitNormal[1]*opts.Offset,
			hitPoint[2] + hitNormal[2]*opts.Offset,
		}
		b := opts.Blend
		newWP := [3]float64{
			wp[0]*(1.0-b) + targetPos[0]*b,
			wp[1]*(1.0-b) + targetPos[1]*b,
			wp[2]*(1.0-b) + targetPos[2]*b,
		}

		moveDist := math.Sqrt(authormeshchair.MeshDiffDistSq3(wp, newWP))
		stats.wrapped++
		stats.sumMove += moveDist
		if moveDist > stats.maxMove {
			stats.maxMove = moveDist
		}
		stats.addPoint(newWP)

		lp := math3d.Vec3{X: float32(newWP[0]), Y: float32(newWP[1]), Z: float32(newWP[2])}
		if hasInv {
			lp = invWM.TransformPoint(lp)
		}
		m.Positions[i] = lp

		wrappedFlags[i] = true
		if opts.TransferNormals {
			blended := [3]float64{
				wNorm[i][0]*(1.0-b) + hitNormal[0]*b,
				wNorm[i][1]*(1.0-b) + hitNormal[1]*b,
				wNorm[i][2]*(1.0-b) + hitNormal[2]*b,
			}
			transferredWorldNorms[i] = authormeshchair.MeshDiffNorm3(blended, hitNormal)
		}
	}

	if opts.RecalcNormals && !opts.TransferNormals {
		sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		authorseamrepair.ComputeWeightedNormals(&sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
		refreshShrinkwrapTangents(&sm, true)
		p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
	} else if opts.RecalcNormals && opts.TransferNormals {
		sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		authorseamrepair.RecomputeSmoothNormals(&sm)
		for i := range n {
			if wrappedFlags[i] {
				sm.Normals[i] = worldToLocalNormal(transferredWorldNorms[i], invNormalMat)
			}
		}
		refreshShrinkwrapTangents(&sm, true)
		p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
	} else if opts.TransferNormals {
		if len(m.Normals) != n {
			m.Normals = make([]math3d.Vec3, n)
			for i := range n {
				m.Normals[i] = worldToLocalNormal(wNorm[i], invNormalMat)
			}
		}
		for i := range n {
			if wrappedFlags[i] {
				m.Normals[i] = worldToLocalNormal(transferredWorldNorms[i], invNormalMat)
			}
		}
		if len(m.Tangents) > 0 {
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			refreshShrinkwrapTangents(&sm, false)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
		}
	}

	return stats
}

func worldToLocalNormal(wn [3]float64, invNormalMat math3d.Mat3) math3d.Vec3 {
	v := invNormalMat.MulVec3(math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])})
	n := authormeshchair.MeshDiffNorm3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)}, [3]float64{0, 1, 0})
	return math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
}

func refreshShrinkwrapTangents(sm *authormeshchair.SeamMesh, forceGenerate bool) {
	if !forceGenerate && len(sm.Tangents) == 0 {
		return
	}
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = nil
	}
}

func buildShrinkwrapTargetFromMesh(m *render3d.Mesh) (*swTarget, error) {
	if m == nil || len(m.Positions) == 0 {
		return nil, errors.New("shrinkwrap: target mesh has no vertices")
	}
	wPos := make([][3]float64, len(m.Positions))
	for i, pos := range m.Positions {
		wPos[i] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
	}
	wNorm := authormeshchair.ComputeMeshDiffWorldNormals(m, wPos, math3d.Mat4Identity().Mat3(), false)

	var tris []swTri
	appendTargetMeshTris(&tris, m, wPos, wNorm, false)
	return finalizeShrinkwrapTarget(tris)
}

func buildShrinkwrapTarget(built *scenemodel.Built) (*swTarget, error) {
	var tris []swTri
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !authormeshchair.MeshDiffNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		flip := authormeshchair.MeshDiffMat3Det(wm) < 0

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
			wNorm := authormeshchair.ComputeMeshDiffWorldNormals(&p.Mesh, wPos, normalMat, flip)
			appendTargetMeshTris(&tris, &p.Mesh, wPos, wNorm, flip)
		}
	}
	return finalizeShrinkwrapTarget(tris)
}

func appendTargetMeshTris(dst *[]swTri, m *render3d.Mesh, wPos, wNorm [][3]float64, flip bool) {
	authormeshchair.MeshDiffForEachTri(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
		e1 := authormeshchair.MeshDiffSub3(p1, p0)
		e2 := authormeshchair.MeshDiffSub3(p2, p0)
		cr := authormeshchair.MeshDiffCross3(e1, e2)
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
		*dst = append(*dst, swTri{
			v0: p0, v1: p1, v2: p2,
			n0: wNorm[i0], n1: wNorm[i1], n2: wNorm[i2],
			fn:       fn,
			bMin:     bMin,
			bMax:     bMax,
			centroid: cent,
		})
	})
}

func finalizeShrinkwrapTarget(tris []swTri) (*swTarget, error) {
	if len(tris) == 0 {
		return nil, errors.New("shrinkwrap: target mesh has no non-degenerate visible triangles")
	}

	tgt := &swTarget{
		tris:       tris,
		indices:    make([]int, len(tris)),
		nodes:      make([]swBVHNode, 0, max(1, 2*len(tris)/swBVHLeafSize+1)),
		edgePseudo: make(map[[2]uint32][3]float64, len(tris)*3/2),
	}

	// Group coincident 3D positions to build angle-weighted vertex and edge pseudo-normals
	// (Baerentzen & Aanaes 2005) for exact inside/outside classification even on unwelded meshes.
	tol := swPosGroupTolerance
	tolSq := tol * tol
	grid := make(map[[3]int64][]uint32, len(tris)*2)
	var uniquePos [][3]float64

	assignPosID := func(p [3]float64) uint32 {
		c := [3]int64{
			int64(math.Floor(p[0] / tol)),
			int64(math.Floor(p[1] / tol)),
			int64(math.Floor(p[2] / tol)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, id := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && int(id) >= best {
							continue
						}
						if authormeshchair.MeshDiffDistSq3(uniquePos[id], p) <= tolSq {
							best = int(id)
						}
					}
				}
			}
		}
		if best >= 0 {
			return uint32(best)
		}
		id := uint32(len(uniquePos))
		uniquePos = append(uniquePos, p)
		grid[c] = append(grid[c], id)
		return id
	}

	for i := range tgt.tris {
		t := &tgt.tris[i]
		t.p0 = assignPosID(t.v0)
		t.p1 = assignPosID(t.v1)
		t.p2 = assignPosID(t.v2)
		tgt.indices[i] = i
	}

	tgt.vertPseudo = make([][3]float64, len(uniquePos))
	for i := range tgt.tris {
		t := &tgt.tris[i]
		a0 := swCornerAngle(t.v0, t.v1, t.v2)
		a1 := swCornerAngle(t.v1, t.v2, t.v0)
		a2 := swCornerAngle(t.v2, t.v0, t.v1)
		for a := range 3 {
			tgt.vertPseudo[t.p0][a] += a0 * t.fn[a]
			tgt.vertPseudo[t.p1][a] += a1 * t.fn[a]
			tgt.vertPseudo[t.p2][a] += a2 * t.fn[a]
		}
		for _, e := range [3][2]uint32{
			authormeshchair.U32EdgeKey(t.p0, t.p1),
			authormeshchair.U32EdgeKey(t.p1, t.p2),
			authormeshchair.U32EdgeKey(t.p2, t.p0),
		} {
			cur := tgt.edgePseudo[e]
			cur[0] += t.fn[0]
			cur[1] += t.fn[1]
			cur[2] += t.fn[2]
			tgt.edgePseudo[e] = cur
		}
	}
	for i := range tgt.vertPseudo {
		tgt.vertPseudo[i] = authormeshchair.MeshDiffNorm3(tgt.vertPseudo[i], [3]float64{0, 1, 0})
	}
	for e, v := range tgt.edgePseudo {
		tgt.edgePseudo[e] = authormeshchair.MeshDiffNorm3(v, [3]float64{0, 1, 0})
	}

	tgt.buildBVHNode(0, len(tgt.tris), 0)
	return tgt, nil
}

func swCornerAngle(o, p, q [3]float64) float64 {
	u := authormeshchair.MeshDiffSub3(p, o)
	v := authormeshchair.MeshDiffSub3(q, o)
	ul := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	vl := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if ul <= 1e-18 || vl <= 1e-18 {
		return 0
	}
	c := authormeshchair.MeshDiffDot3(u, v) / (ul * vl)
	c = max(-1.0, min(1.0, c))
	return math.Acos(c)
}

func (tgt *swTarget) buildBVHNode(start, end, depth int) int {
	nodeIdx := len(tgt.nodes)
	tgt.nodes = append(tgt.nodes, swBVHNode{left: -1, right: -1})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		t := &tgt.tris[tgt.indices[i]]
		for a := range 3 {
			bMin[a] = min(bMin[a], t.bMin[a])
			bMax[a] = max(bMax[a], t.bMax[a])
			cMin[a] = min(cMin[a], t.centroid[a])
			cMax[a] = max(cMax[a], t.centroid[a])
		}
	}

	count := end - start
	if count <= swBVHLeafSize || depth >= swBVHMaxDepth {
		tgt.nodes[nodeIdx] = swBVHNode{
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

	sub := tgt.indices[start:end]
	sort.Slice(sub, func(i, j int) bool {
		ci := tgt.tris[sub[i]].centroid[axis]
		cj := tgt.tris[sub[j]].centroid[axis]
		if ci != cj {
			return ci < cj
		}
		return sub[i] < sub[j]
	})

	mid := start + count/2
	leftIdx := tgt.buildBVHNode(start, mid, depth+1)
	rightIdx := tgt.buildBVHNode(mid, end, depth+1)

	tgt.nodes[nodeIdx] = swBVHNode{
		bMin:  bMin,
		bMax:  bMax,
		left:  leftIdx,
		right: rightIdx,
	}
	return nodeIdx
}

type swClosestHit struct {
	distSq       float64
	triIdx       int
	point        [3]float64
	normal       [3]float64
	pseudoNormal [3]float64
}

func (tgt *swTarget) ClosestPoint(p [3]float64) swClosestHit {
	bestDistSq := math.Inf(1)
	bestTri := -1
	var bestU, bestV, bestW float64

	var stack [128]int
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &tgt.nodes[stack[sp]]
		if authormeshchair.MeshDiffAABBDistSq(node.bMin, node.bMax, p) > bestDistSq+1e-24 {
			continue
		}
		if node.left < 0 {
			end := node.start + node.count
			for i := node.start; i < end; i++ {
				ti := tgt.indices[i]
				t := &tgt.tris[ti]
				d2, u, v, w := authormeshchair.ClosestPointOnTriangle(p, t.v0, t.v1, t.v2)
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

		leftNode := &tgt.nodes[node.left]
		rightNode := &tgt.nodes[node.right]
		dLeft := authormeshchair.MeshDiffAABBDistSq(leftNode.bMin, leftNode.bMax, p)
		dRight := authormeshchair.MeshDiffAABBDistSq(rightNode.bMin, rightNode.bMax, p)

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
		return swClosestHit{distSq: math.Inf(1), triIdx: -1}
	}
	t := &tgt.tris[bestTri]
	pt := [3]float64{
		bestU*t.v0[0] + bestV*t.v1[0] + bestW*t.v2[0],
		bestU*t.v0[1] + bestV*t.v1[1] + bestW*t.v2[1],
		bestU*t.v0[2] + bestV*t.v1[2] + bestW*t.v2[2],
	}
	return swClosestHit{
		distSq:       bestDistSq,
		triIdx:       bestTri,
		point:        pt,
		normal:       swInterpolateNormal(t, bestU, bestV, bestW),
		pseudoNormal: tgt.pseudoNormalAt(t, bestU, bestV, bestW),
	}
}

func (tgt *swTarget) pseudoNormalAt(t *swTri, u, v, w float64) [3]float64 {
	const eps = 1e-6
	switch {
	case u > 1.0-eps:
		return tgt.vertPseudo[t.p0]
	case v > 1.0-eps:
		return tgt.vertPseudo[t.p1]
	case w > 1.0-eps:
		return tgt.vertPseudo[t.p2]
	case w <= eps:
		if pn, ok := tgt.edgePseudo[authormeshchair.U32EdgeKey(t.p0, t.p1)]; ok {
			return pn
		}
	case u <= eps:
		if pn, ok := tgt.edgePseudo[authormeshchair.U32EdgeKey(t.p1, t.p2)]; ok {
			return pn
		}
	case v <= eps:
		if pn, ok := tgt.edgePseudo[authormeshchair.U32EdgeKey(t.p2, t.p0)]; ok {
			return pn
		}
	}
	return t.fn
}

func swInterpolateNormal(t *swTri, u, v, w float64) [3]float64 {
	nx := u*t.n0[0] + v*t.n1[0] + w*t.n2[0]
	ny := u*t.n0[1] + v*t.n1[1] + w*t.n2[1]
	nz := u*t.n0[2] + v*t.n1[2] + w*t.n2[2]
	return authormeshchair.MeshDiffNorm3([3]float64{nx, ny, nz}, t.fn)
}

type swRayHit struct {
	dist   float64
	triIdx int
	point  [3]float64
	normal [3]float64
}

func (tgt *swTarget) Raycast(orig, dir [3]float64, maxDist float64) (swRayHit, bool) {
	dirLen := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if dirLen <= 1e-12 || math.IsNaN(dirLen) || math.IsInf(dirLen, 0) {
		return swRayHit{}, false
	}
	d := [3]float64{dir[0] / dirLen, dir[1] / dirLen, dir[2] / dirLen}

	bestT := math.Inf(1)
	if maxDist > 0 {
		bestT = maxDist
	}
	bestTri := -1
	var bestU, bestV, bestW float64

	var stack [128]int
	sp := 0
	if _, ok := swRayAABB(orig, d, tgt.nodes[0].bMin, tgt.nodes[0].bMax, bestT); ok {
		stack[sp] = 0
		sp++
	}

	for sp > 0 {
		sp--
		node := &tgt.nodes[stack[sp]]
		if node.left < 0 {
			end := node.start + node.count
			for i := node.start; i < end; i++ {
				ti := tgt.indices[i]
				t := &tgt.tris[ti]
				dist, u, v, w, ok := swRayTriangle(orig, d, t.v0, t.v1, t.v2, bestT)
				if !ok {
					continue
				}
				if dist < bestT-1e-12 || (math.Abs(dist-bestT) <= 1e-12 && (bestTri < 0 || ti < bestTri)) {
					bestT = dist
					bestTri = ti
					bestU, bestV, bestW = u, v, w
				}
			}
			continue
		}

		tLeft, okLeft := swRayAABB(orig, d, tgt.nodes[node.left].bMin, tgt.nodes[node.left].bMax, bestT)
		tRight, okRight := swRayAABB(orig, d, tgt.nodes[node.right].bMin, tgt.nodes[node.right].bMax, bestT)

		if okLeft && okRight {
			if tLeft < tRight {
				stack[sp] = node.right
				sp++
				stack[sp] = node.left
				sp++
			} else {
				stack[sp] = node.left
				sp++
				stack[sp] = node.right
				sp++
			}
		} else if okLeft {
			stack[sp] = node.left
			sp++
		} else if okRight {
			stack[sp] = node.right
			sp++
		}
	}

	if bestTri < 0 {
		return swRayHit{}, false
	}
	t := &tgt.tris[bestTri]
	pt := [3]float64{
		bestU*t.v0[0] + bestV*t.v1[0] + bestW*t.v2[0],
		bestU*t.v0[1] + bestV*t.v1[1] + bestW*t.v2[1],
		bestU*t.v0[2] + bestV*t.v1[2] + bestW*t.v2[2],
	}
	return swRayHit{
		dist:   bestT,
		triIdx: bestTri,
		point:  pt,
		normal: swInterpolateNormal(t, bestU, bestV, bestW),
	}, true
}

func swRayAABB(orig, dir, bMin, bMax [3]float64, maxT float64) (float64, bool) {
	tMin := 0.0
	tMax := maxT
	const pad = 1e-7
	for a := range 3 {
		lo := bMin[a] - pad
		hi := bMax[a] + pad
		if math.Abs(dir[a]) < 1e-15 {
			if orig[a] < lo || orig[a] > hi {
				return 0, false
			}
			continue
		}
		invD := 1.0 / dir[a]
		t0 := (lo - orig[a]) * invD
		t1 := (hi - orig[a]) * invD
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMin > tMax {
			return 0, false
		}
	}
	return tMin, true
}

// swRayTriangle implements two-sided Moller-Trumbore ray-triangle intersection.
func swRayTriangle(orig, dir, v0, v1, v2 [3]float64, maxT float64) (dist, u, v, w float64, ok bool) {
	e1 := authormeshchair.MeshDiffSub3(v1, v0)
	e2 := authormeshchair.MeshDiffSub3(v2, v0)
	pvec := authormeshchair.MeshDiffCross3(dir, e2)
	det := authormeshchair.MeshDiffDot3(e1, pvec)
	if math.Abs(det) < 1e-12 {
		return 0, 0, 0, 0, false
	}
	invDet := 1.0 / det
	tvec := authormeshchair.MeshDiffSub3(orig, v0)
	b1 := authormeshchair.MeshDiffDot3(tvec, pvec) * invDet
	if b1 < -1e-7 || b1 > 1.0+1e-7 {
		return 0, 0, 0, 0, false
	}
	qvec := authormeshchair.MeshDiffCross3(tvec, e1)
	b2 := authormeshchair.MeshDiffDot3(dir, qvec) * invDet
	if b2 < -1e-7 || b1+b2 > 1.0+1e-7 {
		return 0, 0, 0, 0, false
	}
	t := authormeshchair.MeshDiffDot3(e2, qvec) * invDet
	if t < -1e-7 || t > maxT+1e-7 {
		return 0, 0, 0, 0, false
	}
	if t < 0 {
		t = 0
	}
	if t > maxT {
		return 0, 0, 0, 0, false
	}
	b1 = authormeshchair.MeshDiffClamp01(b1)
	b2 = authormeshchair.MeshDiffClamp01(b2)
	if b1+b2 > 1.0 {
		s := b1 + b2
		b1 /= s
		b2 /= s
	}
	b0 := 1.0 - b1 - b2
	return t, b0, b1, b2, true
}

// ShrinkwrapHeightmap is a terrain heightmap target: Image holds its heights (an elevation grid from sceneterraingen.LoadTerrainHeightmap is read at full precision), Size and SizeZ its world x and z extent in metres centred on the origin (0 fits the source's x and z bounds; SizeZ 0 uses Size), and Height the elevation in metres of its full value.
type ShrinkwrapHeightmap struct {
	Image  image.Image
	Size   float64
	SizeZ  float64
	Height float64
}

// ShrinkwrapHeightmapBuilt drapes every visible part of source, LOD meshes included, straight down onto a terrain heightmap in place: each vertex moves to the terrain elevation under it plus opts.Offset, or keeps its height above the source's lowest point with opts.PreserveHeight, blended by opts.Blend. Mode, Axis, BothSides, MaxDist and TransferNormals do not apply and are ignored.
func ShrinkwrapHeightmapBuilt(source *scenemodel.Built, hm ShrinkwrapHeightmap, opts ShrinkwrapOptions) (ShrinkwrapReport, error) {
	if source == nil {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: nil source scene")
	}
	if hm.Image == nil {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: nil heightmap")
	}
	preserve := opts.PreserveHeight
	opts.Mode, opts.Axis, opts.BothSides, opts.MaxDist, opts.TransferNormals, opts.PreserveHeight = ShrinkwrapProject, ShrinkwrapAxisNegY, false, 0, false, false
	if err := opts.Normalize(); err != nil {
		return ShrinkwrapReport{}, err
	}
	for _, v := range []float64{hm.Size, hm.SizeZ} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return ShrinkwrapReport{}, fmt.Errorf("shrinkwrap: terrain size must be finite and >= 0, got %v", v)
		}
	}
	if math.IsNaN(hm.Height) || math.IsInf(hm.Height, 0) {
		return ShrinkwrapReport{}, fmt.Errorf("shrinkwrap: terrain height must be finite, got %v", hm.Height)
	}

	mrep, err := authormeshshrinkwrap.ShrinkwrapMeshBuilt(source, nil, hm.Image, authormeshshrinkwrap.MeshShrinkwrapOptions{
		Method:         "project",
		Axis:           "y",
		Offset:         opts.Offset,
		PreserveHeight: preserve,
		TerrainSize:    hm.Size,
		TerrainSizeZ:   hm.SizeZ,
		TerrainHeight:  hm.Height,
		Strength:       opts.Blend,
	})
	if err != nil {
		return ShrinkwrapReport{}, err
	}
	if mrep.PrimitivesProcessed == 0 {
		return ShrinkwrapReport{}, errors.New("shrinkwrap: source mesh has no visible vertices")
	}

	if opts.RecalcNormals {
		recalc := func(m *render3d.Mesh, colors *[]math3d.Vec4) {
			sm := authorseamrepair.NewSeamMesh(*m, *colors, nil)
			authorseamrepair.ComputeWeightedNormals(&sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
			refreshShrinkwrapTangents(&sm, true)
			*m, *colors, _ = sm.ToMesh()
		}
		for _, d := range source.Drawables {
			if d == nil || (d.Node != nil && !authormeshchair.MeshDiffNodeVisible(d.Node)) {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
				authorseamrepair.ComputeWeightedNormals(&sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
				refreshShrinkwrapTangents(&sm, true)
				p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
				for li := range p.LODs {
					if lod := &p.LODs[li]; len(lod.Mesh.Positions) > 0 {
						recalc(&lod.Mesh, &lod.VertexColors)
					}
				}
			}
		}
	}

	rep := ShrinkwrapReport{
		Mode:            string(ShrinkwrapProject),
		Axis:            string(ShrinkwrapAxisNegY),
		Offset:          opts.Offset,
		Blend:           opts.Blend,
		RecalcNormals:   opts.RecalcNormals,
		PreserveHeight:  preserve,
		TerrainSize:     hm.Size,
		TerrainSizeZ:    hm.SizeZ,
		TerrainHeight:   hm.Height,
		Parts:           mrep.PrimitivesProcessed,
		VerticesTotal:   mrep.VerticesProcessed,
		VerticesWrapped: mrep.VerticesWrapped,
		VerticesMissed:  mrep.VerticesMissed,
		MaxMoveDist:     mrep.MaxDisplacement,
		Bounds: ShrinkwrapBounds{
			Min:  mrep.BoundsMin,
			Max:  mrep.BoundsMax,
			Size: [3]float64{mrep.BoundsMax[0] - mrep.BoundsMin[0], mrep.BoundsMax[1] - mrep.BoundsMin[1], mrep.BoundsMax[2] - mrep.BoundsMin[2]},
		},
	}
	if mrep.VerticesWrapped > 0 {
		rep.MeanMoveDist = mrep.MeanDisplacement * float64(mrep.VerticesProcessed) / float64(mrep.VerticesWrapped)
	}
	return rep, nil
}
