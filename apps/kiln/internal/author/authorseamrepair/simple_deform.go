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
	DefaultDeformBendAngle   = 45.0
	DefaultDeformTwistAngle  = 90.0
	DefaultDeformTaperFactor = 0.5
	DefaultDeformInflate     = 0.1
	DefaultDeformSpherify    = 1.0
	DefaultDeformAmplitude   = 0.1
	DefaultDeformFrequency   = 1.0
	DefaultDeformCreaseDeg   = 45.0
	DefaultDeformSeed        = 1
)

// DeformOp identifies a direct mesh deformation modifier.
type DeformOp string

const (
	DeformBend     DeformOp = "bend"
	DeformTaper    DeformOp = "taper"
	DeformTwist    DeformOp = "twist"
	DeformInflate  DeformOp = "inflate"
	DeformSpherify DeformOp = "spherify"
	DeformWave     DeformOp = "wave"
	DeformNoise    DeformOp = "noise"
)

// ParseDeformOp validates a deformation operation name.
func ParseDeformOp(s string) (DeformOp, error) {
	switch DeformOp(strings.ToLower(strings.TrimSpace(s))) {
	case DeformBend:
		return DeformBend, nil
	case DeformTaper:
		return DeformTaper, nil
	case DeformTwist:
		return DeformTwist, nil
	case DeformInflate:
		return DeformInflate, nil
	case DeformSpherify:
		return DeformSpherify, nil
	case DeformWave:
		return DeformWave, nil
	case DeformNoise:
		return DeformNoise, nil
	default:
		return "", fmt.Errorf("unknown deform op %q (want bend, taper, twist, inflate, spherify, wave or noise)", s)
	}
}

// DeformAxis identifies the primary deformation axis.
type DeformAxis string

const (
	DeformAxisX DeformAxis = "x"
	DeformAxisY DeformAxis = "y"
	DeformAxisZ DeformAxis = "z"
)

// ParseDeformAxis validates a deformation axis name.
func ParseDeformAxis(s string) (DeformAxis, error) {
	switch DeformAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", DeformAxisY:
		return DeformAxisY, nil
	case DeformAxisX:
		return DeformAxisX, nil
	case DeformAxisZ:
		return DeformAxisZ, nil
	default:
		return "", fmt.Errorf("unknown deform axis %q (want x, y or z)", s)
	}
}

