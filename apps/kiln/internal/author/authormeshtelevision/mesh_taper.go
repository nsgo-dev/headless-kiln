package authormeshtelevision

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtprDefaultAxis     = "y"
	mtprDefaultFactor   = 0.5
	mtprDefaultLimitMin = 0.0
	mtprDefaultLimitMax = 1.0
	mtprDefaultCurve    = "linear"
	mtprMinScale        = 0.001
	mtprWeldScale       = 1e5
	mtprEps             = 1e-12
)

// MeshTaperOptions configures TaperMeshBuilt and TaperMeshGLB.
type MeshTaperOptions struct {
	// Axis is the primary taper axis: "x", "y", or "z" (case-insensitive, default "y").
	Axis string
	// Factor controls cross-section scaling along Axis: scale = max(0.001, 1 + Factor*curve(t)) (default 0.5).
	Factor float64
	// LimitMin is the normalized lower deform bound along Axis in [0, LimitMax) (default 0.0).
	LimitMin float64
	// LimitMax is the normalized upper deform bound along Axis in (LimitMin, 1] (default 1.0).
	LimitMax float64
	// Curve selects the falloff profile: "linear", "smooth", "quadratic", or "bulge" (default "linear").
	Curve string
	// LockAxis optionally locks one transverse axis ("x", "y", or "z"; must differ from Axis).
	LockAxis string
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after tapering.
	RecomputeNormals bool
}

// DefaultMeshTaperOptions returns the default mesh taper options.
func DefaultMeshTaperOptions() MeshTaperOptions {
	return MeshTaperOptions{
		Axis:             mtprDefaultAxis,
		Factor:           mtprDefaultFactor,
		LimitMin:         mtprDefaultLimitMin,
		LimitMax:         mtprDefaultLimitMax,
		Curve:            mtprDefaultCurve,
		LockAxis:         "",
		RecomputeNormals: true,
	}
}

// ParseMeshTaperAxis validates and normalizes a single taper axis ("x", "y", or "z").
func ParseMeshTaperAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshtaper: axis %q must be x, y or z", s)
	}
}

// ParseMeshTaperCurve validates and normalizes a taper falloff curve name.
func ParseMeshTaperCurve(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "linear":
		return "linear", nil
	case "smooth":
		return "smooth", nil
	case "quadratic":
		return "quadratic", nil
	case "bulge":
		return "bulge", nil
	default:
		return "", fmt.Errorf("meshtaper: curve %q must be linear, smooth, quadratic or bulge", s)
	}
}

// ParseMeshTaperLockAxis validates an optional locked transverse axis against the primary taper axis.
func ParseMeshTaperLockAxis(axis, lock string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(lock))
	if trimmed == "" {
		return "", nil
	}
	parsedLock, err := ParseMeshTaperAxis(trimmed)
	if err != nil {
		return "", fmt.Errorf("meshtaper: lock-axis %q must be empty, x, y or z", lock)
	}
	parsedAxis, err := ParseMeshTaperAxis(axis)
	if err != nil {
		return "", err
	}
	if parsedLock == parsedAxis {
		return "", fmt.Errorf("meshtaper: lock-axis %q must differ from taper axis %q", parsedLock, parsedAxis)
	}
	return parsedLock, nil
}

