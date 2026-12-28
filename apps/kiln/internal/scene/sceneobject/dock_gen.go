package sceneobject

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural waterfront, harbor, and maritime architecture types for BuildDock.
const (
	DockTypePier       = "pier"
	DockTypeDockL      = "dock-l"
	DockTypeBoathouse  = "boathouse"
	DockTypeLighthouse = "lighthouse"
	DockTypeCrane      = "crane"
	DockTypeBuoy       = "buoy"
	DockTypeBollardRow = "bollard-row"
)

// Supported material themes for procedural waterfront and harbor assets.
const (
	DockThemeWooden     = "wooden"
	DockThemeIndustrial = "industrial"
	DockThemeMedieval   = "medieval"
	DockThemeCoastal    = "coastal"
)

// Default dimensions, waterline parameters, scale, and seed for BuildDock.
const (
	DefaultDockType       = DockTypePier
	DefaultDockTheme      = DockThemeWooden
	DefaultDockLength     = 8.0
	DefaultDockWidth      = 3.2
	DefaultDockDeckHeight = 1.2
	DefaultDockWaterDepth = 2.5
	DefaultDockScale      = 1.0
	DefaultDockSeed       = int64(1)
)

// DockTypes returns all 7 supported waterfront and harbor asset types in canonical order.
func DockTypes() []string {
	return []string{
		DockTypePier,
		DockTypeDockL,
		DockTypeBoathouse,
		DockTypeLighthouse,
		DockTypeCrane,
		DockTypeBuoy,
		DockTypeBollardRow,
	}
}

// DockThemes returns all 4 supported material themes in canonical order.
func DockThemes() []string {
	return []string{
		DockThemeWooden,
		DockThemeIndustrial,
		DockThemeMedieval,
		DockThemeCoastal,
	}
}

// DockSpec configures procedural waterfront pier, dock, lighthouse, harbor crane,
// buoy, and seawall bollard generation. All assets are aligned to waterline Y = 0,
// with pilings/foundations extending down to -WaterDepth and decks at +DeckHeight.
type DockSpec struct {
	Type       string  `json:"type,omitempty"`
	Theme      string  `json:"theme,omitempty"`
	Length     float64 `json:"length,omitempty"`
	Width      float64 `json:"width,omitempty"`
	DeckHeight float64 `json:"deckHeight,omitempty"`
	WaterDepth float64 `json:"waterDepth,omitempty"`
	Scale      float64 `json:"scale,omitempty"`
	Seed       int64   `json:"seed,omitempty"`
}

// DockStats summarizes a generated procedural waterfront or harbor asset.
type DockStats struct {
	Type        string         `json:"type"`
	Theme       string         `json:"theme"`
	Length      float64        `json:"length"`
	Width       float64        `json:"width"`
	DeckHeight  float64        `json:"deckHeight"`
	WaterDepth  float64        `json:"waterDepth"`
	Scale       float64        `json:"scale"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Nodes       []string       `json:"nodes"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
	HasEmissive bool           `json:"hasEmissive"`
}

type dockThemePalette struct {
	deckHex          string
	deckRough        float32
	deckMetal        float32
	structHex        string
	structRough      float32
	structMetal      float32
	accentHex        string
	accentRough      float32
	accentMetal      float32
	metalHex         string
	metalRough       float32
	metalMetal       float32
	glassHex         string
	glassAlpha       float32
	emissiveHex      string
	emissiveStrength float32
}

func resolveDockTheme(theme string) (string, dockThemePalette, error) {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		t = DefaultDockTheme
	}
	switch t {
	case DockThemeWooden:
		return t, dockThemePalette{
			deckHex: "#8d6742", deckRough: 0.84, deckMetal: 0.0,
			structHex: "#5a3d24", structRough: 0.88, structMetal: 0.0,
			accentHex: "#b38e5d", accentRough: 0.82, accentMetal: 0.0,
			metalHex: "#3e4246", metalRough: 0.48, metalMetal: 0.82,
			glassHex: "#c9e4ef", glassAlpha: 0.38,
			emissiveHex: "#ffbb55", emissiveStrength: 3.2,
		}, nil
	case DockThemeIndustrial:
		return t, dockThemePalette{
			deckHex: "#6e7378", deckRough: 0.72, deckMetal: 0.25,
			structHex: "#444a52", structRough: 0.56, structMetal: 0.65,
			accentHex: "#d68d22", accentRough: 0.45, accentMetal: 0.22,
			metalHex: "#343940", metalRough: 0.36, metalMetal: 0.88,
			glassHex: "#bcd8e8", glassAlpha: 0.36,
			emissiveHex: "#ff7722", emissiveStrength: 3.6,
		}, nil
	case DockThemeMedieval:
		return t, dockThemePalette{
			deckHex: "#765437", deckRough: 0.88, deckMetal: 0.0,
			structHex: "#868278", structRough: 0.92, structMetal: 0.0,
			accentHex: "#9b7c54", accentRough: 0.86, accentMetal: 0.0,
			metalHex: "#2a2c30", metalRough: 0.54, metalMetal: 0.80,
			glassHex: "#d8dec8", glassAlpha: 0.40,
			emissiveHex: "#ff9b33", emissiveStrength: 3.0,
		}, nil
	case DockThemeCoastal:
		return t, dockThemePalette{
			deckHex: "#b8aa96", deckRough: 0.80, deckMetal: 0.0,
			structHex: "#e8e6e1", structRough: 0.74, structMetal: 0.0,
			accentHex: "#c23228", accentRough: 0.55, accentMetal: 0.05,
			metalHex: "#3c4c57", metalRough: 0.40, metalMetal: 0.84,
			glassHex: "#d4eef8", glassAlpha: 0.34,
			emissiveHex: "#fff2b2", emissiveStrength: 4.0,
		}, nil
	default:
		return "", dockThemePalette{}, fmt.Errorf("scene: unsupported dock theme %q (want one of: %s)", theme, strings.Join(DockThemes(), ", "))
	}
}

type resolvedDockSpec struct {
	dockType   string
	theme      string
	palette    dockThemePalette
	length     float64
	width      float64
	deckHeight float64
	waterDepth float64
	scale      float64
	seed       int64
}

func resolveDockSpec(spec DockSpec) (resolvedDockSpec, error) {
	dType := strings.ToLower(strings.TrimSpace(spec.Type))
	if dType == "" {
		dType = DefaultDockType
	}
	valid := false
	for _, t := range DockTypes() {
		if dType == t {
			valid = true
			break
		}
	}
	if !valid {
		return resolvedDockSpec{}, fmt.Errorf("scene: unsupported dock type %q (want one of: %s)", spec.Type, strings.Join(DockTypes(), ", "))
	}

	theme, palette, err := resolveDockTheme(spec.Theme)
	if err != nil {
		return resolvedDockSpec{}, err
	}

	length := spec.Length
	if length == 0 {
		length = DefaultDockLength
	}
	if !sceneprop.IsPositiveFinite(length) || length < 1.5 {
		return resolvedDockSpec{}, fmt.Errorf("scene: dock length must be >= 1.5m, got %v", spec.Length)
	}

	width := spec.Width
	if width == 0 {
		width = DefaultDockWidth
	}
	if !sceneprop.IsPositiveFinite(width) || width < 1.0 {
		return resolvedDockSpec{}, fmt.Errorf("scene: dock width must be >= 1.0m, got %v", spec.Width)
	}

	deckHeight := spec.DeckHeight
	if deckHeight == 0 {
		deckHeight = DefaultDockDeckHeight
	}
	if !sceneprop.IsPositiveFinite(deckHeight) || deckHeight < 0.2 {
		return resolvedDockSpec{}, fmt.Errorf("scene: dock deck-height must be >= 0.2m, got %v", spec.DeckHeight)
	}

	waterDepth := spec.WaterDepth
	if waterDepth == 0 {
		waterDepth = DefaultDockWaterDepth
	}
	if !sceneprop.IsPositiveFinite(waterDepth) || waterDepth < 0.2 {
		return resolvedDockSpec{}, fmt.Errorf("scene: dock water-depth must be >= 0.2m, got %v", spec.WaterDepth)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultDockScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedDockSpec{}, fmt.Errorf("scene: dock scale must be positive, got %v", spec.Scale)
	}

	return resolvedDockSpec{
		dockType:   dType,
		theme:      theme,
		palette:    palette,
		length:     length,
		width:      width,
		deckHeight: deckHeight,
		waterDepth: waterDepth,
		scale:      scale,
		seed:       spec.Seed,
	}, nil
}

// dockMeshBuilder extends bridgeMeshBuilder with waterfront/maritime geometric primitives.
type dockMeshBuilder struct {
	BridgeMeshBuilder
}

// dockPartBuilders groups the 6 PBR material slot mesh builders for one scene node.
type dockPartBuilders struct {
	deck     dockMeshBuilder
	structM  dockMeshBuilder
	accent   dockMeshBuilder
	metal    dockMeshBuilder
	glass    dockMeshBuilder
	emissive dockMeshBuilder
}

func (p *dockPartBuilders) scaleAll(s float64) {
	if s == 1.0 {
		return
	}
	for _, b := range []*dockMeshBuilder{&p.deck, &p.structM, &p.accent, &p.metal, &p.glass, &p.emissive} {
		b.scaleAll(s)
	}
}

