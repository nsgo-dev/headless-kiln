package mediatexspecaa

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexSlimeMode names a procedural bio-ooze or toxic slime synthesis mode.
type TexSlimeMode string

const (
	TexSlimeModeBubbles   TexSlimeMode = "bubbles"
	TexSlimeModeVeins     TexSlimeMode = "veins"
	TexSlimeModeSwamp     TexSlimeMode = "swamp"
	TexSlimeModeEctoplasm TexSlimeMode = "ectoplasm"
)

// TexSlimePreset names a color palette preset for procedural slime textures.
type TexSlimePreset string

const (
	TexSlimePresetToxicGreen  TexSlimePreset = "toxic-green"
	TexSlimePresetAlienPurple TexSlimePreset = "alien-purple"
	TexSlimePresetSwampMurk   TexSlimePreset = "swamp-murk"
	TexSlimePresetEctoCyan    TexSlimePreset = "ecto-cyan"
	TexSlimePresetAmberIchor  TexSlimePreset = "amber-ichor"
)

const (
	DefaultTexSlimeWidth   = 512
	DefaultTexSlimeHeight  = 512
	MinTexSlimeDim         = 16
	MaxTexSlimeDim         = 4096
	DefaultTexSlimeMode    = TexSlimeModeBubbles
	DefaultTexSlimePreset  = TexSlimePresetToxicGreen
	DefaultTexSlimeScale   = 6
	MinTexSlimeScale       = 2
	MaxTexSlimeScale       = 32
	DefaultTexSlimeBubbles = 0.6
	MinTexSlimeBubbles     = 0.0
	MaxTexSlimeBubbles     = 1.0
	DefaultTexSlimePhase   = 0.0
	DefaultTexSlimeSeed    = int64(1)
)

const tslmTwoPi = 2.0 * math.Pi

// ListTexSlimeModes returns all supported texslime mode names in canonical order.
func ListTexSlimeModes() []string {
	return []string{
		string(TexSlimeModeBubbles),
		string(TexSlimeModeVeins),
		string(TexSlimeModeSwamp),
		string(TexSlimeModeEctoplasm),
	}
}

// ParseTexSlimeMode validates and normalizes a texslime mode name.
func ParseTexSlimeMode(raw string) (TexSlimeMode, error) {
	m := TexSlimeMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexSlimeModeBubbles, TexSlimeModeVeins, TexSlimeModeSwamp, TexSlimeModeEctoplasm:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex slime mode %q (want %s)", raw, strings.Join(ListTexSlimeModes(), ", "))
	}
}

// ListTexSlimePresets returns all supported texslime preset names in canonical order.
func ListTexSlimePresets() []string {
	return []string{
		string(TexSlimePresetToxicGreen),
		string(TexSlimePresetAlienPurple),
		string(TexSlimePresetSwampMurk),
		string(TexSlimePresetEctoCyan),
		string(TexSlimePresetAmberIchor),
	}
}

// ParseTexSlimePreset validates and normalizes a texslime preset name.
func ParseTexSlimePreset(raw string) (TexSlimePreset, error) {
	p := TexSlimePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexSlimePresetToxicGreen, TexSlimePresetAlienPurple, TexSlimePresetSwampMurk, TexSlimePresetEctoCyan, TexSlimePresetAmberIchor:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex slime preset %q (want %s)", raw, strings.Join(ListTexSlimePresets(), ", "))
	}
}

// TexSlimeOptions configures GenerateTexSlime and GenerateTexSlimeFile.
// Zero-value fields use defaults; set BubblesSet to explicitly pass Bubbles=0.
type TexSlimeOptions struct {
	Width        int
	Height       int
	Mode         TexSlimeMode
	Preset       TexSlimePreset
	Scale        int
	Bubbles      float64
	BubblesSet   bool
	Phase        float64
	EmissiveOnly bool
	HeightMap    bool
	Seed         int64
}

// DefaultTexSlimeOptions returns TexSlimeOptions populated with defaults.
func DefaultTexSlimeOptions() TexSlimeOptions {
	return TexSlimeOptions{
		Width:      DefaultTexSlimeWidth,
		Height:     DefaultTexSlimeHeight,
		Mode:       DefaultTexSlimeMode,
		Preset:     DefaultTexSlimePreset,
		Scale:      DefaultTexSlimeScale,
		Bubbles:    DefaultTexSlimeBubbles,
		BubblesSet: true,
		Phase:      DefaultTexSlimePhase,
		Seed:       DefaultTexSlimeSeed,
	}
}

