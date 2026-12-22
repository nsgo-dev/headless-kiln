package authorseamrepair

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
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

// BendMode selects one of Blender's four Simple Deform modifier modes, or a linear shear.
type BendMode string

const (
	BendModeBend    BendMode = "bend"
	BendModeTwist   BendMode = "twist"
	BendModeTaper   BendMode = "taper"
	BendModeStretch BendMode = "stretch"
	// BendModeShear slides each vertex along the shear axis by Factor times its distance along Axis from the pivot plane, clamped to the limits.
	BendModeShear BendMode = "shear"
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
	case BendModeShear:
		return BendModeShear, nil
	default:
		return "", fmt.Errorf("unknown bend mode %q (want bend, twist, taper, stretch or shear)", s)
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

// BendPivot selects the transverse centre the modes bend, twist and scale around, or the plane along the axis that shear mode leaves in place.
type BendPivot string

const (
	// BendPivotCenter deforms around the bounding-box centre of the visible geometry; shear mode leaves the middle of the limits in place.
	BendPivotCenter BendPivot = "center"
	// BendPivotOrigin deforms around the world origin.
	BendPivotOrigin BendPivot = "origin"
	// BendPivotMin leaves the lower limit in place in shear mode.
	BendPivotMin BendPivot = "min"
)

// ParseBendPivot validates a pivot name; empty is center.
func ParseBendPivot(s string) (BendPivot, error) {
	switch BendPivot(strings.ToLower(strings.TrimSpace(s))) {
	case "", BendPivotCenter:
		return BendPivotCenter, nil
	case BendPivotOrigin:
		return BendPivotOrigin, nil
	case BendPivotMin:
		return BendPivotMin, nil
	default:
		return "", fmt.Errorf("unknown bend pivot %q (want center, origin or min)", s)
	}
}

// BendOptions configures BendMesh and BendBuilt.
type BendOptions struct {
	Mode BendMode
	Axis BendAxis
	// BendAxis is the transverse axis the mesh curves toward in bend mode; empty picks x for -axis y or z and y for -axis x.
	BendAxis BendAxis
	// ShearAxis is the axis vertices slide along in shear mode; empty picks x for -axis y or z and y for -axis x.
	ShearAxis BendAxis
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

	if strings.TrimSpace(string(o.ShearAxis)) != "" {
		shearAxis, err := ParseBendAxis(string(o.ShearAxis))
		if err != nil {
			return fmt.Errorf("bend: shear-axis: %w", err)
		}
		if o.Mode != BendModeShear {
			return fmt.Errorf("bend: shear-axis applies to shear mode, not %s", o.Mode)
		}
		if shearAxis == o.Axis {
			return fmt.Errorf("bend: shear-axis %q must differ from axis %q", shearAxis, o.Axis)
		}
		o.ShearAxis = shearAxis
	} else {
		o.ShearAxis = ""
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
	if pivot == BendPivotMin && o.Mode != BendModeShear {
		return fmt.Errorf("bend: pivot min applies to shear mode, not %s", o.Mode)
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
	// ShearAxis is the axis the mesh slid along in shear mode, when it was chosen explicitly.
	ShearAxis BendAxis `json:"shearAxis,omitempty"`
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
			Mode:      opts.Mode,
			Axis:      opts.Axis,
			BendAxis:  opts.BendAxis,
			ShearAxis: opts.ShearAxis,
			Curve:     sdefReportCurve(opts.Curve),
			Pivot:     sdefReportPivot(opts.Pivot),
			AngleDeg:  opts.AngleDeg,
			Factor:    opts.Factor,
			LimitMin:  opts.LimitMin,
			LimitMax:  opts.LimitMax,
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
	if opts.Pivot == BendPivotOrigin || opts.Pivot == BendPivotMin {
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
		ShearAxis:     opts.ShearAxis,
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
	if opts.ShearAxis != "" {
		b, _, _ = sdefAxisIndices(opts.ShearAxis)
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

	case BendModeShear:
		// The pivot plane along the axis stays put; vertices outside the limits move with the nearest limit.
		pivotA := 0.5 * (s0 + s1)
		switch opts.Pivot {
		case BendPivotMin:
			pivotA = s0
		case BendPivotOrigin:
			pivotA = 0
		}
		out := p
		out[b] += opts.Factor * (math.Min(math.Max(p[a], s0), s1) - pivotA)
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
