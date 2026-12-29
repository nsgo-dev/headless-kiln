package authormeshpotion

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mptnDefaultStyle       = "round"
	mptnDefaultHeight      = 0.24
	mptnDefaultFill        = 0.72
	mptnDefaultLiquidColor = "#e6283c"
	mptnDefaultGlassColor  = "#d8eef8"
	mptnDefaultCorkColor   = "#a67b4b"
	mptnDefaultMetalColor  = "#c8a24a"
	mptnDefaultSeed        = int64(1)

	mptnGlassAlpha     = 0.34
	mptnGlassRoughness = 0.08
	mptnLiquidAlpha    = 0.92
	mptnLiquidRough    = 0.14
	mptnLiquidEmissive = 1.80
	mptnCorkRoughness  = 0.88
	mptnMetalRoughness = 0.28
	mptnMetalMetallic  = 0.92
)

// MeshPotionOptions configures BuildMeshPotion and WriteMeshPotionGLB.
type MeshPotionOptions struct {
	Style       string  `json:"style,omitempty"`
	Height      float64 `json:"height,omitempty"`
	Fill        float64 `json:"fill"`
	Glow        bool    `json:"glow"`
	Cork        bool    `json:"cork"`
	LiquidColor string  `json:"liquidColor,omitempty"`
	GlassColor  string  `json:"glassColor,omitempty"`
	CorkColor   string  `json:"corkColor,omitempty"`
	Seed        int64   `json:"seed,omitempty"`
}

// DefaultMeshPotionOptions returns the default RPG potion bottle options.
func DefaultMeshPotionOptions() MeshPotionOptions {
	return MeshPotionOptions{
		Style:       mptnDefaultStyle,
		Height:      mptnDefaultHeight,
		Fill:        mptnDefaultFill,
		Glow:        true,
		Cork:        true,
		LiquidColor: mptnDefaultLiquidColor,
		GlassColor:  mptnDefaultGlassColor,
		CorkColor:   mptnDefaultCorkColor,
		Seed:        mptnDefaultSeed,
	}
}

