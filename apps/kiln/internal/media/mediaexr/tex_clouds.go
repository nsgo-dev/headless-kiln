package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TexCloudsMode names a procedural cloud, smoke, or nebula synthesis mode.
type TexCloudsMode string

const (
	TexCloudsCumulus TexCloudsMode = "cumulus"
	TexCloudsCirrus  TexCloudsMode = "cirrus"
	TexCloudsSmoke   TexCloudsMode = "smoke"
	TexCloudsNebula  TexCloudsMode = "nebula"
)

const (
	DefaultTexCloudsMode     = TexCloudsCumulus
	DefaultTexCloudsWidth    = 512
	DefaultTexCloudsHeight   = 512
	MinTexCloudsDim          = 16
	MaxTexCloudsDim          = 4096
	DefaultTexCloudsScale    = 4
	MinTexCloudsScale        = 1
	MaxTexCloudsScale        = 32
	DefaultTexCloudsOctaves  = 5
	MinTexCloudsOctaves      = 1
	MaxTexCloudsOctaves      = 8
	DefaultTexCloudsCoverage = 0.5
	MinTexCloudsCoverage     = 0.05
	MaxTexCloudsCoverage     = 0.95
	DefaultTexCloudsSoftness = 0.35
	MinTexCloudsSoftness     = 0.05
	MaxTexCloudsSoftness     = 1.0
	DefaultTexCloudsWarp     = 0.6
	MinTexCloudsWarp         = 0.0
	MaxTexCloudsWarp         = 4.0
	DefaultTexCloudsSeed     = int64(1)
)

const tcldTwoPi = 2.0 * math.Pi

// ListTexCloudsModes returns all supported texclouds mode names in canonical order.
func ListTexCloudsModes() []string {
	return []string{
		string(TexCloudsCumulus),
		string(TexCloudsCirrus),
		string(TexCloudsSmoke),
		string(TexCloudsNebula),
	}
}

// ParseTexCloudsMode validates and normalizes a texclouds mode name.
func ParseTexCloudsMode(raw string) (TexCloudsMode, error) {
	m := TexCloudsMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexCloudsCumulus, TexCloudsCirrus, TexCloudsSmoke, TexCloudsNebula:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex clouds mode %q (want %s)", raw, strings.Join(ListTexCloudsModes(), ", "))
	}
}

// TexCloudsOptions configures GenerateTexClouds and GenerateTexCloudsFile.
// Zero-value fields use defaults; set WarpSet to explicitly pass Warp=0.
type TexCloudsOptions struct {
	Width       int
	Height      int
	Mode        TexCloudsMode
	Scale       int
	Octaves     int
	Coverage    float64
	Softness    float64
	Warp        float64
	WarpSet     bool
	SkyColor    string
	CloudColor  string
	ShadowColor string
	AlphaMask   bool
	Seed        int64
}

// DefaultTexCloudsOptions returns TexCloudsOptions populated with defaults.
func DefaultTexCloudsOptions() TexCloudsOptions {
	return TexCloudsOptions{
		Width:    DefaultTexCloudsWidth,
		Height:   DefaultTexCloudsHeight,
		Mode:     DefaultTexCloudsMode,
		Scale:    DefaultTexCloudsScale,
		Octaves:  DefaultTexCloudsOctaves,
		Coverage: DefaultTexCloudsCoverage,
		Softness: DefaultTexCloudsSoftness,
		Warp:     DefaultTexCloudsWarp,
		WarpSet:  true,
		Seed:     DefaultTexCloudsSeed,
	}
}

