package texcr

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
	tckmdDefaultStyle  = "playa"
	tckmdDefaultSize   = 512
	tckmdMinSize       = 16
	tckmdMaxSize       = 4096
	tckmdDefaultRepeat = 6
	tckmdMinRepeat     = 2
	tckmdMaxRepeat     = 32
	tckmdDefaultWear   = 0.35
	tckmdDefaultSeed   = int64(42)
)

var tckmdValidStyles = []string{"playa", "redclay", "alkali"}

var TexcrackedmudCommand = &clikit.Command{
	Name:    "texcrackedmud",
	Summary: "Synthesize seamless procedural sun-baked desert playa, red clay lakebed, and alkali salt-flat cracked mud PBR textures",
	Define:  tckmdDefine,
}

type tckmdRGB struct {
	r, g, b float64
}

type tckmdStyleSpec struct {
	name             string
	plateA           tckmdRGB
	plateB           tckmdRGB
	lipColor         tckmdRGB
	fissureColor     tckmdRGB
	dustColor        tckmdRGB
	defaultWear      float64
	baseRoughness    float64
	fissureRoughness float64
	normalStrength   float64
	crackWidth       float64
	microCrackWidth  float64
	jitter           float64
	warpAmp          float64
	curlStrength     float64
	saltRidge        bool
	redClayDust      bool
}

type tckmdOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tckmdRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tckmdOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tckmdReport struct {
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
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tckmdResult struct {
	clikit.Result
	tckmdReport
}

type tckmdMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tckmdVoronoiSample struct {
	f1       float64
	f2       float64
	edgeDist float64
	cellHash uint64
	dx       float64
	dy       float64
}

func tckmdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintStr   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&styleStr, "style", tckmdDefaultStyle, "desiccated terrain `style` ("+strings.Join(tckmdValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tckmdDefaultSize, tckmdMinSize, tckmdMaxSize)
	fs.IntVar(&repeat, "repeat", tckmdDefaultRepeat, fmt.Sprintf("primary polygonal mud-plate `repeats` per tile (%d..%d)", tckmdMinRepeat, tckmdMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex albedo tint blended over the style palette")
	fs.Float64Var(&wear, "wear", tckmdDefaultWear, "rim chipping, micro-cracking, and windblown dust `wear` factor (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tckmdDefaultSeed, "deterministic integer `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex crackedmud takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex crackedmud requires -o <prefix>")
		}

		spec, err := tckmdResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tckmdMinRepeat || repeat > tckmdMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tckmdMinRepeat, tckmdMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		var (
			tintRGB  tckmdRGB
			hasTint  bool
			normTint string
		)
		tintStr = strings.TrimSpace(tintStr)
		if tintStr != "" {
			parsed, normalized, err := tckmdParseHexColor(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			normTint = normalized
			hasTint = true
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		effectiveWear := spec.defaultWear
		if wearExplicit {
			effectiveWear = wear
		}

		opts := tckmdOptions{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normTint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    effectiveWear,
			Seed:    seed,
		}

		paths := tckmdResolvePaths(outPrefix)
		maps := tckmdSynthesize(opts, spec)

		if err := tckmdWritePNG(paths.albedo, maps.albedo); err != nil {
			return err
		}
		if err := tckmdWritePNG(paths.normal, maps.normal); err != nil {
			return err
		}
		if err := tckmdWritePNG(paths.roughness, maps.roughness); err != nil {
			return err
		}
		if err := tckmdWritePNG(paths.ao, maps.ao); err != nil {
			return err
		}
		if err := tckmdWritePNG(paths.height, maps.height); err != nil {
			return err
		}

		report := tckmdReport{
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             tckmdRound4(opts.Wear),
			Seed:             opts.Seed,
			MeanLuminance:    tckmdRound4(maps.meanLuminance),
			MeanRoughness:    tckmdRound4(maps.meanRoughness),
			MeanAO:           tckmdRound4(maps.meanAO),
			SeamlessEdgeDiff: tckmdRound4(maps.seamlessEdgeDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tckmdResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcrackedmud"},
			tckmdReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear,
				report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tckmdResolveStyle(raw string) (tckmdStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "playa":
		return tckmdStyleSpec{
			name:             "playa",
			plateA:           tckmdRGB{0.77, 0.69, 0.56},
			plateB:           tckmdRGB{0.66, 0.57, 0.45},
			lipColor:         tckmdRGB{0.85, 0.78, 0.66},
			fissureColor:     tckmdRGB{0.19, 0.15, 0.11},
			dustColor:        tckmdRGB{0.73, 0.65, 0.53},
			defaultWear:      0.35,
			baseRoughness:    0.88,
			fissureRoughness: 0.97,
			normalStrength:   4.2,
			crackWidth:       0.068,
			microCrackWidth:  0.028,
			jitter:           0.78,
			warpAmp:          0.032,
			curlStrength:     0.22,
		}, nil
	case "redclay":
		return tckmdStyleSpec{
			name:             "redclay",
			plateA:           tckmdRGB{0.62, 0.29, 0.19},
			plateB:           tckmdRGB{0.47, 0.20, 0.12},
			lipColor:         tckmdRGB{0.71, 0.37, 0.24},
			fissureColor:     tckmdRGB{0.17, 0.08, 0.05},
			dustColor:        tckmdRGB{0.79, 0.68, 0.52},
			defaultWear:      0.45,
			baseRoughness:    0.82,
			fissureRoughness: 0.94,
			normalStrength:   4.8,
			crackWidth:       0.088,
			microCrackWidth:  0.034,
			jitter:           0.88,
			warpAmp:          0.044,
			curlStrength:     0.12,
			redClayDust:      true,
		}, nil
	case "alkali":
		return tckmdStyleSpec{
			name:             "alkali",
			plateA:           tckmdRGB{0.87, 0.84, 0.77},
			plateB:           tckmdRGB{0.78, 0.73, 0.64},
			lipColor:         tckmdRGB{0.96, 0.95, 0.91},
			fissureColor:     tckmdRGB{0.21, 0.18, 0.15},
			dustColor:        tckmdRGB{0.92, 0.90, 0.85},
			defaultWear:      0.30,
			baseRoughness:    0.66,
			fissureRoughness: 0.42,
			normalStrength:   4.5,
			crackWidth:       0.052,
			microCrackWidth:  0.024,
			jitter:           0.72,
			warpAmp:          0.026,
			curlStrength:     0.10,
			saltRidge:        true,
		}, nil
	default:
		return tckmdStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", raw, strings.Join(tckmdValidStyles, ", "))
	}
}

func tckmdParseHexColor(raw string) (tckmdRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tckmdRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tckmdRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tckmdRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tckmdResolvePaths(outPrefix string) tckmdOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tckmdOutputPaths{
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
	return tckmdOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tckmdWritePNG(path string, img image.Image) error {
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

func tckmdSynthesize(opts tckmdOptions, spec tckmdStyleSpec) tckmdMaps {
	w, h := opts.Width, opts.Height
	albedo := image.NewNRGBA(image.Rect(0, 0, w, h))
	normal := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughness := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	creviceAO := make([]float64, w*h)

	seedBase := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	warpPeriod := opts.Repeat
	if warpPeriod < 4 {
		warpPeriod = 4
	}
	microRepeat := opts.Repeat * 2
	finePeriod := opts.Repeat * 4
	if finePeriod < 16 {
		finePeriod = 16
	}
	sparklePeriod := opts.Repeat * 8
	if sparklePeriod < 32 {
		sparklePeriod = 32
	}

	var sumLuma, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	// The crack-width floor is isotropic, so it follows the coarser pixel step.
	invMin := 1.0 / float64(min(w, h))

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			// Periodic domain warp for organic, meandering desiccation fissures.
			wx := (tckmdPeriodicFBM(u, v, warpPeriod, 3, seedBase^0x1111) - 0.5) * 2.0 * spec.warpAmp
			wy := (tckmdPeriodicFBM(u+0.37, v+0.61, warpPeriod, 3, seedBase^0x2222) - 0.5) * 2.0 * spec.warpAmp
			wu := tckmdWrap01(u + wx)
			wv := tckmdWrap01(v + wy)

			// Primary polygonal Voronoi plates (exact perpendicular edge distance).
			prim := tckmdVoronoiPeriodic(wu, wv, opts.Repeat, spec.jitter, seedBase^0x3333)

			// Secondary hairline micro-cracks inside plates.
			mwx := (tckmdPeriodicFBM(u+0.19, v+0.83, warpPeriod*2, 2, seedBase^0x4444) - 0.5) * 2.0 * (spec.warpAmp * 0.55)
			mwy := (tckmdPeriodicFBM(u+0.71, v+0.29, warpPeriod*2, 2, seedBase^0x5555) - 0.5) * 2.0 * (spec.warpAmp * 0.55)
			micro := tckmdVoronoiPeriodic(tckmdWrap01(u+mwx), tckmdWrap01(v+mwy), microRepeat, 0.84, seedBase^0x6666)

			// Per-plate random attributes.
			plateTone := tckmdHashToFloat(prim.cellHash ^ 0x13579bdf)
			plateElev := (tckmdHashToFloat(prim.cellHash^0x2468ace0) - 0.5) * 0.08
			tiltX := (tckmdHashToFloat(prim.cellHash^0x369cf258) - 0.5) * 0.07
			tiltY := (tckmdHashToFloat(prim.cellHash^0x48be159c) - 0.5) * 0.07
			plateTilt := prim.dx*tiltX + prim.dy*tiltY

			// Multi-scale periodic surface grain & erosion noise.
			macroNoise := tckmdPeriodicFBM(u, v, warpPeriod, 3, seedBase^0x7777)
			medNoise := tckmdPeriodicFBM(u, v, finePeriod, 3, seedBase^0x8888)
			fineGrain := tckmdPeriodicFBM(u, v, finePeriod*2, 2, seedBase^0x9999)

			// Eroded rim modulation: chips and irregular crack widths driven by -wear.
			// Clamp minimum crack width to ~1 pixel in cell space to avoid sub-pixel aliasing at low resolutions.
			primPixelW := float64(opts.Repeat) * invMin
			microPixelW := float64(microRepeat) * invMin
			rimChipNoise := tckmdPeriodicFBM(u+0.41, v+0.17, finePeriod, 3, seedBase^0xaaaa)
			chipExpand := (rimChipNoise - 0.45) * 0.055 * (0.35 + opts.Wear)
			effCrackW := tckmdClamp(spec.crackWidth*(0.82+0.42*opts.Wear)+chipExpand, math.Max(0.018, primPixelW*1.15), 0.24)

			// Primary V-fissure profile: 0 at crack center, 1 on plate top.
			fissureT := tckmdClamp(prim.edgeDist/effCrackW, 0, 1)
			vProfile := math.Pow(fissureT, 0.72) // crisp V-notch walls
			plateMask := tckmdSmoothstep(0.0, 1.0, fissureT)

			// Secondary hairline micro-crack profile (only visible on plates, scaled by wear).
			microCellGate := tckmdSmoothstep(0.18, 0.72, tckmdHashToFloat(micro.cellHash^0xbbbb)+opts.Wear*0.45)
			microW := math.Max(spec.microCrackWidth*(0.65+0.75*opts.Wear), microPixelW*1.15)
			microT := tckmdClamp(micro.edgeDist/microW, 0, 1)
			microCrackDepth := (1.0 - tckmdSmoothstep(0.0, 1.0, microT)) * microCellGate * plateMask * (0.35 + 0.65*opts.Wear)

			// Upturned curled edges (concave saucer cupping of sun-baked mud plates).
			// Maximum lift right near the rim (edgeDist ~ effCrackW..effCrackW*3.5), gently dipping toward center.
			rimZone := tckmdSmoothstep(effCrackW*0.75, effCrackW*2.2, prim.edgeDist) *
				(1.0 - tckmdSmoothstep(effCrackW*1.8, 0.48, prim.edgeDist))
			cupLift := rimZone * spec.curlStrength

			// Chipped rim wear on redclay / weathered edges.
			rimEdgeBand := tckmdSmoothstep(effCrackW*0.4, effCrackW*1.2, prim.edgeDist) *
				(1.0 - tckmdSmoothstep(effCrackW*1.2, effCrackW*2.8, prim.edgeDist))
			chipDip := rimEdgeBand * tckmdSmoothstep(0.54, 0.85, rimChipNoise) * opts.Wear * 0.20

			// Assemble height, albedo, roughness, and analytical crevice AO per style.
			var h float64
			var col tckmdRGB
			var rough float64
			var cAO float64

			// Base plate color variation.
			basePlate := tckmdLerpRGB(spec.plateB, spec.plateA, tckmdClamp(0.25+0.55*plateTone+0.25*(macroNoise-0.5), 0, 1))
			// Subtle silt/mineral mottling.
			mottle := (medNoise-0.5)*0.12 + (fineGrain-0.5)*0.06
			basePlate = tckmdScaleRGB(basePlate, 1.0+mottle)

			if spec.saltRidge {
				// Alkali salt-flat: raised pushed-up crystalline polygon ridges with a narrow dark damp subsoil seam.
				ridgePeak := tckmdSmoothstep(0.0, effCrackW*1.1, prim.edgeDist) *
					(1.0 - tckmdSmoothstep(effCrackW*0.9, effCrackW*3.6, prim.edgeDist))
				subsoilSplit := 1.0 - tckmdSmoothstep(0.0, effCrackW*0.58, prim.edgeDist)
				saltSparkle := tckmdPeriodicValueNoise(u, v, sparklePeriod, seedBase^0xcccc)
				glintMask := tckmdSmoothstep(0.76, 0.96, saltSparkle) * (0.45 + 0.55*ridgePeak)

				h = 0.56 + plateElev*0.5 + plateTilt*0.4 +
					ridgePeak*0.30 +
					(medNoise-0.5)*0.05 + (fineGrain-0.5)*0.03 -
					subsoilSplit*0.48 -
					microCrackDepth*0.18 -
					chipDip*0.5

				// Bright mineral crust along raised ridges, powdery alkali on flats, dark damp subsoil in fissure split.
				crustCol := tckmdLerpRGB(basePlate, spec.lipColor, tckmdClamp(ridgePeak*0.88+0.12*medNoise, 0, 1))
				crustCol = tckmdLerpRGB(crustCol, tckmdRGB{1.0, 0.99, 0.97}, glintMask*0.55)
				// Dark damp subsoil peeking through deepest fissure split.
				col = tckmdLerpRGB(crustCol, spec.fissureColor, tckmdSmoothstep(0.18, 0.85, subsoilSplit))
				// Subtle micro-crack darkening.
				col = tckmdLerpRGB(col, spec.fissureColor, microCrackDepth*0.55)

				// Specular salt-crystal sparkle and damp subsoil roughness contrast.
				rough = spec.baseRoughness + (medNoise-0.5)*0.12 - ridgePeak*0.14 - glintMask*0.36
				rough = tckmdLerp(rough, spec.fissureRoughness, tckmdSmoothstep(0.25, 0.88, subsoilSplit))
				rough += microCrackDepth * 0.10

				cAO = 1.0 - subsoilSplit*0.72 - microCrackDepth*0.34
			} else if spec.redClayDust {
				// Red clay badlands: chunky terracotta plates, eroded chipped rims, windblown tan dust in fissures.
				h = 0.16 + 0.68*vProfile + cupLift + plateElev + plateTilt +
					(medNoise-0.5)*0.07 + (fineGrain-0.5)*0.04 -
					microCrackDepth*0.24 - chipDip

				// Slight sun-baked lighter tone on eroded lips.
				plateCol := tckmdLerpRGB(basePlate, spec.lipColor, tckmdClamp(rimZone*0.45+rimEdgeBand*0.35*opts.Wear, 0, 1))
				// Windblown tan dust settles in the bottom of deep fissures and sheltered rim pockets.
				dustPatch := tckmdSmoothstep(0.22, 0.78, macroNoise*0.65+medNoise*0.35)
				fissureBottom := 1.0 - tckmdSmoothstep(0.0, 0.65, fissureT)
				dustInFissure := fissureBottom * (0.28 + 0.62*opts.Wear) * (0.45 + 0.55*dustPatch)
				fissureBase := tckmdLerpRGB(spec.fissureColor, spec.dustColor, dustInFissure*0.72)

				col = tckmdLerpRGB(fissureBase, plateCol, plateMask)
				// Subtle dust veil trapped in micro-cracks and chipped depressions.
				col = tckmdLerpRGB(col, tckmdLerpRGB(spec.fissureColor, spec.dustColor, 0.45), microCrackDepth*0.68)
				col = tckmdLerpRGB(col, spec.dustColor, chipDip*1.6*dustPatch)

				rough = spec.baseRoughness + (medNoise-0.5)*0.10 + rimEdgeBand*0.08*opts.Wear
				rough = tckmdLerp(spec.fissureRoughness, rough, plateMask)
				rough += microCrackDepth * 0.08

				cAO = 1.0 - (1.0-vProfile)*0.82 - microCrackDepth*0.42 - chipDip*0.6
			} else {
				// Playa: classic sun-baked desert dry lakebed polygonal plates with upturned curled edges & deep V-fissures.
				h = 0.12 + 0.66*vProfile + cupLift + plateElev*0.7 + plateTilt*0.6 +
					(medNoise-0.5)*0.05 + (fineGrain-0.5)*0.035 -
					microCrackDepth*0.22 - chipDip*0.65

				// Sun-bleached pale silt along curled upturned lips.
				plateCol := tckmdLerpRGB(basePlate, spec.lipColor, tckmdClamp(rimZone*0.68, 0, 1))
				// Fine dusty silt settled at very bottom of deep fissures.
				siltInCrack := (1.0 - tckmdSmoothstep(0.0, 0.55, fissureT)) * (0.20 + 0.45*opts.Wear) * medNoise
				fissureBase := tckmdLerpRGB(spec.fissureColor, spec.dustColor, siltInCrack*0.48)

				col = tckmdLerpRGB(fissureBase, plateCol, plateMask)
				col = tckmdLerpRGB(col, spec.fissureColor, microCrackDepth*0.65)

				// Dusty ultra-matte silt roughness.
				rough = spec.baseRoughness + (fineGrain-0.5)*0.07 + rimZone*0.04
				rough = tckmdLerp(spec.fissureRoughness, rough, plateMask)
				rough += microCrackDepth * 0.05

				cAO = 1.0 - (1.0-vProfile)*0.86 - microCrackDepth*0.40 - chipDip*0.4
			}

			// Apply optional hex tint while preserving crevice shadowing and tonal contrast.
			if opts.HasTint {
				luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
				tinted := tckmdRGB{
					r: opts.TintRGB.r * (0.35 + 1.05*luma),
					g: opts.TintRGB.g * (0.35 + 1.05*luma),
					b: opts.TintRGB.b * (0.35 + 1.05*luma),
				}
				col = tckmdLerpRGB(col, tinted, 0.72)
			}

			col.r = tckmdClamp(col.r, 0, 1)
			col.g = tckmdClamp(col.g, 0, 1)
			col.b = tckmdClamp(col.b, 0, 1)
			rough = tckmdClamp(rough, 0.12, 0.99)
			h = tckmdClamp(h, 0, 1)
			cAO = tckmdClamp(cAO, 0.08, 1.0)

			idx := y*w + x
			heightBuf[idx] = h
			creviceAO[idx] = cAO

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: tckmdFloatToByte(col.r),
				G: tckmdFloatToByte(col.g),
				B: tckmdFloatToByte(col.b),
				A: 255,
			})
			roughness.SetGray(x, y, color.Gray{Y: tckmdFloatToByte(rough)})

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rough
		}
	}

	// Normalize heightfield to full [0, 1] range for crisp displacement & normal derivation.
	minH, maxH := heightBuf[0], heightBuf[0]
	for _, h := range heightBuf[1:] {
		if h < minH {
			minH = h
		}
		if h > maxH {
			maxH = h
		}
	}
	span := maxH - minH
	if span < 1e-6 {
		span = 1.0
	}
	for i, h := range heightBuf {
		nh := tckmdClamp((h-minH)/span, 0, 1)
		heightBuf[i] = nh
		heightImg.SetGray(i%w, i/w, color.Gray{Y: tckmdFloatToByte(nh)})
	}

	// Compute seamless tangent-space normals (Sobel 3x3 periodic kernel) and periodic horizon AO.
	strengthX := spec.normalStrength * (float64(w) / 256.0)
	if strengthX < 1.2 {
		strengthX = 1.2
	}
	if strengthX > 12.0 {
		strengthX = 12.0
	}
	strengthY := spec.normalStrength * (float64(h) / 256.0)
	if strengthY < 1.2 {
		strengthY = 1.2
	}
	if strengthY > 12.0 {
		strengthY = 12.0
	}

	var sumAO float64
	aoRadius := min(w, h) / 64
	if aoRadius < 1 {
		aoRadius = 1
	}
	if aoRadius > 6 {
		aoRadius = 6
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// Periodic 3x3 Sobel gradient for smooth, artifact-free tangent normals.
			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * strengthX * 0.25
			ny := dy * strengthY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: tckmdFloatToByte(nx*0.5 + 0.5),
				G: tckmdFloatToByte(ny*0.5 + 0.5),
				B: tckmdFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Periodic 8-direction heightfield horizon occlusion combined with analytical crevice AO.
			hc := heightBuf[y*w+x]
			var occ float64
			dirs := [8][2]int{
				{aoRadius, 0}, {-aoRadius, 0}, {0, aoRadius}, {0, -aoRadius},
				{aoRadius, aoRadius}, {-aoRadius, aoRadius}, {aoRadius, -aoRadius}, {-aoRadius, -aoRadius},
			}
			for _, d := range dirs {
				sx := (x + d[0] + w) % w
				sy := (y + d[1] + h) % h
				diff := heightBuf[sy*w+sx] - hc
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := tckmdClamp(1.0-occ*0.42, 0.25, 1.0)
			finalAO := tckmdClamp(creviceAO[y*w+x]*0.72+horizonAO*0.28, 0.08, 1.0)
			aoImg.SetGray(x, y, color.Gray{Y: tckmdFloatToByte(finalAO)})
			sumAO += finalAO
		}
	}

	totalPixels := float64(w * h)
	return tckmdMaps{
		albedo:           albedo,
		normal:           normal,
		roughness:        roughness,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma / totalPixels,
		meanRoughness:    sumRough / totalPixels,
		meanAO:           sumAO / totalPixels,
		seamlessEdgeDiff: tckmdSeamlessEdgeDiff(albedo),
	}
}

// tckmdVoronoiPeriodic evaluates a strictly periodic 2D Voronoi diagram on [0,1)^2
// with integer grid period repeat and returns exact perpendicular distance to the nearest cell border.
func tckmdVoronoiPeriodic(u, v float64, repeat int, jitter float64, seed uint64) tckmdVoronoiSample {
	gx := u * float64(repeat)
	gy := v * float64(repeat)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	bestDistSq := math.MaxFloat64
	secondDistSq := math.MaxFloat64
	var bestOx, bestOy float64
	var bestCellOx, bestCellOy int
	var bestHash uint64

	// Pass 1: find closest and second-closest feature sites in 3x3 periodic neighborhood.
	for oy := -1; oy <= 1; oy++ {
		cy := tckmdMod(iy+oy, repeat)
		for ox := -1; ox <= 1; ox++ {
			cx := tckmdMod(ix+ox, repeat)
			h := tckmdHash2D(cx, cy, seed)
			px := 0.5 + (tckmdHashToFloat(h)-0.5)*jitter
			py := 0.5 + (tckmdHashToFloat(h^0x9e3779b97f4a7c15)-0.5)*jitter

			rx := float64(ox) + px - fx
			ry := float64(oy) + py - fy
			d2 := rx*rx + ry*ry
			if d2 < bestDistSq {
				secondDistSq = bestDistSq
				bestDistSq = d2
				bestOx = rx
				bestOy = ry
				bestCellOx = ox
				bestCellOy = oy
				bestHash = h
			} else if d2 < secondDistSq {
				secondDistSq = d2
			}
		}
	}

	// Pass 2: compute exact perpendicular distance to the Voronoi cell bisector (Blender Distance-to-Edge),
	// searching the 3x3 neighborhood centered on the winning cell so cell boundaries never clip neighbors.
	minEdge := math.MaxFloat64
	for dy := -1; dy <= 1; dy++ {
		oy := bestCellOy + dy
		cy := tckmdMod(iy+oy, repeat)
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			ox := bestCellOx + dx
			cx := tckmdMod(ix+ox, repeat)
			h := tckmdHash2D(cx, cy, seed)
			px := 0.5 + (tckmdHashToFloat(h)-0.5)*jitter
			py := 0.5 + (tckmdHashToFloat(h^0x9e3779b97f4a7c15)-0.5)*jitter

			rx := float64(ox) + px - fx
			ry := float64(oy) + py - fy

			vx := rx - bestOx
			vy := ry - bestOy
			lenSq := vx*vx + vy*vy
			if lenSq < 1e-12 {
				continue
			}
			mx := 0.5 * (bestOx + rx)
			my := 0.5 * (bestOy + ry)
			edge := (mx*vx + my*vy) / math.Sqrt(lenSq)
			if edge < minEdge {
				minEdge = edge
			}
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	return tckmdVoronoiSample{
		f1:       math.Sqrt(bestDistSq),
		f2:       math.Sqrt(secondDistSq),
		edgeDist: minEdge,
		cellHash: bestHash,
		dx:       -bestOx,
		dy:       -bestOy,
	}
}

func tckmdPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tckmdPeriodicValueNoise(u, v, period, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tckmdPeriodicValueNoise(u, v float64, period int, seed uint64) float64 {
	gx := u * float64(period)
	gy := v * float64(period)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tckmdMod(ix, period)
	x1 := tckmdMod(ix+1, period)
	y0 := tckmdMod(iy, period)
	y1 := tckmdMod(iy+1, period)

	v00 := tckmdHashToFloat(tckmdHash2D(x0, y0, seed))
	v10 := tckmdHashToFloat(tckmdHash2D(x1, y0, seed))
	v01 := tckmdHashToFloat(tckmdHash2D(x0, y1, seed))
	v11 := tckmdHashToFloat(tckmdHash2D(x1, y1, seed))

	a := tckmdLerp(v00, v10, sx)
	b := tckmdLerp(v01, v11, sx)
	return tckmdLerp(a, b, sy)
}

func tckmdSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		c1 := img.NRGBAAt(0, y)
		c2 := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(c1.R)-float64(c2.R)) +
			math.Abs(float64(c1.G)-float64(c2.G)) +
			math.Abs(float64(c1.B)-float64(c2.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		c1 := img.NRGBAAt(x, 0)
		c2 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c1.R)-float64(c2.R)) +
			math.Abs(float64(c1.G)-float64(c2.G)) +
			math.Abs(float64(c1.B)-float64(c2.B))) / (3.0 * 255.0)
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tckmdHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(x) * 0xbf58476d1ce4e5b9) ^ (uint64(y) * 0x94d049bb133111eb)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tckmdHashToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tckmdMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tckmdWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tckmdClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tckmdLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tckmdLerpRGB(a, b tckmdRGB, t float64) tckmdRGB {
	return tckmdRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tckmdScaleRGB(c tckmdRGB, s float64) tckmdRGB {
	return tckmdRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tckmdSmoothstep(e0, e1, x float64) float64 {
	if e1 == e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tckmdClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tckmdFloatToByte(v float64) uint8 {
	c := tckmdClamp(v, 0, 1)
	return uint8(math.Round(c * 255.0))
}

func tckmdRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
