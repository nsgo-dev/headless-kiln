package authormeshshrinkwrap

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

// ShipStyle identifies one of the 5 procedural ship and starcraft presets
// supported by BuildMeshShip and WriteMeshShipGLB.
type ShipStyle string

const (
	ShipStyleGalleon     ShipStyle = "galleon"
	ShipStyleCaravel     ShipStyle = "caravel"
	ShipStyleFreighter   ShipStyle = "freighter"
	ShipStylePatrol      ShipStyle = "patrol"
	ShipStyleStarfighter ShipStyle = "starfighter"

	// DefaultShipStyle is the default ship preset when Style is empty.
	DefaultShipStyle ShipStyle = ShipStyleGalleon
	// MinShipLength is the minimum allowed ship length in metres.
	MinShipLength = 1.0
	// MaxShipLength is the maximum allowed ship length in metres.
	MaxShipLength = 250.0

	// DefaultShipHullColor is the default sRGB hex colour for wooden hulls.
	DefaultShipHullColor = "#5c3a21"
	// DefaultShipSailColor is the default sRGB hex colour for canvas sails.
	DefaultShipSailColor = "#efe6d2"
	// DefaultShipTrimColor is the default sRGB hex colour for metallic/wood trim.
	DefaultShipTrimColor = "#c89b44"
	// DefaultShipSeed is the default deterministic variation seed.
	DefaultShipSeed int64 = 1
)

// ShipStyles returns all 5 supported ship styles in canonical order.
func ShipStyles() []ShipStyle {
	return []ShipStyle{
		ShipStyleGalleon,
		ShipStyleCaravel,
		ShipStyleFreighter,
		ShipStylePatrol,
		ShipStyleStarfighter,
	}
}

// ShipStyleNames returns the canonical string names of all supported ship styles.
func ShipStyleNames() []string {
	styles := ShipStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// ParseShipStyle validates and normalizes a ship style name.
func ParseShipStyle(raw string) (ShipStyle, error) {
	norm := ShipStyle(strings.ToLower(strings.TrimSpace(raw)))
	if norm == "" {
		return DefaultShipStyle, nil
	}
	switch norm {
	case ShipStyleGalleon, ShipStyleCaravel, ShipStyleFreighter, ShipStylePatrol, ShipStyleStarfighter:
		return norm, nil
	default:
		return "", fmt.Errorf("gen mesh ship: unsupported style %q (want one of: %s)", raw, strings.Join(ShipStyleNames(), ", "))
	}
}

// DefaultShipLength returns the default overall length in metres for a ship style.
func DefaultShipLength(style ShipStyle) float64 {
	switch style {
	case ShipStyleGalleon, ShipStyleFreighter:
		return 18.0
	case ShipStyleCaravel, ShipStylePatrol:
		return 12.0
	case ShipStyleStarfighter:
		return 10.0
	default:
		return 18.0
	}
}

// DefaultShipSails returns the default billowing-sails toggle for a ship style.
func DefaultShipSails(style ShipStyle) bool {
	return style == ShipStyleGalleon || style == ShipStyleCaravel
}

// DefaultShipGlow returns the default cabin/thruster glow toggle for a ship style.
func DefaultShipGlow(style ShipStyle) bool {
	return style == ShipStyleStarfighter
}

// DefaultShipColors returns the default hull, sail/accent, and trim sRGB hex colours for a style.
func DefaultShipColors(style ShipStyle) (hull, sail, trim string) {
	switch style {
	case ShipStyleCaravel:
		return "#6b4428", "#f2e8d4", "#b5893e"
	case ShipStyleFreighter:
		return "#3b4e63", "#b84634", "#d9a441"
	case ShipStylePatrol:
		return "#d4dce4", "#2e465e", "#e05a33"
	case ShipStyleStarfighter:
		return "#7a8594", "#c94038", "#3ec8ff"
	default:
		return DefaultShipHullColor, DefaultShipSailColor, DefaultShipTrimColor
	}
}

// MeshShipOptions configures procedural ship and starcraft generation.
type MeshShipOptions struct {
	Style     ShipStyle `json:"style,omitempty"`
	Length    float64   `json:"length,omitempty"`
	Sails     *bool     `json:"sails,omitempty"`
	Glow      *bool     `json:"glow,omitempty"`
	HullColor string    `json:"hullColor,omitempty"`
	SailColor string    `json:"sailColor,omitempty"`
	TrimColor string    `json:"trimColor,omitempty"`
	Seed      int64     `json:"seed"`
}

// DefaultMeshShipOptions returns the default procedural ship settings.
func DefaultMeshShipOptions() MeshShipOptions {
	sails := DefaultShipSails(DefaultShipStyle)
	glow := DefaultShipGlow(DefaultShipStyle)
	return MeshShipOptions{
		Style:     DefaultShipStyle,
		Length:    DefaultShipLength(DefaultShipStyle),
		Sails:     &sails,
		Glow:      &glow,
		HullColor: DefaultShipHullColor,
		SailColor: DefaultShipSailColor,
		TrimColor: DefaultShipTrimColor,
		Seed:      DefaultShipSeed,
	}
}

// MeshShipReport summarizes a generated procedural ship asset.
type MeshShipReport struct {
	Style       ShipStyle      `json:"style"`
	Length      float64        `json:"length"`
	Width       float64        `json:"width"`
	Height      float64        `json:"height"`
	Sails       bool           `json:"sails"`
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

type mshpResolvedOpts struct {
	style     ShipStyle
	length    float64
	sails     bool
	glow      bool
	hullColor [3]float32
	sailColor [3]float32
	trimColor [3]float32
	seed      int64
}

func mshpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mshpParseHexColor(name, raw string) ([3]float32, error) {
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
		float32(mshpSRGBToLinear(r)),
		float32(mshpSRGBToLinear(g)),
		float32(mshpSRGBToLinear(b)),
	}, nil
}

func mshpResolveOptions(opts MeshShipOptions) (mshpResolvedOpts, error) {
	style, err := ParseShipStyle(string(opts.Style))
	if err != nil {
		return mshpResolvedOpts{}, err
	}

	length := opts.Length
	if length == 0 {
		length = DefaultShipLength(style)
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length < MinShipLength || length > MaxShipLength {
		return mshpResolvedOpts{}, fmt.Errorf("gen mesh ship: length must be in [%.1f, %.1f], got %v", MinShipLength, MaxShipLength, opts.Length)
	}

	sails := DefaultShipSails(style)
	if opts.Sails != nil {
		sails = *opts.Sails
	}
	glow := DefaultShipGlow(style)
	if opts.Glow != nil {
		glow = *opts.Glow
	}

	defHull, defSail, defTrim := DefaultShipColors(style)
	hullHex := strings.TrimSpace(opts.HullColor)
	if hullHex == "" {
		hullHex = defHull
	}
	hullCol, err := mshpParseHexColor("hull-color", hullHex)
	if err != nil {
		return mshpResolvedOpts{}, err
	}

	sailHex := strings.TrimSpace(opts.SailColor)
	if sailHex == "" {
		sailHex = defSail
	}
	sailCol, err := mshpParseHexColor("sail-color", sailHex)
	if err != nil {
		return mshpResolvedOpts{}, err
	}

	trimHex := strings.TrimSpace(opts.TrimColor)
	if trimHex == "" {
		trimHex = defTrim
	}
	trimCol, err := mshpParseHexColor("trim-color", trimHex)
	if err != nil {
		return mshpResolvedOpts{}, err
	}

	return mshpResolvedOpts{
		style:     style,
		length:    length,
		sails:     sails,
		glow:      glow,
		hullColor: hullCol,
		sailColor: sailCol,
		trimColor: trimCol,
		seed:      opts.Seed,
	}, nil
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & Vector Math Helpers
// -----------------------------------------------------------------------------

type mshpRNG struct {
	state uint64
}

func mshpNewRNG(seed int64) *mshpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshpRNG{state: s}
}

func (r *mshpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshpRNG) Float01() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mshpRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float01()
}

func mshpVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mshpVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mshpVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mshpVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mshpVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mshpVecNorm(a [3]float64) [3]float64 {
	l := mshpVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mshpToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func mshpRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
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

func mshpBoxUV(p, n [3]float64, uvScale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[2] * uvScale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * uvScale), Y: float32(p[1] * uvScale)}
	}
	return math3d.Vec2{X: float32(p[0] * uvScale), Y: float32(p[1] * uvScale)}
}

