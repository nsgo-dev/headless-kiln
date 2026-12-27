package authormeshuvcopy

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtrnZeroEps = 1e-9
	mtrnMinLen  = 1e-12
	mtrnDetEps  = 1e-18
)

// MeshTransformOptions configures TransformMeshBuilt.
type MeshTransformOptions struct {
	// Translate shifts vertex positions by [x, y, z] after scale and rotation.
	Translate [3]float64
	// RotateDeg specifies XYZ Euler rotation angles in degrees applied after scale.
	RotateDeg [3]float64
	// Scale specifies per-axis scale multipliers [sx, sy, sz]; all axes must be non-zero.
	Scale [3]float64
	// AxisConvert selects a coordinate-system or cardinal-turn preset of authorcore.AxisConvertPresets.
	AxisConvert string
	// Units selects a physical unit scaling preset of authorcore.UnitPresets.
	Units string
	// Pivot is the point the scale and rotation keep fixed: origin (default), center or bottom-center of the bounding box before the transform.
	Pivot string
	// Ground shifts the transformed mesh along Y so BoundsAfterMin[1] == 0.
	Ground bool
}

// DefaultMeshTransformOptions returns the identity mesh transform options.
func DefaultMeshTransformOptions() MeshTransformOptions {
	return MeshTransformOptions{
		Scale:       [3]float64{1, 1, 1},
		AxisConvert: "none",
		Units:       "none",
		Pivot:       MeshTransformPivotOrigin,
	}
}

// MeshTransformReport summarizes a TransformMeshBuilt run.
type MeshTransformReport struct {
	Input           string     `json:"input,omitempty"`
	Output          string     `json:"output,omitempty"`
	Vertices        int        `json:"vertices"`
	Triangles       int        `json:"triangles"`
	Primitives      int        `json:"primitives"`
	WindingFlipped  bool       `json:"windingFlipped"`
	Determinant     float64    `json:"determinant"`
	BoundsBeforeMin [3]float64 `json:"boundsBeforeMin"`
	BoundsBeforeMax [3]float64 `json:"boundsBeforeMax"`
	BoundsAfterMin  [3]float64 `json:"boundsAfterMin"`
	BoundsAfterMax  [3]float64 `json:"boundsAfterMax"`
	// Pivot and PivotPoint name the fixed point of the scale and rotation when it is not the origin.
	Pivot      string      `json:"pivot,omitempty"`
	PivotPoint *[3]float64 `json:"pivotPoint,omitempty"`
	// RigKept says the input's skins and clips were kept by transforming its nodes, keys and bind matrices along with the vertices.
	RigKept bool `json:"rigKept,omitempty"`
}

// Fixed points of the scale and rotation for MeshTransformOptions.Pivot.
const (
	MeshTransformPivotOrigin       = "origin"
	MeshTransformPivotCenter       = "center"
	MeshTransformPivotBottomCenter = "bottom-center"
)

// ParseMeshTransformPivot validates and canonicalizes a pivot name.
func ParseMeshTransformPivot(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "":
		return MeshTransformPivotOrigin, nil
	case MeshTransformPivotOrigin, MeshTransformPivotCenter, MeshTransformPivotBottomCenter:
		return v, nil
	default:
		return "", fmt.Errorf("pivot: pivot %q must be origin, center or bottom-center", s)
	}
}

// ParseMeshTransformAxisConvert validates and canonicalizes an axis-conversion preset name, one of authorcore.AxisConvertPresets.
func ParseMeshTransformAxisConvert(s string) (string, error) {
	name, _, err := authorcore.ParseAxisConvert(s)
	if err != nil {
		return "", fmt.Errorf("pivot: %w", err)
	}
	return name, nil
}

// ParseMeshTransformUnits validates and canonicalizes a unit-conversion preset name, one of authorcore.UnitPresets.
func ParseMeshTransformUnits(s string) (string, error) {
	name, _, err := authorcore.ParseUnitPreset(s)
	if err != nil {
		return "", fmt.Errorf("pivot: %w", err)
	}
	return name, nil
}

