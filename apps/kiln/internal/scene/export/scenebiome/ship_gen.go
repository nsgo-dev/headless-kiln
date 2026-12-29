package scenebiome

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural naval vessel types for BuildShip.
const (
	ShipTypeGalleon       = "galleon"
	ShipTypeLongship      = "longship"
	ShipTypeFishingBoat   = "fishing-boat"
	ShipTypeCargoBarge    = "cargo-barge"
	ShipTypePatrolGunboat = "patrol-gunboat"
	ShipTypeRowboat       = "rowboat"
)

// Supported sail deployment states for sailing vessels in BuildShip.
const (
	ShipSailsFull   = "full"
	ShipSailsFurled = "furled"
	ShipSailsNone   = "none"
)

// Supported material palettes for BuildShip.
const (
	ShipPaletteClassic = "classic"
	ShipPalettePirate  = "pirate"
	ShipPaletteRoyal   = "royal"
	ShipPaletteNordic  = "nordic"
	ShipPaletteNaval   = "naval"
)

// Default parameters and bounds for BuildShip.
const (
	DefaultShipType    = ShipTypeGalleon
	DefaultShipSails   = ShipSailsFull
	DefaultShipPalette = ShipPaletteClassic
	DefaultShipSeed    = int64(1)
	MinShipLength      = 1.0
	MaxShipLength      = 200.0
)

// ShipTypes returns all 6 supported vessel presets in canonical order.
func ShipTypes() []string {
	return []string{
		ShipTypeGalleon,
		ShipTypeLongship,
		ShipTypeFishingBoat,
		ShipTypeCargoBarge,
		ShipTypePatrolGunboat,
		ShipTypeRowboat,
	}
}

// ShipSailStates returns all 3 supported sail states in canonical order.
func ShipSailStates() []string {
	return []string{
		ShipSailsFull,
		ShipSailsFurled,
		ShipSailsNone,
	}
}

// ShipPalettes returns all 5 supported color palettes in canonical order.
func ShipPalettes() []string {
	return []string{
		ShipPaletteClassic,
		ShipPalettePirate,
		ShipPaletteRoyal,
		ShipPaletteNordic,
		ShipPaletteNaval,
	}
}

// DefaultShipLength returns the default overall hull length in metres for a vessel type.
func DefaultShipLength(shipType string) float64 {
	switch strings.ToLower(strings.TrimSpace(shipType)) {
	case ShipTypeGalleon:
		return 24.0
	case ShipTypeLongship:
		return 16.0
	case ShipTypeFishingBoat:
		return 9.0
	case ShipTypeCargoBarge:
		return 18.0
	case ShipTypePatrolGunboat:
		return 15.0
	case ShipTypeRowboat:
		return 4.2
	default:
		return 24.0
	}
}

// ShipSpec configures procedural ship, boat, and naval vessel generation.
type ShipSpec struct {
	Type      string  `json:"type,omitempty"`
	Length    float64 `json:"length,omitempty"`
	Sails     string  `json:"sails,omitempty"`
	Palette   string  `json:"palette,omitempty"`
	Waterline bool    `json:"waterline,omitempty"`
	Seed      int64   `json:"seed,omitempty"`
}

// ShipStats summarizes a generated procedural naval vessel.
type ShipStats struct {
	Type        string         `json:"type"`
	Length      float64        `json:"length"`
	Beam        float64        `json:"beam"`
	Draft       float64        `json:"draft"`
	Sails       string         `json:"sails"`
	Palette     string         `json:"palette"`
	Waterline   bool           `json:"waterline"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Nodes       []string       `json:"nodes"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type shipPaletteDef struct {
	hullWoodHex      string
	deckWoodHex      string
	trimWoodHex      string
	hullSteelHex     string
	sailCanvasHex    string
	sailStripeHex    string
	metalHex         string
	accentHex        string
	glassHex         string
	lanternHex       string
	lanternStrength  float32
	metalRoughness   float32
	metalMetallic    float32
	steelRoughness   float32
	steelMetallic    float32
	stripeSailsOnGal bool
}

func shipResolvePalette(name string) (string, shipPaletteDef, error) {
	p := strings.ToLower(strings.TrimSpace(name))
	if p == "" {
		p = DefaultShipPalette
	}
	switch p {
	case ShipPaletteClassic:
		return p, shipPaletteDef{
			hullWoodHex: "#6f472b", deckWoodHex: "#b08a5d", trimWoodHex: "#3e2616",
			hullSteelHex: "#556470", sailCanvasHex: "#ece2cc", sailStripeHex: "#a8332a",
			metalHex: "#b89044", accentHex: "#9b3328", glassHex: "#b8dce8",
			lanternHex: "#ffbe5c", lanternStrength: 3.4,
			metalRoughness: 0.34, metalMetallic: 0.86,
			steelRoughness: 0.48, steelMetallic: 0.62,
		}, nil
	case ShipPalettePirate:
		return p, shipPaletteDef{
			hullWoodHex: "#2d221c", deckWoodHex: "#6e553d", trimWoodHex: "#1b1411",
			hullSteelHex: "#33383e", sailCanvasHex: "#262527", sailStripeHex: "#8c1d18",
			metalHex: "#3b3e42", accentHex: "#8c1d18", glassHex: "#d4c19c",
			lanternHex: "#ff8830", lanternStrength: 3.8,
			metalRoughness: 0.52, metalMetallic: 0.80,
			steelRoughness: 0.56, steelMetallic: 0.58,
			stripeSailsOnGal: true,
		}, nil
	case ShipPaletteRoyal:
		return p, shipPaletteDef{
			hullWoodHex: "#4d2f1e", deckWoodHex: "#c29c6c", trimWoodHex: "#203354",
			hullSteelHex: "#294163", sailCanvasHex: "#f5f0e2", sailStripeHex: "#1f427a",
			metalHex: "#d4a948", accentHex: "#1f427a", glassHex: "#c8e6f5",
			lanternHex: "#ffd670", lanternStrength: 3.6,
			metalRoughness: 0.26, metalMetallic: 0.92,
			steelRoughness: 0.40, steelMetallic: 0.68,
			stripeSailsOnGal: true,
		}, nil
	case ShipPaletteNordic:
		return p, shipPaletteDef{
			hullWoodHex: "#5c4028", deckWoodHex: "#997b54", trimWoodHex: "#332215",
			hullSteelHex: "#4b5a64", sailCanvasHex: "#e6dcc5", sailStripeHex: "#9e2a24",
			metalHex: "#555a60", accentHex: "#295270", glassHex: "#c4dde8",
			lanternHex: "#ffaa44", lanternStrength: 3.2,
			metalRoughness: 0.46, metalMetallic: 0.84,
			steelRoughness: 0.52, steelMetallic: 0.60,
			stripeSailsOnGal: true,
		}, nil
	case ShipPaletteNaval:
		return p, shipPaletteDef{
			hullWoodHex: "#565d63", deckWoodHex: "#7c776e", trimWoodHex: "#2b3238",
			hullSteelHex: "#626e78", sailCanvasHex: "#dde3e8", sailStripeHex: "#2f4b66",
			metalHex: "#3d444c", accentHex: "#c94c2c", glassHex: "#9bc2d4",
			lanternHex: "#ffda78", lanternStrength: 3.5,
			metalRoughness: 0.38, metalMetallic: 0.88,
			steelRoughness: 0.42, steelMetallic: 0.72,
		}, nil
	default:
		return "", shipPaletteDef{}, fmt.Errorf("scene: unsupported ship palette %q (want one of: %s)", name, strings.Join(ShipPalettes(), ", "))
	}
}

type shipResolvedSpec struct {
	shipType  string
	length    float64
	sails     string
	palette   string
	palDef    shipPaletteDef
	waterline bool
	seed      int64
}

func shipResolveSpec(spec ShipSpec) (shipResolvedSpec, error) {
	sType := strings.ToLower(strings.TrimSpace(spec.Type))
	if sType == "" {
		sType = DefaultShipType
	}
	validType := false
	for _, t := range ShipTypes() {
		if sType == t {
			validType = true
			break
		}
	}
	if !validType {
		return shipResolvedSpec{}, fmt.Errorf("scene: unsupported ship type %q (want one of: %s)", spec.Type, strings.Join(ShipTypes(), ", "))
	}

	sails := strings.ToLower(strings.TrimSpace(spec.Sails))
	if sails == "" {
		sails = DefaultShipSails
	}
	validSails := false
	for _, s := range ShipSailStates() {
		if sails == s {
			validSails = true
			break
		}
	}
	if !validSails {
		return shipResolvedSpec{}, fmt.Errorf("scene: unsupported sails state %q (want one of: %s)", spec.Sails, strings.Join(ShipSailStates(), ", "))
	}

	palette, palDef, err := shipResolvePalette(spec.Palette)
	if err != nil {
		return shipResolvedSpec{}, err
	}

	length := spec.Length
	if length == 0 {
		length = DefaultShipLength(sType)
	}
	if math.IsNaN(length) || math.IsInf(length, 0) || length < MinShipLength || length > MaxShipLength {
		return shipResolvedSpec{}, fmt.Errorf("scene: ship length must be between %.1f and %.1f metres, got %v", MinShipLength, MaxShipLength, spec.Length)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultShipSeed
	}

	return shipResolvedSpec{
		shipType:  sType,
		length:    length,
		sails:     sails,
		palette:   palette,
		palDef:    palDef,
		waterline: spec.Waterline,
		seed:      seed,
	}, nil
}

// ---------------------------------------------------------------------------
// Geometry builder & math helpers (all prefixed with ship)
// ---------------------------------------------------------------------------

type shipMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

const (
	shipMatHullWood = iota
	shipMatDeckWood
	shipMatTrimWood
	shipMatHullSteel
	shipMatSailCanvas
	shipMatSailStripe
	shipMatMetal
	shipMatAccent
	shipMatGlass
	shipMatLantern
	shipMatCount
)

type shipPartBuilders struct {
	slots [shipMatCount]shipMeshBuilder
}

func (pb *shipPartBuilders) TranslateY(dy float64) {
	fdy := float32(dy)
	for i := range pb.slots {
		pos := pb.slots[i].Pos
		for j := range pos {
			pos[j].Y += fdy
		}
	}
}

func (pb *shipPartBuilders) MinY() float64 {
	best := math.Inf(1)
	for i := range pb.slots {
		for _, p := range pb.slots[i].Pos {
			if float64(p.Y) < best {
				best = float64(p.Y)
			}
		}
	}
	if math.IsInf(best, 1) {
		return 0
	}
	return best
}

func shipVec3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func shipSub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func shipAdd(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func shipScale(a math3d.Vec3, s float32) math3d.Vec3 {
	return math3d.Vec3{X: a.X * s, Y: a.Y * s, Z: a.Z * s}
}

func shipCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func shipNormalize(v math3d.Vec3) (math3d.Vec3, bool) {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-8 {
		return math3d.Vec3{Y: 1}, false
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}, true
}

func shipClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func shipLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func shipSmoothstep(t float64) float64 {
	t = shipClamp(t, 0, 1)
	return t * t * (3 - 2*t)
}

func (b *shipMeshBuilder) AddTri(p0, p1, p2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	c := shipCross(shipSub(p1, p0), shipSub(p2, p0))
	n, ok := shipNormalize(c)
	if !ok {
		return
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, p0, p1, p2)
	b.Nrm = append(b.Nrm, n, n, n)
	b.Uv = append(b.Uv, uv0, uv1, uv2)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *shipMeshBuilder) addTriSmooth(p0, p1, p2, n0, n1, n2 math3d.Vec3, uv0, uv1, uv2 math3d.Vec2) {
	c := shipCross(shipSub(p1, p0), shipSub(p2, p0))
	fn, ok := shipNormalize(c)
	if !ok {
		return
	}
	if un0, ok0 := shipNormalize(n0); ok0 {
		n0 = un0
	} else {
		n0 = fn
	}
	if un1, ok1 := shipNormalize(n1); ok1 {
		n1 = un1
	} else {
		n1 = fn
	}
	if un2, ok2 := shipNormalize(n2); ok2 {
		n2 = un2
	} else {
		n2 = fn
	}
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos, p0, p1, p2)
	b.Nrm = append(b.Nrm, n0, n1, n2)
	b.Uv = append(b.Uv, uv0, uv1, uv2)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *shipMeshBuilder) AddQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3)
}

