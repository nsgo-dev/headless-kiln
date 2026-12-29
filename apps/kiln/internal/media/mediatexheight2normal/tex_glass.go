package mediatexheight2normal

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexGlassMode names a procedural architectural or rain-streaked glass synthesis mode.
type TexGlassMode string

const (
	TexGlassRaindrops TexGlassMode = "raindrops"
	TexGlassFrosted   TexGlassMode = "frosted"
	TexGlassFluted    TexGlassMode = "fluted"
	TexGlassShattered TexGlassMode = "shattered"
)

const (
	DefaultTexGlassMode    = TexGlassRaindrops
	DefaultTexGlassWidth   = 512
	DefaultTexGlassHeight  = 512
	MinTexGlassDim         = 32
	MaxTexGlassDim         = 4096
	DefaultTexGlassScale   = 12
	MinTexGlassScale       = 2
	MaxTexGlassScale       = 64
	DefaultTexGlassDensity = 0.6
	MinTexGlassDensity     = 0.1
	MaxTexGlassDensity     = 1.0
	DefaultTexGlassPhase   = 0.0
	DefaultTexGlassTint    = "#BAE6FD"
	DefaultTexGlassSeed    = int64(1)
)

const tglsTwoPi = 2.0 * math.Pi

// ListTexGlassModes returns all supported texglass mode names in canonical order.
func ListTexGlassModes() []string {
	return []string{
		string(TexGlassRaindrops),
		string(TexGlassFrosted),
		string(TexGlassFluted),
		string(TexGlassShattered),
	}
}

// ParseTexGlassMode validates and normalizes a texglass mode name.
func ParseTexGlassMode(raw string) (TexGlassMode, error) {
	m := TexGlassMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexGlassRaindrops, TexGlassFrosted, TexGlassFluted, TexGlassShattered:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex glass mode %q (want %s)", raw, strings.Join(ListTexGlassModes(), ", "))
	}
}

// TexGlassOptions configures GenerateTexGlass and GenerateTexGlassFile.
// Zero-value fields use defaults. NormalMap and HeightMap are mutually exclusive.
type TexGlassOptions struct {
	Width     int
	Height    int
	Mode      TexGlassMode
	Scale     int
	Density   float64
	Phase     float64
	Tint      string
	NormalMap bool
	HeightMap bool
	Seed      int64
}

// DefaultTexGlassOptions returns TexGlassOptions populated with defaults.
func DefaultTexGlassOptions() TexGlassOptions {
	return TexGlassOptions{
		Width:   DefaultTexGlassWidth,
		Height:  DefaultTexGlassHeight,
		Mode:    DefaultTexGlassMode,
		Scale:   DefaultTexGlassScale,
		Density: DefaultTexGlassDensity,
		Phase:   DefaultTexGlassPhase,
		Tint:    DefaultTexGlassTint,
		Seed:    DefaultTexGlassSeed,
	}
}