func mtrnNormalizeOptions(o *MeshTransformOptions) error {
	axis, err := ParseMeshTransformAxisConvert(o.AxisConvert)
	if err != nil {
		return err
	}
	o.AxisConvert = axis

	units, err := ParseMeshTransformUnits(o.Units)
	if err != nil {
		return err
	}
	o.Units = units

	pivot, err := ParseMeshTransformPivot(o.Pivot)
	if err != nil {
		return err
	}
	o.Pivot = pivot

	axes := [3]string{"x", "y", "z"}
	for i := range 3 {
		if !mtrnIsFiniteFloat(o.Translate[i]) {
			return fmt.Errorf("pivot: translate %s must be finite, got %v", axes[i], o.Translate[i])
		}
		if !mtrnIsFiniteFloat(o.RotateDeg[i]) {
			return fmt.Errorf("pivot: rotate %s must be finite, got %v", axes[i], o.RotateDeg[i])
		}
		if !mtrnIsFiniteFloat(o.Scale[i]) {
			return fmt.Errorf("pivot: scale %s must be finite, got %v", axes[i], o.Scale[i])
		}
		if math.Abs(o.Scale[i]) < mtrnZeroEps {
			return fmt.Errorf("pivot: scale %s must be non-zero (|s| >= %g), got %v", axes[i], mtrnZeroEps, o.Scale[i])
		}
	}
	return nil
}

func mtrnBuildLinear(opts MeshTransformOptions) (lin [3][3]float64, invT [3][3]float64, det float64, err error) {
	_, uf, err := authorcore.ParseUnitPreset(opts.Units)
	if err != nil {
		return lin, invT, det, err
	}
	mUnits := mtrnDiag3(uf, uf, uf)
	_, mAxis, err := authorcore.ParseAxisConvert(opts.AxisConvert)
	if err != nil {
		return lin, invT, det, err
	}
	mScale := mtrnDiag3(opts.Scale[0], opts.Scale[1], opts.Scale[2])
	mRot := authorcore.EulerXYZ(opts.RotateDeg)

	// Order: Units -> AxisConvert -> Scale -> RotateDeg
	lin = mtrnMul3x3(mRot, mtrnMul3x3(mScale, mtrnMul3x3(mAxis, mUnits)))
	det = mtrnDet3(lin)
	if !mtrnIsFiniteFloat(det) || math.Abs(det) < mtrnDetEps {
		return [3][3]float64{}, [3][3]float64{}, 0, fmt.Errorf("pivot: degenerate transform matrix (det=%g)", det)
	}
	invT = mtrnInvTranspose3(lin, det)
	return lin, invT, mtrnCleanZero64(det), nil
}

type mtrnPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