func (b *dockMeshBuilder) scaleAll(s float64) {
	sf := float32(s)
	for i := range b.Pos {
		b.Pos[i].X *= sf
		b.Pos[i].Y *= sf
		b.Pos[i].Z *= sf
	}
	for i := range b.Uv {
		b.Uv[i].X *= sf
		b.Uv[i].Y *= sf
	}
}

// addTaperedCylinder emits a vertical frustum or cylinder centered at (cx, cz) from y0 to y1
// with bottom radius r0 and top radius r1, smooth radial normals, world-scale UVs, and optional caps.
func (b *dockMeshBuilder) addTaperedCylinder(cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if y1 <= y0+1e-9 || segs < 3 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	dy := y1 - y0
	dr := r1 - r0
	slant := math.Hypot(dy, dr)
	nr := dy / slant
	ny := -dr / slant
	avgCirc := math.Pi * (r0 + r1)

	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p1 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p2 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p3 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

		n0 := math3d.Vec3{X: float32(nr * c0), Y: float32(ny), Z: float32(nr * s0)}
		n1 := math3d.Vec3{X: float32(nr * c1), Y: float32(ny), Z: float32(nr * s1)}
		u0 := float32(avgCirc * float64(i) / float64(segs))
		u1 := float32(avgCirc * float64(i+1) / float64(segs))
		v1 := float32(slant)

		base := uint32(len(b.Pos))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
			math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
		)
		b.Nrm = append(b.Nrm, n0, n1, n1, n0)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: u0, Y: 0},
			math3d.Vec2{X: u1, Y: 0},
			math3d.Vec2{X: u1, Y: v1},
			math3d.Vec2{X: u0, Y: v1},
		)
		b.Idx = append(b.Idx, base, base+2, base+1, base, base+3, base+2)

		if capBottom && r0 > 1e-9 {
			b.AddTri([3]float64{cx, y0, cz}, p0, p1, [3]float64{0, -1, 0})
		}
		if capTop && r1 > 1e-9 {
			b.AddTri([3]float64{cx, y1, cz}, p2, p3, [3]float64{0, 1, 0})
		}
	}
}

// addCatenaryChain emits a multi-segment sagging chain/rope between p0 and p1 with mid-span sag.
func (b *dockMeshBuilder) addCatenaryChain(p0, p1 [3]float64, sag, r float64, segs, tubeSegs int) {
	if segs < 2 {
		segs = 2
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		// Parabolic approximation to catenary with zero offset at t=0 and t=1, peak sag at t=0.5.
		drop := 4.0 * sag * t * (1.0 - t)
		cur := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t - drop,
			p0[2] + (p1[2]-p0[2])*t,
		}
		b.AddTube(prev, cur, r, tubeSegs)
		prev = cur
	}
}

// addCleat emits a cast-iron maritime horn cleat resting at y on (cx, cz), rotated around Y by rotY.
func (b *dockMeshBuilder) addCleat(cx, y, cz, rotY, s float64) {
	c, sn := math.Cos(rotY), math.Sin(rotY)
	ax := [3]float64{c, 0, sn}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{-sn, 0, c}

	// Baseplate
	b.AddOrientedBox([3]float64{cx, y + 0.015*s, cz}, ax, ay, az, 0.24*s, 0.03*s, 0.11*s)
	// Two riser posts
	for _, ox := range []float64{-0.055 * s, 0.055 * s} {
		px := cx + ax[0]*ox
		pz := cz + ax[2]*ox
		b.AddOrientedBox([3]float64{px, y + 0.065*s, pz}, ax, ay, az, 0.045*s, 0.08*s, 0.065*s)
	}
	// Top horn bar
	b.AddOrientedBox([3]float64{cx, y + 0.115*s, cz}, ax, ay, az, 0.42*s, 0.045*s, 0.07*s)
}

// addBollard emits a heavy cast-iron mooring bollard with bolted baseplate, waist, and flared cap.
func (b *dockMeshBuilder) addBollard(cx, y, cz, s float64) {
	// Square bolted baseplate
	bp := 0.24 * s
	b.AddBox(cx-bp, cx+bp, y, y+0.045*s, cz-bp, cz+bp)
	// Tapered cylindrical body
	b.addTaperedCylinder(cx, cz, y+0.045*s, y+0.34*s, 0.145*s, 0.115*s, 12, false, false)
	// Flared mushroom lip
	b.addTaperedCylinder(cx, cz, y+0.34*s, y+0.42*s, 0.115*s, 0.165*s, 12, false, false)
	// Domed cap
	b.addTaperedCylinder(cx, cz, y+0.42*s, y+0.47*s, 0.165*s, 0.10*s, 12, false, true)
	// Cross horn bar
	b.AddBox(cx-0.21*s, cx+0.21*s, y+0.24*s, y+0.30*s, cz-0.045*s, cz+0.045*s)
}

// addCargoCrate emits a framed timber cargo crate with corner battens and a diagonal brace.
func addCargoCrate(woodB, trimB *dockMeshBuilder, cx, yBase, cz, sx, sy, sz, rotY float64) {
	c, sn := math.Cos(rotY), math.Sin(rotY)
	ax := [3]float64{c, 0, sn}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{-sn, 0, c}

	// Inner crate body
	woodB.AddOrientedBox([3]float64{cx, yBase + sy*0.5, cz}, ax, ay, az, sx*0.92, sy*0.94, sz*0.92)
	// Corner frame posts
	frameT := min(sx, sz) * 0.09
	for _, ix := range []float64{-0.5, 0.5} {
		for _, iz := range []float64{-0.5, 0.5} {
			px := cx + ax[0]*ix*(sx-frameT) + az[0]*iz*(sz-frameT)
			pz := cz + ax[2]*ix*(sx-frameT) + az[2]*iz*(sz-frameT)
			trimB.AddOrientedBox([3]float64{px, yBase + sy*0.5, pz}, ax, ay, az, frameT, sy, frameT)
		}
	}
	// Top and bottom horizontal trim rails
	for _, iy := range []float64{frameT * 0.5, sy - frameT*0.5} {
		for _, iz := range []float64{-0.5, 0.5} {
			px := cx + az[0]*iz*(sz-frameT)
			pz := cz + az[2]*iz*(sz-frameT)
			trimB.AddOrientedBox([3]float64{px, yBase + iy, pz}, ax, ay, az, sx, frameT, frameT)
		}
		for _, ix := range []float64{-0.5, 0.5} {
			px := cx + ax[0]*ix*(sx-frameT)
			pz := cz + ax[2]*ix*(sx-frameT)
			trimB.AddOrientedBox([3]float64{px, yBase + iy, pz}, ax, ay, az, frameT, frameT, sz)
		}
	}
}

// addDockLanternPost emits a waterside timber/iron lantern post with hanging arm, glass cage, and glowing core.
func addDockLanternPost(p *dockPartBuilders, cx, yBase, cz, postH, armDirX float64) {
	// Vertical post
	p.structM.addTaperedCylinder(cx, cz, yBase, yBase+postH, 0.085, 0.065, 8, true, true)
	// Top cap
	p.metal.AddBox(cx-0.09, cx+0.09, yBase+postH, yBase+postH+0.05, cz-0.09, cz+0.09)
	// Horizontal arm extending inward/outward along armDirX
	armLen := 0.52
	armY := yBase + postH - 0.16
	x0, x1 := cx, cx+armDirX*armLen
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	p.metal.AddBox(x0, x1, armY-0.03, armY+0.03, cz-0.03, cz+0.03)
	// Diagonal knee bracket
	p.metal.AddBeamBetween([3]float64{cx, armY - 0.32, cz}, [3]float64{cx + armDirX*armLen*0.65, armY, cz}, 0.035, 0.035)
	// Hanging chain
	lx := cx + armDirX*(armLen-0.06)
	p.metal.AddTube([3]float64{lx, armY - 0.03, cz}, [3]float64{lx, armY - 0.20, cz}, 0.015, 6)
	// Lantern cap & base
	lanTop := armY - 0.20
	lanBot := lanTop - 0.28
	p.metal.addTaperedCylinder(lx, cz, lanTop-0.05, lanTop+0.04, 0.13, 0.04, 8, true, true)
	p.metal.addTaperedCylinder(lx, cz, lanBot-0.03, lanBot+0.02, 0.10, 0.11, 8, true, true)
	// Glass housing
	p.glass.addTaperedCylinder(lx, cz, lanBot+0.02, lanTop-0.05, 0.095, 0.115, 8, false, false)
	// Glowing flame/filament core
	p.emissive.addTaperedCylinder(lx, cz, lanBot+0.05, lanTop-0.09, 0.055, 0.04, 8, true, true)
}

// addDeckPlanks emits a row of individual deck planks along Z from z0 to z1 across [x0, x1] with top at yTop.
func addDeckPlanks(deckB *dockMeshBuilder, x0, x1, yTop, z0, z1, plankT float64, rng *sceneprop.PropRNG) {
	spanZ := z1 - z0
	if spanZ <= 0.05 || x1 <= x0+0.05 {
		return
	}
	plankPitch := 0.26
	count := max(2, int(math.Round(spanZ/plankPitch)))
	actualPitch := spanZ / float64(count)
	gap := min(0.022, actualPitch*0.10)
	for i := range count {
		pz0 := z0 + float64(i)*actualPitch + gap*0.5
		pz1 := z0 + float64(i+1)*actualPitch - gap*0.5
		jitterY := (rng.Float64() - 0.5) * 0.012
		jitterX := (rng.Float64() - 0.5) * 0.018
		deckB.AddBox(x0+jitterX, x1+jitterX, yTop-plankT+jitterY, yTop+jitterY, pz0, pz1)
	}
}

