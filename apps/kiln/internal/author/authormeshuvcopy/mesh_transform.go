package authormeshuvcopy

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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtrnZeroEps = 1e-9
	mtrnMinLen  = 1e-12
	mtrnDetEps  = 1e-18
)

// MeshTransformOptions configures TransformMeshBuilt and TransformMeshGLB.
type MeshTransformOptions struct {
	// Translate shifts vertex positions by [x, y, z] after scale and rotation.
	Translate [3]float64
	// RotateDeg specifies XYZ Euler rotation angles in degrees applied after scale.
	RotateDeg [3]float64
	// Scale specifies per-axis scale multipliers [sx, sy, sz]; all axes must be non-zero.
	Scale [3]float64
	// AxisConvert selects a coordinate-system preset: none, z-up-to-y-up, y-up-to-z-up, or flip-z.
	AxisConvert string
	// Units selects a physical unit scaling preset: none, cm-to-m, mm-to-m, m-to-cm, or inch-to-m.
	Units string
	// Ground shifts the transformed mesh along Y so BoundsAfterMin[1] == 0.
	Ground bool
}

// DefaultMeshTransformOptions returns the identity mesh transform options.
func DefaultMeshTransformOptions() MeshTransformOptions {
	return MeshTransformOptions{
		Scale:       [3]float64{1, 1, 1},
		AxisConvert: "none",
		Units:       "none",
	}
}

// MeshTransformReport summarizes a TransformMeshBuilt or TransformMeshGLB run.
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
}

// ParseMeshTransformAxisConvert validates and canonicalizes an axis-conversion preset name.
func ParseMeshTransformAxisConvert(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "none", nil
	}
	switch v {
	case "none", "z-up-to-y-up", "y-up-to-z-up", "flip-z":
		return v, nil
	default:
		return "", fmt.Errorf("meshtransform: axis-convert %q must be none, z-up-to-y-up, y-up-to-z-up or flip-z", s)
	}
}

// ParseMeshTransformUnits validates and canonicalizes a unit-conversion preset name.
func ParseMeshTransformUnits(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "none", nil
	}
	switch v {
	case "none", "cm-to-m", "mm-to-m", "m-to-cm", "inch-to-m":
		return v, nil
	default:
		return "", fmt.Errorf("meshtransform: units %q must be none, cm-to-m, mm-to-m, m-to-cm or inch-to-m", s)
	}
}

func mtrnUnitsFactor(u string) float64 {
	switch u {
	case "cm-to-m":
		return 0.01
	case "mm-to-m":
		return 0.001
	case "m-to-cm":
		return 100.0
	case "inch-to-m":
		return 0.0254
	default:
		return 1.0
	}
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

	axes := [3]string{"x", "y", "z"}
	for i := range 3 {
		if !mtrnIsFiniteFloat(o.Translate[i]) {
			return fmt.Errorf("meshtransform: translate %s must be finite, got %v", axes[i], o.Translate[i])
		}
		if !mtrnIsFiniteFloat(o.RotateDeg[i]) {
			return fmt.Errorf("meshtransform: rotate %s must be finite, got %v", axes[i], o.RotateDeg[i])
		}
		if !mtrnIsFiniteFloat(o.Scale[i]) {
			return fmt.Errorf("meshtransform: scale %s must be finite, got %v", axes[i], o.Scale[i])
		}
		if math.Abs(o.Scale[i]) < mtrnZeroEps {
			return fmt.Errorf("meshtransform: scale %s must be non-zero (|s| >= %g), got %v", axes[i], mtrnZeroEps, o.Scale[i])
		}
	}
	return nil
}

