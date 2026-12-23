package mediatexfoam

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexFireMode names a procedural fire or plasma VFX sprite mode.
type TexFireMode string

const (
	TexFireModeFlame    TexFireMode = "flame"
	TexFireModeFireball TexFireMode = "fireball"
	TexFireModeThruster TexFireMode = "thruster"
	TexFireModeWisp     TexFireMode = "wisp"
)

// TexFirePalette names a temperature-to-color ramp for fire and plasma sprites.
type TexFirePalette string

const (
	TexFirePaletteFire   TexFirePalette = "fire"
	TexFirePalettePlasma TexFirePalette = "plasma"
	TexFirePaletteFel    TexFirePalette = "fel"
	TexFirePaletteSoul   TexFirePalette = "soul"
)

const (
	DefaultTexFireWidth      = 256
	DefaultTexFireHeight     = 256
	MinTexFireDim            = 32
	MaxTexFireDim            = 4096
	DefaultTexFireMode       = TexFireModeFlame
	DefaultTexFirePalette    = TexFirePaletteFire
	DefaultTexFireIntensity  = 1.0
	MinTexFireIntensity      = 0.2
	MaxTexFireIntensity      = 3.0
	DefaultTexFireTurbulence = 0.6
	MinTexFireTurbulence     = 0.0
	MaxTexFireTurbulence     = 2.0
	DefaultTexFirePhase      = 0.0
	DefaultTexFireAlpha      = true
	DefaultTexFireSeed       = int64(1)
)

// ListTexFireModes returns all supported fire VFX sprite mode names in canonical order.
func ListTexFireModes() []string {
	return []string{
		string(TexFireModeFlame),
		string(TexFireModeFireball),
		string(TexFireModeThruster),
		string(TexFireModeWisp),
	}
}

// ParseTexFireMode validates and normalizes a fire VFX sprite mode name.
func ParseTexFireMode(raw string) (TexFireMode, error) {
	m := TexFireMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFireModeFlame,
		TexFireModeFireball,
		TexFireModeThruster,
		TexFireModeWisp:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex fire mode %q (want %s)", raw, strings.Join(ListTexFireModes(), ", "))
	}
}

// ListTexFirePalettes returns all supported fire VFX color palette names in canonical order.
func ListTexFirePalettes() []string {
	return []string{
		string(TexFirePaletteFire),
		string(TexFirePalettePlasma),
		string(TexFirePaletteFel),
		string(TexFirePaletteSoul),
	}
}

// ParseTexFirePalette validates and normalizes a fire VFX color palette name.
func ParseTexFirePalette(raw string) (TexFirePalette, error) {
	p := TexFirePalette(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexFirePaletteFire,
		TexFirePalettePlasma,
		TexFirePaletteFel,
		TexFirePaletteSoul:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex fire palette %q (want %s)", raw, strings.Join(ListTexFirePalettes(), ", "))
	}
}

// TexFireOptions configures GenerateTexFire and GenerateTexFireFile.
type TexFireOptions struct {
	Width      int
	Height     int
	Mode       TexFireMode
	Palette    TexFirePalette
	Intensity  float64
	Turbulence float64
	Phase      float64
	Alpha      bool
	Seed       int64
}

// DefaultTexFireOptions returns TexFireOptions populated with defaults.
func DefaultTexFireOptions() TexFireOptions {
	return TexFireOptions{
		Width:      DefaultTexFireWidth,
		Height:     DefaultTexFireHeight,
		Mode:       DefaultTexFireMode,
		Palette:    DefaultTexFirePalette,
		Intensity:  DefaultTexFireIntensity,
		Turbulence: DefaultTexFireTurbulence,
		Phase:      DefaultTexFirePhase,
		Alpha:      DefaultTexFireAlpha,
		Seed:       DefaultTexFireSeed,
	}
}

