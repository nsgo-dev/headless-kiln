package authormeshshrinkwrap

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

// MeshRotPreset selects a built-in coordinate-system or cardinal-axis rotation
// applied before any explicit Euler angles.
type MeshRotPreset string

const (
	// MeshRotPresetNone applies no preset rotation (identity).
	MeshRotPresetNone MeshRotPreset = "none"
	// MeshRotPresetZUpToYUp rotates -90 degrees around X so Z-up assets stand upright in glTF Y-up.
	MeshRotPresetZUpToYUp MeshRotPreset = "z-up-to-y-up"
	// MeshRotPresetYUpToZUp rotates +90 degrees around X to convert glTF Y-up assets to Z-up.
	MeshRotPresetYUpToZUp MeshRotPreset = "y-up-to-z-up"
	// MeshRotPresetFlipFront rotates 180 degrees around Y to turn -Z-facing assets to +Z.
	MeshRotPresetFlipFront MeshRotPreset = "flip-front"
	// MeshRotPresetQuarterY rotates +90 degrees around Y.
	MeshRotPresetQuarterY MeshRotPreset = "quarter-y"
	// MeshRotPresetNegQuarterY rotates -90 degrees around Y.
	MeshRotPresetNegQuarterY MeshRotPreset = "neg-quarter-y"
)

// MeshRotPresets returns all supported rotation presets in canonical order.
func MeshRotPresets() []MeshRotPreset {
	return []MeshRotPreset{
		MeshRotPresetNone,
		MeshRotPresetZUpToYUp,
		MeshRotPresetYUpToZUp,
		MeshRotPresetFlipFront,
		MeshRotPresetQuarterY,
		MeshRotPresetNegQuarterY,
	}
}

// ParseMeshRotPreset parses a rotation preset name.
func ParseMeshRotPreset(s string) (MeshRotPreset, error) {
	switch MeshRotPreset(strings.ToLower(strings.TrimSpace(s))) {
	case MeshRotPresetNone:
		return MeshRotPresetNone, nil
	case MeshRotPresetZUpToYUp:
		return MeshRotPresetZUpToYUp, nil
	case MeshRotPresetYUpToZUp:
		return MeshRotPresetYUpToZUp, nil
	case MeshRotPresetFlipFront:
		return MeshRotPresetFlipFront, nil
	case MeshRotPresetQuarterY:
		return MeshRotPresetQuarterY, nil
	case MeshRotPresetNegQuarterY:
		return MeshRotPresetNegQuarterY, nil
	default:
		return "", fmt.Errorf("meshrot: preset %q must be none, z-up-to-y-up, y-up-to-z-up, flip-front, quarter-y or neg-quarter-y", s)
	}
}

// MeshRotPivot selects the pivot point around which vertex positions are rotated.
type MeshRotPivot string

const (
	// MeshRotPivotOrigin rotates vertices around the world origin (0, 0, 0).
	MeshRotPivotOrigin MeshRotPivot = "origin"
	// MeshRotPivotCenter rotates vertices around the bounding-box center.
	MeshRotPivotCenter MeshRotPivot = "center"
	// MeshRotPivotBottomCenter rotates vertices around the bounding-box bottom center.
	MeshRotPivotBottomCenter MeshRotPivot = "bottom-center"
)

// MeshRotPivots returns all supported rotation pivots in canonical order.
func MeshRotPivots() []MeshRotPivot {
	return []MeshRotPivot{
		MeshRotPivotOrigin,
		MeshRotPivotCenter,
		MeshRotPivotBottomCenter,
	}
}

// ParseMeshRotPivot parses a rotation pivot name.
func ParseMeshRotPivot(s string) (MeshRotPivot, error) {
	switch MeshRotPivot(strings.ToLower(strings.TrimSpace(s))) {
	case MeshRotPivotOrigin:
		return MeshRotPivotOrigin, nil
	case MeshRotPivotCenter:
		return MeshRotPivotCenter, nil
	case MeshRotPivotBottomCenter:
		return MeshRotPivotBottomCenter, nil
	default:
		return "", fmt.Errorf("meshrot: pivot %q must be origin, center or bottom-center", s)
	}
}

// MeshRotOptions configures RotateMeshBuilt and RotateMeshGLB.
type MeshRotOptions struct {
	// Preset selects a built-in rotation applied before Euler angles (default none).
	Preset MeshRotPreset
	// RX, RY, RZ specify extrinsic XYZ Euler rotation angles in degrees applied after Preset.
	RX, RY, RZ float64
	// Pivot selects the pivot point around which positions rotate (default origin).
	Pivot MeshRotPivot
}

// DefaultMeshRotOptions returns the default mesh rotation options.
func DefaultMeshRotOptions() MeshRotOptions {
	return MeshRotOptions{
		Preset: MeshRotPresetNone,
		Pivot:  MeshRotPivotOrigin,
	}
}