// addDeckPlanksAlongX emits individual deck planks spanning Z from [z0, z1] stepped along X from x0 to x1.
func addDeckPlanksAlongX(deckB *dockMeshBuilder, x0, x1, yTop, z0, z1, plankT float64, rng *sceneprop.PropRNG) {
	spanX := x1 - x0
	if spanX <= 0.05 || z1 <= z0+0.05 {
		return
	}
	plankPitch := 0.26
	count := max(2, int(math.Round(spanX/plankPitch)))
	actualPitch := spanX / float64(count)
	gap := min(0.022, actualPitch*0.10)
	for i := range count {
		px0 := x0 + float64(i)*actualPitch + gap*0.5
		px1 := x0 + float64(i+1)*actualPitch - gap*0.5
		jitterY := (rng.Float64() - 0.5) * 0.012
		jitterZ := (rng.Float64() - 0.5) * 0.018
		deckB.AddBox(px0, px1, yTop-plankT+jitterY, yTop+jitterY, z0+jitterZ, z1+jitterZ)
	}
}

// buildDockPier constructs a straight weathered timber pier on submerged pilings with
// cross-bracing, stringers, mooring cleats, rope bollards, and a waterside lantern post.
func buildDockPier(p *dockPartBuilders, spec resolvedDockSpec, rng *sceneprop.PropRNG) {
	L := spec.length
	W := spec.width
	H := spec.deckHeight
	D := spec.waterDepth
	halfL := L * 0.5
	halfW := W * 0.5
	plankT := 0.09
	stringerH := 0.18
	stringerW := 0.14
	pilingR := scenescatter.ClampFloat(W*0.055, 0.11, 0.19)

	// Longitudinal stringers beneath deck planks
	stringerY1 := H - plankT
	stringerY0 := stringerY1 - stringerH
	nStringers := max(3, int(math.Round(W/0.95))+1)
	for i := range nStringers {
		t := float64(i) / float64(nStringers-1)
		sx := -halfW + 0.20 + t*(W-0.40)
		p.structM.AddBox(sx-stringerW*0.5, sx+stringerW*0.5, stringerY0, stringerY1, -halfL+0.12, halfL-0.12)
	}

	// Deck planks
	addDeckPlanks(&p.deck, -halfW, halfW, H, -halfL, halfL, plankT, rng)

	// Edge curb rails along both sides
	curbH := 0.11
	curbW := 0.12
	p.accent.AddBox(-halfW, -halfW+curbW, H, H+curbH, -halfL, halfL)
	p.accent.AddBox(halfW-curbW, halfW, H, H+curbH, -halfL, halfL)
	// End bull-rail at far end (+Z)
	p.accent.AddBox(-halfW, halfW, H, H+curbH, halfL-curbW, halfL)

	// Submerged piling bents along Z with cross-bracing and transverse cap beams
	bents := max(2, int(math.Round(L/2.4))+1)
	pileX := halfW - pilingR - 0.14
	for i := range bents {
		t := float64(i) / float64(bents-1)
		z := -halfL + 0.35 + t*(L-0.70)

		// Transverse pile cap beam
		p.structM.AddBox(-halfW+0.06, halfW-0.06, stringerY0-0.18, stringerY0, z-0.11, z+0.11)

		// Left and right pilings extending cleanly down to -waterDepth
		isMooringBent := (i == bents-1) || (i > 0 && i%2 == 0)
		for _, side := range []float64{-1, 1} {
			px := side * pileX
			topY := stringerY0
			if isMooringBent {
				topY = H + 0.62 + (rng.Float64()-0.5)*0.08
			}
			p.structM.addTaperedCylinder(px, z, -D, topY, pilingR*1.06, pilingR*0.95, 10, true, true)
			// Iron banding collar + rope wraps on mooring pilings
			if isMooringBent {
				p.metal.addTaperedCylinder(px, z, topY-0.10, topY-0.04, pilingR*1.02, pilingR*1.02, 10, false, false)
				for rIdx := range 3 {
					ry := H + 0.24 + float64(rIdx)*0.055
					p.accent.AddTorus([3]float64{px, ry, z}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, pilingR+0.025, 0.024, 12, 6)
				}
			}
		}

		// Center piling for wider piers
		if W >= 3.8 {
			p.structM.addTaperedCylinder(0, z, -D, stringerY0, pilingR, pilingR*0.95, 10, true, true)
		}

		// Cross-bracing X-beams between left and right pilings across tidal zone
		braceTop := stringerY0 - 0.06
		braceBot := max(-D+0.35, -D*0.55)
		p.structM.AddBeamBetween([3]float64{-pileX, braceBot, z}, [3]float64{pileX, braceTop, z}, 0.09, 0.13)
		p.structM.AddBeamBetween([3]float64{pileX, braceBot, z}, [3]float64{-pileX, braceTop, z}, 0.09, 0.13)

		// Mooring cleats along outer deck edge on intermediate bents
		if !isMooringBent {
			p.metal.addCleat(-halfW+0.26, H, z, math.Pi*0.5, 1.0)
			p.metal.addCleat(halfW-0.26, H, z, math.Pi*0.5, 1.0)
		}
	}

	// Longitudinal sway braces between adjacent bents on outer pilings
	for i := range bents - 1 {
		z0 := -halfL + 0.35 + (float64(i)/float64(bents-1))*(L-0.70)
		z1 := -halfL + 0.35 + (float64(i+1)/float64(bents-1))*(L-0.70)
		yTop := stringerY0 - 0.10
		yBot := max(-D+0.45, -0.45)
		for _, side := range []float64{-1, 1} {
			px := side * pileX
			p.structM.AddBeamBetween([3]float64{px, yBot, z0}, [3]float64{px, yTop, z1}, 0.08, 0.11)
		}
	}

	// Waterside lantern post at the far corner (+X, +Z)
	addDockLanternPost(p, halfW-0.26, H, halfL-0.38, 2.25, -1.0)
}

