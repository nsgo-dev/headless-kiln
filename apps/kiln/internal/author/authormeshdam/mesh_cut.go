package authormeshdam

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshCutAxis is the default cutting plane axis.
	DefaultMeshCutAxis = "y"
	// DefaultMeshCutOffset is the default normalized plane offset (slice through the middle).
	DefaultMeshCutOffset = 0.5
	// DefaultMeshCutGap is the default separation distance in metres between halves.
	DefaultMeshCutGap = 0.0

	mcutPlaneEps  = 1e-6
	mcutPosInvTol = 1e5
	mcutMinLen    = 1e-12
)

// MeshCutKeep selects which side(s) of the cutting plane are kept.
type MeshCutKeep string

const (
	// MeshCutKeepPos keeps only geometry on the positive side of the cutting plane.
	MeshCutKeepPos MeshCutKeep = "pos"
	// MeshCutKeepNeg keeps only geometry on the negative side of the cutting plane.
	MeshCutKeepNeg MeshCutKeep = "neg"
	// MeshCutKeepBoth keeps both halves of the sliced mesh.
	MeshCutKeepBoth MeshCutKeep = "both"
)

// ParseMeshCutKeep parses a pos|neg|both keep mode string.
func ParseMeshCutKeep(s string) (MeshCutKeep, error) {
	switch MeshCutKeep(strings.ToLower(strings.TrimSpace(s))) {
	case MeshCutKeepPos:
		return MeshCutKeepPos, nil
	case MeshCutKeepNeg:
		return MeshCutKeepNeg, nil
	case MeshCutKeepBoth:
		return MeshCutKeepBoth, nil
	default:
		return "", fmt.Errorf("meshcut: keep %q must be pos, neg or both", s)
	}
}

// ParseMeshCutNormal parses a comma-separated "nx,ny,nz" plane normal into a unit vector.
func ParseMeshCutNormal(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("meshcut: normal %q must be nx,ny,nz", s)
	}
	var v [3]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return [3]float64{}, fmt.Errorf("meshcut: invalid normal component %q", p)
		}
		v[i] = f
	}
	unit, ok := mcutNormalize64(v)
	if !ok {
		return [3]float64{}, fmt.Errorf("meshcut: normal %q must be non-zero", s)
	}
	return unit, nil
}

// MeshCutOptions configures CutMeshBuilt and CutMeshGLB.
type MeshCutOptions struct {
	// Axis selects the world-space plane normal ("x", "y" or "z", default "y"). Ignored when HasNormal is true.
	Axis string
	// Normal specifies a custom cutting plane normal (used when HasNormal is true).
	Normal [3]float64
	// HasNormal enables Normal instead of Axis.
	HasNormal bool
	// Offset is the plane offset: normalized in [0..1] along mesh bounds when Relative is true,
	// or a world-space signed distance along the normal when Relative is false.
	Offset float64
	// Relative interprets Offset as a normalized fraction along mesh bounds along the plane normal.
	Relative bool
	// Keep selects pos, neg or both (default both).
	Keep MeshCutKeep
	// Gap separates positive and negative halves along the plane normal in metres when Keep is both (>= 0).
	Gap float64
	// Cap closes cross-section boundary loops on the cut plane with outward-facing planar-UV cap faces.
	Cap bool
}

// DefaultMeshCutOptions returns the default plane mesh slicing options.
func DefaultMeshCutOptions() MeshCutOptions {
	return MeshCutOptions{
		Axis:     DefaultMeshCutAxis,
		Offset:   DefaultMeshCutOffset,
		Relative: true,
		Keep:     MeshCutKeepBoth,
		Gap:      DefaultMeshCutGap,
		Cap:      true,
	}
}

// MeshCutReport summarizes geometry counts, plane parameters and bounds from CutMeshBuilt or CutMeshGLB.
type MeshCutReport struct {
	Input           string        `json:"input,omitempty"`
	Output          string        `json:"output,omitempty"`
	Keep            MeshCutKeep   `json:"keep"`
	Gap             float64       `json:"gap"`
	Cap             bool          `json:"cap"`
	Relative        bool          `json:"relative"`
	PlaneNormal     [3]float64    `json:"planeNormal"`
	PlaneOffset     float64       `json:"planeOffset"`
	InputVertices   int           `json:"inputVertices"`
	InputTriangles  int           `json:"inputTriangles"`
	OutputVertices  int           `json:"outputVertices"`
	OutputTriangles int           `json:"outputTriangles"`
	TrianglesSplit  int           `json:"trianglesSplit"`
	CutEdges        int           `json:"cutEdges"`
	CapLoops        int           `json:"capLoops"`
	CapTriangles    int           `json:"capTriangles"`
	BoundsBefore    [2][3]float64 `json:"boundsBefore"`
	BoundsAfter     [2][3]float64 `json:"boundsAfter"`
}

func mcutNormalizeOptions(o *MeshCutOptions) ([3]float64, error) {
	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return [3]float64{}, fmt.Errorf("meshcut: offset must be finite, got %v", o.Offset)
	}
	if math.IsNaN(o.Gap) || math.IsInf(o.Gap, 0) || o.Gap < 0 {
		return [3]float64{}, fmt.Errorf("meshcut: gap must be >= 0, got %v", o.Gap)
	}
	if strings.TrimSpace(string(o.Keep)) == "" {
		o.Keep = MeshCutKeepBoth
	} else {
		k, err := ParseMeshCutKeep(string(o.Keep))
		if err != nil {
			return [3]float64{}, err
		}
		o.Keep = k
	}

	if o.HasNormal {
		if math.IsNaN(o.Normal[0]) || math.IsInf(o.Normal[0], 0) ||
			math.IsNaN(o.Normal[1]) || math.IsInf(o.Normal[1], 0) ||
			math.IsNaN(o.Normal[2]) || math.IsInf(o.Normal[2], 0) {
			return [3]float64{}, fmt.Errorf("meshcut: normal components must be finite")
		}
		unit, ok := mcutNormalize64(o.Normal)
		if !ok {
			return [3]float64{}, errors.New("meshcut: normal must be non-zero")
		}
		o.Normal = unit
		return unit, nil
	}

	ax := strings.ToLower(strings.TrimSpace(o.Axis))
	if ax == "" {
		ax = DefaultMeshCutAxis
	}
	o.Axis = ax
	switch ax {
	case "x":
		return [3]float64{1, 0, 0}, nil
	case "y":
		return [3]float64{0, 1, 0}, nil
	case "z":
		return [3]float64{0, 0, 1}, nil
	default:
		return [3]float64{}, fmt.Errorf("meshcut: axis %q must be x, y or z", o.Axis)
	}
}