// TransformMeshBuilt bakes unit scaling, coordinate-system conversion, per-axis scale,
// XYZ Euler rotation, translation, and optional grounding into all mesh geometry in b
// in place. Normals are transformed by the inverse-transpose of the linear matrix and
// renormalized, tangents are transformed by the linear matrix with handedness flipped
// when det < 0, and triangle winding is reversed whenever det < 0.
func TransformMeshBuilt(b *scenemodel.Built, opts MeshTransformOptions) (MeshTransformReport, error) {
	if b == nil {
		return MeshTransformReport{}, errors.New("pivot: nil built scene")
	}
	if err := mtrnNormalizeOptions(&opts); err != nil {
		return MeshTransformReport{}, err
	}

	lin, invT, det, err := mtrnBuildLinear(opts)
	if err != nil {
		return MeshTransformReport{}, err
	}
	flipWinding := det < 0

	rep := MeshTransformReport{
		WindingFlipped: flipWinding,
		Determinant:    det,
	}

	ident := math3d.Mat4Identity()
	prims := make([]mtrnPrimRef, 0)
	totalVerts := 0
	totalTris := 0
	var gMin, gMax [3]float64
	hasGlobal := false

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
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if mtrnIsFiniteVec3(wp) {
					mtrnIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &gMin, &gMax, &hasGlobal)
				}
			}
			prims = append(prims, mtrnPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
			totalVerts += n
			totalTris += mtrnTriCount(&p.Mesh)
		}
	}

	rep.Vertices = totalVerts
	rep.Triangles = totalTris
	rep.Primitives = len(prims)
	if !hasGlobal || len(prims) == 0 {
		return rep, nil
	}

	rep.BoundsBeforeMin = mtrnCleanVec3_64(gMin)
	rep.BoundsBeforeMax = mtrnCleanVec3_64(gMax)

	// Holding the pivot c fixed turns p' = L*p + t into p' = L*(p - c) + c + t, the same affine map with t + c - L*c as its translation.
	translate := opts.Translate
	if opts.Pivot != MeshTransformPivotOrigin {
		c := mtrnPivotPoint(opts.Pivot, gMin, gMax)
		lc := mtrnMul3x3Vec(lin, c)
		for k := range 3 {
			translate[k] += c[k] - lc[k]
		}
		pp := mtrnCleanVec3_64(c)
		rep.Pivot = opts.Pivot
		rep.PivotPoint = &pp
	}

	var afterMin, afterMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		mtrnTransformRenderMesh(&pr.part.Mesh, lin, invT, translate, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)

		for _, pos := range pr.part.Mesh.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if mtrnIsFiniteVec3(wp) {
				mtrnIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}

		for li := range pr.part.LODs {
			mtrnTransformRenderMesh(&pr.part.LODs[li].Mesh, lin, invT, translate, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
		}
	}

	if opts.Ground && hasAfter && afterMin[1] != 0 {
		dy := -afterMin[1]
		translate[1] += dy
		afterMin, afterMax = [3]float64{}, [3]float64{}
		hasAfter = false
		for pi := range prims {
			pr := &prims[pi]
			mtrnShiftYRenderMesh(&pr.part.Mesh, dy, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			for _, pos := range pr.part.Mesh.Positions {
				wp := pos
				if pr.hasWM {
					wp = pr.wm.TransformPoint(pos)
				}
				if mtrnIsFiniteVec3(wp) {
					mtrnIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
				}
			}
			for li := range pr.part.LODs {
				mtrnShiftYRenderMesh(&pr.part.LODs[li].Mesh, dy, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			}
		}
	}

	if hasAfter {
		rep.BoundsAfterMin = mtrnCleanVec3_64(afterMin)
		rep.BoundsAfterMax = mtrnCleanVec3_64(afterMax)
	} else {
		rep.BoundsAfterMin = rep.BoundsBeforeMin
		rep.BoundsAfterMax = rep.BoundsBeforeMax
	}
	return rep, nil
}

func mtrnTransformRenderMesh(
	m *render3d.Mesh,
	lin, invT [3][3]float64,
	translate [3]float64,
	flipWinding bool,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) {
	useWM := hasWM && hasInvWM

	// 1. Transform positions by affine matrix M.
	for i, pos := range m.Positions {
		if useWM {
			wp := wm.TransformPoint(pos)
			tp := mtrnMul3x3Vec(lin, [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)})
			sw := math3d.Vec3{
				X: float32(tp[0] + translate[0]),
				Y: float32(tp[1] + translate[1]),
				Z: float32(tp[2] + translate[2]),
			}
			lp := invWM.TransformPoint(sw)
			m.Positions[i] = math3d.Vec3{
				X: mtrnCleanZero(lp.X),
				Y: mtrnCleanZero(lp.Y),
				Z: mtrnCleanZero(lp.Z),
			}
		} else {
			tp := mtrnMul3x3Vec(lin, [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)})
			m.Positions[i] = math3d.Vec3{
				X: mtrnCleanZero(float32(tp[0] + translate[0])),
				Y: mtrnCleanZero(float32(tp[1] + translate[1])),
				Z: mtrnCleanZero(float32(tp[2] + translate[2])),
			}
		}
	}

	// 2. Transform normals by normalize(invTranspose(M_3x3) * N).
	for i, n := range m.Normals {
		nv := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		if useWM {
			wn := mtrnMulMat4Upper3Transpose(invWM, nv)
			tn := mtrnMul3x3Vec(invT, wn)
			nv = mtrnMulMat4Upper3Transpose(wm, tn)
		} else {
			nv = mtrnMul3x3Vec(invT, nv)
		}
		if unit, ok := mtrnNormalize64(nv); ok {
			m.Normals[i] = math3d.Vec3{
				X: mtrnCleanZero(float32(unit[0])),
				Y: mtrnCleanZero(float32(unit[1])),
				Z: mtrnCleanZero(float32(unit[2])),
			}
		}
	}

	// 3. Transform tangents by normalize(M_3x3 * T.xyz), negating W when det < 0.
	for i, tan := range m.Tangents {
		tv := [3]float64{float64(tan.X), float64(tan.Y), float64(tan.Z)}
		if useWM {
			wt := mtrnMulMat4Upper3(wm, tv)
			tt := mtrnMul3x3Vec(lin, wt)
			tv = mtrnMulMat4Upper3(invWM, tt)
		} else {
			tv = mtrnMul3x3Vec(lin, tv)
		}
		w := tan.W
		if flipWinding {
			w = -w
		}
		if unit, ok := mtrnNormalize64(tv); ok {
			m.Tangents[i] = math3d.Vec4{
				X: mtrnCleanZero(float32(unit[0])),
				Y: mtrnCleanZero(float32(unit[1])),
				Z: mtrnCleanZero(float32(unit[2])),
				W: mtrnCleanZero(w),
			}
		} else if flipWinding {
			m.Tangents[i].W = mtrnCleanZero(w)
		}
	}

	// 4. Reverse triangle winding whenever det(M_3x3) < 0 so front faces remain outward.
	if flipWinding {
		if len(m.Indices) >= 3 {
			for i := 0; i+2 < len(m.Indices); i += 3 {
				m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
			}
		} else if len(m.Indices) == 0 && len(m.Positions) >= 3 {
			tc := len(m.Positions) / 3
			m.Indices = make([]uint32, tc*3)
			for t := range tc {
				base := uint32(t * 3)
				m.Indices[t*3] = base
				m.Indices[t*3+1] = base + 2
				m.Indices[t*3+2] = base + 1
			}
		}
	}
}