// buildDockL constructs an L-shaped harbor quay/jetty with boarding steps down to waterline
// and cargo crate stacks.
func buildDockL(p *dockPartBuilders, spec resolvedDockSpec, rng *sceneprop.PropRNG) {
	L := spec.length
	W := spec.width
	H := spec.deckHeight
	D := spec.waterDepth
	halfL := L * 0.5
	halfW := W * 0.5
	plankT := 0.09
	stringerH := 0.18
	stringerY1 := H - plankT
	stringerY0 := stringerY1 - stringerH
	pilingR := scenescatter.ClampFloat(W*0.055, 0.11, 0.18)

	// Main arm along Z: X in [-halfW, halfW], Z in [-halfL, halfL]
	addDeckPlanks(&p.deck, -halfW, halfW, H, -halfL, halfL, plankT, rng)
	p.structM.AddBox(-halfW+0.18, -halfW+0.32, stringerY0, stringerY1, -halfL+0.1, halfL-0.1)
	p.structM.AddBox(halfW-0.32, halfW-0.18, stringerY0, stringerY1, -halfL+0.1, halfL-0.1)
	p.structM.AddBox(-0.07, 0.07, stringerY0, stringerY1, -halfL+0.1, halfL-0.1)

	// Perpendicular L-return wing extending in +X at the +Z end
	wingW := scenescatter.ClampFloat(W*0.88, 1.4, W)
	wingLen := max(W*1.25, L*0.46)
	wz0 := halfL - wingW
	wz1 := halfL
	wx0 := halfW
	wx1 := halfW + wingLen

	addDeckPlanksAlongX(&p.deck, wx0, wx1, H, wz0, wz1, plankT, rng)
	// Wing stringers
	p.structM.AddBox(wx0, wx1-0.1, stringerY0, stringerY1, wz0+0.18, wz0+0.32)
	p.structM.AddBox(wx0, wx1-0.1, stringerY0, stringerY1, wz1-0.32, wz1-0.18)
	p.structM.AddBox(wx0, wx1-0.1, stringerY0, stringerY1, (wz0+wz1)*0.5-0.07, (wz0+wz1)*0.5+0.07)

	// Curbs around outer perimeter
	curbH := 0.11
	curbW := 0.11
	p.accent.AddBox(-halfW, -halfW+curbW, H, H+curbH, -halfL, halfL)
	p.accent.AddBox(-halfW, wx1, H, H+curbH, halfL-curbW, halfL)
	p.accent.AddBox(wx1-curbW, wx1, H, H+curbH, wz0, halfL)

	// Submerged pilings + cross-bracing along main arm
	mainBents := max(2, int(math.Round(L/2.3))+1)
	pileX := halfW - pilingR - 0.12
	for i := range mainBents {
		t := float64(i) / float64(mainBents-1)
		z := -halfL + 0.35 + t*(L-0.70)
		p.structM.AddBox(-halfW+0.08, halfW-0.08, stringerY0-0.16, stringerY0, z-0.10, z+0.10)
		for _, side := range []float64{-1, 1} {
			px := side * pileX
			topY := stringerY0
			if i == mainBents-1 && side < 0 {
				topY = H + 0.58
			}
			p.structM.addTaperedCylinder(px, z, -D, topY, pilingR*1.05, pilingR*0.95, 10, true, true)
		}
		braceBot := max(-D+0.35, -D*0.50)
		p.structM.AddBeamBetween([3]float64{-pileX, braceBot, z}, [3]float64{pileX, stringerY0 - 0.06, z}, 0.085, 0.12)
		p.structM.AddBeamBetween([3]float64{pileX, braceBot, z}, [3]float64{-pileX, stringerY0 - 0.06, z}, 0.085, 0.12)
	}

	// Submerged pilings + cross-bracing along L-wing
	wingBents := max(2, int(math.Round(wingLen/2.1))+1)
	for i := 1; i < wingBents; i++ {
		t := float64(i) / float64(wingBents-1)
		x := wx0 + 0.25 + t*(wingLen-0.55)
		p.structM.AddBox(x-0.10, x+0.10, stringerY0-0.16, stringerY0, wz0+0.08, wz1-0.08)
		for _, pz := range []float64{wz0 + pilingR + 0.14, wz1 - pilingR - 0.14} {
			topY := stringerY0
			if i == wingBents-1 {
				topY = H + 0.58
			}
			p.structM.addTaperedCylinder(x, pz, -D, topY, pilingR*1.05, pilingR*0.95, 10, true, true)
		}
		braceBot := max(-D+0.35, -D*0.50)
		p.structM.AddBeamBetween([3]float64{x, braceBot, wz0 + 0.25}, [3]float64{x, stringerY0 - 0.06, wz1 - 0.25}, 0.085, 0.12)
		p.structM.AddBeamBetween([3]float64{x, braceBot, wz1 - 0.25}, [3]float64{x, stringerY0 - 0.06, wz0 + 0.25}, 0.085, 0.12)
	}

	// Boarding steps descending from inner-corner edge of L-wing (wz0) down to waterline (y = 0.04)
	stepW := scenescatter.ClampFloat(wingLen*0.36, 0.9, 1.5)
	stepX0 := wx0 + 0.35
	stepX1 := min(wx1-0.35, stepX0+stepW)
	nSteps := max(3, int(math.Round(H/0.24)))
	stepRun := 0.28
	stepRise := (H - 0.06) / float64(nSteps)
	for i := range nSteps {
		sy := H - float64(i+1)*stepRise
		sz1 := wz0 - float64(i)*stepRun
		sz0 := sz1 - stepRun
		p.deck.AddBox(stepX0, stepX1, sy-0.06, sy, sz0, sz1)
	}
	// Inclined stair stringers & handrail extending slightly below waterline
	totalRun := float64(nSteps) * stepRun
	for _, sx := range []float64{stepX0 + 0.05, stepX1 - 0.05} {
		p.structM.AddBeamBetween([3]float64{sx, H - 0.12, wz0}, [3]float64{sx, -0.22, wz0 - totalRun - 0.15}, 0.07, 0.16)
	}
	// Outer stair handrail
	railX := stepX1 - 0.04
	p.structM.addTaperedCylinder(railX, wz0-0.04, H, H+0.88, 0.045, 0.04, 8, false, true)
	p.structM.addTaperedCylinder(railX, wz0-totalRun, 0.04, 0.92, 0.045, 0.04, 8, true, true)
	p.accent.AddBeamBetween([3]float64{railX, H + 0.84, wz0 - 0.04}, [3]float64{railX, 0.88, wz0 - totalRun}, 0.055, 0.065)

	// Cargo crate stacks on the outer L-corner
	crateBaseX := halfW + wingLen*0.58
	crateBaseZ := wz0 + wingW*0.58
	addCargoCrate(&p.accent, &p.structM, crateBaseX, H, crateBaseZ, 0.86, 0.78, 0.86, 0.12)
	addCargoCrate(&p.accent, &p.structM, crateBaseX-0.92, H, crateBaseZ+0.08, 0.74, 0.68, 0.74, -0.18)
	addCargoCrate(&p.accent, &p.structM, crateBaseX-0.38, H+0.78, crateBaseZ-0.04, 0.64, 0.58, 0.64, 0.34)

	// Mooring bollards and cleats
	p.metal.addBollard(wx1-0.38, H, wz0+0.36, 0.95)
	p.metal.addBollard(-halfW+0.38, H, halfL-0.38, 0.95)
	p.metal.addCleat(-halfW+0.26, H, 0, math.Pi*0.5, 1.0)
	p.metal.addCleat(wx1-0.26, H, wz1-0.38, 0, 1.0)

	// Corner lantern post
	addDockLanternPost(p, -halfW+0.26, H, halfL-0.35, 2.2, 1.0)
}

// buildDockBoathouse constructs a stilted timber waterside boathouse with an open central
// boat slipway at waterline Y = 0, side catwalks, timber walls, and a pitched gable roof.
func buildDockBoathouse(p *dockPartBuilders, spec resolvedDockSpec, rng *sceneprop.PropRNG) {
	L := max(spec.length, 5.5)
	W := max(spec.width, 4.6)
	H := spec.deckHeight
	D := spec.waterDepth
	halfL := L * 0.5
	halfW := W * 0.5
	plankT := 0.09
	stringerH := 0.18
	stringerY1 := H - plankT
	stringerY0 := stringerY1 - stringerH
	pilingR := 0.14

	// Central open boat slipway width (~48% of total width)
	slipHalfW := scenescatter.ClampFloat(W*0.26, 1.1, W*0.32)
	rearDeckZ := -halfL + scenescatter.ClampFloat(L*0.22, 1.2, 2.2)

	// Left & right side walkways flanking the open boat slipway
	addDeckPlanks(&p.deck, -halfW, -slipHalfW, H, rearDeckZ, halfL, plankT, rng)
	addDeckPlanks(&p.deck, slipHalfW, halfW, H, rearDeckZ, halfL, plankT, rng)
	// Rear bulkhead walkway connecting left and right sides
	addDeckPlanks(&p.deck, -halfW, halfW, H, -halfL, rearDeckZ, plankT, rng)

	// Stringers under side catwalks and rear bulkhead
	for _, xPair := range [][2]float64{{-halfW + 0.18, -slipHalfW - 0.14}, {slipHalfW + 0.14, halfW - 0.18}} {
		for _, sx := range xPair {
			p.structM.AddBox(sx-0.07, sx+0.07, stringerY0, stringerY1, -halfL+0.1, halfL-0.1)
		}
	}
	p.structM.AddBox(-halfW+0.1, halfW-0.1, stringerY0, stringerY1, rearDeckZ-0.16, rearDeckZ)
	p.structM.AddBox(-halfW+0.1, halfW-0.1, stringerY0, stringerY1, -halfL+0.1, -halfL+0.26)

	// Submerged pilings along outer and inner slipway edges
	bents := max(3, int(math.Round(L/2.2))+1)
	for i := range bents {
		t := float64(i) / float64(bents-1)
		z := -halfL + 0.30 + t*(L-0.60)
		// Outer pilings + inner slipway pilings
		for _, px := range []float64{-halfW + 0.22, -slipHalfW - 0.14, slipHalfW + 0.14, halfW - 0.22} {
			p.structM.addTaperedCylinder(px, z, -D, stringerY0, pilingR*1.05, pilingR*0.95, 10, true, true)
		}
		// Side catwalk cap beams & cross-braces (keeping central slipway completely clear for boats!)
		braceBot := max(-D+0.35, -D*0.50)
		for _, pair := range [][2]float64{{-halfW + 0.22, -slipHalfW - 0.14}, {slipHalfW + 0.14, halfW - 0.22}} {
			p.structM.AddBox(pair[0]-0.08, pair[1]+0.08, stringerY0-0.15, stringerY0, z-0.09, z+0.09)
			p.structM.AddBeamBetween([3]float64{pair[0], braceBot, z}, [3]float64{pair[1], stringerY0 - 0.05, z}, 0.075, 0.10)
		}
	}

	// Timber wall framing and siding (side walls and rear wall; front +Z is open boat entry!)
	wallH := scenescatter.ClampFloat(W*0.52, 2.5, 3.6)
	eaveY := H + wallH
	wallT := 0.14

	// Vertical wall posts along left and right sides
	for i := range bents {
		t := float64(i) / float64(bents-1)
		z := -halfL + 0.22 + t*(L-0.44)
		for _, side := range []float64{-1, 1} {
			px := side * (halfW - 0.16)
			p.structM.AddBox(px-0.09, px+0.09, H, eaveY, z-0.09, z+0.09)
		}
	}
	// Side walls with recessed window opening in middle
	for _, side := range []float64{-1, 1} {
		x0 := side*(halfW-wallT) - wallT*0.5
		x1 := x0 + wallT
		if side < 0 {
			x0, x1 = -halfW+0.06, -halfW+0.06+wallT
		} else {
			x0, x1 = halfW-0.06-wallT, halfW-0.06
		}
		// Lower wainscoting
		p.accent.AddBox(x0, x1, H, H+wallH*0.42, -halfL+0.12, halfL-0.12)
		// Upper wall header
		p.accent.AddBox(x0, x1, H+wallH*0.76, eaveY, -halfL+0.12, halfL-0.12)
		// Fore and aft wall piers around window band
		winHalfZ := L * 0.18
		p.accent.AddBox(x0, x1, H+wallH*0.42, H+wallH*0.76, -halfL+0.12, -winHalfZ)
		p.accent.AddBox(x0, x1, H+wallH*0.42, H+wallH*0.76, winHalfZ, halfL-0.12)
		// Window glass + mullion
		gxMid := (x0 + x1) * 0.5
		p.glass.AddBox(gxMid-0.02, gxMid+0.02, H+wallH*0.44, H+wallH*0.74, -winHalfZ, winHalfZ)
		p.structM.AddBox(x0-0.02, x1+0.02, H+wallH*0.42, H+wallH*0.47, -winHalfZ-0.05, winHalfZ+0.05)
		p.structM.AddBox(x0-0.02, x1+0.02, H+wallH*0.72, H+wallH*0.77, -winHalfZ-0.05, winHalfZ+0.05)
	}
	// Rear wall (-Z)
	p.accent.AddBox(-halfW+0.12, halfW-0.12, H, eaveY, -halfL+0.08, -halfL+0.08+wallT)

	// Top wall plates and front boat-entry header beam
	p.structM.AddBox(-halfW+0.04, -halfW+0.24, eaveY-0.14, eaveY+0.04, -halfL, halfL)
	p.structM.AddBox(halfW-0.24, halfW-0.04, eaveY-0.14, eaveY+0.04, -halfL, halfL)
	p.structM.AddBox(-halfW+0.06, halfW-0.06, eaveY-0.16, eaveY+0.04, halfL-0.22, halfL-0.04)

	// Pitched gable roof
	roofPitchH := W * 0.34
	ridgeY := eaveY + roofPitchH
	overhangX := 0.38
	overhangZ := 0.42
	roofThick := 0.12

	// Ridge beam
	p.structM.AddBox(-0.08, 0.08, ridgeY-0.16, ridgeY+0.02, -halfL-overhangZ, halfL+overhangZ)

	// Left and right pitched roof slopes as oriented slabs
	slopeRun := halfW + overhangX
	slopeRise := roofPitchH + (overhangX/halfW)*roofPitchH
	slopeLen := math.Hypot(slopeRun, slopeRise)
	slopeAngle := math.Atan2(slopeRise, slopeRun)
	eaveDropY := eaveY - (overhangX/halfW)*roofPitchH

	for _, side := range []float64{-1, 1} {
		// Slope tangent from ridge down to eave
		tx := side * math.Cos(slopeAngle)
		ty := -math.Sin(slopeAngle)
		// Outward roof normal
		nx := side * math.Sin(slopeAngle)
		ny := math.Cos(slopeAngle)
		midX := side * slopeRun * 0.5
		midY := (ridgeY+eaveDropY)*0.5 + roofThick*0.5
		p.accent.AddOrientedBox(
			[3]float64{midX, midY, 0},
			[3]float64{tx, ty, 0},
			[3]float64{nx, ny, 0},
			[3]float64{0, 0, 1},
			slopeLen, roofThick, L+2*overhangZ,
		)
	}

	// Front and rear gable triangular infills
	for _, gz := range []float64{-halfL + 0.15, halfL - 0.13} {
		// Approximate gable triangle with stepped horizontal courses
		steps := 5
		for s := range steps {
			t0 := float64(s) / float64(steps)
			t1 := float64(s+1) / float64(steps)
			y0 := eaveY + t0*roofPitchH
			y1 := eaveY + t1*roofPitchH
			hw := halfW * (1.0 - (t0+t1)*0.5)
			if hw > 0.08 {
				p.structM.AddBox(-hw, hw, y0, y1, gz-0.06, gz+0.06)
			}
		}
	}

	// Hanging front entry lantern at gable peak (+Z)
	lanZ := halfL + overhangZ*0.55
	lanTop := ridgeY - 0.35
	p.metal.AddTube([3]float64{0, ridgeY - 0.14, lanZ}, [3]float64{0, lanTop, lanZ}, 0.018, 6)
	p.metal.addTaperedCylinder(0, lanZ, lanTop-0.05, lanTop+0.04, 0.15, 0.05, 8, true, true)
	p.glass.addTaperedCylinder(0, lanZ, lanTop-0.30, lanTop-0.05, 0.11, 0.13, 8, false, false)
	p.emissive.addTaperedCylinder(0, lanZ, lanTop-0.27, lanTop-0.08, 0.065, 0.05, 8, true, true)

	// Interior mooring cleats along slipway edges
	for _, zOff := range []float64{rearDeckZ + 0.6, halfL - 0.7} {
		p.metal.addCleat(-slipHalfW-0.18, H, zOff, math.Pi*0.5, 0.9)
		p.metal.addCleat(slipHalfW+0.18, H, zOff, math.Pi*0.5, 0.9)
	}
}

