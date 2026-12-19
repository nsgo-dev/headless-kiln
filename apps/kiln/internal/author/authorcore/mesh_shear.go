package authorcore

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
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mshrDefaultFactor = 0.5
	mshrMaxAngleDeg   = 85.0
	mshrWeldScale     = 1e5
	mshrEps           = 1e-12
)

// MeshShearOptions configures ShearMeshBuilt and ShearMeshGLB.
type MeshShearOptions struct {
	// Axis is the driving coordinate axis ("x", "y", or "z", case-insensitive, default "y").
	// Vertex displacement is proportional to position along Axis.
	Axis string
	// ShearAxis is the perpendicular axis along which vertices are displaced ("x", "y", or "z").
	// When empty, defaults to "x" for Axis="y" or "z", and "y" for Axis="x". Must differ from Axis.
	ShearAxis string
	// Factor is the shear slope tan(angle) (default 0.5; 1.0 produces a 45-degree miter).
	Factor float64
	// Angle optionally specifies the shear angle in degrees within (-85, 85).
	// When non-zero, Factor is overridden with tan(Angle * pi / 180).
	Angle float64
	// Pivot sets the zero-displacement reference plane along Axis: "min" (default), "center", or "origin".
	Pivot string
	// LimitMin and LimitMax define Blender-style deform limits along Axis in [0, 1] with LimitMin < LimitMax.
	LimitMin float64
	LimitMax float64
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after shearing.
	RecomputeNormals bool
}

// DefaultMeshShearOptions returns the default Blender-style shear deformer options.
func DefaultMeshShearOptions() MeshShearOptions {
	return MeshShearOptions{
		Axis:             "y",
		ShearAxis:        "x",
		Factor:           mshrDefaultFactor,
		Pivot:            "min",
		LimitMin:         0.0,
		LimitMax:         1.0,
		RecomputeNormals: true,
	}
}

// ParseMeshShearAxis validates and normalizes a single axis name ("x", "y", or "z").
func ParseMeshShearAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshshear: axis %q must be x, y or z", s)
	}
}

// ParseMeshShearPivot validates and normalizes a shear pivot mode ("min", "center", or "origin").
func ParseMeshShearPivot(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "min":
		return "min", nil
	case "center":
		return "center", nil
	case "origin":
		return "origin", nil
	default:
		return "", fmt.Errorf("meshshear: pivot %q must be min, center or origin", s)
	}
}

