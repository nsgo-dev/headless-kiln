package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexLavaMode names a procedural volcanic magma or plasma fissure synthesis mode.
type TexLavaMode string

const (
	TexLavaModeCracked TexLavaMode = "cracked"
	TexLavaModeFlowing TexLavaMode = "flowing"
	TexLavaModeEmbers  TexLavaMode = "embers"
	TexLavaModePlasma  TexLavaMode = "plasma"
)

const (
	DefaultTexLavaWidth      = 512
	DefaultTexLavaHeight     = 512
	MinTexLavaDim            = 16
	MaxTexLavaDim            = 4096
	DefaultTexLavaMode       = TexLavaModeCracked
	DefaultTexLavaScale      = 6
	MinTexLavaScale          = 2
	MaxTexLavaScale          = 32
	DefaultTexLavaHeat       = 0.55
	MinTexLavaHeat           = 0.05
	MaxTexLavaHeat           = 1.0
	DefaultTexLavaWarp       = 1.2
	MinTexLavaWarp           = 0.0
	MaxTexLavaWarp           = 6.0
	DefaultTexLavaCrustWidth = 0.5
	MinTexLavaCrustWidth     = 0.05
	MaxTexLavaCrustWidth     = 0.95
	DefaultTexLavaSeed       = int64(1)
)

const tlvaTwoPi = 2.0 * math.Pi

// ListTexLavaModes returns all supported texlava mode names in canonical order.
func ListTexLavaModes() []string {
	return []string{
		string(TexLavaModeCracked),
		string(TexLavaModeFlowing),
		string(TexLavaModeEmbers),
		string(TexLavaModePlasma),
	}
}

// ParseTexLavaMode validates and normalizes a texlava mode name.
func ParseTexLavaMode(raw string) (TexLavaMode, error) {
	m := TexLavaMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexLavaModeCracked, TexLavaModeFlowing, TexLavaModeEmbers, TexLavaModePlasma:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex lava mode %q (want %s)", raw, strings.Join(ListTexLavaModes(), ", "))
	}
}

// TexLavaOptions configures GenerateTexLava and GenerateTexLavaFile.
// Zero-value fields use defaults; set WarpSet to explicitly pass Warp=0.
type TexLavaOptions struct {
	Width        int
	Height       int
	Mode         TexLavaMode
	Scale        int
	Heat         float64
	Warp         float64
	WarpSet      bool
	CrustWidth   float64
	EmissiveOnly bool
	HeightMap    bool
	Seed         int64
}

// DefaultTexLavaOptions returns TexLavaOptions populated with defaults.
func DefaultTexLavaOptions() TexLavaOptions {
	return TexLavaOptions{
		Width:      DefaultTexLavaWidth,
		Height:     DefaultTexLavaHeight,
		Mode:       DefaultTexLavaMode,
		Scale:      DefaultTexLavaScale,
		Heat:       DefaultTexLavaHeat,
		Warp:       DefaultTexLavaWarp,
		WarpSet:    true,
		CrustWidth: DefaultTexLavaCrustWidth,
		Seed:       DefaultTexLavaSeed,
	}
}

