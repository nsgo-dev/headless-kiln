package authormeshrocket

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mrodDefaultPreset          = "straight"
	mrodDefaultStepsPerSegment = 12
	mrodDefaultWidth           = 6.0
	mrodDefaultThickness       = 0.15
	mrodDefaultCamber          = 0.0
	mrodDefaultUVTileV         = 0.25
	mrodDefaultColor           = "#3c3f44"
	mrodDefaultCurbColor       = "#9a9690"

	mrodCurbWidth  = 0.4
	mrodCurbHeight = 0.18

	mrodMinSteps  = 1
	mrodMaxSteps  = 64
	mrodMinCamber = 0.0
	mrodMaxCamber = 0.5
)

// MeshRoadOptions configures BuildMeshRoad and WriteMeshRoadGLB.
type MeshRoadOptions struct {
	Points          [][3]float64
	Preset          string
	StepsPerSegment int
	Closed          bool
	Width           float64
	Thickness       float64
	Curbs           bool
	Camber          float64
	UVTileV         float64
	Color           string
	CurbColor       string
}

// DefaultMeshRoadOptions returns the default procedural road generator options.
func DefaultMeshRoadOptions() MeshRoadOptions {
	return MeshRoadOptions{
		Preset:          mrodDefaultPreset,
		StepsPerSegment: mrodDefaultStepsPerSegment,
		Closed:          false,
		Width:           mrodDefaultWidth,
		Thickness:       mrodDefaultThickness,
		Curbs:           true,
		Camber:          mrodDefaultCamber,
		UVTileV:         mrodDefaultUVTileV,
		Color:           mrodDefaultColor,
		CurbColor:       mrodDefaultCurbColor,
	}
}

