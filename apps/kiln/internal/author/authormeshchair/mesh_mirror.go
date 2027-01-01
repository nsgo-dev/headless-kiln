package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMirrorWeldEpsilon is the default centerline seam weld distance in metres.
	DefaultMirrorWeldEpsilon = 1e-4
	// DefaultMirrorAuditTolerance is the default symmetry audit vertex pairing tolerance in metres.
	DefaultMirrorAuditTolerance = 1e-3

	mirrorPlaneSnapEps = 1e-7
)

// MirrorAxis selects the symmetry plane normal axis.
type MirrorAxis string

const (
	MirrorAxisX MirrorAxis = "x"
	MirrorAxisY MirrorAxis = "y"
	MirrorAxisZ MirrorAxis = "z"
)

// ParseMirrorAxis validates a symmetry axis string (x, y or z).
func ParseMirrorAxis(s string) (MirrorAxis, error) {
	switch MirrorAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", MirrorAxisX:
		return MirrorAxisX, nil
	case MirrorAxisY:
		return MirrorAxisY, nil
	case MirrorAxisZ:
		return MirrorAxisZ, nil
	default:
		return "", fmt.Errorf("unknown axis %q (want x, y or z)", s)
	}
}

// ParseMirrorAxes validates one symmetry axis or several written together, such as xz, each named once, in the order to mirror across them.
func ParseMirrorAxes(s string) ([]MirrorAxis, error) {
	raw := strings.ToLower(strings.TrimSpace(s))
	if len(raw) <= 1 {
		axis, err := ParseMirrorAxis(raw)
		if err != nil {
			return nil, err
		}
		return []MirrorAxis{axis}, nil
	}
	axes := make([]MirrorAxis, 0, len(raw))
	for _, c := range raw {
		axis := MirrorAxis(string(c))
		if axis != MirrorAxisX && axis != MirrorAxisY && axis != MirrorAxisZ {
			return nil, fmt.Errorf("unknown axis %q in %q (want x, y or z, or several such as xz)", string(c), s)
		}
		if slices.Contains(axes, axis) {
			return nil, fmt.Errorf("axis %q named twice in %q", string(c), s)
		}
		axes = append(axes, axis)
	}
	return axes, nil
}

func MirrorAxisIndex(a MirrorAxis) int {
	switch a {
	case MirrorAxisY:
		return 1
	case MirrorAxisZ:
		return 2
	default:
		return 0
	}
}

// MirrorSide selects which half of the symmetry plane is kept when bisecting or mirroring.
type MirrorSide string

const (
	MirrorSidePositive MirrorSide = "+"
	MirrorSideNegative MirrorSide = "-"
)

// ParseMirrorSide validates a kept-side selector (+ or -).
func ParseMirrorSide(s string) (MirrorSide, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "+":
		return MirrorSidePositive, nil
	case "-":
		return MirrorSideNegative, nil
	default:
		return "", fmt.Errorf("unknown side %q (want + or -)", s)
	}
}

// MirrorOptions configures MirrorMesh and MirrorBuilt.
type MirrorOptions struct {
	Axis        MirrorAxis
	Side        MirrorSide
	PlaneOffset float64
	Bisect      bool
	WeldEpsilon float64
	FlipU       bool
	UVOffsetU   float64
	// Bones selects whether the mirrored copy of a skinned part binds to the opposite-side joints; the zero value rebinds copies mirrored across X.
	Bones MirrorBones
	// Axes, when set, mirrors across each axis in turn, every pass copying the copies of the passes before it, instead of across Axis alone.
	Axes []MirrorAxis
	// FlipV flips the mirrored copy's UV.v as 1 - v.
	FlipV bool
	// RecomputeNormals recomputes smooth area-weighted normals after mirroring, shared by every vertex at one position so they stay smooth across an unwelded seam.
	RecomputeNormals bool
	// RecalcTangents recomputes glTF tangents after mirroring.
	RecalcTangents bool
	// World mirrors across the plane in world space, through each part's node transform, instead of in the part's own space.
	World bool
}

// AxisList returns the axes to mirror across in turn: Axes when set, otherwise Axis alone.
func (o *MirrorOptions) AxisList() []MirrorAxis {
	if len(o.Axes) > 0 {
		return o.Axes
	}
	return []MirrorAxis{o.Axis}
}

