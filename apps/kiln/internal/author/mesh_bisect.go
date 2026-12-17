package author

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	bisectPlaneEps      = 1e-6
	bisectCapPlaneEps   = 1e-5
	bisectPosQuantScale = 1e5
	bisectMinTriArea    = 1e-13
	bisectEarEps        = 1e-12
)

// BisectPlane selects a principal axis normal for shorthand cutting planes.
type BisectPlane string

const (
	BisectPlaneX BisectPlane = "x"
	BisectPlaneY BisectPlane = "y"
	BisectPlaneZ BisectPlane = "z"
)

// ParseBisectPlane validates a cutting plane axis name (x, y, or z).
func ParseBisectPlane(s string) (BisectPlane, error) {
	switch BisectPlane(strings.ToLower(strings.TrimSpace(s))) {
	case "", BisectPlaneY:
		return BisectPlaneY, nil
	case BisectPlaneX:
		return BisectPlaneX, nil
	case BisectPlaneZ:
		return BisectPlaneZ, nil
	default:
		return "", fmt.Errorf("unknown plane %q (want x, y or z)", s)
	}
}

func bisectPlaneNormalAxis(p BisectPlane) [3]float64 {
	switch p {
	case BisectPlaneX:
		return [3]float64{1, 0, 0}
	case BisectPlaneZ:
		return [3]float64{0, 0, 1}
	default:
		return [3]float64{0, 1, 0}
	}
}

// BisectKeep selects which side(s) of the cutting plane to keep.
type BisectKeep string

const (
	// BisectKeepInner keeps the negative half-space (d <= 0, matching Blender's Clear Outer).
	BisectKeepInner BisectKeep = "inner"
	// BisectKeepOuter keeps the positive half-space (d >= 0, matching Blender's Clear Inner).
	BisectKeepOuter BisectKeep = "outer"
	// BisectKeepBoth keeps both halves split cleanly along the cut seam.
	BisectKeepBoth BisectKeep = "both"
)

// ParseBisectKeep validates a kept-side mode (inner, outer, or both).
func ParseBisectKeep(s string) (BisectKeep, error) {
	switch BisectKeep(strings.ToLower(strings.TrimSpace(s))) {
	case "", BisectKeepInner:
		return BisectKeepInner, nil
	case BisectKeepOuter:
		return BisectKeepOuter, nil
	case BisectKeepBoth:
		return BisectKeepBoth, nil
	default:
		return "", fmt.Errorf("unknown keep mode %q (want inner, outer or both)", s)
	}
}

// ParseBisectVec3 parses an optional "x,y,z" 3D vector string.
// An empty string returns (zero, false, nil).
func ParseBisectVec3(s string) ([3]float64, bool, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return [3]float64{}, false, nil
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) != 3 {
		return [3]float64{}, false, fmt.Errorf("vector must be \"x,y,z\", got %q", s)
	}
	var out [3]float64
	for i := range 3 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, false, fmt.Errorf("invalid coordinate %q in %q", parts[i], s)
		}
		out[i] = v
	}
	return out, true, nil
}

// BisectOptions configures BisectMesh and BisectBuilt (Blender Mesh -> Bisect semantics).
type BisectOptions struct {
	// Plane selects the shorthand axis normal (x, y, or z) when NormalSet is false.
	Plane BisectPlane
	// Offset positions the shorthand plane along the plane normal in metres when PointSet is false and Ratio < 0.
	Offset float64
	// Ratio positions the plane along the mesh's projected extent in [0, 1] when >= 0 and PointSet is false.
	// Negative values disable Ratio and use Offset.
	Ratio float64
	// Point is an explicit 3D point on the cutting plane in metres when PointSet is true.
	Point    [3]float64
	PointSet bool
	// Normal is an explicit 3D cutting plane normal (normalized automatically) when NormalSet is true.
	Normal    [3]float64
	NormalSet bool
	// Keep selects which side(s) of the plane to keep: inner (d <= 0), outer (d >= 0), or both.
	Keep BisectKeep
	// Gap separates the inner and outer halves along the plane normal in metres when Keep is both.
	Gap float64
	// Fill caps newly created cross-section boundary loops on the cutting plane.
	Fill bool
	// RecalcTangents recomputes glTF tangents after slicing and capping.
	RecalcTangents bool
}

// DefaultBisectOptions returns BisectOptions matching kiln bisect defaults.
func DefaultBisectOptions() BisectOptions {
	return BisectOptions{
		Plane:          BisectPlaneY,
		Offset:         0,
		Ratio:          -1,
		Keep:           BisectKeepInner,
		Gap:            0,
		Fill:           true,
		RecalcTangents: true,
	}
}

func bisectNormalizeOptions(o *BisectOptions) error {
	plane, err := ParseBisectPlane(string(o.Plane))
	if err != nil {
		return fmt.Errorf("bisect: %w", err)
	}
	o.Plane = plane

	keep, err := ParseBisectKeep(string(o.Keep))
	if err != nil {
		return fmt.Errorf("bisect: %w", err)
	}
	o.Keep = keep

	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return fmt.Errorf("bisect: offset must be finite, got %v", o.Offset)
	}
	if math.IsNaN(o.Ratio) || math.IsInf(o.Ratio, 0) || o.Ratio > 1 {
		return fmt.Errorf("bisect: ratio must be < 0 (disabled) or in [0, 1], got %v", o.Ratio)
	}
	if math.IsNaN(o.Gap) || math.IsInf(o.Gap, 0) || o.Gap < 0 {
		return fmt.Errorf("bisect: gap must be >= 0, got %v", o.Gap)
	}
	if o.PointSet {
		for i, c := range o.Point {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				return fmt.Errorf("bisect: point[%d] must be finite, got %v", i, c)
			}
		}
	}
	if o.NormalSet {
		for i, c := range o.Normal {
			if math.IsNaN(c) || math.IsInf(c, 0) {
				return fmt.Errorf("bisect: normal[%d] must be finite, got %v", i, c)
			}
		}
		l := bisectVecLen(o.Normal)
		if l <= 1e-12 {
			return fmt.Errorf("bisect: normal must be non-zero")
		}
		o.Normal = [3]float64{o.Normal[0] / l, o.Normal[1] / l, o.Normal[2] / l}
	}
	return nil
}

// BisectBounds records an axis-aligned bounding box in metres.
type BisectBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// BisectReport summarizes before/after geometry, plane parameters, and cap counts.
type BisectReport struct {
	Parts             int          `json:"parts,omitempty"`
	Keep              BisectKeep   `json:"keep"`
	Fill              bool         `json:"fill"`
	Gap               float64      `json:"gap,omitempty"`
	PlanePoint        [3]float64   `json:"planePoint"`
	PlaneNormal       [3]float64   `json:"planeNormal"`
	VerticesBefore    int          `json:"verticesBefore"`
	VerticesAfter     int          `json:"verticesAfter"`
	TrianglesBefore   int          `json:"trianglesBefore"`
	TrianglesAfter    int          `json:"trianglesAfter"`
	TrianglesClipped  int          `json:"trianglesClipped"`
	CapTrianglesAdded int          `json:"capTrianglesAdded"`
	BoundsBefore      BisectBounds `json:"boundsBefore"`
	BoundsAfter       BisectBounds `json:"boundsAfter"`
}

