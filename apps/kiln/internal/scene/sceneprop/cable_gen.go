package sceneprop

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural catenary cable, chain, rope, pipe, and bunting styles.
const (
	CableStyleCable     = "cable"
	CableStylePowerline = "powerline"
	CableStyleChain     = "chain"
	CableStyleRope      = "rope"
	CableStylePipe      = "pipe"
	CableStyleBunting   = "bunting"
)

// Default parameters for BuildCable.
const (
	DefaultCableAnchors  = "0,4,0;8,4,0"
	DefaultCableSag      = 0.8
	DefaultCableRadius   = 0.025
	DefaultCableSegments = 32
	DefaultCableCount    = 1
	DefaultCableWind     = 0.0
	DefaultCableSeed     = int64(1)
)

// CableStyles returns all 6 supported cable generator styles in canonical order.
func CableStyles() []string {
	return []string{
		CableStyleCable,
		CableStylePowerline,
		CableStyleChain,
		CableStyleRope,
		CableStylePipe,
		CableStyleBunting,
	}
}

// CableSpec configures procedural hanging catenary cable, powerline, chain,
// rope, industrial pipe, or bunting generation across one or more anchor spans.
type CableSpec struct {
	Style    string       `json:"style"`
	Anchors  [][3]float64 `json:"anchors"`
	Sag      float64      `json:"sag"`
	Radius   float64      `json:"radius,omitempty"`
	Segments int          `json:"segments,omitempty"`
	Count    int          `json:"count,omitempty"`
	Wind     float64      `json:"wind,omitempty"`
	Seed     int64        `json:"seed,omitempty"`
	// WindColors writes the wind sway weights to COLOR_0, which glTF viewers multiply into the base colour.
	WindColors bool `json:"windColors,omitempty"`
}

// CableStats summarizes a generated procedural catenary cable mesh.
type CableStats struct {
	Style           string         `json:"style"`
	Anchors         [][3]float64   `json:"anchors"`
	Spans           int            `json:"spans"`
	Sag             float64        `json:"sag"`
	Radius          float64        `json:"radius"`
	Segments        int            `json:"segments"`
	Count           int            `json:"count"`
	Wind            float64        `json:"wind"`
	Seed            int64          `json:"seed"`
	ArcLength       float64        `json:"arcLength"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Materials       []string       `json:"materials"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
}

// ParseCableAnchorsFlag parses semicolon-separated "x,y,z" anchor points
// such as "0,4,0;8,4,0" or "0,4,0;6,3.5,0;12,4,2".
func ParseCableAnchorsFlag(s string) ([][3]float64, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return nil, errors.New("empty anchors list")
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
			return nil, fmt.Errorf("anchor %d (%q): expected x,y,z", i, tok)
		}
		var v [3]float64
		for c := range 3 {
			val, err := strconv.ParseFloat(strings.TrimSpace(coords[c]), 64)
			if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("anchor %d (%q): invalid coordinate %q", i, tok, coords[c])
			}
			v[c] = val
		}
		pts = append(pts, v)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("need at least 2 anchor points, got %d", len(pts))
	}
	return pts, nil
}

type resolvedCableSpec struct {
	style    string
	anchors  [][3]float64
	sag      float64
	radius   float64
	segments int
	count    int
	wind     float64
	seed     int64
}

func resolveCableSpec(spec CableSpec) (resolvedCableSpec, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = CableStyleCable
	}
	valid := false
	for _, s := range CableStyles() {
		if style == s {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedCableSpec{}, fmt.Errorf("scene: unsupported cable style %q (want one of: %s)", spec.Style, strings.Join(CableStyles(), ", "))
	}

	anchors := spec.Anchors
	if len(anchors) == 0 {
		var err error
		anchors, err = ParseCableAnchorsFlag(DefaultCableAnchors)
		if err != nil {
			return resolvedCableSpec{}, err
		}
	}
	if len(anchors) < 2 {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable needs at least 2 anchors, got %d", len(anchors))
	}
	copiedAnchors := make([][3]float64, len(anchors))
	for i, a := range anchors {
		for c := range 3 {
			if math.IsNaN(a[c]) || math.IsInf(a[c], 0) {
				return resolvedCableSpec{}, fmt.Errorf("scene: anchor %d has non-finite coordinate", i)
			}
		}
		copiedAnchors[i] = a
		if i > 0 {
			dx := a[0] - anchors[i-1][0]
			dy := a[1] - anchors[i-1][1]
			dz := a[2] - anchors[i-1][2]
			if math.Sqrt(dx*dx+dy*dy+dz*dz) < 1e-4 {
				return resolvedCableSpec{}, fmt.Errorf("scene: anchors %d and %d are coincident", i-1, i)
			}
		}
	}

	if math.IsNaN(spec.Sag) || math.IsInf(spec.Sag, 0) || spec.Sag < 0 {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable sag must be finite and >= 0, got %v", spec.Sag)
	}

	radius := spec.Radius
	if radius == 0 {
		radius = DefaultCableRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable radius must be finite and > 0, got %v", spec.Radius)
	}

	segments := spec.Segments
	if segments == 0 {
		segments = DefaultCableSegments
	}
	if segments < 2 || segments > 512 {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable segments must be between 2 and 512, got %d", spec.Segments)
	}

	count := spec.Count
	if count == 0 {
		count = DefaultCableCount
	}
	if count < 1 || count > 16 {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable count must be between 1 and 16, got %d", spec.Count)
	}

	if math.IsNaN(spec.Wind) || math.IsInf(spec.Wind, 0) {
		return resolvedCableSpec{}, fmt.Errorf("scene: cable wind must be finite, got %v", spec.Wind)
	}

	return resolvedCableSpec{
		style:    style,
		anchors:  copiedAnchors,
		sag:      spec.Sag,
		radius:   radius,
		segments: segments,
		count:    count,
		wind:     spec.Wind,
		seed:     spec.Seed,
	}, nil
}

// catenarySpan holds the exact hyperbolic cosine catenary parameters for one
// span connecting p0 to p1 with mid-span sag D and lateral wind sway W.
type catenarySpan struct {
	p0      [3]float64
	p1      [3]float64
	horizL  float64
	dy      float64
	sag     float64
	wind    float64
	windDir [3]float64
	// Hyperbolic cosine catenary y(x) = a * cosh((x - xc)/a) + c for x in [0, horizL].
	useCosh bool
	a       float64
	xc      float64
	c       float64
}

