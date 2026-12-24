package texl

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tlovrDefaultStyle  = "vent"
	tlovrDefaultSize   = 512
	tlovrMinSize       = 16
	tlovrMaxSize       = 4096
	tlovrDefaultRepeat = 6
	tlovrMinRepeat     = 2
	tlovrMaxRepeat     = 32
	tlovrDefaultWear   = 0.25
	tlovrDefaultSeed   = int64(42)
)

var tlovrStyles = []string{"vent", "shutter", "stamped"}

var tlovrNamedTints = map[string]tlovrRGB{
	"galvanized": {0.56, 0.60, 0.63},
	"slate":      {0.34, 0.39, 0.45},
	"olive":      {0.36, 0.43, 0.31},
	"cream":      {0.82, 0.79, 0.71},
	"navy":       {0.18, 0.26, 0.39},
	"terracotta": {0.64, 0.33, 0.24},
	"charcoal":   {0.22, 0.24, 0.27},
	"rust":       {0.52, 0.27, 0.17},
}

var TexlouverCommand = &clikit.Command{
	Name:    "texlouver",
	Summary: "Synthesize seamless procedural architectural metal vent louvers, wooden plantation shutters, and stamped cooling grille PBR textures",
	Define:  tlovrDefine,
}

type tlovrResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlovrOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tlovrRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tlovrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tlovrMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tlovrRGB struct {
	r, g, b float64
}

type tlovrSample struct {
	albedo    tlovrRGB
	height    float64
	roughness float64
	cavity    float64
	microNX   float64
	microNY   float64
}

func tlovrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix`, PNG path, or directory for PBR maps (required)")
	fs.StringVar(&style, "style", tlovrDefaultStyle, "architectural louver `style` ("+strings.Join(tlovrStyles, ", ")+")")
	size := clikit.SizeVar(fs, tlovrDefaultSize, tlovrMinSize, tlovrMaxSize)
	fs.IntVar(&repeat, "repeat", tlovrDefaultRepeat, fmt.Sprintf("louver slat or blister `repeats` per tile (%d..%d)", tlovrMinRepeat, tlovrMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base color `tint` (#RRGGBB or named: galvanized, slate, olive, cream, navy, terracotta, charcoal, rust)")
	fs.Float64Var(&wear, "wear", tlovrDefaultWear, "surface weathering, soot streaks, and chipped-paint `intensity` (0..1)")
	fs.Int64Var(&seed, "seed", tlovrDefaultSeed, "deterministic integer `seed` for grain, spangle, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex louver takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex louver requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tlovrIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tlovrStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tlovrMinRepeat || repeat > tlovrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tlovrMinRepeat, tlovrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintNorm, tintRGB, hasTint, err := tlovrParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tlovrOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintNorm,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tlovrSynthesize(opts)
		paths := tlovrResolvePaths(outPrefix)

		if err := tlovrWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tlovrWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tlovrWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tlovrWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tlovrWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		reportTint := opts.Tint
		if reportTint == "" {
			reportTint = "default"
		}
		doc := tlovrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texlouver"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             reportTint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, reportTint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlovrIsValidStyle(s string) bool {
	for _, v := range tlovrStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tlovrParseTint(raw string) (string, tlovrRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "default" {
		return "", tlovrRGB{}, false, nil
	}
	if rgb, ok := tlovrNamedTints[s]; ok {
		return s, rgb, true, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return "", tlovrRGB{}, false, fmt.Errorf("invalid hex color %q", raw)
		}
		rgb := tlovrRGB{
			r: float64((v>>16)&0xff) / 255.0,
			g: float64((v>>8)&0xff) / 255.0,
			b: float64(v&0xff) / 255.0,
		}
		return s, rgb, true, nil
	}
	return "", tlovrRGB{}, false, fmt.Errorf("expected #RRGGBB or named tint, got %q", raw)
}

func tlovrResolvePaths(outPrefix string) tlovrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tlovrOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tlovrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tlovrSynthesize(opts tlovrOptions) tlovrMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tlovrRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)
	microNXBuf := make([]float64, total)
	microNYBuf := make([]float64, total)

	seedU := uint64(opts.Seed)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			var smp tlovrSample
			switch opts.Style {
			case "shutter":
				smp = tlovrEvalShutter(u, v, opts, seedU)
			case "stamped":
				smp = tlovrEvalStamped(u, v, opts, seedU)
			default:
				smp = tlovrEvalVent(u, v, opts, seedU)
			}
			idx := y*w + x
			heights[idx] = tlovrClamp01(smp.height)
			albedoBuf[idx] = smp.albedo
			roughBuf[idx] = tlovrClamp01(smp.roughness)
			cavityBuf[idx] = tlovrClamp01(smp.cavity)
			microNXBuf[idx] = smp.microNX
			microNYBuf[idx] = smp.microNY
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 3.0
	switch opts.Style {
	case "shutter":
		normalStrength = 2.6
	case "stamped":
		normalStrength = 3.2
	}
	// Scale finite-difference gradient proportionally to resolution against 512px baseline, per axis since each axis spans one tile.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.85)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.85)

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic 3x3 Sobel filter guarantees seamless normal continuity across tile borders.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx + microNXBuf[idx]
			ny := -dy + microNYBuf[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tlovrToByte(nx*0.5 + 0.5),
				G: tlovrToByte(ny*0.5 + 0.5),
				B: tlovrToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tlovrClamp01((localMean - hC) * 2.5)
			ao := tlovrClamp01(1.0 - cavityBuf[idx]*0.78 - crevice*0.24)
			aoImg.SetGray(x, y, color.Gray{Y: tlovrToByte(ao)})
			sumAO += ao

			heightImg.SetGray(x, y, color.Gray{Y: tlovrToByte(hC)})

			rVal := roughBuf[idx]
			roughImg.SetGray(x, y, color.Gray{Y: tlovrToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tlovrClamp01(c.r)
			gC := tlovrClamp01(c.g)
			bC := tlovrClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tlovrToByte(rC),
				G: tlovrToByte(gC),
				B: tlovrToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tlovrSeamlessEdgeDiff(albedoImg)

	return tlovrMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tlovrEvalVent synthesizes industrial galvanized/painted sheet-metal HVAC exhaust louvers
// with angled sawtooth slat slopes, vertical mullion ribs, dark air slots, and soot streaks.
func tlovrEvalVent(u, v float64, opts tlovrOptions, seed uint64) tlovrSample {
	rep := opts.Repeat
	repF := float64(rep)

	baseCol := tlovrRGB{0.55, 0.59, 0.62}
	if opts.HasTint {
		baseCol = opts.TintRGB
	}
	highlightCol := tlovrScaleRGB(baseCol, 1.24)
	shadowCol := tlovrRGB{0.055, 0.065, 0.078}
	sootCol := tlovrRGB{0.11, 0.11, 0.10}
	rustCol := tlovrRGB{0.44, 0.24, 0.14}

	// Vertical slat coordinates (periodic in V).
	gv := v * repF
	slatIdx := int(math.Floor(gv)) % rep
	sv := gv - math.Floor(gv)
	slatTone := (tlovrHash1(uint64(slatIdx), seed^0x11a3) - 0.5) * 0.06

	// Vertical mullion ribs (periodic in U, 2 ribs per tile for architectural framing).
	mullionCols := 2
	if rep >= 10 {
		mullionCols = 3
	}
	mu := math.Mod(u*float64(mullionCols), 1.0)
	// Distance from periodic rib center at mu = 0 / 1.
	ribDist := math.Min(mu, 1.0-mu)
	ribHalfW := 0.055
	ribMask := 1.0 - tlovrSmoothstep(ribHalfW*0.72, ribHalfW, ribDist)
	ribBevel := 1.0 - tlovrSmoothstep(ribHalfW*0.42, ribHalfW*0.92, ribDist)

	// Fastener rivets spaced along vertical mullion ribs (1 per slat).
	rivetDV := math.Abs(sv - 0.55)
	rivetDist := math.Hypot(ribDist*float64(mullionCols)*2.2, rivetDV*0.85)
	rivetMask := (1.0 - tlovrSmoothstep(0.032, 0.052, rivetDist)) * ribMask

	// Sawtooth louver slat profile (slot centered symmetrically across sv = 0 / 1 for seamless V wrap):
	// [0.00, 0.10) and [0.92, 1.00): dark recessed exhaust air slot
	// [0.10, 0.16): smooth transition onto upper blade throat
	// [0.16, 0.78): angled downward sheet-metal blade rising from 0.30 to 0.86
	// [0.78, 0.86): rolled drip-edge hem curving back
	// [0.86, 0.92): sharp overhang shadow lip dropping into the slot
	var slatHeight, slatCavity, slotMask, slopeTint, microNY float64
	switch {
	case sv < 0.10 || sv >= 0.92:
		slatHeight = 0.06
		slatCavity = 0.95
		slotMask = 1.0
		slopeTint = 0.15
	case sv < 0.16:
		t := (sv - 0.10) / 0.06
		s := tlovrSmoothstep(0, 1, t)
		slatHeight = tlovrLerp(0.06, 0.30, s)
		slatCavity = tlovrLerp(0.95, 0.42, s)
		slotMask = 1.0 - s
		slopeTint = tlovrLerp(0.15, 0.72, s)
		microNY = -0.18 * (1.0 - s)
	case sv < 0.78:
		t := (sv - 0.16) / 0.62
		slatHeight = 0.30 + 0.56*t
		slatCavity = 0.42 * math.Pow(1.0-t, 1.7)
		slotMask = 0.0
		slopeTint = 0.72 + 0.34*t
		microNY = 0.22
	case sv < 0.86:
		t := (sv - 0.78) / 0.08
		arch := math.Sin(t * math.Pi)
		slatHeight = 0.86 + 0.05*arch - 0.42*t*t
		slatCavity = 0.08 + 0.48*t
		slotMask = 0.0
		slopeTint = 1.08 - 0.45*t
		microNY = 0.28 - 0.62*t
	default:
		t := (sv - 0.86) / 0.06
		s := tlovrSmoothstep(0, 1, t)
		slatHeight = tlovrLerp(0.44, 0.06, s)
		slatCavity = tlovrLerp(0.56, 0.95, s)
		slotMask = s
		slopeTint = tlovrLerp(0.55, 0.15, s)
		microNY = -0.35 * (1.0 - s)
	}

	// Galvanized spangle & fine horizontal metal brushing (strictly periodic).
	spangle := tlovrPeriodicFBM(u, v, rep*4, 3, seed^0x3c91)
	brush := tlovrPeriodicNoise(u, v, rep*2, seed^0x77b2)*0.4 +
		tlovrPeriodicNoise(u, v*4.0, rep*6, seed^0x51e4)*0.6

	// Soot / exhaust weathering streaks running downward from slots.
	streakField := tlovrPeriodicFBM(u, v, rep*2, 3, seed^0xa201)
	dripNoise := tlovrPeriodicNoise(u, v, rep*3, seed^0xd413)
	// Stronger near top of blade (right below exhaust slot) and fades smoothly into slot.
	bladeStreak := tlovrClamp01((1.0-sv)*1.15) * tlovrSmoothstep(0.32, 0.78, streakField*0.7+dripNoise*0.3)
	edgeRust := tlovrSmoothstep(0.58, 0.86, tlovrPeriodicFBM(u, v, rep*5, 3, seed^0x91ef)) *
		tlovrClamp01(ribBevel*0.7+tlovrSmoothstep(0.68, 0.86, sv)*0.6)

	wearAmt := opts.Wear
	sootMask := tlovrClamp01(bladeStreak*wearAmt*1.25) * (1.0 - slotMask)
	rustMask := tlovrClamp01(edgeRust*wearAmt*0.95) * (1.0 - slotMask)

	// Compose blade color.
	metalShade := tlovrLerpRGB(tlovrScaleRGB(baseCol, 0.82), highlightCol, tlovrClamp01(slopeTint*0.65+(spangle-0.5)*0.28+slatTone))
	metalShade = tlovrScaleRGB(metalShade, 0.96+0.08*brush)
	bladeCol := tlovrLerpRGB(metalShade, shadowCol, slotMask)

	// Mullion rib overrides slat height and sits proud of the louver blades.
	h := slatHeight + (spangle-0.5)*0.015*(1.0-slotMask)
	cavity := slatCavity
	col := bladeCol
	rough := tlovrLerp(0.34, 0.88, slotMask) + (spangle-0.5)*0.08

	if ribMask > 0.001 {
		ribH := 0.86 + 0.07*ribBevel + 0.05*rivetMask
		ribCol := tlovrScaleRGB(baseCol, 0.90+0.16*ribBevel+0.10*rivetMask)
		h = tlovrLerp(h, ribH, ribMask)
		// Crevice AO right beside the mullion flange.
		flangeAO := tlovrSmoothstep(ribHalfW*1.45, ribHalfW*0.95, ribDist) * (1.0 - ribMask) * 0.45
		cavity = tlovrLerp(tlovrClamp01(cavity+flangeAO), 0.12*(1.0-ribBevel), ribMask)
		col = tlovrLerpRGB(col, ribCol, ribMask)
		rough = tlovrLerp(rough, 0.38-0.06*rivetMask, ribMask)
		microNY = tlovrLerp(microNY, 0.0, ribMask)
	}

	// Apply exhaust soot and edge rust weathering.
	col = tlovrLerpRGB(col, sootCol, sootMask*0.72)
	col = tlovrLerpRGB(col, rustCol, rustMask*0.68)
	rough = tlovrLerp(rough, 0.86, sootMask*0.75)
	rough = tlovrLerp(rough, 0.82, rustMask*0.80)
	h -= rustMask * 0.025

	microNX := (brush - 0.5) * 0.05 * (1.0 - slotMask)

	return tlovrSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX,
		microNY:   microNY,
	}
}

// tlovrEvalShutter synthesizes painted wooden plantation window shutters with beveled
// horizontal wood slats, periodic side stiles, central tilt-rod rail, wood-grain micro-normals,
// and chipped-paint wear.
func tlovrEvalShutter(u, v float64, opts tlovrOptions, seed uint64) tlovrSample {
	rep := opts.Repeat
	repF := float64(rep)

	paintCol := tlovrRGB{0.29, 0.44, 0.39}
	if opts.HasTint {
		paintCol = opts.TintRGB
	}
	paintLight := tlovrScaleRGB(paintCol, 1.20)
	bareWood := tlovrRGB{0.56, 0.42, 0.29}
	darkWood := tlovrRGB{0.34, 0.24, 0.16}
	gapShadow := tlovrRGB{0.07, 0.08, 0.075}
	stapleMetal := tlovrRGB{0.58, 0.56, 0.52}

	// Periodic vertical side stiles at u = 0 / 1.
	stileDist := math.Min(u, 1.0-u)
	stileHalfW := 0.085
	stileMask := 1.0 - tlovrSmoothstep(stileHalfW*0.82, stileHalfW, stileDist)
	stileChamfer := 1.0 - tlovrSmoothstep(stileHalfW*0.58, stileHalfW*0.95, stileDist)

	// Central vertical wooden tilt-rod at u = 0.5.
	rodDist := math.Abs(u - 0.5)
	rodHalfW := 0.038
	rodMask := 1.0 - tlovrSmoothstep(rodHalfW*0.78, rodHalfW, rodDist)
	rodCurve := 0.0
	if rodDist < rodHalfW {
		rn := rodDist / rodHalfW
		rodCurve = math.Sqrt(math.Max(0.0, 1.0-rn*rn))
	}

	// Horizontal beveled wooden slats repeating rep times in V.
	gv := v * repF
	slatIdx := int(math.Floor(gv)) % rep
	sv := gv - math.Floor(gv)
	slatTone := (tlovrHash1(uint64(slatIdx), seed^0x44b1) - 0.5) * 0.07
	slatPhase := tlovrHash1(uint64(slatIdx), seed^0x88d3)

	// Slat profile:
	// [0.00, 0.18): shadowed slot between slats
	// [0.18, 0.92): elliptical/beveled wooden louver blade
	// [0.92, 1.00): lower rounded bevel into shadow gap
	var slatH, slatCavity, gapMask, microNY float64
	if sv < 0.16 {
		t := sv / 0.16
		slatH = 0.08 + 0.06*t
		slatCavity = 0.92 - 0.10*t
		gapMask = 1.0
	} else if sv < 0.24 {
		t := (sv - 0.16) / 0.08
		s := tlovrSmoothstep(0, 1, t)
		slatH = tlovrLerp(0.14, 0.44, s)
		slatCavity = tlovrLerp(0.82, 0.36, s)
		gapMask = 1.0 - s
		microNY = -0.22 * (1.0 - s)
	} else if sv < 0.90 {
		t := (sv - 0.24) / 0.66
		// Gently crowned bullnose wooden louver slat tilted slightly outward.
		crown := math.Sin(t * math.Pi)
		slatH = 0.44 + 0.28*t + 0.10*crown
		slatCavity = 0.34 * math.Pow(1.0-t, 1.5)
		gapMask = 0.0
		microNY = 0.14 + 0.10*math.Cos(t*math.Pi)
	} else {
		t := (sv - 0.90) / 0.10
		s := tlovrSmoothstep(0, 1, t)
		slatH = tlovrLerp(0.72, 0.08, s)
		slatCavity = tlovrLerp(0.10, 0.92, s)
		gapMask = s
		microNY = -0.34 * (1.0 - s)
	}

	// Periodic wood grain: horizontal fibers on slats, vertical fibers on stiles & tilt-rod.
	slatGrainWarp := tlovrPeriodicNoise(u, math.Mod(v+slatPhase, 1.0), rep*2, seed^0x29c5) * 0.35
	slatGrain := 0.5 + 0.5*math.Sin((sv*9.0+slatGrainWarp*4.0+slatPhase*6.0)*math.Pi*2.0)
	slatFiber := tlovrPeriodicNoise(u, v, rep*4, seed^0x61a9)*0.5 + slatGrain*0.5

	vertGrainWarp := tlovrPeriodicNoise(u, v, rep*2, seed^0x55f1) * 0.35
	vertGrain := 0.5 + 0.5*math.Sin((u*28.0+vertGrainWarp*5.0)*math.Pi*2.0)
	vertFiber := tlovrPeriodicNoise(u, v, rep*3, seed^0x7b33)*0.5 + vertGrain*0.5

	// Chipped paint wear concentrated along lower slat noses, stile inner edges, and tilt-rod.
	chipNoise := tlovrPeriodicFBM(u, v, rep*4, 3, seed^0xc3e7)
	edgeExposure := tlovrSmoothstep(0.72, 0.94, sv)*(1.0-gapMask)*0.65 +
		tlovrSmoothstep(stileHalfW*1.15, stileHalfW*0.70, stileDist)*stileMask*0.55 +
		rodCurve*rodMask*0.45
	chipThreshold := 1.0 - opts.Wear*0.62 - edgeExposure*opts.Wear*0.45
	chipMask := tlovrSmoothstep(chipThreshold-0.06, chipThreshold+0.05, chipNoise) * (1.0 - gapMask)

	// Start with slat surface.
	woodCol := tlovrLerpRGB(darkWood, bareWood, slatFiber)
	paintedSlat := tlovrLerpRGB(tlovrScaleRGB(paintCol, 0.86), paintLight, tlovrClamp01(0.35+0.45*sv+slatTone))
	paintedSlat = tlovrScaleRGB(paintedSlat, 0.95+0.09*slatFiber)
	col := tlovrLerpRGB(paintedSlat, woodCol, chipMask)
	col = tlovrLerpRGB(col, gapShadow, gapMask)

	h := slatH + (slatFiber-0.5)*0.022*(1.0-gapMask) - chipMask*0.028
	cavity := slatCavity
	rough := tlovrLerp(0.50, 0.78, chipMask)
	rough = tlovrLerp(rough, 0.90, gapMask)
	microNX := (slatFiber - 0.5) * 0.04 * (1.0 - gapMask)

	// Vertical stile framing on U edges.
	if stileMask > 0.001 {
		stileH := 0.80 + 0.08*stileChamfer + (vertFiber-0.5)*0.025 - chipMask*0.024
		stileWood := tlovrLerpRGB(darkWood, bareWood, vertFiber)
		stilePaint := tlovrScaleRGB(paintCol, 0.94+0.14*stileChamfer+0.08*(vertFiber-0.5))
		stileCol := tlovrLerpRGB(stilePaint, stileWood, chipMask)

		h = tlovrLerp(h, stileH, stileMask)
		stileCrevice := tlovrSmoothstep(stileHalfW*1.30, stileHalfW*0.92, stileDist) * (1.0 - stileMask) * 0.42
		cavity = tlovrLerp(tlovrClamp01(cavity+stileCrevice), 0.14*(1.0-stileChamfer), stileMask)
		col = tlovrLerpRGB(col, stileCol, stileMask)
		rough = tlovrLerp(rough, tlovrLerp(0.48, 0.76, chipMask), stileMask)
		microNX = tlovrLerp(microNX, (vertFiber-0.5)*0.07, stileMask)
		microNY = tlovrLerp(microNY, 0.0, stileMask)
	}

	// Central tilt-rod and metallic staple pins connecting each slat.
	if rodMask > 0.001 {
		rodH := 0.82 + 0.14*rodCurve + (vertFiber-0.5)*0.02 - chipMask*0.02
		rodWood := tlovrLerpRGB(darkWood, bareWood, vertFiber)
		rodPaint := tlovrScaleRGB(paintCol, 0.88+0.24*rodCurve+0.07*(vertFiber-0.5))
		rodCol := tlovrLerpRGB(rodPaint, rodWood, chipMask)

		// Small metallic staple pin on each slat center.
		pinMask := (1.0 - tlovrSmoothstep(0.012, 0.022, rodDist)) *
			(1.0 - tlovrSmoothstep(0.04, 0.07, math.Abs(sv-0.58)))
		rodCol = tlovrLerpRGB(rodCol, stapleMetal, pinMask*0.85)
		rodH += pinMask * 0.03

		h = tlovrLerp(h, rodH, rodMask)
		cavity = tlovrLerp(cavity, 0.22*(1.0-rodCurve), rodMask)
		col = tlovrLerpRGB(col, rodCol, rodMask)
		rough = tlovrLerp(rough, tlovrLerp(0.46, 0.30, pinMask), rodMask)
		microNX = tlovrLerp(microNX, ((u-0.5)/rodHalfW)*0.22, rodMask)
		microNY = tlovrLerp(microNY, 0.0, rodMask)
	} else {
		// Subtle drop shadow cast beside the central tilt-rod.
		rodShadow := tlovrSmoothstep(rodHalfW*1.85, rodHalfW, rodDist) * 0.35
		cavity = tlovrClamp01(cavity + rodShadow)
	}

	return tlovrSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX,
		microNY:   microNY,
	}
}

// tlovrEvalStamped synthesizes stamped sheet-metal machinery/server-rack cooling louvers
// arranged in staggered columns with curved hood blisters, brushed sheen, and recessed vents.
func tlovrEvalStamped(u, v float64, opts tlovrOptions, seed uint64) tlovrSample {
	rows := opts.Repeat
	cols := rows / 2
	if cols < 2 {
		cols = 2
	}
	if cols%2 != 0 {
		cols++
	}

	baseCol := tlovrRGB{0.44, 0.47, 0.51}
	if opts.HasTint {
		baseCol = opts.TintRGB
	}
	brushedHi := tlovrScaleRGB(baseCol, 1.28)
	scratchedEdge := tlovrScaleRGB(baseCol, 1.42)
	ventDark := tlovrRGB{0.045, 0.052, 0.062}
	grimeCol := tlovrRGB{0.14, 0.14, 0.13}

	// Brick-staggered columns of stamped blisters (strictly periodic in U and V).
	gu := u * float64(cols)
	colIdx := int(math.Floor(gu)) % cols
	lu := gu - math.Floor(gu) // 0..1 within column

	vOffset := 0.0
	if colIdx%2 == 1 {
		vOffset = 0.5 / float64(rows)
	}
	vShifted := math.Mod(v+vOffset, 1.0)
	gv := vShifted * float64(rows)
	rowIdx := int(math.Floor(gv)) % rows
	lv := gv - math.Floor(gv) // 0..1 within cell

	cellTone := (tlovrHash2(uint64(colIdx), uint64(rowIdx), seed^0x3377) - 0.5) * 0.04

	// Signed pill/arch coordinates centered in cell: lx in [-1, 1], ly in [0, 1].
	lx := (lu - 0.5) * 2.0
	// Horizontal arch envelope: pill width ~ 0.78 of cell width.
	halfW := 0.76
	absX := math.Abs(lx)
	// Rounded ends for the stamped hood blister.
	archX := 0.0
	if absX < halfW {
		nx := absX / halfW
		archX = math.Sqrt(math.Max(0.0, 1.0-math.Pow(nx, 3.0)))
	}

	// Vertical profile of stamped hood:
	// lv in [0.14, 0.74]: rising stamped blister dome peaking at the bottom hood lip (lv = 0.72)
	// lv in [0.74, 0.88]: sheared dark recessed vent opening underneath the hood
	// outside: flat sheet-metal enclosure face (h = 0.44)
	sheetH := 0.44
	h := sheetH
	cavity := 0.06
	ventMask := 0.0
	hoodMask := 0.0
	rimMask := 0.0
	microNX := 0.0
	microNY := 0.0

	if archX > 0.001 {
		if lv >= 0.14 && lv <= 0.74 {
			t := (lv - 0.14) / 0.60 // 0 at top weld, 1 at sheared hood mouth
			rise := math.Pow(tlovrSmoothstep(0.0, 1.0, t), 0.72)
			dome := archX * rise
			hoodMask = tlovrSmoothstep(0.04, 0.20, dome)
			h = sheetH + 0.46*dome
			// Subtle depression at top stamping fold, bright lip near mouth.
			rimMask = tlovrSmoothstep(0.75, 0.96, t) * tlovrSmoothstep(0.15, 0.55, archX)
			// Analytical curved blister normal hint.
			microNX = (lx / halfW) * 0.24 * rise * hoodMask
			microNY = 0.26 * archX * (1.0 - 0.35*t)
		} else if lv > 0.74 && lv <= 0.89 {
			// Sheared vent slot under the curved hood lip.
			vt := (lv - 0.74) / 0.15
			// Mouth narrows slightly toward the bottom corners following archX.
			mouthEnv := tlovrSmoothstep(0.12, 0.38, archX) * (1.0 - tlovrSmoothstep(0.72, 1.0, vt))
			ventMask = mouthEnv
			h = tlovrLerp(sheetH, 0.05, ventMask)
			cavity = tlovrLerp(0.10, 0.97, ventMask)
			microNY = -0.30 * ventMask
		}
	}

	// Faint enclosure panel seam near tile U/V borders for crisp industrial framing.
	borderU := math.Min(u, 1.0-u)
	borderV := math.Min(v, 1.0-v)
	seamDist := math.Min(borderU, borderV)
	seamMask := (1.0 - tlovrSmoothstep(0.004, 0.011, seamDist)) * (1.0 - hoodMask) * (1.0 - ventMask)
	h -= seamMask * 0.08
	cavity = tlovrClamp01(cavity + seamMask*0.45)

	// Brushed steel micro-texture (anisotropic horizontal streaks, strictly periodic).
	brushFine := tlovrPeriodicNoise(u, v*6.0, rows*4, seed^0x5a11)
	brushCoarse := tlovrPeriodicFBM(u, v, rows*2, 3, seed^0x9b22)
	brush := brushFine*0.65 + brushCoarse*0.35

	// Grime & dust streaks beneath each vent mouth and inside recessed seams.
	grimeField := tlovrPeriodicFBM(u, v, rows*3, 3, seed^0xe1c4)
	belowVent := tlovrSmoothstep(0.72, 0.98, lv) * tlovrSmoothstep(0.05, 0.45, archX) * (1.0 - ventMask)
	grimeMask := tlovrClamp01((belowVent*0.75+seamMask*0.8)*grimeField*opts.Wear*1.6) * (1.0 - ventMask)
	burnishMask := tlovrClamp01(rimMask * (0.45 + 0.55*opts.Wear))

	col := tlovrLerpRGB(tlovrScaleRGB(baseCol, 0.88), brushedHi, tlovrClamp01(0.35+0.45*brush+0.25*hoodMask+cellTone))
	col = tlovrLerpRGB(col, scratchedEdge, burnishMask*0.55)
	col = tlovrLerpRGB(col, grimeCol, grimeMask*0.72)
	col = tlovrLerpRGB(col, ventDark, ventMask)
	col = tlovrScaleRGB(col, 1.0-seamMask*0.35)

	rough := 0.30 + (1.0-brush)*0.12 - burnishMask*0.10 + grimeMask*0.42
	rough = tlovrLerp(rough, 0.90, ventMask)
	h += (brush - 0.5) * 0.012 * (1.0 - ventMask)

	return tlovrSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX + (brush-0.5)*0.03*(1.0-ventMask),
		microNY:   microNY,
	}
}

func tlovrPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tlovrPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tlovrPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := math.Mod(u, 1.0)
	if x < 0 {
		x += 1.0
	}
	y := math.Mod(v, 1.0)
	if y < 0 {
		y += 1.0
	}
	gx := x * pf
	gy := y * pf
	x0 := int(math.Floor(gx)) % period
	y0 := int(math.Floor(gy)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tlovrHash2(uint64(x0), uint64(y0), seed)
	n10 := tlovrHash2(uint64(x1), uint64(y0), seed)
	n01 := tlovrHash2(uint64(x0), uint64(y1), seed)
	n11 := tlovrHash2(uint64(x1), uint64(y1), seed)

	nx0 := tlovrLerp(n00, n10, sx)
	nx1 := tlovrLerp(n01, n11, sx)
	return tlovrLerp(nx0, nx1, sy)
}

func tlovrHash1(a, seed uint64) float64 {
	x := a*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9 ^ 0x94d049bb133111eb
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tlovrHash2(a, b, seed uint64) float64 {
	x := a*0x9e3779b97f4a7c15 ^ b*0x517cc1b727220a95 ^ seed*0xbf58476d1ce4e5b9
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tlovrSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tlovrColorDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tlovrColorDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tlovrColorDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tlovrWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tlovrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tlovrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlovrLerpRGB(a, b tlovrRGB, t float64) tlovrRGB {
	return tlovrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlovrScaleRGB(c tlovrRGB, s float64) tlovrRGB {
	return tlovrRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tlovrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlovrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tlovrToByte(v float64) uint8 {
	v = tlovrClamp01(v)
	return uint8(math.Round(v * 255.0))
}