// -----------------------------------------------------------------------------
// Mesh Builder & Procedural Primitives
// -----------------------------------------------------------------------------

type mshpMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mshpBuilderSet struct {
	hull mshpMeshBuilder
	deck mshpMeshBuilder
	sail mshpMeshBuilder
	trim mshpMeshBuilder
	glow mshpMeshBuilder
}

func (bs *mshpBuilderSet) AllBuilders() []*mshpMeshBuilder {
	return []*mshpMeshBuilder{&bs.hull, &bs.deck, &bs.sail, &bs.trim, &bs.glow}
}

// addTri appends a single counter-clockwise outward triangle with face normal and triplanar UV.
func (b *mshpMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	e1 := mshpVecSub(c, a)
	e2 := mshpVecSub(d, a)
	n := mshpVecCross(e1, e2)
	if mshpVecLen(n) < 1e-12 {
		return
	}
	n = mshpVecNorm(n)
	nv := mshpToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, mshpToVec3(a), mshpToVec3(c), mshpToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, mshpBoxUV(a, n, uvScale), mshpBoxUV(c, n, uvScale), mshpBoxUV(d, n, uvScale))
	b.idx = append(b.idx, base, base+1, base+2)
}

// addTriUV appends a single CCW triangle with explicit UV coordinates.
func (b *mshpMeshBuilder) addTriUV(a, c, d [3]float64, ua, uc, ud math3d.Vec2) {
	e1 := mshpVecSub(c, a)
	e2 := mshpVecSub(d, a)
	n := mshpVecCross(e1, e2)
	if mshpVecLen(n) < 1e-12 {
		return
	}
	n = mshpVecNorm(n)
	nv := mshpToVec3(n)
	base := uint32(len(b.pos))
	b.pos = append(b.pos, mshpToVec3(a), mshpToVec3(c), mshpToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv, ua, uc, ud)
	b.idx = append(b.idx, base, base+1, base+2)
}

// addQuad appends a CCW outward quad split into two triangles.
func (b *mshpMeshBuilder) AddQuad(p0, p1, p2, p3 [3]float64, uvScale float64) {
	b.AddTri(p0, p1, p2, uvScale)
	b.AddTri(p0, p2, p3, uvScale)
}

// addQuadUV appends a CCW quad with explicit UV coordinates.
func (b *mshpMeshBuilder) AddQuadUV(p0, p1, p2, p3 [3]float64, u0, u1, u2, u3 math3d.Vec2) {
	b.addTriUV(p0, p1, p2, u0, u1, u2)
	b.addTriUV(p0, p2, p3, u0, u2, u3)
}

func (b *mshpMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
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

	b.AddQuad(p001, p101, p111, p011, 0.4) // +Z
	b.AddQuad(p100, p000, p010, p110, 0.4) // -Z
	b.AddQuad(p101, p100, p110, p111, 0.4) // +X
	b.AddQuad(p000, p001, p011, p010, 0.4) // -X
	b.AddQuad(p011, p111, p110, p010, 0.4) // +Y
	b.AddQuad(p000, p100, p101, p001, 0.4) // -Y
}

func (b *mshpMeshBuilder) AddRotatedBox(center [3]float64, sx, sy, sz, rx, ry, rz float64) {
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
		w[i] = mshpVecAdd(center, mshpRotEuler(p, rx, ry, rz))
	}
	b.AddQuad(w[4], w[5], w[6], w[7], 0.4) // +Z
	b.AddQuad(w[1], w[0], w[3], w[2], 0.4) // -Z
	b.AddQuad(w[5], w[1], w[2], w[6], 0.4) // +X
	b.AddQuad(w[0], w[4], w[7], w[3], 0.4) // -X
	b.AddQuad(w[7], w[6], w[2], w[3], 0.4) // +Y
	b.AddQuad(w[0], w[1], w[5], w[4], 0.4) // -Y
}

func (b *mshpMeshBuilder) AddFrustumBox(x0, y0, z0, x1, y1, z1, topScaleX, topScaleZ float64) {
	cx := 0.5 * (x0 + x1)
	cz := 0.5 * (z0 + z1)
	hx := 0.5 * math.Abs(x1-x0)
	hz := 0.5 * math.Abs(z1-z0)
	tx := hx * topScaleX
	tz := hz * topScaleZ

	p000 := [3]float64{cx - hx, y0, cz - hz}
	p100 := [3]float64{cx + hx, y0, cz - hz}
	p101 := [3]float64{cx + hx, y0, cz + hz}
	p001 := [3]float64{cx - hx, y0, cz + hz}

	p010 := [3]float64{cx - tx, y1, cz - tz}
	p110 := [3]float64{cx + tx, y1, cz - tz}
	p111 := [3]float64{cx + tx, y1, cz + tz}
	p011 := [3]float64{cx - tx, y1, cz + tz}

	b.AddQuad(p001, p101, p111, p011, 0.4) // +Z
	b.AddQuad(p100, p000, p010, p110, 0.4) // -Z
	b.AddQuad(p101, p100, p110, p111, 0.4) // +X
	b.AddQuad(p000, p001, p011, p010, 0.4) // -X
	b.AddQuad(p011, p111, p110, p010, 0.4) // +Y
	b.AddQuad(p000, p100, p101, p001, 0.4) // -Y
}

// addTubeBetween constructs an N-sided tapered cylinder between p0 and p1 with outward normals.
func (b *mshpMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mshpVecSub(p1, p0)
	length := mshpVecLen(axis)
	if length < 1e-9 {
		return
	}
	dir := mshpVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mshpVecNorm(mshpVecCross(ref, dir))
	v := mshpVecNorm(mshpVecCross(dir, u))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mshpVecAdd(mshpVecScale(u, ca), mshpVecScale(v, sa))
		ring0[i] = mshpVecAdd(p0, mshpVecScale(radial, r0))
		ring1[i] = mshpVecAdd(p1, mshpVecScale(radial, r1))
	}

	// Since u x v = dir, increasing angle goes counter-clockwise around +dir.
	// Side quad (ring0[i], ring0[next], ring1[next], ring1[i]) has outward normal along radial.
	for i := range segs {
		nxt := (i + 1) % segs
		b.AddQuad(ring0[i], ring0[nxt], ring1[nxt], ring1[i], 0.5)
	}
	if capEnds {
		for i := range segs {
			nxt := (i + 1) % segs
			if r0 > 1e-6 {
				b.AddTri(p0, ring0[nxt], ring0[i], 0.5)
			}
			if r1 > 1e-6 {
				b.AddTri(p1, ring1[i], ring1[nxt], 0.5)
			}
		}
	}
}

// mshpHullStation defines one transverse cross-section of a vessel hull at longitudinal coordinate z.
type mshpHullStation struct {
	z          float64
	keelY      float64
	deckY      float64
	halfBeam   float64
	bilgeY     float64 // vertical height of the bilge turn relative to [keelY, deckY] (0..1)
	bilgeWidth float64 // width multiplier at bilge (0.4..1.15)
	gunwaleIn  float64 // tumblehome/flare multiplier at sheer relative to halfBeam (0.75..1.12)
}