type mcutVertex struct {
	pos      math3d.Vec3
	normal   math3d.Vec3
	uv       math3d.Vec2
	uv2      math3d.Vec2
	tangent  math3d.Vec4
	color    core.Color
	linColor math3d.Vec4
	vtxColor math3d.Vec4
	joints   [4]uint16
	weights  math3d.Vec4
}

type mcutEdgeKey struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

type mcutPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mcutDirEdgeKey struct {
	a, b mcutPosKey
}

type mcutBoundaryEdge struct {
	keyA    mcutPosKey
	keyB    mcutPosKey
	vA      mcutVertex
	vB      mcutVertex
	partIdx int
}

type mcutHalfBuilder struct {
	hasNormals   bool
	hasUVs       bool
	hasUV2s      bool
	hasTangents  bool
	hasColors    bool
	hasLinColors bool
	hasVtxColors bool
	hasSkin      bool

	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	uv2s      []math3d.Vec2
	tangents  []math3d.Vec4
	colors    []core.Color
	linColors []math3d.Vec4
	vtxColors []math3d.Vec4
	joints    [][4]uint16
	weights   []math3d.Vec4
	indices   []uint32

	origMap map[uint32]uint32
	edgeMap map[mcutEdgeKey]uint32
}

func mcutNewHalfBuilder(p *scenemodel.Part) *mcutHalfBuilder {
	n := len(p.Mesh.Positions)
	return &mcutHalfBuilder{
		hasNormals:   len(p.Mesh.Normals) == n && n > 0,
		hasUVs:       len(p.Mesh.UVs) == n && n > 0,
		hasUV2s:      len(p.Mesh.UV2s) == n && n > 0,
		hasTangents:  len(p.Mesh.Tangents) == n && n > 0,
		hasColors:    len(p.Mesh.Colors) == n && n > 0,
		hasLinColors: len(p.Mesh.LinearColors) == n && n > 0,
		hasVtxColors: len(p.VertexColors) == n && n > 0,
		hasSkin:      p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n && n > 0,
		origMap:      make(map[uint32]uint32),
		edgeMap:      make(map[mcutEdgeKey]uint32),
	}
}

func (b *mcutHalfBuilder) AddVertex(v mcutVertex) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, mcutCleanVec3(v.pos))
	if b.hasNormals {
		b.normals = append(b.normals, mcutCleanVec3(v.normal))
	}
	if b.hasUVs {
		b.uvs = append(b.uvs, math3d.Vec2{X: mcutCleanZero(v.uv.X), Y: mcutCleanZero(v.uv.Y)})
	}
	if b.hasUV2s {
		b.uv2s = append(b.uv2s, math3d.Vec2{X: mcutCleanZero(v.uv2.X), Y: mcutCleanZero(v.uv2.Y)})
	}
	if b.hasTangents {
		b.tangents = append(b.tangents, mcutCleanVec4(v.tangent))
	}
	if b.hasColors {
		b.colors = append(b.colors, v.color)
	}
	if b.hasLinColors {
		b.linColors = append(b.linColors, mcutCleanVec4(v.linColor))
	}
	if b.hasVtxColors {
		b.vtxColors = append(b.vtxColors, mcutCleanVec4(v.vtxColor))
	}
	if b.hasSkin {
		b.joints = append(b.joints, v.joints)
		b.weights = append(b.weights, mcutCleanVec4(v.weights))
	}
	return idx
}

func (b *mcutHalfBuilder) addOrigVertex(origIdx uint32, p *scenemodel.Part) uint32 {
	if idx, ok := b.origMap[origIdx]; ok {
		return idx
	}
	v := mcutReadVertex(p, origIdx)
	idx := b.AddVertex(v)
	b.origMap[origIdx] = idx
	return idx
}

func (b *mcutHalfBuilder) addSplitVertex(iA, iB uint32, t float64, p *scenemodel.Part) (uint32, mcutVertex) {
	a, c := iA, iB
	tt := t
	if a > c {
		a, c = c, a
		tt = 1.0 - t
	}
	key := mcutEdgeKey{A: a, B: c}
	if idx, ok := b.edgeMap[key]; ok {
		return idx, b.vertexAt(idx)
	}
	vA := mcutReadVertex(p, a)
	vB := mcutReadVertex(p, c)
	v := mcutLerpVertex(vA, vB, tt, b.hasNormals, b.hasTangents, b.hasSkin)
	idx := b.AddVertex(v)
	b.edgeMap[key] = idx
	return idx, v
}

func (b *mcutHalfBuilder) vertexAt(idx uint32) mcutVertex {
	v := mcutVertex{pos: b.positions[idx]}
	if b.hasNormals {
		v.normal = b.normals[idx]
	}
	if b.hasUVs {
		v.uv = b.uvs[idx]
	}
	if b.hasUV2s {
		v.uv2 = b.uv2s[idx]
	}
	if b.hasTangents {
		v.tangent = b.tangents[idx]
	}
	if b.hasColors {
		v.color = b.colors[idx]
	}
	if b.hasLinColors {
		v.linColor = b.linColors[idx]
	}
	if b.hasVtxColors {
		v.vtxColor = b.vtxColors[idx]
	}
	if b.hasSkin {
		v.joints = b.joints[idx]
		v.weights = b.weights[idx]
	}
	return v
}

func (b *mcutHalfBuilder) AddTri(i0, i1, i2 uint32) {
	if i0 == i1 || i1 == i2 || i2 == i0 {
		return
	}
	b.indices = append(b.indices, i0, i1, i2)
}

