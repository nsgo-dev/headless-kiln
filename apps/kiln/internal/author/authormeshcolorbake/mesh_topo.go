package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultTopoLevels is the default subdivision level count for the subdivide operation.
	DefaultTopoLevels = 1
	// MaxTopoLevels is the maximum subdivision level count for the subdivide operation.
	MaxTopoLevels = 4

	mtopoPosInvTol = 1e5 // 1e-5 m spatial quantization tolerance for coincident vertex grouping
)

// TopoOp selects a Blender Edit Mode mesh topology or shading operation.
type TopoOp string

const (
	TopoOpSubdivide TopoOp = "subdivide"
	TopoOpPoke      TopoOp = "poke"
	TopoOpFlat      TopoOp = "flat"
	TopoOpSmooth    TopoOp = "smooth"
	TopoOpFlip      TopoOp = "flip"
)

// ParseTopoOp validates a topology operation name.
func ParseTopoOp(s string) (TopoOp, error) {
	switch TopoOp(strings.ToLower(strings.TrimSpace(s))) {
	case TopoOpSubdivide:
		return TopoOpSubdivide, nil
	case TopoOpPoke:
		return TopoOpPoke, nil
	case TopoOpFlat:
		return TopoOpFlat, nil
	case TopoOpSmooth:
		return TopoOpSmooth, nil
	case TopoOpFlip:
		return TopoOpFlip, nil
	default:
		return "", fmt.Errorf("unknown op %q (want subdivide, poke, flat, smooth or flip)", s)
	}
}

// TopoOptions configures TopoMesh and TopoBuilt.
type TopoOptions struct {
	Op                TopoOp
	Levels            int
	LevelsSet         bool
	PokeOffset        float64
	RecalcTangents    bool
	RecalcTangentsSet bool
}

// DefaultTopoOptions returns defaults for TopoMesh and TopoBuilt:
// subdivide, 1 level, 0 poke offset, tangent recalculation enabled.
func DefaultTopoOptions() TopoOptions {
	return TopoOptions{
		Op:                TopoOpSubdivide,
		Levels:            DefaultTopoLevels,
		LevelsSet:         true,
		PokeOffset:        0,
		RecalcTangents:    true,
		RecalcTangentsSet: true,
	}
}

func (o *TopoOptions) mtopoNormalize() error {
	op, err := ParseTopoOp(string(o.Op))
	if err != nil {
		return fmt.Errorf("topo: %w", err)
	}
	o.Op = op

	if !o.LevelsSet && o.Levels == 0 {
		o.Levels = DefaultTopoLevels
	}
	if o.Levels < 1 || o.Levels > MaxTopoLevels {
		return fmt.Errorf("topo: levels must be in [1, %d], got %d", MaxTopoLevels, o.Levels)
	}

	if math.IsNaN(o.PokeOffset) || math.IsInf(o.PokeOffset, 0) {
		return fmt.Errorf("topo: poke-offset must be finite, got %v", o.PokeOffset)
	}

	if !o.RecalcTangentsSet {
		o.RecalcTangents = true
	}
	return nil
}

// TopoBounds holds the axis-aligned bounding box of the resulting geometry.
type TopoBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// TopoReport summarizes the topology and shading changes produced by TopoMesh or TopoBuilt.
type TopoReport struct {
	Op              TopoOp     `json:"op"`
	Levels          int        `json:"levels"`
	PokeOffset      float64    `json:"pokeOffset"`
	VerticesBefore  int        `json:"verticesBefore"`
	VerticesAfter   int        `json:"verticesAfter"`
	TrianglesBefore int        `json:"trianglesBefore"`
	TrianglesAfter  int        `json:"trianglesAfter"`
	Bounds          TopoBounds `json:"bounds"`
}

type mtopoPartStats struct {
	verticesBefore  int
	verticesAfter   int
	trianglesBefore int
	trianglesAfter  int
}

type mtopoPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mtopoEdgeKey struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

