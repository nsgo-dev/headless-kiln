package scenewaterbody

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural perimeter fence, wall and railing styles for BuildFence.
const (
	FenceStyleStoneWall    = "stone-wall"
	FenceStyleWoodenFence  = "wooden-fence"
	FenceStyleIronRailing  = "iron-railing"
	FenceStyleChainlink    = "chainlink"
	FenceStylePalisade     = "palisade"
	FenceStyleSciFiBarrier = "scifi-barrier"
	FenceStyleHedge        = "hedge"
)

// Default dimensions, gate parameters, and seed for procedural fences.
const (
	DefaultFenceStyle      = FenceStyleWoodenFence
	DefaultFenceHeight     = 1.8
	DefaultFenceSegmentLen = 2.0
	DefaultFenceThickness  = 0.25
	DefaultFenceGateWidth  = 2.0
	DefaultFenceSeed       = int64(1)

	fenceEmissiveRoughness = 0.15
	fenceEmissiveStrength  = 2.5
)

// FenceStyles returns all 7 supported perimeter fence/wall styles in canonical order.
func FenceStyles() []string {
	return []string{
		FenceStyleStoneWall,
		FenceStyleWoodenFence,
		FenceStyleIronRailing,
		FenceStyleChainlink,
		FenceStylePalisade,
		FenceStyleSciFiBarrier,
		FenceStyleHedge,
	}
}

// ParseFencePointsFlag parses semicolon-separated 2D "x,z" or 3D "x,y,z" polyline points.
func ParseFencePointsFlag(s string) ([][3]float64, error) {
	return ParseRoadPointsFlag(s)
}

// ParseFenceRectFlag parses a "W,D" rectangle specification in metres.
func ParseFenceRectFlag(s string) (width, depth float64, err error) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("expected W,D (e.g. 10,8), got %q", s)
	}
	w, errW := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	d, errD := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if errW != nil || errD != nil || !sceneprop.IsPositiveFinite(w) || !sceneprop.IsPositiveFinite(d) {
		return 0, 0, fmt.Errorf("width and depth must be positive finite numbers, got %q", s)
	}
	return w, d, nil
}

// FenceRectPoints returns 4 perimeter corner points centered at the origin on Y=0.
func FenceRectPoints(width, depth float64) [][3]float64 {
	hw, hd := width*0.5, depth*0.5
	return [][3]float64{
		{-hw, 0, -hd},
		{hw, 0, -hd},
		{hw, 0, hd},
		{-hw, 0, hd},
	}
}

// FenceCirclePoints returns evenly spaced perimeter points on a circle of radius R at Y=0.
func FenceCirclePoints(radius, segmentLen float64) [][3]float64 {
	if segmentLen <= 0 {
		segmentLen = DefaultFenceSegmentLen
	}
	circ := 2.0 * math.Pi * radius
	n := int(math.Round(circ / segmentLen))
	if n < 8 {
		n = 8
	}
	if n > 96 {
		n = 96
	}
	pts := make([][3]float64, n)
	for i := range n {
		a := 2.0 * math.Pi * float64(i) / float64(n)
		pts[i] = [3]float64{radius * math.Cos(a), 0, radius * math.Sin(a)}
	}
	return pts
}

// FenceSpec configures procedural perimeter fence, wall and railing generation.
type FenceSpec struct {
	Style      string       `json:"style"`
	Points     [][3]float64 `json:"points,omitempty"`
	Closed     bool         `json:"closed,omitempty"`
	Height     float64      `json:"height,omitempty"`
	SegmentLen float64      `json:"segmentLen,omitempty"`
	Thickness  float64      `json:"thickness,omitempty"`
	GateAt     *float64     `json:"gateAt,omitempty"`
	GateWidth  float64      `json:"gateWidth,omitempty"`
	Damage     float64      `json:"damage,omitempty"`
	Seed       int64        `json:"seed,omitempty"`
}

