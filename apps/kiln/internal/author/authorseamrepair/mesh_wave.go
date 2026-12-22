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
	// DefaultWaveAmplitude is the default peak wave height in metres.
	DefaultWaveAmplitude = 0.15
	// DefaultWaveWavelength is the default distance between consecutive wave crests in metres.
	DefaultWaveWavelength = 2.0
	// DefaultWavePhase is the default wave phase offset in radians.
	DefaultWavePhase = 0.0
	// DefaultWaveDamping is the default exponential distance decay rate (0 = no damping).
	DefaultWaveDamping = 0.0
	// DefaultWaveFalloffRadius is the default smoothstep cutoff radius in metres (0 = unlimited).
	DefaultWaveFalloffRadius = 0.0
	// DefaultWaveSteepness is the default horizontal crest-pinching steepness for Gerstner waves.
	DefaultWaveSteepness = 0.5
	// DefaultWaveHardAngleDeg is the default crease angle in degrees used when recomputing normals.
	DefaultWaveHardAngleDeg = 60.0

	mwavePosGroupTolerance = 1e-5
	mwaveMaxGerstnerSlope  = 0.85
	mwaveMoveEps           = 1e-12
)

// WaveMode selects the wave propagation profile.
type WaveMode string

const (
	WaveModeRadial   WaveMode = "radial"
	WaveModeLinear   WaveMode = "linear"
	WaveModeGerstner WaveMode = "gerstner"
	// WaveModeCrossed sums two linear waves of half the amplitude, one along the travel direction and one at right angles to it within the plane perpendicular to the axis, for a grid of crests.
	WaveModeCrossed WaveMode = "crossed"
)

// ParseWaveMode validates a wave propagation mode name.
func ParseWaveMode(s string) (WaveMode, error) {
	switch WaveMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", WaveModeRadial:
		return WaveModeRadial, nil
	case WaveModeLinear:
		return WaveModeLinear, nil
	case WaveModeGerstner:
		return WaveModeGerstner, nil
	case WaveModeCrossed:
		return WaveModeCrossed, nil
	default:
		return "", fmt.Errorf("unknown wave mode %q (want radial, linear, gerstner or crossed)", s)
	}
}

// WaveAxis selects the displacement direction for wave deformation.
type WaveAxis string

const (
	WaveAxisY      WaveAxis = "y"
	WaveAxisX      WaveAxis = "x"
	WaveAxisZ      WaveAxis = "z"
	WaveAxisNormal WaveAxis = "normal"
)

// ParseWaveAxis validates a wave displacement axis name.
func ParseWaveAxis(s string) (WaveAxis, error) {
	switch WaveAxis(strings.ToLower(strings.TrimSpace(s))) {
	case "", WaveAxisY:
		return WaveAxisY, nil
	case WaveAxisX:
		return WaveAxisX, nil
	case WaveAxisZ:
		return WaveAxisZ, nil
	case WaveAxisNormal:
		return WaveAxisNormal, nil
	default:
		return "", fmt.Errorf("unknown wave axis %q (want y, x, z or normal)", s)
	}
}

// ParseWaveOrigin parses an "x,y,z" world-space wave origin coordinate string.
func ParseWaveOrigin(s string) ([3]float64, error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("origin must be \"x,y,z\", got %q", s)
	}
	var out [3]float64
	for i := range 3 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return [3]float64{}, fmt.Errorf("invalid origin coordinate %q in %q", parts[i], s)
		}
		out[i] = v
	}
	return out, nil
}

// ParseWaveDir parses a wave travel direction name (+x, x, -x, z, -z, y, -y, xz, -xz, xy, yz) or "x,y,z" vector.
func ParseWaveDir(s string) ([3]float64, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	switch trimmed {
	case "", "+x", "x":
		return [3]float64{1, 0, 0}, nil
	case "-x":
		return [3]float64{-1, 0, 0}, nil
	case "+y", "y":
		return [3]float64{0, 1, 0}, nil
	case "-y":
		return [3]float64{0, -1, 0}, nil
	case "+z", "z":
		return [3]float64{0, 0, 1}, nil
	case "-z":
		return [3]float64{0, 0, -1}, nil
	case "+xz", "xz":
		inv := 1.0 / math.Sqrt2
		return [3]float64{inv, 0, inv}, nil
	case "-xz":
		inv := -1.0 / math.Sqrt2
		return [3]float64{inv, 0, inv}, nil
	case "+xy", "xy":
		inv := 1.0 / math.Sqrt2
		return [3]float64{inv, inv, 0}, nil
	case "-xy":
		inv := -1.0 / math.Sqrt2
		return [3]float64{inv, inv, 0}, nil
	case "+yz", "yz":
		inv := 1.0 / math.Sqrt2
		return [3]float64{0, inv, inv}, nil
	case "-yz":
		inv := -1.0 / math.Sqrt2
		return [3]float64{0, inv, inv}, nil
	}

	if strings.Contains(trimmed, ",") {
		v, err := ParseWaveOrigin(trimmed)
		if err != nil {
			return [3]float64{}, fmt.Errorf("invalid wave direction %q (want +x, -x, z, xz, or x,y,z)", s)
		}
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l <= 1e-12 {
			return [3]float64{}, fmt.Errorf("wave direction vector %q must be non-zero", s)
		}
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}, nil
	}

	return [3]float64{}, fmt.Errorf("unknown wave direction %q (want +x, -x, z, -z, xz, or x,y,z)", s)
}

