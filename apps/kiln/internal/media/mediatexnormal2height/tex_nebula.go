package mediatexnormal2height

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported presets for TexNebula and TexNebulaFile.
const (
	TexNebulaPresetCarina  = "carina"
	TexNebulaPresetOrion   = "orion"
	TexNebulaPresetVoid    = "void"
	TexNebulaPresetInferno = "inferno"
	TexNebulaPresetEmerald = "emerald"
)

// Parameter bounds and defaults for TexNebula and TexNebulaFile.
const (
	DefaultTexNebulaWidth       = 512
	DefaultTexNebulaHeight      = 256
	MinTexNebulaDim             = 32
	MaxTexNebulaDim             = 4096
	DefaultTexNebulaPreset      = TexNebulaPresetCarina
	DefaultTexNebulaStarDensity = 1.0
	MinTexNebulaStarDensity     = 0.0
	MaxTexNebulaStarDensity     = 5.0
	DefaultTexNebulaStrength    = 1.0
	MinTexNebulaStrength        = 0.0
	MaxTexNebulaStrength        = 3.0
	DefaultTexNebulaEquirect    = true
	DefaultTexNebulaSeed        = int64(1)
)

// TexNebulaOptions configures procedural space skybox, starfield, and cosmic nebula synthesis.
type TexNebulaOptions struct {
	Width          int
	Height         int
	Preset         string
	StarDensity    float64
	NebulaStrength float64
	Equirect       bool
	Seed           int64
}

// DefaultTexNebulaOptions returns TexNebulaOptions populated with defaults
// (512x256 2:1 equirectangular Carina skybox).
func DefaultTexNebulaOptions() TexNebulaOptions {
	return TexNebulaOptions{
		Width:          DefaultTexNebulaWidth,
		Height:         DefaultTexNebulaHeight,
		Preset:         DefaultTexNebulaPreset,
		StarDensity:    DefaultTexNebulaStarDensity,
		NebulaStrength: DefaultTexNebulaStrength,
		Equirect:       DefaultTexNebulaEquirect,
		Seed:           DefaultTexNebulaSeed,
	}
}

// TexNebulaReport summarizes a synthesized space skybox and cosmic nebula image.
type TexNebulaReport struct {
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Preset    string  `json:"preset"`
	Equirect  bool    `json:"equirect"`
	StarCount int     `json:"starCount"`
	Seed      int64   `json:"seed"`
	MeanLuma  float64 `json:"meanLuma"`
	PeakLuma  float64 `json:"peakLuma"`
}

// ListTexNebulaPresets returns all supported preset names in canonical order.
func ListTexNebulaPresets() []string {
	return []string{
		TexNebulaPresetCarina,
		TexNebulaPresetOrion,
		TexNebulaPresetVoid,
		TexNebulaPresetInferno,
		TexNebulaPresetEmerald,
	}
}

// ParseTexNebulaPreset validates and normalizes a texnebula preset name.
func ParseTexNebulaPreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return DefaultTexNebulaPreset, nil
	}
	switch p {
	case TexNebulaPresetCarina,
		TexNebulaPresetOrion,
		TexNebulaPresetVoid,
		TexNebulaPresetInferno,
		TexNebulaPresetEmerald:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex nebula preset %q (want %s)", raw, strings.Join(ListTexNebulaPresets(), ", "))
	}
}

type tnblNebRGB struct {
	r, g, b float64
}

type tnblNebPalette struct {
	spaceBase    tnblNebRGB
	primary      tnblNebRGB
	secondary    tnblNebRGB
	ridge        tnblNebRGB
	dustStrength float64
	nebulaGain   float64
	starMult     float64
	coolBias     float64
}

type tnblNebParams struct {
	width          int
	height         int
	preset         string
	starDensity    float64
	nebulaStrength float64
	equirect       bool
	seed           int64
	pal            tnblNebPalette
}

type tnblNebRNG struct {
	state uint64
}

func tnblNebNewRNG(seed int64) *tnblNebRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &tnblNebRNG{state: s}
}

func (r *tnblNebRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tnblNebRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / float64(uint64(1)<<53))
}