// solveCatenarySpan computes the exact hyperbolic cosine catenary passing through
// p0 and p1 with vertical droop sag below the chord midpoint at u = 0.5.
func solveCatenarySpan(p0, p1 [3]float64, sag, wind float64) catenarySpan {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	horizL := math.Sqrt(dx*dx + dz*dz)

	var windDir [3]float64
	if horizL > 1e-9 {
		hx, hz := dx/horizL, dz/horizL
		windDir = [3]float64{-hz, 0, hx}
	} else {
		windDir = [3]float64{1, 0, 0}
	}

	sp := catenarySpan{
		p0:      p0,
		p1:      p1,
		horizL:  horizL,
		dy:      dy,
		sag:     sag,
		wind:    wind,
		windDir: windDir,
	}

	if sag <= 1e-9 || horizL <= 1e-9 {
		return sp
	}

	// Solve f(a) = a * cosh(A(a)) * (cosh(L/(2a)) - 1) == sag where
	// sinh(A(a)) = dy / (2a * sinh(L/(2a))).
	// f(a) is strictly decreasing in a on (0, +inf).
	midSag := func(a float64) float64 {
		halfArg := horizL / (2.0 * a)
		if halfArg > 60.0 {
			return math.Inf(1)
		}
		sh := math.Sinh(halfArg)
		ch := math.Cosh(halfArg)
		sinhA := dy / (2.0 * a * sh)
		coshA := math.Hypot(1.0, sinhA)
		return a * coshA * (ch - 1.0)
	}

	// Bracket a: lo has f(lo) >= sag, hi has f(hi) <= sag.
	lo := horizL / 100.0
	for midSag(lo) < sag && lo > 1e-12 {
		lo *= 0.5
	}
	hi := max(horizL, horizL*horizL/(4.0*sag)+1.0)
	for midSag(hi) > sag && hi < 1e12 {
		hi *= 2.0
	}

	for range 80 {
		mid := 0.5 * (lo + hi)
		if midSag(mid) > sag {
			lo = mid
		} else {
			hi = mid
		}
	}

	a := 0.5 * (lo + hi)
	halfArg := horizL / (2.0 * a)
	sinhA := dy / (2.0 * a * math.Sinh(halfArg))
	xc := 0.5*horizL - a*math.Asinh(sinhA)
	c := p0[1] - a*math.Cosh(-xc/a)

	sp.useCosh = true
	sp.a = a
	sp.xc = xc
	sp.c = c
	return sp
}

// swayWeight returns the pinned-endpoint wind sway envelope in [0, 1]:
// 0 at u=0 and u=1 (pinned anchors), 1 at u=0.5 (mid-span max sway).
func cableSwayWeight(u float64) float64 {
	if u <= 0 || u >= 1 {
		return 0
	}
	return math.Sin(math.Pi * u)
}

// eval returns the exact 3D position along the catenary span at u in [0, 1].
func (sp catenarySpan) Eval(u float64) [3]float64 {
	if u <= 0 {
		return sp.p0
	}
	if u >= 1 {
		return sp.p1
	}
	x := sp.p0[0] + u*(sp.p1[0]-sp.p0[0])
	z := sp.p0[2] + u*(sp.p1[2]-sp.p0[2])
	var y float64
	if sp.useCosh {
		s := u * sp.horizL
		y = sp.a*math.Cosh((s-sp.xc)/sp.a) + sp.c
	} else {
		y = sp.p0[1] + u*sp.dy
	}
	sway := cableSwayWeight(u)
	if sp.wind != 0 && sway > 0 {
		disp := sp.wind * sway
		x += sp.windDir[0] * disp
		z += sp.windDir[2] * disp
	}
	return [3]float64{x, y, z}
}

type cableSample struct {
	pos    [3]float64
	u      float64 // span parameter in [0, 1]
	sway   float64 // baked wind sway weight in [0, 1]
	arcLen float64 // continuous cumulative arc length across all spans
	frame  scenescatter.CurveFrame
}

// sampleCatenarySpan samples a catenary span into segments+1 points with
// continuous arc length starting at baseArcLen and twist-free parallel-transport
// (Bishop) frames.
func sampleCatenarySpan(sp catenarySpan, segments int, baseArcLen float64) []cableSample {
	n := segments + 1
	out := make([]cableSample, n)
	arc := baseArcLen
	for i := range n {
		u := float64(i) / float64(segments)
		p := sp.Eval(u)
		if i > 0 {
			prev := out[i-1].pos
			d := [3]float64{p[0] - prev[0], p[1] - prev[1], p[2] - prev[2]}
			arc += scenescatter.SVecLen(d)
		}
		out[i] = cableSample{
			pos:    p,
			u:      u,
			sway:   cableSwayWeight(u),
			arcLen: arc,
		}
	}

	// Compute unit tangents via central differences at interior samples and
	// one-sided differences at endpoints.
	tangents := make([][3]float64, n)
	for i := range n {
		var d [3]float64
		switch {
		case i == 0:
			d = cVecSub(out[1].pos, out[0].pos)
		case i == n-1:
			d = cVecSub(out[n-1].pos, out[n-2].pos)
		default:
			d = cVecSub(out[i+1].pos, out[i-1].pos)
		}
		tangents[i] = scenescatter.CVecNormalize(d)
	}

	// Initial right-handed frame (R, U, T) with U aligned toward world +Y when possible.
	t0 := tangents[0]
	refUp := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(t0, refUp)) > 0.99 {
		refUp = [3]float64{1, 0, 0}
	}
	r0 := scenescatter.CVecNormalize(scenescatter.SVecCross(refUp, t0))
	u0 := scenescatter.CVecNormalize(scenescatter.SVecCross(t0, r0))
	out[0].frame = scenescatter.CurveFrame{Tangent: t0, Right: r0, Up: u0}

	// Parallel transport step (twist-free Bishop frames).
	for i := 1; i < n; i++ {
		prev := out[i-1].frame
		ti := tangents[i]
		ri := scenescatter.ParallelTransportVec(prev.Right, prev.Tangent, ti)
		dotRT := scenescatter.CVecDot(ri, ti)
		ri = scenescatter.CVecNormalize([3]float64{
			ri[0] - dotRT*ti[0],
			ri[1] - dotRT*ti[1],
			ri[2] - dotRT*ti[2],
		})
		ui := scenescatter.CVecNormalize(scenescatter.SVecCross(ti, ri))
		out[i].frame = scenescatter.CurveFrame{Tangent: ti, Right: ri, Up: ui}
	}
	return out
}

