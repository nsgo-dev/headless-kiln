package scenewaterbody

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// RoadMode identifies the cross-section style and surface behavior for BuildTerrainRoad.
type RoadMode string

const (
	RoadModeRoad  RoadMode = "road"
	RoadModePath  RoadMode = "path"
	RoadModeRiver RoadMode = "river"
)

// Terrain road defaults.
const (
	DefaultRoadMode        = RoadModeRoad
	DefaultRoadWidth       = 4.0
	DefaultRoadShoulder    = 0.6
	DefaultPathShoulder    = 0.5
	DefaultRiverShoulder   = 0.4
	DefaultRoadCurbHeight  = 0.12
	DefaultRoadLift        = 0.03
	DefaultRoadSpacing     = 0.5
	DefaultRoadSmoothGrade = 4
	DefaultRoadUVScale     = 1.0
	DefaultRoadBlendWidth  = 2.0
	DefaultRiverCarveDepth = 0.8
	DefaultRoadColor       = "#52565c"
	DefaultPathColor       = "#8b7355"
	DefaultRiverColor      = "#2e6f84"
	DefaultRoadRoughness   = 0.85
	DefaultPathRoughness   = 0.92
	DefaultRiverRoughness  = 0.08
)

var roadModes = []RoadMode{
	RoadModeRoad,
	RoadModePath,
	RoadModeRiver,
}

// RoadModes returns the canonical ordered list of supported road modes.
func RoadModes() []string {
	out := make([]string, len(roadModes))
	for i, m := range roadModes {
		out[i] = string(m)
	}
	return out
}

