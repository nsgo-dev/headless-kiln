package scenespline

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural racetrack circuit presets for BuildTrack.
const (
	TrackLayoutOval    = "oval"
	TrackLayoutGP      = "gp"
	TrackLayoutFigure8 = "figure8"
	TrackLayoutRally   = "rally"
	TrackLayoutKart    = "kart"
	TrackLayoutCustom  = "custom"
)

// Supported procedural racetrack surface themes for BuildTrack.
const (
	TrackThemeAsphalt    = "asphalt"
	TrackThemeDirt       = "dirt"
	TrackThemeFuturistic = "futuristic"
)

// Default procedural racetrack parameters.
const (
	DefaultTrackLayout  = TrackLayoutGP
	DefaultTrackTheme   = TrackThemeAsphalt
	DefaultTrackScale   = 1.0
	DefaultTrackWidth   = 12.0
	DefaultTrackBankDeg = 12.0
	DefaultTrackSamples = 0
	DefaultTrackSeed    = int64(1)
)

var trackLayoutList = []string{
	TrackLayoutOval,
	TrackLayoutGP,
	TrackLayoutFigure8,
	TrackLayoutRally,
	TrackLayoutKart,
	TrackLayoutCustom,
}

var trackThemeList = []string{
	TrackThemeAsphalt,
	TrackThemeDirt,
	TrackThemeFuturistic,
}

// TrackLayouts returns all 6 supported racetrack circuit layouts in canonical order.
func TrackLayouts() []string {
	out := make([]string, len(trackLayoutList))
	copy(out, trackLayoutList)
	return out
}

// TrackThemes returns all 3 supported racetrack surface themes in canonical order.
func TrackThemes() []string {
	out := make([]string, len(trackThemeList))
	copy(out, trackThemeList)
	return out
}

// ParseTrackPointsFlag parses semicolon-separated 3D "x,y,z" control points for a custom closed circuit.
func ParseTrackPointsFlag(s string) ([][3]float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, errors.New("empty points list")
	}
	parts := strings.Split(raw, ";")
	pts := make([][3]float64, 0, len(parts))
	for i, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		coords := strings.Split(tok, ",")
		if len(coords) != 3 {
			return nil, fmt.Errorf("point %d (%q): expected x,y,z", i, tok)
		}
		var v [3]float64
		for c := range 3 {
			val, err := strconv.ParseFloat(strings.TrimSpace(coords[c]), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("point %d (%q): invalid coordinate %q", i, tok, coords[c])
			}
			v[c] = val
		}
		pts = append(pts, v)
	}
	if len(pts) < 3 {
		return nil, fmt.Errorf("closed circuit needs at least 3 control points, got %d", len(pts))
	}
	return pts, nil
}

// TrackSpec configures procedural racetrack, speedway, and circuit generation.
type TrackSpec struct {
	Layout  string       `json:"layout"`
	Theme   string       `json:"theme"`
	Points  [][3]float64 `json:"points,omitempty"`
	Scale   float64      `json:"scale,omitempty"`
	Width   float64      `json:"width,omitempty"`
	BankDeg float64      `json:"bankDeg,omitempty"`
	BankSet bool         `json:"-"`
	Samples int          `json:"samples,omitempty"`
	Seed    int64        `json:"seed,omitempty"`
}

// TrackWaypoint describes one dense AI racing-line & lap-timing sample along the closed circuit.
type TrackWaypoint struct {
	Index                  int        `json:"index"`
	S                      float64    `json:"s"`
	Position               [3]float64 `json:"position"`
	Tangent                [3]float64 `json:"tangent"`
	Right                  [3]float64 `json:"right"`
	Up                     [3]float64 `json:"up"`
	Curvature              float64    `json:"curvature"`
	BankDeg                float64    `json:"bankDeg"`
	SuggestedSpeedFraction float64    `json:"suggestedSpeedFraction"`
	Width                  float64    `json:"width"`
	IsCheckpoint           bool       `json:"isCheckpoint"`
}

// TrackWaypointsFile is the JSON sidecar written by -waypoints for racing AI & lap-timing systems.
type TrackWaypointsFile struct {
	Version         int             `json:"version"`
	Layout          string          `json:"layout"`
	Theme           string          `json:"theme"`
	Closed          bool            `json:"closed"`
	LapLength       float64         `json:"lapLength"`
	TrackWidth      float64         `json:"trackWidth"`
	MaxBankDeg      float64         `json:"maxBankDeg"`
	CheckpointCount int             `json:"checkpointCount"`
	Waypoints       []TrackWaypoint `json:"waypoints"`
}

// TrackStats summarizes a generated procedural racetrack scene.
type TrackStats struct {
	Layout          string         `json:"layout"`
	Theme           string         `json:"theme"`
	Scale           float64        `json:"scale"`
	Width           float64        `json:"width"`
	BankDeg         float64        `json:"bankDeg"`
	MaxBankDeg      float64        `json:"maxBankDeg"`
	Samples         int            `json:"samples"`
	LapLength       float64        `json:"lapLength"`
	KerbSegments    int            `json:"kerbSegments"`
	CheckpointCount int            `json:"checkpointCount"`
	Seed            int64          `json:"seed"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Materials       []string       `json:"materials"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
}

// TrackResult holds the generated racetrack Scene, summary stats, and AI racing-line waypoints.
type TrackResult struct {
	Scene     *sceneclothedit1.Scene
	Stats     TrackStats
	Waypoints TrackWaypointsFile
}

type resolvedTrackSpec struct {
	layout  string
	theme   string
	points  [][3]float64
	scale   float64
	width   float64
	bankDeg float64
	samples int
	seed    int64
}