// MeshRoadReport summarizes a BuildMeshRoad or WriteMeshRoadGLB run.
type MeshRoadReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	ControlPoints int        `json:"controlPoints"`
	PathSamples   int        `json:"pathSamples"`
	Width         float64    `json:"width"`
	ArcLength     float64    `json:"arcLength"`
	Closed        bool       `json:"closed"`
	Curbs         bool       `json:"curbs"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mrodVec3 struct {
	x, y, z float64
}

func (v mrodVec3) Add(o mrodVec3) mrodVec3 {
	return mrodVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mrodVec3) Sub(o mrodVec3) mrodVec3 {
	return mrodVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mrodVec3) Scale(s float64) mrodVec3 {
	return mrodVec3{v.x * s, v.y * s, v.z * s}
}

func (v mrodVec3) LenSq() float64 {
	return v.x*v.x + v.y*v.y + v.z*v.z
}

func (v mrodVec3) Length() float64 {
	return math.Sqrt(v.LenSq())
}

func (v mrodVec3) Cross(o mrodVec3) mrodVec3 {
	return mrodVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mrodVec3) Normalize(fallback mrodVec3) mrodVec3 {
	l := v.Length()
	if l <= 1e-12 {
		return fallback
	}
	inv := 1.0 / l
	return mrodVec3{v.x * inv, v.y * inv, v.z * inv}
}

func (v mrodVec3) ToMath3d() math3d.Vec3 {
	return math3d.Vec3{X: float32(v.x), Y: float32(v.y), Z: float32(v.z)}
}

type mrodNormalizedOpts struct {
	points          []mrodVec3
	preset          string
	stepsPerSegment int
	closed          bool
	width           float64
	thickness       float64
	curbs           bool
	camber          float64
	uvTileV         float64
	color           [3]float64
	curbColor       [3]float64
}

func mrodNormalizeOptions(opts MeshRoadOptions) (mrodNormalizedOpts, error) {
	if opts.StepsPerSegment < mrodMinSteps || opts.StepsPerSegment > mrodMaxSteps {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: steps must be in [%d, %d], got %d", mrodMinSteps, mrodMaxSteps, opts.StepsPerSegment)
	}
	if !mrodIsFinite(opts.Width) || opts.Width <= 0 {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: width must be finite and > 0, got %v", opts.Width)
	}
	if !mrodIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if !mrodIsFinite(opts.Camber) || opts.Camber < mrodMinCamber || opts.Camber > mrodMaxCamber {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: camber must be in [%.1f, %.1f], got %v", mrodMinCamber, mrodMaxCamber, opts.Camber)
	}
	if !mrodIsFinite(opts.UVTileV) || opts.UVTileV <= 0 {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: uv-tile-v must be finite and > 0, got %v", opts.UVTileV)
	}

	hexColor := strings.TrimSpace(opts.Color)
	if hexColor == "" {
		hexColor = mrodDefaultColor
	}
	roadColor, err := mrodParseHexRGBLinear(hexColor)
	if err != nil {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: surface-color: %w", err)
	}

	hexCurb := strings.TrimSpace(opts.CurbColor)
	if hexCurb == "" {
		hexCurb = mrodDefaultCurbColor
	}
	curbColor, err := mrodParseHexRGBLinear(hexCurb)
	if err != nil {
		return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: curb-color: %w", err)
	}

	var (
		pts    []mrodVec3
		preset string
		closed = opts.Closed
	)
	if len(opts.Points) > 0 {
		preset = "custom"
		minPts := 2
		if closed {
			minPts = 3
		}
		if len(opts.Points) < minPts {
			return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: need at least %d control points (closed=%v), got %d", minPts, closed, len(opts.Points))
		}
		pts = make([]mrodVec3, len(opts.Points))
		for i, p := range opts.Points {
			if !mrodIsFinite(p[0]) || !mrodIsFinite(p[1]) || !mrodIsFinite(p[2]) {
				return mrodNormalizedOpts{}, fmt.Errorf("gen mesh road: control point %d contains non-finite coordinate", i)
			}
			pts[i] = mrodVec3{p[0], p[1], p[2]}
		}
	} else {
		preset = strings.ToLower(strings.TrimSpace(opts.Preset))
		if preset == "" {
			preset = mrodDefaultPreset
		}
		var defaultClosed bool
		pts, defaultClosed, err = mrodPresetPoints(preset)
		if err != nil {
			return mrodNormalizedOpts{}, err
		}
		if defaultClosed {
			closed = true
		}
	}

	return mrodNormalizedOpts{
		points:          pts,
		preset:          preset,
		stepsPerSegment: opts.StepsPerSegment,
		closed:          closed,
		width:           opts.Width,
		thickness:       opts.Thickness,
		curbs:           opts.Curbs,
		camber:          opts.Camber,
		uvTileV:         opts.UVTileV,
		color:           roadColor,
		curbColor:       curbColor,
	}, nil
}

func mrodPresetPoints(preset string) ([]mrodVec3, bool, error) {
	switch preset {
	case "straight":
		return []mrodVec3{
			{0, 0, -12},
			{0, 0, -4},
			{0, 0, 4},
			{0, 0, 12},
		}, false, nil
	case "s-curve":
		return []mrodVec3{
			{0, 0, -16},
			{5, 0, -8},
			{0, 0, 0},
			{-5, 0, 8},
			{0, 0, 16},
		}, false, nil
	case "turn90":
		return []mrodVec3{
			{0, 0, -16},
			{0, 0, -8},
			{2.34, 0, -2.34},
			{8, 0, 0},
			{16, 0, 0},
		}, false, nil
	case "loop":
		return []mrodVec3{
			{12, 0, 0},
			{10, 0, 14},
			{0, 0, 20},
			{-10, 0, 14},
			{-12, 0, 0},
			{-10, 0, -14},
			{0, 0, -20},
			{10, 0, -14},
		}, true, nil
	case "bridge":
		return []mrodVec3{
			{0, 0, -20},
			{0, 0.3, -12},
			{0, 2.8, -5},
			{0, 4.0, 0},
			{0, 2.8, 5},
			{0, 0.3, 12},
			{0, 0, 20},
		}, false, nil
	default:
		return nil, false, fmt.Errorf("gen mesh road: unsupported preset %q (want straight, s-curve, turn90, loop, or bridge)", preset)
	}
}

type mrodSample struct {
	pos     mrodVec3
	tangent mrodVec3
	right   mrodVec3
	up      mrodVec3
	arcLen  float64
}

func mrodCatmullRomPos(p0, p1, p2, p3 mrodVec3, t float64) mrodVec3 {
	t2 := t * t
	t3 := t2 * t
	return mrodVec3{
		x: 0.5 * ((2 * p1.x) + (-p0.x+p2.x)*t + (2*p0.x-5*p1.x+4*p2.x-p3.x)*t2 + (-p0.x+3*p1.x-3*p2.x+p3.x)*t3),
		y: 0.5 * ((2 * p1.y) + (-p0.y+p2.y)*t + (2*p0.y-5*p1.y+4*p2.y-p3.y)*t2 + (-p0.y+3*p1.y-3*p2.y+p3.y)*t3),
		z: 0.5 * ((2 * p1.z) + (-p0.z+p2.z)*t + (2*p0.z-5*p1.z+4*p2.z-p3.z)*t2 + (-p0.z+3*p1.z-3*p2.z+p3.z)*t3),
	}
}

func mrodCatmullRomDeriv(p0, p1, p2, p3 mrodVec3, t float64) mrodVec3 {
	t2 := t * t
	return mrodVec3{
		x: 0.5 * ((-p0.x + p2.x) + 2*(2*p0.x-5*p1.x+4*p2.x-p3.x)*t + 3*(-p0.x+3*p1.x-3*p2.x+p3.x)*t2),
		y: 0.5 * ((-p0.y + p2.y) + 2*(2*p0.y-5*p1.y+4*p2.y-p3.y)*t + 3*(-p0.y+3*p1.y-3*p2.y+p3.y)*t2),
		z: 0.5 * ((-p0.z + p2.z) + 2*(2*p0.z-5*p1.z+4*p2.z-p3.z)*t + 3*(-p0.z+3*p1.z-3*p2.z+p3.z)*t2),
	}
}

func mrodSampleSpline(pts []mrodVec3, steps int, closed bool) ([]mrodSample, float64, error) {
	n := len(pts)
	segs := n - 1
	if closed {
		segs = n
	}

	getPt := func(idx int) mrodVec3 {
		if closed {
			m := ((idx % n) + n) % n
			return pts[m]
		}
		if idx < 0 {
			return pts[0].Scale(2).Sub(pts[1])
		}
		if idx >= n {
			return pts[n-1].Scale(2).Sub(pts[n-2])
		}
		return pts[idx]
	}

	count := segs*steps + 1
	samples := make([]mrodSample, 0, count)
	for seg := 0; seg < segs; seg++ {
		p0 := getPt(seg - 1)
		p1 := getPt(seg)
		p2 := getPt(seg + 1)
		p3 := getPt(seg + 2)
		for s := 0; s < steps; s++ {
			t := float64(s) / float64(steps)
			samples = append(samples, mrodSample{
				pos:     mrodCatmullRomPos(p0, p1, p2, p3, t),
				tangent: mrodCatmullRomDeriv(p0, p1, p2, p3, t),
			})
		}
	}

	// Append final endpoint (or closing seam sample for closed loops).
	if closed {
		p0 := getPt(-1)
		p1 := getPt(0)
		p2 := getPt(1)
		p3 := getPt(2)
		samples = append(samples, mrodSample{
			pos:     mrodCatmullRomPos(p0, p1, p2, p3, 0),
			tangent: mrodCatmullRomDeriv(p0, p1, p2, p3, 0),
		})
	} else {
		lastSeg := segs - 1
		p0 := getPt(lastSeg - 1)
		p1 := getPt(lastSeg)
		p2 := getPt(lastSeg + 1)
		p3 := getPt(lastSeg + 2)
		samples = append(samples, mrodSample{
			pos:     mrodCatmullRomPos(p0, p1, p2, p3, 1.0),
			tangent: mrodCatmullRomDeriv(p0, p1, p2, p3, 1.0),
		})
	}

	// Accumulate arc length.
	arcLen := 0.0
	for i := 1; i < len(samples); i++ {
		arcLen += samples[i].pos.Sub(samples[i-1].pos).Length()
		samples[i].arcLen = arcLen
	}
	if arcLen <= 1e-6 {
		return nil, 0, errors.New("gen mesh road: path has zero arc length")
	}

	// Build upright-aligned frames: right = normalize(cross(tangent, worldUp)).
	worldUp := mrodVec3{0, 1, 0}
	prevTangent := mrodVec3{0, 0, 1}
	prevRight := mrodVec3{-1, 0, 0}

	for i := range samples {
		tan := samples[i].tangent
		if tan.LenSq() <= 1e-12 {
			if i+1 < len(samples) {
				tan = samples[i+1].pos.Sub(samples[i].pos)
			} else if i > 0 {
				tan = samples[i].pos.Sub(samples[i-1].pos)
			}
		}
		tan = tan.Normalize(prevTangent)
		prevTangent = tan

		right := tan.Cross(worldUp)
		if right.LenSq() <= 1e-12 {
			right = prevRight
		} else {
			right = right.Normalize(prevRight)
		}
		prevRight = right

		up := right.Cross(tan).Normalize(worldUp)

		samples[i].tangent = tan
		samples[i].right = right
		samples[i].up = up
	}

	return samples, arcLen, nil
}

type mrodMeshBuf struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *mrodMeshBuf) AddVertex(pos, norm mrodVec3, u, v float64) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, pos.ToMath3d())
	b.normals = append(b.normals, norm.ToMath3d())
	b.uvs = append(b.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mrodMeshBuf) AddTri(a, c, d uint32) {
	b.indices = append(b.indices, a, c, d)
}

func (b *mrodMeshBuf) AddQuad(a0, b0, b1, a1 uint32) {
	b.indices = append(b.indices, a0, b0, b1, a0, b1, a1)
}

type mrodProfileVert struct {
	x  float64 // offset along right
	y  float64 // offset along up
	nx float64 // local normal component along right
	ny float64 // local normal component along up
	u  float64 // U coordinate
}

// mrodSweepStrip sweeps a polyline profile along samples.
// Adjacent vertices (p[k], p[k+1]) form quads with outward normal aligned with
// (p[k+1] - p[k]) x tangent.
func mrodSweepStrip(buf *mrodMeshBuf, samples []mrodSample, profile []mrodProfileVert, uvTileV float64) {
	nProf := len(profile)
	nSamp := len(samples)
	base := uint32(len(buf.positions))

	for i := 0; i < nSamp; i++ {
		s := samples[i]
		vCoord := s.arcLen * uvTileV
		for k := 0; k < nProf; k++ {
			pv := profile[k]
			pos := s.pos.Add(s.right.Scale(pv.x)).Add(s.up.Scale(pv.y))
			norm := s.right.Scale(pv.nx).Add(s.up.Scale(pv.ny)).Normalize(s.up)
			buf.AddVertex(pos, norm, pv.u, vCoord)
		}
	}

	for i := 0; i < nSamp-1; i++ {
		row0 := base + uint32(i*nProf)
		row1 := base + uint32((i+1)*nProf)
		for k := 0; k < nProf-1; k++ {
			a0 := row0 + uint32(k)
			b0 := row0 + uint32(k+1)
			a1 := row1 + uint32(k)
			b1 := row1 + uint32(k+1)
			buf.AddQuad(a0, b0, b1, a1)
		}
	}
}

func mrodAddRoadEndCaps(buf *mrodMeshBuf, samples []mrodSample, topProfile []mrodProfileVert, thickness float64) {
	nTop := len(topProfile)
	if nTop < 2 || len(samples) < 2 {
		return
	}

	addCap := func(s mrodSample, isEnd bool) {
		norm := s.tangent.Scale(-1)
		if isEnd {
			norm = s.tangent
		}
		botIdx := make([]uint32, nTop)
		topIdx := make([]uint32, nTop)
		for k, pv := range topProfile {
			pBot := s.pos.Add(s.right.Scale(pv.x)).Add(s.up.Scale(-thickness))
			pTop := s.pos.Add(s.right.Scale(pv.x)).Add(s.up.Scale(pv.y))
			botIdx[k] = buf.AddVertex(pBot, norm, pv.u, 0)
			topIdx[k] = buf.AddVertex(pTop, norm, pv.u, 1)
		}
		for k := 0; k < nTop-1; k++ {
			if !isEnd {
				// Start cap: (B_k, B_{k+1}, T_{k+1}) has normal right x up = -tangent.
				buf.AddTri(botIdx[k], botIdx[k+1], topIdx[k+1])
				buf.AddTri(botIdx[k], topIdx[k+1], topIdx[k])
			} else {
				// End cap: reversed winding for +tangent normal.
				buf.AddTri(botIdx[k], topIdx[k+1], botIdx[k+1])
				buf.AddTri(botIdx[k], topIdx[k], topIdx[k+1])
			}
		}
	}

	addCap(samples[0], false)
	addCap(samples[len(samples)-1], true)
}

func mrodSweepBox(buf *mrodMeshBuf, samples []mrodSample, xMin, xMax, yMin, yMax, uvTileV float64, closed bool) {
	// Top face: xMin -> xMax at yMax (normal +up)
	mrodSweepStrip(buf, samples, []mrodProfileVert{
		{x: xMin, y: yMax, nx: 0, ny: 1, u: 0},
		{x: xMax, y: yMax, nx: 0, ny: 1, u: 1},
	}, uvTileV)
	// Right face: yMax -> yMin at xMax (normal +right)
	mrodSweepStrip(buf, samples, []mrodProfileVert{
		{x: xMax, y: yMax, nx: 1, ny: 0, u: 0},
		{x: xMax, y: yMin, nx: 1, ny: 0, u: 1},
	}, uvTileV)
	// Bottom face: xMax -> xMin at yMin (normal -up)
	mrodSweepStrip(buf, samples, []mrodProfileVert{
		{x: xMax, y: yMin, nx: 0, ny: -1, u: 0},
		{x: xMin, y: yMin, nx: 0, ny: -1, u: 1},
	}, uvTileV)
	// Left face: yMin -> yMax at xMin (normal -right)
	mrodSweepStrip(buf, samples, []mrodProfileVert{
		{x: xMin, y: yMin, nx: -1, ny: 0, u: 0},
		{x: xMin, y: yMax, nx: -1, ny: 0, u: 1},
	}, uvTileV)

	if !closed {
		addBoxCap := func(s mrodSample, isEnd bool) {
			norm := s.tangent.Scale(-1)
			if isEnd {
				norm = s.tangent
			}
			bl := buf.AddVertex(s.pos.Add(s.right.Scale(xMin)).Add(s.up.Scale(yMin)), norm, 0, 0)
			br := buf.AddVertex(s.pos.Add(s.right.Scale(xMax)).Add(s.up.Scale(yMin)), norm, 1, 0)
			tr := buf.AddVertex(s.pos.Add(s.right.Scale(xMax)).Add(s.up.Scale(yMax)), norm, 1, 1)
			tl := buf.AddVertex(s.pos.Add(s.right.Scale(xMin)).Add(s.up.Scale(yMax)), norm, 0, 1)
			if !isEnd {
				buf.AddTri(bl, br, tr)
				buf.AddTri(bl, tr, tl)
			} else {
				buf.AddTri(bl, tr, br)
				buf.AddTri(bl, tl, tr)
			}
		}
		addBoxCap(samples[0], false)
		addBoxCap(samples[len(samples)-1], true)
	}
}

// BuildMeshRoad constructs a deterministic procedural road scene model according to opts.
func BuildMeshRoad(opts MeshRoadOptions) (*scenemodel.Built, MeshRoadReport, error) {
	cfg, err := mrodNormalizeOptions(opts)
	if err != nil {
		return nil, MeshRoadReport{}, err
	}

	samples, arcLen, err := mrodSampleSpline(cfg.points, cfg.stepsPerSegment, cfg.closed)
	if err != nil {
		return nil, MeshRoadReport{}, err
	}

	halfW := cfg.width * 0.5

	// Build top road surface profile (2 verts when flat, 5 verts when cambered).
	topDivs := 1
	if cfg.camber > 0 {
		topDivs = 4
	}
	topProfile := make([]mrodProfileVert, topDivs+1)
	for k := 0; k <= topDivs; k++ {
		u := float64(k) / float64(topDivs)
		s := 2.0*u - 1.0 // in [-1, 1]
		x := s * halfW
		y := cfg.camber * (1.0 - s*s)
		// Derivative dy/dx = -2 * camber * s / halfW; outward normal ~ (-dy/dx, 1).
		dydx := -2.0 * cfg.camber * s / halfW
		nLen := math.Hypot(-dydx, 1.0)
		topProfile[k] = mrodProfileVert{
			x:  x,
			y:  y,
			nx: -dydx / nLen,
			ny: 1.0 / nLen,
			u:  u,
		}
	}

	var roadBuf mrodMeshBuf
	// Road top surface.
	mrodSweepStrip(&roadBuf, samples, topProfile, cfg.uvTileV)
	// Road right slab side (y: 0 -> -thickness, normal +right).
	mrodSweepStrip(&roadBuf, samples, []mrodProfileVert{
		{x: halfW, y: 0, nx: 1, ny: 0, u: 0},
		{x: halfW, y: -cfg.thickness, nx: 1, ny: 0, u: 1},
	}, cfg.uvTileV)
	// Road underside deck (x: +halfW -> -halfW at y=-thickness, normal -up).
	mrodSweepStrip(&roadBuf, samples, []mrodProfileVert{
		{x: halfW, y: -cfg.thickness, nx: 0, ny: -1, u: 0},
		{x: -halfW, y: -cfg.thickness, nx: 0, ny: -1, u: 1},
	}, cfg.uvTileV)
	// Road left slab side (y: -thickness -> 0, normal -right).
	mrodSweepStrip(&roadBuf, samples, []mrodProfileVert{
		{x: -halfW, y: -cfg.thickness, nx: -1, ny: 0, u: 0},
		{x: -halfW, y: 0, nx: -1, ny: 0, u: 1},
	}, cfg.uvTileV)

	if !cfg.closed {
		mrodAddRoadEndCaps(&roadBuf, samples, topProfile, cfg.thickness)
	}

	roadMat := scenemodel.Material{
		Name: "road",
		BaseColor: math3d.Vec4{
			X: float32(cfg.color[0]),
			Y: float32(cfg.color[1]),
			Z: float32(cfg.color[2]),
			W: 1.0,
		},
		Roughness:   0.88,
		Metallic:    0.0,
		AlphaMode:   render3d.AlphaOpaque,
		DoubleSided: false,
	}

	parts := []scenemodel.Part{{
		Mesh: render3d.Mesh{
			Positions: roadBuf.positions,
			Normals:   roadBuf.normals,
			UVs:       roadBuf.uvs,
			Indices:   roadBuf.indices,
		},
		MeshID:     0,
		MaterialID: 0,
		Material:   roadMat,
	}}

	totalVerts := len(roadBuf.positions)
	totalTris := len(roadBuf.indices) / 3
	bMin, bMax := mrodComputeBounds(roadBuf.positions)

	if cfg.curbs {
		var curbBuf mrodMeshBuf
		// Left sidewalk curb: x in [-halfW - curbWidth, -halfW], y in [-thickness, curbHeight].
		mrodSweepBox(&curbBuf, samples, -halfW-mrodCurbWidth, -halfW, -cfg.thickness, mrodCurbHeight, cfg.uvTileV, cfg.closed)
		// Right sidewalk curb: x in [halfW, halfW + curbWidth], y in [-thickness, curbHeight].
		mrodSweepBox(&curbBuf, samples, halfW, halfW+mrodCurbWidth, -cfg.thickness, mrodCurbHeight, cfg.uvTileV, cfg.closed)

		curbMat := scenemodel.Material{
			Name: "curb",
			BaseColor: math3d.Vec4{
				X: float32(cfg.curbColor[0]),
				Y: float32(cfg.curbColor[1]),
				Z: float32(cfg.curbColor[2]),
				W: 1.0,
			},
			Roughness:   0.85,
			Metallic:    0.0,
			AlphaMode:   render3d.AlphaOpaque,
			DoubleSided: false,
		}

		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: curbBuf.positions,
				Normals:   curbBuf.normals,
				UVs:       curbBuf.uvs,
				Indices:   curbBuf.indices,
			},
			MeshID:     1,
			MaterialID: 1,
			Material:   curbMat,
		})

		totalVerts += len(curbBuf.positions)
		totalTris += len(curbBuf.indices) / 3
		cMin, cMax := mrodComputeBounds(curbBuf.positions)
		bMin, bMax = mrodMergeBounds(bMin, bMax, cMin, cMax)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("road")
	if err := root.AddChild(node); err != nil {
		return nil, MeshRoadReport{}, fmt.Errorf("gen mesh road: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"road": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "road",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshRoadReport{
		Preset:        cfg.preset,
		ControlPoints: len(cfg.points),
		PathSamples:   len(samples),
		Width:         cfg.width,
		ArcLength:     arcLen,
		Closed:        cfg.closed,
		Curbs:         cfg.curbs,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		BoundsMin:     mrodCleanVec3(bMin),
		BoundsMax:     mrodCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshRoadGLB generates a procedural road mesh and writes it atomically to outPath.
func WriteMeshRoadGLB(outPath string, opts MeshRoadOptions) (MeshRoadReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshRoadReport{}, errors.New("gen mesh road: output path is required")
	}

	built, rep, err := BuildMeshRoad(opts)
	if err != nil {
		return MeshRoadReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshRoadReport{}, fmt.Errorf("gen mesh road: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRoadReport{}, fmt.Errorf("gen mesh road: mkdir: %w", err)
	}
	if err := mrodWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRoadReport{}, fmt.Errorf("gen mesh road: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mrodComputeBounds(pos []math3d.Vec3) ([3]float64, [3]float64) {
	if len(pos) == 0 {
		return [3]float64{}, [3]float64{}
	}
	bMin := [3]float64{float64(pos[0].X), float64(pos[0].Y), float64(pos[0].Z)}
	bMax := bMin
	for _, p := range pos[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < bMin[0] {
			bMin[0] = x
		}
		if y < bMin[1] {
			bMin[1] = y
		}
		if z < bMin[2] {
			bMin[2] = z
		}
		if x > bMax[0] {
			bMax[0] = x
		}
		if y > bMax[1] {
			bMax[1] = y
		}
		if z > bMax[2] {
			bMax[2] = z
		}
	}
	return bMin, bMax
}

func mrodMergeBounds(aMin, aMax, bMin, bMax [3]float64) ([3]float64, [3]float64) {
	var oMin, oMax [3]float64
	for i := 0; i < 3; i++ {
		oMin[i] = math.Min(aMin[i], bMin[i])
		oMax[i] = math.Max(aMax[i], bMax[i])
	}
	return oMin, oMax
}

func mrodCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrodCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrodCleanZero(v[0]), mrodCleanZero(v[1]), mrodCleanZero(v[2])}
}

func mrodIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrodParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mrodSRGBToLinear(float64(r) / 255.0),
		mrodSRGBToLinear(float64(g) / 255.0),
		mrodSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrodSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mrodWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshroad-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