// FenceStats summarizes a generated procedural fence or perimeter wall.
type FenceStats struct {
	Style       string         `json:"style"`
	Closed      bool           `json:"closed"`
	Height      float64        `json:"height"`
	SegmentLen  float64        `json:"segmentLen"`
	Thickness   float64        `json:"thickness"`
	Perimeter   float64        `json:"perimeter"`
	CornerPosts int            `json:"cornerPosts"`
	HasGate     bool           `json:"hasGate"`
	GateAt      float64        `json:"gateAt,omitempty"`
	GateWidth   float64        `json:"gateWidth,omitempty"`
	Damage      float64        `json:"damage,omitempty"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type fenceEdge struct {
	p0, p1   [3]float64
	tanH     [3]float64 // horizontal unit tangent
	normH    [3]float64 // horizontal unit side normal (tanH x up)
	length3D float64
	s0, s1   float64 // cumulative arc length
}

type fenceVertex struct {
	pos        [3]float64
	miterTan   [3]float64
	miterNorm  [3]float64
	miterScale float64
	arcS       float64
}

type fenceSubSpan struct {
	edgeIdx  int
	s0, s1   float64
	p0, p1   [3]float64
	tanH     [3]float64
	normH    [3]float64
	startNrm [3]float64 // mitered or edge normal at p0
	endNrm   [3]float64 // mitered or edge normal at p1
	length3D float64
}

type fenceGatePost struct {
	pos   [3]float64
	tanH  [3]float64
	normH [3]float64
	side  float64 // -1 for start side of gate, +1 for end side
}

type resolvedFenceSpec struct {
	style      string
	points     [][3]float64
	closed     bool
	height     float64
	segmentLen float64
	thickness  float64
	hasGate    bool
	gateAt     float64
	gateWidth  float64
	damage     float64
	seed       int64
}

func resolveFenceSpec(spec FenceSpec) (resolvedFenceSpec, error) {
	style := strings.ToLower(strings.TrimSpace(spec.Style))
	if style == "" {
		style = DefaultFenceStyle
	}
	valid := false
	for _, s := range FenceStyles() {
		if style == s {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedFenceSpec{}, fmt.Errorf("scene: unsupported fence style %q (want one of: %s)", spec.Style, strings.Join(FenceStyles(), ", "))
	}

	height := spec.Height
	if height == 0 {
		height = DefaultFenceHeight
	}
	if !sceneprop.IsPositiveFinite(height) || height < 0.3 {
		return resolvedFenceSpec{}, fmt.Errorf("scene: fence height must be >= 0.3m, got %v", spec.Height)
	}

	segLen := spec.SegmentLen
	if segLen == 0 {
		segLen = DefaultFenceSegmentLen
	}
	if !sceneprop.IsPositiveFinite(segLen) || segLen < 0.4 {
		return resolvedFenceSpec{}, fmt.Errorf("scene: fence segment-len must be >= 0.4m, got %v", spec.SegmentLen)
	}

	thickness := spec.Thickness
	if thickness == 0 {
		thickness = DefaultFenceThickness
	}
	if !sceneprop.IsPositiveFinite(thickness) || thickness < 0.04 {
		return resolvedFenceSpec{}, fmt.Errorf("scene: fence thickness must be >= 0.04m, got %v", spec.Thickness)
	}

	damage := spec.Damage
	if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
		return resolvedFenceSpec{}, fmt.Errorf("scene: fence damage must be in [0, 1], got %v", spec.Damage)
	}

	// Clean and validate path points.
	rawPts := spec.Points
	pts := make([][3]float64, 0, len(rawPts))
	for i, p := range rawPts {
		for c := range 3 {
			if math.IsNaN(p[c]) || math.IsInf(p[c], 0) {
				return resolvedFenceSpec{}, fmt.Errorf("scene: fence point %d has non-finite coordinate", i)
			}
		}
		if len(pts) > 0 && fenceDist3(pts[len(pts)-1], p) < 1e-6 {
			continue
		}
		pts = append(pts, p)
	}
	if spec.Closed && len(pts) > 1 && fenceDist3(pts[0], pts[len(pts)-1]) < 1e-6 {
		pts = pts[:len(pts)-1]
	}
	minPts := 2
	if spec.Closed {
		minPts = 3
	}
	if len(pts) < minPts {
		return resolvedFenceSpec{}, fmt.Errorf("scene: fence path needs at least %d distinct points (closed=%v), got %d", minPts, spec.Closed, len(pts))
	}

	var hasGate bool
	var gateAt, gateWidth float64
	if spec.GateAt != nil {
		gateAt = *spec.GateAt
		if math.IsNaN(gateAt) || math.IsInf(gateAt, 0) || gateAt < 0 || gateAt > 1 {
			return resolvedFenceSpec{}, fmt.Errorf("scene: fence gate-at must be in [0, 1], got %v", gateAt)
		}
		gateWidth = spec.GateWidth
		if gateWidth == 0 {
			gateWidth = DefaultFenceGateWidth
		}
		if !sceneprop.IsPositiveFinite(gateWidth) || gateWidth < 0.4 {
			return resolvedFenceSpec{}, fmt.Errorf("scene: fence gate-width must be >= 0.4m, got %v", spec.GateWidth)
		}
		hasGate = true
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultFenceSeed
	}

	return resolvedFenceSpec{
		style:      style,
		points:     pts,
		closed:     spec.Closed,
		height:     height,
		segmentLen: segLen,
		thickness:  thickness,
		hasGate:    hasGate,
		gateAt:     gateAt,
		gateWidth:  gateWidth,
		damage:     damage,
		seed:       seed,
	}, nil
}

func fenceDist3(a, b [3]float64) float64 {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func fenceLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func buildFencePath(norm resolvedFenceSpec) (edges []fenceEdge, verts []fenceVertex, perimeter float64, err error) {
	n := len(norm.points)
	edgeCount := n - 1
	if norm.closed {
		edgeCount = n
	}
	edges = make([]fenceEdge, edgeCount)
	s := 0.0
	for i := range edgeCount {
		p0 := norm.points[i]
		p1 := norm.points[(i+1)%n]
		d := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		if l < 1e-6 {
			return nil, nil, 0, fmt.Errorf("scene: degenerate zero-length fence edge at index %d", i)
		}
		horiz := math.Hypot(d[0], d[2])
		var tanH [3]float64
		if horiz > 1e-6 {
			tanH = [3]float64{d[0] / horiz, 0, d[2] / horiz}
		} else {
			tanH = [3]float64{1, 0, 0}
		}
		// Right-handed basis: ax = tanH, ay = (0,1,0), az = ax x ay = (-tz, 0, tx).
		normH := [3]float64{-tanH[2], 0, tanH[0]}
		edges[i] = fenceEdge{
			p0:       p0,
			p1:       p1,
			tanH:     tanH,
			normH:    normH,
			length3D: l,
			s0:       s,
			s1:       s + l,
		}
		s += l
	}
	perimeter = s

	verts = make([]fenceVertex, n)
	for i := range n {
		var hasIn, hasOut bool
		var inE, outE fenceEdge
		if i > 0 {
			hasIn = true
			inE = edges[i-1]
		} else if norm.closed {
			hasIn = true
			inE = edges[edgeCount-1]
		}
		if i < edgeCount {
			hasOut = true
			outE = edges[i]
		}

		var mTan, mNorm [3]float64
		mScale := 1.0
		switch {
		case hasIn && hasOut:
			sumN := [3]float64{inE.normH[0] + outE.normH[0], 0, inE.normH[2] + outE.normH[2]}
			lN := math.Hypot(sumN[0], sumN[2])
			if lN > 1e-6 {
				mNorm = [3]float64{sumN[0] / lN, 0, sumN[2] / lN}
				mTan = [3]float64{mNorm[2], 0, -mNorm[0]}
				cosHalf := scenescatter.CVecDot(inE.normH, mNorm)
				if cosHalf < 0.55 {
					cosHalf = 0.55
				}
				mScale = 1.0 / cosHalf
			} else {
				mNorm = outE.normH
				mTan = outE.tanH
			}
		case hasOut:
			mNorm = outE.normH
			mTan = outE.tanH
		default:
			mNorm = inE.normH
			mTan = inE.tanH
		}

		arcS := 0.0
		if i > 0 {
			arcS = edges[i-1].s1
		}
		verts[i] = fenceVertex{
			pos:        norm.points[i],
			miterTan:   mTan,
			miterNorm:  mNorm,
			miterScale: mScale,
			arcS:       arcS,
		}
	}
	return edges, verts, perimeter, nil
}

// sampleFencePath returns position, tanH, normH at arc-length s along the path.
func sampleFencePath(edges []fenceEdge, perimeter float64, closed bool, s float64) (pos, tanH, normH [3]float64) {
	if closed {
		s = math.Mod(s, perimeter)
		if s < 0 {
			s += perimeter
		}
	} else {
		s = scenescatter.ClampFloat(s, 0, perimeter)
	}
	for i := range edges {
		e := edges[i]
		if s <= e.s1+1e-9 || i == len(edges)-1 {
			t := 0.0
			if e.length3D > 1e-9 {
				t = scenescatter.ClampFloat((s-e.s0)/e.length3D, 0, 1)
			}
			return fenceLerp3(e.p0, e.p1, t), e.tanH, e.normH
		}
	}
	last := edges[len(edges)-1]
	return last.p1, last.tanH, last.normH
}

func subtractIntervals(a, b float64, holes [][2]float64) [][2]float64 {
	segs := [][2]float64{{a, b}}
	for _, h := range holes {
		var next [][2]float64
		for _, sg := range segs {
			if h[1] <= sg[0]+1e-6 || h[0] >= sg[1]-1e-6 {
				next = append(next, sg)
				continue
			}
			if h[0] > sg[0]+1e-6 {
				next = append(next, [2]float64{sg[0], h[0]})
			}
			if h[1] < sg[1]-1e-6 {
				next = append(next, [2]float64{h[1], sg[1]})
			}
		}
		segs = next
	}
	return segs
}

func pointInHoles(s float64, holes [][2]float64, pad float64) bool {
	for _, h := range holes {
		if s >= h[0]-pad && s <= h[1]+pad {
			return true
		}
	}
	return false
}

// computeGateLayout calculates gate exclusion intervals, trimmed fence sub-spans,
// active corner vertices, and flanking gateposts shifted outward so the clear opening
// between gatepost inner faces is at least gateWidth.
func computeGateLayout(edges []fenceEdge, verts []fenceVertex, perimeter float64, norm resolvedFenceSpec, gatePostHalfW float64) (
	spans []fenceSubSpan, activeVerts []fenceVertex, gatePosts []fenceGatePost, err error,
) {
	var holes [][2]float64
	if norm.hasGate {
		if norm.gateWidth >= perimeter*0.85 {
			return nil, nil, nil, fmt.Errorf("scene: gate-width (%.2fm) is too wide for perimeter (%.2fm)", norm.gateWidth, perimeter)
		}
		centerS := norm.gateAt * perimeter
		hw := norm.gateWidth * 0.5
		if !norm.closed {
			a := centerS - hw
			b := centerS + hw
			if a < 0 {
				a = 0
				b = norm.gateWidth
			} else if b > perimeter {
				b = perimeter
				a = perimeter - norm.gateWidth
			}
			holes = [][2]float64{{a, b}}
			if a > 1e-4 {
				sPost := max(0, a-gatePostHalfW)
				pos, tanH, normH := sampleFencePath(edges, perimeter, false, sPost)
				gatePosts = append(gatePosts, fenceGatePost{pos: pos, tanH: tanH, normH: normH, side: -1})
			}
			if b < perimeter-1e-4 {
				sPost := min(perimeter, b+gatePostHalfW)
				pos, tanH, normH := sampleFencePath(edges, perimeter, false, sPost)
				gatePosts = append(gatePosts, fenceGatePost{pos: pos, tanH: tanH, normH: normH, side: 1})
			}
		} else {
			a := centerS - hw
			b := centerS + hw
			if a < 0 {
				holes = [][2]float64{{0, b}, {a + perimeter, perimeter}}
			} else if b > perimeter {
				holes = [][2]float64{{a, perimeter}, {0, b - perimeter}}
			} else {
				holes = [][2]float64{{a, b}}
			}
			posA, tanA, normA := sampleFencePath(edges, perimeter, true, a-gatePostHalfW)
			gatePosts = append(gatePosts, fenceGatePost{pos: posA, tanH: tanA, normH: normA, side: -1})
			posB, tanB, normB := sampleFencePath(edges, perimeter, true, b+gatePostHalfW)
			gatePosts = append(gatePosts, fenceGatePost{pos: posB, tanH: tanB, normH: normB, side: 1})
		}
	}

	// Filter vertices outside the gate opening.
	for _, v := range verts {
		if norm.hasGate && pointInHoles(v.arcS, holes, gatePostHalfW*0.9) {
			continue
		}
		activeVerts = append(activeVerts, v)
	}

	// Trim edges against gate holes.
	nVerts := len(verts)
	for i, e := range edges {
		sub := subtractIntervals(e.s0, e.s1, holes)
		for _, sg := range sub {
			if sg[1]-sg[0] < 0.05 {
				continue
			}
			t0 := (sg[0] - e.s0) / e.length3D
			t1 := (sg[1] - e.s0) / e.length3D
			p0 := fenceLerp3(e.p0, e.p1, t0)
			p1 := fenceLerp3(e.p0, e.p1, t1)

			// Use mitered normals at original path vertices, edge normal at gate cuts.
			startNrm := e.normH
			if t0 < 1e-4 {
				v0 := verts[i]
				startNrm = sceneprop.PVecScale(v0.miterNorm, v0.miterScale)
			}
			endNrm := e.normH
			if t1 > 1.0-1e-4 {
				v1 := verts[(i+1)%nVerts]
				endNrm = sceneprop.PVecScale(v1.miterNorm, v1.miterScale)
			}

			spans = append(spans, fenceSubSpan{
				edgeIdx:  i,
				s0:       sg[0],
				s1:       sg[1],
				p0:       p0,
				p1:       p1,
				tanH:     e.tanH,
				normH:    e.normH,
				startNrm: startNrm,
				endNrm:   endNrm,
				length3D: sg[1] - sg[0],
			})
		}
	}
	return spans, activeVerts, gatePosts, nil
}

// fenceMeshBuilder extends bridgeMeshBuilder with swept profiles, pointed pickets,
// pyramid caps, and sharpened conical stakes.
type fenceMeshBuilder struct {
	sceneobject.BridgeMeshBuilder
}

// addPyramidCap emits a 4-sided pyramidal cap resting on baseCenter with local axes (ax, ay, az),
// base footprint (sx, sz), and apex height h along ay.
func (b *fenceMeshBuilder) addPyramidCap(baseCenter, ax, ay, az [3]float64, sx, sz, h float64) {
	if sx <= 1e-9 || sz <= 1e-9 || h <= 1e-9 {
		return
	}
	hx := sceneprop.PVecScale(ax, sx*0.5)
	hz := sceneprop.PVecScale(az, sz*0.5)
	apex := sceneprop.PVecAdd(baseCenter, sceneprop.PVecScale(ay, h))
	pt := func(ix, iz float64) [3]float64 {
		return [3]float64{
			baseCenter[0] + ix*hx[0] + iz*hz[0],
			baseCenter[1] + ix*hx[1] + iz*hz[1],
			baseCenter[2] + ix*hx[2] + iz*hz[2],
		}
	}
	c00 := pt(-1, -1)
	c10 := pt(1, -1)
	c11 := pt(1, 1)
	c01 := pt(-1, 1)

	triN := func(a, bb, c [3]float64) [3]float64 {
		e1 := [3]float64{bb[0] - a[0], bb[1] - a[1], bb[2] - a[2]}
		e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}
	b.AddTri(c01, c11, apex, triN(c01, c11, apex))
	b.AddTri(c11, c10, apex, triN(c11, c10, apex))
	b.AddTri(c10, c00, apex, triN(c10, c00, apex))
	b.AddTri(c00, c01, apex, triN(c00, c01, apex))
	b.AddQuad(c00, c10, c11, c01, sceneprop.PVecScale(ay, -1))
}

// addConeTip emits a closed cone resting at baseCenter, rising along ay by height h, with radius r.
func (b *fenceMeshBuilder) addConeTip(baseCenter, ax, ay, az [3]float64, r, h float64, segs int) {
	if r <= 1e-9 || h <= 1e-9 || segs < 3 {
		return
	}
	apex := sceneprop.PVecAdd(baseCenter, sceneprop.PVecScale(ay, h))
	negY := sceneprop.PVecScale(ay, -1)
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		p0 := sceneprop.PVecAdd(baseCenter, sceneprop.PVecAdd(sceneprop.PVecScale(ax, r*math.Cos(a0)), sceneprop.PVecScale(az, r*math.Sin(a0))))
		p1 := sceneprop.PVecAdd(baseCenter, sceneprop.PVecAdd(sceneprop.PVecScale(ax, r*math.Cos(a1)), sceneprop.PVecScale(az, r*math.Sin(a1))))
		e1 := [3]float64{p0[0] - apex[0], p0[1] - apex[1], p0[2] - apex[2]}
		e2 := [3]float64{p1[0] - apex[0], p1[1] - apex[1], p1[2] - apex[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e2, e1))
		b.AddTri(apex, p1, p0, n)
		b.AddTri(baseCenter, p0, p1, negY)
	}
}

// addPointedPicket emits a vertical wooden picket centered at baseCenter (bottom),
// with width w along ax, total height h along ay, thickness t along az, and pointed tip height tipH.
func (b *fenceMeshBuilder) addPointedPicket(baseCenter, ax, ay, az [3]float64, w, h, t, tipH float64) {
	if w <= 1e-9 || h <= 1e-9 || t <= 1e-9 {
		return
	}
	if tipH > h*0.4 {
		tipH = h * 0.4
	}
	bodyH := h - tipH
	bodyCenter := sceneprop.PVecAdd(baseCenter, sceneprop.PVecScale(ay, bodyH*0.5))
	b.AddOrientedBox(bodyCenter, ax, ay, az, w, bodyH, t)
	if tipH <= 1e-5 {
		return
	}
	// Triangular prism top tip extruded along az.
	shoulder := sceneprop.PVecAdd(baseCenter, sceneprop.PVecScale(ay, bodyH))
	hx := sceneprop.PVecScale(ax, w*0.5)
	hz := sceneprop.PVecScale(az, t*0.5)
	hy := sceneprop.PVecScale(ay, tipH)

	lF := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(sceneprop.PVecScale(hx, -1), hz))
	rF := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(hx, hz))
	tF := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(hy, hz))

	lB := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(sceneprop.PVecScale(hx, -1), sceneprop.PVecScale(hz, -1)))
	rB := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(hx, sceneprop.PVecScale(hz, -1)))
	tB := sceneprop.PVecAdd(shoulder, sceneprop.PVecAdd(hy, sceneprop.PVecScale(hz, -1)))

	b.AddTri(lF, rF, tF, az)
	b.AddTri(rB, lB, tB, sceneprop.PVecScale(az, -1))
	nLeft := scenescatter.CVecNormalize(sceneprop.PVecAdd(sceneprop.PVecScale(ax, -tipH), sceneprop.PVecScale(ay, w*0.5)))
	nRight := scenescatter.CVecNormalize(sceneprop.PVecAdd(sceneprop.PVecScale(ax, tipH), sceneprop.PVecScale(ay, w*0.5)))
	b.AddQuad(lB, lF, tF, tB, nLeft)
	b.AddQuad(rF, rB, tB, tF, nRight)
}

// addSweptProfile extrudes a closed 2D cross-section profile (sideOffset, height) from p0 to p1
// using horizontal side vectors norm0 at p0 and norm1 at p1 (which may be miter-scaled).
func (b *fenceMeshBuilder) addSweptProfile(p0, p1, norm0, norm1 [3]float64, profile [][2]float64, capEnds bool) {
	m := len(profile)
	if m < 3 {
		return
	}
	up := [3]float64{0, 1, 0}
	pt := func(base, nrm [3]float64, uv [2]float64) [3]float64 {
		return [3]float64{
			base[0] + uv[0]*nrm[0],
			base[1] + uv[1],
			base[2] + uv[0]*nrm[2],
		}
	}
	for i := range m {
		c0 := profile[i]
		c1 := profile[(i+1)%m]
		q00 := pt(p0, norm0, c0)
		q10 := pt(p1, norm1, c0)
		q11 := pt(p1, norm1, c1)
		q01 := pt(p0, norm0, c1)

		ePath := [3]float64{q10[0] - q00[0], q10[1] - q00[1], q10[2] - q00[2]}
		eProf := [3]float64{q01[0] - q00[0], q01[1] - q00[1], q01[2] - q00[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(ePath, eProf))
		if scenescatter.CVecDot(n, n) > 1e-12 {
			b.AddQuad(q00, q10, q11, q01, n)
		}
	}
	if capEnds {
		// Fan triangulation from profile centroid for both end caps.
		var cz, cy float64
		for _, c := range profile {
			cz += c[0]
			cy += c[1]
		}
		cz /= float64(m)
		cy /= float64(m)
		axis := scenescatter.CVecNormalize([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
		negAxis := sceneprop.PVecScale(axis, -1)
		ctr0 := pt(p0, norm0, [2]float64{cz, cy})
		ctr1 := pt(p1, norm1, [2]float64{cz, cy})
		for i := range m {
			c0 := profile[i]
			c1 := profile[(i+1)%m]
			b.AddTri(ctr0, pt(p0, norm0, c1), pt(p0, norm0, c0), negAxis)
			b.AddTri(ctr1, pt(p1, norm1, c0), pt(p1, norm1, c1), axis)
		}
	}
	_ = up
}

type fenceBuilders struct {
	stone     fenceMeshBuilder
	stoneTrim fenceMeshBuilder
	wood      fenceMeshBuilder
	metal     fenceMeshBuilder
	wire      fenceMeshBuilder
	rope      fenceMeshBuilder
	concrete  fenceMeshBuilder
	foliage   fenceMeshBuilder
	emissive  fenceMeshBuilder
}

// tiltAxes tilts the local frame (ax, ay, az) slightly for weathering/damage variation.
func tiltAxes(ax, ay, az [3]float64, pitchRad, rollRad float64) (rax, ray, raz [3]float64) {
	if math.Abs(pitchRad) < 1e-6 && math.Abs(rollRad) < 1e-6 {
		return ax, ay, az
	}
	// Tilt ay slightly toward ax (pitch) and az (roll), then re-orthonormalize.
	ty := scenescatter.CVecNormalize(sceneprop.PVecAdd(ay, sceneprop.PVecAdd(sceneprop.PVecScale(ax, math.Sin(pitchRad)), sceneprop.PVecScale(az, math.Sin(rollRad)))))
	tz := scenescatter.CVecNormalize(scenescatter.SVecCross(ax, ty))
	tx := scenescatter.CVecNormalize(scenescatter.SVecCross(ty, tz))
	return tx, ty, tz
}

// fenceGatePostHalfWidth returns the outward shift half-width for flanking gateposts
// so their inner faces (including plinth/cap overhang) stay outside the clear gate opening.
func fenceGatePostHalfWidth(style string, thickness float64) float64 {
	base := scenescatter.ClampFloat(thickness*0.85, 0.14, 0.40)
	switch style {
	case FenceStyleHedge:
		hedgeW := max(0.36, thickness*2.0)
		return max(base, (hedgeW*1.15+0.08)*0.5)
	case FenceStyleStoneWall:
		wallT := max(0.20, thickness)
		return max(base, (wallT*1.55*1.25+0.08)*0.5)
	case FenceStyleIronRailing:
		plinthT := max(0.18, thickness)
		return max(base, (plinthT*1.45*1.25+0.08)*0.5)
	case FenceStyleSciFiBarrier:
		baseHalf := max(0.22, thickness*0.95)
		return max(base, (baseHalf*1.45*1.25+0.06)*0.5)
	default:
		return base
	}
}

// BuildFence generates a deterministic procedural perimeter fence, wall, or railing
// along a 2D/3D polyline or closed loop, with auto-mitered corner posts, optional gate
// opening with heavy flanking gateposts, weathering/damage variation, world-scale UVs,
// unit normals, glTF tangents, and distinct PBR materials per part.
func BuildFence(spec FenceSpec) (*sceneclothedit1.Scene, FenceStats, error) {
	norm, err := resolveFenceSpec(spec)
	if err != nil {
		return nil, FenceStats{}, err
	}

	edges, verts, perimeter, err := buildFencePath(norm)
	if err != nil {
		return nil, FenceStats{}, err
	}

	// Gatepost half-width used to shift flanking gateposts outward from the clear opening.
	gatePostHalfW := fenceGatePostHalfWidth(norm.style, norm.thickness)
	spans, activeVerts, gatePosts, err := computeGateLayout(edges, verts, perimeter, norm, gatePostHalfW)
	if err != nil {
		return nil, FenceStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var fb fenceBuilders

	switch norm.style {
	case FenceStyleStoneWall:
		buildFenceStoneWall(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStyleWoodenFence:
		buildFenceWooden(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStyleIronRailing:
		buildFenceIronRailing(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStyleChainlink:
		buildFenceChainlink(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStylePalisade:
		buildFencePalisade(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStyleSciFiBarrier:
		buildFenceSciFiBarrier(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	case FenceStyleHedge:
		buildFenceHedge(&fb, norm, spans, activeVerts, gatePosts, gatePostHalfW, rng)
	}

	type slotSpec struct {
		name      string
		builder   *fenceMeshBuilder
		hexColor  string
		roughness float32
		metallic  float32
		emissive  bool
	}
	slots := []slotSpec{
		{name: "stone", builder: &fb.stone, hexColor: "#8c877d", roughness: 0.90, metallic: 0.0},
		{name: "stone_trim", builder: &fb.stoneTrim, hexColor: "#aba599", roughness: 0.82, metallic: 0.0},
		{name: "wood", builder: &fb.wood, hexColor: "#855832", roughness: 0.80, metallic: 0.0},
		{name: "metal", builder: &fb.metal, hexColor: "#3a4047", roughness: 0.36, metallic: 0.86},
		{name: "wire", builder: &fb.wire, hexColor: "#7c858e", roughness: 0.32, metallic: 0.90},
		{name: "rope", builder: &fb.rope, hexColor: "#a88f62", roughness: 0.92, metallic: 0.0},
		{name: "concrete", builder: &fb.concrete, hexColor: "#787e85", roughness: 0.84, metallic: 0.05},
		{name: "foliage", builder: &fb.foliage, hexColor: "#355e2b", roughness: 0.86, metallic: 0.0},
		{name: "emissive", builder: &fb.emissive, hexColor: "#ff9d1c", roughness: fenceEmissiveRoughness, metallic: 0.0, emissive: true},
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
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		col, err := scenescatter.ParseCurveColor(sl.hexColor)
		if err != nil {
			return nil, FenceStats{}, fmt.Errorf("scene: fence %s color: %w", sl.name, err)
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, FenceStats{}, fmt.Errorf("scene: fence %s %s tangents: %w", norm.style, sl.name, err)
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
			Name:      sl.name,
			BaseColor: col,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
		}
		if sl.emissive {
			mat.Emissive = math3d.Vec3{
				X: col.X * fenceEmissiveStrength,
				Y: col.Y * fenceEmissiveStrength,
				Z: col.Z * fenceEmissiveStrength,
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, FenceStats{}, fmt.Errorf("scene: fence style %q produced no geometry", norm.style)
	}

	nodeName := "fence_" + strings.ReplaceAll(norm.style, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FenceStats{}, err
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
	stats := FenceStats{
		Style:       norm.style,
		Closed:      norm.closed,
		Height:      norm.height,
		SegmentLen:  norm.segmentLen,
		Thickness:   norm.thickness,
		Perimeter:   perimeter,
		CornerPosts: len(activeVerts),
		HasGate:     norm.hasGate,
		Damage:      norm.damage,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	if norm.hasGate {
		stats.GateAt = norm.gateAt
		stats.GateWidth = norm.gateWidth
	}
	return sc, stats, nil
}

// --- Style 1: stone-wall (coursed stone wall with coping cap & buttress pillars) ---

func buildFenceStoneWall(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	wallT := max(0.20, norm.thickness)
	copingH := scenescatter.ClampFloat(norm.height*0.075, 0.08, 0.16)
	wallH := norm.height - copingH
	plinthH := scenescatter.ClampFloat(norm.height*0.12, 0.12, 0.25)

	addStonePillar := func(base, ax, az [3]float64, pw, pd, ph float64, stepped bool) {
		pitch := rng.RangeF(-0.04, 0.04) * norm.damage
		roll := rng.RangeF(-0.04, 0.04) * norm.damage
		tx, ty, tz := tiltAxes(ax, up, az, pitch, roll)
		fb.stone.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, plinthH*0.5)), tx, ty, tz, pw+0.06, plinthH, pd+0.06)
		fb.stone.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph*0.5)), tx, ty, tz, pw, ph, pd)
		capH := copingH * 1.15
		fb.stoneTrim.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph+capH*0.5)), tx, ty, tz, pw+0.08, capH, pd+0.08)
		if stepped {
			fb.stoneTrim.addPyramidCap(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph+capH)), tx, ty, tz, pw+0.04, pd+0.04, copingH*0.95)
		}
	}

	// Mitered corner buttress pillars at path vertices.
	pillarW := wallT * 1.55
	for _, v := range verts {
		addStonePillar(v.pos, v.miterTan, v.miterNorm, pillarW, pillarW, wallH+0.08, false)
	}

	// Heavy flanking gateposts.
	gpW := max(pillarW*1.25, gatePostHalfW*1.9)
	for _, gp := range gatePosts {
		addStonePillar(gp.pos, gp.tanH, gp.normH, gpW, gpW, wallH+0.28, true)
	}

	// Coursed stone wall spans with coping cap & intermediate buttresses.
	courseH := scenescatter.ClampFloat(wallH/5.0, 0.20, 0.34)
	courses := max(2, int(math.Round((wallH-plinthH)/courseH)))
	actualCourseH := (wallH - plinthH) / float64(courses)

	for _, sp := range spans {
		bays := max(1, int(math.Round(sp.length3D/norm.segmentLen)))
		bayLen := sp.length3D / float64(bays)

		// Solid inner mortar core (slightly recessed) + plinth base.
		coreProfile := [][2]float64{
			{-wallT * 0.56, 0},
			{wallT * 0.56, 0},
			{wallT * 0.56, plinthH},
			{wallT * 0.44, plinthH},
			{wallT * 0.44, wallH * (1.0 - 0.12*norm.damage)},
			{-wallT * 0.44, wallH * (1.0 - 0.12*norm.damage)},
			{-wallT * 0.44, plinthH},
			{-wallT * 0.56, plinthH},
		}
		fb.stone.addSweptProfile(sp.p0, sp.p1, sp.startNrm, sp.endNrm, coreProfile, true)

		for b := range bays {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			bp0 := fenceLerp3(sp.p0, sp.p1, t0)
			bp1 := fenceLerp3(sp.p0, sp.p1, t1)

			// Intermediate buttress pillar between bays.
			if b > 0 {
				addStonePillar(bp0, sp.tanH, sp.normH, wallT*1.30, wallT*1.45, wallH+0.04, false)
			}

			// Coursed ashlar stone blocks on both faces.
			blocksPerRow := max(2, int(math.Round(bayLen/0.62)))
			blockW := bayLen / float64(blocksPerRow)
			for c := range courses {
				y0 := plinthH + float64(c)*actualCourseH
				stagger := 0.0
				if c%2 == 1 {
					stagger = blockW * 0.5
				}
				isTopCourse := c == courses-1
				for k := range blocksPerRow {
					if isTopCourse && norm.damage > 0 && rng.Float64() < norm.damage*0.45 {
						continue
					}
					u0 := float64(k)*blockW + stagger
					if u0 >= bayLen {
						u0 -= bayLen
					}
					u1 := min(bayLen, u0+blockW-0.015)
					if u1 <= u0+0.05 {
						continue
					}
					midT := (0.5 * (u0 + u1)) / bayLen
					base := fenceLerp3(bp0, bp1, midT)
					bh := actualCourseH - 0.012
					bt := wallT + rng.RangeF(-0.012, 0.024)
					center := sceneprop.PVecAdd(base, sceneprop.PVecScale(up, y0+bh*0.5))
					pitch := rng.RangeF(-0.04, 0.04) * norm.damage
					roll := rng.RangeF(-0.03, 0.03) * norm.damage
					tx, ty, tz := tiltAxes(sp.tanH, up, sp.normH, pitch, roll)
					fb.stone.AddOrientedBox(center, tx, ty, tz, u1-u0, bh, bt)
				}
			}

			// Overhanging stone coping slabs along top of bay.
			copingSteps := max(1, int(math.Round(bayLen/0.75)))
			cLen := bayLen / float64(copingSteps)
			for k := range copingSteps {
				if norm.damage > 0 && rng.Float64() < norm.damage*0.50 {
					continue
				}
				midT := (float64(k) + 0.5) / float64(copingSteps)
				base := fenceLerp3(bp0, bp1, midT)
				center := sceneprop.PVecAdd(base, sceneprop.PVecScale(up, wallH+copingH*0.5))
				pitch := rng.RangeF(-0.06, 0.06) * norm.damage
				roll := rng.RangeF(-0.05, 0.05) * norm.damage
				tx, ty, tz := tiltAxes(sp.tanH, up, sp.normH, pitch, roll)
				fb.stoneTrim.AddOrientedBox(center, tx, ty, tz, cLen-0.015, copingH, wallT+0.09)
			}
		}
	}
}

// --- Style 2: wooden-fence (posts + horizontal rails + vertical pickets/planks) ---

func buildFenceWooden(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	postW := scenescatter.ClampFloat(norm.thickness*0.60, 0.09, 0.22)
	railH := scenescatter.ClampFloat(norm.height*0.06, 0.07, 0.12)
	railT := scenescatter.ClampFloat(postW*0.45, 0.04, 0.08)
	picketT := scenescatter.ClampFloat(norm.thickness*0.14, 0.022, 0.045)
	picketW := scenescatter.ClampFloat(norm.thickness*0.52, 0.09, 0.15)
	picketGap := 0.025
	tipH := scenescatter.ClampFloat(picketW*0.65, 0.06, 0.12)

	addWoodPost := func(base, ax, az [3]float64, pw, ph float64, isGate bool) {
		pitch := rng.RangeF(-0.08, 0.08) * norm.damage
		roll := rng.RangeF(-0.08, 0.08) * norm.damage
		tx, ty, tz := tiltAxes(ax, up, az, pitch, roll)
		fb.wood.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph*0.5)), tx, ty, tz, pw, ph, pw)
		fb.wood.addPyramidCap(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph)), tx, ty, tz, pw*1.12, pw*1.12, pw*0.42)
		// Metal collar/strap near top and base.
		fb.metal.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph-0.12)), tx, ty, tz, pw+0.012, 0.035, pw+0.012)
		if isGate {
			// Heavy iron hinge straps on gateposts.
			for _, f := range []float64{0.24, 0.72} {
				fb.metal.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, ph*f)), tx, ty, tz, pw+0.025, 0.05, pw+0.025)
			}
		}
	}

	for _, v := range verts {
		addWoodPost(v.pos, v.miterTan, v.miterNorm, postW*1.15, norm.height*1.04, false)
	}
	gpW := max(postW*1.6, gatePostHalfW*1.7)
	for _, gp := range gatePosts {
		addWoodPost(gp.pos, gp.tanH, gp.normH, gpW, norm.height*1.15, true)
	}

	// Horizontal rails + vertical pickets per bay.
	railFracs := []float64{0.24, 0.76}
	if norm.height >= 2.0 {
		railFracs = []float64{0.20, 0.50, 0.80}
	}

	for _, sp := range spans {
		bays := max(1, int(math.Round(sp.length3D/norm.segmentLen)))
		for b := range bays {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			bp0 := fenceLerp3(sp.p0, sp.p1, t0)
			bp1 := fenceLerp3(sp.p0, sp.p1, t1)
			bayLen := fenceDist3(bp0, bp1)

			if b > 0 {
				addWoodPost(bp0, sp.tanH, sp.normH, postW, norm.height*1.02, false)
			}

			// Horizontal rails connecting bay endpoints.
			for _, rf := range railFracs {
				if norm.damage > 0.5 && rng.Float64() < (norm.damage-0.4)*0.3 {
					continue
				}
				r0 := sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, norm.height*rf))
				r1 := sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, norm.height*rf))
				fb.wood.AddBeamBetween(r0, r1, railT, railH)
			}

			// Vertical pickets arrayed along the front face of the rails.
			stride := picketW + picketGap
			count := max(1, int(math.Floor((bayLen-postW*0.6)/stride)))
			actualStride := (bayLen - postW*0.6) / float64(count)
			startOff := postW * 0.3

			for k := range count {
				if norm.damage > 0 && rng.Float64() < norm.damage*0.42 {
					continue
				}
				u := startOff + (float64(k)+0.5)*actualStride
				base := fenceLerp3(bp0, bp1, scenescatter.ClampFloat(u/bayLen, 0, 1))
				base = sceneprop.PVecAdd(base, sceneprop.PVecScale(sp.normH, railT*0.5+picketT*0.5))

				hJitter := rng.RangeF(-0.015, 0.015)
				ph := norm.height + hJitter
				if norm.damage > 0 && rng.Float64() < norm.damage*0.35 {
					ph *= rng.RangeF(0.55, 0.88)
				}
				pitch := rng.RangeF(-0.015, 0.015) + rng.RangeF(-0.14, 0.14)*norm.damage
				roll := rng.RangeF(-0.01, 0.01) + rng.RangeF(-0.09, 0.09)*norm.damage
				tx, ty, tz := tiltAxes(sp.tanH, up, sp.normH, pitch, roll)
				fb.wood.addPointedPicket(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, 0.04)), tx, ty, tz, picketW, max(0.25, ph-0.04), picketT, tipH)
			}
		}
	}
}

// --- Style 3: iron-railing (stone plinth + wrought-iron balusters & spear finials) ---

func buildFenceIronRailing(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	plinthT := max(0.18, norm.thickness)
	plinthH := scenescatter.ClampFloat(norm.height*0.24, 0.22, 0.52)
	copingH := 0.06
	plinthTop := plinthH + copingH
	ironTop := norm.height - 0.12
	if ironTop < plinthTop+0.35 {
		ironTop = plinthTop + 0.35
	}
	finialH := scenescatter.ClampFloat(norm.height*0.075, 0.09, 0.16)

	addStonePier := func(base, ax, az [3]float64, pw, ph float64, isGate bool) {
		fb.stone.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph*0.5)), ax, up, az, pw, ph, pw)
		fb.stoneTrim.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph+0.04)), ax, up, az, pw+0.08, 0.08, pw+0.08)
		fb.stoneTrim.addPyramidCap(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph+0.08)), ax, up, az, pw+0.04, pw+0.04, 0.09)
		if isGate {
			// Iron finial spike atop gate pier.
			fb.metal.addPyramidCap(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph+0.17)), ax, up, az, 0.07, 0.07, finialH*1.35)
		}
	}

	pierW := plinthT * 1.45
	for _, v := range verts {
		addStonePier(v.pos, v.miterTan, v.miterNorm, pierW, ironTop+0.05, false)
	}
	gpW := max(pierW*1.25, gatePostHalfW*1.9)
	for _, gp := range gatePosts {
		addStonePier(gp.pos, gp.tanH, gp.normH, gpW, ironTop+0.25, true)
	}

	balusterSpacing := 0.14
	balusterR := 0.013
	railThick := 0.036

	for _, sp := range spans {
		// Continuous stone plinth & coping cap along span.
		plinthProf := [][2]float64{
			{-plinthT * 0.5, 0},
			{plinthT * 0.5, 0},
			{plinthT * 0.5, plinthH},
			{-plinthT * 0.5, plinthH},
		}
		fb.stone.addSweptProfile(sp.p0, sp.p1, sp.startNrm, sp.endNrm, plinthProf, true)

		capProf := [][2]float64{
			{-plinthT * 0.58, plinthH},
			{plinthT * 0.58, plinthH},
			{plinthT * 0.58, plinthTop},
			{-plinthT * 0.58, plinthTop},
		}
		fb.stoneTrim.addSweptProfile(sp.p0, sp.p1, sp.startNrm, sp.endNrm, capProf, true)

		bays := max(1, int(math.Round(sp.length3D/norm.segmentLen)))
		for b := range bays {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			bp0 := fenceLerp3(sp.p0, sp.p1, t0)
			bp1 := fenceLerp3(sp.p0, sp.p1, t1)
			bayLen := fenceDist3(bp0, bp1)

			if b > 0 {
				// Intermediate wrought-iron newel post with finial.
				newelBase := sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, plinthTop))
				fb.metal.AddOrientedBox(sceneprop.PVecAdd(newelBase, sceneprop.PVecScale(up, (ironTop-plinthTop)*0.5)), sp.tanH, up, sp.normH, 0.055, ironTop-plinthTop, 0.055)
				fb.metal.addPyramidCap(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, ironTop)), sp.tanH, up, sp.normH, 0.07, 0.07, finialH*1.2)
			}

			// Bottom and top horizontal wrought-iron rails.
			botRailY := plinthTop + 0.08
			topRailY := ironTop - 0.14
			fb.metal.AddBeamBetween(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, botRailY)), sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, botRailY)), railThick, railThick)
			fb.metal.AddBeamBetween(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, topRailY)), sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, topRailY)), railThick, railThick)

			// Vertical balusters + diamond spear finials.
			count := max(2, int(math.Floor((bayLen-0.16)/balusterSpacing)))
			step := (bayLen - 0.16) / float64(count)
			for k := range count {
				if norm.damage > 0 && rng.Float64() < norm.damage*0.25 {
					continue
				}
				u := 0.08 + (float64(k)+0.5)*step
				base := fenceLerp3(bp0, bp1, scenescatter.ClampFloat(u/bayLen, 0, 1))
				pBot := sceneprop.PVecAdd(base, sceneprop.PVecScale(up, plinthTop))
				pTop := sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ironTop))
				if norm.damage > 0 {
					bend := rng.RangeF(-0.08, 0.08) * norm.damage
					pTop = sceneprop.PVecAdd(pTop, sceneprop.PVecScale(sp.normH, bend))
				}
				fb.metal.AddTube(pBot, pTop, balusterR, 6)
				// Spear finial (unless broken off by damage).
				if norm.damage == 0 || rng.Float64() >= norm.damage*0.35 {
					fb.metal.addPyramidCap(pTop, sp.tanH, up, sp.normH, 0.042, 0.024, finialH)
				}
			}
		}
	}
}

// --- Style 4: chainlink (tubular metal posts + tension rails + mesh panels) ---

func buildFenceChainlink(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	postR := scenescatter.ClampFloat(norm.thickness*0.18, 0.032, 0.065)
	railR := postR * 0.65
	wireR := 0.007

	addTubePost := func(base [3]float64, r, h float64) {
		pTop := sceneprop.PVecAdd(base, sceneprop.PVecScale(up, h))
		if norm.damage > 0 {
			pTop[0] += rng.RangeF(-0.12, 0.12) * norm.damage
			pTop[2] += rng.RangeF(-0.12, 0.12) * norm.damage
		}
		// Concrete footing collar.
		fb.stone.AddCylinder(base[0], base[2], base[1], base[1]+0.10, r*2.1, 8)
		// Main steel tube post + cap ring.
		fb.metal.AddTube(base, pTop, r, 8)
		fb.metal.AddTube(pTop, sceneprop.PVecAdd(pTop, sceneprop.PVecScale(up, 0.035)), r*1.25, 8)
	}

	for _, v := range verts {
		addTubePost(v.pos, postR*1.25, norm.height+0.05)
	}
	gpR := max(postR*1.6, gatePostHalfW*0.55)
	for _, gp := range gatePosts {
		addTubePost(gp.pos, gpR, norm.height+0.12)
	}

	for _, sp := range spans {
		bays := max(1, int(math.Round(sp.length3D/norm.segmentLen)))
		for b := range bays {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			bp0 := fenceLerp3(sp.p0, sp.p1, t0)
			bp1 := fenceLerp3(sp.p0, sp.p1, t1)
			bayLen := fenceDist3(bp0, bp1)

			if b > 0 {
				addTubePost(bp0, postR, norm.height)
			}

			// Top and bottom tension rails (plus mid-rail if tall).
			topY := norm.height - 0.04
			botY := 0.08
			sag := 0.0
			if norm.damage > 0 {
				sag = rng.RangeF(0, 0.14) * norm.damage
			}
			midPos := fenceLerp3(bp0, bp1, 0.5)
			if sag > 0.02 {
				midTop := sceneprop.PVecAdd(midPos, sceneprop.PVecScale(up, topY-sag))
				fb.metal.AddTube(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, topY)), midTop, railR, 6)
				fb.metal.AddTube(midTop, sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, topY)), railR, 6)
			} else {
				fb.metal.AddTube(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, topY)), sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, topY)), railR, 6)
			}
			fb.metal.AddTube(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, botY)), sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, botY)), railR*0.6, 6)
			if norm.height >= 2.1 {
				midY := 0.5 * (botY + topY)
				fb.metal.AddTube(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, midY)), sceneprop.PVecAdd(bp1, sceneprop.PVecScale(up, midY)), railR*0.75, 6)
			}

			// Criss-cross diamond wire mesh strands across the bay.
			panelH := topY - botY
			pitch := scenescatter.ClampFloat(max(bayLen, panelH)/10.0, 0.18, 0.30)
			// Draw +45° and -45° clipped diagonal wires inside [0, bayLen] x [botY, topY].
			for _, dirSign := range []float64{1.0, -1.0} {
				minC := -panelH
				maxC := bayLen + panelH
				for c := minC; c <= maxC; c += pitch {
					if norm.damage > 0 && rng.Float64() < norm.damage*0.30 {
						continue
					}
					// Line: y = botY + dirSign*(u - c)
					var uA, yA, uB, yB float64
					if dirSign > 0 {
						uA = max(0, c)
						uB = min(bayLen, c+panelH)
						if uB <= uA+0.04 {
							continue
						}
						yA = botY + (uA - c)
						yB = botY + (uB - c)
					} else {
						uA = max(0, c-panelH)
						uB = min(bayLen, c)
						if uB <= uA+0.04 {
							continue
						}
						yA = botY + (c - uA)
						yB = botY + (c - uB)
					}
					pA := sceneprop.PVecAdd(fenceLerp3(bp0, bp1, uA/bayLen), sceneprop.PVecScale(up, yA))
					pB := sceneprop.PVecAdd(fenceLerp3(bp0, bp1, uB/bayLen), sceneprop.PVecScale(up, yB))
					fb.wire.AddTube(pA, pB, wireR, 4)
				}
			}
		}
	}
}

// --- Style 5: palisade (sharpened timber stakes + lashed crossbeams) ---

func buildFencePalisade(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	stakeR := scenescatter.ClampFloat(norm.thickness*0.42, 0.055, 0.14)
	tipH := scenescatter.ClampFloat(stakeR*3.2, 0.18, 0.40)

	addStake := func(base, ax, az [3]float64, r, h float64, broken bool) {
		pitch := rng.RangeF(-0.025, 0.025) + rng.RangeF(-0.12, 0.12)*norm.damage
		roll := rng.RangeF(-0.025, 0.025) + rng.RangeF(-0.10, 0.10)*norm.damage
		tx, ty, tz := tiltAxes(ax, up, az, pitch, roll)
		shaftH := h - tipH
		if broken || shaftH < 0.2 {
			shaftH = max(0.25, h)
		}
		pTop := sceneprop.PVecAdd(base, sceneprop.PVecScale(ty, shaftH))
		fb.wood.AddTube(base, pTop, r, 7)
		if !broken && h > tipH+0.15 {
			fb.wood.addConeTip(pTop, tx, ty, tz, r, tipH, 7)
		}
	}

	// Heavy sharpened corner logs.
	for _, v := range verts {
		addStake(v.pos, v.miterTan, v.miterNorm, stakeR*1.45, norm.height*1.10, false)
		for _, rf := range []float64{0.30, 0.72} {
			y := norm.height * rf
			fb.rope.AddCylinder(v.pos[0], v.pos[2], v.pos[1]+y-0.04, v.pos[1]+y+0.04, stakeR*1.56, 8)
		}
	}

	// Heavy twin-lashed flanking gateposts.
	gpR := max(stakeR*1.75, gatePostHalfW*0.75)
	for _, gp := range gatePosts {
		addStake(gp.pos, gp.tanH, gp.normH, gpR, norm.height*1.22, false)
		for _, rf := range []float64{0.25, 0.52, 0.78} {
			y := norm.height * rf
			fb.rope.AddCylinder(gp.pos[0], gp.pos[2], gp.pos[1]+y-0.05, gp.pos[1]+y+0.05, gpR*1.12, 8)
		}
	}

	// Dense row of sharpened stakes + lashed horizontal crossbeams.
	beamR := stakeR * 0.65
	beamFracs := []float64{0.30, 0.72}

	for _, sp := range spans {
		stride := stakeR * 1.92
		count := max(1, int(math.Round(sp.length3D/stride)))
		actualStride := sp.length3D / float64(count)

		// Horizontal crossbeams lashed across the back face.
		beamOff := sceneprop.PVecScale(sp.normH, -(stakeR + beamR*0.75))
		for _, rf := range beamFracs {
			y := norm.height * rf
			b0 := sceneprop.PVecAdd(sceneprop.PVecAdd(sp.p0, beamOff), sceneprop.PVecScale(up, y))
			b1 := sceneprop.PVecAdd(sceneprop.PVecAdd(sp.p1, beamOff), sceneprop.PVecScale(up, y))
			fb.wood.AddTube(b0, b1, beamR, 6)
		}

		for k := range count {
			if norm.damage > 0 && rng.Float64() < norm.damage*0.28 {
				continue
			}
			u := (float64(k) + 0.5) * actualStride
			base := fenceLerp3(sp.p0, sp.p1, scenescatter.ClampFloat(u/sp.length3D, 0, 1))
			r := stakeR * rng.RangeF(0.88, 1.08)
			h := norm.height * rng.RangeF(0.92, 1.06)
			broken := false
			if norm.damage > 0 && rng.Float64() < norm.damage*0.35 {
				broken = true
				h *= rng.RangeF(0.45, 0.80)
			}
			addStake(base, sp.tanH, sp.normH, r, h, broken)

			// Rope lashing wrap every 3rd stake.
			if k%3 == 1 {
				for _, rf := range beamFracs {
					y := norm.height * rf
					if y > h-0.1 {
						continue
					}
					lCenter := sceneprop.PVecAdd(base, sceneprop.PVecAdd(sceneprop.PVecScale(sp.normH, -stakeR*0.4), sceneprop.PVecScale(up, y)))
					fb.rope.AddOrientedBox(lCenter, sp.tanH, up, sp.normH, r*2.15, 0.055, r*2.2+beamR*1.6)
				}
			}
		}
	}
}

// --- Style 6: scifi-barrier (beveled concrete/metal Jersey barrier + glowing hazard strips) ---

func buildFenceSciFiBarrier(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	baseHalf := max(0.22, norm.thickness*0.95)
	midHalf := baseHalf * 0.55
	topHalf := baseHalf * 0.36
	h := norm.height

	// Classic beveled Jersey-barrier cross-section (sideOffset, y).
	jerseyProfile := [][2]float64{
		{-baseHalf, 0},
		{baseHalf, 0},
		{baseHalf, h * 0.14},
		{midHalf, h * 0.36},
		{topHalf, h * 0.88},
		{topHalf * 0.65, h},
		{-topHalf * 0.65, h},
		{-topHalf, h * 0.88},
		{-midHalf, h * 0.36},
		{-baseHalf, h * 0.14},
	}

	addSciFiPylon := func(base, ax, az [3]float64, pw, pd, ph float64, isGate bool) {
		fb.concrete.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph*0.5)), ax, up, az, pw, ph, pd)
		// Armored metal collar & top cap.
		fb.metal.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph*0.12)), ax, up, az, pw+0.06, ph*0.24, pd+0.06)
		fb.metal.AddOrientedBox(sceneprop.PVecAdd(base, sceneprop.PVecScale(up, ph+0.04)), ax, up, az, pw+0.05, 0.08, pd+0.05)
		// Glowing vertical beacon strips on both faces.
		stripH := ph * 0.45
		stripY := ph * 0.62
		if isGate {
			stripH = ph * 0.60
			stripY = ph * 0.55
		}
		for _, sgn := range []float64{-1, 1} {
			c := sceneprop.PVecAdd(base, sceneprop.PVecAdd(sceneprop.PVecScale(az, sgn*(pd*0.5+0.012)), sceneprop.PVecScale(up, stripY)))
			fb.emissive.AddOrientedBox(c, ax, up, az, pw*0.28, stripH, 0.022)
		}
	}

	pylonW := baseHalf * 1.45
	for _, v := range verts {
		addSciFiPylon(v.pos, v.miterTan, v.miterNorm, pylonW, baseHalf*2.15, h*1.06, false)
	}
	gpW := max(pylonW*1.25, gatePostHalfW*1.9)
	for _, gp := range gatePosts {
		addSciFiPylon(gp.pos, gp.tanH, gp.normH, gpW, baseHalf*2.4, h*1.25, true)
	}

	for _, sp := range spans {
		// Mitered concrete Jersey barrier body.
		fb.concrete.addSweptProfile(sp.p0, sp.p1, sp.startNrm, sp.endNrm, jerseyProfile, true)

		bays := max(1, int(math.Round(sp.length3D/norm.segmentLen)))
		for b := range bays {
			t0 := float64(b) / float64(bays)
			t1 := float64(b+1) / float64(bays)
			bp0 := fenceLerp3(sp.p0, sp.p1, t0)
			bp1 := fenceLerp3(sp.p0, sp.p1, t1)
			bayLen := fenceDist3(bp0, bp1)

			// Interlocking steel bulkhead rib between barrier modules.
			if b > 0 {
				fb.metal.AddOrientedBox(sceneprop.PVecAdd(bp0, sceneprop.PVecScale(up, h*0.52)), sp.tanH, up, sp.normH, 0.14, h*1.04, baseHalf*1.95)
			}

			// Top steel armor rail + glowing hazard strips along both faces.
			mid := fenceLerp3(bp0, bp1, 0.5)
			stripLen := max(0.15, bayLen-0.26)
			pitch := rng.RangeF(-0.04, 0.04) * norm.damage
			roll := rng.RangeF(-0.04, 0.04) * norm.damage
			tx, ty, tz := tiltAxes(sp.tanH, up, sp.normH, pitch, roll)

			fb.metal.AddOrientedBox(sceneprop.PVecAdd(mid, sceneprop.PVecScale(ty, h+0.025)), tx, ty, tz, stripLen, 0.05, topHalf*1.5)

			// Glowing emissive hazard light bar (may flicker off when damaged).
			if norm.damage == 0 || rng.Float64() >= norm.damage*0.45 {
				stripY := h * 0.72
				// Interpolate side offset at y = 0.72*h between midHalf (0.36h) and topHalf (0.88h).
				frac := (0.72 - 0.36) / (0.88 - 0.36)
				sideOff := midHalf + (topHalf-midHalf)*frac + 0.015
				for _, sgn := range []float64{-1, 1} {
					c := sceneprop.PVecAdd(mid, sceneprop.PVecAdd(sceneprop.PVecScale(tz, sgn*sideOff), sceneprop.PVecScale(ty, stripY)))
					fb.emissive.AddOrientedBox(c, tx, ty, tz, stripLen*0.82, max(0.05, h*0.065), 0.024)
				}
			}
		}
	}
}

// --- Style 7: hedge (trimmed organic boxwood hedge with subtle noise) ---

func buildFenceHedge(fb *fenceBuilders, norm resolvedFenceSpec, spans []fenceSubSpan, verts []fenceVertex, gatePosts []fenceGatePost, gatePostHalfW float64, rng *sceneprop.PropRNG) {
	up := [3]float64{0, 1, 0}
	hedgeW := max(0.36, norm.thickness*2.0)
	curbH := scenescatter.ClampFloat(norm.height*0.10, 0.08, 0.16)
	curbHalf := hedgeW*0.5 + 0.05
	h := norm.height

	// Low stone garden edging curb along all spans.
	curbProfile := [][2]float64{
		{-curbHalf, 0},
		{curbHalf, 0},
		{curbHalf, curbH},
		{-curbHalf, curbH},
	}

	// Deterministic 3D organic surface noise helper.
	hedgeNoise := func(p [3]float64) float64 {
		seedOff := float64(norm.seed%997) * 0.37
		n1 := math.Sin(p[0]*5.3+seedOff) * math.Cos(p[2]*4.7-seedOff)
		n2 := math.Sin(p[1]*6.1+p[0]*3.1-p[2]*2.9+seedOff*1.3) * 0.5
		return (n1 + n2) / 1.5
	}

	// Corner topiary hedge pillars.
	for _, v := range verts {
		fb.stone.AddOrientedBox(sceneprop.PVecAdd(v.pos, sceneprop.PVecScale(up, curbH*0.5)), v.miterTan, up, v.miterNorm, hedgeW+0.12, curbH, hedgeW+0.12)
		pw := hedgeW * 1.12
		ph := h * 1.06
		fb.foliage.AddOrientedBox(sceneprop.PVecAdd(v.pos, sceneprop.PVecScale(up, curbH+(ph-curbH)*0.5)), v.miterTan, up, v.miterNorm, pw, ph-curbH, pw)
		fb.foliage.addPyramidCap(sceneprop.PVecAdd(v.pos, sceneprop.PVecScale(up, ph)), v.miterTan, up, v.miterNorm, pw*0.92, pw*0.92, 0.14)
	}

	// Trimmed topiary gateposts on stone plinths.
	gpW := max(hedgeW*1.15, gatePostHalfW*1.8)
	for _, gp := range gatePosts {
		plinthH := scenescatter.ClampFloat(h*0.22, 0.24, 0.42)
		fb.stone.AddOrientedBox(sceneprop.PVecAdd(gp.pos, sceneprop.PVecScale(up, plinthH*0.5)), gp.tanH, up, gp.normH, gpW+0.08, plinthH, gpW+0.08)
		fb.foliage.AddOrientedBox(sceneprop.PVecAdd(gp.pos, sceneprop.PVecScale(up, plinthH+(h*1.12-plinthH)*0.5)), gp.tanH, up, gp.normH, gpW, h*1.12-plinthH, gpW)
		fb.foliage.addPyramidCap(sceneprop.PVecAdd(gp.pos, sceneprop.PVecScale(up, h*1.12)), gp.tanH, up, gp.normH, gpW*0.88, gpW*0.88, 0.22)
	}

	// Subdivided trimmed boxwood hedge sections with subtle organic surface displacement.
	noiseAmp := 0.032 + 0.055*norm.damage
	for _, sp := range spans {
		fb.stone.addSweptProfile(sp.p0, sp.p1, sp.startNrm, sp.endNrm, curbProfile, true)

		slices := max(2, int(math.Round(sp.length3D/0.45)))
		sliceLen := sp.length3D / float64(slices)
		for i := range slices {
			if norm.damage > 0.35 && rng.Float64() < (norm.damage-0.3)*0.35 {
				continue
			}
			t0 := float64(i) / float64(slices)
			t1 := float64(i+1) / float64(slices)
			sp0 := fenceLerp3(sp.p0, sp.p1, t0)
			sp1 := fenceLerp3(sp.p0, sp.p1, t1)
			mid := fenceLerp3(sp0, sp1, 0.5)

			n0 := sp.normH
			if i == 0 {
				n0 = sp.startNrm
			}
			n1 := sp.normH
			if i == slices-1 {
				n1 = sp.endNrm
			}

			// Chamfered boxwood cross-section modulated by organic 3D noise.
			wMod := 1.0 + hedgeNoise(mid)*noiseAmp*2.2
			hMod := h + hedgeNoise(sceneprop.PVecAdd(mid, sceneprop.PVecScale(up, h)))*noiseAmp*2.5
			hw := hedgeW * 0.5 * wMod
			topHW := hw * 0.78
			shY := curbH + (hMod-curbH)*0.84
			prof := [][2]float64{
				{-hw * 0.94, curbH},
				{hw * 0.94, curbH},
				{hw, curbH + (hMod-curbH)*0.45},
				{hw * 0.96, shY},
				{topHW, hMod},
				{-topHW, hMod},
				{-hw * 0.96, shY},
				{-hw, curbH + (hMod-curbH)*0.45},
			}
			fb.foliage.addSweptProfile(sp0, sp1, n0, n1, prof, true)

			// Subtle protruding boxwood leaf tufts along the faces.
			if rng.Float64() < 0.75 {
				tuftY := curbH + rng.RangeF(0.25, 0.85)*(hMod-curbH)
				sgn := 1.0
				if rng.Intn(2) == 0 {
					sgn = -1.0
				}
				tuftPos := sceneprop.PVecAdd(mid, sceneprop.PVecAdd(sceneprop.PVecScale(sp.normH, sgn*(hw-0.01)), sceneprop.PVecScale(up, tuftY)))
				tw := min(sliceLen*0.7, rng.RangeF(0.14, 0.28))
				th := rng.RangeF(0.12, 0.24)
				fb.foliage.AddOrientedBox(tuftPos, sp.tanH, up, sp.normH, tw, th, 0.08)
			}
		}
	}
}