func (o *MirrorOptions) Normalize() error {
	axis, err := ParseMirrorAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("mirror: %w", err)
	}
	o.Axis = axis
	for i, a := range o.Axes {
		if o.Axes[i], err = ParseMirrorAxis(string(a)); err != nil {
			return fmt.Errorf("mirror: %w", err)
		}
		if slices.Contains(o.Axes[:i], o.Axes[i]) {
			return fmt.Errorf("mirror: axis %q named twice", a)
		}
	}

	side, err := ParseMirrorSide(string(o.Side))
	if err != nil {
		return fmt.Errorf("mirror: %w", err)
	}
	o.Side = side

	if math.IsNaN(o.PlaneOffset) || math.IsInf(o.PlaneOffset, 0) {
		return fmt.Errorf("mirror: invalid plane-offset %v", o.PlaneOffset)
	}
	if math.IsNaN(o.WeldEpsilon) || math.IsInf(o.WeldEpsilon, 0) {
		return fmt.Errorf("mirror: invalid weld-eps %v", o.WeldEpsilon)
	}
	if math.IsNaN(o.UVOffsetU) || math.IsInf(o.UVOffsetU, 0) {
		return fmt.Errorf("mirror: invalid uv-offset-u %v", o.UVOffsetU)
	}
	return nil
}

// MirrorReport summarizes before/after mesh topology and mirror/bisect counts.
type MirrorReport struct {
	Parts              int         `json:"parts"`
	Axis               MirrorAxis  `json:"axis"`
	Side               MirrorSide  `json:"side"`
	PlaneOffset        float64     `json:"planeOffset"`
	Bisect             bool        `json:"bisect"`
	WeldEpsilon        float64     `json:"weldEpsilon"`
	FlipU              bool        `json:"flipU"`
	UVOffsetU          float64     `json:"uvOffsetU"`
	FlipV              bool        `json:"flipV,omitempty"`
	RecomputeNormals   bool        `json:"recomputeNormals,omitempty"`
	RecalcTangents     bool        `json:"recalcTangents,omitempty"`
	World              bool        `json:"world,omitempty"`
	Before             SeamMetrics `json:"before"`
	After              SeamMetrics `json:"after"`
	ClippedTriangles   int         `json:"clippedTriangles"`
	DiscardedTriangles int         `json:"discardedTriangles"`
	MirroredTriangles  int         `json:"mirroredTriangles"`
	WeldedVertices     int         `json:"weldedVertices"`
	MirrorBonesReport
}

// SymmetryAuditOptions configures AuditMeshSymmetry and AuditBuiltSymmetry.
type SymmetryAuditOptions struct {
	Axis        MirrorAxis
	PlaneOffset float64
	Tolerance   float64
}

func (o *SymmetryAuditOptions) Normalize() error {
	axis, err := ParseMirrorAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("mirror audit: %w", err)
	}
	o.Axis = axis

	if math.IsNaN(o.PlaneOffset) || math.IsInf(o.PlaneOffset, 0) {
		return fmt.Errorf("mirror audit: invalid plane-offset %v", o.PlaneOffset)
	}
	if math.IsNaN(o.Tolerance) || math.IsInf(o.Tolerance, 0) || o.Tolerance < 0 {
		return fmt.Errorf("mirror audit: tolerance must be >= 0, got %v", o.Tolerance)
	}
	return nil
}

// SymmetryAuditReport measures bilateral vertex symmetry across a plane.
type SymmetryAuditReport struct {
	Parts                  int        `json:"parts"`
	Axis                   MirrorAxis `json:"axis"`
	PlaneOffset            float64    `json:"planeOffset"`
	Tolerance              float64    `json:"tolerance"`
	TotalVertices          int        `json:"totalVertices"`
	MatchedVertices        int        `json:"matchedVertices"`
	UnmatchedVertices      int        `json:"unmatchedVertices"`
	SymmetricVertexPercent float64    `json:"symmetricVertexPercent"`
	MaxAsymmetry           float64    `json:"maxAsymmetry"`
	MeanAsymmetry          float64    `json:"meanAsymmetry"`
	Passed                 bool       `json:"passed"`
}