// WaveOptions configures WaveMesh and WaveBuilt.
type WaveOptions struct {
	Mode             WaveMode
	Amplitude        float64
	AmplitudeSet     bool
	Wavelength       float64
	WavelengthSet    bool
	Phase            float64
	Damping          float64
	FalloffRadius    float64
	Steepness        float64
	SteepnessSet     bool
	Axis             WaveAxis
	Dir              string
	DirAngleDeg      float64
	DirAngleSet      bool
	Origin           [3]float64
	OriginSet        bool
	PinBoundaries    bool
	RecalcNormals    bool
	RecalcNormalsSet bool
	HardAngleDeg     float64
	HardAngleSet     bool
	// Span restricts the wave to the vertices within a normalized span of the bounding box along one axis; the zero value moves every vertex.
	Span authorcore.AxisSpan
}

func (o *WaveOptions) Normalize() ([3]float64, error) {
	mode, err := ParseWaveMode(string(o.Mode))
	if err != nil {
		return [3]float64{}, fmt.Errorf("wave: %w", err)
	}
	o.Mode = mode

	axis, err := ParseWaveAxis(string(o.Axis))
	if err != nil {
		return [3]float64{}, fmt.Errorf("wave: %w", err)
	}
	o.Axis = axis

	if !o.AmplitudeSet && o.Amplitude == 0 {
		o.Amplitude = DefaultWaveAmplitude
	}
	if math.IsNaN(o.Amplitude) || math.IsInf(o.Amplitude, 0) {
		return [3]float64{}, fmt.Errorf("wave: amplitude must be finite, got %v", o.Amplitude)
	}

	if !o.WavelengthSet && o.Wavelength == 0 {
		o.Wavelength = DefaultWaveWavelength
	}
	if math.IsNaN(o.Wavelength) || math.IsInf(o.Wavelength, 0) || o.Wavelength <= 0 {
		return [3]float64{}, fmt.Errorf("wave: wavelength must be > 0, got %v", o.Wavelength)
	}

	if math.IsNaN(o.Phase) || math.IsInf(o.Phase, 0) {
		return [3]float64{}, fmt.Errorf("wave: phase must be finite, got %v", o.Phase)
	}

	if math.IsNaN(o.Damping) || math.IsInf(o.Damping, 0) || o.Damping < 0 {
		return [3]float64{}, fmt.Errorf("wave: damping must be >= 0, got %v", o.Damping)
	}

	if math.IsNaN(o.FalloffRadius) || math.IsInf(o.FalloffRadius, 0) || o.FalloffRadius < 0 {
		return [3]float64{}, fmt.Errorf("wave: falloff-radius must be >= 0, got %v", o.FalloffRadius)
	}

	if !o.SteepnessSet && o.Steepness == 0 {
		o.Steepness = DefaultWaveSteepness
	}
	if math.IsNaN(o.Steepness) || math.IsInf(o.Steepness, 0) || o.Steepness < 0 || o.Steepness > 1 {
		return [3]float64{}, fmt.Errorf("wave: steepness must be in [0, 1], got %v", o.Steepness)
	}

	if o.DirAngleSet && (math.IsNaN(o.DirAngleDeg) || math.IsInf(o.DirAngleDeg, 0)) {
		return [3]float64{}, fmt.Errorf("wave: dir-angle must be finite, got %v", o.DirAngleDeg)
	}

	dir, err := mwaveResolveDir(o.Axis, o.Dir, o.DirAngleDeg, o.DirAngleSet)
	if err != nil {
		return [3]float64{}, fmt.Errorf("wave: %w", err)
	}

	if o.OriginSet {
		for i := range 3 {
			if math.IsNaN(o.Origin[i]) || math.IsInf(o.Origin[i], 0) {
				return [3]float64{}, fmt.Errorf("wave: origin must be finite, got %v", o.Origin)
			}
		}
	}

	if !o.RecalcNormalsSet {
		o.RecalcNormals = true
	}

	if !o.HardAngleSet && o.HardAngleDeg == 0 {
		o.HardAngleDeg = DefaultWaveHardAngleDeg
	}
	if math.IsNaN(o.HardAngleDeg) || math.IsInf(o.HardAngleDeg, 0) || o.HardAngleDeg < 0 || o.HardAngleDeg > 180 {
		return [3]float64{}, fmt.Errorf("wave: hard-angle must be in [0, 180], got %v", o.HardAngleDeg)
	}

	return dir, nil
}

