package authormeshglobe

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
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
	mfltDefaultAxis     = "y"
	mfltDefaultSide     = "min"
	mfltDefaultFraction = 0.15
	mfltDefaultStrength = 1.0
	mfltDefaultFalloff  = 0.0
	mfltWeldScale       = 1e5
	mfltEps             = 1e-12
)

// MeshFlattenOptions configures FlattenMeshBuilt and FlattenMeshGLB.
type MeshFlattenOptions struct {
	// Axis is the normal axis of the flattening plane: "x", "y", or "z" (case-insensitive, default "y").
	Axis string
	// Side selects which side of the plane to flatten: "min", "max", or "both" (case-insensitive, default "min").
	Side string
	// Plane is the explicit plane coordinate in meters when UseFraction is false.
	Plane float64
	// UseFraction computes the plane coordinate from the mesh bounding box as min + Fraction*(max-min).
	UseFraction bool
	// Fraction is the normalized plane position along the bounding box in [0, 1] when UseFraction is true (default 0.15).
	Fraction float64
	// Strength is the blend factor toward the target plane in [0, 1] (1.0 = strictly planar, default 1.0).
	Strength float64
	// Falloff is the optional smoothstep transition zone thickness (>= 0) outside the plane (default 0.0).
	Falloff float64
	// Ground shifts the mesh vertically after flattening so the flattened plane rests at y = 0 when Axis == "y" and Side == "min".
	Ground bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after flattening (default true).
	RecomputeNormals bool
}

// DefaultMeshFlattenOptions returns the default mesh flatten options.
func DefaultMeshFlattenOptions() MeshFlattenOptions {
	return MeshFlattenOptions{
		Axis:             mfltDefaultAxis,
		Side:             mfltDefaultSide,
		UseFraction:      true,
		Fraction:         mfltDefaultFraction,
		Strength:         mfltDefaultStrength,
		Falloff:          mfltDefaultFalloff,
		Ground:           false,
		RecomputeNormals: true,
	}
}

// ParseMeshFlattenAxis validates and normalizes a flatten plane normal axis ("x", "y", or "z").
func ParseMeshFlattenAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshflatten: axis %q must be x, y or z", s)
	}
}

// ParseMeshFlattenSide validates and normalizes a flatten side ("min", "max", or "both").
func ParseMeshFlattenSide(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "min":
		return "min", nil
	case "max":
		return "max", nil
	case "both":
		return "both", nil
	default:
		return "", fmt.Errorf("meshflatten: side %q must be min, max or both", s)
	}
}

