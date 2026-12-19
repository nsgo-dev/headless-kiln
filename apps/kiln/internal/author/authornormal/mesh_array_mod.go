package authornormal

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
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
	"github.com/nsgo-dev/nsgo/core"
)

const (
	marrModDefaultMode         = "linear"
	marrModDefaultCount        = 4
	marrModMinCount            = 1
	marrModMaxCount            = 256
	marrModDefaultCols         = 3
	marrModDefaultRows         = 3
	marrModMinGridDim          = 1
	marrModMaxGridDim          = 64
	marrModDefaultRadius       = 2.0
	marrModDefaultArcDeg       = 360.0
	marrModDefaultAxis         = "y"
	marrModDefaultAlignTangent = true
	marrModDefaultStepRotY     = 0.0
	marrModDefaultStepScale    = 1.0
	marrModMinStepScale        = 0.1
	marrModMaxStepScale        = 5.0
	marrModDefaultJitter       = 0.0
	marrModDefaultSeed         = int64(1)
	marrModEps                 = 1e-12
)

// MeshArrayModOptions configures ArrayMeshBuilt and ArrayMeshGLB.
type MeshArrayModOptions struct {
	// Mode selects the array layout: "linear" (default), "radial", or "grid".
	Mode string
	// Count is the copy count for "linear" and "radial" modes (default 4, range 1..256).
	Count int
	// Cols and Rows are the XZ grid dimensions for "grid" mode (defaults 3, 3, range 1..64).
	Cols int
	Rows int
	// Offset is the constant translation step in metres per copy (linear and grid modes).
	Offset [3]float64
	// Relative is the bounding-box-relative spacing factor per copy.
	// Defaults to [1, 0, 0] in linear mode and [1, 0, 1] in grid mode when both Offset and Relative are zero.
	Relative [3]float64
	// Radius is the circle radius in metres for "radial" mode (default 2.0, >= 0).
	Radius float64
	// ArcDeg is the angular sweep in degrees for "radial" mode (default 360.0, range -360..360, non-zero).
	ArcDeg float64
	// HasArc marks ArcDeg as explicitly provided so zero can be rejected as invalid.
	HasArc bool
	// Axis selects the rotation axis for "radial" mode: "x", "y" (default), or "z".
	Axis string
	// AlignTangent rotates each radial instance to face outward/tangentially around the ring (default true).
	AlignTangent bool
	// StepRotY is the incremental Y rotation in degrees per linear step (default 0.0).
	StepRotY float64
	// StepScale is the incremental uniform scale multiplier per linear step (default 1.0, range 0.1..5.0).
	StepScale float64
	// HasStepScale marks StepScale as explicitly provided so out-of-range zero is rejected.
	HasStepScale bool
	// Jitter is the optional seeded random position jitter amplitude in metres (>= 0, default 0.0).
	Jitter float64
	// Seed is the deterministic PRNG seed for Jitter (default 1).
	Seed int64
}

// DefaultMeshArrayModOptions returns the default Blender Array modifier options.
func DefaultMeshArrayModOptions() MeshArrayModOptions {
	return MeshArrayModOptions{
		Mode:         marrModDefaultMode,
		Count:        marrModDefaultCount,
		Cols:         marrModDefaultCols,
		Rows:         marrModDefaultRows,
		Radius:       marrModDefaultRadius,
		ArcDeg:       marrModDefaultArcDeg,
		Axis:         marrModDefaultAxis,
		AlignTangent: marrModDefaultAlignTangent,
		StepRotY:     marrModDefaultStepRotY,
		StepScale:    marrModDefaultStepScale,
		Jitter:       marrModDefaultJitter,
		Seed:         marrModDefaultSeed,
	}
}

// ParseMeshArrayModMode validates and canonicalizes a mesharray mode name.
func ParseMeshArrayModMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "linear":
		return "linear", nil
	case "radial":
		return "radial", nil
	case "grid":
		return "grid", nil
	default:
		return "", fmt.Errorf("mesharray: unknown mode %q (want linear, radial, or grid)", s)
	}
}