// MeshShearReport summarizes a ShearMeshBuilt or ShearMeshGLB run.
type MeshShearReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Axis                string     `json:"axis"`
	ShearAxis           string     `json:"shearAxis"`
	Factor              float64    `json:"factor"`
	Pivot               string     `json:"pivot"`
	LimitMin            float64    `json:"limitMin"`
	LimitMax            float64    `json:"limitMax"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
}

func mshrDefaultPerpAxis(axis string) string {
	switch axis {
	case "x":
		return "y"
	default:
		return "x"
	}
}

func mshrAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "y":
		return 1
	default:
		return 2
	}
}

func mshrNormalizeOptions(o *MeshShearOptions) (axisIdx, shearIdx int, err error) {
	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = "y"
	} else {
		ax, err := ParseMeshShearAxis(o.Axis)
		if err != nil {
			return 0, 0, err
		}
		o.Axis = ax
	}

	if strings.TrimSpace(o.ShearAxis) == "" {
		o.ShearAxis = mshrDefaultPerpAxis(o.Axis)
	} else {
		sa, err := ParseMeshShearAxis(o.ShearAxis)
		if err != nil {
			return 0, 0, fmt.Errorf("meshshear: shear axis %q must be x, y or z", o.ShearAxis)
		}
		o.ShearAxis = sa
	}

	if o.Axis == o.ShearAxis {
		return 0, 0, fmt.Errorf("meshshear: shear axis %q must differ from driving axis %q", o.ShearAxis, o.Axis)
	}

	if !mshrIsFiniteFloat(o.Factor) {
		return 0, 0, fmt.Errorf("meshshear: factor must be finite, got %v", o.Factor)
	}
	if !mshrIsFiniteFloat(o.Angle) || math.Abs(o.Angle) >= mshrMaxAngleDeg {
		return 0, 0, fmt.Errorf("meshshear: angle must be finite and within (-85, 85) degrees, got %v", o.Angle)
	}
	if o.Angle != 0 {
		o.Factor = math.Tan(o.Angle * math.Pi / 180.0)
	}

	if strings.TrimSpace(o.Pivot) == "" {
		o.Pivot = "min"
	} else {
		piv, err := ParseMeshShearPivot(o.Pivot)
		if err != nil {
			return 0, 0, err
		}
		o.Pivot = piv
	}

	if !mshrIsFiniteFloat(o.LimitMin) || !mshrIsFiniteFloat(o.LimitMax) {
		return 0, 0, fmt.Errorf("meshshear: limits must be finite, got [%v, %v]", o.LimitMin, o.LimitMax)
	}
	if o.LimitMin == 0 && o.LimitMax == 0 {
		o.LimitMax = 1.0
	}
	if o.LimitMin < 0 || o.LimitMax > 1 || o.LimitMin >= o.LimitMax {
		return 0, 0, fmt.Errorf("meshshear: limits must satisfy 0 <= limitMin < limitMax <= 1, got [%v, %v]", o.LimitMin, o.LimitMax)
	}

	return mshrAxisIndex(o.Axis), mshrAxisIndex(o.ShearAxis), nil
}

type mshrPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mshrPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

// ShearMeshBuilt applies a Blender-style linear shear deformation to all visible
// drawable parts in b in place.
func ShearMeshBuilt(b *scenemodel.Built, opts MeshShearOptions) (MeshShearReport, error) {
	if b == nil {
		return MeshShearReport{}, errors.New("meshshear: nil built scene")
	}
	axisIdx, shearIdx, err := mshrNormalizeOptions(&opts)
	if err != nil {
		return MeshShearReport{}, err
	}

	rep := MeshShearReport{
		Axis:             opts.Axis,
		ShearAxis:        opts.ShearAxis,
		Factor:           mshrCleanZero64(opts.Factor),
		Pivot:            opts.Pivot,
		LimitMin:         mshrCleanZero64(opts.LimitMin),
		LimitMax:         mshrCleanZero64(opts.LimitMax),
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mshrPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mshrNodeVisible(d.Node) {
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
			refs = append(refs, mshrPartRef{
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
				refs = append(refs, mshrPartRef{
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

	// Pass 1: collect world-space vertex positions and compute bounding range along the driving axis.
	minA := math.Inf(1)
	maxA := math.Inf(-1)
	hasRange := false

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
			if !ref.isLOD && mshrIsFiniteFloat(w64[axisIdx]) {
				if !hasRange {
					minA = w64[axisIdx]
					maxA = w64[axisIdx]
					hasRange = true
				} else {
					if w64[axisIdx] < minA {
						minA = w64[axisIdx]
					}
					if w64[axisIdx] > maxA {
						maxA = w64[axisIdx]
					}
				}
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	if !hasRange {
		minA, maxA = 0, 0
	}
	spanA := maxA - minA
	bandMin := minA + opts.LimitMin*spanA
	bandMax := minA + opts.LimitMax*spanA

	var pivotA float64
	switch opts.Pivot {
	case "min":
		pivotA = bandMin
	case "center":
		pivotA = 0.5 * (bandMin + bandMax)
	case "origin":
		pivotA = 0.0
	}

	// Pass 2: apply shear displacement, optionally recompute normals, and measure bounds.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	maxDisp := 0.0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, w64 := range ref.worldPos {
			coordA := w64[axisIdx]
			if !mshrIsFiniteFloat(coordA) {
				continue
			}
			clampedA := coordA
			if clampedA < bandMin {
				clampedA = bandMin
			} else if clampedA > bandMax {
				clampedA = bandMax
			}
			disp := opts.Factor * (clampedA - pivotA)
			if disp != 0 {
				var deltaW [3]float64
				deltaW[shearIdx] = disp

				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = deltaW[0], deltaW[1], deltaW[2]
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(deltaW[0]),
						Y: float32(deltaW[1]),
						Z: float32(deltaW[2]),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mshrCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mshrCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mshrCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mshrRecalcSmoothNormals(m)
			if ref.needTangent {
				mshrRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mshrIsFiniteVec3(wp) {
					nw := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mshrIncludeBounds(nw, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := nw[0]-ow[0], nw[1]-ow[1], nw[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					if dist > maxDisp {
						maxDisp = dist
					}
				}
			}
		}
	}

	rep.MaxDisplacement = mshrCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mshrCleanVec3_64(finalMin)
		rep.BoundsMax = mshrCleanVec3_64(finalMax)
	}
	return rep, nil
}

// ShearMeshGLB loads inPath, applies a linear shear deformation, updates bounds and
// optionally recomputes normals, and writes the resulting GLB atomically to outPath.
func ShearMeshGLB(inPath, outPath string, opts MeshShearOptions) (MeshShearReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshShearReport{}, errors.New("meshshear: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshShearReport{}, errors.New("meshshear: output path is required")
	}
	if _, _, err := mshrNormalizeOptions(&opts); err != nil {
		return MeshShearReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshShearReport{}, fmt.Errorf("meshshear: load %s: %s", inPath, d.Message)
			}
		}
		return MeshShearReport{}, fmt.Errorf("meshshear: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ShearMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshShearReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: mkdir: %w", err)
	}
	if err := mshrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshShearReport{}, fmt.Errorf("meshshear: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry and normal helpers ---

func mshrNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mshrQuantizePos(x, y, z float64) mshrPosKey {
	return mshrPosKey{
		X: int64(math.Round(x * mshrWeldScale)),
		Y: int64(math.Round(y * mshrWeldScale)),
		Z: int64(math.Round(z * mshrWeldScale)),
	}
}

func mshrExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mshrTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mshrEps || !mshrIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mshrCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mshrEps || lv <= mshrEps {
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

func mshrRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mshrExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mshrPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mshrQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mshrTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mshrCornerAngle(p0, p1, p2),
			mshrCornerAngle(p1, p2, p0),
			mshrCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mshrEps {
			groupNorm[s] = math3d.Vec3{
				X: mshrCleanZero32(float32(sx / l)),
				Y: mshrCleanZero32(float32(sy / l)),
				Z: mshrCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mshrCleanZero32(float32(fn[0])),
				Y: mshrCleanZero32(float32(fn[1])),
				Z: mshrCleanZero32(float32(fn[2])),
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

func mshrRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mshrIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshrIsFiniteVec3(v math3d.Vec3) bool {
	return mshrIsFiniteFloat(float64(v.X)) &&
		mshrIsFiniteFloat(float64(v.Y)) &&
		mshrIsFiniteFloat(float64(v.Z))
}

func mshrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mshrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mshrCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mshrCleanZero64(v[0]),
		mshrCleanZero64(v[1]),
		mshrCleanZero64(v[2]),
	}
}

func mshrIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mshrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshshear-*.tmp")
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
