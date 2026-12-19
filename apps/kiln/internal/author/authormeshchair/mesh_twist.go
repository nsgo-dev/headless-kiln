package authormeshchair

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
	mtwsDefaultAxis     = "y"
	mtwsDefaultAngle    = 90.0
	mtwsDefaultLimitMin = 0.0
	mtwsDefaultLimitMax = 1.0
	mtwsDefaultCurve    = "linear"
	mtwsMaxAngleDeg     = 3600.0
	mtwsWeldScale       = 1e5
	mtwsEps             = 1e-12
)

// MeshTwistOptions configures TwistMeshBuilt and TwistMeshGLB.
type MeshTwistOptions struct {
	// Axis selects the twist axis: "x", "y", or "z" (case-insensitive, default "y").
	Axis string
	// Angle is the total twist angle in degrees across the active deform range ([-3600, 3600], default 90).
	Angle float64
	// LimitMin is the normalized lower deform limit along Axis in [0, 1) (default 0).
	LimitMin float64
	// LimitMax is the normalized upper deform limit along Axis in (LimitMin, 1] (default 1).
	LimitMax float64
	// Curve selects the twist progression profile: "linear", "smooth", or "ease-in" (default "linear").
	Curve string
	// Center twists around the mesh bounding-box center on the two transverse axes when true,
	// or around the world origin (0, 0) on those axes when false (default true).
	Center bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after twisting.
	RecomputeNormals bool
}

// DefaultMeshTwistOptions returns the default SimpleDeform twist options.
func DefaultMeshTwistOptions() MeshTwistOptions {
	return MeshTwistOptions{
		Axis:             mtwsDefaultAxis,
		Angle:            mtwsDefaultAngle,
		LimitMin:         mtwsDefaultLimitMin,
		LimitMax:         mtwsDefaultLimitMax,
		Curve:            mtwsDefaultCurve,
		Center:           true,
		RecomputeNormals: true,
	}
}

// ParseMeshTwistAxis validates and normalizes a twist axis string ("x", "y", or "z").
func ParseMeshTwistAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshtwist: axis %q must be x, y or z", s)
	}
}

// ParseMeshTwistCurve validates and normalizes a twist progression curve name.
func ParseMeshTwistCurve(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "linear":
		return "linear", nil
	case "smooth":
		return "smooth", nil
	case "ease-in":
		return "ease-in", nil
	default:
		return "", fmt.Errorf("meshtwist: curve %q must be linear, smooth or ease-in", s)
	}
}

