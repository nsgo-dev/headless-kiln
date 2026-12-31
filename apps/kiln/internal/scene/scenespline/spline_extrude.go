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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported game-level cross-section profiles for BuildSplineExtrude.
const (
	SplineProfileCurb       = "curb"
	SplineProfileGuardrail  = "guardrail"
	SplineProfileTrack      = "track"
	SplineProfilePipe       = "pipe"
	SplineProfileTrench     = "trench"
	SplineProfileArchTunnel = "arch-tunnel"
	SplineProfileMolding    = "molding"
	SplineProfileCustom     = "custom"
)

// Default spline extruder parameters.
const (
	DefaultSplineProfile = SplineProfileCurb
	DefaultSplineSubdiv  = 16
	DefaultSplineUVScale = 1.0
)

var splineProfileList = []string{
	SplineProfileCurb,
	SplineProfileGuardrail,
	SplineProfileTrack,
	SplineProfilePipe,
	SplineProfileTrench,
	SplineProfileArchTunnel,
	SplineProfileMolding,
	SplineProfileCustom,
}

// SplineProfiles returns all 8 supported spline extrusion profiles in canonical order.
func SplineProfiles() []string {
	out := make([]string, len(splineProfileList))
	copy(out, splineProfileList)
	return out
}

// ParseSplinePointsFlag parses semicolon-separated 3D "x,y,z" control points.
func ParseSplinePointsFlag(s string) ([][3]float64, error) {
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
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 control points, got %d", len(pts))
	}
	return pts, nil
}

// ParseSplineProfilePointsFlag parses semicolon-separated 2D "x,y" cross-section points.
func ParseSplineProfilePointsFlag(s string) ([][2]float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, errors.New("empty profile points list")
	}
	parts := strings.Split(raw, ";")
	pts := make([][2]float64, 0, len(parts))
	for i, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		coords := strings.Split(tok, ",")
		if len(coords) != 2 {
			return nil, fmt.Errorf("profile point %d (%q): expected x,y", i, tok)
		}
		var v [2]float64
		for c := range 2 {
			val, err := strconv.ParseFloat(strings.TrimSpace(coords[c]), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("profile point %d (%q): invalid coordinate %q", i, tok, coords[c])
			}
			v[c] = val
		}
		pts = append(pts, v)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 profile points, got %d", len(pts))
	}
	return pts, nil
}

// SplineExtrudeSpec configures 3D Catmull-Rom spline profile extrusion.
type SplineExtrudeSpec struct {
	Profile       string       `json:"profile"`
	ProfilePoints [][2]float64 `json:"profilePoints,omitempty"`
	Points        [][3]float64 `json:"points"`
	Closed        bool         `json:"closed,omitempty"`
	Subdiv        int          `json:"subdiv,omitempty"`
	Width         float64      `json:"width,omitempty"`
	Height        float64      `json:"height,omitempty"`
	BankDeg       float64      `json:"bankDeg,omitempty"`
	Cap           *bool        `json:"cap,omitempty"`
	UVScale       float64      `json:"uvScale,omitempty"`
}

// SplineExtrudeStats summarizes a generated spline extrusion scene.
type SplineExtrudeStats struct {
	Profile       string         `json:"profile"`
	ControlPoints int            `json:"controlPoints"`
	SamplePoints  int            `json:"samplePoints"`
	ArcLength     float64        `json:"arcLength"`
	Width         float64        `json:"width"`
	Height        float64        `json:"height"`
	BankDeg       float64        `json:"bankDeg"`
	MaxBankDeg    float64        `json:"maxBankDeg"`
	Closed        bool           `json:"closed"`
	Capped        bool           `json:"capped"`
	UVScale       float64        `json:"uvScale"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	Materials     []string       `json:"materials"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
}

type resolvedSplineSpec struct {
	profile       string
	profilePoints [][2]float64
	points        [][3]float64
	closed        bool
	subdiv        int
	width         float64
	height        float64
	bankDeg       float64
	cap           bool
	uvScale       float64
}

func splineProfileDefaults(profile string) (width, height float64) {
	switch profile {
	case SplineProfileCurb:
		return 1.8, 0.22
	case SplineProfileGuardrail:
		return 0.32, 0.85
	case SplineProfileTrack:
		return 3.2, 0.48
	case SplineProfilePipe:
		return 0.6, 0.6
	case SplineProfileTrench:
		return 3.2, 1.4
	case SplineProfileArchTunnel:
		return 5.0, 4.2
	case SplineProfileMolding:
		return 0.24, 0.30
	default:
		return 1.0, 1.0
	}
}