// interpolateSpanSample linearly interpolates position, sway, arc length, and
// orthonormal frame at any arc length s within the sampled span.
func interpolateSpanSample(samples []cableSample, targetArc float64) cableSample {
	if len(samples) == 0 {
		return cableSample{}
	}
	if targetArc <= samples[0].arcLen {
		return samples[0]
	}
	last := samples[len(samples)-1]
	if targetArc >= last.arcLen {
		return last
	}
	// Binary search for segment containing targetArc.
	lo, hi := 0, len(samples)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if samples[mid].arcLen <= targetArc {
			lo = mid
		} else {
			hi = mid
		}
	}
	a, b := samples[lo], samples[hi]
	segLen := b.arcLen - a.arcLen
	t := 0.0
	if segLen > 1e-12 {
		t = (targetArc - a.arcLen) / segLen
	}
	pos := [3]float64{
		a.pos[0] + t*(b.pos[0]-a.pos[0]),
		a.pos[1] + t*(b.pos[1]-a.pos[1]),
		a.pos[2] + t*(b.pos[2]-a.pos[2]),
	}
	tan := scenescatter.CVecNormalize([3]float64{
		a.frame.Tangent[0] + t*(b.frame.Tangent[0]-a.frame.Tangent[0]),
		a.frame.Tangent[1] + t*(b.frame.Tangent[1]-a.frame.Tangent[1]),
		a.frame.Tangent[2] + t*(b.frame.Tangent[2]-a.frame.Tangent[2]),
	})
	right := scenescatter.ParallelTransportVec(a.frame.Right, a.frame.Tangent, tan)
	dotRT := scenescatter.CVecDot(right, tan)
	right = scenescatter.CVecNormalize([3]float64{
		right[0] - dotRT*tan[0],
		right[1] - dotRT*tan[1],
		right[2] - dotRT*tan[2],
	})
	up := scenescatter.CVecNormalize(scenescatter.SVecCross(tan, right))
	u := a.u + t*(b.u-a.u)
	return cableSample{
		pos:    pos,
		u:      u,
		sway:   cableSwayWeight(u),
		arcLen: targetArc,
		frame:  scenescatter.CurveFrame{Tangent: tan, Right: right, Up: up},
	}
}

func cVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

// cableMeshBuilder accumulates geometry with baked vertex colors for GPU wind shaders.
type cableMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	col []math3d.Vec4
	idx []uint32
}

func (b *cableMeshBuilder) AddVertex(p, n [3]float64, u, v float64, vc math3d.Vec4) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	b.col = append(b.col, vc)
	return id
}

// addSweptCircle sweeps a circular profile of radius r along samples with
// continuous arc-length V coordinates and baked vertex-color sway weights.
func (b *cableMeshBuilder) addSweptCircle(samples []cableSample, r float64, radialSegs int, phase float64, addCaps bool) {
	nSamples := len(samples)
	if nSamples < 2 || radialSegs < 3 || r <= 1e-9 {
		return
	}
	nRing := radialSegs + 1
	startVert := uint32(len(b.pos))

	for _, smp := range samples {
		fr := smp.frame
		vc := math3d.Vec4{X: float32(smp.sway), Y: float32(smp.u), Z: float32(phase), W: 1}
		for j := 0; j <= radialSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			c, s := math.Cos(theta), math.Sin(theta)
			dir := [3]float64{
				fr.Right[0]*c + fr.Up[0]*s,
				fr.Right[1]*c + fr.Up[1]*s,
				fr.Right[2]*c + fr.Up[2]*s,
			}
			p := [3]float64{
				smp.pos[0] + dir[0]*r,
				smp.pos[1] + dir[1]*r,
				smp.pos[2] + dir[2]*r,
			}
			b.AddVertex(p, scenescatter.CVecNormalize(dir), float64(j)/float64(radialSegs), smp.arcLen, vc)
		}
	}

	for i := 0; i < nSamples-1; i++ {
		base0 := startVert + uint32(i*nRing)
		base1 := startVert + uint32((i+1)*nRing)
		for j := range radialSegs {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			b.idx = append(b.idx, v00, v01, v11, v00, v11, v10)
		}
	}

	if addCaps {
		b.addDiskCap(samples[0].pos, samples[0].frame, r, radialSegs, true,
			math3d.Vec4{X: float32(samples[0].sway), Y: float32(samples[0].u), Z: float32(phase), W: 1})
		last := samples[nSamples-1]
		b.addDiskCap(last.pos, last.frame, r, radialSegs, false,
			math3d.Vec4{X: float32(last.sway), Y: float32(last.u), Z: float32(phase), W: 1})
	}
}

// addSweptRope sweeps a 3-strand helical braided rope profile along samples,
// rotating the multi-strand cross-section continuously with arc length.
func (b *cableMeshBuilder) addSweptRope(samples []cableSample, r float64, radialSegs int, phase float64, addCaps bool) {
	nSamples := len(samples)
	if nSamples < 2 || radialSegs < 9 || r <= 1e-9 {
		return
	}
	const strands = 3.0
	const amp = 0.24
	const baseFrac = 0.78
	twistPitch := max(r*10.0, 0.05)

	nRing := radialSegs + 1
	startVert := uint32(len(b.pos))

	for _, smp := range samples {
		fr := smp.frame
		twist := 2.0 * math.Pi * smp.arcLen / twistPitch
		vc := math3d.Vec4{X: float32(smp.sway), Y: float32(smp.u), Z: float32(phase), W: 1}
		for j := 0; j <= radialSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			// 3-lobed helical cross-section in local (R, U) plane.
			phi := strands * theta
			rad := r * (baseFrac + amp*math.Cos(phi))
			drdTheta := -r * amp * strands * math.Sin(phi)

			ang := theta + twist
			ca, sa := math.Cos(ang), math.Sin(ang)
			px2 := rad * ca
			py2 := rad * sa

			// Analytic outward normal of polar curve r(theta) in 2D:
			// tangent dP/dtheta = (dr*cos - r*sin, dr*sin + r*cos), outward normal = (ty, -tx).
			tx2 := drdTheta*ca - rad*sa
			ty2 := drdTheta*sa + rad*ca
			nx2, ny2 := ty2, -tx2

			p := [3]float64{
				smp.pos[0] + fr.Right[0]*px2 + fr.Up[0]*py2,
				smp.pos[1] + fr.Right[1]*px2 + fr.Up[1]*py2,
				smp.pos[2] + fr.Right[2]*px2 + fr.Up[2]*py2,
			}
			n := scenescatter.CVecNormalize([3]float64{
				fr.Right[0]*nx2 + fr.Up[0]*ny2,
				fr.Right[1]*nx2 + fr.Up[1]*ny2,
				fr.Right[2]*nx2 + fr.Up[2]*ny2,
			})
			b.AddVertex(p, n, float64(j)/float64(radialSegs), smp.arcLen, vc)
		}
	}

	for i := 0; i < nSamples-1; i++ {
		base0 := startVert + uint32(i*nRing)
		base1 := startVert + uint32((i+1)*nRing)
		for j := range radialSegs {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			b.idx = append(b.idx, v00, v01, v11, v00, v11, v10)
		}
	}

	if addCaps {
		b.addDiskCap(samples[0].pos, samples[0].frame, r*baseFrac, 12, true,
			math3d.Vec4{X: float32(samples[0].sway), Y: float32(samples[0].u), Z: float32(phase), W: 1})
		last := samples[nSamples-1]
		b.addDiskCap(last.pos, last.frame, r*baseFrac, 12, false,
			math3d.Vec4{X: float32(last.sway), Y: float32(last.u), Z: float32(phase), W: 1})
	}
}

