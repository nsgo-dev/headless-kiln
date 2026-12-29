package mediatexthatch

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

// TexStripesPattern names a seamless industrial, racing, or road-marking stripe pattern.
type TexStripesPattern string

const (
	TexStripesPatternHazard    TexStripesPattern = "hazard"
	TexStripesPatternChevron   TexStripesPattern = "chevron"
	TexStripesPatternRacing    TexStripesPattern = "racing"
	TexStripesPatternCrosswalk TexStripesPattern = "crosswalk"
	TexStripesPatternBarber    TexStripesPattern = "barber"
)

// TexStripesPreset names a built-in color palette preset for procedural stripe textures.
type TexStripesPreset string

const (
	TexStripesPresetCaution   TexStripesPreset = "caution"
	TexStripesPresetDanger    TexStripesPreset = "danger"
	TexStripesPresetCyber     TexStripesPreset = "cyber"
	TexStripesPresetRacingRed TexStripesPreset = "racing-red"
	TexStripesPresetRoad      TexStripesPreset = "road"
)

const (
	DefaultTexStripesWidth   = 512
	DefaultTexStripesHeight  = 512
	MinTexStripesDim         = 16
	MaxTexStripesDim         = 4096
	DefaultTexStripesPattern = TexStripesPatternHazard
	DefaultTexStripesPreset  = TexStripesPresetCaution
	DefaultTexStripesRepeat  = 6
	MinTexStripesRepeat      = 1
	MaxTexStripesRepeat      = 64
	DefaultTexStripesDuty    = 0.5
	MinTexStripesDuty        = 0.05
	MaxTexStripesDuty        = 0.95
	DefaultTexStripesWear    = 0.0
	MinTexStripesWear        = 0.0
	MaxTexStripesWear        = 1.0
	DefaultTexStripesSeed    = int64(1)
)

// ListTexStripesPatterns returns all supported texstripes patterns in canonical order.
func ListTexStripesPatterns() []string {
	return []string{
		string(TexStripesPatternHazard),
		string(TexStripesPatternChevron),
		string(TexStripesPatternRacing),
		string(TexStripesPatternCrosswalk),
		string(TexStripesPatternBarber),
	}
}

// ParseTexStripesPattern validates and normalizes a texstripes pattern name.
func ParseTexStripesPattern(raw string) (TexStripesPattern, error) {
	p := TexStripesPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStripesPatternHazard, TexStripesPatternChevron, TexStripesPatternRacing,
		TexStripesPatternCrosswalk, TexStripesPatternBarber:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stripes pattern %q (want %s)", raw, strings.Join(ListTexStripesPatterns(), ", "))
	}
}

// ListTexStripesPresets returns all supported texstripes color presets in canonical order.
func ListTexStripesPresets() []string {
	return []string{
		string(TexStripesPresetCaution),
		string(TexStripesPresetDanger),
		string(TexStripesPresetCyber),
		string(TexStripesPresetRacingRed),
		string(TexStripesPresetRoad),
	}
}

// ParseTexStripesPreset validates and normalizes a texstripes preset name.
func ParseTexStripesPreset(raw string) (TexStripesPreset, error) {
	p := TexStripesPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexStripesPresetCaution, TexStripesPresetDanger, TexStripesPresetCyber,
		TexStripesPresetRacingRed, TexStripesPresetRoad:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex stripes preset %q (want %s)", raw, strings.Join(ListTexStripesPresets(), ", "))
	}
}

// TexStripesOptions configures GenerateTexStripes and GenerateTexStripesFile.
// Zero-value fields use defaults.
type TexStripesOptions struct {
	Width       int
	Height      int
	Pattern     TexStripesPattern
	Preset      TexStripesPreset
	Repeat      int
	Duty        float64
	Wear        float64
	ColorA      string
	ColorB      string
	Transparent bool
	Seed        int64
}

// DefaultTexStripesOptions returns TexStripesOptions populated with defaults.
func DefaultTexStripesOptions() TexStripesOptions {
	return TexStripesOptions{
		Width:       DefaultTexStripesWidth,
		Height:      DefaultTexStripesHeight,
		Pattern:     DefaultTexStripesPattern,
		Preset:      DefaultTexStripesPreset,
		Repeat:      DefaultTexStripesRepeat,
		Duty:        DefaultTexStripesDuty,
		Wear:        DefaultTexStripesWear,
		Transparent: false,
		Seed:        DefaultTexStripesSeed,
	}
}