func (b *mcutHalfBuilder) Translate(deltaWorld [3]float64, hasWM, hasInvWM bool, wm, invWM math3d.Mat4) {
	if deltaWorld[0] == 0 && deltaWorld[1] == 0 && deltaWorld[2] == 0 {
		return
	}
	for i, pos := range b.positions {
		if hasWM && hasInvWM {
			wp := wm.TransformPoint(pos)
			shifted := math3d.Vec3{
				X: float32(float64(wp.X) + deltaWorld[0]),
				Y: float32(float64(wp.Y) + deltaWorld[1]),
				Z: float32(float64(wp.Z) + deltaWorld[2]),
			}
			b.positions[i] = mcutCleanVec3(invWM.TransformPoint(shifted))
		} else {
			b.positions[i] = math3d.Vec3{
				X: mcutCleanZero(float32(float64(pos.X) + deltaWorld[0])),
				Y: mcutCleanZero(float32(float64(pos.Y) + deltaWorld[1])),
				Z: mcutCleanZero(float32(float64(pos.Z) + deltaWorld[2])),
			}
		}
	}
}

func (b *mcutHalfBuilder) InternalAppendFrom(other *mcutHalfBuilder) {
	if other == nil || len(other.positions) == 0 || len(other.indices) == 0 {
		return
	}
	base := uint32(len(b.positions))
	b.positions = append(b.positions, other.positions...)
	if b.hasNormals {
		b.normals = append(b.normals, other.normals...)
	}
	if b.hasUVs {
		b.uvs = append(b.uvs, other.uvs...)
	}
	if b.hasUV2s {
		b.uv2s = append(b.uv2s, other.uv2s...)
	}
	if b.hasTangents {
		b.tangents = append(b.tangents, other.tangents...)
	}
	if b.hasColors {
		b.colors = append(b.colors, other.colors...)
	}
	if b.hasLinColors {
		b.linColors = append(b.linColors, other.linColors...)
	}
	if b.hasVtxColors {
		b.vtxColors = append(b.vtxColors, other.vtxColors...)
	}
	if b.hasSkin {
		b.joints = append(b.joints, other.joints...)
		b.weights = append(b.weights, other.weights...)
	}
	for _, idx := range other.indices {
		b.indices = append(b.indices, base+idx)
	}
}

func (b *mcutHalfBuilder) applyToPart(p *scenemodel.Part) {
	p.Mesh = render3d.Mesh{
		Positions: b.positions,
		Indices:   b.indices,
	}
	if b.hasNormals {
		p.Mesh.Normals = b.normals
	}
	if b.hasUVs {
		p.Mesh.UVs = b.uvs
	}
	if b.hasUV2s {
		p.Mesh.UV2s = b.uv2s
	}
	if b.hasTangents {
		p.Mesh.Tangents = b.tangents
	}
	if b.hasColors {
		p.Mesh.Colors = b.colors
	}
	if b.hasLinColors {
		p.Mesh.LinearColors = b.linColors
	}
	if b.hasVtxColors {
		p.VertexColors = b.vtxColors
		if b.hasLinColors {
			p.Mesh.LinearColors = b.vtxColors
		}
	} else {
		p.VertexColors = nil
	}
	if b.hasSkin {
		p.Skin = &scenemodel.PartSkin{
			Joints:  b.joints,
			Weights: b.weights,
		}
	} else {
		p.Skin = nil
	}
	p.LODs = nil
}