func tnblNebResolve(opts TexNebulaOptions) (tnblNebParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexNebulaWidth
	}
	if w < MinTexNebulaDim || w > MaxTexNebulaDim {
		return tnblNebParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexNebulaDim, MaxTexNebulaDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexNebulaHeight
	}
	if h < MinTexNebulaDim || h > MaxTexNebulaDim {
		return tnblNebParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexNebulaDim, MaxTexNebulaDim, h)
	}

	preset, err := ParseTexNebulaPreset(opts.Preset)
	if err != nil {
		return tnblNebParams{}, fmt.Errorf("media: %w", err)
	}

	if math.IsNaN(opts.StarDensity) || math.IsInf(opts.StarDensity, 0) ||
		opts.StarDensity < MinTexNebulaStarDensity || opts.StarDensity > MaxTexNebulaStarDensity {
		return tnblNebParams{}, fmt.Errorf("media: star-density must be between %g and %g, got %v",
			MinTexNebulaStarDensity, MaxTexNebulaStarDensity, opts.StarDensity)
	}

	if math.IsNaN(opts.NebulaStrength) || math.IsInf(opts.NebulaStrength, 0) ||
		opts.NebulaStrength < MinTexNebulaStrength || opts.NebulaStrength > MaxTexNebulaStrength {
		return tnblNebParams{}, fmt.Errorf("media: nebula-strength must be between %g and %g, got %v",
			MinTexNebulaStrength, MaxTexNebulaStrength, opts.NebulaStrength)
	}

	return tnblNebParams{
		width:          w,
		height:         h,
		preset:         preset,
		starDensity:    opts.StarDensity,
		nebulaStrength: opts.NebulaStrength,
		equirect:       opts.Equirect,
		seed:           opts.Seed,
		pal:            tnblNebPresetPalette(preset),
	}, nil
}

func tnblNebPresetPalette(preset string) tnblNebPalette {
	switch preset {
	case TexNebulaPresetOrion:
		return tnblNebPalette{
			spaceBase:    tnblNebRGB{0.010, 0.009, 0.032},
			primary:      tnblNebRGB{0.42, 0.18, 0.88},
			secondary:    tnblNebRGB{0.08, 0.84, 0.78},
			ridge:        tnblNebRGB{0.76, 0.88, 1.00},
			dustStrength: 0.68,
			nebulaGain:   1.05,
			starMult:     1.25,
			coolBias:     0.65,
		}
	case TexNebulaPresetVoid:
		return tnblNebPalette{
			spaceBase:    tnblNebRGB{0.005, 0.007, 0.018},
			primary:      tnblNebRGB{0.14, 0.28, 0.56},
			secondary:    tnblNebRGB{0.08, 0.18, 0.36},
			ridge:        tnblNebRGB{0.26, 0.42, 0.68},
			dustStrength: 0.35,
			nebulaGain:   0.28,
			starMult:     1.05,
			coolBias:     0.45,
		}
	case TexNebulaPresetInferno:
		return tnblNebPalette{
			spaceBase:    tnblNebRGB{0.022, 0.007, 0.009},
			primary:      tnblNebRGB{0.92, 0.13, 0.10},
			secondary:    tnblNebRGB{1.00, 0.52, 0.09},
			ridge:        tnblNebRGB{1.00, 0.84, 0.34},
			dustStrength: 0.82,
			nebulaGain:   1.10,
			starMult:     0.95,
			coolBias:     0.25,
		}
	case TexNebulaPresetEmerald:
		return tnblNebPalette{
			spaceBase:    tnblNebRGB{0.005, 0.018, 0.020},
			primary:      tnblNebRGB{0.09, 0.86, 0.42},
			secondary:    tnblNebRGB{0.07, 0.78, 0.84},
			ridge:        tnblNebRGB{0.58, 1.00, 0.66},
			dustStrength: 0.64,
			nebulaGain:   1.00,
			starMult:     1.00,
			coolBias:     0.50,
		}
	default: // TexNebulaPresetCarina
		return tnblNebPalette{
			spaceBase:    tnblNebRGB{0.009, 0.013, 0.036},
			primary:      tnblNebRGB{0.88, 0.15, 0.56},
			secondary:    tnblNebRGB{0.10, 0.72, 0.94},
			ridge:        tnblNebRGB{0.98, 0.72, 0.22},
			dustStrength: 0.78,
			nebulaGain:   1.00,
			starMult:     1.00,
			coolBias:     0.40,
		}
	}
}

