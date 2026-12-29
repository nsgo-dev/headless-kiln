package authormeshbathtub

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// AirshipStyle identifies one of the 5 procedural sky-vehicle presets supported
// by BuildMeshAirship and WriteMeshAirshipGLB.
type AirshipStyle string

const (
	AirshipStyleZeppelin   AirshipStyle = "zeppelin"
	AirshipStyleSkyGalleon AirshipStyle = "skygalleon"
	AirshipStyleBalloon    AirshipStyle = "balloon"
	AirshipStyleBlimp      AirshipStyle = "blimp"
	AirshipStyleCarrier    AirshipStyle = "carrier"

	// DefaultAirshipStyle is the default sky-vehicle style when Style is empty.
	DefaultAirshipStyle AirshipStyle = AirshipStyleZeppelin
	// DefaultAirshipLength is the default overall vehicle length in metres.
	DefaultAirshipLength = 14.0
	// DefaultBalloonHeight is the default total height in metres for the balloon style.
	DefaultBalloonHeight = 12.0
	// MinAirshipLength is the minimum allowed length (or balloon height) in metres.
	MinAirshipLength = 1.0
	// MaxAirshipLength is the maximum allowed length (or balloon height) in metres.
	MaxAirshipLength = 250.0
	// DefaultAirshipHullColor is the default sRGB hex colour for the envelope or primary hull.
	DefaultAirshipHullColor = "#d6cab4"
	// DefaultAirshipGondolaColor is the default sRGB hex colour for the gondola, wooden hull, or chassis.
	DefaultAirshipGondolaColor = "#6b442a"
	// DefaultAirshipTrimColor is the default sRGB hex colour for brass hardware, stripes, and accents.
	DefaultAirshipTrimColor = "#c89a3e"
	// DefaultAirshipSeed is the default deterministic variation seed.
	DefaultAirshipSeed int64 = 1
)

// AirshipStyles returns all 5 supported sky-vehicle styles in canonical order.
func AirshipStyles() []AirshipStyle {
	return []AirshipStyle{
		AirshipStyleZeppelin,
		AirshipStyleSkyGalleon,
		AirshipStyleBalloon,
		AirshipStyleBlimp,
		AirshipStyleCarrier,
	}
}