// CutMeshBuilt slices every mesh in b along the configured plane in place, preserving vertex
// attributes, skinning weights/joints and materials, with optional cross-section capping and gap separation.
func CutMeshBuilt(b *scenemodel.Built, opts MeshCutOptions) (MeshCutReport, error) {
	if b == nil {
		return MeshCutReport{}, errors.New("meshcut: nil built scene")
	}
	normal, err := mcutNormalizeOptions(&opts)
	if err != nil {
		return MeshCutReport{}, err
	}

	rep := MeshCutReport{
		Keep:        opts.Keep,
		Gap:         opts.Gap,
		Cap:         opts.Cap,
		Relative:    opts.Relative,
		PlaneNormal: normal,
	}

	ident := math3d.Mat4Identity()
	var bMin, bMax [3]float64
	hasBounds := false
	minProj := math.Inf(1)
	maxProj := math.Inf(-1)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.InputVertices += len(p.Mesh.Positions)
			rep.InputTriangles += mcutTriCount(&p.Mesh)
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if !mcutIsFiniteVec3(wp) {
					continue
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				mcutIncludeBounds(v, &bMin, &bMax, &hasBounds)
				proj := mcutDot64(v, normal)
				if proj < minProj {
					minProj = proj
				}
				if proj > maxProj {
					maxProj = proj
				}
			}
		}
	}

	if !hasBounds {
		return rep, nil
	}
	rep.BoundsBefore = [2][3]float64{bMin, bMax}

	planeD := opts.Offset
	if opts.Relative {
		planeD = minProj + opts.Offset*(maxProj-minProj)
	}
	rep.PlaneOffset = planeD

	keepPos := opts.Keep == MeshCutKeepPos || opts.Keep == MeshCutKeepBoth
	keepNeg := opts.Keep == MeshCutKeepNeg || opts.Keep == MeshCutKeepBoth

	var afterMin, afterMax [3]float64
	hasAfter := false
	keptDrawables := make([]*scenemodel.Drawable, 0, len(b.Drawables))

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm, invWM math3d.Mat4
		hasWM := false
		hasInvWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM = inv
					hasInvWM = true
				}
			}
		}

		// Local-space plane normal for cap face orientation and planar UV projection.
		localNormal := normal
		if hasWM {
			// Plane dot(M*p, N_w) = d has local normal M^T * N_w.
			tx := float64(wm[0])*normal[0] + float64(wm[1])*normal[1] + float64(wm[2])*normal[2]
			ty := float64(wm[4])*normal[0] + float64(wm[5])*normal[1] + float64(wm[6])*normal[2]
			tz := float64(wm[8])*normal[0] + float64(wm[9])*normal[1] + float64(wm[10])*normal[2]
			if unit, ok := mcutNormalize64([3]float64{tx, ty, tz}); ok {
				localNormal = unit
			}
		}

		posBuilders := make([]*mcutHalfBuilder, len(d.Parts))
		negBuilders := make([]*mcutHalfBuilder, len(d.Parts))
		var posPlaneEdges []mcutBoundaryEdge
		var negPlaneEdges []mcutBoundaryEdge

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			tc := mcutTriCount(&p.Mesh)
			if n == 0 || tc == 0 {
				continue
			}

			pb := mcutNewHalfBuilder(p)
			nb := mcutNewHalfBuilder(p)
			posBuilders[pi] = pb
			negBuilders[pi] = nb

			dists := make([]float64, n)
			signs := make([]int8, n)
			wpos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wpos[i] = v
				dist := mcutDot64(v, normal) - planeD
				dists[i] = dist
				if dist > mcutPlaneEps {
					signs[i] = 1
				} else if dist < -mcutPlaneEps {
					signs[i] = -1
				} else {
					signs[i] = 0
				}
			}

			for t := range tc {
				i0, i1, i2 := mcutTriIndices(&p.Mesh, t)
				if int(i0) >= n || int(i1) >= n || int(i2) >= n {
					continue
				}
				s0, s1, s2 := signs[i0], signs[i1], signs[i2]

				// Coplanar triangle: assign based on face normal direction relative to cutting plane normal.
				if s0 == 0 && s1 == 0 && s2 == 0 {
					fn := mcutCross64(
						mcutSub64(wpos[i1], wpos[i0]),
						mcutSub64(wpos[i2], wpos[i0]),
					)
					if mcutDot64(fn, normal) <= 0 {
						if keepPos {
							v0 := pb.addOrigVertex(i0, p)
							v1 := pb.addOrigVertex(i1, p)
							v2 := pb.addOrigVertex(i2, p)
							pb.AddTri(v0, v1, v2)
							mcutRecordTriPlaneEdges(pb, v0, v1, v2, 0, 0, 0, pi, &posPlaneEdges)
						}
					} else {
						if keepNeg {
							v0 := nb.addOrigVertex(i0, p)
							v1 := nb.addOrigVertex(i1, p)
							v2 := nb.addOrigVertex(i2, p)
							nb.AddTri(v0, v1, v2)
							mcutRecordTriPlaneEdges(nb, v0, v1, v2, 0, 0, 0, pi, &negPlaneEdges)
						}
					}
					continue
				}

				// Entirely on positive side (>= 0).
				if s0 >= 0 && s1 >= 0 && s2 >= 0 {
					if keepPos {
						v0 := pb.addOrigVertex(i0, p)
						v1 := pb.addOrigVertex(i1, p)
						v2 := pb.addOrigVertex(i2, p)
						pb.AddTri(v0, v1, v2)
						mcutRecordTriPlaneEdges(pb, v0, v1, v2, s0, s1, s2, pi, &posPlaneEdges)
					}
					continue
				}

				// Entirely on negative side (<= 0).
				if s0 <= 0 && s1 <= 0 && s2 <= 0 {
					if keepNeg {
						v0 := nb.addOrigVertex(i0, p)
						v1 := nb.addOrigVertex(i1, p)
						v2 := nb.addOrigVertex(i2, p)
						nb.AddTri(v0, v1, v2)
						mcutRecordTriPlaneEdges(nb, v0, v1, v2, s0, s1, s2, pi, &negPlaneEdges)
					}
					continue
				}

				// Triangle strictly straddles the plane.
				rep.TrianglesSplit++
				rep.CutEdges++

				idx := [3]uint32{i0, i1, i2}
				sg := [3]int8{s0, s1, s2}
				ds := [3]float64{dists[i0], dists[i1], dists[i2]}

				// Subcase 1: one vertex lies on the plane (s == 0), other two on opposite sides.
				zeroPos := -1
				for k := range 3 {
					if sg[k] == 0 {
						zeroPos = k
						break
					}
				}
				if zeroPos >= 0 {
					a := zeroPos
					bIdx := (zeroPos + 1) % 3
					cIdx := (zeroPos + 2) % 3
					tSplit := ds[bIdx] / (ds[bIdx] - ds[cIdx])
					if sg[bIdx] > 0 {
						// (a, b, m) -> pos, (a, m, c) -> neg
						if keepPos {
							va := pb.addOrigVertex(idx[a], p)
							vb := pb.addOrigVertex(idx[bIdx], p)
							vm, _ := pb.addSplitVertex(idx[bIdx], idx[cIdx], tSplit, p)
							pb.AddTri(va, vb, vm)
							mcutRecordTriPlaneEdges(pb, va, vb, vm, 0, 1, 0, pi, &posPlaneEdges)
						}
						if keepNeg {
							va := nb.addOrigVertex(idx[a], p)
							vc := nb.addOrigVertex(idx[cIdx], p)
							vm, _ := nb.addSplitVertex(idx[bIdx], idx[cIdx], tSplit, p)
							nb.AddTri(va, vm, vc)
							mcutRecordTriPlaneEdges(nb, va, vm, vc, 0, 0, -1, pi, &negPlaneEdges)
						}
					} else {
						// (a, b, m) -> neg, (a, m, c) -> pos
						if keepNeg {
							va := nb.addOrigVertex(idx[a], p)
							vb := nb.addOrigVertex(idx[bIdx], p)
							vm, _ := nb.addSplitVertex(idx[bIdx], idx[cIdx], tSplit, p)
							nb.AddTri(va, vb, vm)
							mcutRecordTriPlaneEdges(nb, va, vb, vm, 0, -1, 0, pi, &negPlaneEdges)
						}
						if keepPos {
							va := pb.addOrigVertex(idx[a], p)
							vc := pb.addOrigVertex(idx[cIdx], p)
							vm, _ := pb.addSplitVertex(idx[bIdx], idx[cIdx], tSplit, p)
							pb.AddTri(va, vm, vc)
							mcutRecordTriPlaneEdges(pb, va, vm, vc, 0, 0, 1, pi, &posPlaneEdges)
						}
					}
					continue
				}

				// Subcase 2: no vertex on the plane; one lone vertex on its side, two on opposite side.
				lone := 0
				if sg[0] != sg[1] && sg[0] != sg[2] {
					lone = 0
				} else if sg[1] != sg[0] && sg[1] != sg[2] {
					lone = 1
				} else {
					lone = 2
				}
				a := lone
				bIdx := (lone + 1) % 3
				cIdx := (lone + 2) % 3
				tAB := ds[a] / (ds[a] - ds[bIdx])
				tAC := ds[a] / (ds[a] - ds[cIdx])

				if sg[a] > 0 {
					// Lone positive: (a, mAB, mAC) -> pos; quad (mAB, b, c, mAC) -> neg.
					if keepPos {
						va := pb.addOrigVertex(idx[a], p)
						vmAB, _ := pb.addSplitVertex(idx[a], idx[bIdx], tAB, p)
						vmAC, _ := pb.addSplitVertex(idx[a], idx[cIdx], tAC, p)
						pb.AddTri(va, vmAB, vmAC)
						mcutRecordTriPlaneEdges(pb, va, vmAB, vmAC, 1, 0, 0, pi, &posPlaneEdges)
					}
					if keepNeg {
						vb := nb.addOrigVertex(idx[bIdx], p)
						vc := nb.addOrigVertex(idx[cIdx], p)
						vmAB, _ := nb.addSplitVertex(idx[a], idx[bIdx], tAB, p)
						vmAC, _ := nb.addSplitVertex(idx[a], idx[cIdx], tAC, p)
						nb.AddTri(vmAB, vb, vc)
						nb.AddTri(vmAB, vc, vmAC)
						mcutRecordTriPlaneEdges(nb, vmAB, vc, vmAC, 0, -1, 0, pi, &negPlaneEdges)
					}
				} else {
					// Lone negative: (a, mAB, mAC) -> neg; quad (mAB, b, c, mAC) -> pos.
					if keepNeg {
						va := nb.addOrigVertex(idx[a], p)
						vmAB, _ := nb.addSplitVertex(idx[a], idx[bIdx], tAB, p)
						vmAC, _ := nb.addSplitVertex(idx[a], idx[cIdx], tAC, p)
						nb.AddTri(va, vmAB, vmAC)
						mcutRecordTriPlaneEdges(nb, va, vmAB, vmAC, -1, 0, 0, pi, &negPlaneEdges)
					}
					if keepPos {
						vb := pb.addOrigVertex(idx[bIdx], p)
						vc := pb.addOrigVertex(idx[cIdx], p)
						vmAB, _ := pb.addSplitVertex(idx[a], idx[bIdx], tAB, p)
						vmAC, _ := pb.addSplitVertex(idx[a], idx[cIdx], tAC, p)
						pb.AddTri(vmAB, vb, vc)
						pb.AddTri(vmAB, vc, vmAC)
						mcutRecordTriPlaneEdges(pb, vmAB, vc, vmAC, 0, 1, 0, pi, &posPlaneEdges)
					}
				}
			}
		}

		// Close cross-section loops on each kept half.
		if opts.Cap {
			if keepPos && len(posPlaneEdges) > 0 {
				capN := [3]float64{-localNormal[0], -localNormal[1], -localNormal[2]}
				loops, tris := mcutBuildCaps(posPlaneEdges, posBuilders, capN)
				rep.CapLoops += loops
				rep.CapTriangles += tris
			}
			if keepNeg && len(negPlaneEdges) > 0 {
				capN := localNormal
				loops, tris := mcutBuildCaps(negPlaneEdges, negBuilders, capN)
				rep.CapLoops += loops
				rep.CapTriangles += tris
			}
		}

		// Apply gap separation along the world-space plane normal when keeping both halves.
		if opts.Keep == MeshCutKeepBoth && opts.Gap > 0 {
			halfGap := 0.5 * opts.Gap
			posShift := [3]float64{normal[0] * halfGap, normal[1] * halfGap, normal[2] * halfGap}
			negShift := [3]float64{-normal[0] * halfGap, -normal[1] * halfGap, -normal[2] * halfGap}
			for pi := range d.Parts {
				if posBuilders[pi] != nil {
					posBuilders[pi].Translate(posShift, hasWM, hasInvWM, wm, invWM)
				}
				if negBuilders[pi] != nil {
					negBuilders[pi].Translate(negShift, hasWM, hasInvWM, wm, invWM)
				}
			}
		}

		// Assemble surviving parts for this drawable.
		newParts := make([]scenemodel.Part, 0, len(d.Parts))
		for pi := range d.Parts {
			if targets := d.MorphTargets(pi); len(targets) > 0 {
				_ = d.SetMorphTargets(pi, nil)
			}
			p := d.Parts[pi]
			var combined *mcutHalfBuilder
			switch opts.Keep {
			case MeshCutKeepPos:
				combined = posBuilders[pi]
			case MeshCutKeepNeg:
				combined = negBuilders[pi]
			case MeshCutKeepBoth:
				pb := posBuilders[pi]
				nb := negBuilders[pi]
				if pb != nil && len(pb.indices) > 0 {
					combined = pb
					if nb != nil && len(nb.indices) > 0 {
						combined.InternalAppendFrom(nb)
					}
				} else if nb != nil && len(nb.indices) > 0 {
					combined = nb
				}
			}
			if combined == nil || len(combined.positions) == 0 || len(combined.indices) == 0 {
				continue
			}
			combined.applyToPart(&p)
			rep.OutputVertices += len(p.Mesh.Positions)
			rep.OutputTriangles += mcutTriCount(&p.Mesh)
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if mcutIsFiniteVec3(wp) {
					mcutIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
				}
			}
			newParts = append(newParts, p)
		}
		d.Parts = newParts
		if len(d.Parts) > 0 {
			keptDrawables = append(keptDrawables, d)
		}
	}

	b.Drawables = keptDrawables
	if hasAfter {
		rep.BoundsAfter = [2][3]float64{afterMin, afterMax}
	}
	return rep, nil
}