func resolveSplineSpec(spec SplineExtrudeSpec) (resolvedSplineSpec, error) {
	prof := strings.ToLower(strings.TrimSpace(spec.Profile))
	if prof == "" {
		prof = DefaultSplineProfile
	}
	if !slices.Contains(splineProfileList, prof) {
		return resolvedSplineSpec{}, fmt.Errorf("scene: unsupported spline profile %q (want one of: %s)", spec.Profile, strings.Join(splineProfileList, ", "))
	}

	minPts := 2
	if spec.Closed {
		minPts = 3
	}
	pts := make([][3]float64, 0, len(spec.Points))
	for i, p := range spec.Points {
		for c := range 3 {
			if math.IsNaN(p[c]) || math.IsInf(p[c], 0) {
				return resolvedSplineSpec{}, fmt.Errorf("scene: spline point %d has non-finite coordinate", i)
			}
		}
		if len(pts) > 0 && scenecore1.CVecDist(pts[len(pts)-1], p) < 1e-7 {
			continue
		}
		pts = append(pts, p)
	}
	if spec.Closed && len(pts) > 1 && scenecore1.CVecDist(pts[0], pts[len(pts)-1]) < 1e-7 {
		pts = pts[:len(pts)-1]
	}
	if len(pts) < minPts {
		return resolvedSplineSpec{}, fmt.Errorf("scene: spline needs at least %d distinct control points (closed=%v), got %d", minPts, spec.Closed, len(pts))
	}

	subdiv := spec.Subdiv
	if subdiv == 0 {
		subdiv = DefaultSplineSubdiv
	}
	if subdiv < 1 || subdiv > 512 {
		return resolvedSplineSpec{}, fmt.Errorf("scene: spline subdiv must be in [1, 512], got %d", subdiv)
	}

	defW, defH := splineProfileDefaults(prof)
	width := spec.Width
	height := spec.Height
	if prof != SplineProfileCustom {
		if width == 0 {
			width = defW
		}
		if height == 0 {
			height = defH
		}
		if !sceneprop.IsPositiveFinite(width) {
			return resolvedSplineSpec{}, fmt.Errorf("scene: spline width must be positive, got %v", spec.Width)
		}
		if !sceneprop.IsPositiveFinite(height) {
			return resolvedSplineSpec{}, fmt.Errorf("scene: spline height must be positive, got %v", spec.Height)
		}
	} else {
		if width < 0 || math.IsNaN(width) || math.IsInf(width, 0) {
			return resolvedSplineSpec{}, fmt.Errorf("scene: spline width must be non-negative, got %v", spec.Width)
		}
		if height < 0 || math.IsNaN(height) || math.IsInf(height, 0) {
			return resolvedSplineSpec{}, fmt.Errorf("scene: spline height must be non-negative, got %v", spec.Height)
		}
	}

	if math.IsNaN(spec.BankDeg) || math.IsInf(spec.BankDeg, 0) || math.Abs(spec.BankDeg) > 85 {
		return resolvedSplineSpec{}, fmt.Errorf("scene: spline bank angle must be in [-85, 85] degrees, got %v", spec.BankDeg)
	}

	uvScale := spec.UVScale
	if uvScale == 0 {
		uvScale = DefaultSplineUVScale
	}
	if !sceneprop.IsPositiveFinite(uvScale) {
		return resolvedSplineSpec{}, fmt.Errorf("scene: spline uv-scale must be positive, got %v", spec.UVScale)
	}

	capEnabled := true
	if spec.Cap != nil {
		capEnabled = *spec.Cap
	}
	if spec.Closed {
		capEnabled = false
	}

	var customPts [][2]float64
	if prof == SplineProfileCustom {
		if len(spec.ProfilePoints) < 2 {
			return resolvedSplineSpec{}, fmt.Errorf("scene: custom profile needs at least 2 profile points, got %d", len(spec.ProfilePoints))
		}
		customPts = make([][2]float64, 0, len(spec.ProfilePoints))
		for i, p := range spec.ProfilePoints {
			if math.IsNaN(p[0]) || math.IsInf(p[0], 0) || math.IsNaN(p[1]) || math.IsInf(p[1], 0) {
				return resolvedSplineSpec{}, fmt.Errorf("scene: custom profile point %d has non-finite coordinate", i)
			}
			if len(customPts) > 0 && math.Hypot(p[0]-customPts[len(customPts)-1][0], p[1]-customPts[len(customPts)-1][1]) < 1e-7 {
				continue
			}
			customPts = append(customPts, p)
		}
		if len(customPts) > 2 && math.Hypot(customPts[0][0]-customPts[len(customPts)-1][0], customPts[0][1]-customPts[len(customPts)-1][1]) < 1e-7 {
			customPts = customPts[:len(customPts)-1]
		}
		if len(customPts) < 2 {
			return resolvedSplineSpec{}, errors.New("scene: custom profile needs at least 2 distinct points")
		}
		// Compute natural span of custom profile and scale if width/height were explicitly requested.
		minX, maxX := customPts[0][0], customPts[0][0]
		minY, maxY := customPts[0][1], customPts[0][1]
		for _, p := range customPts[1:] {
			minX, maxX = min(minX, p[0]), max(maxX, p[0])
			minY, maxY = min(minY, p[1]), max(maxY, p[1])
		}
		spanX := maxX - minX
		spanY := maxY - minY
		if width > 0 && spanX > 1e-9 {
			sx := width / spanX
			cx := 0.5 * (minX + maxX)
			for i := range customPts {
				customPts[i][0] = cx + (customPts[i][0]-cx)*sx
			}
		} else {
			width = spanX
		}
		if height > 0 && spanY > 1e-9 {
			sy := height / spanY
			for i := range customPts {
				customPts[i][1] = minY + (customPts[i][1]-minY)*sy
			}
		} else {
			height = spanY
		}
	}

	return resolvedSplineSpec{
		profile:       prof,
		profilePoints: customPts,
		points:        pts,
		closed:        spec.Closed,
		subdiv:        subdiv,
		width:         width,
		height:        height,
		bankDeg:       spec.BankDeg,
		cap:           capEnabled,
		uvScale:       uvScale,
	}, nil
}

type splineSample struct {
	pos     [3]float64
	arcLen  float64
	tangent [3]float64
	right   [3]float64
	up      [3]float64
	bankRad float64
}