func (b *shipMeshBuilder) AddBox(cx, cy, cz, sx, sy, sz float64) {
	b.AddRotatedBox(cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func (b *shipMeshBuilder) AddRotatedBox(cx, cy, cz, sx, sy, sz, pitch, yaw, roll float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cyw, syw := math.Cos(yaw), math.Sin(yaw)
	cr, sr := math.Cos(roll), math.Sin(roll)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Roll around Z
		x1 := lx*cr - ly*sr
		y1 := lx*sr + ly*cr
		z1 := lz
		// Pitch around X
		y2 := y1*cp - z1*sp
		z2 := y1*sp + z1*cp
		x2 := x1
		// Yaw around Y
		x3 := x2*cyw + z2*syw
		z3 := -x2*syw + z2*cyw
		return shipVec3(cx+x3, cy+y2, cz+z3)
	}

	uS := float32(sx)
	vS := float32(sy)
	wS := float32(sz)

	// +Z front
	b.AddQuad(
		xform(-hx, -hy, hz), xform(hx, -hy, hz), xform(hx, hy, hz), xform(-hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uS, Y: 0}, math3d.Vec2{X: uS, Y: vS}, math3d.Vec2{X: 0, Y: vS},
	)
	// -Z back
	b.AddQuad(
		xform(hx, -hy, -hz), xform(-hx, -hy, -hz), xform(-hx, hy, -hz), xform(hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uS, Y: 0}, math3d.Vec2{X: uS, Y: vS}, math3d.Vec2{X: 0, Y: vS},
	)
	// +X right
	b.AddQuad(
		xform(hx, -hy, hz), xform(hx, -hy, -hz), xform(hx, hy, -hz), xform(hx, hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: wS, Y: 0}, math3d.Vec2{X: wS, Y: vS}, math3d.Vec2{X: 0, Y: vS},
	)
	// -X left
	b.AddQuad(
		xform(-hx, -hy, -hz), xform(-hx, -hy, hz), xform(-hx, hy, hz), xform(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: wS, Y: 0}, math3d.Vec2{X: wS, Y: vS}, math3d.Vec2{X: 0, Y: vS},
	)
	// +Y top
	b.AddQuad(
		xform(-hx, hy, hz), xform(hx, hy, hz), xform(hx, hy, -hz), xform(-hx, hy, -hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uS, Y: 0}, math3d.Vec2{X: uS, Y: wS}, math3d.Vec2{X: 0, Y: wS},
	)
	// -Y bottom
	b.AddQuad(
		xform(-hx, -hy, -hz), xform(hx, -hy, -hz), xform(hx, -hy, hz), xform(-hx, -hy, hz),
		math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: uS, Y: 0}, math3d.Vec2{X: uS, Y: wS}, math3d.Vec2{X: 0, Y: wS},
	)
}

// shipAddCylinder adds a tapered cylinder between p0 and p1 with smooth radial normals.
func (b *shipMeshBuilder) AddCylinder(p0, p1 math3d.Vec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 5 {
		segs = 5
	}
	axis := shipSub(p1, p0)
	length := math.Sqrt(float64(axis.X)*float64(axis.X) + float64(axis.Y)*float64(axis.Y) + float64(axis.Z)*float64(axis.Z))
	if length < 1e-5 {
		return
	}
	dir, _ := shipNormalize(axis)

	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	uAxis, _ := shipNormalize(shipCross(ref, dir))
	vAxis, _ := shipNormalize(shipCross(dir, uAxis))

	ring0 := make([]math3d.Vec3, segs+1)
	ring1 := make([]math3d.Vec3, segs+1)
	radN := make([]math3d.Vec3, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		radial := shipAdd(shipScale(uAxis, ca), shipScale(vAxis, sa))
		rn, _ := shipNormalize(radial)
		radN[i] = rn
		ring0[i] = shipAdd(p0, shipScale(rn, float32(r0)))
		ring1[i] = shipAdd(p1, shipScale(rn, float32(r1)))
	}

	vLen := float32(length)
	for i := 0; i < segs; i++ {
		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		// Outward winding around +dir: (ring0[i], ring0[i+1], ring1[i+1]) and (ring0[i], ring1[i+1], ring1[i])
		b.addTriSmooth(
			ring0[i], ring0[i+1], ring1[i+1],
			radN[i], radN[i+1], radN[i+1],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0}, math3d.Vec2{X: u1, Y: vLen},
		)
		b.addTriSmooth(
			ring0[i], ring1[i+1], ring1[i],
			radN[i], radN[i+1], radN[i],
			math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: vLen}, math3d.Vec2{X: u0, Y: vLen},
		)
	}

	if capEnds {
		if r0 > 1e-5 {
			for i := 0; i < segs; i++ {
				b.AddTri(
					p0, ring0[i+1], ring0[i],
					math3d.Vec2{X: 0.5, Y: 0.5},
					math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(float64(i+1)*2*math.Pi/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(float64(i+1)*2*math.Pi/float64(segs)))},
					math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(float64(i)*2*math.Pi/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(float64(i)*2*math.Pi/float64(segs)))},
				)
			}
		}
		if r1 > 1e-5 {
			for i := 0; i < segs; i++ {
				b.AddTri(
					p1, ring1[i], ring1[i+1],
					math3d.Vec2{X: 0.5, Y: 0.5},
					math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(float64(i)*2*math.Pi/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(float64(i)*2*math.Pi/float64(segs)))},
					math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(float64(i+1)*2*math.Pi/float64(segs))), Y: float32(0.5 + 0.5*math.Sin(float64(i+1)*2*math.Pi/float64(segs)))},
				)
			}
		}
	}
}

// shipHullSection defines one transverse hull station at longitudinal parameter u in [0,1]
// (0 = stern at -Z, 1 = bow at +Z).
type shipHullSection struct {
	z          float64
	keelY      float64
	gunwaleY   float64
	halfBeam   float64
	bilgeFull  float64 // 0.25 (sharp V) .. 0.92 (flat-bottomed barge)
	tumblehome float64 // inward curve near top (0 = none, 0.15 = galleon)
	flare      float64 // outward flare near bow/top
}

