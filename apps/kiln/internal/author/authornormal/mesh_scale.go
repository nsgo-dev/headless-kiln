package authornormal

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
	msclZeroEps = 1e-9
	msclMinLen  = 1e-12
)

// MeshScaleUnit selects a physical unit conversion factor multiplied into the scale.
type MeshScaleUnit string

const (
	// MeshScaleUnitNone applies no unit conversion (factor 1.0).
	MeshScaleUnitNone MeshScaleUnit = "none"
	// MeshScaleUnitCMToM converts centimetres to metres (factor 0.01).
	MeshScaleUnitCMToM MeshScaleUnit = "cm-to-m"
	// MeshScaleUnitMMToM converts millimetres to metres (factor 0.001).
	MeshScaleUnitMMToM MeshScaleUnit = "mm-to-m"
	// MeshScaleUnitInchToM converts inches to metres (factor 0.0254).
	MeshScaleUnitInchToM MeshScaleUnit = "inch-to-m"
	// MeshScaleUnitFtToM converts feet to metres (factor 0.3048).
	MeshScaleUnitFtToM MeshScaleUnit = "ft-to-m"
	// MeshScaleUnitMToCM converts metres to centimetres (factor 100.0).
	MeshScaleUnitMToCM MeshScaleUnit = "m-to-cm"
	// MeshScaleUnitMToMM converts metres to millimetres (factor 1000.0).
	MeshScaleUnitMToMM MeshScaleUnit = "m-to-mm"
)

// MeshScaleUnits returns all supported unit conversion presets in canonical order.
func MeshScaleUnits() []MeshScaleUnit {
	return []MeshScaleUnit{
		MeshScaleUnitNone,
		MeshScaleUnitCMToM,
		MeshScaleUnitMMToM,
		MeshScaleUnitInchToM,
		MeshScaleUnitFtToM,
		MeshScaleUnitMToCM,
		MeshScaleUnitMToMM,
	}
}

// ParseMeshScaleUnit parses a unit conversion preset name.
func ParseMeshScaleUnit(s string) (MeshScaleUnit, error) {
	switch MeshScaleUnit(strings.ToLower(strings.TrimSpace(s))) {
	case MeshScaleUnitNone:
		return MeshScaleUnitNone, nil
	case MeshScaleUnitCMToM:
		return MeshScaleUnitCMToM, nil
	case MeshScaleUnitMMToM:
		return MeshScaleUnitMMToM, nil
	case MeshScaleUnitInchToM:
		return MeshScaleUnitInchToM, nil
	case MeshScaleUnitFtToM:
		return MeshScaleUnitFtToM, nil
	case MeshScaleUnitMToCM:
		return MeshScaleUnitMToCM, nil
	case MeshScaleUnitMToMM:
		return MeshScaleUnitMToMM, nil
	default:
		return "", fmt.Errorf("meshscale: unit %q must be none, cm-to-m, mm-to-m, inch-to-m, ft-to-m, m-to-cm or m-to-mm", s)
	}
}

// MeshScalePivot selects the fixed reference point around which vertices are scaled.
type MeshScalePivot string

const (
	// MeshScalePivotOrigin scales around the world origin (0, 0, 0).
	MeshScalePivotOrigin MeshScalePivot = "origin"
	// MeshScalePivotCenter scales around the global bounding-box center.
	MeshScalePivotCenter MeshScalePivot = "center"
	// MeshScalePivotBottomCenter scales around the global bounding-box bottom center.
	MeshScalePivotBottomCenter MeshScalePivot = "bottom-center"
)

// MeshScalePivots returns all supported scale pivot modes in canonical order.
func MeshScalePivots() []MeshScalePivot {
	return []MeshScalePivot{
		MeshScalePivotOrigin,
		MeshScalePivotCenter,
		MeshScalePivotBottomCenter,
	}
}

// ParseMeshScalePivot parses a scale pivot mode name.
func ParseMeshScalePivot(s string) (MeshScalePivot, error) {
	switch MeshScalePivot(strings.ToLower(strings.TrimSpace(s))) {
	case MeshScalePivotOrigin:
		return MeshScalePivotOrigin, nil
	case MeshScalePivotCenter:
		return MeshScalePivotCenter, nil
	case MeshScalePivotBottomCenter:
		return MeshScalePivotBottomCenter, nil
	default:
		return "", fmt.Errorf("meshscale: pivot %q must be origin, center or bottom-center", s)
	}
}