// CutMeshGLB loads inPath, slices it along the configured plane, and writes
// the resulting deterministic GLB atomically to outPath.
func CutMeshGLB(inPath, outPath string, opts MeshCutOptions) (MeshCutReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshCutReport{}, errors.New("meshcut: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshCutReport{}, errors.New("meshcut: output path is required")
	}
	if _, err := mcutNormalizeOptions(&opts); err != nil {
		return MeshCutReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshCutReport{}, fmt.Errorf("meshcut: load %s: %s", inPath, d.Message)
			}
		}
		return MeshCutReport{}, fmt.Errorf("meshcut: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := CutMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshCutReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: mkdir: %w", err)
	}
	if err := mcutWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCutReport{}, fmt.Errorf("meshcut: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mcutRecordTriPlaneEdges(
	b *mcutHalfBuilder,
	v0, v1, v2 uint32,
	s0, s1, s2 int8,
	partIdx int,
	dst *[]mcutBoundaryEdge,
) {
	verts := [3]uint32{v0, v1, v2}
	signs := [3]int8{s0, s1, s2}
	for k := range 3 {
		nk := (k + 1) % 3
		if signs[k] != 0 || signs[nk] != 0 {
			continue
		}
		a := b.vertexAt(verts[k])
		c := b.vertexAt(verts[nk])
		kA := mcutQuantizePos(a.pos)
		kB := mcutQuantizePos(c.pos)
		if kA == kB {
			continue
		}
		*dst = append(*dst, mcutBoundaryEdge{
			keyA:    kA,
			keyB:    kB,
			vA:      a,
			vB:      c,
			partIdx: partIdx,
		})
	}
}