// shipLoftHull lofts a watertight outer hull shell, optional inner hull lining,
// transom/bow caps, and optional cambered deck surface.
func shipLoftHull(
	outerB *shipMeshBuilder,
	innerB *shipMeshBuilder,
	deckB *shipMeshBuilder,
	nStations, nHalfProfile int,
	sectionAt func(u float64) shipHullSection,
	wallThickness float64,
	deckDrop float64,
	deckCamber float64,
	clinkerStrakes bool,
	capStern bool,
	capBow bool,
) {
	if nStations < 4 {
		nStations = 4
	}
	if nHalfProfile < 4 {
		nHalfProfile = 4
	}

	cols := 2*nHalfProfile + 1
	grid := make([][]math3d.Vec3, nStations+1)
	sections := make([]shipHullSection, nStations+1)

	for i := 0; i <= nStations; i++ {
		u := float64(i) / float64(nStations)
		sec := sectionAt(u)
		sections[i] = sec
		row := make([]math3d.Vec3, cols)
		for j := 0; j < cols; j++ {
			// s in [-1, +1]: -1 port gunwale, 0 keel, +1 starboard gunwale
			s := float64(j-nHalfProfile) / float64(nHalfProfile)
			absS := math.Abs(s)
			sign := 1.0
			if s < 0 {
				sign = -1.0
			}
			// Vertical progress from keel (0) to gunwale (1)
			vPow := shipLerp(1.65, 0.55, shipClamp(sec.bilgeFull, 0.1, 0.95))
			yFrac := math.Pow(absS, vPow)
			// Width profile: fuller bilge widens rapidly near keel, tumblehome pulls in at top
			wPow := shipLerp(0.85, 0.22, shipClamp(sec.bilgeFull, 0.1, 0.95))
			xFrac := math.Pow(absS, wPow)
			if sec.tumblehome > 0 && absS > 0.55 {
				tTop := (absS - 0.55) / 0.45
				xFrac *= 1.0 - sec.tumblehome*tTop*tTop
			}
			if sec.flare > 0 && absS > 0.5 {
				tTop := (absS - 0.5) / 0.5
				xFrac *= 1.0 + sec.flare*tTop*tTop
			}
			// Clinker overlapping strake ridges
			if clinkerStrakes && absS > 0.12 && absS < 0.98 {
				strake := math.Mod(absS*6.0, 1.0)
				xFrac += 0.032 * strake
			}

			px := sign * sec.halfBeam * xFrac
			py := shipLerp(sec.keelY, sec.gunwaleY, yFrac)
			row[j] = shipVec3(px, py, sec.z)
		}
		grid[i] = row
	}

	// Emit outer hull quads with outward normals: (p00, p01, p11) and (p00, p11, p10)
	for i := 0; i < nStations; i++ {
		u0 := float32(i) / float32(nStations) * 6.0
		u1 := float32(i+1) / float32(nStations) * 6.0
		for j := 0; j < cols-1; j++ {
			v0 := float32(j) / float32(cols-1) * 3.0
			v1 := float32(j+1) / float32(cols-1) * 3.0
			p00 := grid[i][j]
			p10 := grid[i+1][j]
			p01 := grid[i][j+1]
			p11 := grid[i+1][j+1]
			outerB.AddQuad(
				p00, p01, p11, p10,
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u1, Y: v0},
			)
		}
	}

	// Emit inner hull wall & gunwale cap rail when wallThickness > 0
	var innerGrid [][]math3d.Vec3
	if innerB != nil && wallThickness > 0 {
		innerGrid = make([][]math3d.Vec3, nStations+1)
		for i := 0; i <= nStations; i++ {
			sec := sections[i]
			row := make([]math3d.Vec3, cols)
			for j := 0; j < cols; j++ {
				p := grid[i][j]
				s := float64(j-nHalfProfile) / float64(nHalfProfile)
				inX := float64(p.X)
				if math.Abs(inX) > wallThickness {
					if inX > 0 {
						inX -= wallThickness
					} else {
						inX += wallThickness
					}
				} else {
					inX *= 0.5
				}
				inY := float64(p.Y) + wallThickness*0.35*(1.0-math.Abs(s))
				if inY > sec.gunwaleY {
					inY = sec.gunwaleY
				}
				row[j] = shipVec3(inX, inY, float64(p.Z))
			}
			innerGrid[i] = row
		}
		for i := 0; i < nStations; i++ {
			u0 := float32(i) / float32(nStations) * 6.0
			u1 := float32(i+1) / float32(nStations) * 6.0
			for j := 0; j < cols-1; j++ {
				v0 := float32(j) / float32(cols-1) * 3.0
				v1 := float32(j+1) / float32(cols-1) * 3.0
				// Reversed winding for inward-facing surface
				p00 := innerGrid[i][j]
				p10 := innerGrid[i+1][j]
				p01 := innerGrid[i][j+1]
				p11 := innerGrid[i+1][j+1]
				innerB.AddQuad(
					p00, p10, p11, p01,
					math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1},
				)
			}
			// Top gunwale cap strip on port (j=0) and starboard (j=cols-1)
			outerB.AddQuad(
				grid[i][0], grid[i+1][0], innerGrid[i+1][0], innerGrid[i][0],
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: 0.2}, math3d.Vec2{X: u0, Y: 0.2},
			)
			last := cols - 1
			outerB.AddQuad(
				innerGrid[i][last], innerGrid[i+1][last], grid[i+1][last], grid[i][last],
				math3d.Vec2{X: u0, Y: 0}, math3d.Vec2{X: u1, Y: 0},
				math3d.Vec2{X: u1, Y: 0.2}, math3d.Vec2{X: u0, Y: 0.2},
			)
		}
	}

	// Transom caps at the stern (i=0, normal -Z) and the bow (i=nStations, normal +Z)
	transom := func(b *shipMeshBuilder, row []math3d.Vec3, sec shipHullSection, towardsBow bool) {
		center := shipVec3(0, shipLerp(sec.keelY, sec.gunwaleY, 0.55), float64(row[0].Z))
		for j := range cols {
			// The last triangle runs from gunwale to gunwale.
			k := (j + 1) % cols
			uvJ := math3d.Vec2{X: float32(j) / float32(cols-1), Y: 0}
			uvK := math3d.Vec2{X: float32(k) / float32(cols-1), Y: 0}
			if towardsBow {
				b.AddTri(center, row[j], row[k], math3d.Vec2{X: 0.5, Y: 0.5}, uvJ, uvK)
			} else {
				b.AddTri(center, row[k], row[j], math3d.Vec2{X: 0.5, Y: 0.5}, uvK, uvJ)
			}
		}
	}
	// A transom of an open hull is as thick as its walls: it has an inner side, between the linings of the stations end and next, and a rail.
	lineTransom := func(end, next int, towardsBow bool) {
		if innerGrid == nil {
			return
		}
		t := shipClamp(wallThickness/math.Abs(sections[next].z-sections[end].z), 0, 1)
		row := make([]math3d.Vec3, cols)
		for j := range row {
			row[j] = innerGrid[end][j].Lerp(innerGrid[next][j], float32(t))
		}
		transom(innerB, row, sections[end], towardsBow)
		a, b, c, d := innerGrid[end][0], innerGrid[end][cols-1], row[cols-1], row[0]
		if !towardsBow {
			a, b, c, d = b, a, d, c
		}
		width := b.Sub(a).Len()
		outerB.AddQuad(b, a, d, c,
			math3d.Vec2{X: width, Y: 0}, math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 0, Y: 0.2}, math3d.Vec2{X: width, Y: 0.2},
		)
	}
	if capStern {
		transom(outerB, grid[0], sections[0], false)
		lineTransom(0, 1, true)
	}
	if capBow {
		transom(outerB, grid[nStations], sections[nStations], true)
		lineTransom(nStations, nStations-1, false)
	}

	// Cambered deck planking surface
	if deckB != nil {
		const deckAcross = 6
		deckGrid := make([][]math3d.Vec3, nStations+1)
		for i := 0; i <= nStations; i++ {
			sec := sections[i]
			row := make([]math3d.Vec3, deckAcross+1)
			portX := float64(grid[i][0].X)
			stbdX := float64(grid[i][cols-1].X)
			if wallThickness > 0 {
				if portX < -wallThickness*0.5 {
					portX += wallThickness * 0.5
				}
				if stbdX > wallThickness*0.5 {
					stbdX -= wallThickness * 0.5
				}
			}
			baseY := sec.gunwaleY - deckDrop
			if baseY < sec.keelY+0.08 {
				baseY = sec.keelY + 0.08
			}
			for k := 0; k <= deckAcross; k++ {
				t := float64(k) / float64(deckAcross)
				x := shipLerp(portX, stbdX, t)
				camber := deckCamber * (1.0 - (2*t-1)*(2*t-1))
				row[k] = shipVec3(x, baseY+camber, sec.z)
			}
			deckGrid[i] = row
		}
		for i := 0; i < nStations; i++ {
			u0 := float32(i) / float32(nStations) * 8.0
			u1 := float32(i+1) / float32(nStations) * 8.0
			for k := 0; k < deckAcross; k++ {
				v0 := float32(k) / float32(deckAcross) * 3.0
				v1 := float32(k+1) / float32(deckAcross) * 3.0
				// Upward normal (+Y): port(-X)->stbd(+X) is +X, i->i+1 is +Z, so (+Z) x (+X) = +Y
				p00 := deckGrid[i][k]
				p10 := deckGrid[i+1][k]
				p01 := deckGrid[i][k+1]
				p11 := deckGrid[i+1][k+1]
				deckB.AddQuad(
					p00, p10, p11, p01,
					math3d.Vec2{X: v0, Y: u0}, math3d.Vec2{X: v0, Y: u1},
					math3d.Vec2{X: v1, Y: u1}, math3d.Vec2{X: v1, Y: u0},
				)
			}
		}
	}
}

// shipAddBillowingSail creates a double-sided curved canvas sail billowing toward +Z.
// If stripeB != nil and stripes > 1, vertical stripes alternate between mainB and stripeB.
func shipAddBillowingSail(
	mainB, stripeB *shipMeshBuilder,
	xCenter, yTop, yBot, zBase, topWidth, botWidth, belly float64,
	segsU, segsV, stripes int,
) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 6 {
		segsV = 6
	}
	front := make([][]math3d.Vec3, segsV+1)
	back := make([][]math3d.Vec3, segsV+1)
	const thick = 0.015

	for iv := 0; iv <= segsV; iv++ {
		v := float64(iv) / float64(segsV) // 0 = top, 1 = bottom
		rowF := make([]math3d.Vec3, segsU+1)
		rowB := make([]math3d.Vec3, segsU+1)
		w := shipLerp(topWidth, botWidth, v)
		yBase := shipLerp(yTop, yBot, v)
		for iu := 0; iu <= segsU; iu++ {
			u := float64(iu) / float64(segsU) // 0 = port (-X), 1 = starboard (+X)
			x := xCenter + (u-0.5)*w
			bulge := belly * math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
			// Slight upward arch along the bottom foot of the sail
			footArch := 0.06 * (yTop - yBot) * v * v * math.Sin(math.Pi*u)
			z := zBase + bulge
			y := yBase + footArch
			rowF[iu] = shipVec3(x, y, z+thick*0.5)
			rowB[iu] = shipVec3(x, y, z-thick*0.5)
		}
		front[iv] = rowF
		back[iv] = rowB
	}

	for iv := 0; iv < segsV; iv++ {
		v0 := float32(iv) / float32(segsV)
		v1 := float32(iv+1) / float32(segsV)
		for iu := 0; iu < segsU; iu++ {
			u0 := float32(iu) / float32(segsU)
			u1 := float32(iu+1) / float32(segsU)
			target := mainB
			if stripeB != nil && stripes > 1 {
				band := int(float64(iu) * float64(stripes) / float64(segsU))
				if band%2 == 1 {
					target = stripeB
				}
			}
			// Front face (+Z normal)
			target.AddQuad(
				front[iv][iu], front[iv+1][iu], front[iv+1][iu+1], front[iv][iu+1],
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u0, Y: v1},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u1, Y: v0},
			)
			// Back face (-Z normal)
			target.AddQuad(
				back[iv][iu], back[iv][iu+1], back[iv+1][iu+1], back[iv+1][iu],
				math3d.Vec2{X: u0, Y: v0}, math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1}, math3d.Vec2{X: u0, Y: v1},
			)
		}
	}
}

