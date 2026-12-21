package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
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
	// DefaultBendAngleDeg is the default total bend or twist angle in degrees.
	DefaultBendAngleDeg = 45.0
	// DefaultBendFactor is the default taper or stretch factor.
	DefaultBendFactor = 0.5
	// DefaultBendHardAngleDeg is the default crease angle threshold in degrees when recomputing normals.
	DefaultBendHardAngleDeg = 60.0

	sdefMoveEps     = 1e-12
	sdefMinScale    = 1e-4
	sdefAxisSpanEps = 1e-12
	sdefAngleRadEps = 1e-9
)

// BendMode selects one of Blender's four Simple Deform modifier modes.
type BendMode string

const (
	BendModeBend    BendMode = "bend"
	BendModeTwist   BendMode = "twist"
	BendModeTaper   BendMode = "taper"
	BendModeStretch BendMode = "stretch"
)

// ParseBendMode validates a Simple Deform mode name.
func ParseBendMode(s string) (BendMode, error) {
	switch BendMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", BendModeBend:
		return BendModeBend, nil
	case BendModeTwist:
		return BendModeTwist, nil
	case BendModeTaper:
		return BendModeTaper, nil
	case BendModeStretch:
		return BendModeStretch, nil
	default:
		return "", fmt.Errorf("unknown bend mode %q (want bend, twist, taper or stretch)", s)
	}
}

// BendAxis selects the primary deformation axis.
type BendAxis string

const (
	BendAxisX BendAxis = "x"
	BendAxisY BendAxis = "y"
	BendAxisZ BendAxis = "z"
)

// ParseBendAxis validates a Simple Deform axis name.
func ParseBendAxis(s string) (BendAxis, error) {
	switch BendAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", BendAxisY:
		return BendAxisY, nil
	case BendAxisX:
		return BendAxisX, nil
	case BendAxisZ:
		return BendAxisZ, nil
	default:
		return "", fmt.Errorf("unknown bend axis %q (want x, y or z)", s)
	}
}

// ParseBendLimits parses a normalized "min,max" span in [0, 1] with min < max.
func ParseBendLimits(s string) ([2]float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return [2]float64{0, 1}, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("limits must be \"min,max\" in [0, 1], got %q", s)
	}
	lo, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	if err != nil || math.IsNaN(lo) || math.IsInf(lo, 0) {
		return [2]float64{}, fmt.Errorf("invalid lower limit in %q", s)
	}
	hi, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err != nil || math.IsNaN(hi) || math.IsInf(hi, 0) {
		return [2]float64{}, fmt.Errorf("invalid upper limit in %q", s)
	}
	if lo < 0 || hi > 1 || lo >= hi {
		return [2]float64{}, fmt.Errorf("limits must satisfy 0 <= min < max <= 1, got %v,%v", lo, hi)
	}
	return [2]float64{lo, hi}, nil
}

// BendCurve shapes how a twist or taper progresses along the active span, mapping the normalized position u in [0, 1] to the fraction of the deformation applied there.
type BendCurve string

const (
	BendCurveLinear    BendCurve = "linear"
	BendCurveSmooth    BendCurve = "smooth"
	BendCurveQuadratic BendCurve = "quadratic"
	BendCurveBulge     BendCurve = "bulge"
)

// ParseBendCurve validates a progression curve name; empty is linear.
func ParseBendCurve(s string) (BendCurve, error) {
	switch BendCurve(strings.ToLower(strings.TrimSpace(s))) {
	case "", BendCurveLinear:
		return BendCurveLinear, nil
	case BendCurveSmooth:
		return BendCurveSmooth, nil
	case BendCurveQuadratic:
		return BendCurveQuadratic, nil
	case BendCurveBulge:
		return BendCurveBulge, nil
	default:
		return "", fmt.Errorf("unknown bend curve %q (want linear, smooth, quadratic or bulge)", s)
	}
}

// BendPivot selects the transverse centre the modes bend, twist and scale around.
type BendPivot string

const (
	// BendPivotCenter deforms around the bounding-box centre of the visible geometry.
	BendPivotCenter BendPivot = "center"
	// BendPivotOrigin deforms around the world origin.
	BendPivotOrigin BendPivot = "origin"
)