// buildDockLighthouse constructs a tapered striped masonry lighthouse on a submerged
// foundation plinth with gallery walkway railing, glass lantern room, and glowing
// rotating Fresnel beacon core on a child node.
func buildDockLighthouse(baseP, beaconP *dockPartBuilders, spec resolvedDockSpec) (beaconPivotY float64) {
	H := spec.deckHeight
	D := spec.waterDepth
	baseR := scenescatter.ClampFloat(spec.width*0.52, 1.3, 3.0)
	towerH := max(spec.length*1.35, 9.0)
	topR := baseR * 0.54
	segs := 20

	// Submerged masonry foundation plinth extending cleanly down to -waterDepth
	plinthR := baseR * 1.24
	baseP.structM.addTaperedCylinder(0, 0, -D, H, plinthR*1.08, plinthR, segs, true, true)
	// Coping ring at deckHeight
	baseP.deck.addTaperedCylinder(0, 0, H-0.10, H+0.08, plinthR*1.03, plinthR*1.03, segs, false, true)

	// Tapered striped masonry tower shaft (6 alternating bands of structure + accent)
	nBands := 6
	for i := range nBands {
		t0 := float64(i) / float64(nBands)
		t1 := float64(i+1) / float64(nBands)
		y0 := H + 0.08 + t0*towerH
		y1 := H + 0.08 + t1*towerH
		r0 := baseR + (topR-baseR)*t0
		r1 := baseR + (topR-baseR)*t1
		if i%2 == 0 {
			baseP.structM.addTaperedCylinder(0, 0, y0, y1, r0, r1, segs, false, false)
		} else {
			baseP.accent.addTaperedCylinder(0, 0, y0, y1, r0, r1, segs, false, false)
		}
	}

	// Entry doorway on +Z face at base plinth
	doorW := scenescatter.ClampFloat(baseR*0.48, 0.72, 1.15)
	doorH := scenescatter.ClampFloat(towerH*0.17, 1.7, 2.2)
	baseP.metal.AddBox(-doorW*0.5, doorW*0.5, H+0.08, H+0.08+doorH, baseR-0.25, baseR+0.24)
	baseP.deck.AddBox(-doorW*0.62, doorW*0.62, H+0.08+doorH, H+0.24+doorH, baseR-0.20, baseR+0.32)

	// Recessed tower windows spiralling up the shaft
	for w := 1; w <= 3; w++ {
		t := float64(w) / 4.2
		wy := H + 0.08 + t*towerH
		wr := baseR + (topR-baseR)*t
		ang := float64(w) * 1.45
		cx := math.Cos(ang) * (wr - 0.04)
		cz := math.Sin(ang) * (wr - 0.04)
		ax := [3]float64{-math.Sin(ang), 0, math.Cos(ang)}
		ay := [3]float64{0, 1, 0}
		az := [3]float64{math.Cos(ang), 0, math.Sin(ang)}
		baseP.metal.AddOrientedBox([3]float64{cx, wy, cz}, ax, ay, az, 0.36, 0.56, 0.16)
		baseP.glass.AddOrientedBox([3]float64{cx + az[0]*0.06, wy, cz + az[2]*0.06}, ax, ay, az, 0.24, 0.44, 0.06)
	}

	// Corbelled gallery deck at top of tower
	galleryY := H + 0.08 + towerH
	galleryR := topR * 1.34
	baseP.structM.addTaperedCylinder(0, 0, galleryY-0.36, galleryY, topR, galleryR, segs, false, false)
	baseP.deck.addTaperedCylinder(0, 0, galleryY, galleryY+0.16, galleryR, galleryR, segs, false, true)

	// Gallery walkway railing (stanchions + double circumferential handrail)
	railR := galleryR - 0.08
	railY0 := galleryY + 0.16
	railH := 0.96
	nPosts := 12
	for i := range nPosts {
		a0 := 2.0 * math.Pi * float64(i) / float64(nPosts)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(nPosts)
		p0 := [3]float64{railR * math.Cos(a0), railY0, railR * math.Sin(a0)}
		p1 := [3]float64{railR * math.Cos(a1), railY0, railR * math.Sin(a1)}
		baseP.metal.AddTube(p0, [3]float64{p0[0], railY0 + railH, p0[2]}, 0.026, 6)
		baseP.metal.AddTube([3]float64{p0[0], railY0 + railH, p0[2]}, [3]float64{p1[0], railY0 + railH, p1[2]}, 0.028, 6)
		baseP.metal.AddTube([3]float64{p0[0], railY0 + railH*0.52, p0[2]}, [3]float64{p1[0], railY0 + railH*0.52, p1[2]}, 0.020, 6)
	}

	// Lantern room pedestal wall + translucent glass enclosure + metal mullions
	lanR := topR * 0.84
	lanWallY0 := galleryY + 0.16
	lanWallY1 := lanWallY0 + 0.62
	lanGlassY1 := lanWallY1 + 1.48
	baseP.accent.addTaperedCylinder(0, 0, lanWallY0, lanWallY1, lanR, lanR, 12, false, true)
	baseP.glass.addTaperedCylinder(0, 0, lanWallY1, lanGlassY1, lanR*0.97, lanR*0.97, 12, false, false)

	// Vertical iron mullions framing the glass lantern room
	for i := range 8 {
		a := 2.0 * math.Pi * float64(i) / 8.0
		mx := lanR * math.Cos(a)
		mz := lanR * math.Sin(a)
		baseP.metal.AddTube([3]float64{mx, lanWallY1, mz}, [3]float64{mx, lanGlassY1, mz}, 0.026, 6)
	}

	// Cupola roof dome + ventilator ball + lightning finial
	baseP.metal.addTaperedCylinder(0, 0, lanGlassY1, lanGlassY1+0.12, lanR*1.08, lanR*1.04, 16, true, false)
	baseP.accent.addTaperedCylinder(0, 0, lanGlassY1+0.12, lanGlassY1+0.78, lanR*1.02, lanR*0.42, 16, false, false)
	baseP.accent.addTaperedCylinder(0, 0, lanGlassY1+0.78, lanGlassY1+1.06, lanR*0.42, 0.06, 16, false, true)
	baseP.metal.addTaperedCylinder(0, 0, lanGlassY1+1.06, lanGlassY1+1.82, 0.032, 0.012, 8, false, true)

	// Glowing rotating Fresnel beacon core placed in local coordinates of child node `beacon_core`
	beaconPivotY = (lanWallY1 + lanGlassY1) * 0.5
	coreR := lanR * 0.44
	// Mechanical turntable pedestal inside lantern room
	beaconP.metal.addTaperedCylinder(0, 0, -0.58, -0.32, coreR*0.85, coreR*0.72, 12, true, true)
	// Multi-tier glowing Fresnel lens assembly
	beaconP.emissive.addTaperedCylinder(0, 0, -0.32, -0.14, coreR*0.72, coreR, 12, true, false)
	beaconP.emissive.addTaperedCylinder(0, 0, -0.14, 0.18, coreR, coreR, 12, false, false)
	beaconP.emissive.addTaperedCylinder(0, 0, 0.18, 0.36, coreR, coreR*0.65, 12, false, true)
	// Dual directional bullseye lens drums (+Z and -Z)
	for _, zDir := range []float64{-1, 1} {
		beaconP.emissive.AddOrientedBox(
			[3]float64{0, 0.02, zDir * coreR * 0.95},
			[3]float64{1, 0, 0},
			[3]float64{0, 1, 0},
			[3]float64{0, 0, 1},
			coreR*0.72, 0.42, 0.18,
		)
	}
	return beaconPivotY
}