// shipAddFurledSail creates a lashed, tapered sail bundle hanging under a yardarm.
func shipAddFurledSail(sailB, ropeB *shipMeshBuilder, xCenter, yPos, zPos, width, radius float64) {
	const segs = 6
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		x0 := xCenter + (t0-0.5)*width
		x1 := xCenter + (t1-0.5)*width
		r0 := radius * (0.55 + 0.45*math.Sin(math.Pi*t0))
		r1 := radius * (0.55 + 0.45*math.Sin(math.Pi*t1))
		sailB.AddCylinder(shipVec3(x0, yPos, zPos), shipVec3(x1, yPos, zPos), r0, r1, 8, i == 0 || i == segs-1)
		if ropeB != nil && i > 0 && i < segs {
			ropeB.AddCylinder(
				shipVec3(x0-0.02, yPos, zPos),
				shipVec3(x0+0.02, yPos, zPos),
				r0*1.12, r0*1.12, 8, true,
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Vessel builders
// ---------------------------------------------------------------------------

// 1. GALLEON: multi-deck wooden sailing galleon
func shipBuildGalleon(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 24.0
	beam = 6.6 * S
	halfB := beam * 0.5
	depth := 3.8 * S
	draft = 1.25 * S

	hullB := &pb.slots[shipMatHullWood]
	deckB := &pb.slots[shipMatDeckWood]
	trimB := &pb.slots[shipMatTrimWood]
	sailB := &pb.slots[shipMatSailCanvas]
	stripeB := &pb.slots[shipMatSailStripe]
	metalB := &pb.slots[shipMatMetal]
	accentB := &pb.slots[shipMatAccent]
	glassB := &pb.slots[shipMatGlass]
	lanternB := &pb.slots[shipMatLantern]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		// Fuller amidships, tapered transom stern (0.54), sharp curved bow (0.04)
		var bFrac float64
		if u < 0.45 {
			t := u / 0.45
			bFrac = shipLerp(0.54, 1.0, shipSmoothstep(t))
		} else {
			t := (u - 0.45) / 0.55
			bFrac = math.Pow(1.0-t*t, 0.72)
			if bFrac < 0.03 {
				bFrac = 0.03
			}
		}
		// Sheer curve: raised quarterdeck at stern, dip amidships, raised forecastle at bow
		sheer := 0.0
		if u < 0.32 {
			t := (0.32 - u) / 0.32
			sheer = 1.65 * S * t * t
		} else if u > 0.72 {
			t := (u - 0.72) / 0.28
			sheer = 1.05 * S * t * t
		}
		keelRise := 0.0
		if u < 0.12 {
			t := (0.12 - u) / 0.12
			keelRise = 0.45 * S * t * t
		} else if u > 0.85 {
			t := (u - 0.85) / 0.15
			keelRise = 1.15 * S * t * t
		}
		return shipHullSection{
			z:          z,
			keelY:      keelRise,
			gunwaleY:   depth + sheer,
			halfBeam:   halfB * bFrac,
			bilgeFull:  0.66,
			tumblehome: 0.16,
		}
	}

	shipLoftHull(hullB, trimB, deckB, 28, 8, sectionAt, 0.22*S, 0.55*S, 0.14*S, false, true, false)

	// Keel beam, stempost, and stern rudder
	trimB.AddBox(0, 0.12*S, 0, 0.32*S, 0.34*S, L*0.84)
	trimB.AddRotatedBox(0, 1.8*S, L*0.48, 0.26*S, 3.2*S, 0.38*S, -0.35, 0, 0)
	trimB.AddBox(0, 1.35*S, -L*0.515, 0.22*S, 2.3*S, 0.95*S) // rudder

	// External wooden wale strakes (rub rails) along both sides
	for _, yFrac := range []float64{0.48, 0.72, 0.92} {
		for side := -1.0; side <= 1.0; side += 2.0 {
			for i := 0; i < 16; i++ {
				u0 := float64(i) / 16.0
				u1 := float64(i+1) / 16.0
				s0 := sectionAt(u0)
				s1 := sectionAt(u1)
				p0 := shipVec3(side*s0.halfBeam*0.97, shipLerp(s0.keelY, s0.gunwaleY, yFrac), s0.z)
				p1 := shipVec3(side*s1.halfBeam*0.97, shipLerp(s1.keelY, s1.gunwaleY, yFrac), s1.z)
				trimB.AddCylinder(p0, p1, 0.08*S, 0.08*S, 6, false)
			}
		}
	}

	// Raised quarterdeck & poop deck superstructure at stern
	qdZ := -L * 0.32
	qdL := L * 0.34
	qdW := beam * 0.72
	qdY := depth + 0.55*S
	hullB.AddBox(0, qdY, qdZ, qdW, 1.5*S, qdL)
	deckB.AddBox(0, qdY+0.78*S, qdZ, qdW+0.12*S, 0.14*S, qdL+0.12*S)
	// Poop deck railing & balusters
	for _, xSide := range []float64{-qdW * 0.48, qdW * 0.48} {
		trimB.AddBox(xSide, qdY+1.32*S, qdZ, 0.14*S, 0.14*S, qdL)
		for k := 0; k < 6; k++ {
			pz := qdZ - qdL*0.45 + float64(k)*qdL*0.18
			trimB.AddBox(xSide, qdY+1.05*S, pz, 0.10*S, 0.46*S, 0.10*S)
		}
	}
	// Stern gallery windows & ornate trim
	sternZ := -L*0.495 - 0.08*S
	accentB.AddBox(0, qdY+0.12*S, sternZ, qdW*0.94, 1.45*S, 0.24*S)
	for k := -2; k <= 2; k++ {
		wx := float64(k) * qdW * 0.17
		glassB.AddBox(wx, qdY+0.18*S, sternZ-0.12*S, qdW*0.12, 0.72*S, 0.08*S)
		metalB.AddBox(wx, qdY+0.58*S, sternZ-0.14*S, qdW*0.14, 0.08*S, 0.10*S)
	}
	// 3 Stern gallery lanterns with warm emissive glow
	for _, lx := range []float64{-qdW * 0.32, 0, qdW * 0.32} {
		ly := qdY + 1.55*S
		if lx == 0 {
			ly += 0.22 * S
		}
		metalB.AddCylinder(shipVec3(lx, qdY+0.88*S, sternZ-0.06*S), shipVec3(lx, ly-0.25*S, sternZ-0.16*S), 0.05*S, 0.04*S, 6, true)
		lanternB.AddCylinder(shipVec3(lx, ly-0.24*S, sternZ-0.16*S), shipVec3(lx, ly+0.26*S, sternZ-0.16*S), 0.15*S, 0.18*S, 6, true)
		metalB.AddCylinder(shipVec3(lx, ly+0.26*S, sternZ-0.16*S), shipVec3(lx, ly+0.52*S, sternZ-0.16*S), 0.20*S, 0.03*S, 6, true)
	}

	// Raised forecastle at bow
	fcZ := L * 0.30
	fcL := L * 0.22
	fcW := beam * 0.56
	fcY := depth + 0.32*S
	hullB.AddBox(0, fcY, fcZ, fcW, 1.05*S, fcL)
	deckB.AddBox(0, fcY+0.56*S, fcZ, fcW+0.10*S, 0.12*S, fcL+0.10*S)

	// Ship's helm wheel on quarterdeck
	helmZ := qdZ + qdL*0.26
	helmY := qdY + 1.35*S
	trimB.AddBox(0, qdY+1.05*S, helmZ, 0.22*S, 0.55*S, 0.22*S)
	metalB.AddCylinder(shipVec3(0, helmY, helmZ-0.16*S), shipVec3(0, helmY, helmZ+0.16*S), 0.06*S, 0.06*S, 8, true)
	for sp := 0; sp < 8; sp++ {
		ang := float64(sp) * math.Pi / 4.0
		trimB.AddCylinder(
			shipVec3(0, helmY, helmZ),
			shipVec3(math.Cos(ang)*0.48*S, helmY+math.Sin(ang)*0.48*S, helmZ),
			0.028*S, 0.022*S, 6, true,
		)
	}

	// Broadside gunports & protruding iron/bronze cannons
	cannonCount := 5
	for i := 0; i < cannonCount; i++ {
		u := 0.24 + float64(i)*0.115
		sec := sectionAt(u)
		cy := sec.gunwaleY - 0.92*S + (rng.Float64()-0.5)*0.03*S
		for side := -1.0; side <= 1.0; side += 2.0 {
			cx := side * sec.halfBeam * 0.92
			// Gunport frame
			trimB.AddBox(cx, cy, sec.z, 0.16*S, 0.56*S, 0.56*S)
			// Protruding cannon barrel
			metalB.AddCylinder(
				shipVec3(cx-side*0.25*S, cy, sec.z),
				shipVec3(cx+side*0.62*S, cy+0.03*S, sec.z),
				0.13*S, 0.085*S, 8, true,
			)
		}
	}

	// Bowsprit angled upward from bow
	bsStart := shipVec3(0, depth+0.55*S, L*0.40)
	bsEnd := shipVec3(0, depth+2.85*S, L*0.72)
	trimB.AddCylinder(bsStart, bsEnd, 0.24*S, 0.10*S, 10, true)
	// Spritsail yard on bowsprit
	bsMid := shipVec3(0, depth+1.95*S, L*0.59)
	trimB.AddCylinder(shipVec3(-1.9*S, float64(bsMid.Y), float64(bsMid.Z)), shipVec3(1.9*S, float64(bsMid.Y), float64(bsMid.Z)), 0.07*S, 0.07*S, 8, true)
	// Bobstay rigging under bowsprit
	trimB.AddCylinder(shipVec3(0, depth*0.58, L*0.47), bsEnd, 0.03*S, 0.025*S, 5, false)

	// 3 Masts: Mizzen (-Z), Main (mid), Fore (+Z)
	type mastSpec struct {
		z       float64
		baseY   float64
		height  float64
		radius  float64
		yards   []struct{ yFrac, width, sailDrop, belly float64 }
		topFrac float64
	}
	masts := []mastSpec{
		{
			z: -L * 0.27, baseY: qdY + 0.72*S, height: 11.2 * S, radius: 0.24 * S, topFrac: 0.58,
			yards: []struct{ yFrac, width, sailDrop, belly float64 }{
				{0.42, 4.8 * S, 2.7 * S, 0.85 * S},
				{0.74, 3.4 * S, 2.0 * S, 0.62 * S},
			},
		},
		{
			z: L * 0.02, baseY: depth - 0.45*S, height: 15.8 * S, radius: 0.34 * S, topFrac: 0.56,
			yards: []struct{ yFrac, width, sailDrop, belly float64 }{
				{0.34, 7.6 * S, 3.9 * S, 1.35 * S},
				{0.64, 5.8 * S, 3.1 * S, 1.05 * S},
				{0.86, 3.8 * S, 1.9 * S, 0.65 * S},
			},
		},
		{
			z: L * 0.27, baseY: fcY + 0.48*S, height: 13.0 * S, radius: 0.28 * S, topFrac: 0.58,
			yards: []struct{ yFrac, width, sailDrop, belly float64 }{
				{0.36, 6.2 * S, 3.2 * S, 1.10 * S},
				{0.68, 4.4 * S, 2.4 * S, 0.80 * S},
			},
		},
	}

	var sailStripeTarget *shipMeshBuilder
	stripes := 0
	if spec.palDef.stripeSailsOnGal {
		sailStripeTarget = stripeB
		stripes = 5
	}

	for _, m := range masts {
		topY := m.baseY + m.height
		// Mast pole
		trimB.AddCylinder(shipVec3(0, m.baseY, m.z), shipVec3(0, topY, m.z), m.radius, m.radius*0.38, 10, true)
		// Crow's nest / fighting top
		nestY := m.baseY + m.height*m.topFrac
		trimB.AddCylinder(shipVec3(0, nestY-0.12*S, m.z), shipVec3(0, nestY+0.12*S, m.z), m.radius*2.9, m.radius*3.3, 10, true)
		// Shroud rigging lines to port & starboard gunwales
		uMast := shipClamp((m.z/L)+0.5, 0.05, 0.95)
		secM := sectionAt(uMast)
		for side := -1.0; side <= 1.0; side += 2.0 {
			for dz := -0.55 * S; dz <= 0.55*S; dz += 0.55 * S {
				trimB.AddCylinder(
					shipVec3(side*secM.halfBeam*0.86, secM.gunwaleY, m.z+dz),
					shipVec3(side*m.radius*1.4, nestY, m.z),
					0.025*S, 0.02*S, 5, false,
				)
			}
		}
		// Yardarms and sails
		for _, yd := range m.yards {
			yy := m.baseY + m.height*yd.yFrac
			yz := m.z + m.radius*1.2
			trimB.AddCylinder(
				shipVec3(-yd.width*0.52, yy, yz),
				shipVec3(yd.width*0.52, yy, yz),
				0.09*S, 0.09*S, 8, true,
			)
			switch spec.sails {
			case ShipSailsFull:
				shipAddBillowingSail(sailB, sailStripeTarget, 0, yy-0.06*S, yy-yd.sailDrop, yz+0.04*S, yd.width*0.92, yd.width*1.04, yd.belly, 10, 8, stripes)
			case ShipSailsFurled:
				shipAddFurledSail(sailB, trimB, 0, yy-0.18*S, yz+0.06*S, yd.width*0.92, 0.24*S)
			}
		}
		// Pennant flag at masthead
		accentB.AddBox(0, topY-0.12*S, m.z-0.65*S, 0.05*S, 0.28*S, 1.3*S)
	}

	// Longitudinal stays between masts & bowsprit
	trimB.AddCylinder(shipVec3(0, masts[0].baseY+masts[0].height*0.88, masts[0].z), shipVec3(0, masts[1].baseY+masts[1].height*0.62, masts[1].z), 0.03*S, 0.03*S, 5, false)
	trimB.AddCylinder(shipVec3(0, masts[1].baseY+masts[1].height*0.88, masts[1].z), shipVec3(0, masts[2].baseY+masts[2].height*0.64, masts[2].z), 0.03*S, 0.03*S, 5, false)
	trimB.AddCylinder(shipVec3(0, masts[2].baseY+masts[2].height*0.88, masts[2].z), bsEnd, 0.03*S, 0.03*S, 5, false)

	return beam, draft
}

// 2. LONGSHIP: Norse Viking clinker-built longship with dragonhead, striped square sail & shields
func shipBuildLongship(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 16.0
	beam = 3.5 * S
	halfB := beam * 0.5
	depth := 1.35 * S
	draft = 0.55 * S

	hullB := &pb.slots[shipMatHullWood]
	deckB := &pb.slots[shipMatDeckWood]
	trimB := &pb.slots[shipMatTrimWood]
	sailB := &pb.slots[shipMatSailCanvas]
	stripeB := &pb.slots[shipMatSailStripe]
	metalB := &pb.slots[shipMatMetal]
	accentB := &pb.slots[shipMatAccent]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		// Double-ended symmetric profile tapering sharply to both prow and stern
		dist := math.Abs(u-0.5) * 2.0 // 0 amidships, 1 at ends
		bFrac := math.Pow(math.Max(0, 1.0-dist*dist), 0.78)
		if bFrac < 0.025 {
			bFrac = 0.025
		}
		upsweep := 1.65 * S * math.Pow(dist, 2.8)
		keelSweep := 0.95 * S * math.Pow(dist, 3.0)
		return shipHullSection{
			z:         z,
			keelY:     keelSweep,
			gunwaleY:  depth + upsweep,
			halfBeam:  halfB * bFrac,
			bilgeFull: 0.48,
			flare:     0.08 * dist,
		}
	}

	shipLoftHull(hullB, trimB, deckB, 30, 7, sectionAt, 0.11*S, 0.55*S, 0.04*S, true, false, false)

	// External keel timber
	trimB.AddBox(0, 0.06*S, 0, 0.16*S, 0.18*S, L*0.76)

	// Curved upswept prow stempost + carved dragonhead figurehead at +Z
	prowPts := []math3d.Vec3{
		shipVec3(0, 0.95*S, L*0.48),
		shipVec3(0, 2.05*S, L*0.53),
		shipVec3(0, 3.15*S, L*0.55),
		shipVec3(0, 3.85*S, L*0.51),
		shipVec3(0, 4.15*S, L*0.56),
	}
	for i := 0; i < len(prowPts)-1; i++ {
		r0 := (0.16 - float64(i)*0.02) * S
		r1 := (0.14 - float64(i)*0.02) * S
		trimB.AddCylinder(prowPts[i], prowPts[i+1], r0, r1, 8, true)
	}
	// Carved dragon head: snout, jaw, crest, horns
	headPos := prowPts[len(prowPts)-1]
	trimB.AddRotatedBox(float64(headPos.X), float64(headPos.Y)+0.05*S, float64(headPos.Z)+0.32*S, 0.28*S, 0.26*S, 0.65*S, 0.15, 0, 0)
	trimB.AddRotatedBox(float64(headPos.X), float64(headPos.Y)-0.14*S, float64(headPos.Z)+0.28*S, 0.22*S, 0.12*S, 0.52*S, -0.22, 0, 0)
	accentB.AddRotatedBox(float64(headPos.X), float64(headPos.Y)+0.28*S, float64(headPos.Z)-0.08*S, 0.08*S, 0.36*S, 0.42*S, -0.35, 0, 0)
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddCylinder(
			shipVec3(side*0.10*S, float64(headPos.Y)+0.16*S, float64(headPos.Z)-0.04*S),
			shipVec3(side*0.24*S, float64(headPos.Y)+0.46*S, float64(headPos.Z)-0.22*S),
			0.045*S, 0.015*S, 6, true,
		)
	}

	// Curled upswept sternpost at -Z
	sternPts := []math3d.Vec3{
		shipVec3(0, 0.95*S, -L*0.48),
		shipVec3(0, 2.00*S, -L*0.53),
		shipVec3(0, 3.00*S, -L*0.54),
		shipVec3(0, 3.55*S, -L*0.49),
		shipVec3(0, 3.35*S, -L*0.44),
	}
	for i := 0; i < len(sternPts)-1; i++ {
		r0 := (0.15 - float64(i)*0.02) * S
		r1 := (0.13 - float64(i)*0.02) * S
		trimB.AddCylinder(sternPts[i], sternPts[i+1], r0, r1, 8, true)
	}

	// Rowing benches (thwarts) across the open hull
	for k := 0; k < 7; k++ {
		u := 0.20 + float64(k)*0.10
		sec := sectionAt(u)
		deckB.AddBox(0, sec.gunwaleY-0.42*S, sec.z, sec.halfBeam*1.72, 0.09*S, 0.34*S)
	}

	// Side shield rows & oarlocks + resting oars along both gunwales
	shieldCount := 9
	for i := 0; i < shieldCount; i++ {
		u := 0.18 + float64(i)*0.64/float64(shieldCount-1)
		sec := sectionAt(u)
		for side := -1.0; side <= 1.0; side += 2.0 {
			sx := side * (sec.halfBeam + 0.07*S)
			sy := sec.gunwaleY + 0.05*S
			// Alternate shield face color between accent and hull wood
			shieldFace := accentB
			if (i+int(rng.Intn(2)))%2 == 0 {
				shieldFace = stripeB
			}
			// Round shield disc (thin cylinder oriented along X)
			shieldFace.AddCylinder(
				shipVec3(sx-side*0.03*S, sy, sec.z),
				shipVec3(sx+side*0.03*S, sy, sec.z),
				0.42*S, 0.42*S, 12, true,
			)
			// Iron shield boss
			metalB.AddCylinder(
				shipVec3(sx+side*0.03*S, sy, sec.z),
				shipVec3(sx+side*0.10*S, sy, sec.z),
				0.10*S, 0.04*S, 8, true,
			)
			// Oarlock + deployed oar shaft & blade
			if i%2 == 0 {
				oarIn := shipVec3(side*sec.halfBeam*0.45, sec.gunwaleY-0.12*S, sec.z+0.22*S)
				oarOut := shipVec3(side*(sec.halfBeam+2.35*S), sec.gunwaleY-0.82*S, sec.z-0.25*S)
				trimB.AddCylinder(oarIn, oarOut, 0.035*S, 0.03*S, 6, true)
				deckB.AddRotatedBox(float64(oarOut.X), float64(oarOut.Y), float64(oarOut.Z), 0.72*S, 0.04*S, 0.16*S, 0.25, side*0.18, -side*0.28)
			}
		}
	}

	// Starboard steering oar (steerboard)
	stSec := sectionAt(0.14)
	trimB.AddCylinder(
		shipVec3(stSec.halfBeam+0.12*S, stSec.gunwaleY+0.25*S, stSec.z),
		shipVec3(stSec.halfBeam+0.32*S, -0.15*S, stSec.z-1.2*S),
		0.07*S, 0.05*S, 6, true,
	)

	// Single central mast, yardarm, forestay/backstay, and striped square sail
	mastBaseY := depth - 0.50*S
	mastH := 8.8 * S
	trimB.AddCylinder(shipVec3(0, mastBaseY, 0), shipVec3(0, mastBaseY+mastH, 0), 0.18*S, 0.10*S, 10, true)
	// Stays
	trimB.AddCylinder(shipVec3(0, mastBaseY+mastH*0.92, 0), shipVec3(0, 2.2*S, L*0.46), 0.025*S, 0.02*S, 5, false)
	trimB.AddCylinder(shipVec3(0, mastBaseY+mastH*0.92, 0), shipVec3(0, 2.1*S, -L*0.46), 0.025*S, 0.02*S, 5, false)

	yardY := mastBaseY + mastH*0.80
	yardW := 6.6 * S
	trimB.AddCylinder(shipVec3(-yardW*0.52, yardY, 0.16*S), shipVec3(yardW*0.52, yardY, 0.16*S), 0.08*S, 0.08*S, 8, true)

	switch spec.sails {
	case ShipSailsFull:
		shipAddBillowingSail(sailB, stripeB, 0, yardY-0.06*S, yardY-4.6*S, 0.20*S, yardW*0.92, yardW*0.98, 1.35*S, 14, 10, 7)
	case ShipSailsFurled:
		shipAddFurledSail(sailB, trimB, 0, yardY-0.16*S, 0.20*S, yardW*0.92, 0.22*S)
	}

	return beam, draft
}

