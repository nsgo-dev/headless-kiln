package mediatexthatch

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexTartanPreset names a procedural woven tartan, flannel, tweed, or gingham preset.
type TexTartanPreset string

const (
	TexTartanRoyal      TexTartanPreset = "royal"
	TexTartanFlannel    TexTartanPreset = "flannel"
	TexTartanBlackWatch TexTartanPreset = "blackwatch"
	TexTartanTweed      TexTartanPreset = "tweed"
	TexTartanGingham    TexTartanPreset = "gingham"
)

// TexTartanMode names the primary output PBR channel rendered by textartan.
type TexTartanMode string

const (
	TexTartanAlbedo    TexTartanMode = "albedo"
	TexTartanNormal    TexTartanMode = "normal"
	TexTartanRoughness TexTartanMode = "roughness"
	TexTartanHeight    TexTartanMode = "height"
	TexTartanAO        TexTartanMode = "ao"
)

const (
	DefaultTexTartanWidth       = 512
	DefaultTexTartanHeight      = 512
	MinTexTartanDim             = 16
	MaxTexTartanDim             = 4096
	DefaultTexTartanPreset      = TexTartanRoyal
	DefaultTexTartanMode        = TexTartanAlbedo
	DefaultTexTartanScale       = 2
	MinTexTartanScale           = 1
	MaxTexTartanScale           = 16
	DefaultTexTartanThreadCount = 64
	MinTexTartanThreadCount     = 16
	MaxTexTartanThreadCount     = 256
	DefaultTexTartanWeaveDepth  = 0.55
	MinTexTartanWeaveDepth      = 0.0
	MaxTexTartanWeaveDepth      = 1.0
	DefaultTexTartanFuzz        = 0.35
	MinTexTartanFuzz            = 0.0
	MaxTexTartanFuzz            = 1.0
	DefaultTexTartanWear        = 0.15
	MinTexTartanWear            = 0.0
	MaxTexTartanWear            = 1.0
	DefaultTexTartanSeed        = int64(1)
)

// ListTexTartanPresets returns all supported tartan presets in canonical order.
func ListTexTartanPresets() []string {
	return []string{
		string(TexTartanRoyal),
		string(TexTartanFlannel),
		string(TexTartanBlackWatch),
		string(TexTartanTweed),
		string(TexTartanGingham),
	}
}

// ParseTexTartanPreset validates and normalizes a tartan preset name.
func ParseTexTartanPreset(raw string) (TexTartanPreset, error) {
	p := TexTartanPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexTartanRoyal, TexTartanFlannel, TexTartanBlackWatch, TexTartanTweed, TexTartanGingham:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex tartan preset %q (want %s)", raw, strings.Join(ListTexTartanPresets(), ", "))
	}
}

// ListTexTartanModes returns all supported tartan output modes in canonical order.
func ListTexTartanModes() []string {
	return []string{
		string(TexTartanAlbedo),
		string(TexTartanNormal),
		string(TexTartanRoughness),
		string(TexTartanHeight),
		string(TexTartanAO),
	}
}

// ParseTexTartanMode validates and normalizes a tartan output mode name.
func ParseTexTartanMode(raw string) (TexTartanMode, error) {
	m := TexTartanMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexTartanAlbedo, TexTartanNormal, TexTartanRoughness, TexTartanHeight, TexTartanAO:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex tartan mode %q (want %s)", raw, strings.Join(ListTexTartanModes(), ", "))
	}
}

// TexTartanOptions configures procedural woven tartan PBR texture synthesis.
type TexTartanOptions struct {
	Width        int
	Height       int
	Preset       TexTartanPreset
	Mode         TexTartanMode
	Scale        int
	ThreadCount  int
	WeaveDepth   float64
	Fuzz         float64
	Wear         float64
	Seed         int64
	OutNormal    string
	OutRoughness string
	OutHeight    string
	OutAO        string
}