func mcutBuildCaps(edges []mcutBoundaryEdge, builders []*mcutHalfBuilder, capN [3]float64) (int, int) {
	// Cancel opposite directed edges on the cut plane (edges shared by two triangles on the same side).
	counts := make(map[mcutDirEdgeKey]int, len(edges))
	edgeSample := make(map[mcutDirEdgeKey]mcutBoundaryEdge, len(edges))
	for _, e := range edges {
		rev := mcutDirEdgeKey{a: e.keyB, b: e.keyA}
		if counts[rev] > 0 {
			counts[rev]--
			continue
		}
		fwd := mcutDirEdgeKey{a: e.keyA, b: e.keyB}
		counts[fwd]++
		if _, exists := edgeSample[fwd]; !exists {
			edgeSample[fwd] = e
		}
	}

	// Collect surviving open boundary edges in deterministic order.
	surviving := make([]mcutBoundaryEdge, 0)
	for k, c := range counts {
		for range c {
			surviving = append(surviving, edgeSample[k])
		}
	}
	if len(surviving) < 3 {
		return 0, 0
	}
	sort.Slice(surviving, func(i, j int) bool {
		if surviving[i].keyA != surviving[j].keyA {
			return mcutPosKeyLess(surviving[i].keyA, surviving[j].keyA)
		}
		return mcutPosKeyLess(surviving[i].keyB, surviving[j].keyB)
	})

	adj := make(map[mcutPosKey][]int, len(surviving))
	for i, e := range surviving {
		adj[e.keyA] = append(adj[e.keyA], i)
	}
	used := make([]bool, len(surviving))

	// Build orthonormal tangent basis (U, V) on the cap plane with cross(U, V) = capN.
	ref := [3]float64{0, 1, 0}
	if math.Abs(capN[1]) >= 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis, ok := mcutNormalize64(mcutCross64(ref, capN))
	if !ok {
		uAxis = [3]float64{1, 0, 0}
	}
	vAxis := mcutCross64(capN, uAxis)
	capN32 := mcutVec64To32(capN)
	capTan32 := math3d.Vec4{
		X: mcutCleanZero(float32(uAxis[0])),
		Y: mcutCleanZero(float32(uAxis[1])),
		Z: mcutCleanZero(float32(uAxis[2])),
		W: 1,
	}

	capLoops := 0
	capTris := 0

	for startIdx := range surviving {
		if used[startIdx] {
			continue
		}
		var loop []mcutBoundaryEdge
		currIdx := startIdx
		startKey := surviving[startIdx].keyA
		closed := false

		for {
			used[currIdx] = true
			e := surviving[currIdx]
			loop = append(loop, e)
			if e.keyB == startKey {
				closed = true
				break
			}
			nextIdx := -1
			for _, cand := range adj[e.keyB] {
				if !used[cand] {
					nextIdx = cand
					break
				}
			}
			if nextIdx < 0 {
				break
			}
			currIdx = nextIdx
		}

		if !closed || len(loop) < 3 {
			continue
		}

		targetPart := loop[0].partIdx
		if targetPart < 0 || targetPart >= len(builders) || builders[targetPart] == nil {
			continue
		}
		tb := builders[targetPart]

		k := len(loop)
		uv2d := make([][2]float64, k)
		minU, maxU := math.Inf(1), math.Inf(-1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		var cx, cy, cz float64
		var avgLin, avgVtx [4]float64
		var avgCol [4]float64

		for i, e := range loop {
			p := e.vA.pos
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			cx += px
			cy += py
			cz += pz

			u := px*uAxis[0] + py*uAxis[1] + pz*uAxis[2]
			v := px*vAxis[0] + py*vAxis[1] + pz*vAxis[2]
			uv2d[i] = [2]float64{u, v}
			minU = min(minU, u)
			maxU = max(maxU, u)
			minV = min(minV, v)
			maxV = max(maxV, v)

			avgLin[0] += float64(e.vA.linColor.X)
			avgLin[1] += float64(e.vA.linColor.Y)
			avgLin[2] += float64(e.vA.linColor.Z)
			avgLin[3] += float64(e.vA.linColor.W)
			avgVtx[0] += float64(e.vA.vtxColor.X)
			avgVtx[1] += float64(e.vA.vtxColor.Y)
			avgVtx[2] += float64(e.vA.vtxColor.Z)
			avgVtx[3] += float64(e.vA.vtxColor.W)
			c := uint32(e.vA.color)
			avgCol[0] += float64((c >> 24) & 0xff)
			avgCol[1] += float64((c >> 16) & 0xff)
			avgCol[2] += float64((c >> 8) & 0xff)
			avgCol[3] += float64(c & 0xff)
		}

		// Compute signed 2D area in the (U, V) plane to guarantee outward cap winding.
		area2 := 0.0
		for i := range k {
			ni := (i + 1) % k
			area2 += uv2d[i][0]*uv2d[ni][1] - uv2d[ni][0]*uv2d[i][1]
		}
		if math.Abs(area2) <= 1e-12 {
			continue
		}

		invK := 1.0 / float64(k)
		cx *= invK
		cy *= invK
		cz *= invK
		cu := cx*uAxis[0] + cy*uAxis[1] + cz*uAxis[2]
		cv := cx*vAxis[0] + cy*vAxis[1] + cz*vAxis[2]

		span := max(maxU-minU, maxV-minV)
		projectUV := func(u, v float64) math3d.Vec2 {
			if span <= 1e-9 {
				return math3d.Vec2{X: 0.5, Y: 0.5}
			}
			return math3d.Vec2{
				X: mcutCleanZero(float32((u - minU) / span)),
				Y: mcutCleanZero(float32((v - minV) / span)),
			}
		}

		cUV := projectUV(cu, cv)
		cVert := mcutVertex{
			pos:      mcutVec64To32([3]float64{cx, cy, cz}),
			normal:   capN32,
			uv:       cUV,
			uv2:      cUV,
			tangent:  capTan32,
			color:    mcutPackColorBytes(avgCol[0]*invK, avgCol[1]*invK, avgCol[2]*invK, avgCol[3]*invK),
			linColor: math3d.Vec4{X: float32(avgLin[0] * invK), Y: float32(avgLin[1] * invK), Z: float32(avgLin[2] * invK), W: float32(avgLin[3] * invK)},
			vtxColor: math3d.Vec4{X: float32(avgVtx[0] * invK), Y: float32(avgVtx[1] * invK), Z: float32(avgVtx[2] * invK), W: float32(avgVtx[3] * invK)},
		}
		if tb.hasSkin {
			cVert.joints, cVert.weights = mcutAverageLoopSkin(loop)
		}
		cIdx := tb.AddVertex(cVert)

		ringIdx := make([]uint32, k)
		for i, e := range loop {
			rUV := projectUV(uv2d[i][0], uv2d[i][1])
			rv := e.vA
			rv.normal = capN32
			rv.uv = rUV
			rv.uv2 = rUV
			rv.tangent = capTan32
			ringIdx[i] = tb.AddVertex(rv)
		}

		reverse := area2 < 0
		for i := range k {
			ni := (i + 1) % k
			if reverse {
				tb.AddTri(cIdx, ringIdx[ni], ringIdx[i])
			} else {
				tb.AddTri(cIdx, ringIdx[i], ringIdx[ni])
			}
			capTris++
		}
		capLoops++
	}

	return capLoops, capTris
}

func mcutReadVertex(p *scenemodel.Part, idx uint32) mcutVertex {
	n := len(p.Mesh.Positions)
	i := int(idx)
	v := mcutVertex{
		pos: p.Mesh.Positions[i],
	}
	if len(p.Mesh.Normals) == n {
		v.normal = p.Mesh.Normals[i]
	}
	if len(p.Mesh.UVs) == n {
		v.uv = p.Mesh.UVs[i]
	}
	if len(p.Mesh.UV2s) == n {
		v.uv2 = p.Mesh.UV2s[i]
	}
	if len(p.Mesh.Tangents) == n {
		v.tangent = p.Mesh.Tangents[i]
	}
	if len(p.Mesh.Colors) == n {
		v.color = p.Mesh.Colors[i]
	}
	if len(p.Mesh.LinearColors) == n {
		v.linColor = p.Mesh.LinearColors[i]
	}
	if len(p.VertexColors) == n {
		v.vtxColor = p.VertexColors[i]
	}
	if p.Skin != nil && len(p.Skin.Joints) == n && len(p.Skin.Weights) == n {
		v.joints = p.Skin.Joints[i]
		v.weights = p.Skin.Weights[i]
	}
	return v
}

func mcutLerpVertex(a, b mcutVertex, t float64, hasNormals, hasTangents, hasSkin bool) mcutVertex {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	u := 1.0 - t
	out := mcutVertex{
		pos: math3d.Vec3{
			X: mcutCleanZero(float32(u*float64(a.pos.X) + t*float64(b.pos.X))),
			Y: mcutCleanZero(float32(u*float64(a.pos.Y) + t*float64(b.pos.Y))),
			Z: mcutCleanZero(float32(u*float64(a.pos.Z) + t*float64(b.pos.Z))),
		},
		uv: math3d.Vec2{
			X: mcutCleanZero(float32(u*float64(a.uv.X) + t*float64(b.uv.X))),
			Y: mcutCleanZero(float32(u*float64(a.uv.Y) + t*float64(b.uv.Y))),
		},
		uv2: math3d.Vec2{
			X: mcutCleanZero(float32(u*float64(a.uv2.X) + t*float64(b.uv2.X))),
			Y: mcutCleanZero(float32(u*float64(a.uv2.Y) + t*float64(b.uv2.Y))),
		},
		linColor: mcutLerpVec4(a.linColor, b.linColor, t),
		vtxColor: mcutLerpVec4(a.vtxColor, b.vtxColor, t),
		color:    mcutLerpColor(a.color, b.color, t),
	}
	if hasNormals {
		nv := [3]float64{
			u*float64(a.normal.X) + t*float64(b.normal.X),
			u*float64(a.normal.Y) + t*float64(b.normal.Y),
			u*float64(a.normal.Z) + t*float64(b.normal.Z),
		}
		if unit, ok := mcutNormalize64(nv); ok {
			out.normal = mcutVec64To32(unit)
		} else {
			out.normal = a.normal
		}
	}
	if hasTangents {
		tv := [3]float64{
			u*float64(a.tangent.X) + t*float64(b.tangent.X),
			u*float64(a.tangent.Y) + t*float64(b.tangent.Y),
			u*float64(a.tangent.Z) + t*float64(b.tangent.Z),
		}
		w := a.tangent.W
		if w == 0 {
			w = 1
		}
		if unit, ok := mcutNormalize64(tv); ok {
			out.tangent = math3d.Vec4{
				X: mcutCleanZero(float32(unit[0])),
				Y: mcutCleanZero(float32(unit[1])),
				Z: mcutCleanZero(float32(unit[2])),
				W: mcutCleanZero(w),
			}
		} else {
			out.tangent = a.tangent
		}
	}
	if hasSkin {
		out.joints, out.weights = mcutLerpSkin(a.joints, a.weights, b.joints, b.weights, t)
	}
	return out
}

type mcutJointWeight struct {
	joint  uint16
	weight float64
}

func mcutMergeTop4Skin(acc map[uint16]float64) ([4]uint16, math3d.Vec4) {
	items := make([]mcutJointWeight, 0, len(acc))
	for j, w := range acc {
		if w > 0 {
			items = append(items, mcutJointWeight{joint: j, weight: w})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].weight != items[j].weight {
			return items[i].weight > items[j].weight
		}
		return items[i].joint < items[j].joint
	})
	if len(items) > 4 {
		items = items[:4]
	}
	var sum float64
	for _, it := range items {
		sum += it.weight
	}
	var joints [4]uint16
	var ws [4]float32
	if sum > 0 {
		for i, it := range items {
			joints[i] = it.joint
			ws[i] = mcutCleanZero(float32(it.weight / sum))
		}
	}
	return joints, math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
}