// TopoMesh applies a Blender Edit Mode topology or shading operation to a single render3d.Mesh.
func TopoMesh(m render3d.Mesh, opts TopoOptions) (render3d.Mesh, TopoReport, error) {
	if err := opts.mtopoNormalize(); err != nil {
		return render3d.Mesh{}, TopoReport{}, err
	}
	out := mtopoCloneMesh(m)
	var vc []math3d.Vec4
	var skin *scenemodel.PartSkin
	stats, _ := mtopoProcessPart(&out, &vc, &skin, opts)
	return out, TopoReport{
		Op:              opts.Op,
		Levels:          opts.Levels,
		PokeOffset:      opts.PokeOffset,
		VerticesBefore:  stats.verticesBefore,
		VerticesAfter:   stats.verticesAfter,
		TrianglesBefore: stats.trianglesBefore,
		TrianglesAfter:  stats.trianglesAfter,
		Bounds:          mtopoComputeBounds(out.Positions, nil),
	}, nil
}

// TopoBuilt applies a Blender Edit Mode topology or shading operation across every drawable part of b in place.
func TopoBuilt(b *scenemodel.Built, opts TopoOptions) (TopoReport, error) {
	if b == nil {
		return TopoReport{}, errors.New("topo: nil built scene")
	}
	if err := opts.mtopoNormalize(); err != nil {
		return TopoReport{}, err
	}

	rep := TopoReport{
		Op:         opts.Op,
		Levels:     opts.Levels,
		PokeOffset: opts.PokeOffset,
	}

	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm *math3d.Mat4
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			wm = &m
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			origN := len(p.Mesh.Positions)
			if origN == 0 {
				continue
			}
			stats, srcIdx := mtopoProcessPart(&p.Mesh, &p.VertexColors, &p.Skin, opts)
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			if targets := d.MorphTargets(pi); len(targets) > 0 {
				_ = d.SetMorphTargets(pi, mtopoUpdateMorphTargets(targets, opts.Op, srcIdx, origN, len(p.Mesh.Positions)))
			}

			rep.VerticesBefore += stats.verticesBefore
			rep.VerticesAfter += stats.verticesAfter
			rep.TrianglesBefore += stats.trianglesBefore
			rep.TrianglesAfter += stats.trianglesAfter

			mtopoAccumulateBounds(p.Mesh.Positions, wm, &bMin, &bMax, &hasBounds)

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mtopoProcessPart(&lod.Mesh, &lod.VertexColors, &lod.Skin, opts)
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	if hasBounds {
		rep.Bounds = TopoBounds{
			Min:  bMin,
			Max:  bMax,
			Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]},
		}
	}
	return rep, nil
}

func mtopoProcessPart(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin, opts TopoOptions) (mtopoPartStats, []int) {
	origN := len(m.Positions)
	if origN == 0 {
		return mtopoPartStats{}, nil
	}
	tris := mtopoExtractTriangles(m)
	stats := mtopoPartStats{
		verticesBefore:  origN,
		trianglesBefore: len(tris),
	}
	if len(tris) == 0 {
		stats.verticesAfter = origN
		return stats, nil
	}

	// Ensure indices are materialized so downstream operations always operate on indexed triangles.
	mtopoSetTriangles(m, tris)

	var srcIdx []int
	switch opts.Op {
	case TopoOpSubdivide:
		for range opts.Levels {
			mtopoSubdivideSimpleOnce(m, vertexColors, skin)
		}
	case TopoOpPoke:
		mtopoPokeFaces(m, vertexColors, skin, opts.PokeOffset)
	case TopoOpFlat:
		srcIdx = mtopoShadeFlat(m, vertexColors, skin)
	case TopoOpSmooth:
		mtopoShadeSmooth(m)
	case TopoOpFlip:
		mtopoFlipNormals(m, opts.RecalcTangents)
	}

	if opts.RecalcTangents {
		mtopoRefreshTangents(m)
	}

	stats.verticesAfter = len(m.Positions)
	stats.trianglesAfter = len(m.Indices) / 3
	return stats, srcIdx
}