// 3. FISHING-BOAT: compact wooden coastal fishing trawler with wheelhouse, boom, net/crates & fenders
func shipBuildFishingBoat(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 9.0
	beam = 3.2 * S
	halfB := beam * 0.5
	depth := 1.65 * S
	draft = 0.62 * S

	hullB := &pb.slots[shipMatHullWood]
	deckB := &pb.slots[shipMatDeckWood]
	trimB := &pb.slots[shipMatTrimWood]
	metalB := &pb.slots[shipMatMetal]
	accentB := &pb.slots[shipMatAccent]
	glassB := &pb.slots[shipMatGlass]
	lanternB := &pb.slots[shipMatLantern]
	sailB := &pb.slots[shipMatSailCanvas]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		var bFrac float64
		if u < 0.45 {
			t := u / 0.45
			bFrac = shipLerp(0.76, 1.0, shipSmoothstep(t))
		} else {
			t := (u - 0.45) / 0.55
			bFrac = math.Pow(1.0-t*t, 0.68)
			if bFrac < 0.04 {
				bFrac = 0.04
			}
		}
		sheer := 0.42 * S * math.Pow(shipClamp((u-0.55)/0.45, 0, 1), 2.0)
		keelRise := 0.35 * S * math.Pow(shipClamp((u-0.80)/0.20, 0, 1), 2.0)
		return shipHullSection{
			z:         z,
			keelY:     keelRise,
			gunwaleY:  depth + sheer,
			halfBeam:  halfB * bFrac,
			bilgeFull: 0.68,
			flare:     0.12 * shipClamp((u-0.6)/0.4, 0, 1),
		}
	}

	shipLoftHull(hullB, trimB, deckB, 22, 7, sectionAt, 0.14*S, 0.42*S, 0.08*S, false, true, false)

	// Keel & painted rub rail
	trimB.AddBox(0, 0.08*S, -0.2*S, 0.18*S, 0.22*S, L*0.80)
	for side := -1.0; side <= 1.0; side += 2.0 {
		for i := 0; i < 12; i++ {
			u0 := float64(i) / 12.0
			u1 := float64(i+1) / 12.0
			s0, s1 := sectionAt(u0), sectionAt(u1)
			accentB.AddCylinder(
				shipVec3(side*s0.halfBeam*1.01, s0.gunwaleY-0.14*S, s0.z),
				shipVec3(side*s1.halfBeam*1.01, s1.gunwaleY-0.14*S, s1.z),
				0.06*S, 0.06*S, 6, false,
			)
		}
	}

	// Wheelhouse cabin forward-of-center
	deckY := depth - 0.36*S
	cabZ := L * 0.08
	cabW := beam * 0.56
	cabL := L * 0.28
	cabH := 1.95 * S
	accentB.AddBox(0, deckY+cabH*0.5, cabZ, cabW, cabH, cabL)
	// Overhanging roof slab
	trimB.AddBox(0, deckY+cabH+0.07*S, cabZ, cabW+0.24*S, 0.14*S, cabL+0.26*S)
	// Wrap-around wheelhouse windows
	glassB.AddBox(0, deckY+cabH*0.64, cabZ+cabL*0.5+0.02*S, cabW*0.76, cabH*0.36, 0.06*S)
	for side := -1.0; side <= 1.0; side += 2.0 {
		glassB.AddBox(side*(cabW*0.5+0.02*S), deckY+cabH*0.64, cabZ+0.08*S, 0.06*S, cabH*0.36, cabL*0.62)
	}
	// Exhaust funnel & roof navigation beacon
	metalB.AddCylinder(
		shipVec3(cabW*0.28, deckY+cabH+0.12*S, cabZ-cabL*0.26),
		shipVec3(cabW*0.28, deckY+cabH+1.15*S, cabZ-cabL*0.26),
		0.11*S, 0.09*S, 8, true,
	)
	lanternB.AddCylinder(
		shipVec3(0, deckY+cabH+0.16*S, cabZ+cabL*0.32),
		shipVec3(0, deckY+cabH+0.42*S, cabZ+cabL*0.32),
		0.11*S, 0.11*S, 8, true,
	)

	// Mast & angled fishing boom derrick
	mastZ := cabZ - cabL*0.62
	mastTop := deckY + 4.8*S
	trimB.AddCylinder(shipVec3(0, deckY, mastZ), shipVec3(0, mastTop, mastZ), 0.11*S, 0.065*S, 8, true)
	boomEnd := shipVec3(0, deckY+2.95*S, -L*0.42)
	trimB.AddCylinder(shipVec3(0, deckY+1.35*S, mastZ), boomEnd, 0.08*S, 0.055*S, 8, true)
	metalB.AddCylinder(shipVec3(0, mastTop-0.15*S, mastZ), boomEnd, 0.02*S, 0.02*S, 5, false)

	// Coiled net drum & wooden fish crates on aft working deck
	sailB.AddCylinder(
		shipVec3(-0.62*S, deckY+0.42*S, -L*0.26),
		shipVec3(0.62*S, deckY+0.42*S, -L*0.26),
		0.36*S, 0.36*S, 10, true,
	)
	for _, xSide := range []float64{-0.68 * S, 0.68 * S} {
		metalB.AddBox(xSide, deckY+0.36*S, -L*0.26, 0.10*S, 0.72*S, 0.44*S)
	}
	crateOffsets := [][3]float64{
		{-0.55 * S, 0.24 * S, -L * 0.38},
		{0.48 * S, 0.24 * S, -L * 0.36},
		{0.52 * S, 0.66 * S, -L * 0.36},
	}
	for _, co := range crateOffsets {
		yaw := (rng.Float64() - 0.5) * 0.28
		deckB.AddRotatedBox(co[0], deckY+co[1], co[2], 0.64*S, 0.42*S, 0.48*S, 0, yaw, 0)
	}

	// Cylindrical side fenders hung along port & starboard gunwales
	for _, u := range []float64{0.24, 0.48, 0.70} {
		sec := sectionAt(u)
		for side := -1.0; side <= 1.0; side += 2.0 {
			fx := side * (sec.halfBeam + 0.14*S)
			metalB.AddCylinder(
				shipVec3(fx, sec.gunwaleY-0.55*S, sec.z),
				shipVec3(fx, sec.gunwaleY-0.05*S, sec.z),
				0.13*S, 0.13*S, 8, true,
			)
		}
	}

	return beam, draft
}

