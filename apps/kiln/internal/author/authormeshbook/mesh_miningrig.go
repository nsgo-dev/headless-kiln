package authormeshbook

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mmngPresetBucketwheel = "bucketwheel"
	mmngPresetHeadframe   = "headframe"
	mmngPresetDrillrig    = "drillrig"
	mmngPresetScifi       = "scifi"
	mmngPresetStampmill   = "stampmill"

	mmngDefaultPreset    = mmngPresetBucketwheel
	mmngDefaultBoomAngle = 14.0
	mmngDefaultSegments  = 16
	mmngDefaultSeed      = int64(1)

	mmngMinDim         = 1.0
	mmngMaxDim         = 120.0
	mmngMinWheelRadius = 0.2
	mmngMaxWheelRadius = 25.0
	mmngMinBoomAngle   = -30.0
	mmngMaxBoomAngle   = 75.0
	mmngMinBuckets     = 4
	mmngMaxBuckets     = 32
	mmngMinSegments    = 6
	mmngMaxSegments    = 48
	mmngEps            = 1e-12
)

// MeshMiningrigOptions configures BuildMeshMiningrig and WriteMeshMiningrigGLB.
type MeshMiningrigOptions struct {
	// Preset selects the mining rig archetype: "bucketwheel", "headframe",
	// "drillrig", "scifi", or "stampmill" (default "bucketwheel").
	Preset string
	// Length is the overall rig length in meters (0 uses preset default).
	Length float64
	// Width is the overall rig width in meters (0 uses preset default).
	Width float64
	// Height is the overall rig height in meters (0 uses preset default).
	Height float64
	// WheelRadius is the bucket wheel, sheave pulley, drill head, plasma collar,
	// or drive flywheel radius in meters (0 uses preset default).
	WheelRadius float64
	// BoomAngle is the boom, backstay, mast, or chute elevation angle in degrees
	// (default 14).
	BoomAngle float64
	// Buckets is the count of digging buckets, pulley spokes, drill cutters,
	// ore storage pods, or crusher stamps (0 uses preset default).
	Buckets int
	// Segments is the radial tessellation segment count for cylinders and wheels
	// (6..48, default 16).
	Segments int
	// Seed controls deterministic phase and detail variation (default 1).
	Seed int64
	// SteelColor is the primary structural steel or timber truss sRGB #RRGGBB color.
	SteelColor string
	// PaintColor is the painted superstructure, body, or shed sRGB #RRGGBB color.
	PaintColor string
	// AccentColor is the safety-yellow handrail or trim sRGB #RRGGBB color.
	AccentColor string
	// TrackColor is the dark forged-steel buckets, tracks, cables, or stamps sRGB #RRGGBB color.
	TrackColor string
	// GlowColor is the emissive floodlight, beacon, or plasma beam sRGB #RRGGBB color.
	GlowColor string
}

// DefaultMeshMiningrigOptions returns the default procedural mining rig generator options.
func DefaultMeshMiningrigOptions() MeshMiningrigOptions {
	return MeshMiningrigOptions{
		Preset:    mmngDefaultPreset,
		BoomAngle: mmngDefaultBoomAngle,
		Segments:  mmngDefaultSegments,
		Seed:      mmngDefaultSeed,
	}
}

// MeshMiningrigReport summarizes a BuildMeshMiningrig or WriteMeshMiningrigGLB run.
type MeshMiningrigReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	BoomAngle   float64    `json:"boomAngle"`
	Buckets     int        `json:"buckets"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	SteelColor  string     `json:"steelColor"`
	PaintColor  string     `json:"paintColor"`
	AccentColor string     `json:"accentColor"`
	TrackColor  string     `json:"trackColor"`
	GlowColor   string     `json:"glowColor"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmngPresetDefaults struct {
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	buckets     int
	steelHex    string
	paintHex    string
	accentHex   string
	trackHex    string
	glowHex     string
}

func mmngDefaultsForPreset(preset string) mmngPresetDefaults {
	switch preset {
	case mmngPresetHeadframe:
		return mmngPresetDefaults{
			length:      12.0,
			width:       9.0,
			height:      18.0,
			wheelRadius: 2.2,
			buckets:     12,
			steelHex:    "#58616b",
			paintHex:    "#9c3b28",
			accentHex:   "#e6b822",
			trackHex:    "#282b30",
			glowHex:     "#ffaa44",
		}
	case mmngPresetDrillrig:
		return mmngPresetDefaults{
			length:      10.0,
			width:       4.2,
			height:      13.5,
			wheelRadius: 0.45,
			buckets:     8,
			steelHex:    "#4d5660",
			paintHex:    "#d97c1a",
			accentHex:   "#f2c922",
			trackHex:    "#26292e",
			glowHex:     "#ffeeaa",
		}
	case mmngPresetScifi:
		return mmngPresetDefaults{
			length:      11.0,
			width:       11.0,
			height:      12.0,
			wheelRadius: 1.8,
			buckets:     6,
			steelHex:    "#3a4654",
			paintHex:    "#2c6b8f",
			accentHex:   "#e89c24",
			trackHex:    "#1f242b",
			glowHex:     "#22e5ff",
		}
	case mmngPresetStampmill:
		return mmngPresetDefaults{
			length:      11.0,
			width:       7.5,
			height:      9.5,
			wheelRadius: 1.4,
			buckets:     5,
			steelHex:    "#6e4e35",
			paintHex:    "#7d6a58",
			accentHex:   "#c99838",
			trackHex:    "#2b2b2f",
			glowHex:     "#ffaa44",
		}
	default: // bucketwheel
		return mmngPresetDefaults{
			length:      28.0,
			width:       9.0,
			height:      14.0,
			wheelRadius: 3.2,
			buckets:     12,
			steelHex:    "#4a5562",
			paintHex:    "#d99a1e",
			accentHex:   "#f2c922",
			trackHex:    "#2b2e33",
			glowHex:     "#ffdd88",
		}
	}
}

type mmngNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	wheelRadius float64
	boomAngle   float64
	buckets     int
	segments    int
	seed        int64
	steelHex    string
	paintHex    string
	accentHex   string
	trackHex    string
	glowHex     string
	steelLin    math3d.Vec4
	paintLin    math3d.Vec4
	accentLin   math3d.Vec4
	trackLin    math3d.Vec4
	glowLin     math3d.Vec4
}

func mmngIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmngCleanZero64(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmngCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmngCleanZero64(v[0]), mmngCleanZero64(v[1]), mmngCleanZero64(v[2])}
}

func mmngParseHexColor(raw, field string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return "", math3d.Vec4{}, diag.Usagef("-%s must be #RRGGBB, got %q", field, raw)
	}
	lin := SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return "#" + strings.ToLower(s[1:]), math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: 1.0,
	}, nil
}

func mmngNormalizeOptions(opts MeshMiningrigOptions) (mmngNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmngDefaultPreset
	}
	switch preset {
	case mmngPresetBucketwheel, mmngPresetHeadframe, mmngPresetDrillrig, mmngPresetScifi, mmngPresetStampmill:
	default:
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: unsupported preset %q (want bucketwheel, headframe, drillrig, scifi, or stampmill)", opts.Preset)
	}

	def := mmngDefaultsForPreset(preset)

	length := opts.Length
	if !mmngIsFinite(length) {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: length must be finite, got %v", opts.Length)
	}
	if length == 0 {
		length = def.length
	}
	if length < mmngMinDim || length > mmngMaxDim {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: length must be in [%g, %g], got %v", mmngMinDim, mmngMaxDim, length)
	}

	width := opts.Width
	if !mmngIsFinite(width) {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: width must be finite, got %v", opts.Width)
	}
	if width == 0 {
		width = def.width
	}
	if width < mmngMinDim || width > mmngMaxDim {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: width must be in [%g, %g], got %v", mmngMinDim, mmngMaxDim, width)
	}

	height := opts.Height
	if !mmngIsFinite(height) {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: height must be finite, got %v", opts.Height)
	}
	if height == 0 {
		height = def.height
	}
	if height < mmngMinDim || height > mmngMaxDim {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: height must be in [%g, %g], got %v", mmngMinDim, mmngMaxDim, height)
	}

	wheelRadius := opts.WheelRadius
	if !mmngIsFinite(wheelRadius) {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: wheel-radius must be finite, got %v", opts.WheelRadius)
	}
	if wheelRadius == 0 {
		wheelRadius = def.wheelRadius
	}
	if wheelRadius < mmngMinWheelRadius || wheelRadius > mmngMaxWheelRadius {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: wheel-radius must be in [%g, %g], got %v", mmngMinWheelRadius, mmngMaxWheelRadius, wheelRadius)
	}

	boomAngle := opts.BoomAngle
	if !mmngIsFinite(boomAngle) || boomAngle < mmngMinBoomAngle || boomAngle > mmngMaxBoomAngle {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: boom-angle must be finite and in [%g, %g], got %v", mmngMinBoomAngle, mmngMaxBoomAngle, opts.BoomAngle)
	}

	buckets := opts.Buckets
	if buckets == 0 {
		buckets = def.buckets
	}
	if buckets < mmngMinBuckets || buckets > mmngMaxBuckets {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: buckets must be in [%d, %d], got %d", mmngMinBuckets, mmngMaxBuckets, buckets)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mmngDefaultSegments
	}
	if segments < mmngMinSegments || segments > mmngMaxSegments {
		return mmngNormalizedOpts{}, fmt.Errorf("gen mesh miningrig: segments must be in [%d, %d], got %d", mmngMinSegments, mmngMaxSegments, segments)
	}

	rawSteel := strings.TrimSpace(opts.SteelColor)
	if rawSteel == "" {
		rawSteel = def.steelHex
	}
	steelHex, steelLin, err := mmngParseHexColor(rawSteel, "steel-color")
	if err != nil {
		return mmngNormalizedOpts{}, err
	}

	rawPaint := strings.TrimSpace(opts.PaintColor)
	if rawPaint == "" {
		rawPaint = def.paintHex
	}
	paintHex, paintLin, err := mmngParseHexColor(rawPaint, "paint-color")
	if err != nil {
		return mmngNormalizedOpts{}, err
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = def.accentHex
	}
	accentHex, accentLin, err := mmngParseHexColor(rawAccent, "accent-color")
	if err != nil {
		return mmngNormalizedOpts{}, err
	}

	rawTrack := strings.TrimSpace(opts.TrackColor)
	if rawTrack == "" {
		rawTrack = def.trackHex
	}
	trackHex, trackLin, err := mmngParseHexColor(rawTrack, "track-color")
	if err != nil {
		return mmngNormalizedOpts{}, err
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = def.glowHex
	}
	glowHex, glowLin, err := mmngParseHexColor(rawGlow, "glow-color")
	if err != nil {
		return mmngNormalizedOpts{}, err
	}

	return mmngNormalizedOpts{
		preset:      preset,
		length:      length,
		width:       width,
		height:      height,
		wheelRadius: wheelRadius,
		boomAngle:   boomAngle,
		buckets:     buckets,
		segments:    segments,
		seed:        opts.Seed,
		steelHex:    steelHex,
		paintHex:    paintHex,
		accentHex:   accentHex,
		trackHex:    trackHex,
		glowHex:     glowHex,
		steelLin:    steelLin,
		paintLin:    paintLin,
		accentLin:   accentLin,
		trackLin:    trackLin,
		glowLin:     glowLin,
	}, nil
}