// buildDockCrane constructs a harbor timber/iron jib cargo crane with submerged piling
// foundation (`dock_crane_base`) and an articulated slewing jib boom & suspended hook (`crane_yaw`).
func buildDockCrane(baseP, yawP *dockPartBuilders, spec resolvedDockSpec, rng *sceneprop.PropRNG) (yawPivotY float64) {
	H := spec.deckHeight
	D := spec.waterDepth
	baseW := scenescatter.ClampFloat(spec.width, 2.4, 4.6)
	halfW := baseW * 0.5
	plankT := 0.10
	stringerY1 := H - plankT
	stringerY0 := stringerY1 - 0.22
	pilingR := 0.16

	// Submerged piling foundation + heavy quay deck platform
	addDeckPlanks(&baseP.deck, -halfW, halfW, H, -halfW, halfW, plankT, rng)
	pOff := halfW - 0.32
	for _, sx := range []float64{-pOff, pOff} {
		for _, sz := range []float64{-pOff, pOff} {
			baseP.structM.addTaperedCylinder(sx, sz, -D, stringerY0, pilingR*1.08, pilingR*0.96, 10, true, true)
		}
	}
	// Heavy under-deck cross-beams and diagonal bracing
	baseP.structM.AddBox(-halfW+0.12, halfW-0.12, stringerY0, stringerY1, -pOff-0.12, -pOff+0.12)
	baseP.structM.AddBox(-halfW+0.12, halfW-0.12, stringerY0, stringerY1, pOff-0.12, pOff+0.12)
	baseP.structM.AddBox(-pOff-0.12, -pOff+0.12, stringerY0, stringerY1, -halfW+0.12, halfW-0.12)
	baseP.structM.AddBox(pOff-0.12, pOff+0.12, stringerY0, stringerY1, -halfW+0.12, halfW-0.12)
	braceBot := max(-D+0.35, -D*0.50)
	baseP.structM.AddBeamBetween([3]float64{-pOff, braceBot, -pOff}, [3]float64{pOff, stringerY0, pOff}, 0.10, 0.14)
	baseP.structM.AddBeamBetween([3]float64{pOff, braceBot, -pOff}, [3]float64{-pOff, stringerY0, pOff}, 0.10, 0.14)

	// Circular iron slewing pedestal + turntable ring
	pedH := 0.56
	pedR := scenescatter.ClampFloat(baseW*0.30, 0.72, 1.25)
	baseP.metal.addTaperedCylinder(0, 0, H, H+pedH*0.72, pedR*1.08, pedR*0.92, 16, true, true)
	baseP.metal.addTaperedCylinder(0, 0, H+pedH*0.72, H+pedH, pedR*0.96, pedR*0.96, 16, false, true)
	// Four corner mooring cleats on quay pad
	baseP.metal.addCleat(-halfW+0.26, H, halfW-0.26, 0, 0.9)
	baseP.metal.addCleat(halfW-0.26, H, halfW-0.26, 0, 0.9)

	// Articulated `crane_yaw` local space (origin at turntable slew pivot Y = H + pedH)
	yawPivotY = H + pedH
	boomLen := scenescatter.ClampFloat(spec.length*0.72, 4.2, 10.5)
	mastH := scenescatter.ClampFloat(boomLen*0.54, 2.8, 5.2)

	// Rotating platform deck & winch housing
	yawP.metal.addTaperedCylinder(0, 0, 0, 0.16, pedR*0.92, pedR*0.92, 16, true, true)
	yawP.accent.AddBox(-0.68, 0.68, 0.16, 1.36, -1.25, 0.45)
	// Counterweight ballast block at rear (-Z)
	yawP.structM.AddBox(-0.76, 0.76, 0.24, 1.08, -1.85, -1.25)
	// Side winch drum & gear wheel
	yawP.metal.AddTube([3]float64{-0.82, 0.72, -0.35}, [3]float64{0.82, 0.72, -0.35}, 0.22, 12)

	// A-frame upright mast
	mastTop := [3]float64{0, mastH, -0.15}
	yawP.structM.AddBeamBetween([3]float64{-0.52, 0.16, 0.18}, mastTop, 0.16, 0.16)
	yawP.structM.AddBeamBetween([3]float64{0.52, 0.16, 0.18}, mastTop, 0.16, 0.16)
	yawP.structM.AddBeamBetween([3]float64{0, 0.24, -1.25}, mastTop, 0.15, 0.15)
	// Cross brace on A-frame
	yawP.metal.AddBeamBetween([3]float64{-0.28, mastH * 0.52, 0.02}, [3]float64{0.28, mastH * 0.52, 0.02}, 0.08, 0.08)

	// Inclined jib boom extending forward over +Z water
	boomAng := 0.56 // ~32 deg upward
	boomRoot := [3]float64{0, 0.45, 0.42}
	boomTip := [3]float64{0, boomRoot[1] + boomLen*math.Sin(boomAng), boomRoot[2] + boomLen*math.Cos(boomAng)}
	// Dual side chords of the jib boom
	for _, side := range []float64{-1, 1} {
		p0 := [3]float64{side * 0.34, boomRoot[1], boomRoot[2]}
		p1 := [3]float64{side * 0.14, boomTip[1], boomTip[2]}
		yawP.structM.AddBeamBetween(p0, p1, 0.14, 0.16)
	}
	// Cross-lacing struts along the jib boom
	nBays := max(4, int(math.Round(boomLen/1.1)))
	for i := 1; i < nBays; i++ {
		t := float64(i) / float64(nBays)
		hw := 0.34 + (0.14-0.34)*t
		by := boomRoot[1] + (boomTip[1]-boomRoot[1])*t
		bz := boomRoot[2] + (boomTip[2]-boomRoot[2])*t
		yawP.metal.AddBeamBetween([3]float64{-hw, by, bz}, [3]float64{hw, by, bz}, 0.07, 0.07)
	}
	// Twin steel tie-back cables from mast top to boom tip
	yawP.metal.AddTube(mastTop, [3]float64{-0.14, boomTip[1], boomTip[2]}, 0.028, 8)
	yawP.metal.AddTube(mastTop, [3]float64{0.14, boomTip[1], boomTip[2]}, 0.028, 8)

	// Top sheave pulley wheel at boom tip
	yawP.metal.AddTorus(boomTip, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.18, 0.045, 14, 6)

	// Vertical hoist cable hanging down from boom tip + pulley block + curved cast-iron cargo hook
	dropLen := scenescatter.ClampFloat(boomTip[1]*0.58, 1.4, boomTip[1]+0.2)
	blockY := boomTip[1] - dropLen
	yawP.metal.AddTube(boomTip, [3]float64{0, blockY, boomTip[2]}, 0.024, 8)
	// Pulley hook block
	yawP.accent.AddBox(-0.14, 0.14, blockY-0.28, blockY+0.04, boomTip[2]-0.12, boomTip[2]+0.12)
	// Curved J-hook below block
	hookPts := [][3]float64{
		{0, blockY - 0.28, boomTip[2]},
		{0, blockY - 0.44, boomTip[2]},
		{0, blockY - 0.56, boomTip[2] + 0.10},
		{0, blockY - 0.52, boomTip[2] + 0.24},
		{0, blockY - 0.38, boomTip[2] + 0.22},
	}
	for i := range len(hookPts) - 1 {
		yawP.metal.AddTube(hookPts[i], hookPts[i+1], 0.036, 8)
	}
	return yawPivotY
}