// MeshTwistReport summarizes a TwistMeshBuilt or TwistMeshGLB run.
type MeshTwistReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Axis                string     `json:"axis"`
	AngleDeg            float64    `json:"angleDeg"`
	Curve               string     `json:"curve"`
	LimitMin            float64    `json:"limitMin"`
	LimitMax            float64    `json:"limitMax"`
	Center              bool       `json:"center"`
	RecomputeNormals    bool       `json:"recomputeNormals"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mtwsNormalizeOptions(o *MeshTwistOptions) (int, error) {
	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = mtwsDefaultAxis
	} else {
		ax, err := ParseMeshTwistAxis(o.Axis)
		if err != nil {
			return 0, err
		}
		o.Axis = ax
	}

	if !mtwsIsFiniteFloat(o.Angle) || o.Angle < -mtwsMaxAngleDeg || o.Angle > mtwsMaxAngleDeg {
		return 0, fmt.Errorf("meshtwist: angle must be finite and in [-%.0f, %.0f], got %v",
			mtwsMaxAngleDeg, mtwsMaxAngleDeg, o.Angle)
	}

	if !mtwsIsFiniteFloat(o.LimitMin) || !mtwsIsFiniteFloat(o.LimitMax) ||
		o.LimitMin < 0 || o.LimitMax > 1 || o.LimitMin >= o.LimitMax {
		return 0, fmt.Errorf("meshtwist: limits must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]",
			o.LimitMin, o.LimitMax)
	}

	if strings.TrimSpace(o.Curve) == "" {
		o.Curve = mtwsDefaultCurve
	} else {
		c, err := ParseMeshTwistCurve(o.Curve)
		if err != nil {
			return 0, err
		}
		o.Curve = c
	}

	switch o.Axis {
	case "x":
		return 0, nil
	case "y":
		return 1, nil
	default:
		return 2, nil
	}
}

type mtwsPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mtwsPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

// TwistMeshBuilt applies a helical SimpleDeform twist around the configured axis
// to all visible drawable parts in b in place.
func TwistMeshBuilt(b *scenemodel.Built, opts MeshTwistOptions) (MeshTwistReport, error) {
	if b == nil {
		return MeshTwistReport{}, errors.New("meshtwist: nil built scene")
	}
	axisIdx, err := mtwsNormalizeOptions(&opts)
	if err != nil {
		return MeshTwistReport{}, err
	}

	rep := MeshTwistReport{
		Axis:             opts.Axis,
		AngleDeg:         mtwsCleanZero64(opts.Angle),
		Curve:            opts.Curve,
		LimitMin:         mtwsCleanZero64(opts.LimitMin),
		LimitMax:         mtwsCleanZero64(opts.LimitMax),
		Center:           opts.Center,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mtwsPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mtwsNodeVisible(d.Node) {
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
			refs = append(refs, mtwsPartRef{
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
				refs = append(refs, mtwsPartRef{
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

	// Pass 1: collect world-space vertex positions and primary bounding box.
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
			if !ref.isLOD && mtwsIsFiniteVec3(wp) {
				mtwsIncludeBounds(w64, &origMin, &origMax, &hasOrigBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	if !hasOrigBounds {
		return rep, nil
	}

	// Cyclic transverse indices (u, v) so right-handed rotation by +theta around axisIdx
	// maps (u, v) -> (u*cos - v*sin, u*sin + v*cos).
	uIdx := (axisIdx + 1) % 3
	vIdx := (axisIdx + 2) % 3

	var centerU, centerV float64
	if opts.Center {
		centerU = 0.5 * (origMin[uIdx] + origMax[uIdx])
		centerV = 0.5 * (origMin[vIdx] + origMax[vIdx])
	}

	axisMin := origMin[axisIdx]
	axisSpan := origMax[axisIdx] - axisMin
	minLim := axisMin + opts.LimitMin*axisSpan
	maxLim := axisMin + opts.LimitMax*axisSpan
	limSpan := maxLim - minLim
	angleRad := opts.Angle * math.Pi / 180.0

	// Pass 2: twist each vertex in the plane perpendicular to Axis, update normals/tangents,
	// and measure displacement and final bounds.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var maxDisp float64

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		thetas := make([]float64, n)

		for i := range n {
			ow := ref.worldPos[i]
			var theta float64
			if limSpan > mtwsEps && angleRad != 0 {
				t := (ow[axisIdx] - minLim) / limSpan
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				theta = angleRad * mtwsEvalCurve(opts.Curve, t)
			}
			thetas[i] = theta

			if theta != 0 {
				du := ow[uIdx] - centerU
				dv := ow[vIdx] - centerV
				cosT := math.Cos(theta)
				sinT := math.Sin(theta)

				var nw [3]float64
				nw[axisIdx] = ow[axisIdx]
				nw[uIdx] = centerU + du*cosT - dv*sinT
				nw[vIdx] = centerV + du*sinT + dv*cosT

				dx, dy, dz := nw[0]-ow[0], nw[1]-ow[1], nw[2]-ow[2]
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
					X: mtwsCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mtwsCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mtwsCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mtwsRecalcSmoothNormals(m)
			if ref.needTangent {
				mtwsRefreshTangents(m, ref, axisIdx, uIdx, vIdx, thetas)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mtwsIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mtwsIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					if dist > maxDisp {
						maxDisp = dist
					}
				}
			}
		}
	}

	rep.MaxDisplacement = mtwsCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mtwsCleanVec3_64(finalMin)
		rep.BoundsMax = mtwsCleanVec3_64(finalMax)
	}
	return rep, nil
}

// TwistMeshGLB loads inPath, applies a helical twist around the configured axis,
// updates bounds and optionally recomputes normals, and writes the resulting GLB
// atomically to outPath.
func TwistMeshGLB(inPath, outPath string, opts MeshTwistOptions) (MeshTwistReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshTwistReport{}, errors.New("meshtwist: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshTwistReport{}, errors.New("meshtwist: output path is required")
	}
	if _, err := mtwsNormalizeOptions(&opts); err != nil {
		return MeshTwistReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshTwistReport{}, fmt.Errorf("meshtwist: load %s: %s", inPath, d.Message)
			}
		}
		return MeshTwistReport{}, fmt.Errorf("meshtwist: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := TwistMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshTwistReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: mkdir: %w", err)
	}
	if err := mtwsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTwistReport{}, fmt.Errorf("meshtwist: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mtwsEvalCurve(curve string, t float64) float64 {
	switch curve {
	case "smooth":
		return t * t * (3.0 - 2.0*t)
	case "ease-in":
		return t * t
	default:
		return t
	}
}

func mtwsNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mtwsQuantizePos(x, y, z float64) mtwsPosKey {
	return mtwsPosKey{
		X: int64(math.Round(x * mtwsWeldScale)),
		Y: int64(math.Round(y * mtwsWeldScale)),
		Z: int64(math.Round(z * mtwsWeldScale)),
	}
}

func mtwsExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mtwsTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mtwsEps || !mtwsIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mtwsCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mtwsEps || lv <= mtwsEps {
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

func mtwsRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mtwsExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mtwsPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mtwsQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mtwsTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mtwsCornerAngle(p0, p1, p2),
			mtwsCornerAngle(p1, p2, p0),
			mtwsCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mtwsEps {
			groupNorm[s] = math3d.Vec3{
				X: mtwsCleanZero32(float32(sx / l)),
				Y: mtwsCleanZero32(float32(sy / l)),
				Z: mtwsCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mtwsCleanZero32(float32(fn[0])),
				Y: mtwsCleanZero32(float32(fn[1])),
				Z: mtwsCleanZero32(float32(fn[2])),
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

func mtwsRefreshTangents(m *render3d.Mesh, ref *mtwsPartRef, axisIdx, uIdx, vIdx int, thetas []float64) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) != n {
		return
	}
	m3 := ref.wm.Mat3()
	for i, tan := range m.Tangents {
		theta := thetas[i]
		if theta == 0 {
			continue
		}
		tv := math3d.Vec3{X: tan.X, Y: tan.Y, Z: tan.Z}
		if !ref.isIdentity {
			tv = m3.MulVec3(tv)
		}
		w := [3]float64{float64(tv.X), float64(tv.Y), float64(tv.Z)}
		cosT := math.Cos(theta)
		sinT := math.Sin(theta)
		var rw [3]float64
		rw[axisIdx] = w[axisIdx]
		rw[uIdx] = w[uIdx]*cosT - w[vIdx]*sinT
		rw[vIdx] = w[uIdx]*sinT + w[vIdx]*cosT

		rt := math3d.Vec3{X: float32(rw[0]), Y: float32(rw[1]), Z: float32(rw[2])}
		if !ref.isIdentity {
			rt = ref.invM3.MulVec3(rt)
		}
		l := math.Sqrt(float64(rt.X)*float64(rt.X) + float64(rt.Y)*float64(rt.Y) + float64(rt.Z)*float64(rt.Z))
		if l > mtwsEps {
			m.Tangents[i] = math3d.Vec4{
				X: mtwsCleanZero32(float32(float64(rt.X) / l)),
				Y: mtwsCleanZero32(float32(float64(rt.Y) / l)),
				Z: mtwsCleanZero32(float32(float64(rt.Z) / l)),
				W: tan.W,
			}
		}
	}
}

func mtwsIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtwsIsFiniteVec3(v math3d.Vec3) bool {
	return mtwsIsFiniteFloat(float64(v.X)) &&
		mtwsIsFiniteFloat(float64(v.Y)) &&
		mtwsIsFiniteFloat(float64(v.Z))
}

func mtwsCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mtwsCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mtwsCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mtwsCleanZero64(v[0]),
		mtwsCleanZero64(v[1]),
		mtwsCleanZero64(v[2]),
	}
}

func mtwsIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mtwsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshtwist-*.tmp")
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