// MeshPotionReport summarizes geometry, submeshes, and world bounds of a generated potion bottle.
type MeshPotionReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Fill        float64    `json:"fill"`
	Glow        bool       `json:"glow"`
	Cork        bool       `json:"cork"`
	LiquidColor string     `json:"liquidColor"`
	GlassColor  string     `json:"glassColor"`
	CorkColor   string     `json:"corkColor"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mptnResolvedOpts struct {
	style          string
	height         float64
	fill           float64
	glow           bool
	cork           bool
	liquidColorHex string
	glassColorHex  string
	corkColorHex   string
	liquidColor    math3d.Vec4
	glassColor     math3d.Vec4
	corkColor      math3d.Vec4
	metalColor     math3d.Vec4
	seed           int64
}

func mptnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mptnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mptnParseHexColor(label, raw string, alpha float32) (math3d.Vec4, string, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return math3d.Vec4{}, "", diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	rv, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return math3d.Vec4{}, "", diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	gv, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return math3d.Vec4{}, "", diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	bv, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return math3d.Vec4{}, "", diag.Usagef("-%s must be #RRGGBB, got %q", label, raw)
	}
	lin := authormeshbook.SRGBToLinearRGB([3]float64{
		float64(rv) / 255.0,
		float64(gv) / 255.0,
		float64(bv) / 255.0,
	})
	return math3d.Vec4{
		X: float32(lin[0]),
		Y: float32(lin[1]),
		Z: float32(lin[2]),
		W: alpha,
	}, strings.ToLower(s), nil
}

func mptnResolveOptions(opts MeshPotionOptions) (mptnResolvedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mptnDefaultStyle
	}
	switch style {
	case "round", "conical", "vial", "square", "elixir":
	default:
		return mptnResolvedOpts{}, fmt.Errorf("gen mesh potion: unknown style %q (want round, conical, vial, square, or elixir)", opts.Style)
	}

	if !mptnIsFinite(opts.Height) || opts.Height <= 0 {
		return mptnResolvedOpts{}, fmt.Errorf("gen mesh potion: height must be finite and > 0, got %v", opts.Height)
	}
	if !mptnIsFinite(opts.Fill) || opts.Fill < 0 || opts.Fill > 1 {
		return mptnResolvedOpts{}, fmt.Errorf("gen mesh potion: fill must be finite and in [0, 1], got %v", opts.Fill)
	}

	liqStr := strings.TrimSpace(opts.LiquidColor)
	if liqStr == "" {
		liqStr = mptnDefaultLiquidColor
	}
	liquidColor, liquidHex, err := mptnParseHexColor("liquid-color", liqStr, mptnLiquidAlpha)
	if err != nil {
		return mptnResolvedOpts{}, err
	}

	glassStr := strings.TrimSpace(opts.GlassColor)
	if glassStr == "" {
		glassStr = mptnDefaultGlassColor
	}
	glassColor, glassHex, err := mptnParseHexColor("glass-color", glassStr, mptnGlassAlpha)
	if err != nil {
		return mptnResolvedOpts{}, err
	}

	corkStr := strings.TrimSpace(opts.CorkColor)
	if corkStr == "" {
		corkStr = mptnDefaultCorkColor
	}
	corkColor, corkHex, err := mptnParseHexColor("cork-color", corkStr, 1.0)
	if err != nil {
		return mptnResolvedOpts{}, err
	}

	metalColor, _, err := mptnParseHexColor("metal-color", mptnDefaultMetalColor, 1.0)
	if err != nil {
		return mptnResolvedOpts{}, err
	}

	return mptnResolvedOpts{
		style:          style,
		height:         opts.Height,
		fill:           opts.Fill,
		glow:           opts.Glow,
		cork:           opts.Cork,
		liquidColorHex: liquidHex,
		glassColorHex:  glassHex,
		corkColorHex:   corkHex,
		liquidColor:    liquidColor,
		glassColor:     glassColor,
		corkColor:      corkColor,
		metalColor:     metalColor,
		seed:           opts.Seed,
	}, nil
}

// mptnRNG is a deterministic splitmix64 PRNG for subtle hand-blown glass & bubble variation.
type mptnRNG struct {
	state uint64
}

func mptnNewRNG(seed int64) *mptnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mptnRNG{state: s}
}

func (r *mptnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mptnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mptnRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

type mptnBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mptnBuilder) AddVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	id := uint32(len(b.pos))
	b.pos = append(b.pos, p)
	b.nrm = append(b.nrm, mptnNormalizeVec3(n))
	b.uv = append(b.uv, uv)
	return id
}

func (b *mptnBuilder) AddTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mptnBuilder) AddFlatQuad(p0, p1, p2, p3 math3d.Vec3, uv0, uv1, uv2, uv3 math3d.Vec2) {
	e1 := mptnSub3(p1, p0)
	e2 := mptnSub3(p2, p0)
	n := mptnNormalizeVec3(mptnCross3(e1, e2))
	i0 := b.AddVertex(p0, n, uv0)
	i1 := b.AddVertex(p1, n, uv1)
	i2 := b.AddVertex(p2, n, uv2)
	i3 := b.AddVertex(p3, n, uv3)
	b.AddTri(i0, i1, i2)
	b.AddTri(i0, i2, i3)
}

func mptnSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mptnCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mptnNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

type mptnProfilePt struct {
	r float64
	y float64
}

// mptnCrossSection maps an azimuth angle theta in [0, 2*pi) to normalized (x, z) scale factors.
type mptnCrossSection func(theta float64) (float64, float64)

func mptnCircleSection(theta float64) (float64, float64) {
	return math.Cos(theta), math.Sin(theta)
}

func mptnOvalSection(rxScale, rzScale float64) mptnCrossSection {
	return func(theta float64) (float64, float64) {
		return rxScale * math.Cos(theta), rzScale * math.Sin(theta)
	}
}

// mptnChamferSquareSection produces a chamfered square cross-section (superellipse n=4.5)
// for octagonal/square apothecary bottles.
func mptnChamferSquareSection(theta float64) (float64, float64) {
	c := math.Cos(theta)
	s := math.Sin(theta)
	const exp = 2.0 / 4.5
	sx := math.Copysign(math.Pow(math.Abs(c), exp), c)
	sz := math.Copysign(math.Pow(math.Abs(s), exp), s)
	return sx, sz
}

// mptnAddLathe revolves profile around the Y axis with outward normals and optional bottom/top caps.
// When faceted is true, each side quad uses flat face normals for crystal/apothecary facets.
func mptnAddLathe(b *mptnBuilder, profile []mptnProfilePt, sides int, sec mptnCrossSection, faceted, capBottom, capTop bool) {
	if len(profile) < 2 || sides < 3 {
		return
	}
	if sec == nil {
		sec = mptnCircleSection
	}

	yMin := profile[0].y
	yMax := profile[len(profile)-1].y
	ySpan := yMax - yMin
	if ySpan < 1e-9 {
		ySpan = 1.0
	}

	// Precompute ring coordinates: ring[k][s] for k in [0..len(profile)-1], s in [0..sides].
	rings := make([][]math3d.Vec3, len(profile))
	for k, pt := range profile {
		ring := make([]math3d.Vec3, sides+1)
		for s := 0; s <= sides; s++ {
			theta := float64(s%sides) * (2.0 * math.Pi / float64(sides))
			cx, cz := sec(theta)
			ring[s] = math3d.Vec3{
				X: float32(pt.r * cx),
				Y: float32(pt.y),
				Z: float32(pt.r * cz),
			}
		}
		rings[k] = ring
	}

	if faceted {
		for k := 0; k < len(profile)-1; k++ {
			v0 := float32((profile[k].y - yMin) / ySpan)
			v1 := float32((profile[k+1].y - yMin) / ySpan)
			for s := 0; s < sides; s++ {
				u0 := float32(s) / float32(sides)
				u1 := float32(s+1) / float32(sides)
				// Quad order for outward normal: (k,s) -> (k+1,s) -> (k+1,s+1) -> (k,s+1)
				p00 := rings[k][s]
				p10 := rings[k+1][s]
				p11 := rings[k+1][s+1]
				p01 := rings[k][s+1]
				if mptnVecDistSq(p00, p01) < 1e-12 && mptnVecDistSq(p10, p11) < 1e-12 {
					continue
				}
				b.AddFlatQuad(
					p00, p10, p11, p01,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u0, Y: v1},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u1, Y: v0},
				)
			}
		}
	} else {
		// Smooth normals computed from profile tangents and cross-section tangents.
		vertGrid := make([][]uint32, len(profile))
		eps := 1e-3
		for k, pt := range profile {
			row := make([]uint32, sides+1)
			vCoord := float32((pt.y - yMin) / ySpan)

			// Profile slope dr/dy
			var dr, dy float64
			if k == 0 {
				dr = profile[1].r - profile[0].r
				dy = profile[1].y - profile[0].y
			} else if k == len(profile)-1 {
				dr = profile[k].r - profile[k-1].r
				dy = profile[k].y - profile[k-1].y
			} else {
				dr = profile[k+1].r - profile[k-1].r
				dy = profile[k+1].y - profile[k-1].y
			}

			for s := 0; s <= sides; s++ {
				theta := float64(s%sides) * (2.0 * math.Pi / float64(sides))
				cx, cz := sec(theta)
				cxP, czP := sec(theta + eps)
				cxM, czM := sec(theta - eps)
				dcx := (cxP - cxM) / (2 * eps)
				dcz := (czP - czM) / (2 * eps)

				// Tangent along increasing Y (profile): T_y = (dr*cx, dy, dr*cz)
				// Tangent along increasing theta: T_t = (r*dcx, 0, r*dcz)
				// Outward normal is T_y x T_t (verified: at theta=0, T_y=(0,1,0), T_t=(0,0,1) -> (+1,0,0)).
				ty := math3d.Vec3{X: float32(dr * cx), Y: float32(dy), Z: float32(dr * cz)}
				rEff := math.Max(pt.r, 1e-4)
				tt := math3d.Vec3{X: float32(rEff * dcx), Y: 0, Z: float32(rEff * dcz)}
				n := mptnNormalizeVec3(mptnCross3(ty, tt))

				uCoord := float32(s) / float32(sides)
				row[s] = b.AddVertex(rings[k][s], n, math3d.Vec2{X: uCoord, Y: vCoord})
			}
			vertGrid[k] = row
		}

		for k := 0; k < len(profile)-1; k++ {
			for s := 0; s < sides; s++ {
				i00 := vertGrid[k][s]
				i10 := vertGrid[k+1][s]
				i11 := vertGrid[k+1][s+1]
				i01 := vertGrid[k][s+1]
				b.AddTri(i00, i10, i01)
				b.AddTri(i10, i11, i01)
			}
		}
	}

	if capBottom && profile[0].r > 1e-6 {
		y0 := float32(profile[0].y)
		r0 := profile[0].r
		nDown := math3d.Vec3{Y: -1}
		center := b.AddVertex(math3d.Vec3{Y: y0}, nDown, math3d.Vec2{X: 0.5, Y: 0.5})
		ringIDs := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			p := rings[0][s]
			u := float32(0.5 + 0.5*float64(p.X)/math.Max(r0, 1e-6))
			v := float32(0.5 + 0.5*float64(p.Z)/math.Max(r0, 1e-6))
			ringIDs[s] = b.AddVertex(p, nDown, math3d.Vec2{X: u, Y: v})
		}
		for s := 0; s < sides; s++ {
			next := (s + 1) % sides
			b.AddTri(center, ringIDs[s], ringIDs[next])
		}
	}

	if capTop && profile[len(profile)-1].r > 1e-6 {
		last := len(profile) - 1
		yTop := float32(profile[last].y)
		rTop := profile[last].r
		nUp := math3d.Vec3{Y: 1}
		center := b.AddVertex(math3d.Vec3{Y: yTop}, nUp, math3d.Vec2{X: 0.5, Y: 0.5})
		ringIDs := make([]uint32, sides)
		for s := 0; s < sides; s++ {
			p := rings[last][s]
			u := float32(0.5 + 0.5*float64(p.X)/math.Max(rTop, 1e-6))
			v := float32(0.5 + 0.5*float64(p.Z)/math.Max(rTop, 1e-6))
			ringIDs[s] = b.AddVertex(p, nUp, math3d.Vec2{X: u, Y: v})
		}
		for s := 0; s < sides; s++ {
			next := (s + 1) % sides
			b.AddTri(center, ringIDs[next], ringIDs[s])
		}
	}
}

func mptnVecDistSq(a, b math3d.Vec3) float64 {
	dx := float64(a.X - b.X)
	dy := float64(a.Y - b.Y)
	dz := float64(a.Z - b.Z)
	return dx*dx + dy*dy + dz*dz
}

// mptnAddSphere adds a UV sphere with outward normals centered at center with radius rad.
func mptnAddSphere(b *mptnBuilder, center math3d.Vec3, rad float64, rings, segs int) {
	if rad <= 1e-6 || rings < 3 || segs < 4 {
		return
	}
	grid := make([][]uint32, rings+1)
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi // 0 at +Y pole, pi at -Y pole
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		row := make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := float64(j%segs) * (2.0 * math.Pi / float64(segs))
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			p := math3d.Vec3{
				X: center.X + float32(rad*nx),
				Y: center.Y + float32(rad*ny),
				Z: center.Z + float32(rad*nz),
			}
			n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
			row[j] = b.AddVertex(p, n, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[i] = row
	}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := grid[i][j]
			c := grid[i+1][j]
			d := grid[i+1][j+1]
			e := grid[i][j+1]
			// Outward winding: phi goes +Y -> -Y, so (i+1) is lower Y.
			// Verified: (a, e, c) has outward normal.
			if i > 0 {
				b.AddTri(a, e, c)
			}
			if i < rings-1 {
				b.AddTri(e, d, c)
			}
		}
	}
}

// mptnAddTorusXY adds a torus lying in the XY plane (hole axis along Z) centered at center.
func mptnAddTorusXY(b *mptnBuilder, center math3d.Vec3, majorR, minorR float64, majSegs, minSegs int) {
	if majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		alpha := float64(i%majSegs) * (2.0 * math.Pi / float64(majSegs))
		ca, sa := math.Cos(alpha), math.Sin(alpha)
		row := make([]uint32, minSegs+1)
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			beta := float64(j%minSegs) * (2.0 * math.Pi / float64(minSegs))
			cb, sb := math.Cos(beta), math.Sin(beta)
			r := majorR + minorR*cb
			p := math3d.Vec3{
				X: center.X + float32(r*ca),
				Y: center.Y + float32(r*sa),
				Z: center.Z + float32(minorR*sb),
			}
			n := math3d.Vec3{
				X: float32(cb * ca),
				Y: float32(cb * sa),
				Z: float32(sb),
			}
			row[j] = b.AddVertex(p, n, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
		grid[i] = row
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			i00 := grid[i][j]
			i10 := grid[i+1][j]
			i11 := grid[i+1][j+1]
			i01 := grid[i][j+1]
			// At alpha=0, beta=0: T_alpha=(0, +1, 0), T_beta=(0, 0, +1) -> T_alpha x T_beta = (+1, 0, 0) outward!
			b.AddTri(i00, i10, i11)
			b.AddTri(i00, i11, i01)
		}
	}
}

// mptnAddDiamond adds a faceted double-pyramid charm/gem centered at center with outward normals.
func mptnAddDiamond(b *mptnBuilder, center math3d.Vec3, radX, radZ, halfH float64, sides int) {
	if sides < 4 || halfH <= 1e-6 {
		return
	}
	top := math3d.Vec3{X: center.X, Y: center.Y + float32(halfH), Z: center.Z}
	bot := math3d.Vec3{X: center.X, Y: center.Y - float32(halfH), Z: center.Z}
	eq := make([]math3d.Vec3, sides)
	for s := 0; s < sides; s++ {
		theta := float64(s) * (2.0 * math.Pi / float64(sides))
		eq[s] = math3d.Vec3{
			X: center.X + float32(radX*math.Cos(theta)),
			Y: center.Y,
			Z: center.Z + float32(radZ*math.Sin(theta)),
		}
	}
	for s := 0; s < sides; s++ {
		next := (s + 1) % sides
		u0 := float32(s) / float32(sides)
		u1 := float32(s+1) / float32(sides)
		// Upper facet: (eq[s], top, eq[next]) -> outward normal
		nTop := mptnNormalizeVec3(mptnCross3(mptnSub3(top, eq[s]), mptnSub3(eq[next], eq[s])))
		t0 := b.AddVertex(eq[s], nTop, math3d.Vec2{X: u0, Y: 0.5})
		t1 := b.AddVertex(top, nTop, math3d.Vec2{X: (u0 + u1) * 0.5, Y: 1.0})
		t2 := b.AddVertex(eq[next], nTop, math3d.Vec2{X: u1, Y: 0.5})
		b.AddTri(t0, t1, t2)

		// Lower facet: (eq[next], bot, eq[s]) -> outward normal
		nBot := mptnNormalizeVec3(mptnCross3(mptnSub3(bot, eq[next]), mptnSub3(eq[s], eq[next])))
		b0 := b.AddVertex(eq[next], nBot, math3d.Vec2{X: u1, Y: 0.5})
		b1 := b.AddVertex(bot, nBot, math3d.Vec2{X: (u0 + u1) * 0.5, Y: 0.0})
		b2 := b.AddVertex(eq[s], nBot, math3d.Vec2{X: u0, Y: 0.5})
		b.AddTri(b0, b1, b2)
	}
}

// mptnSampleProfileRadius linearly interpolates radius r at height y from a monotonically increasing profile.
func mptnSampleProfileRadius(profile []mptnProfilePt, y float64) float64 {
	if len(profile) == 0 {
		return 0
	}
	if y <= profile[0].y {
		return profile[0].r
	}
	last := len(profile) - 1
	if y >= profile[last].y {
		return profile[last].r
	}
	for i := 0; i < last; i++ {
		if y >= profile[i].y && y <= profile[i+1].y {
			dy := profile[i+1].y - profile[i].y
			if dy < 1e-12 {
				return profile[i+1].r
			}
			t := (y - profile[i].y) / dy
			return profile[i].r + t*(profile[i+1].r-profile[i].r)
		}
	}
	return profile[last].r
}

// mptnBuildLiquidVolume builds the inner glowing liquid submesh clipped to [cavBottom, cavBottom + fill*(cavTop-cavBottom)].
func mptnBuildLiquidVolume(
	b *mptnBuilder,
	outerProfile []mptnProfilePt,
	cavBottom, cavTop, wallThick, fill float64,
	sides int,
	sec mptnCrossSection,
	faceted bool,
	rng *mptnRNG,
) {
	if fill <= 0 || cavTop <= cavBottom {
		return
	}
	liqTop := cavBottom + fill*(cavTop-cavBottom)
	if liqTop-cavBottom < 1e-5 {
		return
	}

	const steps = 16
	liqProfile := make([]mptnProfilePt, 0, steps+2)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		y := cavBottom + t*(liqTop-cavBottom)
		rOuter := mptnSampleProfileRadius(outerProfile, y)
		rInner := math.Max(rOuter-wallThick, wallThick*0.35)
		liqProfile = append(liqProfile, mptnProfilePt{r: rInner, y: y})
	}
	// Slight concave meniscus lip at top of liquid
	topR := liqProfile[len(liqProfile)-1].r
	meniscusDrop := math.Min(0.012*(cavTop-cavBottom), 0.12*topR)
	liqProfile = append(liqProfile,
		mptnProfilePt{r: topR * 0.96, y: liqTop - meniscusDrop*0.35},
		mptnProfilePt{r: topR * 0.78, y: liqTop - meniscusDrop},
	)

	mptnAddLathe(b, liqProfile, sides, sec, faceted, true, true)

	// Add subtle deterministic rising potion bubbles inside the liquid volume when sufficiently full.
	if fill >= 0.15 {
		bubbleCount := 2 + int(rng.NextUint64()%3) // 2..4 bubbles
		liqH := liqTop - cavBottom
		for i := 0; i < bubbleCount; i++ {
			by := cavBottom + rng.RangeF(0.18, 0.80)*liqH
			rAtY := math.Max(mptnSampleProfileRadius(outerProfile, by)-wallThick, 0)
			if rAtY < 1e-4 {
				continue
			}
			bRad := math.Min(rAtY*rng.RangeF(0.08, 0.15), liqH*0.10)
			if bRad < 1e-4 {
				continue
			}
			maxOff := math.Max(0, rAtY*0.62-bRad)
			offR := rng.RangeF(0.05, 0.95) * maxOff
			angle := rng.RangeF(0, 2.0*math.Pi)
			cx, cz := 1.0, 1.0
			if sec != nil {
				cx, cz = sec(angle)
			} else {
				cx, cz = math.Cos(angle), math.Sin(angle)
			}
			center := math3d.Vec3{
				X: float32(offR * cx),
				Y: float32(by),
				Z: float32(offR * cz),
			}
			mptnAddSphere(b, center, bRad, 6, 8)
		}
	}
}

type mptnStyleSpec struct {
	glassProfile []mptnProfilePt
	corkProfile  []mptnProfilePt
	sides        int
	sec          mptnCrossSection
	faceted      bool
	cavBottom    float64
	cavTop       float64
	wallThick    float64
}

func mptnBuildStyleGeometry(o mptnResolvedOpts, rng *mptnRNG) (glassB, liquidB, corkB, metalB *mptnBuilder) {
	glassB = &mptnBuilder{}
	liquidB = &mptnBuilder{}
	corkB = &mptnBuilder{}
	metalB = &mptnBuilder{}

	H := o.height
	// Subtle deterministic hand-blown width variation (±3%).
	wVar := rng.RangeF(0.97, 1.03)

	var spec mptnStyleSpec

	switch o.style {
	case "round":
		// Classic RPG spherical-bellied health/mana flask.
		bellyR := 0.34 * H * wVar
		neckR := 0.105 * H
		lipR := 0.145 * H
		bellyCY := 0.34 * H
		glassProfile := make([]mptnProfilePt, 0, 24)
		// Flat resting foot
		glassProfile = append(glassProfile,
			mptnProfilePt{r: 0.17 * H * wVar, y: 0.0},
			mptnProfilePt{r: 0.21 * H * wVar, y: 0.025 * H},
		)
		// Spherical belly arc from -62 deg to +58 deg
		const bellySegs = 12
		for i := 0; i <= bellySegs; i++ {
			t := float64(i) / float64(bellySegs)
			ang := (-60.0 + t*118.0) * math.Pi / 180.0
			r := math.Max(neckR, bellyR*math.Cos(ang))
			y := bellyCY + 0.31*H*math.Sin(ang)
			if y < 0.04*H {
				y = 0.04 * H
			}
			glassProfile = append(glassProfile, mptnProfilePt{r: r, y: y})
		}
		// Slender neck + flared rolled lip ring (glass top at 0.87*H)
		glassProfile = append(glassProfile,
			mptnProfilePt{r: neckR * 1.18, y: 0.65 * H},
			mptnProfilePt{r: neckR, y: 0.70 * H},
			mptnProfilePt{r: neckR * 0.98, y: 0.80 * H},
			mptnProfilePt{r: lipR, y: 0.835 * H},
			mptnProfilePt{r: lipR * 1.02, y: 0.855 * H},
			mptnProfilePt{r: lipR * 0.88, y: 0.87 * H},
		)
		corkProfile := []mptnProfilePt{
			{r: neckR * 0.74, y: 0.78 * H},
			{r: neckR * 0.86, y: 0.87 * H},
			{r: neckR * 1.02, y: 0.975 * H},
			{r: neckR * 0.88, y: 1.0 * H},
		}
		spec = mptnStyleSpec{
			glassProfile: glassProfile,
			corkProfile:  corkProfile,
			sides:        28,
			sec:          mptnCircleSection,
			faceted:      false,
			cavBottom:    0.045 * H,
			cavTop:       0.62 * H,
			wallThick:    0.026 * H,
		}

	case "conical":
		// Alchemist Erlenmeyer triangular-cone flask with wide flat base and narrow neck.
		baseR := 0.36 * H * wVar
		neckR := 0.095 * H
		lipR := 0.135 * H
		glassProfile := []mptnProfilePt{
			{r: baseR * 0.92, y: 0.0},
			{r: baseR, y: 0.035 * H},
			{r: baseR * 0.98, y: 0.08 * H},
			{r: baseR * 0.80, y: 0.22 * H},
			{r: baseR * 0.60, y: 0.37 * H},
			{r: baseR * 0.40, y: 0.51 * H},
			{r: neckR * 1.25, y: 0.63 * H},
			{r: neckR, y: 0.69 * H},
			{r: neckR * 0.98, y: 0.81 * H},
			{r: lipR, y: 0.84 * H},
			{r: lipR * 1.02, y: 0.86 * H},
			{r: lipR * 0.86, y: 0.875 * H},
		}
		corkProfile := []mptnProfilePt{
			{r: neckR * 0.72, y: 0.78 * H},
			{r: neckR * 0.86, y: 0.875 * H},
			{r: neckR * 1.04, y: 0.98 * H},
			{r: neckR * 0.90, y: 1.0 * H},
		}
		spec = mptnStyleSpec{
			glassProfile: glassProfile,
			corkProfile:  corkProfile,
			sides:        28,
			sec:          mptnCircleSection,
			faceted:      false,
			cavBottom:    0.04 * H,
			cavTop:       0.60 * H,
			wallThick:    0.024 * H,
		}

	case "vial":
		// Slender tall crystal-faceted stamina vial with metallic collar bands & pointed stopper.
		bodyR := 0.155 * H * wVar
		neckR := 0.085 * H
		lipR := 0.115 * H
		glassProfile := []mptnProfilePt{
			{r: bodyR * 0.72, y: 0.0},
			{r: bodyR * 0.95, y: 0.04 * H},
			{r: bodyR, y: 0.14 * H},
			{r: bodyR * 1.02, y: 0.42 * H},
			{r: bodyR, y: 0.66 * H},
			{r: neckR * 1.15, y: 0.73 * H},
			{r: neckR, y: 0.76 * H},
			{r: neckR, y: 0.83 * H},
			{r: lipR, y: 0.855 * H},
			{r: lipR * 0.88, y: 0.875 * H},
		}
		// Pointed crystal-faceted stopper
		corkProfile := []mptnProfilePt{
			{r: neckR * 0.72, y: 0.79 * H},
			{r: neckR * 0.88, y: 0.875 * H},
			{r: neckR * 1.12, y: 0.92 * H},
			{r: neckR * 0.62, y: 0.965 * H},
			{r: neckR * 0.08, y: 1.0 * H},
		}
		spec = mptnStyleSpec{
			glassProfile: glassProfile,
			corkProfile:  corkProfile,
			sides:        8,
			sec:          mptnCircleSection,
			faceted:      true,
			cavBottom:    0.045 * H,
			cavTop:       0.66 * H,
			wallThick:    0.018 * H,
		}
		// Metallic collar bands (lower body band + neck collar band)
		lowerBand := []mptnProfilePt{
			{r: bodyR * 1.05, y: 0.11 * H},
			{r: bodyR * 1.11, y: 0.125 * H},
			{r: bodyR * 1.11, y: 0.175 * H},
			{r: bodyR * 1.05, y: 0.19 * H},
		}
		mptnAddLathe(metalB, lowerBand, 8, mptnCircleSection, true, true, true)
		neckBand := []mptnProfilePt{
			{r: neckR * 1.08, y: 0.745 * H},
			{r: neckR * 1.24, y: 0.76 * H},
			{r: neckR * 1.24, y: 0.805 * H},
			{r: neckR * 1.08, y: 0.82 * H},
		}
		mptnAddLathe(metalB, neckBand, 8, mptnCircleSection, true, true, true)

	case "square":
		// Faceted octagonal/square apothecary decanter with chamfered shoulders, recessed label band, and wax-sealed cork.
		bodyR := 0.275 * H * wVar
		neckR := 0.10 * H
		lipR := 0.145 * H
		glassProfile := []mptnProfilePt{
			{r: bodyR * 0.88, y: 0.0},
			{r: bodyR, y: 0.035 * H},
			{r: bodyR, y: 0.24 * H},
			{r: bodyR * 0.94, y: 0.26 * H}, // recessed label band
			{r: bodyR * 0.94, y: 0.48 * H},
			{r: bodyR, y: 0.50 * H},
			{r: bodyR, y: 0.58 * H},
			{r: bodyR * 0.76, y: 0.66 * H}, // chamfered shoulder
			{r: neckR * 1.15, y: 0.71 * H},
			{r: neckR, y: 0.74 * H},
			{r: neckR, y: 0.82 * H},
			{r: lipR, y: 0.845 * H},
			{r: lipR, y: 0.865 * H},
			{r: lipR * 0.88, y: 0.875 * H},
		}
		// Wax-sealed cork stopper (flared wax collar + cork plug)
		corkProfile := []mptnProfilePt{
			{r: neckR * 0.74, y: 0.78 * H},
			{r: lipR * 1.06, y: 0.865 * H}, // wax seal lip overhang
			{r: lipR * 1.08, y: 0.90 * H},
			{r: neckR * 0.98, y: 0.92 * H},
			{r: neckR * 1.04, y: 0.98 * H},
			{r: neckR * 0.88, y: 1.0 * H},
		}
		spec = mptnStyleSpec{
			glassProfile: glassProfile,
			corkProfile:  corkProfile,
			sides:        16,
			sec:          mptnChamferSquareSection,
			faceted:      true,
			cavBottom:    0.045 * H,
			cavTop:       0.60 * H,
			wallThick:    0.025 * H,
		}
		// Recessed apothecary label band frame (metallic/parchment trim collar)
		labelBand := []mptnProfilePt{
			{r: bodyR * 0.955, y: 0.265 * H},
			{r: bodyR * 0.985, y: 0.28 * H},
			{r: bodyR * 0.985, y: 0.46 * H},
			{r: bodyR * 0.955, y: 0.475 * H},
		}
		mptnAddLathe(metalB, labelBand, 16, mptnChamferSquareSection, true, true, true)

	case "elixir":
		// Ornate boss-loot teardrop/heart bottle with twin metallic side rings, collar charm, and jewel-capped stopper.
		bellyR := 0.30 * H * wVar
		neckR := 0.088 * H
		lipR := 0.138 * H
		ovalSec := mptnOvalSection(1.12, 0.82)
		glassProfile := []mptnProfilePt{
			{r: 0.18 * H * wVar, y: 0.0}, // pedestal foot
			{r: 0.195 * H * wVar, y: 0.025 * H},
			{r: 0.135 * H * wVar, y: 0.06 * H}, // pinched stem
			{r: 0.24 * H * wVar, y: 0.14 * H},
			{r: bellyR, y: 0.28 * H}, // full teardrop/heart belly
			{r: bellyR * 0.98, y: 0.38 * H},
			{r: bellyR * 0.82, y: 0.49 * H},
			{r: bellyR * 0.54, y: 0.59 * H},
			{r: neckR * 1.22, y: 0.66 * H},
			{r: neckR, y: 0.71 * H},
			{r: neckR * 0.96, y: 0.79 * H},
			{r: lipR, y: 0.825 * H},
			{r: lipR * 1.04, y: 0.845 * H},
			{r: lipR * 0.86, y: 0.86 * H},
		}
		// Cork seat (jewel cap + bezel added separately when Cork == true)
		corkProfile := []mptnProfilePt{
			{r: neckR * 0.72, y: 0.77 * H},
			{r: neckR * 0.86, y: 0.86 * H},
			{r: neckR * 0.96, y: 0.905 * H},
			{r: neckR * 0.80, y: 0.915 * H},
		}
		spec = mptnStyleSpec{
			glassProfile: glassProfile,
			corkProfile:  corkProfile,
			sides:        28,
			sec:          ovalSec,
			faceted:      false,
			cavBottom:    0.095 * H,
			cavTop:       0.57 * H,
			wallThick:    0.024 * H,
		}

		// Ornate metallic neck collar
		collar := []mptnProfilePt{
			{r: neckR * 1.05, y: 0.695 * H},
			{r: neckR * 1.32, y: 0.715 * H},
			{r: neckR * 1.32, y: 0.755 * H},
			{r: neckR * 1.05, y: 0.775 * H},
		}
		mptnAddLathe(metalB, collar, 24, ovalSec, false, true, true)

		// Twin decorative metallic side rings on +X and -X shoulders
		ringMajor := 0.068 * H
		ringMinor := 0.014 * H
		shoulderY := 0.46 * H
		shoulderX := mptnSampleProfileRadius(glassProfile, shoulderY)*1.12 + ringMajor*0.58
		mptnAddTorusXY(metalB, math3d.Vec3{X: float32(shoulderX), Y: float32(shoulderY), Z: 0}, ringMajor, ringMinor, 18, 10)
		mptnAddTorusXY(metalB, math3d.Vec3{X: float32(-shoulderX), Y: float32(shoulderY), Z: 0}, ringMajor, ringMinor, 18, 10)

		// Hanging collar charm on +Z front
		charmZ := neckR*0.82*1.32 + 0.022*H
		mptnAddDiamond(metalB, math3d.Vec3{X: 0, Y: float32(0.655 * H), Z: float32(charmZ)}, 0.032*H, 0.018*H, 0.048*H, 6)

		// Jewel-capped stopper bezel & faceted gem crown (reaches exact Y = H when Cork == true)
		if o.cork {
			bezel := []mptnProfilePt{
				{r: neckR * 0.92, y: 0.905 * H},
				{r: neckR * 1.25, y: 0.922 * H},
				{r: neckR * 1.10, y: 0.935 * H},
			}
			mptnAddLathe(metalB, bezel, 16, mptnCircleSection, true, true, true)
			// Top jewel diamond sits from 0.92*H to exact 1.0*H
			mptnAddDiamond(metalB, math3d.Vec3{X: 0, Y: float32(0.96 * H), Z: 0}, neckR*1.12, neckR*1.12, 0.04*H, 8)
		}
	}

	// Build outer glass bottle shell
	mptnAddLathe(glassB, spec.glassProfile, spec.sides, spec.sec, spec.faceted, true, true)

	// Build inner glowing liquid volume when Fill > 0
	if o.fill > 0 {
		mptnBuildLiquidVolume(
			liquidB,
			spec.glassProfile,
			spec.cavBottom,
			spec.cavTop,
			spec.wallThick,
			o.fill,
			spec.sides,
			spec.sec,
			spec.faceted,
			rng,
		)
	}

	// Build cork/crystal stopper when Cork == true
	if o.cork {
		corkSides := spec.sides
		corkSec := mptnCircleSection
		if o.style == "square" {
			corkSides = 16
		}
		mptnAddLathe(corkB, spec.corkProfile, corkSides, corkSec, spec.faceted, true, true)
	}

	return glassB, liquidB, corkB, metalB
}

type mptnSlot struct {
	name        string
	builder     *mptnBuilder
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	alphaMode   render3d.AlphaMode
	doubleSided bool
	emissive    math3d.Vec3
}

// BuildMeshPotion generates a procedural RPG potion bottle scene model and geometry report.
func BuildMeshPotion(opts MeshPotionOptions) (*scenemodel.Built, MeshPotionReport, error) {
	o, err := mptnResolveOptions(opts)
	if err != nil {
		return nil, MeshPotionReport{}, err
	}

	rng := mptnNewRNG(o.seed)
	glassB, liquidB, corkB, metalB := mptnBuildStyleGeometry(o, rng)

	slots := make([]mptnSlot, 0, 4)

	// Inner glowing liquid (added before translucent glass so draw order renders liquid inside glass cleanly).
	if len(liquidB.pos) > 0 {
		var em math3d.Vec3
		if o.glow {
			em = math3d.Vec3{
				X: o.liquidColor.X * mptnLiquidEmissive,
				Y: o.liquidColor.Y * mptnLiquidEmissive,
				Z: o.liquidColor.Z * mptnLiquidEmissive,
			}
		}
		slots = append(slots, mptnSlot{
			name:      "liquid",
			builder:   liquidB,
			color:     o.liquidColor,
			roughness: mptnLiquidRough,
			metallic:  0,
			alphaMode: render3d.AlphaOpaque,
			emissive:  em,
		})
	}

	if len(corkB.pos) > 0 {
		slots = append(slots, mptnSlot{
			name:      "cork",
			builder:   corkB,
			color:     o.corkColor,
			roughness: mptnCorkRoughness,
			metallic:  0,
			alphaMode: render3d.AlphaOpaque,
		})
	}

	if len(metalB.pos) > 0 {
		slots = append(slots, mptnSlot{
			name:      "metal",
			builder:   metalB,
			color:     o.metalColor,
			roughness: mptnMetalRoughness,
			metallic:  mptnMetalMetallic,
			alphaMode: render3d.AlphaOpaque,
		})
	}

	// Outer translucent glossy glass shell.
	slots = append(slots, mptnSlot{
		name:        "glass",
		builder:     glassB,
		color:       o.glassColor,
		roughness:   mptnGlassRoughness,
		metallic:    0,
		alphaMode:   render3d.AlphaBlend,
		doubleSided: true,
	})

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	parts := make([]scenemodel.Part, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	for i, sl := range slots {
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   sl.builder.idx,
		})
		for _, p := range mesh.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     uint32(i),
			MaterialID: uint32(i),
			Material: scenemodel.Material{
				Name:        sl.name,
				BaseColor:   sl.color,
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				AlphaMode:   sl.alphaMode,
				DoubleSided: sl.doubleSided,
				Emissive:    sl.emissive,
			},
		})
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	for axis := range 3 {
		bMin[axis] = mptnCleanZero(bMin[axis])
		bMax[axis] = mptnCleanZero(bMax[axis])
	}

	nodeName := "potion_" + o.style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshPotionReport{}, err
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

	report := MeshPotionReport{
		Style:       o.style,
		Height:      o.height,
		Fill:        o.fill,
		Glow:        o.glow,
		Cork:        o.cork,
		LiquidColor: o.liquidColorHex,
		GlassColor:  o.glassColorHex,
		CorkColor:   o.corkColorHex,
		Seed:        o.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, report, nil
}

// WriteMeshPotionGLB generates a procedural RPG potion bottle and writes it atomically as a GLB file.
func WriteMeshPotionGLB(outPath string, opts MeshPotionOptions) (MeshPotionReport, error) {
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return MeshPotionReport{}, fmt.Errorf("gen mesh potion: output path is required")
	}
	built, report, err := BuildMeshPotion(opts)
	if err != nil {
		return MeshPotionReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPotionReport{}, fmt.Errorf("gen mesh potion: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPotionReport{}, err
	}
	if err := mptnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPotionReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func mptnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpotion-*.tmp")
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