func mtopoSubdivideSimpleOnce(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin) {
	tris := mtopoExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	origN := len(m.Positions)
	hasNorm := len(m.Normals) == origN
	hasUV := len(m.UVs) == origN
	hasUV2 := len(m.UV2s) == origN
	hasCol := len(m.Colors) == origN
	hasLinCol := len(m.LinearColors) == origN
	hasTan := len(m.Tangents) == origN
	hasVCol := vertexColors != nil && len(*vertexColors) == origN
	hasSkin := skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN

	edgeMid := make(map[mtopoEdgeKey]uint32, len(tris)*3/2)
	getMid := func(a, b uint32, fallbackNorm [3]float64) uint32 {
		key := mtopoEdgeKey{A: a, B: b}
		if key.A > key.B {
			key.A, key.B = key.B, key.A
		}
		if idx, ok := edgeMid[key]; ok {
			return idx
		}
		pa, pb := m.Positions[a], m.Positions[b]
		pos := math3d.Vec3{
			X: float32(0.5 * (float64(pa.X) + float64(pb.X))),
			Y: float32(0.5 * (float64(pa.Y) + float64(pb.Y))),
			Z: float32(0.5 * (float64(pa.Z) + float64(pb.Z))),
		}
		idx := mtopoAppendInterpolatedVertex(m, vertexColors, skin, pos, []uint32{a, b}, fallbackNorm,
			hasNorm, hasUV, hasUV2, hasCol, hasLinCol, hasTan, hasVCol, hasSkin)
		edgeMid[key] = idx
		return idx
	}

	newIndices := make([]uint32, 0, len(tris)*12)
	for _, tri := range tris {
		i0, i1, i2 := tri[0], tri[1], tri[2]
		fn, _ := mtopoTriangleNormalArea(
			mtopoVec3To64(m.Positions[i0]),
			mtopoVec3To64(m.Positions[i1]),
			mtopoVec3To64(m.Positions[i2]),
		)
		m01 := getMid(i0, i1, fn)
		m12 := getMid(i1, i2, fn)
		m20 := getMid(i2, i0, fn)

		newIndices = append(newIndices,
			i0, m01, m20,
			m01, i1, m12,
			m20, m12, i2,
			m01, m12, m20,
		)
	}
	m.Indices = newIndices
}

func mtopoPokeFaces(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin, offset float64) {
	tris := mtopoExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	origN := len(m.Positions)
	hasNorm := len(m.Normals) == origN
	hasUV := len(m.UVs) == origN
	hasUV2 := len(m.UV2s) == origN
	hasCol := len(m.Colors) == origN
	hasLinCol := len(m.LinearColors) == origN
	hasTan := len(m.Tangents) == origN
	hasVCol := vertexColors != nil && len(*vertexColors) == origN
	hasSkin := skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN

	newIndices := make([]uint32, 0, len(tris)*9)
	for _, tri := range tris {
		i0, i1, i2 := tri[0], tri[1], tri[2]
		p0 := mtopoVec3To64(m.Positions[i0])
		p1 := mtopoVec3To64(m.Positions[i1])
		p2 := mtopoVec3To64(m.Positions[i2])
		fn, _ := mtopoTriangleNormalArea(p0, p1, p2)

		cx := (p0[0]+p1[0]+p2[0])/3.0 + fn[0]*offset
		cy := (p0[1]+p1[1]+p2[1])/3.0 + fn[1]*offset
		cz := (p0[2]+p1[2]+p2[2])/3.0 + fn[2]*offset

		pos := math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)}
		ic := mtopoAppendInterpolatedVertex(m, vertexColors, skin, pos, []uint32{i0, i1, i2}, fn,
			hasNorm, hasUV, hasUV2, hasCol, hasLinCol, hasTan, hasVCol, hasSkin)

		newIndices = append(newIndices,
			i0, i1, ic,
			i1, i2, ic,
			i2, i0, ic,
		)
	}
	m.Indices = newIndices
}