// MeshRotReport summarizes a RotateMeshBuilt or RotateMeshGLB run.
type MeshRotReport struct {
	Input      string        `json:"input,omitempty"`
	Output     string        `json:"output,omitempty"`
	Preset     MeshRotPreset `json:"preset"`
	EulerDeg   [3]float64    `json:"eulerDeg"`
	Pivot      MeshRotPivot  `json:"pivot"`
	PivotPoint [3]float64    `json:"pivotPoint"`
	Vertices   int           `json:"vertices"`
	Triangles  int           `json:"triangles"`
	Primitives int           `json:"primitives"`
	MinBefore  [3]float64    `json:"minBefore"`
	MaxBefore  [3]float64    `json:"maxBefore"`
	MinAfter   [3]float64    `json:"minAfter"`
	MaxAfter   [3]float64    `json:"maxAfter"`
}

// mrotMat3 is a row-major 3x3 matrix for orthogonal rotation composition.
type mrotMat3 [9]float64

func mrotMat3Identity() mrotMat3 {
	return mrotMat3{
		1, 0, 0,
		0, 1, 0,
		0, 0, 1,
	}
}

func mrotMul3(a, b mrotMat3) mrotMat3 {
	var out mrotMat3
	for r := range 3 {
		for c := range 3 {
			out[r*3+c] = a[r*3+0]*b[0*3+c] + a[r*3+1]*b[1*3+c] + a[r*3+2]*b[2*3+c]
		}
	}
	return out
}

func mrotApply3(m mrotMat3, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mrotSinCosDeg(deg float64) (float64, float64) {
	rem := math.Mod(deg, 360.0)
	if rem < 0 {
		rem += 360.0
	}
	switch {
	case math.Abs(rem) < 1e-12 || math.Abs(rem-360.0) < 1e-12:
		return 0, 1
	case math.Abs(rem-90.0) < 1e-12:
		return 1, 0
	case math.Abs(rem-180.0) < 1e-12:
		return 0, -1
	case math.Abs(rem-270.0) < 1e-12:
		return -1, 0
	default:
		rad := deg * math.Pi / 180.0
		return math.Sin(rad), math.Cos(rad)
	}
}

func mrotRotX(deg float64) mrotMat3 {
	s, c := mrotSinCosDeg(deg)
	return mrotMat3{
		1, 0, 0,
		0, c, -s,
		0, s, c,
	}
}

func mrotRotY(deg float64) mrotMat3 {
	s, c := mrotSinCosDeg(deg)
	return mrotMat3{
		c, 0, s,
		0, 1, 0,
		-s, 0, c,
	}
}

func mrotRotZ(deg float64) mrotMat3 {
	s, c := mrotSinCosDeg(deg)
	return mrotMat3{
		c, -s, 0,
		s, c, 0,
		0, 0, 1,
	}
}

func mrotPresetMatrix(preset MeshRotPreset) mrotMat3 {
	switch preset {
	case MeshRotPresetZUpToYUp:
		return mrotRotX(-90)
	case MeshRotPresetYUpToZUp:
		return mrotRotX(90)
	case MeshRotPresetFlipFront:
		return mrotRotY(180)
	case MeshRotPresetQuarterY:
		return mrotRotY(90)
	case MeshRotPresetNegQuarterY:
		return mrotRotY(-90)
	default:
		return mrotMat3Identity()
	}
}

// mrotComposeMatrix composes the preset rotation first, followed by extrinsic XYZ Euler rotations:
// R = Rz(rz) * Ry(ry) * Rx(rx) * R_preset.
func mrotComposeMatrix(opts MeshRotOptions) mrotMat3 {
	rPreset := mrotPresetMatrix(opts.Preset)
	rEuler := mrotMul3(mrotRotZ(opts.RZ), mrotMul3(mrotRotY(opts.RY), mrotRotX(opts.RX)))
	return mrotMul3(rEuler, rPreset)
}

func mrotIsIdentity(m mrotMat3) bool {
	ident := mrotMat3Identity()
	for i := range 9 {
		if math.Abs(m[i]-ident[i]) > 1e-12 {
			return false
		}
	}
	return true
}

func mrotNormalizeOptions(o *MeshRotOptions) error {
	if strings.TrimSpace(string(o.Preset)) == "" {
		o.Preset = MeshRotPresetNone
	} else {
		p, err := ParseMeshRotPreset(string(o.Preset))
		if err != nil {
			return err
		}
		o.Preset = p
	}
	if strings.TrimSpace(string(o.Pivot)) == "" {
		o.Pivot = MeshRotPivotOrigin
	} else {
		pv, err := ParseMeshRotPivot(string(o.Pivot))
		if err != nil {
			return err
		}
		o.Pivot = pv
	}
	if !mrotIsFiniteFloat(o.RX) || !mrotIsFiniteFloat(o.RY) || !mrotIsFiniteFloat(o.RZ) {
		return fmt.Errorf("meshrot: euler angles must be finite, got (%v, %v, %v)", o.RX, o.RY, o.RZ)
	}
	return nil
}

type mrotPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
	worldPos [][3]float64
}