// ParseMeshArrayModAxis validates and canonicalizes a mesharray rotation axis ("x", "y", or "z").
func ParseMeshArrayModAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "y":
		return "y", nil
	case "x":
		return "x", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("mesharray: unknown axis %q (want x, y, or z)", s)
	}
}

// MeshArrayModReport summarizes an ArrayMeshBuilt or ArrayMeshGLB run.
type MeshArrayModReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	InstancesCreated    int        `json:"instancesCreated"`
	VerticesBefore      int        `json:"verticesBefore"`
	VerticesAfter       int        `json:"verticesAfter"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	Mode                string     `json:"mode"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func marrModNormalizeOptions(o *MeshArrayModOptions) error {
	mode, err := ParseMeshArrayModMode(o.Mode)
	if err != nil {
		return err
	}
	o.Mode = mode

	if o.Count == 0 {
		o.Count = marrModDefaultCount
	}
	if o.Count < marrModMinCount || o.Count > marrModMaxCount {
		return fmt.Errorf("mesharray: count must be in %d..%d, got %d", marrModMinCount, marrModMaxCount, o.Count)
	}

	if o.Cols == 0 {
		o.Cols = marrModDefaultCols
	}
	if o.Cols < marrModMinGridDim || o.Cols > marrModMaxGridDim {
		return fmt.Errorf("mesharray: cols must be in %d..%d, got %d", marrModMinGridDim, marrModMaxGridDim, o.Cols)
	}

	if o.Rows == 0 {
		o.Rows = marrModDefaultRows
	}
	if o.Rows < marrModMinGridDim || o.Rows > marrModMaxGridDim {
		return fmt.Errorf("mesharray: rows must be in %d..%d, got %d", marrModMinGridDim, marrModMaxGridDim, o.Rows)
	}

	for i := range 3 {
		if !marrModIsFiniteFloat(o.Offset[i]) {
			return fmt.Errorf("mesharray: offset[%d] must be finite, got %v", i, o.Offset[i])
		}
		if !marrModIsFiniteFloat(o.Relative[i]) {
			return fmt.Errorf("mesharray: relative[%d] must be finite, got %v", i, o.Relative[i])
		}
	}

	zeroOffset := o.Offset == [3]float64{}
	zeroRelative := o.Relative == [3]float64{}
	if zeroOffset && zeroRelative {
		switch o.Mode {
		case "linear":
			o.Relative = [3]float64{1, 0, 0}
		case "grid":
			o.Relative = [3]float64{1, 0, 1}
		}
	}

	if !marrModIsFiniteFloat(o.Radius) || o.Radius < 0 {
		return fmt.Errorf("mesharray: radius must be finite and >= 0, got %v", o.Radius)
	}

	if !marrModIsFiniteFloat(o.ArcDeg) {
		return fmt.Errorf("mesharray: arc must be finite, got %v", o.ArcDeg)
	}
	if o.ArcDeg == 0 {
		if o.HasArc {
			return fmt.Errorf("mesharray: arc must be non-zero in [-360..360], got %v", o.ArcDeg)
		}
		o.ArcDeg = marrModDefaultArcDeg
	}
	if o.ArcDeg < -360.0 || o.ArcDeg > 360.0 {
		return fmt.Errorf("mesharray: arc must be in [-360..360] and non-zero, got %v", o.ArcDeg)
	}

	axis, err := ParseMeshArrayModAxis(o.Axis)
	if err != nil {
		return err
	}
	o.Axis = axis

	if !marrModIsFiniteFloat(o.StepRotY) {
		return fmt.Errorf("mesharray: step-rot-y must be finite, got %v", o.StepRotY)
	}

	if !marrModIsFiniteFloat(o.StepScale) {
		return fmt.Errorf("mesharray: step-scale must be finite, got %v", o.StepScale)
	}
	if o.StepScale == 0 && !o.HasStepScale {
		o.StepScale = marrModDefaultStepScale
	}
	if o.StepScale < marrModMinStepScale || o.StepScale > marrModMaxStepScale {
		return fmt.Errorf("mesharray: step-scale must be in %.1f..%.1f, got %v", marrModMinStepScale, marrModMaxStepScale, o.StepScale)
	}

	if !marrModIsFiniteFloat(o.Jitter) || o.Jitter < 0 {
		return fmt.Errorf("mesharray: jitter must be finite and >= 0, got %v", o.Jitter)
	}

	return nil
}