// mmngRNG is a deterministic splitmix64 PRNG.
type mmngRNG struct {
	state uint64
}

func mmngNewRNG(seed int64) *mmngRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmngRNG{state: s}
}

func (r *mmngRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmngRNG) Unit() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

func (r *mmngRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Unit()
}

type mmngVec3 struct {
	x, y, z float64
}

func mmngV(x, y, z float64) mmngVec3 {
	return mmngVec3{x: x, y: y, z: z}
}

func (a mmngVec3) Add(b mmngVec3) mmngVec3 {
	return mmngVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func (a mmngVec3) Sub(b mmngVec3) mmngVec3 {
	return mmngVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func (a mmngVec3) Scale(s float64) mmngVec3 {
	return mmngVec3{a.x * s, a.y * s, a.z * s}
}

func (a mmngVec3) Dot(b mmngVec3) float64 {
	return a.x*b.x + a.y*b.y + a.z*b.z
}

func (a mmngVec3) Cross(b mmngVec3) mmngVec3 {
	return mmngVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func (a mmngVec3) Length() float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func (a mmngVec3) Normalize() mmngVec3 {
	l := a.Length()
	if l < mmngEps {
		return mmngVec3{0, 1, 0}
	}
	return mmngVec3{a.x / l, a.y / l, a.z / l}
}

func mmngLerpV(a, b mmngVec3, t float64) mmngVec3 {
	return mmngVec3{
		a.x + (b.x-a.x)*t,
		a.y + (b.y-a.y)*t,
		a.z + (b.z-a.z)*t,
	}
}

// mmngBasisFromAxis builds a right-handed orthonormal basis (u, v, axis) where u x v = axis.
func mmngBasisFromAxis(axis mmngVec3) (mmngVec3, mmngVec3, mmngVec3) {
	w := axis.Normalize()
	ref := mmngV(0, 1, 0)
	if math.Abs(w.y) > 0.92 {
		ref = mmngV(1, 0, 0)
	}
	u := ref.Cross(w).Normalize()
	v := w.Cross(u).Normalize()
	return u, v, w
}

// mmngSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mmngSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmngSubmesh) AddVertex(p, n mmngVec3, u, v float64) uint32 {
	nn := n.Normalize()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmngSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmngSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func (m *mmngSubmesh) ShiftY(dy float64) {
	if math.Abs(dy) < 1e-12 {
		return
	}
	fdy := float32(dy)
	for i := range m.positions {
		m.positions[i].Y += fdy
	}
}

func (m *mmngSubmesh) AddOrientedBox(center, ax, ay, az mmngVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(x, y, z float64) mmngVec3 {
		return center.Add(ax.Scale(x)).Add(ay.Scale(y)).Add(az.Scale(z))
	}
	face := func(p0, p1, p2, p3, n mmngVec3, su, sv float64) {
		i0 := m.AddVertex(p0, n, 0, 0)
		i1 := m.AddVertex(p1, n, su, 0)
		i2 := m.AddVertex(p2, n, su, sv)
		i3 := m.AddVertex(p3, n, 0, sv)
		m.AddQuad(i0, i1, i2, i3)
	}
	// +Z
	face(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az, sx, sy)
	// -Z
	face(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), az.Scale(-1), sx, sy)
	// +X
	face(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), ax, sz, sy)
	// -X
	face(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), ax.Scale(-1), sz, sy)
	// +Y
	face(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), ay, sx, sz)
	// -Y
	face(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), ay.Scale(-1), sx, sz)
}

func (m *mmngSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	m.AddOrientedBox(mmngV(cx, cy, cz), mmngV(1, 0, 0), mmngV(0, 1, 0), mmngV(0, 0, 1), sx, sy, sz)
}

func (m *mmngSubmesh) AddBeam(p0, p1 mmngVec3, width, height float64) {
	d := p1.Sub(p0)
	length := d.Length()
	if length < 1e-6 || width <= 0 || height <= 0 {
		return
	}
	u, v, w := mmngBasisFromAxis(d)
	center := mmngLerpV(p0, p1, 0.5)
	m.AddOrientedBox(center, u, v, w, width, height, length)
}