func sampleSplinePath(pts [][3]float64, closed bool, subdiv int, bankDeg float64) ([]splineSample, float64, float64, error) {
	n := len(pts)
	spans := n - 1
	if closed {
		spans = n
	}
	totalSamples := spans*subdiv + 1
	samples := make([]splineSample, 0, totalSamples)

	for s := 0; s < spans; s++ {
		i1 := s
		i2 := (s + 1) % n
		p1 := pts[i1]
		p2 := pts[i2]
		var c0, c3 [3]float64
		if closed {
			c0 = pts[(i1+n-1)%n]
			c3 = pts[(i2+1)%n]
		} else {
			if i1 == 0 {
				c0 = [3]float64{2*p1[0] - p2[0], 2*p1[1] - p2[1], 2*p1[2] - p2[2]}
			} else {
				c0 = pts[i1-1]
			}
			if i2 == n-1 {
				c3 = [3]float64{2*p2[0] - p1[0], 2*p2[1] - p1[1], 2*p2[2] - p1[2]}
			} else {
				c3 = pts[i2+1]
			}
		}
		kEnd := subdiv
		if s == spans-1 {
			kEnd = subdiv + 1
		}
		for k := 0; k < kEnd; k++ {
			u := float64(k) / float64(subdiv)
			pos := scenecore4.EvalCentripetalCatmullRom(c0, p1, p2, c3, u)
			samples = append(samples, splineSample{pos: pos})
		}
	}

	// Cumulative arc length.
	for i := 1; i < len(samples); i++ {
		samples[i].arcLen = samples[i-1].arcLen + scenecore1.CVecDist(samples[i].pos, samples[i-1].pos)
	}
	totalLen := samples[len(samples)-1].arcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, 0, 0, errors.New("scene: spline has zero arc length")
	}

	// Unit tangents.
	m := len(samples)
	if closed && m > 2 {
		ringLen := m - 1
		for i := range ringLen {
			prev := samples[(i+ringLen-1)%ringLen].pos
			next := samples[(i+1)%ringLen].pos
			d := scenescatter.SVecSub(next, prev)
			if scenescatter.SVecLen(d) < 1e-12 {
				d = scenescatter.SVecSub(next, samples[i].pos)
			}
			samples[i].tangent = scenescatter.CVecNormalize(d)
		}
		samples[ringLen].tangent = samples[0].tangent
	} else {
		for i := range m {
			var d [3]float64
			switch {
			case i == 0:
				d = scenescatter.SVecSub(samples[1].pos, samples[0].pos)
			case i == m-1:
				d = scenescatter.SVecSub(samples[m-1].pos, samples[m-2].pos)
			default:
				d = scenescatter.SVecSub(samples[i+1].pos, samples[i-1].pos)
				if scenescatter.SVecLen(d) < 1e-12 {
					d = scenescatter.SVecSub(samples[i+1].pos, samples[i].pos)
				}
			}
			if scenescatter.SVecLen(d) < 1e-12 && i > 0 {
				samples[i].tangent = samples[i-1].tangent
			} else {
				samples[i].tangent = scenescatter.CVecNormalize(d)
			}
		}
	}

	// Initial right-handed frame (R, U, T) with R x U = T and U aligned toward +Y.
	t0 := samples[0].tangent
	refUp := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(t0, refUp)) > 0.99 {
		refUp = [3]float64{1, 0, 0}
	}
	r0 := scenescatter.CVecNormalize(scenescatter.SVecCross(refUp, t0))
	u0 := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, r0))
	samples[0].right = r0
	samples[0].up = u0

	// Parallel transport (Bishop) frame along the spline.
	for i := 1; i < m; i++ {
		prev := samples[i-1]
		ti := samples[i].tangent
		ri := scenescatter.ParallelTransportVec(prev.right, prev.tangent, ti)
		dotRT := scenescatter.CVecDot(ri, ti)
		ri = scenescatter.CVecNormalize([3]float64{
			ri[0] - dotRT*ti[0],
			ri[1] - dotRT*ti[1],
			ri[2] - dotRT*ti[2],
		})
		ui := scenescatter.CVecNormalize(scenescatter.SVecCross(ti, ri))
		samples[i].right = ri
		samples[i].up = ui
	}

	// Distribute holonomy closure twist for closed loops.
	if closed && m > 2 {
		endR := samples[m-1].right
		startR := samples[0].right
		startU := samples[0].up
		closureRad := -math.Atan2(scenescatter.CVecDot(endR, startU), scenescatter.CVecDot(endR, startR))
		if math.Abs(closureRad) > 1e-12 {
			for i := range m {
				frac := samples[i].arcLen / totalLen
				rotateFrameRoll(&samples[i], closureRad*frac)
			}
		}
	}

	// Optional automatic curvature-based roll banking.
	maxBankDeg := 0.0
	if math.Abs(bankDeg) > 1e-9 {
		latCurv := make([]float64, m)
		if closed && m > 2 {
			ringLen := m - 1
			for i := range ringLen {
				iPrev := (i + ringLen - 1) % ringLen
				iNext := (i + 1) % ringLen
				ds := scenecore1.CVecDist(samples[i].pos, samples[iPrev].pos) + scenecore1.CVecDist(samples[iNext].pos, samples[i].pos)
				if ds > 1e-9 {
					dt := scenescatter.SVecSub(samples[iNext].tangent, samples[iPrev].tangent)
					curv := [3]float64{dt[0] / ds, dt[1] / ds, dt[2] / ds}
					latCurv[i] = scenescatter.CVecDot(curv, samples[i].right)
				}
			}
			latCurv[ringLen] = latCurv[0]
		} else {
			for i := range m {
				iPrev := max(0, i-1)
				iNext := min(m-1, i+1)
				ds := samples[iNext].arcLen - samples[iPrev].arcLen
				if ds > 1e-9 {
					dt := scenescatter.SVecSub(samples[iNext].tangent, samples[iPrev].tangent)
					curv := [3]float64{dt[0] / ds, dt[1] / ds, dt[2] / ds}
					latCurv[i] = scenescatter.CVecDot(curv, samples[i].right)
				}
			}
		}

		// Two passes of gentle 3-point smoothing to remove discrete sampling jitter.
		for range 2 {
			smoothed := make([]float64, m)
			if closed && m > 2 {
				ringLen := m - 1
				for i := range ringLen {
					smoothed[i] = 0.25*latCurv[(i+ringLen-1)%ringLen] + 0.5*latCurv[i] + 0.25*latCurv[(i+1)%ringLen]
				}
				smoothed[ringLen] = smoothed[0]
			} else {
				smoothed[0] = latCurv[0]
				smoothed[m-1] = latCurv[m-1]
				for i := 1; i < m-1; i++ {
					smoothed[i] = 0.25*latCurv[i-1] + 0.5*latCurv[i] + 0.25*latCurv[i+1]
				}
			}
			latCurv = smoothed
		}

		maxAbsCurv := 0.0
		for _, c := range latCurv {
			if a := math.Abs(c); a > maxAbsCurv {
				maxAbsCurv = a
			}
		}
		if maxAbsCurv > 1e-4 {
			bankRadMax := bankDeg * math.Pi / 180.0
			for i := range m {
				// Negative roll leans frame.up inward toward the center of curvature (+right for positive latCurv).
				roll := -bankRadMax * (latCurv[i] / maxAbsCurv)
				samples[i].bankRad = roll
				rotateFrameRoll(&samples[i], roll)
				if deg := math.Abs(roll) * 180.0 / math.Pi; deg > maxBankDeg {
					maxBankDeg = deg
				}
			}
		}
	}

	return samples, totalLen, maxBankDeg, nil
}

func rotateFrameRoll(smp *splineSample, angleRad float64) {
	if math.Abs(angleRad) < 1e-12 {
		return
	}
	c, s := math.Cos(angleRad), math.Sin(angleRad)
	r := smp.right
	u := smp.up
	smp.right = [3]float64{
		c*r[0] + s*u[0],
		c*r[1] + s*u[1],
		c*r[2] + s*u[2],
	}
	smp.up = [3]float64{
		-s*r[0] + c*u[0],
		-s*r[1] + c*u[1],
		-s*r[2] + c*u[2],
	}
}

// evalSampleAtArcLen linearly interpolates position and orthonormal frame at arc length s.
func evalSampleAtArcLen(samples []splineSample, s float64) splineSample {
	if len(samples) == 0 {
		return splineSample{}
	}
	if s <= samples[0].arcLen {
		return samples[0]
	}
	last := samples[len(samples)-1]
	if s >= last.arcLen {
		return last
	}
	// Binary search for segment containing s.
	lo, hi := 0, len(samples)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if samples[mid].arcLen <= s {
			lo = mid
		} else {
			hi = mid
		}
	}
	a := samples[lo]
	b := samples[hi]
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
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(tan, r))
	return splineSample{
		pos:     pos,
		arcLen:  s,
		tangent: tan,
		right:   r,
		up:      u,
		bankRad: a.bankRad + (b.bankRad-a.bankRad)*t,
	}
}

type splineMatDef struct {
	name        string
	hexColor    string
	roughness   float32
	metallic    float32
	doubleSided bool
}