// RotateMeshBuilt rotates all mesh vertices, normals, and tangent XYZ directions in b
// in place by the composed preset + extrinsic XYZ Euler rotation around the chosen pivot,
// preserving UVs, vertex colors, materials, skinning weights/joints, tangent handedness w,
// and triangle winding.
func RotateMeshBuilt(b *scenemodel.Built, opts MeshRotOptions) (MeshRotReport, error) {
	if b == nil {
		return MeshRotReport{}, errors.New("meshrot: nil built scene")
	}
	if err := mrotNormalizeOptions(&opts); err != nil {
		return MeshRotReport{}, err
	}

	rep := MeshRotReport{
		Preset: opts.Preset,
		EulerDeg: [3]float64{
			mrotCleanZero64(opts.RX),
			mrotCleanZero64(opts.RY),
			mrotCleanZero64(opts.RZ),
		},
		Pivot: opts.Pivot,
	}

	ident := math3d.Mat4Identity()
	prims := make([]mrotPrimRef, 0)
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
			wpos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wpos[i] = v
				if mrotIsFiniteVec3(wp) {
					mrotIncludeBounds(v, &gMin, &gMax, &hasGlobal)
				}
			}
			prims = append(prims, mrotPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
				worldPos: wpos,
			})
			totalVerts += n
			totalTris += mrotTriCount(&p.Mesh)
		}
	}

	rep.Vertices = totalVerts
	rep.Triangles = totalTris
	rep.Primitives = len(prims)
	if !hasGlobal || len(prims) == 0 {
		return rep, nil
	}

	rep.MinBefore = mrotCleanVec3_64(gMin)
	rep.MaxBefore = mrotCleanVec3_64(gMax)

	pivotPt := mrotComputePivot(opts.Pivot, gMin, gMax)
	rep.PivotPoint = mrotCleanVec3_64(pivotPt)

	rotMat := mrotComposeMatrix(opts)
	isIdent := mrotIsIdentity(rotMat)

	var afterMin, afterMax [3]float64
	hasAfter := false

	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh
		if !isIdent {
			mrotRotateMeshData(m, pr.worldPos, rotMat, pivotPt, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			for li := range pr.part.LODs {
				lod := &pr.part.LODs[li]
				lodWPos := make([][3]float64, len(lod.Mesh.Positions))
				for i, pos := range lod.Mesh.Positions {
					wp := pos
					if pr.hasWM {
						wp = pr.wm.TransformPoint(pos)
					}
					lodWPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				}
				mrotRotateMeshData(&lod.Mesh, lodWPos, rotMat, pivotPt, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			}
		}

		for i := range m.Positions {
			wp := m.Positions[i]
			if pr.hasWM {
				wp = pr.wm.TransformPoint(wp)
			}
			if mrotIsFiniteVec3(wp) {
				mrotIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfter)
			}
		}
	}

	if hasAfter {
		rep.MinAfter = mrotCleanVec3_64(afterMin)
		rep.MaxAfter = mrotCleanVec3_64(afterMax)
	} else {
		rep.MinAfter = rep.MinBefore
		rep.MaxAfter = rep.MaxBefore
	}
	return rep, nil
}