// marrModMat4 is a row-major 4x4 float64 matrix for instance transforms.
type marrModMat4 [16]float64

func marrModMat4Identity() marrModMat4 {
	return marrModMat4{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func marrModMat4FromMath3d(m math3d.Mat4) marrModMat4 {
	var out marrModMat4
	for r := range 4 {
		for c := range 4 {
			out[r*4+c] = float64(m.At(r, c))
		}
	}
	return out
}

func marrModMat4Mul(a, b marrModMat4) marrModMat4 {
	var out marrModMat4
	for r := range 4 {
		for c := range 4 {
			out[r*4+c] = a[r*4+0]*b[0*4+c] +
				a[r*4+1]*b[1*4+c] +
				a[r*4+2]*b[2*4+c] +
				a[r*4+3]*b[3*4+c]
		}
	}
	return out
}

func marrModMat4Translate(tx, ty, tz float64) marrModMat4 {
	return marrModMat4{
		1, 0, 0, tx,
		0, 1, 0, ty,
		0, 0, 1, tz,
		0, 0, 0, 1,
	}
}

func marrModMat4Scale(s float64) marrModMat4 {
	return marrModMat4{
		s, 0, 0, 0,
		0, s, 0, 0,
		0, 0, s, 0,
		0, 0, 0, 1,
	}
}

func marrModMat4RotAxis(axis string, rad float64) marrModMat4 {
	c := math.Cos(rad)
	s := math.Sin(rad)
	switch axis {
	case "x":
		return marrModMat4{
			1, 0, 0, 0,
			0, c, -s, 0,
			0, s, c, 0,
			0, 0, 0, 1,
		}
	case "z":
		return marrModMat4{
			c, -s, 0, 0,
			s, c, 0, 0,
			0, 0, 1, 0,
			0, 0, 0, 1,
		}
	default: // "y"
		return marrModMat4{
			c, 0, s, 0,
			0, 1, 0, 0,
			-s, 0, c, 0,
			0, 0, 0, 1,
		}
	}
}

func marrModTransformPoint(m marrModMat4, p math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	return math3d.Vec3{
		X: marrModCleanZero32(float32(m[0]*x + m[1]*y + m[2]*z + m[3])),
		Y: marrModCleanZero32(float32(m[4]*x + m[5]*y + m[6]*z + m[7])),
		Z: marrModCleanZero32(float32(m[8]*x + m[9]*y + m[10]*z + m[11])),
	}
}

func marrModComputeInstances(opts MeshArrayModOptions, bboxSize [3]float64) []marrModMat4 {
	var rng *rand.Rand
	if opts.Jitter > 0 {
		s1 := uint64(opts.Seed)
		s2 := s1 ^ 0x9e3779b97f4a7c15
		if s2 == 0 {
			s2 = 0x517cc1b727220a95
		}
		rng = rand.New(rand.NewPCG(s1, s2))
	}

	nextJitter := func() (float64, float64, float64) {
		if rng == nil {
			return 0, 0, 0
		}
		return (rng.Float64()*2 - 1) * opts.Jitter,
			(rng.Float64()*2 - 1) * opts.Jitter,
			(rng.Float64()*2 - 1) * opts.Jitter
	}

	switch opts.Mode {
	case "radial":
		out := make([]marrModMat4, 0, opts.Count)
		fullCircle := math.Abs(opts.ArcDeg) >= 360.0-1e-9
		for i := range opts.Count {
			var angleDeg float64
			if fullCircle {
				angleDeg = float64(i) * opts.ArcDeg / float64(opts.Count)
			} else if opts.Count > 1 {
				angleDeg = float64(i) * opts.ArcDeg / float64(opts.Count-1)
			}
			theta := angleDeg * math.Pi / 180.0
			c, s := math.Cos(theta), math.Sin(theta)
			var tx, ty, tz float64
			switch opts.Axis {
			case "x":
				ty = opts.Radius * c
				tz = opts.Radius * s
			case "z":
				tx = opts.Radius * c
				ty = opts.Radius * s
			default: // "y"
				tx = opts.Radius * c
				tz = -opts.Radius * s
			}
			jx, jy, jz := nextJitter()
			tr := marrModMat4Translate(tx+jx, ty+jy, tz+jz)
			if opts.AlignTangent {
				rot := marrModMat4RotAxis(opts.Axis, theta)
				out = append(out, marrModMat4Mul(tr, rot))
			} else {
				out = append(out, tr)
			}
		}
		return out

	case "grid":
		stepX := opts.Offset[0] + opts.Relative[0]*bboxSize[0]
		stepZ := opts.Offset[2] + opts.Relative[2]*bboxSize[2]
		out := make([]marrModMat4, 0, opts.Cols*opts.Rows)
		for r := range opts.Rows {
			for c := range opts.Cols {
				jx, jy, jz := nextJitter()
				tx := float64(c)*stepX + jx
				ty := jy
				tz := float64(r)*stepZ + jz
				out = append(out, marrModMat4Translate(tx, ty, tz))
			}
		}
		return out

	default: // "linear"
		stepX := opts.Offset[0] + opts.Relative[0]*bboxSize[0]
		stepY := opts.Offset[1] + opts.Relative[1]*bboxSize[1]
		stepZ := opts.Offset[2] + opts.Relative[2]*bboxSize[2]
		out := make([]marrModMat4, 0, opts.Count)
		for i := range opts.Count {
			fi := float64(i)
			jx, jy, jz := nextJitter()
			tr := marrModMat4Translate(fi*stepX+jx, fi*stepY+jy, fi*stepZ+jz)
			m := tr
			if opts.StepRotY != 0 && i > 0 {
				rot := marrModMat4RotAxis("y", fi*opts.StepRotY*math.Pi/180.0)
				m = marrModMat4Mul(m, rot)
			}
			if opts.StepScale != 1.0 && i > 0 {
				sc := marrModMat4Scale(math.Pow(opts.StepScale, fi))
				m = marrModMat4Mul(m, sc)
			}
			out = append(out, m)
		}
		return out
	}
}

type marrModPrimRef struct {
	drawable *scenemodel.Drawable
	part     *scenemodel.Part
	hasWM    bool
	wm       math3d.Mat4
	wm64     marrModMat4
	invWM64  marrModMat4
	hasInvWM bool
}

// ArrayMeshBuilt duplicates all mesh primitives in b according to opts (linear, radial,
// or 2D grid) and bakes the copies in place into draw-call-optimized primitives while
// transforming positions, normals, and tangents and preserving UVs and materials.
func ArrayMeshBuilt(b *scenemodel.Built, opts MeshArrayModOptions) (MeshArrayModReport, error) {
	if b == nil {
		return MeshArrayModReport{}, errors.New("mesharray: nil built scene")
	}
	if err := marrModNormalizeOptions(&opts); err != nil {
		return MeshArrayModReport{}, err
	}

	rep := MeshArrayModReport{
		Mode: opts.Mode,
	}

	ident := math3d.Mat4Identity()
	prims := make([]marrModPrimRef, 0)
	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		var wm64, invWM64 marrModMat4
		hasWM := false
		hasInvWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				wm64 = marrModMat4FromMath3d(m)
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM64 = marrModMat4FromMath3d(inv)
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
			rep.VerticesBefore += n
			rep.TrianglesBefore += marrModMeshTriangles(&p.Mesh)
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if marrModIsFiniteVec3(wp) {
					marrModIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
				}
			}
			prims = append(prims, marrModPrimRef{
				drawable: d,
				part:     p,
				hasWM:    hasWM,
				wm:       wm,
				wm64:     wm64,
				invWM64:  invWM64,
				hasInvWM: hasInvWM,
			})
		}
	}

	rep.PrimitivesProcessed = len(prims)
	if len(prims) == 0 || !hasBounds {
		return rep, nil
	}

	bboxSize := [3]float64{
		bMax[0] - bMin[0],
		bMax[1] - bMin[1],
		bMax[2] - bMin[2],
	}
	instances := marrModComputeInstances(opts, bboxSize)
	rep.InstancesCreated = len(instances)

	var afterMin, afterMax [3]float64
	hasAfterBounds := false
	drawableBounds := make(map[*scenemodel.Drawable]math3d.AABB)

	for _, pr := range prims {
		bakedMesh, bakedVC := marrModBakePart(pr, instances)
		pr.part.Mesh = bakedMesh
		pr.part.VertexColors = bakedVC

		rep.VerticesAfter += len(bakedMesh.Positions)
		rep.TrianglesAfter += marrModMeshTriangles(&bakedMesh)

		lb, exists := drawableBounds[pr.drawable]
		if !exists {
			lb = math3d.AABBEmpty()
		}
		for _, pos := range bakedMesh.Positions {
			lb = lb.ExpandPoint(pos)
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if marrModIsFiniteVec3(wp) {
				marrModIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &afterMin, &afterMax, &hasAfterBounds)
			}
		}
		drawableBounds[pr.drawable] = lb
	}

	for d, lb := range drawableBounds {
		if d != nil && d.Node != nil {
			d.Node.SetLocalBounds(lb)
		}
	}

	if hasAfterBounds {
		rep.BoundsMin = marrModCleanVec3_64(afterMin)
		rep.BoundsMax = marrModCleanVec3_64(afterMax)
	}

	return rep, nil
}