func (b *cableMeshBuilder) addDiskCap(center [3]float64, fr scenescatter.CurveFrame, r float64, segs int, startCap bool, vc math3d.Vec4) {
	n := fr.Tangent
	if startCap {
		n = [3]float64{-n[0], -n[1], -n[2]}
	}
	cIdx := b.AddVertex(center, n, 0.5, 0.5, vc)
	ringStart := uint32(len(b.pos))
	for j := range segs {
		theta := 2.0 * math.Pi * float64(j) / float64(segs)
		c, s := math.Cos(theta), math.Sin(theta)
		p := [3]float64{
			center[0] + (fr.Right[0]*c+fr.Up[0]*s)*r,
			center[1] + (fr.Right[1]*c+fr.Up[1]*s)*r,
			center[2] + (fr.Right[2]*c+fr.Up[2]*s)*r,
		}
		b.AddVertex(p, n, 0.5+0.5*c, 0.5+0.5*s, vc)
	}
	for j := range segs {
		v0 := ringStart + uint32(j)
		v1 := ringStart + uint32((j+1)%segs)
		if startCap {
			b.idx = append(b.idx, cIdx, v1, v0)
		} else {
			b.idx = append(b.idx, cIdx, v0, v1)
		}
	}
}

// addCollar emits a closed cylindrical collar centered at center aligned with fr.tangent.
func (b *cableMeshBuilder) addCollar(center [3]float64, fr scenescatter.CurveFrame, r, length float64, segs int, arcBase float64, vc math3d.Vec4) {
	half := length * 0.5
	p0 := [3]float64{center[0] - fr.Tangent[0]*half, center[1] - fr.Tangent[1]*half, center[2] - fr.Tangent[2]*half}
	p1 := [3]float64{center[0] + fr.Tangent[0]*half, center[1] + fr.Tangent[1]*half, center[2] + fr.Tangent[2]*half}
	ringSamples := []cableSample{
		{pos: p0, u: float64(vc.Y), sway: float64(vc.X), arcLen: arcBase - half, frame: fr},
		{pos: p1, u: float64(vc.Y), sway: float64(vc.X), arcLen: arcBase + half, frame: fr},
	}
	b.addSweptCircle(ringSamples, r, segs, float64(vc.Z), true)
}

// addOrientedBox emits a closed oriented rectangular box with vertex color vc.
func (b *cableMeshBuilder) AddOrientedBox(center, ax, ay, az [3]float64, sx, sy, sz float64, vc math3d.Vec4) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			center[0] + ax[0]*lx + ay[0]*ly + az[0]*lz,
			center[1] + ax[1]*lx + ay[1]*ly + az[1]*lz,
			center[2] + ax[2]*lx + ay[2]*ly + az[2]*lz,
		}
	}
	addQuad := func(p0, p1, p2, p3, n [3]float64, uScale, vScale float64) {
		i0 := b.AddVertex(p0, n, 0, 0, vc)
		i1 := b.AddVertex(p1, n, uScale, 0, vc)
		i2 := b.AddVertex(p2, n, uScale, vScale, vc)
		i3 := b.AddVertex(p3, n, 0, vScale, vc)
		b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
	}
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }
	// +Z, -Z, +X, -X, +Y, -Y (CCW outward)
	addQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, sx, sy)
	addQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), neg(az), sx, sy)
	addQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, sz, sy)
	addQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), neg(ax), sz, sy)
	addQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, sx, sz)
	addQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), neg(ay), sx, sz)
}