// DefaultTexTartanOptions returns TexTartanOptions populated with defaults.
func DefaultTexTartanOptions() TexTartanOptions {
	return TexTartanOptions{
		Width:       DefaultTexTartanWidth,
		Height:      DefaultTexTartanHeight,
		Preset:      DefaultTexTartanPreset,
		Mode:        DefaultTexTartanMode,
		Scale:       DefaultTexTartanScale,
		ThreadCount: DefaultTexTartanThreadCount,
		WeaveDepth:  DefaultTexTartanWeaveDepth,
		Fuzz:        DefaultTexTartanFuzz,
		Wear:        DefaultTexTartanWear,
		Seed:        DefaultTexTartanSeed,
	}
}

// TexTartanOutputs holds the primary mode image and all five seamless PBR maps.
type TexTartanOutputs struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Height    *image.NRGBA
	AO        *image.NRGBA
}

// TexTartanReport summarizes a generated tartan texture or PBR map set.
type TexTartanReport struct {
	Output          string  `json:"output,omitempty"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Preset          string  `json:"preset"`
	Mode            string  `json:"mode"`
	Scale           int     `json:"scale"`
	ThreadCount     int     `json:"threadCount"`
	WeaveDepth      float64 `json:"weaveDepth"`
	Fuzz            float64 `json:"fuzz"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanAO          float64 `json:"meanAO"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
}

type ttrtBand struct {
	color [3]float64
	end   float64 // cumulative normalized position in (0..1]
}

type ttrtWeaveKind int

const (
	ttrtWeaveTwill2x2 ttrtWeaveKind = iota
	ttrtWeavePlain
)

type ttrtPresetSpec struct {
	weaveKind     ttrtWeaveKind
	baseRoughness float64
	napBoost      float64
	slubAmount    float64
	heatherFleck  float64
	normalGain    float64
	bands         []ttrtBand
}

type ttrtParams struct {
	width       int
	height      int
	preset      TexTartanPreset
	mode        TexTartanMode
	scale       int
	threadCount int
	effThreads  int
	weaveDepth  float64
	fuzz        float64
	wear        float64
	seed        int64
	spec        ttrtPresetSpec
}

// GenerateTexTartan synthesizes a single seamless tartan texture for opts.Mode.
func GenerateTexTartan(opts TexTartanOptions) (*image.NRGBA, TexTartanReport, error) {
	out, rep, err := ttrtGenerate(opts)
	if err != nil {
		return nil, TexTartanReport{}, err
	}
	return out.Primary, rep, nil
}

// GenerateTexTartanSet synthesizes all five seamless PBR maps (albedo, normal,
// roughness, height, and AO) along with Primary selected by opts.Mode.
func GenerateTexTartanSet(opts TexTartanOptions) (TexTartanOutputs, TexTartanReport, error) {
	return ttrtGenerate(opts)
}

// GenerateTexTartanFile synthesizes the tartan texture and any requested companion
// PBR maps (OutNormal, OutRoughness, OutHeight, OutAO) and writes them as PNGs.
func GenerateTexTartanFile(outPath string, opts TexTartanOptions) (TexTartanReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexTartanReport{}, fmt.Errorf("media: output path is required")
	}

	out, rep, err := ttrtGenerate(opts)
	if err != nil {
		return TexTartanReport{}, err
	}
	if err := ttrtWritePNGPath(outPath, out.Primary); err != nil {
		return TexTartanReport{}, err
	}
	rep.Output = outPath

	if strings.TrimSpace(opts.OutNormal) != "" {
		if err := ttrtWritePNGPath(opts.OutNormal, out.Normal); err != nil {
			return TexTartanReport{}, err
		}
		rep.NormalOutput = opts.OutNormal
	}
	if strings.TrimSpace(opts.OutRoughness) != "" {
		if err := ttrtWritePNGPath(opts.OutRoughness, out.Roughness); err != nil {
			return TexTartanReport{}, err
		}
		rep.RoughnessOutput = opts.OutRoughness
	}
	if strings.TrimSpace(opts.OutHeight) != "" {
		if err := ttrtWritePNGPath(opts.OutHeight, out.Height); err != nil {
			return TexTartanReport{}, err
		}
		rep.HeightOutput = opts.OutHeight
	}
	if strings.TrimSpace(opts.OutAO) != "" {
		if err := ttrtWritePNGPath(opts.OutAO, out.AO); err != nil {
			return TexTartanReport{}, err
		}
		rep.AOOutput = opts.OutAO
	}
	return rep, nil
}

func ttrtWritePNGPath(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func ttrtResolveParams(opts TexTartanOptions) (ttrtParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexTartanWidth
	}
	if w < MinTexTartanDim || w > MaxTexTartanDim {
		return ttrtParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexTartanDim, MaxTexTartanDim, w)
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexTartanHeight
	}
	if h < MinTexTartanDim || h > MaxTexTartanDim {
		return ttrtParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexTartanDim, MaxTexTartanDim, h)
	}

	preset := opts.Preset
	if preset == "" {
		preset = DefaultTexTartanPreset
	}
	preset, err := ParseTexTartanPreset(string(preset))
	if err != nil {
		return ttrtParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexTartanMode
	}
	mode, err = ParseTexTartanMode(string(mode))
	if err != nil {
		return ttrtParams{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexTartanScale
	}
	if scale < MinTexTartanScale || scale > MaxTexTartanScale {
		return ttrtParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexTartanScale, MaxTexTartanScale, scale)
	}

	threadCount := opts.ThreadCount
	if threadCount == 0 {
		threadCount = DefaultTexTartanThreadCount
	}
	if threadCount < MinTexTartanThreadCount || threadCount > MaxTexTartanThreadCount {
		return ttrtParams{}, fmt.Errorf("media: threadCount must be between %d and %d, got %d", MinTexTartanThreadCount, MaxTexTartanThreadCount, threadCount)
	}

	if err := ttrtCheckFloat("weaveDepth", opts.WeaveDepth, MinTexTartanWeaveDepth, MaxTexTartanWeaveDepth); err != nil {
		return ttrtParams{}, err
	}
	if err := ttrtCheckFloat("fuzz", opts.Fuzz, MinTexTartanFuzz, MaxTexTartanFuzz); err != nil {
		return ttrtParams{}, err
	}
	if err := ttrtCheckFloat("wear", opts.Wear, MinTexTartanWear, MaxTexTartanWear); err != nil {
		return ttrtParams{}, err
	}

	// Snap total tile thread count to a multiple of 4 so both 2x2 twill and plain
	// weave micro-relief wrap seamlessly across tile edges for every scale/threadCount.
	rawThreads := scale * threadCount
	effThreads := ((rawThreads + 2) / 4) * 4
	if effThreads < 4 {
		effThreads = 4
	}

	return ttrtParams{
		width:       w,
		height:      h,
		preset:      preset,
		mode:        mode,
		scale:       scale,
		threadCount: threadCount,
		effThreads:  effThreads,
		weaveDepth:  opts.WeaveDepth,
		fuzz:        opts.Fuzz,
		wear:        opts.Wear,
		seed:        opts.Seed,
		spec:        ttrtBuildPresetSpec(preset),
	}, nil
}

func ttrtCheckFloat(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

type ttrtStripeDef struct {
	color  [3]float64
	weight float64
}

func ttrtBuildSymmetricBands(half []ttrtStripeDef) []ttrtBand {
	// Mirror around the outer pivot so the sett tiles seamlessly and symmetrically.
	full := make([]ttrtStripeDef, 0, len(half)*2)
	full = append(full, half...)
	for i := len(half) - 2; i >= 1; i-- {
		full = append(full, half[i])
	}
	var total float64
	for _, s := range full {
		total += s.weight
	}
	bands := make([]ttrtBand, len(full))
	var acc float64
	for i, s := range full {
		acc += s.weight
		bands[i] = ttrtBand{
			color: s.color,
			end:   acc / total,
		}
	}
	bands[len(bands)-1].end = 1.0
	return bands
}

func ttrtBuildPresetSpec(preset TexTartanPreset) ttrtPresetSpec {
	switch preset {
	case TexTartanFlannel:
		// Lumberjack buffalo-check flannel: bold red and deep charcoal-black equal checks.
		crimson := [3]float64{0.67, 0.11, 0.11}
		charcoal := [3]float64{0.08, 0.08, 0.095}
		return ttrtPresetSpec{
			weaveKind:     ttrtWeaveTwill2x2,
			baseRoughness: 0.85,
			napBoost:      0.55,
			slubAmount:    0.18,
			heatherFleck:  0.08,
			normalGain:    2.6,
			bands: []ttrtBand{
				{color: crimson, end: 0.5},
				{color: charcoal, end: 1.0},
			},
		}

	case TexTartanBlackWatch:
		// Heritage Black Watch clan tartan: deep forest green, midnight navy, and black.
		forest := [3]float64{0.08, 0.25, 0.16}
		navy := [3]float64{0.07, 0.14, 0.27}
		black := [3]float64{0.06, 0.07, 0.085}
		return ttrtPresetSpec{
			weaveKind:     ttrtWeaveTwill2x2,
			baseRoughness: 0.78,
			napBoost:      0.22,
			slubAmount:    0.10,
			heatherFleck:  0.05,
			normalGain:    3.2,
			bands: ttrtBuildSymmetricBands([]ttrtStripeDef{
				{color: forest, weight: 22},
				{color: black, weight: 4},
				{color: forest, weight: 22},
				{color: black, weight: 16},
				{color: navy, weight: 16},
				{color: black, weight: 4},
				{color: navy, weight: 6},
				{color: black, weight: 4},
				{color: navy, weight: 16},
				{color: black, weight: 16},
			}),
		}

	case TexTartanTweed:
		// Scottish estate windowpane wool tweed: heather brown, olive, oatmeal, russet & ochre.
		heather := [3]float64{0.37, 0.29, 0.22}
		olive := [3]float64{0.29, 0.33, 0.21}
		oatmeal := [3]float64{0.55, 0.47, 0.36}
		russet := [3]float64{0.58, 0.23, 0.14}
		ochre := [3]float64{0.66, 0.49, 0.23}
		return ttrtPresetSpec{
			weaveKind:     ttrtWeaveTwill2x2,
			baseRoughness: 0.84,
			napBoost:      0.40,
			slubAmount:    0.34,
			heatherFleck:  0.22,
			normalGain:    3.8,
			bands: ttrtBuildSymmetricBands([]ttrtStripeDef{
				{color: heather, weight: 26},
				{color: russet, weight: 3},
				{color: heather, weight: 18},
				{color: olive, weight: 20},
				{color: ochre, weight: 3},
				{color: olive, weight: 18},
				{color: oatmeal, weight: 14},
			}),
		}

	case TexTartanGingham:
		// Crisp picnic-table red-and-white balanced plain-weave gingham check.
		picnicRed := [3]float64{0.77, 0.16, 0.17}
		crispWhite := [3]float64{0.94, 0.93, 0.90}
		return ttrtPresetSpec{
			weaveKind:     ttrtWeavePlain,
			baseRoughness: 0.70,
			napBoost:      0.08,
			slubAmount:    0.05,
			heatherFleck:  0.02,
			normalGain:    2.8,
			bands: []ttrtBand{
				{color: picnicRed, end: 0.5},
				{color: crispWhite, end: 1.0},
			},
		}

	default:
		// Royal Stewart: crimson red, hunter green, navy, black, gold, and white overchecks.
		crimson := [3]float64{0.69, 0.09, 0.13}
		green := [3]float64{0.08, 0.30, 0.17}
		navy := [3]float64{0.08, 0.15, 0.33}
		black := [3]float64{0.07, 0.075, 0.09}
		gold := [3]float64{0.87, 0.67, 0.14}
		white := [3]float64{0.93, 0.91, 0.86}
		return ttrtPresetSpec{
			weaveKind:     ttrtWeaveTwill2x2,
			baseRoughness: 0.77,
			napBoost:      0.20,
			slubAmount:    0.10,
			heatherFleck:  0.05,
			normalGain:    3.4,
			bands: ttrtBuildSymmetricBands([]ttrtStripeDef{
				{color: crimson, weight: 38},
				{color: navy, weight: 8},
				{color: black, weight: 6},
				{color: gold, weight: 3},
				{color: black, weight: 6},
				{color: white, weight: 3},
				{color: black, weight: 6},
				{color: green, weight: 14},
				{color: crimson, weight: 6},
				{color: black, weight: 4},
				{color: crimson, weight: 6},
				{color: white, weight: 3},
			}),
		}
	}
}

func ttrtSampleSettColor(bands []ttrtBand, pos float64) [3]float64 {
	t := pos - math.Floor(pos)
	for _, b := range bands {
		if t <= b.end {
			return b.color
		}
	}
	return bands[len(bands)-1].color
}

func ttrtGenerate(opts TexTartanOptions) (TexTartanOutputs, TexTartanReport, error) {
	p, err := ttrtResolveParams(opts)
	if err != nil {
		return TexTartanOutputs{}, TexTartanReport{}, err
	}

	w, h := p.width, p.height
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	totalPix := w * h
	heightBuf := make([]float64, totalPix)
	baseAOBuf := make([]float64, totalPix)
	albedoRaw := make([][3]float64, totalPix)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	scaleF := float64(p.scale)
	threadsF := float64(p.effThreads)
	spec := p.spec
	effFuzz := ttrtClamp01(p.fuzz*(0.65+0.55*spec.napBoost) + spec.napBoost*0.25)

	var heightSum, roughSum float64

	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowIdx := y * w
		rowOff := y * albedoImg.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW

			// Subtle periodic yarn wander/tension displacement so threads feel hand-loomed.
			wanderAmp := (0.0018 + 0.0045*spec.slubAmount + 0.003*p.wear) / scaleF
			du := (ttrtPeriodicFBM(u, v, p.scale*4, p.scale*4, 2, p.seed+101) - 0.5) * wanderAmp
			dv := (ttrtPeriodicFBM(u, v, p.scale*4, p.scale*4, 2, p.seed+211) - 0.5) * wanderAmp

			uu := u + du
			vv := v + dv

			// Sett colors for warp (running vertically, selected by U) and weft (running horizontally, selected by V).
			warpCol := ttrtSampleSettColor(spec.bands, uu*scaleF)
			weftCol := ttrtSampleSettColor(spec.bands, vv*scaleF)

			// Thread grid coordinates.
			tx := uu * threadsF
			ty := vv * threadsF
			ix := int(math.Floor(tx))
			iy := int(math.Floor(ty))
			fx := tx - float64(ix)
			fy := ty - float64(iy)

			// Periodic thread indices for deterministic per-thread slub & dye variation.
			wIdx := ttrtMod(ix, p.effThreads)
			fIdx := ttrtMod(iy, p.effThreads)

			warpDye := (ttrtHashFloat(ttrtHash2D(wIdx, 13, p.seed+307)) - 0.5) * (0.06 + 0.08*spec.heatherFleck)
			weftDye := (ttrtHashFloat(ttrtHash2D(29, fIdx, p.seed+331)) - 0.5) * (0.06 + 0.08*spec.heatherFleck)

			// Per-thread slub thickness variation (strongest on estate tweed and brushed flannel).
			warpSlub := 1.0 + (ttrtPeriodicNoise(float64(wIdx)/threadsF, v, p.effThreads, p.scale*6, p.seed+401)-0.5)*spec.slubAmount*0.75
			weftSlub := 1.0 + (ttrtPeriodicNoise(u, float64(fIdx)/threadsF, p.scale*6, p.effThreads, p.seed+419)-0.5)*spec.slubAmount*0.75

			// Determine which yarn passes over at this crossing.
			var warpOnTop bool
			var overPhase float64
			if spec.weaveKind == ttrtWeavePlain {
				phase := ttrtMod(ix+iy, 2)
				warpOnTop = phase == 0
				if warpOnTop {
					overPhase = fy
				} else {
					overPhase = fx
				}
			} else {
				// 2x2 diagonal twill weave: 2 over, 2 under, stepping by 1 each weft row.
				phase := ttrtMod(ix+iy, 4)
				warpOnTop = phase < 2
				if warpOnTop {
					overPhase = 0.5 * (float64(phase) + fy)
				} else {
					overPhase = 0.5 * (float64(phase-2) + fx)
				}
			}

			// Cylindrical yarn cross-section and arch height along the over-pass.
			var crossCoord, alongCoord, activeSlub, activeDye float64
			var yarnCol, underCol [3]float64
			if warpOnTop {
				crossCoord = fx
				alongCoord = overPhase
				activeSlub = warpSlub
				activeDye = warpDye
				yarnCol = warpCol
				underCol = weftCol
			} else {
				crossCoord = fy
				alongCoord = overPhase
				activeSlub = weftSlub
				activeDye = weftDye
				yarnCol = weftCol
				underCol = warpCol
			}

			// Cross-section crown: smooth rounded yarn profile with narrow inter-thread groove.
			crossProfile := math.Sin(math.Pi * crossCoord)
			crossProfile = math.Pow(math.Max(0, crossProfile), 0.62)
			// Arch profile along the float: highest in the center of the over-pass, dipping at transitions.
			archProfile := 0.72 + 0.28*math.Sin(math.Pi*alongCoord)

			// Yarn ply twist micro-ridges running diagonally along each thread.
			twistAngle := (crossCoord*2.0 + alongCoord*3.0) * 2.0 * math.Pi
			plyTwist := 0.5 + 0.5*math.Sin(twistAngle)

			// Inter-thread gap factor: 1 on yarn crown, drops toward 0 in narrow gap between threads.
			gapMask := ttrtSmoothstep(0.06, 0.28, crossProfile)

			// Brushed wool nap / fuzz micro-variation (strictly periodic).
			fuzzFreq := p.effThreads * 2
			if fuzzFreq > 256 {
				fuzzFreq = 256
			}
			napFine := ttrtPeriodicFBM(u, v, fuzzFreq, fuzzFreq, 2, p.seed+509)
			napMed := ttrtPeriodicFBM(u, v, p.scale*12, p.scale*12, 3, p.seed+541)
			fuzzSignal := 0.65*napFine + 0.35*napMed

			// Wear patches: low-frequency periodic abrasion that flattens relief and fades dye.
			wearPatch := ttrtPeriodicFBM(u, v, p.scale*3, p.scale*3, 3, p.seed+613)
			wearMask := ttrtSmoothstep(0.35, 0.85, wearPatch) * p.wear

			// Compute weave relief height.
			effDepth := p.weaveDepth * (1.0 - 0.45*wearMask)
			yarnH := crossProfile * archProfile * activeSlub
			baseH := 0.50 + effDepth*(yarnH-0.55)*0.72
			baseH += effDepth * 0.05 * (plyTwist - 0.5) * gapMask
			baseH += effFuzz * 0.10 * (fuzzSignal - 0.5)
			heightVal := ttrtClamp01(baseH)

			// Albedo synthesis: active yarn with subtle under-yarn bleed in gaps & brushed nap blend.
			bleed := (1.0 - gapMask) * 0.35
			napBlend := effFuzz * 0.22 * ttrtSmoothstep(0.35, 0.85, fuzzSignal)
			col := ttrtMixRGB(yarnCol, underCol, ttrtClamp01(bleed+napBlend))

			// Heather tweed multi-fiber flecks.
			if spec.heatherFleck > 0 {
				fleckN := ttrtPeriodicNoise(u, v, fuzzFreq, fuzzFreq, p.seed+701)
				if fleckN > 0.78 {
					fleckCol := [3]float64{0.82, 0.74, 0.58}
					col = ttrtMixRGB(col, fleckCol, (fleckN-0.78)/0.22*spec.heatherFleck*0.85)
				} else if fleckN < 0.18 {
					darkFleck := [3]float64{0.12, 0.10, 0.09}
					col = ttrtMixRGB(col, darkFleck, (0.18-fleckN)/0.18*spec.heatherFleck*0.75)
				}
			}

			// Per-thread dye nuance and ply shading.
			shadeMod := 1.0 + activeDye + 0.07*effDepth*(plyTwist-0.5) + 0.08*effFuzz*(fuzzSignal-0.5)
			col = ttrtScaleScalarRGB(col, shadeMod)

			// Wear fading: gently desaturate and lift slightly toward warm worn wool.
			if wearMask > 0 {
				luma := 0.2126*col[0] + 0.7152*col[1] + 0.0722*col[2]
				faded := ttrtMixRGB(col, [3]float64{luma + 0.08, luma + 0.07, luma + 0.06}, 0.55)
				col = ttrtMixRGB(col, faded, wearMask*0.70)
			}

			// Base micro-AO from yarn crossings and inter-thread crevices.
			creviceAO := 1.0 - (0.34*effDepth*(1.0-gapMask) + 0.16*effDepth*(1.0-archProfile))
			creviceAO -= 0.05 * effFuzz * (1.0 - fuzzSignal)
			baseAO := ttrtClamp01(creviceAO)

			// Roughness: matte textile base, rougher in fuzz & crevices, slightly smoother on worn crowns.
			roughVal := spec.baseRoughness +
				0.10*effFuzz*(0.5+0.5*fuzzSignal) +
				0.07*(1.0-gapMask)*effDepth -
				0.05*wearMask +
				0.04*(napMed-0.5)
			roughVal = ttrtClamp01(roughVal)

			idx := rowIdx + x
			heightBuf[idx] = heightVal
			baseAOBuf[idx] = baseAO
			albedoRaw[idx] = ttrtClampRGB(col)

			heightSum += heightVal
			roughSum += roughVal

			hv := ttrtQuantizeU8(heightVal)
			heightImg.Pix[rowOff+x*4+0] = hv
			heightImg.Pix[rowOff+x*4+1] = hv
			heightImg.Pix[rowOff+x*4+2] = hv
			heightImg.Pix[rowOff+x*4+3] = 255

			rv := ttrtQuantizeU8(roughVal)
			roughImg.Pix[rowOff+x*4+0] = rv
			roughImg.Pix[rowOff+x*4+1] = rv
			roughImg.Pix[rowOff+x*4+2] = rv
			roughImg.Pix[rowOff+x*4+3] = 255
		}
	}

	// Second pass: compute strictly seamless tangent-space normal map (Sobel) and
	// cavity-enhanced AO map from the periodic height buffer, and apply subtle AO to albedo.
	normalStrength := spec.normalGain * (0.35 + 1.15*p.weaveDepth)
	var aoSum, lumaSum, lumaSqSum float64

	for y := range h {
		ym := ttrtMod(y-1, h)
		yp := ttrtMod(y+1, h)
		rowOff := y * albedoImg.Stride
		for x := range w {
			xm := ttrtMod(x-1, w)
			xp := ttrtMod(x+1, w)

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mc := heightBuf[y*w+x]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			// 3x3 Sobel derivatives (periodic wrap).
			dhdx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dhdy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dhdx * normalStrength
			ny := -dhdy * normalStrength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			normalImg.Pix[o+0] = ttrtQuantizeU8(0.5*nx + 0.5)
			normalImg.Pix[o+1] = ttrtQuantizeU8(0.5*ny + 0.5)
			normalImg.Pix[o+2] = ttrtQuantizeU8(0.5*nz + 0.5)
			normalImg.Pix[o+3] = 255

			// Local cavity term complements yarn-interstice AO.
			neighborAvg := (tl + tc + tr + ml + mr + bl + bc + br) * 0.125
			cavity := math.Max(0, neighborAvg-mc)
			aoVal := ttrtClamp01(baseAOBuf[y*w+x] - cavity*1.25*p.weaveDepth)
			aoSum += aoVal

			av := ttrtQuantizeU8(aoVal)
			aoImg.Pix[o+0] = av
			aoImg.Pix[o+1] = av
			aoImg.Pix[o+2] = av
			aoImg.Pix[o+3] = 255

			// Apply subtle micro-shadowing to albedo while keeping woven colors vibrant.
			c := ttrtScaleScalarRGB(albedoRaw[y*w+x], 0.72+0.28*aoVal)
			r8 := ttrtQuantizeU8(c[0])
			g8 := ttrtQuantizeU8(c[1])
			b8 := ttrtQuantizeU8(c[2])
			albedoImg.Pix[o+0] = r8
			albedoImg.Pix[o+1] = g8
			albedoImg.Pix[o+2] = b8
			albedoImg.Pix[o+3] = 255
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexTartanNormal:
		primary = normalImg
	case TexTartanRoughness:
		primary = roughImg
	case TexTartanHeight:
		primary = heightImg
	case TexTartanAO:
		primary = aoImg
	default:
		primary = albedoImg
	}

	// Compute primary luminance & contrast metrics.
	for i := 0; i < len(primary.Pix); i += 4 {
		luma := (0.2126*float64(primary.Pix[i+0]) + 0.7152*float64(primary.Pix[i+1]) + 0.0722*float64(primary.Pix[i+2])) / 255.0
		lumaSum += luma
		lumaSqSum += luma * luma
	}

	n := float64(totalPix)
	meanLuma := lumaSum / n
	variance := math.Max(0, lumaSqSum/n-meanLuma*meanLuma)

	rep := TexTartanReport{
		Width:          p.width,
		Height:         p.height,
		Preset:         string(p.preset),
		Mode:           string(p.mode),
		Scale:          p.scale,
		ThreadCount:    p.threadCount,
		WeaveDepth:     ttrtRound6(p.weaveDepth),
		Fuzz:           ttrtRound6(p.fuzz),
		Wear:           ttrtRound6(p.wear),
		Seed:           p.seed,
		MeanHeight:     ttrtRound6(heightSum / n),
		MeanRoughness:  ttrtRound6(roughSum / n),
		MeanAO:         ttrtRound6(aoSum / n),
		MeanLuminance:  ttrtRound6(meanLuma),
		ContrastStdDev: ttrtRound6(math.Sqrt(variance)),
	}

	return TexTartanOutputs{
		Primary:   primary,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Height:    heightImg,
		AO:        aoImg,
	}, rep, nil
}

// --- Strictly periodic seamless noise & math helpers ---

func ttrtPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	fx := u * float64(freqX)
	fy := v * float64(freqY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	ux := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	uy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := ttrtMod(ix, freqX)
	x1 := ttrtMod(ix+1, freqX)
	y0 := ttrtMod(iy, freqY)
	y1 := ttrtMod(iy+1, freqY)

	n00 := ttrtHashFloat(ttrtHash2D(x0, y0, seed))
	n10 := ttrtHashFloat(ttrtHash2D(x1, y0, seed))
	n01 := ttrtHashFloat(ttrtHash2D(x0, y1, seed))
	n11 := ttrtHashFloat(ttrtHash2D(x1, y1, seed))

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func ttrtPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * ttrtPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func ttrtHash2D(x, y int, seed int64) uint64 {
	h := uint64(seed) ^ 0x517cc1b727220a95
	h ^= uint64(int64(x)) * 0x9e3779b97f4a7c15
	h = ttrtHashU64(h)
	h ^= uint64(int64(y)) * 0xbf58476d1ce4e5b9
	return ttrtHashU64(h)
}

func ttrtHashU64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

func ttrtHashFloat(h uint64) float64 {
	return float64(h&0xffffff) / float64(0x1000000)
}

func ttrtMod(a, n int) int {
	m := a % n
	if m < 0 {
		m += n
	}
	return m
}

func ttrtSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := ttrtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func ttrtMixRGB(a, b [3]float64, t float64) [3]float64 {
	t = ttrtClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func ttrtScaleScalarRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

func ttrtClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func ttrtClampRGB(c [3]float64) [3]float64 {
	return [3]float64{ttrtClamp01(c[0]), ttrtClamp01(c[1]), ttrtClamp01(c[2])}
}

func ttrtQuantizeU8(v float64) uint8 {
	return uint8(math.Round(ttrtClamp01(v) * 255.0))
}

func ttrtRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