// BisectMesh slices a single render3d.Mesh along a plane and optionally caps the cut cross-section.
func BisectMesh(m render3d.Mesh, opts BisectOptions) (render3d.Mesh, BisectReport, error) {
	if err := bisectNormalizeOptions(&opts); err != nil {
		return render3d.Mesh{}, BisectReport{}, err
	}

	sm := newSeamMesh(m, nil, nil)
	boundsBefore, hasBefore := bisectMeasureBounds(sm.positions, math3d.Mat4Identity())
	planeNormal := bisectResolveNormal(opts)
	planePoint := bisectResolvePointMesh(sm.positions, planeNormal, opts)

	rep := bisectApplySeamMesh(&sm, planePoint, planeNormal, bisectScaleVec(planeNormal, opts.Gap), opts)
	rep.Parts = 1
	rep.Keep = opts.Keep
	rep.Fill = opts.Fill
	rep.Gap = opts.Gap
	rep.PlanePoint = planePoint
	rep.PlaneNormal = planeNormal
	if hasBefore {
		rep.BoundsBefore = boundsBefore
	}
	if boundsAfter, hasAfter := bisectMeasureBounds(sm.positions, math3d.Mat4Identity()); hasAfter {
		rep.BoundsAfter = boundsAfter
	}

	out, _, _ := sm.toMesh()
	return out, rep, nil
}

// BisectBuilt slices every visible drawable part of b in place along a world-space plane.
func BisectBuilt(b *scenemodel.Built, opts BisectOptions) (BisectReport, error) {
	if b == nil {
		return BisectReport{}, errors.New("bisect: nil built scene")
	}
	if err := bisectNormalizeOptions(&opts); err != nil {
		return BisectReport{}, err
	}

	planeNormal := bisectResolveNormal(opts)
	boundsBefore, hasBefore, minProj, maxProj := bisectMeasureBuiltBounds(b, planeNormal)
	planePoint := bisectResolvePointFromRange(planeNormal, minProj, maxProj, hasBefore, opts)

	total := BisectReport{
		Keep:        opts.Keep,
		Fill:        opts.Fill,
		Gap:         opts.Gap,
		PlanePoint:  planePoint,
		PlaneNormal: planeNormal,
	}
	if hasBefore {
		total.BoundsBefore = boundsBefore
	}

	worldGapVec := bisectScaleVec(planeNormal, opts.Gap)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		localPoint, localNormal, localGapVec := bisectTransformPlaneToLocal(wm, planePoint, planeNormal, worldGapVec)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := newSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := bisectApplySeamMesh(&sm, localPoint, localNormal, localGapVec, opts)
			p.Mesh, p.VertexColors, p.Skin = sm.toMesh()
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}

			total.Parts++
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.TrianglesClipped += rep.TrianglesClipped
			total.CapTrianglesAdded += rep.CapTrianglesAdded
		}
	}

	if boundsAfter, hasAfter, _, _ := bisectMeasureBuiltBounds(b, planeNormal); hasAfter {
		total.BoundsAfter = boundsAfter
	}
	return total, nil
}

func bisectResolveNormal(opts BisectOptions) [3]float64 {
	if opts.NormalSet {
		return opts.Normal
	}
	return bisectPlaneNormalAxis(opts.Plane)
}

func bisectResolvePointMesh(positions []math3d.Vec3, planeNormal [3]float64, opts BisectOptions) [3]float64 {
	if opts.PointSet {
		return opts.Point
	}
	if opts.Ratio >= 0 && len(positions) > 0 {
		minP := math.Inf(1)
		maxP := math.Inf(-1)
		for _, p := range positions {
			proj := bisectDot([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, planeNormal)
			if proj < minP {
				minP = proj
			}
			if proj > maxP {
				maxP = proj
			}
		}
		d := minP + opts.Ratio*(maxP-minP)
		return bisectScaleVec(planeNormal, d)
	}
	return bisectScaleVec(planeNormal, opts.Offset)
}

func bisectResolvePointFromRange(planeNormal [3]float64, minProj, maxProj float64, hasVerts bool, opts BisectOptions) [3]float64 {
	if opts.PointSet {
		return opts.Point
	}
	if opts.Ratio >= 0 && hasVerts {
		d := minProj + opts.Ratio*(maxProj-minProj)
		return bisectScaleVec(planeNormal, d)
	}
	return bisectScaleVec(planeNormal, opts.Offset)
}

func bisectTransformPlaneToLocal(wm math3d.Mat4, worldPoint, worldNormal, worldGapVec [3]float64) (localPoint, localNormal, localGapVec [3]float64) {
	if wm == math3d.Mat4Identity() {
		return worldPoint, worldNormal, worldGapVec
	}
	invWM, ok := wm.Inverse()
	if !ok {
		return worldPoint, worldNormal, worldGapVec
	}
	lp := invWM.TransformPoint(math3d.Vec3{X: float32(worldPoint[0]), Y: float32(worldPoint[1]), Z: float32(worldPoint[2])})
	localPoint = [3]float64{float64(lp.X), float64(lp.Y), float64(lp.Z)}

	// For p_world = wm * p_local, dot(p_world - P_world, N_world) = dot(p_local - P_local, wm_3x3^T * N_world).
	m3T := wm.Mat3().Transpose()
	ln := m3T.MulVec3(math3d.Vec3{X: float32(worldNormal[0]), Y: float32(worldNormal[1]), Z: float32(worldNormal[2])})
	ln64 := [3]float64{float64(ln.X), float64(ln.Y), float64(ln.Z)}
	if l := bisectVecLen(ln64); l > 1e-12 {
		localNormal = [3]float64{ln64[0] / l, ln64[1] / l, ln64[2] / l}
	} else {
		localNormal = worldNormal
	}

	invM3 := invWM.Mat3()
	lg := invM3.MulVec3(math3d.Vec3{X: float32(worldGapVec[0]), Y: float32(worldGapVec[1]), Z: float32(worldGapVec[2])})
	localGapVec = [3]float64{float64(lg.X), float64(lg.Y), float64(lg.Z)}
	return localPoint, localNormal, localGapVec
}

func bisectApplySeamMesh(sm *seamMesh, planePoint, planeNormal, gapVec [3]float64, opts BisectOptions) BisectReport {
	rep := BisectReport{
		VerticesBefore:  len(sm.positions),
		TrianglesBefore: len(sm.tris),
	}
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		return rep
	}

	switch opts.Keep {
	case BisectKeepInner:
		out, clipped, caps := bisectClipHalf(sm, planePoint, planeNormal, false, true, false, opts.Fill)
		bisectCompactSeamMesh(&out)
		if opts.RecalcTangents {
			bisectRefreshTangents(&out)
		}
		*sm = out
		rep.TrianglesClipped = clipped
		rep.CapTrianglesAdded = caps

	case BisectKeepOuter:
		out, clipped, caps := bisectClipHalf(sm, planePoint, planeNormal, true, true, false, opts.Fill)
		bisectCompactSeamMesh(&out)
		if opts.RecalcTangents {
			bisectRefreshTangents(&out)
		}
		*sm = out
		rep.TrianglesClipped = clipped
		rep.CapTrianglesAdded = caps

	case BisectKeepBoth:
		inner, clippedInner, capsInner := bisectClipHalf(sm, planePoint, planeNormal, false, true, true, opts.Fill)
		outer, _, capsOuter := bisectClipHalf(sm, planePoint, planeNormal, true, true, true, opts.Fill)
		bisectCompactSeamMesh(&inner)
		bisectCompactSeamMesh(&outer)

		if bisectVecLen(gapVec) > 0 {
			halfGap := bisectScaleVec(gapVec, 0.5)
			bisectTranslatePositions(inner.positions, bisectScaleVec(halfGap, -1))
			bisectTranslatePositions(outer.positions, halfGap)
		}

		merged := bisectMergeSeamMeshes(&inner, &outer)
		if opts.RecalcTangents {
			bisectRefreshTangents(&merged)
		}
		*sm = merged
		rep.TrianglesClipped = clippedInner
		rep.CapTrianglesAdded = capsInner + capsOuter
	}

	rep.VerticesAfter = len(sm.positions)
	rep.TrianglesAfter = len(sm.tris)
	return rep
}