func marrModBakePart(pr marrModPrimRef, instances []marrModMat4) (render3d.Mesh, []math3d.Vec4) {
	src := pr.part.Mesh
	srcVC := pr.part.VertexColors
	origV := len(src.Positions)
	instCount := len(instances)

	out := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, origV*instCount),
	}
	if len(src.Normals) == origV {
		out.Normals = make([]math3d.Vec3, 0, origV*instCount)
	}
	if len(src.UVs) == origV {
		out.UVs = make([]math3d.Vec2, 0, origV*instCount)
	}
	if len(src.UV2s) == origV {
		out.UV2s = make([]math3d.Vec2, 0, origV*instCount)
	}
	if len(src.Colors) == origV {
		out.Colors = make([]core.Color, 0, origV*instCount)
	}
	if len(src.LinearColors) == origV {
		out.LinearColors = make([]math3d.Vec4, 0, origV*instCount)
	}
	if len(src.Tangents) == origV {
		out.Tangents = make([]math3d.Vec4, 0, origV*instCount)
	}
	if len(src.Indices) > 0 {
		out.Indices = make([]uint32, 0, len(src.Indices)*instCount)
	}
	var outVC []math3d.Vec4
	if len(srcVC) == origV {
		outVC = make([]math3d.Vec4, 0, origV*instCount)
	}

	useWM := pr.hasWM && pr.hasInvWM
	for ci, instMat := range instances {
		mat := instMat
		if useWM {
			mat = marrModMat4Mul(pr.invWM64, marrModMat4Mul(instMat, pr.wm64))
		}

		// Extract upper 3x3 for cofactor (inverse-transpose) normal transform and tangent rotation.
		a00, a01, a02 := mat[0], mat[1], mat[2]
		a10, a11, a12 := mat[4], mat[5], mat[6]
		a20, a21, a22 := mat[8], mat[9], mat[10]

		c00 := a11*a22 - a12*a21
		c01 := -(a10*a22 - a12*a20)
		c02 := a10*a21 - a11*a20
		c10 := -(a01*a22 - a02*a21)
		c11 := a00*a22 - a02*a20
		c12 := -(a00*a21 - a01*a20)
		c20 := a01*a12 - a02*a11
		c21 := -(a00*a12 - a02*a10)
		c22 := a00*a11 - a01*a10

		det := a00*c00 + a01*c01 + a02*c02
		nSign := 1.0
		if det < 0 {
			nSign = -1.0
		}
		useCofactor := math.Abs(det) > 1e-18

		for _, pos := range src.Positions {
			out.Positions = append(out.Positions, marrModTransformPoint(mat, pos))
		}

		if len(src.Normals) == origV {
			for _, n := range src.Normals {
				nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
				var rx, ry, rz float64
				if useCofactor {
					rx = nSign * (c00*nx + c01*ny + c02*nz)
					ry = nSign * (c10*nx + c11*ny + c12*nz)
					rz = nSign * (c20*nx + c21*ny + c22*nz)
				} else {
					rx = a00*nx + a01*ny + a02*nz
					ry = a10*nx + a11*ny + a12*nz
					rz = a20*nx + a21*ny + a22*nz
				}
				l := math.Sqrt(rx*rx + ry*ry + rz*rz)
				if l > marrModEps {
					inv := 1.0 / l
					out.Normals = append(out.Normals, math3d.Vec3{
						X: marrModCleanZero32(float32(rx * inv)),
						Y: marrModCleanZero32(float32(ry * inv)),
						Z: marrModCleanZero32(float32(rz * inv)),
					})
				} else {
					out.Normals = append(out.Normals, n)
				}
			}
		}

		if len(src.Tangents) == origV {
			for _, tg := range src.Tangents {
				tx, ty, tz := float64(tg.X), float64(tg.Y), float64(tg.Z)
				rx := a00*tx + a01*ty + a02*tz
				ry := a10*tx + a11*ty + a12*tz
				rz := a20*tx + a21*ty + a22*tz
				w := tg.W
				if det < 0 {
					w = -w
				}
				l := math.Sqrt(rx*rx + ry*ry + rz*rz)
				if l > marrModEps {
					inv := 1.0 / l
					out.Tangents = append(out.Tangents, math3d.Vec4{
						X: marrModCleanZero32(float32(rx * inv)),
						Y: marrModCleanZero32(float32(ry * inv)),
						Z: marrModCleanZero32(float32(rz * inv)),
						W: w,
					})
				} else {
					out.Tangents = append(out.Tangents, math3d.Vec4{X: tg.X, Y: tg.Y, Z: tg.Z, W: w})
				}
			}
		}

		if len(src.UVs) == origV {
			out.UVs = append(out.UVs, src.UVs...)
		}
		if len(src.UV2s) == origV {
			out.UV2s = append(out.UV2s, src.UV2s...)
		}
		if len(src.Colors) == origV {
			out.Colors = append(out.Colors, src.Colors...)
		}
		if len(src.LinearColors) == origV {
			out.LinearColors = append(out.LinearColors, src.LinearColors...)
		}
		if len(srcVC) == origV {
			outVC = append(outVC, srcVC...)
		}

		if len(src.Indices) > 0 {
			base := uint32(ci * origV)
			if det < 0 {
				for ti := 0; ti+2 < len(src.Indices); ti += 3 {
					out.Indices = append(out.Indices,
						src.Indices[ti]+base,
						src.Indices[ti+2]+base,
						src.Indices[ti+1]+base,
					)
				}
			} else {
				for _, idx := range src.Indices {
					out.Indices = append(out.Indices, idx+base)
				}
			}
		}
	}

	return out, outVC
}