type splineMeshBuilder struct {
	mat splineMatDef
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type splineBuilderSet struct {
	order []string
	byKey map[string]*splineMeshBuilder
}

func newSplineBuilderSet() *splineBuilderSet {
	return &splineBuilderSet{byKey: make(map[string]*splineMeshBuilder)}
}

func (s *splineBuilderSet) get(def splineMatDef) *splineMeshBuilder {
	if b, ok := s.byKey[def.name]; ok {
		return b
	}
	b := &splineMeshBuilder{mat: def}
	s.order = append(s.order, def.name)
	s.byKey[def.name] = b
	return b
}

// sweepPolygon extrudes a 2D polygon (closed=true) or open polyline (closed=false)
// along samples with world-meter arc-length UVs, crisp or smooth normals, and optional flat UV-mapped caps.
func (b *splineMeshBuilder) sweepPolygon(samples []splineSample, poly [][2]float64, closedProfile, smoothNormals, addCaps bool, uvScale float64) bool {
	if len(samples) < 2 || len(poly) < 2 {
		return false
	}
	pts := make([][2]float64, len(poly))
	copy(pts, poly)
	if closedProfile && len(pts) >= 3 && scenescatter.SignedArea2D(pts) < 0 {
		for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}

	type ringVert struct {
		pos         [2]float64
		nrm         [2]float64
		u           float64
		connectNext bool
	}

	var ring []ringVert
	n := len(pts)
	edgeCount := n - 1
	if closedProfile {
		edgeCount = n
	}

	if smoothNormals && closedProfile {
		// Smooth normals averaged from adjacent edges; duplicate seam vertex for UV wrap.
		edgeN := make([][2]float64, n)
		edgeL := make([]float64, n)
		for i := range n {
			a, c := pts[i], pts[(i+1)%n]
			dx, dy := c[0]-a[0], c[1]-a[1]
			l := math.Hypot(dx, dy)
			edgeL[i] = l
			if l > 1e-12 {
				edgeN[i] = [2]float64{dy / l, -dx / l}
			} else {
				edgeN[i] = [2]float64{0, 1}
			}
		}
		acc := 0.0
		ring = make([]ringVert, n+1)
		for i := 0; i <= n; i++ {
			idx := i % n
			prevE := (idx + n - 1) % n
			nx := edgeN[prevE][0] + edgeN[idx][0]
			ny := edgeN[prevE][1] + edgeN[idx][1]
			nl := math.Hypot(nx, ny)
			if nl > 1e-12 {
				nx, ny = nx/nl, ny/nl
			} else {
				nx, ny = edgeN[idx][0], edgeN[idx][1]
			}
			ring[i] = ringVert{
				pos:         pts[idx],
				nrm:         [2]float64{nx, ny},
				u:           acc * uvScale,
				connectNext: i < n,
			}
			if i < n {
				acc += edgeL[i]
			}
		}
	} else {
		// Faceted per-edge pairs for crisp architectural corners.
		ring = make([]ringVert, 0, edgeCount*2)
		acc := 0.0
		for i := range edgeCount {
			a, c := pts[i], pts[(i+1)%n]
			dx, dy := c[0]-a[0], c[1]-a[1]
			l := math.Hypot(dx, dy)
			if l < 1e-12 {
				continue
			}
			nrm := [2]float64{dy / l, -dx / l}
			u0 := acc * uvScale
			acc += l
			u1 := acc * uvScale
			ring = append(ring,
				ringVert{pos: a, nrm: nrm, u: u0, connectNext: true},
				ringVert{pos: c, nrm: nrm, u: u1, connectNext: false},
			)
		}
	}

	nRing := len(ring)
	if nRing < 2 {
		return false
	}

	// V follows the curve and the profile runs counter-clockwise about it, so U runs against the profile for the faces to read unmirrored.
	perimeter := ring[nRing-1].u
	baseVert := uint32(len(b.pos))
	for _, smp := range samples {
		vCoord := float32(smp.arcLen * uvScale)
		for _, rv := range ring {
			px := smp.pos[0] + smp.right[0]*rv.pos[0] + smp.up[0]*rv.pos[1]
			py := smp.pos[1] + smp.right[1]*rv.pos[0] + smp.up[1]*rv.pos[1]
			pz := smp.pos[2] + smp.right[2]*rv.pos[0] + smp.up[2]*rv.pos[1]

			n3 := scenescatter.CVecNormalize([3]float64{
				smp.right[0]*rv.nrm[0] + smp.up[0]*rv.nrm[1],
				smp.right[1]*rv.nrm[0] + smp.up[1]*rv.nrm[1],
				smp.right[2]*rv.nrm[0] + smp.up[2]*rv.nrm[1],
			})
			b.pos = append(b.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			b.nrm = append(b.nrm, math3d.Vec3{X: float32(n3[0]), Y: float32(n3[1]), Z: float32(n3[2])})
			b.uv = append(b.uv, math3d.Vec2{X: float32(perimeter - rv.u), Y: vCoord})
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

	capped := false
	if addCaps && closedProfile && len(pts) >= 3 {
		tris := triangulatePolygon2D(pts)
		if len(tris) > 0 {
			b.addFlatCap(samples[0], pts, tris, true, uvScale)
			b.addFlatCap(samples[len(samples)-1], pts, tris, false, uvScale)
			capped = true
		}
	}
	return capped
}

func (b *splineMeshBuilder) addFlatCap(smp splineSample, poly [][2]float64, tris [][3]int, isStart bool, uvScale float64) {
	minX, maxX, maxY := poly[0][0], poly[0][0], poly[0][1]
	for _, p := range poly[1:] {
		minX = min(minX, p[0])
		maxX = max(maxX, p[0])
		maxY = max(maxY, p[1])
	}
	capN := smp.tangent
	if isStart {
		capN = [3]float64{-capN[0], -capN[1], -capN[2]}
	}
	n32 := math3d.Vec3{X: float32(capN[0]), Y: float32(capN[1]), Z: float32(capN[2])}

	base := uint32(len(b.pos))
	for _, p := range poly {
		wx := smp.pos[0] + smp.right[0]*p[0] + smp.up[0]*p[1]
		wy := smp.pos[1] + smp.right[1]*p[0] + smp.up[1]*p[1]
		wz := smp.pos[2] + smp.right[2]*p[0] + smp.up[2]*p[1]
		b.pos = append(b.pos, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
		b.nrm = append(b.nrm, n32)
		u := p[0] - minX
		if isStart {
			u = maxX - p[0] // the start is seen from behind, with the profile's right on the left
		}
		b.uv = append(b.uv, math3d.Vec2{X: float32(u * uvScale), Y: float32((maxY - p[1]) * uvScale)})
	}
	for _, t := range tris {
		i0, i1, i2 := base+uint32(t[0]), base+uint32(t[1]), base+uint32(t[2])
		if isStart {
			b.idx = append(b.idx, i0, i2, i1)
		} else {
			b.idx = append(b.idx, i0, i1, i2)
		}
	}
}

// addFrameBox adds an oriented 3D box positioned in local frame coordinates (localX along right,
// localY along up, localZ along tangent) with dimensions (sizeX, sizeY, sizeZ).
func (b *splineMeshBuilder) addFrameBox(smp splineSample, cx, cy, cz, sx, sy, sz, uvScale float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	worldPt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			smp.pos[0] + smp.right[0]*lx + smp.up[0]*ly + smp.tangent[0]*lz,
			smp.pos[1] + smp.right[1]*lx + smp.up[1]*ly + smp.tangent[1]*lz,
			smp.pos[2] + smp.right[2]*lx + smp.up[2]*ly + smp.tangent[2]*lz,
		}
	}
	negR := [3]float64{-smp.right[0], -smp.right[1], -smp.right[2]}
	negU := [3]float64{-smp.up[0], -smp.up[1], -smp.up[2]}
	negT := [3]float64{-smp.tangent[0], -smp.tangent[1], -smp.tangent[2]}

	c000 := worldPt(cx-hx, cy-hy, cz-hz)
	c100 := worldPt(cx+hx, cy-hy, cz-hz)
	c110 := worldPt(cx+hx, cy+hy, cz-hz)
	c010 := worldPt(cx-hx, cy+hy, cz-hz)
	c001 := worldPt(cx-hx, cy-hy, cz+hz)
	c101 := worldPt(cx+hx, cy-hy, cz+hz)
	c111 := worldPt(cx+hx, cy+hy, cz+hz)
	c011 := worldPt(cx-hx, cy+hy, cz+hz)

	// Right-handed (R, U, T) where R x U = T: outward CCW quads for all 6 faces.
	b.addQuadUV(c001, c101, c111, c011, smp.tangent, sx*uvScale, sy*uvScale) // +T
	b.addQuadUV(c100, c000, c010, c110, negT, sx*uvScale, sy*uvScale)        // -T
	b.addQuadUV(c101, c100, c110, c111, smp.right, sz*uvScale, sy*uvScale)   // +R
	b.addQuadUV(c000, c001, c011, c010, negR, sz*uvScale, sy*uvScale)        // -R
	b.addQuadUV(c011, c111, c110, c010, smp.up, sx*uvScale, sz*uvScale)      // +U
	b.addQuadUV(c000, c100, c101, c001, negU, sx*uvScale, sz*uvScale)        // -U
}

func (b *splineMeshBuilder) addQuadUV(p0, p1, p2, p3, nrm [3]float64, uw, vh float64) {
	base := uint32(len(b.pos))
	n32 := math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])}
	pts := [4][3]float64{p0, p1, p2, p3}
	uvs := [4][2]float32{
		{0, float32(vh)},
		{float32(uw), float32(vh)},
		{float32(uw), 0},
		{0, 0},
	}
	for i := range 4 {
		b.pos = append(b.pos, math3d.Vec3{X: float32(pts[i][0]), Y: float32(pts[i][1]), Z: float32(pts[i][2])})
		b.nrm = append(b.nrm, n32)
		b.uv = append(b.uv, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]})
	}
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