func resolveTrackSpec(spec TrackSpec) (resolvedTrackSpec, error) {
	layout := strings.ToLower(strings.TrimSpace(spec.Layout))
	if layout == "" {
		layout = DefaultTrackLayout
	}
	if !slices.Contains(trackLayoutList, layout) {
		return resolvedTrackSpec{}, fmt.Errorf("scene: unsupported track layout %q (want one of: %s)", spec.Layout, strings.Join(trackLayoutList, ", "))
	}

	theme := strings.ToLower(strings.TrimSpace(spec.Theme))
	if theme == "" {
		theme = DefaultTrackTheme
	}
	if !slices.Contains(trackThemeList, theme) {
		return resolvedTrackSpec{}, fmt.Errorf("scene: unsupported track theme %q (want one of: %s)", spec.Theme, strings.Join(trackThemeList, ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultTrackScale
	}
	if !sceneprop.IsPositiveFinite(scale) || scale < 0.1 || scale > 100.0 {
		return resolvedTrackSpec{}, fmt.Errorf("scene: track scale must be in [0.1, 100], got %v", spec.Scale)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultTrackWidth
	}
	if !sceneprop.IsPositiveFinite(width) || width < 2.0 || width > 60.0 {
		return resolvedTrackSpec{}, fmt.Errorf("scene: track width must be in [2.0, 60.0] m, got %v", spec.Width)
	}

	bankDeg := spec.BankDeg
	if !spec.BankSet && bankDeg == 0 {
		bankDeg = DefaultTrackBankDeg
	}
	if math.IsNaN(bankDeg) || math.IsInf(bankDeg, 0) || bankDeg < 0 || bankDeg > 45.0 {
		return resolvedTrackSpec{}, fmt.Errorf("scene: track bank angle must be in [0, 45] degrees, got %v", spec.BankDeg)
	}

	if spec.Samples < 0 || (spec.Samples > 0 && (spec.Samples < 24 || spec.Samples > 2000)) {
		return resolvedTrackSpec{}, fmt.Errorf("scene: track samples must be 0 (auto) or in [24, 2000], got %d", spec.Samples)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultTrackSeed
	}

	var pts [][3]float64
	if layout == TrackLayoutCustom {
		if len(spec.Points) < 3 {
			return resolvedTrackSpec{}, fmt.Errorf("scene: custom track layout requires at least 3 control points, got %d", len(spec.Points))
		}
		pts = make([][3]float64, 0, len(spec.Points))
		for i, p := range spec.Points {
			for c := range 3 {
				if math.IsNaN(p[c]) || math.IsInf(p[c], 0) {
					return resolvedTrackSpec{}, fmt.Errorf("scene: track control point %d has non-finite coordinate", i)
				}
			}
			scaled := [3]float64{p[0] * scale, p[1] * scale, p[2] * scale}
			if len(pts) > 0 && scenecore1.CVecDist(pts[len(pts)-1], scaled) < 1e-6 {
				continue
			}
			pts = append(pts, scaled)
		}
		if len(pts) > 1 && scenecore1.CVecDist(pts[0], pts[len(pts)-1]) < 1e-6 {
			pts = pts[:len(pts)-1]
		}
		if len(pts) < 3 {
			return resolvedTrackSpec{}, fmt.Errorf("scene: custom track layout needs at least 3 distinct control points, got %d", len(pts))
		}
	} else {
		pts = trackPresetPoints(layout, scale)
	}

	return resolvedTrackSpec{
		layout:  layout,
		theme:   theme,
		points:  pts,
		scale:   scale,
		width:   width,
		bankDeg: bankDeg,
		samples: spec.Samples,
		seed:    seed,
	}, nil
}

// trackPresetPoints returns closed-loop Catmull-Rom control points for each built-in circuit preset.
// Point 0 is always placed on a clean straight section at y=0 for the start/finish gantry.
func trackPresetPoints(layout string, scale float64) [][3]float64 {
	var raw [][3]float64
	switch layout {
	case TrackLayoutOval:
		// High-speed NASCAR-style banked stadium oval (~470 m at scale 1.0).
		raw = [][3]float64{
			{0, 0, -44},
			{48, 0, -44},
			{82, 0, -34},
			{96, 0, 0},
			{82, 0, 34},
			{48, 0, 44},
			{0, 0, 44},
			{-48, 0, 44},
			{-82, 0, 34},
			{-96, 0, 0},
			{-82, 0, -34},
			{-48, 0, -44},
		}
	case TrackLayoutGP:
		// Technical Grand Prix circuit with start/finish straight, Turn 1 hairpin,
		// sweeping S-curves, back straight, chicane, and final sweeper (~720 m at scale 1.0).
		raw = [][3]float64{
			{-10, 0, -72},
			{60, 0, -72},
			{102, 0.5, -54},
			{110, 1.8, -12},
			{80, 2.8, 18},
			{44, 2.2, 8},
			{24, 3.4, 42},
			{-14, 4.2, 78},
			{-60, 3.0, 80},
			{-88, 1.5, 50},
			{-68, 1.0, 20},
			{-100, 0.4, -6},
			{-108, 0, -46},
			{-68, 0, -72},
		}
	case TrackLayoutFigure8:
		// Elevated overpass/underpass figure-8 crossing at (0, y, 0).
		// Pass 1 crosses (0, 0, 0) as the underpass; Pass 2 crosses (0, 8.5, 0) as the overpass.
		// Start/finish is placed on the flat west-south approach heading into the underpass.
		raw = [][3]float64{
			{-46, 0, -46},
			{0, 0, 0},
			{46, 0, 46},
			{84, 0.6, 30},
			{92, 1.8, -8},
			{70, 4.5, -42},
			{34, 7.2, -34},
			{0, 8.5, 0},
			{-34, 7.2, 34},
			{-70, 4.5, 42},
			{-92, 1.8, 8},
			{-84, 0.6, -30},
		}
	case TrackLayoutRally:
		// Winding elevation-varying rally/gravel stage with crests, dips, and tight hairpins.
		raw = [][3]float64{
			{-15, 0, -68},
			{48, 0.5, -68},
			{92, 4.0, -48},
			{104, 8.5, -2},
			{72, 11.5, 36},
			{36, 7.5, 22},
			{10, 10.0, 62},
			{-36, 6.0, 82},
			{-84, 2.5, 62},
			{-106, -1.5, 22},
			{-78, -2.5, -8},
			{-106, 1.0, -44},
			{-68, 0, -68},
		}
	case TrackLayoutKart:
		// Compact tight karting circuit with hairpins and rapid switchbacks.
		raw = [][3]float64{
			{-6, 0, -48},
			{42, 0, -48},
			{72, 0, -26},
			{66, 0, 16},
			{34, 0, 16},
			{18, 0, 48},
			{-24, 0, 54},
			{-64, 0, 36},
			{-56, 0, 4},
			{-74, 0, -24},
			{-50, 0, -48},
		}
	default:
		raw = [][3]float64{
			{0, 0, -40},
			{40, 0, 0},
			{0, 0, 40},
			{-40, 0, 0},
		}
	}

	out := make([][3]float64, len(raw))
	for i, p := range raw {
		out[i] = [3]float64{p[0] * scale, p[1] * scale, p[2] * scale}
	}
	return out
}

type trackSample struct {
	pos       [3]float64
	arcLen    float64
	tangent   [3]float64
	right     [3]float64 // true driver's right: cross(tangent, up)
	up        [3]float64 // surface normal: cross(right, tangent)
	curvature float64    // signed lateral curvature (positive = turning right)
	bankRad   float64    // roll angle leaning up toward center of curvature
}

// sampleClosedTrackSpline uniformly resamples a closed centripetal Catmull-Rom loop by arc length,
// computes world-up-stabilized racing frames, smooths lateral curvature, and applies corner banking.
// The returned slice has N+1 samples where samples[N] matches samples[0] at arcLen == lapLength.
func sampleClosedTrackSpline(pts [][3]float64, requestedSamples int, maxBankDeg float64) ([]trackSample, float64, float64, error) {
	n := len(pts)
	const denseSubdiv = 32
	dense := make([][3]float64, 0, n*denseSubdiv+1)
	for s := range n {
		c0 := pts[(s+n-1)%n]
		p1 := pts[s]
		p2 := pts[(s+1)%n]
		c3 := pts[(s+2)%n]
		for k := range denseSubdiv {
			u := float64(k) / float64(denseSubdiv)
			dense = append(dense, scenecore4.EvalCentripetalCatmullRom(c0, p1, p2, c3, u))
		}
	}
	dense = append(dense, dense[0])

	cumLen := make([]float64, len(dense))
	for i := 1; i < len(dense); i++ {
		cumLen[i] = cumLen[i-1] + scenecore1.CVecDist(dense[i], dense[i-1])
	}
	lapLen := cumLen[len(cumLen)-1]
	if lapLen <= 1e-6 || math.IsNaN(lapLen) || math.IsInf(lapLen, 0) {
		return nil, 0, 0, errors.New("scene: track spline has zero arc length")
	}

	numSegs := requestedSamples
	if numSegs == 0 {
		numSegs = int(math.Round(lapLen / 2.2))
		if numSegs < 96 {
			numSegs = 96
		}
		if numSegs > 480 {
			numSegs = 480
		}
	}

	samples := make([]trackSample, numSegs+1)
	segIdx := 0
	for i := range numSegs {
		targetS := lapLen * float64(i) / float64(numSegs)
		for segIdx < len(cumLen)-2 && cumLen[segIdx+1] < targetS {
			segIdx++
		}
		span := cumLen[segIdx+1] - cumLen[segIdx]
		t := 0.0
		if span > 1e-12 {
			t = scenescatter.ClampFloat((targetS-cumLen[segIdx])/span, 0, 1)
		}
		samples[i] = trackSample{
			pos:    scenecore1.CVecLerp(dense[segIdx], dense[segIdx+1], t),
			arcLen: targetS,
		}
	}
	samples[numSegs] = trackSample{
		pos:    samples[0].pos,
		arcLen: lapLen,
	}

	// Recompute exact cumulative arc length on resampled polyline.
	samples[0].arcLen = 0
	for i := 1; i <= numSegs; i++ {
		samples[i].arcLen = samples[i-1].arcLen + scenecore1.CVecDist(samples[i].pos, samples[i-1].pos)
	}
	lapLen = samples[numSegs].arcLen

	// Compute unit tangents and world-up-stabilized flat racing frames (R, U, T) where R = T x worldUp.
	worldUp := [3]float64{0, 1, 0}
	for i := range numSegs {
		prev := samples[(i+numSegs-1)%numSegs].pos
		next := samples[(i+1)%numSegs].pos
		d := scenescatter.SVecSub(next, prev)
		if scenescatter.SVecLen(d) < 1e-12 {
			d = scenescatter.SVecSub(next, samples[i].pos)
		}
		tan := scenescatter.CVecNormalize(d)
		refUp := worldUp
		if math.Abs(scenescatter.CVecDot(tan, refUp)) > 0.98 {
			refUp = [3]float64{0, 0, 1}
		}
		right := scenescatter.CVecNormalize(scenescatter.SVecCross(tan, refUp))
		up := scenescatter.CVecNormalize(scenescatter.SVecCross(right, tan))
		samples[i].tangent = tan
		samples[i].right = right
		samples[i].up = up
	}
	samples[numSegs].tangent = samples[0].tangent
	samples[numSegs].right = samples[0].right
	samples[numSegs].up = samples[0].up

	// Compute signed lateral curvature: positive when curving toward +right (right turn).
	rawCurv := make([]float64, numSegs)
	for i := range numSegs {
		iPrev := (i + numSegs - 1) % numSegs
		iNext := (i + 1) % numSegs
		ds := scenecore1.CVecDist(samples[i].pos, samples[iPrev].pos) + scenecore1.CVecDist(samples[iNext].pos, samples[i].pos)
		if ds > 1e-9 {
			dt := scenescatter.SVecSub(samples[iNext].tangent, samples[iPrev].tangent)
			curvVec := [3]float64{dt[0] / ds, dt[1] / ds, dt[2] / ds}
			rawCurv[i] = scenescatter.CVecDot(curvVec, samples[i].right)
		}
	}

	// Periodic Gaussian-like smoothing (5 passes) for silky banking transitions.
	smoothCurv := make([]float64, numSegs)
	copy(smoothCurv, rawCurv)
	for range 5 {
		next := make([]float64, numSegs)
		for i := range numSegs {
			next[i] = 0.25*smoothCurv[(i+numSegs-1)%numSegs] + 0.5*smoothCurv[i] + 0.25*smoothCurv[(i+1)%numSegs]
		}
		smoothCurv = next
	}

	maxAbsCurv := 0.0
	for i := range numSegs {
		samples[i].curvature = smoothCurv[i]
		if a := math.Abs(smoothCurv[i]); a > maxAbsCurv {
			maxAbsCurv = a
		}
	}
	samples[numSegs].curvature = samples[0].curvature

	// Apply curvature-proportional roll banking so up leans inward toward the center of curvature.
	actualMaxBankDeg := 0.0
	if maxBankDeg > 1e-9 && maxAbsCurv > 1e-5 {
		bankRadMax := maxBankDeg * math.Pi / 180.0
		for i := range numSegs {
			bankRad := bankRadMax * (smoothCurv[i] / maxAbsCurv)
			samples[i].bankRad = bankRad
			applyTrackBank(&samples[i], bankRad)
			if deg := math.Abs(bankRad) * 180.0 / math.Pi; deg > actualMaxBankDeg {
				actualMaxBankDeg = deg
			}
		}
		samples[numSegs].bankRad = samples[0].bankRad
		samples[numSegs].right = samples[0].right
		samples[numSegs].up = samples[0].up
	}

	return samples, lapLen, actualMaxBankDeg, nil
}

// applyTrackBank rolls (right, up) around tangent so positive bankRad leans up toward +right
// (lowering the inside right edge and raising the outside left edge in a right-hand turn).
func applyTrackBank(smp *trackSample, bankRad float64) {
	if math.Abs(bankRad) < 1e-12 {
		return
	}
	c, s := math.Cos(bankRad), math.Sin(bankRad)
	r := smp.right
	u := smp.up
	smp.right = [3]float64{
		c*r[0] - s*u[0],
		c*r[1] - s*u[1],
		c*r[2] - s*u[2],
	}
	smp.up = [3]float64{
		s*r[0] + c*u[0],
		s*r[1] + c*u[1],
		s*r[2] + c*u[2],
	}
}

func evalTrackSampleAtArcLen(samples []trackSample, s float64) trackSample {
	if len(samples) == 0 {
		return trackSample{}
	}
	lapLen := samples[len(samples)-1].arcLen
	if lapLen > 1e-9 {
		s = math.Mod(s, lapLen)
		if s < 0 {
			s += lapLen
		}
	}
	lo, hi := 0, len(samples)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if samples[mid].arcLen <= s {
			lo = mid
		} else {
			hi = mid
		}
	}
	a, b := samples[lo], samples[hi]
	span := b.arcLen - a.arcLen
	t := 0.0
	if span > 1e-12 {
		t = (s - a.arcLen) / span
	}
	pos := scenecore1.CVecLerp(a.pos, b.pos, t)
	tan := scenescatter.CVecNormalize(scenecore1.CVecLerp(a.tangent, b.tangent, t))
	r := scenecore1.CVecLerp(a.right, b.right, t)
	dotRT := scenescatter.CVecDot(r, tan)
	r = scenescatter.CVecNormalize([3]float64{r[0] - dotRT*tan[0], r[1] - dotRT*tan[1], r[2] - dotRT*tan[2]})
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(r, tan))
	return trackSample{
		pos:       pos,
		arcLen:    s,
		tangent:   tan,
		right:     r,
		up:        u,
		curvature: a.curvature + (b.curvature-a.curvature)*t,
		bankRad:   a.bankRad + (b.bankRad-a.bankRad)*t,
	}
}