// TexStripesReport summarizes a generated seamless procedural stripe texture.
type TexStripesReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Repeat           int     `json:"repeat"`
	PrimaryCoverage  float64 `json:"primaryCoverage"`
	Wear             float64 `json:"wear"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tstrRGBA struct {
	r, g, b, a float64
}

type tstrParams struct {
	width       int
	height      int
	pattern     TexStripesPattern
	preset      TexStripesPreset
	repeat      int
	duty        float64
	wear        float64
	colorA      tstrRGBA
	colorB      tstrRGBA
	colorC      tstrRGBA
	transparent bool
	seed        uint64
}

// GenerateTexStripes synthesizes a seamless tileable industrial hazard, chevron,
// motorsport racing, crosswalk, or barber-pole stripe texture with optional painted wear.
func GenerateTexStripes(opts TexStripesOptions) (*image.NRGBA, TexStripesReport, error) {
	p, err := tstrResolve(opts)
	if err != nil {
		return nil, TexStripesReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	primarySum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			covA, covC := tstrEvalPattern(p, u, v, invW, invH)

			grime := 0.0
			if p.wear > 0 {
				covA, covC, grime = tstrApplyWear(p, u, v, covA, covC)
			}

			primarySum += covA

			col := p.colorB
			if covC > 0 {
				col = tstrBlendOver(col, tstrRGBA{
					r: p.colorC.r,
					g: p.colorC.g,
					b: p.colorC.b,
					a: p.colorC.a * covC,
				})
			}
			if covA > 0 {
				col = tstrBlendOver(col, tstrRGBA{
					r: p.colorA.r,
					g: p.colorA.g,
					b: p.colorA.b,
					a: p.colorA.a * covA,
				})
			}

			if grime > 0 && col.a > 0 {
				// Apply subtle tire-scuff darkening and dust breakup to visible paint/surface.
				darken := 1.0 - grime*0.38
				col.r = tstrClamp01(col.r * darken)
				col.g = tstrClamp01(col.g * darken)
				col.b = tstrClamp01(col.b * darken)
			}

			o := rowOff + x*4
			img.Pix[o+0] = tstrQuantizeU8(col.r)
			img.Pix[o+1] = tstrQuantizeU8(col.g)
			img.Pix[o+2] = tstrQuantizeU8(col.b)
			img.Pix[o+3] = tstrQuantizeU8(col.a)
		}
	}

	totalPx := float64(p.width * p.height)
	report := TexStripesReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Repeat:           p.repeat,
		PrimaryCoverage:  tstrRound6(primarySum / totalPx),
		Wear:             tstrRound6(p.wear),
		SeamlessEdgeDiff: tstrRound6(tstrMeasureEdgeDiff(img)),
	}
	return img, report, nil
}

// GenerateTexStripesFile generates a procedural stripe texture and writes it atomically as PNG.
func GenerateTexStripesFile(outPath string, opts TexStripesOptions) (TexStripesReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexStripesReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexStripes(opts)
	if err != nil {
		return TexStripesReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexStripesReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexStripesReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tstrResolve(opts TexStripesOptions) (tstrParams, error) {
	pat := opts.Pattern
	if strings.TrimSpace(string(pat)) == "" {
		pat = DefaultTexStripesPattern
	}
	pat, err := ParseTexStripesPattern(string(pat))
	if err != nil {
		return tstrParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexStripesPreset
	}
	preset, err = ParseTexStripesPreset(string(preset))
	if err != nil {
		return tstrParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexStripesWidth
	}
	if w < MinTexStripesDim || w > MaxTexStripesDim {
		return tstrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexStripesDim, MaxTexStripesDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexStripesHeight
	}
	if h < MinTexStripesDim || h > MaxTexStripesDim {
		return tstrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexStripesDim, MaxTexStripesDim, h)
	}

	rep := opts.Repeat
	if rep == 0 {
		rep = DefaultTexStripesRepeat
	}
	if rep < MinTexStripesRepeat || rep > MaxTexStripesRepeat {
		return tstrParams{}, fmt.Errorf("media: repeat must be between %d and %d, got %d", MinTexStripesRepeat, MaxTexStripesRepeat, rep)
	}

	duty := opts.Duty
	if duty == 0 {
		duty = DefaultTexStripesDuty
	}
	if math.IsNaN(duty) || math.IsInf(duty, 0) || duty < MinTexStripesDuty || duty > MaxTexStripesDuty {
		return tstrParams{}, fmt.Errorf("media: duty must be between %g and %g, got %v", MinTexStripesDuty, MaxTexStripesDuty, duty)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexStripesWear || wear > MaxTexStripesWear {
		return tstrParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexStripesWear, MaxTexStripesWear, wear)
	}

	defA, defB, defC := tstrPresetPalette(preset)

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = defA
	}
	colA, err := tstrParseHex(colAStr)
	if err != nil {
		return tstrParams{}, diag.Usagef("-color1: %v", err)
	}

	var colB tstrRGBA
	if opts.Transparent {
		colB = tstrRGBA{0, 0, 0, 0}
	} else {
		colBStr := strings.TrimSpace(opts.ColorB)
		if colBStr == "" {
			colBStr = defB
		}
		colB, err = tstrParseHex(colBStr)
		if err != nil {
			return tstrParams{}, diag.Usagef("-color2: %v", err)
		}
	}

	colC, err := tstrParseHex(defC)
	if err != nil {
		return tstrParams{}, fmt.Errorf("media: accent: %w", err)
	}

	return tstrParams{
		width:       w,
		height:      h,
		pattern:     pat,
		preset:      preset,
		repeat:      rep,
		duty:        duty,
		wear:        wear,
		colorA:      colA,
		colorB:      colB,
		colorC:      colC,
		transparent: opts.Transparent,
		seed:        uint64(opts.Seed),
	}, nil
}

func tstrPresetPalette(preset TexStripesPreset) (a, b, accent string) {
	switch preset {
	case TexStripesPresetDanger:
		return "#DC2626", "#F8FAFC", "#1D4ED8"
	case TexStripesPresetCyber:
		return "#06B6D4", "#0F172A", "#EC4899"
	case TexStripesPresetRacingRed:
		return "#EF4444", "#F8FAFC", "#1D4ED8"
	case TexStripesPresetRoad:
		return "#F1F5F9", "#27272A", "#FACC15"
	default: // TexStripesPresetCaution
		return "#FACC15", "#18181B", "#F97316"
	}
}

func tstrEvalPattern(p tstrParams, u, v, invW, invH float64) (covA, covC float64) {
	switch p.pattern {
	case TexStripesPatternChevron:
		return tstrEvalChevron(p, u, v, invW, invH), 0
	case TexStripesPatternRacing:
		return tstrEvalRacing(p, u, invW), 0
	case TexStripesPatternCrosswalk:
		return tstrEvalCrosswalk(p, u, v, invW, invH), 0
	case TexStripesPatternBarber:
		return tstrEvalBarber(p, u, v, invW, invH)
	default: // TexStripesPatternHazard
		return tstrEvalHazard(p, u, v, invW, invH), 0
	}
}

// tstrEvalHazard evaluates 45-degree diagonal periodic warning stripes.
func tstrEvalHazard(p tstrParams, u, v, invW, invH float64) float64 {
	rep := float64(p.repeat)
	phase := tstrWrap01(rep * (u + v))
	aa := rep * math.Hypot(invW, invH)
	return tstrBandCov(phase, 0.5, p.duty, aa)
}

// tstrEvalChevron evaluates repeating V-shaped directional safety chevrons.
func tstrEvalChevron(p tstrParams, u, v, invW, invH float64) float64 {
	rep := float64(p.repeat)
	// Triangle wave in u (0 -> 1 -> 0 -> 1) is continuous and periodic with period 1.
	triU := math.Abs(2.0*tstrWrap01(u) - 1.0)
	phase := tstrWrap01(rep * (v + 0.5*triU))
	aa := rep * math.Hypot(invW, invH)
	return tstrBandCov(phase, 0.5, p.duty, aa)
}

// tstrEvalRacing evaluates centered single, twin, or triple motorsport stripes with flanking pinstripes.
func tstrEvalRacing(p tstrParams, u, invW float64) float64 {
	ax := math.Abs(u - 0.5)
	span := 0.46 * p.duty
	aa := invW

	switch {
	case p.repeat == 1:
		// Single wide center stripe with flanking pinstripes.
		mainCov := tstrIntervalCov(ax, 0.0, 0.74*span, aa)
		pinCov := tstrIntervalCov(ax, 0.86*span, span, aa)
		return math.Max(mainCov, pinCov)
	case p.repeat%2 == 1:
		// Triple centered motorsport stripes with flanking pinstripes.
		centerCov := tstrIntervalCov(ax, 0.0, 0.24*span, aa)
		sideCov := tstrIntervalCov(ax, 0.34*span, 0.76*span, aa)
		pinCov := tstrIntervalCov(ax, 0.88*span, span, aa)
		return math.Max(centerCov, math.Max(sideCov, pinCov))
	default:
		// Classic twin centered motorsport stripes with flanking pinstripes.
		mainCov := tstrIntervalCov(ax, 0.08*span, 0.78*span, aa)
		pinCov := tstrIntervalCov(ax, 0.88*span, span, aa)
		return math.Max(mainCov, pinCov)
	}
}

// tstrEvalCrosswalk evaluates periodic urban zebra crosswalk bars.
func tstrEvalCrosswalk(p tstrParams, u, v, invW, invH float64) float64 {
	rep := float64(p.repeat)
	phaseU := tstrWrap01(rep * u)
	covU := tstrBandCov(phaseU, 0.5, p.duty, rep*invW)

	av := math.Abs(v - 0.5)
	const barHalfH = 0.38
	covV := 1.0 - tstrSmoothstep(barHalfH-0.5*invH, barHalfH+0.5*invH, av)
	return covU * covV
}

// tstrEvalBarber evaluates tri-color diagonal spiral stripes (ColorA / ColorB / ColorC / ColorB).
func tstrEvalBarber(p tstrParams, u, v, invW, invH float64) (covA, covC float64) {
	rep := float64(p.repeat)
	phase := tstrWrap01(rep * (u + v))
	aa := rep * math.Hypot(invW, invH)

	wA := 0.5 * p.duty
	wC := math.Min(0.25, (1.0-wA)*0.45)

	covA = tstrBandCov(phase, 0.25, wA, aa)
	covC = tstrBandCov(phase, 0.75, wC, aa)
	return covA, covC
}

// tstrBandCov returns anti-aliased coverage for a periodic band centered at center with given width in [0, 1).
func tstrBandCov(phase, center, width, aa float64) float64 {
	d := math.Abs(phase - center)
	if d > 0.5 {
		d = 1.0 - d
	}
	halfW := 0.5 * width
	halfAA := math.Max(0.5*aa, 1e-6)
	return 1.0 - tstrSmoothstep(halfW-halfAA, halfW+halfAA, d)
}

// tstrIntervalCov returns anti-aliased coverage for x in [lo, hi] where lo >= 0.
func tstrIntervalCov(x, lo, hi, aa float64) float64 {
	if hi <= lo {
		return 0
	}
	halfAA := math.Max(0.5*aa, 1e-6)
	hiCov := 1.0 - tstrSmoothstep(hi-halfAA, hi+halfAA, x)
	if lo <= 0 {
		return hiCov
	}
	loCov := tstrSmoothstep(lo-halfAA, lo+halfAA, x)
	return loCov * hiCov
}

// tstrApplyWear applies periodic chipped-paint erosion and directional tire-scuff grime.
func tstrApplyWear(p tstrParams, u, v, covA, covC float64) (outA, outC, grime float64) {
	w := p.wear
	// Multi-octave periodic fBm for organic paint chipping.
	chip := tstrPeriodicFBM(u, v, 8, 4, p.seed^0x9e3779b97f4a7c15)
	fine := tstrPeriodicFBM(u, v, 24, 3, p.seed^0xbf58476d1ce4e5b9)
	combined := 0.65*chip + 0.35*fine

	// Threshold rises with wear; pixels below threshold flake away.
	thresh := w * 0.68
	soft := 0.08 + 0.04*(1.0-w)
	retain := tstrSmoothstep(thresh-soft, thresh+soft, combined)

	// Eroded paint near stripe edges chips more readily.
	edgeFactor := 1.0
	if covA > 0 && covA < 0.99 {
		edgeFactor = 0.85
	}
	outA = covA * tstrClamp01(retain*edgeFactor)
	outC = covC * retain

	// Directional periodic scuff streaks (stretched vertically like tire tracks / foot traffic).
	scuff := tstrPeriodicFBM(u, v, 6, 3, p.seed^0x94d049bb133111eb)
	streak := tstrPeriodicNoise(u, v, 20, 4, p.seed^0x517cc1b727220a95)
	grime = w * tstrClamp01(0.55*scuff+0.45*streak)
	return outA, outC, grime
}

func tstrPeriodicFBM(u, v float64, baseFreq, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := baseFreq
	for i := range octaves {
		sum += amp * tstrPeriodicNoise(u, v, freq, freq, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func tstrPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	fx := tstrWrap01(u) * float64(freqX)
	fy := tstrWrap01(v) * float64(freqY)

	ix0 := int(math.Floor(fx)) % freqX
	iy0 := int(math.Floor(fy)) % freqY
	if ix0 < 0 {
		ix0 += freqX
	}
	if iy0 < 0 {
		iy0 += freqY
	}
	ix1 := (ix0 + 1) % freqX
	iy1 := (iy0 + 1) % freqY

	tx := fx - math.Floor(fx)
	ty := fy - math.Floor(fy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	n00 := tstrHash01(ix0, iy0, seed)
	n10 := tstrHash01(ix1, iy0, seed)
	n01 := tstrHash01(ix0, iy1, seed)
	n11 := tstrHash01(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tstrHash01(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tstrMeasureEdgeDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}

	const norm = 1.0 / (4.0 * 255.0)
	lrSum := 0.0
	for y := range h {
		row := y * img.Stride
		oL := row
		oR := row + (w-1)*4
		lrSum += tstrPixelDiff(img.Pix[oL:oL+4], img.Pix[oR:oR+4]) * norm
	}

	tbSum := 0.0
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := topRow + x*4
		oB := botRow + x*4
		tbSum += tstrPixelDiff(img.Pix[oT:oT+4], img.Pix[oB:oB+4]) * norm
	}

	return 0.5 * (lrSum/float64(h) + tbSum/float64(w))
}

func tstrPixelDiff(a, b []uint8) float64 {
	return math.Abs(float64(a[0])-float64(b[0])) +
		math.Abs(float64(a[1])-float64(b[1])) +
		math.Abs(float64(a[2])-float64(b[2])) +
		math.Abs(float64(a[3])-float64(b[3]))
}

// tstrBlendOver composites straight-alpha src over straight-alpha dst (Porter-Duff source-over).
func tstrBlendOver(dst, src tstrRGBA) tstrRGBA {
	sa := tstrClamp01(src.a)
	if sa <= 0 {
		return dst
	}
	da := tstrClamp01(dst.a)
	outA := sa + da*(1.0-sa)
	if outA <= 1e-9 {
		return tstrRGBA{0, 0, 0, 0}
	}
	invA := 1.0 / outA
	return tstrRGBA{
		r: tstrClamp01((src.r*sa + dst.r*da*(1.0-sa)) * invA),
		g: tstrClamp01((src.g*sa + dst.g*da*(1.0-sa)) * invA),
		b: tstrClamp01((src.b*sa + dst.b*da*(1.0-sa)) * invA),
		a: tstrClamp01(outA),
	}
}

// tstrParseHex parses #RGB, #RGBA, #RRGGBB, or #RRGGBBAA (with or without leading #).
func tstrParseHex(s string) (tstrRGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], 'F', 'F'})
	case 4:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], raw[3], raw[3]})
	case 6:
		raw += "FF"
	case 8:
	default:
		return tstrRGBA{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tstrRGBA{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tstrRGBA{
		r: float64((v>>24)&0xff) / 255.0,
		g: float64((v>>16)&0xff) / 255.0,
		b: float64((v>>8)&0xff) / 255.0,
		a: float64(v&0xff) / 255.0,
	}, nil
}

func tstrWrap01(v float64) float64 {
	r := math.Mod(v, 1.0)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tstrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tstrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tstrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tstrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tstrClamp01(v) * 255.0))
}

func tstrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