// ParseBendPivot validates a pivot name; empty is center.
func ParseBendPivot(s string) (BendPivot, error) {
	switch BendPivot(strings.ToLower(strings.TrimSpace(s))) {
	case "", BendPivotCenter:
		return BendPivotCenter, nil
	case BendPivotOrigin:
		return BendPivotOrigin, nil
	default:
		return "", fmt.Errorf("unknown bend pivot %q (want center or origin)", s)
	}
}

// BendOptions configures BendMesh and BendBuilt.
type BendOptions struct {
	Mode BendMode
	Axis BendAxis
	// BendAxis is the transverse axis the mesh curves toward in bend mode; empty picks x for -axis y or z and y for -axis x.
	BendAxis BendAxis
	// Curve shapes the progression of twist and taper along the active span; empty is linear.
	Curve BendCurve
	// Pivot is the transverse centre of the deformation; empty is the bounding-box centre.
	Pivot            BendPivot
	AngleDeg         float64
	AngleSet         bool
	Factor           float64
	FactorSet        bool
	LimitMin         float64
	LimitMax         float64
	LimitsSet        bool
	LockX            bool
	LockY            bool
	LockZ            bool
	RecalcNormals    bool
	RecalcNormalsSet bool
	HardAngleDeg     float64
	HardAngleSet     bool
}

func (o *BendOptions) Normalize() error {
	mode, err := ParseBendMode(string(o.Mode))
	if err != nil {
		return fmt.Errorf("bend: %w", err)
	}
	o.Mode = mode

	axis, err := ParseBendAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("bend: %w", err)
	}
	o.Axis = axis

	if strings.TrimSpace(string(o.BendAxis)) != "" {
		bendAxis, err := ParseBendAxis(string(o.BendAxis))
		if err != nil {
			return fmt.Errorf("bend: bend-axis: %w", err)
		}
		if o.Mode != BendModeBend {
			return fmt.Errorf("bend: bend-axis applies to bend mode, not %s", o.Mode)
		}
		if bendAxis == o.Axis {
			return fmt.Errorf("bend: bend-axis %q must differ from axis %q", bendAxis, o.Axis)
		}
		o.BendAxis = bendAxis
	} else {
		o.BendAxis = ""
	}

	curve, err := ParseBendCurve(string(o.Curve))
	if err != nil {
		return fmt.Errorf("bend: %w", err)
	}
	if curve != BendCurveLinear && o.Mode != BendModeTwist && o.Mode != BendModeTaper {
		return fmt.Errorf("bend: curve %s applies to twist and taper modes, not %s", curve, o.Mode)
	}
	o.Curve = curve

	pivot, err := ParseBendPivot(string(o.Pivot))
	if err != nil {
		return fmt.Errorf("bend: %w", err)
	}
	o.Pivot = pivot

	if !o.AngleSet && o.AngleDeg == 0 {
		o.AngleDeg = DefaultBendAngleDeg
	}
	if math.IsNaN(o.AngleDeg) || math.IsInf(o.AngleDeg, 0) {
		return fmt.Errorf("bend: angle must be finite, got %v", o.AngleDeg)
	}

	if !o.FactorSet && o.Factor == 0 {
		o.Factor = DefaultBendFactor
	}
	if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) {
		return fmt.Errorf("bend: factor must be finite, got %v", o.Factor)
	}

	if !o.LimitsSet && o.LimitMin == 0 && o.LimitMax == 0 {
		o.LimitMin = 0
		o.LimitMax = 1
	}
	if math.IsNaN(o.LimitMin) || math.IsNaN(o.LimitMax) ||
		math.IsInf(o.LimitMin, 0) || math.IsInf(o.LimitMax, 0) ||
		o.LimitMin < 0 || o.LimitMax > 1 || o.LimitMin >= o.LimitMax {
		return fmt.Errorf("bend: limits must satisfy 0 <= min < max <= 1, got %v,%v", o.LimitMin, o.LimitMax)
	}

	if !o.RecalcNormalsSet {
		o.RecalcNormals = true
	}

	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultBendHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return fmt.Errorf("bend: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}

	return nil
}