type trackMatDef struct {
	name        string
	hexColor    string
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	doubleSided bool
}

type trackMeshBuilder struct {
	mat trackMatDef
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type trackBuilderSet struct {
	order []string
	byKey map[string]*trackMeshBuilder
}

func newTrackBuilderSet() *trackBuilderSet {
	return &trackBuilderSet{byKey: make(map[string]*trackMeshBuilder)}
}

func (s *trackBuilderSet) get(def trackMatDef) *trackMeshBuilder {
	if b, ok := s.byKey[def.name]; ok {
		return b
	}
	b := &trackMeshBuilder{mat: def}
	s.order = append(s.order, def.name)
	s.byKey[def.name] = b
	return b
}

// trackLocalToWorld transforms (lx along right, ly along up, lz along tangent) into world space.
func trackLocalToWorld(smp trackSample, lx, ly, lz float64) [3]float64 {
	return [3]float64{
		smp.pos[0] + smp.right[0]*lx + smp.up[0]*ly + smp.tangent[0]*lz,
		smp.pos[1] + smp.right[1]*lx + smp.up[1]*ly + smp.tangent[1]*lz,
		smp.pos[2] + smp.right[2]*lx + smp.up[2]*ly + smp.tangent[2]*lz,
	}
}

// sweepStrip sweeps an open 2D polyline in (R, U) along samples with world-meter UVs and outward CCW winding.
// For an edge (a -> b) with (dx, dy) = b - a, the outward normal is (-dy, +dx) normalized.
func (b *trackMeshBuilder) sweepStrip(samples []trackSample, profile [][2]float64, smooth bool, uvScale float64) {
	if len(samples) < 2 || len(profile) < 2 {
		return
	}
	type ringPt struct {
		pos         [2]float64
		nrm         [2]float64
		u           float64
		connectNext bool
	}

	var ring []ringPt
	n := len(profile)
	if smooth {
		edgeN := make([][2]float64, n-1)
		edgeL := make([]float64, n-1)
		for i := 0; i < n-1; i++ {
			dx := profile[i+1][0] - profile[i][0]
			dy := profile[i+1][1] - profile[i][1]
			l := math.Hypot(dx, dy)
			edgeL[i] = l
			if l > 1e-12 {
				edgeN[i] = [2]float64{-dy / l, dx / l}
			} else {
				edgeN[i] = [2]float64{0, 1}
			}
		}
		acc := 0.0
		ring = make([]ringPt, n)
		for i := range n {
			var nx, ny float64
			if i > 0 {
				nx += edgeN[i-1][0]
				ny += edgeN[i-1][1]
			}
			if i < n-1 {
				nx += edgeN[i][0]
				ny += edgeN[i][1]
			}
			nl := math.Hypot(nx, ny)
			if nl > 1e-12 {
				nx, ny = nx/nl, ny/nl
			} else {
				nx, ny = 0, 1
			}
			ring[i] = ringPt{
				pos:         profile[i],
				nrm:         [2]float64{nx, ny},
				u:           acc * uvScale,
				connectNext: i < n-1,
			}
			if i < n-1 {
				acc += edgeL[i]
			}
		}
	} else {
		acc := 0.0
		ring = make([]ringPt, 0, (n-1)*2)
		for i := 0; i < n-1; i++ {
			a, c := profile[i], profile[i+1]
			dx, dy := c[0]-a[0], c[1]-a[1]
			l := math.Hypot(dx, dy)
			if l < 1e-12 {
				continue
			}
			nrm := [2]float64{-dy / l, dx / l}
			u0 := acc * uvScale
			acc += l
			u1 := acc * uvScale
			ring = append(ring,
				ringPt{pos: a, nrm: nrm, u: u0, connectNext: true},
				ringPt{pos: c, nrm: nrm, u: u1, connectNext: false},
			)
		}
	}

	nRing := len(ring)
	if nRing < 2 {
		return
	}
	baseVert := uint32(len(b.pos))
	for _, smp := range samples {
		vCoord := float32(smp.arcLen * uvScale)
		for _, rv := range ring {
			p := trackLocalToWorld(smp, rv.pos[0], rv.pos[1], 0)
			n3 := scenescatter.CVecNormalize([3]float64{
				smp.right[0]*rv.nrm[0] + smp.up[0]*rv.nrm[1],
				smp.right[1]*rv.nrm[0] + smp.up[1]*rv.nrm[1],
				smp.right[2]*rv.nrm[0] + smp.up[2]*rv.nrm[1],
			})
			b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			b.nrm = append(b.nrm, math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])})
			b.uv = append(b.uv, math3d.Vec2{X: float32(rv.u), Y: vCoord})
		}
	}

	for i := 0; i < len(samples)-1; i++ {
		r0 := baseVert + uint32(i*nRing)
		r1 := baseVert + uint32((i+1)*nRing)
		for j := 0; j < nRing-1; j++ {
			if !ring[j].connectNext {
				continue
			}
			v00 := r0 + uint32(j)
			v01 := r0 + uint32(j+1)
			v10 := r1 + uint32(j)
			v11 := r1 + uint32(j+1)
			b.idx = append(b.idx, v00, v01, v11, v00, v11, v10)
		}
	}
}

