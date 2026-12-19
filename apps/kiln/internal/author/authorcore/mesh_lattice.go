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
	mltcDefaultPreset   = "custom"
	mltcDefaultStrength = 1.0
	mltcMinStrength     = 0.0
	mltcMaxStrength     = 2.0
	mltcWeldScale       = 1e5
	mltcEps             = 1e-12
)

// MeshLatticeOptions configures LatticeMeshBuilt and LatticeMeshGLB.
type MeshLatticeOptions struct {
	// Preset selects a stylized FFD cage preset: "custom", "cartoon-lean",
	// "keystone", "wedge", "squash-stretch", or "perspective" (default "custom").
	Preset string
	// TopScaleX scales the top 4 cage corners along X (> 0, default 1.0).
	TopScaleX float64
	// TopScaleZ scales the top 4 cage corners along Z (> 0, default 1.0).
	TopScaleZ float64
	// BottomScaleX scales the bottom 4 cage corners along X (> 0, default 1.0).
	BottomScaleX float64
	// BottomScaleZ scales the bottom 4 cage corners along Z (> 0, default 1.0).
	BottomScaleZ float64
	// TopShiftX translates the top 4 cage corners along X in meters (default 0.0).
	TopShiftX float64
	// TopShiftZ translates the top 4 cage corners along Z in meters (default 0.0).
	TopShiftZ float64
	// FrontScaleY scales the height of the front (z=max) cage corners (> 0, default 1.0).
	FrontScaleY float64
	// BackScaleY scales the height of the back (z=min) cage corners (> 0, default 1.0).
	BackScaleY float64
	// Strength blends lattice cage displacements in [0.0, 2.0] (default 1.0).
	Strength float64
	// Smooth eases (u, v, w) cage coordinates with smoothstep for organic S-curved transitions.
	Smooth bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after deformation.
	RecomputeNormals bool
}

// DefaultMeshLatticeOptions returns the default mesh lattice FFD options.
func DefaultMeshLatticeOptions() MeshLatticeOptions {
	return MeshLatticeOptions{
		Preset:           mltcDefaultPreset,
		TopScaleX:        1.0,
		TopScaleZ:        1.0,
		BottomScaleX:     1.0,
		BottomScaleZ:     1.0,
		TopShiftX:        0.0,
		TopShiftZ:        0.0,
		FrontScaleY:      1.0,
		BackScaleY:       1.0,
		Strength:         mltcDefaultStrength,
		Smooth:           false,
		RecomputeNormals: true,
	}
}

// ParseMeshLatticePreset validates and normalizes a lattice preset name.
func ParseMeshLatticePreset(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "custom":
		return "custom", nil
	case "cartoon-lean":
		return "cartoon-lean", nil
	case "keystone":
		return "keystone", nil
	case "wedge":
		return "wedge", nil
	case "squash-stretch":
		return "squash-stretch", nil
	case "perspective":
		return "perspective", nil
	default:
		return "", fmt.Errorf("meshlattice: preset %q must be custom, cartoon-lean, keystone, wedge, squash-stretch or perspective", s)
	}
}