// buildDockBuoy constructs a floating steel navigation channel buoy straddling waterline Y = 0,
// with submerged ballast keel & mooring anchor chain down to -waterDepth, tapered lattice
// beacon frame, daymark bands, and glowing top navigation light.
func buildDockBuoy(p *dockPartBuilders, spec resolvedDockSpec) {
	H := spec.deckHeight
	D := spec.waterDepth
	hullR := scenescatter.ClampFloat(spec.width*0.30, 0.65, 1.45)
	segs := 16

	// Submerged hull draft & counterweight keel tube
	draft := min(D*0.42, hullR*0.95)
	freeboard := scenescatter.ClampFloat(H*0.58, 0.38, 0.95)

	// Floating steel hull straddling waterline Y = 0
	p.structM.addTaperedCylinder(0, 0, -draft, -draft*0.35, hullR*0.62, hullR, segs, true, false)
	p.structM.addTaperedCylinder(0, 0, -draft*0.35, freeboard, hullR, hullR*0.96, segs, false, true)
	// Waterline fender rub-rail ring right at Y = 0
	p.metal.AddTorus([3]float64{0, 0, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, hullR+0.04, 0.055, segs, 8)

	// Submerged counterweight skirt & mooring anchor chain reaching cleanly down to -waterDepth
	keelBot := max(-D+0.25, -draft-0.65)
	if keelBot < -draft {
		p.metal.addTaperedCylinder(0, 0, keelBot, -draft, hullR*0.24, hullR*0.34, 10, true, false)
	} else {
		keelBot = -draft
	}
	// Heavy anchor chain + seabed sinker weight at -waterDepth
	p.metal.AddTube([3]float64{0, keelBot, 0}, [3]float64{0, -D + 0.14, 0}, 0.035, 8)
	p.metal.addTaperedCylinder(0, 0, -D, -D+0.18, hullR*0.32, hullR*0.26, 10, true, true)

	// Tapered 4-leg open steel lattice tower rising from buoy deck
	towerH := max(H*1.65, 2.2)
	topY := freeboard + towerH
	botSpread := hullR * 0.68
	topSpread := hullR * 0.28

	var botCorners, topCorners [4][3]float64
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		botCorners[i] = [3]float64{botSpread * math.Cos(a), freeboard, botSpread * math.Sin(a)}
		topCorners[i] = [3]float64{topSpread * math.Cos(a), topY, topSpread * math.Sin(a)}
		p.accent.AddTube(botCorners[i], topCorners[i], 0.038, 8)
	}

	// Horizontal rings & X-bracing on 2 tiers of the lattice tower
	tiers := 2
	for tIdx := range tiers {
		f0 := float64(tIdx) / float64(tiers)
		f1 := float64(tIdx+1) / float64(tiers)
		for i := range 4 {
			j := (i + 1) % 4
			p00 := dockLerpVec3(botCorners[i], topCorners[i], f0)
			p10 := dockLerpVec3(botCorners[j], topCorners[j], f0)
			p01 := dockLerpVec3(botCorners[i], topCorners[i], f1)
			p11 := dockLerpVec3(botCorners[j], topCorners[j], f1)
			p.accent.AddTube(p01, p11, 0.026, 6)
			p.metal.AddTube(p00, p11, 0.020, 6)
			p.metal.AddTube(p10, p01, 0.020, 6)
		}
	}

	// Daymark top platform plate + protective lantern cage + glowing beacon light
	p.accent.addTaperedCylinder(0, 0, topY-0.06, topY+0.05, topSpread*1.35, topSpread*1.35, 12, true, true)
	lanY0 := topY + 0.05
	lanY1 := lanY0 + 0.36
	p.glass.addTaperedCylinder(0, 0, lanY0, lanY1, 0.14, 0.14, 12, false, false)
	p.emissive.addTaperedCylinder(0, 0, lanY0+0.04, lanY1-0.04, 0.085, 0.085, 10, true, true)
	p.metal.addTaperedCylinder(0, 0, lanY1, lanY1+0.07, 0.17, 0.05, 12, true, true)
	// Radar reflector fins at top
	p.metal.AddBox(-0.18, 0.18, lanY1+0.07, lanY1+0.28, -0.015, 0.015)
	p.metal.AddBox(-0.015, 0.015, lanY1+0.07, lanY1+0.28, -0.18, 0.18)
}

// buildDockBollardRow constructs a battered stone seawall quay cap extending from -waterDepth
// to +deckHeight, topped with spaced cast-iron mooring bollards and draped catenary chains.
func buildDockBollardRow(p *dockPartBuilders, spec resolvedDockSpec) {
	L := spec.length
	W := spec.width
	H := spec.deckHeight
	D := spec.waterDepth
	halfL := L * 0.5
	halfW := W * 0.5

	// Heavy stone seawall body from -waterDepth up to deckHeight - capH
	capH := 0.18
	wallTop := H - capH
	// Lower submerged footing apron (slightly wider on waterside +X)
	footTop := min(-0.15, -D*0.35)
	p.structM.AddBox(-halfW, halfW+0.22, -D, footTop, -halfL, halfL)
	// Main seawall masonry face
	p.structM.AddBox(-halfW, halfW, footTop, wallTop, -halfL, halfL)

	// Segmented stone coping/cap blocks along top deck edge (+deckHeight)
	nStones := max(3, int(math.Round(L/1.15)))
	stoneL := L / float64(nStones)
	for i := range nStones {
		z0 := -halfL + float64(i)*stoneL + 0.012
		z1 := -halfL + float64(i+1)*stoneL - 0.012
		p.deck.AddBox(-halfW, halfW+0.08, wallTop, H, z0, z1)
	}

	// Spaced cast-iron mooring bollards along the waterside quay edge (+X)
	nBollards := max(2, int(math.Round(L/2.5))+1)
	bollardX := halfW - 0.42
	bollardZs := make([]float64, nBollards)
	for i := range nBollards {
		t := float64(i) / float64(nBollards-1)
		z := -halfL + 0.55 + t*(L-1.10)
		bollardZs[i] = z
		p.metal.addBollard(bollardX, H, z, 1.05)
	}

	// Draped catenary mooring chains hanging between consecutive bollards
	for i := range nBollards - 1 {
		p0 := [3]float64{bollardX, H + 0.30, bollardZs[i]}
		p1 := [3]float64{bollardX, H + 0.30, bollardZs[i+1]}
		span := bollardZs[i+1] - bollardZs[i]
		sag := scenescatter.ClampFloat(span*0.16, 0.16, 0.45)
		p.metal.addCatenaryChain(p0, p1, sag, 0.026, 10, 6)
	}

	// Recessed waterside iron safety ladder on the +X seawall face descending into the water
	ladX := halfW + 0.06
	ladZ0, ladZ1 := -0.24, 0.24
	ladBot := max(-D+0.30, -0.60)
	p.metal.AddTube([3]float64{ladX, ladBot, ladZ0}, [3]float64{ladX, H + 0.20, ladZ0}, 0.024, 6)
	p.metal.AddTube([3]float64{ladX, ladBot, ladZ1}, [3]float64{ladX, H + 0.20, ladZ1}, 0.024, 6)
	nRungs := max(3, int(math.Round((H-ladBot)/0.30)))
	for r := range nRungs {
		ry := ladBot + 0.15 + float64(r)*((H-0.10-ladBot)/float64(nRungs))
		p.metal.AddTube([3]float64{ladX, ry, ladZ0}, [3]float64{ladX, ry, ladZ1}, 0.018, 6)
	}
}

func dockLerpVec3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