// TexFireReport summarizes a generated procedural fire VFX sprite texture.
type TexFireReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Palette        string  `json:"palette"`
	Phase          float64 `json:"phase"`
	Alpha          bool    `json:"alpha"`
	MeanIntensity  float64 `json:"meanIntensity"`
	PeakIntensity  float64 `json:"peakIntensity"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
}

type tfirColorStop struct {
	t   float64
	lin [3]float64
}

// GenerateTexFire synthesizes a deterministic, zero-border-clipping procedural fire or plasma VFX sprite.
func GenerateTexFire(opts TexFireOptions) (*image.NRGBA, TexFireReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexFireMode
	}
	mode, err := ParseTexFireMode(string(mode))
	if err != nil {
		return nil, TexFireReport{}, fmt.Errorf("media: %w", err)
	}

	palette := opts.Palette
	if strings.TrimSpace(string(palette)) == "" {
		palette = DefaultTexFirePalette
	}
	palette, err = ParseTexFirePalette(string(palette))
	if err != nil {
		return nil, TexFireReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexFireWidth
	}
	if w < MinTexFireDim || w > MaxTexFireDim {
		return nil, TexFireReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFireDim, MaxTexFireDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexFireHeight
	}
	if h < MinTexFireDim || h > MaxTexFireDim {
		return nil, TexFireReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFireDim, MaxTexFireDim, h)
	}

	intensity := opts.Intensity
	if intensity == 0 {
		intensity = DefaultTexFireIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < MinTexFireIntensity || intensity > MaxTexFireIntensity {
		return nil, TexFireReport{}, fmt.Errorf("media: intensity must be between %g and %g, got %v", MinTexFireIntensity, MaxTexFireIntensity, intensity)
	}

	turb := opts.Turbulence
	if math.IsNaN(turb) || math.IsInf(turb, 0) || turb < MinTexFireTurbulence || turb > MaxTexFireTurbulence {
		return nil, TexFireReport{}, fmt.Errorf("media: turbulence must be between %g and %g, got %v", MinTexFireTurbulence, MaxTexFireTurbulence, turb)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return nil, TexFireReport{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := tfirWrapPhase(opts.Phase)

	resolved := TexFireOptions{
		Width:      w,
		Height:     h,
		Mode:       mode,
		Palette:    palette,
		Intensity:  intensity,
		Turbulence: turb,
		Phase:      phase,
		Alpha:      opts.Alpha,
		Seed:       opts.Seed,
	}

	stops := tfirPaletteStops(palette)

	// Border cutoff thresholds are strictly inside the 1-pixel image perimeter on both axes,
	// guaranteeing zero border clipping on all aspect ratios and intensities.
	xMax := 1.0 - 1.0/float64(w) - 1e-6
	yMax := 1.0 - 1.0/float64(h) - 1e-6
	minDim := w
	if h < minDim {
		minDim = h
	}
	rMax := 1.0 - 1.0/float64(minDim) - 1e-6

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	sumIntensity := 0.0
	peakIntensity := 0.0
	borderMaxAlpha := 0.0

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		rowOff := y * img.Stride
		isYBorder := y == 0 || y == h-1
		maskY := tfirSmoothstep(yMax, yMax*0.78, math.Abs(py))

		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0
			maskX := tfirSmoothstep(xMax, xMax*0.78, math.Abs(px))
			borderMask := maskX * maskY

			density, temp := tfirEvalMode(resolved, px, py, rMax)
			density = tfirClamp01(density * borderMask)
			temp = tfirClamp01(temp * (0.25 + 0.75*borderMask))

			sumIntensity += density
			if density > peakIntensity {
				peakIntensity = density
			}

			linRGB := tfirSamplePalette(stops, temp)

			var r8, g8, b8, a8 uint8
			if resolved.Alpha {
				a8 = tfirQuantizeU8(density)
				if a8 == 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					r8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[0]))
					g8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[1]))
					b8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[2]))
				}
			} else {
				// Additive emissive RGB over opaque black in linear space.
				r8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[0] * density))
				g8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[1] * density))
				b8 = tfirQuantizeU8(tfirLinearToSRGB(linRGB[2] * density))
				a8 = 255
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				ba := float64(a8) / 255.0
				if ba > borderMaxAlpha {
					borderMaxAlpha = ba
				}
			}
		}
	}

	report := TexFireReport{
		Width:          w,
		Height:         h,
		Mode:           string(mode),
		Palette:        string(palette),
		Phase:          phase,
		Alpha:          resolved.Alpha,
		MeanIntensity:  sumIntensity / float64(w*h),
		PeakIntensity:  peakIntensity,
		BorderMaxAlpha: borderMaxAlpha,
	}
	return img, report, nil
}

// GenerateTexFireFile generates a procedural fire VFX sprite texture and writes it atomically as PNG.
func GenerateTexFireFile(outPath string, opts TexFireOptions) (TexFireReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFireReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexFire(opts)
	if err != nil {
		return TexFireReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFireReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFireReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tfirEvalMode evaluates sprite density (alpha/intensity) and normalized temperature in [0, 1].
func tfirEvalMode(opts TexFireOptions, px, py, rMax float64) (density, temp float64) {
	switch opts.Mode {
	case TexFireModeFireball:
		return tfirEvalFireball(opts, px, py, rMax)
	case TexFireModeThruster:
		return tfirEvalThruster(opts, px, py)
	case TexFireModeWisp:
		return tfirEvalWisp(opts, px, py)
	default:
		return tfirEvalFlame(opts, px, py)
	}
}

// tfirEvalFlame synthesizes a rising teardrop torch/campfire flame tongue with domain-warped licks.
func tfirEvalFlame(opts TexFireOptions, px, py float64) (density, temp float64) {
	// v runs from 0 at bottom (py = +1) to 1 at top (py = -1).
	v := (1.0 - py) * 0.5
	turb := opts.Turbulence
	phase := opts.Phase
	seed := opts.Seed

	// Upward-scrolling periodic domain warp; stronger near the rising tips, calmer at the base.
	warpGrow := 0.14 + 0.86*math.Pow(tfirClamp01(v), 0.9)
	wx := (tfirPeriodicFBM2D(px*2.4+3.1, py*2.4+phase*4.0, 4, 3, seed+101) - 0.5) * 0.56 * turb * warpGrow
	wy := (tfirPeriodicFBM2D(px*2.4-5.7, py*2.4+phase*4.0, 4, 3, seed+211) - 0.5) * 0.34 * turb * warpGrow

	// Subtle harmonic sway along height so the tongue curves organically.
	sway := 0.055 * turb * math.Sin(v*math.Pi*2.2-phase*2.0*math.Pi) * warpGrow
	qx := px + wx + sway
	qv := v + wy*0.35

	// Teardrop half-width profile: rounded base near v=0.24, tapering smoothly to a pointed tip near v=0.88.
	vClamped := tfirClamp01((qv - 0.07) / 0.83)
	halfWidth := 0.44 * math.Sin(math.Pow(vClamped, 0.58)*math.Pi)
	if halfWidth < 1e-4 {
		return 0, 0
	}

	// Horizontal normalized distance from the warped flame spine.
	nx := math.Abs(qx) / halfWidth
	baseProfile := tfirClamp01(1.0 - nx*nx)
	baseProfile *= tfirSmoothstep(0.04, 0.16, qv) * tfirSmoothstep(0.95, 0.72, qv)

	// Fine upward turbulent licks carving out wispy outer tongues.
	licks := tfirPeriodicFBM2D(qx*4.2+1.7, py*3.6+phase*6.0, 6, 4, seed+409)
	lickMod := 1.0 - 0.48*turb*(1.0-licks)*(0.35+0.65*vClamped)

	raw := baseProfile * (0.72 + 0.55*licks*turb) * lickMod
	if turb == 0 {
		raw = baseProfile
	}

	// Incandescent core sits low-center inside the teardrop.
	coreX := qx / 0.24
	coreY := (qv - 0.27) / 0.22
	core := math.Exp(-(coreX*coreX + coreY*coreY))

	density = tfirClamp01(math.Pow(tfirClamp01(raw*1.28+core*0.35), 0.85) * opts.Intensity)
	temp = tfirClamp01((raw*0.78 + core*0.65 + (licks-0.5)*0.18*turb) * (0.65 + 0.35*opts.Intensity))
	return density, temp
}

// tfirEvalFireball synthesizes a radial turbulent explosion puff with a glowing hot core and billowy rim.
func tfirEvalFireball(opts TexFireOptions, px, py, rMax float64) (density, temp float64) {
	r := math.Hypot(px, py)
	turb := opts.Turbulence
	phase := opts.Phase
	seed := opts.Seed

	// Periodic 3D turbulence in Z so the puff churns seamlessly over phase in [0, 1).
	wx := (tfirPeriodicFBM3D(px*2.6+1.3, py*2.6-2.1, phase*4.0, 4, 3, seed+131) - 0.5) * 0.42 * turb
	wy := (tfirPeriodicFBM3D(px*2.6-3.7, py*2.6+4.3, phase*4.0, 4, 3, seed+257) - 0.5) * 0.42 * turb

	qx := px + wx
	qy := py + wy
	qr := math.Hypot(qx, qy)

	// Billowy cloud-like puffs pushing outward from center.
	billow := tfirPeriodicFBM3D(qx*3.8, qy*3.8, phase*4.0, 4, 4, seed+521)
	detail := tfirPeriodicFBM3D(qx*7.2+2.5, qy*7.2-1.9, phase*4.0, 4, 3, seed+733)

	radialEnv := tfirClamp01(1.0 - qr/(rMax*0.92))
	puff := radialEnv * (0.62 + 0.58*billow*math.Min(1.2, 0.4+turb) + 0.18*(detail-0.5)*turb)

	// Soft radial fade guarantees zero corner or edge clipping.
	radialBorder := tfirSmoothstep(rMax, rMax*0.74, r)
	puff *= radialBorder

	// Intense white-hot explosion core.
	core := math.Exp(-(r * r) / 0.11)
	midGlow := math.Exp(-(qr*qr)/0.28) * (0.7 + 0.3*billow)

	// Density stays fuller than temperature near the outer rim to create a smoky crimson-rimmed silhouette.
	density = tfirClamp01(tfirSmoothstep(0.06, 0.52, puff+core*0.35) * opts.Intensity)
	temp = tfirClamp01((core*0.95 + midGlow*0.58 + puff*0.35 + (billow-0.5)*0.22*turb) * (0.62 + 0.38*opts.Intensity))
	return density, temp
}

// tfirEvalThruster synthesizes a focused high-velocity rocket/afterburner plasma plume with shock diamonds.
func tfirEvalThruster(opts TexFireOptions, px, py float64) (density, temp float64) {
	// v runs from 0 at nozzle bottom (py = +1) to 1 at exhaust tip (py = -1).
	v := (1.0 - py) * 0.5
	turb := opts.Turbulence
	phase := opts.Phase
	seed := opts.Seed

	// Jet axial parameter s in [0, 1] from nozzle throat to plume tail.
	s := (v - 0.08) / 0.84
	if s <= 0 || s >= 1 {
		return 0, 0
	}

	// Fast upward-advecting exhaust shear turbulence along the jet boundary.
	shear := (tfirPeriodicFBM2D(px*5.2+1.1, py*4.8+phase*8.0, 8, 3, seed+173) - 0.5) * 0.16 * turb * (0.2 + 0.8*s)
	qx := px + shear

	// Focused supersonic column: widest at nozzle throat, narrowing to a sharp tail.
	colWidth := 0.28*(1.0-0.68*math.Pow(s, 0.72)) + 0.03
	axialFade := tfirSmoothstep(0.0, 0.07, s) * tfirSmoothstep(1.0, 0.18, s)
	jetBody := math.Exp(-math.Pow(qx/colWidth, 2.0)*1.35) * axialFade

	// Standing Mach shock diamonds along the central axis with subtle high-speed flicker.
	diamondFreq := 5.0
	diamondPhase := s*diamondFreq*2.0*math.Pi - 0.35*math.Sin(phase*2.0*math.Pi)
	// Pinch the jet width slightly at each compression node for authentic diamond geometry.
	diamondWave := math.Pow(0.5+0.5*math.Cos(diamondPhase), 2.6)
	diamondWidth := colWidth * (0.58 - 0.22*s)
	diamondAxial := tfirSmoothstep(0.02, 0.12, s) * tfirSmoothstep(0.88, 0.22, s)
	shockDiamond := diamondWave * math.Exp(-math.Pow(qx/(diamondWidth+1e-4), 2.0)*1.8) * diamondAxial

	// Bright nozzle throat ignition core.
	throat := math.Exp(-((qx*qx)/(0.045) + ((s-0.06)*(s-0.06))/(0.008)))

	// Outer ionized plasma halo.
	haloWidth := colWidth * 1.9
	halo := 0.32 * math.Exp(-math.Pow(qx/haloWidth, 2.0)) * axialFade

	exhaustNoise := tfirPeriodicFBM2D(qx*6.5-2.3, py*5.5+phase*8.0, 8, 3, seed+389)
	noiseMod := 1.0 + (exhaustNoise-0.5)*0.32*turb*(0.25+0.75*s)

	rawDensity := (jetBody*0.92 + shockDiamond*0.65 + throat*0.55 + halo) * noiseMod
	rawTemp := (throat*1.10 + shockDiamond*0.95 + jetBody*0.72 + halo*0.25) * (0.9 + 0.2*exhaustNoise*turb)

	density = tfirClamp01(rawDensity * opts.Intensity)
	temp = tfirClamp01(rawTemp * (0.65 + 0.35*opts.Intensity))
	return density, temp
}

// tfirEvalWisp synthesizes a stylized cel-shaded/anime flame spirit with sharp stepped temperature bands.
func tfirEvalWisp(opts TexFireOptions, px, py float64) (density, temp float64) {
	v := (1.0 - py) * 0.5
	turb := opts.Turbulence
	phase := opts.Phase
	seed := opts.Seed

	// Stylized S-curve sway and clean anime flame tongues.
	sway := 0.11 * math.Sin(v*math.Pi*2.1-phase*2.0*math.Pi) * math.Pow(tfirClamp01(v), 0.75)
	warp := (tfirPeriodicFBM2D(px*2.2+0.7, py*2.2+phase*4.0, 4, 2, seed+199) - 0.5) * 0.32 * turb * (0.2 + 0.8*v)
	qx := px + sway + warp

	// Main teardrop spirit body.
	vBody := tfirClamp01((v - 0.08) / 0.82)
	bodyW := 0.39 * math.Sin(math.Pow(vBody, 0.55)*math.Pi)
	var bodyField float64
	if bodyW > 1e-4 {
		nx := qx / bodyW
		bodyField = tfirClamp01(1.0-nx*nx) * tfirSmoothstep(0.05, 0.15, v) * tfirSmoothstep(0.94, 0.76, v)
	}

	// Two secondary stylized side licks peeling off the main body.
	lickL := tfirWispLick(px, v, -0.22, 0.24, 0.70, 0.14, phase, 0.0)
	lickR := tfirWispLick(px, v, 0.21, 0.30, 0.76, 0.13, phase, 0.5)

	combined := math.Max(bodyField, math.Max(lickL, lickR)*0.88)
	// Modulate subtly with periodic noise so turbulence controls silhouette liveliness.
	detail := tfirPeriodicFBM2D(qx*3.4-1.2, py*3.0+phase*4.0, 4, 2, seed+317)
	combined *= 1.0 + (detail-0.5)*0.30*turb

	// Crisp anti-aliased cel-shaded outer cutout.
	density = tfirSmoothstep(0.24, 0.31, combined*opts.Intensity)

	// Continuous underlying heat field before cel quantization.
	coreX := qx / 0.20
	coreY := (v - 0.28) / 0.20
	core := math.Exp(-(coreX*coreX + coreY*coreY))
	contTemp := tfirClamp01((combined*0.72 + core*0.62) * (0.65 + 0.35*opts.Intensity))

	// Quantize into 4 sharp cel-shaded temperature bands with thin anti-aliased transitions.
	band1 := tfirSmoothstep(0.22, 0.26, contTemp)
	band2 := tfirSmoothstep(0.48, 0.52, contTemp)
	band3 := tfirSmoothstep(0.74, 0.78, contTemp)
	temp = 0.18 + 0.24*band1 + 0.28*band2 + 0.30*band3

	return density, tfirClamp01(temp)
}

func tfirWispLick(px, v, xOffset, vStart, vEnd, width, phase, phaseOffset float64) float64 {
	if v <= vStart || v >= vEnd {
		return 0
	}
	u := (v - vStart) / (vEnd - vStart)
	// Curve outward then curl back inward toward the tip.
	cx := xOffset*(1.0-0.45*u) + 0.06*math.Sin((u+phase+phaseOffset)*2.0*math.Pi)*u
	w := width * math.Sin(math.Pow(u, 0.6)*math.Pi)
	if w < 1e-4 {
		return 0
	}
	nx := (px - cx) / w
	return tfirClamp01(1.0 - nx*nx)
}

// tfirPaletteStops returns the linear-RGB gradient stops for a fire palette.
func tfirPaletteStops(p TexFirePalette) []tfirColorStop {
	var hexes [5]string
	switch p {
	case TexFirePalettePlasma:
		hexes = [5]string{"#1E0845", "#6D28D9", "#2563EB", "#22D3EE", "#FFFFFF"}
	case TexFirePaletteFel:
		hexes = [5]string{"#041F14", "#047857", "#10B981", "#A3E635", "#FFFFFF"}
	case TexFirePaletteSoul:
		hexes = [5]string{"#1E0536", "#6B21A8", "#D946EF", "#DDD6FE", "#FFFFFF"}
	default: // TexFirePaletteFire
		hexes = [5]string{"#280402", "#B91C1C", "#F97316", "#FDE047", "#FFFFFF"}
	}
	ts := [5]float64{0.0, 0.25, 0.52, 0.78, 1.0}
	stops := make([]tfirColorStop, len(hexes))
	for i, hx := range hexes {
		rgb := tfirMustHexRGB(hx)
		stops[i] = tfirColorStop{
			t: ts[i],
			lin: [3]float64{
				tfirSRGBToLinear(rgb[0]),
				tfirSRGBToLinear(rgb[1]),
				tfirSRGBToLinear(rgb[2]),
			},
		}
	}
	return stops
}

func tfirSamplePalette(stops []tfirColorStop, t float64) [3]float64 {
	t = tfirClamp01(t)
	if t <= stops[0].t {
		return stops[0].lin
	}
	last := len(stops) - 1
	if t >= stops[last].t {
		return stops[last].lin
	}
	for i := range last {
		a := stops[i]
		b := stops[i+1]
		if t >= a.t && t <= b.t {
			f := (t - a.t) / (b.t - a.t)
			return [3]float64{
				a.lin[0] + (b.lin[0]-a.lin[0])*f,
				a.lin[1] + (b.lin[1]-a.lin[1])*f,
				a.lin[2] + (b.lin[2]-a.lin[2])*f,
			}
		}
	}
	return stops[last].lin
}

// tfirPeriodicFBM2D evaluates 2D fractal Brownian motion that is strictly periodic in y with period basePeriodY.
func tfirPeriodicFBM2D(x, y float64, basePeriodY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	for o := range octaves {
		scale := 1 << o
		freq := float64(scale)
		sum += amp * tfirPeriodicNoise2D(x*freq, y*freq, basePeriodY*scale, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tfirPeriodicNoise2D evaluates C2 quintic-interpolated 2D value noise periodic in y with integer period periodY.
func tfirPeriodicNoise2D(x, y float64, periodY int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	iy0 := tfirPosMod(iy, periodY)
	iy1 := tfirPosMod(iy+1, periodY)

	v00 := tfirHash3F(ix, iy0, 0, seed)
	v10 := tfirHash3F(ix+1, iy0, 0, seed)
	v01 := tfirHash3F(ix, iy1, 0, seed)
	v11 := tfirHash3F(ix+1, iy1, 0, seed)

	top := v00 + (v10-v00)*sx
	bot := v01 + (v11-v01)*sx
	return top + (bot-top)*sy
}

// tfirPeriodicFBM3D evaluates 3D fractal Brownian motion strictly periodic in z with period basePeriodZ.
func tfirPeriodicFBM3D(x, y, z float64, basePeriodZ, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	for o := range octaves {
		scale := 1 << o
		freq := float64(scale)
		sum += amp * tfirPeriodicNoise3D(x*freq, y*freq, z*freq, basePeriodZ*scale, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tfirPeriodicNoise3D evaluates C2 quintic-interpolated 3D value noise periodic in z with integer period periodZ.
func tfirPeriodicNoise3D(x, y, z float64, periodZ int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	iz := int(math.Floor(z))
	fx := x - float64(ix)
	fy := y - float64(iy)
	fz := z - float64(iz)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)
	sz := fz * fz * fz * (fz*(fz*6.0-15.0) + 10.0)

	iz0 := tfirPosMod(iz, periodZ)
	iz1 := tfirPosMod(iz+1, periodZ)

	c000 := tfirHash3F(ix, iy, iz0, seed)
	c100 := tfirHash3F(ix+1, iy, iz0, seed)
	c010 := tfirHash3F(ix, iy+1, iz0, seed)
	c110 := tfirHash3F(ix+1, iy+1, iz0, seed)

	c001 := tfirHash3F(ix, iy, iz1, seed)
	c101 := tfirHash3F(ix+1, iy, iz1, seed)
	c011 := tfirHash3F(ix, iy+1, iz1, seed)
	c111 := tfirHash3F(ix+1, iy+1, iz1, seed)

	x00 := c000 + (c100-c000)*sx
	x10 := c010 + (c110-c010)*sx
	x01 := c001 + (c101-c001)*sx
	x11 := c011 + (c111-c011)*sx

	y0 := x00 + (x10-x00)*sy
	y1 := x01 + (x11-x01)*sy
	return y0 + (y1-y0)*sz
}

func tfirPosMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tfirHash3F(x, y, z int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^
		uint64(seed)*0x9e3779b97f4a7c15 ^
		uint64(int64(x))*0xbf58476d1ce4e5b9 ^
		uint64(int64(y))*0x94d049bb133111eb ^
		uint64(int64(z))*0xd6e8feb86659fd93
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfirWrapPhase(p float64) float64 {
	w := math.Mod(p, 1.0)
	if w < 0 {
		w += 1.0
	}
	if w >= 1.0 || w == 0 {
		return 0.0
	}
	return w
}

func tfirMustHexRGB(hex string) [3]float64 {
	s := strings.TrimPrefix(hex, "#")
	r := tfirHexByte(s[0], s[1])
	g := tfirHexByte(s[2], s[3])
	b := tfirHexByte(s[4], s[5])
	return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
}

func tfirHexByte(hi, lo byte) byte {
	return (tfirHexNibble(hi) << 4) | tfirHexNibble(lo)
}

func tfirHexNibble(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	default:
		return 0
	}
}

func tfirSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfirClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tfirSRGBToLinear(c float64) float64 {
	c = tfirClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tfirLinearToSRGB(c float64) float64 {
	c = tfirClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tfirClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfirQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tfirClamp01(v) * 255.0))
}