// MeshLatticeReport summarizes a LatticeMeshBuilt or LatticeMeshGLB run.
type MeshLatticeReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Preset              string     `json:"preset"`
	Strength            float64    `json:"strength"`
	Smooth              bool       `json:"smooth"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mltcPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

type mltcPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mltcCageParams struct {
	topScaleX    float64
	topScaleZ    float64
	bottomScaleX float64
	bottomScaleZ float64
	topShiftX    float64
	topShiftZ    float64
	frontScaleY  float64
	backScaleY   float64
	frontScaleX  float64
	backScaleX   float64
}

func mltcValidatePositiveScale(name string, v float64) error {
	if !mltcIsFiniteFloat(v) || v <= 0 {
		return fmt.Errorf("meshlattice: %s must be finite and > 0, got %v", name, v)
	}
	return nil
}

func mltcNormalizeOptions(o *MeshLatticeOptions) error {
	preset, err := ParseMeshLatticePreset(o.Preset)
	if err != nil {
		return err
	}
	o.Preset = preset

	if err := mltcValidatePositiveScale("top-scale-x", o.TopScaleX); err != nil {
		return err
	}
	if err := mltcValidatePositiveScale("top-scale-z", o.TopScaleZ); err != nil {
		return err
	}
	if err := mltcValidatePositiveScale("bottom-scale-x", o.BottomScaleX); err != nil {
		return err
	}
	if err := mltcValidatePositiveScale("bottom-scale-z", o.BottomScaleZ); err != nil {
		return err
	}
	if err := mltcValidatePositiveScale("front-scale-y", o.FrontScaleY); err != nil {
		return err
	}
	if err := mltcValidatePositiveScale("back-scale-y", o.BackScaleY); err != nil {
		return err
	}
	if !mltcIsFiniteFloat(o.TopShiftX) {
		return fmt.Errorf("meshlattice: top-shift-x must be finite, got %v", o.TopShiftX)
	}
	if !mltcIsFiniteFloat(o.TopShiftZ) {
		return fmt.Errorf("meshlattice: top-shift-z must be finite, got %v", o.TopShiftZ)
	}
	if !mltcIsFiniteFloat(o.Strength) || o.Strength < mltcMinStrength || o.Strength > mltcMaxStrength {
		return fmt.Errorf("meshlattice: strength must be in [%g, %g], got %v", mltcMinStrength, mltcMaxStrength, o.Strength)
	}
	return nil
}

func mltcResolveCageParams(opts MeshLatticeOptions, span [3]float64) mltcCageParams {
	p := mltcCageParams{
		topScaleX:    1.0,
		topScaleZ:    1.0,
		bottomScaleX: 1.0,
		bottomScaleZ: 1.0,
		frontScaleY:  1.0,
		backScaleY:   1.0,
		frontScaleX:  1.0,
		backScaleX:   1.0,
	}

	switch opts.Preset {
	case "cartoon-lean":
		p.topScaleX = 1.25
		p.topScaleZ = 1.20
		p.bottomScaleX = 0.80
		p.bottomScaleZ = 0.85
		refHeight := span[1]
		if refHeight <= mltcEps {
			refHeight = max(span[0], span[2])
		}
		p.topShiftX = 0.15 * refHeight
		p.topShiftZ = 0.06 * refHeight
	case "keystone":
		p.topScaleX = 1.30
		p.bottomScaleX = 0.75
	case "wedge":
		p.backScaleY = 1.0
		p.frontScaleY = 0.25
	case "squash-stretch":
		const squashY = 0.70
		squashXZ := 1.0 / math.Sqrt(squashY)
		p.frontScaleY = squashY
		p.backScaleY = squashY
		p.topScaleX = squashXZ
		p.topScaleZ = squashXZ
		p.bottomScaleX = squashXZ
		p.bottomScaleZ = squashXZ
	case "perspective":
		p.backScaleX = 0.65
		p.backScaleY = 0.70
	}

	// Compose explicit user controls on top of preset defaults.
	p.topScaleX *= opts.TopScaleX
	p.topScaleZ *= opts.TopScaleZ
	p.bottomScaleX *= opts.BottomScaleX
	p.bottomScaleZ *= opts.BottomScaleZ
	p.topShiftX += opts.TopShiftX
	p.topShiftZ += opts.TopShiftZ
	p.frontScaleY *= opts.FrontScaleY
	p.backScaleY *= opts.BackScaleY
	return p
}

// mltcBuildCornerDisplacements constructs the 2x2x2 lattice corner displacements
// indexed by [i][j][k] where i in {0:minX, 1:maxX}, j in {0:minY, 1:maxY}, k in {0:minZ, 1:maxZ}.
func mltcBuildCornerDisplacements(origMin, origMax, center [3]float64, p mltcCageParams, strength float64) [2][2][2][3]float64 {
	var disp [2][2][2][3]float64
	xs := [2]float64{origMin[0], origMax[0]}
	ys := [2]float64{origMin[1], origMax[1]}
	zs := [2]float64{origMin[2], origMax[2]}
	faceScaleX := [2]float64{p.backScaleX, p.frontScaleX}
	faceScaleY := [2]float64{p.backScaleY, p.frontScaleY}

	for i := range 2 {
		for j := range 2 {
			sx := p.bottomScaleX
			sz := p.bottomScaleZ
			shiftX := 0.0
			shiftZ := 0.0
			if j == 1 {
				sx = p.topScaleX
				sz = p.topScaleZ
				shiftX = p.topShiftX
				shiftZ = p.topShiftZ
			}
			for k := range 2 {
				rx, ry, rz := xs[i], ys[j], zs[k]
				cx := center[0] + (rx-center[0])*sx*faceScaleX[k] + shiftX
				cy := origMin[1] + (ry-origMin[1])*faceScaleY[k]
				cz := center[2] + (rz-center[2])*sz + shiftZ
				disp[i][j][k] = [3]float64{
					(cx - rx) * strength,
					(cy - ry) * strength,
					(cz - rz) * strength,
				}
			}
		}
	}
	return disp
}

func mltcClamp01(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

func mltcSmoothstep(t float64) float64 {
	t = mltcClamp01(t)
	return t * t * (3.0 - 2.0*t)
}

func mltcEvalTrilinearDisp(u, v, w float64, smooth bool, disp [2][2][2][3]float64) [3]float64 {
	if smooth {
		u = mltcSmoothstep(u)
		v = mltcSmoothstep(v)
		w = mltcSmoothstep(w)
	}
	bu := [2]float64{1.0 - u, u}
	bv := [2]float64{1.0 - v, v}
	bw := [2]float64{1.0 - w, w}

	var out [3]float64
	for i := range 2 {
		for j := range 2 {
			wij := bu[i] * bv[j]
			for k := range 2 {
				weight := wij * bw[k]
				d := disp[i][j][k]
				out[0] += weight * d[0]
				out[1] += weight * d[1]
				out[2] += weight * d[2]
			}
		}
	}
	return out
}

// LatticeMeshBuilt applies a 2x2x2 free-form lattice cage deformation in world
// space to all visible drawable parts in b in place.
func LatticeMeshBuilt(b *scenemodel.Built, opts MeshLatticeOptions) (MeshLatticeReport, error) {
	if b == nil {
		return MeshLatticeReport{}, errors.New("meshlattice: nil built scene")
	}
	if err := mltcNormalizeOptions(&opts); err != nil {
		return MeshLatticeReport{}, err
	}

	rep := MeshLatticeReport{
		Preset:           opts.Preset,
		Strength:         mltcCleanZero64(opts.Strength),
		Smooth:           opts.Smooth,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]mltcPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mltcNodeVisible(d.Node) {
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
			refs = append(refs, mltcPartRef{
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
				refs = append(refs, mltcPartRef{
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
			if !ref.isLOD && mltcIsFiniteVec3(wp) {
				mltcIncludeBounds(w64, &origMin, &origMax, &hasOrigBounds)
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
	span := [3]float64{
		origMax[0] - origMin[0],
		origMax[1] - origMin[1],
		origMax[2] - origMin[2],
	}

	cageParams := mltcResolveCageParams(opts, span)
	cornerDisp := mltcBuildCornerDisplacements(origMin, origMax, center, cageParams, opts.Strength)

	// Pass 2: evaluate trilinear FFD displacement in world space, map back to local space, and collect bounds/metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	maxDisp := 0.0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, wp := range ref.worldPos {
			if !mltcIsFiniteFloat(wp[0]) || !mltcIsFiniteFloat(wp[1]) || !mltcIsFiniteFloat(wp[2]) {
				continue
			}

			u, v, w := 0.5, 0.5, 0.5
			if span[0] > mltcEps {
				u = mltcClamp01((wp[0] - origMin[0]) / span[0])
			}
			if span[1] > mltcEps {
				v = mltcClamp01((wp[1] - origMin[1]) / span[1])
			}
			if span[2] > mltcEps {
				w = mltcClamp01((wp[2] - origMin[2]) / span[2])
			}

			d := mltcEvalTrilinearDisp(u, v, w, opts.Smooth, cornerDisp)
			if d[0] != 0 || d[1] != 0 || d[2] != 0 {
				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = d[0], d[1], d[2]
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(d[0]),
						Y: float32(d[1]),
						Z: float32(d[2]),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mltcCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mltcCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mltcCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mltcRecalcSmoothNormals(m)
			if ref.needTangent {
				mltcRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mltcIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mltcIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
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

	rep.MaxDisplacement = mltcCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mltcCleanVec3_64(finalMin)
		rep.BoundsMax = mltcCleanVec3_64(finalMax)
	}
	return rep, nil
}

// LatticeMeshGLB loads inPath, applies a 2x2x2 free-form lattice deformation,
// updates bounds and optionally recomputes normals, and writes the resulting GLB
// atomically to outPath.
func LatticeMeshGLB(inPath, outPath string, opts MeshLatticeOptions) (MeshLatticeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshLatticeReport{}, errors.New("meshlattice: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshLatticeReport{}, errors.New("meshlattice: output path is required")
	}
	if err := mltcNormalizeOptions(&opts); err != nil {
		return MeshLatticeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshLatticeReport{}, fmt.Errorf("meshlattice: load %s: %s", inPath, d.Message)
			}
		}
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := LatticeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshLatticeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: mkdir: %w", err)
	}
	if err := mltcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLatticeReport{}, fmt.Errorf("meshlattice: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry and I/O helpers ---

func mltcNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mltcQuantizePos(x, y, z float64) mltcPosKey {
	return mltcPosKey{
		X: int64(math.Round(x * mltcWeldScale)),
		Y: int64(math.Round(y * mltcWeldScale)),
		Z: int64(math.Round(z * mltcWeldScale)),
	}
}

func mltcExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mltcTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mltcEps || !mltcIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mltcCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mltcEps || lv <= mltcEps {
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

func mltcRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mltcExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mltcPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mltcQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mltcTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mltcCornerAngle(p0, p1, p2),
			mltcCornerAngle(p1, p2, p0),
			mltcCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mltcEps {
			groupNorm[s] = math3d.Vec3{
				X: mltcCleanZero32(float32(sx / l)),
				Y: mltcCleanZero32(float32(sy / l)),
				Z: mltcCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mltcCleanZero32(float32(fn[0])),
				Y: mltcCleanZero32(float32(fn[1])),
				Z: mltcCleanZero32(float32(fn[2])),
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

func mltcRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mltcIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mltcIsFiniteVec3(v math3d.Vec3) bool {
	return mltcIsFiniteFloat(float64(v.X)) &&
		mltcIsFiniteFloat(float64(v.Y)) &&
		mltcIsFiniteFloat(float64(v.Z))
}

func mltcCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mltcCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mltcCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mltcCleanZero64(v[0]),
		mltcCleanZero64(v[1]),
		mltcCleanZero64(v[2]),
	}
}

func mltcIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mltcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshlattice-*.tmp")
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
