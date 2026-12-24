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
	tlnenDefaultStyle  = "natural"
	tlnenDefaultSize   = 512
	tlnenMinSize       = 32
	tlnenMaxSize       = 2048
	tlnenDefaultRepeat = 12
	tlnenMinRepeat     = 2
	tlnenMaxRepeat     = 64
	tlnenDefaultWear   = 0.20
	tlnenDefaultSeed   = int64(42)
)

var tlnenStyles = []string{"natural", "sailcloth", "damask"}

var TexlinenCommand = &clikit.Command{
	Name:    "texlinen",
	Summary: "Synthesize seamless procedural slubbed natural linen, canvas sailcloth, and woven damask fabric PBR maps",
	Define:  tlnenDefine,
}

type tlnenResult struct {
	clikit.Result
	tlnenReport
}

type tlnenReport struct {
	Output           string  `json:"output"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlnenOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tlnenRGB
	Wear    float64
	Seed    int64
}

type tlnenOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tlnenRGB struct {
	r, g, b float64
}

type tlnenMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tlnenSample struct {
	albedo    tlnenRGB
	height    float64
	roughness float64
	cavity    float64
	anisoX    float64
	anisoY    float64
}

func tlnenDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory, prefix, or primary albedo PNG `path` for seamless PBR maps (required)")
	fs.StringVar(&style, "style", tlnenDefaultStyle, "linen fabric `style` ("+strings.Join(tlnenStyles, ", ")+")")
	size := clikit.SizeVar(fs, tlnenDefaultSize, tlnenMinSize, tlnenMaxSize)
	fs.IntVar(&repeat, "repeat", tlnenDefaultRepeat, fmt.Sprintf("weave `repeat` count per tile (%d..%d)", tlnenMinRepeat, tlnenMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex dye tint applied to the fabric palette")
	fs.Float64Var(&wear, "wear", tlnenDefaultWear, "surface `wear`, fading, and patina intensity (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tlnenDefaultSeed, "deterministic integer `seed` for yarn slubs, weave variation, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex linen takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex linen requires -o <path>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tlnenIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tlnenStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tlnenCheckIntRange("repeat", repeat, tlnenMinRepeat, tlnenMaxRepeat); err != nil {
			return err
		}
		if err := tlnenCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		tintTrimmed := strings.TrimSpace(tint)
		var (
			hasTint bool
			tintRGB tlnenRGB
			tintOut string
		)
		if tintTrimmed != "" {
			parsed, norm, err := tlnenParseHexColor(tintTrimmed)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tintOut = norm
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		if !wearExplicit {
			wear = tlnenStyleDefaultWear(style)
		}

		opts := tlnenOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			TintHex: tintOut,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tlnenSynthesize(opts)
		paths := tlnenResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.albedo},
			{paths.normal, maps.normal},
			{paths.roughness, maps.roughness},
			{paths.ao, maps.ao},
			{paths.height, maps.height},
		}
		for _, item := range toWrite {
			if err := tlnenWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tlnenReport{
			Output:           paths.albedo,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.TintHex,
			Wear:             tlnenRound4(opts.Wear),
			Seed:             opts.Seed,
			MeanLuminance:    tlnenRound4(maps.meanLuminance),
			MeanRoughness:    tlnenRound4(maps.meanRoughness),
			MeanAO:           tlnenRound4(maps.meanAO),
			SeamlessEdgeDiff: tlnenRound4(maps.seamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tlnenResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texlinen"},
			tlnenReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlnenIsValidStyle(style string) bool {
	for _, s := range tlnenStyles {
		if style == s {
			return true
		}
	}
	return false
}

func tlnenStyleDefaultWear(style string) float64 {
	switch style {
	case "sailcloth":
		return 0.35
	case "damask":
		return 0.12
	default:
		return tlnenDefaultWear
	}
}

func tlnenCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlnenCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlnenParseHexColor(s string) (tlnenRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tlnenRGB{}, "", fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tlnenRGB{}, "", fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tlnenRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tlnenResolvePaths(outPrefix string) tlnenOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tlnenOutputPaths{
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
		if strings.HasSuffix(strings.ToLower(stem), "_albedo") {
			stem = stem[:len(stem)-len("_albedo")]
		}
	}
	return tlnenOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tlnenWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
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

func tlnenSynthesize(opts tlnenOptions) tlnenMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]tlnenRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			idx := y*w + x

			var s tlnenSample
			switch opts.Style {
			case "sailcloth":
				s = tlnenEvalSailcloth(u, v, opts)
			case "damask":
				s = tlnenEvalDamask(u, v, opts)
			default:
				s = tlnenEvalNatural(u, v, opts)
			}

			if opts.HasTint {
				s.albedo = tlnenApplyTint(s.albedo, opts.TintRGB)
			}

			heights[idx] = tlnenClamp01(s.height)
			anisoX[idx] = s.anisoX
			anisoY[idx] = s.anisoY
			albedoBuf[idx] = s.albedo
			roughBuf[idx] = tlnenClamp01(s.roughness)
			cavityBuf[idx] = tlnenClamp01(s.cavity)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "sailcloth":
		normalStrength = 3.1
	case "damask":
		normalStrength = 2.1
	}
	// Each axis spans one tile, so the slope along it scales with that side.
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

			// Periodic Sobel finite differences for strictly seamless tangent-space normals.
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

			// Blend subtle anisotropic thread-axis tilt into normal.
			nx := -dx + anisoX[idx]*0.10
			ny := -dy + anisoY[idx]*0.10
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tlnenToByte(nx*0.5 + 0.5),
				G: tlnenToByte(ny*0.5 + 0.5),
				B: tlnenToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion from inter-thread cavity and local height depression.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tlnenClamp01((localMean - hC) * 2.6)
			ao := tlnenClamp01(1.0 - cavityBuf[idx]*0.46 - crevice*0.24)
			aoByte := tlnenToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := tlnenToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := tlnenToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tlnenClamp01(c.r)
			gC := tlnenClamp01(c.g)
			bC := tlnenClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tlnenToByte(rC),
				G: tlnenToByte(gC),
				B: tlnenToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return tlnenMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		seamlessEdgeDiff: tlnenSeamlessEdgeDiff(albedoImg),
	}
}

// tlnenEvalNatural synthesizes classic unbleached flax linen plain weave with
// organic slubbed yarn-thickness variations, gentle cross-thread undulations,
// soft matte roughness, and delicate inter-thread ambient occlusion.
func tlnenEvalNatural(u, v float64, opts tlnenOptions) tlnenSample {
	seed := uint64(opts.Seed) ^ 0x51a3f291c8b7e401
	threads := opts.Repeat * 2 // even count ensures periodic plain weave (ix+iy)&1
	tf := float64(threads)

	// Gentle periodic cross-thread undulation so yarns weave organically.
	warpWander := (tlnenPeriodicFBM(u, v, 2, 3, 2, seed+11) - 0.5) * 0.26 / tf
	weftWander := (tlnenPeriodicFBM(u, v, 3, 2, 2, seed+23) - 0.5) * 0.26 / tf
	uw := tlnenWrap01(u + warpWander)
	vw := tlnenWrap01(v + weftWander)

	gu := tlnenWrap01(uw+0.5/tf) * tf
	gv := tlnenWrap01(vw+0.5/tf) * tf
	ix := int(math.Floor(gu)) % threads
	iy := int(math.Floor(gv)) % threads
	fu := gu - math.Floor(gu)
	fv := gv - math.Floor(gv)

	// Per-yarn slubbing: organic thickness swells along each flax strand.
	warpSlubFreq := tlnenMaxInt(2, opts.Repeat/2)
	weftSlubFreq := tlnenMaxInt(2, opts.Repeat/2)
	warpSlub := tlnenPeriodic1D(v, warpSlubFreq, seed^uint64(ix*977+31))
	warpKnot := math.Pow(tlnenPeriodic1D(v, warpSlubFreq*2, seed^uint64(ix*1301+73)), 3.2)
	weftSlub := tlnenPeriodic1D(u, weftSlubFreq, seed^uint64(iy*1013+59))
	weftKnot := math.Pow(tlnenPeriodic1D(u, weftSlubFreq*2, seed^uint64(iy*1453+97)), 3.2)

	warpHalfW := 0.35 + 0.08*warpSlub + 0.06*warpKnot
	weftHalfW := 0.35 + 0.08*weftSlub + 0.06*weftKnot

	du := math.Abs(fu - 0.5)
	dv := math.Abs(fv - 0.5)

	warpProfile := tlnenYarnProfile(du, warpHalfW)
	weftProfile := tlnenYarnProfile(dv, weftHalfW)

	// Plain weave over/under phase: warp over weft when (ix+iy) is even.
	warpOver := ((ix + iy) & 1) == 0
	var warpArch, weftArch float64
	if warpOver {
		warpArch = 0.55 + 0.45*math.Sin(fv*math.Pi)
		weftArch = 0.28 + 0.22*(1.0-math.Sin(fu*math.Pi))
	} else {
		weftArch = 0.55 + 0.45*math.Sin(fu*math.Pi)
		warpArch = 0.28 + 0.22*(1.0-math.Sin(fv*math.Pi))
	}

	// Micro-ply twist along each yarn.
	warpTwist := 0.5 + 0.5*math.Sin((fv*3.0+(fu-0.5)*2.0)*2.0*math.Pi)
	weftTwist := 0.5 + 0.5*math.Sin((fu*3.0+(fv-0.5)*2.0)*2.0*math.Pi)

	warpH := warpProfile * (warpArch + 0.14*warpKnot + 0.04*warpTwist)
	weftH := weftProfile * (weftArch + 0.14*weftKnot + 0.04*weftTwist)

	// Macro cloth ripple & subtle laundering softness.
	macroDrape := (tlnenPeriodicFBM(u, v, 2, 2, 3, seed+101) - 0.5) * 0.07
	microFuzz := (tlnenPeriodicFBM(u, v, threads*2, threads*2, 2, seed+149) - 0.5) * 0.06

	// Unbleached flax linen palette.
	warpBase := tlnenRGB{0.81, 0.75, 0.65}
	weftBase := tlnenRGB{0.77, 0.70, 0.59}
	slubDark := tlnenRGB{0.58, 0.50, 0.39}
	slubLight := tlnenRGB{0.88, 0.83, 0.74}
	gapColor := tlnenRGB{0.44, 0.38, 0.30}

	warpTone := (tlnenHashFloat(uint64(ix), 17, seed+211) - 0.5) * 0.09
	weftTone := (tlnenHashFloat(uint64(iy), 29, seed+223) - 0.5) * 0.09

	var col tlnenRGB
	var h, rough, cavity, ax, ay float64

	gapCol := tlnenScaleRGB(gapColor, 0.92+0.16*tlnenPeriodicNoise(u, v, threads, threads, seed+331))
	if warpH >= weftH {
		blend := tlnenSmoothstep(0.02, 0.16, warpH)
		yarnCol := tlnenScaleRGB(warpBase, 1.0+warpTone)
		// Slub knots can be slightly darker raw flax shive or lighter thick fibers.
		if tlnenHashFloat(uint64(ix), uint64(iy), seed+307) > 0.45 {
			yarnCol = tlnenLerpRGB(yarnCol, slubLight, warpKnot*0.55)
		} else {
			yarnCol = tlnenLerpRGB(yarnCol, slubDark, warpKnot*0.65)
		}
		yarnCol = tlnenScaleRGB(yarnCol, 0.92+0.12*warpProfile+0.04*warpTwist)
		col = tlnenLerpRGB(gapCol, yarnCol, blend)
		h = tlnenLerp(0.08+macroDrape*0.5, 0.18+0.72*warpH+macroDrape+microFuzz*0.4, blend)
		rough = tlnenLerp(0.96, 0.84-0.07*warpProfile-0.04*warpKnot+microFuzz*0.5, blend)
		cavity = tlnenLerp(0.95, (1.0-warpProfile*warpArch)*0.65, blend)
		ax = (fu - 0.5) * 1.4 * blend
		ay = 0.15 * (warpTwist - 0.5) * blend
	} else {
		blend := tlnenSmoothstep(0.02, 0.16, weftH)
		yarnCol := tlnenScaleRGB(weftBase, 1.0+weftTone)
		if tlnenHashFloat(uint64(iy), uint64(ix), seed+311) > 0.45 {
			yarnCol = tlnenLerpRGB(yarnCol, slubLight, weftKnot*0.55)
		} else {
			yarnCol = tlnenLerpRGB(yarnCol, slubDark, weftKnot*0.65)
		}
		yarnCol = tlnenScaleRGB(yarnCol, 0.91+0.12*weftProfile+0.04*weftTwist)
		col = tlnenLerpRGB(gapCol, yarnCol, blend)
		h = tlnenLerp(0.08+macroDrape*0.5, 0.18+0.72*weftH+macroDrape+microFuzz*0.4, blend)
		rough = tlnenLerp(0.96, 0.86-0.06*weftProfile-0.04*weftKnot+microFuzz*0.5, blend)
		cavity = tlnenLerp(0.95, (1.0-weftProfile*weftArch)*0.68, blend)
		ax = 0.15 * (weftTwist - 0.5) * blend
		ay = (fv - 0.5) * 1.4 * blend
	}

	// Apply organic wear: gentle sun-fading, fiber pilling roughness, and soft blotches.
	if opts.Wear > 0 {
		wearPatch := tlnenPeriodicFBM(u, v, 3, 3, 3, seed+409)
		fade := tlnenSmoothstep(0.42, 0.82, wearPatch) * opts.Wear
		fadedColor := tlnenRGB{0.89, 0.86, 0.79}
		col = tlnenLerpRGB(col, fadedColor, fade*0.36)
		rough = tlnenClamp01(rough + opts.Wear*(0.06+0.08*wearPatch))
		h += (wearPatch - 0.5) * 0.04 * opts.Wear
	}

	return tlnenSample{
		albedo:    col,
		height:    h,
		roughness: tlnenClamp(rough, 0.62, 0.98),
		cavity:    cavity,
		anisoX:    ax,
		anisoY:    ay,
	}
}

// tlnenEvalSailcloth synthesizes heavy nautical canvas duck and medieval banner
// cloth with tight high-tension double-thread weave, stitched vertical panel
// seams, and salt-weathered patina.
func tlnenEvalSailcloth(u, v float64, opts tlnenOptions) tlnenSample {
	seed := uint64(opts.Seed) ^ 0x2c9e71ab40d5f613
	// Double-thread basket weave: 4 yarns per repeat, grouped in tight pairs.
	threads := opts.Repeat * 4
	tf := float64(threads)

	// Minimal tension warp (canvas is tightly stretched).
	uw := tlnenWrap01(u + (tlnenPeriodicNoise(u, v, 4, 4, seed+13)-0.5)*0.08/tf)
	vw := tlnenWrap01(v + (tlnenPeriodicNoise(u, v, 4, 4, seed+29)-0.5)*0.08/tf)

	gu := tlnenWrap01(uw+0.5/tf) * tf
	gv := tlnenWrap01(vw+0.5/tf) * tf
	ix := int(math.Floor(gu)) % threads
	iy := int(math.Floor(gv)) % threads
	fu := gu - math.Floor(gu)
	fv := gv - math.Floor(gv)

	// Pair indices for 2x2 basket duck weave.
	px := ix / 2
	py := iy / 2
	warpOver := ((px + py) & 1) == 0

	// Tight cylindrical yarn profiles (minimal inter-thread gaps).
	du := math.Abs(fu - 0.5)
	dv := math.Abs(fv - 0.5)
	warpProfile := tlnenYarnProfile(du, 0.46)
	weftProfile := tlnenYarnProfile(dv, 0.46)

	// Smooth over/under phase spanning the 2-thread pair width.
	pairU := (float64(ix%2) + fu) * 0.5
	pairV := (float64(iy%2) + fv) * 0.5
	var warpArch, weftArch float64
	if warpOver {
		warpArch = 0.60 + 0.40*math.Sin(pairV*math.Pi)
		weftArch = 0.30 + 0.18*(1.0-math.Sin(pairU*math.Pi))
	} else {
		weftArch = 0.60 + 0.40*math.Sin(pairU*math.Pi)
		warpArch = 0.30 + 0.18*(1.0-math.Sin(pairV*math.Pi))
	}

	// Subtle heavy canvas ply twist.
	warpTwist := 0.5 + 0.5*math.Sin((fv*2.0+(fu-0.5)*1.5)*2.0*math.Pi)
	weftTwist := 0.5 + 0.5*math.Sin((fu*2.0+(fv-0.5)*1.5)*2.0*math.Pi)

	warpH := warpProfile * (warpArch + 0.04*warpTwist)
	weftH := weftProfile * (weftArch + 0.04*weftTwist)

	canvasWarp := tlnenRGB{0.79, 0.74, 0.63}
	canvasWeft := tlnenRGB{0.74, 0.69, 0.58}
	canvasGap := tlnenRGB{0.42, 0.38, 0.31}

	warpVar := (tlnenHashFloat(uint64(ix), 41, seed+103) - 0.5) * 0.06
	weftVar := (tlnenHashFloat(uint64(iy), 53, seed+107) - 0.5) * 0.06

	var col tlnenRGB
	var h, rough, cavity, ax, ay float64

	if warpH >= weftH {
		blend := tlnenSmoothstep(0.02, 0.14, warpH)
		yarnCol := tlnenScaleRGB(canvasWarp, 0.94+warpVar+0.10*warpProfile)
		col = tlnenLerpRGB(canvasGap, yarnCol, blend)
		h = tlnenLerp(0.12, 0.22+0.58*warpH, blend)
		rough = tlnenLerp(0.94, 0.78-0.06*warpProfile, blend)
		cavity = tlnenLerp(0.88, (1.0-warpProfile*warpArch)*0.55, blend)
		ax = (fu - 0.5) * 1.2 * blend
		ay = 0.08 * (warpTwist - 0.5) * blend
	} else {
		blend := tlnenSmoothstep(0.02, 0.14, weftH)
		yarnCol := tlnenScaleRGB(canvasWeft, 0.93+weftVar+0.10*weftProfile)
		col = tlnenLerpRGB(canvasGap, yarnCol, blend)
		h = tlnenLerp(0.12, 0.22+0.58*weftH, blend)
		rough = tlnenLerp(0.94, 0.80-0.06*weftProfile, blend)
		cavity = tlnenLerp(0.88, (1.0-weftProfile*weftArch)*0.58, blend)
		ax = 0.08 * (weftTwist - 0.5) * blend
		ay = (fv - 0.5) * 1.2 * blend
	}

	// Stitched vertical panel seams (2 periodic lap seams per tile at u = 0.25 and u = 0.75).
	seamDist := tlnenMin(tlnenWrapDist(u, 0.25), tlnenWrapDist(u, 0.75))
	seamHalfW := 0.024
	if seamDist < seamHalfW*1.8 {
		// Folded lap-seam step ridge with gentle edge bevel.
		ridge := 1.0 - tlnenSmoothstep(seamHalfW*0.75, seamHalfW*1.35, seamDist)
		h += ridge * 0.14

		// Recessed groove right along the fold edge.
		edgeGroove := math.Exp(-math.Pow((seamDist-seamHalfW*0.92)/(seamHalfW*0.18), 2.0))
		h -= edgeGroove * 0.11
		cavity = tlnenClamp01(cavity + edgeGroove*0.52)
		col = tlnenLerpRGB(col, tlnenRGB{0.50, 0.44, 0.35}, edgeGroove*0.38)

		// Twin parallel lock-stitch lines inside the lap seam.
		stitchLineDist := math.Abs(seamDist - seamHalfW*0.44)
		stitchCount := float64(tlnenMaxInt(8, opts.Repeat*2))
		sv := v * stitchCount
		sf := sv - math.Floor(sv)
		stitchDash := tlnenSmoothstep(0.16, 0.26, sf) * (1.0 - tlnenSmoothstep(0.74, 0.84, sf))
		stitchWidth := math.Exp(-math.Pow(stitchLineDist/0.0026, 2.0))
		stitchMask := stitchDash * stitchWidth

		// Subtle pinhole at stitch entry/exit.
		holeMask := (math.Exp(-math.Pow((sf-0.16)/0.07, 2.0)) + math.Exp(-math.Pow((sf-0.84)/0.07, 2.0))) *
			math.Exp(-math.Pow(stitchLineDist/0.0035, 2.0))

		if stitchMask > 0.01 {
			stitchColor := tlnenRGB{0.71, 0.62, 0.47}
			h = tlnenLerp(h, 0.94, stitchMask*0.75)
			col = tlnenLerpRGB(col, stitchColor, stitchMask*0.85)
			rough = tlnenLerp(rough, 0.72, stitchMask*0.6)
			cavity *= (1.0 - stitchMask*0.5)
		}
		if holeMask > 0.02 {
			h -= holeMask * 0.09
			cavity = tlnenClamp01(cavity + holeMask*0.45)
			col = tlnenScaleRGB(col, 1.0-holeMask*0.22)
		}
	}

	// Salt-weathered patina, water-line stains, and sun-bleached highlights.
	saltNoise := tlnenPeriodicFBM(u, v, 3, 2, 4, seed+503)
	waterStain := tlnenPeriodicFBM(u, v, 2, 3, 3, seed+547)
	patina := tlnenSmoothstep(0.54, 0.82, saltNoise) * (0.25 + 0.75*opts.Wear)
	stain := tlnenSmoothstep(0.48, 0.78, waterStain) * opts.Wear

	saltColor := tlnenRGB{0.89, 0.87, 0.81}
	stainColor := tlnenRGB{0.62, 0.56, 0.45}
	col = tlnenLerpRGB(col, stainColor, stain*0.32)
	col = tlnenLerpRGB(col, saltColor, patina*0.38)
	rough = tlnenClamp01(rough + patina*0.12 - stain*0.04 + opts.Wear*0.04)

	// Gentle wind-billow canvas undulation.
	h += (tlnenPeriodicFBM(u, v, 2, 2, 2, seed+601) - 0.5) * 0.05

	return tlnenSample{
		albedo:    col,
		height:    h,
		roughness: tlnenClamp(rough, 0.58, 0.98),
		cavity:    cavity,
		anisoX:    ax,
		anisoY:    ay,
	}
}

// tlnenEvalDamask synthesizes woven jacquard/tablecloth linen featuring subtle
// satin-vs-matte tonal geometric trellis weave contrast and crisp fine thread
// micro-normals.
func tlnenEvalDamask(u, v float64, opts tlnenOptions) tlnenSample {
	seed := uint64(opts.Seed) ^ 0x7e4c19d03b8a6251
	// Fine combed linen threads: 4 yarns per repeat (multiple of 4 for 4-shaft satin).
	threads := opts.Repeat * 4
	tf := float64(threads)

	gu := tlnenWrap01(u+0.5/tf) * tf
	gv := tlnenWrap01(v+0.5/tf) * tf
	ix := int(math.Floor(gu)) % threads
	iy := int(math.Floor(gv)) % threads
	fu := gu - math.Floor(gu)
	fv := gv - math.Floor(gv)

	// Geometric trellis & quatrefoil medallion damask mask (exact integer period).
	motifCells := tlnenMaxInt(1, opts.Repeat/3)
	mf := float64(motifCells)
	mu := tlnenWrap01(u*mf) - 0.5 // [-0.5, 0.5)
	mv := tlnenWrap01(v*mf) - 0.5 // [-0.5, 0.5)
	amU := math.Abs(mu)
	amV := math.Abs(mv)

	// Outer diamond trellis lattice band.
	diamond := amU + amV // 0 at center, 0.5 at edge midpoints, 1.0 at corners
	trellisBand := math.Exp(-math.Pow((diamond-0.50)/0.055, 2.0))
	innerDiamond := math.Exp(-math.Pow((diamond-0.32)/0.032, 2.0))

	// Central woven quatrefoil / rosette medallion inside each trellis cell.
	rad := math.Hypot(mu, mv)
	ang := math.Atan2(mv, mu)
	petalR := 0.16 + 0.055*math.Cos(4.0*ang)
	medallion := 1.0 - tlnenSmoothstep(petalR-0.018, petalR+0.018, rad)
	centerDot := 1.0 - tlnenSmoothstep(0.042, 0.058, rad)
	medallion = tlnenClamp01(medallion - centerDot*0.65)

	// Corner fleur accent (periodic across tile corners).
	cornerRad := math.Hypot(0.5-amU, 0.5-amV)
	cornerAccent := 1.0 - tlnenSmoothstep(0.095, 0.125, cornerRad)

	// Continuous damask pattern mask: 1 = warp-faced satin motif, 0 = weft-faced matte ground.
	satinMask := tlnenClamp01(tlnenMax(tlnenMax(trellisBand, innerDiamond*0.92), tlnenMax(medallion, cornerAccent)))
	isSatin := satinMask >= 0.45

	du := math.Abs(fu - 0.5)
	dv := math.Abs(fv - 0.5)
	warpProfile := tlnenYarnProfile(du, 0.44)
	weftProfile := tlnenYarnProfile(dv, 0.44)

	// 4-shaft satin float weave vs weft-faced matte weave.
	// In warp-faced satin, warp floats over 3 consecutive picks and tucks under 1.
	// In weft-faced ground, weft floats over 3 consecutive ends and tucks under 1.
	var warpArch, weftArch float64
	if isSatin {
		tuck := ((ix + 2*iy) % 4) == 0
		if tuck {
			warpArch = 0.28
			weftArch = 0.74 + 0.16*math.Sin(fu*math.Pi)
		} else {
			warpArch = 0.78 + 0.20*math.Sin(fv*math.Pi)
			weftArch = 0.24
		}
	} else {
		tuck := ((iy + 2*ix) % 4) == 0
		if tuck {
			weftArch = 0.28
			warpArch = 0.72 + 0.16*math.Sin(fv*math.Pi)
		} else {
			weftArch = 0.76 + 0.20*math.Sin(fu*math.Pi)
			warpArch = 0.24
		}
	}

	warpH := warpProfile * warpArch
	weftH := weftProfile * weftArch

	// Subtle ivory/champagne damask palette where sheen and weave direction drive contrast.
	satinWarpCol := tlnenRGB{0.91, 0.88, 0.82}
	matteWeftCol := tlnenRGB{0.83, 0.79, 0.72}
	valleyCol := tlnenRGB{0.67, 0.63, 0.56}

	yarnNoise := (tlnenHashFloat(uint64(ix), uint64(iy), seed+701) - 0.5) * 0.03
	fineSheen := tlnenPeriodicFBM(u, v, motifCells*2, motifCells*2, 2, seed+733)

	var col tlnenRGB
	var h, rough, cavity, ax, ay float64

	if warpH >= weftH {
		blend := tlnenSmoothstep(0.02, 0.14, warpH)
		baseCol := tlnenLerpRGB(matteWeftCol, satinWarpCol, 0.55+0.45*satinMask)
		yarnCol := tlnenScaleRGB(baseCol, 0.95+yarnNoise+0.07*warpProfile)
		col = tlnenLerpRGB(valleyCol, yarnCol, blend)
		h = tlnenLerp(0.14, 0.24+0.62*warpH+satinMask*0.07, blend)
		rough = tlnenLerp(0.90, tlnenLerp(0.76, 0.42, satinMask)-0.04*warpProfile, blend)
		cavity = tlnenLerp(0.82, (1.0-warpProfile*warpArch)*0.42, blend)
		ax = (fu - 0.5) * 1.5 * blend
		ay = 0.18 * satinMask * blend
	} else {
		blend := tlnenSmoothstep(0.02, 0.14, weftH)
		baseCol := tlnenLerpRGB(matteWeftCol, satinWarpCol, 0.20+0.35*satinMask)
		yarnCol := tlnenScaleRGB(baseCol, 0.94+yarnNoise+0.07*weftProfile)
		col = tlnenLerpRGB(valleyCol, yarnCol, blend)
		h = tlnenLerp(0.14, 0.22+0.60*weftH+satinMask*0.04, blend)
		rough = tlnenLerp(0.90, tlnenLerp(0.81, 0.52, satinMask)-0.04*weftProfile, blend)
		cavity = tlnenLerp(0.82, (1.0-weftProfile*weftArch)*0.46, blend)
		ax = -0.18 * (1.0 - satinMask) * blend
		ay = (fv - 0.5) * 1.5 * blend
	}

	// Crisp border bevel where satin weave transitions to matte ground.
	edgeHighlight := satinMask * (1.0 - satinMask) * 4.0
	h += edgeHighlight * 0.03
	col = tlnenScaleRGB(col, 0.985+0.03*fineSheen)

	// Gentle wear: softens satin luster and adds faint vintage linen patina.
	if opts.Wear > 0 {
		age := tlnenPeriodicFBM(u, v, 2, 2, 3, seed+811)
		vintage := tlnenRGB{0.84, 0.79, 0.69}
		col = tlnenLerpRGB(col, vintage, age*opts.Wear*0.28)
		rough = tlnenClamp01(rough + opts.Wear*(0.10+0.08*age))
	}

	return tlnenSample{
		albedo:    col,
		height:    h,
		roughness: tlnenClamp(rough, 0.34, 0.96),
		cavity:    cavity,
		anisoX:    ax,
		anisoY:    ay,
	}
}

func tlnenYarnProfile(dist, halfWidth float64) float64 {
	if dist >= halfWidth || halfWidth <= 0 {
		return 0
	}
	t := dist / halfWidth
	// Rounded lenticular yarn cross-section with soft edge falloff.
	return math.Pow(math.Cos(t*math.Pi*0.5), 0.72)
}

func tlnenApplyTint(base, tint tlnenRGB) tlnenRGB {
	// Preserve luminance variation and shadow structure while dyeing the fabric.
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	// Normalize against typical linen midtone (~0.76) so dye color reads accurately.
	scale := luma / 0.76
	dyed := tlnenRGB{
		r: tint.r * scale,
		g: tint.g * scale,
		b: tint.b * scale,
	}
	// Blend 85% dyed with 15% raw fiber warmth for natural textile realism.
	return tlnenLerpRGB(base, dyed, 0.85)
}

func tlnenPeriodic1D(t float64, freq int, seed uint64) float64 {
	if freq < 1 {
		freq = 1
	}
	x := tlnenWrap01(t) * float64(freq)
	i0 := int(math.Floor(x)) % freq
	i1 := (i0 + 1) % freq
	f := x - math.Floor(x)
	u := f * f * (3.0 - 2.0*f)
	v0 := tlnenHashFloat(uint64(i0), 0, seed)
	v1 := tlnenHashFloat(uint64(i1), 0, seed)
	return tlnenLerp(v0, v1, u)
}

func tlnenPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := tlnenWrap01(u) * float64(freqX)
	y := tlnenWrap01(v) * float64(freqY)
	x0 := int(math.Floor(x)) % freqX
	y0 := int(math.Floor(y)) % freqY
	x1 := (x0 + 1) % freqX
	y1 := (y0 + 1) % freqY
	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tlnenHashFloat(uint64(x0), uint64(y0), seed)
	n10 := tlnenHashFloat(uint64(x1), uint64(y0), seed)
	n01 := tlnenHashFloat(uint64(x0), uint64(y1), seed)
	n11 := tlnenHashFloat(uint64(x1), uint64(y1), seed)

	nx0 := tlnenLerp(n00, n10, sx)
	nx1 := tlnenLerp(n01, n11, sx)
	return tlnenLerp(nx0, nx1, sy)
}

func tlnenPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	fx := baseFreqX
	fy := baseFreqY
	for i := 0; i < octaves; i++ {
		sum += amp * tlnenPeriodicNoise(u, v, fx, fy, seed+uint64(i)*1009)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tlnenHashFloat(x, y, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ y*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tlnenSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		iL := img.PixOffset(b.Min.X, b.Min.Y+y)
		iR := img.PixOffset(b.Max.X-1, b.Min.Y+y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(b.Min.X+x, b.Min.Y)
		iB := img.PixOffset(b.Min.X+x, b.Max.Y-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tlnenWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	if v >= 1.0 {
		v = 0
	}
	return v
}

func tlnenWrapDist(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 0.5 {
		d = 1.0 - d
	}
	return d
}

func tlnenSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlnenClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tlnenLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlnenLerpRGB(a, b tlnenRGB, t float64) tlnenRGB {
	return tlnenRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlnenScaleRGB(c tlnenRGB, s float64) tlnenRGB {
	return tlnenRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tlnenClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tlnenClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlnenToByte(v float64) uint8 {
	v = tlnenClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tlnenRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tlnenMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func tlnenMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func tlnenMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