// ParseRoadMode validates and normalizes a road mode string.
func ParseRoadMode(name string) (RoadMode, error) {
	m := RoadMode(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(roadModes, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown road mode %q (valid: %s)", name, strings.Join(RoadModes(), ", "))
}

// ParseRoadPointsFlag parses semicolon-separated 2D "x,z" or 3D "x,y,z" control points.
// 2D points receive y=0 and are typically projected onto a terrain mesh via surfaceBVH.
func ParseRoadPointsFlag(s string) ([][3]float64, error) {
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
		if len(coords) != 2 && len(coords) != 3 {
			return nil, fmt.Errorf("point %d (%q): expected x,z or x,y,z", i, tok)
		}
		vals := make([]float64, len(coords))
		for c, cs := range coords {
			v, err := strconv.ParseFloat(strings.TrimSpace(cs), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("point %d (%q): invalid coordinate %q", i, tok, cs)
			}
			vals[c] = v
		}
		if len(vals) == 2 {
			pts = append(pts, [3]float64{vals[0], 0, vals[1]})
		} else {
			pts = append(pts, [3]float64{vals[0], vals[1], vals[2]})
		}
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 control points, got %d", len(pts))
	}
	return pts, nil
}

// RoadStats summarizes the generated road/path/river mesh and optional terrain carving.
type RoadStats struct {
	Mode                   string  `json:"mode"`
	ControlPoints          int     `json:"controlPoints"`
	SamplePoints           int     `json:"samplePoints"`
	ArcLength              float64 `json:"arcLength"`
	Width                  float64 `json:"width"`
	Shoulder               float64 `json:"shoulder"`
	CurbHeight             float64 `json:"curbHeight"`
	Lift                   float64 `json:"lift"`
	SmoothGrade            int     `json:"smoothGrade"`
	Closed                 bool    `json:"closed"`
	ConformedToTerrain     bool    `json:"conformedToTerrain"`
	TerrainHits            int     `json:"terrainHits"`
	MaxGradePct            float64 `json:"maxGradePct"`
	MinElevation           float64 `json:"minElevation"`
	MaxElevation           float64 `json:"maxElevation"`
	Vertices               int     `json:"vertices"`
	Triangles              int     `json:"triangles"`
	HasTangents            bool    `json:"hasTangents"`
	HasVertexColors        bool    `json:"hasVertexColors"`
	MaskAttribute          string  `json:"maskAttribute,omitempty"` // custom vertex attribute holding the cross-section mask (R centre to edge, G curb and shoulder, A edge fade), kept out of COLOR_0
	CarvedTerrain          bool    `json:"carvedTerrain"`
	CarvedVertices         int     `json:"carvedVertices,omitempty"`
	BlendWidth             float64 `json:"blendWidth,omitempty"`
	CarveDepth             float64 `json:"carveDepth,omitempty"`
	IncludedTerrainInScene bool    `json:"includedTerrainInScene,omitempty"`
}

type RoadCenterSample struct {
	Pos      [3]float64 `json:"-" yaml:"-" xml:"-"`
	RawY     float64
	TerrainY float64
	HasHit   bool       `json:"-" yaml:"-" xml:"-"`
	ArcLen   float64    `json:"-" yaml:"-" xml:"-"`
	Tangent  [3]float64 `json:"-" yaml:"-" xml:"-"`
	Right    [3]float64 `json:"-" yaml:"-" xml:"-"`
}

type RoadProfilePoint struct {
	Offset     float64    `json:"-" yaml:"-" xml:"-"` // lateral offset along right vector (+R is right, -R is left)
	Dy         float64    `json:"-" yaml:"-" xml:"-"` // vertical offset relative to road elevation
	U          float64    `json:"-" yaml:"-" xml:"-"` // normalized U coordinate in [0, 1]
	Color      [4]float32 `json:"-" yaml:"-" xml:"-"` // COLOR_0: R=center-to-edge, G=curb/shoulder, B=0, A=soft edge fade
	EdgeWeight float64    `json:"-" yaml:"-" xml:"-"` // 0 on carriageway, 1 on outer terrain-conforming shoulder edge
}

type TerrainHeightQuery struct {
	Bvh  *scenecore7.SurfaceBVH `json:"-" yaml:"-" xml:"-"`
	YMin float64                `json:"-" yaml:"-" xml:"-"`
	YMax float64
}

// sampleRoadSplineUniform oversamples a centripetal Catmull-Rom spline and resamples it
// at exact uniform arc-length spacing (auto-spaced every DefaultRoadSpacing when segments == 0).
func SampleRoadSplineUniform(pts [][3]float64, closed bool, segments int) ([]RoadCenterSample, error) {
	dense := DenseRoadSpline(pts, closed)
	return resampleRoadSpline(dense, closed, segments)
}

// roadDensePerSpan is how many dense polyline steps denseRoadSpline takes per control span, so control point k sits at dense index k*roadDensePerSpan.
const RoadDensePerSpan = 32

// denseRoadSpline evaluates the centripetal Catmull-Rom spline through pts at roadDensePerSpan steps per span; an open spline reflects its end points for the end tangents.
func DenseRoadSpline(pts [][3]float64, closed bool) [][3]float64 {
	n := len(pts)
	spans := n - 1
	if closed {
		spans = n
	}

	dense := make([][3]float64, 0, spans*RoadDensePerSpan+1)
	for s := range spans {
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

		kEnd := RoadDensePerSpan
		if s == spans-1 {
			kEnd = RoadDensePerSpan + 1
		}
		for k := range kEnd {
			u := float64(k) / float64(RoadDensePerSpan)
			dense = append(dense, scenecore4.EvalCentripetalCatmullRom(c0, p1, p2, c3, u))
		}
	}
	return dense
}

// resampleRoadSpline resamples a dense spline polyline at exact uniform arc-length spacing (auto-spaced every DefaultRoadSpacing when segments == 0).
func resampleRoadSpline(dense [][3]float64, closed bool, segments int) ([]RoadCenterSample, error) {
	cumLen := make([]float64, len(dense))
	for i := 1; i < len(dense); i++ {
		cumLen[i] = cumLen[i-1] + scenecore1.CVecDist(dense[i], dense[i-1])
	}
	totalLen := cumLen[len(cumLen)-1]
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, errors.New("road: control points have zero arc length")
	}

	segs := segments
	if segs == 0 {
		segs = max(2, int(math.Ceil(totalLen/DefaultRoadSpacing)))
	}
	if closed && segs < 3 {
		segs = 3
	}

	samples := make([]RoadCenterSample, segs+1)
	cursor := 0
	for i := 0; i <= segs; i++ {
		targetS := totalLen * float64(i) / float64(segs)
		if i == segs {
			if closed {
				samples[i] = RoadCenterSample{Pos: dense[0], ArcLen: totalLen}
			} else {
				samples[i] = RoadCenterSample{Pos: dense[len(dense)-1], ArcLen: totalLen}
			}
			continue
		}
		for cursor+1 < len(cumLen)-1 && cumLen[cursor+1] < targetS {
			cursor++
		}
		segLen := cumLen[cursor+1] - cumLen[cursor]
		var frac float64
		if segLen > 1e-12 {
			frac = scenesculpt.ClampF64((targetS-cumLen[cursor])/segLen, 0, 1)
		}
		pos := scenecore1.CVecLerp(dense[cursor], dense[cursor+1], frac)
		samples[i] = RoadCenterSample{Pos: pos, ArcLen: targetS}
	}
	return samples, nil
}