// 4. CARGO-BARGE: flat-bottomed industrial steel river barge with aft pilothouse & stacked containers
func shipBuildCargoBarge(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 18.0
	beam = 5.4 * S
	halfB := beam * 0.5
	depth := 1.85 * S
	draft = 0.78 * S

	steelB := &pb.slots[shipMatHullSteel]
	deckB := &pb.slots[shipMatDeckWood]
	metalB := &pb.slots[shipMatMetal]
	accentB := &pb.slots[shipMatAccent]
	trimB := &pb.slots[shipMatTrimWood]
	glassB := &pb.slots[shipMatGlass]
	lanternB := &pb.slots[shipMatLantern]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		// Flat-bottomed pontoon hull with raked bow and slightly raked stern
		bFrac := 1.0
		keelRise := 0.0
		if u < 0.10 {
			t := (0.10 - u) / 0.10
			bFrac = 1.0 - 0.12*t*t
			keelRise = 0.65 * S * t
		} else if u > 0.86 {
			t := (u - 0.86) / 0.14
			bFrac = 1.0 - 0.22*t*t
			keelRise = 1.05 * S * t
		}
		return shipHullSection{
			z:         z,
			keelY:     keelRise,
			gunwaleY:  depth,
			halfBeam:  halfB * bFrac,
			bilgeFull: 0.90,
		}
	}

	shipLoftHull(steelB, metalB, steelB, 20, 6, sectionAt, 0.36*S, 0.55*S, 0.0, false, true, true)

	// Side walkways & mooring bollards
	walkY := depth + 0.06*S
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddBox(side*(halfB-0.22*S), walkY, 0, 0.44*S, 0.12*S, L*0.86)
		for _, bz := range []float64{-L * 0.40, -L * 0.12, L * 0.16, L * 0.40} {
			bx := side * (halfB - 0.20*S)
			metalB.AddCylinder(shipVec3(bx, walkY+0.06*S, bz), shipVec3(bx, walkY+0.42*S, bz), 0.11*S, 0.11*S, 8, true)
			metalB.AddCylinder(shipVec3(bx, walkY+0.38*S, bz), shipVec3(bx, walkY+0.46*S, bz), 0.15*S, 0.15*S, 8, true)
		}
	}

	// Hold floor & stacked shipping containers / cargo crates
	holdY := depth - 0.50*S
	contW := 1.85 * S
	contH := 1.75 * S
	contL := 3.65 * S
	zSlots := []float64{-L * 0.08, L * 0.16, L * 0.36}
	xSlots := []float64{-contW * 0.55, contW * 0.55}

	for zi, cz := range zSlots {
		for xi, cx := range xSlots {
			// Deterministic 1 or 2-high stack
			stackH := 1
			if rng.Float64() < 0.55 && zi < 2 {
				stackH = 2
			}
			for lvl := 0; lvl < stackH; lvl++ {
				cy := holdY + contH*(0.5+float64(lvl))
				var target *shipMeshBuilder
				switch (zi*3 + xi*2 + lvl + int(rng.Intn(3))) % 3 {
				case 0:
					target = accentB
				case 1:
					target = deckB
				default:
					target = trimB
				}
				target.AddBox(cx, cy, cz, contW*0.94, contH*0.95, contL*0.94)
				// Corner casting ribs
				metalB.AddBox(cx, cy, cz+contL*0.47, contW*0.96, contH*0.96, 0.06*S)
				metalB.AddBox(cx, cy, cz-contL*0.47, contW*0.96, contH*0.96, 0.06*S)
			}
		}
	}

	// Aft steel pilothouse / bridge
	phZ := -L * 0.34
	phW := beam * 0.68
	phL := L * 0.18
	phH := 2.65 * S
	steelB.AddBox(0, depth+phH*0.5, phZ, phW, phH, phL)
	metalB.AddBox(0, depth+phH+0.08*S, phZ, phW+0.24*S, 0.16*S, phL+0.24*S)
	// Wrap-around bridge windows
	glassB.AddBox(0, depth+phH*0.72, phZ+phL*0.5+0.02*S, phW*0.84, phH*0.28, 0.06*S)
	for side := -1.0; side <= 1.0; side += 2.0 {
		glassB.AddBox(side*(phW*0.5+0.02*S), depth+phH*0.72, phZ, 0.06*S, phH*0.28, phL*0.72)
	}
	// Radar mast, crossbar, twin exhaust stacks & warm deck floodlight
	mastTopY := depth + phH + 2.1*S
	metalB.AddCylinder(shipVec3(0, depth+phH+0.12*S, phZ), shipVec3(0, mastTopY, phZ), 0.09*S, 0.05*S, 8, true)
	metalB.AddBox(0, mastTopY-0.25*S, phZ, 1.35*S, 0.10*S, 0.14*S)
	lanternB.AddBox(0, depth+phH+0.24*S, phZ+phL*0.52, 0.42*S, 0.18*S, 0.14*S)
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddCylinder(
			shipVec3(side*phW*0.36, depth+phH+0.10*S, phZ-phL*0.36),
			shipVec3(side*phW*0.36, depth+phH+1.45*S, phZ-phL*0.36),
			0.13*S, 0.11*S, 8, true,
		)
	}

	return beam, draft
}