func mshpStationProfile(st mshpHullStation) [7][3]float64 {
	yKeel := st.keelY
	yDeck := st.deckY
	yBilge := yKeel + (yDeck-yKeel)*st.bilgeY
	yMid := yKeel + (yDeck-yKeel)*0.62

	wBilge := st.halfBeam * st.bilgeWidth
	wMid := st.halfBeam
	wTop := st.halfBeam * st.gunwaleIn

	// Ordered starboard sheer -> starboard mid -> starboard bilge -> keel -> port bilge -> port mid -> port sheer
	return [7][3]float64{
		{wTop, yDeck, st.z},
		{wMid, yMid, st.z},
		{wBilge, yBilge, st.z},
		{0, yKeel, st.z},
		{-wBilge, yBilge, st.z},
		{-wMid, yMid, st.z},
		{-wTop, yDeck, st.z},
	}
}

// addLoftedHull builds a smooth multi-station hull shell with outward normals, stern/bow caps,
// and an optional flush deck surface into deckBuilder.
func mshpAddLoftedHull(hullB, deckB *mshpMeshBuilder, stations []mshpHullStation) {
	if len(stations) < 2 {
		return
	}
	rings := make([][7][3]float64, len(stations))
	for i, st := range stations {
		rings[i] = mshpStationProfile(st)
	}

	// Longitudinal hull planking quads (stations ordered from stern -Z to bow +Z).
	// Profile goes starboard top -> keel -> port top, so addQuad(a, d, c, b) gives outward normals.
	for i := 0; i < len(rings)-1; i++ {
		r0 := rings[i]
		r1 := rings[i+1]
		for k := 0; k < 6; k++ {
			hullB.AddQuad(r0[k], r1[k], r1[k+1], r0[k+1], 0.25)
		}
		// Flush deck between starboard sheer (index 0) and port sheer (index 6)
		if deckB != nil {
			deckB.AddQuad(r0[0], r0[6], r1[6], r1[0], 0.35)
		}
	}

	// Stern transom cap (stations[0], facing -Z)
	rStern := rings[0]
	sternCenter := [3]float64{0, 0.5 * (stations[0].keelY + stations[0].deckY), stations[0].z}
	for k := 0; k < 6; k++ {
		hullB.AddTri(sternCenter, rStern[k], rStern[k+1], 0.35)
	}
	hullB.AddTri(sternCenter, rStern[6], rStern[0], 0.35)

	// Bow stem cap (stations[last], facing +Z)
	rBow := rings[len(rings)-1]
	bowCenter := [3]float64{0, 0.5 * (stations[len(stations)-1].keelY + stations[len(stations)-1].deckY), stations[len(stations)-1].z}
	for k := 0; k < 6; k++ {
		hullB.AddTri(bowCenter, rBow[k+1], rBow[k], 0.35)
	}
	hullB.AddTri(bowCenter, rBow[0], rBow[6], 0.35)
}

// addBillowingSail appends a single-surface (double-sided material) curved square sail
// centered at center, spanning width (X) x height (Y) and billowing forward (+Z) by belly.
func (b *mshpMeshBuilder) addBillowingSail(center [3]float64, width, height, belly float64, segsU, segsV int, rotY float64) {
	if segsU < 2 {
		segsU = 2
	}
	if segsV < 2 {
		segsV = 2
	}
	grid := make([][][3]float64, segsV+1)
	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV) // 0=bottom, 1=top
		// Slight trapezoid taper: wider at foot than yard
		taper := 1.0 + 0.08*(1.0-v)
		row := make([][3]float64, segsU+1)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			lx := (u - 0.5) * width * taper
			ly := (v - 0.5) * height
			// Parabolic/sinusoidal wind belly bulging toward +Z
			bulge := math.Sin(math.Pi*v) * (0.28 + 0.72*math.Sin(math.Pi*u)) * belly
			p := mshpRotEuler([3]float64{lx, ly, bulge}, 0, rotY, 0)
			row[i] = mshpVecAdd(center, p)
		}
		grid[j] = row
	}
	for j := 0; j < segsV; j++ {
		v0 := float32(j) / float32(segsV)
		v1 := float32(j+1) / float32(segsV)
		for i := 0; i < segsU; i++ {
			u0 := float32(i) / float32(segsU)
			u1 := float32(i+1) / float32(segsU)
			p00 := grid[j][i]
			p10 := grid[j][i+1]
			p11 := grid[j+1][i+1]
			p01 := grid[j+1][i]
			b.AddQuadUV(p00, p10, p11, p01,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1})
		}
	}
}

// addLateenSail builds a curved triangular billowing lateen sail defined by tack, peak, and clew.
func (b *mshpMeshBuilder) addLateenSail(tack, peak, clew [3]float64, belly float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	// Normal direction for wind belly
	sailNorm := mshpVecNorm(mshpVecCross(mshpVecSub(peak, tack), mshpVecSub(clew, tack)))
	if sailNorm[0] < 0 {
		sailNorm = mshpVecScale(sailNorm, -1)
	}

	grid := make([][][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		rowLen := segs - i + 1
		row := make([][3]float64, rowLen)
		for j := 0; j < rowLen; j++ {
			v := float64(j) / float64(segs)
			w := 1.0 - u - v
			p := [3]float64{
				w*tack[0] + u*peak[0] + v*clew[0],
				w*tack[1] + u*peak[1] + v*clew[1],
				w*tack[2] + u*peak[2] + v*clew[2],
			}
			// Interior triangle bulge proportional to 27*u*v*w (peaks at 1.0 at centroid)
			bulge := 27.0 * u * v * w * belly
			row[j] = mshpVecAdd(p, mshpVecScale(sailNorm, bulge))
		}
		grid[i] = row
	}

	for i := 0; i < segs; i++ {
		rowLen := segs - i
		for j := 0; j < rowLen; j++ {
			p0 := grid[i][j]
			p1 := grid[i+1][j]
			p2 := grid[i][j+1]
			u0 := math3d.Vec2{X: float32(i) / float32(segs), Y: float32(j) / float32(segs)}
			u1 := math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(j) / float32(segs)}
			u2 := math3d.Vec2{X: float32(i) / float32(segs), Y: float32(j+1) / float32(segs)}
			b.addTriUV(p0, p1, p2, u0, u1, u2)
			if j+1 < rowLen {
				p3 := grid[i+1][j+1]
				u3 := math3d.Vec2{X: float32(i+1) / float32(segs), Y: float32(j+1) / float32(segs)}
				b.addTriUV(p1, p3, p2, u1, u3, u2)
			}
		}
	}
}

// addSweptWing builds a closed tapered airfoil-like wing prism from root chord to tip chord.
func (b *mshpMeshBuilder) addSweptWing(rootLE, rootTE, tipLE, tipTE [3]float64, rootThick, tipThick float64) {
	rootMid := mshpVecScale(mshpVecAdd(rootLE, rootTE), 0.5)
	tipMid := mshpVecScale(mshpVecAdd(tipLE, tipTE), 0.5)

	rTop := [3]float64{rootMid[0], rootMid[1] + rootThick*0.55, rootMid[2]}
	rBot := [3]float64{rootMid[0], rootMid[1] - rootThick*0.45, rootMid[2]}
	tTop := [3]float64{tipMid[0], tipMid[1] + tipThick*0.55, tipMid[2]}
	tBot := [3]float64{tipMid[0], tipMid[1] - tipThick*0.45, tipMid[2]}

	// Mirror winding check: determine if tip is on +X or -X side of root
	span := mshpVecSub(tipMid, rootMid)
	chord := mshpVecSub(rootLE, rootTE)
	cross := mshpVecCross(span, chord)
	// For +X wing: span=(+1,0,0), chord=(0,0,+1) => span x chord = (0,-1,0)
	if cross[1] < 0 {
		// Starboard (+X) wing
		b.AddQuad(rootLE, tipLE, tTop, rTop, 0.5)
		b.AddQuad(rTop, tTop, tipTE, rootTE, 0.5)
		b.AddQuad(rootTE, tipTE, tBot, rBot, 0.5)
		b.AddQuad(rBot, tBot, tipLE, rootLE, 0.5)
		// Tip cap (+X)
		b.AddTri(tipLE, tipTE, tTop, 0.5)
		b.AddTri(tipLE, tBot, tipTE, 0.5)
		// Root cap (-X)
		b.AddTri(rootLE, rTop, rootTE, 0.5)
		b.AddTri(rootLE, rootTE, rBot, 0.5)
	} else {
		// Port (-X) wing
		b.AddQuad(tipLE, rootLE, rTop, tTop, 0.5)
		b.AddQuad(tTop, rTop, rootTE, tipTE, 0.5)
		b.AddQuad(tipTE, rootTE, rBot, tBot, 0.5)
		b.AddQuad(tBot, rBot, rootLE, tipLE, 0.5)
		// Tip cap (-X)
		b.AddTri(tipLE, tTop, tipTE, 0.5)
		b.AddTri(tipLE, tipTE, tBot, 0.5)
		// Root cap (+X)
		b.AddTri(rootLE, rootTE, rTop, 0.5)
		b.AddTri(rootLE, rBot, rootTE, 0.5)
	}
}