// TexNebula synthesizes a deterministic opaque space skybox and cosmic nebula image.
// When opts.Equirect is true, nebula clouds are evaluated on the 3D unit sphere for
// zero polar pinching and seamless horizontal wrapping; when false, both nebula and
// starfield use strictly periodic 2D tiling.
func TexNebula(opts TexNebulaOptions) (*image.NRGBA, TexNebulaReport, error) {
	p, err := tnblNebResolve(opts)
	if err != nil {
		return nil, TexNebulaReport{}, err
	}

	w, h := p.width, p.height
	pixelCount := w * h
	hdr := make([]float64, pixelCount*3)
	dustBuf := make([]float64, pixelCount)

	seedBase := uint64(p.seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	sWarpX := seedBase ^ 0x1a2b3c4d5e6f7081
	sWarpY := seedBase ^ 0x2b3c4d5e6f708192
	sWarpZ := seedBase ^ 0x3c4d5e6f708192a3
	sCloudA := seedBase ^ 0x4d5e6f708192a3b4
	sCloudB := seedBase ^ 0x5e6f708192a3b4c5
	sRidge := seedBase ^ 0x6f708192a3b4c5d6
	sDust := seedBase ^ 0x708192a3b4c5d6e7

	// Deterministic tilted galactic band normal for equirectangular skybox composition.
	planeRNG := tnblNebNewRNG(p.seed ^ 0x243f6a8885a308d3)
	planeAngle := (planeRNG.Float64()*0.7 - 0.35) * math.Pi
	planeTilt := (planeRNG.Float64()*0.5 - 0.25) * math.Pi
	nx := math.Sin(planeTilt) * math.Cos(planeAngle)
	ny := math.Cos(planeTilt)
	nz := math.Sin(planeTilt) * math.Sin(planeAngle)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	nebScale := p.nebulaStrength * p.pal.nebulaGain

	for y := range h {
		v := (float64(y) + 0.5) * invH
		var sinTheta, cosTheta float64
		if p.equirect {
			theta := v * math.Pi
			sinTheta = math.Sin(theta)
			cosTheta = math.Cos(theta)
		}
		rowBase := y * w

		for x := range w {
			u := (float64(x) + 0.5) * invW
			r := p.pal.spaceBase.r
			g := p.pal.spaceBase.g
			b := p.pal.spaceBase.b
			dust := 0.0

			if nebScale > 0 {
				var cA, cB, ridge, dustRaw, band float64
				if p.equirect {
					phi := u * 2.0 * math.Pi
					dx := sinTheta * math.Cos(phi)
					dy := cosTheta
					dz := sinTheta * math.Sin(phi)

					// Soft galactic band concentration modulated by low-frequency 3D turbulence.
					planeDist := dx*nx + dy*ny + dz*nz
					bandMod := tnblNebFBM3D(dx*1.4, dy*1.4, dz*1.4, 3, sCloudA^0xaa55)
					band = 0.28 + 0.72*math.Exp(-2.6*planeDist*planeDist)*(0.55+0.9*bandMod)

					// Domain warp on the 3D unit sphere.
					wx := tnblNebFBM3D(dx*2.2+1.3, dy*2.2-0.7, dz*2.2+0.5, 3, sWarpX) - 0.5
					wy := tnblNebFBM3D(dx*2.2-0.9, dy*2.2+1.1, dz*2.2-0.4, 3, sWarpY) - 0.5
					wz := tnblNebFBM3D(dx*2.2+0.4, dy*2.2+0.8, dz*2.2-1.2, 3, sWarpZ) - 0.5

					qx := dx*2.6 + wx*1.45
					qy := dy*2.6 + wy*1.45
					qz := dz*2.6 + wz*1.45

					cA = tnblNebFBM3D(qx, qy, qz, 5, sCloudA)
					cB = tnblNebFBM3D(qx*1.35+2.1, qy*1.35-1.7, qz*1.35+0.9, 4, sCloudB)
					ridge = tnblNebRidged3D(qx*1.75-0.6, qy*1.75+1.4, qz*1.75-0.8, 4, sRidge)
					dustRaw = tnblNebRidged3D(qx*1.5+3.2, qy*1.5-2.4, qz*1.5+1.8, 4, sDust)
				} else {
					// Strictly periodic 2D domain-warped FBM.
					band = 0.72 + 0.28*math.Sin((v+0.15*math.Sin(u*2.0*math.Pi))*2.0*math.Pi)

					wx := tnblNebFBM2D(u, v, 3, 3, sWarpX) - 0.5
					wy := tnblNebFBM2D(u+0.37, v+0.61, 3, 3, sWarpY) - 0.5

					wu := u + wx*0.24
					wv := v + wy*0.24

					cA = tnblNebFBM2D(wu, wv, 4, 5, sCloudA)
					cB = tnblNebFBM2D(wu+0.19, wv+0.43, 5, 4, sCloudB)
					ridge = tnblNebRidged2D(wu+0.53, wv+0.11, 6, 4, sRidge)
					dustRaw = tnblNebRidged2D(wu+0.29, wv+0.77, 5, 4, sDust)
				}

				cloudPrimary := tnblNebSmoothstep(0.32, 0.84, cA) * band
				cloudSecondary := tnblNebSmoothstep(0.38, 0.86, cB) * (0.45 + 0.55*band)
				wispRidge := math.Pow(tnblNebClamp01(ridge), 2.4) * tnblNebSmoothstep(0.26, 0.72, cA) * band
				dust = tnblNebSmoothstep(0.56, 0.90, dustRaw) * p.pal.dustStrength * (0.35 + 0.65*cloudPrimary)

				nebR := (p.pal.primary.r*cloudPrimary*0.95 + p.pal.secondary.r*cloudSecondary*0.85 + p.pal.ridge.r*wispRidge*0.75) * nebScale
				nebG := (p.pal.primary.g*cloudPrimary*0.95 + p.pal.secondary.g*cloudSecondary*0.85 + p.pal.ridge.g*wispRidge*0.75) * nebScale
				nebB := (p.pal.primary.b*cloudPrimary*0.95 + p.pal.secondary.b*cloudSecondary*0.85 + p.pal.ridge.b*wispRidge*0.75) * nebScale

				// Dark cosmic dust lanes absorb emission behind them while leaving faint warm rim scattering.
				atten := 1.0 - dust
				r = r*(1.0-dust*0.45) + nebR*atten
				g = g*(1.0-dust*0.45) + nebG*atten
				b = b*(1.0-dust*0.45) + nebB*atten
			}

			idx := rowBase + x
			dustBuf[idx] = dust
			off := idx * 3
			hdr[off] = r
			hdr[off+1] = g
			hdr[off+2] = b
		}
	}

	starCount := 0
	if p.starDensity > 0 {
		starCount = tnblNebRenderStars(hdr, dustBuf, p)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	lumaSum := 0.0
	peakLuma := 0.0

	for y := range h {
		rowOff := y * img.Stride
		rowBase := y * w
		for x := range w {
			off := (rowBase + x) * 3
			sr := tnblNebToneEncode(hdr[off])
			sg := tnblNebToneEncode(hdr[off+1])
			sb := tnblNebToneEncode(hdr[off+2])

			r8 := tnblNebFloatToU8(sr)
			g8 := tnblNebFloatToU8(sg)
			b8 := tnblNebFloatToU8(sb)

			po := rowOff + x*4
			img.Pix[po] = r8
			img.Pix[po+1] = g8
			img.Pix[po+2] = b8
			img.Pix[po+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	report := TexNebulaReport{
		Width:     w,
		Height:    h,
		Preset:    p.preset,
		Equirect:  p.equirect,
		StarCount: starCount,
		Seed:      p.seed,
		MeanLuma:  tnblNebRound6(lumaSum / float64(pixelCount)),
		PeakLuma:  tnblNebRound6(peakLuma),
	}
	return img, report, nil
}

// TexNebulaFile synthesizes a space skybox and cosmic nebula texture and writes it as PNG.
func TexNebulaFile(outPath string, opts TexNebulaOptions) (TexNebulaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexNebulaReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexNebula(opts)
	if err != nil {
		return TexNebulaReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexNebulaReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexNebulaReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tnblNebRenderStars(hdr []float64, dustBuf []float64, p tnblNebParams) int {
	w, h := p.width, p.height
	area := float64(w * h)
	target := int(math.Round(area * 0.0055 * p.starDensity * p.pal.starMult))
	if target < 1 {
		target = 1
	}
	// Cap total stars so extreme sizes + high density remain fast and crisp.
	maxStars := w * h / 4
	if target > maxStars {
		target = maxStars
	}

	rng := tnblNebNewRNG(p.seed ^ 0x6a09e667f3bcc908)
	minDim := float64(min(w, h))

	for i := range target {
		var cx, cy float64
		sinTheta := 1.0
		if p.equirect {
			// Uniform sampling on unit sphere prevents star bunching at the poles.
			cosT := 2.0*rng.Float64() - 1.0
			theta := math.Acos(tnblNebClamp(cosT, -1.0, 1.0))
			phi := rng.Float64() * 2.0 * math.Pi
			sinTheta = math.Sin(theta)
			cx = (phi / (2.0 * math.Pi)) * float64(w)
			cy = (theta / math.Pi) * float64(h)
		} else {
			cx = rng.Float64() * float64(w)
			cy = rng.Float64() * float64(h)
		}

		col := tnblNebStarColor(rng.Float64(), p.pal.coolBias)
		tier := rng.Float64()
		// Guarantee at least one hero star for medium-to-large starfields.
		isHero := (tier > 0.975 && minDim >= 48) || (i == 0 && target >= 24 && minDim >= 48)
		isBright := !isHero && tier > 0.84

		// Dust attenuation dims faint background stars behind dense dust lanes.
		ix := tnblNebMod(int(math.Floor(cx)), w)
		iy := tnblNebClampInt(int(math.Floor(cy)), 0, h-1)
		dust := dustBuf[iy*w+ix]

		if isHero {
			brightness := 1.8 + rng.Float64()*1.6
			coreR := 1.15 + rng.Float64()*0.45
			haloR := math.Min(minDim*0.045, 5.0+rng.Float64()*5.0)
			spikeLen := math.Min(minDim*0.09, 9.0+rng.Float64()*10.0)
			if p.equirect && sinTheta < 0.28 {
				// Avoid wide horizontal streaks right on the equirectangular poles.
				spikeLen = 0
				haloR *= 0.65
			}
			tnblNebSplatStar(hdr, w, h, cx, cy, coreR, haloR, spikeLen, brightness, col, p.equirect)
		} else if isBright {
			atten := 1.0 - dust*0.35
			brightness := (0.75 + rng.Float64()*0.95) * atten
			coreR := 0.85 + rng.Float64()*0.35
			haloR := math.Min(minDim*0.025, 2.5+rng.Float64()*2.5)
			tnblNebSplatStar(hdr, w, h, cx, cy, coreR, haloR, 0, brightness, col, p.equirect)
		} else {
			atten := 1.0 - dust*0.65
			mag := rng.Float64()
			brightness := (0.14 + 0.62*mag*mag) * atten
			coreR := 0.55 + rng.Float64()*0.35
			tnblNebSplatStar(hdr, w, h, cx, cy, coreR, 0, 0, brightness, col, p.equirect)
		}
	}
	return target
}

// tnblNebStarColor returns a blackbody-inspired RGB tint spanning O/B blue-white,
// A/F white, G yellow, and K/M orange-red stars.
func tnblNebStarColor(u, coolBias float64) tnblNebRGB {
	// Shift distribution slightly cooler for presets like Orion.
	t := u * (1.0 - 0.35*coolBias)
	switch {
	case t < 0.22: // O/B blue-white
		return tnblNebRGB{0.68, 0.83, 1.00}
	case t < 0.52: // A/F white-blue
		return tnblNebRGB{0.94, 0.96, 1.00}
	case t < 0.78: // G yellow-white
		return tnblNebRGB{1.00, 0.93, 0.76}
	case t < 0.92: // K orange
		return tnblNebRGB{1.00, 0.74, 0.46}
	default: // M red-orange
		return tnblNebRGB{1.00, 0.54, 0.36}
	}
}

func tnblNebSplatStar(hdr []float64, w, h int, cx, cy, coreR, haloR, spikeLen, brightness float64, col tnblNebRGB, equirect bool) {
	extent := math.Ceil(math.Max(coreR*3.0, math.Max(haloR*2.5, spikeLen)))
	rad := int(extent)
	if rad < 1 {
		rad = 1
	}

	cxInt := int(math.Floor(cx))
	cyInt := int(math.Floor(cy))
	invCore2 := 1.0 / (2.0 * coreR * coreR)
	invHalo := 0.0
	if haloR > 0 {
		invHalo = 1.0 / haloR
	}

	for dy := -rad; dy <= rad; dy++ {
		py := cyInt + dy
		if equirect {
			if py < 0 || py >= h {
				continue
			}
		} else {
			py = tnblNebMod(py, h)
		}
		fy := float64(cyInt+dy) + 0.5 - cy
		fy2 := fy * fy
		rowBase := py * w

		for dx := -rad; dx <= rad; dx++ {
			px := tnblNebMod(cxInt+dx, w)
			fx := float64(cxInt+dx) + 0.5 - cx
			d2 := fx*fx + fy2
			d := math.Sqrt(d2)

			core := math.Exp(-d2 * invCore2)
			halo := 0.0
			if haloR > 0 {
				halo = 0.28 * math.Exp(-d*invHalo)
			}
			spike := 0.0
			if spikeLen > 0 && d < spikeLen {
				ax := math.Abs(fx)
				ay := math.Abs(fy)
				// 4-point horizontal/vertical diffraction spikes.
				sH := math.Exp(-ay*2.2) * math.Exp(-ax/(spikeLen*0.36))
				sV := math.Exp(-ax*2.2) * math.Exp(-ay/(spikeLen*0.36))
				spike = 0.48 * (sH + sV) * (1.0 - d/spikeLen)
			}

			total := (core + halo + spike) * brightness
			if total < 1e-4 {
				continue
			}

			// White-hot core blends into colored halo and spikes.
			whiteMix := core * 0.65
			sr := (col.r*(1.0-whiteMix) + whiteMix) * total
			sg := (col.g*(1.0-whiteMix) + whiteMix) * total
			sb := (col.b*(1.0-whiteMix) + whiteMix) * total

			off := (rowBase + px) * 3
			hdr[off] += sr
			hdr[off+1] += sg
			hdr[off+2] += sb
		}
	}
}

func tnblNebFBM3D(x, y, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for oct := range octaves {
		sum += amp * tnblNebValue3D(x*freq, y*freq, z*freq, seed+uint64(oct)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	return sum / norm
}

func tnblNebRidged3D(x, y, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for oct := range octaves {
		n := tnblNebValue3D(x*freq, y*freq, z*freq, seed+uint64(oct)*0x85ebca6b)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	return sum / norm
}

func tnblNebValue3D(x, y, z float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	iz := int(math.Floor(z))
	fx := tnblNebFade(x - float64(ix))
	fy := tnblNebFade(y - float64(iy))
	fz := tnblNebFade(z - float64(iz))

	c000 := tnblNebHash3(ix, iy, iz, seed)
	c100 := tnblNebHash3(ix+1, iy, iz, seed)
	c010 := tnblNebHash3(ix, iy+1, iz, seed)
	c110 := tnblNebHash3(ix+1, iy+1, iz, seed)
	c001 := tnblNebHash3(ix, iy, iz+1, seed)
	c101 := tnblNebHash3(ix+1, iy, iz+1, seed)
	c011 := tnblNebHash3(ix, iy+1, iz+1, seed)
	c111 := tnblNebHash3(ix+1, iy+1, iz+1, seed)

	x00 := c000 + (c100-c000)*fx
	x10 := c010 + (c110-c010)*fx
	x01 := c001 + (c101-c001)*fx
	x11 := c011 + (c111-c011)*fx

	y0 := x00 + (x10-x00)*fy
	y1 := x01 + (x11-x01)*fy
	return y0 + (y1-y0)*fz
}

func tnblNebFBM2D(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for oct := range octaves {
		sum += amp * tnblNebPeriodic2D(u, v, period, seed+uint64(oct)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	return sum / norm
}

func tnblNebRidged2D(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for oct := range octaves {
		n := tnblNebPeriodic2D(u, v, period, seed+uint64(oct)*0x85ebca6b)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		norm += amp
		amp *= 0.5
		period *= 2
	}
	return sum / norm
}

func tnblNebPeriodic2D(u, v float64, period int, seed uint64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := tnblNebFade(fx - float64(ix))
	ty := tnblNebFade(fy - float64(iy))

	x0 := tnblNebMod(ix, period)
	x1 := (x0 + 1) % period
	y0 := tnblNebMod(iy, period)
	y1 := (y0 + 1) % period

	c00 := tnblNebHash3(x0, y0, period, seed)
	c10 := tnblNebHash3(x1, y0, period, seed)
	c01 := tnblNebHash3(x0, y1, period, seed)
	c11 := tnblNebHash3(x1, y1, period, seed)

	a := c00 + (c10-c00)*tx
	b := c01 + (c11-c01)*tx
	return a + (b-a)*ty
}

func tnblNebHash3(x, y, z int, seed uint64) float64 {
	h := seed ^ uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(z)*0x165667b19e3779f9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tnblNebFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tnblNebSmoothstep(edge0, edge1, x float64) float64 {
	t := tnblNebClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tnblNebToneEncode(linear float64) float64 {
	if linear <= 0 {
		return 0
	}
	// Soft shoulder tone map preserves glowing nebula midtones and bright white star cores.
	mapped := linear / (1.0 + 0.65*linear)
	mapped = tnblNebClamp01(mapped)
	if mapped <= 0.0031308 {
		return 12.92 * mapped
	}
	return 1.055*math.Pow(mapped, 1.0/2.4) - 0.055
}

func tnblNebFloatToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func tnblNebClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tnblNebClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tnblNebClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tnblNebMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tnblNebRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