// sampleY casts a vertical downward ray through (x, z) and returns the highest terrain surface Y.
func (q *TerrainHeightQuery) SampleY(x, z float64) (float64, bool) {
	if q == nil || q.Bvh == nil {
		return 0, false
	}
	pad := 10.0
	origin := [3]float64{x, q.YMax + pad, z}
	dir := [3]float64{0, -1, 0}
	tmax := (q.YMax - q.YMin) + 2*pad
	bestT := math.Inf(1)
	hit := false
	q.Bvh.Walk(origin, dir, 0, tmax, func(ti int32) bool {
		if t, ok := scenecore6.RayTri(origin, dir, &q.Bvh.Tris[ti]); ok && t >= 0 && t <= tmax {
			if t < bestT {
				bestT = t
				hit = true
			}
		}
		return true
	})
	if !hit {
		return 0, false
	}
	return origin[1] - bestT, true
}

// smoothRoadElevations runs 1D Laplacian smoothing along the centerline elevations so
// roads and rivers have gentle, driveable grades without abrupt terrain spikes.
func SmoothRoadElevations(samples []RoadCenterSample, closed bool, iters int) {
	n := len(samples)
	if iters <= 0 || n < 3 {
		return
	}
	buf := make([]float64, n)
	for range iters {
		if closed {
			m := n - 1 // samples[m] wraps to samples[0]
			for i := range m {
				prev := samples[(i+m-1)%m].Pos[1]
				curr := samples[i].Pos[1]
				next := samples[(i+1)%m].Pos[1]
				buf[i] = 0.25*prev + 0.5*curr + 0.25*next
			}
			buf[m] = buf[0]
		} else {
			buf[0] = samples[0].Pos[1]
			buf[n-1] = samples[n-1].Pos[1]
			for i := 1; i < n-1; i++ {
				buf[i] = 0.25*samples[i-1].Pos[1] + 0.5*samples[i].Pos[1] + 0.25*samples[i+1].Pos[1]
			}
		}
		for i := range n {
			samples[i].Pos[1] = buf[i]
		}
	}
}