// AirshipStyleNames returns the canonical string names of all supported airship styles.
func AirshipStyleNames() []string {
	styles := AirshipStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// DefaultAirshipLengthForStyle returns the default length (or total height for balloon) in metres.
func DefaultAirshipLengthForStyle(style AirshipStyle) float64 {
	if style == AirshipStyleBalloon {
		return DefaultBalloonHeight
	}
	return DefaultAirshipLength
}

// DefaultAirshipGlowForStyle returns whether emissive glow is enabled by default for the style.
func DefaultAirshipGlowForStyle(style AirshipStyle) bool {
	return style == AirshipStyleBlimp || style == AirshipStyleCarrier
}

// ParseAirshipStyle validates and normalizes an airship style name.
func ParseAirshipStyle(raw string) (AirshipStyle, error) {
	norm := AirshipStyle(strings.ToLower(strings.TrimSpace(raw)))
	if norm == "" {
		return DefaultAirshipStyle, nil
	}
	switch norm {
	case AirshipStyleZeppelin, AirshipStyleSkyGalleon, AirshipStyleBalloon, AirshipStyleBlimp, AirshipStyleCarrier:
		return norm, nil
	default:
		return "", fmt.Errorf("gen mesh airship: unsupported style %q (want one of: %s)", raw, strings.Join(AirshipStyleNames(), ", "))
	}
}

// MeshAirshipOptions configures procedural airship and sky-vehicle generation.
type MeshAirshipOptions struct {
	Style        AirshipStyle `json:"style,omitempty"`
	Length       float64      `json:"length,omitempty"`
	Glow         bool         `json:"glow"`
	HullColor    string       `json:"hullColor,omitempty"`
	GondolaColor string       `json:"gondolaColor,omitempty"`
	TrimColor    string       `json:"trimColor,omitempty"`
	Seed         int64        `json:"seed"`
}

// DefaultMeshAirshipOptions returns the default procedural airship settings.
func DefaultMeshAirshipOptions() MeshAirshipOptions {
	return MeshAirshipOptions{
		Style:        DefaultAirshipStyle,
		Length:       DefaultAirshipLength,
		Glow:         false,
		HullColor:    DefaultAirshipHullColor,
		GondolaColor: DefaultAirshipGondolaColor,
		TrimColor:    DefaultAirshipTrimColor,
		Seed:         DefaultAirshipSeed,
	}
}

// MeshAirshipReport summarizes a generated airship asset.
type MeshAirshipReport struct {
	Style       AirshipStyle   `json:"style"`
	Length      float64        `json:"length"`
	Glow        bool           `json:"glow"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file,omitempty"`
	Bytes       int            `json:"bytes,omitempty"`
	Meshes      int            `json:"meshes"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type mashResolvedOpts struct {
	style        AirshipStyle
	length       float64
	glow         bool
	hullColor    [3]float32
	gondolaColor [3]float32
	trimColor    [3]float32
	seed         int64
}

func mashSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mashParseHexColor(name, raw string) ([3]float32, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float32{}, diag.Usagef("-%s must be #RRGGBB, got %q", name, raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float32{
		float32(mashSRGBToLinear(r)),
		float32(mashSRGBToLinear(g)),
		float32(mashSRGBToLinear(b)),
	}, nil
}

func mashResolveOptions(opts MeshAirshipOptions) (mashResolvedOpts, error) {
	style, err := ParseAirshipStyle(string(opts.Style))
	if err != nil {
		return mashResolvedOpts{}, err
	}

	length := opts.Length
	if length == 0 {
		length = DefaultAirshipLengthForStyle(style)
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length < MinAirshipLength || length > MaxAirshipLength {
		return mashResolvedOpts{}, fmt.Errorf("gen mesh airship: length must be in [%.1f, %.1f], got %v", MinAirshipLength, MaxAirshipLength, length)
	}

	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = DefaultAirshipHullColor
	}
	hullCol, err := mashParseHexColor("hull-color", hullHex)
	if err != nil {
		return mashResolvedOpts{}, err
	}

	gondolaHex := strings.TrimSpace(opts.GondolaColor)
	if gondolaHex == "" {
		gondolaHex = DefaultAirshipGondolaColor
	}
	gondolaCol, err := mashParseHexColor("gondola-color", gondolaHex)
	if err != nil {
		return mashResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = DefaultAirshipTrimColor
	}
	trimCol, err := mashParseHexColor("trim-color", trimHex)
	if err != nil {
		return mashResolvedOpts{}, err
	}

	return mashResolvedOpts{
		style:        style,
		length:       length,
		glow:         opts.Glow,
		hullColor:    hullCol,
		gondolaColor: gondolaCol,
		trimColor:    trimCol,
		seed:         opts.Seed,
	}, nil
}

// mashRNG provides deterministic pseudo-random variation from seed.
type mashRNG struct {
	state uint64
}

func mashNewRNG(seed int64) *mashRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mashRNG{state: s}
}

func (r *mashRNG) Next() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64((r.state>>11)&(1<<53-1)) / float64(1<<53)
}

func (r *mashRNG) RangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Next()
}

// mashMeshBuilder accumulates faceted indexed triangle geometry for one material slot.
type mashMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mashBuilderSet struct {
	hull    mashMeshBuilder
	gondola mashMeshBuilder
	trim    mashMeshBuilder
	dark    mashMeshBuilder
	glow    mashMeshBuilder
}

func (bs *mashBuilderSet) AllBuilders() []*mashMeshBuilder {
	return []*mashMeshBuilder{&bs.hull, &bs.gondola, &bs.trim, &bs.dark, &bs.glow}
}

func mashVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mashVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mashVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mashVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mashVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mashVecNorm(a [3]float64) [3]float64 {
	l := mashVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mashToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func mashRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mashBoxUV(p, n [3]float64, uvScale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[2] * uvScale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * uvScale), Y: float32(p[1] * uvScale)}
	}
	return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[1] * uvScale)}
}

// addTri appends a single counter-clockwise outward triangle with face normal and triplanar UV.
func (b *mashMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	e1 := mashVecSub(c, a)
	e2 := mashVecSub(d, a)
	n := mashVecCross(e1, e2)
	if mashVecLen(n) < 1e-12 {
		return
	}
	n = mashVecNorm(n)
	nv := mashToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, mashToVec3(a), mashToVec3(c), mashToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, mashBoxUV(a, n, uvScale), mashBoxUV(c, n, uvScale), mashBoxUV(d, n, uvScale))
	b.idx = append(b.idx, base, base+1, base+2)
}

// addQuad appends a CCW outward quad split into two triangles.
func (b *mashMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	b.AddTri(p0, p1, p2, uvScale)
	b.AddTri(p0, p2, p3, uvScale)
}

func (b *mashMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuad(p001, p101, p111, p011, 0.5) // +Z
	b.AddQuad(p100, p000, p010, p110, 0.5) // -Z
	b.AddQuad(p101, p100, p110, p111, 0.5) // +X
	b.AddQuad(p000, p001, p011, p010, 0.5) // -X
	b.AddQuad(p011, p111, p110, p010, 0.5) // +Y
	b.AddQuad(p000, p100, p101, p001, 0.5) // -Y
}

func (b *mashMeshBuilder) AddRotatedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	local := [8][3]float64{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	var w [8][3]float64
	for i, p := range local {
		w[i] = mashVecAdd(center, mashRotEuler(p, rx, ry, rz))
	}
	b.AddQuad(w[4], w[5], w[6], w[7], 0.5) // +Z
	b.AddQuad(w[1], w[0], w[3], w[2], 0.5) // -Z
	b.AddQuad(w[5], w[1], w[2], w[6], 0.5) // +X
	b.AddQuad(w[0], w[4], w[7], w[3], 0.5) // -X
	b.AddQuad(w[7], w[6], w[2], w[3], 0.5) // +Y
	b.AddQuad(w[0], w[1], w[5], w[4], 0.5) // -Y
}

func (b *mashMeshBuilder) AddFrustumBox(x0, y0, z0, x1, y1, z1, topScaleX, topScaleZ float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * (x1 - x0)
	hz := 0.5 * (z1 - z0)
	thx := hx * topScaleX
	thz := hz * topScaleZ

	b00 := [3]float64{cx - hx, y0, cz - hz}
	b10 := [3]float64{cx + hx, y0, cz - hz}
	b11 := [3]float64{cx + hx, y0, cz + hz}
	b01 := [3]float64{cx - hx, y0, cz + hz}
	t00 := [3]float64{cx - thx, y1, cz - thz}
	t10 := [3]float64{cx + thx, y1, cz - thz}
	t11 := [3]float64{cx + thx, y1, cz + thz}
	t01 := [3]float64{cx - thx, y1, cz + thz}

	b.AddQuad(b01, b11, t11, t01, 0.5) // +Z
	b.AddQuad(b10, b00, t00, t10, 0.5) // -Z
	b.AddQuad(b11, b10, t10, t11, 0.5) // +X
	b.AddQuad(b00, b01, t01, t00, 0.5) // -X
	b.AddQuad(t01, t11, t10, t00, 0.5) // +Y
	b.AddQuad(b00, b10, b11, b01, 0.5) // -Y
}

// addStrut creates a tapered cylindrical tube between arbitrary 3D endpoints a and b.
func (b *mashMeshBuilder) AddStrut(a, c [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 6
	}
	axis := mashVecSub(c, a)
	length := mashVecLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mashVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := mashVecNorm(mashVecCross(ref, dir))
	v := mashVecNorm(mashVecCross(dir, u))

	ringA := make([][3]float64, segs)
	ringB := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mashVecAdd(mashVecScale(u, ca), mashVecScale(v, sa))
		ringA[i] = mashVecAdd(a, mashVecScale(radDir, r0))
		ringB[i] = mashVecAdd(c, mashVecScale(radDir, r1))
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		// dir = u x v, so from ringA[i] -> ringA[j] -> ringB[j] -> ringB[i] points outward.
		b.AddQuad(ringA[i], ringA[j], ringB[j], ringB[i], 0.8)
		if r0 > 1e-5 {
			b.AddTri(a, ringA[j], ringA[i], 0.8)
		}
		if r1 > 1e-5 {
			b.AddTri(c, ringB[i], ringB[j], 0.8)
		}
	}
}

// mashStationZ describes one cross-section ring along the Z axis (facing +Z).
type mashStationZ struct {
	z        float64
	cy       float64
	rx       float64
	ry       float64
	ribAmp   float64
	ribCount int
}

// addLoftZ lofts a closed or open tubular envelope along the Z axis.
// Stations must be ordered from -Z (tail) to +Z (nose).
func (b *mashMeshBuilder) AddLoftZ(stations []mashStationZ, segs int, capBack, capFront bool, uvScale float64) {
	if len(stations) < 2 || segs < 3 {
		return
	}
	rings := make([][][3]float64, len(stations))
	for sIdx, st := range stations {
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			rib := 1.0
			if st.ribAmp != 0 && st.ribCount > 0 {
				rib += st.ribAmp * math.Abs(math.Cos(0.5*float64(st.ribCount)*ang))
			}
			x := st.rx * rib * math.Cos(ang)
			y := st.cy + st.ry*rib*math.Sin(ang)
			ring[i] = [3]float64{x, y, st.z}
		}
		rings[sIdx] = ring
	}

	for s := 0; s < len(stations)-1; s++ {
		r0 := rings[s]
		r1 := rings[s+1]
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			// Cross(r0[j]-r0[i], r1[i]-r0[i]) points radially outward when z increases from r0 to r1.
			b.AddQuad(r0[i], r0[j], r1[j], r1[i], uvScale)
		}
	}

	if capBack {
		st := stations[0]
		if st.rx > 1e-5 || st.ry > 1e-5 {
			ctr := [3]float64{0, st.cy, st.z}
			r0 := rings[0]
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				b.AddTri(ctr, r0[j], r0[i], uvScale)
			}
		}
	}
	if capFront {
		st := stations[len(stations)-1]
		if st.rx > 1e-5 || st.ry > 1e-5 {
			ctr := [3]float64{0, st.cy, st.z}
			rLast := rings[len(rings)-1]
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				b.AddTri(ctr, rLast[i], rLast[j], uvScale)
			}
		}
	}
}

// mashStationY describes one horizontal ring along the Y axis (bottom to top).
type mashStationY struct {
	y       float64
	r       float64
	goreAmp float64
}

// addLoftYStriped lofts a vertical revolution body (like a hot-air balloon)
// alternating gore stripes between b (primary) and alt (secondary).
func (b *mashMeshBuilder) addLoftYStriped(alt *mashMeshBuilder, stations []mashStationY, segs int, capBot, capTop bool, uvScale float64) {
	if len(stations) < 2 || segs < 4 {
		return
	}
	rings := make([][][3]float64, len(stations))
	for sIdx, st := range stations {
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			// Slight gore bulge between seams
			gore := 1.0 + st.goreAmp*math.Abs(math.Sin(float64(segs)*0.5*ang))
			x := st.r * gore * math.Cos(ang)
			z := st.r * gore * math.Sin(ang)
			ring[i] = [3]float64{x, st.y, z}
		}
		rings[sIdx] = ring
	}

	for s := 0; s < len(stations)-1; s++ {
		r0 := rings[s]
		r1 := rings[s+1]
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			target := b
			if alt != nil && i%2 == 1 {
				target = alt
			}
			// Outward normal for (cos, y, sin) increasing y: r0[j] -> r0[i] -> r1[i] -> r1[j]
			target.AddQuad(r0[j], r0[i], r1[i], r1[j], uvScale)
		}
	}

	if capBot {
		st := stations[0]
		if st.r > 1e-5 {
			ctr := [3]float64{0, st.y, 0}
			r0 := rings[0]
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				b.AddTri(ctr, r0[i], r0[j], uvScale)
			}
		}
	}
	if capTop {
		st := stations[len(stations)-1]
		if st.r > 1e-5 {
			ctr := [3]float64{0, st.y, 0}
			rLast := rings[len(rings)-1]
			for i := 0; i < segs; i++ {
				j := (i + 1) % segs
				b.AddTri(ctr, rLast[j], rLast[i], uvScale)
			}
		}
	}
}

// addRingZ adds a circumferential structural band around a Z-axis envelope.
func (b *mashMeshBuilder) AddRingZ(z, cy, rx, ry, width, thick float64, segs int) {
	halfW := width * 0.5
	inner := make([][3]float64, segs)
	outer := make([][3]float64, segs)
	innerF := make([][3]float64, segs)
	outerF := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		inner[i] = [3]float64{rx * ca, cy + ry*sa, z - halfW}
		outer[i] = [3]float64{(rx + thick) * ca, cy + (ry+thick)*sa, z - halfW}
		innerF[i] = [3]float64{rx * ca, cy + ry*sa, z + halfW}
		outerF[i] = [3]float64{(rx + thick) * ca, cy + (ry+thick)*sa, z + halfW}
	}
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		b.AddQuad(outer[i], outer[j], outerF[j], outerF[i], 0.8)   // outer face
		b.AddQuad(inner[j], inner[i], innerF[i], innerF[j], 0.8)   // inner face
		b.AddQuad(innerF[i], outerF[i], outerF[j], innerF[j], 0.8) // +Z rim
		b.AddQuad(outer[i], inner[i], inner[j], outer[j], 0.8)     // -Z rim
	}
}

// addFin builds a tapered 3D aerodynamic fin from a root chord to a tip chord.
// thicknessDir is a unit vector perpendicular to the fin plane.
func (b *mashMeshBuilder) AddFin(rootLead, rootTrail, tipLead, tipTrail, thicknessDir [3]float64, rootHalfT, tipHalfT float64) {
	td := mashVecNorm(thicknessDir)
	rlP := mashVecAdd(rootLead, mashVecScale(td, rootHalfT))
	rlN := mashVecAdd(rootLead, mashVecScale(td, -rootHalfT))
	rtP := mashVecAdd(rootTrail, mashVecScale(td, rootHalfT))
	rtN := mashVecAdd(rootTrail, mashVecScale(td, -rootHalfT))

	tlP := mashVecAdd(tipLead, mashVecScale(td, tipHalfT))
	tlN := mashVecAdd(tipLead, mashVecScale(td, -tipHalfT))
	ttP := mashVecAdd(tipTrail, mashVecScale(td, tipHalfT))
	ttN := mashVecAdd(tipTrail, mashVecScale(td, -tipHalfT))

	// Check orientation of +side normal against thicknessDir so winding is always outward.
	e1 := mashVecSub(rtP, rlP)
	e2 := mashVecSub(tlP, rlP)
	c := mashVecCross(e1, e2)
	dot := c[0]*td[0] + c[1]*td[1] + c[2]*td[2]
	if dot >= 0 {
		b.AddQuad(rlP, rtP, ttP, tlP, 0.5) // +side
		b.AddQuad(rtN, rlN, tlN, ttN, 0.5) // -side
		b.AddQuad(rlN, rlP, tlP, tlN, 0.5) // leading edge
		b.AddQuad(rtP, rtN, ttN, ttP, 0.5) // trailing edge
		b.AddQuad(tlP, ttP, ttN, tlN, 0.5) // tip cap
		b.AddQuad(rlN, rtN, rtP, rlP, 0.5) // root cap
	} else {
		b.AddQuad(rlP, tlP, ttP, rtP, 0.5) // +side
		b.AddQuad(rtN, ttN, tlN, rlN, 0.5) // -side
		b.AddQuad(rlP, rlN, tlN, tlP, 0.5) // leading edge
		b.AddQuad(rtN, rtP, ttP, ttN, 0.5) // trailing edge
		b.AddQuad(tlN, ttN, ttP, tlP, 0.5) // tip cap
		b.AddQuad(rlP, rtP, rtN, rlN, 0.5) // root cap
	}
}

// addPropeller adds a spinner hub and pitched blades around a Z-axis or X-axis shaft.
func (b *mashMeshBuilder) AddPropeller(hub [3]float64, radius float64, blades int, spinAngle float64) {
	// Spinner cone along -Z (push propeller)
	b.AddStrut(
		[3]float64{hub[0], hub[1], hub[2] + radius*0.18},
		[3]float64{hub[0], hub[1], hub[2] - radius*0.24},
		radius*0.16, radius*0.04, 8,
	)
	for i := 0; i < blades; i++ {
		ang := spinAngle + 2.0*math.Pi*float64(i)/float64(blades)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bladeCenter := [3]float64{
			hub[0] + ca*radius*0.54,
			hub[1] + sa*radius*0.54,
			hub[2],
		}
		b.AddRotatedBox(bladeCenter, radius*0.88, radius*0.17, radius*0.045, 0.28, 0, ang)
	}
}

// mashHullStation defines one cross-section of a wooden sailing-ship hull along Z.
type mashHullStation struct {
	z     float64
	keelY float64
	deckY float64
	halfW float64
}

// addBoatHull lofts a curved wooden ship hull with keel, curved chine, flared gunwales, and deck.
func (b *mashMeshBuilder) addBoatHull(stations []mashHullStation, uvScale float64) {
	if len(stations) < 2 {
		return
	}
	// Profile points per station: 7 points from starboard deck -> port deck across keel.
	// Order: starboard deck (0), starboard upper bilge (1), starboard lower bilge (2),
	// keel (3), port lower bilge (4), port upper bilge (5), port deck (6).
	const pts = 7
	rings := make([][pts][3]float64, len(stations))
	for s, st := range stations {
		h := st.deckY - st.keelY
		w := st.halfW
		rings[s] = [pts][3]float64{
			{w, st.deckY, st.z},
			{w * 0.94, st.keelY + h*0.58, st.z},
			{w * 0.62, st.keelY + h*0.18, st.z},
			{0, st.keelY, st.z},
			{-w * 0.62, st.keelY + h*0.18, st.z},
			{-w * 0.94, st.keelY + h*0.58, st.z},
			{-w, st.deckY, st.z},
		}
	}
	for s := 0; s < len(stations)-1; s++ {
		r0 := rings[s]
		r1 := rings[s+1]
		for i := 0; i < pts-1; i++ {
			b.AddQuad(r0[i], r1[i], r1[i+1], r0[i+1], uvScale)
		}
		// Top deck quad
		b.AddQuad(r0[0], r0[pts-1], r1[pts-1], r1[0], uvScale)
	}
	// Transom stern cap (-Z)
	rBack := rings[0]
	ctrBack := [3]float64{0, 0.5 * (stations[0].keelY + stations[0].deckY), stations[0].z}
	for i := 0; i < pts-1; i++ {
		b.AddTri(ctrBack, rBack[i], rBack[i+1], uvScale)
	}
	b.AddTri(ctrBack, rBack[pts-1], rBack[0], uvScale)
	// Bow cap (+Z) if non-zero width
	rFront := rings[len(stations)-1]
	if stations[len(stations)-1].halfW > 1e-4 {
		ctrFront := [3]float64{0, 0.5 * (stations[len(stations)-1].keelY + stations[len(stations)-1].deckY), stations[len(stations)-1].z}
		for i := 0; i < pts-1; i++ {
			b.AddTri(ctrFront, rFront[i+1], rFront[i], uvScale)
		}
		b.AddTri(ctrFront, rFront[0], rFront[pts-1], uvScale)
	}
}

func mashComputeTangents(m *render3d.Mesh) {
	if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == len(m.Positions) {
		return
	}
	m.Tangents = make([]math3d.Vec4, len(m.Positions))
	for i, n := range m.Normals {
		ref := [3]float64{1, 0, 0}
		if math.Abs(float64(n.X)) > 0.9 {
			ref = [3]float64{0, 0, 1}
		}
		nv := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		t := mashVecNorm(mashVecCross(ref, nv))
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
	}
}

// -----------------------------------------------------------------------------
// Style 1: zeppelin — Classic Steampunk Ribbed Dirigible Airship
// -----------------------------------------------------------------------------

func mashBuildZeppelin(bs *mashBuilderSet, rng *mashRNG) {
	ribAmp := rng.RangeFloat(0.032, 0.048)
	propSpin := rng.RangeFloat(0, 2*math.Pi)

	// 1. Ribbed cigar-shaped envelope centered at y=+1.2, spanning z=[-6.5, +6.4].
	const envCY = 1.25
	const envSegs = 24
	const envSteps = 22
	stations := make([]mashStationZ, 0, envSteps+1)
	for i := 0; i <= envSteps; i++ {
		t := float64(i) / float64(envSteps) // 0 = tail (-Z), 1 = nose (+Z)
		z := -6.5 + 12.9*t
		// Asymmetric Zeppelin teardrop profile: fuller forward, sleek taper aft.
		prof := math.Sin(math.Pi * math.Pow(t, 0.82))
		r := 2.15 * math.Pow(math.Max(prof, 0), 0.78)
		if i == 0 || i == envSteps {
			r = 0.08
		}
		stations = append(stations, mashStationZ{
			z:        z,
			cy:       envCY,
			rx:       r,
			ry:       r * 1.04,
			ribAmp:   ribAmp,
			ribCount: 16,
		})
	}
	bs.hull.AddLoftZ(stations, envSegs, true, true, 0.35)

	// 2. Nose mooring cone & bow spire (+Z) + tail cap (-Z).
	bs.trim.AddLoftZ([]mashStationZ{
		{z: 6.20, cy: envCY, rx: 0.56, ry: 0.58},
		{z: 6.62, cy: envCY, rx: 0.24, ry: 0.24},
		{z: 7.00, cy: envCY, rx: 0.04, ry: 0.04},
	}, 16, true, true, 0.8)
	bs.trim.AddLoftZ([]mashStationZ{
		{z: -6.82, cy: envCY, rx: 0.05, ry: 0.05},
		{z: -6.45, cy: envCY, rx: 0.32, ry: 0.33},
	}, 12, true, true, 0.8)

	// 3. Circumferential brass structural bands around the envelope.
	bandZs := []float64{-4.2, -1.8, 0.6, 3.0, 4.9}
	for _, bz := range bandZs {
		t := (bz + 6.5) / 12.9
		prof := math.Sin(math.Pi * math.Pow(t, 0.82))
		r := 2.15 * math.Pow(math.Max(prof, 0), 0.78)
		bs.trim.AddRingZ(bz, envCY, r*(1.0+ribAmp), r*1.04*(1.0+ribAmp), 0.14, 0.06, envSegs)
	}

	// Ventral keel girder spine running beneath the envelope.
	bs.dark.AddBox(-0.22, envCY-2.22, -4.4, 0.22, envCY-1.92, 4.2)

	// 4. Four cruciform tail stabilizer fins (top, bottom, port, starboard) + rudder trim.
	// Top vertical fin
	bs.hull.AddFin(
		[3]float64{0, envCY + 1.05, -2.7},
		[3]float64{0, envCY + 0.52, -5.8},
		[3]float64{0, envCY + 2.65, -4.2},
		[3]float64{0, envCY + 2.45, -6.1},
		[3]float64{1, 0, 0}, 0.10, 0.045,
	)
	bs.trim.AddFin(
		[3]float64{0, envCY + 0.58, -5.65},
		[3]float64{0, envCY + 0.52, -6.15},
		[3]float64{0, envCY + 2.45, -5.95},
		[3]float64{0, envCY + 2.42, -6.32},
		[3]float64{1, 0, 0}, 0.06, 0.035,
	)
	// Bottom ventral fin
	bs.hull.AddFin(
		[3]float64{0, envCY - 1.05, -2.9},
		[3]float64{0, envCY - 0.52, -5.8},
		[3]float64{0, envCY - 2.35, -4.3},
		[3]float64{0, envCY - 2.20, -6.05},
		[3]float64{1, 0, 0}, 0.10, 0.045,
	)
	bs.trim.AddFin(
		[3]float64{0, envCY - 0.58, -5.65},
		[3]float64{0, envCY - 0.52, -6.15},
		[3]float64{0, envCY - 2.20, -5.90},
		[3]float64{0, envCY - 2.16, -6.28},
		[3]float64{1, 0, 0}, 0.06, 0.035,
	)
	// Port & Starboard horizontal stabilizers
	for _, sx := range []float64{-1, 1} {
		bs.hull.AddFin(
			[3]float64{sx * 1.00, envCY, -2.8},
			[3]float64{sx * 0.50, envCY, -5.8},
			[3]float64{sx * 2.55, envCY, -4.2},
			[3]float64{sx * 2.40, envCY, -6.05},
			[3]float64{0, 1, 0}, 0.09, 0.04,
		)
		bs.trim.AddFin(
			[3]float64{sx * 0.55, envCY, -5.65},
			[3]float64{sx * 0.50, envCY, -6.12},
			[3]float64{sx * 2.40, envCY, -5.92},
			[3]float64{sx * 2.36, envCY, -6.26},
			[3]float64{0, 1, 0}, 0.055, 0.032,
		)
	}

	// 5. Underslung wooden & brass passenger gondola.
	gondolaStations := []mashHullStation{
		{z: -2.2, keelY: -2.65, deckY: -1.65, halfW: 0.42},
		{z: -1.4, keelY: -2.80, deckY: -1.55, halfW: 0.84},
		{z: 1.5, keelY: -2.80, deckY: -1.55, halfW: 0.88},
		{z: 2.5, keelY: -2.62, deckY: -1.65, halfW: 0.52},
		{z: 3.1, keelY: -2.32, deckY: -1.82, halfW: 0.14},
	}
	bs.gondola.addBoatHull(gondolaStations, 0.6)
	// Gondola cabin roof & trim rails
	bs.trim.AddFrustumBox(-0.84, -1.60, -1.75, 0.84, -1.42, 2.25, 0.86, 0.90)
	bs.dark.AddBox(-0.68, -1.42, -1.55, 0.68, -1.32, 1.95)
	// Panoramic bridge windows (+Z) and side passenger windows
	bs.glow.AddFrustumBox(-0.62, -2.05, 2.18, 0.62, -1.64, 2.66, 0.78, 0.72)
	for _, sx := range []float64{-1, 1} {
		for _, wz := range []float64{-1.0, -0.25, 0.50, 1.25} {
			bs.glow.AddBox(sx*0.83, -2.06, wz-0.22, sx*0.91, -1.72, wz+0.22)
			bs.trim.AddBox(sx*0.82, -2.10, wz-0.25, sx*0.89, -2.04, wz+0.25)
		}
		// Ventral landing skids
		bs.dark.AddStrut([3]float64{sx * 0.48, -2.75, -1.2}, [3]float64{sx * 0.52, -3.08, -1.1}, 0.05, 0.045, 6)
		bs.dark.AddStrut([3]float64{sx * 0.48, -2.75, 1.3}, [3]float64{sx * 0.52, -3.08, 1.2}, 0.05, 0.045, 6)
		bs.trim.AddBox(sx*0.44, -3.14, -1.55, sx*0.60, -3.02, 1.65)
	}

	// 6. Rigging harness cables connecting envelope bands to gondola.
	cablePairs := [][2]float64{{-1.8, -1.4}, {-0.6, -0.5}, {0.6, 0.5}, {1.8, 1.4}, {3.0, 2.0}}
	for _, sx := range []float64{-1, 1} {
		for _, cp := range cablePairs {
			ez := cp[0]
			gz := cp[1]
			t := (ez + 6.5) / 12.9
			r := 2.15 * math.Pow(math.Max(math.Sin(math.Pi*math.Pow(t, 0.82)), 0), 0.78)
			pTop := [3]float64{sx * r * 0.92, envCY - r*0.42, ez}
			pBot := [3]float64{sx * 0.78, -1.52, gz}
			bs.dark.AddStrut(pTop, pBot, 0.032, 0.032, 6)
		}
	}

	// 7. Twin side propeller nacelles with outrigger struts & 3-blade propellers.
	mashAddZeppelinNacelles(bs, envCY, propSpin)
}

// mashAddZPod builds a tapered cylindrical nacelle pod centered at (cx, cy) along Z.
func (b *mashMeshBuilder) addZPod(cx, cy float64, zStops [][2]float64, segs int) {
	if len(zStops) < 2 {
		return
	}
	rings := make([][][3]float64, len(zStops))
	for s, zs := range zStops {
		ring := make([][3]float64, segs)
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ring[i] = [3]float64{cx + zs[1]*math.Cos(ang), cy + zs[1]*math.Sin(ang), zs[0]}
		}
		rings[s] = ring
	}
	for s := 0; s < len(zStops)-1; s++ {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddQuad(rings[s][i], rings[s][j], rings[s+1][j], rings[s+1][i], 0.8)
		}
	}
	// Back cap
	if zStops[0][1] > 1e-5 {
		ctr := [3]float64{cx, cy, zStops[0][0]}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(ctr, rings[0][j], rings[0][i], 0.8)
		}
	}
	// Front cap
	last := len(zStops) - 1
	if zStops[last][1] > 1e-5 {
		ctr := [3]float64{cx, cy, zStops[last][0]}
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			b.AddTri(ctr, rings[last][i], rings[last][j], 0.8)
		}
	}
}

func mashAddZeppelinNacelles(bs *mashBuilderSet, envCY, propSpin float64) {
	for idx, sx := range []float64{-1, 1} {
		nacX := sx * 2.15
		nacY := -1.85
		nacZ := -0.35
		// Outrigger struts
		bs.dark.AddStrut([3]float64{sx * 0.82, -1.85, 0.15}, [3]float64{nacX, nacY, nacZ + 0.35}, 0.065, 0.055, 8)
		bs.dark.AddStrut([3]float64{sx * 0.82, -2.25, -0.85}, [3]float64{nacX, nacY, nacZ - 0.35}, 0.065, 0.055, 8)
		bs.dark.AddStrut([3]float64{sx * 1.65, envCY - 1.35, -0.35}, [3]float64{nacX, nacY + 0.25, nacZ}, 0.05, 0.045, 6)
		// Engine nacelle pod
		bs.gondola.addZPod(nacX, nacY, [][2]float64{
			{nacZ - 0.92, 0.20},
			{nacZ - 0.42, 0.36},
			{nacZ + 0.42, 0.36},
			{nacZ + 0.88, 0.16},
		}, 12)
		// Brass intake cowling ring at front
		bs.trim.addZPod(nacX, nacY, [][2]float64{
			{nacZ + 0.38, 0.39},
			{nacZ + 0.62, 0.37},
		}, 12)
		// Twin brass exhaust pipes
		bs.trim.AddStrut([3]float64{nacX + sx*0.26, nacY + 0.18, nacZ + 0.15}, [3]float64{nacX + sx*0.36, nacY + 0.26, nacZ - 0.72}, 0.05, 0.04, 6)
		// 3-blade push propeller at aft end of nacelle
		bs.trim.AddPropeller([3]float64{nacX, nacY, nacZ - 1.02}, 0.86, 3, propSpin+float64(idx)*0.65)
	}
}

// -----------------------------------------------------------------------------
// Style 2: skygalleon — JRPG Fantasy Wooden Sailing-Ship Hull under Banded Gasbag
// -----------------------------------------------------------------------------

func mashBuildSkyGalleon(bs *mashBuilderSet, rng *mashRNG) {
	paddleSpin := rng.RangeFloat(0, 2*math.Pi)
	const bagCY = 2.65
	const bagSegs = 20

	// 1. Plump banded fantasy gasbag envelope overhead.
	const steps = 18
	stations := make([]mashStationZ, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := -5.8 + 11.6*t
		prof := math.Sin(math.Pi * math.Pow(t, 0.88))
		rx := 2.25 * math.Pow(math.Max(prof, 0), 0.72)
		ry := 1.95 * math.Pow(math.Max(prof, 0), 0.72)
		if i == 0 || i == steps {
			rx, ry = 0.10, 0.10
		}
		stations = append(stations, mashStationZ{
			z:        z,
			cy:       bagCY,
			rx:       rx,
			ry:       ry,
			ribAmp:   0.045,
			ribCount: 12,
		})
	}
	bs.hull.AddLoftZ(stations, bagSegs, true, true, 0.35)

	// Nose finial & tail finial on gasbag
	bs.trim.addZPod(0, bagCY, [][2]float64{{5.6, 0.42}, {6.35, 0.05}}, 12)
	bs.trim.addZPod(0, bagCY, [][2]float64{{-6.30, 0.05}, {-5.6, 0.40}}, 12)

	// 5 decorative brass/leather harness bands around the gasbag
	for _, bz := range []float64{-3.6, -1.8, 0.0, 1.8, 3.6} {
		t := (bz + 5.8) / 11.6
		prof := math.Sin(math.Pi * math.Pow(t, 0.88))
		rx := 2.25 * math.Pow(math.Max(prof, 0), 0.72)
		ry := 1.95 * math.Pow(math.Max(prof, 0), 0.72)
		bs.trim.AddRingZ(bz, bagCY, rx*1.045, ry*1.045, 0.18, 0.07, bagSegs)
	}

	// Aft fantasy rudder fin attached to gasbag stern
	bs.hull.AddFin(
		[3]float64{0, bagCY + 0.95, -3.0},
		[3]float64{0, bagCY + 0.35, -5.6},
		[3]float64{0, bagCY + 2.55, -4.6},
		[3]float64{0, bagCY + 2.15, -6.5},
		[3]float64{1, 0, 0}, 0.10, 0.04,
	)
	bs.hull.AddFin(
		[3]float64{0, bagCY - 0.85, -3.2},
		[3]float64{0, bagCY - 0.35, -5.6},
		[3]float64{0, bagCY - 1.95, -4.8},
		[3]float64{0, bagCY - 1.75, -6.4},
		[3]float64{1, 0, 0}, 0.09, 0.04,
	)
	bs.trim.AddStrut([3]float64{0, bagCY + 0.95, -3.0}, [3]float64{0, bagCY + 2.55, -4.6}, 0.06, 0.04, 6)

	// 2. Wooden sailing-ship hull suspended below.
	hullStations := []mashHullStation{
		{z: -4.2, keelY: -2.05, deckY: -0.35, halfW: 1.05},
		{z: -2.6, keelY: -2.55, deckY: -0.75, halfW: 1.55},
		{z: 0.2, keelY: -2.65, deckY: -0.95, halfW: 1.65},
		{z: 2.6, keelY: -2.45, deckY: -0.82, halfW: 1.32},
		{z: 4.3, keelY: -2.00, deckY: -0.58, halfW: 0.65},
		{z: 5.3, keelY: -1.35, deckY: -0.45, halfW: 0.10},
	}
	bs.gondola.addBoatHull(hullStations, 0.5)

	// Keel fin and stern rudder beneath ship hull
	bs.dark.AddBox(-0.12, -2.92, -3.5, 0.12, -2.50, 3.8)
	bs.gondola.AddFin(
		[3]float64{0, -1.65, -4.15},
		[3]float64{0, -1.65, -5.05},
		[3]float64{0, -2.85, -4.15},
		[3]float64{0, -2.75, -4.95},
		[3]float64{1, 0, 0}, 0.07, 0.04,
	)

	// Raised aft quarterdeck / captain's cabin with glowing stern gallery windows
	bs.gondola.AddFrustumBox(-1.32, -0.85, -4.18, 1.32, 0.15, -2.10, 0.92, 0.96)
	bs.trim.AddBox(-1.36, 0.12, -4.24, 1.36, 0.24, -2.04)
	// Stern gallery glowing windows (-Z) and side cabin windows
	for _, wx := range []float64{-0.78, -0.26, 0.26, 0.78} {
		bs.glow.AddBox(wx-0.16, -0.58, -4.22, wx+0.16, -0.08, -4.12)
		bs.trim.AddBox(wx-0.19, -0.62, -4.24, wx+0.19, -0.55, -4.11)
	}
	for _, sx := range []float64{-1, 1} {
		for _, wz := range []float64{-3.65, -2.90} {
			bs.glow.AddBox(sx*1.24, -0.54, wz-0.22, sx*1.34, -0.10, wz+0.22)
		}
		// Brass deck gunwale railings along midship
		bs.trim.AddStrut([3]float64{sx * 1.54, -0.52, -2.0}, [3]float64{sx * 1.24, -0.40, 2.7}, 0.05, 0.05, 6)
		for _, rz := range []float64{-1.6, -0.5, 0.6, 1.7, 2.6} {
			rx := 1.54 - math.Max(0, rz)*0.10
			bs.trim.AddStrut([3]float64{sx * rx, -0.92, rz}, [3]float64{sx * rx, -0.45, rz}, 0.04, 0.04, 6)
		}
	}

	// Projecting bowsprit at +Z with brass collar
	bs.gondola.AddStrut([3]float64{0, -0.62, 4.2}, [3]float64{0, 0.35, 7.1}, 0.14, 0.05, 8)
	bs.trim.AddStrut([3]float64{0, -0.42, 4.8}, [3]float64{0, -0.28, 5.2}, 0.16, 0.15, 8)

	// Twin wooden masts & rigging harness ropes connecting hull to gasbag
	for _, mz := range []float64{-1.4, 1.8} {
		bs.gondola.AddStrut([3]float64{0, -0.90, mz}, [3]float64{0, bagCY - 1.65, mz}, 0.13, 0.10, 8)
	}
	for _, sx := range []float64{-1, 1} {
		for _, rz := range []float64{-3.4, -1.8, 0.0, 1.8, 3.4} {
			t := (rz + 5.8) / 11.6
			prof := math.Sin(math.Pi * math.Pow(t, 0.88))
			rx := 2.25 * math.Pow(math.Max(prof, 0), 0.72)
			ry := 1.95 * math.Pow(math.Max(prof, 0), 0.72)
			pTop := [3]float64{sx * rx * 0.94, bagCY - ry*0.32, rz}
			hullX := 1.48
			if math.Abs(rz) > 2.5 {
				hullX = 1.05
			}
			pBot := [3]float64{sx * hullX, -0.65, rz}
			bs.dark.AddStrut(pTop, pBot, 0.036, 0.036, 6)
		}
	}

	// 3. Twin side spinning paddle-propellers on outrigger booms.
	for idx, sx := range []float64{-1, 1} {
		hub := [3]float64{sx * 2.55, -1.15, 0.25}
		// Outrigger support booms
		bs.dark.AddStrut([3]float64{sx * 1.55, -1.15, 0.85}, [3]float64{hub[0], hub[1], hub[2] + 0.15}, 0.08, 0.06, 8)
		bs.dark.AddStrut([3]float64{sx * 1.55, -1.15, -0.35}, [3]float64{hub[0], hub[1], hub[2] - 0.15}, 0.08, 0.06, 8)
		// Axle drum
		bs.trim.AddStrut([3]float64{hub[0] - sx*0.35, hub[1], hub[2]}, [3]float64{hub[0] + sx*0.35, hub[1], hub[2]}, 0.18, 0.18, 10)
		// 6 radial paddle-propeller blades rotating around X axis
		for bIdx := 0; bIdx < 6; bIdx++ {
			ang := paddleSpin + float64(idx)*0.5 + 2.0*math.Pi*float64(bIdx)/6.0
			cy := hub[1] + math.Cos(ang)*0.68
			cz := hub[2] + math.Sin(ang)*0.68
			bs.trim.AddStrut(hub, [3]float64{hub[0], cy, cz}, 0.04, 0.035, 6)
			bs.gondola.AddRotatedBox([3]float64{hub[0], hub[1] + math.Cos(ang)*0.86, hub[2] + math.Sin(ang)*0.86}, 0.56, 0.34, 0.06, -ang+0.25, 0, 0)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: balloon — Classic Striped Teardrop Hot-Air Balloon
// -----------------------------------------------------------------------------

func mashBuildBalloon(bs *mashBuilderSet, rng *mashRNG) {
	goreAmp := rng.RangeFloat(0.028, 0.046)
	bagShift := rng.RangeFloat(-0.08, 0.08)

	// 1. Classic striped teardrop envelope (y from -1.0 to +6.4, max radius ~3.45).
	profile := []mashStationY{
		{y: -1.00, r: 0.72, goreAmp: goreAmp * 0.4},
		{y: -0.45, r: 0.96, goreAmp: goreAmp * 0.6},
		{y: 0.25, r: 1.48, goreAmp: goreAmp * 0.8},
		{y: 1.05, r: 2.18, goreAmp: goreAmp},
		{y: 1.95, r: 2.86, goreAmp: goreAmp},
		{y: 2.90, r: 3.34, goreAmp: goreAmp},
		{y: 3.80, r: 3.46, goreAmp: goreAmp},
		{y: 4.65, r: 3.22, goreAmp: goreAmp},
		{y: 5.35, r: 2.62, goreAmp: goreAmp * 0.85},
		{y: 5.90, r: 1.72, goreAmp: goreAmp * 0.65},
		{y: 6.26, r: 0.82, goreAmp: goreAmp * 0.35},
		{y: 6.42, r: 0.16, goreAmp: 0},
	}
	bs.hull.addLoftYStriped(&bs.trim, profile, 16, false, true, 0.35)

	// Crown vent cap at top and throat skirt collar at bottom
	bs.trim.addLoftYStriped(nil, []mashStationY{
		{y: 6.32, r: 0.68},
		{y: 6.48, r: 0.55},
		{y: 6.52, r: 0.12},
	}, 16, false, true, 0.8)
	bs.dark.addLoftYStriped(nil, []mashStationY{
		{y: -1.22, r: 0.74},
		{y: -0.98, r: 0.76},
	}, 16, false, false, 0.8)

	// 2. Burner rig & glowing burner flame beneath the throat.
	const burnerY = -1.78
	// Square steel burner frame
	bs.dark.AddBox(-0.46, burnerY-0.06, -0.46, 0.46, burnerY+0.06, -0.38)
	bs.dark.AddBox(-0.46, burnerY-0.06, 0.38, 0.46, burnerY+0.06, 0.46)
	bs.dark.AddBox(-0.46, burnerY-0.06, -0.38, -0.38, burnerY+0.06, 0.38)
	bs.dark.AddBox(0.38, burnerY-0.06, -0.38, 0.46, burnerY+0.06, 0.38)
	// Twin brass fuel coils / nozzles
	for _, sx := range []float64{-0.16, 0.16} {
		bs.trim.AddStrut([3]float64{sx, burnerY - 0.14, 0}, [3]float64{sx, burnerY + 0.16, 0}, 0.11, 0.09, 10)
	}
	// Central glowing flame plume rising toward the throat
	bs.glow.addLoftYStriped(nil, []mashStationY{
		{y: burnerY + 0.14, r: 0.14},
		{y: burnerY + 0.38, r: 0.24},
		{y: burnerY + 0.74, r: 0.10},
		{y: burnerY + 0.92, r: 0.02},
	}, 10, true, true, 0.8)

	// 3. Suspension ropes from envelope throat through burner corners down to basket rim.
	const basketTopY = -2.72
	const basketBotY = -4.18
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pThroat := [3]float64{sx * 0.52, -1.16, sz * 0.52}
			pBurner := [3]float64{sx * 0.42, burnerY, sz * 0.42}
			pBasket := [3]float64{sx * 0.72, basketTopY, sz * 0.72}
			bs.dark.AddStrut(pThroat, pBurner, 0.028, 0.028, 6)
			bs.dark.AddStrut(pBurner, pBasket, 0.032, 0.032, 6)
		}
	}
	// Additional mid-side shroud cables for classic balloon silhouette
	for _, ang := range []float64{0, math.Pi * 0.5, math.Pi, math.Pi * 1.5} {
		ca, sa := math.Cos(ang), math.Sin(ang)
		bs.dark.AddStrut([3]float64{ca * 0.72, -1.14, sa * 0.72}, [3]float64{ca * 0.72, basketTopY, sa * 0.72}, 0.022, 0.022, 6)
	}

	// 4. Woven wicker passenger basket with reinforced rails and ballast sandbags.
	// Outer basket walls (hollowed open-top wicker box)
	bs.gondola.AddBox(-0.76, basketBotY, -0.76, 0.76, basketBotY+0.14, 0.76) // floor
	bs.gondola.AddBox(-0.76, basketBotY+0.14, -0.76, 0.76, basketTopY, -0.64)
	bs.gondola.AddBox(-0.76, basketBotY+0.14, 0.64, 0.76, basketTopY, 0.76)
	bs.gondola.AddBox(-0.76, basketBotY+0.14, -0.64, -0.64, basketTopY, 0.64)
	bs.gondola.AddBox(0.64, basketBotY+0.14, -0.64, 0.76, basketTopY, 0.64)

	// Woven horizontal trim ribs & leather top bolster rail
	for _, wy := range []float64{-3.75, -3.28} {
		bs.trim.AddBox(-0.80, wy-0.04, -0.80, 0.80, wy+0.04, 0.80)
	}
	bs.trim.AddBox(-0.82, basketTopY-0.06, -0.82, 0.82, basketTopY+0.08, -0.62)
	bs.trim.AddBox(-0.82, basketTopY-0.06, 0.62, 0.82, basketTopY+0.08, 0.82)
	bs.trim.AddBox(-0.82, basketTopY-0.06, -0.62, -0.62, basketTopY+0.08, 0.62)
	bs.trim.AddBox(0.62, basketTopY-0.06, -0.62, 0.82, basketTopY+0.08, 0.62)

	// 4 reinforced corner posts
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bs.dark.AddBox(sx*0.74-0.06, basketBotY-0.04, sz*0.74-0.06, sx*0.74+0.06, basketTopY+0.06, sz*0.74+0.06)
		}
	}

	// 4 ballast sandbags hanging from the basket sides
	sandbagPos := [][2]float64{
		{0.86, 0.25 + bagShift},
		{-0.86, -0.25 - bagShift},
		{0.22 - bagShift, 0.86},
		{-0.22 + bagShift, -0.86},
	}
	for _, sp := range sandbagPos {
		bs.hull.AddFrustumBox(sp[0]-0.11, -3.55, sp[1]-0.11, sp[0]+0.11, -3.12, sp[1]+0.11, 0.65, 0.65)
		bs.dark.AddStrut([3]float64{sp[0], -3.12, sp[1]}, [3]float64{sp[0] * 0.90, basketTopY, sp[1] * 0.90}, 0.018, 0.018, 5)
	}
}

// -----------------------------------------------------------------------------
// Style 4: blimp — Sleek Modern/Cyberpunk Advertising Blimp
// -----------------------------------------------------------------------------

func mashBuildBlimp(bs *mashBuilderSet, rng *mashRNG) {
	propSpin := rng.RangeFloat(0, 2*math.Pi)
	const envCY = 0.85
	const envSegs = 28

	// 1. Smooth aerodynamic rounded envelope (no ribs), spanning z=[-6.8, +6.8].
	const steps = 22
	stations := make([]mashStationZ, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		z := -6.8 + 13.6*t
		prof := math.Sin(math.Pi * math.Pow(t, 0.78))
		rx := 2.30 * math.Pow(math.Max(prof, 0), 0.70)
		ry := 2.18 * math.Pow(math.Max(prof, 0), 0.70)
		if i == 0 || i == steps {
			rx, ry = 0.06, 0.06
		}
		stations = append(stations, mashStationZ{
			z:  z,
			cy: envCY,
			rx: rx,
			ry: ry,
		})
	}
	bs.hull.AddLoftZ(stations, envSegs, true, true, 0.35)

	// Nose mooring disc (+Z)
	bs.trim.addZPod(0, envCY, [][2]float64{{6.55, 0.42}, {6.95, 0.14}}, 16)

	// 2. Four sleek swept-back tail fins.
	// Vertical dorsal & ventral fins
	bs.hull.AddFin(
		[3]float64{0, envCY + 0.95, -3.1},
		[3]float64{0, envCY + 0.45, -6.2},
		[3]float64{0, envCY + 2.55, -5.0},
		[3]float64{0, envCY + 2.35, -6.7},
		[3]float64{1, 0, 0}, 0.09, 0.035,
	)
	bs.hull.AddFin(
		[3]float64{0, envCY - 0.95, -3.2},
		[3]float64{0, envCY - 0.45, -6.2},
		[3]float64{0, envCY - 2.35, -5.0},
		[3]float64{0, envCY - 2.15, -6.65},
		[3]float64{1, 0, 0}, 0.09, 0.035,
	)
	// Horizontal port & starboard swept fins
	for _, sx := range []float64{-1, 1} {
		bs.hull.AddFin(
			[3]float64{sx * 0.95, envCY, -3.1},
			[3]float64{sx * 0.45, envCY, -6.2},
			[3]float64{sx * 2.50, envCY, -5.0},
			[3]float64{sx * 2.32, envCY, -6.65},
			[3]float64{0, 1, 0}, 0.085, 0.035,
		)
	}

	// 3. Glowing side advertising billboard panels mounted along port & starboard flanks.
	for _, sx := range []float64{-1, 1} {
		// Dark bezel frame following the curved mid-flank
		bs.dark.AddBox(sx*2.18, envCY-0.88, -2.55, sx*2.42, envCY+0.88, 3.05)
		// Glowing billboard LED screen slightly proud of the bezel
		bs.glow.AddBox(sx*2.32, envCY-0.74, -2.38, sx*2.48, envCY+0.74, 2.88)
		// Corner trim mounting brackets
		for _, bz := range []float64{-2.2, 0.25, 2.7} {
			bs.trim.AddStrut([3]float64{sx * 1.95, envCY + 0.95, bz}, [3]float64{sx * 2.34, envCY + 0.85, bz}, 0.05, 0.045, 6)
			bs.trim.AddStrut([3]float64{sx * 1.95, envCY - 0.95, bz}, [3]float64{sx * 2.34, envCY - 0.85, bz}, 0.05, 0.045, 6)
		}
	}
	// Dorsal navigation beacon strip
	bs.glow.AddBox(-0.12, envCY+2.14, -1.6, 0.12, envCY+2.28, 2.2)

	// 4. Compact underslung twin-prop cabin.
	cabinStations := []mashHullStation{
		{z: -1.8, keelY: -2.18, deckY: -1.28, halfW: 0.48},
		{z: -0.9, keelY: -2.32, deckY: -1.20, halfW: 0.78},
		{z: 1.4, keelY: -2.32, deckY: -1.20, halfW: 0.78},
		{z: 2.3, keelY: -2.14, deckY: -1.32, halfW: 0.44},
		{z: 2.7, keelY: -1.88, deckY: -1.48, halfW: 0.14},
	}
	bs.gondola.addBoatHull(cabinStations, 0.6)
	// Wrap-around glowing cockpit windshield & side glass
	bs.glow.AddFrustumBox(-0.62, -1.82, 1.55, 0.62, -1.34, 2.48, 0.76, 0.72)
	for _, sx := range []float64{-1, 1} {
		bs.glow.AddBox(sx*0.74, -1.82, -0.75, sx*0.82, -1.42, 1.35)
		// Twin compact ducted propeller pods on short outriggers
		podX := sx * 1.42
		podY := -1.78
		podZ := -0.55
		bs.dark.AddStrut([3]float64{sx * 0.72, -1.78, -0.55}, [3]float64{podX, podY, podZ}, 0.08, 0.07, 8)
		bs.gondola.addZPod(podX, podY, [][2]float64{
			{podZ - 0.45, 0.18},
			{podZ + 0.42, 0.22},
		}, 10)
		// Shroud ring
		bs.trim.addZPod(podX, podY, [][2]float64{
			{podZ - 0.62, 0.48},
			{podZ - 0.28, 0.48},
		}, 14)
		bs.trim.AddPropeller([3]float64{podX, podY, podZ - 0.48}, 0.42, 3, propSpin+sx*0.4)
	}
	// Ventral landing wheel strut
	bs.dark.AddStrut([3]float64{0, -2.28, 0.2}, [3]float64{0, -2.62, 0.2}, 0.06, 0.06, 6)
	bs.dark.AddBox(-0.14, -2.76, -0.02, 0.14, -2.54, 0.42)
}

// -----------------------------------------------------------------------------
// Style 5: carrier — Sci-Fi Armored Twin-Hull Heavy Sky-Dreadnought
// -----------------------------------------------------------------------------

func mashBuildCarrier(bs *mashBuilderSet, rng *mashRNG) {
	turretYaw := rng.RangeFloat(-0.22, 0.22)

	// 1. Twin armored catamaran pontoon hulls at x = ±2.15, z = [-6.6, +6.6].
	for _, sx := range []float64{-1, 1} {
		cx := sx * 2.15
		// Main armored hull body
		bs.hull.AddBox(cx-0.95, -1.15, -5.4, cx+0.95, 0.65, 4.6)
		// Sloped armored bow prow (+Z)
		bs.hull.AddRotatedBox([3]float64{cx, -0.15, 5.55}, 1.65, 1.45, 2.25, -0.22, 0, 0)
		bs.trim.AddBox(cx-0.68, -0.65, 6.15, cx+0.68, 0.35, 6.75)
		// Side armor bevel skirts
		bs.gondola.AddBox(cx+sx*0.88, -0.88, -4.8, cx+sx*1.16, 0.38, 4.4)
		// Ventral keel spine
		bs.dark.AddBox(cx-0.55, -1.48, -4.6, cx+0.55, -1.12, 4.2)

		// Rear heavy main thruster engines (2 stacked/paired per hull at -Z)
		for _, ty := range []float64{-0.58, 0.18} {
			bs.dark.addZPod(cx, ty, [][2]float64{{-6.55, 0.46}, {-5.35, 0.56}}, 12)
			bs.trim.addZPod(cx, ty, [][2]float64{{-6.72, 0.42}, {-6.45, 0.48}}, 12)
			bs.glow.addZPod(cx, ty, [][2]float64{{-6.82, 0.34}, {-6.52, 0.38}}, 12)
		}

		// Ventral hover-lift thruster pods (2 per hull)
		for _, hz := range []float64{-2.6, 2.4} {
			bs.dark.AddStrut([3]float64{cx, -1.42, hz}, [3]float64{cx, -1.82, hz}, 0.52, 0.42, 10)
			bs.trim.AddStrut([3]float64{cx, -1.74, hz}, [3]float64{cx, -1.86, hz}, 0.46, 0.42, 10)
			bs.glow.AddStrut([3]float64{cx, -1.82, hz}, [3]float64{cx, -1.94, hz}, 0.36, 0.32, 10)
		}

		// Side defense turret sponsons (2 per side)
		for idx, tz := range []float64{-1.8, 2.2} {
			spx := cx + sx*1.28
			bs.gondola.AddBox(spx-0.38, -0.45, tz-0.55, spx+0.38, 0.22, tz+0.55)
			yaw := turretYaw * float64(1-2*(idx%2))
			bs.trim.AddRotatedBox([3]float64{spx + sx*0.12, 0.32, tz}, 0.46, 0.26, 0.52, 0, yaw, 0)
			// Twin barrels
			bs.trim.AddStrut([3]float64{spx + sx*0.25, 0.34, tz + 0.12}, [3]float64{spx + sx*0.88, 0.38, tz + 0.12 + math.Sin(yaw)*0.5}, 0.045, 0.038, 6)
			bs.trim.AddStrut([3]float64{spx + sx*0.25, 0.34, tz - 0.12}, [3]float64{spx + sx*0.88, 0.38, tz - 0.12 + math.Sin(yaw)*0.5}, 0.045, 0.038, 6)
		}
	}

	// 2. Heavy cross-hull armored bridge deck & ventral hangar bay connecting the twin hulls.
	bs.dark.AddBox(-1.35, -0.82, -4.6, 1.35, 0.42, 4.4)
	// Ventral glowing hangar bay aperture at +Z
	bs.glow.AddBox(-0.88, -0.62, 4.35, 0.88, -0.05, 4.52)

	// 3. Dorsal armored flight deck spanning the full width.
	bs.gondola.AddBox(-2.95, 0.55, -5.6, 2.95, 0.88, 5.4)
	// Angled bow flight deck lip
	bs.gondola.AddFrustumBox(-2.85, 0.58, 5.35, 2.85, 0.86, 6.25, 0.82, 0.90)
	// Glowing runway guide strips & landing pads on flight deck
	bs.glow.AddBox(-0.14, 0.86, -5.2, 0.14, 0.93, 5.5)
	for _, sx := range []float64{-1, 1} {
		bs.glow.AddBox(sx*1.55-0.08, 0.86, -5.0, sx*1.55+0.08, 0.92, 5.0)
		// Deck edge safety trim rails
		bs.trim.AddBox(sx*2.86, 0.86, -5.4, sx*2.98, 1.02, 5.2)
	}

	// 4. Starboard-offset armored island command superstructure (bridge tower).
	const islX = 1.95
	bs.hull.AddFrustumBox(islX-0.68, 0.88, -2.85, islX+0.68, 2.15, 0.45, 0.88, 0.90)
	bs.hull.AddFrustumBox(islX-0.56, 2.15, -2.45, islX+0.56, 2.82, 0.25, 0.85, 0.88)
	// Glowing panoramic bridge command windows
	bs.glow.AddBox(islX-0.52, 2.26, -0.05, islX+0.52, 2.60, 0.32)
	bs.glow.AddBox(islX-0.60, 2.26, -2.15, islX-0.48, 2.58, 0.15)
	// Communications mast & radar array atop bridge
	bs.trim.AddStrut([3]float64{islX, 2.80, -1.25}, [3]float64{islX, 3.85, -1.25}, 0.08, 0.04, 8)
	bs.trim.AddBox(islX-0.48, 3.38, -1.32, islX+0.48, 3.50, -1.18)
	bs.trim.AddBox(islX-0.30, 3.68, -1.30, islX+0.30, 3.76, -1.20)
}

// mashNormalizeCenterAndScale centers all builders at (0, 0, 0) and uniformly
// scales the vehicle so its primary dimension (Z length, or Y height for balloon)
// equals targetDim.
func mashNormalizeCenterAndScale(bs *mashBuilderSet, style AirshipStyle, targetDim float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.pos {
			minX = min(minX, float64(p.X))
			minY = min(minY, float64(p.Y))
			minZ = min(minZ, float64(p.Z))
			maxX = max(maxX, float64(p.X))
			maxY = max(maxY, float64(p.Y))
			maxZ = max(maxZ, float64(p.Z))
		}
	}
	if math.IsInf(minX, 1) {
		return
	}

	cx := 0.5 * (minX + maxX)
	cy := 0.5 * (minY + maxY)
	cz := 0.5 * (minZ + maxZ)

	curSpan := maxZ - minZ
	if style == AirshipStyleBalloon {
		curSpan = maxY - minY
	}
	scale := 1.0
	if curSpan > 1e-6 {
		scale = targetDim / curSpan
	}

	for _, b := range bs.AllBuilders() {
		for i, p := range b.pos {
			b.pos[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * scale),
				Y: float32((float64(p.Y) - cy) * scale),
				Z: float32((float64(p.Z) - cz) * scale),
			}
		}
	}
}

type mashMatSlot struct {
	name      string
	builder   *mashMeshBuilder
	color     math3d.Vec4
	roughness float32
	metallic  float32
	emissive  math3d.Vec3
}

// BuildMeshAirship generates a procedural sky-vehicle scene ready for GLB export.
func BuildMeshAirship(opts MeshAirshipOptions) (*scenemodel.Built, MeshAirshipReport, error) {
	norm, err := mashResolveOptions(opts)
	if err != nil {
		return nil, MeshAirshipReport{}, err
	}

	rng := mashNewRNG(norm.seed)
	var bs mashBuilderSet
	switch norm.style {
	case AirshipStyleZeppelin:
		mashBuildZeppelin(&bs, rng)
	case AirshipStyleSkyGalleon:
		mashBuildSkyGalleon(&bs, rng)
	case AirshipStyleBalloon:
		mashBuildBalloon(&bs, rng)
	case AirshipStyleBlimp:
		mashBuildBlimp(&bs, rng)
	case AirshipStyleCarrier:
		mashBuildCarrier(&bs, rng)
	default:
		return nil, MeshAirshipReport{}, fmt.Errorf("gen mesh airship: unsupported style %q", norm.style)
	}

	mashNormalizeCenterAndScale(&bs, norm.style, norm.length)

	hullRough := float32(0.76)
	hullMetal := float32(0.06)
	gondolaRough := float32(0.64)
	gondolaMetal := float32(0.16)
	switch norm.style {
	case AirshipStyleBlimp:
		hullRough, hullMetal = 0.42, 0.14
		gondolaRough, gondolaMetal = 0.36, 0.45
	case AirshipStyleCarrier:
		hullRough, hullMetal = 0.44, 0.68
		gondolaRough, gondolaMetal = 0.52, 0.58
	}

	glowColor := math3d.Vec4{X: norm.trimColor[0], Y: norm.trimColor[1], Z: norm.trimColor[2], W: 1.0}
	glowRough := float32(0.22)
	glowMetal := float32(0.25)
	glowEmissive := math3d.Vec3{}
	if norm.glow {
		switch norm.style {
		case AirshipStyleBlimp:
			glowColor = math3d.Vec4{X: 0.22, Y: 0.86, Z: 1.0, W: 1.0}
			glowEmissive = math3d.Vec3{X: 0.42, Y: 1.35, Z: 1.75}
		case AirshipStyleCarrier:
			glowColor = math3d.Vec4{X: 0.18, Y: 0.78, Z: 1.0, W: 1.0}
			glowEmissive = math3d.Vec3{X: 0.35, Y: 1.25, Z: 1.85}
		case AirshipStyleBalloon:
			glowColor = math3d.Vec4{X: 1.0, Y: 0.55, Z: 0.12, W: 1.0}
			glowEmissive = math3d.Vec3{X: 1.85, Y: 0.85, Z: 0.18}
		default:
			glowColor = math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.42, W: 1.0}
			glowEmissive = math3d.Vec3{X: 1.45, Y: 1.05, Z: 0.45}
		}
		glowRough = 0.18
		glowMetal = 0.05
	} else {
		glowColor = math3d.Vec4{X: 0.06, Y: 0.08, Z: 0.11, W: 1.0}
	}

	slots := []mashMatSlot{
		{
			name:      "airship_hull",
			builder:   &bs.hull,
			color:     math3d.Vec4{X: norm.hullColor[0], Y: norm.hullColor[1], Z: norm.hullColor[2], W: 1.0},
			roughness: hullRough,
			metallic:  hullMetal,
		},
		{
			name:      "airship_gondola",
			builder:   &bs.gondola,
			color:     math3d.Vec4{X: norm.gondolaColor[0], Y: norm.gondolaColor[1], Z: norm.gondolaColor[2], W: 1.0},
			roughness: gondolaRough,
			metallic:  gondolaMetal,
		},
		{
			name:      "airship_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: norm.trimColor[0], Y: norm.trimColor[1], Z: norm.trimColor[2], W: 1.0},
			roughness: 0.32,
			metallic:  0.78,
		},
		{
			name:      "airship_dark",
			builder:   &bs.dark,
			color:     math3d.Vec4{X: 0.055, Y: 0.058, Z: 0.066, W: 1.0},
			roughness: 0.58,
			metallic:  0.42,
		},
		{
			name:      "airship_glow",
			builder:   &bs.glow,
			color:     glowColor,
			roughness: glowRough,
			metallic:  glowMetal,
			emissive:  glowEmissive,
		},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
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
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mashComputeTangents(&mesh)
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
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, MeshAirshipReport{}, fmt.Errorf("gen mesh airship: style %q produced no geometry", norm.style)
	}

	nodeName := "airship_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshAirshipReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	primarySpan := bounds.Max[2] - bounds.Min[2]
	if norm.style == AirshipStyleBalloon {
		primarySpan = bounds.Max[1] - bounds.Min[1]
	}

	report := MeshAirshipReport{
		Style:       norm.style,
		Length:      primarySpan,
		Glow:        norm.glow,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteMeshAirshipGLB generates the requested airship and writes it atomically as a GLB file.
func WriteMeshAirshipGLB(path string, opts MeshAirshipOptions) (MeshAirshipReport, error) {
	if strings.TrimSpace(path) == "" {
		return MeshAirshipReport{}, fmt.Errorf("gen mesh airship: output path is empty")
	}
	built, report, err := BuildMeshAirship(opts)
	if err != nil {
		return MeshAirshipReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAirshipReport{}, fmt.Errorf("gen mesh airship: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return MeshAirshipReport{}, err
	}
	if err := mashWriteFileAtomic(path, glbBytes); err != nil {
		return MeshAirshipReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

func mashWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshairship-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
