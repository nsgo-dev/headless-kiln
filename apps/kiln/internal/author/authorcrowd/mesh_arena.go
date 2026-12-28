package authorcrowd

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshArenaStyle selects the combat arena architecture for BuildMeshArena.
type MeshArenaStyle string

const (
	// MeshArenaColosseum is a Roman oval gladiator amphitheater with sandy floor, stepped bleachers, arched colonnade, and entry gates.
	MeshArenaColosseum MeshArenaStyle = "colosseum"
	// MeshArenaBossRing is a Souls-like ruined circular stone boss arena with broken perimeter pillars, stepped retaining wall, and grand archway.
	MeshArenaBossRing MeshArenaStyle = "bossring"
	// MeshArenaTournament is a medieval jousting tiltyard with wooden spectator stands, central tilt barrier, and royal canopy awnings.
	MeshArenaTournament MeshArenaStyle = "tournament"
	// MeshArenaPit is a sunken octagonal underground fighting pit with high stepped stone walls, iron grate overlook galleries, and entry tunnels.
	MeshArenaPit MeshArenaStyle = "pit"
	// MeshArenaSciFi is a futuristic battle stadium with sloped alloy grandstands, glowing neon perimeter floor ring, and floodlight pylons.
	MeshArenaSciFi MeshArenaStyle = "scifi"
)

const (
	marnDefaultStyle  = MeshArenaColosseum
	marnDefaultRadius = 10.0
	marnDefaultTiers  = 5
	marnDefaultGates  = 2
	marnMinTiers      = 2
	marnMaxTiers      = 10
	marnMinGates      = 1
	marnMaxGates      = 4
	marnAreaEps       = 1e-10
	marnNormalEps     = 1e-12
)

// MeshArenaOptions configures BuildMeshArena and WriteMeshArenaGLB.
type MeshArenaOptions struct {
	// Style selects the arena preset (default "colosseum").
	Style MeshArenaStyle
	// Radius is the inner combat floor radius in metres (> 0, default 10.0).
	Radius float64
	// Tiers is the number of stepped spectator seating rows (2..10, default 5).
	Tiers int
	// Gates is the number of arena entry archways around the perimeter (1..4, default 2).
	Gates int
	// Glow enables emissive lighting on neon rings, floodlights, or accent fixtures (nil uses style default: true for scifi, false otherwise).
	Glow *bool
	// FloorColor overrides the sRGB #RRGGBB combat floor material colour when non-empty.
	FloorColor string
	// WallColor overrides the sRGB #RRGGBB bleachers/wall material colour when non-empty.
	WallColor string
	// AccentColor overrides the sRGB #RRGGBB trim/canopy/grate/glow material colour when non-empty.
	AccentColor string
	// Seed controls deterministic pillar breakage for bossring and subtle variation.
	Seed int64
}

// DefaultMeshArenaOptions returns the default procedural combat arena generator options.
func DefaultMeshArenaOptions() MeshArenaOptions {
	return MeshArenaOptions{
		Style:  marnDefaultStyle,
		Radius: marnDefaultRadius,
		Tiers:  marnDefaultTiers,
		Gates:  marnDefaultGates,
		Seed:   0,
	}
}

// MeshArenaStyleNames returns the supported style names in canonical order.
func MeshArenaStyleNames() []string {
	return []string{
		string(MeshArenaColosseum),
		string(MeshArenaBossRing),
		string(MeshArenaTournament),
		string(MeshArenaPit),
		string(MeshArenaSciFi),
	}
}

// MeshArenaReport summarizes a BuildMeshArena or WriteMeshArenaGLB run.
type MeshArenaReport struct {
	Output      string  `json:"output,omitempty"`
	Style       string  `json:"style"`
	Radius      float64 `json:"radius"`
	Tiers       int     `json:"tiers"`
	Gates       int     `json:"gates"`
	Glow        bool    `json:"glow"`
	Seed        int64   `json:"seed"`
	FloorColor  string  `json:"floorColor"`
	WallColor   string  `json:"wallColor"`
	AccentColor string  `json:"accentColor"`
	Materials   int     `json:"materials"`
	Vertices    int     `json:"vertices"`
	Triangles   int     `json:"triangles"`
	MinY        float64 `json:"minY"`
	MaxY        float64 `json:"maxY"`
}

type marnStylePalette struct {
	floorHex    string
	wallHex     string
	accentHex   string
	floorRough  float32
	floorMetal  float32
	wallRough   float32
	wallMetal   float32
	accentRough float32
	accentMetal float32
	defaultGlow bool
}

func marnPaletteForStyle(style MeshArenaStyle) (marnStylePalette, bool) {
	switch style {
	case MeshArenaColosseum:
		return marnStylePalette{
			floorHex: "#D6BE96", wallHex: "#C8BBA4", accentHex: "#8C3B2B",
			floorRough: 0.92, floorMetal: 0.0,
			wallRough: 0.86, wallMetal: 0.0,
			accentRough: 0.58, accentMetal: 0.35,
			defaultGlow: false,
		}, true
	case MeshArenaBossRing:
		return marnStylePalette{
			floorHex: "#5A5854", wallHex: "#6F6C66", accentHex: "#9A855C",
			floorRough: 0.90, floorMetal: 0.0,
			wallRough: 0.93, wallMetal: 0.0,
			accentRough: 0.62, accentMetal: 0.42,
			defaultGlow: false,
		}, true
	case MeshArenaTournament:
		return marnStylePalette{
			floorHex: "#B89B6A", wallHex: "#7A5536", accentHex: "#A8242C",
			floorRough: 0.94, floorMetal: 0.0,
			wallRough: 0.84, wallMetal: 0.0,
			accentRough: 0.78, accentMetal: 0.05,
			defaultGlow: false,
		}, true
	case MeshArenaPit:
		return marnStylePalette{
			floorHex: "#4D4842", wallHex: "#5E5B57", accentHex: "#3E4246",
			floorRough: 0.92, floorMetal: 0.0,
			wallRough: 0.91, wallMetal: 0.0,
			accentRough: 0.48, accentMetal: 0.82,
			defaultGlow: false,
		}, true
	case MeshArenaSciFi:
		return marnStylePalette{
			floorHex: "#2B3038", wallHex: "#4A525E", accentHex: "#00E5FF",
			floorRough: 0.42, floorMetal: 0.72,
			wallRough: 0.38, wallMetal: 0.78,
			accentRough: 0.22, accentMetal: 0.25,
			defaultGlow: true,
		}, true
	default:
		return marnStylePalette{}, false
	}
}

type marnNormalizedOpts struct {
	style     MeshArenaStyle
	radius    float64
	tiers     int
	gates     int
	glow      bool
	seed      int64
	floorHex  string
	wallHex   string
	accentHex string
	floorLin  [3]float32
	wallLin   [3]float32
	accentLin [3]float32
	palette   marnStylePalette
}

func marnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func marnParseHexColor(input, fallback, fieldName string) (string, [3]float32, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		raw = fallback
	}
	hexStr := strings.TrimPrefix(raw, "#")
	if len(hexStr) != 6 {
		return "", [3]float32{}, fmt.Errorf("gen mesh arena: %s %q must be #RRGGBB", fieldName, input)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return "", [3]float32{}, fmt.Errorf("gen mesh arena: invalid hex %s %q", fieldName, input)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	norm := "#" + strings.ToUpper(hexStr)
	return norm, [3]float32{
		float32(SrgbToLinear(r)),
		float32(SrgbToLinear(g)),
		float32(SrgbToLinear(b)),
	}, nil
}