// MeshTaperReport summarizes a TaperMeshBuilt or TaperMeshGLB run.
type MeshTaperReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Axis                string     `json:"axis"`
	Factor              float64    `json:"factor"`
	Curve               string     `json:"curve"`
	LimitMin            float64    `json:"limitMin"`
	LimitMax            float64    `json:"limitMax"`
	LockAxis            string     `json:"lockAxis,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mtprPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

type mtprPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mtprAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "y":
		return 1
	case "z":
		return 2
	default:
		return -1
	}
}

func mtprNormalizeOptions(o *MeshTaperOptions) (axisIdx, lockIdx int, err error) {
	if !mtprIsFiniteFloat(o.Factor) {
		return -1, -1, fmt.Errorf("meshtaper: factor must be finite, got %v", o.Factor)
	}
	if !mtprIsFiniteFloat(o.LimitMin) || !mtprIsFiniteFloat(o.LimitMax) {
		return -1, -1, fmt.Errorf("meshtaper: limit-min and limit-max must be finite, got [%v, %v]", o.LimitMin, o.LimitMax)
	}
	if o.LimitMin < 0 || o.LimitMax > 1 || o.LimitMin >= o.LimitMax {
		return -1, -1, fmt.Errorf("meshtaper: limits must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", o.LimitMin, o.LimitMax)
	}

	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = mtprDefaultAxis
	} else {
		axis, aErr := ParseMeshTaperAxis(o.Axis)
		if aErr != nil {
			return -1, -1, aErr
		}
		o.Axis = axis
	}

	if strings.TrimSpace(o.Curve) == "" {
		o.Curve = mtprDefaultCurve
	} else {
		curve, cErr := ParseMeshTaperCurve(o.Curve)
		if cErr != nil {
			return -1, -1, cErr
		}
		o.Curve = curve
	}

	lock, lErr := ParseMeshTaperLockAxis(o.Axis, o.LockAxis)
	if lErr != nil {
		return -1, -1, lErr
	}
	o.LockAxis = lock

	return mtprAxisIndex(o.Axis), mtprAxisIndex(o.LockAxis), nil
}

func mtprEvalCurve(curve string, t float64) float64 {
	switch curve {
	case "smooth":
		return t * t * (3.0 - 2.0*t)
	case "quadratic":
		return t * t
	case "bulge":
		return math.Sin(math.Pi * t)
	default: // "linear"
		return t
	}
}

// TaperMeshBuilt applies a SimpleDeform-style taper along opts.Axis to all visible
// drawable parts in b in place. Transverse cross-sections are scaled around the mesh's
// bounding-box center on the two transverse axes so symmetric props stay centered.
func TaperMeshBuilt(b *scenemodel.Built, opts MeshTaperOptions) (MeshTaperReport, error) {
	if b == nil {
		return MeshTaperReport{}, errors.New("meshtaper: nil built scene")
	}
	axisIdx, lockIdx, err := mtprNormalizeOptions(&opts)
	if err != nil {
		return MeshTaperReport{}, err
	}

	rep := MeshTaperReport{
		Axis:             opts.Axis,
		Factor:           mtprCleanZero64(opts.Factor),
		Curve:            opts.Curve,
		LimitMin:         mtprCleanZero64(opts.LimitMin),
		LimitMax:         mtprCleanZero64(opts.LimitMax),
		LockAxis:         opts.LockAxis,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mtprPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mtprNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := wm.Mat3().Inverse(); ok {
				invM3 = inv
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mtprPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				isIdentity:  isIdent,
				isLOD:       false,
				needTangent: needTan,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodNeedTan := len(lod.Mesh.Tangents) == len(lod.Mesh.Positions) && len(lod.Mesh.Tangents) > 0
				refs = append(refs, mtprPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}

	rep.PrimitivesProcessed = primaryPrims
	if len(refs) == 0 {
		return rep, nil
	}

	// Pass 1: collect world-space vertex positions and compute global primary bounding box.
	var origMin, origMax [3]float64
	hasOrigBounds := false

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.worldPos = make([][3]float64, n)
		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			ref.worldPos[i] = w64
			if !ref.isLOD && mtprIsFiniteVec3(wp) {
				mtprIncludeBounds(w64, &origMin, &origMax, &hasOrigBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	if !hasOrigBounds {
		return rep, nil
	}

	center := [3]float64{
		0.5 * (origMin[0] + origMax[0]),
		0.5 * (origMin[1] + origMax[1]),
		0.5 * (origMin[2] + origMax[2]),
	}
	span := origMax[axisIdx] - origMin[axisIdx]
	limitSpan := opts.LimitMax - opts.LimitMin

	// Pass 2: taper each vertex in world space, map delta back to local space, and collect bounds/metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	maxDisp := 0.0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, wp := range ref.worldPos {
			if !mtprIsFiniteFloat(wp[0]) || !mtprIsFiniteFloat(wp[1]) || !mtprIsFiniteFloat(wp[2]) {
				continue
			}

			t := 0.0
			if span > mtprEps {
				u := (wp[axisIdx] - origMin[axisIdx]) / span
				t = (u - opts.LimitMin) / limitSpan
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}

			c := mtprEvalCurve(opts.Curve, t)
			scale := 1.0 + opts.Factor*c
			if scale < mtprMinScale {
				scale = mtprMinScale
			}

			nw := wp
			for a := range 3 {
				if a == axisIdx || a == lockIdx {
					continue
				}
				nw[a] = center[a] + (wp[a]-center[a])*scale
			}

			dx, dy, dz := nw[0]-wp[0], nw[1]-wp[1], nw[2]-wp[2]
			if dx != 0 || dy != 0 || dz != 0 {
				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = dx, dy, dz
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(dx),
						Y: float32(dy),
						Z: float32(dz),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mtprCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mtprCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mtprCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mtprRecalcSmoothNormals(m)
			if ref.needTangent {
				mtprRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mtprIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mtprIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					ddx, ddy, ddz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(ddx*ddx + ddy*ddy + ddz*ddz)
					if dist > maxDisp {
						maxDisp = dist
					}
				}
			}
		}
	}

	rep.MaxDisplacement = mtprCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mtprCleanVec3_64(finalMin)
		rep.BoundsMax = mtprCleanVec3_64(finalMax)
	}
	return rep, nil
}

// TaperMeshGLB loads inPath, applies a SimpleDeform-style taper along opts.Axis,
// updates bounds and optionally recomputes normals, and writes the resulting GLB
// atomically to outPath.
func TaperMeshGLB(inPath, outPath string, opts MeshTaperOptions) (MeshTaperReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshTaperReport{}, errors.New("meshtaper: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshTaperReport{}, errors.New("meshtaper: output path is required")
	}
	if _, _, err := mtprNormalizeOptions(&opts); err != nil {
		return MeshTaperReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshTaperReport{}, fmt.Errorf("meshtaper: load %s: %s", inPath, d.Message)
			}
		}
		return MeshTaperReport{}, fmt.Errorf("meshtaper: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := TaperMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshTaperReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: mkdir: %w", err)
	}
	if err := mtprWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTaperReport{}, fmt.Errorf("meshtaper: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry and I/O helpers ---

func mtprNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mtprQuantizePos(x, y, z float64) mtprPosKey {
	return mtprPosKey{
		X: int64(math.Round(x * mtprWeldScale)),
		Y: int64(math.Round(y * mtprWeldScale)),
		Z: int64(math.Round(z * mtprWeldScale)),
	}
}

func mtprExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mtprTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mtprEps || !mtprIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mtprCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mtprEps || lv <= mtprEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func mtprRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mtprExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mtprPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mtprQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}

	acc := make([][3]float64, nextSpatial)
	fallback := make([][3]float64, nextSpatial)
	hasFallback := make([]bool, nextSpatial)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mtprTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mtprCornerAngle(p0, p1, p2),
			mtprCornerAngle(p1, p2, p0),
			mtprCornerAngle(p2, p0, p1),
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

	groupNorm := make([]math3d.Vec3, nextSpatial)
	for s := range nextSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mtprEps {
			groupNorm[s] = math3d.Vec3{
				X: mtprCleanZero32(float32(sx / l)),
				Y: mtprCleanZero32(float32(sy / l)),
				Z: mtprCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mtprCleanZero32(float32(fn[0])),
				Y: mtprCleanZero32(float32(fn[1])),
				Z: mtprCleanZero32(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		outNorm[i] = groupNorm[vertToSpatial[i]]
	}
	m.Normals = outNorm
}

func mtprRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mtprIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtprIsFiniteVec3(v math3d.Vec3) bool {
	return mtprIsFiniteFloat(float64(v.X)) &&
		mtprIsFiniteFloat(float64(v.Y)) &&
		mtprIsFiniteFloat(float64(v.Z))
}

func mtprCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtprCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtprCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mtprCleanZero64(v[0]),
		mtprCleanZero64(v[1]),
		mtprCleanZero64(v[2]),
	}
}

func mtprIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mtprWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshtaper-*.tmp")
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