// addChainLink emits one closed stadium-shaped torus-like chain link centered at
// smp.pos, oriented along smp.frame.tangent, and rolled by rollRad around tangent.
func (b *cableMeshBuilder) addChainLink(smp cableSample, wireR, straight, halfW float64, rollRad float64, phase float64) {
	fr := smp.frame
	cr, sr := math.Cos(rollRad), math.Sin(rollRad)
	// Local link plane axes: L along tangent, W along rolled right, N along rolled up.
	axisL := fr.Tangent
	axisW := [3]float64{
		fr.Right[0]*cr + fr.Up[0]*sr,
		fr.Right[1]*cr + fr.Up[1]*sr,
		fr.Right[2]*cr + fr.Up[2]*sr,
	}
	axisN := [3]float64{
		-fr.Right[0]*sr + fr.Up[0]*cr,
		-fr.Right[1]*sr + fr.Up[1]*cr,
		-fr.Right[2]*sr + fr.Up[2]*cr,
	}

	// Build closed stadium loop centerline in (L, W) plane.
	// 4 segments: +W straight, +L semicircle, -W straight, -L semicircle.
	const arcSteps = 6
	const straightSteps = 2
	totalSteps := 2*arcSteps + 2*straightSteps
	halfS := straight * 0.5

	type loopPt struct {
		pos [3]float64
		tan [3]float64
		out [3]float64 // outward in link plane
		s   float64
	}
	loop := make([]loopPt, 0, totalSteps+1)
	toWorld := func(l, w float64) [3]float64 {
		return [3]float64{
			smp.pos[0] + axisL[0]*l + axisW[0]*w,
			smp.pos[1] + axisL[1]*l + axisW[1]*w,
			smp.pos[2] + axisL[2]*l + axisW[2]*w,
		}
	}
	dirWorld := func(dl, dw float64) [3]float64 {
		return scenescatter.CVecNormalize([3]float64{
			axisL[0]*dl + axisW[0]*dw,
			axisL[1]*dl + axisW[1]*dw,
			axisL[2]*dl + axisW[2]*dw,
		})
	}

	// 1. +W straight: L from -halfS to +halfS, W = +halfW, tangent = +L, outward = +W.
	for i := range straightSteps {
		t := float64(i) / float64(straightSteps)
		l := -halfS + t*straight
		loop = append(loop, loopPt{pos: toWorld(l, halfW), tan: axisL, out: axisW})
	}
	// 2. +L semicircle: angle from +pi/2 to -pi/2 around (L=+halfS, W=0).
	for i := range arcSteps {
		t := float64(i) / float64(arcSteps)
		ang := 0.5*math.Pi - t*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		loop = append(loop, loopPt{
			pos: toWorld(halfS+halfW*ca, halfW*sa),
			tan: dirWorld(sa, -ca),
			out: dirWorld(ca, sa),
		})
	}
	// 3. -W straight: L from +halfS to -halfS, W = -halfW, tangent = -L, outward = -W.
	for i := range straightSteps {
		t := float64(i) / float64(straightSteps)
		l := halfS - t*straight
		loop = append(loop, loopPt{
			pos: toWorld(l, -halfW),
			tan: [3]float64{-axisL[0], -axisL[1], -axisL[2]},
			out: [3]float64{-axisW[0], -axisW[1], -axisW[2]},
		})
	}
	// 4. -L semicircle: angle from -pi/2 to -3pi/2 around (L=-halfS, W=0).
	for i := range arcSteps {
		t := float64(i) / float64(arcSteps)
		ang := -0.5*math.Pi - t*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		loop = append(loop, loopPt{
			pos: toWorld(-halfS+halfW*ca, halfW*sa),
			tan: dirWorld(sa, -ca),
			out: dirWorld(ca, sa),
		})
	}
	// Close loop by duplicating first point.
	loop = append(loop, loop[0])

	// Compute cumulative arc length around the link for UVs.
	var acc float64
	for i := 1; i < len(loop); i++ {
		acc += scenescatter.SVecLen(cVecSub(loop[i].pos, loop[i-1].pos))
		loop[i].s = acc
	}

	const tubeSegs = 8
	nRing := tubeSegs + 1
	startVert := uint32(len(b.pos))
	vc := math3d.Vec4{X: float32(smp.sway), Y: float32(smp.u), Z: float32(phase), W: 1}

	for _, lp := range loop {
		// Right-handed frame (out, binormal, tan) where out x binormal = tan => binormal = tan x out.
		binorm := scenescatter.CVecNormalize(scenescatter.SVecCross(lp.tan, lp.out))
		// Keep binorm aligned with axisN (it is ±axisN by construction).
		_ = axisN
		for j := 0; j <= tubeSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(tubeSegs)
			c, s := math.Cos(theta), math.Sin(theta)
			n := scenescatter.CVecNormalize([3]float64{
				lp.out[0]*c + binorm[0]*s,
				lp.out[1]*c + binorm[1]*s,
				lp.out[2]*c + binorm[2]*s,
			})
			p := [3]float64{
				lp.pos[0] + n[0]*wireR,
				lp.pos[1] + n[1]*wireR,
				lp.pos[2] + n[2]*wireR,
			}
			b.AddVertex(p, n, float64(j)/float64(tubeSegs), smp.arcLen+lp.s, vc)
		}
	}

	for i := 0; i < len(loop)-1; i++ {
		base0 := startVert + uint32(i*nRing)
		base1 := startVert + uint32((i+1)*nRing)
		for j := range tubeSegs {
			v00 := base0 + uint32(j)
			v01 := base0 + uint32(j+1)
			v10 := base1 + uint32(j)
			v11 := base1 + uint32(j+1)
			b.idx = append(b.idx, v00, v01, v11, v00, v11, v10)
		}
	}
}

// addPennantFlag emits a thin 3D double-faced triangular bunting pennant hanging
// from topL to topR with its tip hanging down to tip.
func (b *cableMeshBuilder) addPennantFlag(topL, topR, tip [3]float64, sway, u, phase float64) {
	e1 := cVecSub(tip, topL)
	e2 := cVecSub(topR, topL)
	n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	if scenescatter.SVecLen(n) < 1e-9 {
		return
	}
	negN := [3]float64{-n[0], -n[1], -n[2]}
	const halfThick = 0.002
	off := func(p, dir [3]float64) [3]float64 {
		return [3]float64{p[0] + dir[0]*halfThick, p[1] + dir[1]*halfThick, p[2] + dir[2]*halfThick}
	}
	vcTop := math3d.Vec4{X: float32(sway), Y: float32(u), Z: float32(phase), W: 1}
	tipSway := min(1.0, sway)
	vcTip := math3d.Vec4{X: float32(tipSway), Y: float32(u), Z: float32(phase), W: 1}

	// Front face (topL, tip, topR).
	f0 := b.AddVertex(off(topL, n), n, 0, 0, vcTop)
	f1 := b.AddVertex(off(tip, n), n, 0.5, 1, vcTip)
	f2 := b.AddVertex(off(topR, n), n, 1, 0, vcTop)
	b.idx = append(b.idx, f0, f1, f2)

	// Back face (topR, tip, topL).
	b0 := b.AddVertex(off(topR, negN), negN, 1, 0, vcTop)
	b1 := b.AddVertex(off(tip, negN), negN, 0.5, 1, vcTip)
	b2 := b.AddVertex(off(topL, negN), negN, 0, 0, vcTop)
	b.idx = append(b.idx, b0, b1, b2)
}

// strandOffsets returns lateral (right, up) offsets for count parallel strands.
func strandOffsets(style string, count int, radius float64) [][2]float64 {
	if count <= 1 {
		return [][2]float64{{0, 0}}
	}
	spacing := radius * 4.0
	switch style {
	case CableStylePowerline:
		spacing = max(radius*10.0, 0.18)
	case CableStylePipe:
		spacing = radius * 3.2
	case CableStyleChain:
		spacing = radius * 6.0
	case CableStyleBunting:
		spacing = max(radius*12.0, 0.25)
	}
	offs := make([][2]float64, count)
	if style == CableStylePowerline || style == CableStylePipe || style == CableStyleBunting || count <= 4 {
		// Horizontal parallel array centered at 0.
		half := 0.5 * float64(count-1)
		for i := range count {
			offs[i] = [2]float64{(float64(i) - half) * spacing, 0}
		}
		return offs
	}
	// Circular bundle for count > 4 cables/ropes/chains.
	ringR := spacing * float64(count) / (2.0 * math.Pi)
	for i := range count {
		ang := 2.0 * math.Pi * float64(i) / float64(count)
		offs[i] = [2]float64{ringR * math.Cos(ang), ringR * math.Sin(ang)}
	}
	return offs
}