// TexLavaReport summarizes a generated seamless tileable volcanic lava texture.
type TexLavaReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Heat             float64 `json:"heat"`
	MoltenFraction   float64 `json:"moltenFraction"`
	EmissiveOnly     bool    `json:"emissiveOnly"`
	HeightMap        bool    `json:"heightMap"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlvaParams struct {
	width        int
	height       int
	mode         TexLavaMode
	scale        int
	heat         float64
	warp         float64
	crustWidth   float64
	emissiveOnly bool
	heightMap    bool
	seed         int64
}

type tlvaStop struct {
	t   float64
	rgb [3]float64
}

var tlvaVolcanicStops = []tlvaStop{
	{0.00, [3]float64{0.00, 0.00, 0.00}},
	{0.15, [3]float64{0.40, 0.02, 0.00}},
	{0.38, [3]float64{0.86, 0.14, 0.01}},
	{0.65, [3]float64{1.00, 0.48, 0.04}},
	{0.85, [3]float64{1.00, 0.86, 0.24}},
	{1.00, [3]float64{1.00, 0.99, 0.88}},
}

var tlvaPlasmaStops = []tlvaStop{
	{0.00, [3]float64{0.00, 0.00, 0.00}},
	{0.18, [3]float64{0.14, 0.04, 0.42}},
	{0.45, [3]float64{0.48, 0.12, 0.92}},
	{0.72, [3]float64{0.06, 0.78, 0.98}},
	{0.90, [3]float64{0.58, 0.97, 1.00}},
	{1.00, [3]float64{0.95, 1.00, 1.00}},
}

// GenerateTexLava synthesizes a strictly 2D-periodic volcanic magma, cracked basalt crust,
// emissive molten veins, or grayscale heightmap texture.
func GenerateTexLava(opts TexLavaOptions) (*image.NRGBA, TexLavaReport, error) {
	p, err := tlvaResolve(opts)
	if err != nil {
		return nil, TexLavaReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	moltenCount := 0
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			molten, heightVal, crustDetail := tlvaSample(u, v, p)
			if molten > 0.05 {
				moltenCount++
			}

			var r8, g8, b8 uint8
			switch {
			case p.heightMap:
				g := tlvaQuantizeU8(heightVal)
				r8, g8, b8 = g, g, g
			case p.emissiveOnly:
				if molten <= 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					glow := tlvaEvalRamp(molten, p.mode == TexLavaModePlasma)
					r8 = tlvaQuantizeU8(glow[0])
					g8 = tlvaQuantizeU8(glow[1])
					b8 = tlvaQuantizeU8(glow[2])
				}
			default:
				crust := tlvaCrustColor(crustDetail, heightVal, p.mode)
				if molten <= 0 {
					r8 = tlvaQuantizeU8(crust[0])
					g8 = tlvaQuantizeU8(crust[1])
					b8 = tlvaQuantizeU8(crust[2])
				} else {
					glow := tlvaEvalRamp(molten, p.mode == TexLavaModePlasma)
					blend := tlvaSmoothstep(0.0, 0.35, molten)
					r8 = tlvaQuantizeU8(tlvaLerp(crust[0], glow[0], blend))
					g8 = tlvaQuantizeU8(tlvaLerp(crust[1], glow[1], blend))
					b8 = tlvaQuantizeU8(tlvaLerp(crust[2], glow[2], blend))
				}
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255
		}
	}

	hDiff, vDiff := tlvaSeamMAE(img)
	report := TexLavaReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Scale:            p.scale,
		Heat:             tlvaRound6(p.heat),
		MoltenFraction:   tlvaRound6(float64(moltenCount) / float64(p.width*p.height)),
		EmissiveOnly:     p.emissiveOnly,
		HeightMap:        p.heightMap,
		SeamlessEdgeDiff: tlvaRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexLavaFile generates a seamless lava texture and writes it atomically as PNG.
func GenerateTexLavaFile(outPath string, opts TexLavaOptions) (TexLavaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLavaReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexLava(opts)
	if err != nil {
		return TexLavaReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexLavaReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexLavaReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tlvaResolve(opts TexLavaOptions) (tlvaParams, error) {
	if opts.EmissiveOnly && opts.HeightMap {
		return tlvaParams{}, fmt.Errorf("media: emissive and heightmap modes are mutually exclusive")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexLavaMode
	}
	mode, err := ParseTexLavaMode(string(mode))
	if err != nil {
		return tlvaParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexLavaWidth
	}
	if w < MinTexLavaDim || w > MaxTexLavaDim {
		return tlvaParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexLavaDim, MaxTexLavaDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexLavaHeight
	}
	if h < MinTexLavaDim || h > MaxTexLavaDim {
		return tlvaParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexLavaDim, MaxTexLavaDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexLavaScale
	}
	if scale < MinTexLavaScale || scale > MaxTexLavaScale {
		return tlvaParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexLavaScale, MaxTexLavaScale, scale)
	}

	heat := opts.Heat
	if heat == 0 {
		heat = DefaultTexLavaHeat
	}
	if math.IsNaN(heat) || math.IsInf(heat, 0) || heat < MinTexLavaHeat || heat > MaxTexLavaHeat {
		return tlvaParams{}, fmt.Errorf("media: heat must be between %g and %g, got %v", MinTexLavaHeat, MaxTexLavaHeat, heat)
	}

	warp := opts.Warp
	if !opts.WarpSet && warp == 0 {
		warp = DefaultTexLavaWarp
	}
	if math.IsNaN(warp) || math.IsInf(warp, 0) || warp < MinTexLavaWarp || warp > MaxTexLavaWarp {
		return tlvaParams{}, fmt.Errorf("media: warp must be between %g and %g, got %v", MinTexLavaWarp, MaxTexLavaWarp, warp)
	}

	crust := opts.CrustWidth
	if crust == 0 {
		crust = DefaultTexLavaCrustWidth
	}
	if math.IsNaN(crust) || math.IsInf(crust, 0) || crust < MinTexLavaCrustWidth || crust > MaxTexLavaCrustWidth {
		return tlvaParams{}, fmt.Errorf("media: crust width must be between %g and %g, got %v", MinTexLavaCrustWidth, MaxTexLavaCrustWidth, crust)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexLavaSeed
	}

	return tlvaParams{
		width:        w,
		height:       h,
		mode:         mode,
		scale:        scale,
		heat:         heat,
		warp:         warp,
		crustWidth:   crust,
		emissiveOnly: opts.EmissiveOnly,
		heightMap:    opts.HeightMap,
		seed:         seed,
	}, nil
}

// tlvaSample evaluates (molten, height, crustDetail) in [0, 1] at periodic coordinates (u, v) in [0, 1)^2.
func tlvaSample(u, v float64, p tlvaParams) (molten, heightVal, crustDetail float64) {
	warpAmp := p.warp * 0.16 / float64(p.scale)
	wu := u + warpAmp*(tlvaFBM(u, v, p.scale, 3, p.seed+101)*2.0-1.0)
	wv := v + warpAmp*(tlvaFBM(u, v, p.scale, 3, p.seed+211)*2.0-1.0)

	micro := tlvaFBM(u, v, p.scale*2, 3, p.seed+307)
	fine := tlvaFBM(wu, wv, p.scale*3, 2, p.seed+409)
	crustDetail = tlvaClamp01(0.65*micro + 0.35*fine)

	switch p.mode {
	case TexLavaModeFlowing:
		return tlvaSampleFlowing(u, v, wu, wv, crustDetail, p)
	case TexLavaModeEmbers:
		return tlvaSampleEmbers(wu, wv, crustDetail, p)
	case TexLavaModePlasma:
		return tlvaSampleCracked(wu, wv, crustDetail, p, true)
	default: // TexLavaModeCracked
		return tlvaSampleCracked(wu, wv, crustDetail, p, false)
	}
}

// tlvaSampleCracked synthesizes polygonal cooled basalt/obsidian Voronoi plates separated
// by blazing domain-warped F2-F1 molten fissures (or arcane plasma fractures).
func tlvaSampleCracked(wu, wv, crustDetail float64, p tlvaParams, isPlasma bool) (molten, heightVal, detail float64) {
	_, edge1, cellHash := tlvaVoronoi(wu, wv, p.scale, p.seed+17)
	_, edge2, _ := tlvaVoronoi(wu, wv, p.scale*2, p.seed+59)

	// Wider fissures at higher heat and thinner crust.
	fissureWidth := 0.04 + 0.36*p.heat*(1.15-0.75*p.crustWidth)
	if isPlasma {
		fissureWidth *= 0.88
	}

	mainCrack := 1.0 - tlvaSmoothstep(0.0, fissureWidth, edge1)
	subWidth := fissureWidth * 0.65
	subCrack := (1.0 - tlvaSmoothstep(0.0, subWidth, edge2)) * (0.35 + 0.25*p.heat)

	raw := math.Max(mainCrack, subCrack)
	if raw <= 0 {
		molten = 0
	} else {
		// Boost core temperature with heat and subtle plasma/magma turbulence.
		heatBoost := 0.45 + 0.85*p.heat
		flicker := 0.86 + 0.28*crustDetail
		molten = tlvaClamp01(math.Pow(raw, 0.90) * heatBoost * flicker)
	}

	// Basalt plates sit raised with per-plate elevation variation; fissures are recessed.
	plateElev := 0.56 + 0.24*crustDetail + 0.14*(cellHash-0.5)
	plateBevel := tlvaSmoothstep(0.0, fissureWidth*1.35, edge1)
	crustHeight := tlvaClamp01(plateElev * (0.72 + 0.28*plateBevel))
	fissureDepth := 0.06 + 0.12*crustDetail
	heightVal = tlvaClamp01(tlvaLerp(crustHeight, fissureDepth, tlvaSmoothstep(0.0, 0.55, molten)))
	return molten, heightVal, crustDetail
}

// tlvaSampleFlowing synthesizes viscous domain-warped pahoehoe magma rivers with glowing
// incandescent bands and cooled dark eddies.
func tlvaSampleFlowing(u, v, wu, wv, crustDetail float64, p tlvaParams) (molten, heightVal, detail float64) {
	// Secondary viscous swirl warp for ropy folds.
	swirlAmp := (0.12 + 0.14*p.warp) / float64(p.scale)
	su := wu + swirlAmp*(tlvaFBM(wu, wv, p.scale, 3, p.seed+613)*2.0-1.0)
	sv := wv + swirlAmp*(tlvaFBM(wu, wv, p.scale, 3, p.seed+727)*2.0-1.0)

	fbmA := tlvaFBM(su, sv, p.scale, 4, p.seed+829)
	fbmB := tlvaFBM(su, sv, p.scale*2, 3, p.seed+941)

	// Periodic flow bands aligned diagonally on the torus with integer frequency, folded by viscous turbulence.
	bandFreq := float64(max(1, p.scale/2))
	bandPhase := tlvaTwoPi*(bandFreq*u+bandFreq*v) + (fbmA*2.0-1.0)*(2.2+0.8*p.warp)
	bands := 0.5 + 0.5*math.Sin(bandPhase)
	ridge := 1.0 - math.Abs(fbmB*2.0-1.0)
	flowField := tlvaClamp01(0.58*bands + 0.42*ridge)

	cutoff := tlvaClamp01(0.42 + 0.52*p.crustWidth - 0.42*p.heat)
	span := 0.36
	raw := tlvaSmoothstep(cutoff, cutoff+span, flowField)
	if raw <= 0 {
		molten = 0
	} else {
		molten = tlvaClamp01(raw * (0.48 + 0.78*p.heat) * (0.85 + 0.30*crustDetail))
	}

	// Ropy cooled crust ridges sit higher than the recessed flowing magma channels.
	ropeRipple := 0.5 + 0.5*math.Sin(bandPhase*2.0)
	crustH := 0.52 + 0.26*ropeRipple + 0.18*crustDetail
	riverH := 0.10 + 0.14*bands
	heightVal = tlvaClamp01(tlvaLerp(crustH, riverH, tlvaSmoothstep(0.0, 0.5, molten)))
	return molten, heightVal, crustDetail
}

// tlvaSampleEmbers synthesizes a smoldering charcoal bed speckled with glowing ember pockets.
func tlvaSampleEmbers(wu, wv, crustDetail float64, p tlvaParams) (molten, heightVal, detail float64) {
	d1, edge1, cellHash := tlvaVoronoi(wu, wv, p.scale*2, p.seed+1031)
	_, edgeCoarse, _ := tlvaVoronoi(wu, wv, p.scale, p.seed+1151)

	// Activate ember pockets based on cell hash, heat, and crust thickness.
	activeThreshold := tlvaClamp01(0.15 + 0.65*p.crustWidth - 0.45*p.heat)
	cellActive := tlvaSmoothstep(activeThreshold, activeThreshold+0.25, cellHash)

	pocketRadius := 0.16 + 0.36*p.heat*(1.1-0.6*p.crustWidth)
	pocket := (1.0 - tlvaSmoothstep(0.0, pocketRadius, d1)) * cellActive

	// Smoldering ash crevices between charcoal chunks.
	creviceWidth := 0.03 + 0.20*p.heat*(1.1-0.65*p.crustWidth)
	crevice := (1.0 - tlvaSmoothstep(0.0, creviceWidth, edgeCoarse)) * (0.55 + 0.45*crustDetail)

	raw := math.Max(pocket, crevice*0.85)
	if raw <= 0 {
		molten = 0
	} else {
		molten = tlvaClamp01(math.Pow(raw, 0.85) * (0.45 + 0.85*p.heat))
	}

	// Lumpy charcoal chunks are raised bright; ash crevices and ember pits sit recessed.
	chunkShape := tlvaSmoothstep(0.0, 0.35, edge1)
	charcoalH := 0.48 + 0.30*chunkShape + 0.20*crustDetail
	emberDepth := 0.08 + 0.14*crustDetail
	heightVal = tlvaClamp01(tlvaLerp(charcoalH, emberDepth, tlvaSmoothstep(0.0, 0.55, molten)))
	return molten, heightVal, crustDetail
}

// tlvaCrustColor computes dark obsidian/basalt (or dark slate for plasma) albedo shading.
func tlvaCrustColor(detail, heightVal float64, mode TexLavaMode) [3]float64 {
	t := tlvaClamp01(0.55*detail + 0.45*heightVal)
	switch mode {
	case TexLavaModePlasma:
		return [3]float64{
			tlvaLerp(0.04, 0.12, t),
			tlvaLerp(0.05, 0.14, t),
			tlvaLerp(0.09, 0.22, t),
		}
	case TexLavaModeEmbers:
		return [3]float64{
			tlvaLerp(0.06, 0.16, t),
			tlvaLerp(0.05, 0.14, t),
			tlvaLerp(0.05, 0.13, t),
		}
	default:
		return [3]float64{
			tlvaLerp(0.07, 0.19, t),
			tlvaLerp(0.06, 0.16, t),
			tlvaLerp(0.07, 0.17, t),
		}
	}
}

// tlvaEvalRamp samples the multi-stop blackbody volcanic or cyan-violet plasma color ramp.
func tlvaEvalRamp(t float64, plasma bool) [3]float64 {
	t = tlvaClamp01(t)
	stops := tlvaVolcanicStops
	if plasma {
		stops = tlvaPlasmaStops
	}
	for i := 1; i < len(stops); i++ {
		if t <= stops[i].t {
			a := stops[i-1]
			b := stops[i]
			u := (t - a.t) / (b.t - a.t)
			return [3]float64{
				tlvaLerp(a.rgb[0], b.rgb[0], u),
				tlvaLerp(a.rgb[1], b.rgb[1], u),
				tlvaLerp(a.rgb[2], b.rgb[2], u),
			}
		}
	}
	return stops[len(stops)-1].rgb
}

// tlvaVoronoi computes periodic 2D Voronoi distances (F1, F2-F1, and closest cell hash)
// over an integer-period cell grid so wrapping on [0, 1)^2 is exact.
func tlvaVoronoi(u, v float64, period int, seed int64) (f1, edgeDist, cellHash float64) {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestHash := 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := tlvaMod(iy+dy, period)
		for dx := -1; dx <= 1; dx++ {
			cx := tlvaMod(ix+dx, period)
			ox := 0.12 + 0.76*tlvaHash2F(cx, cy, seed+37)
			oy := 0.12 + 0.76*tlvaHash2F(cx, cy, seed+7919)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestHash = tlvaHash2F(cx, cy, seed+15485863)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2 - d1, bestHash
}

// tlvaFBM evaluates periodic multi-octave value noise on [0, 1)^2 with integer base period.
func tlvaFBM(u, v float64, basePeriod, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for i := range octaves {
		sum += amp * tlvaValueNoise(u, v, period, seed+int64(i)*104729)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tlvaValueNoise evaluates smooth periodic 2D value noise with integer grid period.
func tlvaValueNoise(u, v float64, period int, seed int64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tlvaMod(ix, period)
	x1 := tlvaMod(ix+1, period)
	y0 := tlvaMod(iy, period)
	y1 := tlvaMod(iy+1, period)

	v00 := tlvaHash2F(x0, y0, seed)
	v10 := tlvaHash2F(x1, y0, seed)
	v01 := tlvaHash2F(x0, y1, seed)
	v11 := tlvaHash2F(x1, y1, seed)

	top := tlvaLerp(v00, v10, sx)
	bot := tlvaLerp(v01, v11, sx)
	return tlvaLerp(top, bot, sy)
}

// tlvaSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tlvaSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tlvaHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tlvaHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tlvaMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tlvaClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tlvaLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlvaSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlvaClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tlvaQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tlvaClamp01(v) * 255.0))
}

func tlvaRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