// addPipeFlange adds a beveled circular flange collar ring and bolts centered at smp.
func (b *splineMeshBuilder) addPipeFlange(smp splineSample, rx, ry, thickness, uvScale float64) {
	const segs = 16
	flangeRX := rx * 1.24
	flangeRY := ry * 1.24
	halfT := thickness * 0.5
	ring := make([][2]float64, segs)
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = [2]float64{flangeRX * math.Cos(a), flangeRY * math.Sin(a)}
	}
	// Extrude collar across [-halfT, +halfT] along tangent.
	s0 := smp
	s0.pos = [3]float64{
		smp.pos[0] - smp.tangent[0]*halfT,
		smp.pos[1] - smp.tangent[1]*halfT,
		smp.pos[2] - smp.tangent[2]*halfT,
	}
	s0.arcLen = smp.arcLen - halfT
	s1 := smp
	s1.pos = [3]float64{
		smp.pos[0] + smp.tangent[0]*halfT,
		smp.pos[1] + smp.tangent[1]*halfT,
		smp.pos[2] + smp.tangent[2]*halfT,
	}
	s1.arcLen = smp.arcLen + halfT
	b.sweepPolygon([]splineSample{s0, s1}, ring, true, true, true, uvScale)

	// Add 6 evenly spaced hex-style bolt heads around the flange face.
	boltSize := max(0.02, min(rx, ry)*0.12)
	boltRX := rx * 1.13
	boltRY := ry * 1.13
	for k := range 6 {
		a := 2.0 * math.Pi * float64(k) / 6.0
		bx := boltRX * math.Cos(a)
		by := boltRY * math.Sin(a)
		b.addFrameBox(smp, bx, by, 0, boltSize, boltSize, thickness*1.45, uvScale)
	}
}

// triangulatePolygon2D triangulates a simple CCW 2D polygon using deterministic ear clipping.
func triangulatePolygon2D(poly [][2]float64) [][3]int {
	n := len(poly)
	if n < 3 {
		return nil
	}
	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}
	tris := make([][3]int, 0, n-2)

	cross2 := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	pointInTri := func(p, a, b, c [2]float64) bool {
		c1 := cross2(a, b, p)
		c2 := cross2(b, c, p)
		c3 := cross2(c, a, p)
		return c1 >= -1e-10 && c2 >= -1e-10 && c3 >= -1e-10
	}

	guard := n * n
	for len(idx) > 3 && guard > 0 {
		guard--
		m := len(idx)
		clipped := false
		for i := range m {
			iPrev := idx[(i+m-1)%m]
			iCurr := idx[i]
			iNext := idx[(i+1)%m]
			a, b, c := poly[iPrev], poly[iCurr], poly[iNext]
			if cross2(a, b, c) <= 1e-12 {
				continue
			}
			hasInside := false
			for j := range m {
				k := idx[j]
				if k == iPrev || k == iCurr || k == iNext {
					continue
				}
				if pointInTri(poly[k], a, b, c) {
					hasInside = true
					break
				}
			}
			if hasInside {
				continue
			}
			tris = append(tris, [3]int{iPrev, iCurr, iNext})
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}
		if !clipped {
			// Fallback fan for nearly collinear/degenerate remaining vertices.
			for i := 1; i < len(idx)-1; i++ {
				tris = append(tris, [3]int{idx[0], idx[i], idx[i+1]})
			}
			return tris
		}
	}
	if len(idx) == 3 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