// BuildCable generates a deterministic procedural catenary cable, powerline,
// chain, rope, industrial pipe, or bunting mesh across one or more anchor spans,
// with twist-free parallel-transport frames, continuous arc-length UVs, glTF
// tangents, and, with spec.WindColors, vertex-color wind sway weights (R=0 at anchors, R=1 at mid-span).
func BuildCable(spec CableSpec) (*sceneclothedit1.Scene, CableStats, error) {
	norm, err := resolveCableSpec(spec)
	if err != nil {
		return nil, CableStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var mainB, hwB, accentAB, accentBB cableMeshBuilder

	offsets := strandOffsets(norm.style, norm.count, norm.radius)
	nSpans := len(norm.anchors) - 1

	// Precompute strand phase values deterministically from seed.
	strandPhases := make([]float64, norm.count)
	for k := range norm.count {
		if norm.count == 1 {
			strandPhases[k] = 0.0
		} else {
			strandPhases[k] = rng.Float64()
		}
	}

	// Build each parallel strand across all anchor spans.
	var totalArcLen float64
	// Keep sampled centerlines of all strands per span for powerline spacers.
	spanStrandSamples := make([][][]cableSample, nSpans)
	for si := range nSpans {
		spanStrandSamples[si] = make([][]cableSample, norm.count)
	}

	for k := range norm.count {
		off := offsets[k]
		phase := strandPhases[k]
		var strandArc float64

		for si := range nSpans {
			p0 := norm.anchors[si]
			p1 := norm.anchors[si+1]
			// Compute span lateral axis in XZ for parallel strand offsets.
			dx, dz := p1[0]-p0[0], p1[2]-p0[2]
			hl := math.Sqrt(dx*dx + dz*dz)
			lat := [3]float64{1, 0, 0}
			if hl > 1e-9 {
				lat = [3]float64{-dz / hl, 0, dx / hl}
			}
			sp0 := [3]float64{p0[0] + lat[0]*off[0], p0[1] + off[1], p0[2] + lat[2]*off[0]}
			sp1 := [3]float64{p1[0] + lat[0]*off[0], p1[1] + off[1], p1[2] + lat[2]*off[0]}

			sp := solveCatenarySpan(sp0, sp1, norm.sag, norm.wind)
			samples := sampleCatenarySpan(sp, norm.segments, strandArc)
			strandArc = samples[len(samples)-1].arcLen
			spanStrandSamples[si][k] = samples

			switch norm.style {
			case CableStyleCable:
				mainB.addSweptCircle(samples, norm.radius, 12, phase, true)
				addCableAnchorClamps(&hwB, samples, norm.radius, phase)

			case CableStylePowerline:
				mainB.addSweptCircle(samples, norm.radius, 10, phase, true)
				addPowerlineInsulators(&hwB, samples, norm.radius, phase)

			case CableStyleChain:
				addChainSpan(&mainB, &hwB, samples, norm.radius, phase)

			case CableStyleRope:
				mainB.addSweptRope(samples, norm.radius, 18, phase, true)
				addRopeAnchorBindings(&hwB, samples, norm.radius, phase)

			case CableStylePipe:
				mainB.addSweptCircle(samples, norm.radius, 12, phase, true)
				addPipeFlanges(&hwB, samples, norm.radius, phase)

			case CableStyleBunting:
				stringR := norm.radius * 0.45
				mainB.addSweptCircle(samples, stringR, 8, phase, true)
				addBuntingFlags(&accentAB, &accentBB, &hwB, samples, sp.windDir, norm.radius, norm.wind, phase)
			}
		}

		if k == 0 {
			totalArcLen = strandArc
		}
	}

	// For bundled powerlines (count > 1), add mid-span spacer bars tying conductors together.
	if norm.style == CableStylePowerline && norm.count > 1 {
		for si := range nSpans {
			addPowerlineSpacers(&hwB, spanStrandSamples[si], norm.radius)
		}
	}

	if !spec.WindColors {
		mainB.col, hwB.col, accentAB.col, accentBB.col = nil, nil, nil, nil
	}
	slots := cableStyleSlots(norm.style, &mainB, &hwB, &accentAB, &accentBB)

	var (
		parts           []scenemodel.Part
		matNames        = make(map[uint32]string)
		usedMats        []string
		totalVerts      int
		totalTris       int
		hasTangents     = true
		hasVertexColors = true
		bounds          = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions:    sl.builder.pos,
			Normals:      sl.builder.nrm,
			UVs:          sl.builder.uv,
			Indices:      sl.builder.idx,
			LinearColors: sl.builder.col,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CableStats{}, fmt.Errorf("scene: cable %s %s tangents: %w", norm.style, sl.name, err)
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		if len(mesh.LinearColors) != len(mesh.Positions) {
			hasVertexColors = false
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
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			// A pennant is two sheets with nothing between their edges.
			DoubleSided: strings.HasPrefix(sl.name, "flag_"),
		}
		parts = append(parts, scenemodel.Part{
			Mesh:         mesh,
			MeshID:       nextID,
			MaterialID:   nextID,
			Material:     mat,
			VertexColors: mesh.LinearColors,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, CableStats{}, errors.New("scene: cable generator produced no geometry")
	}

	nodeName := "cable_" + norm.style
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CableStats{}, err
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

	stats := CableStats{
		Style:           norm.style,
		Anchors:         norm.anchors,
		Spans:           nSpans,
		Sag:             scenescatter.Round6(norm.sag),
		Radius:          scenescatter.Round6(norm.radius),
		Segments:        norm.segments,
		Count:           norm.count,
		Wind:            scenescatter.Round6(norm.wind),
		Seed:            norm.seed,
		ArcLength:       scenescatter.Round6(totalArcLen),
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Materials:       usedMats,
		Bounds:          bounds,
		HasTangents:     hasTangents,
		HasVertexColors: hasVertexColors,
	}
	return sc, stats, nil
}

type cableMaterialSlot struct {
	name      string
	builder   *cableMeshBuilder
	color     math3d.Vec4
	roughness float32
	metallic  float32
}

func cableStyleSlots(style string, mainB, hwB, accentAB, accentBB *cableMeshBuilder) []cableMaterialSlot {
	mustHex := func(h string) math3d.Vec4 {
		c, _ := scenescatter.ParseCurveColor(h)
		return c
	}
	switch style {
	case CableStylePowerline:
		return []cableMaterialSlot{
			{name: "cable", builder: mainB, color: mustHex("#383d44"), roughness: 0.48, metallic: 0.55},
			{name: "hardware", builder: hwB, color: mustHex("#c9d4db"), roughness: 0.24, metallic: 0.12},
		}
	case CableStyleChain:
		return []cableMaterialSlot{
			{name: "chain", builder: mainB, color: mustHex("#4a4e54"), roughness: 0.45, metallic: 0.88},
			{name: "hardware", builder: hwB, color: mustHex("#636972"), roughness: 0.40, metallic: 0.90},
		}
	case CableStyleRope:
		return []cableMaterialSlot{
			{name: "rope", builder: mainB, color: mustHex("#b5986c"), roughness: 0.90, metallic: 0.0},
			{name: "hardware", builder: hwB, color: mustHex("#4b3828"), roughness: 0.85, metallic: 0.0},
		}
	case CableStylePipe:
		return []cableMaterialSlot{
			{name: "pipe", builder: mainB, color: mustHex("#5a646e"), roughness: 0.42, metallic: 0.78},
			{name: "hardware", builder: hwB, color: mustHex("#3e464f"), roughness: 0.36, metallic: 0.85},
		}
	case CableStyleBunting:
		return []cableMaterialSlot{
			{name: "string", builder: mainB, color: mustHex("#d6cfc2"), roughness: 0.82, metallic: 0.0},
			{name: "hardware", builder: hwB, color: mustHex("#5a5f66"), roughness: 0.45, metallic: 0.80},
			{name: "flag_a", builder: accentAB, color: mustHex("#d93829"), roughness: 0.75, metallic: 0.0},
			{name: "flag_b", builder: accentBB, color: mustHex("#f2b705"), roughness: 0.75, metallic: 0.0},
		}
	default: // CableStyleCable
		return []cableMaterialSlot{
			{name: "cable", builder: mainB, color: mustHex("#2c3036"), roughness: 0.62, metallic: 0.05},
			{name: "hardware", builder: hwB, color: mustHex("#7e858e"), roughness: 0.38, metallic: 0.85},
		}
	}
}

// addCableAnchorClamps places bolted cylindrical clamp collars at both pinned anchors (R=0).
func addCableAnchorClamps(hwB *cableMeshBuilder, samples []cableSample, r, phase float64) {
	clampR := r * 1.65
	clampLen := max(r*3.2, 0.05)
	for _, idx := range []int{0, len(samples) - 1} {
		smp := samples[idx]
		vc := math3d.Vec4{X: 0, Y: float32(smp.u), Z: float32(phase), W: 1}
		hwB.addCollar(smp.pos, smp.frame, clampR, clampLen, 10, smp.arcLen, vc)
		// Mounting bracket tab above the collar.
		tabCenter := [3]float64{
			smp.pos[0] + smp.frame.Up[0]*(clampR*0.95),
			smp.pos[1] + smp.frame.Up[1]*(clampR*0.95),
			smp.pos[2] + smp.frame.Up[2]*(clampR*0.95),
		}
		hwB.AddOrientedBox(tabCenter, smp.frame.Right, smp.frame.Up, smp.frame.Tangent, clampR*1.1, clampR*0.9, clampLen*0.7, vc)
	}
}

// addPowerlineInsulators places stacked ribbed ceramic bell insulators at pinned anchors (R=0).
func addPowerlineInsulators(hwB *cableMeshBuilder, samples []cableSample, r, phase float64) {
	bellR := max(r*2.8, 0.055)
	stemR := max(r*1.5, 0.03)
	bellLen := max(r*1.1, 0.025)
	step := max(r*2.2, 0.05)
	for i, idx := range []int{0, len(samples) - 1} {
		smp := samples[idx]
		dirSign := 1.0
		if i == 1 {
			dirSign = -1.0
		}
		vc := math3d.Vec4{X: 0, Y: float32(smp.u), Z: float32(phase), W: 1}
		// Central ceramic core stem.
		coreCenter := [3]float64{
			smp.pos[0] + smp.frame.Tangent[0]*(dirSign*step*1.2),
			smp.pos[1] + smp.frame.Tangent[1]*(dirSign*step*1.2),
			smp.pos[2] + smp.frame.Tangent[2]*(dirSign*step*1.2),
		}
		hwB.addCollar(coreCenter, smp.frame, stemR, step*2.6, 10, smp.arcLen, vc)
		// 3 ribbed porcelain insulator discs.
		for disc := range 3 {
			d := dirSign * step * (0.4 + float64(disc)*0.8)
			c := [3]float64{
				smp.pos[0] + smp.frame.Tangent[0]*d,
				smp.pos[1] + smp.frame.Tangent[1]*d,
				smp.pos[2] + smp.frame.Tangent[2]*d,
			}
			hwB.addCollar(c, smp.frame, bellR, bellLen, 12, smp.arcLen, vc)
		}
	}
}

// addPowerlineSpacers places transverse bundle spacer bars tying parallel conductors together.
func addPowerlineSpacers(hwB *cableMeshBuilder, strandSamples [][]cableSample, r float64) {
	if len(strandSamples) < 2 || len(strandSamples[0]) < 2 {
		return
	}
	first := strandSamples[0]
	last := strandSamples[len(strandSamples)-1]
	spanLen := first[len(first)-1].arcLen - first[0].arcLen
	if spanLen < 1.0 {
		return
	}
	spacerCount := max(1, int(math.Floor(spanLen/2.8)))
	barThickness := max(r*1.4, 0.022)
	for i := 1; i <= spacerCount; i++ {
		frac := float64(i) / float64(spacerCount+1)
		targetArc := first[0].arcLen + frac*spanLen
		sA := interpolateSpanSample(first, targetArc)
		sB := interpolateSpanSample(last, last[0].arcLen+frac*(last[len(last)-1].arcLen-last[0].arcLen))
		diff := cVecSub(sB.pos, sA.pos)
		dist := scenescatter.SVecLen(diff)
		if dist < 1e-4 {
			continue
		}
		ax := scenescatter.CVecNormalize(diff)
		az := sA.frame.Tangent
		ay := scenescatter.CVecNormalize(scenescatter.SVecCross(az, ax))
		mid := [3]float64{
			0.5 * (sA.pos[0] + sB.pos[0]),
			0.5 * (sA.pos[1] + sB.pos[1]),
			0.5 * (sA.pos[2] + sB.pos[2]),
		}
		vc := math3d.Vec4{X: float32(sA.sway), Y: float32(sA.u), Z: 0, W: 1}
		hwB.AddOrientedBox(mid, ax, ay, az, dist+barThickness*1.5, barThickness, barThickness, vc)
	}
}

// addChainSpan populates a catenary span with alternating 90-degree interlocking
// stadium-torus chain links plus pinned anchor shackles.
func addChainSpan(mainB, hwB *cableMeshBuilder, samples []cableSample, r, phase float64) {
	startArc := samples[0].arcLen
	endArc := samples[len(samples)-1].arcLen
	spanLen := endArc - startArc
	if spanLen <= 1e-6 {
		return
	}

	wireR := r
	halfW := 1.8 * wireR
	straight := 2.4 * wireR
	pitch := straight + 2.0*halfW - 2.2*wireR // 3.8 * wireR: clean interlocking pitch
	if pitch < wireR*2.5 {
		pitch = wireR * 2.5
	}

	nLinks := max(2, int(math.Round(spanLen/pitch)))
	actualPitch := spanLen / float64(nLinks)
	for i := range nLinks {
		s := startArc + (float64(i)+0.5)*actualPitch
		smp := interpolateSpanSample(samples, s)
		roll := 0.0
		if i%2 == 1 {
			roll = 0.5 * math.Pi
		}
		mainB.addChainLink(smp, wireR, straight, halfW, roll, phase)
	}

	// Pinned anchor shackle collars at both endpoints (R=0).
	for _, idx := range []int{0, len(samples) - 1} {
		smp := samples[idx]
		vc := math3d.Vec4{X: 0, Y: float32(smp.u), Z: float32(phase), W: 1}
		hwB.addCollar(smp.pos, smp.frame, wireR*2.0, wireR*2.6, 10, smp.arcLen, vc)
	}
}

// addRopeAnchorBindings places whipped binding collars at pinned rope anchors (R=0).
func addRopeAnchorBindings(hwB *cableMeshBuilder, samples []cableSample, r, phase float64) {
	bindR := r * 1.32
	bindLen := max(r*4.0, 0.06)
	for _, idx := range []int{0, len(samples) - 1} {
		smp := samples[idx]
		vc := math3d.Vec4{X: 0, Y: float32(smp.u), Z: float32(phase), W: 1}
		hwB.addCollar(smp.pos, smp.frame, bindR, bindLen, 12, smp.arcLen, vc)
	}
}

// addPipeFlanges places raised industrial flanged collar rings at anchors (R=0)
// and regularly along the pipe span (R=sway).
func addPipeFlanges(hwB *cableMeshBuilder, samples []cableSample, r, phase float64) {
	flangeR := r * 1.55
	flangeLen := max(r*1.8, 0.04)
	neckR := r * 1.24
	neckLen := flangeLen * 1.9

	startArc := samples[0].arcLen
	endArc := samples[len(samples)-1].arcLen
	spanLen := endArc - startArc

	emitFlange := func(smp cableSample, sway float64) {
		vc := math3d.Vec4{X: float32(sway), Y: float32(smp.u), Z: float32(phase), W: 1}
		hwB.addCollar(smp.pos, smp.frame, neckR, neckLen, 12, smp.arcLen, vc)
		hwB.addCollar(smp.pos, smp.frame, flangeR, flangeLen, 12, smp.arcLen, vc)
	}

	// Pinned anchor flanges (R=0).
	emitFlange(samples[0], 0)
	emitFlange(samples[len(samples)-1], 0)

	// Intermediate pipe joint flanges along span.
	jointCount := max(1, int(math.Floor(spanLen/1.8)))
	for i := 1; i <= jointCount; i++ {
		frac := float64(i) / float64(jointCount+1)
		smp := interpolateSpanSample(samples, startArc+frac*spanLen)
		emitFlange(smp, smp.sway)
	}
}

// addBuntingFlags hangs alternating festival/hazard triangular pennant flags
// along the catenary string plus pinned tie clips at anchors (R=0).
func addBuntingFlags(accentAB, accentBB, hwB *cableMeshBuilder, samples []cableSample, windDir [3]float64, r, wind, phase float64) {
	startArc := samples[0].arcLen
	endArc := samples[len(samples)-1].arcLen
	spanLen := endArc - startArc
	if spanLen <= 1e-4 {
		return
	}

	// Pinned anchor tie clips (R=0).
	for _, idx := range []int{0, len(samples) - 1} {
		smp := samples[idx]
		vc := math3d.Vec4{X: 0, Y: float32(smp.u), Z: float32(phase), W: 1}
		hwB.addCollar(smp.pos, smp.frame, r*1.2, max(r*2.4, 0.03), 8, smp.arcLen, vc)
	}

	flagW := scenescatter.ClampFloat(r*8.0, 0.14, 0.36)
	flagH := flagW * 1.35
	gap := flagW * 0.25
	step := flagW + gap
	margin := min(spanLen*0.06, flagW*0.5)
	usable := spanLen - 2*margin
	if usable < flagW*0.5 {
		return
	}

	nFlags := max(1, int(math.Floor(usable/step)))
	actualStep := usable / float64(nFlags)
	halfW := min(flagW*0.5, actualStep*0.44)

	for i := range nFlags {
		sc := startArc + margin + (float64(i)+0.5)*actualStep
		sL := interpolateSpanSample(samples, sc-halfW)
		sC := interpolateSpanSample(samples, sc)
		sR := interpolateSpanSample(samples, sc+halfW)

		hangDir := scenescatter.CVecNormalize([3]float64{
			windDir[0] * wind * 0.25 * sC.sway,
			-1.0,
			windDir[2] * wind * 0.25 * sC.sway,
		})
		tip := [3]float64{
			sC.pos[0] + hangDir[0]*flagH,
			sC.pos[1] + hangDir[1]*flagH,
			sC.pos[2] + hangDir[2]*flagH,
		}
		target := accentAB
		if i%2 == 1 {
			target = accentBB
		}
		target.addPennantFlag(sL.pos, sR.pos, tip, sC.sway, sC.u, phase)
	}
}