func marnNormalizeOptions(opts MeshArenaOptions) (marnNormalizedOpts, error) {
	style := MeshArenaStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = marnDefaultStyle
	}
	pal, ok := marnPaletteForStyle(style)
	if !ok {
		return marnNormalizedOpts{}, diag.Usagef("-style must be colosseum, bossring, tournament, pit, or scifi, got %q", opts.Style)
	}
	if !marnIsFinite(opts.Radius) || opts.Radius <= 0 {
		return marnNormalizedOpts{}, fmt.Errorf("gen mesh arena: radius must be finite and > 0, got %v", opts.Radius)
	}
	tiers := opts.Tiers
	if tiers < marnMinTiers || tiers > marnMaxTiers {
		return marnNormalizedOpts{}, fmt.Errorf("gen mesh arena: tiers must be in [%d, %d], got %d", marnMinTiers, marnMaxTiers, opts.Tiers)
	}
	gates := opts.Gates
	if gates < marnMinGates || gates > marnMaxGates {
		return marnNormalizedOpts{}, fmt.Errorf("gen mesh arena: gates must be in [%d, %d], got %d", marnMinGates, marnMaxGates, opts.Gates)
	}
	glow := pal.defaultGlow
	if opts.Glow != nil {
		glow = *opts.Glow
	}
	floorHex, floorLin, err := marnParseHexColor(opts.FloorColor, pal.floorHex, "floor-color")
	if err != nil {
		return marnNormalizedOpts{}, err
	}
	wallHex, wallLin, err := marnParseHexColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return marnNormalizedOpts{}, err
	}
	accentHex, accentLin, err := marnParseHexColor(opts.AccentColor, pal.accentHex, "accent-color")
	if err != nil {
		return marnNormalizedOpts{}, err
	}
	return marnNormalizedOpts{
		style:     style,
		radius:    opts.Radius,
		tiers:     tiers,
		gates:     gates,
		glow:      glow,
		seed:      opts.Seed,
		floorHex:  floorHex,
		wallHex:   wallHex,
		accentHex: accentHex,
		floorLin:  floorLin,
		wallLin:   wallLin,
		accentLin: accentLin,
		palette:   pal,
	}, nil
}

type marnVec3 struct {
	x, y, z float64
}