// ArrayMeshGLB loads a GLB file, applies ArrayMeshBuilt with opts, and writes the
// draw-call-optimized arrayed GLB atomically to outPath.
func ArrayMeshGLB(inPath, outPath string, opts MeshArrayModOptions) (MeshArrayModReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshArrayModReport{}, errors.New("mesharray: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshArrayModReport{}, errors.New("mesharray: output path is required")
	}
	if err := marrModNormalizeOptions(&opts); err != nil {
		return MeshArrayModReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshArrayModReport{}, fmt.Errorf("mesharray: load %s: %s", inPath, d.Message)
			}
		}
		return MeshArrayModReport{}, fmt.Errorf("mesharray: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ArrayMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshArrayModReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: mkdir: %w", err)
	}
	if err := marrModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshArrayModReport{}, fmt.Errorf("mesharray: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func marrModMeshTriangles(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func marrModIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func marrModIsFiniteVec3(v math3d.Vec3) bool {
	return marrModIsFiniteFloat(float64(v.X)) &&
		marrModIsFiniteFloat(float64(v.Y)) &&
		marrModIsFiniteFloat(float64(v.Z))
}

func marrModCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func marrModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func marrModCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		marrModCleanZero64(v[0]),
		marrModCleanZero64(v[1]),
		marrModCleanZero64(v[2]),
	}
}

func marrModIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func marrModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".mesharray-*.tmp")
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