func (sm *SeamMesh) InternalAppendMirroredVertex(src uint32, mirroredPos math3d.Vec3, axisIdx int, hasUV bool, mirroredUV math3d.Vec2, flipU bool) uint32 {
	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, mirroredPos)
	if len(sm.Normals) > 0 {
		sm.Normals = append(sm.Normals, negateVec3Axis(sm.Normals[src], axisIdx))
	}
	if len(sm.Uvs) > 0 {
		if hasUV {
			sm.Uvs = append(sm.Uvs, mirroredUV)
		} else {
			sm.Uvs = append(sm.Uvs, sm.Uvs[src])
		}
	}
	if len(sm.Uv2s) > 0 {
		sm.Uv2s = append(sm.Uv2s, sm.Uv2s[src])
	}
	if len(sm.Colors) > 0 {
		sm.Colors = append(sm.Colors, sm.Colors[src])
	}
	if len(sm.LinearColors) > 0 {
		sm.LinearColors = append(sm.LinearColors, sm.LinearColors[src])
	}
	if len(sm.Tangents) > 0 {
		t := negateVec4Axis(sm.Tangents[src], axisIdx)
		// 3D reflection reverses handedness unless UV.u reflection cancels it.
		if !flipU {
			t.W = -t.W
		}
		sm.Tangents = append(sm.Tangents, t)
	}
	if len(sm.VertexColors) > 0 {
		sm.VertexColors = append(sm.VertexColors, sm.VertexColors[src])
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, sm.Parts[src])
	}
	if sm.Skin != nil {
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[src])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[src])
	}
	return out
}