// sweepClosedProfile sweeps a clockwise 2D polygon in (R, U) along samples with outward normals.
func (b *trackMeshBuilder) sweepClosedProfile(samples []trackSample, poly [][2]float64, uvScale float64) {
	if len(poly) < 3 {
		return
	}
	closed := make([][2]float64, len(poly)+1)
	copy(closed, poly)
	closed[len(poly)] = poly[0]
	b.sweepStrip(samples, closed, false, uvScale)
}

func (b *trackMeshBuilder) addQuadUV(p0, p1, p2, p3, nrm [3]float64, uw, vh float64) {
	base := uint32(len(b.pos))
	n32 := math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])}
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float32{
		{0, 0},
		{float32(uw), 0},
		{float32(uw), float32(vh)},
		{0, float32(vh)},
	}
	for i := range 4 {
		b.pos = append(b.pos, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]})
	}
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

// addFrameBox emits an oriented box in trackSample's (R, U, T) frame with outward CCW faces.
func (b *trackMeshBuilder) addFrameBox(smp trackSample, cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c000 := trackLocalToWorld(smp, cx-hx, cy-hy, cz-hz)
	c100 := trackLocalToWorld(smp, cx+hx, cy-hy, cz-hz)
	c110 := trackLocalToWorld(smp, cx+hx, cy+hy, cz-hz)
	c010 := trackLocalToWorld(smp, cx-hx, cy+hy, cz-hz)
	c001 := trackLocalToWorld(smp, cx-hx, cy-hy, cz+hz)
	c101 := trackLocalToWorld(smp, cx+hx, cy-hy, cz+hz)
	c111 := trackLocalToWorld(smp, cx+hx, cy+hy, cz+hz)
	c011 := trackLocalToWorld(smp, cx-hx, cy+hy, cz+hz)

	negR := [3]float64{-smp.right[0], -smp.right[1], -smp.right[2]}
	negU := [3]float64{-smp.up[0], -smp.up[1], -smp.up[2]}
	negT := [3]float64{-smp.tangent[0], -smp.tangent[1], -smp.tangent[2]}

	// Basis satisfies R x T = U, T x U = R, U x R = T.
	b.addQuadUV(c001, c011, c111, c101, smp.tangent, sy, sx) // +T
	b.addQuadUV(c000, c100, c110, c010, negT, sx, sy)        // -T
	b.addQuadUV(c100, c101, c111, c110, smp.right, sz, sy)   // +R
	b.addQuadUV(c001, c000, c010, c011, negR, sz, sy)        // -R
	b.addQuadUV(c010, c110, c111, c011, smp.up, sx, sz)      // +U
	b.addQuadUV(c001, c101, c100, c000, negU, sx, sz)        // -U
}

// addWorldVerticalCylinder emits a vertical cylinder along world +Y from y0 to y1 at (cx, cz).
func (b *trackMeshBuilder) addWorldVerticalCylinder(cx, cz, y0, y1, radius float64, segs int) {
	if radius <= 1e-6 || y1 <= y0+1e-6 || segs < 3 {
		return
	}
	h := y1 - y0
	circ := 2.0 * math.Pi * radius
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Outward normal at angle a is (cos a, 0, sin a); stepping a0 -> a1 in XZ is clockwise from +Y,
		// so p0=(a1,y0), p1=(a0,y0), p2=(a0,y1), p3=(a1,y1) gives outward CCW winding.
		p0 := [3]float64{cx + radius*c1, y0, cz + radius*s1}
		p1 := [3]float64{cx + radius*c0, y0, cz + radius*s0}
		p2 := [3]float64{cx + radius*c0, y1, cz + radius*s0}
		p3 := [3]float64{cx + radius*c1, y1, cz + radius*s1}

		n0 := math3d.Vec3{X: float32(c1), Y: 0, Z: float32(s1)}
		n1 := math3d.Vec3{X: float32(c0), Y: 0, Z: float32(s0)}
		u0 := float32(circ * float64(i) / float64(segs))
		u1 := float32(circ * float64(i+1) / float64(segs))

		base := uint32(len(b.pos))
		b.pos = append(b.pos,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
			math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
		)
		b.nrm = append(b.nrm, n0, n1, n1, n0)
		b.uv = append(b.uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: float32(h)},
			math3d.Vec2{X: u0, Y: float32(h)},
		)
		b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
	}
	// Top and bottom caps.
	topBase := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
	b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
	b.uv = append(b.uv, math3d.Vec2{X: float32(radius), Y: float32(radius)})
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(a), math.Sin(a)
		b.pos = append(b.pos, math3d.Vec3{X: float32(cx + radius*ca), Y: float32(y1), Z: float32(cz + radius*sa)})
		b.nrm = append(b.nrm, math3d.Vec3{X: 0, Y: 1, Z: 0})
		b.uv = append(b.uv, math3d.Vec2{X: float32(radius * (1 + ca)), Y: float32(radius * (1 + sa))})
	}
	for i := range segs {
		i0 := topBase + 1 + uint32(i)
		i1 := topBase + 1 + uint32((i+1)%segs)
		b.idx = append(b.idx, topBase, i1, i0)
	}
}