func mtrnBuildLinear(opts MeshTransformOptions) (lin [3][3]float64, invT [3][3]float64, det float64, err error) {
	uf := mtrnUnitsFactor(opts.Units)
	mUnits := mtrnDiag3(uf, uf, uf)
	mAxis := mtrnAxisMatrix(opts.AxisConvert)
	mScale := mtrnDiag3(opts.Scale[0], opts.Scale[1], opts.Scale[2])
	mRot := mtrnEulerXYZ(opts.RotateDeg)

	// Order: Units -> AxisConvert -> Scale -> RotateDeg
	lin = mtrnMul3x3(mRot, mtrnMul3x3(mScale, mtrnMul3x3(mAxis, mUnits)))
	det = mtrnDet3(lin)
	if !mtrnIsFiniteFloat(det) || math.Abs(det) < mtrnDetEps {
		return [3][3]float64{}, [3][3]float64{}, 0, fmt.Errorf("meshtransform: degenerate transform matrix (det=%g)", det)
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
		return MeshTransformReport{}, errors.New("meshtransform: nil built scene")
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

	var afterMin, afterMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		mtrnTransformRenderMesh(&pr.part.Mesh, lin, invT, opts.Translate, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)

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
			mtrnTransformRenderMesh(&pr.part.LODs[li].Mesh, lin, invT, opts.Translate, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
		}
	}

	if opts.Ground && hasAfter && afterMin[1] != 0 {
		dy := -afterMin[1]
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

// TransformMeshGLB loads inPath, bakes the configured transform and coordinate-system
// conversion into all mesh geometry, and writes the resulting deterministic GLB
// atomically to outPath.
func TransformMeshGLB(inPath, outPath string, opts MeshTransformOptions) (MeshTransformReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshTransformReport{}, errors.New("meshtransform: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshTransformReport{}, errors.New("meshtransform: output path is required")
	}
	if err := mtrnNormalizeOptions(&opts); err != nil {
		return MeshTransformReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshTransformReport{}, fmt.Errorf("meshtransform: load %s: %s", inPath, d.Message)
			}
		}
		return MeshTransformReport{}, fmt.Errorf("meshtransform: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := TransformMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshTransformReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: mkdir: %w", err)
	}
	if err := mtrnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTransformReport{}, fmt.Errorf("meshtransform: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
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

func mtrnDiag3(x, y, z float64) [3][3]float64 {
	return [3][3]float64{
		{x, 0, 0},
		{0, y, 0},
		{0, 0, z},
	}
}

func mtrnAxisMatrix(axis string) [3][3]float64 {
	switch axis {
	case "z-up-to-y-up":
		// -90 deg around X: (x, y, z) -> (x, z, -y)
		return [3][3]float64{
			{1, 0, 0},
			{0, 0, 1},
			{0, -1, 0},
		}
	case "y-up-to-z-up":
		// +90 deg around X: (x, y, z) -> (x, -z, y)
		return [3][3]float64{
			{1, 0, 0},
			{0, 0, -1},
			{0, 1, 0},
		}
	case "flip-z":
		return [3][3]float64{
			{1, 0, 0},
			{0, 1, 0},
			{0, 0, -1},
		}
	default:
		return mtrnDiag3(1, 1, 1)
	}
}

func mtrnSinCosDeg(deg float64) (float64, float64) {
	rem := math.Mod(deg, 360)
	if rem < 0 {
		rem += 360
	}
	switch rem {
	case 0:
		return 0, 1
	case 90:
		return 1, 0
	case 180:
		return 0, -1
	case 270:
		return -1, 0
	}
	rad := deg * math.Pi / 180.0
	return math.Sin(rad), math.Cos(rad)
}

func mtrnEulerXYZ(deg [3]float64) [3][3]float64 {
	sx, cx := mtrnSinCosDeg(deg[0])
	sy, cy := mtrnSinCosDeg(deg[1])
	sz, cz := mtrnSinCosDeg(deg[2])

	rx := [3][3]float64{
		{1, 0, 0},
		{0, cx, -sx},
		{0, sx, cx},
	}
	ry := [3][3]float64{
		{cy, 0, sy},
		{0, 1, 0},
		{-sy, 0, cy},
	}
	rz := [3][3]float64{
		{cz, -sz, 0},
		{sz, cz, 0},
		{0, 0, 1},
	}
	return mtrnMul3x3(rz, mtrnMul3x3(ry, rx))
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

func mtrnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshtransform-*.tmp")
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