// TexCloudsReport summarizes a generated seamless tileable clouds, smoke, or nebula texture.
type TexCloudsReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Octaves          int     `json:"octaves"`
	Coverage         float64 `json:"coverage"`
	AlphaMask        bool    `json:"alphaMask"`
	MeanDensity      float64 `json:"meanDensity"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcldParams struct {
	width       int
	height      int
	mode        TexCloudsMode
	scale       int
	octaves     int
	coverage    float64
	softness    float64
	warp        float64
	skyColor    [3]float64
	cloudColor  [3]float64
	shadowColor [3]float64
	alphaMask   bool
	seed        int64
}

// GenerateTexClouds synthesizes a strictly 2D-periodic seamless tileable cloud, smoke, or nebula texture.
func GenerateTexClouds(opts TexCloudsOptions) (*image.NRGBA, TexCloudsReport, error) {
	p, err := tcldResolve(opts)
	if err != nil {
		return nil, TexCloudsReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	densitySum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			var density float64
			var alpha float64

			switch p.mode {
			case TexCloudsCirrus:
				rgb, density, alpha = tcldEvalCirrus(u, v, p)
			case TexCloudsSmoke:
				rgb, density, alpha = tcldEvalSmoke(u, v, p)
			case TexCloudsNebula:
				rgb, density, alpha = tcldEvalNebula(u, v, p)
			default: // TexCloudsCumulus
				rgb, density, alpha = tcldEvalCumulus(u, v, p)
			}

			o := rowOff + x*4
			img.Pix[o+0] = tcldQuantizeU8(rgb[0])
			img.Pix[o+1] = tcldQuantizeU8(rgb[1])
			img.Pix[o+2] = tcldQuantizeU8(rgb[2])
			img.Pix[o+3] = tcldQuantizeU8(alpha)

			densitySum += density
		}
	}

	hDiff, vDiff := tcldSeamMAE(img, p.alphaMask)
	report := TexCloudsReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Scale:            p.scale,
		Octaves:          p.octaves,
		Coverage:         tcldRound6(p.coverage),
		AlphaMask:        p.alphaMask,
		MeanDensity:      tcldRound6(densitySum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tcldRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexCloudsFile generates a seamless cloud/smoke/nebula texture and writes it atomically as PNG.
func GenerateTexCloudsFile(outPath string, opts TexCloudsOptions) (TexCloudsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCloudsReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexClouds(opts)
	if err != nil {
		return TexCloudsReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCloudsReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCloudsReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcldDefaultPalette(mode TexCloudsMode) (sky, cloud, shadow string) {
	switch mode {
	case TexCloudsCirrus:
		return "#2A60B5", "#F4F8FF", "#9CB5D6"
	case TexCloudsSmoke:
		return "#14171D", "#D8DFE8", "#566170"
	case TexCloudsNebula:
		return "#070914", "#E879F9", "#38BDF8"
	default: // TexCloudsCumulus
		return "#3B7DD8", "#FFFFFF", "#7C96B8"
	}
}

func tcldResolve(opts TexCloudsOptions) (tcldParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexCloudsMode
	}
	mode, err := ParseTexCloudsMode(string(mode))
	if err != nil {
		return tcldParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexCloudsWidth
	}
	if w < MinTexCloudsDim || w > MaxTexCloudsDim {
		return tcldParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCloudsDim, MaxTexCloudsDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCloudsHeight
	}
	if h < MinTexCloudsDim || h > MaxTexCloudsDim {
		return tcldParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCloudsDim, MaxTexCloudsDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCloudsScale
	}
	if scale < MinTexCloudsScale || scale > MaxTexCloudsScale {
		return tcldParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCloudsScale, MaxTexCloudsScale, scale)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = DefaultTexCloudsOctaves
	}
	if octaves < MinTexCloudsOctaves || octaves > MaxTexCloudsOctaves {
		return tcldParams{}, fmt.Errorf("media: octaves must be between %d and %d, got %d", MinTexCloudsOctaves, MaxTexCloudsOctaves, octaves)
	}

	coverage := opts.Coverage
	if coverage == 0 {
		coverage = DefaultTexCloudsCoverage
	}
	if math.IsNaN(coverage) || math.IsInf(coverage, 0) || coverage < MinTexCloudsCoverage || coverage > MaxTexCloudsCoverage {
		return tcldParams{}, fmt.Errorf("media: coverage must be between %g and %g, got %v", MinTexCloudsCoverage, MaxTexCloudsCoverage, coverage)
	}

	softness := opts.Softness
	if softness == 0 {
		softness = DefaultTexCloudsSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < MinTexCloudsSoftness || softness > MaxTexCloudsSoftness {
		return tcldParams{}, fmt.Errorf("media: softness must be between %g and %g, got %v", MinTexCloudsSoftness, MaxTexCloudsSoftness, softness)
	}

	warp := opts.Warp
	if !opts.WarpSet && warp == 0 {
		warp = DefaultTexCloudsWarp
	}
	if math.IsNaN(warp) || math.IsInf(warp, 0) || warp < MinTexCloudsWarp || warp > MaxTexCloudsWarp {
		return tcldParams{}, fmt.Errorf("media: warp must be between %g and %g, got %v", MinTexCloudsWarp, MaxTexCloudsWarp, warp)
	}

	defSky, defCloud, defShadow := tcldDefaultPalette(mode)

	skyStr := strings.TrimSpace(opts.SkyColor)
	if skyStr == "" {
		skyStr = defSky
	}
	skyCol, err := tcldParseHexRGB(skyStr)
	if err != nil {
		return tcldParams{}, diag.Usagef("-sky: %v", err)
	}

	cloudStr := strings.TrimSpace(opts.CloudColor)
	if cloudStr == "" {
		cloudStr = defCloud
	}
	cloudCol, err := tcldParseHexRGB(cloudStr)
	if err != nil {
		return tcldParams{}, diag.Usagef("-cloud: %v", err)
	}

	shadowStr := strings.TrimSpace(opts.ShadowColor)
	if shadowStr == "" {
		shadowStr = defShadow
	}
	shadowCol, err := tcldParseHexRGB(shadowStr)
	if err != nil {
		return tcldParams{}, diag.Usagef("-shadow: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexCloudsSeed
	}

	return tcldParams{
		width:       w,
		height:      h,
		mode:        mode,
		scale:       scale,
		octaves:     octaves,
		coverage:    coverage,
		softness:    softness,
		warp:        warp,
		skyColor:    skyCol,
		cloudColor:  cloudCol,
		shadowColor: shadowCol,
		alphaMask:   opts.AlphaMask,
		seed:        seed,
	}, nil
}

// tcldEvalCumulus computes billowy Perlin-Worley cumulus clouds with directional sunlit tops and cool shadow undersides.
func tcldEvalCumulus(u, v float64, p tcldParams) ([3]float64, float64, float64) {
	wu, wv := tcldDomainWarp(u, v, p.scale, p.scale, p.warp*0.20, p.seed+101)
	raw := tcldCumulusField(wu, wv, p.scale, p.octaves, p.seed)
	density := tcldApplyCoverage(raw, p.coverage, p.softness)

	// Offset sample toward upper-left sun direction to estimate self-shadowing along cloud tops.
	step := 0.032 / float64(p.scale)
	rawSun := tcldCumulusField(wu-step*0.7, wv-step, p.scale, max(1, p.octaves-1), p.seed)
	sunDensity := tcldApplyCoverage(rawSun, p.coverage, p.softness)

	lit := tcldClamp01(0.52 + (density-sunDensity)*2.1 + (raw-0.5)*0.55)
	cloudRGB := tcldLerpRGB(p.shadowColor, p.cloudColor, lit)

	if p.alphaMask {
		return cloudRGB, density, density
	}
	return tcldLerpRGB(p.skyColor, cloudRGB, density), density, 1.0
}

func tcldCumulusField(u, v float64, scale, octaves int, seed int64) float64 {
	perlin := tcldFBM(u, v, scale, scale, octaves, seed+17)
	worleyOct := min(octaves, 4)
	worley := tcldWorleyFBM(u, v, scale, scale, worleyOct, seed+73)
	// Perlin-Worley blend produces crisp rounded puffs with soft fBm erosion.
	return tcldClamp01(0.56*perlin + 0.44*worley)
}

// tcldEvalCirrus computes wind-stretched anisotropic wispy high-altitude streaks.
func tcldEvalCirrus(u, v float64, p tcldParams) ([3]float64, float64, float64) {
	px := p.scale
	py := p.scale * 4

	// Anisotropic wind shear warp: stronger horizontal streaks, gentler vertical ripples.
	warpOct := min(p.octaves, 3)
	wx := (tcldFBM(u, v, px, py, warpOct, p.seed+211) - 0.5) * 2.0 * (p.warp * 0.28 / float64(px))
	wy := (tcldFBM(u+0.41, v+0.23, px, py, warpOct, p.seed+313) - 0.5) * 2.0 * (p.warp * 0.14 / float64(py))
	wu := u + wx
	wv := v + wy

	base := tcldFBM(wu, wv, px, py, p.octaves, p.seed+419)
	wisps := tcldRidgedFBM(wu+0.13, wv+0.07, px, py, max(1, p.octaves-1), p.seed+521)
	raw := tcldClamp01(0.55*base + 0.45*wisps)

	density := tcldApplyCoverage(raw, p.coverage, p.softness)
	lit := tcldClamp01(0.35 + 0.65*wisps)
	cloudRGB := tcldLerpRGB(p.shadowColor, p.cloudColor, lit)

	if p.alphaMask {
		return cloudRGB, density, density
	}
	return tcldLerpRGB(p.skyColor, cloudRGB, density), density, 1.0
}

// tcldEvalSmoke computes turbulent two-stage domain-warped fBm volumetric smoke / ground fog.
func tcldEvalSmoke(u, v float64, p tcldParams) ([3]float64, float64, float64) {
	// Stage 1 coarse swirl warp.
	u1, v1 := tcldDomainWarp(u, v, p.scale, p.scale, p.warp*0.24, p.seed+601)
	// Stage 2 fine turbulence warp fed by stage 1 coordinates.
	u2, v2 := tcldDomainWarp(u1, v1, p.scale*2, p.scale*2, p.warp*0.18, p.seed+709)

	fbm := tcldFBM(u2, v2, p.scale, p.scale, p.octaves, p.seed+811)
	curlDetail := tcldFBM(u1+0.27, v1+0.63, p.scale*2, p.scale*2, max(1, p.octaves-1), p.seed+919)
	raw := tcldClamp01(0.68*fbm + 0.32*curlDetail)

	density := tcldApplyCoverage(raw, p.coverage, p.softness)

	// Volumetric edge scatter shading: denser core shifts toward shadowColor, thin wisps catch cloudColor.
	lit := tcldClamp01(0.30 + 0.70*curlDetail)
	smokeRGB := tcldLerpRGB(p.shadowColor, p.cloudColor, lit)

	if p.alphaMask {
		return smokeRGB, density, density
	}
	return tcldLerpRGB(p.skyColor, smokeRGB, density), density, 1.0
}

// tcldEvalNebula computes multi-color domain-warped plasma filaments with sparse periodic starfield specks.
func tcldEvalNebula(u, v float64, p tcldParams) ([3]float64, float64, float64) {
	u1, v1 := tcldDomainWarp(u, v, p.scale, p.scale, p.warp*0.26, p.seed+1009)
	u2, v2 := tcldDomainWarp(u1, v1, p.scale*2, p.scale*2, p.warp*0.20, p.seed+1103)

	gas := tcldFBM(u2, v2, p.scale, p.scale, p.octaves, p.seed+1201)
	filaments := tcldRidgedFBM(u2+0.19, v2+0.37, p.scale, p.scale, p.octaves, p.seed+1307)
	raw := tcldClamp01(0.52*gas + 0.48*filaments)

	density := tcldApplyCoverage(raw, p.coverage, p.softness)

	// Secondary color field blends shadowColor (ionized blue/cyan) into cloudColor (magenta/violet plasma).
	hueField := tcldFBM(u1+0.53, v1+0.29, p.scale, p.scale, max(1, p.octaves-1), p.seed+1409)
	nebulaRGB := tcldLerpRGB(p.shadowColor, p.cloudColor, tcldSmoothstep(0.22, 0.78, hueField))

	// Brighten hot filament cores toward white-tinted plasma.
	hotCore := math.Pow(tcldClamp01(filaments*density), 2.2) * 0.65
	nebulaRGB = [3]float64{
		tcldClamp01(nebulaRGB[0] + hotCore),
		tcldClamp01(nebulaRGB[1] + hotCore*0.92),
		tcldClamp01(nebulaRGB[2] + hotCore),
	}

	starGlow, starRGB := tcldEvalStars(u, v, p.scale, p.seed+1511)

	if p.alphaMask {
		outRGB := nebulaRGB
		alpha := density
		if starGlow > 0 {
			starMix := tcldClamp01(starGlow * 0.85)
			outRGB = [3]float64{
				tcldClamp01(outRGB[0] + starRGB[0]*starMix),
				tcldClamp01(outRGB[1] + starRGB[1]*starMix),
				tcldClamp01(outRGB[2] + starRGB[2]*starMix),
			}
			alpha = tcldClamp01(max(alpha, starMix))
		}
		return outRGB, density, alpha
	}

	rgb := tcldLerpRGB(p.skyColor, nebulaRGB, density)
	if starGlow > 0 {
		// Stars shine crisply through thin gas and softly twinkle over dense clouds.
		vis := 1.0 - 0.35*density
		rgb[0] = tcldClamp01(rgb[0] + starRGB[0]*starGlow*vis)
		rgb[1] = tcldClamp01(rgb[1] + starRGB[1]*starGlow*vis)
		rgb[2] = tcldClamp01(rgb[2] + starRGB[2]*starGlow*vis)
	}
	return rgb, density, 1.0
}

// tcldEvalStars evaluates a strictly 2D-periodic sparse starfield using a wrapped 3x3 cell neighborhood.
func tcldEvalStars(u, v float64, scale int, seed int64) (float64, [3]float64) {
	cells := max(16, scale*6)
	fx := u * float64(cells)
	fy := v * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	bestGlow := 0.0
	var bestTint [3]float64

	for dy := -1; dy <= 1; dy++ {
		cy := tcldMod(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := tcldMod(ix+dx, cells)
			if tcldHash2F(cx, cy, seed+19) > 0.10 {
				continue
			}
			ox := 0.15 + 0.70*tcldHash2F(cx, cy, seed+37)
			oy := 0.15 + 0.70*tcldHash2F(cx, cy, seed+71)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			d := math.Hypot(rx, ry)

			radius := 0.07 + 0.07*tcldHash2F(cx, cy, seed+113)
			if d >= radius*2.5 {
				continue
			}
			brightness := 0.55 + 0.45*tcldHash2F(cx, cy, seed+149)
			glow := brightness * math.Exp(-(d*d)/(radius*radius))
			if glow > bestGlow {
				bestGlow = glow
				temp := tcldHash2F(cx, cy, seed+193)
				// Subtle stellar color temperature from cool blue-white to warm gold-white.
				bestTint = tcldLerpRGB([3]float64{0.78, 0.88, 1.0}, [3]float64{1.0, 0.92, 0.78}, temp)
			}
		}
	}
	return bestGlow, bestTint
}

// tcldDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tcldDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	if strength == 0 {
		return u, v
	}
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tcldFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tcldFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tcldApplyCoverage maps a [0, 1] procedural noise field through coverage and edge softness into [0, 1] density.
func tcldApplyCoverage(raw, coverage, softness float64) float64 {
	threshold := 1.0 - coverage
	halfSoft := softness * 0.5
	return tcldSmoothstep(threshold-halfSoft, threshold+halfSoft, raw)
}

// tcldFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tcldFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tcldPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tcldClamp01(sum / ampSum)
}

// tcldRidgedFBM evaluates multi-octave periodic ridged noise (1 - |2n - 1|) normalized to [0, 1].
func tcldRidgedFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tcldPerlin(u, v, fx, fy, seed+int64(i)*1299709)
		r := 1.0 - math.Abs(2.0*n-1.0)
		r = r * r
		sum += r * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tcldClamp01(sum / ampSum)
}

// tcldPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tcldPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tcldMod(x0, px)
	iy0 := tcldMod(y0, py)
	ix1 := tcldMod(x0+1, px)
	iy1 := tcldMod(y0+1, py)

	n00 := tcldGradDot(ix0, iy0, tx, ty, seed)
	n10 := tcldGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tcldGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tcldGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tcldFade(tx)
	sy := tcldFade(ty)

	nx0 := tcldLerp(n00, n10, sx)
	nx1 := tcldLerp(n01, n11, sx)
	n := tcldLerp(nx0, nx1, sy)

	return tcldClamp01(0.5 + 0.5*n*1.35)
}

func tcldGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tcldHash2F(ix, iy, seed) * tcldTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tcldWorleyFBM evaluates multi-octave strictly periodic inverted Worley noise (billowy puffs) in [0, 1].
func tcldWorleyFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.55
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		w := tcldWorleyBillow(u, v, fx, fy, seed+int64(i)*15485863)
		sum += w * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tcldClamp01(sum / ampSum)
}

// tcldWorleyBillow returns inverted F1 Voronoi distance (1 - d1) over a wrapped 3x3 periodic grid.
func tcldWorleyBillow(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	for dy := -1; dy <= 1; dy++ {
		cy := tcldMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tcldMod(ix+dx, px)
			ox := 0.12 + 0.76*tcldHash2F(cx, cy, seed+13)
			oy := 0.12 + 0.76*tcldHash2F(cx, cy, seed+41)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d1 = dist
			}
		}
	}
	return tcldClamp01(1.0 - d1)
}

// tcldSeamMAE measures normalized channel mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tcldSeamMAE(img *image.NRGBA, includeAlpha bool) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	channels := 3.0
	if includeAlpha {
		channels = 4.0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
		if includeAlpha {
			hSum += math.Abs(float64(img.Pix[oL+3]) - float64(img.Pix[oR+3]))
		}
	}
	horizMAE = hSum / (channels * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
		if includeAlpha {
			vSum += math.Abs(float64(img.Pix[oT+3]) - float64(img.Pix[oB+3]))
		}
	}
	vertMAE = vSum / (channels * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tcldParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tcldParseHexRGB(s string) ([3]float64, error) {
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

// tcldHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tcldHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcldFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tcldSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcldClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcldMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcldClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcldLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcldLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcldQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcldClamp01(v) * 255.0))
}

func tcldRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