func bisectCloneSeamMeshAttrs(src *seamMesh) seamMesh {
	dst := seamMesh{
		positions: slices.Clone(src.positions),
	}
	if len(src.normals) > 0 {
		dst.normals = slices.Clone(src.normals)
	}
	if len(src.uvs) > 0 {
		dst.uvs = slices.Clone(src.uvs)
	}
	if len(src.uv2s) > 0 {
		dst.uv2s = slices.Clone(src.uv2s)
	}
	if len(src.colors) > 0 {
		dst.colors = slices.Clone(src.colors)
	}
	if len(src.linearColors) > 0 {
		dst.linearColors = slices.Clone(src.linearColors)
	}
	if len(src.tangents) > 0 {
		dst.tangents = slices.Clone(src.tangents)
	}
	if len(src.vertexColors) > 0 {
		dst.vertexColors = slices.Clone(src.vertexColors)
	}
	if src.skin != nil {
		dst.skin = &scenemodel.PartSkin{
			Joints:  slices.Clone(src.skin.Joints),
			Weights: slices.Clone(src.skin.Weights),
		}
	}
	return dst
}

// bisectClipHalf clips src to one half-space of (planePoint, planeNormal).
// When keepOuter is false, keeps d <= 0 (inner). When keepOuter is true, keeps d >= 0 (outer).
// When splitCoplanarByNormal is true (used by -keep both), coplanar triangles are assigned
// to inner when dot(faceNormal, planeNormal) <= 0 and to outer otherwise.
func bisectClipHalf(src *seamMesh, planePoint, planeNormal [3]float64, keepOuter, keepCoplanar, splitCoplanarByNormal, fill bool) (seamMesh, int, int) {
	origN := len(src.positions)
	dst := bisectCloneSeamMeshAttrs(src)
	if origN == 0 || len(src.tris) == 0 {
		return dst, 0, 0
	}

	sideSign := 1.0
	if keepOuter {
		sideSign = -1.0
	}

	// s <= 0 is kept, s > 0 is discarded.
	signed := make([]float64, origN)
	cls := make([]int8, origN)
	for i, p := range dst.positions {
		d := bisectSignedDist(p, planePoint, planeNormal)
		s := sideSign * d
		signed[i] = s
		switch {
		case s > bisectPlaneEps:
			cls[i] = 1
		case s < -bisectPlaneEps:
			cls[i] = -1
		default:
			cls[i] = 0
		}
	}

	edgeCut := make(map[[2]uint32]uint32)
	cutEdge := func(a, b uint32) uint32 {
		lo, hi := a, b
		if lo > hi {
			lo, hi = hi, lo
		}
		key := [2]uint32{lo, hi}
		if idx, ok := edgeCut[key]; ok {
			return idx
		}
		sLo, sHi := signed[lo], signed[hi]
		t := 0.5
		if denom := sLo - sHi; math.Abs(denom) > 1e-18 {
			t = sLo / denom
		}
		idx := bisectAppendInterpolatedVertex(&dst, lo, hi, t, planePoint, planeNormal)
		edgeCut[key] = idx
		return idx
	}

	kept := make([][3]uint32, 0, len(src.tris))
	appendTri := func(a, b, c uint32) {
		if a == b || b == c || c == a {
			return
		}
		if bisectTriArea3D(dst.positions[a], dst.positions[b], dst.positions[c]) < bisectMinTriArea {
			return
		}
		kept = append(kept, [3]uint32{a, b, c})
	}

	clipped := 0
	for _, tri := range src.tris {
		v0, v1, v2 := tri[0], tri[1], tri[2]
		if int(v0) >= origN || int(v1) >= origN || int(v2) >= origN {
			continue
		}
		c0, c1, c2 := cls[v0], cls[v1], cls[v2]

		nKeep, nDiscard := 0, 0
		for _, c := range [3]int8{c0, c1, c2} {
			if c < 0 {
				nKeep++
			} else if c > 0 {
				nDiscard++
			}
		}

		if nDiscard == 0 && nKeep > 0 {
			// Strictly on the kept side (or touching plane on 1-2 vertices).
			appendTri(v0, v1, v2)
			continue
		}
		if nKeep == 0 && nDiscard > 0 {
			// Strictly on the discarded side.
			continue
		}
		if nKeep == 0 && nDiscard == 0 {
			// Entirely coplanar with the cutting plane.
			if !keepCoplanar {
				continue
			}
			if splitCoplanarByNormal {
				fn := bisectTriCross(dst.positions[v0], dst.positions[v1], dst.positions[v2])
				dot := bisectDot(fn, planeNormal)
				if !keepOuter && dot <= 0 {
					appendTri(v0, v1, v2)
				} else if keepOuter && dot > 0 {
					appendTri(v0, v1, v2)
				}
			} else {
				appendTri(v0, v1, v2)
			}
			continue
		}

		// Straddling triangle (nKeep >= 1 && nDiscard >= 1).
		clipped++
		switch {
		case nKeep == 1 && nDiscard == 2:
			// Rotate cyclically so v0 is the sole kept vertex (c0 < 0).
			if c1 < 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c2 < 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p01 := cutEdge(v0, v1)
			p02 := cutEdge(v0, v2)
			appendTri(v0, p01, p02)

		case nKeep == 2 && nDiscard == 1:
			// Rotate cyclically so v2 is the sole discarded vertex (c2 > 0).
			if c0 > 0 {
				v0, v1, v2 = v1, v2, v0
			} else if c1 > 0 {
				v0, v1, v2 = v2, v0, v1
			}
			p12 := cutEdge(v1, v2)
			p20 := cutEdge(v2, v0)
			appendTri(v0, v1, p12)
			appendTri(v0, p12, p20)

		default:
			// 1 kept, 1 on plane, 1 discarded: rotate so v0 is on plane (c0 == 0).
			if c1 == 0 {
				v0, v1, v2 = v1, v2, v0
				c0, c1, c2 = c1, c2, c0
			} else if c2 == 0 {
				v0, v1, v2 = v2, v0, v1
				c0, c1, c2 = c2, c0, c1
			}
			p12 := cutEdge(v1, v2)
			if c1 < 0 {
				appendTri(v0, v1, p12)
			} else {
				appendTri(v0, p12, v2)
			}
		}
	}

	dst.tris = kept

	capTris := 0
	if fill && len(dst.tris) > 0 {
		capNormal := planeNormal
		if keepOuter {
			capNormal = bisectScaleVec(planeNormal, -1)
		}
		capTris = bisectCapCutLoops(&dst, planePoint, planeNormal, capNormal)
	}

	return dst, clipped, capTris
}

