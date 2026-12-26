package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// FlipbookEffect names a procedural animated VFX flipbook effect.
type FlipbookEffect string

const (
	FlipbookFire      FlipbookEffect = "fire"
	FlipbookSmoke     FlipbookEffect = "smoke"
	FlipbookExplosion FlipbookEffect = "explosion"
	FlipbookRipple    FlipbookEffect = "ripple"
	FlipbookMagicRing FlipbookEffect = "magic-ring"
	FlipbookSparks    FlipbookEffect = "sparks"
	FlipbookCaustics  FlipbookEffect = "caustics"
	FlipbookShockwave FlipbookEffect = "shockwave"
	FlipbookPortal    FlipbookEffect = "portal"
)

const (
	DefaultFlipbookEffect         = FlipbookFire
	DefaultFlipbookCols           = 4
	DefaultFlipbookRows           = 4
	DefaultFlipbookCellSize       = 128
	DefaultFlipbookFPS            = 24
	DefaultFlipbookColor          = "#ff6622"
	DefaultFlipbookNormalStrength = 2.5
	MinFlipbookGrid               = 1
	MaxFlipbookGrid               = 16
	MinFlipbookCellSize           = 16
	MaxFlipbookCellSize           = 1024
	MaxFlipbookSheetEdge          = 8192
)

// FlipbookEffects returns all supported procedural VFX flipbook effect names in stable order.
func FlipbookEffects() []string {
	return []string{
		string(FlipbookFire),
		string(FlipbookSmoke),
		string(FlipbookExplosion),
		string(FlipbookRipple),
		string(FlipbookMagicRing),
		string(FlipbookSparks),
		string(FlipbookCaustics),
		string(FlipbookShockwave),
		string(FlipbookPortal),
	}
}

// DefaultFlipbookLoop reports whether effect loops seamlessly by default.
func DefaultFlipbookLoop(effect FlipbookEffect) bool {
	switch effect {
	case FlipbookExplosion, FlipbookSparks, FlipbookShockwave:
		return false
	default:
		return true
	}
}

// FlipbookOptions configures procedural VFX flipbook sprite sheet synthesis.
type FlipbookOptions struct {
	Effect         FlipbookEffect
	Cols           int     // columns in grid (0 defaults to DefaultFlipbookCols)
	Rows           int     // rows in grid (0 defaults to DefaultFlipbookRows)
	CellSize       int     // square cell resolution in pixels (0 defaults to DefaultFlipbookCellSize)
	Seed           int64   // deterministic integer seed
	Color          string  // optional hex tint "#rrggbb" or "#rgb" (empty uses effect default)
	Loop           bool    // seamless temporal loop across frames
	NormalMap      bool    // also synthesize companion tangent-space normal-map flipbook
	NormalStrength float64 // tangent slope multiplier (<= 0 uses DefaultFlipbookNormalStrength)
}

// FlipbookResult holds the rendered color sprite sheet, optional normal-map sheet, and metadata.
type FlipbookResult struct {
	Effect   FlipbookEffect
	Cols     int
	Rows     int
	Frames   int
	CellSize int
	Width    int
	Height   int
	Loop     bool
	Color    *image.NRGBA
	Normal   *image.NRGBA

	// VisibleFrames is how many of the frames have a pixel that is not fully transparent.
	VisibleFrames int
}

// ParseFlipbookGrid parses a flipbook grid specification "CxR" (e.g. "4x4", "8x4").
func ParseFlipbookGrid(s string) (cols, rows int, err error) {
	cs, rs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		return 0, 0, fmt.Errorf("want CxR, such as 4x4")
	}
	c, errC := strconv.Atoi(strings.TrimSpace(cs))
	r, errR := strconv.Atoi(strings.TrimSpace(rs))
	if errC != nil || errR != nil {
		return 0, 0, fmt.Errorf("want CxR with whole numbers, such as 4x4")
	}
	if c < MinFlipbookGrid || c > MaxFlipbookGrid || r < MinFlipbookGrid || r > MaxFlipbookGrid {
		return 0, 0, fmt.Errorf("grid columns and rows must be between %d and %d, got %dx%d", MinFlipbookGrid, MaxFlipbookGrid, c, r)
	}
	return c, r, nil
}

// ParseHexColor parses "#rrggbb", "rrggbb", "#rgb" or "rgb" into linear-range [0,1] sRGB channels.
func ParseHexColor(raw string) (r, g, b float64, err error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6:
	default:
		return 0, 0, 0, fmt.Errorf("color %q must be #rrggbb or #rgb", raw)
	}
	v, perr := strconv.ParseUint(s, 16, 32)
	if perr != nil {
		return 0, 0, 0, fmt.Errorf("invalid hex color %q", raw)
	}
	r = float64((v>>16)&0xff) / 255.0
	g = float64((v>>8)&0xff) / 255.0
	b = float64(v&0xff) / 255.0
	return r, g, b, nil
}

