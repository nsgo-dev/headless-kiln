package texd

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
	tdnmtDefaultStyle  = "indigo"
	tdnmtDefaultSize   = 512
	tdnmtMinSize       = 16
	tdnmtMaxSize       = 4096
	tdnmtDefaultRepeat = 4
	tdnmtMinRepeat     = 1
	tdnmtMaxRepeat     = 64
	tdnmtDefaultWear   = 0.25
	tdnmtMinWear       = 0.0
	tdnmtMaxWear       = 1.0
	tdnmtDefaultSeed   = int64(42)
)

var tdnmtStyleOrder = []string{"indigo", "stonewash", "charcoal"}

var TexdenimtwillCommand = &clikit.Command{
	Name:    "texdenimtwill",
	Summary: "Synthesize seamless procedural denim twill fabric PBR textures (raw indigo, stone-washed, heavy charcoal workwear, raw selvedge, faded stonewash, and duck canvas)",
	Define:  tdnmtDefine,
}

type tdnmtRGB struct {
	r, g, b float64
}

type tdnmtStyleSpec struct {
	name           string
	warpDark       tdnmtRGB
	warpLight      tdnmtRGB
	weftColor      tdnmtRGB
	creviceColor   tdnmtRGB
	fadeColor      tdnmtRGB
	stitchColor    tdnmtRGB
	baseRoughness  float64
	wearBase       float64
	slubStrength   float64
	reliefDepth    float64
	normalStrength float64
	aoStrength     float64
	hasWhiskering  bool
	hasTopstitch   bool
	chalkFade      bool
}

var tdnmtStyles = map[string]tdnmtStyleSpec{
	"indigo": {
		name:           "indigo",
		warpDark:       tdnmtRGB{0.085, 0.145, 0.275},
		warpLight:      tdnmtRGB{0.150, 0.245, 0.430},
		weftColor:      tdnmtRGB{0.845, 0.815, 0.750},
		creviceColor:   tdnmtRGB{0.045, 0.075, 0.150},
		fadeColor:      tdnmtRGB{0.460, 0.560, 0.700},
		stitchColor:    tdnmtRGB{0.780, 0.490, 0.190},
		baseRoughness:  0.84,
		wearBase:       0.06,
		slubStrength:   0.38,
		reliefDepth:    0.82,
		normalStrength: 3.1,
		aoStrength:     0.58,
		hasWhiskering:  false,
		hasTopstitch:   false,
		chalkFade:      false,
	},
	"stonewash": {
		name:           "stonewash",
		warpDark:       tdnmtRGB{0.235, 0.350, 0.515},
		warpLight:      tdnmtRGB{0.440, 0.575, 0.735},
		weftColor:      tdnmtRGB{0.915, 0.900, 0.865},
		creviceColor:   tdnmtRGB{0.145, 0.220, 0.345},
		fadeColor:      tdnmtRGB{0.785, 0.835, 0.890},
		stitchColor:    tdnmtRGB{0.845, 0.485, 0.165},
		baseRoughness:  0.86,
		wearBase:       0.42,
		slubStrength:   0.46,
		reliefDepth:    0.76,
		normalStrength: 2.8,
		aoStrength:     0.52,
		hasWhiskering:  true,
		hasTopstitch:   true,
		chalkFade:      false,
	},
	"charcoal": {
		name:           "charcoal",
		warpDark:       tdnmtRGB{0.095, 0.102, 0.115},
		warpLight:      tdnmtRGB{0.165, 0.175, 0.192},
		weftColor:      tdnmtRGB{0.265, 0.272, 0.285},
		creviceColor:   tdnmtRGB{0.048, 0.052, 0.060},
		fadeColor:      tdnmtRGB{0.415, 0.425, 0.445},
		stitchColor:    tdnmtRGB{0.340, 0.345, 0.355},
		baseRoughness:  0.88,
		wearBase:       0.14,
		slubStrength:   0.32,
		reliefDepth:    0.92,
		normalStrength: 3.5,
		aoStrength:     0.64,
		hasWhiskering:  false,
		hasTopstitch:   false,
		chalkFade:      true,
	},
}

type tdnmtOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tdnmtRGB
	Wear    float64
	Seed    int64
}

type tdnmtMaps struct {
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

type tdnmtReport struct {
	OutDir           string  `json:"outDir"`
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

type tdnmtResult struct {
	clikit.Result
	tdnmtReport
}

func tdnmtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tdnmtDefaultStyle, "denim twill fabric `style` ("+strings.Join(tdnmtStyleOrder, ", ")+"), or the dyed fabrics "+strings.Join(tdnmfStyleNames, ", ")+", which write -o as a PNG path, prefix or directory")
	size := clikit.SizeVar(fs, tdnmtDefaultSize, tdnmtMinSize, tdnmtMaxSize)
	fs.IntVar(&repeat, "repeat", tdnmtDefaultRepeat, fmt.Sprintf("twill weave pattern `repeat` count per tile (%d..%d)", tdnmtMinRepeat, tdnmtMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex color override for warp yarn dyeing; with "+strings.Join(tdnmfStyleNames, ", ")+", a fabric dye ("+strings.Join(tdnmfTintList, ", ")+", default "+tdnmfDefaultTint+")")
	fs.Float64Var(&wear, "wear", tdnmtDefaultWear, fmt.Sprintf("fading, whiskering, and abrasion `wear` intensity (%g..%g; 0..1 with the dyed fabrics, each defaulting to its own)", tdnmtMinWear, tdnmtMaxWear))
	fs.Int64Var(&seed, "seed", tdnmtDefaultSeed, "deterministic integer `seed` for slub, fiber, and distress variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex denimtwill takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex denimtwill requires -o <directory>")
		}

		styleKey := strings.ToLower(strings.TrimSpace(styleStr))
		if r, ok := tdnmfStyleValues[styleKey]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tdnmfRun(a, set, r, tdnmtArgs{style: styleKey, out: outDir, size: size, repeat: repeat, tint: tintStr, wear: wear, seed: seed, asJSON: asJSON})
		}
		spec, ok := tdnmtStyles[styleKey]
		if !ok {
			return clikit.Usagef("-style: unknown denim twill style %q (want one of %s)", styleStr, strings.Join(append(append([]string{}, tdnmtStyleOrder...), tdnmfStyleNames...), ", "))
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tdnmtCheckIntRange("repeat", repeat, tdnmtMinRepeat, tdnmtMaxRepeat); err != nil {
			return err
		}
		if err := tdnmtCheckFloatRange("wear", wear, tdnmtMinWear, tdnmtMaxWear); err != nil {
			return err
		}

		var (
			hasTint bool
			tintRGB tdnmtRGB
			normHex string
		)
		if strings.TrimSpace(tintStr) != "" {
			rgb, hexNorm, err := tdnmtParseHexColor(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = rgb
			normHex = hexNorm
		}

		opts := tdnmtOptions{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tdnmtSynthesize(opts, spec)
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		if err := tdnmtWritePNG(albedoPath, maps.Albedo); err != nil {
			return err
		}
		if err := tdnmtWritePNG(normalPath, maps.Normal); err != nil {
			return err
		}
		if err := tdnmtWritePNG(roughPath, maps.Roughness); err != nil {
			return err
		}
		if err := tdnmtWritePNG(aoPath, maps.AO); err != nil {
			return err
		}
		if err := tdnmtWritePNG(heightPath, maps.Height); err != nil {
			return err
		}

		report := tdnmtReport{
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tdnmtRound4(maps.MeanLuminance),
			MeanRoughness:    tdnmtRound4(maps.MeanRoughness),
			MeanAO:           tdnmtRound4(maps.MeanAO),
			SeamlessEdgeDiff: tdnmtRound4(maps.SeamlessEdgeDiff),
		}

		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tdnmtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdenimtwill"},
			tdnmtReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tdnmtArgs are the denimtwill flags the merged denimfabric styles read.
type tdnmtArgs struct {
	style, out, tint string
	size             *clikit.Size
	repeat           int
	wear             float64
	seed             int64
	asJSON           bool
}

func tdnmtPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tdnmtCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdnmtCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdnmtParseHexColor(raw string) (tdnmtRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tdnmtRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tdnmtRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tdnmtRGB{r, g, b}, "#" + strings.ToLower(s), nil
}

func tdnmtWritePNG(path string, img image.Image) error {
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

func tdnmtSynthesize(opts tdnmtOptions, spec tdnmtStyleSpec) tdnmtMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewGray(rect)
	aoImg := image.NewGray(rect)
	heightImg := image.NewGray(rect)

	// Apply optional -tint override to the warp color palette while keeping tonal depth.
	warpDark := spec.warpDark
	warpLight := spec.warpLight
	fadeColor := spec.fadeColor
	creviceColor := spec.creviceColor
	if opts.HasTint {
		warpDark = tdnmtScaleRGB(opts.TintRGB, 0.58)
		warpLight = tdnmtLerpRGB(opts.TintRGB, tdnmtRGB{0.92, 0.94, 0.96}, 0.24)
		creviceColor = tdnmtScaleRGB(opts.TintRGB, 0.28)
		fadeColor = tdnmtLerpRGB(opts.TintRGB, tdnmtRGB{0.90, 0.91, 0.92}, 0.62)
	}

	// Each repeat holds 8 warp x 8 weft yarns (divisible by 4 so 3x1 twill wraps seamlessly).
	yarnCount := opts.Repeat * 8
	effWear := tdnmtClamp01(spec.wearBase + opts.Wear*(1.0-spec.wearBase*0.45))

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)
	albedoBuf := make([]tdnmtRGB, total)

	seed := opts.Seed
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for py := 0; py < h; py++ {
		v := (float64(py) + 0.5) * invH
		for px := 0; px < w; px++ {
			u := (float64(px) + 0.5) * invW
			idx := py*w + px

			// Subtle macro fabric weave-tension distortion (strictly periodic).
			warpU := u + (tdnmtPeriodicFBM(u, v, 2, 2, 2, seed+101)-0.5)*0.0035
			warpV := v + (tdnmtPeriodicFBM(u, v, 2, 2, 2, seed+211)-0.5)*0.0035
			wu := tdnmtFract(warpU)
			wv := tdnmtFract(warpV)

			// Offset by 0.5 yarns so the tile seam passes through a yarn center rather than a phase jump.
			gx := wu*float64(yarnCount) + 0.5
			gy := wv*float64(yarnCount) + 0.5
			ix := int(math.Floor(gx)) % yarnCount
			iy := int(math.Floor(gy)) % yarnCount
			fx := gx - math.Floor(gx)
			fy := gy - math.Floor(gy)

			// Per-yarn slub variation (periodic along yarn length and per yarn index).
			warpSlub := tdnmtPeriodicValueNoise(float64(ix)/float64(yarnCount), wv, yarnCount, opts.Repeat*2, seed+307)
			weftSlub := tdnmtPeriodicValueNoise(wu, float64(iy)/float64(yarnCount), opts.Repeat*2, yarnCount, seed+409)
			warpDyeJitter := tdnmtHashUnit(seed+503, ix, 0)
			weftToneJitter := tdnmtHashUnit(seed+601, 0, iy)

			// Yarn widths with subtle slub thickness modulation.
			warpHalfW := 0.45 + (warpSlub-0.5)*0.11*spec.slubStrength
			weftHalfW := 0.44 + (weftSlub-0.5)*0.10*spec.slubStrength

			// Cylindrical yarn cross-sections.
			dxWarp := (fx - 0.5) / warpHalfW
			dyWeft := (fy - 0.5) / weftHalfW
			warpProf := 0.0
			if math.Abs(dxWarp) < 1.0 {
				warpProf = math.Sqrt(1.0 - dxWarp*dxWarp)
			}
			weftProf := 0.0
			if math.Abs(dyWeft) < 1.0 {
				weftProf = math.Sqrt(1.0 - dyWeft*dyWeft)
			}

			// Z-twist cotton micro-fiber striations along each yarn.
			warpTwist := 0.5 + 0.5*math.Sin((fy*2.0+fx*3.0)*2.0*math.Pi+warpDyeJitter*6.283)
			weftTwist := 0.5 + 0.5*math.Sin((fx*2.0-fy*3.0)*2.0*math.Pi+weftToneJitter*6.283)
			warpMicro := 0.90 + 0.10*warpTwist
			weftMicro := 0.90 + 0.10*weftTwist

			// 3x1 right-hand diagonal twill phase: 0,1,2 -> warp over weft; 3 -> weft over warp.
			phase := ((ix-iy)%4 + 4) % 4

			var warpArch, weftArch float64
			switch phase {
			case 0:
				// Warp rises from under weft to over weft.
				warpArch = 0.62 + 0.28*tdnmtSmoothstep(0.0, 1.0, fy)
				weftArch = 0.28 - 0.10*fy
			case 1:
				// Warp crown at middle of 3-thread float (forms crisp diagonal twill wale).
				warpArch = 0.92 + 0.08*math.Sin(fy*math.Pi)
				weftArch = 0.18
			case 2:
				// Warp descends toward next under-crossing.
				warpArch = 0.90 - 0.28*tdnmtSmoothstep(0.0, 1.0, fy)
				weftArch = 0.18 + 0.10*fy
			default: // phase == 3
				// Weft rises over warp, exposing pale cotton weft dot.
				warpArch = 0.20
				weftArch = 0.72 + 0.18*math.Sin(fx*math.Pi)
			}

			warpH := warpProf * warpArch * warpMicro * (0.94 + 0.12*warpSlub)
			weftH := weftProf * weftArch * weftMicro * (0.94 + 0.12*weftSlub)

			// Determine top yarn and smooth blend at yarn edges.
			isWarpTop := warpH >= weftH
			topH := math.Max(warpH, weftH)
			gapMask := tdnmtSmoothstep(0.06, 0.26, topH)

			// Macro fabric dye variation & stonewash mottling (periodic).
			mottle := tdnmtPeriodicFBM(u, v, 4, 4, 4, seed+709)
			fineGrain := tdnmtPeriodicFBM(u, v, 16, 16, 3, seed+821)

			// Base warp and weft colors.
			warpT := tdnmtClamp01(0.32 + 0.42*warpDyeJitter + (warpSlub-0.5)*0.35 + (mottle-0.5)*0.28)
			colWarp := tdnmtLerpRGB(warpDark, warpLight, warpT)
			colWeft := tdnmtScaleRGB(spec.weftColor, 0.92+0.12*weftToneJitter+(weftSlub-0.5)*0.08)

			// Diagonal twill ridge highlight factor (highest along warp float crown).
			ridgeFactor := tdnmtClamp01((warpH - 0.55) / 0.45)

			// Wear / abrasion / whiskering / chalk fade.
			var abrasion float64
			if spec.hasWhiskering {
				// Anisotropic horizontal whiskering creases + mottled stonewash patches.
				whiskerWave := tdnmtPeriodicFBM(u, v, 2, 10, 3, seed+911)
				whiskerBand := math.Pow(tdnmtSmoothstep(0.46, 0.82, whiskerWave), 1.4)
				patchFade := tdnmtSmoothstep(0.35, 0.78, mottle)
				abrasion = tdnmtClamp01((0.35*patchFade + 0.65*whiskerBand) * effWear * 1.25)
			} else if spec.chalkFade {
				// Dusty chalk fade concentrated on high diagonal twill ridges and micro-creases.
				creaseNoise := tdnmtPeriodicFBM(u, v, 3, 6, 3, seed+977)
				abrasion = tdnmtClamp01(ridgeFactor * (0.35 + 0.65*tdnmtSmoothstep(0.42, 0.82, creaseNoise)) * effWear * 1.15)
			} else {
				// Raw indigo subtle slub/ridge fade with wear.
				abrasion = tdnmtClamp01((0.25*mottle + 0.75*ridgeFactor) * effWear * 0.85)
			}

			// Apply fade to warp yarn.
			colWarp = tdnmtLerpRGB(colWarp, fadeColor, abrasion*0.72)

			// Exposed white cotton weft fuzz along heavily worn ridges (strongest in stonewash).
			fuzzMask := 0.0
			if spec.hasWhiskering {
				fuzzNoise := tdnmtPeriodicFBM(u, v, 24, 24, 2, seed+1031)
				fuzzMask = tdnmtClamp01(abrasion * ridgeFactor * tdnmtSmoothstep(0.38, 0.78, fuzzNoise) * 0.85)
				colWarp = tdnmtLerpRGB(colWarp, colWeft, fuzzMask*0.70)
			} else if opts.Wear > 0.01 {
				fuzzMask = tdnmtClamp01(abrasion * ridgeFactor * 0.25)
				colWarp = tdnmtLerpRGB(colWarp, colWeft, fuzzMask*0.25)
			}

			// Combine warp, weft, and dark inter-yarn crevice.
			var baseCol tdnmtRGB
			if isWarpTop {
				// Slight soft transition where warp meets weft.
				blend := tdnmtSmoothstep(0.0, 0.14, warpH-weftH)
				baseCol = tdnmtLerpRGB(colWeft, colWarp, blend)
			} else {
				blend := tdnmtSmoothstep(0.0, 0.14, weftH-warpH)
				baseCol = tdnmtLerpRGB(colWarp, colWeft, blend)
			}
			baseCol = tdnmtLerpRGB(creviceColor, baseCol, gapMask)

			// Subtle cotton micro-fiber tonal speckle.
			baseCol = tdnmtScaleRGB(baseCol, 0.94+0.12*fineGrain)

			// Height and roughness calculation.
			hVal := tdnmtClamp01(0.12 + topH*spec.reliefDepth*0.78 + (fineGrain-0.5)*0.04)
			roughVal := spec.baseRoughness + (1.0-gapMask)*0.08 + fuzzMask*0.07 + (fineGrain-0.5)*0.06
			crevice := 1.0 - gapMask*0.85 - (1.0-topH)*0.15

			// Stonewash double-needle orange topstitch seam line (runs vertically along u ≈ 0.50).
			if spec.hasTopstitch {
				seamDist := math.Abs(u - 0.50)
				if seamDist < 0.045 {
					// Subtle double-fold seam ridge and puckering along V.
					pucker := math.Sin(v*float64(opts.Repeat)*4.0*math.Pi) * 0.025
					seamRidge := tdnmtSmoothstep(0.045, 0.010, seamDist)
					hVal = tdnmtClamp01(hVal + seamRidge*(0.10+pucker))
					// Slight indigo dye concentration in seam trough, lighter wear on seam crest.
					crestFade := tdnmtSmoothstep(0.028, 0.008, seamDist) * (0.25 + 0.35*effWear)
					baseCol = tdnmtLerpRGB(baseCol, fadeColor, crestFade*0.45)

					// Two parallel topstitch tracks at u = 0.50 +/- 0.012.
					for _, offset := range []float64{-0.012, 0.012} {
						trackDist := math.Abs((u - 0.50) - offset)
						if trackDist < 0.0042 {
							stitchFreq := float64(opts.Repeat * 12)
							sv := tdnmtFract(v * stitchFreq)
							// Stitch dash occupies sv in [0.16, 0.84], needle hole at ends.
							if sv > 0.14 && sv < 0.86 {
								dashT := math.Sin(((sv - 0.14) / 0.72) * math.Pi)
								widthT := 1.0 - (trackDist / 0.0042)
								threadProf := math.Sqrt(tdnmtClamp01(widthT)) * math.Pow(dashT, 0.45)
								if threadProf > 0.18 {
									// Twisted topstitch polyester/cotton thread highlight.
									twist := 0.86 + 0.14*math.Sin((sv*3.0+trackDist*180.0)*2.0*math.Pi)
									stCol := tdnmtScaleRGB(spec.stitchColor, twist*(0.85+0.25*threadProf))
									mixT := tdnmtSmoothstep(0.18, 0.52, threadProf)
									baseCol = tdnmtLerpRGB(baseCol, stCol, mixT)
									hVal = tdnmtClamp01(tdnmtLerp(hVal, 0.94, mixT*0.85))
									roughVal = tdnmtLerp(roughVal, 0.58, mixT*0.75)
									crevice = tdnmtLerp(crevice, 0.05, mixT)
								}
							} else {
								// Needle puncture dimple between stitch dashes.
								holeDist := math.Hypot(trackDist/0.0032, (math.Min(sv, 1.0-sv))/0.14)
								if holeDist < 1.0 {
									hole := 1.0 - holeDist
									baseCol = tdnmtLerpRGB(baseCol, creviceColor, hole*0.75)
									hVal = tdnmtClamp01(hVal - hole*0.24)
									crevice = tdnmtClamp01(crevice + hole*0.55)
								}
							}
						}
					}
				}
			}

			albedoBuf[idx] = tdnmtClampRGB(baseCol)
			heightBuf[idx] = tdnmtClamp01(hVal)
			roughBuf[idx] = tdnmtClamp(roughVal, 0.45, 0.98)
			creviceBuf[idx] = tdnmtClamp01(crevice)
		}
	}

	// Scale normal gradient strength with resolution relative to 512 baseline; each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := spec.normalStrength * (float64(w) / 512.0)
	if gradScaleX < 0.85 {
		gradScaleX = 0.85
	}
	gradScaleY := spec.normalStrength * (float64(h) / 512.0)
	if gradScaleY < 0.85 {
		gradScaleY = 0.85
	}

	var sumLuma, sumRough, sumAO float64

	for py := 0; py < h; py++ {
		ym1 := (py - 1 + h) % h
		yp1 := (py + 1) % h
		for px := 0; px < w; px++ {
			xm1 := (px - 1 + w) % w
			xp1 := (px + 1) % w
			idx := py*w + px

			// Albedo pixel.
			rgb := albedoBuf[idx]
			r8 := tdnmtByte(rgb.r)
			g8 := tdnmtByte(rgb.g)
			b8 := tdnmtByte(rgb.b)
			albedoImg.SetNRGBA(px, py, color.NRGBA{R: r8, G: g8, B: b8, A: 255})
			sumLuma += 0.2126*rgb.r + 0.7152*rgb.g + 0.0722*rgb.b

			// Height pixel.
			hC := heightBuf[idx]
			heightImg.SetGray(px, py, color.Gray{Y: tdnmtByte(hC)})

			// Roughness pixel.
			rv := roughBuf[idx]
			roughImg.SetGray(px, py, color.Gray{Y: tdnmtByte(rv)})
			sumRough += rv

			// Periodic 3x3 Sobel normal map (+X right, +Y up, +Z out).
			hTL := heightBuf[ym1*w+xm1]
			hT := heightBuf[ym1*w+px]
			hTR := heightBuf[ym1*w+xp1]
			hL := heightBuf[py*w+xm1]
			hR := heightBuf[py*w+xp1]
			hBL := heightBuf[yp1*w+xm1]
			hB := heightBuf[yp1*w+px]
			hBR := heightBuf[yp1*w+xp1]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.25 * gradScaleY
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(px, py, color.NRGBA{
				R: tdnmtByte(nx*0.5 + 0.5),
				G: tdnmtByte(ny*0.5 + 0.5),
				B: tdnmtByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion from weave crevice mask + local height concavity.
			hAvg := (hTL + hT + hTR + hL + hR + hBL + hB + hBR) * 0.125
			concavity := tdnmtClamp01((hAvg - hC) * 3.2)
			aoVal := tdnmtClamp(1.0-spec.aoStrength*(0.68*creviceBuf[idx]+0.32*concavity), 0.18, 1.0)
			aoImg.SetGray(px, py, color.Gray{Y: tdnmtByte(aoVal)})
			sumAO += aoVal
		}
	}

	invTotal := 1.0 / float64(total)
	return tdnmtMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: tdnmtSeamlessEdgeDiff(albedoImg),
	}
}

func tdnmtSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := y*img.Stride + 0
		iR := y*img.Stride + (w-1)*4
		sum += math.Abs(float64(img.Pix[iL])-float64(img.Pix[iR])) +
			math.Abs(float64(img.Pix[iL+1])-float64(img.Pix[iR+1])) +
			math.Abs(float64(img.Pix[iL+2])-float64(img.Pix[iR+2]))
		count += 3
	}
	for x := 0; x < w; x++ {
		iT := x * 4
		iB := (h-1)*img.Stride + x*4
		sum += math.Abs(float64(img.Pix[iT])-float64(img.Pix[iB])) +
			math.Abs(float64(img.Pix[iT+1])-float64(img.Pix[iB+1])) +
			math.Abs(float64(img.Pix[iT+2])-float64(img.Pix[iB+2]))
		count += 3
	}
	return (sum / float64(count)) / 255.0
}

func tdnmtPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := periodX, periodY
	for i := 0; i < octaves; i++ {
		sum += amp * tdnmtPeriodicValueNoise(u, v, px, py, seed+int64(i)*131)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tdnmtPeriodicValueNoise(u, v float64, periodX, periodY int, seed int64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := tdnmtFract(u) * float64(periodX)
	fy := tdnmtFract(v) * float64(periodY)
	x0 := int(math.Floor(fx)) % periodX
	y0 := int(math.Floor(fy)) % periodY
	x1 := (x0 + 1) % periodX
	y1 := (y0 + 1) % periodY
	tx := tdnmtSmoothstep(0, 1, fx-math.Floor(fx))
	ty := tdnmtSmoothstep(0, 1, fy-math.Floor(fy))

	v00 := tdnmtHashUnit(seed, x0, y0)
	v10 := tdnmtHashUnit(seed, x1, y0)
	v01 := tdnmtHashUnit(seed, x0, y1)
	v11 := tdnmtHashUnit(seed, x1, y1)

	nx0 := tdnmtLerp(v00, v10, tx)
	nx1 := tdnmtLerp(v01, v11, tx)
	return tdnmtLerp(nx0, nx1, ty)
}

func tdnmtHashUnit(seed int64, x, y int) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(x)*0xbf58476d1ce4e5b9 ^ uint64(y)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdnmtFract(x float64) float64 {
	return x - math.Floor(x)
}

func tdnmtLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdnmtLerpRGB(a, b tdnmtRGB, t float64) tdnmtRGB {
	return tdnmtRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tdnmtScaleRGB(c tdnmtRGB, s float64) tdnmtRGB {
	return tdnmtRGB{c.r * s, c.g * s, c.b * s}
}

func tdnmtClampRGB(c tdnmtRGB) tdnmtRGB {
	return tdnmtRGB{tdnmtClamp01(c.r), tdnmtClamp01(c.g), tdnmtClamp01(c.b)}
}

func tdnmtSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdnmtClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tdnmtClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tdnmtClamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func tdnmtByte(x float64) uint8 {
	v := math.Round(tdnmtClamp01(x) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func tdnmtRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