// BuildSplineExtrude extrudes an architectural or terrain cross-section profile along a 3D
// centripetal Catmull-Rom spline with twist-free parallel-transport (Bishop) frames, optional
// curvature-based roll banking, flat UV-mapped caps, world-meter arc-length UVs, glTF tangents,
// and distinct PBR materials per sub-element.
func BuildSplineExtrude(spec SplineExtrudeSpec) (*sceneclothedit1.Scene, SplineExtrudeStats, error) {
	norm, err := resolveSplineSpec(spec)
	if err != nil {
		return nil, SplineExtrudeStats{}, err
	}

	samples, totalLen, maxBankDeg, err := sampleSplinePath(norm.points, norm.closed, norm.subdiv, norm.bankDeg)
	if err != nil {
		return nil, SplineExtrudeStats{}, err
	}

	bs := newSplineBuilderSet()
	capped := false

	switch norm.profile {
	case SplineProfileCurb:
		capped = buildSplineCurb(bs, samples, norm)
	case SplineProfileGuardrail:
		capped = buildSplineGuardrail(bs, samples, totalLen, norm)
	case SplineProfileTrack:
		capped = buildSplineTrack(bs, samples, totalLen, norm)
	case SplineProfilePipe:
		capped = buildSplinePipe(bs, samples, totalLen, norm)
	case SplineProfileTrench:
		capped = buildSplineTrench(bs, samples, norm)
	case SplineProfileArchTunnel:
		capped = buildSplineArchTunnel(bs, samples, norm)
	case SplineProfileMolding:
		capped = buildSplineMolding(bs, samples, norm)
	case SplineProfileCustom:
		capped = buildSplineCustom(bs, samples, norm)
	}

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
			return nil, SplineExtrudeStats{}, fmt.Errorf("scene: spline material %s color: %w", b.mat.name, err)
		}
		mesh := render3d.Mesh{
			Positions: b.pos,
			Normals:   b.nrm,
			UVs:       b.uv,
			Indices:   b.idx,
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SplineExtrudeStats{}, fmt.Errorf("scene: spline %s %s tangents: %w", norm.profile, b.mat.name, err)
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
			DoubleSided: b.mat.doubleSided || !norm.cap && !norm.closed, // open ends show the inside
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
		return nil, SplineExtrudeStats{}, fmt.Errorf("scene: spline profile %q produced no geometry", norm.profile)
	}

	nodeName := "spline_" + strings.ReplaceAll(norm.profile, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, SplineExtrudeStats{}, err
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
	stats := SplineExtrudeStats{
		Profile:       norm.profile,
		ControlPoints: len(norm.points),
		SamplePoints:  len(samples),
		ArcLength:     scenescatter.Round6(totalLen),
		Width:         scenescatter.Round6(norm.width),
		Height:        scenescatter.Round6(norm.height),
		BankDeg:       scenescatter.Round6(norm.bankDeg),
		MaxBankDeg:    scenescatter.Round6(maxBankDeg),
		Closed:        norm.closed,
		Capped:        capped,
		UVScale:       scenescatter.Round6(norm.uvScale),
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Materials:     usedMats,
		Bounds:        bounds,
		HasTangents:   hasTangents,
	}
	return sc, stats, nil
}

// --- Profile 1: curb (sidewalk + beveled street curb + gutter) ---

func buildSplineCurb(bs *splineBuilderSet, samples []splineSample, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	hw := w * 0.5
	baseY := -h * 0.25

	// Sidewalk slab + beveled curb face (concrete).
	concreteMat := splineMatDef{name: "concrete", hexColor: "#9c9a93", roughness: 0.86, metallic: 0.0}
	sidewalk := [][2]float64{
		{-hw, baseY},
		{hw * 0.28, baseY},
		{hw * 0.28, h * 0.08},
		{hw * 0.20, h * 0.90},
		{hw * 0.14, h},
		{-hw, h},
	}
	c1 := bs.get(concreteMat).sweepPolygon(samples, sidewalk, true, false, norm.cap, norm.uvScale)

	// Recessed drainage gutter & street edge lip (asphalt).
	asphaltMat := splineMatDef{name: "asphalt", hexColor: "#484b50", roughness: 0.90, metallic: 0.0}
	gutter := [][2]float64{
		{hw * 0.28, baseY},
		{hw, baseY},
		{hw, h * 0.14},
		{hw * 0.55, h * 0.02},
		{hw * 0.28, h * 0.08},
	}
	c2 := bs.get(asphaltMat).sweepPolygon(samples, gutter, true, false, norm.cap, norm.uvScale)
	return c1 || c2
}

// --- Profile 2: guardrail (W-beam highway steel rail + support posts along path) ---

func buildSplineGuardrail(bs *splineBuilderSet, samples []splineSample, totalLen float64, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	railMat := splineMatDef{name: "galvanized_steel", hexColor: "#adb4bc", roughness: 0.36, metallic: 0.85}
	postMat := splineMatDef{name: "post_steel", hexColor: "#50565e", roughness: 0.52, metallic: 0.78}

	// Corrugated W-beam cross-section positioned at upper rail band [0.56*h, 0.96*h].
	yBot := h * 0.56
	yTop := h * 0.96
	yMid := 0.5 * (yBot + yTop)
	yLoPeak := yBot + (yTop-yBot)*0.25
	yHiPeak := yBot + (yTop-yBot)*0.75
	frontX := w * 0.32
	valleyX := w * 0.08
	backX := -w * 0.04
	thick := max(0.015, w*0.08)

	wBeam := [][2]float64{
		{backX, yBot},
		{frontX, yLoPeak},
		{valleyX, yMid},
		{frontX, yHiPeak},
		{backX, yTop},
		{backX - thick, yTop},
		{frontX - thick, yHiPeak},
		{valleyX - thick, yMid},
		{frontX - thick, yLoPeak},
		{backX - thick, yBot},
	}
	capped := bs.get(railMat).sweepPolygon(samples, wBeam, true, false, norm.cap, norm.uvScale)

	// Periodic vertical support posts + blockout spacers behind the W-beam.
	postBuilder := bs.get(postMat)
	postSpacing := max(1.0, min(2.5, totalLen/2.0))
	count := max(2, int(math.Round(totalLen/postSpacing))+1)
	if norm.closed {
		count = max(3, int(math.Round(totalLen/postSpacing)))
	}
	postW := max(0.07, w*0.30)
	postD := max(0.07, w*0.28)
	postH := h * 0.94
	postX := backX - thick - postW*0.75

	for i := range count {
		var s float64
		if norm.closed {
			s = totalLen * float64(i) / float64(count)
		} else if count == 1 {
			s = totalLen * 0.5
		} else {
			margin := min(0.25, totalLen*0.05)
			s = margin + (totalLen-2*margin)*float64(i)/float64(count-1)
		}
		smp := evalSampleAtArcLen(samples, s)
		// Main steel support post anchored at y=0.
		postBuilder.addFrameBox(smp, postX, postH*0.5, 0, postW, postH, postD, norm.uvScale)
		// Spacer blockout connecting post to the back of the W-beam.
		spacerW := max(0.04, (backX-thick)-(postX+postW*0.5)+0.02)
		spacerX := postX + postW*0.5 + spacerW*0.45
		postBuilder.addFrameBox(smp, spacerX, yMid, 0, spacerW, (yTop-yBot)*0.78, postD*0.95, norm.uvScale)
	}
	return capped
}