// RotateMeshGLB loads inPath, applies the composed preset and Euler rotation around the
// chosen pivot, and writes the resulting deterministic GLB atomically to outPath.
func RotateMeshGLB(inPath, outPath string, opts MeshRotOptions) (MeshRotReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshRotReport{}, errors.New("meshrot: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshRotReport{}, errors.New("meshrot: output path is required")
	}
	if err := mrotNormalizeOptions(&opts); err != nil {
		return MeshRotReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshRotReport{}, fmt.Errorf("meshrot: load %s: %s", inPath, d.Message)
			}
		}
		return MeshRotReport{}, fmt.Errorf("meshrot: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := RotateMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshRotReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: mkdir: %w", err)
	}
	if err := mrotWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRotReport{}, fmt.Errorf("meshrot: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mrotRotateMeshData(
	m *render3d.Mesh,
	worldPos [][3]float64,
	rotMat mrotMat3,
	pivot [3]float64,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) {
	n := len(m.Positions)
	for i := range n {
		rel := [3]float64{
			worldPos[i][0] - pivot[0],
			worldPos[i][1] - pivot[1],
			worldPos[i][2] - pivot[2],
		}
		rot := mrotApply3(rotMat, rel)
		newWorld := math3d.Vec3{
			X: float32(rot[0] + pivot[0]),
			Y: float32(rot[1] + pivot[1]),
			Z: float32(rot[2] + pivot[2]),
		}
		if hasWM && hasInvWM {
			lp := invWM.TransformPoint(newWorld)
			m.Positions[i] = math3d.Vec3{
				X: mrotCleanZero(lp.X),
				Y: mrotCleanZero(lp.Y),
				Z: mrotCleanZero(lp.Z),
			}
		} else {
			m.Positions[i] = math3d.Vec3{
				X: mrotCleanZero(newWorld.X),
				Y: mrotCleanZero(newWorld.Y),
				Z: mrotCleanZero(newWorld.Z),
			}
		}
	}

	var wm3, invWM3, wm3T, invWM3T mrotMat3
	if hasWM && hasInvWM {
		wm3 = mrotUpper3(wm)
		invWM3 = mrotUpper3(invWM)
		wm3T = mrotTranspose3(wm3)
		invWM3T = mrotTranspose3(invWM3)
	}

	if len(m.Normals) == n {
		for i, norm := range m.Normals {
			v := [3]float64{float64(norm.X), float64(norm.Y), float64(norm.Z)}
			if !mrotIsFinite3(v) {
				continue
			}
			var out [3]float64
			if hasWM && hasInvWM {
				wn := mrotApply3(invWM3T, v)
				rn := mrotApply3(rotMat, wn)
				out = mrotApply3(wm3T, rn)
			} else {
				out = mrotApply3(rotMat, v)
			}
			if unit, ok := mrotNormalize3(out); ok {
				m.Normals[i] = math3d.Vec3{
					X: mrotCleanZero(float32(unit[0])),
					Y: mrotCleanZero(float32(unit[1])),
					Z: mrotCleanZero(float32(unit[2])),
				}
			}
		}
	}

	if len(m.Tangents) == n {
		for i, tan := range m.Tangents {
			v := [3]float64{float64(tan.X), float64(tan.Y), float64(tan.Z)}
			if !mrotIsFinite3(v) {
				continue
			}
			var out [3]float64
			if hasWM && hasInvWM {
				wt := mrotApply3(wm3, v)
				rt := mrotApply3(rotMat, wt)
				out = mrotApply3(invWM3, rt)
			} else {
				out = mrotApply3(rotMat, v)
			}
			if unit, ok := mrotNormalize3(out); ok {
				m.Tangents[i] = math3d.Vec4{
					X: mrotCleanZero(float32(unit[0])),
					Y: mrotCleanZero(float32(unit[1])),
					Z: mrotCleanZero(float32(unit[2])),
					W: tan.W,
				}
			}
		}
	}
}

// mrotUpper3 extracts the upper-left 3x3 linear part of a column-major math3d.Mat4
// into a row-major mrotMat3.
func mrotUpper3(m math3d.Mat4) mrotMat3 {
	return mrotMat3{
		float64(m[0]), float64(m[4]), float64(m[8]),
		float64(m[1]), float64(m[5]), float64(m[9]),
		float64(m[2]), float64(m[6]), float64(m[10]),
	}
}

func mrotTranspose3(m mrotMat3) mrotMat3 {
	return mrotMat3{
		m[0], m[3], m[6],
		m[1], m[4], m[7],
		m[2], m[5], m[8],
	}
}

func mrotComputePivot(pivot MeshRotPivot, bMin, bMax [3]float64) [3]float64 {
	cx := 0.5 * (bMin[0] + bMax[0])
	cy := 0.5 * (bMin[1] + bMax[1])
	cz := 0.5 * (bMin[2] + bMax[2])
	switch pivot {
	case MeshRotPivotCenter:
		return [3]float64{cx, cy, cz}
	case MeshRotPivotBottomCenter:
		return [3]float64{cx, bMin[1], cz}
	default: // MeshRotPivotOrigin
		return [3]float64{0, 0, 0}
	}
}

func mrotTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mrotNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || !mrotIsFiniteFloat(l) {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func mrotIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrotIsFinite3(v [3]float64) bool {
	return mrotIsFiniteFloat(v[0]) && mrotIsFiniteFloat(v[1]) && mrotIsFiniteFloat(v[2])
}

func mrotIsFiniteVec3(v math3d.Vec3) bool {
	return mrotIsFiniteFloat(float64(v.X)) &&
		mrotIsFiniteFloat(float64(v.Y)) &&
		mrotIsFiniteFloat(float64(v.Z))
}

func mrotCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mrotCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mrotCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mrotCleanZero64(v[0]),
		mrotCleanZero64(v[1]),
		mrotCleanZero64(v[2]),
	}
}

func mrotIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mrotWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshrot-*.tmp")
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
