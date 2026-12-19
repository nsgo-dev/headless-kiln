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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	malnDefaultGrid = 0.05
	malnEps         = 1e-12
	malnSnapEps     = 1e-6
	malnWeldScale   = 1e5
)

// MeshAlignOptions configures AlignMeshBuilt and AlignMeshGLB.
type MeshAlignOptions struct {
	// Grid is the spatial vertex snap step in metres (default 0.05; 0 disables position snapping if UVGrid > 0).
	Grid float64
	// Axes selects which spatial axes to snap: any non-empty subset of x, y, z (case-insensitive, default "xyz").
	Axes string
	// Mode selects the quantization rounding mode: "nearest", "floor", or "ceil" (default "nearest").
	Mode string
	// UVGrid is the optional UV coordinate snap step (0 disables UV snapping; e.g. 1.0/256.0 for a 256px atlas).
	UVGrid float64
	// Ground shifts the entire mesh vertically after snapping so its minimum Y rests cleanly on y = 0.
	Ground bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after quantization.
	RecomputeNormals bool
}

// DefaultMeshAlignOptions returns the default mesh grid-alignment options.
func DefaultMeshAlignOptions() MeshAlignOptions {
	return MeshAlignOptions{
		Grid: malnDefaultGrid,
		Axes: "xyz",
		Mode: "nearest",
	}
}

// ParseMeshAlignMode validates and normalizes a rounding mode name.
func ParseMeshAlignMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "nearest":
		return "nearest", nil
	case "floor":
		return "floor", nil
	case "ceil":
		return "ceil", nil
	default:
		return "", fmt.Errorf("meshalign: mode %q must be nearest, floor or ceil", s)
	}
}

// ParseMeshAlignAxes validates and canonicalizes an axis subset string (e.g. "ZX" -> "xz").
func ParseMeshAlignAxes(s string) (string, error) {
	mask, err := malnParseAxesMask(s)
	if err != nil {
		return "", err
	}
	return mask.Canonical(), nil
}