func marnAdd(a, b marnVec3) marnVec3 { return marnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func marnSub(a, b marnVec3) marnVec3 { return marnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func marnScale(a marnVec3, s float64) marnVec3 { return marnVec3{a.x * s, a.y * s, a.z * s} }

func marnCross(a, b marnVec3) marnVec3 {
	return marnVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func marnNorm(a marnVec3) (marnVec3, float64) {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < marnNormalEps {
		return marnVec3{}, 0
	}
	return marnVec3{a.x / l, a.y / l, a.z / l}, l
}

type marnPartBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (b *marnPartBuilder) AddTri(p0, p1, p2 marnVec3, uv0, uv1, uv2 [2]float64) {
	e1 := marnSub(p1, p0)
	e2 := marnSub(p2, p0)
	n, area := marnNorm(marnCross(e1, e2))
	if area < marnAreaEps {
		return
	}
	base := uint32(len(b.positions))
	fn := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
	)
	b.normals = append(b.normals, fn, fn, fn)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2)
}

func (b *marnPartBuilder) AddQuad(p0, p1, p2, p3 marnVec3, uv0, uv1, uv2, uv3 [2]float64) {
	e1 := marnSub(p1, p0)
	e2 := marnSub(p2, p0)
	n, area := marnNorm(marnCross(e1, e2))
	if area < marnAreaEps {
		e1 = marnSub(p2, p0)
		e2 = marnSub(p3, p0)
		n, area = marnNorm(marnCross(e1, e2))
		if area < marnAreaEps {
			return
		}
	}
	base := uint32(len(b.positions))
	fn := math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
	b.positions = append(b.positions,
		math3d.Vec3{X: float32(p0.x), Y: float32(p0.y), Z: float32(p0.z)},
		math3d.Vec3{X: float32(p1.x), Y: float32(p1.y), Z: float32(p1.z)},
		math3d.Vec3{X: float32(p2.x), Y: float32(p2.y), Z: float32(p2.z)},
		math3d.Vec3{X: float32(p3.x), Y: float32(p3.y), Z: float32(p3.z)},
	)
	b.normals = append(b.normals, fn, fn, fn, fn)
	b.uvs = append(b.uvs,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
		math3d.Vec2{X: float32(uv3[0]), Y: float32(uv3[1])},
	)
	b.indices = append(b.indices, base, base+1, base+2, base, base+2, base+3)
}

func (b *marnPartBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	p000 := marnVec3{x0, y0, z0}
	p100 := marnVec3{x1, y0, z0}
	p110 := marnVec3{x1, y1, z0}
	p010 := marnVec3{x0, y1, z0}
	p001 := marnVec3{x0, y0, z1}
	p101 := marnVec3{x1, y0, z1}
	p111 := marnVec3{x1, y1, z1}
	p011 := marnVec3{x0, y1, z1}

	// +Z front
	b.AddQuad(p001, p101, p111, p011, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// -Z back
	b.AddQuad(p100, p000, p010, p110, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// +X right
	b.AddQuad(p101, p100, p110, p111, [2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// -X left
	b.AddQuad(p000, p001, p011, p010, [2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// +Y top
	b.AddQuad(p011, p111, p110, p010, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
	// -Y bottom
	b.AddQuad(p000, p100, p101, p001, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
}

// addOrientedBox builds a closed box centered at c with orthonormal right-handed axes (rx, ry, rz)
// and half-extents (hx, hy, hz).
func (b *marnPartBuilder) AddOrientedBox(c, rx, ry, rz marnVec3, hx, hy, hz float64) {
	if hx < 1e-6 || hy < 1e-6 || hz < 1e-6 {
		return
	}
	vx := marnScale(rx, hx)
	vy := marnScale(ry, hy)
	vz := marnScale(rz, hz)

	pt := func(sx, sy, sz float64) marnVec3 {
		return marnAdd(c, marnAdd(marnScale(vx, sx), marnAdd(marnScale(vy, sy), marnScale(vz, sz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	dx, dy, dz := 2*hx, 2*hy, 2*hz
	b.AddQuad(p001, p101, p111, p011, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	b.AddQuad(p100, p000, p010, p110, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	b.AddQuad(p101, p100, p110, p111, [2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	b.AddQuad(p000, p001, p011, p010, [2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	b.AddQuad(p011, p111, p110, p010, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
	b.AddQuad(p000, p100, p101, p001, [2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
}

// addOvalCylinder builds a closed vertical prism/cylinder (with optional elliptical X/Z scaling)
// from y0 to y1 with radii rBot and rTop.
func (b *marnPartBuilder) addOvalCylinder(cx, cz, y0, y1, rBot, rTop, scaleX, scaleZ float64, segs int, angleOffset float64) {
	if segs < 3 || y1-y0 < 1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dy := y1 - y0
	botCenter := marnVec3{cx, y0, cz}
	topCenter := marnVec3{cx, y1, cz}

	for i := 0; i < segs; i++ {
		a0 := angleOffset + 2*math.Pi*float64(i)/float64(segs)
		a1 := angleOffset + 2*math.Pi*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := marnVec3{cx + rBot*c0*scaleX, y0, cz + rBot*s0*scaleZ}
		b1 := marnVec3{cx + rBot*c1*scaleX, y0, cz + rBot*s1*scaleZ}
		t0 := marnVec3{cx + rTop*c0*scaleX, y1, cz + rTop*s0*scaleZ}
		t1 := marnVec3{cx + rTop*c1*scaleX, y1, cz + rTop*s1*scaleZ}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		// Outer side wall (a increases +X -> +Z, so (b0, t0, t1, b1) faces outward).
		if rBot > 1e-6 && rTop > 1e-6 {
			b.AddQuad(b0, t0, t1, b1,
				[2]float64{u0, 0}, [2]float64{u0, dy}, [2]float64{u1, dy}, [2]float64{u1, 0})
		} else if rBot > 1e-6 {
			b.AddTri(b0, topCenter, b1, [2]float64{u0, 0}, [2]float64{0.5, dy}, [2]float64{u1, 0})
		}

		// Top cap (+Y normal: (topCenter, t1, t0)).
		if rTop > 1e-6 {
			b.AddTri(topCenter, t1, t0,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1},
				[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0})
		}
		// Bottom cap (-Y normal: (botCenter, b0, b1)).
		if rBot > 1e-6 {
			b.AddTri(botCenter, b0, b1,
				[2]float64{0.5, 0.5},
				[2]float64{0.5 + 0.5*c0, 0.5 + 0.5*s0},
				[2]float64{0.5 + 0.5*c1, 0.5 + 0.5*s1})
		}
	}
}

// addAnnularSector builds a closed annular ring or arc sector from y0 to y1, rIn to rOut,
// spanning angles [a0, a1] with elliptical scaling (scaleX, scaleZ).
func (b *marnPartBuilder) addAnnularSector(cx, cz, y0, y1, rIn, rOut, a0, a1, scaleX, scaleZ float64, segs int) {
	span := a1 - a0
	if segs < 1 || span < 1e-6 || y1-y0 < 1e-6 || rOut-rIn < 1e-6 {
		return
	}
	fullRing := span >= 2*math.Pi-1e-5
	dy := y1 - y0
	dr := rOut - rIn

	pt := func(r, a, y float64) marnVec3 {
		return marnVec3{cx + r*math.Cos(a)*scaleX, y, cz + r*math.Sin(a)*scaleZ}
	}

	for i := 0; i < segs; i++ {
		ang0 := a0 + span*float64(i)/float64(segs)
		ang1 := a0 + span*float64(i+1)/float64(segs)

		ib0, ib1 := pt(rIn, ang0, y0), pt(rIn, ang1, y0)
		it0, it1 := pt(rIn, ang0, y1), pt(rIn, ang1, y1)
		ob0, ob1 := pt(rOut, ang0, y0), pt(rOut, ang1, y0)
		ot0, ot1 := pt(rOut, ang0, y1), pt(rOut, ang1, y1)

		u0 := float64(i)
		u1 := float64(i + 1)

		// Top (+Y)
		b.AddQuad(it0, it1, ot1, ot0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, dr}, [2]float64{u0, dr})
		// Bottom (-Y)
		b.AddQuad(ib0, ob0, ob1, ib1, [2]float64{u0, 0}, [2]float64{u0, dr}, [2]float64{u1, dr}, [2]float64{u1, 0})
		// Outer wall (radially outward)
		b.AddQuad(ob0, ot0, ot1, ob1, [2]float64{u0, 0}, [2]float64{u0, dy}, [2]float64{u1, dy}, [2]float64{u1, 0})
		// Inner wall (radially inward)
		b.AddQuad(ib0, ib1, it1, it0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, dy}, [2]float64{u0, dy})
	}

	if !fullRing {
		// Start cap at a0
		b.AddQuad(pt(rIn, a0, y0), pt(rIn, a0, y1), pt(rOut, a0, y1), pt(rOut, a0, y0),
			[2]float64{0, 0}, [2]float64{0, dy}, [2]float64{dr, dy}, [2]float64{dr, 0})
		// End cap at a1
		b.AddQuad(pt(rIn, a1, y0), pt(rOut, a1, y0), pt(rOut, a1, y1), pt(rIn, a1, y1),
			[2]float64{0, 0}, [2]float64{dr, 0}, [2]float64{dr, dy}, [2]float64{0, dy})
	}
}

// marnFrameFromAngle returns a right-handed basis (tangent, up, radialOut) at ellipse angle a.
func marnFrameFromAngle(a, scaleX, scaleZ float64) (tangent, up, radial marnVec3) {
	// Tangent along increasing angle a: (-sin(a)*scaleX, 0, cos(a)*scaleZ)
	tx := -math.Sin(a) * scaleX
	tz := math.Cos(a) * scaleZ
	t, _ := marnNorm(marnVec3{tx, 0, tz})
	up = marnVec3{0, 1, 0}
	// Right-handed: tangent x up = (+cos*scaleZ, 0, +sin*scaleX) -> points radially outward!
	r, _ := marnNorm(marnCross(t, up))
	return t, up, r
}

// marnAddArchGate constructs an arched entry portal with two piers, a segmented arch crown,
// and an optional accent portcullis/header bar.
func marnAddArchGate(wall, accent *marnPartBuilder, center, tangent, up, radial marnVec3, openW, openH, depth, pierW float64, withPortcullis bool) {
	halfOpen := openW * 0.5
	pierH := openH * 0.65
	archR := halfOpen + pierW*0.5

	// Left and right gate piers grounded at center.y.
	for _, side := range []float64{-1, 1} {
		pc := marnAdd(center, marnAdd(marnScale(tangent, side*(halfOpen+pierW*0.5)), marnScale(up, pierH*0.5)))
		wall.AddOrientedBox(pc, tangent, up, radial, pierW*0.5, pierH*0.5, depth*0.5)

		// Impost cap molding at springline.
		capC := marnAdd(center, marnAdd(marnScale(tangent, side*(halfOpen+pierW*0.5)), marnScale(up, pierH+0.12)))
		accent.AddOrientedBox(capC, tangent, up, radial, pierW*0.62, 0.12, depth*0.56)
	}

	// Segmented voussoir arch crown spanning from angle 0 to Pi.
	const archSegs = 7
	archCenterY := center.y + pierH
	segThickness := pierW * 0.85
	for i := 0; i < archSegs; i++ {
		theta0 := math.Pi * float64(i) / float64(archSegs)
		theta1 := math.Pi * float64(i+1) / float64(archSegs)
		thetaMid := 0.5 * (theta0 + theta1)
		segLen := archR * (theta1 - theta0) * 1.12

		// Local position on arch centerline.
		cx := math.Cos(thetaMid) * archR
		cy := math.Sin(thetaMid) * archR
		// Tangent along arch and radial out of arch in the (tangent, up) plane.
		aRad := marnAdd(marnScale(tangent, math.Cos(thetaMid)), marnScale(up, math.Sin(thetaMid)))
		aTan := marnAdd(marnScale(tangent, -math.Sin(thetaMid)), marnScale(up, math.Cos(thetaMid)))
		// Cross check: aTan x aRad = (-sin, cos) x (cos, sin) -> along -radial; so flip to keep right-handed (aTan, aRad, radial).
		vc := marnAdd(marnVec3{center.x, archCenterY, center.z}, marnAdd(marnScale(tangent, cx), marnScale(up, cy)))
		// Ensure right-handed frame: rx=aRad, ry=aTan, rz=radial (aRad x aTan = +radial? Let's compute rz = cross(rx, ry)).
		rz, _ := marnNorm(marnCross(aRad, aTan))
		wall.AddOrientedBox(vc, aRad, aTan, rz, segThickness*0.5, segLen*0.5, depth*0.52)
	}

	// Top cornice lintel above arch keystone.
	topH := pierH + archR + segThickness*0.55
	lintelW := openW + pierW*2.2
	lintelC := marnAdd(center, marnScale(up, topH+0.18))
	wall.AddOrientedBox(lintelC, tangent, up, radial, lintelW*0.5, 0.18, depth*0.58)
	accentC := marnAdd(center, marnScale(up, topH+0.39))
	accent.AddOrientedBox(accentC, tangent, up, radial, lintelW*0.52, 0.06, depth*0.60)

	// Optional raised portcullis grate bars in the upper gate opening.
	if withPortcullis {
		grateBot := pierH * 0.68
		grateTop := pierH + halfOpen*0.35
		grateH := grateTop - grateBot
		barCount := 5
		for bi := 0; bi < barCount; bi++ {
			t := -0.8 + 1.6*float64(bi)/float64(barCount-1)
			bc := marnAdd(center, marnAdd(marnScale(tangent, t*halfOpen), marnScale(up, grateBot+grateH*0.5)))
			accent.AddOrientedBox(bc, tangent, up, radial, 0.06, grateH*0.5, 0.06)
		}
		// Horizontal crossbar on the raised portcullis.
		hc := marnAdd(center, marnScale(up, grateBot+0.12))
		accent.AddOrientedBox(hc, tangent, up, radial, halfOpen*0.95, 0.07, 0.08)
	}
}

// marnGateIntervals splits [0, 2*Pi) into solid wall arcs between evenly spaced gate openings.
func marnGateIntervals(gates int, gateHalfAngle float64) [][2]float64 {
	step := 2 * math.Pi / float64(gates)
	if gateHalfAngle*2 >= step*0.85 {
		gateHalfAngle = step * 0.38
	}
	intervals := make([][2]float64, 0, gates)
	for g := 0; g < gates; g++ {
		aStart := float64(g)*step + gateHalfAngle
		aEnd := float64(g+1)*step - gateHalfAngle
		if aEnd > aStart+1e-4 {
			intervals = append(intervals, [2]float64{aStart, aEnd})
		}
	}
	return intervals
}

// marnBuildColosseum builds a classic Roman oval gladiator amphitheater.
func marnBuildColosseum(floor, wall, accent *marnPartBuilder, cfg marnNormalizedOpts) {
	const (
		scaleX = 1.15
		scaleZ = 0.92
		floorH = 0.25
		segs   = 48
	)
	r := cfg.radius
	podiumH := math.Max(1.6, r*0.16)
	podiumW := math.Max(0.85, r*0.08)
	tierW := math.Max(0.85, r*0.085)
	tierH := math.Max(0.55, r*0.055)

	// Flat oval sandy combat floor grounded at Y = 0.
	floor.addOvalCylinder(0, 0, 0, floorH, r+podiumW*0.35, r+podiumW*0.35, scaleX, scaleZ, segs, 0)

	// Accent curb ring marking the combat boundary.
	accent.addAnnularSector(0, 0, floorH, floorH+0.08, r-0.35, r, 0, 2*math.Pi, scaleX, scaleZ, segs)

	// Gate opening angular half-width.
	gateW := math.Max(2.6, r*0.24)
	gateHalfAng := math.Min(0.28, (gateW*0.55)/r)
	arcs := marnGateIntervals(cfg.gates, gateHalfAng)
	arcSegs := max(6, segs/cfg.gates)

	// Perimeter podium wall and stepped stone bleachers split around gate corridors.
	for _, arc := range arcs {
		// Podium wall.
		wall.addAnnularSector(0, 0, 0, podiumH, r, r+podiumW, arc[0], arc[1], scaleX, scaleZ, arcSegs)
		// Podium parapet coping trim.
		accent.addAnnularSector(0, 0, podiumH, podiumH+0.14, r-0.06, r+podiumW+0.06, arc[0], arc[1], scaleX, scaleZ, arcSegs)

		// Stepped spectator seating tiers.
		for t := 0; t < cfg.tiers; t++ {
			rIn := r + podiumW + float64(t)*tierW
			rOut := rIn + tierW
			topY := podiumH + float64(t+1)*tierH
			wall.addAnnularSector(0, 0, 0, topY, rIn, rOut, arc[0], arc[1], scaleX, scaleZ, arcSegs)
		}
	}

	// Outer arched colonnade facade wall.
	outerRIn := r + podiumW + float64(cfg.tiers)*tierW
	outerWallW := math.Max(1.0, r*0.09)
	outerROut := outerRIn + outerWallW
	bleacherTopY := podiumH + float64(cfg.tiers)*tierH
	facadeH := bleacherTopY + math.Max(2.2, r*0.22)

	for _, arc := range arcs {
		// Continuous lower outer wall up to bleacher top.
		wall.addAnnularSector(0, 0, 0, bleacherTopY, outerRIn, outerROut, arc[0], arc[1], scaleX, scaleZ, arcSegs)
		// Upper entablature ring above colonnade bays.
		wall.addAnnularSector(0, 0, facadeH-0.65, facadeH, outerRIn-0.08, outerROut+0.12, arc[0], arc[1], scaleX, scaleZ, arcSegs)
		accent.addAnnularSector(0, 0, facadeH, facadeH+0.16, outerRIn-0.12, outerROut+0.18, arc[0], arc[1], scaleX, scaleZ, arcSegs)

		// Colonnade pilasters along the upper arcade.
		span := arc[1] - arc[0]
		bays := max(2, int(math.Round(span*outerRIn/3.2)))
		for bi := 0; bi <= bays; bi++ {
			a := arc[0] + span*float64(bi)/float64(bays)
			tan, up, rad := marnFrameFromAngle(a, scaleX, scaleZ)
			rMid := 0.5 * (outerRIn + outerROut)
			px := rMid * math.Cos(a) * scaleX
			pz := rMid * math.Sin(a) * scaleZ
			colH := (facadeH - 0.65) - bleacherTopY
			pc := marnVec3{px, bleacherTopY + colH*0.5, pz}
			wall.AddOrientedBox(pc, tan, up, rad, 0.32, colH*0.5, outerWallW*0.55)
		}
	}

	// Gladiator entry archways at each gate angle.
	gateH := math.Max(3.0, podiumH+tierH*2.2)
	pierW := math.Max(0.65, gateW*0.22)
	gateDepth := outerROut - r
	for g := 0; g < cfg.gates; g++ {
		a := 2 * math.Pi * float64(g) / float64(cfg.gates)
		tan, up, rad := marnFrameFromAngle(a, scaleX, scaleZ)
		// Inner arena entry arch at r + podiumW*0.5.
		innerR := r + podiumW*0.6
		ic := marnVec3{innerR * math.Cos(a) * scaleX, 0, innerR * math.Sin(a) * scaleZ}
		marnAddArchGate(wall, accent, ic, tan, up, rad, gateW, gateH, podiumW*1.4, pierW, true)

		// Outer facade grand portal at outerRIn + outerWallW*0.5.
		outerR := outerRIn + outerWallW*0.5
		oc := marnVec3{outerR * math.Cos(a) * scaleX, 0, outerR * math.Sin(a) * scaleZ}
		marnAddArchGate(wall, accent, oc, tan, up, rad, gateW*1.08, gateH*1.15, outerWallW*1.3, pierW*1.1, false)

		// Entry corridor floor slab connecting inner and outer portals.
		corridorMidR := r + gateDepth*0.5
		cc := marnVec3{corridorMidR * math.Cos(a) * scaleX, floorH * 0.5, corridorMidR * math.Sin(a) * scaleZ}
		floor.AddOrientedBox(cc, tan, up, rad, gateW*0.6, floorH*0.5, gateDepth*0.52)
	}
}

// marnBuildBossRing builds a Souls-like ruined circular stone boss arena.
func marnBuildBossRing(floor, wall, accent *marnPartBuilder, cfg marnNormalizedOpts, rng *rand.Rand) {
	const (
		floorH = 0.30
		segs   = 40
	)
	r := cfg.radius
	tierW := math.Max(0.85, r*0.085)
	tierH := math.Max(0.45, r*0.048)

	// Wide flat circular stone combat floor grounded at Y = 0.
	floor.addOvalCylinder(0, 0, 0, floorH, r+0.4, r+0.4, 1, 1, segs, 0)

	// Inscribed concentric bronze/rune ring flush on the combat floor.
	accent.addAnnularSector(0, 0, floorH, floorH+0.05, r*0.68, r*0.72, 0, 2*math.Pi, 1, 1, segs)
	accent.addAnnularSector(0, 0, floorH, floorH+0.04, r*0.18, r*0.22, 0, 2*math.Pi, 1, 1, 24)

	// Stepped outer retaining wall broken around entry archways.
	gateW := math.Max(3.0, r*0.28)
	gateHalfAng := math.Min(0.32, (gateW*0.6)/r)
	arcs := marnGateIntervals(cfg.gates, gateHalfAng)
	arcSegs := max(6, segs/cfg.gates)

	for _, arc := range arcs {
		for t := 0; t < cfg.tiers; t++ {
			rIn := r + float64(t)*tierW
			rOut := rIn + tierW
			topY := floorH + float64(t+1)*tierH
			wall.addAnnularSector(0, 0, 0, topY, rIn, rOut, arc[0], arc[1], 1, 1, arcSegs)
		}
		// Top weathered coping parapet.
		outerR := r + float64(cfg.tiers)*tierW
		topY := floorH + float64(cfg.tiers)*tierH
		wall.addAnnularSector(0, 0, topY, topY+0.65, outerR-tierW*0.7, outerR+0.25, arc[0], arc[1], 1, 1, arcSegs)
	}

	// Ring of standing and deterministically broken perimeter pillars.
	pillarCount := max(10, int(math.Round(r*1.4)))
	if pillarCount > 20 {
		pillarCount = 20
	}
	pillarRingR := r + tierW*0.45
	fullPillarH := math.Max(4.2, r*0.42) + float64(cfg.tiers)*tierH*0.35
	pillarR := math.Max(0.38, r*0.038)

	for i := 0; i < pillarCount; i++ {
		a := 2 * math.Pi * float64(i) / float64(pillarCount)
		// Skip pillars that would block a gate opening.
		nearGate := false
		for g := 0; g < cfg.gates; g++ {
			ga := 2 * math.Pi * float64(g) / float64(cfg.gates)
			diff := math.Abs(math.Atan2(math.Sin(a-ga), math.Cos(a-ga)))
			if diff < gateHalfAng*1.15 {
				nearGate = true
				break
			}
		}
		if nearGate {
			continue
		}

		px := pillarRingR * math.Cos(a)
		pz := pillarRingR * math.Sin(a)

		// Deterministic breakage based on seed.
		roll := rng.Float64()
		h := fullPillarH
		broken := false
		if roll < 0.45 {
			broken = true
			h = fullPillarH * (0.28 + 0.48*rng.Float64())
		}

		// Plinth base grounded at Y = 0.
		plinthH := floorH + tierH + 0.35
		wall.AddBox(px-pillarR*1.45, 0, pz-pillarR*1.45, px+pillarR*1.45, plinthH, pz+pillarR*1.45)
		// Column shaft.
		wall.addOvalCylinder(px, pz, plinthH, plinthH+h, pillarR, pillarR*0.92, 1, 1, 10, 0)

		if !broken {
			// Intact capital & abacus.
			capY := plinthH + h
			wall.addOvalCylinder(px, pz, capY, capY+0.28, pillarR*0.92, pillarR*1.32, 1, 1, 10, 0)
			wall.AddBox(px-pillarR*1.4, capY+0.28, pz-pillarR*1.4, px+pillarR*1.4, capY+0.48, pz+pillarR*1.4)
			accent.AddBox(px-pillarR*1.25, capY+0.48, pz-pillarR*1.25, px+pillarR*1.25, capY+0.56, pz+pillarR*1.25)
		} else {
			// Fallen drum fragment resting near the outer rim (grounded at floorH).
			drumR := pillarR * 0.90
			drumLen := math.Min(1.6, (fullPillarH-h)*0.45)
			if drumLen > 0.35 {
				inR := r - pillarR*1.9
				fx := inR * math.Cos(a+0.06)
				fz := inR * math.Sin(a+0.06)
				tan, up, rad := marnFrameFromAngle(a+0.35, 1, 1)
				fc := marnVec3{fx, floorH + drumR*0.85, fz}
				wall.AddOrientedBox(fc, tan, up, rad, drumLen*0.5, drumR*0.85, drumR*0.85)
			}
		}
	}

	// Grand entry archways + flanking brazier pedestals.
	outerR := r + float64(cfg.tiers)*tierW
	for g := 0; g < cfg.gates; g++ {
		a := 2 * math.Pi * float64(g) / float64(cfg.gates)
		tan, up, rad := marnFrameFromAngle(a, 1, 1)
		scale := 1.0
		if g == 0 {
			scale = 1.18 // Primary grand boss-arena entrance.
		}
		gW := gateW * scale
		gH := math.Max(4.2, r*0.40) * scale
		pierW := math.Max(0.85, gW*0.26)
		midR := r + (outerR-r)*0.45
		gc := marnVec3{midR * math.Cos(a), 0, midR * math.Sin(a)}
		marnAddArchGate(wall, accent, gc, tan, up, rad, gW, gH, (outerR-r)*0.85, pierW, false)

		// Approach stone walkway through the retaining wall.
		wc := marnVec3{(r + (outerR-r)*0.5) * math.Cos(a), floorH * 0.5, (r + (outerR-r)*0.5) * math.Sin(a)}
		floor.AddOrientedBox(wc, tan, up, rad, gW*0.65, floorH*0.5, (outerR-r)*0.55)

		// Flanking stone brazier pedestals inside the gate.
		for _, side := range []float64{-1, 1} {
			bc := marnAdd(marnVec3{(r - 0.8) * math.Cos(a), 0, (r - 0.8) * math.Sin(a)}, marnScale(tan, side*(gW*0.55+0.45)))
			wall.addOvalCylinder(bc.x, bc.z, 0, floorH+1.25, 0.42, 0.34, 1, 1, 8, 0)
			accent.addOvalCylinder(bc.x, bc.z, floorH+1.25, floorH+1.58, 0.36, 0.48, 1, 1, 8, 0)
		}
	}
}

// marnBuildTournament builds a medieval jousting tiltyard with wooden stands, tilt barrier, and canopies.
func marnBuildTournament(floor, wall, accent *marnPartBuilder, cfg marnNormalizedOpts) {
	const floorH = 0.20
	r := cfg.radius
	halfL := r * 1.35 // Along X axis (jousting lane)
	halfW := r * 0.72 // Along Z axis

	// Packed earth tiltyard combat floor grounded at Y = 0.
	floor.AddBox(-halfL, 0, -halfW, halfL, floorH, halfW)

	// Central jousting tilt barrier fence along X = [-tiltHalfL, +tiltHalfL], Z = 0.
	tiltHalfL := halfL * 0.62
	tiltH := 1.25
	wall.AddBox(-tiltHalfL, floorH, -0.09, tiltHalfL, floorH+tiltH, 0.09)
	accent.AddBox(-tiltHalfL-0.06, floorH+tiltH, -0.14, tiltHalfL+0.06, floorH+tiltH+0.12, 0.14)
	postCount := max(5, int(math.Round(tiltHalfL*2/2.5))+1)
	for i := 0; i < postCount; i++ {
		px := -tiltHalfL + 2*tiltHalfL*float64(i)/float64(postCount-1)
		wall.AddBox(px-0.12, floorH, -0.14, px+0.12, floorH+tiltH+0.25, 0.14)
	}

	// Perimeter wooden arena railing along the ends (-X and +X), leaving gate openings.
	gateW := math.Max(2.8, halfW*0.38)
	railH := 1.15
	for _, xSign := range []float64{-1, 1} {
		x0 := xSign*halfL - 0.14
		x1 := xSign*halfL + 0.14
		// Left and right segments around the central end gate.
		if halfW > gateW*0.5+0.4 {
			wall.AddBox(x0, floorH, -halfW, x1, floorH+railH, -gateW*0.5)
			wall.AddBox(x0, floorH, gateW*0.5, x1, floorH+railH, halfW)
		}
	}

	// Wooden spectator grandstands along both long sides (+Z and -Z).
	tierD := math.Max(0.80, r*0.08)
	tierH := math.Max(0.52, r*0.052)
	podiumH := floorH + 1.10
	standHalfL := halfL * 0.90
	totalStandD := float64(cfg.tiers) * tierD
	topStandY := podiumH + float64(cfg.tiers)*tierH

	for _, zSign := range []float64{-1, 1} {
		// Front timber barrier wall.
		zFront := zSign * halfW
		if zSign > 0 {
			wall.AddBox(-standHalfL, 0, zFront, standHalfL, podiumH, zFront+0.35)
		} else {
			wall.AddBox(-standHalfL, 0, zFront-0.35, standHalfL, podiumH, zFront)
		}

		// Stepped wooden seating tiers.
		for t := 0; t < cfg.tiers; t++ {
			yTop := podiumH + float64(t+1)*tierH
			d0 := 0.35 + float64(t)*tierD
			d1 := d0 + tierD
			if zSign > 0 {
				wall.AddBox(-standHalfL, 0, zFront+d0, standHalfL, yTop, zFront+d1)
			} else {
				wall.AddBox(-standHalfL, 0, zFront-d1, standHalfL, yTop, zFront-d0)
			}
		}

		// Back timber wall & canopy support columns.
		zBack := zSign * (halfW + 0.35 + totalStandD)
		canopyFrontY := topStandY + 2.45
		canopyBackY := topStandY + 1.65
		if zSign > 0 {
			wall.AddBox(-standHalfL, 0, zBack, standHalfL, canopyBackY, zBack+0.30)
		} else {
			wall.AddBox(-standHalfL, 0, zBack-0.30, standHalfL, canopyBackY, zBack)
		}

		// Support columns along front and back of the royal canopy.
		colCount := max(4, int(math.Round(standHalfL*2/5.0))+1)
		for ci := 0; ci < colCount; ci++ {
			cx := -standHalfL + 0.25 + (2*standHalfL-0.5)*float64(ci)/float64(colCount-1)
			zf := zSign * (halfW + 0.20)
			wall.AddBox(cx-0.12, podiumH, zf-0.12, cx+0.12, canopyFrontY, zf+0.12)
			zb := zSign * (halfW + 0.35 + totalStandD + 0.12)
			wall.AddBox(cx-0.12, topStandY, zb-0.12, cx+0.12, canopyBackY, zb+0.12)
		}

		// Sloped royal canopy awning (oriented box tilted from front high to back low).
		canopyRun := totalStandD + 0.75
		canopyDrop := canopyFrontY - canopyBackY
		canopySlopeLen := math.Sqrt(canopyRun*canopyRun + canopyDrop*canopyDrop)
		// Direction from front toward back in Z.
		dzDir := zSign
		slopeVec, _ := marnNorm(marnVec3{0, -canopyDrop, dzDir * canopyRun})
		rx := marnVec3{1, 0, 0}
		// Right-handed: rx x ry = rz -> choose ry normal to canopy pointing upward.
		ry, _ := marnNorm(marnCross(slopeVec, rx))
		if ry.y < 0 {
			ry = marnScale(ry, -1)
		}
		rz, _ := marnNorm(marnCross(rx, ry))
		midZ := zSign * (halfW + 0.10 + canopyRun*0.5)
		midY := 0.5 * (canopyFrontY + canopyBackY)
		accent.AddOrientedBox(marnVec3{0, midY, midZ}, rx, ry, rz, standHalfL+0.25, 0.09, canopySlopeLen*0.52)

		// Hanging scalloped valance along the front canopy edge.
		zf := zSign * (halfW + 0.12)
		accent.AddBox(-standHalfL-0.25, canopyFrontY-0.45, zf-0.06, standHalfL+0.25, canopyFrontY+0.02, zf+0.06)
	}

	// Entry archways (1..4): first 2 at -X/+X jousting ends, 3rd/4th at corner approaches.
	gatePositions := []struct {
		pos marnVec3
		tan marnVec3
		rad marnVec3
	}{
		{marnVec3{halfL, 0, 0}, marnVec3{0, 0, 1}, marnVec3{1, 0, 0}},
		{marnVec3{-halfL, 0, 0}, marnVec3{0, 0, -1}, marnVec3{-1, 0, 0}},
		{marnVec3{halfL * 0.72, 0, halfW * 0.96}, marnVec3{-1, 0, 0}, marnVec3{0, 0, 1}},
		{marnVec3{-halfL * 0.72, 0, -halfW * 0.96}, marnVec3{1, 0, 0}, marnVec3{0, 0, -1}},
	}
	gateH := math.Max(3.4, r*0.32)
	for g := 0; g < cfg.gates && g < len(gatePositions); g++ {
		gp := gatePositions[g]
		marnAddArchGate(wall, accent, gp.pos, gp.tan, marnVec3{0, 1, 0}, gp.rad, gateW, gateH, 0.95, 0.55, false)
	}
}

// marnBuildPit builds a sunken octagonal underground fighting pit with high stepped walls, iron grate galleries, and entry tunnels.
func marnBuildPit(floor, wall, accent *marnPartBuilder, cfg marnNormalizedOpts) {
	const (
		octSegs = 8
		floorH  = 0.25
	)
	r := cfg.radius
	rotOffset := math.Pi / 8.0 // Flat sides aligned with cardinal axes.

	// Octagonal sunken stone combat floor grounded at Y = 0.
	floor.addOvalCylinder(0, 0, 0, floorH, r+0.5, r+0.5, 1, 1, octSegs, rotOffset)

	// Central iron drainage grate inlay.
	grateR := math.Max(1.2, r*0.16)
	accent.addAnnularSector(0, 0, floorH, floorH+0.05, grateR*0.75, grateR, 0, 2*math.Pi, 1, 1, octSegs)
	for bi := -2; bi <= 2; bi++ {
		off := float64(bi) * grateR * 0.28
		span := math.Sqrt(math.Max(0.01, grateR*grateR-off*off)) * 0.82
		accent.AddBox(-span, floorH, off-0.05, span, floorH+0.05, off+0.05)
	}

	// Steep stepped octagonal stone pit walls.
	tierW := math.Max(0.70, r*0.07)
	tierH := math.Max(0.85, r*0.09)
	podiumH := math.Max(2.2, r*0.22)
	gateW := math.Max(2.4, r*0.24)
	gateHalfAng := math.Min(0.28, (gateW*0.55)/r)
	arcs := marnGateIntervals(cfg.gates, gateHalfAng)

	for _, arc := range arcs {
		segs := max(2, int(math.Round((arc[1]-arc[0])/(2*math.Pi)*float64(octSegs))))
		// Lower sheer pit retaining wall.
		wall.addAnnularSector(0, 0, 0, podiumH, r, r+tierW, arc[0], arc[1], 1, 1, segs)

		// High stepped stone galleries.
		for t := 0; t < cfg.tiers; t++ {
			rIn := r + float64(t+1)*tierW
			rOut := rIn + tierW
			topY := podiumH + float64(t+1)*tierH
			wall.addAnnularSector(0, 0, 0, topY, rIn, rOut, arc[0], arc[1], 1, 1, segs)
		}

		// Iron grate overlook gallery balustrade along the top rim.
		galleryR := r + float64(cfg.tiers)*tierW
		galleryY := podiumH + float64(cfg.tiers)*tierH
		// Top & bottom iron rails.
		accent.addAnnularSector(0, 0, galleryY, galleryY+0.12, galleryR-0.10, galleryR+0.12, arc[0], arc[1], 1, 1, segs)
		accent.addAnnularSector(0, 0, galleryY+1.05, galleryY+1.18, galleryR-0.10, galleryR+0.12, arc[0], arc[1], 1, 1, segs)

		// Vertical iron overlook bars.
		span := arc[1] - arc[0]
		bars := max(4, int(math.Round(span*galleryR/0.9)))
		for bi := 0; bi <= bars; bi++ {
			a := arc[0] + span*float64(bi)/float64(bars)
			tan, up, rad := marnFrameFromAngle(a, 1, 1)
			bc := marnVec3{galleryR * math.Cos(a), galleryY + 0.58, galleryR * math.Sin(a)}
			accent.AddOrientedBox(bc, tan, up, rad, 0.045, 0.52, 0.045)
		}
	}

	// Octagonal corner stone buttress piers.
	outerR := r + float64(cfg.tiers+1)*tierW
	topH := podiumH + float64(cfg.tiers)*tierH + 1.25
	for i := 0; i < octSegs; i++ {
		a := rotOffset + 2*math.Pi*float64(i)/float64(octSegs)
		tan, up, rad := marnFrameFromAngle(a, 1, 1)
		bc := marnVec3{(outerR + 0.35) * math.Cos(a), topH * 0.5, (outerR + 0.35) * math.Sin(a)}
		wall.AddOrientedBox(bc, tan, up, rad, 0.55, topH*0.5, 0.55)
	}

	// Entry tunnels with heavy stone lintels and iron portcullis grates.
	tunnelDepth := outerR - r
	tunnelH := math.Max(2.8, podiumH+0.8)
	for g := 0; g < cfg.gates; g++ {
		a := 2 * math.Pi * float64(g) / float64(cfg.gates)
		tan, up, rad := marnFrameFromAngle(a, 1, 1)
		gc := marnVec3{(r + tunnelDepth*0.35) * math.Cos(a), 0, (r + tunnelDepth*0.35) * math.Sin(a)}
		marnAddArchGate(wall, accent, gc, tan, up, rad, gateW, tunnelH, tunnelDepth*0.75, 0.70, true)

		// Tunnel floor slab.
		fc := marnVec3{(r + tunnelDepth*0.5) * math.Cos(a), floorH * 0.5, (r + tunnelDepth*0.5) * math.Sin(a)}
		floor.AddOrientedBox(fc, tan, up, rad, gateW*0.62, floorH*0.5, tunnelDepth*0.55)
	}
}

// marnBuildSciFi builds a futuristic cyber-sports & mech battle stadium with sloped alloy grandstands, neon ring, and floodlight pylons.
func marnBuildSciFi(floor, wall, accent *marnPartBuilder, cfg marnNormalizedOpts) {
	const (
		segs   = 12
		floorH = 0.25
	)
	r := cfg.radius
	tierW := math.Max(0.90, r*0.09)
	tierH := math.Max(0.60, r*0.06)
	podiumH := math.Max(1.4, r*0.14)

	// Metallic alloy combat deck grounded at Y = 0.
	floor.addOvalCylinder(0, 0, 0, floorH, r+0.6, r+0.6, 1, 1, segs, 0)

	// Glowing neon perimeter floor ring & center hexagonal arena emblem.
	accent.addAnnularSector(0, 0, floorH, floorH+0.07, r-0.55, r-0.12, 0, 2*math.Pi, 1, 1, segs)
	accent.addAnnularSector(0, 0, floorH, floorH+0.05, r*0.24, r*0.29, 0, 2*math.Pi, 1, 1, 6)

	// Sloped alloy grandstands split around blast-door entry portals.
	gateW := math.Max(3.2, r*0.30)
	gateHalfAng := math.Min(0.30, (gateW*0.58)/r)
	arcs := marnGateIntervals(cfg.gates, gateHalfAng)
	arcSegs := max(4, segs/cfg.gates)

	outerR := r + 0.6 + float64(cfg.tiers)*tierW
	topStandY := podiumH + float64(cfg.tiers)*tierH

	for _, arc := range arcs {
		// Lower armored energy barrier wall.
		wall.addAnnularSector(0, 0, 0, podiumH, r, r+0.6, arc[0], arc[1], 1, 1, arcSegs)
		// Glowing barrier strip along the top of the podium wall.
		accent.addAnnularSector(0, 0, podiumH, podiumH+0.12, r-0.04, r+0.64, arc[0], arc[1], 1, 1, arcSegs)

		// Stepped alloy grandstand decks.
		for t := 0; t < cfg.tiers; t++ {
			rIn := r + 0.6 + float64(t)*tierW
			rOut := rIn + tierW
			yTop := podiumH + float64(t+1)*tierH
			wall.addAnnularSector(0, 0, 0, yTop, rIn, rOut, arc[0], arc[1], 1, 1, arcSegs)
		}

		// Upper outer stadium fascia shroud + neon rim strip.
		wall.addAnnularSector(0, 0, topStandY, topStandY+1.15, outerR-0.45, outerR+0.55, arc[0], arc[1], 1, 1, arcSegs)
		accent.addAnnularSector(0, 0, topStandY+1.15, topStandY+1.32, outerR-0.48, outerR+0.58, arc[0], arc[1], 1, 1, arcSegs)
	}

	// 6 tall angled stadium floodlight pylons around the outer rim.
	const pylonCount = 6
	pylonH := topStandY + math.Max(4.8, r*0.48)
	for pi := 0; pi < pylonCount; pi++ {
		a := math.Pi/6.0 + 2*math.Pi*float64(pi)/float64(pylonCount)
		tan, up, rad := marnFrameFromAngle(a, 1, 1)

		// Heavy alloy mast grounded at Y = 0.
		baseR := outerR + 0.85
		mastC := marnVec3{baseR * math.Cos(a), pylonH * 0.5, baseR * math.Sin(a)}
		wall.AddOrientedBox(mastC, tan, up, rad, 0.45, pylonH*0.5, 0.55)

		// Diagonal inward-cantilevered floodlight boom.
		boomC := marnVec3{(baseR - 1.1) * math.Cos(a), pylonH - 0.35, (baseR - 1.1) * math.Sin(a)}
		wall.AddOrientedBox(boomC, tan, up, rad, 0.38, 0.32, 1.45)

		// Wide floodlight housing + glowing emitter face angled toward the combat floor.
		headR := baseR - 2.15
		headC := marnVec3{headR * math.Cos(a), pylonH - 0.72, headR * math.Sin(a)}
		wall.AddOrientedBox(headC, tan, up, rad, 1.65, 0.45, 0.32)

		// Glowing emitter panel on the inward face (-rad).
		emitC := marnAdd(headC, marnScale(rad, -0.35))
		accent.AddOrientedBox(emitC, tan, up, rad, 1.45, 0.32, 0.08)
	}

	// Blast-door entry portals at each gate angle.
	gateH := math.Max(3.4, podiumH+tierH*2.2)
	gateDepth := outerR - r
	for g := 0; g < cfg.gates; g++ {
		a := 2 * math.Pi * float64(g) / float64(cfg.gates)
		tan, up, rad := marnFrameFromAngle(a, 1, 1)
		gc := marnVec3{(r + gateDepth*0.40) * math.Cos(a), 0, (r + gateDepth*0.40) * math.Sin(a)}
		marnAddArchGate(wall, accent, gc, tan, up, rad, gateW, gateH, gateDepth*0.75, 0.75, false)

		// Entry ramp deck.
		fc := marnVec3{(r + gateDepth*0.5) * math.Cos(a), floorH * 0.5, (r + gateDepth*0.5) * math.Sin(a)}
		floor.AddOrientedBox(fc, tan, up, rad, gateW*0.62, floorH*0.5, gateDepth*0.55)
	}
}

// BuildMeshArena generates a procedural multi-material combat arena scene model grounded at Y = 0.
func BuildMeshArena(opts MeshArenaOptions) (*scenemodel.Built, MeshArenaReport, error) {
	cfg, err := marnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshArenaReport{}, err
	}

	rng := rand.New(rand.NewSource(cfg.seed))
	floor := &marnPartBuilder{}
	wall := &marnPartBuilder{}
	accent := &marnPartBuilder{}

	switch cfg.style {
	case MeshArenaColosseum:
		marnBuildColosseum(floor, wall, accent, cfg)
	case MeshArenaBossRing:
		marnBuildBossRing(floor, wall, accent, cfg, rng)
	case MeshArenaTournament:
		marnBuildTournament(floor, wall, accent, cfg)
	case MeshArenaPit:
		marnBuildPit(floor, wall, accent, cfg)
	case MeshArenaSciFi:
		marnBuildSciFi(floor, wall, accent, cfg)
	}

	type bucket struct {
		name      string
		builder   *marnPartBuilder
		colorLin  [3]float32
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	var accentEmissive math3d.Vec3
	if cfg.glow {
		accentEmissive = math3d.Vec3{
			X: cfg.accentLin[0] * 1.8,
			Y: cfg.accentLin[1] * 1.8,
			Z: cfg.accentLin[2] * 1.8,
		}
	}

	buckets := []bucket{
		{"arena_floor", floor, cfg.floorLin, cfg.palette.floorRough, cfg.palette.floorMetal, math3d.Vec3{}},
		{"arena_wall", wall, cfg.wallLin, cfg.palette.wallRough, cfg.palette.wallMetal, math3d.Vec3{}},
		{"arena_accent", accent, cfg.accentLin, cfg.palette.accentRough, cfg.palette.accentMetal, accentEmissive},
	}

	minY := math.Inf(1)
	maxY := math.Inf(-1)
	totalVerts := 0
	totalTris := 0
	parts := make([]scenemodel.Part, 0, len(buckets))
	matNames := make(map[uint32]string, len(buckets))

	for idx, bk := range buckets {
		if len(bk.builder.indices) == 0 {
			continue
		}
		for _, p := range bk.builder.positions {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}

		id := uint32(idx + 1)
		matNames[id] = bk.name
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: bk.builder.positions,
				Normals:   bk.builder.normals,
				UVs:       bk.builder.uvs,
				Indices:   authorwinding.FaceOutward(bk.builder.positions, bk.builder.normals, bk.builder.indices),
			}),
			MeshID: id,
			Material: scenemodel.Material{
				Name:      bk.name,
				BaseColor: math3d.Vec4{X: bk.colorLin[0], Y: bk.colorLin[1], Z: bk.colorLin[2], W: 1},
				Metallic:  bk.metallic,
				Roughness: bk.roughness,
				Emissive:  bk.emissive,
			},
			MaterialID: id,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
	}

	const nodeName = "mesh_arena"
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, MeshArenaReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: nodeName,
				Parts:  parts,
			},
		},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	scenelod.NameMaterials(built, matNames)

	report := MeshArenaReport{
		Style:       string(cfg.style),
		Radius:      cfg.radius,
		Tiers:       cfg.tiers,
		Gates:       cfg.gates,
		Glow:        cfg.glow,
		Seed:        cfg.seed,
		FloorColor:  cfg.floorHex,
		WallColor:   cfg.wallHex,
		AccentColor: cfg.accentHex,
		Materials:   len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		MinY:        minY,
		MaxY:        maxY,
	}
	return built, report, nil
}

// WriteMeshArenaGLB generates a procedural combat arena and writes it as a binary glTF (.glb) file.
func WriteMeshArenaGLB(outPath string, opts MeshArenaOptions) (MeshArenaReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshArenaReport{}, fmt.Errorf("gen mesh arena: output path is empty")
	}
	built, report, err := BuildMeshArena(opts)
	if err != nil {
		return MeshArenaReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshArenaReport{}, fmt.Errorf("gen mesh arena: export GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshArenaReport{}, err
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return MeshArenaReport{}, err
	}
	report.Output = outPath
	return report, nil
}