// ParseDeformLimits parses a normalized "min,max" span in [0, 1].
func ParseDeformLimits(s string) ([2]float64, error) {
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

// SimpleDeformOptions configures DeformMesh and DeformBuilt.
type SimpleDeformOptions struct {
	Op             DeformOp
	Axis           DeformAxis
	Angle          float64
	AngleSet       bool
	Factor         float64
	FactorSet      bool
	Radius         float64
	Amplitude      float64
	AmplitudeSet   bool
	Frequency      float64
	FrequencySet   bool
	Phase          float64
	Seed           int64
	Limits         [2]float64
	LimitsSet      bool
	CreaseAngleDeg float64
	CreaseAngleSet bool
	KeepGrounded   bool
}

// DeformBounds records an axis-aligned bounding box in metres.
type DeformBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// SimpleDeformReport summarizes before/after bounds and displacement metrics.
type SimpleDeformReport struct {
	Op               string       `json:"op"`
	Axis             string       `json:"axis"`
	Limits           [2]float64   `json:"limits"`
	KeepGrounded     bool         `json:"keepGrounded"`
	Parts            int          `json:"parts"`
	Vertices         int          `json:"vertices"`
	Triangles        int          `json:"triangles"`
	BeforeBounds     DeformBounds `json:"beforeBounds"`
	AfterBounds      DeformBounds `json:"afterBounds"`
	MaxDisplacement  float64      `json:"maxDisplacement"`
	MeanDisplacement float64      `json:"meanDisplacement"`
	GroundOffsetY    float64      `json:"groundOffsetY,omitempty"`
}

func (o *SimpleDeformOptions) Normalize() error {
	op, err := ParseDeformOp(string(o.Op))
	if err != nil {
		return fmt.Errorf("deform: %w", err)
	}
	o.Op = op

	ax, err := ParseDeformAxis(string(o.Axis))
	if err != nil {
		return fmt.Errorf("deform: %w", err)
	}
	o.Axis = ax

	if !o.LimitsSet {
		o.Limits = [2]float64{0, 1}
	}
	if math.IsNaN(o.Limits[0]) || math.IsNaN(o.Limits[1]) ||
		math.IsInf(o.Limits[0], 0) || math.IsInf(o.Limits[1], 0) ||
		o.Limits[0] < 0 || o.Limits[1] > 1 || o.Limits[0] >= o.Limits[1] {
		return fmt.Errorf("deform: limits must satisfy 0 <= min < max <= 1, got %v", o.Limits)
	}

	if !o.CreaseAngleSet {
		o.CreaseAngleDeg = DefaultDeformCreaseDeg
	}
	if math.IsNaN(o.CreaseAngleDeg) || math.IsInf(o.CreaseAngleDeg, 0) || o.CreaseAngleDeg < 0 || o.CreaseAngleDeg > 180 {
		return fmt.Errorf("deform: crease-angle must be in [0, 180], got %v", o.CreaseAngleDeg)
	}

	switch o.Op {
	case DeformBend:
		if !o.AngleSet {
			o.Angle = DefaultDeformBendAngle
		}
		if math.IsNaN(o.Angle) || math.IsInf(o.Angle, 0) {
			return fmt.Errorf("deform: invalid bend angle %v", o.Angle)
		}
	case DeformTwist:
		if !o.AngleSet {
			o.Angle = DefaultDeformTwistAngle
		}
		if math.IsNaN(o.Angle) || math.IsInf(o.Angle, 0) {
			return fmt.Errorf("deform: invalid twist angle %v", o.Angle)
		}
	case DeformTaper:
		if !o.FactorSet {
			o.Factor = DefaultDeformTaperFactor
		}
		if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) {
			return fmt.Errorf("deform: invalid taper factor %v", o.Factor)
		}
	case DeformInflate:
		if !o.FactorSet {
			o.Factor = DefaultDeformInflate
		}
		if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) {
			return fmt.Errorf("deform: invalid inflate factor %v", o.Factor)
		}
	case DeformSpherify:
		if !o.FactorSet {
			o.Factor = DefaultDeformSpherify
		}
		if math.IsNaN(o.Factor) || math.IsInf(o.Factor, 0) || o.Factor < 0 || o.Factor > 1 {
			return fmt.Errorf("deform: spherify factor must be in [0, 1], got %v", o.Factor)
		}
		if math.IsNaN(o.Radius) || math.IsInf(o.Radius, 0) || o.Radius < 0 {
			return fmt.Errorf("deform: spherify radius must be >= 0, got %v", o.Radius)
		}
	case DeformWave:
		if !o.AmplitudeSet {
			o.Amplitude = DefaultDeformAmplitude
		}
		if !o.FrequencySet {
			o.Frequency = DefaultDeformFrequency
		}
		if math.IsNaN(o.Amplitude) || math.IsInf(o.Amplitude, 0) {
			return fmt.Errorf("deform: invalid wave amplitude %v", o.Amplitude)
		}
		if math.IsNaN(o.Frequency) || math.IsInf(o.Frequency, 0) || o.Frequency < 0 {
			return fmt.Errorf("deform: wave frequency must be >= 0, got %v", o.Frequency)
		}
		if math.IsNaN(o.Phase) || math.IsInf(o.Phase, 0) {
			return fmt.Errorf("deform: invalid wave phase %v", o.Phase)
		}
	case DeformNoise:
		if !o.AmplitudeSet {
			o.Amplitude = DefaultDeformAmplitude
		}
		if !o.FrequencySet {
			o.Frequency = DefaultDeformFrequency
		}
		if math.IsNaN(o.Amplitude) || math.IsInf(o.Amplitude, 0) {
			return fmt.Errorf("deform: invalid noise amplitude %v", o.Amplitude)
		}
		if math.IsNaN(o.Frequency) || math.IsInf(o.Frequency, 0) || o.Frequency < 0 {
			return fmt.Errorf("deform: noise frequency must be >= 0, got %v", o.Frequency)
		}
	}
	return nil
}