// WaveBounds records an axis-aligned bounding box in world metres.
type WaveBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// WaveReport summarizes the outcome of a wave modifier pass.
type WaveReport struct {
	Mode          WaveMode   `json:"mode"`
	Axis          WaveAxis   `json:"axis"`
	Amplitude     float64    `json:"amplitude"`
	Wavelength    float64    `json:"wavelength"`
	Phase         float64    `json:"phase"`
	Damping       float64    `json:"damping"`
	VerticesTotal int        `json:"verticesTotal"`
	VerticesMoved int        `json:"verticesMoved"`
	MinOffset     float64    `json:"minOffset"`
	MaxOffset     float64    `json:"maxOffset"`
	Bounds        WaveBounds `json:"bounds"`
}

type mwavePartWork struct {
	part *scenemodel.Part
	// lod is the level of detail of part this work deforms, or nil for part's own mesh; a LOD follows the wave placed on the primary meshes and stays out of the report.
	lod      *scenemodel.PartLOD
	sm       authormeshchair.SeamMesh
	worldMat math3d.Mat4
	invWorld math3d.Mat4
	hasWorld bool
	origPos  [][3]float64
}

type mwaveStats struct {
	total     int
	moved     int
	minOffset float64
	maxOffset float64
	bMin      [3]float64
	bMax      [3]float64
	hasB      bool
}