func mcutLerpSkin(jA [4]uint16, wA math3d.Vec4, jB [4]uint16, wB math3d.Vec4, t float64) ([4]uint16, math3d.Vec4) {
	u := 1.0 - t
	acc := make(map[uint16]float64, 8)
	wsA := [4]float32{wA.X, wA.Y, wA.Z, wA.W}
	wsB := [4]float32{wB.X, wB.Y, wB.Z, wB.W}
	for k := range 4 {
		if wsA[k] > 0 {
			acc[jA[k]] += u * float64(wsA[k])
		}
		if wsB[k] > 0 {
			acc[jB[k]] += t * float64(wsB[k])
		}
	}
	return mcutMergeTop4Skin(acc)
}

func mcutAverageLoopSkin(loop []mcutBoundaryEdge) ([4]uint16, math3d.Vec4) {
	acc := make(map[uint16]float64, 8)
	for _, e := range loop {
		ws := [4]float32{e.vA.weights.X, e.vA.weights.Y, e.vA.weights.Z, e.vA.weights.W}
		for k := range 4 {
			if ws[k] > 0 {
				acc[e.vA.joints[k]] += float64(ws[k])
			}
		}
	}
	return mcutMergeTop4Skin(acc)
}

func mcutLerpVec4(a, b math3d.Vec4, t float64) math3d.Vec4 {
	u := 1.0 - t
	return math3d.Vec4{
		X: mcutCleanZero(float32(u*float64(a.X) + t*float64(b.X))),
		Y: mcutCleanZero(float32(u*float64(a.Y) + t*float64(b.Y))),
		Z: mcutCleanZero(float32(u*float64(a.Z) + t*float64(b.Z))),
		W: mcutCleanZero(float32(u*float64(a.W) + t*float64(b.W))),
	}
}