func mtrnShiftYRenderMesh(
	m *render3d.Mesh,
	dy float64,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) {
	useWM := hasWM && hasInvWM
	for i, pos := range m.Positions {
		if useWM {
			wp := wm.TransformPoint(pos)
			wp.Y = float32(float64(wp.Y) + dy)
			lp := invWM.TransformPoint(wp)
			m.Positions[i] = math3d.Vec3{
				X: mtrnCleanZero(lp.X),
				Y: mtrnCleanZero(lp.Y),
				Z: mtrnCleanZero(lp.Z),
			}
		} else {
			m.Positions[i].Y = mtrnCleanZero(float32(float64(pos.Y) + dy))
		}
	}
}

// mtrnPivotPoint returns the fixed point of the named pivot for a bounding box.
func mtrnPivotPoint(pivot string, bMin, bMax [3]float64) [3]float64 {
	cx, cz := 0.5*(bMin[0]+bMax[0]), 0.5*(bMin[2]+bMax[2])
	switch pivot {
	case MeshTransformPivotCenter:
		return [3]float64{cx, 0.5 * (bMin[1] + bMax[1]), cz}
	case MeshTransformPivotBottomCenter:
		return [3]float64{cx, bMin[1], cz}
	default:
		return [3]float64{}
	}
}

func mtrnDiag3(x, y, z float64) [3][3]float64 {
	return [3][3]float64{
		{x, 0, 0},
		{0, y, 0},
		{0, 0, z},
	}
}

func mtrnMul3x3(a, b [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for r := range 3 {
		for c := range 3 {
			out[r][c] = a[r][0]*b[0][c] + a[r][1]*b[1][c] + a[r][2]*b[2][c]
		}
	}
	return out
}

func mtrnMul3x3Vec(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func mtrnDet3(m [3][3]float64) float64 {
	return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) -
		m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) +
		m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
}

// mtrnInvTranspose3 returns (m^{-1})^T = cofactor(m) / det(m).
func mtrnInvTranspose3(m [3][3]float64, det float64) [3][3]float64 {
	invDet := 1.0 / det
	return [3][3]float64{
		{
			(m[1][1]*m[2][2] - m[1][2]*m[2][1]) * invDet,
			-(m[1][0]*m[2][2] - m[1][2]*m[2][0]) * invDet,
			(m[1][0]*m[2][1] - m[1][1]*m[2][0]) * invDet,
		},
		{
			-(m[0][1]*m[2][2] - m[0][2]*m[2][1]) * invDet,
			(m[0][0]*m[2][2] - m[0][2]*m[2][0]) * invDet,
			-(m[0][0]*m[2][1] - m[0][1]*m[2][0]) * invDet,
		},
		{
			(m[0][1]*m[1][2] - m[0][2]*m[1][1]) * invDet,
			-(m[0][0]*m[1][2] - m[0][2]*m[1][0]) * invDet,
			(m[0][0]*m[1][1] - m[0][1]*m[1][0]) * invDet,
		},
	}
}

func mtrnMulMat4Upper3(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[4])*v[1] + float64(m[8])*v[2],
		float64(m[1])*v[0] + float64(m[5])*v[1] + float64(m[9])*v[2],
		float64(m[2])*v[0] + float64(m[6])*v[1] + float64(m[10])*v[2],
	}
}

func mtrnMulMat4Upper3Transpose(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[1])*v[1] + float64(m[2])*v[2],
		float64(m[4])*v[0] + float64(m[5])*v[1] + float64(m[6])*v[2],
		float64(m[8])*v[0] + float64(m[9])*v[1] + float64(m[10])*v[2],
	}
}

func mtrnTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mtrnNormalize64(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if !mtrnIsFiniteFloat(l) || l < mtrnMinLen {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mtrnIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrnIsFiniteVec3(v math3d.Vec3) bool {
	return mtrnIsFiniteFloat(float64(v.X)) &&
		mtrnIsFiniteFloat(float64(v.Y)) &&
		mtrnIsFiniteFloat(float64(v.Z))
}

func mtrnCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtrnCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtrnCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mtrnCleanZero64(v[0]),
		mtrnCleanZero64(v[1]),
		mtrnCleanZero64(v[2]),
	}
}

func mtrnIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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