// finalizeRoadFrames recomputes 3D cumulative arc lengths and horizontal right/tangent vectors.
func FinalizeRoadFrames(samples []RoadCenterSample, closed bool) {
	n := len(samples)
	samples[0].ArcLen = 0
	for i := 1; i < n; i++ {
		samples[i].ArcLen = samples[i-1].ArcLen + scenecore1.CVecDist(samples[i].Pos, samples[i-1].Pos)
	}

	for i := range n {
		var d [3]float64
		if closed && n > 2 {
			m := n - 1
			idx := i % m
			prev := samples[(idx+m-1)%m].Pos
			next := samples[(idx+1)%m].Pos
			d = [3]float64{next[0] - prev[0], 0, next[2] - prev[2]}
		} else {
			switch {
			case i == 0:
				d = [3]float64{samples[1].Pos[0] - samples[0].Pos[0], 0, samples[1].Pos[2] - samples[0].Pos[2]}
			case i == n-1:
				d = [3]float64{samples[n-1].Pos[0] - samples[n-2].Pos[0], 0, samples[n-1].Pos[2] - samples[n-2].Pos[2]}
			default:
				d = [3]float64{samples[i+1].Pos[0] - samples[i-1].Pos[0], 0, samples[i+1].Pos[2] - samples[i-1].Pos[2]}
			}
		}
		hLen := math.Hypot(d[0], d[2])
		if hLen < 1e-12 {
			if i > 0 {
				samples[i].Tangent = samples[i-1].Tangent
				samples[i].Right = samples[i-1].Right
				continue
			}
			d = [3]float64{0, 0, 1}
			hLen = 1
		}
		tx, tz := d[0]/hLen, d[2]/hLen
		// With Y-up and forward T=(tx, 0, tz), right vector R = up x T = (tz, 0, -tx)
		// Wait: verify cross product:
		// (0,1,0) x (tx,0,tz) = (1*tz - 0*0, 0*tx - 0*tz, 0*0 - 1*tx) = (tz, 0, -tx).
		// Check T x R: (tx,0,tz) x (tz,0,-tx) = (0, tz*tz + tx*tx, 0) = (0, +1, 0) = +Y UP!
		samples[i].Tangent = [3]float64{tx, 0, tz}
		samples[i].Right = [3]float64{tz, 0, -tx}
	}
	if closed && n > 1 {
		samples[n-1].Tangent = samples[0].Tangent
		samples[n-1].Right = samples[0].Right
	}
}