// RenderFlipbook synthesizes a deterministic procedural VFX flipbook sprite sheet and,
// optionally, a companion tangent-space normal-map flipbook derived from each frame's height field.
func RenderFlipbook(opts FlipbookOptions) (*FlipbookResult, error) {
	effect := FlipbookEffect(strings.ToLower(strings.TrimSpace(string(opts.Effect))))
	if effect == "" {
		effect = DefaultFlipbookEffect
	}
	switch effect {
	case FlipbookFire, FlipbookSmoke, FlipbookExplosion, FlipbookRipple,
		FlipbookMagicRing, FlipbookSparks, FlipbookCaustics, FlipbookShockwave, FlipbookPortal:
	case "spark", "flame":
		return nil, fmt.Errorf("flipbook effect %s is now %s", effect, map[FlipbookEffect]FlipbookEffect{"spark": FlipbookSparks, "flame": FlipbookFire}[effect])
	default:
		return nil, fmt.Errorf("unknown flipbook effect %q (want %s)", opts.Effect, strings.Join(FlipbookEffects(), ", "))
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultFlipbookCols
	}
	rows := opts.Rows
	if rows == 0 {
		rows = DefaultFlipbookRows
	}
	if cols < MinFlipbookGrid || cols > MaxFlipbookGrid || rows < MinFlipbookGrid || rows > MaxFlipbookGrid {
		return nil, fmt.Errorf("grid dimensions must be between %d and %d, got %dx%d", MinFlipbookGrid, MaxFlipbookGrid, cols, rows)
	}

	cellSize := opts.CellSize
	if cellSize == 0 {
		cellSize = DefaultFlipbookCellSize
	}
	if cellSize < MinFlipbookCellSize || cellSize > MaxFlipbookCellSize {
		return nil, fmt.Errorf("cell size must be between %d and %d, got %d", MinFlipbookCellSize, MaxFlipbookCellSize, cellSize)
	}

	width := cols * cellSize
	height := rows * cellSize
	if width > MaxFlipbookSheetEdge || height > MaxFlipbookSheetEdge {
		return nil, fmt.Errorf("flipbook sheet %dx%d exceeds maximum edge %d", width, height, MaxFlipbookSheetEdge)
	}

	tintR, tintG, tintB, err := resolveFlipbookTint(effect, opts.Color)
	if err != nil {
		return nil, err
	}

	normalStrength := opts.NormalStrength
	if normalStrength <= 0 {
		normalStrength = DefaultFlipbookNormalStrength
	}
	if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) {
		return nil, fmt.Errorf("normal strength must be finite, got %v", opts.NormalStrength)
	}

	frames := cols * rows
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	colorSheet := image.NewNRGBA(image.Rect(0, 0, width, height))
	var normalSheet *image.NRGBA
	var cellHeight []float64
	if opts.NormalMap {
		normalSheet = image.NewNRGBA(image.Rect(0, 0, width, height))
		cellHeight = make([]float64, cellSize*cellSize)
	}

	// Precompute seeded particle/geometry tables for effects that use discrete elements.
	var sparkList []flipbookSpark
	if effect == FlipbookSparks {
		sparkList = buildSparks(seed)
	}
	var runeSpec magicRingSpec
	if effect == FlipbookMagicRing {
		runeSpec = buildMagicRingSpec(seed)
	}
	var smokeLobes []smokeLobe
	if effect == FlipbookSmoke {
		smokeLobes = buildSmokeLobes(seed)
	}

	tint := rgb3{r: tintR, g: tintG, b: tintB}
	energy := newEnergyEffect(effect, tint, strings.TrimSpace(opts.Color) != "", opts.Seed)
	visibleFrames := 0

	for f := range frames {
		col := f % cols
		row := f / cols
		x0 := col * cellSize
		y0 := row * cellSize

		var t float64
		if effect == FlipbookShockwave && (!opts.Loop || frames == 1) {
			// Neither end of a shockwave shows a ring, so its frames sample the middle of their share of the time.
			t = (float64(f) + 0.5) / float64(frames)
		} else if opts.Loop || frames == 1 {
			t = float64(f) / float64(frames)
		} else {
			t = float64(f) / float64(frames-1)
		}

		visible := false
		for py := range cellSize {
			v := (float64(py) + 0.5) / float64(cellSize)
			dstRow := (y0 + py) * colorSheet.Stride
			for px := range cellSize {
				u := (float64(px) + 0.5) / float64(cellSize)

				var cr, cg, cb, ca, ch float64
				switch effect {
				case FlipbookFire:
					cr, cg, cb, ca, ch = evalFirePixel(u, v, t, opts.Loop, tint, seed)
				case FlipbookSmoke:
					cr, cg, cb, ca, ch = evalSmokePixel(u, v, t, opts.Loop, tint, seed, smokeLobes)
				case FlipbookExplosion:
					cr, cg, cb, ca, ch = evalExplosionPixel(u, v, t, opts.Loop, tint, seed)
				case FlipbookRipple:
					cr, cg, cb, ca, ch = evalRipplePixel(u, v, t, opts.Loop, tint, seed)
				case FlipbookMagicRing:
					cr, cg, cb, ca, ch = evalMagicRingPixel(u, v, t, tint, runeSpec)
				case FlipbookSparks:
					cr, cg, cb, ca, ch = evalSparksPixel(u, v, t, opts.Loop, tint, sparkList)
				case FlipbookCaustics:
					cr, cg, cb, ca, ch = evalCausticsPixel(u, v, t, tint, seed)
				case FlipbookShockwave, FlipbookPortal:
					cr, cg, cb, ca, ch = energy.pixel(u, v, t, opts.Loop)
				}

				off := dstRow + (x0+px)*4
				colorSheet.Pix[off+0] = mediatexpack.QuantizeU8(cr)
				colorSheet.Pix[off+1] = mediatexpack.QuantizeU8(cg)
				colorSheet.Pix[off+2] = mediatexpack.QuantizeU8(cb)
				colorSheet.Pix[off+3] = mediatexpack.QuantizeU8(ca)
				visible = visible || colorSheet.Pix[off+3] != 0
				if opts.NormalMap {
					cellHeight[py*cellSize+px] = ch
				}
			}
		}

		if visible {
			visibleFrames++
		}

		if opts.NormalMap {
			wrap := effect == FlipbookCaustics
			writeNormalCell(normalSheet, x0, y0, cellSize, cellHeight, normalStrength, wrap)
		}
	}

	return &FlipbookResult{
		Effect:   effect,
		Cols:     cols,
		Rows:     rows,
		Frames:   frames,
		CellSize: cellSize,
		Width:    width,
		Height:   height,
		Loop:     opts.Loop,
		Color:    colorSheet,
		Normal:   normalSheet,

		VisibleFrames: visibleFrames,
	}, nil
}