// -----------------------------------------------------------------------------
// Style 1: galleon — 3-masted pirate / age-of-sail wooden galleon
// -----------------------------------------------------------------------------

func mshpBuildGalleon(bs *mshpBuilderSet, sails bool, rng *mshpRNG) {
	windSkew := rng.RangeF(-0.06, 0.06)
	bellyBoost := rng.RangeF(0.92, 1.12)

	// Multi-station wooden galleon hull (stern at z=-7.2, bow at z=+7.4)
	stations := []mshpHullStation{
		{z: -7.2, keelY: 1.15, deckY: 3.65, halfBeam: 1.55, bilgeY: 0.35, bilgeWidth: 0.90, gunwaleIn: 0.80},
		{z: -5.6, keelY: 0.25, deckY: 3.25, halfBeam: 2.15, bilgeY: 0.32, bilgeWidth: 0.96, gunwaleIn: 0.82},
		{z: -3.2, keelY: 0.05, deckY: 2.65, halfBeam: 2.55, bilgeY: 0.30, bilgeWidth: 1.00, gunwaleIn: 0.84},
		{z: 0.0, keelY: 0.00, deckY: 2.50, halfBeam: 2.75, bilgeY: 0.28, bilgeWidth: 1.02, gunwaleIn: 0.84},
		{z: 3.2, keelY: 0.08, deckY: 2.65, halfBeam: 2.45, bilgeY: 0.32, bilgeWidth: 0.96, gunwaleIn: 0.85},
		{z: 5.4, keelY: 0.45, deckY: 3.00, halfBeam: 1.55, bilgeY: 0.38, bilgeWidth: 0.82, gunwaleIn: 0.88},
		{z: 7.2, keelY: 1.55, deckY: 3.35, halfBeam: 0.28, bilgeY: 0.45, bilgeWidth: 0.55, gunwaleIn: 0.92},
	}
	mshpAddLoftedHull(&bs.hull, &bs.deck, stations)

	// Deep timber keel & stern rudder blade
	bs.deck.AddBox(-0.14, -0.25, -6.2, 0.14, 0.25, 5.8)
	bs.deck.AddBox(-0.10, 0.05, -7.55, 0.10, 1.55, -6.55)

	// Side gunwale bulwark walls & brass trim rails
	for _, sx := range []float64{-1, 1} {
		bs.hull.AddBox(sx*2.18-0.12, 2.45, -3.5, sx*2.18+0.12, 3.15, 3.6)
		bs.trim.AddBox(sx*2.18-0.15, 3.15, -3.5, sx*2.18+0.15, 3.26, 3.6)
		// Broadside cannon barrels protruding from gunports
		for _, cz := range []float64{-2.2, -0.8, 0.6, 2.0} {
			bs.trim.AddTubeBetween(
				[3]float64{sx * 2.15, 2.15, cz},
				[3]float64{sx * 2.82, 2.18, cz},
				0.13, 0.095, 8, true,
			)
		}
	}

	// Raised stern quarterdeck & poop castle
	bs.hull.AddFrustumBox(-1.95, 2.60, -7.25, 1.95, 4.15, -3.30, 0.86, 0.96)
	bs.deck.AddBox(-1.68, 4.15, -7.10, 1.68, 4.26, -3.45)
	// Poop deck upper cabin
	bs.hull.AddFrustumBox(-1.55, 4.24, -7.20, 1.55, 5.15, -5.05, 0.88, 0.94)
	bs.deck.AddBox(-1.38, 5.15, -7.12, 1.38, 5.25, -5.12)
	// Ornate stern trim gallery balcony & rails
	bs.trim.AddBox(-1.72, 3.95, -7.45, 1.72, 4.12, -7.10)
	bs.trim.AddBox(-1.46, 5.15, -7.28, 1.46, 5.38, -7.10)

	// Stern cabin lantern windows (glow) + hanging stern poop lantern
	for _, wx := range []float64{-0.95, -0.32, 0.32, 0.95} {
		bs.glow.AddBox(wx-0.18, 3.25, -7.32, wx+0.18, 3.85, -7.16)
	}
	for _, wx := range []float64{-0.65, 0.0, 0.65} {
		bs.glow.AddBox(wx-0.16, 4.42, -7.26, wx+0.16, 4.92, -7.12)
	}
	// Poop lantern housing
	bs.trim.AddTubeBetween([3]float64{0, 5.20, -7.25}, [3]float64{0, 5.65, -7.42}, 0.06, 0.05, 6, true)
	bs.glow.AddFrustumBox(-0.18, 5.65, -7.60, 0.18, 6.22, -7.24, 1.25, 1.25)
	bs.trim.AddFrustumBox(-0.24, 6.22, -7.66, 0.24, 6.46, -7.18, 0.25, 0.25)

	// Raised forecastle deck at bow
	bs.hull.AddFrustumBox(-1.85, 2.65, 3.55, 1.85, 3.65, 6.25, 0.72, 0.84)
	bs.deck.AddBox(-1.35, 3.65, 3.65, 1.35, 3.74, 5.95)
	bs.trim.AddBox(-1.38, 3.74, 3.65, 1.38, 3.86, 3.78)

	// Angled bowsprit spar jutting forward (+Z) + spritsail yard
	bs.trim.AddTubeBetween([3]float64{0, 3.35, 5.85}, [3]float64{0, 5.05, 10.65}, 0.20, 0.09, 8, true)
	bs.trim.AddTubeBetween([3]float64{-1.45, 4.25, 8.65}, [3]float64{1.45, 4.25, 8.65}, 0.075, 0.075, 6, true)

	// 3 Masts: foremast, tallest mainmast, shorter mizzenmast
	type mastSpec struct {
		z          float64
		baseY      float64
		height     float64
		radius     float64
		nestY      float64
		mainYardY  float64
		mainW      float64
		mainH      float64
		topYardY   float64
		topW       float64
		topH       float64
		hasTopSail bool
	}
	masts := []mastSpec{
		{z: 3.15, baseY: 2.55, height: 8.6, radius: 0.20, nestY: 7.4, mainYardY: 6.7, mainW: 4.0, mainH: 2.5, topYardY: 9.6, topW: 2.8, topH: 1.9, hasTopSail: true},
		{z: -0.25, baseY: 2.45, height: 10.6, radius: 0.24, nestY: 8.8, mainYardY: 7.6, mainW: 5.0, mainH: 3.2, topYardY: 11.1, topW: 3.5, topH: 2.2, hasTopSail: true},
		{z: -4.45, baseY: 4.15, height: 6.8, radius: 0.17, nestY: 8.4, mainYardY: 7.7, mainW: 3.3, mainH: 2.2, topYardY: 9.8, topW: 2.2, topH: 1.4, hasTopSail: false},
	}

	for _, m := range masts {
		topY := m.baseY + m.height
		// Mast pole
		bs.trim.AddTubeBetween([3]float64{0, m.baseY, m.z}, [3]float64{0, topY, m.z}, m.radius, m.radius*0.42, 10, true)
		// Crow's-nest platform ring
		bs.deck.AddFrustumBox(-0.62, m.nestY-0.15, m.z-0.62, 0.62, m.nestY+0.28, m.z+0.62, 1.15, 1.15)
		bs.trim.AddBox(-0.72, m.nestY+0.26, m.z-0.72, 0.72, m.nestY+0.36, m.z+0.72)

		// Main yardarm
		bs.trim.AddTubeBetween(
			[3]float64{-m.mainW * 0.54, m.mainYardY, m.z + 0.16},
			[3]float64{m.mainW * 0.54, m.mainYardY, m.z + 0.16},
			0.085, 0.085, 6, true,
		)
		if sails {
			bs.sail.addBillowingSail(
				[3]float64{0, m.mainYardY - m.mainH*0.50, m.z + 0.22},
				m.mainW, m.mainH, 0.72*bellyBoost, 6, 5, windSkew,
			)
		}

		// Upper topsail yardarm
		if m.hasTopSail {
			bs.trim.AddTubeBetween(
				[3]float64{-m.topW * 0.54, m.topYardY, m.z + 0.14},
				[3]float64{m.topW * 0.54, m.topYardY, m.z + 0.14},
				0.068, 0.068, 6, true,
			)
			if sails {
				bs.sail.addBillowingSail(
					[3]float64{0, m.topYardY - m.topH*0.50, m.z + 0.18},
					m.topW, m.topH, 0.54*bellyBoost, 6, 4, windSkew,
				)
			}
		}

		// Masthead pennant flag
		if sails {
			bs.sail.addLateenSail(
				[3]float64{0, topY - 0.05, m.z},
				[3]float64{0, topY - 0.48, m.z},
				[3]float64{0.18, topY - 0.26, m.z - 1.35},
				0.10, 3,
			)
		}
	}

	// Bowsprit spritsail when sails enabled
	if sails {
		bs.sail.addBillowingSail(
			[3]float64{0, 3.60, 8.72},
			2.45, 1.35, 0.36*bellyBoost, 5, 4, windSkew,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 2: caravel — Compact 2-masted medieval exploration caravel
// -----------------------------------------------------------------------------

func mshpBuildCaravel(bs *mshpBuilderSet, sails bool, rng *mshpRNG) {
	windSkew := rng.RangeF(-0.05, 0.05)
	bellyBoost := rng.RangeF(0.92, 1.12)

	// Rounded compact medieval wooden hull (stern at z=-5.4, bow at z=+5.4)
	stations := []mshpHullStation{
		{z: -5.4, keelY: 0.72, deckY: 2.65, halfBeam: 1.28, bilgeY: 0.35, bilgeWidth: 0.90, gunwaleIn: 0.86},
		{z: -3.6, keelY: 0.12, deckY: 2.20, halfBeam: 1.85, bilgeY: 0.32, bilgeWidth: 0.98, gunwaleIn: 0.88},
		{z: -0.8, keelY: 0.00, deckY: 1.92, halfBeam: 2.18, bilgeY: 0.28, bilgeWidth: 1.02, gunwaleIn: 0.88},
		{z: 2.2, keelY: 0.06, deckY: 2.02, halfBeam: 1.92, bilgeY: 0.32, bilgeWidth: 0.96, gunwaleIn: 0.88},
		{z: 4.1, keelY: 0.38, deckY: 2.35, halfBeam: 1.18, bilgeY: 0.38, bilgeWidth: 0.84, gunwaleIn: 0.90},
		{z: 5.4, keelY: 1.25, deckY: 2.60, halfBeam: 0.20, bilgeY: 0.45, bilgeWidth: 0.55, gunwaleIn: 0.94},
	}
	mshpAddLoftedHull(&bs.hull, &bs.deck, stations)

	// Keel & stern rudder blade
	bs.deck.AddBox(-0.11, -0.18, -4.7, 0.11, 0.18, 4.2)
	bs.deck.AddBox(-0.08, 0.05, -5.75, 0.08, 1.25, -4.95)

	// Planked deck rails & rope bollards
	for _, sx := range []float64{-1, 1} {
		bs.hull.AddBox(sx*1.82-0.09, 1.88, -2.8, sx*1.82+0.09, 2.38, 3.0)
		bs.trim.AddBox(sx*1.82-0.11, 2.38, -2.8, sx*1.82+0.11, 2.47, 3.0)
	}

	// Modest raised sterncastle cabin & windows
	bs.hull.AddFrustumBox(-1.45, 2.15, -5.42, 1.45, 3.35, -2.85, 0.86, 0.95)
	bs.deck.AddBox(-1.26, 3.35, -5.32, 1.26, 3.45, -2.95)
	bs.trim.AddBox(-1.32, 3.45, -5.36, 1.32, 3.60, -5.20)
	for _, wx := range []float64{-0.55, 0.0, 0.55} {
		bs.glow.AddBox(wx-0.15, 2.55, -5.48, wx+0.15, 3.05, -5.34)
	}

	// Short bowsprit spar
	bs.trim.AddTubeBetween([3]float64{0, 2.45, 4.65}, [3]float64{0, 3.35, 7.15}, 0.14, 0.07, 8, true)

	// Foremast with broad square sail
	bs.trim.AddTubeBetween([3]float64{0, 1.92, 1.55}, [3]float64{0, 8.95, 1.55}, 0.17, 0.08, 10, true)
	bs.deck.AddFrustumBox(-0.46, 6.35, 1.09, 0.46, 6.70, 2.01, 1.12, 1.12)
	bs.trim.AddTubeBetween([3]float64{-2.35, 5.85, 1.70}, [3]float64{2.35, 5.85, 1.70}, 0.075, 0.075, 6, true)
	if sails {
		bs.sail.addBillowingSail(
			[3]float64{0, 4.45, 1.78},
			4.25, 2.75, 0.68*bellyBoost, 6, 5, windSkew,
		)
	}

	// Aft mizzenmast with iconic angled lateen spar and triangular lateen sail
	bs.trim.AddTubeBetween([3]float64{0, 3.35, -3.55}, [3]float64{0, 7.65, -3.55}, 0.14, 0.07, 8, true)
	sparBot := [3]float64{0.14, 3.95, -1.55}
	sparTop := [3]float64{0.14, 8.55, -5.35}
	bs.trim.AddTubeBetween(sparBot, sparTop, 0.065, 0.055, 6, true)
	if sails {
		clew := [3]float64{0.22, 3.85, -5.45}
		bs.sail.addLateenSail(sparBot, sparTop, clew, 0.58*bellyBoost, 6)
		// Foremast pennant
		bs.sail.addLateenSail(
			[3]float64{0, 8.90, 1.55},
			[3]float64{0, 8.52, 1.55},
			[3]float64{0.15, 8.70, 0.45},
			0.08, 3,
		)
	}
}

// -----------------------------------------------------------------------------
// Style 3: freighter — Modern coastal steel cargo ship
// -----------------------------------------------------------------------------

func mshpBuildFreighter(bs *mshpBuilderSet, rng *mshpRNG) {
	// Long steel hull with flat midbody and raked bow (stern z=-8.8, bow z=+9.2)
	stations := []mshpHullStation{
		{z: -8.8, keelY: 0.70, deckY: 2.65, halfBeam: 1.95, bilgeY: 0.25, bilgeWidth: 0.96, gunwaleIn: 0.98},
		{z: -7.2, keelY: 0.05, deckY: 2.55, halfBeam: 2.45, bilgeY: 0.22, bilgeWidth: 1.00, gunwaleIn: 1.00},
		{z: -4.0, keelY: 0.00, deckY: 2.50, halfBeam: 2.65, bilgeY: 0.20, bilgeWidth: 1.02, gunwaleIn: 1.00},
		{z: 1.5, keelY: 0.00, deckY: 2.50, halfBeam: 2.65, bilgeY: 0.20, bilgeWidth: 1.02, gunwaleIn: 1.00},
		{z: 5.5, keelY: 0.05, deckY: 2.58, halfBeam: 2.25, bilgeY: 0.24, bilgeWidth: 0.96, gunwaleIn: 1.02},
		{z: 7.8, keelY: 0.25, deckY: 2.85, halfBeam: 1.15, bilgeY: 0.30, bilgeWidth: 0.78, gunwaleIn: 1.08},
		{z: 9.2, keelY: 0.95, deckY: 3.15, halfBeam: 0.14, bilgeY: 0.40, bilgeWidth: 0.55, gunwaleIn: 1.10},
	}
	mshpAddLoftedHull(&bs.hull, &bs.deck, stations)

	// Bulbous bow nose + steel side bulwark coaming
	bs.hull.AddTubeBetween([3]float64{0, 0.52, 7.6}, [3]float64{0, 0.58, 9.05}, 0.42, 0.22, 8, true)
	for _, sx := range []float64{-1, 1} {
		bs.hull.AddBox(sx*2.58-0.08, 2.50, -7.2, sx*2.58+0.08, 2.88, 5.4)
		bs.trim.AddBox(sx*2.58-0.10, 2.88, -7.2, sx*2.58+0.10, 2.95, 5.4)
	}

	// Foredeck raised forecastle + anchor windlass
	bs.hull.AddFrustumBox(-2.15, 2.50, 5.65, 2.15, 3.15, 8.45, 0.62, 0.85)
	bs.trim.AddBox(-0.65, 3.15, 6.45, 0.65, 3.52, 7.05)

	// 3 Raised cargo hold hatch coamings + stacked deck cargo containers
	hatchCenters := []float64{3.6, 0.6, -2.4}
	for i, hz := range hatchCenters {
		bs.deck.AddBox(-2.05, 2.50, hz-1.18, 2.05, 3.05, hz+1.18)
		bs.trim.AddBox(-2.10, 3.05, hz-1.22, 2.10, 3.14, hz+1.22)
		// Two rows of shipping containers on each hatch with deterministic height variation
		for _, cx := range []float64{-1.02, 1.02} {
			tiers := 1
			if rng.Float01() > 0.32 || i == 1 {
				tiers = 2
			}
			for t := range tiers {
				y0 := 3.14 + float64(t)*0.96
				y1 := y0 + 0.92
				if (i+t)%2 == 0 {
					bs.sail.AddBox(cx-0.88, y0, hz-1.08, cx+0.88, y1, hz+1.08)
				} else {
					bs.trim.AddBox(cx-0.88, y0, hz-1.08, cx+0.88, y1, hz+1.08)
				}
			}
		}
	}

	// Deck cargo crane pedestals & jibs between holds
	for _, kz := range []float64{2.1, -0.9} {
		bs.trim.AddTubeBetween([3]float64{0, 2.50, kz}, [3]float64{0, 5.35, kz}, 0.24, 0.20, 8, true)
		bs.trim.AddTubeBetween([3]float64{0, 5.20, kz}, [3]float64{0.35, 6.55, kz + 2.15}, 0.12, 0.08, 6, true)
	}

	// Multi-story rear bridge superstructure
	bs.hull.AddBox(-2.15, 2.50, -8.15, 2.15, 4.15, -4.45)
	bs.hull.AddBox(-1.95, 4.15, -7.85, 1.95, 5.45, -4.65)
	// Bridge level with protruding port/starboard bridge wings
	bs.hull.AddBox(-2.75, 5.45, -6.55, 2.75, 6.45, -4.85)
	bs.deck.AddBox(-2.82, 6.45, -6.62, 2.82, 6.58, -4.78)

	// Wrap-around bridge windows & lower cabin portholes (glow)
	bs.glow.AddBox(-2.55, 5.72, -4.88, 2.55, 6.22, -4.76)
	for _, sx := range []float64{-1, 1} {
		bs.glow.AddBox(sx*2.72-0.06, 5.72, -6.35, sx*2.72+0.06, 6.22, -4.95)
	}
	for _, wx := range []float64{-1.25, -0.45, 0.45, 1.25} {
		bs.glow.AddBox(wx-0.22, 4.55, -4.70, wx+0.22, 4.98, -4.58)
	}

	// Angled exhaust funnel stack with trim band
	bs.sail.AddRotatedBox([3]float64{0, 6.55, -7.25}, 1.05, 2.45, 1.35, -0.14, 0, 0)
	bs.trim.AddRotatedBox([3]float64{0, 7.45, -7.38}, 1.10, 0.42, 1.40, -0.14, 0, 0)
	bs.deck.AddTubeBetween([3]float64{0, 7.65, -7.42}, [3]float64{0, 8.15, -7.50}, 0.26, 0.24, 8, true)

	// Rooftop radar mast & crossbar
	bs.trim.AddTubeBetween([3]float64{0, 6.55, -5.65}, [3]float64{0, 8.75, -5.85}, 0.10, 0.05, 6, true)
	bs.trim.AddBox(-0.85, 8.15, -5.85, 0.85, 8.28, -5.73)
}

// -----------------------------------------------------------------------------
// Style 4: patrol — Sleek modern harbor patrol / gunboat
// -----------------------------------------------------------------------------

func mshpBuildPatrol(bs *mshpBuilderSet, rng *mshpRNG) {
	turretYaw := rng.RangeF(-0.18, 0.18)

	// Flared V-entry planing hull (stern z=-5.8, sharp bow z=+6.2)
	stations := []mshpHullStation{
		{z: -5.8, keelY: 0.22, deckY: 1.65, halfBeam: 1.68, bilgeY: 0.30, bilgeWidth: 0.96, gunwaleIn: 1.02},
		{z: -3.2, keelY: 0.08, deckY: 1.72, halfBeam: 1.82, bilgeY: 0.32, bilgeWidth: 0.96, gunwaleIn: 1.05},
		{z: 0.0, keelY: 0.00, deckY: 1.85, halfBeam: 1.76, bilgeY: 0.36, bilgeWidth: 0.92, gunwaleIn: 1.08},
		{z: 2.8, keelY: 0.10, deckY: 2.02, halfBeam: 1.32, bilgeY: 0.42, bilgeWidth: 0.82, gunwaleIn: 1.12},
		{z: 4.8, keelY: 0.38, deckY: 2.22, halfBeam: 0.62, bilgeY: 0.48, bilgeWidth: 0.72, gunwaleIn: 1.14},
		{z: 6.2, keelY: 1.05, deckY: 2.38, halfBeam: 0.08, bilgeY: 0.50, bilgeWidth: 0.55, gunwaleIn: 1.12},
	}
	mshpAddLoftedHull(&bs.hull, &bs.deck, stations)

	// Coast-guard racing stripe & heavy dark rub rail along hull sides
	for _, sx := range []float64{-1, 1} {
		bs.trim.AddRotatedBox([3]float64{sx * 1.65, 1.28, 2.2}, 0.14, 0.85, 0.55, 0, 0, sx*0.18)
		bs.deck.AddBox(sx*1.86-0.06, 1.58, -5.6, sx*1.86+0.06, 1.74, 1.5)
		// Safety side stanchions & rails
		for _, rz := range []float64{-4.8, -3.0, -1.2, 0.8, 2.6} {
			bs.trim.AddTubeBetween([3]float64{sx * 1.55, 1.72, rz}, [3]float64{sx * 1.55, 2.25, rz}, 0.035, 0.035, 5, true)
		}
		bs.trim.AddTubeBetween([3]float64{sx * 1.55, 2.22, -4.8}, [3]float64{sx * 1.55, 2.22, 2.6}, 0.035, 0.035, 5, true)
	}

	// Stern swim/launch step & twin outboard jet exhausts
	bs.deck.AddBox(-1.45, 0.42, -6.18, 1.45, 0.65, -5.75)
	for _, sx := range []float64{-0.65, 0.65} {
		bs.deck.AddTubeBetween([3]float64{sx, 0.50, -5.85}, [3]float64{sx, 0.50, -6.12}, 0.22, 0.18, 8, true)
	}

	// Angled modern wheelhouse cabin
	bs.sail.AddFrustumBox(-1.32, 1.78, -3.55, 1.32, 3.18, 0.75, 0.82, 0.78)
	bs.hull.AddBox(-1.12, 3.18, -3.25, 1.12, 3.34, 0.35)
	// Raked panoramic windshield & side cabin windows (glow)
	bs.glow.AddRotatedBox([3]float64{0, 2.68, 0.58}, 2.02, 0.62, 0.18, -0.34, 0, 0)
	for _, sx := range []float64{-1, 1} {
		bs.glow.AddBox(sx*1.16-0.06, 2.45, -2.55, sx*1.16+0.06, 2.95, 0.08)
	}

	// Angled radar & navigation mast on wheelhouse roof
	bs.trim.AddTubeBetween([3]float64{0, 3.32, -1.75}, [3]float64{0, 4.95, -2.45}, 0.09, 0.055, 8, true)
	bs.trim.AddBox(-0.68, 4.55, -2.42, 0.68, 4.70, -2.18) // radar bar
	bs.glow.AddFrustumBox(-0.14, 4.95, -2.58, 0.14, 5.22, -2.32, 0.85, 0.85)

	// Foredeck circular turret mount with elevated autocannon barrel
	bs.deck.AddTubeBetween([3]float64{0, 1.92, 2.65}, [3]float64{0, 2.28, 2.65}, 0.56, 0.52, 12, true)
	bs.sail.AddRotatedBox([3]float64{0, 2.52, 2.65}, 0.78, 0.48, 0.86, 0, turretYaw, 0)
	barrelStart := [3]float64{0, 2.56, 2.65}
	barrelEnd := mshpVecAdd(barrelStart, mshpRotEuler([3]float64{0, 0.24, 1.65}, 0, turretYaw, 0))
	bs.trim.AddTubeBetween(barrelStart, barrelEnd, 0.075, 0.055, 8, true)
}

// -----------------------------------------------------------------------------
// Style 5: starfighter — Sci-fi swept-wing space interceptor
// -----------------------------------------------------------------------------

func mshpBuildStarfighter(bs *mshpBuilderSet, rng *mshpRNG) {
	finSweep := rng.RangeF(-0.12, 0.12)

	// Sleek tapered multi-section interceptor fuselage (rear z=-4.8, sharp nose z=+5.2)
	stations := []mshpHullStation{
		{z: -4.8, keelY: 0.35, deckY: 1.55, halfBeam: 1.18, bilgeY: 0.45, bilgeWidth: 0.94, gunwaleIn: 0.82},
		{z: -2.2, keelY: 0.15, deckY: 1.68, halfBeam: 1.32, bilgeY: 0.42, bilgeWidth: 0.98, gunwaleIn: 0.78},
		{z: 0.6, keelY: 0.18, deckY: 1.52, halfBeam: 1.02, bilgeY: 0.44, bilgeWidth: 0.94, gunwaleIn: 0.76},
		{z: 3.2, keelY: 0.42, deckY: 1.15, halfBeam: 0.52, bilgeY: 0.48, bilgeWidth: 0.86, gunwaleIn: 0.74},
		{z: 5.2, keelY: 0.68, deckY: 0.82, halfBeam: 0.06, bilgeY: 0.50, bilgeWidth: 0.65, gunwaleIn: 0.72},
	}
	mshpAddLoftedHull(&bs.hull, &bs.deck, stations)

	// Landing skids / ventral keel fins so the starfighter sits cleanly on Y = 0
	for _, sx := range []float64{-0.78, 0.78} {
		bs.deck.AddFrustumBox(sx-0.14, 0.0, -3.4, sx+0.14, 0.36, -1.6, 0.82, 0.85)
	}
	bs.deck.AddFrustumBox(-0.14, 0.0, 2.2, 0.14, 0.46, 3.1, 0.78, 0.82)

	// Raised faceted tinted cockpit canopy (glow) + frame spine
	bs.glow.AddFrustumBox(-0.56, 1.48, -1.25, 0.56, 2.08, 1.65, 0.62, 0.52)
	bs.trim.AddBox(-0.06, 1.78, -1.18, 0.06, 2.12, 1.25)

	// Swept main wings (starboard +X and port -X) + accent panels + angled wingtip fins + laser cannons
	for _, sx := range []float64{-1, 1} {
		bs.hull.addSweptWing(
			[3]float64{sx * 1.12, 0.88, 0.85},
			[3]float64{sx * 1.18, 0.88, -3.45},
			[3]float64{sx * 4.55, 0.72, -1.55 + finSweep},
			[3]float64{sx * 4.55, 0.72, -3.65 + finSweep},
			0.36, 0.14,
		)
		// Colored squadron wing stripe on top surface
		bs.sail.addSweptWing(
			[3]float64{sx * 1.85, 1.03, 0.10},
			[3]float64{sx * 1.85, 1.03, -2.95},
			[3]float64{sx * 3.65, 0.92, -1.15 + finSweep},
			[3]float64{sx * 3.65, 0.92, -3.25 + finSweep},
			0.06, 0.05,
		)
		// Wingtip vertical stabilizer fin
		bs.sail.AddRotatedBox(
			[3]float64{sx * 4.58, 1.15, -2.85 + finSweep},
			0.12, 1.25, 1.85, -0.18, 0, sx*0.14,
		)
		// Twin wingtip laser cannon pods & long barrels
		bs.deck.AddTubeBetween(
			[3]float64{sx * 4.58, 0.72, -3.15 + finSweep},
			[3]float64{sx * 4.58, 0.72, -0.85 + finSweep},
			0.17, 0.15, 8, true,
		)
		bs.trim.AddTubeBetween(
			[3]float64{sx * 4.58, 0.72, -0.85 + finSweep},
			[3]float64{sx * 4.58, 0.72, 1.45 + finSweep},
			0.085, 0.055, 8, true,
		)
		// Glowing muzzle tip
		bs.glow.AddTubeBetween(
			[3]float64{sx * 4.58, 0.72, 1.42 + finSweep},
			[3]float64{sx * 4.58, 0.72, 1.68 + finSweep},
			0.068, 0.055, 8, true,
		)
	}

	// Dorsal central stabilizer fin
	bs.hull.AddRotatedBox([3]float64{0, 2.25, -3.65}, 0.14, 1.45, 1.95, -0.26, 0, 0)
	bs.sail.AddRotatedBox([3]float64{0, 2.65, -3.95}, 0.16, 0.42, 1.45, -0.26, 0, 0)

	// Twin rear cylindrical engine nacelles & glowing ion thruster rings
	for _, sx := range []float64{-0.68, 0.68} {
		// Outer engine housing
		bs.deck.AddTubeBetween([3]float64{sx, 0.96, -3.25}, [3]float64{sx, 0.96, -5.12}, 0.48, 0.42, 12, true)
		// Metallic thruster nozzle collar
		bs.trim.AddTubeBetween([3]float64{sx, 0.96, -5.05}, [3]float64{sx, 0.96, -5.32}, 0.44, 0.36, 12, true)
		// Glowing rear ion thruster core & ring
		bs.glow.AddTubeBetween([3]float64{sx, 0.96, -5.18}, [3]float64{sx, 0.96, -5.42}, 0.31, 0.25, 12, true)
	}
}

// -----------------------------------------------------------------------------
// Grounding, Scaling, Tangents & GLB Export
// -----------------------------------------------------------------------------

func mshpSetBounds(bs *mshpBuilderSet) (minP, maxP [3]float64) {
	minP = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, b := range bs.AllBuilders() {
		for _, p := range b.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minP[0] {
				minP[0] = x
			}
			if y < minP[1] {
				minP[1] = y
			}
			if z < minP[2] {
				minP[2] = z
			}
			if x > maxP[0] {
				maxP[0] = x
			}
			if y > maxP[1] {
				maxP[1] = y
			}
			if z > maxP[2] {
				maxP[2] = z
			}
		}
	}
	return minP, maxP
}

func (b *mshpMeshBuilder) UniformScaleGround(scale, cx, minY, cz float64) {
	for i := range b.pos {
		p := b.pos[i]
		b.pos[i] = math3d.Vec3{
			X: float32((float64(p.X) - cx) * scale),
			Y: float32((float64(p.Y) - minY) * scale),
			Z: float32((float64(p.Z) - cz) * scale),
		}
	}
}

func mshpComputeTangents(m *render3d.Mesh) {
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
		t := mshpVecNorm(mshpVecCross(ref, nv))
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
	}
}

func mshpDarkenLinear(c [3]float32, factor float32) math3d.Vec4 {
	return math3d.Vec4{
		X: c[0] * factor,
		Y: c[1] * factor,
		Z: c[2] * factor,
		W: 1.0,
	}
}

// BuildMeshShip builds the requested procedural ship or starcraft as a scenemodel.Built
// along with its structured MeshShipReport.
func BuildMeshShip(opts MeshShipOptions) (*scenemodel.Built, MeshShipReport, error) {
	norm, err := mshpResolveOptions(opts)
	if err != nil {
		return nil, MeshShipReport{}, err
	}

	rng := mshpNewRNG(norm.seed)
	var bs mshpBuilderSet
	switch norm.style {
	case ShipStyleGalleon:
		mshpBuildGalleon(&bs, norm.sails, rng)
	case ShipStyleCaravel:
		mshpBuildCaravel(&bs, norm.sails, rng)
	case ShipStyleFreighter:
		mshpBuildFreighter(&bs, rng)
	case ShipStylePatrol:
		mshpBuildPatrol(&bs, rng)
	case ShipStyleStarfighter:
		mshpBuildStarfighter(&bs, rng)
	}

	minP, maxP := mshpSetBounds(&bs)
	spanZ := maxP[2] - minP[2]
	if math.IsInf(minP[1], 0) || spanZ <= 1e-6 {
		return nil, MeshShipReport{}, fmt.Errorf("gen mesh ship: style %q produced degenerate geometry", norm.style)
	}
	scale := norm.length / spanZ
	cx := 0.5 * (minP[0] + maxP[0])
	cz := 0.5 * (minP[2] + maxP[2])
	for _, b := range bs.AllBuilders() {
		b.UniformScaleGround(scale, cx, minP[1], cz)
	}

	// Material physical properties tuned per ship class.
	hullRough, hullMetal := float32(0.78), float32(0.04)
	deckRough, deckMetal := float32(0.84), float32(0.02)
	sailRough, sailMetal := float32(0.88), float32(0.0)
	trimRough, trimMetal := float32(0.42), float32(0.68)
	sailDoubleSided := true

	switch norm.style {
	case ShipStyleFreighter, ShipStylePatrol:
		hullRough, hullMetal = 0.50, 0.28
		deckRough, deckMetal = 0.62, 0.22
		sailRough, sailMetal = 0.48, 0.25
		trimRough, trimMetal = 0.36, 0.72
		sailDoubleSided = false
	case ShipStyleStarfighter:
		hullRough, hullMetal = 0.34, 0.74
		deckRough, deckMetal = 0.42, 0.68
		sailRough, sailMetal = 0.36, 0.55
		trimRough, trimMetal = 0.28, 0.85
		sailDoubleSided = true
	}

	var glowColor math3d.Vec4
	var glowEmissive math3d.Vec3
	glowRough, glowMetal := float32(0.22), float32(0.45)
	if norm.glow {
		glowRough, glowMetal = 0.18, 0.05
		if norm.style == ShipStyleStarfighter {
			glowColor = math3d.Vec4{X: norm.trimColor[0], Y: norm.trimColor[1], Z: norm.trimColor[2], W: 1.0}
			glowEmissive = math3d.Vec3{
				X: float32(max(0.15, float64(norm.trimColor[0])) * 2.8),
				Y: float32(max(0.15, float64(norm.trimColor[1])) * 2.8),
				Z: float32(max(0.15, float64(norm.trimColor[2])) * 2.8),
			}
		} else {
			// Warm amber cabin lantern / bridge illumination
			glowColor = math3d.Vec4{X: 0.98, Y: 0.72, Z: 0.24, W: 1.0}
			glowEmissive = math3d.Vec3{X: 2.4, Y: 1.65, Z: 0.55}
		}
	} else {
		// Tinted dark marine/cockpit glass when unlit
		glowColor = math3d.Vec4{X: 0.05, Y: 0.09, Z: 0.14, W: 1.0}
	}

	type mshpMatSlot struct {
		name        string
		builder     *mshpMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		doubleSided bool
	}

	slots := []mshpMatSlot{
		{
			name:      "ship_hull",
			builder:   &bs.hull,
			color:     math3d.Vec4{X: norm.hullColor[0], Y: norm.hullColor[1], Z: norm.hullColor[2], W: 1.0},
			roughness: hullRough,
			metallic:  hullMetal,
		},
		{
			name:      "ship_deck",
			builder:   &bs.deck,
			color:     mshpDarkenLinear(norm.hullColor, 0.58),
			roughness: deckRough,
			metallic:  deckMetal,
		},
		{
			name:        "ship_sail",
			builder:     &bs.sail,
			color:       math3d.Vec4{X: norm.sailColor[0], Y: norm.sailColor[1], Z: norm.sailColor[2], W: 1.0},
			roughness:   sailRough,
			metallic:    sailMetal,
			doubleSided: sailDoubleSided,
		},
		{
			name:      "ship_trim",
			builder:   &bs.trim,
			color:     math3d.Vec4{X: norm.trimColor[0], Y: norm.trimColor[1], Z: norm.trimColor[2], W: 1.0},
			roughness: trimRough,
			metallic:  trimMetal,
		},
		{
			name:      "ship_glow",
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
		mshpComputeTangents(&mesh)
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
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			DoubleSided: sl.doubleSided,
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
		return nil, MeshShipReport{}, fmt.Errorf("gen mesh ship: style %q produced no geometry", norm.style)
	}

	nodeName := "ship_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshShipReport{}, err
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

	report := MeshShipReport{
		Style:       norm.style,
		Length:      bounds.Max[2] - bounds.Min[2],
		Width:       bounds.Max[0] - bounds.Min[0],
		Height:      bounds.Max[1] - bounds.Min[1],
		Sails:       norm.sails,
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

// WriteMeshShipGLB generates the requested ship or starcraft and writes it atomically as a GLB file.
func WriteMeshShipGLB(path string, opts MeshShipOptions) (MeshShipReport, error) {
	if strings.TrimSpace(path) == "" {
		return MeshShipReport{}, fmt.Errorf("gen mesh ship: output path is empty")
	}
	built, report, err := BuildMeshShip(opts)
	if err != nil {
		return MeshShipReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshShipReport{}, fmt.Errorf("gen mesh ship: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return MeshShipReport{}, err
	}
	if err := mshpWriteFileAtomic(path, glbBytes); err != nil {
		return MeshShipReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}

func mshpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshship-*.tmp")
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