// 5. PATROL-GUNBOAT: sleek modern/sci-fi steel naval patrol boat with raked bow, angled bridge, radar & turret
func shipBuildPatrolGunboat(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 15.0
	beam = 3.8 * S
	halfB := beam * 0.5
	depth := 1.65 * S
	draft = 0.58 * S

	steelB := &pb.slots[shipMatHullSteel]
	metalB := &pb.slots[shipMatMetal]
	accentB := &pb.slots[shipMatAccent]
	glassB := &pb.slots[shipMatGlass]
	lanternB := &pb.slots[shipMatLantern]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		// Wide transom stern, hard-chined sleek hull tapering to razor-sharp raked bow
		var bFrac float64
		if u < 0.40 {
			t := u / 0.40
			bFrac = shipLerp(0.84, 1.0, shipSmoothstep(t))
		} else {
			t := (u - 0.40) / 0.60
			bFrac = math.Pow(1.0-t, 0.78)
			if bFrac < 0.02 {
				bFrac = 0.02
			}
		}
		sheer := 0.55 * S * math.Pow(shipClamp((u-0.45)/0.55, 0, 1), 1.6)
		keelRise := 0.85 * S * math.Pow(shipClamp((u-0.72)/0.28, 0, 1), 1.8)
		return shipHullSection{
			z:          z,
			keelY:      keelRise,
			gunwaleY:   depth + sheer,
			halfBeam:   halfB * bFrac,
			bilgeFull:  0.42,
			tumblehome: 0.10, // stealth inward-sloped upper hull
		}
	}

	shipLoftHull(steelB, metalB, metalB, 24, 6, sectionAt, 0.14*S, 0.16*S, 0.06*S, false, true, false)

	// Accent waterline stripe along hull sides
	for side := -1.0; side <= 1.0; side += 2.0 {
		for i := 0; i < 12; i++ {
			u0, u1 := float64(i)/12.0, float64(i+1)/12.0
			s0, s1 := sectionAt(u0), sectionAt(u1)
			accentB.AddCylinder(
				shipVec3(side*s0.halfBeam*0.96, s0.gunwaleY-0.18*S, s0.z),
				shipVec3(side*s1.halfBeam*0.96, s1.gunwaleY-0.18*S, s1.z),
				0.045*S, 0.045*S, 6, false,
			)
		}
	}

	// Angled stealth bridge superstructure
	deckY := depth - 0.08*S
	brZ := -L * 0.04
	brW := beam * 0.66
	brL := L * 0.34
	brH := 1.65 * S
	steelB.AddBox(0, deckY+brH*0.5, brZ, brW, brH, brL)
	// Raked forward visor & angled armored bridge windows
	steelB.AddRotatedBox(0, deckY+brH*0.52, brZ+brL*0.54, brW*0.92, brH*0.95, 0.95*S, -0.32, 0, 0)
	glassB.AddRotatedBox(0, deckY+brH*0.66, brZ+brL*0.54+0.45*S, brW*0.76, brH*0.34, 0.10*S, -0.32, 0, 0)
	for side := -1.0; side <= 1.0; side += 2.0 {
		glassB.AddBox(side*(brW*0.5+0.02*S), deckY+brH*0.68, brZ+brL*0.14, 0.06*S, brH*0.30, brL*0.56)
	}
	// Upper command deck tier
	steelB.AddBox(0, deckY+brH+0.35*S, brZ-0.35*S, brW*0.72, 0.70*S, brL*0.58)

	// Tapered radar mast, crossbar scanner, comms whips & navigation beacon
	mastBase := shipVec3(0, deckY+brH+0.68*S, brZ-0.45*S)
	mastTop := shipVec3(0, deckY+brH+3.35*S, brZ-0.85*S)
	metalB.AddCylinder(mastBase, mastTop, 0.18*S, 0.07*S, 8, true)
	// Radar scanner bar (deterministic slight rotation)
	radarYaw := (rng.Float64() - 0.5) * 0.6
	accentB.AddRotatedBox(float64(mastTop.X), float64(mastTop.Y)-0.32*S, float64(mastTop.Z), 1.65*S, 0.14*S, 0.22*S, 0, radarYaw, 0)
	lanternB.AddCylinder(
		shipVec3(float64(mastTop.X), float64(mastTop.Y), float64(mastTop.Z)),
		shipVec3(float64(mastTop.X), float64(mastTop.Y)+0.22*S, float64(mastTop.Z)),
		0.09*S, 0.09*S, 8, true,
	)
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddCylinder(
			shipVec3(side*0.42*S, deckY+brH+0.72*S, brZ-0.9*S),
			shipVec3(side*0.58*S, deckY+brH+2.65*S, brZ-1.2*S),
			0.025*S, 0.012*S, 5, true,
		)
	}

	// Fore deck gun turret (armored cupola + twin barrel)
	turZ := L * 0.27
	turSec := sectionAt(0.77)
	turY := turSec.gunwaleY - 0.10*S
	metalB.AddCylinder(shipVec3(0, turY, turZ), shipVec3(0, turY+0.28*S, turZ), 0.62*S, 0.56*S, 10, true)
	steelB.AddBox(0, turY+0.56*S, turZ-0.06*S, 0.96*S, 0.58*S, 1.05*S)
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddCylinder(
			shipVec3(side*0.16*S, turY+0.62*S, turZ+0.42*S),
			shipVec3(side*0.16*S, turY+0.78*S, turZ+2.15*S),
			0.065*S, 0.048*S, 8, true,
		)
	}

	// Twin stern exhaust / waterjet vents
	for side := -1.0; side <= 1.0; side += 2.0 {
		metalB.AddCylinder(
			shipVec3(side*halfB*0.44, depth*0.48, -L*0.48),
			shipVec3(side*halfB*0.44, depth*0.48, -L*0.53),
			0.28*S, 0.24*S, 10, true,
		)
		accentB.AddBox(side*halfB*0.44, depth+0.22*S, -L*0.42, 0.42*S, 0.36*S, 0.72*S)
	}

	return beam, draft
}

// 6. ROWBOAT: classic wooden dinghy / skiff with planked hull, thwart benches & resting wooden oars
func shipBuildRowboat(pb *shipPartBuilders, spec shipResolvedSpec, rng *rand.Rand) (beam, draft float64) {
	L := spec.length
	S := L / 4.2
	beam = 1.48 * S
	halfB := beam * 0.5
	depth := 0.62 * S
	draft = 0.22 * S

	hullB := &pb.slots[shipMatHullWood]
	deckB := &pb.slots[shipMatDeckWood]
	trimB := &pb.slots[shipMatTrimWood]
	metalB := &pb.slots[shipMatMetal]

	sectionAt := func(u float64) shipHullSection {
		z := (u - 0.5) * L
		// Narrow transom stern, full midship, pointed bow
		var bFrac float64
		if u < 0.45 {
			t := u / 0.45
			bFrac = shipLerp(0.56, 1.0, shipSmoothstep(t))
		} else {
			t := (u - 0.45) / 0.55
			bFrac = math.Pow(1.0-t*t, 0.72)
			if bFrac < 0.025 {
				bFrac = 0.025
			}
		}
		sheer := 0.16*S*math.Pow(math.Abs(u-0.48)*2.0, 2.0) + 0.06*S*u
		keelRise := 0.14 * S * math.Pow(shipClamp((u-0.75)/0.25, 0, 1), 2.0)
		return shipHullSection{
			z:         z,
			keelY:     keelRise,
			gunwaleY:  depth + sheer,
			halfBeam:  halfB * bFrac,
			bilgeFull: 0.56,
		}
	}

	shipLoftHull(hullB, deckB, nil, 18, 6, sectionAt, 0.055*S, 0.22*S, 0.0, true, true, true)

	// External keel strip & floorboards
	trimB.AddBox(0, 0.03*S, -0.05*S, 0.07*S, 0.08*S, L*0.80)
	for k := -1; k <= 1; k++ {
		deckB.AddBox(float64(k)*0.22*S, 0.14*S, -0.08*S, 0.16*S, 0.035*S, L*0.64)
	}

	// 3 Wooden thwart benches (stern, midship, bow)
	for _, u := range []float64{0.12, 0.48, 0.80} {
		sec := sectionAt(u)
		by := sec.gunwaleY - 0.18*S
		bw := sec.halfBeam * 1.82
		deckB.AddBox(0, by, sec.z, bw, 0.05*S, 0.30*S)
	}

	// Brass/iron oarlocks amidships
	midSec := sectionAt(0.52)
	for side := -1.0; side <= 1.0; side += 2.0 {
		ox := side * midSec.halfBeam * 0.96
		oy := midSec.gunwaleY + 0.05*S
		metalB.AddCylinder(shipVec3(ox, oy-0.06*S, midSec.z), shipVec3(ox, oy+0.06*S, midSec.z), 0.02*S, 0.02*S, 6, true)
		metalB.AddBox(ox, oy+0.07*S, midSec.z, 0.025*S, 0.05*S, 0.08*S)
	}

	// Pair of resting wooden oars angled slightly across the thwarts
	jitter := (rng.Float64() - 0.5) * 0.05 * S
	for side := -1.0; side <= 1.0; side += 2.0 {
		pHandle := shipVec3(side*0.24*S+jitter, depth-0.08*S, L*0.28)
		pBlade := shipVec3(side*0.36*S-jitter, depth-0.10*S, -L*0.36)
		trimB.AddCylinder(pHandle, pBlade, 0.022*S, 0.020*S, 8, true)
		// Flat oar blade at stern end
		deckB.AddRotatedBox(float64(pBlade.X), float64(pBlade.Y), float64(pBlade.Z)-0.22*S, 0.13*S, 0.025*S, 0.56*S, 0, side*0.06, 0)
	}

	return beam, draft
}

