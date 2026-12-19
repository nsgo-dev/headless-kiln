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
	minfDefaultAmount = 0.02
	minfEvenMinDot    = 0.35
	minfEvenMaxScale  = 2.5
	minfWeldScale     = 1e5
	minfLockBaseEps   = 1e-4
	minfEps           = 1e-12
)

// MeshInflateOptions configures InflateMeshBuilt and InflateMeshGLB.
type MeshInflateOptions struct {
	// Amount is the signed offset distance in metres along welded vertex normals
	// (positive = inflate/fatten, negative = shrink/deflate, default 0.02).
	Amount float64
	// EvenOffset enables Blender's "Offset Even" correction so sharp corners
	// preserve uniform wall thickness (default true).
	EvenOffset bool
	// Axes selects which spatial axes receive displacement: non-empty subset of
	// x, y, z (case-insensitive, default "xyz").
	Axes string
	// LockBase pins vertices within epsilon of minY so grounded assets stay
	// flush on the base plane (default false).
	LockBase bool
	// ClampRadius optionally caps per-vertex displacement magnitude in metres (> 0, default 0 = unclamped).
	ClampRadius float64
	// RecomputeNormals optionally recomputes smooth vertex normals (and refreshes
	// tangents when present) after displacement (default false).
	RecomputeNormals bool
}

// DefaultMeshInflateOptions returns the default shrink/fatten options.
func DefaultMeshInflateOptions() MeshInflateOptions {
	return MeshInflateOptions{
		Amount:           minfDefaultAmount,
		EvenOffset:       true,
		Axes:             "xyz",
		LockBase:         false,
		ClampRadius:      0,
		RecomputeNormals: false,
	}
}

// ParseMeshInflateAxes validates and canonicalizes an axis subset string (e.g. "ZX" -> "xz").
func ParseMeshInflateAxes(s string) (string, error) {
	mask, err := minfParseAxesMask(s)
	if err != nil {
		return "", err
	}
	return mask.Canonical(), nil
}

// MeshInflateReport summarizes an InflateMeshBuilt or InflateMeshGLB run.
type MeshInflateReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	UniquePositions     int        `json:"uniquePositions"`
	VerticesLocked      int        `json:"verticesLocked"`
	Amount              float64    `json:"amount"`
	EvenOffset          bool       `json:"evenOffset"`
	Axes                string     `json:"axes,omitempty"`
	LockBase            bool       `json:"lockBase,omitempty"`
	ClampRadius         float64    `json:"clampRadius,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	MeanDisplacement    float64    `json:"meanDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type minfAxisMask struct {
	x, y, z bool
}

func (m minfAxisMask) Canonical() string {
	var b strings.Builder
	if m.x {
		b.WriteByte('x')
	}
	if m.y {
		b.WriteByte('y')
	}
	if m.z {
		b.WriteByte('z')
	}
	return b.String()
}

func minfParseAxesMask(s string) (minfAxisMask, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return minfAxisMask{}, fmt.Errorf("meshinflate: axes %q must contain at least one of x, y, z", s)
	}
	var mask minfAxisMask
	for i := range len(trimmed) {
		switch trimmed[i] {
		case 'x':
			mask.x = true
		case 'y':
			mask.y = true
		case 'z':
			mask.z = true
		default:
			return minfAxisMask{}, fmt.Errorf("meshinflate: invalid axis %q in %q (allowed: x, y, z)", string(trimmed[i]), s)
		}
	}
	return mask, nil
}

func minfNormalizeOptions(o *MeshInflateOptions) (minfAxisMask, error) {
	if !minfIsFiniteFloat(o.Amount) {
		return minfAxisMask{}, fmt.Errorf("meshinflate: amount must be finite, got %v", o.Amount)
	}
	if !minfIsFiniteFloat(o.ClampRadius) || o.ClampRadius < 0 {
		return minfAxisMask{}, fmt.Errorf("meshinflate: clamp must be finite and >= 0, got %v", o.ClampRadius)
	}

	var mask minfAxisMask
	if strings.TrimSpace(o.Axes) == "" {
		mask = minfAxisMask{x: true, y: true, z: true}
		o.Axes = "xyz"
	} else {
		var err error
		mask, err = minfParseAxesMask(o.Axes)
		if err != nil {
			return minfAxisMask{}, err
		}
		o.Axes = mask.Canonical()
	}
	return mask, nil
}

type minfPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type minfPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	normalM3    math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