// BendBounds records an axis-aligned bounding box in world metres.
type BendBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// BendReport summarizes the outcome of a Blender Simple Deform modifier pass.
type BendReport struct {
	Mode BendMode `json:"mode"`
	Axis BendAxis `json:"axis"`
	// BendAxis is the axis the mesh curved toward, when it was chosen explicitly.
	BendAxis BendAxis `json:"bendAxis,omitempty"`
	// Curve is the twist or taper progression curve, when it is not linear.
	Curve BendCurve `json:"curve,omitempty"`
	// Pivot is the deformation centre, when it is not the bounding-box centre.
	Pivot         BendPivot  `json:"pivot,omitempty"`
	AngleDeg      float64    `json:"angleDeg"`
	Factor        float64    `json:"factor"`
	LimitMin      float64    `json:"limitMin"`
	LimitMax      float64    `json:"limitMax"`
	VerticesTotal int        `json:"verticesTotal"`
	VerticesMoved int        `json:"verticesMoved"`
	BoundsBefore  BendBounds `json:"boundsBefore"`
	BoundsAfter   BendBounds `json:"boundsAfter"`
}

type sdefPartWork struct {
	part *scenemodel.Part
	// lod, when set, is the level of detail of part this work deforms; it follows the primary meshes' span and centre and stays out of the bounds and vertex counts.
	lod      *scenemodel.PartLOD
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
}

// BendMesh applies a Blender Simple Deform modifier (bend, twist, taper, or stretch) to a single mesh.
func BendMesh(m render3d.Mesh, opts BendOptions) (render3d.Mesh, BendReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, BendReport{}, err
	}
	if len(m.Positions) == 0 {
		return m, BendReport{
			Mode:     opts.Mode,
			Axis:     opts.Axis,
			BendAxis: opts.BendAxis,
			Curve:    sdefReportCurve(opts.Curve),
			Pivot:    sdefReportPivot(opts.Pivot),
			AngleDeg: opts.AngleDeg,
			Factor:   opts.Factor,
			LimitMin: opts.LimitMin,
			LimitMax: opts.LimitMax,
		}, nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []sdefPartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep := sdefRunWork(work, opts)
	return part.Mesh, rep, nil
}