func mwaveNewStats() mwaveStats {
	return mwaveStats{
		minOffset: math.Inf(1),
		maxOffset: math.Inf(-1),
		bMin:      [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		bMax:      [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
}

func (s *mwaveStats) AddVertex(pos [3]float64, axisOffset float64, delta [3]float64) {
	s.total++
	dispSq := delta[0]*delta[0] + delta[1]*delta[1] + delta[2]*delta[2]
	if dispSq > mwaveMoveEps*mwaveMoveEps {
		s.moved++
	}
	if axisOffset < s.minOffset {
		s.minOffset = axisOffset
	}
	if axisOffset > s.maxOffset {
		s.maxOffset = axisOffset
	}
	s.hasB = true
	for a := range 3 {
		if pos[a] < s.bMin[a] {
			s.bMin[a] = pos[a]
		}
		if pos[a] > s.bMax[a] {
			s.bMax[a] = pos[a]
		}
	}
}

func (s *mwaveStats) report(opts WaveOptions) WaveReport {
	rep := WaveReport{
		Mode:          opts.Mode,
		Axis:          opts.Axis,
		Amplitude:     opts.Amplitude,
		Wavelength:    opts.Wavelength,
		Phase:         opts.Phase,
		Damping:       opts.Damping,
		VerticesTotal: s.total,
		VerticesMoved: s.moved,
	}
	if s.total > 0 {
		rep.MinOffset = s.minOffset
		rep.MaxOffset = s.maxOffset
	}
	if s.hasB {
		rep.Bounds = WaveBounds{
			Min: s.bMin,
			Max: s.bMax,
			Size: [3]float64{
				s.bMax[0] - s.bMin[0],
				s.bMax[1] - s.bMin[1],
				s.bMax[2] - s.bMin[2],
			},
		}
	}
	return rep
}

// WaveMesh applies a Blender-style Wave modifier (radial, linear, or Gerstner) to a single mesh.
func WaveMesh(m render3d.Mesh, opts WaveOptions) (render3d.Mesh, WaveReport, error) {
	dir, err := opts.Normalize()
	if err != nil {
		return render3d.Mesh{}, WaveReport{}, err
	}
	if len(m.Positions) == 0 {
		st := mwaveNewStats()
		return m, st.report(opts), nil
	}
	part := scenemodel.Part{Mesh: m}
	ident := math3d.Mat4Identity()
	work := []mwavePartWork{{
		part:     &part,
		sm:       NewSeamMesh(m, nil, nil),
		worldMat: ident,
		invWorld: ident,
		hasWorld: false,
	}}
	rep := mwaveRunWork(work, dir, opts)
	return part.Mesh, rep, nil
}

// WaveBuilt applies a Blender-style Wave modifier to every visible drawable part of b in place.
func WaveBuilt(b *scenemodel.Built, opts WaveOptions) (WaveReport, error) {
	if b == nil {
		return WaveReport{}, errors.New("wave: nil built scene")
	}
	dir, err := opts.Normalize()
	if err != nil {
		return WaveReport{}, err
	}

	ident := math3d.Mat4Identity()
	var work []mwavePartWork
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
			work = append(work, mwavePartWork{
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
				work = append(work, mwavePartWork{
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
		return WaveReport{}, errors.New("wave: mesh has no visible vertices")
	}
	return mwaveRunWork(work, dir, opts), nil
}

func mwaveRunWork(work []mwavePartWork, dir [3]float64, opts WaveOptions) WaveReport {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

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
				if v[k] < bMin[k] {
					bMin[k] = v[k]
				}
				if v[k] > bMax[k] {
					bMax[k] = v[k]
				}
			}
		}
	}

	origin := opts.Origin
	if !opts.OriginSet {
		origin = [3]float64{
			0.5 * (bMin[0] + bMax[0]),
			0.5 * (bMin[1] + bMax[1]),
			0.5 * (bMin[2] + bMax[2]),
		}
	}

	stats := mwaveNewStats()
	for wi := range work {
		st := &stats
		if work[wi].lod != nil {
			// A LOD's vertices stay out of the report.
			lodStats := mwaveNewStats()
			st = &lodStats
		}
		mwaveApplyPart(&work[wi], origin, dir, bMin, bMax, opts, st)
	}
	return stats.report(opts)
}

func mwaveApplyPart(w *mwavePartWork, origin, dir, bMin, bMax [3]float64, opts WaveOptions, stats *mwaveStats) {
	n := len(w.origPos)
	if n == 0 {
		return
	}

	// Group spatially coincident vertices so UV seams and hard-edge splits stay watertight.
	groupID, groupPos := mwaveGroupCoincident(w.origPos, mwavePosGroupTolerance)
	numGroups := len(groupPos)

	// Identify open boundary vertex groups using welded group topology.
	var isBoundary []bool
	if opts.PinBoundaries {
		isBoundary = mwaveFindBoundaryGroups(numGroups, groupID, w.sm.Tris)
	}

	// Compute welded smooth normals per group when displacing along vertex normals.
	var groupNormals [][3]float64
	if opts.Axis == WaveAxisNormal {
		groupNormals = mwaveComputeGroupNormals(w.origPos, groupID, numGroups, w.sm.Tris, w.sm.Normals, w.worldMat, w.hasWorld)
	}

	k := (2.0 * math.Pi) / opts.Wavelength
	maxGerstnerHoriz := mwaveMaxGerstnerSlope / k
	var cross [3]float64
	if opts.Mode == WaveModeCrossed {
		cross = mwaveCrossDir(opts.Axis, dir)
	}

	groupOffset := make([]float64, numGroups)
	groupDelta := make([][3]float64, numGroups)

	for g := range numGroups {
		if opts.PinBoundaries && isBoundary[g] {
			continue
		}
		if !opts.Span.Contains(groupPos[g], bMin, bMax) {
			continue
		}

		p := groupPos[g]
		rel := mwaveSub3(p, origin)

		var d float64
		switch opts.Mode {
		case WaveModeRadial, WaveModeCrossed:
			d = mwaveRadialDist(rel, opts.Axis)
		default: // WaveModeLinear, WaveModeGerstner
			d = mwaveDot3(rel, dir)
		}

		absD := math.Abs(d)
		envelope := 1.0
		if opts.Damping > 0 {
			envelope *= math.Exp(-opts.Damping * absD)
		}
		if opts.FalloffRadius > 0 {
			envelope *= mwaveSmoothstepFalloff(absD, opts.FalloffRadius)
		}
		if envelope == 0 {
			continue
		}

		effAmp := opts.Amplitude * envelope
		theta := k*d - opts.Phase
		axisOff := effAmp * math.Sin(theta)
		if opts.Mode == WaveModeCrossed {
			axisOff = 0.5 * effAmp * (math.Sin(k*mwaveDot3(rel, dir)-opts.Phase) + math.Sin(k*mwaveDot3(rel, cross)-opts.Phase))
		}
		groupOffset[g] = axisOff

		dispDir := mwaveAxisVec(opts.Axis, groupNormals, g)
		delta := [3]float64{
			dispDir[0] * axisOff,
			dispDir[1] * axisOff,
			dispDir[2] * axisOff,
		}

		if opts.Mode == WaveModeGerstner {
			// Horizontal trochoidal crest pinching along propagation direction.
			// Positive cos(theta) pulls vertices toward the sin(theta)=+1 crest and away from troughs.
			hAmp := effAmp * opts.Steepness
			if math.Abs(hAmp) > maxGerstnerHoriz {
				hAmp = math.Copysign(maxGerstnerHoriz, hAmp)
			}
			hOff := hAmp * math.Cos(theta)
			delta[0] += dir[0] * hOff
			delta[1] += dir[1] * hOff
			delta[2] += dir[2] * hOff
		}

		groupDelta[g] = delta
	}

	for i := range n {
		g := groupID[i]
		op := w.origPos[i]
		if opts.PinBoundaries && isBoundary[g] {
			stats.AddVertex(op, 0, [3]float64{})
			continue
		}
		d := groupDelta[g]
		np := [3]float64{op[0] + d[0], op[1] + d[1], op[2] + d[2]}
		stats.AddVertex(np, groupOffset[g], d)

		lp := math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
		if w.hasWorld {
			lp = w.invWorld.TransformPoint(lp)
		}
		w.sm.Positions[i] = lp
	}

	if opts.RecalcNormals && len(w.sm.Tris) > 0 {
		ComputeWeightedNormals(&w.sm, opts.HardAngleDeg, authormeshchair.SeamWeightArea, authormeshchair.DefaultSeamWeightPower)
		mwaveRefreshTangents(&w.sm)
	}

	if w.lod != nil {
		w.lod.Mesh, w.lod.VertexColors, _ = w.sm.ToMesh()
		return
	}
	w.part.Mesh, w.part.VertexColors, w.part.Skin = w.sm.ToMesh()
}

// mwaveCrossDir returns the second travel direction of a crossed wave: perpendicular to dir within the plane perpendicular to the axis (y for normal), so -dir +x on -axis y crosses along +z.
func mwaveCrossDir(axis WaveAxis, dir [3]float64) [3]float64 {
	up := [3]float64{0, 1, 0}
	switch axis {
	case WaveAxisX:
		up = [3]float64{1, 0, 0}
	case WaveAxisZ:
		up = [3]float64{0, 0, 1}
	}
	_, v := mwavePlaneBasis(axis)
	return mwaveNorm3(mwaveCross3(dir, up), v)
}

func mwaveResolveDir(axis WaveAxis, dirStr string, angleDeg float64, angleSet bool) ([3]float64, error) {
	if angleSet {
		u, v := mwavePlaneBasis(axis)
		rad := angleDeg * (math.Pi / 180.0)
		c, s := math.Cos(rad), math.Sin(rad)
		return mwaveNorm3([3]float64{
			c*u[0] + s*v[0],
			c*u[1] + s*v[1],
			c*u[2] + s*v[2],
		}, u), nil
	}
	return ParseWaveDir(dirStr)
}

func mwavePlaneBasis(axis WaveAxis) ([3]float64, [3]float64) {
	switch axis {
	case WaveAxisX:
		return [3]float64{0, 1, 0}, [3]float64{0, 0, 1}
	case WaveAxisZ:
		return [3]float64{1, 0, 0}, [3]float64{0, 1, 0}
	default: // WaveAxisY, WaveAxisNormal
		return [3]float64{1, 0, 0}, [3]float64{0, 0, 1}
	}
}

func mwaveRadialDist(rel [3]float64, axis WaveAxis) float64 {
	switch axis {
	case WaveAxisX:
		return math.Hypot(rel[1], rel[2])
	case WaveAxisY:
		return math.Hypot(rel[0], rel[2])
	case WaveAxisZ:
		return math.Hypot(rel[0], rel[1])
	default: // WaveAxisNormal
		return math.Sqrt(rel[0]*rel[0] + rel[1]*rel[1] + rel[2]*rel[2])
	}
}

func mwaveAxisVec(axis WaveAxis, groupNormals [][3]float64, g int) [3]float64 {
	switch axis {
	case WaveAxisX:
		return [3]float64{1, 0, 0}
	case WaveAxisY:
		return [3]float64{0, 1, 0}
	case WaveAxisZ:
		return [3]float64{0, 0, 1}
	default: // WaveAxisNormal
		return groupNormals[g]
	}
}

func mwaveSmoothstepFalloff(r, radius float64) float64 {
	if r >= radius {
		return 0
	}
	t := r / radius
	return 1.0 - t*t*(3.0-2.0*t)
}

func mwaveRefreshTangents(sm *authormeshchair.SeamMesh) {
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

func mwaveGroupCoincident(positions [][3]float64, tol float64) ([]int, [][3]float64) {
	n := len(positions)
	groupID := make([]int, n)
	tolSq := tol * tol
	grid := make(map[[3]int64][]int, n)
	var groupPos [][3]float64

	for i, p := range positions {
		c := [3]int64{
			int64(math.Floor(p[0] / tol)),
			int64(math.Floor(p[1] / tol)),
			int64(math.Floor(p[2] / tol)),
		}
		best := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, gid := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if best >= 0 && gid >= best {
							continue
						}
						if mwaveDistSq3(groupPos[gid], p) <= tolSq {
							best = gid
						}
					}
				}
			}
		}
		if best >= 0 {
			groupID[i] = best
			continue
		}
		gid := len(groupPos)
		groupID[i] = gid
		groupPos = append(groupPos, p)
		grid[c] = append(grid[c], gid)
	}
	return groupID, groupPos
}