// InflateMeshBuilt applies welded-normal shrink/fatten displacement to all visible
// drawable parts in b in place. Coincident vertices across UV or hard-edge splits
// share the same quantized position key and welded normal, moving together without
// tearing open seams.
func InflateMeshBuilt(b *scenemodel.Built, opts MeshInflateOptions) (MeshInflateReport, error) {
	if b == nil {
		return MeshInflateReport{}, errors.New("meshinflate: nil built scene")
	}
	mask, err := minfNormalizeOptions(&opts)
	if err != nil {
		return MeshInflateReport{}, err
	}

	rep := MeshInflateReport{
		Amount:           minfCleanZero64(opts.Amount),
		EvenOffset:       opts.EvenOffset,
		Axes:             opts.Axes,
		LockBase:         opts.LockBase,
		ClampRadius:      minfCleanZero64(opts.ClampRadius),
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]minfPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !minfNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, minfPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invM3:       invM3,
				normalM3:    normalM3,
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
				refs = append(refs, minfPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					normalM3:    normalM3,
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

	// Pass 1: group vertices globally by 1e-5 quantized world position so UV and hard-edge splits stay welded.
	keyToSpatial := make(map[minfPosKey]int)
	var canonicalPos [][3]float64
	primarySpatialSeen := make(map[int]struct{})
	minY := math.Inf(1)
	hasMinY := false

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.spatialIDs = make([]int, n)
		ref.worldPos = make([][3]float64, n)

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
			ref.worldPos[i] = [3]float64{wx, wy, wz}

			key := minfQuantizePos(wx, wy, wz)
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(canonicalPos)
				keyToSpatial[key] = sid
				canonicalPos = append(canonicalPos, [3]float64{
					float64(key.X) / minfWeldScale,
					float64(key.Y) / minfWeldScale,
					float64(key.Z) / minfWeldScale,
				})
			}
			ref.spatialIDs[i] = sid

			if !ref.isLOD {
				primarySpatialSeen[sid] = struct{}{}
				if minfIsFiniteFloat(wy) && wy < minY {
					minY = wy
					hasMinY = true
				}
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}
	rep.UniquePositions = len(primarySpatialSeen)

	numSpatial := len(canonicalPos)

	// Pass 2: compute area- and angle-weighted welded world normals and even-offset scales.
	weldedNormals, evenScales := minfComputeWeldedNormalsAndEvenScale(refs, numSpatial)

	// Pass 3: compute world-space displacement vector per unique quantized position.
	spatialDelta := make([][3]float64, numSpatial)
	spatialLocked := make([]bool, numSpatial)

	for sid := range numSpatial {
		p := canonicalPos[sid]
		if opts.LockBase && hasMinY && p[1] <= minY+minfLockBaseEps {
			spatialLocked[sid] = true
			continue
		}
		if opts.Amount == 0 {
			continue
		}

		nrm := weldedNormals[sid]
		scale := 1.0
		if opts.EvenOffset {
			scale = evenScales[sid]
		}
		mag := opts.Amount * scale
		dx := nrm[0] * mag
		dy := nrm[1] * mag
		dz := nrm[2] * mag

		if !mask.x {
			dx = 0
		}
		if !mask.y {
			dy = 0
		}
		if !mask.z {
			dz = 0
		}

		if opts.ClampRadius > 0 {
			dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if dist > opts.ClampRadius && dist > minfEps {
				f := opts.ClampRadius / dist
				dx *= f
				dy *= f
				dz *= f
			}
		}

		spatialDelta[sid] = [3]float64{dx, dy, dz}
	}

	// Pass 4: apply welded displacements, optionally recompute normals, and collect bounds/metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var sumDisp, maxDisp float64
	dispCount := 0
	vertsLocked := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			if spatialLocked[sid] {
				if !ref.isLOD {
					vertsLocked++
				}
			} else {
				deltaW := spatialDelta[sid]
				if deltaW[0] != 0 || deltaW[1] != 0 || deltaW[2] != 0 {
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
						X: minfCleanZero32(float32(float64(orig.X) + dlx)),
						Y: minfCleanZero32(float32(float64(orig.Y) + dly)),
						Z: minfCleanZero32(float32(float64(orig.Z) + dlz)),
					}
				}
			}
		}

		if opts.RecomputeNormals {
			minfRecalcSmoothNormals(m)
			if ref.needTangent {
				minfRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if minfIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					minfIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
					ow := ref.worldPos[i]
					dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
					sumDisp += dist
					if dist > maxDisp {
						maxDisp = dist
					}
					dispCount++
				}
			}
		}
	}

	rep.VerticesLocked = vertsLocked
	rep.MaxDisplacement = minfCleanZero64(maxDisp)
	if dispCount > 0 {
		rep.MeanDisplacement = minfCleanZero64(sumDisp / float64(dispCount))
	}
	if hasFinalBounds {
		rep.BoundsMin = minfCleanVec3_64(finalMin)
		rep.BoundsMax = minfCleanVec3_64(finalMax)
	}
	return rep, nil
}