// --- Profile 3: track (railway ballast bed + wooden ties + twin steel rails) ---

func buildSplineTrack(bs *splineBuilderSet, samples []splineSample, totalLen float64, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	hw := w * 0.5
	ballastH := h * 0.52
	tieH := h * 0.20
	railBaseY := ballastH + tieH*0.85
	railH := max(0.06, h-railBaseY)

	ballastMat := splineMatDef{name: "ballast", hexColor: "#6d6860", roughness: 0.95, metallic: 0.0}
	tieMat := splineMatDef{name: "wood_tie", hexColor: "#5c422c", roughness: 0.86, metallic: 0.0}
	railMat := splineMatDef{name: "rail_steel", hexColor: "#8b929a", roughness: 0.28, metallic: 0.92}

	// Trapezoidal gravel ballast bed.
	ballast := [][2]float64{
		{-hw, 0},
		{hw, 0},
		{hw * 0.68, ballastH},
		{-hw * 0.68, ballastH},
	}
	capped := bs.get(ballastMat).sweepPolygon(samples, ballast, true, false, norm.cap, norm.uvScale)

	// Twin steel Vignoles rails spaced symmetrically at ±0.225*W.
	gaugeHalf := w * 0.225
	footHW := max(0.035, w*0.024)
	webHW := footHW * 0.35
	headHW := footHW * 0.62
	railBuilder := bs.get(railMat)
	for _, sgn := range []float64{-1, 1} {
		cx := sgn * gaugeHalf
		railPoly := [][2]float64{
			{cx - footHW, railBaseY},
			{cx + footHW, railBaseY},
			{cx + footHW, railBaseY + railH*0.18},
			{cx + webHW, railBaseY + railH*0.26},
			{cx + webHW, railBaseY + railH*0.72},
			{cx + headHW, railBaseY + railH*0.78},
			{cx + headHW, railBaseY + railH},
			{cx - headHW, railBaseY + railH},
			{cx - headHW, railBaseY + railH*0.78},
			{cx - webHW, railBaseY + railH*0.72},
			{cx - webHW, railBaseY + railH*0.26},
			{cx - footHW, railBaseY + railH*0.18},
		}
		if railBuilder.sweepPolygon(samples, railPoly, true, false, norm.cap, norm.uvScale) {
			capped = true
		}
	}

	// Periodic wooden sleepers (ties) embedded along top of ballast.
	tieBuilder := bs.get(tieMat)
	tieSpacing := 0.65
	count := max(2, int(math.Round(totalLen/tieSpacing)))
	tieW := w * 0.64
	tieDepth := 0.22
	tieCenterY := ballastH + tieH*0.35
	for i := range count {
		s := totalLen * (float64(i) + 0.5) / float64(count)
		smp := evalSampleAtArcLen(samples, s)
		tieBuilder.addFrameBox(smp, 0, tieCenterY, 0, tieW, tieH, tieDepth, norm.uvScale)
	}
	return capped
}

// --- Profile 4: pipe (industrial cylindrical pipe with periodic flanged joints) ---

func buildSplinePipe(bs *splineBuilderSet, samples []splineSample, totalLen float64, norm resolvedSplineSpec) bool {
	rx := norm.width * 0.5
	ry := norm.height * 0.5
	pipeMat := splineMatDef{name: "pipe_steel", hexColor: "#5e6f7a", roughness: 0.42, metallic: 0.80}
	flangeMat := splineMatDef{name: "flange_steel", hexColor: "#3b434a", roughness: 0.34, metallic: 0.88}

	const segs = 16
	circle := make([][2]float64, segs)
	for i := range segs {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		circle[i] = [2]float64{rx * math.Cos(a), ry * math.Sin(a)}
	}
	capped := bs.get(pipeMat).sweepPolygon(samples, circle, true, true, norm.cap, norm.uvScale)

	// Periodic flanged joints along the pipe.
	flangeBuilder := bs.get(flangeMat)
	flangeSpacing := max(1.5, min(3.5, totalLen/2.0))
	count := max(1, int(math.Floor(totalLen/flangeSpacing)))
	flangeThick := max(0.06, min(rx, ry)*0.22)
	for i := range count {
		var s float64
		if norm.closed {
			s = totalLen * float64(i) / float64(count)
		} else {
			s = totalLen * (float64(i) + 1.0) / float64(count+1)
		}
		smp := evalSampleAtArcLen(samples, s)
		flangeBuilder.addPipeFlange(smp, rx, ry, flangeThick, norm.uvScale)
	}
	return capped
}

// --- Profile 5: trench (excavated U-channel trench with sloped earthen banks & sandbag/timber lip) ---

func buildSplineTrench(bs *splineBuilderSet, samples []splineSample, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	hw := w * 0.5
	depth := h * 0.78
	rimH := h * 0.22
	floorHW := hw * 0.34
	innerTopHW := hw * 0.56
	outerBaseY := -depth - h*0.14

	earthMat := splineMatDef{name: "earth", hexColor: "#6b5742", roughness: 0.94, metallic: 0.0}
	timberMat := splineMatDef{name: "timber", hexColor: "#7a5b3c", roughness: 0.84, metallic: 0.0}
	sandbagMat := splineMatDef{name: "sandbag", hexColor: "#a89878", roughness: 0.92, metallic: 0.0}

	// Excavated U-channel earthen shell.
	earthPoly := [][2]float64{
		{-hw, outerBaseY},
		{hw, outerBaseY},
		{hw, 0},
		{hw * 0.76, rimH},
		{innerTopHW, rimH * 0.85},
		{floorHW, -depth},
		{-floorHW, -depth},
		{-innerTopHW, rimH * 0.85},
		{-hw * 0.76, rimH},
		{-hw, 0},
	}
	c1 := bs.get(earthMat).sweepPolygon(samples, earthPoly, true, false, norm.cap, norm.uvScale)

	// Timber duckboard along the trench floor.
	boardHW := floorHW * 0.78
	boardH := max(0.05, h*0.045)
	duckboard := [][2]float64{
		{-boardHW, -depth},
		{boardHW, -depth},
		{boardHW, -depth + boardH},
		{-boardHW, -depth + boardH},
	}
	c2 := bs.get(timberMat).sweepPolygon(samples, duckboard, true, false, norm.cap, norm.uvScale)

	// Continuous sandbag/timber parapet lips on both upper trench rims.
	sbBuilder := bs.get(sandbagMat)
	lipW := hw * 0.16
	lipH := max(0.10, rimH*0.72)
	// The lips stand out of the bank's ends by a centimetre, or their ends would z-fight with its.
	lips := slices.Clone(samples)
	if n := len(lips); !norm.closed && n > 1 {
		for a := range 3 {
			lips[0].pos[a] -= .01 * samples[0].tangent[a]
			lips[n-1].pos[a] += .01 * samples[n-1].tangent[a]
		}
	}
	c3 := false
	for _, sgn := range []float64{-1, 1} {
		cx := sgn * (hw * 0.66)
		lip := [][2]float64{
			{cx - lipW, rimH * 0.75},
			{cx + lipW, rimH * 0.75},
			{cx + lipW*0.85, rimH*0.75 + lipH},
			{cx - lipW*0.85, rimH*0.75 + lipH},
		}
		if sbBuilder.sweepPolygon(lips, lip, true, false, norm.cap, norm.uvScale) {
			c3 = true
		}
	}
	return c1 || c2 || c3
}

