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
	msphDefaultFactor = 1.0
	msphMinFactor     = -1.0
	msphMaxFactor     = 2.0
	msphWeldScale     = 1e5
	msphEps           = 1e-12
)

// MeshSpherizeOptions configures SpherizeMeshBuilt and SpherizeMeshGLB.
type MeshSpherizeOptions struct {
	// Shape selects the target projection primitive: "sphere" (default), "cylinder", or "cuboid".
	Shape string
	// Factor blends between original positions (0.0) and the projected target shape (1.0),
	// allowed range [-1.0, 2.0] (default 1.0). Values > 1 overshoot; negative values invert.
	Factor float64
	// Radius is the target radius (or cuboid half-extent) in metres (>= 0; 0 uses the mesh's
	// mean radial distance from center).
	Radius float64
	// Axis selects the cylinder alignment axis ("x", "y", or "z", default "y") when Shape is "cylinder".
	Axis string
	// Axes restricts which spatial coordinates are deformed: non-empty subset of x, y, z
	// (case-insensitive, default "xyz").
	Axes string
	// Center selects the projection origin: "bounds" (bounding-box center, default),
	// "centroid" (mean unique vertex position), or "origin" (0,0,0).
	Center string
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present)
	// after projection (default true).
	RecomputeNormals bool
}

// DefaultMeshSpherizeOptions returns the default cast/spherize options.
func DefaultMeshSpherizeOptions() MeshSpherizeOptions {
	return MeshSpherizeOptions{
		Shape:            "sphere",
		Factor:           msphDefaultFactor,
		Radius:           0,
		Axis:             "y",
		Axes:             "xyz",
		Center:           "bounds",
		RecomputeNormals: true,
	}
}

// ParseMeshSpherizeShape validates and normalizes a cast shape name.
func ParseMeshSpherizeShape(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "sphere":
		return "sphere", nil
	case "cylinder":
		return "cylinder", nil
	case "cuboid":
		return "cuboid", nil
	default:
		return "", fmt.Errorf("meshspherize: shape %q must be sphere, cylinder or cuboid", s)
	}
}

// ParseMeshSpherizeAxes validates and canonicalizes an axis subset string (e.g. "ZX" -> "xz").
func ParseMeshSpherizeAxes(s string) (string, error) {
	mask, err := msphParseAxesMask(s)
	if err != nil {
		return "", err
	}
	return mask.Canonical(), nil
}

// ParseMeshSpherizeCenter validates and normalizes a projection center mode.
func ParseMeshSpherizeCenter(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "bounds":
		return "bounds", nil
	case "centroid":
		return "centroid", nil
	case "origin":
		return "origin", nil
	default:
		return "", fmt.Errorf("meshspherize: center %q must be bounds, centroid or origin", s)
	}
}

// MeshSpherizeReport summarizes a SpherizeMeshBuilt or SpherizeMeshGLB run.
type MeshSpherizeReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Shape               string     `json:"shape"`
	Factor              float64    `json:"factor"`
	TargetRadius        float64    `json:"targetRadius"`
	MeanRadiusBefore    float64    `json:"meanRadiusBefore"`
	MeanRadiusAfter     float64    `json:"meanRadiusAfter"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	Axis                string     `json:"axis,omitempty"`
	Axes                string     `json:"axes,omitempty"`
	Center              string     `json:"center,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
}

type msphAxisMask struct {
	x, y, z bool
}

func (m msphAxisMask) Canonical() string {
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

func msphParseAxesMask(s string) (msphAxisMask, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return msphAxisMask{}, fmt.Errorf("meshspherize: axes %q must contain at least one of x, y, z", s)
	}
	var mask msphAxisMask
	for i := range len(trimmed) {
		switch trimmed[i] {
		case 'x':
			mask.x = true
		case 'y':
			mask.y = true
		case 'z':
			mask.z = true
		default:
			return msphAxisMask{}, fmt.Errorf("meshspherize: invalid axis %q in %q (allowed: x, y, z)", string(trimmed[i]), s)
		}
	}
	return mask, nil
}