func (sm *SeamMesh) appendInterpolatedVertex(a, b uint32, t float64, axisIdx int, planeOffset float64) uint32 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	u := 1.0 - t

	pa, pb := sm.Positions[a], sm.Positions[b]
	pos := math3d.Vec3{
		X: float32(u*float64(pa.X) + t*float64(pb.X)),
		Y: float32(u*float64(pa.Y) + t*float64(pb.Y)),
		Z: float32(u*float64(pa.Z) + t*float64(pb.Z)),
	}
	pos = SetVec3Axis(pos, axisIdx, float32(planeOffset))

	out := uint32(len(sm.Positions))
	sm.Positions = append(sm.Positions, pos)

	if len(sm.Normals) > 0 {
		na, nb := sm.Normals[a], sm.Normals[b]
		nx := u*float64(na.X) + t*float64(nb.X)
		ny := u*float64(na.Y) + t*float64(nb.Y)
		nz := u*float64(na.Z) + t*float64(nb.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.Normals = append(sm.Normals, math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)})
		} else {
			sm.Normals = append(sm.Normals, na)
		}
	}
	if len(sm.Uvs) > 0 {
		ua, ub := sm.Uvs[a], sm.Uvs[b]
		sm.Uvs = append(sm.Uvs, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.Uv2s) > 0 {
		ua, ub := sm.Uv2s[a], sm.Uv2s[b]
		sm.Uv2s = append(sm.Uv2s, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.Colors) > 0 {
		ca, cb := uint32(sm.Colors[a]), uint32(sm.Colors[b])
		r := math.Round(u*float64((ca>>24)&0xff) + t*float64((cb>>24)&0xff))
		g := math.Round(u*float64((ca>>16)&0xff) + t*float64((cb>>16)&0xff))
		bl := math.Round(u*float64((ca>>8)&0xff) + t*float64((cb>>8)&0xff))
		al := math.Round(u*float64(ca&0xff) + t*float64(cb&0xff))
		packed := (uint32(r) << 24) | (uint32(g) << 16) | (uint32(bl) << 8) | uint32(al)
		sm.Colors = append(sm.Colors, core.Color(packed))
	}
	if len(sm.LinearColors) > 0 {
		ca, cb := sm.LinearColors[a], sm.LinearColors[b]
		sm.LinearColors = append(sm.LinearColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if len(sm.Tangents) > 0 {
		ta, tb := sm.Tangents[a], sm.Tangents[b]
		tx := u*float64(ta.X) + t*float64(tb.X)
		ty := u*float64(ta.Y) + t*float64(tb.Y)
		tz := u*float64(ta.Z) + t*float64(tb.Z)
		sign := ta.W
		if sign == 0 {
			sign = 1
		}
		if l := math.Sqrt(tx*tx + ty*ty + tz*tz); l > 1e-12 {
			sm.Tangents = append(sm.Tangents, math3d.Vec4{X: float32(tx / l), Y: float32(ty / l), Z: float32(tz / l), W: sign})
		} else {
			sm.Tangents = append(sm.Tangents, ta)
		}
	}
	if len(sm.VertexColors) > 0 {
		ca, cb := sm.VertexColors[a], sm.VertexColors[b]
		sm.VertexColors = append(sm.VertexColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if len(sm.Parts) > 0 {
		sm.Parts = append(sm.Parts, sm.Parts[a])
	}
	if sm.Skin != nil {
		pick := a
		if t >= 0.5 {
			pick = b
		}
		sm.Skin.Joints = append(sm.Skin.Joints, sm.Skin.Joints[pick])
		sm.Skin.Weights = append(sm.Skin.Weights, sm.Skin.Weights[pick])
	}
	return out
}

// bisectSeamMesh clips all triangles to the kept half-space sideSign*(coord - planeOffset) >= 0,
// splitting crossing triangles with interpolated attributes and discarding opposite/coplanar interior faces.
func BisectSeamMesh(sm *SeamMesh, axisIdx int, planeOffset, sideSign float64) (clipped, discarded int) {
	origN := len(sm.Positions)
	if origN == 0 || len(sm.Tris) == 0 {
		return 0, 0
	}

	signed := make([]float64, origN)
	cls := make([]int8, origN)
	for i, p := range sm.Positions {
		s := sideSign * (Vec3Axis64(p, axisIdx) - planeOffset)
		signed[i] = s
		switch {
		case s > mirrorPlaneSnapEps:
			cls[i] = 1
		case s < -mirrorPlaneSnapEps:
			cls[i] = -1
		default:
			cls[i] = 0
			sm.Positions[i] = SetVec3Axis(p, axisIdx, float32(planeOffset))
		}
	}

	of := meshfaces.Of(sm.Faces, len(sm.Tris))
	diagonals := meshfaces.Diagonals(sm.Positions, sm.Tris, sm.Faces)
	onDiagonal := make(map[uint32]bool)
	edgeCut := make(map[[2]uint32]uint32)
	cutEdge := func(a, b uint32) uint32 {
		key := U32EdgeKey(a, b)
		if idx, ok := edgeCut[key]; ok {
			return idx
		}
		sa, sb := signed[a], signed[b]
		t := 0.5
		if denom := sa - sb; math.Abs(denom) > 1e-18 {
			t = sa / denom
		}
		idx := sm.appendInterpolatedVertex(a, b, t, axisIdx, planeOffset)
		edgeCut[key] = idx
		if diagonals[key] {
			onDiagonal[idx] = true
		}
		return idx
	}

	kept := make([][3]uint32, 0, len(sm.Tris))
	var cuts []meshfaces.Cut
	cut := func(ti int) {
		for _, t := range kept[len(cuts):] {
			cuts = append(cuts, meshfaces.Cut{Tri: t, Face: of[ti], Piece: ti})
		}
	}
	for ti, tri := range sm.Tris {
		if of != nil && ti > 0 {
			cut(ti - 1)
		}
		v0, v1, v2 := tri[0], tri[1], tri[2]
		if int(v0) >= origN || int(v1) >= origN || int(v2) >= origN {
			discarded++
			continue
		}
		c0, c1, c2 := cls[v0], cls[v1], cls[v2]
		nIn, nOut := 0, 0
		for _, c := range [3]int8{c0, c1, c2} {
			if c > 0 {
				nIn++
			} else if c < 0 {
				nOut++
			}
		}

		if nIn == 0 {
			// Entirely on the discarded side or flat on the symmetry plane.
			discarded++
			continue
		}
		if nOut == 0 {
			// Entirely on the kept side (possibly touching the plane).
			kept = append(kept, tri)
			continue
		}

		// Triangle crosses the plane; rotate cyclically to preserve winding.
		clipped++
		switch {
		case nIn == 1 && nOut == 1:
			// 1 IN, 1 ON, 1 OUT: rotate so v0 is IN.
			if c1 > 0 {
				v0, v1, v2 = v1, v2, v0
				c0, c1, c2 = c1, c2, c0
			} else if c2 > 0 {
				v0, v1, v2 = v2, v0, v1
				c0, c1, c2 = c2, c0, c1
			}
			if c1 == 0 {
				p20 := cutEdge(v2, v0)
				kept = append(kept, [3]uint32{v0, v1, p20})
			} else {
				p01 := cutEdge(v0, v1)
				kept = append(kept, [3]uint32{v0, p01, v2})
			}

		case nIn == 1 && nOut == 2:
			// 1 IN, 2 OUT: rotate so v0 is IN.
			if c1 > 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c2 > 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p01 := cutEdge(v0, v1)
			p02 := cutEdge(v0, v2)
			kept = append(kept, [3]uint32{v0, p01, p02})

		case nIn == 2 && nOut == 1:
			// 2 IN, 1 OUT: rotate so v0 is OUT.
			if c1 < 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c2 < 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p01 := cutEdge(v0, v1)
			p02 := cutEdge(v0, v2)
			kept = append(kept, [3]uint32{p01, v1, v2}, [3]uint32{p01, v2, p02})
		}
	}

	sm.Tris = kept
	if of != nil {
		cut(len(of) - 1)
		sm.Tris, sm.Faces, _ = meshfaces.Rejoin(cuts, sm.Positions, func(v uint32) bool { return onDiagonal[v] })
	}
	CompactLooseVertices(sm)
	return clipped, discarded
}

func CompactLooseVertices(sm *SeamMesh) {
	n := len(sm.Positions)
	if n == 0 {
		return
	}
	used := make([]bool, n)
	for _, t := range sm.Tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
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
	sm.RemapVertices(keepOrder)
	for i, t := range sm.Tris {
		sm.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
}

// weldCenterlineVertices merges duplicate vertices that lie on the symmetry plane within eps while preserving UV seams.
func WeldCenterlineVertices(sm *SeamMesh, axisIdx int, planeOffset, eps float64) int {
	n := len(sm.Positions)
	if n == 0 {
		return 0
	}
	epsSq := eps * eps
	uvEpsSq := SeamUVMatchEpsilon * SeamUVMatchEpsilon
	hasUV := len(sm.Uvs) == n
	hasUV2 := len(sm.Uv2s) == n

	cellOf := func(p math3d.Vec3) [3]int64 {
		if eps <= 0 {
			return [3]int64{CanonFloat32Bits(p.X), CanonFloat32Bits(p.Y), CanonFloat32Bits(p.Z)}
		}
		return [3]int64{
			int64(math.Floor(float64(p.X) / eps)),
			int64(math.Floor(float64(p.Y) / eps)),
			int64(math.Floor(float64(p.Z) / eps)),
		}
	}

	grid := make(map[[3]int64][]uint32)
	remap := make([]uint32, n)
	keepOrder := make([]uint32, 0, n)
	welded := 0

	for i := range n {
		p := sm.Positions[i]
		if math.Abs(Vec3Axis64(p, axisIdx)-planeOffset) > eps {
			outIdx := uint32(len(keepOrder))
			remap[i] = outIdx
			keepOrder = append(keepOrder, uint32(i))
			continue
		}

		c := cellOf(p)
		best := -1
		if eps <= 0 {
			for _, outIdx := range grid[c] {
				srcIdx := keepOrder[outIdx]
				if hasUV && Vec2DistSq64(sm.Uvs[srcIdx], sm.Uvs[i]) > uvEpsSq {
					continue
				}
				if hasUV2 && Vec2DistSq64(sm.Uv2s[srcIdx], sm.Uv2s[i]) > uvEpsSq {
					continue
				}
				if best < 0 || int(outIdx) < best {
					best = int(outIdx)
				}
			}
		} else {
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						for _, outIdx := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
							if best >= 0 && int(outIdx) >= best {
								continue
							}
							srcIdx := keepOrder[outIdx]
							if Vec3DistSq64(sm.Positions[srcIdx], p) > epsSq {
								continue
							}
							if hasUV && Vec2DistSq64(sm.Uvs[srcIdx], sm.Uvs[i]) > uvEpsSq {
								continue
							}
							if hasUV2 && Vec2DistSq64(sm.Uv2s[srcIdx], sm.Uv2s[i]) > uvEpsSq {
								continue
							}
							best = int(outIdx)
						}
					}
				}
			}
		}

		if best >= 0 {
			remap[i] = uint32(best)
			welded++
			continue
		}
		outIdx := uint32(len(keepOrder))
		remap[i] = outIdx
		keepOrder = append(keepOrder, uint32(i))
		grid[c] = append(grid[c], outIdx)
	}

	if welded == 0 {
		return 0
	}

	sm.RemapVertices(keepOrder)
	keptTris := make([][3]uint32, 0, len(sm.Tris))
	picked := make([]int, 0, len(sm.Tris))
	for ti, t := range sm.Tris {
		a, b, c := remap[t[0]], remap[t[1]], remap[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		keptTris = append(keptTris, [3]uint32{a, b, c})
		picked = append(picked, ti)
	}
	sm.Tris, sm.Faces = keptTris, meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
	return welded
}

// AuditMeshSymmetry measures bilateral symmetry of a single render3d.Mesh across the configured plane.
func AuditMeshSymmetry(m render3d.Mesh, opts SymmetryAuditOptions) (SymmetryAuditReport, error) {
	if err := opts.Normalize(); err != nil {
		return SymmetryAuditReport{}, err
	}
	pts := make([][3]float64, len(m.Positions))
	for i, p := range m.Positions {
		pts[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	rep := auditPointSetSymmetry(pts, opts)
	rep.Parts = 1
	return rep, nil
}

// AuditBuiltSymmetry measures bilateral symmetry of all visible drawable parts in world space across the configured plane.
func AuditBuiltSymmetry(b *scenemodel.Built, opts SymmetryAuditOptions) (SymmetryAuditReport, error) {
	if b == nil {
		return SymmetryAuditReport{}, errors.New("mirror audit: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return SymmetryAuditReport{}, err
	}

	var pts [][3]float64
	parts := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			parts++
			for _, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				pts = append(pts, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
			}
		}
	}

	rep := auditPointSetSymmetry(pts, opts)
	rep.Parts = parts
	return rep, nil
}

func auditPointSetSymmetry(pts [][3]float64, opts SymmetryAuditOptions) SymmetryAuditReport {
	rep := SymmetryAuditReport{
		Axis:          opts.Axis,
		PlaneOffset:   opts.PlaneOffset,
		Tolerance:     opts.Tolerance,
		TotalVertices: len(pts),
	}
	if len(pts) == 0 {
		rep.SymmetricVertexPercent = 100
		rep.Passed = true
		return rep
	}

	axisIdx := MirrorAxisIndex(opts.Axis)
	tree := buildMirrorKDTree(pts)

	var sumDist, maxDist float64
	matched := 0
	unmatched := 0

	for _, p := range pts {
		mp := p
		mp[axisIdx] = 2*opts.PlaneOffset - p[axisIdx]
		dSq := tree.NearestDistSq(mp)
		d := math.Sqrt(dSq)
		sumDist += d
		if d > maxDist {
			maxDist = d
		}
		if d <= opts.Tolerance {
			matched++
		} else {
			unmatched++
		}
	}

	rep.MatchedVertices = matched
	rep.UnmatchedVertices = unmatched
	rep.SymmetricVertexPercent = 100.0 * float64(matched) / float64(len(pts))
	rep.MaxAsymmetry = maxDist
	rep.MeanAsymmetry = sumDist / float64(len(pts))
	rep.Passed = unmatched == 0 && maxDist <= opts.Tolerance
	return rep
}

// mirrorKDNode is a compact flat-array 3D KD-tree node for exact nearest-neighbor symmetry queries.
type mirrorKDNode struct {
	point [3]float64
	index int
	axis  int
	left  int
	right int
}

type mirrorKDTree struct {
	nodes []mirrorKDNode
	root  int
}

func buildMirrorKDTree(pts [][3]float64) mirrorKDTree {
	indices := make([]int, len(pts))
	for i := range indices {
		indices[i] = i
	}
	tree := mirrorKDTree{
		nodes: make([]mirrorKDNode, 0, len(pts)),
		root:  -1,
	}
	var build func(sub []int, depth int) int
	build = func(sub []int, depth int) int {
		if len(sub) == 0 {
			return -1
		}
		axis := depth % 3
		sort.Slice(sub, func(i, j int) bool {
			a, b := pts[sub[i]], pts[sub[j]]
			if a[axis] != b[axis] {
				return a[axis] < b[axis]
			}
			if a[0] != b[0] {
				return a[0] < b[0]
			}
			if a[1] != b[1] {
				return a[1] < b[1]
			}
			return a[2] < b[2]
		})
		mid := len(sub) / 2
		nodeIdx := len(tree.nodes)
		tree.nodes = append(tree.nodes, mirrorKDNode{
			point: pts[sub[mid]],
			index: sub[mid],
			axis:  axis,
			left:  -1,
			right: -1,
		})
		left := build(sub[:mid], depth+1)
		right := build(sub[mid+1:], depth+1)
		tree.nodes[nodeIdx].left = left
		tree.nodes[nodeIdx].right = right
		return nodeIdx
	}
	tree.root = build(indices, 0)
	return tree
}

// nearest returns the index of the point closest to target, the lowest index among equally close points, and its squared distance, or -1 and +Inf for an empty tree.
func (t *mirrorKDTree) Nearest(target [3]float64) (int, float64) {
	bestIdx, bestSq := -1, math.Inf(1)
	var search func(idx int)
	search = func(idx int) {
		if idx < 0 {
			return
		}
		n := &t.nodes[idx]
		dx := target[0] - n.point[0]
		dy := target[1] - n.point[1]
		dz := target[2] - n.point[2]
		dSq := dx*dx + dy*dy + dz*dz
		if dSq < bestSq || (dSq == bestSq && n.index < bestIdx) {
			bestIdx, bestSq = n.index, dSq
		}
		diff := target[n.axis] - n.point[n.axis]
		near, far := n.left, n.right
		if diff > 0 {
			near, far = n.right, n.left
		}
		search(near)
		// Equal distances may sit across the split, so search it too to keep the lowest index.
		if diff*diff <= bestSq {
			search(far)
		}
	}
	search(t.root)
	return bestIdx, bestSq
}

func (t *mirrorKDTree) NearestDistSq(target [3]float64) float64 {
	if t.root < 0 {
		return math.Inf(1)
	}
	bestSq := math.Inf(1)
	var search func(idx int)
	search = func(idx int) {
		if idx < 0 {
			return
		}
		n := &t.nodes[idx]
		dx := target[0] - n.point[0]
		dy := target[1] - n.point[1]
		dz := target[2] - n.point[2]
		dSq := dx*dx + dy*dy + dz*dz
		if dSq < bestSq {
			bestSq = dSq
			if bestSq == 0 {
				return
			}
		}
		diff := target[n.axis] - n.point[n.axis]
		near, far := n.left, n.right
		if diff > 0 {
			near, far = n.right, n.left
		}
		search(near)
		if diff*diff < bestSq {
			search(far)
		}
	}
	search(t.root)
	return bestSq
}

func Vec3Axis64(v math3d.Vec3, axisIdx int) float64 {
	switch axisIdx {
	case 1:
		return float64(v.Y)
	case 2:
		return float64(v.Z)
	default:
		return float64(v.X)
	}
}

func SetVec3Axis(v math3d.Vec3, axisIdx int, val float32) math3d.Vec3 {
	switch axisIdx {
	case 1:
		v.Y = val
	case 2:
		v.Z = val
	default:
		v.X = val
	}
	return v
}

func negateVec3Axis(v math3d.Vec3, axisIdx int) math3d.Vec3 {
	switch axisIdx {
	case 1:
		v.Y = -v.Y
	case 2:
		v.Z = -v.Z
	default:
		v.X = -v.X
	}
	return v
}

func negateVec4Axis(v math3d.Vec4, axisIdx int) math3d.Vec4 {
	switch axisIdx {
	case 1:
		v.Y = -v.Y
	case 2:
		v.Z = -v.Z
	default:
		v.X = -v.X
	}
	return v
}

func ZeroVec3AxisAndNormalize(v math3d.Vec3, axisIdx int) math3d.Vec3 {
	z := SetVec3Axis(v, axisIdx, 0)
	l := math.Sqrt(float64(z.X)*float64(z.X) + float64(z.Y)*float64(z.Y) + float64(z.Z)*float64(z.Z))
	if l > 1e-12 {
		return math3d.Vec3{X: float32(float64(z.X) / l), Y: float32(float64(z.Y) / l), Z: float32(float64(z.Z) / l)}
	}
	return v
}