// --- Profile 6: arch-tunnel (horseshoe vaulted stone/concrete tunnel shell) ---

func buildSplineArchTunnel(bs *splineBuilderSet, samples []splineSample, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	hw := w * 0.5
	wallT := max(0.18, min(w, h)*0.11)
	floorH := max(0.10, h*0.05)

	concreteMat := splineMatDef{name: "concrete", hexColor: "#7e8082", roughness: 0.88, metallic: 0.0}
	floorMat := splineMatDef{name: "stone_floor", hexColor: "#585b5e", roughness: 0.86, metallic: 0.0}
	trimMat := splineMatDef{name: "stone_trim", hexColor: "#9c988e", roughness: 0.80, metallic: 0.0}

	// Horseshoe arch shell: outer contour CCW from right base over vault to left base,
	// then inner contour back from left base under vault to right base.
	const archSegs = 12
	springY := h * 0.45
	outerRX := hw
	outerRY := h - springY
	innerRX := max(0.25, hw-wallT)
	innerRY := max(0.25, outerRY-wallT)

	shell := make([][2]float64, 0, (archSegs+1)*2+4)
	// Outer base right -> right spring -> outer arch -> left spring -> outer base left.
	shell = append(shell, [2]float64{outerRX, 0})
	for i := 0; i <= archSegs; i++ {
		a := math.Pi * float64(i) / float64(archSegs)
		shell = append(shell, [2]float64{outerRX * math.Cos(a), springY + outerRY*math.Sin(a)})
	}
	shell = append(shell, [2]float64{-outerRX, 0})
	// Inner base left -> left inner spring -> inner arch reversed -> right inner spring -> inner base right.
	shell = append(shell, [2]float64{-innerRX, floorH})
	for i := archSegs; i >= 0; i-- {
		a := math.Pi * float64(i) / float64(archSegs)
		shell = append(shell, [2]float64{innerRX * math.Cos(a), springY + innerRY*math.Sin(a)})
	}
	shell = append(shell, [2]float64{innerRX, floorH})

	c1 := bs.get(concreteMat).sweepPolygon(samples, shell, true, false, norm.cap, norm.uvScale)

	// Flat tunnel floor slab.
	floorPoly := [][2]float64{
		{-outerRX, 0},
		{outerRX, 0},
		{innerRX, floorH},
		{-innerRX, floorH},
	}
	c2 := bs.get(floorMat).sweepPolygon(samples, floorPoly, true, false, norm.cap, norm.uvScale)

	// Side walkway curb ledges inside the tunnel.
	curbW := max(0.18, innerRX*0.18)
	curbH := max(0.12, h*0.045)
	trimBuilder := bs.get(trimMat)
	c3 := false
	for _, sgn := range []float64{-1, 1} {
		xOut := sgn * innerRX
		xIn := sgn * (innerRX - curbW)
		lo, hi := min(xOut, xIn), max(xOut, xIn)
		curb := [][2]float64{
			{lo, floorH},
			{hi, floorH},
			{hi, floorH + curbH},
			{lo, floorH + curbH},
		}
		if trimBuilder.sweepPolygon(samples, curb, true, false, norm.cap, norm.uvScale) {
			c3 = true
		}
	}
	return c1 || c2 || c3
}

// --- Profile 7: molding (architectural stepped cornice/baseboard trim profile) ---

func buildSplineMolding(bs *splineBuilderSet, samples []splineSample, norm resolvedSplineSpec) bool {
	w, h := norm.width, norm.height
	plasterMat := splineMatDef{name: "plaster", hexColor: "#dfd8cc", roughness: 0.72, metallic: 0.0}
	trimMat := splineMatDef{name: "gilt_trim", hexColor: "#c5a35a", roughness: 0.32, metallic: 0.82}

	// Classic stepped cornice with plinth, fillet, cyma cove, ovolo step, and crown lip.
	body := [][2]float64{
		{0, 0},
		{w * 0.28, 0},
		{w * 0.28, h * 0.16},
		{w * 0.42, h * 0.22},
		{w * 0.42, h * 0.34},
		{w * 0.56, h * 0.46},
		{w * 0.64, h * 0.58},
		{w * 0.78, h * 0.68},
		{w * 0.78, h * 0.78},
		{w, h * 0.84},
		{w, h},
		{0, h},
	}
	c1 := bs.get(plasterMat).sweepPolygon(samples, body, true, false, norm.cap, norm.uvScale)

	// Accent bead/fillet strip nestled along the middle step.
	bead := [][2]float64{
		{w * 0.42, h * 0.22},
		{w * 0.50, h * 0.24},
		{w * 0.50, h * 0.33},
		{w * 0.42, h * 0.34},
	}
	c2 := bs.get(trimMat).sweepPolygon(samples, bead, true, false, norm.cap, norm.uvScale)
	return c1 || c2
}

// --- Profile 8: custom (arbitrary 2D polyline cross-section) ---

func buildSplineCustom(bs *splineBuilderSet, samples []splineSample, norm resolvedSplineSpec) bool {
	closedProf := len(norm.profilePoints) >= 3
	mat := splineMatDef{
		name:        "custom_surface",
		hexColor:    "#b8b5ae",
		roughness:   0.78,
		metallic:    0.0,
		doubleSided: !closedProf,
	}
	return bs.get(mat).sweepPolygon(samples, norm.profilePoints, closedProf, false, norm.cap, norm.uvScale)
}
