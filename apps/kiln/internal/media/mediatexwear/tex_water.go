package mediatexwear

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

// TexWaterMode names a procedural seamless water surface synthesis mode.
type TexWaterMode string

const (
	TexWaterOcean  TexWaterMode = "ocean"
	TexWaterPond   TexWaterMode = "pond"
	TexWaterToon   TexWaterMode = "toon"
	TexWaterRapids TexWaterMode = "rapids"
)

const (
	DefaultTexWaterMode       = TexWaterOcean
	DefaultTexWaterWidth      = 512
	DefaultTexWaterHeight     = 512
	MinTexWaterDim            = 16
	MaxTexWaterDim            = 4096
	DefaultTexWaterScale      = 6
	MinTexWaterScale          = 2
	MaxTexWaterScale          = 32
	DefaultTexWaterPhase      = 0.0
	DefaultTexWaterChoppiness = 0.6
	MinTexWaterChoppiness     = 0.0
	MaxTexWaterChoppiness     = 1.0
	DefaultTexWaterFoam       = 0.25
	MinTexWaterFoam           = 0.0
	MaxTexWaterFoam           = 1.0
	DefaultTexWaterSeed       = int64(1)
)

const twtrTwoPi = 2.0 * math.Pi

// ListTexWaterModes returns all supported texwater mode names in canonical order.
func ListTexWaterModes() []string {
	return []string{
		string(TexWaterOcean),
		string(TexWaterPond),
		string(TexWaterToon),
		string(TexWaterRapids),
	}
}

// ParseTexWaterMode validates and normalizes a texwater mode name.
func ParseTexWaterMode(raw string) (TexWaterMode, error) {
	m := TexWaterMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexWaterOcean, TexWaterPond, TexWaterToon, TexWaterRapids:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex water mode %q (want %s)", raw, strings.Join(ListTexWaterModes(), ", "))
	}
}

// TexWaterOptions configures GenerateTexWater and GenerateTexWaterFile.
// Zero-value fields use defaults; set ChoppinessSet or FoamSet to explicitly pass 0.
type TexWaterOptions struct {
	Width         int
	Height        int
	Mode          TexWaterMode
	Scale         int
	Phase         float64
	Choppiness    float64
	ChoppinessSet bool
	Foam          float64
	FoamSet       bool
	NormalMap     bool
	HeightMap     bool
	DeepColor     string
	ShallowColor  string
	Seed          int64
}

// DefaultTexWaterOptions returns TexWaterOptions populated with defaults.
func DefaultTexWaterOptions() TexWaterOptions {
	return TexWaterOptions{
		Width:         DefaultTexWaterWidth,
		Height:        DefaultTexWaterHeight,
		Mode:          DefaultTexWaterMode,
		Scale:         DefaultTexWaterScale,
		Phase:         DefaultTexWaterPhase,
		Choppiness:    DefaultTexWaterChoppiness,
		ChoppinessSet: true,
		Foam:          DefaultTexWaterFoam,
		FoamSet:       true,
		Seed:          DefaultTexWaterSeed,
	}
}