// ---------------------------------------------------------------------------
// Public entry point: BuildShip
// ---------------------------------------------------------------------------

// BuildShip generates a procedural 3D naval vessel (galleon, longship, fishing-boat,
// cargo-barge, patrol-gunboat, or rowboat) as a clean, textured-ready PBR Scene with
// outward unit normals, UVs, and tangents.
func BuildShip(spec ShipSpec) (*sceneclothedit1.Scene, ShipStats, error) {
	norm, err := shipResolveSpec(spec)
	if err != nil {
		return nil, ShipStats{}, err
	}

	rng := rand.New(rand.NewSource(norm.seed))

	var pb shipPartBuilders
	var beam, draft float64

	switch norm.shipType {
	case ShipTypeGalleon:
		beam, draft = shipBuildGalleon(&pb, norm, rng)
	case ShipTypeLongship:
		beam, draft = shipBuildLongship(&pb, norm, rng)
	case ShipTypeFishingBoat:
		beam, draft = shipBuildFishingBoat(&pb, norm, rng)
	case ShipTypeCargoBarge:
		beam, draft = shipBuildCargoBarge(&pb, norm, rng)
	case ShipTypePatrolGunboat:
		beam, draft = shipBuildPatrolGunboat(&pb, norm, rng)
	case ShipTypeRowboat:
		beam, draft = shipBuildRowboat(&pb, norm, rng)
	}

	// Align vertically: either waterline at Y=0 or keel bottom at Y=0.
	keelY := pb.MinY()
	if norm.waterline {
		pb.TranslateY(-(keelY + draft))
	} else {
		pb.TranslateY(-keelY)
	}

	// Construct PBR materials from resolved palette.
	pal := norm.palDef
	hullWoodCol := shipHexRGBA(pal.hullWoodHex, 1.0)
	deckWoodCol := shipHexRGBA(pal.deckWoodHex, 1.0)
	trimWoodCol := shipHexRGBA(pal.trimWoodHex, 1.0)
	hullSteelCol := shipHexRGBA(pal.hullSteelHex, 1.0)
	sailCanvasCol := shipHexRGBA(pal.sailCanvasHex, 1.0)
	sailStripeCol := shipHexRGBA(pal.sailStripeHex, 1.0)
	metalCol := shipHexRGBA(pal.metalHex, 1.0)
	accentCol := shipHexRGBA(pal.accentHex, 1.0)
	glassCol := shipHexRGBA(pal.glassHex, 0.42)
	lanternCol := shipHexRGBA(pal.lanternHex, 1.0)

	type shipMatDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	matDefs := [shipMatCount]shipMatDef{
		shipMatHullWood: {
			id: 1, name: "hull_wood",
			mat: scenemodel.Material{
				Name:      "hull_wood",
				BaseColor: hullWoodCol,
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		shipMatDeckWood: {
			id: 2, name: "deck_wood",
			mat: scenemodel.Material{
				Name:      "deck_wood",
				BaseColor: deckWoodCol,
				Roughness: 0.84,
				Metallic:  0.0,
			},
		},
		shipMatTrimWood: {
			id: 3, name: "trim_wood",
			mat: scenemodel.Material{
				Name:      "trim_wood",
				BaseColor: trimWoodCol,
				Roughness: 0.80,
				Metallic:  0.0,
			},
		},
		shipMatHullSteel: {
			id: 4, name: "hull_steel",
			mat: scenemodel.Material{
				Name:      "hull_steel",
				BaseColor: hullSteelCol,
				Roughness: pal.steelRoughness,
				Metallic:  pal.steelMetallic,
			},
		},
		shipMatSailCanvas: {
			id: 5, name: "sail_canvas",
			mat: scenemodel.Material{
				Name:        "sail_canvas",
				BaseColor:   sailCanvasCol,
				Roughness:   0.90,
				Metallic:    0.0,
				DoubleSided: true,
			},
		},
		shipMatSailStripe: {
			id: 6, name: "sail_stripe",
			mat: scenemodel.Material{
				Name:        "sail_stripe",
				BaseColor:   sailStripeCol,
				Roughness:   0.88,
				Metallic:    0.0,
				DoubleSided: true,
			},
		},
		shipMatMetal: {
			id: 7, name: "metal_fitting",
			mat: scenemodel.Material{
				Name:      "metal_fitting",
				BaseColor: metalCol,
				Roughness: pal.metalRoughness,
				Metallic:  pal.metalMetallic,
			},
		},
		shipMatAccent: {
			id: 8, name: "accent_paint",
			mat: scenemodel.Material{
				Name:      "accent_paint",
				BaseColor: accentCol,
				Roughness: 0.56,
				Metallic:  0.08,
			},
		},
		shipMatGlass: {
			id: 9, name: "glass",
			mat: scenemodel.Material{
				Name:        "glass",
				BaseColor:   glassCol,
				Roughness:   0.10,
				Metallic:    0.12,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		shipMatLantern: {
			id: 10, name: "lantern_glow",
			mat: scenemodel.Material{
				Name:      "lantern_glow",
				BaseColor: lanternCol,
				Roughness: 0.16,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: lanternCol.X * pal.lanternStrength,
					Y: lanternCol.Y * pal.lanternStrength,
					Z: lanternCol.Z * pal.lanternStrength,
				},
			},
		},
	}

	layerRoot := scene3d.NewNode("main")
	nodeName := "ship_" + strings.ReplaceAll(norm.shipType, "-", "_")
	shipNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(shipNode); err != nil {
		return nil, ShipStats{}, err
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		nextMeshID  = uint32(1)
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for sIdx := range pb.slots {
		sl := &pb.slots[sIdx]
		if len(sl.Pos) == 0 || len(sl.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.Pos,
			Normals:   sl.Nrm,
			UVs:       sl.Uv,
			Indices:   authorwinding.FaceOutward(sl.Pos, sl.Nrm, sl.Idx),
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ShipStats{}, fmt.Errorf("scene: ship %s %s tangents: %w", norm.shipType, matDefs[sIdx].name, err)
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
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
		md := matDefs[sIdx]
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextMeshID,
			MaterialID: md.id,
			Material:   md.mat,
		})
		matNames[md.id] = md.name
		usedMats = append(usedMats, md.name)
		if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextMeshID++
	}

	if len(parts) == 0 {
		return nil, ShipStats{}, fmt.Errorf("scene: ship type %q produced no geometry", norm.shipType)
	}

	drawable := &scenemodel.Drawable{
		Node:   shipNode,
		Object: nodeName,
		Parts:  parts,
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layerRoot},
		Objects:   map[string]*scene3d.Node{nodeName: shipNode},
		Drawables: []*scenemodel.Drawable{drawable},
		Meshes:    int(nextMeshID - 1),
		Materials: len(usedMats),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := ShipStats{
		Type:        norm.shipType,
		Length:      norm.length,
		Beam:        beam,
		Draft:       draft,
		Sails:       norm.sails,
		Palette:     norm.palette,
		Waterline:   norm.waterline,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Nodes:       []string{nodeName},
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return sc, stats, nil
}

func shipHexRGBA(hex string, alpha float32) math3d.Vec4 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
	}
	var r, g, b uint8
	_, _ = fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
	return math3d.Vec4{
		X: float32(r) / 255.0,
		Y: float32(g) / 255.0,
		Z: float32(b) / 255.0,
		W: alpha,
	}
}

// ---------------------------------------------------------------------------
// Companion NSGo Game v4 Scene (.scene.yaml) with open-sea lighting & hero framing
// ---------------------------------------------------------------------------

// BuildShipSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with open-sea lighting and hero + profile cameras.
func BuildShipSceneYAML(glbRef string, stats ShipStats) ([]byte, error) {
	length := stats.Length
	if length <= 0 {
		length = DefaultShipLength(stats.Type)
	}
	minY := stats.Bounds.Min[1]
	maxY := stats.Bounds.Max[1]
	if maxY <= minY {
		maxY = length * 0.45
	}
	midY := (minY + maxY) * 0.5
	span := math.Max(length, maxY-minY)

	// Hero 3/4 bow-starboard camera
	heroX := span * 0.88
	heroY := midY + span*0.24
	heroZ := span * 0.72
	heroPitch, heroYaw := LookAtEuler(heroX, heroY, heroZ, 0, midY, 0)

	// Broadside profile camera
	sideX := span * 1.15
	sideY := midY + span*0.12
	sideZ := 0.0
	sidePitch, sideYaw := LookAtEuler(sideX, sideY, sideZ, 0, midY, 0)

	fov := float32(45)
	near := float32(0.15)
	far := float32(math.Max(400, span*25))

	title := strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Ship"
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "hero_cam",
						Name: "Hero Camera",
						X:    RoundF32Signed(heroX),
						Y:    RoundF32Signed(heroY),
						PosZ: RoundF32Signed(heroZ),
						RotX: RoundF32Signed(heroPitch),
						RotY: RoundF32Signed(heroYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "broadside_cam",
						Name: "Broadside Camera",
						X:    RoundF32Signed(sideX),
						Y:    RoundF32Signed(sideY),
						PosZ: RoundF32Signed(sideZ),
						RotX: RoundF32Signed(sidePitch),
						RotY: RoundF32Signed(sideYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:     "ship",
						Name:   title,
						Groups: []string{"ship", stats.Type},
						Model:  glbRef,
					},
				},
			},
		},
	}

	moodPreset := "sunset"
	moodOpts := scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.25}
	if stats.Palette == ShipPaletteNaval || stats.Palette == ShipPaletteNordic {
		moodPreset = "snow"
		moodOpts = scenelighting.MoodOptions{Intensity: 1.0, Fog: 0.22}
	}
	if _, err := scenelighting.ApplyMood(doc, moodPreset, moodOpts); err != nil {
		return nil, fmt.Errorf("scene: apply ship mood %q: %w", moodPreset, err)
	}
	// Calibrate sky backdrop for open-sea horizon
	if doc.Environment != nil && doc.Environment.Sky != nil {
		switch stats.Palette {
		case ShipPalettePirate:
			doc.Environment.Sky.Zenith = "#1c2d4a"
			doc.Environment.Sky.Horizon = "#d88a56"
			doc.Environment.Sky.Ground = "#0e2236"
		case ShipPaletteNordic:
			doc.Environment.Sky.Zenith = "#3a556e"
			doc.Environment.Sky.Horizon = "#b8cad6"
			doc.Environment.Sky.Ground = "#162b3b"
		default:
			doc.Environment.Sky.Zenith = "#1b5694"
			doc.Environment.Sky.Horizon = "#9ed2ee"
			doc.Environment.Sky.Ground = "#0d3a61"
		}
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate ship scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode ship scene: %w", err)
	}
	return encoded, nil
}