func (m *mmngSubmesh) AddCylinder(p0, p1 mmngVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	d := p1.Sub(p0)
	length := d.Length()
	if length < 1e-6 || (r0 <= 0 && r1 <= 0) {
		return
	}
	if segs < 4 {
		segs = 4
	}
	u, v, axis := mmngBasisFromAxis(d)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := u.Scale(ca).Add(v.Scale(sa))
		n := rad.Add(axis.Scale(slope)).Normalize()
		q0 := p0.Add(rad.Scale(r0))
		q1 := p1.Add(rad.Scale(r1))
		ring0[i] = m.AddVertex(q0, n, t, 0)
		ring1[i] = m.AddVertex(q1, n, t, length)
	}
	for i := 0; i < segs; i++ {
		m.AddQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-6 {
		n0 := axis.Scale(-1)
		cIdx := m.AddVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.Scale(ca).Add(v.Scale(sa))
			capRing[i] = m.AddVertex(p0.Add(rad.Scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.AddTri(cIdx, capRing[next], capRing[i])
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := axis
		cIdx := m.AddVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := u.Scale(ca).Add(v.Scale(sa))
			capRing[i] = m.AddVertex(p1.Add(rad.Scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			m.AddTri(cIdx, capRing[i], capRing[next])
		}
	}
}

func (m *mmngSubmesh) AddTorus(center, axis mmngVec3, majorR, tubeR float64, radialSegs, tubeSegs int) {
	if majorR <= 0 || tubeR <= 0 {
		return
	}
	if radialSegs < 6 {
		radialSegs = 6
	}
	if tubeSegs < 4 {
		tubeSegs = 4
	}
	u, v, w := mmngBasisFromAxis(axis)
	grid := make([][]uint32, radialSegs+1)
	for i := 0; i <= radialSegs; i++ {
		tu := float64(i) / float64(radialSegs)
		a := tu * 2.0 * math.Pi
		ca, sa := math.Cos(a), math.Sin(a)
		rad := u.Scale(ca).Add(v.Scale(sa))
		ringCenter := center.Add(rad.Scale(majorR))
		grid[i] = make([]uint32, tubeSegs+1)
		for j := 0; j <= tubeSegs; j++ {
			tv := float64(j) / float64(tubeSegs)
			b := tv * 2.0 * math.Pi
			cb, sb := math.Cos(b), math.Sin(b)
			n := rad.Scale(cb).Add(w.Scale(sb))
			p := ringCenter.Add(n.Scale(tubeR))
			grid[i][j] = m.AddVertex(p, n, tu*4.0, tv)
		}
	}
	for i := 0; i < radialSegs; i++ {
		for j := 0; j < tubeSegs; j++ {
			m.AddQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

// mmngRigMeshes groups the 6 PBR submeshes for a mining rig.
type mmngRigMeshes struct {
	steel  *mmngSubmesh
	paint  *mmngSubmesh
	accent *mmngSubmesh
	track  *mmngSubmesh
	glass  *mmngSubmesh
	glow   *mmngSubmesh
}

func mmngNewRigMeshes() *mmngRigMeshes {
	return &mmngRigMeshes{
		steel:  &mmngSubmesh{},
		paint:  &mmngSubmesh{},
		accent: &mmngSubmesh{},
		track:  &mmngSubmesh{},
		glass:  &mmngSubmesh{},
		glow:   &mmngSubmesh{},
	}
}

// mmngAddLatticeBoom builds a 4-chord tapered structural lattice truss with diagonal bracing.
func mmngAddLatticeBoom(sub *mmngSubmesh, p0, p1 mmngVec3, w0, h0, w1, h1 float64, bays int, chordT, braceT float64) {
	d := p1.Sub(p0)
	if d.Length() < 1e-4 || bays < 1 {
		return
	}
	u, v, _ := mmngBasisFromAxis(d)
	corner := func(t, sx, sy float64) mmngVec3 {
		c := mmngLerpV(p0, p1, t)
		w := w0 + (w1-w0)*t
		h := h0 + (h1-h0)*t
		return c.Add(u.Scale(sx * w * 0.5)).Add(v.Scale(sy * h * 0.5))
	}

	// 4 longitudinal chords.
	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for _, s := range signs {
		sub.AddBeam(corner(0, s[0], s[1]), corner(1, s[0], s[1]), chordT, chordT)
	}

	// Transverse frames and alternating diagonals on all 4 faces.
	for b := 0; b <= bays; b++ {
		t := float64(b) / float64(bays)
		var ring [4]mmngVec3
		for k, s := range signs {
			ring[k] = corner(t, s[0], s[1])
		}
		for k := 0; k < 4; k++ {
			sub.AddBeam(ring[k], ring[(k+1)%4], braceT, braceT)
		}
		if b < bays {
			tNext := float64(b+1) / float64(bays)
			var next [4]mmngVec3
			for k, s := range signs {
				next[k] = corner(tNext, s[0], s[1])
			}
			for k := 0; k < 4; k++ {
				k2 := (k + 1) % 4
				if (b+k)%2 == 0 {
					sub.AddBeam(ring[k], next[k2], braceT*0.85, braceT*0.85)
				} else {
					sub.AddBeam(ring[k2], next[k], braceT*0.85, braceT*0.85)
				}
			}
		}
	}
}

// mmngAddHandrailRun builds a safety handrail with posts, mid-rail, and top-rail.
func mmngAddHandrailRun(sub *mmngSubmesh, p0, p1 mmngVec3, railH float64, posts int) {
	if posts < 2 {
		posts = 2
	}
	up := mmngV(0, 1, 0)
	top0 := p0.Add(up.Scale(railH))
	top1 := p1.Add(up.Scale(railH))
	mid0 := p0.Add(up.Scale(railH * 0.52))
	mid1 := p1.Add(up.Scale(railH * 0.52))
	t := math.Max(0.035, railH*0.045)
	sub.AddBeam(top0, top1, t, t)
	sub.AddBeam(mid0, mid1, t*0.8, t*0.8)
	for i := 0; i < posts; i++ {
		f := float64(i) / float64(posts-1)
		base := mmngLerpV(p0, p1, f)
		sub.AddBeam(base, base.Add(up.Scale(railH)), t*0.85, t*0.85)
	}
}

// mmngAddCrawlerTrack adds a heavy multi-roller crawler track unit resting on Y=0.
func mmngAddCrawlerTrack(m *mmngRigMeshes, cx, cz, length, width, height float64, segs int) {
	r := height * 0.5
	span := math.Max(length-height, height*0.5)
	halfSpan := span * 0.5
	cy := r

	// Central track frame beam.
	m.steel.AddBox(cx, cy, cz, width*0.62, height*0.52, span*0.95)
	// Side armor skirts.
	m.steel.AddBox(cx-width*0.36, cy+height*0.04, cz, width*0.08, height*0.44, span*0.85)
	m.steel.AddBox(cx+width*0.36, cy+height*0.04, cz, width*0.08, height*0.44, span*0.85)

	// Front and rear drive sprockets / idlers.
	axleL := cx - width*0.48
	axleR := cx + width*0.48
	m.track.AddCylinder(mmngV(axleL, cy, cz+halfSpan), mmngV(axleR, cy, cz+halfSpan), r, r, segs, true, true)
	m.track.AddCylinder(mmngV(axleL, cy, cz-halfSpan), mmngV(axleR, cy, cz-halfSpan), r, r, segs, true, true)
	// Hub caps.
	m.steel.AddCylinder(mmngV(axleL-0.05, cy, cz+halfSpan), mmngV(axleR+0.05, cy, cz+halfSpan), r*0.42, r*0.42, segs, true, true)
	m.steel.AddCylinder(mmngV(axleL-0.05, cy, cz-halfSpan), mmngV(axleR+0.05, cy, cz-halfSpan), r*0.42, r*0.42, segs, true, true)

	// Top and bottom track belt runs.
	beltT := math.Max(0.08, height*0.14)
	m.track.AddBox(cx, beltT*0.5, cz, width, beltT, span)
	m.track.AddBox(cx, height-beltT*0.5, cz, width, beltT, span)

	// Grouser treads along top and bottom belts.
	pads := int(math.Max(6, math.Min(16, math.Round(span/(beltT*2.2)))))
	for i := 0; i < pads; i++ {
		z := cz - halfSpan + (float64(i)+0.5)/float64(pads)*span
		m.track.AddBox(cx, height+beltT*0.18, z, width*1.02, beltT*0.36, beltT*0.55)
	}

	// Lower road rollers.
	rollers := 4
	rollerR := r * 0.42
	for i := 0; i < rollers; i++ {
		z := cz - halfSpan*0.72 + float64(i)/float64(rollers-1)*span*0.72
		m.steel.AddCylinder(mmngV(cx-width*0.38, beltT+rollerR, z), mmngV(cx+width*0.38, beltT+rollerR, z), rollerR, rollerR, mmngMaxInt(6, segs/2), true, true)
	}
}

// mmngAddSpokedWheel builds an industrial spoked wheel (bucket wheel or sheave pulley).
func mmngAddSpokedWheel(rimSub, spokeSub *mmngSubmesh, center, axis mmngVec3, radius, rimWidth, rimThick float64, spokes, segs int, phase float64) {
	u, v, w := mmngBasisFromAxis(axis)
	hubR := radius * 0.22
	spokeSub.AddCylinder(center.Sub(w.Scale(rimWidth*0.65)), center.Add(w.Scale(rimWidth*0.65)), hubR, hubR, segs, true, true)

	// Outer rim and inner stiffening ring.
	rimSub.AddTorus(center, w, radius-rimThick*0.5, rimThick*0.5, segs, mmngMaxInt(6, segs/3))
	rimSub.AddTorus(center, w, radius*0.72, rimThick*0.32, segs, mmngMaxInt(6, segs/3))

	// Dual staggered spoke sets for structural depth.
	spokeT := math.Max(0.06, rimThick*0.42)
	for i := 0; i < spokes; i++ {
		ang := phase + float64(i)/float64(spokes)*2.0*math.Pi
		dir := u.Scale(math.Cos(ang)).Add(v.Scale(math.Sin(ang)))
		pInL := center.Sub(w.Scale(rimWidth * 0.35)).Add(dir.Scale(hubR * 0.8))
		pInR := center.Add(w.Scale(rimWidth * 0.35)).Add(dir.Scale(hubR * 0.8))
		pOut := center.Add(dir.Scale(radius - rimThick*0.5))
		spokeSub.AddBeam(pInL, pOut, spokeT, spokeT)
		spokeSub.AddBeam(pInR, pOut, spokeT, spokeT)
	}
}

// mmngAddOperatorCab adds a glazed industrial operator cab with roof overhang.
func mmngAddOperatorCab(m *mmngRigMeshes, cx, cy, cz, sx, sy, sz float64) {
	// Lower cab steel skirt.
	m.paint.AddBox(cx, cy-sy*0.26, cz, sx, sy*0.48, sz)
	// Roof cap with front visor overhang.
	m.paint.AddBox(cx, cy+sy*0.46, cz+sz*0.05, sx*1.06, sy*0.10, sz*1.12)
	// Corner pillars.
	pt := math.Min(sx, sz) * 0.08
	for _, dx := range []float64{-1, 1} {
		for _, dz := range []float64{-1, 1} {
			m.steel.AddBox(cx+dx*(sx*0.5-pt*0.5), cy+sy*0.18, cz+dz*(sz*0.5-pt*0.5), pt, sy*0.48, pt)
		}
	}
	// Glazed windows on all four sides.
	m.glass.AddBox(cx, cy+sy*0.18, cz+sz*0.49, sx*0.82, sy*0.42, 0.05)
	m.glass.AddBox(cx, cy+sy*0.18, cz-sz*0.49, sx*0.76, sy*0.36, 0.05)
	m.glass.AddBox(cx-sx*0.49, cy+sy*0.18, cz, 0.05, sy*0.42, sz*0.78)
	m.glass.AddBox(cx+sx*0.49, cy+sy*0.18, cz, 0.05, sy*0.42, sz*0.78)
	// Safety grab handle bar on the front edge.
	m.accent.AddBox(cx, cy-sy*0.02, cz+sz*0.53, sx*0.86, 0.06, 0.06)
}

func mmngMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// mmngBuildBucketwheel constructs a Bagger-style colossal open-pit bucket-wheel excavator.
func mmngBuildBucketwheel(cfg mmngNormalizedOpts, rng *mmngRNG, m *mmngRigMeshes) {
	L, W, H := cfg.length, cfg.width, cfg.height
	wheelR := math.Min(cfg.wheelRadius, H*0.42)
	boomRad := cfg.boomAngle * math.Pi / 180.0
	wheelPhase := rng.RangeF(0, 2.0*math.Pi)

	// 1. Multi-crawler undercarriage (3 massive crawler tracks in triangular formation).
	trackH := math.Max(0.9, H*0.11)
	trackL := math.Max(3.0, L*0.21)
	trackW := math.Max(1.0, W*0.22)
	frontZ := L * 0.09
	rearZ := -L * 0.11
	sideX := W * 0.36

	mmngAddCrawlerTrack(m, -sideX, frontZ, trackL, trackW, trackH, cfg.segments)
	mmngAddCrawlerTrack(m, sideX, frontZ, trackL, trackW, trackH, cfg.segments)
	mmngAddCrawlerTrack(m, 0, rearZ, trackL*1.05, trackW*1.15, trackH, cfg.segments)

	// Heavy triangular undercarriage bridge & central slew pedestal.
	deckY := trackH + H*0.11
	m.steel.AddBeam(mmngV(-sideX, trackH*0.85, frontZ), mmngV(sideX, trackH*0.85, frontZ), trackW*0.55, trackH*0.55)
	m.steel.AddBeam(mmngV(-sideX, trackH*0.85, frontZ), mmngV(0, trackH*0.85, rearZ), trackW*0.52, trackH*0.52)
	m.steel.AddBeam(mmngV(sideX, trackH*0.85, frontZ), mmngV(0, trackH*0.85, rearZ), trackW*0.52, trackH*0.52)
	// Slew ring turret pedestal.
	slewR := math.Min(W*0.30, L*0.12)
	m.steel.AddCylinder(mmngV(0, trackH*0.75, 0), mmngV(0, deckY, 0), slewR*1.08, slewR, cfg.segments, true, true)
	m.track.AddCylinder(mmngV(0, deckY-0.25, 0), mmngV(0, deckY+0.15, 0), slewR*1.04, slewR*1.04, cfg.segments, false, false)

	// 2. Rotating Superstructure & Machinery House.
	houseL := L * 0.28
	houseW := W * 0.62
	houseH := H * 0.22
	houseBaseY := deckY + 0.15
	// Main turntable deck plate.
	m.steel.AddBox(0, houseBaseY+0.25, 0, houseW*1.22, 0.5, houseL*1.15)
	// Painted machinery house.
	m.paint.AddBox(0, houseBaseY+0.5+houseH*0.5, -houseL*0.06, houseW, houseH, houseL*0.86)
	// Roof vents & exhaust stacks.
	for _, dx := range []float64{-houseW * 0.25, houseW * 0.25} {
		m.steel.AddCylinder(
			mmngV(dx, houseBaseY+0.5+houseH, -houseL*0.2),
			mmngV(dx, houseBaseY+0.5+houseH+H*0.10, -houseL*0.2),
			0.22, 0.18, mmngMaxInt(8, cfg.segments/2), false, true,
		)
	}
	// Safety handrails around superstructure deck perimeter.
	railY := houseBaseY + 0.5
	railH := math.Max(0.85, H*0.075)
	hx := houseW * 0.59
	hz := houseL * 0.55
	mmngAddHandrailRun(m.accent, mmngV(-hx, railY, -hz), mmngV(-hx, railY, hz), railH, 5)
	mmngAddHandrailRun(m.accent, mmngV(hx, railY, -hz), mmngV(hx, railY, hz), railH, 5)
	mmngAddHandrailRun(m.accent, mmngV(-hx, railY, -hz), mmngV(hx, railY, -hz), railH, 4)

	// Elevated Operator Cab on front-right.
	cabW := math.Max(1.4, W*0.22)
	cabH := math.Max(1.5, H*0.16)
	cabL := math.Max(1.8, L*0.09)
	mmngAddOperatorCab(m, houseW*0.36, houseBaseY+0.5+houseH*0.65, houseL*0.42, cabW, cabH, cabL)

	// 3. Central A-Frame Gantry Pylon.
	pylonTopY := H * 0.96
	pylonTop := mmngV(0, pylonTopY, 0)
	pylonW := houseW * 0.42
	pylonZ := houseL * 0.24
	pBaseY := houseBaseY + 0.5 + houseH*0.6
	// 4 angled pylon legs.
	m.steel.AddBeam(mmngV(-pylonW, pBaseY, pylonZ), mmngV(-pylonW*0.22, pylonTopY, 0), 0.34, 0.34)
	m.steel.AddBeam(mmngV(pylonW, pBaseY, pylonZ), mmngV(pylonW*0.22, pylonTopY, 0), 0.34, 0.34)
	m.steel.AddBeam(mmngV(-pylonW, pBaseY, -pylonZ), mmngV(-pylonW*0.22, pylonTopY, 0), 0.34, 0.34)
	m.steel.AddBeam(mmngV(pylonW, pBaseY, -pylonZ), mmngV(pylonW*0.22, pylonTopY, 0), 0.34, 0.34)
	// Crown crossbar & aviation warning beacon.
	m.paint.AddBox(0, pylonTopY, 0, pylonW*0.7, 0.55, 0.75)
	m.glow.AddCylinder(mmngV(0, pylonTopY+0.28, 0), mmngV(0, pylonTopY+0.78, 0), 0.20, 0.16, mmngMaxInt(8, cfg.segments/2), false, true)

	// 4. Front Bucket-Wheel Lattice Boom (+Z).
	boomPivot := mmngV(0, houseBaseY+0.5+houseH*0.48, houseL*0.34)
	boomLen := L * 0.48
	boomTip := mmngV(
		0,
		math.Max(wheelR+0.5, boomPivot.y+math.Sin(boomRad)*boomLen),
		boomPivot.z+math.Cos(boomRad)*boomLen,
	)
	mmngAddLatticeBoom(m.steel, boomPivot, boomTip, W*0.26, H*0.16, W*0.14, H*0.10, 7, 0.22, 0.12)
	// Conveyor belt trough running along top of front boom.
	m.track.AddBeam(boomPivot.Add(mmngV(0, H*0.04, 0)), boomTip.Add(mmngV(0, H*0.03, 0)), W*0.14, 0.14)
	// Safety handrail along right side of front boom.
	mmngAddHandrailRun(m.accent, boomPivot.Add(mmngV(W*0.13, H*0.08, 0)), boomTip.Add(mmngV(W*0.07, H*0.05, 0)), railH*0.8, 7)

	// Suspension cables from pylon crown to front boom tip.
	m.track.AddCylinder(mmngV(-pylonW*0.22, pylonTopY, 0), boomTip.Add(mmngV(-W*0.06, H*0.05, 0)), 0.06, 0.06, 6, false, false)
	m.track.AddCylinder(mmngV(pylonW*0.22, pylonTopY, 0), boomTip.Add(mmngV(W*0.06, H*0.05, 0)), 0.06, 0.06, 6, false, false)
	// Work floodlights mounted near boom tip.
	m.glow.AddBox(-W*0.09, boomTip.y-0.25, boomTip.z-0.8, 0.35, 0.22, 0.18)
	m.glow.AddBox(W*0.09, boomTip.y-0.25, boomTip.z-0.8, 0.35, 0.22, 0.18)

	// 5. Giant Spoked Digging Wheel with Scoop Buckets.
	wheelCenter := boomTip.Add(mmngV(0, 0, wheelR*0.25))
	rimW := math.Max(0.55, wheelR*0.24)
	rimT := math.Max(0.18, wheelR*0.09)
	mmngAddSpokedWheel(m.paint, m.steel, wheelCenter, mmngV(1, 0, 0), wheelR, rimW, rimT, mmngMaxInt(6, cfg.buckets/2), cfg.segments, wheelPhase)

	// Forged-steel digging scoop buckets around perimeter.
	bucketW := rimW * 1.15
	bucketD := math.Max(0.38, wheelR*0.22)
	bucketH := math.Max(0.36, wheelR*0.20)
	for i := 0; i < cfg.buckets; i++ {
		ang := wheelPhase + float64(i)/float64(cfg.buckets)*2.0*math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		rad := mmngV(0, cy, sz)
		tang := mmngV(0, -sz, cy)
		bCenter := wheelCenter.Add(rad.Scale(wheelR + bucketH*0.35))
		// Scoop body.
		m.track.AddOrientedBox(bCenter, mmngV(1, 0, 0), rad, tang, bucketW, bucketH, bucketD)
		// Digging lip / teeth on leading edge.
		lipPos := bCenter.Add(tang.Scale(bucketD * 0.55)).Add(rad.Scale(bucketH * 0.25))
		m.accent.AddOrientedBox(lipPos, mmngV(1, 0, 0), rad, tang, bucketW*0.92, bucketH*0.25, bucketD*0.22)
	}

	// 6. Rear Counterweight Truss Boom (-Z) & Ballast Blocks.
	cwPivot := mmngV(0, houseBaseY+0.5+houseH*0.52, -houseL*0.42)
	cwTip := mmngV(0, cwPivot.y+H*0.10, -L*0.38)
	mmngAddLatticeBoom(m.steel, cwPivot, cwTip, W*0.26, H*0.14, W*0.22, H*0.12, 5, 0.20, 0.11)
	// Counterweight ballast housing.
	m.paint.AddBox(cwTip.x, cwTip.y-H*0.04, cwTip.z-0.6, W*0.44, H*0.18, L*0.09)
	m.accent.AddBox(cwTip.x, cwTip.y-H*0.04, cwTip.z-0.6-L*0.048, W*0.44, H*0.05, 0.08)
	// Rear tension cables.
	m.track.AddCylinder(mmngV(-pylonW*0.22, pylonTopY, 0), cwTip.Add(mmngV(-W*0.10, H*0.06, 0)), 0.06, 0.06, 6, false, false)
	m.track.AddCylinder(mmngV(pylonW*0.22, pylonTopY, 0), cwTip.Add(mmngV(W*0.10, H*0.06, 0)), 0.06, 0.06, 6, false, false)

	// 7. Side-Rear Conveyor Discharge Arm (-X, -Z).
	discStart := mmngV(-houseW*0.45, houseBaseY+0.5+houseH*0.35, -houseL*0.15)
	discEnd := mmngV(-W*0.95, houseBaseY+H*0.22, -L*0.28)
	mmngAddLatticeBoom(m.steel, discStart, discEnd, W*0.12, H*0.08, W*0.09, H*0.06, 4, 0.14, 0.08)
	m.track.AddBeam(discStart.Add(mmngV(0, 0.2, 0)), discEnd.Add(mmngV(0, 0.15, 0)), W*0.09, 0.10)
	m.track.AddCylinder(pylonTop, discEnd.Add(mmngV(0, 0.3, 0)), 0.045, 0.045, 6, false, false)
	// Discharge chute funnel.
	m.paint.AddCylinder(discEnd.Add(mmngV(0, 0.1, 0)), discEnd.Sub(mmngV(0, 1.0, 0)), 0.55, 0.36, mmngMaxInt(8, cfg.segments/2), false, false)
}

// mmngBuildHeadframe constructs a historic mine-shaft A-frame winding tower with twin crown sheave pulleys.
func mmngBuildHeadframe(cfg mmngNormalizedOpts, rng *mmngRNG, m *mmngRigMeshes) {
	L, W, H := cfg.length, cfg.width, cfg.height
	sheaveR := math.Min(cfg.wheelRadius, H*0.22)
	backstayRad := math.Max(15.0, math.Min(45.0, cfg.boomAngle+12.0)) * math.Pi / 180.0
	wheelPhase := rng.RangeF(0, 2.0*math.Pi)
	cageOffset := rng.RangeF(0.22, 0.48)

	towerW := W * 0.42
	towerD := math.Min(W*0.42, L*0.36)
	crownY := H - sheaveR*1.15
	shaftZ := L * 0.18

	// 1. Concrete/Steel Shaft Collar Base.
	collarH := math.Max(0.45, H*0.035)
	m.steel.AddBox(0, collarH*0.5, shaftZ, towerW*1.35, collarH, towerD*1.35)
	// Dark shaft opening recessed plate.
	m.track.AddBox(0, collarH+0.04, shaftZ, towerW*0.78, 0.08, towerD*0.72)

	// 2. Main Vertical 4-Post Lattice Guide Tower.
	towerP0 := mmngV(0, collarH, shaftZ)
	towerP1 := mmngV(0, crownY, shaftZ)
	mmngAddLatticeBoom(m.steel, towerP0, towerP1, towerW, towerD, towerW*0.82, towerD*0.82, 6, 0.24, 0.13)

	// Mid-level inspection deck & safety handrails.
	midY := crownY * 0.52
	m.steel.AddBox(0, midY, shaftZ, towerW*1.15, 0.22, towerD*1.15)
	railH := math.Max(0.9, H*0.055)
	mmngAddHandrailRun(m.accent, mmngV(-towerW*0.56, midY+0.11, shaftZ+towerD*0.56), mmngV(towerW*0.56, midY+0.11, shaftZ+towerD*0.56), railH, 4)
	mmngAddHandrailRun(m.accent, mmngV(towerW*0.56, midY+0.11, shaftZ-towerD*0.56), mmngV(towerW*0.56, midY+0.11, shaftZ+towerD*0.56), railH, 4)

	// 3. Crown Sheave Machinery Deck & Twin Giant Spoked Sheave Pulley Wheels.
	m.steel.AddBox(0, crownY, shaftZ, towerW*1.25, 0.35, towerD*1.25)
	mmngAddHandrailRun(m.accent, mmngV(-towerW*0.60, crownY+0.18, shaftZ+towerD*0.60), mmngV(towerW*0.60, crownY+0.18, shaftZ+towerD*0.60), railH, 4)
	mmngAddHandrailRun(m.accent, mmngV(-towerW*0.60, crownY+0.18, shaftZ-towerD*0.60), mmngV(towerW*0.60, crownY+0.18, shaftZ-towerD*0.60), railH, 4)
	mmngAddHandrailRun(m.accent, mmngV(-towerW*0.60, crownY+0.18, shaftZ-towerD*0.60), mmngV(-towerW*0.60, crownY+0.18, shaftZ+towerD*0.60), railH, 4)
	mmngAddHandrailRun(m.accent, mmngV(towerW*0.60, crownY+0.18, shaftZ-towerD*0.60), mmngV(towerW*0.60, crownY+0.18, shaftZ+towerD*0.60), railH, 4)

	sheaveY := crownY + sheaveR*0.65
	sheaveSep := towerW * 0.24
	for _, dx := range []float64{-sheaveSep, sheaveSep} {
		// Pillow-block axle pedestals.
		m.steel.AddBox(dx-0.25, crownY+sheaveR*0.32, shaftZ, 0.22, sheaveR*0.64, 0.55)
		m.steel.AddBox(dx+0.25, crownY+sheaveR*0.32, shaftZ, 0.22, sheaveR*0.64, 0.55)
		// Giant spoked sheave wheel.
		mmngAddSpokedWheel(m.paint, m.steel, mmngV(dx, sheaveY, shaftZ), mmngV(1, 0, 0), sheaveR, 0.28, math.Max(0.14, sheaveR*0.09), cfg.buckets, cfg.segments, wheelPhase)
	}
	// Crown gantry arch & aviation beacon above sheaves.
	beaconY := sheaveY + sheaveR + 0.45
	m.steel.AddBeam(mmngV(-towerW*0.42, crownY+0.18, shaftZ), mmngV(-towerW*0.42, beaconY, shaftZ), 0.18, 0.18)
	m.steel.AddBeam(mmngV(towerW*0.42, crownY+0.18, shaftZ), mmngV(towerW*0.42, beaconY, shaftZ), 0.18, 0.18)
	m.steel.AddBeam(mmngV(-towerW*0.45, beaconY, shaftZ), mmngV(towerW*0.45, beaconY, shaftZ), 0.22, 0.22)
	m.glow.AddCylinder(mmngV(0, beaconY+0.11, shaftZ), mmngV(0, beaconY+0.55, shaftZ), 0.18, 0.14, mmngMaxInt(8, cfg.segments/2), false, true)

	// 4. Inclined A-Frame Backstay Legs bracing toward Hoist House (-Z).
	backZ := shaftZ - math.Min(L*0.68, crownY*math.Tan(backstayRad)*0.65)
	footW := towerW * 0.65
	for _, side := range []float64{-1, 1} {
		topPt := mmngV(side*towerW*0.38, crownY, shaftZ-towerD*0.35)
		botPt := mmngV(side*footW, 0.25, backZ)
		m.steel.AddBeam(topPt, botPt, 0.36, 0.36)
		// Footing pad grounded at Y=0.
		m.steel.AddBox(botPt.x, 0.25, botPt.z, 0.95, 0.50, 0.95)
	}
	// Horizontal & X-bracing between the two backstay legs.
	for i := 1; i <= 4; i++ {
		t0 := float64(i-1) / 4.0
		t1 := float64(i) / 4.0
		l0 := mmngLerpV(mmngV(-towerW*0.38, crownY, shaftZ-towerD*0.35), mmngV(-footW, 0.25, backZ), t0)
		r0 := mmngLerpV(mmngV(towerW*0.38, crownY, shaftZ-towerD*0.35), mmngV(footW, 0.25, backZ), t0)
		l1 := mmngLerpV(mmngV(-towerW*0.38, crownY, shaftZ-towerD*0.35), mmngV(-footW, 0.25, backZ), t1)
		r1 := mmngLerpV(mmngV(towerW*0.38, crownY, shaftZ-towerD*0.35), mmngV(footW, 0.25, backZ), t1)
		m.steel.AddBeam(l1, r1, 0.18, 0.18)
		m.steel.AddBeam(l0, r1, 0.12, 0.12)
		m.steel.AddBeam(r0, l1, 0.12, 0.12)
	}

	// 5. Hoist Winch House (-Z) & Twin Hoisting Cables + Suspended Mine Cage.
	hoistZ := backZ - L*0.14
	hoistW := W * 0.44
	hoistH := H * 0.20
	hoistD := L * 0.22
	m.paint.AddBox(0, hoistH*0.5, hoistZ, hoistW, hoistH, hoistD)
	m.steel.AddBox(0, hoistH+0.18, hoistZ, hoistW*1.08, 0.28, hoistD*1.08)
	// Control windows on hoist house.
	m.glass.AddBox(0, hoistH*0.62, hoistZ+hoistD*0.51, hoistW*0.55, hoistH*0.34, 0.06)

	// Hoisting cables from hoist house over sheaves and down the shaft.
	cageY := collarH + crownY*cageOffset
	for _, dx := range []float64{-sheaveSep, sheaveSep} {
		// Diagonal rope from winch house to sheave top.
		m.track.AddCylinder(mmngV(dx, hoistH*0.72, hoistZ+hoistD*0.48), mmngV(dx, sheaveY+sheaveR*0.85, shaftZ-sheaveR*0.35), 0.055, 0.055, 6, false, false)
		// Vertical hoist rope down shaft to mine cage.
		m.track.AddCylinder(mmngV(dx, sheaveY, shaftZ+sheaveR*0.85), mmngV(dx, cageY+1.2, shaftZ+sheaveR*0.85), 0.055, 0.055, 6, false, false)
	}
	// Suspended mine cage / skip.
	m.paint.AddBox(0, cageY, shaftZ+sheaveR*0.35, towerW*0.52, 2.2, towerD*0.48)
	m.accent.AddBox(0, cageY+1.15, shaftZ+sheaveR*0.35, towerW*0.54, 0.16, towerD*0.50)

	// 6. Side Elevated Ore Bin Hopper & Discharge Chute (+X).
	binX := towerW*0.5 + W*0.24
	binW := W * 0.34
	binH := H * 0.24
	binD := towerD * 1.15
	binBaseY := H * 0.24
	// 4 steel support columns.
	for _, dx := range []float64{-binW * 0.42, binW * 0.42} {
		for _, dz := range []float64{-binD * 0.42, binD * 0.42} {
			m.steel.AddBox(binX+dx, binBaseY*0.5, shaftZ+dz, 0.26, binBaseY, 0.26)
		}
	}
	// Riveted steel ore bin body.
	m.paint.AddBox(binX, binBaseY+binH*0.5, shaftZ, binW, binH, binD)
	// Tapered hopper bottom.
	m.steel.AddCylinder(mmngV(binX, binBaseY, shaftZ), mmngV(binX, binBaseY-binH*0.32, shaftZ), binW*0.45, binW*0.20, 4, false, true)
	// Angled ore discharge chute.
	chuteP0 := mmngV(binX+binW*0.18, binBaseY-binH*0.25, shaftZ)
	chuteP1 := mmngV(binX+binW*0.85, binBaseY-binH*0.58, shaftZ)
	m.track.AddBeam(chuteP0, chuteP1, binD*0.36, 0.22)
	// Work floodlights on tower facing ore bin & collar.
	m.glow.AddBox(towerW*0.48, midY-0.3, shaftZ+towerD*0.25, 0.22, 0.30, 0.42)
	m.glow.AddBox(-towerW*0.48, midY-0.3, shaftZ+towerD*0.25, 0.22, 0.30, 0.42)
}

// mmngBuildDrillrig constructs a tracked surface quarry rotary blast-hole drill rig.
func mmngBuildDrillrig(cfg mmngNormalizedOpts, rng *mmngRNG, m *mmngRigMeshes) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bitR := math.Min(cfg.wheelRadius, W*0.24)
	// Mast tilt is subtle around vertical (clamped -12..18 deg from vertical).
	tiltDeg := math.Max(-12.0, math.Min(18.0, cfg.boomAngle*0.35))
	tiltRad := tiltDeg * math.Pi / 180.0
	bitPhase := rng.RangeF(0, 2.0*math.Pi)
	rotaryFrac := rng.RangeF(0.38, 0.62)

	// 1. Twin Heavy Quarry Crawler Tracks + 4 Hydraulic Leveling Jacks.
	trackH := math.Max(0.75, H*0.085)
	trackL := L * 0.78
	trackW := W * 0.24
	trackX := W * 0.38
	mmngAddCrawlerTrack(m, -trackX, 0, trackL, trackW, trackH, cfg.segments)
	mmngAddCrawlerTrack(m, trackX, 0, trackL, trackW, trackH, cfg.segments)

	// Heavy steel chassis deck.
	deckY := trackH + 0.32
	m.steel.AddBox(0, deckY, 0, W*0.92, 0.44, L*0.86)

	// 4 Corner Hydraulic Leveling Jacks grounded on Y=0.
	jackX := W * 0.48
	jackZ := L * 0.40
	for _, dx := range []float64{-jackX, jackX} {
		for _, dz := range []float64{-jackZ, jackZ} {
			m.steel.AddCylinder(mmngV(dx, 0.12, dz), mmngV(dx, deckY+0.55, dz), 0.14, 0.16, mmngMaxInt(8, cfg.segments/2), false, true)
			m.track.AddCylinder(mmngV(dx, 0, dz), mmngV(dx, 0.14, dz), 0.28, 0.24, mmngMaxInt(8, cfg.segments/2), true, true)
		}
	}

	// 2. Engine / Air Compressor Deck Housing (-Z) & Cyclone Dust Collector.
	engH := math.Max(1.5, H*0.16)
	engL := L * 0.48
	engZ := -L * 0.14
	m.paint.AddBox(0, deckY+0.22+engH*0.5, engZ, W*0.66, engH, engL)
	// Radiator grille slats at rear.
	m.track.AddBox(0, deckY+0.22+engH*0.52, engZ-engL*0.51, W*0.50, engH*0.66, 0.08)
	// Twin exhaust stacks.
	for _, dx := range []float64{-W * 0.20, W * 0.20} {
		m.steel.AddCylinder(
			mmngV(dx, deckY+0.22+engH, engZ+engL*0.15),
			mmngV(dx, deckY+0.22+engH+H*0.09, engZ+engL*0.15),
			0.11, 0.09, mmngMaxInt(8, cfg.segments/2), false, true,
		)
	}
	// Cyclone dust collector canister on right side.
	dustX := W * 0.38
	dustZ := L * 0.16
	dustR := math.Max(0.32, W*0.11)
	m.paint.AddCylinder(mmngV(dustX, deckY+0.7, dustZ), mmngV(dustX, deckY+0.7+engH*1.05, dustZ), dustR, dustR, cfg.segments, true, true)
	m.steel.AddCylinder(mmngV(dustX, deckY+0.25, dustZ), mmngV(dustX, deckY+0.7, dustZ), dustR*0.32, dustR, cfg.segments, true, false)

	// 3. Forward-Left Pressurized Operator Cab + Safety Catwalk Handrails.
	cabW := W * 0.44
	cabH := math.Max(1.7, H*0.17)
	cabL := L * 0.24
	cabX := -W * 0.22
	cabZ := L * 0.20
	mmngAddOperatorCab(m, cabX, deckY+0.22+cabH*0.5, cabZ, cabW, cabH, cabL)
	// Roof floodlight bar.
	m.glow.AddBox(cabX, deckY+0.22+cabH+0.14, cabZ+cabL*0.48, cabW*0.72, 0.16, 0.14)
	// Catwalk handrails.
	railY := deckY + 0.22
	railH := math.Max(0.9, H*0.075)
	mmngAddHandrailRun(m.accent, mmngV(-W*0.45, railY, -L*0.40), mmngV(-W*0.45, railY, L*0.06), railH, 4)
	mmngAddHandrailRun(m.accent, mmngV(W*0.45, railY, -L*0.40), mmngV(W*0.45, railY, L*0.06), railH, 4)

	// 4. Vertical Lattice Drill Mast at Front (+Z).
	mastBase := mmngV(0, deckY+0.22, L*0.38)
	mastLen := H - (deckY + 0.22) - 0.35
	mastDir := mmngV(0, math.Cos(tiltRad), math.Sin(tiltRad)).Normalize()
	mastTop := mastBase.Add(mastDir.Scale(mastLen))
	mastW := W * 0.34
	mastD := W * 0.28
	mmngAddLatticeBoom(m.steel, mastBase, mastTop, mastW, mastD, mastW*0.78, mastD*0.78, 8, 0.15, 0.08)

	// Hydraulic mast-raising cylinders.
	for _, dx := range []float64{-mastW * 0.55, mastW * 0.55} {
		cylBase := mmngV(dx, deckY+0.35, L*0.16)
		cylTop := mmngLerpV(mastBase, mastTop, 0.36).Add(mmngV(dx, 0, 0))
		m.paint.AddCylinder(cylBase, mmngLerpV(cylBase, cylTop, 0.55), 0.12, 0.12, mmngMaxInt(8, cfg.segments/2), true, true)
		m.steel.AddCylinder(mmngLerpV(cylBase, cylTop, 0.50), cylTop, 0.075, 0.075, mmngMaxInt(8, cfg.segments/2), true, true)
	}
	// Crown pulley block & aviation warning beacon.
	m.paint.AddBox(mastTop.x, mastTop.y+0.15, mastTop.z, mastW*0.95, 0.35, mastD*0.95)
	m.glow.AddCylinder(mastTop.Add(mmngV(0, 0.32, 0)), mastTop.Add(mmngV(0, 0.65, 0)), 0.13, 0.10, mmngMaxInt(8, cfg.segments/2), false, true)

	// 5. Rotary Drive Head, Forged-Steel Kelly Bar, Drill Bit & Pipe Carousel.
	rotaryPos := mmngLerpV(mastBase, mastTop, rotaryFrac)
	m.paint.AddBox(rotaryPos.x, rotaryPos.y, rotaryPos.z+mastD*0.15, mastW*0.86, H*0.09, mastD*0.92)
	// Dust hood shroud at ground level.
	bitCenter := mmngV(0, 0.18, L*0.42)
	m.track.AddCylinder(mmngV(0, 0.02, L*0.42), mmngV(0, deckY*0.75, L*0.42), bitR*1.45, bitR*1.15, cfg.segments, false, true)
	// Forged-steel rotary kelly drill stem.
	kellyTop := mmngLerpV(mastBase, mastTop, 0.92)
	m.track.AddCylinder(bitCenter, kellyTop, bitR*0.38, bitR*0.38, cfg.segments, false, true)
	// Fluted rotary blast-hole drill bit at base.
	m.track.AddCylinder(mmngV(0, 0.0, L*0.42), mmngV(0, 0.55, L*0.42), bitR*0.82, bitR, cfg.segments, true, true)
	for i := 0; i < cfg.buckets; i++ {
		ang := bitPhase + float64(i)/float64(cfg.buckets)*2.0*math.Pi
		fx := math.Cos(ang) * bitR * 0.92
		fz := math.Sin(ang) * bitR * 0.92
		m.accent.AddBox(fx, 0.28, L*0.42+fz, bitR*0.22, 0.42, bitR*0.22)
	}
	// Spare drill pipe carousel alongside mast.
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		px := mastW*0.72 + math.Cos(ang)*0.22
		pz := L*0.36 + math.Sin(ang)*0.22
		p0 := mmngV(px, deckY+0.45, pz)
		p1 := p0.Add(mastDir.Scale(mastLen * 0.65))
		m.steel.AddCylinder(p0, p1, 0.085, 0.085, 8, true, true)
	}
}

// mmngBuildScifi constructs an armored planetary plasma resource extractor on 4 hydraulic stabilizer legs.
func mmngBuildScifi(cfg mmngNormalizedOpts, rng *mmngRNG, m *mmngRigMeshes) {
	L, W, H := cfg.length, cfg.width, cfg.height
	coreR := math.Min(cfg.wheelRadius, math.Min(L, W)*0.28)
	podPhase := rng.RangeF(0, 2.0*math.Pi)
	legReachX := W * 0.44
	legReachZ := L * 0.44
	hullY := H * 0.48
	hullH := H * 0.24

	// 1. 4 Armored Hydraulic Stabilizer Legs planted firmly on Y=0.
	legAngles := [4]float64{math.Pi * 0.25, math.Pi * 0.75, math.Pi * 1.25, math.Pi * 1.75}
	for _, ang := range legAngles {
		ca, sa := math.Cos(ang), math.Sin(ang)
		hip := mmngV(ca*coreR*1.05, hullY-hullH*0.18, sa*coreR*1.05)
		knee := mmngV(ca*legReachX*0.78, hullY+hullH*0.08, sa*legReachZ*0.78)
		foot := mmngV(ca*legReachX, 0.22, sa*legReachZ)

		// Armored upper thigh & lower leg strut.
		m.paint.AddBeam(hip, knee, 0.65, 0.55)
		m.steel.AddBeam(knee, foot, 0.48, 0.48)
		// Hydraulic piston cylinder bracing knee to lower hull.
		pistonBase := mmngV(ca*coreR*0.85, hullY-hullH*0.52, sa*coreR*0.85)
		pistonMid := mmngLerpV(pistonBase, knee, 0.58)
		m.accent.AddCylinder(pistonBase, pistonMid, 0.16, 0.16, mmngMaxInt(8, cfg.segments/2), true, true)
		m.steel.AddCylinder(pistonMid, knee, 0.10, 0.10, mmngMaxInt(8, cfg.segments/2), true, true)
		// Knee joint drum.
		tangent := mmngV(-sa, 0, ca)
		m.track.AddCylinder(knee.Sub(tangent.Scale(0.42)), knee.Add(tangent.Scale(0.42)), 0.38, 0.38, cfg.segments, true, true)
		// Wide armored footpad resting at Y=0.
		m.track.AddCylinder(mmngV(foot.x, 0, foot.z), mmngV(foot.x, 0.26, foot.z), 0.95, 0.68, 6, true, true)
		m.accent.AddTorus(mmngV(foot.x, 0.24, foot.z), mmngV(0, 1, 0), 0.66, 0.07, 8, 6)
	}

	// 2. Octagonal Armored Core Hull.
	m.paint.AddCylinder(mmngV(0, hullY-hullH*0.5, 0), mmngV(0, hullY+hullH*0.5, 0), coreR*1.35, coreR*1.22, 8, true, true)
	m.steel.AddCylinder(mmngV(0, hullY+hullH*0.5, 0), mmngV(0, hullY+hullH*0.82, 0), coreR*1.16, coreR*0.86, 8, false, true)
	// Armor belt trim.
	m.accent.AddTorus(mmngV(0, hullY, 0), mmngV(0, 1, 0), coreR*1.32, 0.12, 8, 6)

	// Forward armored command viewport (glass).
	m.glass.AddBox(0, hullY+hullH*0.22, coreR*1.24, coreR*0.76, hullH*0.34, 0.14)
	m.steel.AddBox(0, hullY+hullH*0.42, coreR*1.26, coreR*0.84, 0.14, 0.22)

	// 3. Central Plasma Boring Emitter Collar & Glowing Plasma Beam.
	emitterY := hullY - hullH*0.65
	m.steel.AddCylinder(mmngV(0, emitterY-0.55, 0), mmngV(0, hullY-hullH*0.45, 0), coreR*0.58, coreR*0.78, cfg.segments, true, false)
	m.track.AddTorus(mmngV(0, emitterY-0.45, 0), mmngV(0, 1, 0), coreR*0.56, 0.14, cfg.segments, mmngMaxInt(6, cfg.segments/3))
	// Central glowing plasma boring beam down to ground impact ring.
	beamR := math.Max(0.18, coreR*0.20)
	m.glow.AddCylinder(mmngV(0, 0.05, 0), mmngV(0, emitterY-0.4, 0), beamR*0.75, beamR, cfg.segments, true, true)
	// Concentric plasma focus rings along the beam.
	for i := 1; i <= 3; i++ {
		ry := (emitterY - 0.5) * float64(i) / 4.0
		m.glow.AddTorus(mmngV(0, ry, 0), mmngV(0, 1, 0), beamR*1.75, beamR*0.22, cfg.segments, 6)
	}
	// Ground scorch/plasma impact ring.
	m.glow.AddTorus(mmngV(0, 0.08, 0), mmngV(0, 1, 0), beamR*2.4, beamR*0.30, cfg.segments, 6)

	// 4. Radial Pressurized Ore Storage Pods & Perimeter Floodlights.
	pods := mmngMaxInt(4, mmngMinInt(12, cfg.buckets))
	podR := math.Max(0.28, coreR*0.26)
	podH := hullH * 1.15
	podOrbit := coreR * 1.48
	for i := 0; i < pods; i++ {
		ang := podPhase + float64(i)/float64(pods)*2.0*math.Pi
		px := math.Cos(ang) * podOrbit
		pz := math.Sin(ang) * podOrbit
		// Pod strut arm.
		m.steel.AddBeam(mmngV(math.Cos(ang)*coreR*1.1, hullY, math.Sin(ang)*coreR*1.1), mmngV(px, hullY, pz), 0.24, 0.28)
		// Pressurized ore pod cylinder.
		m.paint.AddCylinder(mmngV(px, hullY-podH*0.42, pz), mmngV(px, hullY+podH*0.58, pz), podR, podR, mmngMaxInt(8, cfg.segments/2), true, true)
		m.accent.AddTorus(mmngV(px, hullY+podH*0.18, pz), mmngV(0, 1, 0), podR*1.04, 0.06, mmngMaxInt(8, cfg.segments/2), 6)
		// Under-pod work floodlight.
		if i%2 == 0 {
			m.glow.AddBox(px, hullY-podH*0.48, pz, podR*0.7, 0.14, podR*0.7)
		}
	}

	// 5. Upper Communications / Sensor Mast & Top Beacon.
	topDeckY := hullY + hullH*0.82
	mastTopY := H - 0.35
	m.steel.AddCylinder(mmngV(0, topDeckY, 0), mmngV(0, mastTopY, 0), coreR*0.22, coreR*0.10, mmngMaxInt(8, cfg.segments/2), false, true)
	m.accent.AddTorus(mmngV(0, (topDeckY+mastTopY)*0.55, 0), mmngV(0, 1, 0), coreR*0.42, 0.08, cfg.segments, 6)
	m.glow.AddCylinder(mmngV(0, mastTopY, 0), mmngV(0, H, 0), 0.16, 0.12, mmngMaxInt(8, cfg.segments/2), false, true)
}

func mmngMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// mmngBuildStampmill constructs a frontier gold-rush timber-frame ore-crushing stamp mill.
func mmngBuildStampmill(cfg mmngNormalizedOpts, rng *mmngRNG, m *mmngRigMeshes) {
	L, W, H := cfg.length, cfg.width, cfg.height
	flywheelR := math.Min(cfg.wheelRadius, H*0.26)
	chuteRad := math.Max(14.0, math.Min(42.0, cfg.boomAngle+12.0)) * math.Pi / 180.0
	wheelPhase := rng.RangeF(0, 2.0*math.Pi)

	stamps := mmngMaxInt(4, mmngMinInt(16, cfg.buckets))
	batteryW := W * 0.62
	batteryZ := L * 0.14
	frameH := H * 0.68

	// 1. Heavy Timber Foundation Sills & Cast-Iron Mortar Box.
	sillH := 0.42
	m.steel.AddBox(0, sillH*0.5, batteryZ, batteryW*1.28, sillH, L*0.32)
	m.steel.AddBox(0, sillH*0.5, -L*0.24, batteryW*1.22, sillH, L*0.36)
	// Connecting longitudinal ground timbers.
	for _, dx := range []float64{-batteryW * 0.55, batteryW * 0.55} {
		m.steel.AddBox(dx, sillH*0.5, -L*0.05, 0.36, sillH, L*0.86)
	}
	// Heavy cast-iron mortar box resting on timber sill.
	mortarH := H * 0.14
	mortarY := sillH + mortarH*0.5
	m.track.AddBox(0, mortarY, batteryZ, batteryW*0.92, mortarH, L*0.14)
	// Front discharge amalgamating apron plate.
	m.accent.AddOrientedBox(
		mmngV(0, sillH+mortarH*0.35, batteryZ+L*0.16),
		mmngV(1, 0, 0),
		mmngV(0, math.Cos(0.25), math.Sin(0.25)),
		mmngV(0, -math.Sin(0.25), math.Cos(0.25)),
		batteryW*0.86, 0.10, L*0.20,
	)

	// 2. Heavy Frontier Timber Battery A-Frame.
	postX := batteryW * 0.50
	for _, dx := range []float64{-postX, postX} {
		// Vertical main battery posts.
		m.steel.AddBox(dx, sillH+frameH*0.5, batteryZ, 0.34, frameH, 0.34)
		// Angled timber A-frame braces front and rear.
		m.steel.AddBeam(mmngV(dx, sillH+frameH*0.88, batteryZ), mmngV(dx, sillH, batteryZ+L*0.22), 0.24, 0.24)
		m.steel.AddBeam(mmngV(dx, sillH+frameH*0.88, batteryZ), mmngV(dx, sillH, batteryZ-L*0.22), 0.24, 0.24)
	}
	// Horizontal timber stamp guide beams.
	guideY1 := sillH + frameH*0.38
	guideY2 := sillH + frameH*0.76
	m.steel.AddBox(0, guideY1, batteryZ, batteryW*1.12, 0.30, 0.42)
	m.steel.AddBox(0, guideY2, batteryZ, batteryW*1.12, 0.30, 0.42)
	m.steel.AddBox(0, sillH+frameH, batteryZ, batteryW*1.16, 0.34, 0.46)

	// 3. Iron Camshaft & Staggered Iron Crusher Stamps.
	camY := sillH + frameH*0.56
	camZ := batteryZ + 0.32
	m.track.AddCylinder(mmngV(-postX-0.65, camY, camZ), mmngV(postX+0.95, camY, camZ), 0.14, 0.14, cfg.segments, true, true)

	stemR := math.Min(0.11, (batteryW*0.72)/float64(stamps)*0.24)
	shoeR := stemR * 1.95
	for i := 0; i < stamps; i++ {
		f := (float64(i) + 0.5) / float64(stamps)
		sx := -batteryW*0.40 + f*batteryW*0.80
		lift := rng.RangeF(0.0, 0.55)
		shoeBot := sillH + mortarH*0.65 + lift
		stemTop := sillH + frameH + 0.45 + lift
		// Heavy forged-iron stamp shoe.
		m.track.AddCylinder(mmngV(sx, shoeBot, batteryZ), mmngV(sx, shoeBot+0.55, batteryZ), shoeR, shoeR*0.92, mmngMaxInt(8, cfg.segments/2), true, true)
		// Vertical iron stamp stem.
		m.track.AddCylinder(mmngV(sx, shoeBot+0.55, batteryZ), mmngV(sx, stemTop, batteryZ), stemR, stemR, mmngMaxInt(8, cfg.segments/2), false, true)
		// Brass/iron tappet collar & cam lobe.
		m.accent.AddCylinder(mmngV(sx, camY+0.12+lift*0.5, batteryZ), mmngV(sx, camY+0.34+lift*0.5, batteryZ), stemR*1.85, stemR*1.85, mmngMaxInt(8, cfg.segments/2), true, true)
	}

	// 4. Side Belt-Drive Spoked Flywheel Pulley (+X).
	mmngAddSpokedWheel(m.track, m.steel, mmngV(postX+0.68, camY, camZ), mmngV(1, 0, 0), flywheelR, 0.34, math.Max(0.14, flywheelR*0.10), 8, cfg.segments, wheelPhase)

	// 5. Elevated Timber Ore Hopper Bin & Angled Feeder Chute (-Z).
	binZ := -L * 0.24
	binH := H * 0.30
	binBaseY := H * 0.34
	binW := batteryW * 0.96
	binD := L * 0.30
	// 4 heavy timber support columns.
	for _, dx := range []float64{-binW * 0.44, binW * 0.44} {
		for _, dz := range []float64{-binD * 0.42, binD * 0.42} {
			m.steel.AddBox(dx, sillH+(binBaseY-sillH)*0.5, binZ+dz, 0.28, binBaseY-sillH, 0.28)
		}
	}
	// Timber ore hopper walls.
	m.steel.AddBox(0, binBaseY+binH*0.5, binZ, binW, binH, binD)
	// Angled ore feeder chute from hopper to mortar box.
	chuteLen := math.Max(1.6, (batteryZ-binZ)*0.72)
	chuteStart := mmngV(0, binBaseY+0.25, binZ+binD*0.45)
	chuteEnd := mmngV(0, math.Max(sillH+mortarH, chuteStart.y-math.Sin(chuteRad)*chuteLen), batteryZ-0.25)
	m.track.AddBeam(chuteStart, chuteEnd, batteryW*0.64, 0.24)

	// Access walkway with handrails along bin side.
	walkY := binBaseY + binH*0.15
	m.steel.AddBox(-binW*0.62, walkY, binZ, 0.75, 0.16, binD*1.1)
	mmngAddHandrailRun(m.accent, mmngV(-binW*0.62-0.34, walkY+0.08, binZ-binD*0.52), mmngV(-binW*0.62-0.34, walkY+0.08, binZ+binD*0.52), 0.95, 4)

	// Small glazed tally-office window box on side.
	m.paint.AddBox(-binW*0.35, sillH+1.25, binZ, 1.5, 1.9, 1.5)
	m.glass.AddBox(-binW*0.35-0.76, sillH+1.45, binZ, 0.06, 0.75, 0.90)

	// 6. Corrugated Sloped Shed Roof & Warm Oil Lanterns.
	roofHighY := H - 0.35
	roofLowY := H * 0.76
	roofW := W * 0.96
	roofP0 := mmngV(0, roofHighY, binZ-binD*0.62)
	roofP1 := mmngV(0, roofLowY, batteryZ+L*0.30)
	roofVec := roofP1.Sub(roofP0)
	roofLen := roofVec.Length()
	roofDir := roofVec.Normalize()
	roofNorm := mmngV(1, 0, 0).Cross(roofDir).Normalize()
	if roofNorm.y < 0 {
		roofNorm = roofNorm.Scale(-1)
	}
	roofCenter := mmngLerpV(roofP0, roofP1, 0.5)

	// Roof support columns along left & right eaves.
	for _, dx := range []float64{-roofW * 0.44, roofW * 0.44} {
		m.steel.AddBox(dx, sillH+(roofHighY-sillH)*0.5, binZ-binD*0.45, 0.26, roofHighY-sillH, 0.26)
		m.steel.AddBox(dx, sillH+(roofLowY-sillH)*0.5, batteryZ+L*0.22, 0.26, roofLowY-sillH, 0.26)
		m.steel.AddBeam(mmngV(dx, roofHighY-0.18, binZ-binD*0.55), mmngV(dx, roofLowY-0.18, batteryZ+L*0.28), 0.22, 0.24)
	}
	// Main corrugated shed roof deck + ribs.
	m.paint.AddOrientedBox(roofCenter, mmngV(1, 0, 0), roofNorm, roofDir, roofW, 0.14, roofLen)
	ribs := 9
	for i := 0; i < ribs; i++ {
		rx := -roofW*0.46 + float64(i)/float64(ribs-1)*roofW*0.92
		m.steel.AddOrientedBox(roofCenter.Add(mmngV(rx, 0.08, 0)), mmngV(1, 0, 0), roofNorm, roofDir, 0.08, 0.07, roofLen)
	}

	// Warm glowing work lanterns hung under the front eave.
	for _, dx := range []float64{-batteryW * 0.36, batteryW * 0.36} {
		lanY := roofLowY - 0.65
		lanZ := batteryZ + L*0.20
		m.steel.AddCylinder(mmngV(dx, roofLowY-0.1, lanZ), mmngV(dx, lanY+0.22, lanZ), 0.03, 0.03, 6, false, false)
		m.glow.AddCylinder(mmngV(dx, lanY-0.18, lanZ), mmngV(dx, lanY+0.20, lanZ), 0.14, 0.16, mmngMaxInt(8, cfg.segments/2), true, true)
	}
}

// BuildMeshMiningrig constructs a deterministic procedural mining rig GLB model.
func BuildMeshMiningrig(opts MeshMiningrigOptions) (*scenemodel.Built, MeshMiningrigReport, error) {
	cfg, err := mmngNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMiningrigReport{}, err
	}

	m := mmngNewRigMeshes()
	rng := mmngNewRNG(cfg.seed)

	switch cfg.preset {
	case mmngPresetBucketwheel:
		mmngBuildBucketwheel(cfg, rng, m)
	case mmngPresetHeadframe:
		mmngBuildHeadframe(cfg, rng, m)
	case mmngPresetDrillrig:
		mmngBuildDrillrig(cfg, rng, m)
	case mmngPresetScifi:
		mmngBuildScifi(cfg, rng, m)
	case mmngPresetStampmill:
		mmngBuildStampmill(cfg, rng, m)
	}

	allSubs := []*mmngSubmesh{m.steel, m.paint, m.accent, m.track, m.glass, m.glow}

	// Ground model cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-6 {
		for _, sub := range allSubs {
			sub.ShiftY(-minY)
		}
	}

	steelRough := float32(0.54)
	steelMetal := float32(0.76)
	paintRough := float32(0.46)
	paintMetal := float32(0.28)
	if cfg.preset == mmngPresetStampmill {
		steelRough = 0.84
		steelMetal = 0.04
		paintRough = 0.62
		paintMetal = 0.42
	} else if cfg.preset == mmngPresetScifi {
		steelRough = 0.38
		steelMetal = 0.86
		paintRough = 0.34
		paintMetal = 0.58
	}

	specs := []struct {
		sub *mmngSubmesh
		mat scenemodel.Material
	}{
		{
			sub: m.steel,
			mat: scenemodel.Material{
				Name:      "miningrig_steel",
				BaseColor: cfg.steelLin,
				Roughness: steelRough,
				Metallic:  steelMetal,
			},
		},
		{
			sub: m.paint,
			mat: scenemodel.Material{
				Name:      "miningrig_paint",
				BaseColor: cfg.paintLin,
				Roughness: paintRough,
				Metallic:  paintMetal,
			},
		},
		{
			sub: m.accent,
			mat: scenemodel.Material{
				Name:      "miningrig_accent",
				BaseColor: cfg.accentLin,
				Roughness: 0.42,
				Metallic:  0.22,
			},
		},
		{
			sub: m.track,
			mat: scenemodel.Material{
				Name:      "miningrig_track",
				BaseColor: cfg.trackLin,
				Roughness: 0.58,
				Metallic:  0.82,
			},
		},
		{
			sub: m.glass,
			mat: scenemodel.Material{
				Name:      "miningrig_glass",
				BaseColor: math3d.Vec4{X: 0.14, Y: 0.24, Z: 0.32, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.35,
			},
		},
		{
			sub: m.glow,
			mat: scenemodel.Material{
				Name:      "miningrig_glow",
				BaseColor: cfg.glowLin,
				Roughness: 0.20,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: cfg.glowLin.X * 2.4,
					Y: cfg.glowLin.Y * 2.4,
					Z: cfg.glowLin.Z * 2.4,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("miningrig")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMiningrigReport{}, fmt.Errorf("gen mesh miningrig: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"miningrig": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "miningrig",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshMiningrigReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		BoomAngle:   cfg.boomAngle,
		Buckets:     cfg.buckets,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		SteelColor:  cfg.steelHex,
		PaintColor:  cfg.paintHex,
		AccentColor: cfg.accentHex,
		TrackColor:  cfg.trackHex,
		GlowColor:   cfg.glowHex,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mmngCleanVec3(bMin),
		BoundsMax:   mmngCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMiningrigGLB generates a procedural mining rig GLB and writes it atomically to outPath.
func WriteMeshMiningrigGLB(outPath string, opts MeshMiningrigOptions) (MeshMiningrigReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMiningrigReport{}, errors.New("gen mesh miningrig: output path is required")
	}

	built, rep, err := BuildMeshMiningrig(opts)
	if err != nil {
		return MeshMiningrigReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMiningrigReport{}, fmt.Errorf("gen mesh miningrig: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMiningrigReport{}, fmt.Errorf("gen mesh miningrig: mkdir: %w", err)
	}
	if err := mmngWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMiningrigReport{}, fmt.Errorf("gen mesh miningrig: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mmngWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshminingrig-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	ok = true
	return nil
}