// BuildDock generates a deterministic procedural waterfront or harbor asset aligned to
// waterline Y = 0 (pilings/foundations extending down to -WaterDepth, deck at +DeckHeight),
// with world-scale UVs (1 UV = 1m), unit normals, glTF tangents, and named PBR material slots.
func BuildDock(spec DockSpec) (*sceneclothedit1.Scene, DockStats, error) {
	norm, err := resolveDockSpec(spec)
	if err != nil {
		return nil, DockStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)

	// Parse theme palette colors into linear PBR Vec4 values.
	deckCol, err := scenescatter.ParseCurveColor(norm.palette.deckHex)
	if err != nil {
		return nil, DockStats{}, err
	}
	structCol, err := scenescatter.ParseCurveColor(norm.palette.structHex)
	if err != nil {
		return nil, DockStats{}, err
	}
	accentCol, err := scenescatter.ParseCurveColor(norm.palette.accentHex)
	if err != nil {
		return nil, DockStats{}, err
	}
	metalCol, err := scenescatter.ParseCurveColor(norm.palette.metalHex)
	if err != nil {
		return nil, DockStats{}, err
	}
	glassCol, err := scenescatter.ParseCurveColor(norm.palette.glassHex)
	if err != nil {
		return nil, DockStats{}, err
	}
	glassCol.W = norm.palette.glassAlpha
	emissiveCol, err := scenescatter.ParseCurveColor(norm.palette.emissiveHex)
	if err != nil {
		return nil, DockStats{}, err
	}

	type matDef struct {
		id   uint32
		name string
		mat  scenemodel.Material
	}
	matDefs := []matDef{
		{
			id: 1, name: "deck",
			mat: scenemodel.Material{
				Name:      "deck",
				BaseColor: deckCol,
				Roughness: norm.palette.deckRough,
				Metallic:  norm.palette.deckMetal,
			},
		},
		{
			id: 2, name: "structure",
			mat: scenemodel.Material{
				Name:      "structure",
				BaseColor: structCol,
				Roughness: norm.palette.structRough,
				Metallic:  norm.palette.structMetal,
			},
		},
		{
			id: 3, name: "accent",
			mat: scenemodel.Material{
				Name:      "accent",
				BaseColor: accentCol,
				Roughness: norm.palette.accentRough,
				Metallic:  norm.palette.accentMetal,
			},
		},
		{
			id: 4, name: "metal",
			mat: scenemodel.Material{
				Name:      "metal",
				BaseColor: metalCol,
				Roughness: norm.palette.metalRough,
				Metallic:  norm.palette.metalMetal,
			},
		},
		{
			id: 5, name: "glass",
			mat: scenemodel.Material{
				Name:        "glass",
				BaseColor:   glassCol,
				Roughness:   0.08,
				Metallic:    0.10,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			id: 6, name: "emissive",
			mat: scenemodel.Material{
				Name:      "emissive",
				BaseColor: emissiveCol,
				Roughness: 0.14,
				Metallic:  0.04,
				Emissive: math3d.Vec3{
					X: emissiveCol.X * norm.palette.emissiveStrength,
					Y: emissiveCol.Y * norm.palette.emissiveStrength,
					Z: emissiveCol.Z * norm.palette.emissiveStrength,
				},
			},
		},
	}

	type nodeBuild struct {
		name     string
		node     *scene3d.Node
		builders *dockPartBuilders
	}

	layerRoot := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node)
	var nodeBuilds []nodeBuild

	var primaryParts, childParts dockPartBuilders

	switch norm.dockType {
	case DockTypePier:
		buildDockPier(&primaryParts, norm, rng)
		primaryParts.scaleAll(norm.scale)
		n := scene3d.NewNode("dock_pier")
		if err := layerRoot.AddChild(n); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_pier"] = n
		nodeBuilds = append(nodeBuilds, nodeBuild{name: "dock_pier", node: n, builders: &primaryParts})

	case DockTypeDockL:
		buildDockL(&primaryParts, norm, rng)
		primaryParts.scaleAll(norm.scale)
		n := scene3d.NewNode("dock_l")
		if err := layerRoot.AddChild(n); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_l"] = n
		nodeBuilds = append(nodeBuilds, nodeBuild{name: "dock_l", node: n, builders: &primaryParts})

	case DockTypeBoathouse:
		buildDockBoathouse(&primaryParts, norm, rng)
		primaryParts.scaleAll(norm.scale)
		n := scene3d.NewNode("dock_boathouse")
		if err := layerRoot.AddChild(n); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_boathouse"] = n
		nodeBuilds = append(nodeBuilds, nodeBuild{name: "dock_boathouse", node: n, builders: &primaryParts})

	case DockTypeLighthouse:
		beaconPivotY := buildDockLighthouse(&primaryParts, &childParts, norm)
		primaryParts.scaleAll(norm.scale)
		childParts.scaleAll(norm.scale)
		baseN := scene3d.NewNode("dock_lighthouse")
		beaconN := scene3d.NewNode("beacon_core")
		beaconN.SetPosition(math3d.Vec3{Y: float32(beaconPivotY * norm.scale)})
		if err := layerRoot.AddChild(baseN); err != nil {
			return nil, DockStats{}, err
		}
		if err := baseN.AddChild(beaconN); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_lighthouse"] = baseN
		objects["beacon_core"] = beaconN
		nodeBuilds = append(nodeBuilds,
			nodeBuild{name: "dock_lighthouse", node: baseN, builders: &primaryParts},
			nodeBuild{name: "beacon_core", node: beaconN, builders: &childParts},
		)

	case DockTypeCrane:
		yawPivotY := buildDockCrane(&primaryParts, &childParts, norm, rng)
		primaryParts.scaleAll(norm.scale)
		childParts.scaleAll(norm.scale)
		baseN := scene3d.NewNode("dock_crane_base")
		yawN := scene3d.NewNode("crane_yaw")
		yawN.SetPosition(math3d.Vec3{Y: float32(yawPivotY * norm.scale)})
		if err := layerRoot.AddChild(baseN); err != nil {
			return nil, DockStats{}, err
		}
		if err := baseN.AddChild(yawN); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_crane_base"] = baseN
		objects["crane_yaw"] = yawN
		nodeBuilds = append(nodeBuilds,
			nodeBuild{name: "dock_crane_base", node: baseN, builders: &primaryParts},
			nodeBuild{name: "crane_yaw", node: yawN, builders: &childParts},
		)

	case DockTypeBuoy:
		buildDockBuoy(&primaryParts, norm)
		primaryParts.scaleAll(norm.scale)
		n := scene3d.NewNode("dock_buoy")
		if err := layerRoot.AddChild(n); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_buoy"] = n
		nodeBuilds = append(nodeBuilds, nodeBuild{name: "dock_buoy", node: n, builders: &primaryParts})

	case DockTypeBollardRow:
		buildDockBollardRow(&primaryParts, norm)
		primaryParts.scaleAll(norm.scale)
		n := scene3d.NewNode("dock_bollard_row")
		if err := layerRoot.AddChild(n); err != nil {
			return nil, DockStats{}, err
		}
		objects["dock_bollard_row"] = n
		nodeBuilds = append(nodeBuilds, nodeBuild{name: "dock_bollard_row", node: n, builders: &primaryParts})
	}

	var (
		drawables   []*scenemodel.Drawable
		matNames    = make(map[uint32]string)
		usedMatSet  = make(map[uint32]bool)
		usedMats    []string
		nodeNames   []string
		nextMeshID  = uint32(1)
		totalVerts  int
		totalTris   int
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	for _, nb := range nodeBuilds {
		slots := []*dockMeshBuilder{
			&nb.builders.deck,
			&nb.builders.structM,
			&nb.builders.accent,
			&nb.builders.metal,
			&nb.builders.glass,
			&nb.builders.emissive,
		}
		var parts []scenemodel.Part
		worldMat := nb.node.WorldMatrix()
		for sIdx, sl := range slots {
			if len(sl.Pos) == 0 || len(sl.Idx) == 0 {
				continue
			}
			mesh := sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.Pos,
				Normals:   sl.Nrm,
				UVs:       sl.Uv,
				Indices:   sl.Idx,
			})
			if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
				return nil, DockStats{}, fmt.Errorf("scene: dock %s %s tangents: %w", norm.dockType, matDefs[sIdx].name, err)
			}
			if len(mesh.Tangents) != len(mesh.Positions) {
				hasTangents = false
			}
			for _, p := range mesh.Positions {
				wp := worldMat.TransformPoint(p)
				bounds.Min[0] = min(bounds.Min[0], float64(wp.X))
				bounds.Min[1] = min(bounds.Min[1], float64(wp.Y))
				bounds.Min[2] = min(bounds.Min[2], float64(wp.Z))
				bounds.Max[0] = max(bounds.Max[0], float64(wp.X))
				bounds.Max[1] = max(bounds.Max[1], float64(wp.Y))
				bounds.Max[2] = max(bounds.Max[2], float64(wp.Z))
			}

			md := matDefs[sIdx]
			parts = append(parts, scenemodel.Part{
				Mesh:       mesh,
				MeshID:     nextMeshID,
				MaterialID: md.id,
				Material:   md.mat,
			})
			if !usedMatSet[md.id] {
				usedMatSet[md.id] = true
				matNames[md.id] = md.name
				usedMats = append(usedMats, md.name)
			}
			if md.mat.Emissive.X > 0 || md.mat.Emissive.Y > 0 || md.mat.Emissive.Z > 0 {
				hasEmissive = true
			}
			totalVerts += len(mesh.Positions)
			totalTris += len(mesh.Indices) / 3
			nextMeshID++
		}
		if len(parts) > 0 {
			drawables = append(drawables, &scenemodel.Drawable{
				Node:   nb.node,
				Object: nb.name,
				Parts:  parts,
			})
			nodeNames = append(nodeNames, nb.name)
		}
	}

	if len(drawables) == 0 {
		return nil, DockStats{}, fmt.Errorf("scene: dock type %q produced no geometry", norm.dockType)
	}

	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layerRoot},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    int(nextMeshID - 1),
		Materials: len(usedMats),
	}

	fileStem := "dock_" + strings.ReplaceAll(norm.dockType, "-", "_")
	sc := &sceneclothedit1.Scene{
		Path:          fileStem + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := DockStats{
		Type:        norm.dockType,
		Theme:       norm.theme,
		Length:      norm.length,
		Width:       norm.width,
		DeckHeight:  norm.deckHeight,
		WaterDepth:  norm.waterDepth,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Nodes:       nodeNames,
		Bounds:      bounds,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return sc, stats, nil
}