func msphNormalizeOptions(o *MeshSpherizeOptions) (msphAxisMask, error) {
	if strings.TrimSpace(o.Shape) == "" {
		o.Shape = "sphere"
	} else {
		shape, err := ParseMeshSpherizeShape(o.Shape)
		if err != nil {
			return msphAxisMask{}, err
		}
		o.Shape = shape
	}

	if !msphIsFiniteFloat(o.Factor) || o.Factor < msphMinFactor || o.Factor > msphMaxFactor {
		return msphAxisMask{}, fmt.Errorf("meshspherize: factor must be finite and in [%g, %g], got %v", msphMinFactor, msphMaxFactor, o.Factor)
	}
	if !msphIsFiniteFloat(o.Radius) || o.Radius < 0 {
		return msphAxisMask{}, fmt.Errorf("meshspherize: radius must be finite and >= 0, got %v", o.Radius)
	}

	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = "y"
	} else {
		axis, err := authorcore.ParseMeshSpherizeAxis(o.Axis)
		if err != nil {
			return msphAxisMask{}, err
		}
		o.Axis = axis
	}

	var mask msphAxisMask
	if strings.TrimSpace(o.Axes) == "" {
		mask = msphAxisMask{x: true, y: true, z: true}
		o.Axes = "xyz"
	} else {
		var err error
		mask, err = msphParseAxesMask(o.Axes)
		if err != nil {
			return msphAxisMask{}, err
		}
		o.Axes = mask.Canonical()
	}

	if strings.TrimSpace(o.Center) == "" {
		o.Center = "bounds"
	} else {
		center, err := ParseMeshSpherizeCenter(o.Center)
		if err != nil {
			return msphAxisMask{}, err
		}
		o.Center = center
	}

	return mask, nil
}

type msphPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msphPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