type deformPartWork struct {
	part     *scenemodel.Part
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
	newPos   [][3]float64
	normals  [][3]float64
}

// DeformMesh applies a SimpleDeform or Displace modifier to a single mesh and returns the deformed mesh and report.
func DeformMesh(m render3d.Mesh, opts SimpleDeformOptions) (render3d.Mesh, SimpleDeformReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, SimpleDeformReport{}, err
	}
	if len(m.Positions) == 0 {
		return m, SimpleDeformReport{
			Op:           string(opts.Op),
			Axis:         string(opts.Axis),
			Limits:       opts.Limits,
			KeepGrounded: opts.KeepGrounded,
		}, nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []deformPartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep := runDeformWork(work, opts)
	return part.Mesh, rep, nil
}

// DeformBuilt applies a SimpleDeform or Displace modifier to all visible drawable parts of b in place.
func DeformBuilt(b *scenemodel.Built, opts SimpleDeformOptions) (SimpleDeformReport, error) {
	if b == nil {
		return SimpleDeformReport{}, errors.New("deform: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return SimpleDeformReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []deformPartWork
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
			work = append(work, deformPartWork{
				part:     p,
				sm:       NewSeamMesh(p.Mesh, p.VertexColors, p.Skin),
				worldMat: wm,
				invWorld: invWM,
				hasWorld: hasWorld,
			})
		}
	}

	if len(work) == 0 {
		return SimpleDeformReport{
			Op:           string(opts.Op),
			Axis:         string(opts.Axis),
			Limits:       opts.Limits,
			KeepGrounded: opts.KeepGrounded,
		}, nil
	}

	return runDeformWork(work, opts), nil
}