// InflateMeshGLB loads inPath, applies seam-welded shrink/fatten displacement
// along vertex normals, updates bounds and optionally recomputes normals, and
// writes the resulting GLB atomically to outPath.
func InflateMeshGLB(inPath, outPath string, opts MeshInflateOptions) (MeshInflateReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshInflateReport{}, errors.New("meshinflate: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshInflateReport{}, errors.New("meshinflate: output path is required")
	}
	if _, err := minfNormalizeOptions(&opts); err != nil {
		return MeshInflateReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshInflateReport{}, fmt.Errorf("meshinflate: load %s: %s", inPath, d.Message)
			}
		}
		return MeshInflateReport{}, fmt.Errorf("meshinflate: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := InflateMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshInflateReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: mkdir: %w", err)
	}
	if err := minfWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshInflateReport{}, fmt.Errorf("meshinflate: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Welded normals, even-offset correction, and geometry helpers ---

func minfNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func minfQuantizePos(x, y, z float64) minfPosKey {
	return minfPosKey{
		X: int64(math.Round(x * minfWeldScale)),
		Y: int64(math.Round(y * minfWeldScale)),
		Z: int64(math.Round(z * minfWeldScale)),
	}
}

func minfExtractTriangles(m *render3d.Mesh) [][3]int {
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

func minfTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= minfEps || !minfIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func minfCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= minfEps || lv <= minfEps {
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

// minfComputeWeldedNormalsAndEvenScale accumulates area- and angle-weighted face
// normals at each welded position and computes the Blender "Offset Even" scale
// factor 1 / max(dot(n_weld, n_face_avg), 0.35) clamped to 2.5x.
func minfComputeWeldedNormalsAndEvenScale(refs []minfPartRef, numSpatial int) ([][3]float64, []float64) {
	acc := make([][3]float64, numSpatial)
	weightSum := make([]float64, numSpatial)
	fallback := make([][3]float64, numSpatial)
	hasFallback := make([]bool, numSpatial)

	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		tris := minfExtractTriangles(ref.mesh)
		for _, tri := range tris {
			p0 := ref.worldPos[tri[0]]
			p1 := ref.worldPos[tri[1]]
			p2 := ref.worldPos[tri[2]]
			fn, area := minfTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{
				minfCornerAngle(p0, p1, p2),
				minfCornerAngle(p1, p2, p0),
				minfCornerAngle(p2, p0, p1),
			}
			for c := range 3 {
				sid := ref.spatialIDs[tri[c]]
				w := area * angles[c]
				if w <= 1e-18 {
					w = angles[c]
				}
				if w <= 1e-18 {
					w = area
				}
				acc[sid][0] += fn[0] * w
				acc[sid][1] += fn[1] * w
				acc[sid][2] += fn[2] * w
				weightSum[sid] += w
				if !hasFallback[sid] {
					fallback[sid] = fn
					hasFallback[sid] = true
				}
			}
		}
	}

	// Fallback to existing vertex normals for vertices without non-degenerate primary triangles.
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		if len(m.Normals) != len(m.Positions) {
			continue
		}
		for i, nrm := range m.Normals {
			sid := ref.spatialIDs[i]
			if hasFallback[sid] {
				continue
			}
			wn := nrm
			if !ref.isIdentity {
				wn = ref.normalM3.MulVec3(nrm)
			}
			nx, ny, nz := float64(wn.X), float64(wn.Y), float64(wn.Z)
			if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > minfEps {
				fallback[sid] = [3]float64{nx / l, ny / l, nz / l}
				hasFallback[sid] = true
			}
		}
	}

	normals := make([][3]float64, numSpatial)
	scales := make([]float64, numSpatial)
	for sid := range numSpatial {
		a := acc[sid]
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > minfEps {
			normals[sid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
			if weightSum[sid] > minfEps {
				// Weighted average of dot(n_weld, fn_k) equals |sum(w_k * fn_k)| / sum(w_k).
				avgDot := l / weightSum[sid]
				if avgDot < minfEvenMinDot {
					avgDot = minfEvenMinDot
				}
				scale := 1.0 / avgDot
				if scale > minfEvenMaxScale {
					scale = minfEvenMaxScale
				}
				scales[sid] = scale
			} else {
				scales[sid] = 1.0
			}
		} else if hasFallback[sid] {
			normals[sid] = fallback[sid]
			scales[sid] = 1.0
		} else {
			normals[sid] = [3]float64{0, 1, 0}
			scales[sid] = 1.0
		}
	}
	return normals, scales
}

func minfRecalcSmoothNormals(m *render3d.Mesh) {
	tris := minfExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[minfPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := minfQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := minfTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			minfCornerAngle(p0, p1, p2),
			minfCornerAngle(p1, p2, p0),
			minfCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > minfEps {
			groupNorm[s] = math3d.Vec3{
				X: minfCleanZero32(float32(sx / l)),
				Y: minfCleanZero32(float32(sy / l)),
				Z: minfCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: minfCleanZero32(float32(fn[0])),
				Y: minfCleanZero32(float32(fn[1])),
				Z: minfCleanZero32(float32(fn[2])),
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

func minfRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func minfIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func minfIsFiniteVec3(v math3d.Vec3) bool {
	return minfIsFiniteFloat(float64(v.X)) &&
		minfIsFiniteFloat(float64(v.Y)) &&
		minfIsFiniteFloat(float64(v.Z))
}

func minfCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func minfCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func minfCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		minfCleanZero64(v[0]),
		minfCleanZero64(v[1]),
		minfCleanZero64(v[2]),
	}
}

func minfIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func minfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshinflate-*.tmp")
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