// MeshScaleOptions configures ScaleMeshBuilt and ScaleMeshGLB.
type MeshScaleOptions struct {
	// Unit selects a physical unit conversion factor multiplied into each axis (default none).
	Unit MeshScaleUnit
	// Pivot selects the fixed point around which vertices are scaled (default origin).
	Pivot MeshScalePivot
	// Scale is the uniform scale multiplier applied to axes without an explicit override (default 1.0).
	Scale float64
	// SX, SY, SZ optionally override Scale on individual axes when HasSX, HasSY, HasSZ are true.
	SX, SY, SZ          float64
	HasSX, HasSY, HasSZ bool
}

// DefaultMeshScaleOptions returns the default mesh scaling options.
func DefaultMeshScaleOptions() MeshScaleOptions {
	return MeshScaleOptions{
		Unit:  MeshScaleUnitNone,
		Pivot: MeshScalePivotOrigin,
		Scale: 1.0,
	}
}

// MeshScaleReport summarizes a ScaleMeshBuilt or ScaleMeshGLB run.
type MeshScaleReport struct {
	Input          string         `json:"input,omitempty"`
	Output         string         `json:"output,omitempty"`
	Unit           MeshScaleUnit  `json:"unit"`
	Pivot          MeshScalePivot `json:"pivot"`
	PivotPoint     [3]float64     `json:"pivotPoint"`
	AppliedScale   [3]float64     `json:"appliedScale"`
	WindingFlipped bool           `json:"windingFlipped"`
	Vertices       int            `json:"vertices"`
	Triangles      int            `json:"triangles"`
	Primitives     int            `json:"primitives"`
	BoundsBefore   [2][3]float64  `json:"boundsBefore"`
	BoundsAfter    [2][3]float64  `json:"boundsAfter"`
	// RigKept says the input's skins and clips were kept by scaling its nodes, keys and bind matrices along with the vertices.
	RigKept bool `json:"rigKept,omitempty"`
}

func msclUnitFactor(u MeshScaleUnit) float64 {
	switch u {
	case MeshScaleUnitCMToM:
		return 0.01
	case MeshScaleUnitMMToM:
		return 0.001
	case MeshScaleUnitInchToM:
		return 0.0254
	case MeshScaleUnitFtToM:
		return 0.3048
	case MeshScaleUnitMToCM:
		return 100.0
	case MeshScaleUnitMToMM:
		return 1000.0
	default:
		return 1.0
	}
}

func msclNormalizeOptions(o *MeshScaleOptions) ([3]float64, error) {
	if strings.TrimSpace(string(o.Unit)) == "" {
		o.Unit = MeshScaleUnitNone
	} else {
		u, err := ParseMeshScaleUnit(string(o.Unit))
		if err != nil {
			return [3]float64{}, err
		}
		o.Unit = u
	}

	if strings.TrimSpace(string(o.Pivot)) == "" {
		o.Pivot = MeshScalePivotOrigin
	} else {
		p, err := ParseMeshScalePivot(string(o.Pivot))
		if err != nil {
			return [3]float64{}, err
		}
		o.Pivot = p
	}

	if !msclIsFiniteFloat(o.Scale) {
		return [3]float64{}, fmt.Errorf("meshscale: scale must be finite, got %v", o.Scale)
	}
	if o.HasSX && !msclIsFiniteFloat(o.SX) {
		return [3]float64{}, fmt.Errorf("meshscale: sx must be finite, got %v", o.SX)
	}
	if o.HasSY && !msclIsFiniteFloat(o.SY) {
		return [3]float64{}, fmt.Errorf("meshscale: sy must be finite, got %v", o.SY)
	}
	if o.HasSZ && !msclIsFiniteFloat(o.SZ) {
		return [3]float64{}, fmt.Errorf("meshscale: sz must be finite, got %v", o.SZ)
	}

	uf := msclUnitFactor(o.Unit)
	ax := o.Scale
	if o.HasSX {
		ax = o.SX
	}
	ay := o.Scale
	if o.HasSY {
		ay = o.SY
	}
	az := o.Scale
	if o.HasSZ {
		az = o.SZ
	}

	eff := [3]float64{
		msclCleanZero64(uf * ax),
		msclCleanZero64(uf * ay),
		msclCleanZero64(uf * az),
	}
	for i, name := range [3]string{"x", "y", "z"} {
		if !msclIsFiniteFloat(eff[i]) {
			return [3]float64{}, fmt.Errorf("meshscale: effective %s scale is not finite", name)
		}
		if math.Abs(eff[i]) < msclZeroEps {
			return [3]float64{}, fmt.Errorf("meshscale: effective %s scale must be non-zero (|s| >= %g), got %v", name, msclZeroEps, eff[i])
		}
	}
	return eff, nil
}

type msclPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