// BendBuilt applies a Blender Simple Deform modifier to every visible drawable part of b in place.
func BendBuilt(b *scenemodel.Built, opts BendOptions) (BendReport, error) {
	if b == nil {
		return BendReport{}, errors.New("bend: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return BendReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []sdefPartWork
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		hasWorld := wm != ident
		invWM := ident
		if hasWorld {
			if inv, ok := wm.Inverse(); ok {
				invWM = inv
			} else {
				wm = ident
				hasWorld = false
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			work = append(work, sdefPartWork{
				part:     p,
				sm:       NewSeamMesh(p.Mesh, p.VertexColors, p.Skin),
				worldMat: wm,
				invWorld: invWM,
				hasWorld: hasWorld,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				work = append(work, sdefPartWork{
					part:     p,
					lod:      lod,
					sm:       NewSeamMesh(lod.Mesh, lod.VertexColors, nil),
					worldMat: wm,
					invWorld: invWM,
					hasWorld: hasWorld,
				})
			}
		}
	}
	if len(work) == 0 {
		return BendReport{}, errors.New("bend: mesh has no visible vertices")
	}
	return sdefRunWork(work, opts), nil
}

func sdefRunWork(work []sdefPartWork, opts BendOptions) BendReport {
	beforeMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	beforeMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for wi := range work {
		w := &work[wi]
		n := len(w.sm.Positions)
		w.origPos = make([][3]float64, n)
		for i, p := range w.sm.Positions {
			wp := p
			if w.hasWorld {
				wp = w.worldMat.TransformPoint(p)
			}
			v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			w.origPos[i] = v
			if w.lod != nil {
				continue
			}
			for k := range 3 {
				if v[k] < beforeMin[k] {
					beforeMin[k] = v[k]
				}
				if v[k] > beforeMax[k] {
					beforeMax[k] = v[k]
				}
			}
		}
	}

	center := [3]float64{
		0.5 * (beforeMin[0] + beforeMax[0]),
		0.5 * (beforeMin[1] + beforeMax[1]),
		0.5 * (beforeMin[2] + beforeMax[2]),
	}
	if opts.Pivot == BendPivotOrigin {
		center = [3]float64{}
	}

	afterMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	afterMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	movedVerts := 0

	for wi := range work {
		sdefApplyPart(&work[wi], beforeMin, beforeMax, center, opts, &afterMin, &afterMax, &totalVerts, &movedVerts)
	}

	return BendReport{
		Mode:          opts.Mode,
		Axis:          opts.Axis,
		BendAxis:      opts.BendAxis,
		Curve:         sdefReportCurve(opts.Curve),
		Pivot:         sdefReportPivot(opts.Pivot),
		AngleDeg:      opts.AngleDeg,
		Factor:        opts.Factor,
		LimitMin:      opts.LimitMin,
		LimitMax:      opts.LimitMax,
		VerticesTotal: totalVerts,
		VerticesMoved: movedVerts,
		BoundsBefore:  sdefMakeBounds(beforeMin, beforeMax),
		BoundsAfter:   sdefMakeBounds(afterMin, afterMax),
	}
}

func sdefApplyPart(
	w *sdefPartWork,
	bMin, bMax, center [3]float64,
	opts BendOptions,
	afterMin, afterMax *[3]float64,
	totalVerts, movedVerts *int,
) {
	n := len(w.origPos)
	if n == 0 {
		return
	}

	for i, op := range w.origPos {
		np := sdefDeformVertex(op, bMin, bMax, center, opts)
		if w.lod == nil {
			dx, dy, dz := np[0]-op[0], np[1]-op[1], np[2]-op[2]
			*totalVerts++
			if dx*dx+dy*dy+dz*dz > sdefMoveEps*sdefMoveEps {
				*movedVerts++
			}
			for k := range 3 {
				if np[k] < afterMin[k] {
					afterMin[k] = np[k]
				}
				if np[k] > afterMax[k] {
					afterMax[k] = np[k]
				}
			}
		}

		lp := math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
		if w.hasWorld {
			lp = w.invWorld.TransformPoint(lp)
		}
		w.sm.Positions[i] = lp
	}

	if opts.RecalcNormals && len(w.sm.Tris) > 0 {
		ComputeWeightedNormals(&w.sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
		sdefRefreshTangents(&w.sm)
	}

	if w.lod != nil {
		w.lod.Mesh, w.lod.VertexColors, _ = w.sm.ToMesh()
		return
	}
	w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
}

func sdefDeformVertex(p, bMin, bMax, center [3]float64, opts BendOptions) [3]float64 {
	a, b, c := sdefAxisIndices(opts.Axis)
	if opts.BendAxis != "" {
		b, _, _ = sdefAxisIndices(opts.BendAxis)
		c = 3 - a - b
	}
	span := bMax[a] - bMin[a]
	if span < sdefAxisSpanEps {
		return p
	}
	s0 := bMin[a] + opts.LimitMin*span
	s1 := bMin[a] + opts.LimitMax*span
	activeLen := s1 - s0
	if activeLen < sdefAxisSpanEps {
		return p
	}

	switch opts.Mode {
	case BendModeBend:
		angleRad := opts.AngleDeg * (math.Pi / 180.0)
		if math.Abs(angleRad) < sdefAngleRadEps || p[a] <= s0 {
			return p
		}
		R := activeLen / angleRad
		bRel := p[b] - center[b]
		r := R - bRel
		out := p
		if p[a] < s1 {
			theta := (p[a] - s0) / R
			out[a] = s0 + r*math.Sin(theta)
			out[b] = center[b] + R - r*math.Cos(theta)
			return out
		}
		excess := p[a] - s1
		out[a] = s0 + r*math.Sin(angleRad) + excess*math.Cos(angleRad)
		out[b] = center[b] + R - r*math.Cos(angleRad) + excess*math.Sin(angleRad)
		return out

	case BendModeTwist:
		angleRad := opts.AngleDeg * (math.Pi / 180.0)
		if math.Abs(angleRad) < sdefAngleRadEps || p[a] <= s0 {
			return p
		}
		u := sdefEvalCurve(opts.Curve, sdefClamp01((p[a]-s0)/activeLen))
		theta := u * angleRad
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		db := p[b] - center[b]
		dc := p[c] - center[c]
		out := p
		out[b] = center[b] + db*cosT - dc*sinT
		out[c] = center[c] + db*sinT + dc*cosT
		return out

	case BendModeTaper:
		if opts.Factor == 0 || p[a] <= s0 {
			return p
		}
		u := sdefEvalCurve(opts.Curve, sdefClamp01((p[a]-s0)/activeLen))
		scale := 1.0 + opts.Factor*u
		out := p
		if !sdefAxisLocked(b, opts) {
			out[b] = center[b] + (p[b]-center[b])*scale
		}
		if !sdefAxisLocked(c, opts) {
			out[c] = center[c] + (p[c]-center[c])*scale
		}
		return out

	case BendModeStretch:
		if opts.Factor == 0 || p[a] <= s0 {
			return p
		}
		out := p
		if p[a] < s1 {
			u := (p[a] - s0) / activeLen
			tau := 2.0*u - 1.0
			out[a] = s0 + (p[a]-s0)*(1.0+opts.Factor)
			// Blender parabolic squash-and-stretch profile: pinches waist when stretching (factor > 0)
			// and bulges waist when squashing (factor < 0), staying continuous (scale == 1) at the ends.
			scale := 1.0 - opts.Factor*(1.0-tau*tau)
			if scale < sdefMinScale {
				scale = sdefMinScale
			}
			if !sdefAxisLocked(b, opts) {
				out[b] = center[b] + (p[b]-center[b])*scale
			}
			if !sdefAxisLocked(c, opts) {
				out[c] = center[c] + (p[c]-center[c])*scale
			}
			return out
		}
		// Vertices beyond the upper limit translate rigidly with the stretched active span.
		out[a] = s0 + activeLen*(1.0+opts.Factor) + (p[a] - s1)
		return out

	default:
		return p
	}
}

func sdefAxisIndices(axis BendAxis) (primary, secondary, tertiary int) {
	switch axis {
	case BendAxisX:
		return 0, 1, 2
	case BendAxisZ:
		return 2, 0, 1
	default: // BendAxisY
		return 1, 0, 2
	}
}

// sdefEvalCurve maps the normalized span position t in [0, 1] through the progression curve.
func sdefEvalCurve(curve BendCurve, t float64) float64 {
	switch curve {
	case BendCurveSmooth:
		return t * t * (3.0 - 2.0*t)
	case BendCurveQuadratic:
		return t * t
	case BendCurveBulge:
		return math.Sin(math.Pi * t)
	default: // BendCurveLinear
		return t
	}
}

// sdefReportCurve hides the default linear curve from the report.
func sdefReportCurve(c BendCurve) BendCurve {
	if c == BendCurveLinear {
		return ""
	}
	return c
}

// sdefReportPivot hides the default bounding-box pivot from the report.
func sdefReportPivot(p BendPivot) BendPivot {
	if p == BendPivotCenter {
		return ""
	}
	return p
}

func sdefAxisLocked(axisIdx int, opts BendOptions) bool {
	switch axisIdx {
	case 0:
		return opts.LockX
	case 1:
		return opts.LockY
	case 2:
		return opts.LockZ
	default:
		return false
	}
}

func sdefClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sdefMakeBounds(mn, mx [3]float64) BendBounds {
	return BendBounds{
		Min: mn,
		Max: mx,
		Size: [3]float64{
			mx[0] - mn[0],
			mx[1] - mn[1],
			mx[2] - mn[2],
		},
	}
}

func sdefRefreshTangents(sm *authormeshchair.SeamMesh) {
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
			return
		}
	}
	if len(sm.Tangents) > 0 {
		sm.Tangents = nil
	}
}

// --- kiln meshbend: arc-length-preserving circular bend deformer ---

const (
	mbndArcDefaultAxis     = "x"
	mbndArcDefaultAngleDeg = 90.0
	mbndArcDefaultLimitMin = 0.0
	mbndArcDefaultLimitMax = 1.0
	mbndArcMinAngleDeg     = -360.0
	mbndArcMaxAngleDeg     = 360.0
	mbndArcAngleEps        = 1e-6
	mbndArcEps             = 1e-12
	mbndArcWeldScale       = 1e5
)

// MeshBendOptions configures BendMeshBuilt and BendMeshGLB.
type MeshBendOptions struct {
	// Axis is the longitudinal axis along which the mesh stretches: "x", "y", or "z" (case-insensitive, default "x").
	Axis string
	// BendAxis is the transverse direction toward which the mesh curves: "x", "y", or "z" (must differ from Axis; default auto-chosen perpendicular axis).
	BendAxis string
	// Angle is the total bend arc angle in degrees across the active deform span [-360, 360] (default 90).
	Angle float64
	// LimitMin is the normalized lower deform limit along Axis in [0, 1) (default 0).
	LimitMin float64
	// LimitMax is the normalized upper deform limit along Axis in (0, 1] with LimitMin < LimitMax (default 1).
	LimitMax float64
	// RecomputeNormals recomputes smooth vertex normals (and refreshes tangents when present) after bending.
	RecomputeNormals bool
}

// DefaultMeshBendOptions returns the default circular arc bend options.
func DefaultMeshBendOptions() MeshBendOptions {
	return MeshBendOptions{
		Axis:             mbndArcDefaultAxis,
		BendAxis:         mbndArcDefaultBendAxis(mbndArcDefaultAxis),
		Angle:            mbndArcDefaultAngleDeg,
		LimitMin:         mbndArcDefaultLimitMin,
		LimitMax:         mbndArcDefaultLimitMax,
		RecomputeNormals: true,
	}
}

// ParseMeshBendAxis validates and normalizes an axis name ("x", "y", or "z").
func ParseMeshBendAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshbend: axis %q must be x, y or z", s)
	}
}