// TexSlimeReport summarizes a generated seamless tileable slime or bio-ooze texture.
type TexSlimeReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	Phase            float64 `json:"phase"`
	EmissiveOnly     bool    `json:"emissiveOnly"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tslmParams struct {
	width        int
	height       int
	mode         TexSlimeMode
	preset       TexSlimePreset
	palette      tslmPalette
	scale        int
	bubbles      float64
	phase        float64
	emissiveOnly bool
	heightMap    bool
	seed         int64
}

type tslmPalette struct {
	deep         [3]float64
	mid          [3]float64
	bright       [3]float64
	spec         [3]float64
	emissiveLow  [3]float64
	emissiveHigh [3]float64
}

var tslmPalettes = map[TexSlimePreset]tslmPalette{
	TexSlimePresetToxicGreen: {
		deep:         [3]float64{0.03, 0.14, 0.04},
		mid:          [3]float64{0.14, 0.56, 0.08},
		bright:       [3]float64{0.58, 0.98, 0.14},
		spec:         [3]float64{0.88, 1.00, 0.72},
		emissiveLow:  [3]float64{0.08, 0.45, 0.04},
		emissiveHigh: [3]float64{0.68, 1.00, 0.18},
	},
	TexSlimePresetAlienPurple: {
		deep:         [3]float64{0.10, 0.02, 0.16},
		mid:          [3]float64{0.40, 0.08, 0.52},
		bright:       [3]float64{0.92, 0.24, 0.86},
		spec:         [3]float64{1.00, 0.76, 0.98},
		emissiveLow:  [3]float64{0.35, 0.05, 0.48},
		emissiveHigh: [3]float64{1.00, 0.36, 0.92},
	},
	TexSlimePresetSwampMurk: {
		deep:         [3]float64{0.07, 0.08, 0.03},
		mid:          [3]float64{0.24, 0.30, 0.10},
		bright:       [3]float64{0.50, 0.58, 0.18},
		spec:         [3]float64{0.76, 0.80, 0.52},
		emissiveLow:  [3]float64{0.16, 0.24, 0.05},
		emissiveHigh: [3]float64{0.58, 0.72, 0.18},
	},
	TexSlimePresetEctoCyan: {
		deep:         [3]float64{0.02, 0.12, 0.18},
		mid:          [3]float64{0.06, 0.52, 0.62},
		bright:       [3]float64{0.28, 0.96, 0.92},
		spec:         [3]float64{0.80, 1.00, 1.00},
		emissiveLow:  [3]float64{0.04, 0.40, 0.52},
		emissiveHigh: [3]float64{0.42, 1.00, 0.96},
	},
	TexSlimePresetAmberIchor: {
		deep:         [3]float64{0.18, 0.07, 0.01},
		mid:          [3]float64{0.64, 0.32, 0.04},
		bright:       [3]float64{1.00, 0.76, 0.14},
		spec:         [3]float64{1.00, 0.95, 0.68},
		emissiveLow:  [3]float64{0.52, 0.22, 0.02},
		emissiveHigh: [3]float64{1.00, 0.84, 0.24},
	},
}

// GenerateTexSlime synthesizes a strictly 2D-periodic toxic slime, bubbling swamp ooze,
// alien bio-membrane, or ectoplasm texture with periodic phase animation and optional
// emissive-only or grayscale heightmap outputs.
func GenerateTexSlime(opts TexSlimeOptions) (*image.NRGBA, TexSlimeReport, error) {
	p, err := tslmResolve(opts)
	if err != nil {
		return nil, TexSlimeReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumSum := 0.0
	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			albedo, emissive, heightVal := tslmSample(u, v, p)

			var r8, g8, b8 uint8
			switch {
			case p.heightMap:
				g := tslmQuantizeU8(heightVal)
				r8, g8, b8 = g, g, g
			case p.emissiveOnly:
				if emissive <= 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					glow := tslmEmissiveColor(emissive, p.palette)
					r8 = tslmQuantizeU8(glow[0])
					g8 = tslmQuantizeU8(glow[1])
					b8 = tslmQuantizeU8(glow[2])
				}
			default:
				r8 = tslmQuantizeU8(albedo[0])
				g8 = tslmQuantizeU8(albedo[1])
				b8 = tslmQuantizeU8(albedo[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tslmSeamMAE(img)
	report := TexSlimeReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		Phase:            tslmRound6(p.phase),
		EmissiveOnly:     p.emissiveOnly,
		HeightMap:        p.heightMap,
		MeanLuminance:    tslmRound6(lumSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tslmRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexSlimeFile generates a seamless slime texture and writes it atomically as PNG.
func GenerateTexSlimeFile(outPath string, opts TexSlimeOptions) (TexSlimeReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexSlimeReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexSlime(opts)
	if err != nil {
		return TexSlimeReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexSlimeReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexSlimeReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tslmResolve(opts TexSlimeOptions) (tslmParams, error) {
	if opts.EmissiveOnly && opts.HeightMap {
		return tslmParams{}, fmt.Errorf("media: emissive and heightmap modes are mutually exclusive")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexSlimeMode
	}
	mode, err := ParseTexSlimeMode(string(mode))
	if err != nil {
		return tslmParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexSlimePreset
	}
	preset, err = ParseTexSlimePreset(string(preset))
	if err != nil {
		return tslmParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexSlimeWidth
	}
	if w < MinTexSlimeDim || w > MaxTexSlimeDim {
		return tslmParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexSlimeDim, MaxTexSlimeDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexSlimeHeight
	}
	if h < MinTexSlimeDim || h > MaxTexSlimeDim {
		return tslmParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexSlimeDim, MaxTexSlimeDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexSlimeScale
	}
	if scale < MinTexSlimeScale || scale > MaxTexSlimeScale {
		return tslmParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexSlimeScale, MaxTexSlimeScale, scale)
	}

	bubbles := opts.Bubbles
	if !opts.BubblesSet && bubbles == 0 {
		bubbles = DefaultTexSlimeBubbles
	}
	if math.IsNaN(bubbles) || math.IsInf(bubbles, 0) || bubbles < MinTexSlimeBubbles || bubbles > MaxTexSlimeBubbles {
		return tslmParams{}, fmt.Errorf("media: bubbles must be between %g and %g, got %v", MinTexSlimeBubbles, MaxTexSlimeBubbles, bubbles)
	}

	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return tslmParams{}, fmt.Errorf("media: phase must be finite, got %v", opts.Phase)
	}
	phase := tslmWrapPhase(opts.Phase)

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexSlimeSeed
	}

	return tslmParams{
		width:        w,
		height:       h,
		mode:         mode,
		preset:       preset,
		palette:      tslmPalettes[preset],
		scale:        scale,
		bubbles:      bubbles,
		phase:        phase,
		emissiveOnly: opts.EmissiveOnly,
		heightMap:    opts.HeightMap,
		seed:         seed,
	}, nil
}

// tslmWrapPhase maps any finite phase to [0, 1) so phase=0.0 and phase=1.0 match bit-for-bit.
func tslmWrapPhase(phase float64) float64 {
	p := phase - math.Floor(phase)
	if p >= 1.0 || p <= 0.0 {
		return 0.0
	}
	return p
}

// tslmSample evaluates (albedo RGB, emissive intensity, height) in [0, 1] at periodic (u, v) in [0, 1)^2.
func tslmSample(u, v float64, p tslmParams) (albedo [3]float64, emissive, heightVal float64) {
	phaseAng := tslmTwoPi * p.phase
	cosP := math.Cos(phaseAng)
	sinP := math.Sin(phaseAng)

	// Periodic viscous domain warp that orbits smoothly as phase advances in [0, 1).
	warpAmp := 0.14 / float64(p.scale)
	n1 := tslmFBM(u, v, p.scale, 3, p.seed+101)*2.0 - 1.0
	n2 := tslmFBM(u, v, p.scale, 3, p.seed+211)*2.0 - 1.0
	wu := u + warpAmp*(n1*cosP-n2*sinP)
	wv := v + warpAmp*(n1*sinP+n2*cosP)

	switch p.mode {
	case TexSlimeModeVeins:
		return tslmSampleVeins(u, v, wu, wv, p)
	case TexSlimeModeSwamp:
		return tslmSampleSwamp(u, v, wu, wv, p)
	case TexSlimeModeEctoplasm:
		return tslmSampleEctoplasm(u, v, wu, wv, p)
	default: // TexSlimeModeBubbles
		return tslmSampleBubbles(u, v, wu, wv, p)
	}
}

// tslmSampleBubbles synthesizes glossy viscous radioactive ooze studded with domed
// Voronoi/spherical gas bubbles, bright specular rims, and swirling slime currents.
func tslmSampleBubbles(u, v, wu, wv float64, p tslmParams) (albedo [3]float64, emissive, heightVal float64) {
	swirl := tslmFBM(wu, wv, p.scale, 4, p.seed+307)
	fine := tslmFBM(u, v, p.scale*2, 3, p.seed+409)
	current := tslmClamp01(0.5 + 0.5*math.Sin(tslmTwoPi*(float64(p.scale/2+1)*u-float64(p.scale/2)*v+p.phase)+swirl*4.2))
	baseField := tslmClamp01(0.55*swirl + 0.25*current + 0.20*fine)

	// Two layers of domed gas bubbles with per-cell periodic breathing.
	dome1, rim1, spec1 := tslmBubbleLayer(wu, wv, p.scale, p.bubbles, p.phase, p.seed+521)
	dome2, rim2, spec2 := tslmBubbleLayer(u, v, p.scale*2, p.bubbles*0.85, p.phase, p.seed+631)

	dome := math.Max(dome1, dome2*0.78)
	rim := math.Max(rim1, rim2*0.85)
	spec := math.Max(spec1, spec2*0.85)

	// Base viscous ooze color transitioning from deep troughs to bright swirling currents.
	col := tslmLerp3(p.palette.deep, p.palette.mid, tslmSmoothstep(0.15, 0.65, baseField))
	col = tslmLerp3(col, p.palette.bright, tslmSmoothstep(0.58, 0.95, baseField)*0.65)

	// Domed bubbles have translucent glowing rims and wet off-center specular highlights.
	col = tslmLerp3(col, p.palette.mid, dome*0.35)
	col = tslmLerp3(col, p.palette.bright, rim*0.78)
	col = tslmLerp3(col, p.palette.spec, spec*0.92)

	// Height: domed bubbles rise high above the swirling ooze troughs.
	baseH := 0.14 + 0.30*baseField
	heightVal = tslmClamp01(math.Max(baseH, 0.36+0.62*dome))

	// Emissive: glowing radioactive veins in currents plus bright bubble rims/cores; troughs stay black.
	coreGlow := tslmSmoothstep(0.56, 0.92, baseField) * 0.72
	bubbleGlow := rim*0.95 + dome*0.38
	rawEm := math.Max(coreGlow, bubbleGlow)
	if rawEm < 0.14 {
		emissive = 0
	} else {
		emissive = tslmClamp01((rawEm - 0.14) / 0.86)
	}
	return col, emissive, heightVal
}

// tslmBubbleLayer evaluates a periodic Voronoi layer of breathing hemispherical gas bubbles.
func tslmBubbleLayer(u, v float64, period int, density, phase float64, seed int64) (dome, rim, spec float64) {
	if density <= 0 {
		return 0, 0, 0
	}
	f1, _, cellHash, dx, dy := tslmVoronoi(u, v, period, seed)
	activeCutoff := 1.0 - density*0.92
	if cellHash < activeCutoff {
		return 0, 0, 0
	}
	// Per-cell phase offset produces asynchronous periodic bubbling across [0, 1).
	pulse := 0.55 + 0.45*math.Sin(tslmTwoPi*(phase+cellHash*1.7320508))
	sizeHash := tslmFrac(cellHash * 17.31)
	radius := (0.14 + 0.24*sizeHash) * (0.45 + 0.55*density) * (0.65 + 0.35*pulse)
	if f1 >= radius || radius <= 1e-6 {
		return 0, 0, 0
	}

	rNorm := f1 / radius
	dome = math.Sqrt(tslmClamp01(1.0 - rNorm*rNorm))
	rim = tslmSmoothstep(0.52, 0.92, rNorm) * (1.0 - tslmSmoothstep(0.92, 1.0, rNorm))

	// Off-center directional glossy highlight on the upper-left quadrant of the bubble dome.
	nx := dx / radius
	ny := dy / radius
	nz := dome
	// Normalized light vector pointing from upper-left-front.
	dot := nx*(-0.45) + ny*(-0.45) + nz*0.77136243
	if dot > 0 {
		spec = math.Pow(tslmClamp01(dot), 14.0) * (0.65 + 0.35*pulse)
	}
	return dome, rim, spec
}

// tslmSampleVeins synthesizes an organic alien bio-membrane with pulsing translucent
// tendril veins over fleshy cellular tissue.
func tslmSampleVeins(u, v, wu, wv float64, p tslmParams) (albedo [3]float64, emissive, heightVal float64) {
	// Secondary organic tissue warp.
	w2 := 0.10 / float64(p.scale)
	tu := wu + w2*(tslmFBM(wu, wv, p.scale*2, 2, p.seed+701)*2.0-1.0)
	tv := wv + w2*(tslmFBM(wu, wv, p.scale*2, 2, p.seed+809)*2.0-1.0)

	f1, edge1, cellHash, _, _ := tslmVoronoi(tu, tv, p.scale, p.seed+911)
	_, edge2, hash2, _, _ := tslmVoronoi(tu, tv, p.scale*2, p.seed+1013)
	tissueNoise := tslmFBM(u, v, p.scale*2, 3, p.seed+1117)

	// Pulsing biological heartbeat along primary and secondary tendril veins.
	pulse1 := 0.65 + 0.35*math.Sin(tslmTwoPi*(p.phase+cellHash))
	pulse2 := 0.65 + 0.35*math.Sin(tslmTwoPi*(p.phase+hash2+0.25))

	veinWidth1 := (0.10 + 0.08*pulse1) * (0.85 + 0.30*p.bubbles)
	vein1 := (1.0 - tslmSmoothstep(0.0, veinWidth1, edge1)) * (0.75 + 0.25*pulse1)
	vein2 := (1.0 - tslmSmoothstep(0.0, veinWidth1*0.65, edge2)) * 0.58 * (0.70 + 0.30*pulse2)
	veins := tslmClamp01(math.Max(vein1, vein2))

	// Raised cellular sacs / blisters controlled by bubbles parameter.
	sacDome := tslmClamp01(1.0-tslmSmoothstep(0.0, 0.42, f1)) * (0.35 + 0.65*p.bubbles) * pulse1
	blisterDome, blisterRim, blisterSpec := tslmBubbleLayer(tu, tv, p.scale*2, p.bubbles*0.7, p.phase, p.seed+1217)

	// Fleshy dark membrane base with bright pulsing veins and glossy wet speculars.
	tissueTone := tslmClamp01(0.45*tissueNoise + 0.35*sacDome + 0.20*(1.0-f1))
	col := tslmLerp3(p.palette.deep, p.palette.mid, tslmSmoothstep(0.10, 0.80, tissueTone))
	col = tslmLerp3(col, p.palette.bright, tslmClamp01(veins*0.88+blisterRim*0.55))
	col = tslmLerp3(col, p.palette.spec, tslmClamp01(math.Pow(veins, 3.0)*0.45+blisterSpec*0.85))

	// Height: tendril veins and blister sacs stand raised above recessed cellular pockets.
	tissueH := 0.14 + 0.28*tissueTone + 0.18*sacDome
	veinH := 0.52 + 0.44*veins
	heightVal = tslmClamp01(math.Max(math.Max(tissueH, veinH), 0.40+0.55*blisterDome))

	// Emissive: pulsing bio-luminescent veins and blister cores on black tissue troughs.
	rawEm := math.Max(veins*(0.75+0.25*pulse1), blisterRim*0.80+blisterDome*0.35)
	if rawEm < 0.18 {
		emissive = 0
	} else {
		emissive = tslmClamp01((rawEm - 0.18) / 0.82)
	}
	return col, emissive, heightVal
}

// tslmSampleSwamp synthesizes murky peat-green bog ooze with floating algae scum mats
// and oily swirling eddies.
func tslmSampleSwamp(u, v, wu, wv float64, p tslmParams) (albedo [3]float64, emissive, heightVal float64) {
	eddy := tslmFBM(wu, wv, p.scale, 4, p.seed+1321)
	scumNoise := tslmFBM(wu, wv, p.scale*2, 4, p.seed+1427)
	mottle := tslmFBM(u, v, p.scale*3, 3, p.seed+1531)

	// Oily rainbow/swirl filaments in the dark bog water.
	oilPhase := tslmTwoPi*(float64(max(1, p.scale/2))*(u+v)+p.phase) + eddy*5.0
	oilFilament := math.Pow(0.5+0.5*math.Sin(oilPhase), 3.0)

	// Floating algae scum mats clustered in organic patches.
	scumMask := tslmSmoothstep(0.46, 0.68, 0.60*eddy+0.40*scumNoise)

	// Bog gas bubbles rising through the murky water.
	dome, rim, spec := tslmBubbleLayer(wu, wv, p.scale, p.bubbles*0.85, p.phase, p.seed+1637)

	// Water/ooze base -> murky algae mats -> oily highlights -> bog bubbles.
	col := tslmLerp3(p.palette.deep, p.palette.mid, tslmClamp01(0.30*eddy+0.35*oilFilament))
	algaeCol := tslmLerp3(p.palette.mid, p.palette.bright, tslmClamp01(0.45+0.45*mottle))
	col = tslmLerp3(col, algaeCol, scumMask*0.85)
	col = tslmLerp3(col, p.palette.bright, rim*0.70+oilFilament*(1.0-scumMask)*0.22)
	col = tslmLerp3(col, p.palette.spec, spec*0.85)

	// Height: floating algae mats and rising bubbles are raised; oily bog water is recessed.
	waterH := 0.10 + 0.22*eddy + 0.08*oilFilament
	matH := 0.48 + 0.28*scumMask + 0.16*mottle*scumMask
	heightVal = tslmClamp01(math.Max(tslmLerp(waterH, matH, scumMask), 0.38+0.58*dome))

	// Emissive: bioluminescent bog gas bubbles and subtle glowing eddy filaments.
	rawEm := math.Max(rim*0.90+dome*0.45, oilFilament*(1.0-scumMask*0.6)*0.55)
	if rawEm < 0.20 {
		emissive = 0
	} else {
		emissive = tslmClamp01((rawEm - 0.20) / 0.80)
	}
	return col, emissive, heightVal
}

// tslmSampleEctoplasm synthesizes spectral cyan-violet glowing ghostly ectoplasm swirls
// and ethereal rising spirit wisps.
func tslmSampleEctoplasm(u, v, wu, wv float64, p tslmParams) (albedo [3]float64, emissive, heightVal float64) {
	// Double-warped vortex swirl for ethereal ribbons.
	amp2 := 0.18 / float64(p.scale)
	su := wu + amp2*(tslmFBM(wu, wv, p.scale, 3, p.seed+1741)*2.0-1.0)
	sv := wv + amp2*(tslmFBM(wu, wv, p.scale, 3, p.seed+1847)*2.0-1.0)

	wispA := tslmFBM(su, sv, p.scale, 4, p.seed+1951)
	wispB := tslmFBM(su, sv, p.scale*2, 3, p.seed+2053)

	freq := float64(max(1, p.scale/2))
	ribbonPhase := tslmTwoPi*(freq*u-freq*v+p.phase) + (wispA*2.0-1.0)*3.8
	ribbon := 0.5 + 0.5*math.Sin(ribbonPhase)
	ridge := 1.0 - math.Abs(wispB*2.0-1.0)
	swirlField := tslmClamp01(0.55*math.Pow(ribbon, 1.35) + 0.45*math.Pow(ridge, 1.5))

	// Ethereal spirit orbs controlled by bubbles density.
	orbDome, orbRim, orbSpec := tslmBubbleLayer(su, sv, p.scale, p.bubbles*0.9, p.phase, p.seed+2153)

	// Spectral palette with subtle violet-cyan iridescent shift across ribbons.
	violetShift := [3]float64{
		tslmClamp01(p.palette.mid[0] + 0.22),
		tslmClamp01(p.palette.mid[1] * 0.72),
		tslmClamp01(p.palette.mid[2] + 0.26),
	}
	irid := 0.5 + 0.5*math.Sin(ribbonPhase+wispB*3.0)
	midTone := tslmLerp3(p.palette.mid, violetShift, irid*0.55)

	col := tslmLerp3(p.palette.deep, midTone, tslmSmoothstep(0.12, 0.58, swirlField))
	col = tslmLerp3(col, p.palette.bright, tslmClamp01(tslmSmoothstep(0.52, 0.92, swirlField)*0.85+orbRim*0.75))
	col = tslmLerp3(col, p.palette.spec, tslmClamp01(math.Pow(swirlField, 4.0)*0.55+orbSpec*0.90))

	// Height: dense swirling ectoplasm ribbons and glowing orbs sit raised.
	swirlH := 0.10 + 0.72*swirlField
	heightVal = tslmClamp01(math.Max(swirlH, 0.42+0.54*orbDome))

	// Emissive: vivid ghostly ribbons and orbs on black void.
	rawEm := math.Max(tslmSmoothstep(0.32, 0.92, swirlField), orbRim*0.95+orbDome*0.55)
	if rawEm < 0.14 {
		emissive = 0
	} else {
		emissive = tslmClamp01((rawEm - 0.14) / 0.86)
	}
	return col, emissive, heightVal
}

func tslmEmissiveColor(intensity float64, pal tslmPalette) [3]float64 {
	t := tslmClamp01(intensity)
	if t <= 0 {
		return [3]float64{0, 0, 0}
	}
	if t < 0.45 {
		u := t / 0.45
		return [3]float64{
			pal.emissiveLow[0] * u,
			pal.emissiveLow[1] * u,
			pal.emissiveLow[2] * u,
		}
	}
	if t < 0.88 {
		u := (t - 0.45) / 0.43
		return tslmLerp3(pal.emissiveLow, pal.emissiveHigh, u)
	}
	u := (t - 0.88) / 0.12
	return tslmLerp3(pal.emissiveHigh, pal.spec, u)
}

// tslmVoronoi computes periodic 2D Voronoi distances (F1, F2-F1, closest cell hash, and
// offset vector from closest feature point to sample) over an integer-period cell grid.
func tslmVoronoi(u, v float64, period int, seed int64) (f1, edgeDist, cellHash, dxBest, dyBest float64) {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)

	for dy := -1; dy <= 1; dy++ {
		cy := tslmMod(iy+dy, period)
		for dx := -1; dx <= 1; dx++ {
			cx := tslmMod(ix+dx, period)
			ox := 0.14 + 0.72*tslmHash2F(cx, cy, seed+37)
			oy := 0.14 + 0.72*tslmHash2F(cx, cy, seed+7919)
			// Vector from feature point to sample point.
			vx := lx - (float64(dx) + ox)
			vy := ly - (float64(dy) + oy)
			dist := math.Hypot(vx, vy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				dxBest = vx
				dyBest = vy
				cellHash = tslmHash2F(cx, cy, seed+15485863)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2 - d1, cellHash, dxBest, dyBest
}

// tslmFBM evaluates periodic multi-octave value noise on [0, 1)^2 with integer base period.
func tslmFBM(u, v float64, basePeriod, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for i := range octaves {
		sum += amp * tslmValueNoise(u, v, period, seed+int64(i)*104729)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// tslmValueNoise evaluates smooth periodic 2D value noise with integer grid period.
func tslmValueNoise(u, v float64, period int, seed int64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tslmMod(ix, period)
	x1 := tslmMod(ix+1, period)
	y0 := tslmMod(iy, period)
	y1 := tslmMod(iy+1, period)

	v00 := tslmHash2F(x0, y0, seed)
	v10 := tslmHash2F(x1, y0, seed)
	v01 := tslmHash2F(x0, y1, seed)
	v11 := tslmHash2F(x1, y1, seed)

	top := tslmLerp(v00, v10, sx)
	bot := tslmLerp(v01, v11, sx)
	return tslmLerp(top, bot, sy)
}

// tslmSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tslmSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tslmHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tslmHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tslmMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tslmFrac(v float64) float64 {
	return v - math.Floor(v)
}

func tslmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tslmLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tslmLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tslmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tslmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tslmQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tslmClamp01(v) * 255.0))
}

func tslmRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