func bisectAppendInterpolatedVertex(sm *seamMesh, a, b uint32, t float64, planePoint, planeNormal [3]float64) uint32 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	u := 1.0 - t

	pa, pb := sm.positions[a], sm.positions[b]
	px := u*float64(pa.X) + t*float64(pb.X)
	py := u*float64(pa.Y) + t*float64(pb.Y)
	pz := u*float64(pa.Z) + t*float64(pb.Z)
	// Project onto exact cutting plane to eliminate floating-point drift.
	d := (px-planePoint[0])*planeNormal[0] + (py-planePoint[1])*planeNormal[1] + (pz-planePoint[2])*planeNormal[2]
	pos := math3d.Vec3{
		X: float32(px - d*planeNormal[0]),
		Y: float32(py - d*planeNormal[1]),
		Z: float32(pz - d*planeNormal[2]),
	}

	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)

	if len(sm.normals) > 0 {
		na, nb := sm.normals[a], sm.normals[b]
		nx := u*float64(na.X) + t*float64(nb.X)
		ny := u*float64(na.Y) + t*float64(nb.Y)
		nz := u*float64(na.Z) + t*float64(nb.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 1e-12 {
			sm.normals = append(sm.normals, math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)})
		} else {
			sm.normals = append(sm.normals, na)
		}
	}
	if len(sm.uvs) > 0 {
		ua, ub := sm.uvs[a], sm.uvs[b]
		sm.uvs = append(sm.uvs, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.uv2s) > 0 {
		ua, ub := sm.uv2s[a], sm.uv2s[b]
		sm.uv2s = append(sm.uv2s, math3d.Vec2{
			X: float32(u*float64(ua.X) + t*float64(ub.X)),
			Y: float32(u*float64(ua.Y) + t*float64(ub.Y)),
		})
	}
	if len(sm.colors) > 0 {
		ca, cb := uint32(sm.colors[a]), uint32(sm.colors[b])
		r := math.Round(u*float64((ca>>24)&0xff) + t*float64((cb>>24)&0xff))
		g := math.Round(u*float64((ca>>16)&0xff) + t*float64((cb>>16)&0xff))
		bl := math.Round(u*float64((ca>>8)&0xff) + t*float64((cb>>8)&0xff))
		al := math.Round(u*float64(ca&0xff) + t*float64(cb&0xff))
		packed := (uint32(r) << 24) | (uint32(g) << 16) | (uint32(bl) << 8) | uint32(al)
		sm.colors = append(sm.colors, core.Color(packed))
	}
	if len(sm.linearColors) > 0 {
		ca, cb := sm.linearColors[a], sm.linearColors[b]
		sm.linearColors = append(sm.linearColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if len(sm.tangents) > 0 {
		ta, tb := sm.tangents[a], sm.tangents[b]
		tx := u*float64(ta.X) + t*float64(tb.X)
		ty := u*float64(ta.Y) + t*float64(tb.Y)
		tz := u*float64(ta.Z) + t*float64(tb.Z)
		sign := ta.W
		if sign == 0 {
			sign = 1
		}
		if l := math.Sqrt(tx*tx + ty*ty + tz*tz); l > 1e-12 {
			sm.tangents = append(sm.tangents, math3d.Vec4{X: float32(tx / l), Y: float32(ty / l), Z: float32(tz / l), W: sign})
		} else {
			sm.tangents = append(sm.tangents, ta)
		}
	}
	if len(sm.vertexColors) > 0 {
		ca, cb := sm.vertexColors[a], sm.vertexColors[b]
		sm.vertexColors = append(sm.vertexColors, math3d.Vec4{
			X: float32(u*float64(ca.X) + t*float64(cb.X)),
			Y: float32(u*float64(ca.Y) + t*float64(cb.Y)),
			Z: float32(u*float64(ca.Z) + t*float64(cb.Z)),
			W: float32(u*float64(ca.W) + t*float64(cb.W)),
		})
	}
	if sm.skin != nil {
		j, w := bisectInterpolateSkin(sm.skin.Joints[a], sm.skin.Weights[a], sm.skin.Joints[b], sm.skin.Weights[b], t)
		sm.skin.Joints = append(sm.skin.Joints, j)
		sm.skin.Weights = append(sm.skin.Weights, w)
	}
	return out
}

type bisectJointWeight struct {
	joint  uint16
	weight float64
}

func bisectInterpolateSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4, t float64) ([4]uint16, math3d.Vec4) {
	u := 1.0 - t
	var acc [8]bisectJointWeight
	n := 0
	add := func(j uint16, w float64) {
		if w <= 0 {
			return
		}
		for i := range n {
			if acc[i].joint == j {
				acc[i].weight += w
				return
			}
		}
		acc[n] = bisectJointWeight{joint: j, weight: w}
		n++
	}
	waArr := [4]float32{wa.X, wa.Y, wa.Z, wa.W}
	wbArr := [4]float32{wb.X, wb.Y, wb.Z, wb.W}
	for i := range 4 {
		add(ja[i], u*float64(waArr[i]))
	}
	for i := range 4 {
		add(jb[i], t*float64(wbArr[i]))
	}
	if n == 0 {
		return ja, wa
	}
	// Deterministic sort: descending weight, then ascending joint index.
	sort.Slice(acc[:n], func(i, j int) bool {
		if math.Abs(acc[i].weight-acc[j].weight) > 1e-12 {
			return acc[i].weight > acc[j].weight
		}
		return acc[i].joint < acc[j].joint
	})
	limit := min(n, 4)
	var sum float64
	for i := range limit {
		sum += acc[i].weight
	}
	var outJ [4]uint16
	var outW [4]float32
	if sum > 1e-12 {
		for i := range limit {
			outJ[i] = acc[i].joint
			outW[i] = float32(acc[i].weight / sum)
		}
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

// --- Cross-section capping (loop extraction + hole bridging + 2D ear-clipping) ---

type bisectPosKey struct {
	x, y, z int64
}

func bisectPosKeyLess(a, b bisectPosKey) bool {
	if a.x != b.x {
		return a.x < b.x
	}
	if a.y != b.y {
		return a.y < b.y
	}
	return a.z < b.z
}

type bisectDirEdge struct {
	from, to bisectPosKey
}

type bisectCapNode struct {
	key    bisectPosKey
	pos    math3d.Vec3
	repIdx uint32
	uv2D   [2]float64
}

func bisectQuantizePos(p math3d.Vec3) bisectPosKey {
	return bisectPosKey{
		x: int64(math.Round(float64(p.X) * bisectPosQuantScale)),
		y: int64(math.Round(float64(p.Y) * bisectPosQuantScale)),
		z: int64(math.Round(float64(p.Z) * bisectPosQuantScale)),
	}
}

func bisectPlaneBasis(capNormal [3]float64) (uAxis, vAxis [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(capNormal[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis = bisectNormalize(bisectCross(ref, capNormal))
	vAxis = bisectNormalize(bisectCross(capNormal, uAxis))
	return uAxis, vAxis
}

func bisectCapCutLoops(sm *seamMesh, planePoint, planeNormal, capNormal [3]float64) int {
	nPos := len(sm.positions)
	onPlane := make([]bool, nPos)
	nodeByKey := make(map[bisectPosKey]*bisectCapNode)

	for i, p := range sm.positions {
		if math.Abs(bisectSignedDist(p, planePoint, planeNormal)) <= bisectCapPlaneEps {
			onPlane[i] = true
			k := bisectQuantizePos(p)
			if _, exists := nodeByKey[k]; !exists {
				nodeByKey[k] = &bisectCapNode{
					key:    k,
					pos:    p,
					repIdx: uint32(i),
				}
			}
		}
	}

	edgeCounts := make(map[bisectDirEdge]int)
	for _, tri := range sm.tris {
		edges := [3][2]uint32{{tri[0], tri[1]}, {tri[1], tri[2]}, {tri[2], tri[0]}}
		for _, e := range edges {
			if !onPlane[e[0]] || !onPlane[e[1]] {
				continue
			}
			ku := bisectQuantizePos(sm.positions[e[0]])
			kv := bisectQuantizePos(sm.positions[e[1]])
			if ku == kv {
				continue
			}
			edgeCounts[bisectDirEdge{from: ku, to: kv}]++
		}
	}
	if len(edgeCounts) == 0 {
		return 0
	}

	// Build reversed boundary adjacency for the cap so cap triangles match manifold orientation.
	adj := make(map[bisectPosKey][]bisectPosKey)
	allFromKeys := make([]bisectPosKey, 0)
	seenFrom := make(map[bisectPosKey]bool)

	// Sort edges deterministically before populating adjacency.
	allEdges := make([]bisectDirEdge, 0, len(edgeCounts))
	for e := range edgeCounts {
		allEdges = append(allEdges, e)
	}
	sort.Slice(allEdges, func(i, j int) bool {
		if allEdges[i].from != allEdges[j].from {
			return bisectPosKeyLess(allEdges[i].from, allEdges[j].from)
		}
		return bisectPosKeyLess(allEdges[i].to, allEdges[j].to)
	})

	for _, e := range allEdges {
		c := edgeCounts[e]
		opp := edgeCounts[bisectDirEdge{from: e.to, to: e.from}]
		net := c - opp
		if net <= 0 {
			continue
		}
		// Reverse e (from -> to) to cap edge (to -> from).
		for range net {
			adj[e.to] = append(adj[e.to], e.from)
		}
		if !seenFrom[e.to] {
			seenFrom[e.to] = true
			allFromKeys = append(allFromKeys, e.to)
		}
	}
	if len(allFromKeys) == 0 {
		return 0
	}
	sort.Slice(allFromKeys, func(i, j int) bool {
		return bisectPosKeyLess(allFromKeys[i], allFromKeys[j])
	})
	for k := range adj {
		sort.Slice(adj[k], func(i, j int) bool {
			return bisectPosKeyLess(adj[k][i], adj[k][j])
		})
	}

	// Trace closed loops deterministically.
	var loops [][]bisectPosKey
	for _, start := range allFromKeys {
		for len(adj[start]) > 0 {
			loop := []bisectPosKey{start}
			curr := adj[start][0]
			adj[start] = adj[start][1:]

			maxSteps := len(edgeCounts) + 2
			closed := false
			for step := 0; step < maxSteps; step++ {
				if curr == start {
					closed = true
					break
				}
				loop = append(loop, curr)
				nextList := adj[curr]
				if len(nextList) == 0 {
					break
				}
				next := nextList[0]
				adj[curr] = nextList[1:]
				curr = next
			}
			if closed && len(loop) >= 3 {
				loops = append(loops, loop)
			}
		}
	}
	if len(loops) == 0 {
		return 0
	}

	// Project loop nodes into right-handed 2D plane basis (uAxis x vAxis = capNormal).
	uAxis, vAxis := bisectPlaneBasis(capNormal)
	uMin, uMax := math.Inf(1), math.Inf(-1)
	vMin, vMax := math.Inf(1), math.Inf(-1)

	for _, loop := range loops {
		for _, k := range loop {
			node := nodeByKey[k]
			rel := [3]float64{
				float64(node.pos.X) - planePoint[0],
				float64(node.pos.Y) - planePoint[1],
				float64(node.pos.Z) - planePoint[2],
			}
			u := bisectDot(rel, uAxis)
			v := bisectDot(rel, vAxis)
			node.uv2D = [2]float64{u, v}
			if u < uMin {
				uMin = u
			}
			if u > uMax {
				uMax = u
			}
			if v < vMin {
				vMin = v
			}
			if v > vMax {
				vMax = v
			}
		}
	}

	span := math.Max(uMax-uMin, vMax-vMin)
	if span < 1e-9 {
		span = 1.0
	}

	// Classify loops into CCW outer boundaries (area > 0) and CW holes (area < 0).
	type bisectPoly struct {
		keys []bisectPosKey
		pts  [][2]float64
		area float64
	}
	var outers []bisectPoly
	var holes []bisectPoly

	for _, loop := range loops {
		pts := make([][2]float64, len(loop))
		for i, k := range loop {
			pts[i] = nodeByKey[k].uv2D
		}
		area := bisectSignedArea2D(pts)
		if math.Abs(area) < bisectMinTriArea {
			continue
		}
		poly := bisectPoly{keys: loop, pts: pts, area: area}
		if area > 0 {
			outers = append(outers, poly)
		} else {
			holes = append(holes, poly)
		}
	}
	if len(outers) == 0 {
		return 0
	}

	// Assign each hole to the smallest-area outer polygon that encloses it.
	outerHoles := make([][]bisectPoly, len(outers))
	for _, h := range holes {
		bestOuter := -1
		bestArea := math.Inf(1)
		testPt := h.pts[0]
		for oi, o := range outers {
			if o.area < bestArea && bisectPointInPoly2D(testPt, o.pts) {
				bestArea = o.area
				bestOuter = oi
			}
		}
		if bestOuter >= 0 {
			outerHoles[bestOuter] = append(outerHoles[bestOuter], h)
		}
	}

	// Create fresh cap vertices with flat capNormal and planar UVs.
	capVertByKey := make(map[bisectPosKey]uint32)
	getCapVert := func(k bisectPosKey) uint32 {
		if idx, ok := capVertByKey[k]; ok {
			return idx
		}
		node := nodeByKey[k]
		uv := math3d.Vec2{
			X: float32((node.uv2D[0] - uMin) / span),
			Y: float32((node.uv2D[1] - vMin) / span),
		}
		idx := bisectAppendCapVertex(sm, node.repIdx, node.pos, capNormal, uAxis, uv)
		capVertByKey[k] = idx
		return idx
	}

	capTrisAdded := 0
	for oi, o := range outers {
		polyKeys := slices.Clone(o.keys)
		polyPts := slices.Clone(o.pts)

		// Bridge holes into outer polygon from rightmost to leftmost.
		hs := outerHoles[oi]
		if len(hs) > 0 {
			sort.Slice(hs, func(i, j int) bool {
				return bisectMaxU2D(hs[i].pts) > bisectMaxU2D(hs[j].pts)
			})
			for _, h := range hs {
				polyKeys, polyPts = bisectBridgeHole(polyKeys, polyPts, h.keys, h.pts)
			}
		}

		tris := bisectEarClip2D(polyPts)
		for _, t := range tris {
			va := getCapVert(polyKeys[t[0]])
			vb := getCapVert(polyKeys[t[1]])
			vc := getCapVert(polyKeys[t[2]])
			if va == vb || vb == vc || vc == va {
				continue
			}
			pa, pb, pc := sm.positions[va], sm.positions[vb], sm.positions[vc]
			if bisectTriArea3D(pa, pb, pc) < bisectMinTriArea {
				continue
			}
			// Guarantee outward cap normal orientation.
			if bisectDot(bisectTriCross(pa, pb, pc), capNormal) < 0 {
				vb, vc = vc, vb
			}
			sm.tris = append(sm.tris, [3]uint32{va, vb, vc})
			capTrisAdded++
		}
	}

	return capTrisAdded
}

func bisectAppendCapVertex(sm *seamMesh, repIdx uint32, pos math3d.Vec3, capNormal, uAxis [3]float64, uv math3d.Vec2) uint32 {
	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, pos)
	if len(sm.normals) > 0 {
		sm.normals = append(sm.normals, math3d.Vec3{
			X: float32(capNormal[0]),
			Y: float32(capNormal[1]),
			Z: float32(capNormal[2]),
		})
	}
	if len(sm.uvs) > 0 {
		sm.uvs = append(sm.uvs, uv)
	}
	if len(sm.uv2s) > 0 {
		sm.uv2s = append(sm.uv2s, uv)
	}
	if len(sm.colors) > 0 {
		sm.colors = append(sm.colors, sm.colors[repIdx])
	}
	if len(sm.linearColors) > 0 {
		sm.linearColors = append(sm.linearColors, sm.linearColors[repIdx])
	}
	if len(sm.tangents) > 0 {
		sm.tangents = append(sm.tangents, math3d.Vec4{
			X: float32(uAxis[0]),
			Y: float32(uAxis[1]),
			Z: float32(uAxis[2]),
			W: 1,
		})
	}
	if len(sm.vertexColors) > 0 {
		sm.vertexColors = append(sm.vertexColors, sm.vertexColors[repIdx])
	}
	if sm.skin != nil {
		sm.skin.Joints = append(sm.skin.Joints, sm.skin.Joints[repIdx])
		sm.skin.Weights = append(sm.skin.Weights, sm.skin.Weights[repIdx])
	}
	return out
}

func bisectSignedArea2D(pts [][2]float64) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	var sum float64
	for i := range n {
		j := (i + 1) % n
		sum += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return 0.5 * sum
}

func bisectMaxU2D(pts [][2]float64) float64 {
	best := math.Inf(-1)
	for _, p := range pts {
		if p[0] > best {
			best = p[0]
		}
	}
	return best
}

func bisectPointInPoly2D(pt [2]float64, poly [][2]float64) bool {
	inside := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		yi, yj := poly[i][1], poly[j][1]
		if (yi > pt[1]) != (yj > pt[1]) {
			xIntersect := poly[i][0] + (pt[1]-yi)*(poly[j][0]-poly[i][0])/(yj-yi)
			if pt[0] < xIntersect {
				inside = !inside
			}
		}
	}
	return inside
}

// bisectBridgeHole splices a CW hole loop into a CCW outer loop along a mutually visible horizontal bridge.
func bisectBridgeHole(outerKeys []bisectPosKey, outerPts [][2]float64, holeKeys []bisectPosKey, holePts [][2]float64) ([]bisectPosKey, [][2]float64) {
	// Find rightmost vertex M in the hole.
	mIdx := 0
	for i := 1; i < len(holePts); i++ {
		if holePts[i][0] > holePts[mIdx][0] {
			mIdx = i
		}
	}
	m := holePts[mIdx]

	// Cast +u ray from M to find closest intersection with an outer edge.
	nO := len(outerPts)
	bestX := math.Inf(1)
	bestEdgeStart := -1
	for i := range nO {
		j := (i + 1) % nO
		a, b := outerPts[i], outerPts[j]
		if (a[1] <= m[1] && b[1] > m[1]) || (b[1] <= m[1] && a[1] > m[1]) {
			t := (m[1] - a[1]) / (b[1] - a[1])
			ix := a[0] + t*(b[0]-a[0])
			if ix >= m[0]-1e-12 && ix < bestX {
				bestX = ix
				bestEdgeStart = i
			}
		}
	}

	// Pick visible outer vertex P: start with the endpoint of the hit edge that has larger u.
	pIdx := 0
	if bestEdgeStart >= 0 {
		next := (bestEdgeStart + 1) % nO
		if outerPts[bestEdgeStart][0] >= outerPts[next][0] {
			pIdx = bestEdgeStart
		} else {
			pIdx = next
		}
		// Check if any reflex outer vertex lies inside triangle (M, I, P); if so, pick the one with minimum angle.
		iPt := [2]float64{bestX, m[1]}
		pPt := outerPts[pIdx]
		bestDistSq := bisectDistSq2D(m, pPt)
		for k := range nO {
			if k == pIdx {
				continue
			}
			q := outerPts[k]
			if q[0] < m[0]-1e-12 {
				continue
			}
			if bisectPointInTri2D(q, m, iPt, pPt) {
				dSq := bisectDistSq2D(m, q)
				if dSq < bestDistSq {
					bestDistSq = dSq
					pIdx = k
					pPt = q
				}
			}
		}
	} else {
		// Fallback: nearest outer vertex to M.
		bestDistSq := math.Inf(1)
		for i, p := range outerPts {
			if dSq := bisectDistSq2D(m, p); dSq < bestDistSq {
				bestDistSq = dSq
				pIdx = i
			}
		}
	}

	// Splice: outer[0..pIdx] + hole[mIdx..end, 0..mIdx] + outer[pIdx..end].
	nH := len(holePts)
	newKeys := make([]bisectPosKey, 0, nO+nH+2)
	newPts := make([][2]float64, 0, nO+nH+2)
	for i := 0; i <= pIdx; i++ {
		newKeys = append(newKeys, outerKeys[i])
		newPts = append(newPts, outerPts[i])
	}
	for step := 0; step <= nH; step++ {
		hi := (mIdx + step) % nH
		newKeys = append(newKeys, holeKeys[hi])
		newPts = append(newPts, holePts[hi])
	}
	for i := pIdx; i < nO; i++ {
		newKeys = append(newKeys, outerKeys[i])
		newPts = append(newPts, outerPts[i])
	}
	return newKeys, newPts
}

// bisectEarClip2D triangulates a simple CCW 2D polygon into index triples referencing pts.
func bisectEarClip2D(pts [][2]float64) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}

	tris := make([][3]int, 0, n-2)
	maxIters := n * n
	for iter := 0; len(idx) > 3 && iter < maxIters; iter++ {
		m := len(idx)
		clipped := false
		for i := range m {
			prev := idx[(i+m-1)%m]
			curr := idx[i]
			next := idx[(i+1)%m]

			a, b, c := pts[prev], pts[curr], pts[next]
			cross := bisectCross2D(a, b, c)
			if cross <= bisectEarEps {
				continue
			}

			// Verify no other polygon vertex lies inside or on the triangle (a, b, c).
			hasInside := false
			for j := range m {
				vj := idx[j]
				if vj == prev || vj == curr || vj == next {
					continue
				}
				p := pts[vj]
				if bisectSamePt2D(p, a) || bisectSamePt2D(p, b) || bisectSamePt2D(p, c) {
					continue
				}
				if bisectPointInTri2D(p, a, b, c) {
					hasInside = true
					break
				}
			}
			if hasInside {
				continue
			}

			tris = append(tris, [3]int{prev, curr, next})
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}

		if !clipped {
			// Drop a collinear or zero-area vertex to unblock ear clipping if needed.
			dropped := false
			for i := range m {
				prev := idx[(i+m-1)%m]
				curr := idx[i]
				next := idx[(i+1)%m]
				if math.Abs(bisectCross2D(pts[prev], pts[curr], pts[next])) <= bisectEarEps {
					idx = append(idx[:i], idx[i+1:]...)
					dropped = true
					break
				}
			}
			if !dropped {
				// Final fallback: clip the most convex remaining vertex.
				bestI := 0
				bestCross := math.Inf(-1)
				for i := range m {
					prev := idx[(i+m-1)%m]
					curr := idx[i]
					next := idx[(i+1)%m]
					if cr := bisectCross2D(pts[prev], pts[curr], pts[next]); cr > bestCross {
						bestCross = cr
						bestI = i
					}
				}
				prev := idx[(bestI+m-1)%m]
				curr := idx[bestI]
				next := idx[(bestI+1)%m]
				if bestCross > 0 {
					tris = append(tris, [3]int{prev, curr, next})
				}
				idx = append(idx[:bestI], idx[bestI+1:]...)
			}
		}
	}

	if len(idx) == 3 {
		if bisectCross2D(pts[idx[0]], pts[idx[1]], pts[idx[2]]) > bisectEarEps {
			tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
		}
	}
	return tris
}

func bisectCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func bisectSamePt2D(a, b [2]float64) bool {
	return bisectDistSq2D(a, b) <= 1e-18
}

func bisectDistSq2D(a, b [2]float64) float64 {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	return dx*dx + dy*dy
}

func bisectPointInTri2D(p, a, b, c [2]float64) bool {
	// Works regardless of triangle winding (handles both CCW and CW).
	c1 := bisectCross2D(a, b, p)
	c2 := bisectCross2D(b, c, p)
	c3 := bisectCross2D(c, a, p)
	hasNeg := (c1 < -1e-12) || (c2 < -1e-12) || (c3 < -1e-12)
	hasPos := (c1 > 1e-12) || (c2 > 1e-12) || (c3 > 1e-12)
	return !(hasNeg && hasPos)
}

// --- Mesh compaction, merging, tangents & bounds helpers ---

func bisectCompactSeamMesh(sm *seamMesh) {
	n := len(sm.positions)
	if n == 0 {
		return
	}
	if len(sm.tris) == 0 {
		sm.positions = sm.positions[:0]
		if len(sm.normals) > 0 {
			sm.normals = sm.normals[:0]
		}
		if len(sm.uvs) > 0 {
			sm.uvs = sm.uvs[:0]
		}
		if len(sm.uv2s) > 0 {
			sm.uv2s = sm.uv2s[:0]
		}
		if len(sm.colors) > 0 {
			sm.colors = sm.colors[:0]
		}
		if len(sm.linearColors) > 0 {
			sm.linearColors = sm.linearColors[:0]
		}
		if len(sm.tangents) > 0 {
			sm.tangents = sm.tangents[:0]
		}
		if len(sm.vertexColors) > 0 {
			sm.vertexColors = sm.vertexColors[:0]
		}
		if sm.skin != nil {
			sm.skin.Joints = sm.skin.Joints[:0]
			sm.skin.Weights = sm.skin.Weights[:0]
		}
		return
	}

	used := make([]bool, n)
	for _, t := range sm.tris {
		used[t[0]] = true
		used[t[1]] = true
		used[t[2]] = true
	}

	remap := make([]uint32, n)
	newN := 0
	for i := range n {
		if used[i] {
			remap[i] = uint32(newN)
			newN++
		}
	}
	if newN == n {
		return
	}

	positions := make([]math3d.Vec3, 0, newN)
	var normals []math3d.Vec3
	var uvs, uv2s []math3d.Vec2
	var colors []core.Color
	var linearColors, tangents, vertexColors []math3d.Vec4
	var skin *scenemodel.PartSkin

	if len(sm.normals) == n {
		normals = make([]math3d.Vec3, 0, newN)
	}
	if len(sm.uvs) == n {
		uvs = make([]math3d.Vec2, 0, newN)
	}
	if len(sm.uv2s) == n {
		uv2s = make([]math3d.Vec2, 0, newN)
	}
	if len(sm.colors) == n {
		colors = make([]core.Color, 0, newN)
	}
	if len(sm.linearColors) == n {
		linearColors = make([]math3d.Vec4, 0, newN)
	}
	if len(sm.tangents) == n {
		tangents = make([]math3d.Vec4, 0, newN)
	}
	if len(sm.vertexColors) == n {
		vertexColors = make([]math3d.Vec4, 0, newN)
	}
	if sm.skin != nil && len(sm.skin.Joints) == n && len(sm.skin.Weights) == n {
		skin = &scenemodel.PartSkin{
			Joints:  make([][4]uint16, 0, newN),
			Weights: make([]math3d.Vec4, 0, newN),
		}
	}

	for i := range n {
		if !used[i] {
			continue
		}
		positions = append(positions, sm.positions[i])
		if normals != nil {
			normals = append(normals, sm.normals[i])
		}
		if uvs != nil {
			uvs = append(uvs, sm.uvs[i])
		}
		if uv2s != nil {
			uv2s = append(uv2s, sm.uv2s[i])
		}
		if colors != nil {
			colors = append(colors, sm.colors[i])
		}
		if linearColors != nil {
			linearColors = append(linearColors, sm.linearColors[i])
		}
		if tangents != nil {
			tangents = append(tangents, sm.tangents[i])
		}
		if vertexColors != nil {
			vertexColors = append(vertexColors, sm.vertexColors[i])
		}
		if skin != nil {
			skin.Joints = append(skin.Joints, sm.skin.Joints[i])
			skin.Weights = append(skin.Weights, sm.skin.Weights[i])
		}
	}

	for i := range sm.tris {
		sm.tris[i][0] = remap[sm.tris[i][0]]
		sm.tris[i][1] = remap[sm.tris[i][1]]
		sm.tris[i][2] = remap[sm.tris[i][2]]
	}

	sm.positions = positions
	sm.normals = normals
	sm.uvs = uvs
	sm.uv2s = uv2s
	sm.colors = colors
	sm.linearColors = linearColors
	sm.tangents = tangents
	sm.vertexColors = vertexColors
	sm.skin = skin
}

func bisectMergeSeamMeshes(a, b *seamMesh) seamMesh {
	if len(a.positions) == 0 {
		return *b
	}
	if len(b.positions) == 0 {
		return *a
	}
	base := uint32(len(a.positions))
	out := *a
	out.positions = append(out.positions, b.positions...)
	if len(out.normals) > 0 && len(b.normals) == len(b.positions) {
		out.normals = append(out.normals, b.normals...)
	}
	if len(out.uvs) > 0 && len(b.uvs) == len(b.positions) {
		out.uvs = append(out.uvs, b.uvs...)
	}
	if len(out.uv2s) > 0 && len(b.uv2s) == len(b.positions) {
		out.uv2s = append(out.uv2s, b.uv2s...)
	}
	if len(out.colors) > 0 && len(b.colors) == len(b.positions) {
		out.colors = append(out.colors, b.colors...)
	}
	if len(out.linearColors) > 0 && len(b.linearColors) == len(b.positions) {
		out.linearColors = append(out.linearColors, b.linearColors...)
	}
	if len(out.tangents) > 0 && len(b.tangents) == len(b.positions) {
		out.tangents = append(out.tangents, b.tangents...)
	}
	if len(out.vertexColors) > 0 && len(b.vertexColors) == len(b.positions) {
		out.vertexColors = append(out.vertexColors, b.vertexColors...)
	}
	if out.skin != nil && b.skin != nil {
		out.skin.Joints = append(out.skin.Joints, b.skin.Joints...)
		out.skin.Weights = append(out.skin.Weights, b.skin.Weights...)
	}
	for _, t := range b.tris {
		out.tris = append(out.tris, [3]uint32{t[0] + base, t[1] + base, t[2] + base})
	}
	return out
}

func bisectRefreshTangents(sm *seamMesh) {
	if len(sm.positions) == 0 || len(sm.tris) == 0 {
		return
	}
	if len(sm.normals) != len(sm.positions) || len(sm.uvs) != len(sm.positions) {
		return
	}
	tmp, _, _ := sm.toMesh()
	if err := generateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.positions) {
		sm.tangents = tmp.Tangents
	}
}

func bisectTranslatePositions(positions []math3d.Vec3, delta [3]float64) {
	dx, dy, dz := float32(delta[0]), float32(delta[1]), float32(delta[2])
	for i := range positions {
		positions[i].X += dx
		positions[i].Y += dy
		positions[i].Z += dz
	}
}

func bisectMeasureBounds(positions []math3d.Vec3, wm math3d.Mat4) (BisectBounds, bool) {
	if len(positions) == 0 {
		return BisectBounds{}, false
	}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	isIdentity := wm == math3d.Mat4Identity()
	for _, p := range positions {
		wp := p
		if !isIdentity {
			wp = wm.TransformPoint(p)
		}
		coords := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
		for k := range 3 {
			if coords[k] < bMin[k] {
				bMin[k] = coords[k]
			}
			if coords[k] > bMax[k] {
				bMax[k] = coords[k]
			}
		}
	}
	return BisectBounds{
		Min: bMin,
		Max: bMax,
		Size: [3]float64{
			bMax[0] - bMin[0],
			bMax[1] - bMin[1],
			bMax[2] - bMin[2],
		},
	}, true
}

func bisectMeasureBuiltBounds(b *scenemodel.Built, planeNormal [3]float64) (BisectBounds, bool, float64, float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	minProj := math.Inf(1)
	maxProj := math.Inf(-1)
	hasAny := false

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		isIdentity := wm == math3d.Mat4Identity()
		for pi := range d.Parts {
			for _, p := range d.Parts[pi].Mesh.Positions {
				wp := p
				if !isIdentity {
					wp = wm.TransformPoint(p)
				}
				coords := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				for k := range 3 {
					if coords[k] < bMin[k] {
						bMin[k] = coords[k]
					}
					if coords[k] > bMax[k] {
						bMax[k] = coords[k]
					}
				}
				proj := bisectDot(coords, planeNormal)
				if proj < minProj {
					minProj = proj
				}
				if proj > maxProj {
					maxProj = proj
				}
				hasAny = true
			}
		}
	}
	if !hasAny {
		return BisectBounds{}, false, 0, 0
	}
	return BisectBounds{
		Min: bMin,
		Max: bMax,
		Size: [3]float64{
			bMax[0] - bMin[0],
			bMax[1] - bMin[1],
			bMax[2] - bMin[2],
		},
	}, true, minProj, maxProj
}

// --- Vector math helpers ---

func bisectSignedDist(p math3d.Vec3, planePoint, planeNormal [3]float64) float64 {
	return (float64(p.X)-planePoint[0])*planeNormal[0] +
		(float64(p.Y)-planePoint[1])*planeNormal[1] +
		(float64(p.Z)-planePoint[2])*planeNormal[2]
}

func bisectDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func bisectCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func bisectVecLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func bisectNormalize(v [3]float64) [3]float64 {
	l := bisectVecLen(v)
	if l <= 1e-15 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func bisectScaleVec(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func bisectTriCross(a, b, c math3d.Vec3) [3]float64 {
	e1 := [3]float64{float64(b.X - a.X), float64(b.Y - a.Y), float64(b.Z - a.Z)}
	e2 := [3]float64{float64(c.X - a.X), float64(c.Y - a.Y), float64(c.Z - a.Z)}
	return bisectCross(e1, e2)
}

func bisectTriArea3D(a, b, c math3d.Vec3) float64 {
	return 0.5 * bisectVecLen(bisectTriCross(a, b, c))
}
