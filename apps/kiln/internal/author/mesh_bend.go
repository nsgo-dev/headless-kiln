package author

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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

// BendOptions configures BendMesh and BendBuilt.
type BendOptions struct {
	Mode             BendMode
	Axis             BendAxis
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

func (o *BendOptions) normalize() error {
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
	Mode          BendMode   `json:"mode"`
	Axis          BendAxis   `json:"axis"`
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
	part     *scenemodel.Part
	sm       seamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
}

// BendMesh applies a Blender Simple Deform modifier (bend, twist, taper, or stretch) to a single mesh.
func BendMesh(m render3d.Mesh, opts BendOptions) (render3d.Mesh, BendReport, error) {
	if err := opts.normalize(); err != nil {
		return render3d.Mesh{}, BendReport{}, err
	}
	if len(m.Positions) == 0 {
		return m, BendReport{
			Mode:     opts.Mode,
			Axis:     opts.Axis,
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
		sm:       newSeamMesh(m, nil, nil),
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
	if err := opts.normalize(); err != nil {
		return BendReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []sdefPartWork
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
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
				sm:       newSeamMesh(p.Mesh, p.VertexColors, p.Skin),
				worldMat: wm,
				invWorld: invWM,
				hasWorld: hasWorld,
			})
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
		n := len(w.sm.positions)
		w.origPos = make([][3]float64, n)
		for i, p := range w.sm.positions {
			wp := p
			if w.hasWorld {
				wp = w.worldMat.TransformPoint(p)
			}
			v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			w.origPos[i] = v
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

		lp := math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
		if w.hasWorld {
			lp = w.invWorld.TransformPoint(lp)
		}
		w.sm.positions[i] = lp
	}

	if opts.RecalcNormals && len(w.sm.tris) > 0 {
		computeWeightedNormals(&w.sm, opts.HardAngleDeg, SeamWeightArea, DefaultSeamWeightPower)
		sdefRefreshTangents(&w.sm)
	}

	w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.toMesh()
}

func sdefDeformVertex(p, bMin, bMax, center [3]float64, opts BendOptions) [3]float64 {
	a, b, c := sdefAxisIndices(opts.Axis)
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
		u := sdefClamp01((p[a] - s0) / activeLen)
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
		u := sdefClamp01((p[a] - s0) / activeLen)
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

func sdefRefreshTangents(sm *seamMesh) {
	if len(sm.uvs) == len(sm.positions) && len(sm.normals) == len(sm.positions) {
		tmp, _, _ := sm.toMesh()
		if err := tmp.GenerateTangents(); err == nil && len(tmp.Tangents) == len(sm.positions) {
			sm.tangents = tmp.Tangents
			return
		}
	}
	if len(sm.tangents) > 0 {
		sm.tangents = nil
	}
}