func mwaveFindBoundaryGroups(numGroups int, groupID []int, tris [][3]uint32) []bool {
	type edgeKey struct {
		A, B int `json:"-" yaml:"-" xml:"-"`
	}
	edgeCount := make(map[edgeKey]int, len(tris)*3/2)
	n := len(groupID)

	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		g0, g1, g2 := groupID[t[0]], groupID[t[1]], groupID[t[2]]
		if g0 == g1 || g1 == g2 || g2 == g0 {
			continue
		}
		for _, e := range [3][2]int{{g0, g1}, {g1, g2}, {g2, g0}} {
			a, b := e[0], e[1]
			if a > b {
				a, b = b, a
			}
			edgeCount[edgeKey{A: a, B: b}]++
		}
	}

	isBoundary := make([]bool, numGroups)
	for e, count := range edgeCount {
		if count == 1 {
			isBoundary[e.A] = true
			isBoundary[e.B] = true
		}
	}
	return isBoundary
}

func mwaveComputeGroupNormals(
	positions [][3]float64,
	groupID []int,
	numGroups int,
	tris [][3]uint32,
	fallback []math3d.Vec3,
	worldMat math3d.Mat4,
	hasWorld bool,
) [][3]float64 {
	n := len(positions)
	acc := make([][3]float64, numGroups)
	for _, t := range tris {
		if int(t[0]) >= n || int(t[1]) >= n || int(t[2]) >= n {
			continue
		}
		p0, p1, p2 := positions[t[0]], positions[t[1]], positions[t[2]]
		e1 := mwaveSub3(p1, p0)
		e2 := mwaveSub3(p2, p0)
		fn := mwaveCross3(e1, e2)
		for _, vi := range t {
			g := groupID[vi]
			acc[g][0] += fn[0]
			acc[g][1] += fn[1]
			acc[g][2] += fn[2]
		}
	}

	var fallbackAcc [][3]float64
	if len(fallback) == n {
		normalMat := worldMat.Mat3()
		if hasWorld {
			if inv3, ok := normalMat.Inverse(); ok {
				normalMat = inv3.Transpose()
			}
		}
		fallbackAcc = make([][3]float64, numGroups)
		for i, fn := range fallback {
			v := fn
			if hasWorld {
				v = normalMat.MulVec3(fn)
			}
			g := groupID[i]
			fallbackAcc[g][0] += float64(v.X)
			fallbackAcc[g][1] += float64(v.Y)
			fallbackAcc[g][2] += float64(v.Z)
		}
	}

	out := make([][3]float64, numGroups)
	up := [3]float64{0, 1, 0}
	for g := range numGroups {
		fb := up
		if fallbackAcc != nil {
			fb = mwaveNorm3(fallbackAcc[g], up)
		}
		out[g] = mwaveNorm3(acc[g], fb)
	}
	return out
}

func mwaveSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mwaveDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mwaveCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwaveDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mwaveNorm3(v, fallback [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