func mcutLerpColor(a, b core.Color, t float64) core.Color {
	u := 1.0 - t
	ca, cb := uint32(a), uint32(b)
	c0 := u*float64((ca>>24)&0xff) + t*float64((cb>>24)&0xff)
	c1 := u*float64((ca>>16)&0xff) + t*float64((cb>>16)&0xff)
	c2 := u*float64((ca>>8)&0xff) + t*float64((cb>>8)&0xff)
	c3 := u*float64(ca&0xff) + t*float64(cb&0xff)
	return mcutPackColorBytes(c0, c1, c2, c3)
}

func mcutPackColorBytes(c0, c1, c2, c3 float64) core.Color {
	clamp := func(v float64) uint32 {
		r := math.Round(v)
		if r < 0 {
			return 0
		}
		if r > 255 {
			return 255
		}
		return uint32(r)
	}
	return core.Color((clamp(c0) << 24) | (clamp(c1) << 16) | (clamp(c2) << 8) | clamp(c3))
}

func mcutQuantizePos(p math3d.Vec3) mcutPosKey {
	return mcutPosKey{
		X: int64(math.Round(float64(p.X) * mcutPosInvTol)),
		Y: int64(math.Round(float64(p.Y) * mcutPosInvTol)),
		Z: int64(math.Round(float64(p.Z) * mcutPosInvTol)),
	}
}

func mcutPosKeyLess(a, b mcutPosKey) bool {
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Z < b.Z
}

func mcutTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	if len(m.Positions) >= 3 {
		return len(m.Positions) / 3
	}
	return 0
}

func mcutTriIndices(m *render3d.Mesh, t int) (uint32, uint32, uint32) {
	if len(m.Indices) > 0 {
		return m.Indices[3*t], m.Indices[3*t+1], m.Indices[3*t+2]
	}
	base := uint32(3 * t)
	return base, base + 1, base + 2
}

func mcutIsFiniteVec3(v math3d.Vec3) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsInf(float64(v.X), 0) &&
		!math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.Y), 0) &&
		!math.IsNaN(float64(v.Z)) && !math.IsInf(float64(v.Z), 0)
}

func mcutCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mcutCleanVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: mcutCleanZero(v.X), Y: mcutCleanZero(v.Y), Z: mcutCleanZero(v.Z)}
}

func mcutCleanVec4(v math3d.Vec4) math3d.Vec4 {
	return math3d.Vec4{X: mcutCleanZero(v.X), Y: mcutCleanZero(v.Y), Z: mcutCleanZero(v.Z), W: mcutCleanZero(v.W)}
}

func mcutVec64To32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: mcutCleanZero(float32(v[0])),
		Y: mcutCleanZero(float32(v[1])),
		Z: mcutCleanZero(float32(v[2])),
	}
}

func mcutDot64(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mcutSub64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcutCross64(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcutNormalize64(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mcutMinLen {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

func mcutIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}

func mcutWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshcut-*.tmp")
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