func mtopoShadeFlat(m *render3d.Mesh, vertexColors *[]math3d.Vec4, skin **scenemodel.PartSkin) []int {
	tris := mtopoExtractTriangles(m)
	if len(tris) == 0 {
		return nil
	}

	origN := len(m.Positions)
	outN := len(tris) * 3
	hasNorm := len(m.Normals) == origN
	hasUV := len(m.UVs) == origN
	hasUV2 := len(m.UV2s) == origN
	hasCol := len(m.Colors) == origN
	hasLinCol := len(m.LinearColors) == origN
	hasTan := len(m.Tangents) == origN
	hasVCol := vertexColors != nil && len(*vertexColors) == origN
	hasSkin := skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN

	outPos := make([]math3d.Vec3, 0, outN)
	outNorm := make([]math3d.Vec3, 0, outN)
	var outUVs, outUV2s []math3d.Vec2
	if hasUV {
		outUVs = make([]math3d.Vec2, 0, outN)
	}
	if hasUV2 {
		outUV2s = make([]math3d.Vec2, 0, outN)
	}
	var outCols []core.Color
	if hasCol {
		outCols = make([]core.Color, 0, outN)
	}
	var outLinCols, outTans, outVCols []math3d.Vec4
	if hasLinCol {
		outLinCols = make([]math3d.Vec4, 0, outN)
	}
	if hasTan {
		outTans = make([]math3d.Vec4, 0, outN)
	}
	if hasVCol {
		outVCols = make([]math3d.Vec4, 0, outN)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if hasSkin {
		outJoints = make([][4]uint16, 0, outN)
		outWeights = make([]math3d.Vec4, 0, outN)
	}

	outIndices := make([]uint32, 0, outN)
	srcIdx := make([]int, 0, outN)

	for _, tri := range tris {
		p0 := mtopoVec3To64(m.Positions[tri[0]])
		p1 := mtopoVec3To64(m.Positions[tri[1]])
		p2 := mtopoVec3To64(m.Positions[tri[2]])
		fn, area := mtopoTriangleNormalArea(p0, p1, p2)

		var faceNorm math3d.Vec3
		if area > 0 {
			faceNorm = math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
		} else if hasNorm {
			faceNorm = mtopoNormalizeVec3(m.Normals[tri[0]])
		} else {
			faceNorm = math3d.Vec3{Y: 1}
		}

		for c := range 3 {
			v := int(tri[c])
			outIndices = append(outIndices, uint32(len(outPos)))
			srcIdx = append(srcIdx, v)
			outPos = append(outPos, m.Positions[v])
			outNorm = append(outNorm, faceNorm)
			if hasUV {
				outUVs = append(outUVs, m.UVs[v])
			}
			if hasUV2 {
				outUV2s = append(outUV2s, m.UV2s[v])
			}
			if hasCol {
				outCols = append(outCols, m.Colors[v])
			}
			if hasLinCol {
				outLinCols = append(outLinCols, m.LinearColors[v])
			}
			if hasTan {
				outTans = append(outTans, m.Tangents[v])
			}
			if hasVCol {
				outVCols = append(outVCols, (*vertexColors)[v])
			}
			if hasSkin {
				outJoints = append(outJoints, (*skin).Joints[v])
				outWeights = append(outWeights, (*skin).Weights[v])
			}
		}
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.UVs = outUVs
	m.UV2s = outUV2s
	m.Colors = outCols
	m.LinearColors = outLinCols
	m.Tangents = outTans
	m.Indices = outIndices
	if hasVCol {
		*vertexColors = outVCols
	}
	if hasSkin {
		cp := **skin
		cp.Joints = outJoints
		cp.Weights = outWeights
		*skin = &cp
	}
	return srcIdx
}

func mtopoShadeSmooth(m *render3d.Mesh) {
	tris := mtopoExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial, numSpatial := mtopoGroupPositions(m.Positions)
	acc := make([][3]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for _, tri := range tris {
		p0 := mtopoVec3To64(m.Positions[tri[0]])
		p1 := mtopoVec3To64(m.Positions[tri[1]])
		p2 := mtopoVec3To64(m.Positions[tri[2]])
		fn, area := mtopoTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mtopoCornerAngle(p0, p1, p2),
			mtopoCornerAngle(p1, p2, p0),
			mtopoCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			s := vertToSpatial[tri[c]]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[s][0] += fn[0] * w
			acc[s][1] += fn[1] * w
			acc[s][2] += fn[2] * w
			if !hasFallback[s] {
				fallback[s] = fn
				hasFallback[s] = true
			}
		}
	}

	groupNorm := make([]math3d.Vec3, numSpatial)
	for s := range numSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > 1e-12 {
			groupNorm[s] = math3d.Vec3{
				X: mtopoCleanZero(float32(sx / l)),
				Y: mtopoCleanZero(float32(sy / l)),
				Z: mtopoCleanZero(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mtopoCleanZero(float32(fn[0])),
				Y: mtopoCleanZero(float32(fn[1])),
				Z: mtopoCleanZero(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	hasOrigNorm := len(m.Normals) == n
	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		s := vertToSpatial[i]
		if hasFallback[s] {
			outNorm[i] = groupNorm[s]
		} else if hasOrigNorm {
			outNorm[i] = mtopoNormalizeVec3(m.Normals[i])
		} else {
			outNorm[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = outNorm
}

func mtopoFlipNormals(m *render3d.Mesh, recalcTangents bool) {
	// Reverse every triangle's winding order: (i0, i1, i2) -> (i0, i2, i1).
	for i := 0; i+2 < len(m.Indices); i += 3 {
		m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
	}

	// Negate every vertex normal.
	if len(m.Normals) == len(m.Positions) {
		for i, n := range m.Normals {
			m.Normals[i] = math3d.Vec3{
				X: mtopoCleanZero(-n.X),
				Y: mtopoCleanZero(-n.Y),
				Z: mtopoCleanZero(-n.Z),
			}
		}
	}

	// Flip tangent handedness when keeping existing tangents.
	if !recalcTangents && len(m.Tangents) == len(m.Positions) {
		for i, t := range m.Tangents {
			m.Tangents[i] = math3d.Vec4{
				X: t.X,
				Y: t.Y,
				Z: t.Z,
				W: mtopoCleanZero(-t.W),
			}
		}
	}
}

func mtopoAppendInterpolatedVertex(
	m *render3d.Mesh,
	vertexColors *[]math3d.Vec4,
	skin **scenemodel.PartSkin,
	pos math3d.Vec3,
	src []uint32,
	fallbackNorm [3]float64,
	hasNorm, hasUV, hasUV2, hasCol, hasLinCol, hasTan, hasVCol, hasSkin bool,
) uint32 {
	outIdx := uint32(len(m.Positions))
	k := float64(len(src))
	m.Positions = append(m.Positions, pos)

	if hasNorm {
		var nx, ny, nz float64
		for _, v := range src {
			n := m.Normals[v]
			nx += float64(n.X)
			ny += float64(n.Y)
			nz += float64(n.Z)
		}
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			m.Normals = append(m.Normals, math3d.Vec3{
				X: mtopoCleanZero(float32(nx / l)),
				Y: mtopoCleanZero(float32(ny / l)),
				Z: mtopoCleanZero(float32(nz / l)),
			})
		} else if fl := math.Sqrt(fallbackNorm[0]*fallbackNorm[0] + fallbackNorm[1]*fallbackNorm[1] + fallbackNorm[2]*fallbackNorm[2]); fl > 1e-12 {
			m.Normals = append(m.Normals, math3d.Vec3{
				X: mtopoCleanZero(float32(fallbackNorm[0] / fl)),
				Y: mtopoCleanZero(float32(fallbackNorm[1] / fl)),
				Z: mtopoCleanZero(float32(fallbackNorm[2] / fl)),
			})
		} else {
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		}
	}

	if hasUV {
		var u, v float64
		for _, idx := range src {
			u += float64(m.UVs[idx].X)
			v += float64(m.UVs[idx].Y)
		}
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}

	if hasUV2 {
		var u, v float64
		for _, idx := range src {
			u += float64(m.UV2s[idx].X)
			v += float64(m.UV2s[idx].Y)
		}
		m.UV2s = append(m.UV2s, math3d.Vec2{X: float32(u / k), Y: float32(v / k)})
	}

	if hasCol {
		var r, g, b, a float64
		for _, idx := range src {
			c := uint32(m.Colors[idx])
			r += float64((c >> 24) & 0xff)
			g += float64((c >> 16) & 0xff)
			b += float64((c >> 8) & 0xff)
			a += float64(c & 0xff)
		}
		packed := (uint32(math.Round(r/k)) << 24) |
			(uint32(math.Round(g/k)) << 16) |
			(uint32(math.Round(b/k)) << 8) |
			uint32(math.Round(a/k))
		m.Colors = append(m.Colors, core.Color(packed))
	}

	if hasLinCol {
		var x, y, z, w float64
		for _, idx := range src {
			c := m.LinearColors[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		m.LinearColors = append(m.LinearColors, math3d.Vec4{
			X: float32(x / k),
			Y: float32(y / k),
			Z: float32(z / k),
			W: float32(w / k),
		})
	}

	if hasTan {
		var x, y, z, w float64
		for _, idx := range src {
			t := m.Tangents[idx]
			x += float64(t.X)
			y += float64(t.Y)
			z += float64(t.Z)
			w += float64(t.W)
		}
		sign := float32(1)
		if w < 0 {
			sign = -1
		}
		if l := math.Sqrt(x*x + y*y + z*z); l > 1e-12 {
			m.Tangents = append(m.Tangents, math3d.Vec4{
				X: float32(x / l),
				Y: float32(y / l),
				Z: float32(z / l),
				W: sign,
			})
		} else {
			m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, Y: 0, Z: 0, W: sign})
		}
	}

	if hasVCol {
		var x, y, z, w float64
		for _, idx := range src {
			c := (*vertexColors)[idx]
			x += float64(c.X)
			y += float64(c.Y)
			z += float64(c.Z)
			w += float64(c.W)
		}
		*vertexColors = append(*vertexColors, math3d.Vec4{
			X: float32(x / k),
			Y: float32(y / k),
			Z: float32(z / k),
			W: float32(w / k),
		})
	}

	if hasSkin {
		j, w := mtopoBlendSkinWeights(*skin, src)
		(*skin).Joints = append((*skin).Joints, j)
		(*skin).Weights = append((*skin).Weights, w)
	}

	return outIdx
}

func mtopoBlendSkinWeights(skin *scenemodel.PartSkin, src []uint32) ([4]uint16, math3d.Vec4) {
	type mtopoJW struct {
		joint  uint16
		weight float64
	}
	acc := make(map[uint16]float64, 8)
	for _, idx := range src {
		js := skin.Joints[idx]
		ws := skin.Weights[idx]
		wv := [4]float64{float64(ws.X), float64(ws.Y), float64(ws.Z), float64(ws.W)}
		for k := range 4 {
			if wv[k] > 0 {
				acc[js[k]] += wv[k]
			}
		}
	}
	if len(acc) == 0 {
		return skin.Joints[src[0]], skin.Weights[src[0]]
	}

	list := make([]mtopoJW, 0, len(acc))
	for j, w := range acc {
		list = append(list, mtopoJW{joint: j, weight: w})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		return list[i].joint < list[j].joint
	})
	if len(list) > 4 {
		list = list[:4]
	}

	var sum float64
	for _, item := range list {
		sum += item.weight
	}
	if sum <= 1e-12 {
		return [4]uint16{list[0].joint}, math3d.Vec4{X: 1}
	}

	var outJ [4]uint16
	var outW [4]float32
	for i, item := range list {
		outJ[i] = item.joint
		outW[i] = float32(item.weight / sum)
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func mtopoGroupPositions(positions []math3d.Vec3) ([]int, int) {
	n := len(positions)
	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mtopoPosKey]int, n)
	nextSpatial := 0
	for i, p := range positions {
		key := mtopoPosKey{
			X: int64(math.Round(float64(p.X) * mtopoPosInvTol)),
			Y: int64(math.Round(float64(p.Y) * mtopoPosInvTol)),
			Z: int64(math.Round(float64(p.Z) * mtopoPosInvTol)),
		}
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}
	return vertToSpatial, nextSpatial
}

func mtopoExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	if n == 0 {
		return nil
	}
	if len(m.Indices) > 0 {
		nt := len(m.Indices) / 3
		tris := make([][3]uint32, 0, nt)
		for i := range nt {
			a, b, c := m.Indices[i*3], m.Indices[i*3+1], m.Indices[i*3+2]
			if int(a) < n && int(b) < n && int(c) < n {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	nt := n / 3
	tris := make([][3]uint32, nt)
	for i := range nt {
		tris[i] = [3]uint32{uint32(i * 3), uint32(i*3 + 1), uint32(i*3 + 2)}
	}
	return tris
}

func mtopoSetTriangles(m *render3d.Mesh, tris [][3]uint32) {
	indices := make([]uint32, len(tris)*3)
	for i, t := range tris {
		indices[i*3] = t[0]
		indices[i*3+1] = t[1]
		indices[i*3+2] = t[2]
	}
	m.Indices = indices
}

func mtopoVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mtopoTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mtopoCornerAngle(p, a, b [3]float64) float64 {
	ux, uy, uz := a[0]-p[0], a[1]-p[1], a[2]-p[2]
	vx, vy, vz := b[0]-p[0], b[1]-p[1], b[2]-p[2]
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if ul <= 1e-18 || vl <= 1e-18 {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (ul * vl)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func mtopoNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l <= 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: mtopoCleanZero(float32(float64(v.X) / l)),
		Y: mtopoCleanZero(float32(float64(v.Y) / l)),
		Z: mtopoCleanZero(float32(float64(v.Z) / l)),
	}
}

func mtopoCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtopoRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func mtopoComputeBounds(positions []math3d.Vec3, wm *math3d.Mat4) TopoBounds {
	var bMin, bMax [3]float64
	hasBounds := false
	mtopoAccumulateBounds(positions, wm, &bMin, &bMax, &hasBounds)
	if !hasBounds {
		return TopoBounds{}
	}
	return TopoBounds{
		Min:  bMin,
		Max:  bMax,
		Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]},
	}
}

func mtopoAccumulateBounds(positions []math3d.Vec3, wm *math3d.Mat4, bMin, bMax *[3]float64, hasBounds *bool) {
	for _, pos := range positions {
		p := pos
		if wm != nil {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if !*hasBounds {
			*bMin = [3]float64{x, y, z}
			*bMax = [3]float64{x, y, z}
			*hasBounds = true
		} else {
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}
	}
}

func mtopoCloneMesh(m render3d.Mesh) render3d.Mesh {
	out := m
	if m.Positions != nil {
		out.Positions = append([]math3d.Vec3(nil), m.Positions...)
	}
	if m.Normals != nil {
		out.Normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if m.UVs != nil {
		out.UVs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if m.UV2s != nil {
		out.UV2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if m.Colors != nil {
		out.Colors = append([]core.Color(nil), m.Colors...)
	}
	if m.LinearColors != nil {
		out.LinearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if m.Tangents != nil {
		out.Tangents = append([]math3d.Vec4(nil), m.Tangents...)
	}
	if m.Indices != nil {
		out.Indices = append([]uint32(nil), m.Indices...)
	}
	return out
}

func mtopoUpdateMorphTargets(targets []scenemodel.MorphTarget, op TopoOp, srcIdx []int, origN, newN int) []scenemodel.MorphTarget {
	if op == TopoOpSubdivide || op == TopoOpPoke {
		if newN != origN {
			return nil
		}
	}
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, mt := range targets {
		cp := scenemodel.MorphTarget{Name: mt.Name}
		switch op {
		case TopoOpFlat:
			if len(mt.Positions) == origN && len(srcIdx) == newN {
				cp.Positions = make([]math3d.Vec3, newN)
				for i, src := range srcIdx {
					cp.Positions[i] = mt.Positions[src]
				}
			}
			if len(mt.Normals) == origN && len(srcIdx) == newN {
				cp.Normals = make([]math3d.Vec3, newN)
				for i, src := range srcIdx {
					cp.Normals[i] = mt.Normals[src]
				}
			}
		case TopoOpFlip:
			if len(mt.Positions) == origN {
				cp.Positions = append([]math3d.Vec3(nil), mt.Positions...)
			}
			if len(mt.Normals) == origN {
				cp.Normals = make([]math3d.Vec3, origN)
				for i, n := range mt.Normals {
					cp.Normals[i] = math3d.Vec3{
						X: mtopoCleanZero(-n.X),
						Y: mtopoCleanZero(-n.Y),
						Z: mtopoCleanZero(-n.Z),
					}
				}
			}
		default:
			if len(mt.Positions) == newN {
				cp.Positions = append([]math3d.Vec3(nil), mt.Positions...)
			}
			if len(mt.Normals) == newN {
				cp.Normals = append([]math3d.Vec3(nil), mt.Normals...)
			}
		}
		out[ti] = cp
	}
	return out
}