// TexWaterReport summarizes a generated seamless tileable water texture.
type TexWaterReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Scale            int     `json:"scale"`
	Phase            float64 `json:"phase"`
	FoamFraction     float64 `json:"foamFraction"`
	NormalMap        bool    `json:"normalMap"`
	HeightMap        bool    `json:"heightMap"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type twtrParams struct {
	width        int
	height       int
	mode         TexWaterMode
	scale        int
	phase        float64
	choppiness   float64
	foam         float64
	normalMap    bool
	heightMap    bool
	deepColor    [3]float64
	shallowColor [3]float64
	seed         int64
}

type twtrWave struct {
	kx    float64
	ky    float64
	kLen  float64
	omega float64
	phi   float64
	amp   float64
}

type twtrSample struct {
	height float64
	crest  float64
	foam   float64
	glint  float64
}

// GenerateTexWater synthesizes a strictly 2D-periodic, phase-looping water surface texture
// as shaded albedo with whitecap foam, a grayscale wave heightmap, or a tangent-space normal map.
func GenerateTexWater(opts TexWaterOptions) (*image.NRGBA, TexWaterReport, error) {
	p, err := twtrResolve(opts)
	if err != nil {
		return nil, TexWaterReport{}, err
	}

	waves := twtrBuildWaves(p.mode, p.scale, p.seed)
	total := p.width * p.height
	heights := make([]float64, total)
	foams := make([]float64, total)
	glints := make([]float64, total)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	foamSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * p.width
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := twtrEvalSurface(u, v, p, waves)
			heights[rowIdx+x] = s.height
			foams[rowIdx+x] = s.foam
			glints[rowIdx+x] = s.glint
			foamSum += s.foam
		}
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))

	switch {
	case p.normalMap:
		twtrRenderNormalMap(img, heights, p)
	case p.heightMap:
		twtrRenderHeightMap(img, heights, p)
	default:
		twtrRenderAlbedo(img, heights, foams, glints, p)
	}

	hDiff, vDiff := twtrSeamMAE(img)
	report := TexWaterReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Scale:            p.scale,
		Phase:            twtrRound6(p.phase),
		FoamFraction:     twtrRound6(foamSum / float64(total)),
		NormalMap:        p.normalMap,
		HeightMap:        p.heightMap,
		SeamlessEdgeDiff: twtrRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexWaterFile generates a seamless water texture and writes it atomically as PNG.
func GenerateTexWaterFile(outPath string, opts TexWaterOptions) (TexWaterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWaterReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexWater(opts)
	if err != nil {
		return TexWaterReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexWaterReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexWaterReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func twtrResolve(opts TexWaterOptions) (twtrParams, error) {
	if opts.NormalMap && opts.HeightMap {
		return twtrParams{}, fmt.Errorf("media: normal-map and heightmap cannot both be enabled")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexWaterMode
	}
	mode, err := ParseTexWaterMode(string(mode))
	if err != nil {
		return twtrParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexWaterWidth
	}
	if w < MinTexWaterDim || w > MaxTexWaterDim {
		return twtrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexWaterDim, MaxTexWaterDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexWaterHeight
	}
	if h < MinTexWaterDim || h > MaxTexWaterDim {
		return twtrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexWaterDim, MaxTexWaterDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexWaterScale
	}
	if scale < MinTexWaterScale || scale > MaxTexWaterScale {
		return twtrParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexWaterScale, MaxTexWaterScale, scale)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return twtrParams{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := twtrWrapPhase(opts.Phase)

	choppiness := opts.Choppiness
	if !opts.ChoppinessSet && choppiness == 0 {
		choppiness = DefaultTexWaterChoppiness
	}
	if math.IsNaN(choppiness) || math.IsInf(choppiness, 0) || choppiness < MinTexWaterChoppiness || choppiness > MaxTexWaterChoppiness {
		return twtrParams{}, fmt.Errorf("media: choppiness must be between %g and %g, got %v", MinTexWaterChoppiness, MaxTexWaterChoppiness, choppiness)
	}

	foam := opts.Foam
	if !opts.FoamSet && foam == 0 {
		foam = DefaultTexWaterFoam
	}
	if math.IsNaN(foam) || math.IsInf(foam, 0) || foam < MinTexWaterFoam || foam > MaxTexWaterFoam {
		return twtrParams{}, fmt.Errorf("media: foam must be between %g and %g, got %v", MinTexWaterFoam, MaxTexWaterFoam, foam)
	}

	defDeep, defShallow := twtrModeDefaultColors(mode)
	deepStr := strings.TrimSpace(opts.DeepColor)
	if deepStr == "" {
		deepStr = defDeep
	}
	deepColor, err := twtrParseHexRGB(deepStr)
	if err != nil {
		return twtrParams{}, diag.Usagef("-deep-color: %v", err)
	}

	shallowStr := strings.TrimSpace(opts.ShallowColor)
	if shallowStr == "" {
		shallowStr = defShallow
	}
	shallowColor, err := twtrParseHexRGB(shallowStr)
	if err != nil {
		return twtrParams{}, diag.Usagef("-shallow-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexWaterSeed
	}

	return twtrParams{
		width:        w,
		height:       h,
		mode:         mode,
		scale:        scale,
		phase:        phase,
		choppiness:   choppiness,
		foam:         foam,
		normalMap:    opts.NormalMap,
		heightMap:    opts.HeightMap,
		deepColor:    deepColor,
		shallowColor: shallowColor,
		seed:         seed,
	}, nil
}

func twtrModeDefaultColors(mode TexWaterMode) (deepHex, shallowHex string) {
	switch mode {
	case TexWaterPond:
		return "#0B3B3C", "#2E7D6F"
	case TexWaterToon:
		return "#0A7FA8", "#2ED6E6"
	case TexWaterRapids:
		return "#0C4A5E", "#28939C"
	default: // TexWaterOcean
		return "#062A47", "#136F8A"
	}
}

// twtrBuildWaves creates integer-wavevector, integer-frequency wave trains for exact 1-periodicity
// in both UV space and animation phase.
func twtrBuildWaves(mode TexWaterMode, scale int, seed int64) []twtrWave {
	s := float64(scale)
	h := float64(max(1, scale/2))
	q := float64(max(1, scale-max(1, scale/2)))

	type waveSpec struct {
		kx, ky float64
		omega  float64
		weight float64
	}

	var specs []waveSpec
	switch mode {
	case TexWaterPond:
		// Omnidirectional capillary ripple ring.
		specs = []waveSpec{
			{s, 0, 1, 1.0},
			{0, s, -1, 1.0},
			{h, s, 1, 0.85},
			{-h, s, -1, 0.85},
			{s, h, 2, 0.80},
			{s, -h, -2, 0.80},
			{q, -q, 1, 0.65},
			{q, q, -1, 0.65},
			{2 * s, h, 2, 0.45},
			{-h, 2 * s, -2, 0.45},
			{s + h, -(s + q), 3, 0.35},
			{-(s + q), s + h, -3, 0.35},
		}
	case TexWaterToon:
		// Broad rolling swells for stylized cel-shaded water.
		specs = []waveSpec{
			{s, h, 1, 1.0},
			{h, s, 1, 0.85},
			{-h, s, -1, 0.70},
			{s, -q, 1, 0.60},
			{2 * s, 0, 2, 0.35},
			{0, 2 * s, -2, 0.35},
			{s + h, s, 2, 0.25},
		}
	case TexWaterRapids:
		// Anisotropic river current flowing along +u with cross-channel turbulence.
		specs = []waveSpec{
			{h, s, -2, 1.0},
			{h, -s, -2, 0.95},
			{q, s + h, -1, 0.85},
			{q, -(s + h), -1, 0.85},
			{s, s + q, -3, 0.65},
			{s, -(s + q), -3, 0.65},
			{h, 2 * s, -2, 0.45},
			{h, -2 * s, -2, 0.45},
			{s + h, s, -3, 0.35},
			{s + h, -s, -3, 0.35},
		}
	default: // TexWaterOcean
		// Multi-directional ocean swells + cross-chop + capillary detail.
		specs = []waveSpec{
			{s, h, 1, 1.00},
			{s, -q, 1, 0.88},
			{h, s, 1, 0.76},
			{q, -s, -1, 0.64},
			{2 * s, h, 2, 0.48},
			{2 * s, -h, 2, 0.44},
			{s + h, s + q, -2, 0.36},
			{-h, 2 * s, 2, 0.32},
			{3 * s, q, 3, 0.22},
			{q, 3 * s, -3, 0.20},
			{2*s + h, -(2*s + q), 3, 0.16},
			{-(2*s + q), 2*s + h, -3, 0.14},
		}
	}

	waves := make([]twtrWave, len(specs))
	ampSum := 0.0
	for i, sp := range specs {
		phi := twtrHash2F(i, 1, seed+103) * twtrTwoPi
		jitter := 0.85 + 0.30*twtrHash2F(i, 2, seed+509)
		amp := sp.weight * jitter
		kLen := math.Hypot(sp.kx, sp.ky)
		if kLen < 1e-6 {
			kLen = 1.0
		}
		waves[i] = twtrWave{
			kx:    sp.kx,
			ky:    sp.ky,
			kLen:  kLen,
			omega: sp.omega,
			phi:   phi,
			amp:   amp,
		}
		ampSum += amp
	}
	if ampSum > 0 {
		for i := range waves {
			waves[i].amp /= ampSum
		}
	}
	return waves
}

func twtrEvalSurface(u, v float64, p twtrParams, waves []twtrWave) twtrSample {
	switch p.mode {
	case TexWaterPond:
		return twtrEvalPond(u, v, p, waves)
	case TexWaterToon:
		return twtrEvalToon(u, v, p, waves)
	case TexWaterRapids:
		return twtrEvalRapids(u, v, p, waves)
	default:
		return twtrEvalOcean(u, v, p, waves)
	}
}

// twtrEvalGerstner computes a periodic Gerstner-warped height in [0, 1] and a crest focus metric.
func twtrEvalGerstner(u, v, phase, choppiness float64, waves []twtrWave) (height, crest float64) {
	// First pass: horizontal Gerstner displacement (strictly periodic in u, v, phase).
	dispScale := 0.032 * choppiness
	du, dv := 0.0, 0.0
	for _, w := range waves {
		arg := twtrTwoPi*(w.kx*u+w.ky*v+w.omega*phase) + w.phi
		c := math.Cos(arg)
		du += w.amp * (w.kx / w.kLen) * c * dispScale
		dv += w.amp * (w.ky / w.kLen) * c * dispScale
	}

	wu := u - du
	wv := v - dv

	// Second pass: evaluate displaced height and trochoidal crest sharpness.
	sum := 0.0
	peak := 0.0
	for _, w := range waves {
		arg := twtrTwoPi*(w.kx*wu+w.ky*wv+w.omega*phase) + w.phi
		s := math.Sin(arg)
		// Trochoidal sharpening raises narrow crests and flattens troughs.
		shaped := s + 0.28*choppiness*(1.0-math.Abs(s)*math.Abs(s))*s
		sum += w.amp * shaped
		if s > 0 {
			peak += w.amp * math.Pow(s, 1.0+1.4*choppiness)
		}
	}

	// Normalize sum (typical range roughly [-0.65, 0.65]) into [0, 1].
	h := twtrClamp01(0.5 + 0.78*sum)
	return h, twtrClamp01(peak * 1.85)
}

func twtrEvalOcean(u, v float64, p twtrParams, waves []twtrWave) twtrSample {
	h, crest := twtrEvalGerstner(u, v, p.phase, p.choppiness, waves)

	// Fine periodic cellular breakup for organic whitecap lacing.
	cellN := min(64, max(4, p.scale*2))
	web := twtrVoronoiRidge(u, v, p.phase, cellN, p.seed+7919)
	breakup := twtrClamp01(1.0 - web*1.25)

	// Subtle glint on steep crests.
	glint := math.Pow(twtrClamp01(h*0.75+crest*0.45), 6.0) * 0.35

	foamVal := 0.0
	if p.foam > 0 {
		// Combine crest elevation with lacy breakup noise.
		score := crest*0.72 + h*0.28 + 0.18*(breakup-0.5)
		thresh := 1.0 - 0.85*p.foam
		foamVal = twtrSmoothstep(thresh-0.10, thresh+0.12, score)
		foamVal *= twtrLerp(0.45, 1.0, breakup)
	}
	return twtrSample{
		height: h,
		crest:  crest,
		foam:   twtrClamp01(foamVal),
		glint:  glint,
	}
}

func twtrEvalPond(u, v float64, p twtrParams, waves []twtrWave) twtrSample {
	// Gentle capillary ripples with low horizontal displacement.
	h, crest := twtrEvalGerstner(u, v, p.phase, p.choppiness*0.35, waves)
	// Compress height slightly around mid-level for calm pond aesthetics.
	h = twtrClamp01(0.5 + (h-0.5)*0.82)

	// Specular glint highlights on calm ripple peaks.
	glint := math.Pow(twtrClamp01(crest*1.15), 5.0) * (0.45 + 0.25*p.choppiness)

	foamVal := 0.0
	if p.foam > 0 {
		cellN := min(64, max(4, p.scale*2))
		web := twtrVoronoiRidge(u, v, p.phase, cellN, p.seed+3571)
		speck := math.Pow(twtrClamp01(1.0-web*1.4), 3.0)
		thresh := 1.0 - 0.65*p.foam
		foamVal = twtrSmoothstep(thresh-0.08, thresh+0.10, h*0.6+speck*0.55) * 0.55
	}
	return twtrSample{
		height: h,
		crest:  crest,
		foam:   twtrClamp01(foamVal),
		glint:  glint,
	}
}

func twtrEvalToon(u, v float64, p twtrParams, waves []twtrWave) twtrSample {
	h, crest := twtrEvalGerstner(u, v, p.phase, p.choppiness*0.5, waves)

	// Dual-layer periodic Voronoi foam web (Wind Waker / Genshin Impact style).
	warpFreq := float64(max(1, p.scale/2))
	warpAmp := 0.08 / float64(p.scale)
	wu := u + warpAmp*math.Sin(twtrTwoPi*(warpFreq*v+p.phase))
	wv := v + warpAmp*math.Cos(twtrTwoPi*(warpFreq*u-p.phase))

	edge1 := twtrVoronoiRidge(wu, wv, p.phase, p.scale, p.seed+104729)
	edge2 := twtrVoronoiRidge(wu+0.5/float64(p.scale), wv+0.5/float64(p.scale), twtrWrapPhase(-p.phase+0.33), p.scale, p.seed+224737)

	foamVal := 0.0
	if p.foam > 0 {
		// Crisp stylized foam web bands controlled by p.foam.
		bandWidth := 0.04 + 0.24*p.foam
		primaryBand := 1.0 - twtrSmoothstep(bandWidth*0.65, bandWidth, edge1)
		secondaryBand := (1.0 - twtrSmoothstep(bandWidth*0.40, bandWidth*0.75, edge2)) * 0.45
		foamVal = twtrClamp01(math.Max(primaryBand, secondaryBand))
	}

	// Cel-shaded bright highlight patches on swell tops.
	glint := twtrSmoothstep(0.66, 0.72, h) * 0.25

	return twtrSample{
		height: h,
		crest:  crest,
		foam:   foamVal,
		glint:  glint,
	}
}

func twtrEvalRapids(u, v float64, p twtrParams, waves []twtrWave) twtrSample {
	// Turbulent eddy domain warp along the river current (+u).
	eddyFreq := float64(p.scale)
	eddyAmp := (0.018 + 0.024*p.choppiness)
	eu := u + eddyAmp*math.Sin(twtrTwoPi*(eddyFreq*v-p.phase))
	ev := v + eddyAmp*0.65*math.Cos(twtrTwoPi*(float64(max(1, p.scale/2))*u-2.0*p.phase))

	h, crest := twtrEvalGerstner(eu, ev, p.phase, p.choppiness, waves)

	// Stretched foam streaks along +u (lower u frequency, higher v frequency).
	streakCellsU := max(2, p.scale/2)
	streakCellsV := min(48, p.scale*2)
	edge := twtrVoronoiRidgeAniso(eu-p.phase/float64(streakCellsU), ev, p.phase, streakCellsU, streakCellsV, p.seed+49979)
	streak := twtrClamp01(1.0 - edge*1.35)

	glint := math.Pow(twtrClamp01(crest*0.9+h*0.3), 4.0) * 0.30

	foamVal := 0.0
	if p.foam > 0 {
		score := streak*0.58 + crest*0.42
		thresh := 1.0 - 0.90*p.foam
		foamVal = twtrSmoothstep(thresh-0.12, thresh+0.10, score)
	}
	return twtrSample{
		height: h,
		crest:  crest,
		foam:   twtrClamp01(foamVal),
		glint:  glint,
	}
}

func twtrRenderAlbedo(img *image.NRGBA, heights, foams, glints []float64, p twtrParams) {
	foamColor := [3]float64{0.94, 0.98, 1.00}
	glintColor := [3]float64{0.82, 0.96, 1.00}
	if p.mode == TexWaterToon {
		foamColor = [3]float64{0.97, 1.00, 1.00}
		glintColor = [3]float64{0.72, 0.97, 1.00}
	}

	for y := range p.height {
		rowIdx := y * p.width
		rowOff := y * img.Stride
		for x := range p.width {
			idx := rowIdx + x
			h := heights[idx]
			f := foams[idx]
			g := glints[idx]

			t := h
			if p.mode == TexWaterToon {
				// 3-step cel shading with crisp anti-aliased transitions.
				b1 := twtrSmoothstep(0.36, 0.40, h)
				b2 := twtrSmoothstep(0.64, 0.68, h)
				t = 0.15 + 0.45*b1 + 0.40*b2
			}

			r := twtrLerp(p.deepColor[0], p.shallowColor[0], t)
			gr := twtrLerp(p.deepColor[1], p.shallowColor[1], t)
			b := twtrLerp(p.deepColor[2], p.shallowColor[2], t)

			// Add specular glint highlights.
			r = twtrLerp(r, glintColor[0], g)
			gr = twtrLerp(gr, glintColor[1], g)
			b = twtrLerp(b, glintColor[2], g)

			// Composite whitecap / stylized foam.
			r = twtrLerp(r, foamColor[0], f)
			gr = twtrLerp(gr, foamColor[1], f)
			b = twtrLerp(b, foamColor[2], f)

			o := rowOff + x*4
			img.Pix[o+0] = twtrQuantizeU8(r)
			img.Pix[o+1] = twtrQuantizeU8(gr)
			img.Pix[o+2] = twtrQuantizeU8(b)
			img.Pix[o+3] = 255
		}
	}
}

func twtrRenderHeightMap(img *image.NRGBA, heights []float64, p twtrParams) {
	for y := range p.height {
		rowIdx := y * p.width
		rowOff := y * img.Stride
		for x := range p.width {
			v := twtrQuantizeU8(heights[rowIdx+x])
			o := rowOff + x*4
			img.Pix[o+0] = v
			img.Pix[o+1] = v
			img.Pix[o+2] = v
			img.Pix[o+3] = 255
		}
	}
}

// twtrRenderNormalMap derives a strictly seamless tangent-space normal map from the periodic
// heightfield using a wrapped 3x3 Sobel kernel. OpenGL convention: +X right, +Y up, +Z out.
func twtrRenderNormalMap(img *image.NRGBA, heights []float64, p twtrParams) {
	w, h := p.width, p.height
	// Resolution-independent normal strength scaled by choppiness.
	strengthX := (0.14 + 0.32*p.choppiness) * float64(w) / float64(p.scale)
	strengthY := (0.14 + 0.32*p.choppiness) * float64(h) / float64(p.scale)
	if p.mode == TexWaterPond {
		strengthX *= 0.65
		strengthY *= 0.65
	}

	at := func(x, y int) float64 {
		wx := twtrMod(x, w)
		wy := twtrMod(y, h)
		return heights[wy*w+wx]
	}

	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			tl := at(x-1, y-1)
			t := at(x, y-1)
			tr := at(x+1, y-1)
			l := at(x-1, y)
			r := at(x+1, y)
			bl := at(x-1, y+1)
			b := at(x, y+1)
			br := at(x+1, y+1)

			dx := ((tr + 2.0*r + br) - (tl + 2.0*l + bl)) * 0.125
			dy := ((bl + 2.0*b + br) - (tl + 2.0*t + tr)) * 0.125

			nx := -dx * strengthX
			ny := dy * strengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			img.Pix[o+0] = twtrQuantizeU8(nx*0.5 + 0.5)
			img.Pix[o+1] = twtrQuantizeU8(ny*0.5 + 0.5)
			img.Pix[o+2] = twtrQuantizeU8(nz*0.5 + 0.5)
			img.Pix[o+3] = 255
		}
	}
}

// twtrVoronoiRidge computes F2 - F1 over a periodic square Voronoi grid with phase-orbiting points.
func twtrVoronoiRidge(u, v, phase float64, cells int, seed int64) float64 {
	return twtrVoronoiRidgeAniso(u, v, phase, cells, cells, seed)
}

// twtrVoronoiRidgeAniso computes F2 - F1 over a periodic rectangular Voronoi grid (cellsU x cellsV).
func twtrVoronoiRidgeAniso(u, v, phase float64, cellsU, cellsV int, seed int64) float64 {
	fx := u * float64(cellsU)
	fy := v * float64(cellsV)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)

	for dy := -1; dy <= 1; dy++ {
		cy := twtrMod(iy+dy, cellsV)
		for dx := -1; dx <= 1; dx++ {
			cx := twtrMod(ix+dx, cellsU)
			ox, oy := twtrOrbitFeaturePoint(cx, cy, phase, seed)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d2 - d1
}

// twtrOrbitFeaturePoint returns a phase-looping feature point inside [0.08, 0.92]^2 for cell (cx, cy).
func twtrOrbitFeaturePoint(cx, cy int, phase float64, seed int64) (float64, float64) {
	bx := twtrHash2F(cx, cy, seed+37)
	by := twtrHash2F(cx, cy, seed+7919)
	theta0 := twtrHash2F(cx, cy, seed+15485863) * twtrTwoPi
	orbitR := 0.14 + 0.14*twtrHash2F(cx, cy, seed+32452843)
	dir := 1.0
	if twtrHash2F(cx, cy, seed+49979687) < 0.5 {
		dir = -1.0
	}
	angle := theta0 + twtrTwoPi*dir*phase
	ox := 0.5 + (bx-0.5)*0.28 + orbitR*math.Cos(angle)
	oy := 0.5 + (by-0.5)*0.28 + orbitR*math.Sin(angle)
	return ox, oy
}

// twtrSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func twtrSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// twtrParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func twtrParseHexRGB(s string) ([3]float64, error) {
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

// twtrHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func twtrHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twtrWrapPhase(p float64) float64 {
	w := p - math.Floor(p)
	if w >= 1.0 || w < 0.0 {
		return 0.0
	}
	return w
}

func twtrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twtrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twtrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twtrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twtrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twtrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(twtrClamp01(v) * 255.0))
}

func twtrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