// ScaleMeshBuilt bakes uniform, non-uniform, unit-conversion, or mirroring scale
// into all mesh geometry in b in place. Normals are transformed by the inverse-transpose
// and renormalized, tangents are transformed by the forward scale and renormalized,
// and negative-determinant scales flip triangle winding and tangent handedness so
// mirrored meshes never render inside-out. UVs, vertex colors, materials, and skinning
// weights/joints are preserved.
func ScaleMeshBuilt(b *scenemodel.Built, opts MeshScaleOptions) (MeshScaleReport, error) {
	if b == nil {
		return MeshScaleReport{}, errors.New("meshscale: nil built scene")
	}
	scale, err := msclNormalizeOptions(&opts)
	if err != nil {
		return MeshScaleReport{}, err
	}

	det := scale[0] * scale[1] * scale[2]
	flipWinding := det < 0

	rep := MeshScaleReport{
		Unit:           opts.Unit,
		Pivot:          opts.Pivot,
		AppliedScale:   scale,
		WindingFlipped: flipWinding,
	}

	ident := math3d.Mat4Identity()
	prims := make([]msclPrimRef, 0)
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
				if msclIsFiniteVec3(wp) {
					msclIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &gMin, &gMax, &hasGlobal)
				}
			}
			prims = append(prims, msclPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
			totalVerts += n
			totalTris += msclTriCount(&p.Mesh)
		}
	}

	rep.Vertices = totalVerts
	rep.Triangles = totalTris
	rep.Primitives = len(prims)
	if !hasGlobal || len(prims) == 0 {
		return rep, nil
	}

	rep.BoundsBefore = [2][3]float64{gMin, gMax}

	pivot := msclComputePivot(opts.Pivot, gMin, gMax)
	rep.PivotPoint = [3]float64{
		msclCleanZero64(pivot[0]),
		msclCleanZero64(pivot[1]),
		msclCleanZero64(pivot[2]),
	}

	var afterMin, afterMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		msclScaleRenderMesh(&pr.part.Mesh, scale, pivot, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)

		for _, pos := range pr.part.Mesh.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if msclIsFiniteVec3(wp) {
				msclIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}

		// Keep LOD meshes consistent with the primary mesh.
		for li := range pr.part.LODs {
			msclScaleRenderMesh(&pr.part.LODs[li].Mesh, scale, pivot, flipWinding, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
		}
	}

	if hasAfter {
		rep.BoundsAfter = [2][3]float64{afterMin, afterMax}
	} else {
		rep.BoundsAfter = rep.BoundsBefore
	}
	return rep, nil
}