func runDeformWork(work []deformPartWork, opts SimpleDeformOptions) SimpleDeformReport {
	beforeMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	beforeMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for wi := range work {
		w := &work[wi]
		n := len(w.sm.Positions)
		w.origPos = make([][3]float64, n)
		w.newPos = make([][3]float64, n)
		for i, p := range w.sm.Positions {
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

	beforeBounds := makeDeformBounds(beforeMin, beforeMax)
	center := [3]float64{
		0.5 * (beforeMin[0] + beforeMax[0]),
		0.5 * (beforeMin[1] + beforeMax[1]),
		0.5 * (beforeMin[2] + beforeMax[2]),
	}

	// Precompute welded smooth world-space normals when needed for normal-driven ops.
	if opts.Op == DeformInflate || opts.Op == DeformNoise {
		for wi := range work {
			w := &work[wi]
			w.normals = computeWeldedSmoothNormals(w.origPos, w.sm.Tris, w.sm.Normals)
		}
	}

	// Precompute bounding sphere radius for spherify if not explicitly provided.
	sphereRadius := opts.Radius
	if opts.Op == DeformSpherify && sphereRadius <= 0 {
		maxDist := 0.0
		for wi := range work {
			for _, p := range work[wi].origPos {
				dx := p[0] - center[0]
				dy := p[1] - center[1]
				dz := p[2] - center[2]
				if d := math.Sqrt(dx*dx + dy*dy + dz*dz); d > maxDist {
					maxDist = d
				}
			}
		}
		sphereRadius = maxDist
	}

	// Apply deformation per vertex in world space.
	deformedMinY := math.Inf(1)
	for wi := range work {
		w := &work[wi]
		for i, p := range w.origPos {
			var nrm [3]float64
			if len(w.normals) == len(w.origPos) {
				nrm = w.normals[i]
			}
			np := deformVertex(p, nrm, beforeMin, beforeMax, center, sphereRadius, opts)
			w.newPos[i] = np
			if np[1] < deformedMinY {
				deformedMinY = np[1]
			}
		}
	}

	// Optionally re-seat Y minimum back to original floor height.
	groundOffsetY := 0.0
	if opts.KeepGrounded && !math.IsInf(deformedMinY, 1) {
		groundOffsetY = beforeMin[1] - deformedMinY
		if math.Abs(groundOffsetY) > 1e-12 {
			for wi := range work {
				w := &work[wi]
				for i := range w.newPos {
					w.newPos[i][1] += groundOffsetY
				}
			}
		} else {
			groundOffsetY = 0
		}
	}

	// Measure after bounds, displacement statistics, write back local positions and rebuild normals/tangents.
	afterMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	afterMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var maxDisp, sumDisp float64
	var totalOrigVerts int
	var totalAfterVerts, totalAfterTris int

	for wi := range work {
		w := &work[wi]
		for i, np := range w.newPos {
			op := w.origPos[i]
			dx, dy, dz := np[0]-op[0], np[1]-op[1], np[2]-op[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxDisp {
				maxDisp = d
			}
			sumDisp += d
			totalOrigVerts++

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
			w.sm.Positions[i] = lp
		}

		// Recompute smooth/creased vertex normals and tangents while preserving UVs and all other attributes.
		if len(w.sm.Tris) > 0 {
			ComputeWeightedNormals(&w.sm, opts.CreaseAngleDeg, authormeshchair.SeamWeightArea, 1.0)
			if len(w.sm.Uvs) == len(w.sm.Positions) && len(w.sm.Normals) == len(w.sm.Positions) {
				tmp, _, _ := w.sm.ToMesh()
				if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(w.sm.Positions) {
					w.sm.Tangents = tmp.Tangents
				}
			}
		}

		w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
		totalAfterVerts += len(w.part.Mesh.Positions)
		totalAfterTris += len(w.part.Mesh.Indices) / 3
	}

	meanDisp := 0.0
	if totalOrigVerts > 0 {
		meanDisp = sumDisp / float64(totalOrigVerts)
	}

	return SimpleDeformReport{
		Op:               string(opts.Op),
		Axis:             string(opts.Axis),
		Limits:           opts.Limits,
		KeepGrounded:     opts.KeepGrounded,
		Parts:            len(work),
		Vertices:         totalAfterVerts,
		Triangles:        totalAfterTris,
		BeforeBounds:     beforeBounds,
		AfterBounds:      makeDeformBounds(afterMin, afterMax),
		MaxDisplacement:  maxDisp,
		MeanDisplacement: meanDisp,
		GroundOffsetY:    groundOffsetY,
	}
}

func makeDeformBounds(mn, mx [3]float64) DeformBounds {
	return DeformBounds{
		Min:  mn,
		Max:  mx,
		Size: [3]float64{mx[0] - mn[0], mx[1] - mn[1], mx[2] - mn[2]},
	}
}

func deformAxisIndices(axis DeformAxis) (primary, secondary, tertiary int) {
	switch axis {
	case DeformAxisX:
		return 0, 1, 2
	case DeformAxisZ:
		return 2, 0, 1
	default: // DeformAxisY
		return 1, 0, 2
	}
}

func deformAxisNormalized(val, lo, hi float64) float64 {
	span := hi - lo
	if span < 1e-12 {
		return 0.5
	}
	t := (val - lo) / span
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

func deformLimitRamp(t float64, limits [2]float64) float64 {
	if t <= limits[0] {
		return 0
	}
	if t >= limits[1] {
		return 1
	}
	return (t - limits[0]) / (limits[1] - limits[0])
}

func deformLimitMask(t float64, limits [2]float64) float64 {
	if limits[0] <= 0 && limits[1] >= 1 {
		return 1
	}
	if t < limits[0]-1e-12 || t > limits[1]+1e-12 {
		return 0
	}
	return 1
}

func deformVertex(
	p, nrm [3]float64,
	bMin, bMax, center [3]float64,
	sphereRadius float64,
	opts SimpleDeformOptions,
) [3]float64 {
	a, b, c := deformAxisIndices(opts.Axis)
	t := deformAxisNormalized(p[a], bMin[a], bMax[a])

	switch opts.Op {
	case DeformBend:
		angleRad := opts.Angle * math.Pi / 180.0
		span := bMax[a] - bMin[a]
		s0 := bMin[a] + opts.Limits[0]*span
		s1 := bMin[a] + opts.Limits[1]*span
		activeLen := s1 - s0
		if math.Abs(angleRad) < 1e-9 || activeLen < 1e-9 {
			return p
		}
		R := activeLen / angleRad
		bRel := p[b] - center[b]
		r := R - bRel
		out := p
		if p[a] <= s0 {
			return out
		}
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

	case DeformTaper:
		u := deformLimitRamp(t, opts.Limits)
		scale := 1.0 - opts.Factor*u
		out := p
		out[b] = center[b] + (p[b]-center[b])*scale
		out[c] = center[c] + (p[c]-center[c])*scale
		return out

	case DeformTwist:
		u := deformLimitRamp(t, opts.Limits)
		theta := u * opts.Angle * math.Pi / 180.0
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		db := p[b] - center[b]
		dc := p[c] - center[c]
		out := p
		out[b] = center[b] + db*cosT - dc*sinT
		out[c] = center[c] + db*sinT + dc*cosT
		return out

	case DeformInflate:
		w := deformLimitMask(t, opts.Limits)
		if w == 0 {
			return p
		}
		d := opts.Factor * w
		return [3]float64{
			p[0] + nrm[0]*d,
			p[1] + nrm[1]*d,
			p[2] + nrm[2]*d,
		}

	case DeformSpherify:
		w := deformLimitMask(t, opts.Limits)
		if w == 0 || opts.Factor == 0 || sphereRadius <= 0 {
			return p
		}
		dx := p[0] - center[0]
		dy := p[1] - center[1]
		dz := p[2] - center[2]
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dist < 1e-12 {
			return p
		}
		k := opts.Factor * w
		scale := 1.0 + k*(sphereRadius/dist-1.0)
		return [3]float64{
			center[0] + dx*scale,
			center[1] + dy*scale,
			center[2] + dz*scale,
		}

	case DeformWave:
		w := deformLimitMask(t, opts.Limits)
		if w == 0 || opts.Amplitude == 0 {
			return p
		}
		s := p[a] - bMin[a]
		disp := opts.Amplitude * w * math.Sin(2.0*math.Pi*opts.Frequency*s+opts.Phase)
		// Displace perpendicular to the wave travel axis: along Y for X/Z travel, along X for Y travel.
		dispAxis := 1
		if opts.Axis == DeformAxisY {
			dispAxis = 0
		}
		out := p
		out[dispAxis] += disp
		return out

	case DeformNoise:
		w := deformLimitMask(t, opts.Limits)
		if w == 0 || opts.Amplitude == 0 {
			return p
		}
		nVal := deformFBM3D(p[0]*opts.Frequency, p[1]*opts.Frequency, p[2]*opts.Frequency, opts.Seed)
		d := opts.Amplitude * w * nVal
		return [3]float64{
			p[0] + nrm[0]*d,
			p[1] + nrm[1]*d,
			p[2] + nrm[2]*d,
		}

	default:
		return p
	}
}

// computeWeldedSmoothNormals computes area-weighted outward normals averaged across vertices sharing the same spatial position,
// so hard-edged split-vertex meshes displace cleanly without tearing apart along seams.
func computeWeldedSmoothNormals(positions [][3]float64, tris [][3]uint32, fallback []math3d.Vec3) [][3]float64 {
	n := len(positions)
	out := make([][3]float64, n)
	if n == 0 {
		return out
	}

	type posKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	const invTol = 1e5
	keys := make([]posKey, n)
	for i, p := range positions {
		keys[i] = posKey{
			X: int64(math.Round(p[0] * invTol)),
			Y: int64(math.Round(p[1] * invTol)),
			Z: int64(math.Round(p[2] * invTol)),
		}
	}

	acc := make(map[posKey][3]float64, n)
	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		p0, p1, p2 := positions[t[0]], positions[t[1]], positions[t[2]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		// Area-weighted face normal (magnitude = 2 * area).
		fn := [3]float64{
			e1[1]*e2[2] - e1[2]*e2[1],
			e1[2]*e2[0] - e1[0]*e2[2],
			e1[0]*e2[1] - e1[1]*e2[0],
		}
		for _, vi := range t {
			k := keys[vi]
			cur := acc[k]
			acc[k] = [3]float64{cur[0] + fn[0], cur[1] + fn[1], cur[2] + fn[2]}
		}
	}

	for i := range n {
		v := acc[keys[i]]
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l > 1e-12 {
			out[i] = [3]float64{v[0] / l, v[1] / l, v[2] / l}
			continue
		}
		if len(fallback) == n {
			fn := fallback[i]
			fl := math.Sqrt(float64(fn.X*fn.X + fn.Y*fn.Y + fn.Z*fn.Z))
			if fl > 1e-12 {
				out[i] = [3]float64{float64(fn.X) / fl, float64(fn.Y) / fl, float64(fn.Z) / fl}
				continue
			}
		}
		out[i] = [3]float64{0, 1, 0}
	}
	return out
}

// deformFBM3D evaluates a deterministic 4-octave 3D value-noise fBM in [-1, 1].
func deformFBM3D(x, y, z float64, seed int64) float64 {
	const octaves = 4
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for oct := range octaves {
		sum += amp * deformValueNoise3D(x*freq, y*freq, z*freq, seed+int64(oct)*1013)
		norm += amp
		freq *= 2.0
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func deformValueNoise3D(x, y, z float64, seed int64) float64 {
	xi := int64(math.Floor(x))
	yi := int64(math.Floor(y))
	zi := int64(math.Floor(z))
	xf := x - float64(xi)
	yf := y - float64(yi)
	zf := z - float64(zi)

	u := deformFade(xf)
	v := deformFade(yf)
	w := deformFade(zf)

	c000 := deformHash3D(xi, yi, zi, seed)
	c100 := deformHash3D(xi+1, yi, zi, seed)
	c010 := deformHash3D(xi, yi+1, zi, seed)
	c110 := deformHash3D(xi+1, yi+1, zi, seed)
	c001 := deformHash3D(xi, yi, zi+1, seed)
	c101 := deformHash3D(xi+1, yi, zi+1, seed)
	c011 := deformHash3D(xi, yi+1, zi+1, seed)
	c111 := deformHash3D(xi+1, yi+1, zi+1, seed)

	x00 := c000 + u*(c100-c000)
	x10 := c010 + u*(c110-c010)
	x01 := c001 + u*(c101-c001)
	x11 := c011 + u*(c111-c011)

	y0 := x00 + v*(x10-x00)
	y1 := x01 + v*(x11-x01)
	return y0 + w*(y1-y0)
}

func deformFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func deformHash3D(x, y, z, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^
		uint64(y)*0xbf58476d1ce4e5b9 ^
		uint64(z)*0x94d049bb133111eb ^
		uint64(seed)*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	// Map upper 53 bits to [-1, 1].
	u := float64(h>>11) / float64(uint64(1)<<53)
	return u*2.0 - 1.0
}