type trackThemePalette struct {
	deck        trackMatDef
	shoulder    trackMatDef
	underbody   trackMatDef
	edgeLine    trackMatDef
	kerbRed     trackMatDef
	kerbWhite   trackMatDef
	barrier     trackMatDef
	barrierPost trackMatDef
	gantryFrame trackMatDef
	gantryDark  trackMatDef
	gantryLight trackMatDef
	gridLine    trackMatDef
	tire        trackMatDef
}

func trackPalette(theme string) trackThemePalette {
	switch theme {
	case TrackThemeDirt:
		return trackThemePalette{
			deck:        trackMatDef{name: "dirt_surface", hexColor: "#7c5c3e", roughness: 0.94, metallic: 0.0},
			shoulder:    trackMatDef{name: "gravel_shoulder", hexColor: "#5e4630", roughness: 0.96, metallic: 0.0},
			underbody:   trackMatDef{name: "earth_embankment", hexColor: "#4a3827", roughness: 0.96, metallic: 0.0},
			edgeLine:    trackMatDef{name: "dirt_berm", hexColor: "#9a7b56", roughness: 0.92, metallic: 0.0},
			kerbRed:     trackMatDef{name: "kerb_red", hexColor: "#b83828", roughness: 0.86, metallic: 0.0},
			kerbWhite:   trackMatDef{name: "kerb_white", hexColor: "#dfd8c8", roughness: 0.86, metallic: 0.0},
			barrier:     trackMatDef{name: "wood_rail", hexColor: "#7a5634", roughness: 0.85, metallic: 0.0},
			barrierPost: trackMatDef{name: "wood_stake", hexColor: "#5c3f24", roughness: 0.88, metallic: 0.0},
			gantryFrame: trackMatDef{name: "timber_gantry", hexColor: "#5c4028", roughness: 0.84, metallic: 0.0},
			gantryDark:  trackMatDef{name: "checkered_dark", hexColor: "#1d1f22", roughness: 0.72, metallic: 0.0},
			gantryLight: trackMatDef{name: "checkered_light", hexColor: "#ece8df", roughness: 0.72, metallic: 0.0},
			gridLine:    trackMatDef{name: "chalk_line", hexColor: "#e6e0d2", roughness: 0.90, metallic: 0.0},
			tire:        trackMatDef{name: "tire_stack", hexColor: "#24262a", roughness: 0.88, metallic: 0.05},
		}
	case TrackThemeFuturistic:
		return trackThemePalette{
			deck:        trackMatDef{name: "hover_deck", hexColor: "#1e2430", roughness: 0.30, metallic: 0.75},
			shoulder:    trackMatDef{name: "hover_shoulder", hexColor: "#2a3345", roughness: 0.36, metallic: 0.80},
			underbody:   trackMatDef{name: "hull_underbody", hexColor: "#141821", roughness: 0.45, metallic: 0.85},
			edgeLine:    trackMatDef{name: "neon_rail_cyan", hexColor: "#00e5ff", roughness: 0.18, metallic: 0.10, emissive: math3d.Vec3{X: 0.15, Y: 2.2, Z: 2.8}},
			kerbRed:     trackMatDef{name: "kerb_neon_red", hexColor: "#ff2a6d", roughness: 0.22, metallic: 0.15, emissive: math3d.Vec3{X: 2.4, Y: 0.25, Z: 0.65}},
			kerbWhite:   trackMatDef{name: "kerb_neon_white", hexColor: "#e0f7ff", roughness: 0.22, metallic: 0.15, emissive: math3d.Vec3{X: 1.4, Y: 1.8, Z: 2.1}},
			barrier:     trackMatDef{name: "energy_barrier", hexColor: "#333e54", roughness: 0.28, metallic: 0.85},
			barrierPost: trackMatDef{name: "neon_accent", hexColor: "#ff2a85", roughness: 0.20, metallic: 0.10, emissive: math3d.Vec3{X: 2.5, Y: 0.20, Z: 1.1}},
			gantryFrame: trackMatDef{name: "holo_pylon", hexColor: "#2c3547", roughness: 0.26, metallic: 0.88},
			gantryDark:  trackMatDef{name: "holo_dark", hexColor: "#0f1726", roughness: 0.25, metallic: 0.60},
			gantryLight: trackMatDef{name: "holo_glow", hexColor: "#5ef2ff", roughness: 0.15, metallic: 0.05, emissive: math3d.Vec3{X: 0.4, Y: 2.4, Z: 2.8}},
			gridLine:    trackMatDef{name: "holo_grid", hexColor: "#00e5ff", roughness: 0.18, metallic: 0.10, emissive: math3d.Vec3{X: 0.2, Y: 1.8, Z: 2.2}},
			tire:        trackMatDef{name: "energy_pylon", hexColor: "#39465e", roughness: 0.30, metallic: 0.85},
		}
	default: // TrackThemeAsphalt
		return trackThemePalette{
			deck:        trackMatDef{name: "asphalt_deck", hexColor: "#2b2f36", roughness: 0.78, metallic: 0.0},
			shoulder:    trackMatDef{name: "asphalt_shoulder", hexColor: "#3d424b", roughness: 0.85, metallic: 0.0},
			underbody:   trackMatDef{name: "concrete_base", hexColor: "#636870", roughness: 0.88, metallic: 0.0},
			edgeLine:    trackMatDef{name: "white_edge_line", hexColor: "#eceff2", roughness: 0.55, metallic: 0.0},
			kerbRed:     trackMatDef{name: "kerb_red", hexColor: "#c92a2a", roughness: 0.65, metallic: 0.0},
			kerbWhite:   trackMatDef{name: "kerb_white", hexColor: "#f1f3f5", roughness: 0.65, metallic: 0.0},
			barrier:     trackMatDef{name: "armco_steel", hexColor: "#adb5bd", roughness: 0.36, metallic: 0.82},
			barrierPost: trackMatDef{name: "barrier_post", hexColor: "#5c646d", roughness: 0.48, metallic: 0.78},
			gantryFrame: trackMatDef{name: "gantry_steel", hexColor: "#495057", roughness: 0.40, metallic: 0.80},
			gantryDark:  trackMatDef{name: "checkered_dark", hexColor: "#181a1d", roughness: 0.50, metallic: 0.0},
			gantryLight: trackMatDef{name: "checkered_light", hexColor: "#f8f9fa", roughness: 0.50, metallic: 0.0},
			gridLine:    trackMatDef{name: "grid_marking", hexColor: "#f1f3f5", roughness: 0.58, metallic: 0.0},
			tire:        trackMatDef{name: "tire_barrier", hexColor: "#212529", roughness: 0.86, metallic: 0.05},
		}
	}
}