// MeshBendReport summarizes a BendMeshBuilt or BendMeshGLB run.
type MeshBendReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesProcessed   int        `json:"verticesProcessed"`
	Axis                string     `json:"axis"`
	BendAxis            string     `json:"bendAxis"`
	AngleDeg            float64    `json:"angleDeg"`
	Radius              float64    `json:"radius"`
	LimitMin            float64    `json:"limitMin"`
	LimitMax            float64    `json:"limitMax"`
	MaxDisplacement     float64    `json:"maxDisplacement"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mbndArcPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mbndArcPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invWM       math3d.Mat4
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	needTangent bool
}

func mbndArcDefaultBendAxis(axis string) string {
	switch axis {
	case "x":
		return "y"
	case "y":
		return "z"
	default: // "z"
		return "y"
	}
}

func mbndArcAxisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "y":
		return 1
	default: // "z"
		return 2
	}
}

func mbndArcNormalizeOptions(o *MeshBendOptions) (axisIdx, bendIdx int, err error) {
	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = mbndArcDefaultAxis
	} else {
		ax, err := ParseMeshBendAxis(o.Axis)
		if err != nil {
			return 0, 0, err
		}
		o.Axis = ax
	}

	if strings.TrimSpace(o.BendAxis) == "" {
		o.BendAxis = mbndArcDefaultBendAxis(o.Axis)
	} else {
		bax, err := ParseMeshBendAxis(o.BendAxis)
		if err != nil {
			return 0, 0, err
		}
		o.BendAxis = bax
	}

	if o.Axis == o.BendAxis {
		return 0, 0, fmt.Errorf("meshbend: bend-axis %q must differ from axis %q", o.BendAxis, o.Axis)
	}

	if !mbndArcIsFiniteFloat(o.Angle) || o.Angle < mbndArcMinAngleDeg || o.Angle > mbndArcMaxAngleDeg {
		return 0, 0, fmt.Errorf("meshbend: angle must be in [%v, %v], got %v", mbndArcMinAngleDeg, mbndArcMaxAngleDeg, o.Angle)
	}

	if !mbndArcIsFiniteFloat(o.LimitMin) || !mbndArcIsFiniteFloat(o.LimitMax) ||
		o.LimitMin < 0 || o.LimitMax > 1 || o.LimitMin >= o.LimitMax {
		return 0, 0, fmt.Errorf("meshbend: limits must satisfy 0 <= limit-min < limit-max <= 1, got [%v, %v]", o.LimitMin, o.LimitMax)
	}

	return mbndArcAxisIndex(o.Axis), mbndArcAxisIndex(o.BendAxis), nil
}

// BendMeshBuilt applies an arc-length-preserving circular bend deformation to all
// visible drawable parts in b in place. Vertices outside [LimitMin, LimitMax] remain
// rigidly tangent to the arc end caps.
func BendMeshBuilt(b *scenemodel.Built, opts MeshBendOptions) (MeshBendReport, error) {
	if b == nil {
		return MeshBendReport{}, errors.New("meshbend: nil built scene")
	}
	axisIdx, bendIdx, err := mbndArcNormalizeOptions(&opts)
	if err != nil {
		return MeshBendReport{}, err
	}

	rep := MeshBendReport{
		Axis:     opts.Axis,
		BendAxis: opts.BendAxis,
		AngleDeg: mbndArcCleanZero64(opts.Angle),
		LimitMin: mbndArcCleanZero64(opts.LimitMin),
		LimitMax: mbndArcCleanZero64(opts.LimitMax),
	}

	ident := math3d.Mat4Identity()
	refs := make([]mbndArcPartRef, 0)
	primaryPrims := 0

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mbndArcNodeVisible(d.Node) {
			continue
		}
		wm := ident
		invWM := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				if inv, ok := wm.Inverse(); ok {
					invWM = inv
				} else {
					wm = ident
					invWM = ident
					isIdent = true
				}
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			primaryPrims++
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mbndArcPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				invWM:       invWM,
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
				refs = append(refs, mbndArcPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invWM:       invWM,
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

	// Pass 1: gather world-space positions and compute primary world-space bounds.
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
			if !ref.isLOD && mbndArcIsFiniteVec3(wp) {
				mbndArcIncludeBounds(w64, &origMin, &origMax, &hasOrigBounds)
			}
		}
		if !ref.isLOD {
			rep.VerticesProcessed += n
		}
	}

	if !hasOrigBounds {
		return rep, nil
	}

	span := origMax[axisIdx] - origMin[axisIdx]
	minLim := origMin[axisIdx] + opts.LimitMin*span
	maxLim := origMin[axisIdx] + opts.LimitMax*span
	activeLen := maxLim - minLim
	centerAxis := 0.5 * (minLim + maxLim)
	centerBend := 0.5 * (origMin[bendIdx] + origMax[bendIdx])
	halfL := 0.5 * activeLen
	theta := opts.Angle * (math.Pi / 180.0)

	applyBend := math.Abs(theta) >= mbndArcAngleEps && activeLen >= mbndArcEps
	var k, R float64
	if applyBend {
		k = theta / activeLen
		R = 1.0 / k
		rep.Radius = mbndArcCleanZero64(math.Abs(R))
	}

	// Pass 2: apply circular bend deformation, recompute normals if requested, and collect metrics.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var maxDisp float64

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		if applyBend {
			for i, ow := range ref.worldPos {
				nw := mbndArcDeformPoint(ow, axisIdx, bendIdx, centerAxis, centerBend, halfL, k, R)
				lp := math3d.Vec3{
					X: mbndArcCleanZero32(float32(nw[0])),
					Y: mbndArcCleanZero32(float32(nw[1])),
					Z: mbndArcCleanZero32(float32(nw[2])),
				}
				if !ref.isIdentity {
					lp = ref.invWM.TransformPoint(lp)
					lp = math3d.Vec3{
						X: mbndArcCleanZero32(lp.X),
						Y: mbndArcCleanZero32(lp.Y),
						Z: mbndArcCleanZero32(lp.Z),
					}
				}
				m.Positions[i] = lp
			}
		}

		if opts.RecomputeNormals && applyBend {
			mbndArcRecalcSmoothNormals(m)
			if ref.needTangent {
				mbndArcRefreshTangents(m)
			}
		}

		if !ref.isLOD {
			for i, pos := range m.Positions {
				wp := pos
				if !ref.isIdentity {
					wp = ref.wm.TransformPoint(pos)
				}
				if mbndArcIsFiniteVec3(wp) {
					w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					mbndArcIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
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

	rep.MaxDisplacement = mbndArcCleanZero64(maxDisp)
	if hasFinalBounds {
		rep.BoundsMin = mbndArcCleanVec3_64(finalMin)
		rep.BoundsMax = mbndArcCleanVec3_64(finalMax)
	}
	return rep, nil
}

// BendMeshGLB loads inPath, applies arc-length-preserving circular bend deformation,
// updates bounds and optionally recomputes normals, and writes the resulting GLB
// atomically to outPath.
func BendMeshGLB(inPath, outPath string, opts MeshBendOptions) (MeshBendReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshBendReport{}, errors.New("meshbend: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshBendReport{}, errors.New("meshbend: output path is required")
	}
	if _, _, err := mbndArcNormalizeOptions(&opts); err != nil {
		return MeshBendReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshBendReport{}, fmt.Errorf("meshbend: load %s: %s", inPath, d.Message)
			}
		}
		return MeshBendReport{}, fmt.Errorf("meshbend: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := BendMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshBendReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: mkdir: %w", err)
	}
	if err := mbndArcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBendReport{}, fmt.Errorf("meshbend: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mbndArcDeformPoint(
	p [3]float64,
	axisIdx, bendIdx int,
	centerAxis, centerBend, halfL, k, R float64,
) [3]float64 {
	u := p[axisIdx] - centerAxis
	v := p[bendIdx] - centerBend

	uClamped := u
	excess := 0.0
	if u < -halfL {
		uClamped = -halfL
		excess = u + halfL
	} else if u > halfL {
		uClamped = halfL
		excess = u - halfL
	}

	phi := k * uClamped
	r := R - v
	sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
	newU := r*sinPhi + excess*cosPhi
	newV := R - r*cosPhi + excess*sinPhi

	out := p
	out[axisIdx] = centerAxis + newU
	out[bendIdx] = centerBend + newV
	return out
}

func mbndArcNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mbndArcQuantizePos(x, y, z float64) mbndArcPosKey {
	return mbndArcPosKey{
		X: int64(math.Round(x * mbndArcWeldScale)),
		Y: int64(math.Round(y * mbndArcWeldScale)),
		Z: int64(math.Round(z * mbndArcWeldScale)),
	}
}

func mbndArcExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mbndArcTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mbndArcEps || !mbndArcIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mbndArcCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mbndArcEps || lv <= mbndArcEps {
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

func mbndArcRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mbndArcExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mbndArcPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mbndArcQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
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
		fn, area := mbndArcTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mbndArcCornerAngle(p0, p1, p2),
			mbndArcCornerAngle(p1, p2, p0),
			mbndArcCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mbndArcEps {
			groupNorm[s] = math3d.Vec3{
				X: mbndArcCleanZero32(float32(sx / l)),
				Y: mbndArcCleanZero32(float32(sy / l)),
				Z: mbndArcCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mbndArcCleanZero32(float32(fn[0])),
				Y: mbndArcCleanZero32(float32(fn[1])),
				Z: mbndArcCleanZero32(float32(fn[2])),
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

func mbndArcRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mbndArcIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbndArcIsFiniteVec3(v math3d.Vec3) bool {
	return mbndArcIsFiniteFloat(float64(v.X)) &&
		mbndArcIsFiniteFloat(float64(v.Y)) &&
		mbndArcIsFiniteFloat(float64(v.Z))
}

func mbndArcCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mbndArcCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbndArcCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mbndArcCleanZero64(v[0]),
		mbndArcCleanZero64(v[1]),
		mbndArcCleanZero64(v[2]),
	}
}

func mbndArcIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mbndArcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshbend-*.tmp")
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