// buildRoadProfile builds the cross-section vertices from left (-offset) to right (+offset)
// with monotonic U coordinates in [0, 1] and COLOR_0 masks:
// R = center-to-edge mask, G = curb/shoulder mask, B = 0, A = soft edge fade.
func BuildRoadProfile(mode RoadMode, width, shoulder, curbHeight float64) []RoadProfilePoint {
	halfW := width * 0.5
	var raw []RoadProfilePoint

	switch mode {
	case RoadModeRoad:
		crown := min(0.02, width*0.005)
		if curbHeight > 0 {
			sh := shoulder
			curbW := min(0.18, halfW*0.2)
			if sh > 0 && curbW > sh*0.45 {
				curbW = sh * 0.45
			}
			if sh > 0 {
				raw = []RoadProfilePoint{
					{Offset: -halfW - sh, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
					{Offset: -halfW - curbW, Dy: curbHeight, Color: [4]float32{0.25, 1.0, 0.0, 1.0}, EdgeWeight: 0.25},
					{Offset: -halfW, Dy: curbHeight, Color: [4]float32{0.35, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: -halfW, Dy: 0, Color: [4]float32{0.45, 0.25, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW, Dy: 0, Color: [4]float32{0.45, 0.25, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW, Dy: curbHeight, Color: [4]float32{0.35, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW + curbW, Dy: curbHeight, Color: [4]float32{0.25, 1.0, 0.0, 1.0}, EdgeWeight: 0.25},
					{Offset: halfW + sh, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
				}
			} else {
				raw = []RoadProfilePoint{
					{Offset: -halfW - curbW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
					{Offset: -halfW - curbW, Dy: curbHeight, Color: [4]float32{0.25, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: -halfW, Dy: curbHeight, Color: [4]float32{0.35, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: -halfW, Dy: 0, Color: [4]float32{0.45, 0.25, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW, Dy: 0, Color: [4]float32{0.45, 0.25, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW, Dy: curbHeight, Color: [4]float32{0.35, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW + curbW, Dy: curbHeight, Color: [4]float32{0.25, 1.0, 0.0, 1.0}, EdgeWeight: 0.0},
					{Offset: halfW + curbW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
				}
			}
		} else if shoulder > 0 {
			raw = []RoadProfilePoint{
				{Offset: -halfW - shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.45, 0.5, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.45, 0.5, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW + shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
			}
		} else {
			raw = []RoadProfilePoint{
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.0, 0.5, 0.0, 0.0}, EdgeWeight: 1.0},
				{Offset: -halfW * 0.5, Dy: crown * 0.5, Color: [4]float32{0.6, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW * 0.5, Dy: crown * 0.5, Color: [4]float32{0.6, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.0, 0.5, 0.0, 0.0}, EdgeWeight: 1.0},
			}
		}

	case RoadModePath:
		crown := min(0.015, width*0.004)
		if shoulder > 0 {
			raw = []RoadProfilePoint{
				{Offset: -halfW - shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.5, 0.5, 0.0, 0.85}, EdgeWeight: 0.5},
				{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.5, 0.5, 0.0, 0.85}, EdgeWeight: 0.5},
				{Offset: halfW + shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
			}
		} else {
			raw = []RoadProfilePoint{
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
				{Offset: -halfW * 0.5, Dy: crown * 0.5, Color: [4]float32{0.6, 0.25, 0.0, 0.85}, EdgeWeight: 0.5},
				{Offset: 0, Dy: crown, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW * 0.5, Dy: crown * 0.5, Color: [4]float32{0.6, 0.25, 0.0, 0.85}, EdgeWeight: 0.5},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 1.0},
			}
		}

	case RoadModeRiver:
		if shoulder > 0 {
			raw = []RoadProfilePoint{
				{Offset: -halfW - shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 0.0},
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.5, 0.6, 0.0, 0.85}, EdgeWeight: 0.0},
				{Offset: 0, Dy: 0, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.5, 0.6, 0.0, 0.85}, EdgeWeight: 0.0},
				{Offset: halfW + shoulder, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 0.0},
			}
		} else {
			raw = []RoadProfilePoint{
				{Offset: -halfW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 0.0},
				{Offset: -halfW * 0.5, Dy: 0, Color: [4]float32{0.65, 0.3, 0.0, 0.9}, EdgeWeight: 0.0},
				{Offset: 0, Dy: 0, Color: [4]float32{1.0, 0.0, 0.0, 1.0}, EdgeWeight: 0.0},
				{Offset: halfW * 0.5, Dy: 0, Color: [4]float32{0.65, 0.3, 0.0, 0.9}, EdgeWeight: 0.0},
				{Offset: halfW, Dy: 0, Color: [4]float32{0.0, 1.0, 0.0, 0.0}, EdgeWeight: 0.0},
			}
		}
	}

	// Assign monotonic U in [0, 1] by cumulative 2D profile arc length so even vertical curb faces have non-degenerate UVs.
	cum := make([]float64, len(raw))
	for i := 1; i < len(raw); i++ {
		do := raw[i].Offset - raw[i-1].Offset
		dy := raw[i].Dy - raw[i-1].Dy
		cum[i] = cum[i-1] + math.Hypot(do, dy)
	}
	totalU := cum[len(cum)-1]
	if totalU > 1e-12 {
		for i := range raw {
			raw[i].U = cum[i] / totalU
		}
	}
	raw[0].U = 0
	raw[len(raw)-1].U = 1
	return raw
}

func ComputeMaxGradePct(samples []RoadCenterSample) float64 {
	maxG := 0.0
	for i := range len(samples) - 1 {
		p0, p1 := samples[i].Pos, samples[i+1].Pos
		dh := math.Hypot(p1[0]-p0[0], p1[2]-p0[2])
		if dh <= 1e-6 {
			continue
		}
		g := math.Abs(p1[1]-p0[1]) / dh * 100.0
		if g > maxG {
			maxG = g
		}
	}
	return maxG
}