// ScaleMeshGLB loads inPath, applies the configured unit conversion and per-axis
// scaling around the chosen pivot, and writes the resulting deterministic GLB
// atomically to outPath.
func ScaleMeshGLB(inPath, outPath string, opts MeshScaleOptions) (MeshScaleReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshScaleReport{}, errors.New("meshscale: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshScaleReport{}, errors.New("meshscale: output path is required")
	}
	if _, err := msclNormalizeOptions(&opts); err != nil {
		return MeshScaleReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshScaleReport{}, fmt.Errorf("meshscale: load %s: %s", inPath, d.Message)
			}
		}
		return MeshScaleReport{}, fmt.Errorf("meshscale: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ScaleMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshScaleReport{}, err
	}

	rig, err := LoadRigInput(absIn)
	if err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: read %s: %w", inPath, err)
	}
	var glbBytes []byte
	if rig != nil {
		s := rep.AppliedScale
		if s[0] != s[1] || s[1] != s[2] || s[0] <= 0 {
			return MeshScaleReport{}, fmt.Errorf("meshscale: %s is %s, which a non-uniform or mirroring scale would break; scale it uniformly or rescale it with kiln pose rescale", inPath, rig.Describe())
		}
		// Scaling about the pivot is a uniform scale about the origin followed by (1-s)*pivot.
		var shift [3]float64
		for k := range 3 {
			shift[k] = (1 - s[0]) * rep.PivotPoint[k]
		}
		if glbBytes, err = rig.Transform(s[0], false, 0, shift); err != nil {
			return MeshScaleReport{}, fmt.Errorf("meshscale: %w", err)
		}
		rep.RigKept = true
	} else if glbBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims); err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: mkdir: %w", err)
	}
	if err := msclWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshScaleReport{}, fmt.Errorf("meshscale: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func msclScaleRenderMesh(
	m *render3d.Mesh,
	scale, pivot [3]float64,
	flipWinding bool,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) {
	useWM := hasWM && hasInvWM
	invScale := [3]float64{1.0 / scale[0], 1.0 / scale[1], 1.0 / scale[2]}

	// 1. Scale positions around pivot.
	for i, pos := range m.Positions {
		if useWM {
			wp := wm.TransformPoint(pos)
			sw := math3d.Vec3{
				X: float32(pivot[0] + (float64(wp.X)-pivot[0])*scale[0]),
				Y: float32(pivot[1] + (float64(wp.Y)-pivot[1])*scale[1]),
				Z: float32(pivot[2] + (float64(wp.Z)-pivot[2])*scale[2]),
			}
			lp := invWM.TransformPoint(sw)
			m.Positions[i] = math3d.Vec3{
				X: msclCleanZero(lp.X),
				Y: msclCleanZero(lp.Y),
				Z: msclCleanZero(lp.Z),
			}
		} else {
			m.Positions[i] = math3d.Vec3{
				X: msclCleanZero(float32(pivot[0] + (float64(pos.X)-pivot[0])*scale[0])),
				Y: msclCleanZero(float32(pivot[1] + (float64(pos.Y)-pivot[1])*scale[1])),
				Z: msclCleanZero(float32(pivot[2] + (float64(pos.Z)-pivot[2])*scale[2])),
			}
		}
	}

	// 2. Transform normals by the inverse-transpose (nx/sx, ny/sy, nz/sz) and renormalize.
	for i, n := range m.Normals {
		nv := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		if useWM {
			wn := msclMulMat3Transpose(invWM, nv)
			sn := [3]float64{wn[0] * invScale[0], wn[1] * invScale[1], wn[2] * invScale[2]}
			nv = msclMulMat3Transpose(wm, sn)
		} else {
			nv = [3]float64{nv[0] * invScale[0], nv[1] * invScale[1], nv[2] * invScale[2]}
		}
		if unit, ok := msclNormalize64(nv); ok {
			m.Normals[i] = math3d.Vec3{
				X: msclCleanZero(float32(unit[0])),
				Y: msclCleanZero(float32(unit[1])),
				Z: msclCleanZero(float32(unit[2])),
			}
		}
	}

	// 3. Transform tangent XYZ by forward scale (tx*sx, ty*sy, tz*sz), renormalize, and flip W on mirroring.
	for i, tan := range m.Tangents {
		tv := [3]float64{float64(tan.X), float64(tan.Y), float64(tan.Z)}
		if useWM {
			wt := msclMulMat3(wm, tv)
			st := [3]float64{wt[0] * scale[0], wt[1] * scale[1], wt[2] * scale[2]}
			tv = msclMulMat3(invWM, st)
		} else {
			tv = [3]float64{tv[0] * scale[0], tv[1] * scale[1], tv[2] * scale[2]}
		}
		w := tan.W
		if flipWinding {
			w = -w
		}
		if unit, ok := msclNormalize64(tv); ok {
			m.Tangents[i] = math3d.Vec4{
				X: msclCleanZero(float32(unit[0])),
				Y: msclCleanZero(float32(unit[1])),
				Z: msclCleanZero(float32(unit[2])),
				W: msclCleanZero(w),
			}
		} else if flipWinding {
			m.Tangents[i].W = msclCleanZero(w)
		}
	}

	// 4. Flip triangle winding when determinant is negative so mirrored meshes stay outward-facing.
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

func msclComputePivot(mode MeshScalePivot, bMin, bMax [3]float64) [3]float64 {
	cx := 0.5 * (bMin[0] + bMax[0])
	cy := 0.5 * (bMin[1] + bMax[1])
	cz := 0.5 * (bMin[2] + bMax[2])
	switch mode {
	case MeshScalePivotCenter:
		return [3]float64{cx, cy, cz}
	case MeshScalePivotBottomCenter:
		return [3]float64{cx, bMin[1], cz}
	default: // MeshScalePivotOrigin
		return [3]float64{0, 0, 0}
	}
}

func msclTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func msclMulMat3(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[4])*v[1] + float64(m[8])*v[2],
		float64(m[1])*v[0] + float64(m[5])*v[1] + float64(m[9])*v[2],
		float64(m[2])*v[0] + float64(m[6])*v[1] + float64(m[10])*v[2],
	}
}

func msclMulMat3Transpose(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[1])*v[1] + float64(m[2])*v[2],
		float64(m[4])*v[0] + float64(m[5])*v[1] + float64(m[6])*v[2],
		float64(m[8])*v[0] + float64(m[9])*v[1] + float64(m[10])*v[2],
	}
}

func msclNormalize64(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if !msclIsFiniteFloat(l) || l < msclMinLen {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func msclIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msclIsFiniteVec3(v math3d.Vec3) bool {
	return msclIsFiniteFloat(float64(v.X)) &&
		msclIsFiniteFloat(float64(v.Y)) &&
		msclIsFiniteFloat(float64(v.Z))
}

func msclCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func msclCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msclIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func msclWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshscale-*.tmp")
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