// MeshAlignReport summarizes an AlignMeshBuilt or AlignMeshGLB run.
type MeshAlignReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesSnapped     int        `json:"verticesSnapped"`
	UVsSnapped          int        `json:"uvsSnapped"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	MeanDisplacement    float64    `json:"meanDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	Grid                float64    `json:"grid"`
	Axes                string     `json:"axes"`
	Mode                string     `json:"mode"`
	UVGrid              float64    `json:"uvGrid,omitempty"`
	Ground              bool       `json:"ground,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
}

type malnAxisMask struct {
	x, y, z bool
}

func (m malnAxisMask) Canonical() string {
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

func malnParseAxesMask(s string) (malnAxisMask, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return malnAxisMask{}, fmt.Errorf("meshalign: axes %q must contain at least one of x, y, z", s)
	}
	var mask malnAxisMask
	for i := range len(trimmed) {
		switch trimmed[i] {
		case 'x':
			mask.x = true
		case 'y':
			mask.y = true
		case 'z':
			mask.z = true
		default:
			return malnAxisMask{}, fmt.Errorf("meshalign: invalid axis %q in %q (allowed: x, y, z)", string(trimmed[i]), s)
		}
	}
	return mask, nil
}

func malnNormalizeOptions(o *MeshAlignOptions) (malnAxisMask, error) {
	if !malnIsFiniteFloat(o.Grid) || o.Grid < 0 {
		return malnAxisMask{}, fmt.Errorf("meshalign: grid must be non-negative and finite, got %v", o.Grid)
	}
	if !malnIsFiniteFloat(o.UVGrid) || o.UVGrid < 0 {
		return malnAxisMask{}, fmt.Errorf("meshalign: uv-grid must be non-negative and finite, got %v", o.UVGrid)
	}
	if o.Grid == 0 && o.UVGrid == 0 {
		return malnAxisMask{}, errors.New("meshalign: grid must be positive unless uv-grid is set")
	}

	if strings.TrimSpace(o.Mode) == "" {
		o.Mode = "nearest"
	} else {
		mode, err := ParseMeshAlignMode(o.Mode)
		if err != nil {
			return malnAxisMask{}, err
		}
		o.Mode = mode
	}

	var mask malnAxisMask
	if strings.TrimSpace(o.Axes) == "" {
		mask = malnAxisMask{x: true, y: true, z: true}
		o.Axes = "xyz"
	} else {
		var err error
		mask, err = malnParseAxesMask(o.Axes)
		if err != nil {
			return malnAxisMask{}, err
		}
		o.Axes = mask.Canonical()
	}
	return mask, nil
}

type malnPrimRef struct {
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

type malnPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

// AlignMeshBuilt snaps vertex positions and/or UV coordinates in b in place to a regular
// grid, optionally grounds the mesh on y = 0, and optionally recomputes smooth normals.
// All other attributes (materials, joints, weights, vertex colors, node hierarchy) are preserved.
func AlignMeshBuilt(b *scenemodel.Built, opts MeshAlignOptions) (MeshAlignReport, error) {
	if b == nil {
		return MeshAlignReport{}, errors.New("meshalign: nil built scene")
	}
	mask, err := malnNormalizeOptions(&opts)
	if err != nil {
		return MeshAlignReport{}, err
	}

	rep := MeshAlignReport{
		Grid:             malnCleanZero64(opts.Grid),
		Axes:             opts.Axes,
		Mode:             opts.Mode,
		UVGrid:           malnCleanZero64(opts.UVGrid),
		Ground:           opts.Ground,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	prims := make([]malnPrimRef, 0)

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
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			prims = append(prims, malnPrimRef{
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
		}
	}

	rep.PrimitivesProcessed = len(prims)
	if len(prims) == 0 {
		return rep, nil
	}

	var sumDisp float64
	var maxDisp float64
	vertsSnapped := 0
	uvsSnapped := 0

	var snapMin, snapMax [3]float64
	hasSnapBounds := false

	for pi := range prims {
		pr := &prims[pi]
		m := &pr.part.Mesh

		if opts.Grid > 0 {
			snapped, maxD, sumD := malnSnapPositions(m, opts.Grid, mask, opts.Mode, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			vertsSnapped += snapped
			sumDisp += sumD
			if maxD > maxDisp {
				maxDisp = maxD
			}
			for li := range pr.part.LODs {
				malnSnapPositions(&pr.part.LODs[li].Mesh, opts.Grid, mask, opts.Mode, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			}
		}

		if opts.UVGrid > 0 {
			uvsSnapped += malnSnapUVs(m, opts.UVGrid, opts.Mode)
			for li := range pr.part.LODs {
				malnSnapUVs(&pr.part.LODs[li].Mesh, opts.UVGrid, opts.Mode)
			}
		}

		for _, pos := range m.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if malnIsFiniteVec3(wp) {
				malnIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &snapMin, &snapMax, &hasSnapBounds)
			}
		}
	}

	// Ground shifts all vertices vertically so the post-snap minimum Y rests on y = 0.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	if opts.Ground && hasSnapBounds && snapMin[1] != 0 {
		dy := -snapMin[1]
		for pi := range prims {
			pr := &prims[pi]
			malnShiftY(&pr.part.Mesh, dy, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			for li := range pr.part.LODs {
				malnShiftY(&pr.part.LODs[li].Mesh, dy, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			}
			for _, pos := range pr.part.Mesh.Positions {
				wp := pos
				if pr.hasWM {
					wp = pr.wm.TransformPoint(pos)
				}
				if malnIsFiniteVec3(wp) {
					malnIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasFinalBounds)
				}
			}
		}
	} else {
		finalMin = snapMin
		finalMax = snapMax
		hasFinalBounds = hasSnapBounds
	}

	if opts.RecomputeNormals {
		for pi := range prims {
			pr := &prims[pi]
			hadTangents := len(pr.part.Mesh.Tangents) == len(pr.part.Mesh.Positions) && len(pr.part.Mesh.Tangents) > 0
			malnRecalcSmoothNormals(&pr.part.Mesh)
			if hadTangents {
				malnRefreshTangents(&pr.part.Mesh)
			}
			for li := range pr.part.LODs {
				lod := &pr.part.LODs[li].Mesh
				lodHadTangents := len(lod.Tangents) == len(lod.Positions) && len(lod.Tangents) > 0
				malnRecalcSmoothNormals(lod)
				if lodHadTangents {
					malnRefreshTangents(lod)
				}
			}
		}
	}

	rep.VerticesSnapped = vertsSnapped
	rep.UVsSnapped = uvsSnapped
	rep.MaxDisplacement = malnCleanZero64(maxDisp)
	if vertsSnapped > 0 {
		rep.MeanDisplacement = malnCleanZero64(sumDisp / float64(vertsSnapped))
	}
	if hasFinalBounds {
		rep.BoundsMin = malnCleanVec3_64(finalMin)
		rep.BoundsMax = malnCleanVec3_64(finalMax)
	}
	return rep, nil
}

// AlignMeshGLB loads inPath, snaps vertices and/or UVs to the configured grid,
// optionally grounds and recomputes normals, and writes the resulting deterministic GLB
// atomically to outPath.
func AlignMeshGLB(inPath, outPath string, opts MeshAlignOptions) (MeshAlignReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshAlignReport{}, errors.New("meshalign: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshAlignReport{}, errors.New("meshalign: output path is required")
	}
	if _, err := malnNormalizeOptions(&opts); err != nil {
		return MeshAlignReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshAlignReport{}, fmt.Errorf("meshalign: load %s: %s", inPath, d.Message)
			}
		}
		return MeshAlignReport{}, fmt.Errorf("meshalign: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := AlignMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshAlignReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: mkdir: %w", err)
	}
	if err := malnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshAlignReport{}, fmt.Errorf("meshalign: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func malnSnapFloat(v, step float64, mode string) float64 {
	q := v / step
	tol := malnSnapEps * max(1.0, math.Abs(q))
	switch mode {
	case "floor":
		q = math.Floor(q + tol)
	case "ceil":
		q = math.Ceil(q - tol)
	default: // "nearest"
		q = math.Round(q)
	}
	return malnCleanZero64(q * step)
}

func malnSnapPositions(
	m *render3d.Mesh,
	grid float64,
	mask malnAxisMask,
	mode string,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) (snapped int, maxDisp, sumDisp float64) {
	for i, pos := range m.Positions {
		wp := pos
		if hasWM {
			wp = wm.TransformPoint(pos)
		}
		if !malnIsFiniteVec3(wp) {
			continue
		}
		ox, oy, oz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		nx, ny, nz := ox, oy, oz
		if mask.x {
			nx = malnSnapFloat(ox, grid, mode)
		}
		if mask.y {
			ny = malnSnapFloat(oy, grid, mode)
		}
		if mask.z {
			nz = malnSnapFloat(oz, grid, mode)
		}

		dx, dy, dz := nx-ox, ny-oy, nz-oz
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dist > maxDisp {
			maxDisp = dist
		}
		sumDisp += dist
		snapped++

		newWorld := math3d.Vec3{
			X: malnCleanZero32(float32(nx)),
			Y: malnCleanZero32(float32(ny)),
			Z: malnCleanZero32(float32(nz)),
		}
		if hasWM && hasInvWM {
			lp := invWM.TransformPoint(newWorld)
			m.Positions[i] = math3d.Vec3{
				X: malnCleanZero32(lp.X),
				Y: malnCleanZero32(lp.Y),
				Z: malnCleanZero32(lp.Z),
			}
		} else {
			m.Positions[i] = newWorld
		}
	}
	return snapped, maxDisp, sumDisp
}

func malnSnapUVs(m *render3d.Mesh, uvGrid float64, mode string) int {
	count := 0
	for i, uv := range m.UVs {
		if !malnIsFiniteVec2(uv) {
			continue
		}
		m.UVs[i] = math3d.Vec2{
			X: malnCleanZero32(float32(malnSnapFloat(float64(uv.X), uvGrid, mode))),
			Y: malnCleanZero32(float32(malnSnapFloat(float64(uv.Y), uvGrid, mode))),
		}
		count++
	}
	for i, uv := range m.UV2s {
		if !malnIsFiniteVec2(uv) {
			continue
		}
		m.UV2s[i] = math3d.Vec2{
			X: malnCleanZero32(float32(malnSnapFloat(float64(uv.X), uvGrid, mode))),
			Y: malnCleanZero32(float32(malnSnapFloat(float64(uv.Y), uvGrid, mode))),
		}
		count++
	}
	return count
}

func malnShiftY(m *render3d.Mesh, dy float64, hasWM, hasInvWM bool, wm, invWM math3d.Mat4) {
	for i, pos := range m.Positions {
		if hasWM && hasInvWM {
			wp := wm.TransformPoint(pos)
			if !malnIsFiniteVec3(wp) {
				continue
			}
			newWorld := math3d.Vec3{
				X: wp.X,
				Y: malnCleanZero32(float32(float64(wp.Y) + dy)),
				Z: wp.Z,
			}
			lp := invWM.TransformPoint(newWorld)
			m.Positions[i] = math3d.Vec3{
				X: malnCleanZero32(lp.X),
				Y: malnCleanZero32(lp.Y),
				Z: malnCleanZero32(lp.Z),
			}
		} else {
			if !malnIsFiniteVec3(pos) {
				continue
			}
			m.Positions[i] = math3d.Vec3{
				X: pos.X,
				Y: malnCleanZero32(float32(float64(pos.Y) + dy)),
				Z: pos.Z,
			}
		}
	}
}

func malnExtractTriangles(m *render3d.Mesh) [][3]int {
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

func malnQuantizePos(x, y, z float64) malnPosKey {
	return malnPosKey{
		X: int64(math.Round(x * malnWeldScale)),
		Y: int64(math.Round(y * malnWeldScale)),
		Z: int64(math.Round(z * malnWeldScale)),
	}
}

func malnTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= malnEps || !malnIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func malnCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= malnEps || lv <= malnEps {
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

func malnRecalcSmoothNormals(m *render3d.Mesh) {
	tris := malnExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[malnPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := malnQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := malnTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			malnCornerAngle(p0, p1, p2),
			malnCornerAngle(p1, p2, p0),
			malnCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > malnEps {
			groupNorm[s] = math3d.Vec3{
				X: malnCleanZero32(float32(sx / l)),
				Y: malnCleanZero32(float32(sy / l)),
				Z: malnCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: malnCleanZero32(float32(fn[0])),
				Y: malnCleanZero32(float32(fn[1])),
				Z: malnCleanZero32(float32(fn[2])),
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

func malnRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func malnIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func malnIsFiniteVec3(v math3d.Vec3) bool {
	return malnIsFiniteFloat(float64(v.X)) &&
		malnIsFiniteFloat(float64(v.Y)) &&
		malnIsFiniteFloat(float64(v.Z))
}

func malnIsFiniteVec2(v math3d.Vec2) bool {
	return malnIsFiniteFloat(float64(v.X)) &&
		malnIsFiniteFloat(float64(v.Y))
}

func malnCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func malnCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func malnCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		malnCleanZero64(v[0]),
		malnCleanZero64(v[1]),
		malnCleanZero64(v[2]),
	}
}

func malnIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func malnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshalign-*.tmp")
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