// SpherizeMeshBuilt projects all visible drawable parts in b onto a sphere,
// cylinder, or cuboid in place, blending by opts.Factor and restricting
// deformation to opts.Axes.
func SpherizeMeshBuilt(b *scenemodel.Built, opts MeshSpherizeOptions) (MeshSpherizeReport, error) {
	if b == nil {
		return MeshSpherizeReport{}, errors.New("meshspherize: nil built scene")
	}
	mask, err := msphNormalizeOptions(&opts)
	if err != nil {
		return MeshSpherizeReport{}, err
	}

	rep := MeshSpherizeReport{
		Shape:            opts.Shape,
		Factor:           msphCleanZero64(opts.Factor),
		Axis:             opts.Axis,
		Axes:             opts.Axes,
		Center:           opts.Center,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	refs := make([]msphPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !msphNodeVisible(d.Node) {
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
			refs = append(refs, msphPartRef{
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
				refs = append(refs, msphPartRef{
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

	// Pass 1: collect world-space vertex positions, bounds, and welded centroid across primary parts.
	var initMin, initMax [3]float64
	hasInitBounds := false
	seenUnique := make(map[msphPosKey]struct{})
	var centroidSum [3]float64
	uniqueCount := 0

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

			if !ref.isLOD && msphIsFiniteVec3(wp) {
				msphIncludeBounds(w64, &initMin, &initMax, &hasInitBounds)
				key := msphQuantizePos(w64[0], w64[1], w64[2])
				if _, ok := seenUnique[key]; !ok {
					seenUnique[key] = struct{}{}
					centroidSum[0] += w64[0]
					centroidSum[1] += w64[1]
					centroidSum[2] += w64[2]
					uniqueCount++
				}
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	// Determine projection center.
	var center [3]float64
	switch opts.Center {
	case "bounds":
		if hasInitBounds {
			center = [3]float64{
				0.5 * (initMin[0] + initMax[0]),
				0.5 * (initMin[1] + initMax[1]),
				0.5 * (initMin[2] + initMax[2]),
			}
		}
	case "centroid":
		if uniqueCount > 0 {
			inv := 1.0 / float64(uniqueCount)
			center = [3]float64{
				centroidSum[0] * inv,
				centroidSum[1] * inv,
				centroidSum[2] * inv,
			}
		}
	case "origin":
		center = [3]float64{0, 0, 0}
	}

	// Pass 2: measure mean radial distance before projection (in the target shape's metric).
	var sumRBefore float64
	countRBefore := 0
	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		for _, w64 := range ref.worldPos {
			if !msphIsFiniteFloat(w64[0]) || !msphIsFiniteFloat(w64[1]) || !msphIsFiniteFloat(w64[2]) {
				continue
			}
			r := msphMetricRadius(w64[0]-center[0], w64[1]-center[1], w64[2]-center[2], opts.Shape, opts.Axis)
			sumRBefore += r
			countRBefore++
		}
	}
	meanRBefore := 0.0
	if countRBefore > 0 {
		meanRBefore = sumRBefore / float64(countRBefore)
	}
	targetR := opts.Radius
	if targetR == 0 {
		targetR = meanRBefore
	}

	rep.MeanRadiusBefore = msphCleanZero64(meanRBefore)
	rep.TargetRadius = msphCleanZero64(targetR)

	// Pass 3: project vertices, optionally recompute normals, and collect final metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var sumRAfter, maxDisp float64
	countRAfter := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		if opts.Factor != 0 && targetR > 0 {
			for i, w64 := range ref.worldPos {
				if !msphIsFiniteFloat(w64[0]) || !msphIsFiniteFloat(w64[1]) || !msphIsFiniteFloat(w64[2]) {
					continue
				}
				dx := w64[0] - center[0]
				dy := w64[1] - center[1]
				dz := w64[2] - center[2]

				proj := msphProjectOffset(dx, dy, dz, targetR, opts.Shape, opts.Axis)
				ddx := opts.Factor * (proj[0] - dx)
				ddy := opts.Factor * (proj[1] - dy)
				ddz := opts.Factor * (proj[2] - dz)

				if !mask.x {
					ddx = 0
				}
				if !mask.y {
					ddy = 0
				}
				if !mask.z {
					ddz = 0
				}

				if ddx == 0 && ddy == 0 && ddz == 0 {
					continue
				}

				if ref.isIdentity {
					m.Positions[i] = math3d.Vec3{
						X: authorcore.MsphCleanZero32(float32(w64[0] + ddx)),
						Y: authorcore.MsphCleanZero32(float32(w64[1] + ddy)),
						Z: authorcore.MsphCleanZero32(float32(w64[2] + ddz)),
					}
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(ddx),
						Y: float32(ddy),
						Z: float32(ddz),
					})
					orig := m.Positions[i]
					m.Positions[i] = math3d.Vec3{
						X: authorcore.MsphCleanZero32(float32(float64(orig.X) + float64(dl.X))),
						Y: authorcore.MsphCleanZero32(float32(float64(orig.Y) + float64(dl.Y))),
						Z: authorcore.MsphCleanZero32(float32(float64(orig.Z) + float64(dl.Z))),
					}
				}
			}
		}

		if opts.RecomputeNormals {
			msphRecalcSmoothNormals(m)
			if ref.needTangent {
				msphRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if msphIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					msphIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)

					rAfter := msphMetricRadius(w64[0]-center[0], w64[1]-center[1], w64[2]-center[2], opts.Shape, opts.Axis)
					sumRAfter += rAfter
					countRAfter++

					ow := ref.worldPos[i]
					dispX, dispY, dispZ := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
					dist := math.Sqrt(dispX*dispX + dispY*dispY + dispZ*dispZ)
					if dist > maxDisp {
						maxDisp = dist
					}
				}
			}
		}
	}

	if countRAfter > 0 {
		rep.MeanRadiusAfter = msphCleanZero64(sumRAfter / float64(countRAfter))
	}
	rep.MaxDisplacement = msphCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = msphCleanVec3_64(finalMin)
		rep.BoundsMax = msphCleanVec3_64(finalMax)
	}
	return rep, nil
}

// SpherizeMeshGLB loads inPath, projects vertices onto the requested target shape
// (sphere, cylinder, or cuboid), updates bounds and optionally recomputes smooth
// normals, and writes the resulting GLB atomically to outPath.
func SpherizeMeshGLB(inPath, outPath string, opts MeshSpherizeOptions) (MeshSpherizeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSpherizeReport{}, errors.New("meshspherize: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSpherizeReport{}, errors.New("meshspherize: output path is required")
	}
	if _, err := msphNormalizeOptions(&opts); err != nil {
		return MeshSpherizeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSpherizeReport{}, fmt.Errorf("meshspherize: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SpherizeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSpherizeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: mkdir: %w", err)
	}
	if err := msphWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSpherizeReport{}, fmt.Errorf("meshspherize: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Projection and geometry helpers ---

func msphMetricRadius(dx, dy, dz float64, shape, axis string) float64 {
	switch shape {
	case "cylinder":
		switch axis {
		case "x":
			return math.Hypot(dy, dz)
		case "z":
			return math.Hypot(dx, dy)
		default:
			return math.Hypot(dx, dz)
		}
	case "cuboid":
		return max(math.Abs(dx), max(math.Abs(dy), math.Abs(dz)))
	default:
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	}
}

func msphProjectOffset(dx, dy, dz, targetR float64, shape, axis string) [3]float64 {
	r := msphMetricRadius(dx, dy, dz, shape, axis)
	if r <= msphEps || targetR <= 0 {
		return [3]float64{dx, dy, dz}
	}
	scale := targetR / r
	switch shape {
	case "cylinder":
		switch axis {
		case "x":
			return [3]float64{dx, dy * scale, dz * scale}
		case "z":
			return [3]float64{dx * scale, dy * scale, dz}
		default:
			return [3]float64{dx * scale, dy, dz * scale}
		}
	default:
		return [3]float64{dx * scale, dy * scale, dz * scale}
	}
}

func msphNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msphQuantizePos(x, y, z float64) msphPosKey {
	return msphPosKey{
		X: int64(math.Round(x * msphWeldScale)),
		Y: int64(math.Round(y * msphWeldScale)),
		Z: int64(math.Round(z * msphWeldScale)),
	}
}

func msphExtractTriangles(m *render3d.Mesh) [][3]int {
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

func msphTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= msphEps || !msphIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func msphCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= msphEps || lv <= msphEps {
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

func msphRecalcSmoothNormals(m *render3d.Mesh) {
	tris := msphExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[msphPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := msphQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := msphTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			msphCornerAngle(p0, p1, p2),
			msphCornerAngle(p1, p2, p0),
			msphCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > msphEps {
			groupNorm[s] = math3d.Vec3{
				X: authorcore.MsphCleanZero32(float32(sx / l)),
				Y: authorcore.MsphCleanZero32(float32(sy / l)),
				Z: authorcore.MsphCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: authorcore.MsphCleanZero32(float32(fn[0])),
				Y: authorcore.MsphCleanZero32(float32(fn[1])),
				Z: authorcore.MsphCleanZero32(float32(fn[2])),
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

func msphRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func msphIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msphIsFiniteVec3(v math3d.Vec3) bool {
	return msphIsFiniteFloat(float64(v.X)) &&
		msphIsFiniteFloat(float64(v.Y)) &&
		msphIsFiniteFloat(float64(v.Z))
}

func msphCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msphCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		msphCleanZero64(v[0]),
		msphCleanZero64(v[1]),
		msphCleanZero64(v[2]),
	}
}

func msphIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func msphWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshspherize-*.tmp")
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