type rgb3 struct{ r, g, b float64 }

func resolveFlipbookTint(effect FlipbookEffect, raw string) (r, g, b float64, err error) {
	if strings.TrimSpace(raw) != "" {
		return ParseHexColor(raw)
	}
	switch effect {
	case FlipbookFire, FlipbookExplosion:
		return ParseHexColor(DefaultFlipbookColor)
	case FlipbookSmoke:
		return ParseHexColor("#c8ccd2")
	case FlipbookRipple:
		return ParseHexColor("#66ddff")
	case FlipbookMagicRing:
		return ParseHexColor("#8866ff")
	case FlipbookSparks:
		return ParseHexColor("#ff8822")
	case FlipbookCaustics:
		return ParseHexColor("#44ddff")
	case FlipbookShockwave:
		return ParseHexColor("#33d6ff")
	case FlipbookPortal:
		return ParseHexColor("#a638ff")
	default:
		return ParseHexColor(DefaultFlipbookColor)
	}
}

// writeNormalCell computes tangent-space OpenGL (+Y up) normals from a single cell's
// height buffer using a 3x3 Sobel kernel, ensuring zero cross-cell bleed.
func writeNormalCell(dst *image.NRGBA, x0, y0, cellSize int, h []float64, strength float64, wrap bool) {
	sample := func(x, y int) float64 {
		if wrap {
			x = ((x % cellSize) + cellSize) % cellSize
			y = ((y % cellSize) + cellSize) % cellSize
		} else {
			if x < 0 {
				x = 0
			} else if x >= cellSize {
				x = cellSize - 1
			}
			if y < 0 {
				y = 0
			} else if y >= cellSize {
				y = cellSize - 1
			}
		}
		return h[y*cellSize+x]
	}

	// Scale slope proportionally to cell resolution so normal steepness stays consistent across cell sizes.
	scale := strength * float64(cellSize) / 128.0

	for py := range cellSize {
		dstRow := (y0 + py) * dst.Stride
		for px := range cellSize {
			tl := sample(px-1, py-1)
			tc := sample(px, py-1)
			tr := sample(px+1, py-1)
			ml := sample(px-1, py)
			mr := sample(px+1, py)
			bl := sample(px-1, py+1)
			bc := sample(px, py+1)
			br := sample(px+1, py+1)

			gx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			gy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -gx * scale
			ny := gy * scale // OpenGL +Y up: image y increases downward
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dstRow + (x0+px)*4
			dst.Pix[off+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			dst.Pix[off+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			dst.Pix[off+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			dst.Pix[off+3] = 255
		}
	}
}

// --- 1. Fire: rising turbulent 3D periodic FBM flame tongue with blackbody ramp ---

func evalFirePixel(u, v, t float64, loop bool, tint rgb3, seed uint64) (r, g, b, a, h float64) {
	pz := 0
	py := 0
	if loop {
		py = 4
		pz = 2
	}

	// Domain-warp horizontal coordinate with a slower rising FBM for licking flame tongues.
	wx := periodicFBM3D(u*2.5, v*2.5+t*4.0, t*2.0, 0, py, pz, 3, seed^0x1111) - 0.5
	uWarped := u + wx*0.18*(1.0-v*0.5)

	// Main turbulent flame noise scrolling upward (sampling downward in v as t increases).
	fbm := periodicFBM3D(uWarped*3.6, v*4.0+t*4.0, t*2.0, 0, py, pz, 4, seed^0x2222)

	// Tapered flame silhouette: rounded base near v=0.88, narrowing to a dancing tip near v=0.08.
	dx := (uWarped - 0.5) * 2.0
	halfWidth := Lerp(0.14, 0.72, Smoothstep(0.06, 0.84, v))
	horiz := 1.0 - Smoothstep(halfWidth*0.25, halfWidth, math.Abs(dx))
	baseFade := Smoothstep(0.98, 0.78, v)
	topFade := Smoothstep(0.03, 0.28, v)
	mask := horiz * baseFade * topFade

	density := mediatexpack.Clamp01(mask*(0.42+0.95*fbm) - 0.16*(1.0-v)*mask)
	a = Smoothstep(0.04, 0.52, density)
	if a <= 0 {
		return 0, 0, 0, 0, 0
	}

	// Blackbody core-to-edge ramp modulated by user tint.
	temp := mediatexpack.Clamp01(density*(0.68+0.48*v) + 0.15*fbm*mask)
	r, g, b = blackbodyRamp(temp, tint)
	h = a * (0.35 + 0.65*temp)
	return r, g, b, a, h
}

func blackbodyRamp(temp float64, tint rgb3) (r, g, b float64) {
	// Deep red/dark tint -> vibrant tint -> golden yellow -> incandescent white core.
	cLow := rgb3{r: tint.r * 0.55, g: tint.g * 0.18, b: tint.b * 0.08}
	cMid := tint
	cWarm := rgb3{
		r: mediatexpack.Clamp01(tint.r*0.75 + 0.35),
		g: mediatexpack.Clamp01(tint.g*0.65 + 0.38),
		b: mediatexpack.Clamp01(tint.b*0.25 + 0.12),
	}
	cHot := rgb3{r: 1.0, g: 0.97, b: 0.88}

	switch {
	case temp < 0.35:
		f := temp / 0.35
		return Lerp(cLow.r, cMid.r, f), Lerp(cLow.g, cMid.g, f), Lerp(cLow.b, cMid.b, f)
	case temp < 0.72:
		f := (temp - 0.35) / 0.37
		return Lerp(cMid.r, cWarm.r, f), Lerp(cMid.g, cWarm.g, f), Lerp(cMid.b, cWarm.b, f)
	default:
		f := (temp - 0.72) / 0.28
		return Lerp(cWarm.r, cHot.r, f), Lerp(cWarm.g, cHot.g, f), Lerp(cWarm.b, cHot.b, f)
	}
}

// --- 2. Smoke: expanding billowy puff cloud with soft radial falloff and internal turbulence ---

type smokeLobe struct {
	cx, cy float64
	radius float64
	phase  float64
}

func buildSmokeLobes(seed uint64) []smokeLobe {
	const count = 6
	lobes := make([]smokeLobe, count)
	for i := range count {
		ang := (float64(i)/float64(count))*2*math.Pi + HashFloat(uint64(i), 1, seed)*0.55
		dist := 0.14 + HashFloat(uint64(i), 2, seed)*0.22
		lobes[i] = smokeLobe{
			cx:     math.Cos(ang) * dist,
			cy:     math.Sin(ang) * dist,
			radius: 0.34 + HashFloat(uint64(i), 3, seed)*0.16,
			phase:  HashFloat(uint64(i), 4, seed) * 2 * math.Pi,
		}
	}
	return lobes
}

func evalSmokePixel(u, v, t float64, loop bool, tint rgb3, seed uint64, lobes []smokeLobe) (r, g, b, a, h float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0

	var scale, envAlpha float64
	pz := 0
	if loop {
		pz = 2
		scale = 0.88 + 0.08*math.Sin(2*math.Pi*t)
		envAlpha = 1.0
	} else {
		// Expanding puff: grows quickly, then softly dissipates near t=1.
		scale = 0.45 + 0.52*math.Pow(t, 0.55)
		envAlpha = Smoothstep(0.0, 0.14, t) * Smoothstep(1.0, 0.65, t)
	}

	// Accumulate soft billowy lobes around the center.
	baseShape := 0.0
	centerR := math.Hypot(px, py) / (0.62 * scale)
	baseShape = math.Max(baseShape, 1.0-Smoothstep(0.15, 1.0, centerR))
	for _, lb := range lobes {
		drift := 0.06 * math.Sin(2*math.Pi*t+lb.phase)
		lx := lb.cx*scale + drift
		ly := lb.cy*scale - 0.06*t
		d := math.Hypot(px-lx, py-ly) / (lb.radius * scale)
		w := 1.0 - Smoothstep(0.1, 1.0, d)
		baseShape = math.Max(baseShape, w)
	}
	if baseShape <= 0.001 {
		return 0, 0, 0, 0, 0
	}

	// Internal billowy turbulence.
	nz := t * 2.0
	fbm := periodicFBM3D(px*2.1, py*2.1+t*0.5, nz, 0, 0, pz, 4, seed^0x3333)
	// Directional offset sample for subtle top-left volumetric self-shadowing.
	fbmLit := periodicFBM3D((px-0.08)*2.1, (py-0.08)*2.1+t*0.5, nz, 0, 0, pz, 3, seed^0x3333)

	density := mediatexpack.Clamp01(baseShape * (0.48 + 0.72*fbm))
	// Soft outer edge falloff inside cell bounds.
	cellEdge := 1.0 - Smoothstep(0.75, 0.98, math.Hypot(px, py))
	a = mediatexpack.Clamp01(Smoothstep(0.08, 0.62, density) * cellEdge * envAlpha)
	if a <= 0 {
		return 0, 0, 0, 0, 0
	}

	shade := mediatexpack.Clamp01(0.55 + 0.45*(fbm-fbmLit)*2.4 + 0.18*(0.5-py*0.5))
	r = mediatexpack.Clamp01(tint.r * shade)
	g = mediatexpack.Clamp01(tint.g * shade)
	b = mediatexpack.Clamp01(tint.b * shade)
	h = a * (0.3 + 0.7*density)
	return r, g, b, a, h
}

// --- 3. Explosion: bright flash -> fiery expanding shock-cloud -> dissipating dark smoke ring ---

func evalExplosionPixel(u, v, t float64, loop bool, tint rgb3, seed uint64) (r, g, b, a, h float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	dist := math.Hypot(px, py)
	if dist > 0.99 {
		return 0, 0, 0, 0, 0
	}

	// Smoothly evolve radial shock-cloud over t in [0, 1].
	pz := 0
	if loop {
		pz = 2
	}
	fbm := periodicFBM3D(px*2.6, py*2.6, t*2.0, 0, 0, pz, 4, seed^0x4444)
	ridge := 1.0 - math.Abs(2.0*fbm-1.0)

	// 1) Initial bright core flash (t in [0, 0.28]).
	flashEnv := math.Exp(-math.Pow(t/0.16, 2.0))
	flashRadius := 0.22 + 0.55*t
	flash := flashEnv * math.Exp(-math.Pow(dist/math.Max(0.05, flashRadius), 2.0)*2.8)

	// 2) Fast expanding shockwave ring (t in [0, 0.55]).
	shockR := 0.10 + 0.85*math.Pow(t, 0.6)
	shockEnv := Smoothstep(0.0, 0.08, t) * Smoothstep(0.62, 0.20, t)
	shockRing := shockEnv * math.Exp(-math.Pow((dist-shockR)/0.075, 2.0)) * (0.65 + 0.55*fbm)

	// 3) Expanding turbulent fireball -> dark smoke ring.
	cloudOuter := 0.20 + 0.74*math.Pow(t, 0.52)
	cloudInner := math.Max(0.0, (t-0.38)*0.68) // hollowing into a smoke ring late in the arc
	outerMask := 1.0 - Smoothstep(cloudOuter*0.55, cloudOuter, dist-(fbm-0.5)*0.22)
	innerHole := Smoothstep(cloudInner*0.4, cloudInner+0.12, dist+(fbm-0.5)*0.15)
	if t < 0.35 {
		innerHole = 1.0
	}
	fadeOut := Smoothstep(1.0, 0.72, t)
	if loop {
		fadeOut *= Smoothstep(0.0, 0.08, t)
	}
	cloudDensity := mediatexpack.Clamp01(outerMask * innerHole * (0.45 + 0.85*fbm) * fadeOut)

	// Heat decays over time; cracks (ridge) stay hot longer.
	heat := mediatexpack.Clamp01((1.0-Smoothstep(0.12, 0.74, t))*(0.55+0.75*ridge) + flash*1.4 + shockRing*0.7)

	// Combine alpha from flash, shockwave, and cloud.
	edgeMask := 1.0 - Smoothstep(0.82, 0.99, dist)
	a = mediatexpack.Clamp01((cloudDensity*0.95 + flash*0.9 + shockRing*0.65) * edgeMask)
	if a <= 0.002 {
		return 0, 0, 0, 0, 0
	}

	// Blend between hot blackbody fireball and cool dark charcoal smoke.
	fr, fg, fb := blackbodyRamp(mediatexpack.Clamp01(heat), tint)
	smokeShade := 0.14 + 0.18*fbm
	sr, sg, sb := smokeShade, smokeShade*0.97, smokeShade*0.95

	fireWeight := mediatexpack.Clamp01(Smoothstep(0.12, 0.65, heat))
	r = Lerp(sr, fr, fireWeight)
	g = Lerp(sg, fg, fireWeight)
	b = Lerp(sb, fb, fireWeight)

	// Add pure white-hot flash lift at peak.
	if flash > 0.01 {
		r = mediatexpack.Clamp01(r + flash*0.85)
		g = mediatexpack.Clamp01(g + flash*0.82)
		b = mediatexpack.Clamp01(b + flash*0.72)
	}
	h = mediatexpack.Clamp01(cloudDensity*0.7 + shockRing*0.5 + flash*0.6)
	return r, g, b, a, h
}

// --- 4. Ripple: concentric expanding water/impact rings with smooth phase fade ---

func evalRipplePixel(u, v, t float64, loop bool, tint rgb3, seed uint64) (r, g, b, a, h float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	dist := math.Hypot(px, py)
	if dist > 0.98 {
		return 0, 0, 0, 0, 0
	}

	// Subtle organic angular perturbation using periodic angle coordinates.
	ang := math.Atan2(py, px)
	perturb := 0.018 * (math.Sin(3*ang+float64(seed%17)) + 0.6*math.Cos(5*ang-2*math.Pi*t))
	rad := math.Max(0, dist+perturb)

	const numRings = 3
	ringIntensity := 0.0
	waveHeight := 0.0

	for k := range numRings {
		var age float64
		if loop {
			age = math.Mod(t+float64(k)/float64(numRings), 1.0)
		} else {
			delay := float64(k) * 0.16
			age = (t - delay) / (1.0 - delay)
			if age < 0 || age > 1 {
				continue
			}
		}

		ringR := 0.06 + 0.86*age
		ringWidth := 0.035 + 0.045*age
		d := rad - ringR
		// Smooth bell crest for visibility + derivative-friendly profile for normal map.
		crest := math.Exp(-math.Pow(d/ringWidth, 2.0))
		phaseFade := Smoothstep(0.0, 0.12, age) * Smoothstep(1.0, 0.68, age)
		contrib := crest * phaseFade
		ringIntensity = math.Max(ringIntensity, contrib)
		waveHeight += contrib * (0.6 + 0.4*math.Cos(d/ringWidth*1.4))
	}

	edgeMask := 1.0 - Smoothstep(0.84, 0.98, dist)
	intensity := mediatexpack.Clamp01(ringIntensity * edgeMask)
	a = Smoothstep(0.02, 0.85, intensity)
	if a <= 0 {
		return 0, 0, 0, 0, 0
	}

	// Brighten ring crests toward white specular highlight.
	spec := math.Pow(intensity, 2.2)
	r = mediatexpack.Clamp01(Lerp(tint.r, 1.0, spec*0.72))
	g = mediatexpack.Clamp01(Lerp(tint.g, 1.0, spec*0.72))
	b = mediatexpack.Clamp01(Lerp(tint.b, 1.0, spec*0.72))
	h = mediatexpack.Clamp01(waveHeight * edgeMask)
	return r, g, b, a, h
}

// --- 5. Magic Ring: rotating arcane rune/geometric ring with pulsing arcs & particles ---

type magicRingSpec struct {
	starPoints int
	runeCount  int
	runeBits   []uint8
	moteCount  int
	moteR      []float64
	motePhase  []float64
	moteSpeed  []int
}

func buildMagicRingSpec(seed uint64) magicRingSpec {
	starPoints := 6
	if seed&1 == 1 {
		starPoints = 8
	}
	const runeCount = 16
	runeBits := make([]uint8, runeCount)
	for i := range runeCount {
		runeBits[i] = uint8(HashUint64(uint64(i), 7, seed) % 4)
	}
	const moteCount = 10
	moteR := make([]float64, moteCount)
	motePhase := make([]float64, moteCount)
	moteSpeed := make([]int, moteCount)
	for i := range moteCount {
		moteR[i] = 0.28 + HashFloat(uint64(i), 11, seed)*0.58
		motePhase[i] = HashFloat(uint64(i), 12, seed) * 2 * math.Pi
		sp := 1 + int(HashUint64(uint64(i), 13, seed)%2)
		if i%2 == 1 {
			sp = -sp
		}
		moteSpeed[i] = sp
	}
	return magicRingSpec{
		starPoints: starPoints,
		runeCount:  runeCount,
		runeBits:   runeBits,
		moteCount:  moteCount,
		moteR:      moteR,
		motePhase:  motePhase,
		moteSpeed:  moteSpeed,
	}
}

func evalMagicRingPixel(u, v, t float64, tint rgb3, spec magicRingSpec) (r, g, b, a, h float64) {
	px := (u - 0.5) * 2.0
	py := (v - 0.5) * 2.0
	rad := math.Hypot(px, py)
	if rad > 0.99 {
		return 0, 0, 0, 0, 0
	}
	ang := math.Atan2(py, px)
	pulse := 0.86 + 0.14*math.Sin(2*math.Pi*t)

	// Outer and inner concentric arcane rings.
	outerRing := math.Exp(-math.Pow((rad-0.78)/0.026, 2.0)) * pulse
	innerRing := math.Exp(-math.Pow((rad-0.54)/0.022, 2.0)) * (0.9 + 0.1*math.Cos(2*math.Pi*t))
	coreRing := math.Exp(-math.Pow((rad-0.22)/0.018, 2.0)) * 0.75 * pulse

	// Rotating inscribed geometric star (two overlapping polygons for hexagram/octagram).
	rot := 2 * math.Pi * t / float64(spec.starPoints/2)
	dPoly1 := regularPolygonEdgeDist(px, py, 0.52, spec.starPoints/2, rot)
	dPoly2 := regularPolygonEdgeDist(px, py, 0.52, spec.starPoints/2, rot+math.Pi/float64(spec.starPoints/2))
	star := math.Max(
		math.Exp(-math.Pow(dPoly1/0.020, 2.0)),
		math.Exp(-math.Pow(dPoly2/0.020, 2.0)),
	) * 0.92

	// Counter-rotating rune glyph band between r=0.58 and r=0.74.
	runeGlow := 0.0
	if rad >= 0.56 && rad <= 0.76 {
		runeAng := wrapAngle(ang + 2*math.Pi*t/4.0)
		sector := runeAng / (2 * math.Pi) * float64(spec.runeCount)
		idx := int(math.Floor(sector)) % spec.runeCount
		if idx < 0 {
			idx += spec.runeCount
		}
		localA := sector - math.Floor(sector) // [0, 1) within glyph cell
		localR := (rad - 0.58) / 0.16         // [0, 1] radially
		if localR >= 0 && localR <= 1 {
			dGlyph := evalRuneGlyph(localA, localR, spec.runeBits[idx])
			runeGlow = math.Exp(-math.Pow(dGlyph/0.08, 2.0)) * 0.85
		}
	}

	// Sweeping pulsing energy arcs around the outer ring.
	arcWave := math.Pow(0.5+0.5*math.Sin(3*ang-2*math.Pi*t), 4.0)
	energyArc := math.Exp(-math.Pow((rad-0.82)/0.055, 2.0)) * arcWave * 0.75

	// Orbiting glowing particles.
	motes := 0.0
	for i := range spec.moteCount {
		ma := spec.motePhase[i] + float64(spec.moteSpeed[i])*2*math.Pi*t
		mr := spec.moteR[i] + 0.03*math.Sin(2*math.Pi*t+spec.motePhase[i])
		mx := math.Cos(ma) * mr
		my := math.Sin(ma) * mr
		md := math.Hypot(px-mx, py-my)
		motes += math.Exp(-math.Pow(md/0.032, 2.0)) * (0.65 + 0.35*math.Sin(4*math.Pi*t+spec.motePhase[i]))
	}

	// Soft ambient radial halo.
	halo := math.Exp(-math.Pow((rad-0.66)/0.22, 2.0)) * 0.16 * pulse

	total := outerRing + innerRing + coreRing + star + runeGlow + energyArc + motes + halo
	edgeMask := 1.0 - Smoothstep(0.88, 0.99, rad)
	total *= edgeMask

	a = mediatexpack.Clamp01(Smoothstep(0.03, 0.95, total))
	if a <= 0 {
		return 0, 0, 0, 0, 0
	}

	hot := mediatexpack.Clamp01((total - 0.65) * 1.1)
	r = mediatexpack.Clamp01(Lerp(tint.r, 1.0, hot))
	g = mediatexpack.Clamp01(Lerp(tint.g, 1.0, hot))
	b = mediatexpack.Clamp01(Lerp(tint.b, 1.0, hot))
	h = mediatexpack.Clamp01(total * 0.7)
	return r, g, b, a, h
}

// regularPolygonEdgeDist returns the unsigned distance from (px, py) to the perimeter
// of a regular n-gon with circumradius R rotated by angle rot.
func regularPolygonEdgeDist(px, py, R float64, n int, rot float64) float64 {
	if n < 3 {
		return math.Abs(math.Hypot(px, py) - R)
	}
	step := 2 * math.Pi / float64(n)
	minD := math.MaxFloat64
	for i := range n {
		a0 := rot + float64(i)*step
		a1 := rot + float64(i+1)*step
		d := pointToSegmentDist(px, py, R*math.Cos(a0), R*math.Sin(a0), R*math.Cos(a1), R*math.Sin(a1))
		if d < minD {
			minD = d
		}
	}
	return minD
}

func evalRuneGlyph(la, lr float64, kind uint8) float64 {
	// Keep small margin between adjacent glyphs.
	if la < 0.18 || la > 0.82 {
		return 1.0
	}
	// Center coordinates in [-1, 1] inside the glyph cell.
	x := (la - 0.5) / 0.32
	y := (lr - 0.5) * 2.0
	switch kind {
	case 0: // vertical bar + cross tick
		return math.Min(pointToSegmentDist(x, y, 0, -0.8, 0, 0.8), pointToSegmentDist(x, y, -0.5, 0.1, 0.5, 0.1))
	case 1: // chevron
		return math.Min(pointToSegmentDist(x, y, -0.55, -0.6, 0, 0.7), pointToSegmentDist(x, y, 0, 0.7, 0.55, -0.6))
	case 2: // diamond
		d1 := math.Min(pointToSegmentDist(x, y, 0, -0.75, 0.55, 0), pointToSegmentDist(x, y, 0.55, 0, 0, 0.75))
		d2 := math.Min(pointToSegmentDist(x, y, 0, 0.75, -0.55, 0), pointToSegmentDist(x, y, -0.55, 0, 0, -0.75))
		return math.Min(d1, d2)
	default: // diagonal slash + dot
		return math.Min(pointToSegmentDist(x, y, -0.5, -0.7, 0.5, 0.7), math.Hypot(x-0.35, y+0.45))
	}
}

// --- 6. Sparks: radial burst of glowing streak embers with gravity arc and tail fade ---

type flipbookSpark struct {
	vx, vy float64
	delay  float64
	life   float64
	size   float64
	bright float64
}

func buildSparks(seed uint64) []flipbookSpark {
	const count = 28
	sparks := make([]flipbookSpark, count)
	for i := range count {
		ang := HashFloat(uint64(i), 21, seed) * 2 * math.Pi
		speed := 0.35 + HashFloat(uint64(i), 22, seed)*0.55
		// Bias slightly upward so gravity arcs look dramatic inside the frame.
		sparks[i] = flipbookSpark{
			vx:     math.Cos(ang) * speed,
			vy:     math.Sin(ang)*speed - 0.18,
			delay:  HashFloat(uint64(i), 23, seed),
			life:   0.55 + HashFloat(uint64(i), 24, seed)*0.40,
			size:   0.012 + HashFloat(uint64(i), 25, seed)*0.014,
			bright: 0.70 + HashFloat(uint64(i), 26, seed)*0.30,
		}
	}
	return sparks
}

func evalSparksPixel(u, v, t float64, loop bool, tint rgb3, sparks []flipbookSpark) (r, g, b, a, h float64) {
	const gravity = 0.85
	const drag = 0.65

	posAt := func(s flipbookSpark, age float64) (float64, float64) {
		// Exponential drag + downward gravity (+v is downward).
		e := (1.0 - math.Exp(-drag*age)) / drag
		x := 0.5 + s.vx*e
		y := 0.48 + s.vy*e + 0.5*gravity*age*age
		return x, y
	}

	accumGlow := 0.0
	accumHot := 0.0

	for _, s := range sparks {
		var age float64
		if loop {
			age = math.Mod(t+s.delay, 1.0)
		} else {
			start := s.delay * 0.14
			age = (t - start) / s.life
			if age < 0 || age > 1 {
				continue
			}
		}

		// Fade in quickly at launch, fade out smoothly near end of life.
		lifeFade := Smoothstep(0.0, 0.08, age) * Smoothstep(1.0, 0.65, age)
		if lifeFade <= 0.001 {
			continue
		}

		hx, hy := posAt(s, age)
		tailAge := math.Max(0, age-0.085)
		tx, ty := posAt(s, tailAge)

		d, proj := pointToSegmentDistParam(u, v, tx, ty, hx, hy)
		// Taper width from thin tail (proj=0) to bright head (proj=1).
		width := s.size * (0.35 + 0.65*proj)
		glow := math.Exp(-math.Pow(d/width, 2.0)) * (0.25 + 0.75*proj) * lifeFade * s.bright
		if glow > 0.001 {
			accumGlow += glow
			accumHot += glow * proj * proj
		}
	}

	// Small central ignition flash at very start of one-shot burst.
	if !loop && t < 0.2 {
		centerD := math.Hypot(u-0.5, v-0.48)
		flash := math.Exp(-math.Pow(t/0.09, 2.0)) * math.Exp(-math.Pow(centerD/0.12, 2.0))
		accumGlow += flash * 0.9
		accumHot += flash * 0.9
	}

	edgeMask := Smoothstep(0.0, 0.05, u) * Smoothstep(1.0, 0.95, u) *
		Smoothstep(0.0, 0.05, v) * Smoothstep(1.0, 0.95, v)
	accumGlow *= edgeMask
	accumHot *= edgeMask

	a = mediatexpack.Clamp01(Smoothstep(0.02, 0.95, accumGlow))
	if a <= 0 {
		return 0, 0, 0, 0, 0
	}

	hot := mediatexpack.Clamp01(accumHot * 1.15)
	r = mediatexpack.Clamp01(Lerp(tint.r, 1.0, hot))
	g = mediatexpack.Clamp01(Lerp(tint.g, 0.96, hot))
	b = mediatexpack.Clamp01(Lerp(tint.b, 0.80, hot))
	h = mediatexpack.Clamp01(accumGlow * 0.85)
	return r, g, b, a, h
}

// --- 7. Caustics: seamlessly looping animated Voronoi-ridge underwater caustic frames ---

func evalCausticsPixel(u, v, t float64, tint rgb3, seed uint64) (r, g, b, a, h float64) {
	// Two layered spatially-tileable, temporally-looping Voronoi ridge fields.
	c1 := periodicVoronoiRidge(u, v, t, 4, seed^0x7777)
	c2 := periodicVoronoiRidge(u+0.37, v+0.21, t, 6, seed^0x8888)
	base := mediatexpack.Clamp01(c1*0.72 + c2*0.48)

	// Subtle chromatic dispersion across R/G/B for realistic underwater refraction.
	cR := periodicVoronoiRidge(u+0.008, v+0.004, t, 4, seed^0x7777)*0.72 + c2*0.48
	cB := periodicVoronoiRidge(u-0.008, v-0.004, t, 4, seed^0x7777)*0.72 + c2*0.48

	spec := math.Pow(base, 2.4)
	r = mediatexpack.Clamp01(tint.r*mediatexpack.Clamp01(cR)*1.15 + spec*0.55)
	g = mediatexpack.Clamp01(tint.g*base*1.15 + spec*0.62)
	b = mediatexpack.Clamp01(tint.b*mediatexpack.Clamp01(cB)*1.15 + spec*0.70)

	a = mediatexpack.Clamp01(0.12 + 0.88*Smoothstep(0.05, 0.88, base))
	h = base
	return r, g, b, a, h
}

// periodicVoronoiRidge computes a sharp luminous Voronoi ridge in [0, 1] that tiles
// seamlessly in (u, v) over [0, 1)^2 and loops seamlessly in t over [0, 1).
func periodicVoronoiRidge(u, v, t float64, cells int, seed uint64) float64 {
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	d1 := math.MaxFloat64
	d2 := math.MaxFloat64
	omega := 2 * math.Pi * t

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := ModPos(cx, cells)
			wy := ModPos(cy, cells)

			px0 := HashFloat(uint64(wx), uint64(wy)*31+1, seed)
			py0 := HashFloat(uint64(wx), uint64(wy)*31+2, seed)
			phase := HashFloat(uint64(wx), uint64(wy)*31+3, seed) * 2 * math.Pi
			orbitR := 0.16 + 0.16*HashFloat(uint64(wx), uint64(wy)*31+4, seed)

			// Feature point orbits on a closed circle so t=0 and t=1 are identical.
			ptX := float64(cx) + 0.5 + (px0-0.5)*0.45 + orbitR*math.Cos(omega+phase)
			ptY := float64(cy) + 0.5 + (py0-0.5)*0.45 + orbitR*math.Sin(omega+phase)

			ddx := ptX - fx
			ddy := ptY - fy
			d := math.Hypot(ddx, ddy)
			if d < d1 {
				d2 = d1
				d1 = d
			} else if d < d2 {
				d2 = d
			}
		}
	}

	edge := d2 - d1
	ridge := 1.0 - Smoothstep(0.0, 0.28, edge)
	return math.Pow(ridge, 2.4)
}

// --- Deterministic periodic 3D value noise & FBM ---

func periodicFBM3D(x, y, z float64, px, py, pz, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := range octaves {
		sum += amp * periodicNoise3D(x*freq, y*freq, z*freq, px*int(freq), py*int(freq), pz*int(freq), seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func periodicNoise3D(x, y, z float64, px, py, pz int, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	iz := int(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	ux := fade5(fx)
	uy := fade5(fy)
	uz := fade5(fz)

	x0, x1 := wrapPeriod(ix, px), wrapPeriod(ix+1, px)
	y0, y1 := wrapPeriod(iy, py), wrapPeriod(iy+1, py)
	z0, z1 := wrapPeriod(iz, pz), wrapPeriod(iz+1, pz)

	c000 := hash3D(x0, y0, z0, seed)
	c100 := hash3D(x1, y0, z0, seed)
	c010 := hash3D(x0, y1, z0, seed)
	c110 := hash3D(x1, y1, z0, seed)
	c001 := hash3D(x0, y0, z1, seed)
	c101 := hash3D(x1, y0, z1, seed)
	c011 := hash3D(x0, y1, z1, seed)
	c111 := hash3D(x1, y1, z1, seed)

	nx00 := Lerp(c000, c100, ux)
	nx10 := Lerp(c010, c110, ux)
	nx01 := Lerp(c001, c101, ux)
	nx11 := Lerp(c011, c111, ux)

	nxy0 := Lerp(nx00, nx10, uy)
	nxy1 := Lerp(nx01, nx11, uy)
	return Lerp(nxy0, nxy1, uz)
}

func wrapPeriod(v, p int) int {
	if p <= 0 {
		return v
	}
	return ModPos(v, p)
}

func ModPos(v, p int) int {
	r := v % p
	if r < 0 {
		r += p
	}
	return r
}

func fade5(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func Lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func Smoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func wrapAngle(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

func pointToSegmentDist(px, py, ax, ay, bx, by float64) float64 {
	d, _ := pointToSegmentDistParam(px, py, ax, ay, bx, by)
	return d
}

func pointToSegmentDistParam(px, py, ax, ay, bx, by float64) (dist, t float64) {
	abx := bx - ax
	aby := by - ay
	apx := px - ax
	apy := py - ay
	abLen2 := abx*abx + aby*aby
	if abLen2 <= 1e-12 {
		return math.Hypot(apx, apy), 1.0
	}
	t = mediatexpack.Clamp01((apx*abx + apy*aby) / abLen2)
	cx := ax + abx*t
	cy := ay + aby*t
	return math.Hypot(px-cx, py-cy), t
}

func HashUint64(a, b, seed uint64) uint64 {
	x := seed ^ (a * 0x9e3779b97f4a7c15) ^ (b * 0xbf58476d1ce4e5b9)
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func HashFloat(a, b, seed uint64) float64 {
	h := HashUint64(a, b, seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func hash3D(x, y, z int, seed uint64) float64 {
	h := seed ^ (uint64(x) * 0x9e3779b97f4a7c15) ^ (uint64(y) * 0xbf58476d1ce4e5b9) ^ (uint64(z) * 0x94d049bb133111eb)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}