// MeshFlattenReport summarizes a FlattenMeshBuilt or FlattenMeshGLB run.
type MeshFlattenReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	VerticesFlattened   int        `json:"verticesFlattened"`
	Axis                string     `json:"axis"`
	Side                string     `json:"side"`
	PlaneCoord          float64    `json:"planeCoord"`
	Strength            float64    `json:"strength"`
	Falloff             float64    `json:"falloff,omitempty"`
	Ground              bool       `json:"ground,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mfltPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

type mfltPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func mfltAxisIndex(axis string) int {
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

func mfltNormalizeOptions(o *MeshFlattenOptions) (int, error) {
	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = mfltDefaultAxis
	} else {
		axis, err := ParseMeshFlattenAxis(o.Axis)
		if err != nil {
			return -1, err
		}
		o.Axis = axis
	}

	if strings.TrimSpace(o.Side) == "" {
		o.Side = mfltDefaultSide
	} else {
		side, err := ParseMeshFlattenSide(o.Side)
		if err != nil {
			return -1, err
		}
		o.Side = side
	}

	if o.UseFraction {
		if !mfltIsFiniteFloat(o.Fraction) || o.Fraction < 0 || o.Fraction > 1 {
			return -1, fmt.Errorf("meshflatten: fraction must be in [0, 1], got %v", o.Fraction)
		}
	} else {
		if !mfltIsFiniteFloat(o.Plane) {
			return -1, fmt.Errorf("meshflatten: plane must be finite, got %v", o.Plane)
		}
	}

	if !mfltIsFiniteFloat(o.Strength) || o.Strength < 0 || o.Strength > 1 {
		return -1, fmt.Errorf("meshflatten: strength must be in [0, 1], got %v", o.Strength)
	}
	if !mfltIsFiniteFloat(o.Falloff) || o.Falloff < 0 {
		return -1, fmt.Errorf("meshflatten: falloff must be finite and >= 0, got %v", o.Falloff)
	}

	return mfltAxisIndex(o.Axis), nil
}

// FlattenMeshBuilt flattens all visible drawable parts in b in place against a
// plane perpendicular to opts.Axis.
func FlattenMeshBuilt(b *scenemodel.Built, opts MeshFlattenOptions) (MeshFlattenReport, error) {
	if b == nil {
		return MeshFlattenReport{}, errors.New("meshflatten: nil built scene")
	}
	axisIdx, err := mfltNormalizeOptions(&opts)
	if err != nil {
		return MeshFlattenReport{}, err
	}

	rep := MeshFlattenReport{
		Axis:             opts.Axis,
		Side:             opts.Side,
		Strength:         mfltCleanZero64(opts.Strength),
		Falloff:          mfltCleanZero64(opts.Falloff),
		Ground:           opts.Ground,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mfltPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mfltNodeVisible(d.Node) {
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
			refs = append(refs, mfltPartRef{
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
				refs = append(refs, mfltPartRef{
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
			if !ref.isLOD && mfltIsFiniteVec3(wp) {
				mfltIncludeBounds(w64, &origMin, &origMax, &hasOrigBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	if !hasOrigBounds {
		return rep, nil
	}

	planeCoord := opts.Plane
	if opts.UseFraction {
		planeCoord = origMin[axisIdx] + opts.Fraction*(origMax[axisIdx]-origMin[axisIdx])
	}
	rep.PlaneCoord = mfltCleanZero64(planeCoord)

	groundShift := 0.0
	if opts.Ground && opts.Axis == "y" && opts.Side == "min" {
		groundShift = -planeCoord
	}

	// Pass 2: flatten each vertex in world space, apply optional ground shift, map back to local space.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	maxDisp := 0.0
	vertsFlattened := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, wp := range ref.worldPos {
			if !mfltIsFiniteFloat(wp[0]) || !mfltIsFiniteFloat(wp[1]) || !mfltIsFiniteFloat(wp[2]) {
				continue
			}

			origCoord := wp[axisIdx]
			w := mfltFlattenWeight(origCoord, planeCoord, opts.Side, opts.Strength, opts.Falloff)
			flatCoord := origCoord + w*(planeCoord-origCoord)
			if !ref.isLOD && math.Abs(flatCoord-origCoord) > mfltEps {
				vertsFlattened++
			}

			nw := wp
			nw[axisIdx] = flatCoord
			if groundShift != 0 {
				nw[1] += groundShift
			}

			dx, dy, dz := nw[0]-wp[0], nw[1]-wp[1], nw[2]-wp[2]
			if dx != 0 || dy != 0 || dz != 0 {
				if ref.isIdentity {
					m.Positions[i] = math3d.Vec3{
						X: mfltCleanZero32(float32(nw[0])),
						Y: mfltCleanZero32(float32(nw[1])),
						Z: mfltCleanZero32(float32(nw[2])),
					}
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(dx),
						Y: float32(dy),
						Z: float32(dz),
					})
					orig := m.Positions[i]
					m.Positions[i] = math3d.Vec3{
						X: mfltCleanZero32(float32(float64(orig.X) + float64(dl.X))),
						Y: mfltCleanZero32(float32(float64(orig.Y) + float64(dl.Y))),
						Z: mfltCleanZero32(float32(float64(orig.Z) + float64(dl.Z))),
					}
				}
			}
		}

		if opts.RecomputeNormals {
			mfltRecalcSmoothNormals(m)
			if ref.needTangent {
				mfltRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mfltIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mfltIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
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

	rep.VerticesFlattened = vertsFlattened
	rep.MaxDisplacement = mfltCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mfltCleanVec3_64(finalMin)
		rep.BoundsMax = mfltCleanVec3_64(finalMax)
	}
	return rep, nil
}

// mfltFlattenWeight returns the blend weight in [0, strength] toward planeCoord.
func mfltFlattenWeight(coord, planeCoord float64, side string, strength, falloff float64) float64 {
	if strength <= 0 {
		return 0
	}
	switch side {
	case "both":
		return strength
	case "min":
		if coord <= planeCoord {
			return strength
		}
		if falloff > 0 {
			dist := coord - planeCoord
			if dist < falloff {
				u := dist / falloff
				return strength * (1.0 - u*u*(3.0-2.0*u))
			}
		}
		return 0
	case "max":
		if coord >= planeCoord {
			return strength
		}
		if falloff > 0 {
			dist := planeCoord - coord
			if dist < falloff {
				u := dist / falloff
				return strength * (1.0 - u*u*(3.0-2.0*u))
			}
		}
		return 0
	default:
		return 0
	}
}

// FlattenMeshGLB loads inPath, flattens vertices against a plane perpendicular to opts.Axis,
// updates bounds and optionally recomputes normals, and writes the resulting GLB atomically to outPath.
func FlattenMeshGLB(inPath, outPath string, opts MeshFlattenOptions) (MeshFlattenReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshFlattenReport{}, errors.New("meshflatten: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshFlattenReport{}, errors.New("meshflatten: output path is required")
	}
	if _, err := mfltNormalizeOptions(&opts); err != nil {
		return MeshFlattenReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshFlattenReport{}, fmt.Errorf("meshflatten: load %s: %s", inPath, d.Message)
			}
		}
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := FlattenMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshFlattenReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: mkdir: %w", err)
	}
	if err := mfltWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFlattenReport{}, fmt.Errorf("meshflatten: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry and I/O helpers ---

func mfltNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mfltQuantizePos(x, y, z float64) mfltPosKey {
	return mfltPosKey{
		X: int64(math.Round(x * mfltWeldScale)),
		Y: int64(math.Round(y * mfltWeldScale)),
		Z: int64(math.Round(z * mfltWeldScale)),
	}
}

func mfltExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mfltTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mfltEps || !mfltIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mfltCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mfltEps || lv <= mfltEps {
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

func mfltRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mfltExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mfltPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mfltQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mfltTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mfltCornerAngle(p0, p1, p2),
			mfltCornerAngle(p1, p2, p0),
			mfltCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mfltEps {
			groupNorm[s] = math3d.Vec3{
				X: mfltCleanZero32(float32(sx / l)),
				Y: mfltCleanZero32(float32(sy / l)),
				Z: mfltCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mfltCleanZero32(float32(fn[0])),
				Y: mfltCleanZero32(float32(fn[1])),
				Z: mfltCleanZero32(float32(fn[2])),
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

func mfltRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mfltIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfltIsFiniteVec3(v math3d.Vec3) bool {
	return mfltIsFiniteFloat(float64(v.X)) &&
		mfltIsFiniteFloat(float64(v.Y)) &&
		mfltIsFiniteFloat(float64(v.Z))
}

func mfltCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mfltCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mfltCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mfltCleanZero64(v[0]),
		mfltCleanZero64(v[1]),
		mfltCleanZero64(v[2]),
	}
}

func mfltIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mfltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshflatten-*.tmp")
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