// TexGlassReport summarizes a generated seamless tileable architectural or rain-streaked glass texture.
type TexGlassReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Phase            float64 `json:"phase"`
	NormalMap        bool    `json:"normalMap"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tglsParams struct {
	width     int
	height    int
	mode      TexGlassMode
	scale     int
	density   float64
	phase     float64
	tint      [3]float64
	normalMap bool
	heightMap bool
	seed      int64
}

type tglsVoronoiSample struct {
	f1       float64
	f2       float64
	edgeDist float64
	cellID   float64
	localX   float64
	localY   float64
}

// GenerateTexGlass synthesizes a strictly 2D-periodic seamless tileable glass texture
// as tinted albedo, grayscale height/roughness map, or tangent-space refraction normal map.
func GenerateTexGlass(opts TexGlassOptions) (*image.NRGBA, TexGlassReport, error) {
	p, err := tglsResolve(opts)
	if err != nil {
		return nil, TexGlassReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	var heights []float64
	if p.normalMap {
		heights = make([]float64, p.width*p.height)
	}

	lumSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		hRow := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var heightVal float64

			switch p.mode {
			case TexGlassFrosted:
				rgb, heightVal = tglsEvalFrosted(u, v, p)
			case TexGlassFluted:
				rgb, heightVal = tglsEvalFluted(u, v, p)
			case TexGlassShattered:
				rgb, heightVal = tglsEvalShattered(u, v, p)
			default: // TexGlassRaindrops
				rgb, heightVal = tglsEvalRaindrops(u, v, p)
			}

			if p.normalMap {
				heights[hRow+x] = heightVal
				continue
			}

			o := rowOff + x*4
			if p.heightMap {
				g := tglsQuantizeU8(heightVal)
				img.Pix[o+0] = g
				img.Pix[o+1] = g
				img.Pix[o+2] = g
				img.Pix[o+3] = 255
				lumSum += float64(g) / 255.0
			} else {
				r := tglsQuantizeU8(rgb[0])
				g := tglsQuantizeU8(rgb[1])
				b := tglsQuantizeU8(rgb[2])
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	if p.normalMap {
		strength := tglsNormalStrength(p.mode, p.width, p.height)
		for y := range p.height {
			yUp := (y - 1 + p.height) % p.height
			yDn := (y + 1) % p.height
			rowOff := y * img.Stride
			rowCur := y * p.width
			rowUp := yUp * p.width
			rowDn := yDn * p.width
			for x := range p.width {
				xL := (x - 1 + p.width) % p.width
				xR := (x + 1) % p.width

				dhx := (heights[rowCur+xR] - heights[rowCur+xL]) * 0.5 * strength
				dhy := (heights[rowDn+x] - heights[rowUp+x]) * 0.5 * strength

				// Clamp slope magnitude so nz stays strongly positive (B > 128) even on sharp fracture edges.
				dhx = tglsClamp(dhx, -2.5, 2.5)
				dhy = tglsClamp(dhy, -2.5, 2.5)

				nx := -dhx
				ny := -dhy
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				nx *= invLen
				ny *= invLen
				nz *= invLen

				r := tglsQuantizeU8(nx*0.5 + 0.5)
				g := tglsQuantizeU8(ny*0.5 + 0.5)
				b := tglsQuantizeU8(nz*0.5 + 0.5)
				if b <= 128 {
					b = 129
				}

				o := rowOff + x*4
				img.Pix[o+0] = r
				img.Pix[o+1] = g
				img.Pix[o+2] = b
				img.Pix[o+3] = 255
				lumSum += (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
			}
		}
	}

	hDiff, vDiff := tglsSeamMAE(img)
	report := TexGlassReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Scale:            p.scale,
		Phase:            tglsRound6(p.phase),
		NormalMap:        p.normalMap,
		HeightMap:        p.heightMap,
		MeanLuminance:    tglsRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tglsRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexGlassFile generates a seamless glass texture and writes it atomically as PNG.
func GenerateTexGlassFile(outPath string, opts TexGlassOptions) (TexGlassReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexGlassReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexGlass(opts)
	if err != nil {
		return TexGlassReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexGlassReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexGlassReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tglsResolve(opts TexGlassOptions) (tglsParams, error) {
	if opts.NormalMap && opts.HeightMap {
		return tglsParams{}, fmt.Errorf("media: cannot enable both normal-map and heightmap simultaneously")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexGlassMode
	}
	mode, err := ParseTexGlassMode(string(mode))
	if err != nil {
		return tglsParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexGlassWidth
	}
	if w < MinTexGlassDim || w > MaxTexGlassDim {
		return tglsParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexGlassDim, MaxTexGlassDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexGlassHeight
	}
	if h < MinTexGlassDim || h > MaxTexGlassDim {
		return tglsParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexGlassDim, MaxTexGlassDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexGlassScale
	}
	if scale < MinTexGlassScale || scale > MaxTexGlassScale {
		return tglsParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexGlassScale, MaxTexGlassScale, scale)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexGlassDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexGlassDensity || density > MaxTexGlassDensity {
		return tglsParams{}, fmt.Errorf("media: density must be between %g and %g, got %v", MinTexGlassDensity, MaxTexGlassDensity, density)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return tglsParams{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := tglsWrapPhase(opts.Phase)

	tintStr := strings.TrimSpace(opts.Tint)
	if tintStr == "" {
		tintStr = DefaultTexGlassTint
	}
	tintCol, err := tglsParseHexRGB(tintStr)
	if err != nil {
		return tglsParams{}, diag.Usagef("-tint: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexGlassSeed
	}

	return tglsParams{
		width:     w,
		height:    h,
		mode:      mode,
		scale:     scale,
		density:   density,
		phase:     phase,
		tint:      tintCol,
		normalMap: opts.NormalMap,
		heightMap: opts.HeightMap,
		seed:      seed,
	}, nil
}

func tglsNormalStrength(mode TexGlassMode, width, height int) float64 {
	resScale := math.Sqrt(float64(width*height)) / 256.0
	if resScale < 0.5 {
		resScale = 0.5
	}
	if resScale > 4.0 {
		resScale = 4.0
	}
	switch mode {
	case TexGlassFrosted:
		return 3.2 * resScale
	case TexGlassFluted:
		return 5.5 * resScale
	case TexGlassShattered:
		return 6.0 * resScale
	default: // TexGlassRaindrops
		return 6.5 * resScale
	}
}

// tglsEvalRaindrops synthesizes toroidal dome-shaped water droplets and vertical running rain trails
// sliding down wet window glass, with strictly periodic downward scrolling driven by p.phase.
func tglsEvalRaindrops(u, v float64, p tglsParams) ([3]float64, float64) {
	// Layer 1: Primary falling runner drops + snaking vertical trails with trailing micro-beads.
	cols := p.scale
	rows := max(2, p.scale/2)
	runnerH, runnerSpec, runnerRim, trailMask := tglsEvalRunnerLayer(u, v, cols, rows, p.density, p.phase, p.seed+101)

	// Layer 2: Secondary smaller static clinging droplets scattered over the glass.
	staticScale := min(MaxTexGlassScale*2, p.scale*2)
	staticH, staticSpec, staticRim := tglsEvalStaticDrops(u, v, staticScale, staticScale, p.density, p.seed+307)

	// Layer 3: Fine condensation micro-mist droplets.
	mistScale := min(MaxTexGlassScale*3, p.scale*3)
	mistH, _, _ := tglsEvalStaticDrops(u+0.17, v+0.29, mistScale, mistScale, p.density*0.85, p.seed+613)

	// Ambient wet glass condensation haze (strictly periodic fBm).
	haze := tglsFBM(u, v, max(2, p.scale/2), max(2, p.scale/2), 3, p.seed+911)
	// Running trails wipe the condensation haze clean along their wake.
	condensation := tglsClamp01((0.35 + 0.45*haze) * (1.0 - 0.85*trailMask))

	// Combine droplet dome heights.
	dropH := max(runnerH, staticH*0.72)
	dropH = max(dropH, mistH*0.32)
	heightVal := tglsClamp01(0.10 + 0.06*condensation + 0.84*dropH)

	// Glass color synthesis: deep cool window pane + translucent mist + bright refracting droplets.
	deepGlass := tglsScaleRGB(p.tint, 0.28)
	midGlass := tglsScaleRGB(p.tint, 0.56)
	brightGlass := tglsLerpRGB(p.tint, [3]float64{1.0, 1.0, 1.0}, 0.55)
	specWhite := [3]float64{0.97, 0.99, 1.0}

	rgb := tglsLerpRGB(deepGlass, midGlass, 0.35+0.45*condensation)
	// Wiped wet trail looks darker and clearer than misted glass.
	rgb = tglsLerpRGB(rgb, tglsScaleRGB(p.tint, 0.34), trailMask*0.45)

	// Droplet lens body, refractive rim darkening, and crisp specular highlights.
	rim := tglsClamp01(max(runnerRim, staticRim*0.75))
	spec := tglsClamp01(max(runnerSpec, staticSpec*0.80))
	rgb = tglsLerpRGB(rgb, tglsScaleRGB(deepGlass, 0.55), rim*0.65)
	rgb = tglsLerpRGB(rgb, brightGlass, tglsClamp01(dropH*0.68))
	rgb = tglsLerpRGB(rgb, specWhite, spec*0.92)

	return rgb, heightVal
}

// tglsEvalRunnerLayer evaluates periodic falling raindrop heads and their trailing wet streaks.
func tglsEvalRunnerLayer(u, v float64, cols, rows int, density, phase float64, seed int64) (height, spec, rim, trail float64) {
	fx := u * float64(cols)
	ix := int(math.Floor(fx))

	for dx := -1; dx <= 1; dx++ {
		cx := tglsMod(ix+dx, cols)
		// Integer vertical scroll speed (1 or 2 tile cycles per unit phase) keeps phase=0 and phase=1 bit-exact.
		speed := 1.0
		if tglsHash2F(cx, 0, seed+17) > 0.55 {
			speed = 2.0
		}
		vScrolled := tglsWrap01(v - speed*phase)
		fy := vScrolled * float64(rows)
		iy := int(math.Floor(fy))

		// Subtle snaking horizontal wiggle along the column, strictly periodic in vScrolled.
		wigglePhase := tglsHash2F(cx, 1, seed+31) * tglsTwoPi
		wiggle := 0.14 * math.Sin(tglsTwoPi*vScrolled*float64(rows)+wigglePhase)

		for dy := -1; dy <= 1; dy++ {
			cy := tglsMod(iy+dy, rows)
			if tglsHash2F(cx, cy, seed+53) > 0.25+0.72*density {
				continue
			}

			// Drop center in cell coordinates.
			ox := 0.22 + 0.56*tglsHash2F(cx, cy, seed+71)
			oy := 0.20 + 0.62*tglsHash2F(cx, cy, seed+89)
			rad := 0.14 + 0.16*tglsHash2F(cx, cy, seed+113)

			// Distance from pixel to drop center in cell space.
			rx := (fx - float64(ix+dx)) - (ox + wiggle)
			ry := (fy - float64(iy+dy)) - oy

			// Teardrop head: slightly elongated vertically, wider at bottom.
			aspectY := 1.35
			taper := 1.0
			if ry < 0 {
				taper = 1.0 + 0.45*tglsClamp01(-ry/(rad*aspectY))
			}
			nx := (rx * taper) / rad
			ny := ry / (rad * aspectY)
			r2 := nx*nx + ny*ny
			if r2 < 1.0 {
				dome := math.Sqrt(1.0 - r2)
				// Smooth feather right at boundary for clean normals.
				edgeFade := tglsSmoothstep(1.0, 0.82, math.Sqrt(r2))
				h := dome * edgeFade
				if h > height {
					height = h
				}
				// Specular highlight in upper-left quadrant of dome.
				sx := nx + 0.36
				sy := ny + 0.36
				s := tglsSmoothstep(0.42, 0.04, math.Hypot(sx, sy)) * edgeFade
				if s > spec {
					spec = s
				}
				// Dark refractive bottom-right rim.
				rm := tglsSmoothstep(0.62, 0.96, math.Sqrt(r2)) * tglsSmoothstep(-0.2, 0.6, nx+ny)
				if rm > rim {
					rim = rm
				}
			}

			// Vertical wet trail extending upward (ry < 0) behind the falling drop.
			trailLen := 0.65 + 0.30*tglsHash2F(cx, cy, seed+137)
			if ry < 0 && ry > -trailLen {
				tFrac := -ry / trailLen // 0 at drop head, 1 at tail tip
				trailW := rad * (0.42 * (1.0 - 0.65*tFrac))
				ax := math.Abs(rx)
				if ax < trailW*1.6 {
					tProfile := (1.0 - tglsSmoothstep(0.0, trailW, ax)) * (1.0 - tglsSmoothstep(0.65, 1.0, tFrac))
					if tProfile > trail {
						trail = tProfile
					}
					// Periodic trailing micro-beads left behind along the wet streak.
					beadPhase := tFrac * 5.0
					beadLocal := beadPhase - math.Floor(beadPhase) - 0.5
					beadR := math.Hypot(rx/(trailW*1.15), beadLocal*2.2)
					if beadR < 1.0 {
						bh := 0.42 * (1.0 - 0.5*tFrac) * math.Sqrt(1.0-beadR*beadR)
						if bh > height {
							height = bh
						}
					}
					th := 0.24 * tProfile
					if th > height {
						height = th
					}
				}
			}
		}
	}
	return height, spec, rim, trail
}

// tglsEvalStaticDrops evaluates a periodic grid of clinging hemispherical water droplets.
func tglsEvalStaticDrops(u, v float64, px, py int, density float64, seed int64) (height, spec, rim float64) {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	thresh := 0.18 + 0.76*density
	for dy := -1; dy <= 1; dy++ {
		cy := tglsMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tglsMod(ix+dx, px)
			if tglsHash2F(cx, cy, seed+19) > thresh {
				continue
			}
			ox := 0.20 + 0.60*tglsHash2F(cx, cy, seed+43)
			oy := 0.20 + 0.60*tglsHash2F(cx, cy, seed+67)
			rad := 0.14 + 0.22*tglsHash2F(cx, cy, seed+97)

			rx := lx - (float64(dx) + ox)
			ry := ly - (float64(dy) + oy)
			nx := rx / rad
			ny := ry / (rad * 1.12)
			r2 := nx*nx + ny*ny
			if r2 < 1.0 {
				r := math.Sqrt(r2)
				h := math.Sqrt(1.0-r2) * tglsSmoothstep(1.0, 0.80, r)
				if h > height {
					height = h
				}
				s := tglsSmoothstep(0.45, 0.05, math.Hypot(nx+0.34, ny+0.34))
				if s > spec {
					spec = s
				}
				rm := tglsSmoothstep(0.60, 0.96, r) * tglsSmoothstep(-0.2, 0.6, nx+ny)
				if rm > rim {
					rim = rm
				}
			}
		}
	}
	return height, spec, rim
}

// tglsEvalFrosted synthesizes fine sandblasted acid-etched micro-crystal privacy glass
// with soft mottled translucency and subtle crystalline grain.
func tglsEvalFrosted(u, v float64, p tglsParams) ([3]float64, float64) {
	vScroll := tglsWrap01(v - p.phase)

	// Soft mottled translucent depth clouds behind the etched surface.
	mottleMacro := tglsFBM(u, vScroll, p.scale, p.scale, 4, p.seed+201)
	mottleMid := tglsFBM(u+0.31, v+0.19, p.scale*2, p.scale*2, 3, p.seed+311)

	// Fine sandblasted acid-etched micro-crystal grain.
	grainScale := min(MaxTexGlassScale*4, p.scale*4)
	microVor := tglsVoronoi(u+0.07, v+0.13, grainScale, grainScale, p.seed+433)
	crystalFacet := tglsClamp01(0.55*(1.0-microVor.f1) + 0.45*microVor.cellID)

	fineNoise := tglsPerlin(u+0.41, v+0.27, grainScale, grainScale, p.seed+547)
	etchGrain := tglsClamp01(0.58*crystalFacet + 0.42*fineNoise)

	// Density controls etching intensity and sparkle contrast.
	etchStrength := 0.35 + 0.65*p.density
	frostField := tglsClamp01(0.45*mottleMacro + 0.25*mottleMid + 0.30*etchGrain)
	sparkle := tglsSmoothstep(0.74, 0.96, crystalFacet) * etchStrength

	// Height/roughness map: fine micro-crystal relief over gentle translucent waves.
	heightVal := tglsClamp01(0.18 + 0.32*mottleMacro + (0.48*etchGrain)*etchStrength + 0.12*sparkle)

	// Milky cool translucent privacy-glass palette.
	shadowGlass := tglsScaleRGB(p.tint, 0.52)
	bodyGlass := tglsLerpRGB(p.tint, [3]float64{0.92, 0.96, 0.99}, 0.48)
	brightEtch := tglsLerpRGB(p.tint, [3]float64{1.0, 1.0, 1.0}, 0.84)

	rgb := tglsLerpRGB(shadowGlass, bodyGlass, tglsSmoothstep(0.15, 0.85, frostField))
	rgb = tglsLerpRGB(rgb, brightEtch, tglsClamp01(etchGrain*0.42*etchStrength+sparkle*0.55))

	return rgb, heightVal
}

// tglsEvalFluted synthesizes architectural vertical semicircular ribbed / reeded glass flutes
// with crisp groove transitions and subtle background refraction streaks.
func tglsEvalFluted(u, v float64, p tglsParams) ([3]float64, float64) {
	// Exact integer p.scale flutes across u in [0, 1) guarantees exact horizontal periodicity.
	fu := u * float64(p.scale)
	t := fu - math.Floor(fu) // [0, 1) within a single flute
	x := (t - 0.5) * 2.0     // [-1, 1] across the semicircular rib

	// Semicircular rib cross-section with slight fillet (0.92) to keep normal slope smooth at grooves.
	arch := math.Sqrt(max(0.0, 1.0-0.92*x*x))
	// Subtle vertical glass drawing imperfection and gentle phase-scrolling ambient refraction.
	vScroll := tglsWrap01(v - p.phase)
	streak := tglsFBM(u, vScroll, p.scale, max(2, p.scale/2), 3, p.seed+701)
	microEtch := tglsPerlin(u+0.13, v+0.29, p.scale*3, p.scale*2, p.seed+823)

	// Density adjusts flute relief depth and subtle frosted edge diffusion.
	depth := 0.55 + 0.45*p.density
	grooveMask := tglsSmoothstep(0.78, 1.0, math.Abs(x))
	heightVal := tglsClamp01(0.08 + 0.84*arch*depth + 0.05*(streak-0.5) + 0.03*(microEtch-0.5))

	// Architectural glass refraction shading: saturated glass tint in grooves, crisp caustic rim,
	// bright vertical specular reflection along the convex rib crest.
	grooveRGB := tglsScaleRGB(p.tint, 0.32)
	bodyRGB := tglsLerpRGB(p.tint, [3]float64{0.92, 0.97, 1.0}, 0.30)
	crestRGB := tglsLerpRGB(p.tint, [3]float64{1.0, 1.0, 1.0}, 0.78)

	// Offset specular highlight slightly off-center like directional architectural lighting.
	specBand := math.Exp(-14.0 * (x + 0.28) * (x + 0.28))
	causticEdge := tglsSmoothstep(0.55, 0.88, math.Abs(x)) * (1.0 - tglsSmoothstep(0.88, 1.0, math.Abs(x)))

	rgb := tglsLerpRGB(grooveRGB, bodyRGB, tglsSmoothstep(0.15, 0.92, arch))
	rgb = tglsLerpRGB(rgb, tglsScaleRGB(p.tint, 0.75), streak*0.25)
	rgb = tglsLerpRGB(rgb, crestRGB, tglsClamp01(specBand*0.72+causticEdge*0.48))
	rgb = tglsLerpRGB(rgb, tglsScaleRGB(grooveRGB, 0.65), grooveMask*0.55)

	return rgb, heightVal
}

// tglsEvalShattered synthesizes dense tempered-glass spiderweb Voronoi fracture mosaics
// with per-shard facet tilts and bright micro-crack internal-reflection highlights.
func tglsEvalShattered(u, v float64, p tglsParams) ([3]float64, float64) {
	vScroll := tglsWrap01(v - p.phase)

	// Mild periodic domain warp gives organic stress-fracture curvature.
	wu, wv := tglsDomainWarp(u, v, p.scale, p.scale, 0.14, p.seed+1009)

	// Primary tempered-glass Voronoi shards.
	primaryVor := tglsVoronoi(wu, wv, p.scale, p.scale, p.seed+1103)
	crackW := 0.045 + 0.055*p.density
	primaryCrack := 1.0 - tglsSmoothstep(0.012, crackW, primaryVor.edgeDist)
	primaryGlow := 1.0 - tglsSmoothstep(0.018, crackW*2.2, primaryVor.edgeDist)

	// Secondary fine spiderweb micro-crazing inside shards.
	secScale := min(MaxTexGlassScale*2, p.scale*2)
	secVor := tglsVoronoi(wu+0.19, wv+0.37, secScale, secScale, p.seed+1217)
	secCrack := (1.0 - tglsSmoothstep(0.012, 0.045+0.045*p.density, secVor.edgeDist)) * p.density

	// Per-shard deterministic facet tilt and elevation offset.
	shardAngle := primaryVor.cellID * tglsTwoPi
	tilt := (math.Cos(shardAngle)*primaryVor.localX + math.Sin(shardAngle)*primaryVor.localY) * 0.16
	shardBase := 0.58 + 0.16*(primaryVor.cellID-0.5) + tilt

	// Subtle ambient reflection across the fractured pane.
	envRefl := tglsFBM(u, vScroll, max(2, p.scale/2), max(2, p.scale/2), 3, p.seed+1301)

	// Height: faceted tilted shards separated by carved crack grooves.
	crackCarve := primaryCrack*0.42 + secCrack*0.16
	heightVal := tglsClamp01(shardBase - crackCarve + 0.08*envRefl)

	// Color: cool tinted shards catching light at varied angles + bright crystalline micro-crack highlights.
	deepShard := tglsScaleRGB(p.tint, 0.38)
	midShard := tglsScaleRGB(p.tint, 0.68)
	brightShard := tglsLerpRGB(p.tint, [3]float64{0.96, 0.99, 1.0}, 0.50)
	crackWhite := [3]float64{0.95, 0.99, 1.0}

	facetLit := tglsClamp01(0.45 + 0.35*(primaryVor.cellID-0.5) + 0.55*tilt + 0.25*(envRefl-0.5))
	rgb := tglsLerpRGB(deepShard, midShard, tglsSmoothstep(0.10, 0.75, facetLit))
	rgb = tglsLerpRGB(rgb, brightShard, tglsSmoothstep(0.62, 0.95, facetLit)*0.65)

	// Internal-reflection micro-crack halo and crisp bright fracture line.
	rgb = tglsLerpRGB(rgb, brightShard, primaryGlow*0.38)
	rgb = tglsLerpRGB(rgb, crackWhite, tglsClamp01(primaryCrack*0.82+secCrack*0.42))

	return rgb, heightVal
}

// tglsDomainWarp applies a strictly periodic 2D gradient-noise domain warp.
func tglsDomainWarp(u, v float64, px, py int, amp float64, seed int64) (float64, float64) {
	nx := tglsPerlin(u+0.13, v+0.29, px, py, seed+17) - 0.5
	ny := tglsPerlin(u+0.47, v+0.61, px, py, seed+53) - 0.5
	scaleU := amp / float64(px)
	scaleV := amp / float64(py)
	return u + nx*scaleU, v + ny*scaleV
}

// tglsFBM evaluates strictly periodic multi-octave 2D Perlin noise in [0, 1].
func tglsFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	ampSum := 0.0
	amp := 1.0
	fx, fy := px, py
	for i := range octaves {
		sum += tglsPerlin(u, v, fx, fy, seed+int64(i)*1299709) * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tglsClamp01(sum / ampSum)
}

// tglsPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tglsPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tglsMod(x0, px)
	iy0 := tglsMod(y0, py)
	ix1 := tglsMod(x0+1, px)
	iy1 := tglsMod(y0+1, py)

	n00 := tglsGradDot(ix0, iy0, tx, ty, seed)
	n10 := tglsGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tglsGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tglsGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tglsFade(tx)
	sy := tglsFade(ty)

	nx0 := tglsLerp(n00, n10, sx)
	nx1 := tglsLerp(n01, n11, sx)
	n := tglsLerp(nx0, nx1, sy)

	return tglsClamp01(0.5 + 0.5*n*1.35)
}

func tglsGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tglsHash2F(ix, iy, seed) * tglsTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tglsVoronoi evaluates strictly periodic 2D Voronoi F1, F2, exact bisector edge distance, winning cell ID, and local offset.
func tglsVoronoi(u, v float64, px, py int, seed int64) tglsVoronoiSample {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	var pts [9][2]float64
	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestIdx := 0
	cellID := 0.0

	idx := 0
	for dy := -1; dy <= 1; dy++ {
		cy := tglsMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tglsMod(ix+dx, px)
			ox := 0.12 + 0.76*tglsHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tglsHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			pts[idx] = [2]float64{rx, ry}
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestIdx = idx
				cellID = tglsHash2F(cx, cy, seed+89)
			} else if dist < d2 {
				d2 = dist
			}
			idx++
		}
	}

	p1 := pts[bestIdx]
	minEdgeDist := math.Inf(1)
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		p2 := pts[i]
		dx := p2[0] - p1[0]
		dy := p2[1] - p1[1]
		lenD := math.Hypot(dx, dy)
		if lenD < 1e-9 {
			continue
		}
		mx := 0.5 * (p1[0] + p2[0])
		my := 0.5 * (p1[1] + p2[1])
		eDist := (mx*dx + my*dy) / lenD
		if eDist < minEdgeDist {
			minEdgeDist = eDist
		}
	}
	if math.IsInf(minEdgeDist, 1) {
		minEdgeDist = d2 - d1
	}

	return tglsVoronoiSample{
		f1:       d1,
		f2:       d2,
		edgeDist: max(0.0, minEdgeDist),
		cellID:   cellID,
		localX:   -p1[0],
		localY:   -p1[1],
	}
}

// tglsSeamMAE measures normalized RGB channel mean absolute error across horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tglsSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tglsParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tglsParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// tglsHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tglsHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tglsWrapPhase(p float64) float64 {
	w := p - math.Floor(p)
	if w >= 1.0 || w <= 0.0 {
		return 0.0
	}
	return w
}

func tglsWrap01(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 || w <= 0.0 {
		return 0.0
	}
	return w
}

func tglsFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tglsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tglsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tglsMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tglsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tglsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tglsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tglsLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tglsClamp01(a[0] + (b[0]-a[0])*t),
		tglsClamp01(a[1] + (b[1]-a[1])*t),
		tglsClamp01(a[2] + (b[2]-a[2])*t),
	}
}

func tglsScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tglsClamp01(c[0] * s),
		tglsClamp01(c[1] * s),
		tglsClamp01(c[2] * s),
	}
}

func tglsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tglsClamp01(v) * 255.0))
}

func tglsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