// BuildTrack generates a deterministic procedural closed-loop racetrack, speedway, or circuit
// with banked deck, apex rumble kerbs, safety barriers, start/finish checkered gantry, starting
// grid markings, elevated overpass support piers (when elevated), and dense AI racing-line waypoints.
func BuildTrack(spec TrackSpec) (*TrackResult, error) {
	norm, err := resolveTrackSpec(spec)
	if err != nil {
		return nil, err
	}

	samples, lapLen, actualMaxBankDeg, err := sampleClosedTrackSpline(norm.points, norm.samples, norm.bankDeg)
	if err != nil {
		return nil, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	pal := trackPalette(norm.theme)
	bs := newTrackBuilderSet()

	halfW := norm.width * 0.5
	shoulderW := max(1.2, norm.width*0.14)
	outerEdge := halfW + shoulderW
	deckThick := 0.65
	barrierOffset := outerEdge + 0.35

	// 1. Continuous banked track deck, shoulders, and solid underbody.
	buildTrackDeck(bs, samples, norm.theme, halfW, outerEdge, deckThick, rng)

	// 2. Track edge lines / futuristic neon rails / dirt berms.
	buildTrackEdgeRails(bs, samples, pal, norm.theme, halfW)

	// 3. Alternating red/white apex rumble kerbs along high-curvature corners.
	kerbCount := buildTrackKerbs(bs, samples, pal, halfW)

	// 4. Left/right safety walls/barriers offset cleanly outside shoulders.
	buildTrackBarriers(bs, samples, pal, norm.theme, lapLen, barrierOffset, rng)

	// 5. Start/finish checkered gantry arch at s=0 + grid starting box markings.
	buildTrackGantryAndGrid(bs, samples, pal, norm.theme, lapLen, halfW, barrierOffset)

	// 6. Elevated overpass support piers (for figure-8 overpass or elevated rally bridges).
	buildTrackOverpassPiers(bs, samples, pal, lapLen, halfW, deckThick)

	// 7. Build dense AI racing-line & checkpoint waypoints.
	waypoints := buildTrackWaypoints(samples, norm, lapLen, actualMaxBankDeg)

	// 8. Finalize parts with glTF tangents and bounds.
	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, key := range bs.order {
		b := bs.byKey[key]
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		col, err := scenescatter.ParseCurveColor(b.mat.hexColor)
		if err != nil {
			return nil, fmt.Errorf("scene: track material %s color: %w", b.mat.name, err)
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: b.pos,
			Normals:   b.nrm,
			UVs:       b.uv,
			Indices:   b.idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, fmt.Errorf("scene: track %s %s tangents: %w", norm.layout, b.mat.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}
		mat := scenemodel.Material{
			Name:        b.mat.name,
			BaseColor:   col,
			Roughness:   b.mat.roughness,
			Metallic:    b.mat.metallic,
			Emissive:    b.mat.emissive,
			DoubleSided: b.mat.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = b.mat.name
		usedMats = append(usedMats, b.mat.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, fmt.Errorf("scene: track %q produced no geometry", norm.layout)
	}

	nodeName := "track_" + norm.layout
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}

	stats := TrackStats{
		Layout:          norm.layout,
		Theme:           norm.theme,
		Scale:           scenescatter.Round6(norm.scale),
		Width:           scenescatter.Round6(norm.width),
		BankDeg:         scenescatter.Round6(norm.bankDeg),
		MaxBankDeg:      scenescatter.Round6(actualMaxBankDeg),
		Samples:         len(samples) - 1,
		LapLength:       scenescatter.Round6(lapLen),
		KerbSegments:    kerbCount,
		CheckpointCount: waypoints.CheckpointCount,
		Seed:            norm.seed,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Materials:       usedMats,
		Bounds:          bounds,
		HasTangents:     hasTangents,
	}

	return &TrackResult{
		Scene:     sc,
		Stats:     stats,
		Waypoints: waypoints,
	}, nil
}

func buildTrackDeck(bs *trackBuilderSet, samples []trackSample, theme string, halfW, outerEdge, deckThick float64, rng *sceneprop.PropRNG) {
	pal := trackPalette(theme)
	deckB := bs.get(pal.deck)
	shoulderB := bs.get(pal.shoulder)
	underB := bs.get(pal.underbody)

	// Main racing surface top strip (left to right along +R for upward +U normals).
	var deckProfile [][2]float64
	if theme == TrackThemeDirt {
		// Subtle deterministic rutted clay/gravel wheel tracks & center crown.
		rutDepth := 0.035 + 0.015*rng.Float64()
		deckProfile = [][2]float64{
			{-halfW, 0.02},
			{-halfW * 0.65, -rutDepth},
			{-halfW * 0.35, 0.015},
			{0, 0.03},
			{halfW * 0.35, 0.015},
			{halfW * 0.65, -rutDepth},
			{halfW, 0.02},
		}
	} else {
		// Smooth racing surface with subtle 1.5 cm drainage crown.
		deckProfile = [][2]float64{
			{-halfW, 0.0},
			{-halfW * 0.5, 0.01},
			{0, 0.015},
			{halfW * 0.5, 0.01},
			{halfW, 0.0},
		}
	}
	deckB.sweepStrip(samples, deckProfile, true, 0.25)

	// Left and right shoulders.
	leftShoulder := [][2]float64{
		{-outerEdge - 0.5, -0.02},
		{-outerEdge, -0.01},
		{-halfW, 0.0},
	}
	rightShoulder := [][2]float64{
		{halfW, 0.0},
		{outerEdge, -0.01},
		{outerEdge + 0.5, -0.02},
	}
	shoulderB.sweepStrip(samples, leftShoulder, true, 0.25)
	shoulderB.sweepStrip(samples, rightShoulder, true, 0.25)

	// Solid sloped embankment / structural underbody slab.
	skirtOut := outerEdge + 0.5
	bottomIn := outerEdge - 0.35
	underProfile := [][2]float64{
		{skirtOut, -0.02},
		{skirtOut, -0.18},
		{bottomIn, -deckThick},
		{-bottomIn, -deckThick},
		{-skirtOut, -0.18},
		{-skirtOut, -0.02},
	}
	underB.sweepStrip(samples, underProfile, false, 0.25)
}

func buildTrackEdgeRails(bs *trackBuilderSet, samples []trackSample, pal trackThemePalette, theme string, halfW float64) {
	railB := bs.get(pal.edgeLine)
	switch theme {
	case TrackThemeFuturistic:
		// Continuous glowing neon edge rails on both sides of the hover deck.
		for _, side := range []float64{-1, 1} {
			cx := side * (halfW + 0.08)
			poly := [][2]float64{
				{cx - 0.09, 0.14},
				{cx + 0.09, 0.14},
				{cx + 0.11, 0.0},
				{cx - 0.11, 0.0},
			}
			railB.sweepClosedProfile(samples, poly, 0.5)
		}
	case TrackThemeDirt:
		// Low packed dirt/gravel edge berms on both sides.
		for _, side := range []float64{-1, 1} {
			cx := side * (halfW + 0.25)
			poly := [][2]float64{
				{cx - 0.22, 0.08},
				{cx + 0.22, 0.08},
				{cx + 0.34, -0.01},
				{cx - 0.34, -0.01},
			}
			railB.sweepClosedProfile(samples, poly, 0.5)
		}
	default: // TrackThemeAsphalt
		// Crisp white painted edge lines along left and right borders of the tarmac.
		lineW := 0.20
		lineY := 0.016
		for _, side := range []float64{-1, 1} {
			cx := side * (halfW - 0.22)
			strip := [][2]float64{
				{cx - lineW*0.5, lineY},
				{cx + lineW*0.5, lineY},
			}
			railB.sweepStrip(samples, strip, false, 0.5)
		}
	}
}

// buildTrackKerbs places alternating red/white beveled rumble kerbs along high-curvature corners.
func buildTrackKerbs(bs *trackBuilderSet, samples []trackSample, pal trackThemePalette, halfW float64) int {
	n := len(samples) - 1
	if n < 3 {
		return 0
	}
	maxAbsCurv := 0.0
	for i := range n {
		if a := math.Abs(samples[i].curvature); a > maxAbsCurv {
			maxAbsCurv = a
		}
	}
	if maxAbsCurv <= 1e-5 {
		return 0
	}
	thresh := maxAbsCurv * 0.22
	kerbW := 0.85
	kerbH := 0.075
	const stripeLen = 2.0

	redB := bs.get(pal.kerbRed)
	whiteB := bs.get(pal.kerbWhite)
	count := 0

	for i := range n {
		c := samples[i].curvature
		if math.Abs(c) < thresh {
			continue
		}
		// Inside apex side: +1 (right) for right turns (c > 0), -1 (left) for left turns (c < 0).
		side := 1.0
		if c < 0 {
			side = -1.0
		}
		midS := 0.5 * (samples[i].arcLen + samples[i+1].arcLen)
		var b *trackMeshBuilder
		if int(math.Floor(midS/stripeLen))%2 == 0 {
			b = redB
		} else {
			b = whiteB
		}

		// Beveled trapezoid seated just outside halfW on the apex side.
		var poly [][2]float64
		if side > 0 {
			x0 := halfW - 0.05
			x1 := halfW + kerbW
			poly = [][2]float64{
				{x0, 0.005},
				{x0 + 0.14, kerbH},
				{x1 - 0.12, kerbH},
				{x1, -0.01},
			}
		} else {
			x0 := -halfW - kerbW
			x1 := -halfW + 0.05
			poly = [][2]float64{
				{x0, -0.01},
				{x0 + 0.12, kerbH},
				{x1 - 0.14, kerbH},
				{x1, 0.005},
			}
		}
		b.sweepClosedProfile(samples[i:i+2], poly, 0.5)
		count++
	}
	return count
}

func buildTrackBarriers(bs *trackBuilderSet, samples []trackSample, pal trackThemePalette, theme string, lapLen, barrierOffset float64, rng *sceneprop.PropRNG) {
	barrierB := bs.get(pal.barrier)
	postB := bs.get(pal.barrierPost)

	switch theme {
	case TrackThemeAsphalt:
		// Continuous steel Armco guardrail beam + concrete base + periodic steel posts.
		for _, side := range []float64{-1, 1} {
			bx := side * barrierOffset
			// Armco rail beam (y = 0.42..0.88).
			railPoly := [][2]float64{
				{bx - 0.10, 0.88},
				{bx + 0.10, 0.88},
				{bx + 0.10, 0.42},
				{bx - 0.10, 0.42},
			}
			barrierB.sweepClosedProfile(samples, railPoly, 0.5)
		}
		postSpacing := 5.0
		postCount := max(12, int(math.Round(lapLen/postSpacing)))
		for i := range postCount {
			s := lapLen * float64(i) / float64(postCount)
			smp := evalTrackSampleAtArcLen(samples, s)
			for _, side := range []float64{-1, 1} {
				px := side * (barrierOffset + side*0.12)
				postB.addFrameBox(smp, px, 0.46, 0, 0.12, 0.96, 0.14)
			}
		}

	case TrackThemeDirt:
		// Wooden fence stakes + double horizontal timber rails + corner tire stacks.
		for _, side := range []float64{-1, 1} {
			bx := side * barrierOffset
			for _, ry := range []float64{0.45, 0.88} {
				railPoly := [][2]float64{
					{bx - 0.06, ry + 0.06},
					{bx + 0.06, ry + 0.06},
					{bx + 0.06, ry - 0.06},
					{bx - 0.06, ry - 0.06},
				}
				barrierB.sweepClosedProfile(samples, railPoly, 0.5)
			}
		}
		stakeSpacing := 4.8
		stakeCount := max(12, int(math.Round(lapLen/stakeSpacing)))
		for i := range stakeCount {
			s := lapLen * float64(i) / float64(stakeCount)
			smp := evalTrackSampleAtArcLen(samples, s)
			for _, side := range []float64{-1, 1} {
				jitterH := rng.RangeF(-0.05, 0.06)
				px := side * (barrierOffset + side*0.09)
				postB.addFrameBox(smp, px, 0.54+jitterH*0.5, 0, 0.14, 1.12+jitterH, 0.14)
			}
		}

		// Tire stacks on the outside of sharp corners.
		tireB := bs.get(pal.tire)
		maxAbsCurv := 0.0
		for _, smp := range samples[:len(samples)-1] {
			if a := math.Abs(smp.curvature); a > maxAbsCurv {
				maxAbsCurv = a
			}
		}
		if maxAbsCurv > 1e-5 {
			tireSpacing := 4.2
			tireSteps := max(12, int(math.Round(lapLen/tireSpacing)))
			for i := range tireSteps {
				s := lapLen * float64(i) / float64(tireSteps)
				smp := evalTrackSampleAtArcLen(samples, s)
				if math.Abs(smp.curvature) < maxAbsCurv*0.32 {
					continue
				}
				// Outside of turn: -1 for right turn (curvature > 0), +1 for left turn (curvature < 0).
				outSide := -1.0
				if smp.curvature < 0 {
					outSide = 1.0
				}
				basePos := trackLocalToWorld(smp, outSide*(barrierOffset-0.55), 0, 0)
				tireB.addWorldVerticalCylinder(basePos[0], basePos[2], basePos[1], basePos[1]+0.32, 0.36, 10)
				tireB.addWorldVerticalCylinder(basePos[0], basePos[2], basePos[1]+0.33, basePos[1]+0.65, 0.35, 10)
			}
		}

	case TrackThemeFuturistic:
		// Sleek angled metallic barrier walls with glowing neon top accent strips.
		for _, side := range []float64{-1, 1} {
			bx := side * barrierOffset
			wallPoly := [][2]float64{
				{bx - 0.12, 1.05},
				{bx + 0.12, 1.05},
				{bx + 0.22, -0.02},
				{bx - 0.22, -0.02},
			}
			barrierB.sweepClosedProfile(samples, wallPoly, 0.5)

			// Emissive neon crown strip along the top of the barrier.
			glowPoly := [][2]float64{
				{bx - 0.08, 1.15},
				{bx + 0.08, 1.15},
				{bx + 0.10, 1.05},
				{bx - 0.10, 1.05},
			}
			postB.sweepClosedProfile(samples, glowPoly, 0.5)
		}
		ribSpacing := 9.0
		ribCount := max(10, int(math.Round(lapLen/ribSpacing)))
		for i := range ribCount {
			s := lapLen * float64(i) / float64(ribCount)
			smp := evalTrackSampleAtArcLen(samples, s)
			for _, side := range []float64{-1, 1} {
				barrierB.addFrameBox(smp, side*(barrierOffset+0.05), 0.60, 0, 0.34, 1.25, 0.28)
			}
		}
	}
}

func buildTrackGantryAndGrid(bs *trackBuilderSet, samples []trackSample, pal trackThemePalette, theme string, lapLen, halfW, barrierOffset float64) {
	s0 := samples[0]
	frameB := bs.get(pal.gantryFrame)
	darkB := bs.get(pal.gantryDark)
	lightB := bs.get(pal.gantryLight)
	gridB := bs.get(pal.gridLine)

	pylonX := barrierOffset + 0.75
	clearH := max(5.2, halfW*0.85)
	beamH := 1.25
	beamDepth := 0.85
	spanW := pylonX * 2.0

	// Left and right support pylons + bases.
	for _, side := range []float64{-1, 1} {
		px := side * pylonX
		frameB.addFrameBox(s0, px, clearH*0.5+beamH*0.5, 0, 0.65, clearH+beamH, 0.75)
		frameB.addFrameBox(s0, px, 0.25, 0, 1.05, 0.55, 1.10)
	}

	// Overhead structural gantry beam.
	beamCenterY := clearH + beamH*0.5
	frameB.addFrameBox(s0, 0, beamCenterY, 0, spanW+0.6, beamH, beamDepth)

	// Checkered banner board on both front (+T) and back (-T) faces of the gantry beam.
	cols := 12
	rows := 2
	boardW := spanW - 0.8
	cellW := boardW / float64(cols)
	cellH := (beamH * 0.82) / float64(rows)
	boardBottomY := beamCenterY - (cellH*float64(rows))*0.5
	for _, faceZ := range []float64{beamDepth*0.5 + 0.04, -beamDepth*0.5 - 0.04} {
		for r := range rows {
			for c := range cols {
				cx := -boardW*0.5 + (float64(c)+0.5)*cellW
				cy := boardBottomY + (float64(r)+0.5)*cellH
				var tileB *trackMeshBuilder
				if (r+c)%2 == 0 {
					tileB = lightB
				} else {
					tileB = darkB
				}
				tileB.addFrameBox(s0, cx, cy, faceZ, cellW*0.98, cellH*0.98, 0.06)
			}
		}
	}

	// Futuristic holographic top accent bar on the gantry.
	if theme == TrackThemeFuturistic {
		lightB.addFrameBox(s0, 0, clearH+beamH+0.14, 0, spanW+0.4, 0.16, 0.24)
	}

	// Start/finish checkered strip painted across the track deck at s = 0.
	sfCols := max(6, int(math.Round(halfW*2.0/1.2)))
	sfCellW := (halfW * 2.0) / float64(sfCols)
	for r := range 2 {
		cz := -0.55 + float64(r)*1.10
		for c := range sfCols {
			cx := -halfW + (float64(c)+0.5)*sfCellW
			var tileB *trackMeshBuilder
			if (r+c)%2 == 0 {
				tileB = lightB
			} else {
				tileB = darkB
			}
			tileB.addFrameBox(s0, cx, 0.022, cz, sfCellW, 0.014, 1.08)
		}
	}

	// Staggered 2-column starting grid box markings behind the start/finish line.
	numSlots := 6
	slotPitch := 6.5
	if lapLen < 120 {
		numSlots = 4
		slotPitch = 5.0
	}
	laneOffset := halfW * 0.44
	boxW := min(2.6, halfW*0.55)
	boxL := 1.8
	lineThick := 0.14
	for slot := range numSlots {
		distBack := 5.5 + float64(slot)*slotPitch
		if distBack >= lapLen*0.35 {
			break
		}
		smp := evalTrackSampleAtArcLen(samples, lapLen-distBack)
		side := -1.0
		if slot%2 == 1 {
			side = 1.0
		}
		cx := side * laneOffset
		// Front bar of starting box.
		gridB.addFrameBox(smp, cx, 0.020, boxL*0.5, boxW, 0.012, lineThick)
		// Left and right side ticks of starting box.
		gridB.addFrameBox(smp, cx-boxW*0.5, 0.020, 0, lineThick, 0.012, boxL)
		gridB.addFrameBox(smp, cx+boxW*0.5, 0.020, 0, lineThick, 0.012, boxL)
	}
}

// buildTrackOverpassPiers adds structural support columns beneath elevated deck sections (y > 1.8 m),
// skipping any pier location that would obstruct a lower track segment underneath.
func buildTrackOverpassPiers(bs *trackBuilderSet, samples []trackSample, pal trackThemePalette, lapLen, halfW, deckThick float64) {
	n := len(samples) - 1
	if n < 4 {
		return
	}
	pierB := bs.get(pal.underbody)
	pierSpacing := 14.0
	pierSteps := max(8, int(math.Round(lapLen/pierSpacing)))
	clearRadiusSq := (halfW + 2.2) * (halfW + 2.2)

	for i := range pierSteps {
		s := lapLen * float64(i) / float64(pierSteps)
		smp := evalTrackSampleAtArcLen(samples, s)
		if smp.pos[1] < 2.2 {
			continue
		}
		// Place twin piers on left/right of deck underside, checking each against lower track segments.
		for _, side := range []float64{-1, 1} {
			topPt := trackLocalToWorld(smp, side*(halfW*0.55), -deckThick, 0)
			if topPt[1] <= 0.5 {
				continue
			}
			blocked := false
			for j := range n {
				other := samples[j]
				if other.pos[1] >= smp.pos[1]-2.0 {
					continue
				}
				dx := topPt[0] - other.pos[0]
				dz := topPt[2] - other.pos[2]
				if dx*dx+dz*dz < clearRadiusSq {
					blocked = true
					break
				}
			}
			if blocked {
				continue
			}
			pierB.addWorldVerticalCylinder(topPt[0], topPt[2], 0, topPt[1]+0.15, 0.55, 10)
		}
	}
}

func buildTrackWaypoints(samples []trackSample, norm resolvedTrackSpec, lapLen, maxBankDeg float64) TrackWaypointsFile {
	n := len(samples) - 1
	checkpointStride := max(1, n/8)
	if n < 16 {
		checkpointStride = max(1, n/4)
	}

	wps := make([]TrackWaypoint, n)
	cpCount := 0
	for i := range n {
		smp := samples[i]
		bankDeg := smp.bankRad * 180.0 / math.Pi
		// Suggested speed fraction in [0.25, 1.0]: slower on tight corners, slightly faster with banking.
		effCurv := math.Abs(smp.curvature) / (1.0 + 0.35*math.Sin(math.Abs(smp.bankRad)))
		speedFrac := scenescatter.ClampFloat(1.0/(1.0+effCurv*26.0), 0.25, 1.0)
		isCP := i%checkpointStride == 0
		if isCP {
			cpCount++
		}
		wps[i] = TrackWaypoint{
			Index: i,
			S:     scenescatter.Round6(smp.arcLen),
			Position: [3]float64{
				scenescatter.Round6(smp.pos[0]),
				scenescatter.Round6(smp.pos[1]),
				scenescatter.Round6(smp.pos[2]),
			},
			Tangent: [3]float64{
				scenescatter.Round6(smp.tangent[0]),
				scenescatter.Round6(smp.tangent[1]),
				scenescatter.Round6(smp.tangent[2]),
			},
			Right: [3]float64{
				scenescatter.Round6(smp.right[0]),
				scenescatter.Round6(smp.right[1]),
				scenescatter.Round6(smp.right[2]),
			},
			Up: [3]float64{
				scenescatter.Round6(smp.up[0]),
				scenescatter.Round6(smp.up[1]),
				scenescatter.Round6(smp.up[2]),
			},
			Curvature:              scenescatter.Round6(smp.curvature),
			BankDeg:                scenescatter.Round6(bankDeg),
			SuggestedSpeedFraction: scenescatter.Round6(speedFrac),
			Width:                  scenescatter.Round6(norm.width),
			IsCheckpoint:           isCP,
		}
	}

	return TrackWaypointsFile{
		Version:         1,
		Layout:          norm.layout,
		Theme:           norm.theme,
		Closed:          true,
		LapLength:       scenescatter.Round6(lapLen),
		TrackWidth:      scenescatter.Round6(norm.width),
		MaxBankDeg:      scenescatter.Round6(maxBankDeg),
		CheckpointCount: cpCount,
		Waypoints:       wps,
	}
}
